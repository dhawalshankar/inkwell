-- Phase 3: what managers do for their team (rosters, decks, dates, surveys)
-- and what admins track per team (fees). Photos lose their consent gate.

-- Photos are public once an admin or a manager uploads one, so the consent
-- column goes. No index, view, trigger or constraint uses it.
ALTER TABLE players DROP COLUMN image_consent_at;

-- Regelwerk §1.2 (5): once the season runs, a team may change its captain
-- once; set when it does.
ALTER TABLE season_teams ADD COLUMN captain_changed_at TEXT;

-- The season's deck format. legal_sets NULL: a card is legal if Lorcast marks
-- a printing of it 'legal' in core and none 'banned'; else a JSON array of set
-- codes ('9', '10', 'P1', …), a card being legal if a printing is in one.
-- banned_cards: card names (decks.Key) banned on top of the format.
ALTER TABLE seasons ADD COLUMN legal_sets TEXT CHECK (legal_sets IS NULL OR json_type(legal_sets) = 'array');
ALTER TABLE seasons ADD COLUMN banned_cards TEXT CHECK (banned_cards IS NULL OR json_type(banned_cards) = 'array');

-- Who submitted a deck in the manager area; NULL for imported decks.
ALTER TABLE deck_submissions ADD COLUMN submitted_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL;

-- Scheduling (§2.1, §2.5) -------------------------------------------------

-- When a team can play, shown to its opponents while they look for a date.
CREATE TABLE schedule_slots (
    id         INTEGER PRIMARY KEY,
    team_id    INTEGER NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    starts_at  TEXT NOT NULL,
    ends_at    TEXT NOT NULL CHECK (ends_at > starts_at),
    note       TEXT CHECK (note IS NULL OR length(note) <= 200),
    created_at TEXT NOT NULL,
    created_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL
);

CREATE INDEX schedule_slots_by_team ON schedule_slots (team_id, starts_at);

-- A date one team proposes for a match. The other team accepts or declines;
-- the proposer may withdraw it while pending. One left unanswered at
-- respond_by becomes binding (§2.5 (1)): status 'accepted', by_default set.
-- Accepting one supersedes the match's other pending ones.
CREATE TABLE schedule_proposals (
    id         INTEGER PRIMARY KEY,
    match_id   INTEGER NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    team_id    INTEGER NOT NULL REFERENCES teams(id),
    starts_at  TEXT NOT NULL,
    respond_by TEXT NOT NULL,
    status     TEXT NOT NULL DEFAULT 'pending'
               CHECK (status IN ('pending', 'accepted', 'declined', 'withdrawn', 'superseded')),
    by_default INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    created_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    decided_at TEXT,
    decided_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    CHECK ((status = 'pending') = (decided_at IS NULL)),
    CHECK (NOT by_default OR status = 'accepted')
);

CREATE INDEX schedule_proposals_by_match ON schedule_proposals (match_id, status);
CREATE INDEX schedule_proposals_due ON schedule_proposals (respond_by) WHERE status = 'pending';

CREATE TRIGGER schedule_proposals_team_insert BEFORE INSERT ON schedule_proposals
WHEN NOT EXISTS (SELECT 1 FROM matches m WHERE m.id = NEW.match_id AND NEW.team_id IN (m.team_a, m.team_b))
BEGIN
    SELECT RAISE(ABORT, 'schedule_proposals.team_id does not play in match_id');
END;

-- The chat of a match's two teams' managers and the admins (polled, not
-- pushed). team_id is the side the author wrote for, NULL for an admin.
-- Deleted with the match, by an admin, or by the retention job.
CREATE TABLE match_chat (
    id         INTEGER PRIMARY KEY,
    match_id   INTEGER NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    account_id INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    team_id    INTEGER REFERENCES teams(id) ON DELETE SET NULL,
    body       TEXT NOT NULL CHECK (length(body) BETWEEN 1 AND 2000),
    created_at TEXT NOT NULL
);

CREATE INDEX match_chat_by_match ON match_chat (match_id, id);

-- Surveys -------------------------------------------------------------------

-- Admin-defined, answered once per team by its managers. season_id NULL: every
-- active team; else the teams entered in that season (not qualifier entries).
-- questions: JSON array of {id, kind ('text'|'choice'|'multi'|'yesno'),
-- label, options, required}. opens_at NULL: a draft.
CREATE TABLE surveys (
    id         INTEGER PRIMARY KEY,
    season_id  INTEGER REFERENCES seasons(id) ON DELETE CASCADE,
    title      TEXT NOT NULL CHECK (title <> ''),
    intro      TEXT NOT NULL DEFAULT '',
    questions  TEXT NOT NULL DEFAULT '[]' CHECK (json_type(questions) = 'array'),
    opens_at   TEXT,
    closes_at  TEXT CHECK (closes_at IS NULL OR opens_at IS NOT NULL),
    created_at TEXT NOT NULL,
    created_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    updated_at TEXT
);

-- answers: JSON object of question id → string, array of strings or boolean.
CREATE TABLE survey_responses (
    survey_id    INTEGER NOT NULL REFERENCES surveys(id) ON DELETE CASCADE,
    team_id      INTEGER NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    answers      TEXT NOT NULL CHECK (json_type(answers) = 'object'),
    submitted_at TEXT NOT NULL,
    submitted_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    PRIMARY KEY (survey_id, team_id)
) WITHOUT ROWID;

-- Fees (§1.2 (6)-(7)) --------------------------------------------------------

-- Fee status per team and season, set by admins; nothing is paid through
-- Inkwell. No row: 'open' at the division's fee. amount_cents NULL: that fee.
-- note is shown to the team's managers.
CREATE TABLE team_billing (
    season_id    INTEGER NOT NULL,
    team_id      INTEGER NOT NULL,
    status       TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'invoiced', 'paid', 'waived')),
    amount_cents INTEGER CHECK (amount_cents IS NULL OR amount_cents >= 0),
    paid_on      TEXT,
    note         TEXT CHECK (note IS NULL OR length(note) <= 500),
    updated_at   TEXT NOT NULL,
    updated_by   INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    PRIMARY KEY (season_id, team_id),
    FOREIGN KEY (season_id, team_id) REFERENCES season_teams(season_id, team_id) ON DELETE CASCADE
) WITHOUT ROWID;
