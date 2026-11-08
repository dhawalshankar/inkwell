-- Phase 6 steps 1-2: the qualifier tournament. Teams register on
-- /qualifikation/anmelden; an admin approves a registration, which enters the
-- team as a participant and invites its contact as the team's manager. The
-- tournament is Swiss, team against team, each match three tables best of
-- two like a league match, so 6 games at most.

-- season: the season whose qualifier relegation match the tournament decides.
CREATE TABLE tournaments (
    id                 INTEGER PRIMARY KEY,
    season_id          INTEGER REFERENCES seasons(id) ON DELETE SET NULL,
    slug               TEXT NOT NULL UNIQUE,
    name               TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    starts_at          TEXT,
    registration_until TEXT,
    registration_open  INTEGER NOT NULL DEFAULT 0,
    public             INTEGER NOT NULL DEFAULT 1,
    rounds_total       INTEGER NOT NULL CHECK (rounds_total BETWEEN 1 AND 15),
    round_minutes      INTEGER NOT NULL DEFAULT 90 CHECK (round_minutes BETWEEN 10 AND 600),
    status             TEXT NOT NULL DEFAULT 'setup' CHECK (status IN ('setup', 'running', 'complete')),
    info               TEXT CHECK (info IS NULL OR length(info) <= 5000),
    created_at         TEXT NOT NULL,
    finished_at        TEXT
);

-- dropped_after: the last round the team played before it dropped (0: none).
CREATE TABLE participants (
    id            INTEGER PRIMARY KEY,
    tournament_id INTEGER NOT NULL REFERENCES tournaments(id) ON DELETE CASCADE,
    team_id       INTEGER NOT NULL REFERENCES teams(id),
    seed          INTEGER NOT NULL CHECK (seed >= 1),
    checked_in_at TEXT,
    dropped_at    TEXT,
    dropped_after INTEGER,
    created_at    TEXT NOT NULL,
    UNIQUE (tournament_id, team_id),
    CHECK ((dropped_at IS NULL) = (dropped_after IS NULL))
);

-- The players a participant brings; they are players like the league's, so
-- their photos live where the league's do.
CREATE TABLE t_roster (
    participant_id INTEGER NOT NULL REFERENCES participants(id) ON DELETE CASCADE,
    player_id      INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    added_at       TEXT NOT NULL,
    PRIMARY KEY (participant_id, player_id)
) WITHOUT ROWID;

CREATE INDEX t_roster_by_player ON t_roster (player_id);

CREATE TABLE rounds (
    tournament_id INTEGER NOT NULL REFERENCES tournaments(id) ON DELETE CASCADE,
    no            INTEGER NOT NULL CHECK (no >= 1),
    started_at    TEXT NOT NULL,
    timer_ends_at TEXT,
    PRIMARY KEY (tournament_id, no)
) WITHOUT ROWID;

-- A bye has no table and no team B and is confirmed as a 6:0 win when it is
-- paired. report_a and report_b are what each side reported:
-- {"gamesA", "gamesB", "intentionalDraw", "by", "at"}; two equal reports
-- confirm the result, two different ones are a conflict for an admin.
CREATE TABLE t_pairings (
    id               INTEGER PRIMARY KEY,
    tournament_id    INTEGER NOT NULL,
    round_no         INTEGER NOT NULL,
    table_no         INTEGER CHECK (table_no IS NULL OR table_no >= 1),
    a_participant    INTEGER NOT NULL REFERENCES participants(id) ON DELETE CASCADE,
    b_participant    INTEGER REFERENCES participants(id) ON DELETE CASCADE,
    games_a          INTEGER CHECK (games_a IS NULL OR games_a BETWEEN 0 AND 6),
    games_b          INTEGER CHECK (games_b IS NULL OR games_b BETWEEN 0 AND 6),
    intentional_draw INTEGER NOT NULL DEFAULT 0,
    status           TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'reported', 'conflict', 'confirmed')),
    report_a         TEXT CHECK (report_a IS NULL OR json_type(report_a) = 'object'),
    report_b         TEXT CHECK (report_b IS NULL OR json_type(report_b) = 'object'),
    confirmed_at     TEXT,
    confirmed_by     INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    FOREIGN KEY (tournament_id, round_no) REFERENCES rounds (tournament_id, no) ON DELETE CASCADE,
    CHECK ((b_participant IS NULL) = (table_no IS NULL)),
    CHECK ((status = 'confirmed') = (games_a IS NOT NULL AND games_b IS NOT NULL)),
    CHECK (a_participant IS NOT b_participant)
);

CREATE UNIQUE INDEX t_pairings_by_table ON t_pairings (tournament_id, round_no, table_no);
CREATE INDEX t_pairings_by_a ON t_pairings (a_participant);
CREATE INDEX t_pairings_by_b ON t_pairings (b_participant);

-- One deck per player of the roster; the lists go public once the tournament
-- is finished.
CREATE TABLE t_decks (
    id             INTEGER PRIMARY KEY,
    participant_id INTEGER NOT NULL REFERENCES participants(id) ON DELETE CASCADE,
    slot           INTEGER NOT NULL CHECK (slot BETWEEN 1 AND 8),
    player_id      INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    name           TEXT CHECK (name IS NULL OR length(name) <= 60),
    -- The sorted combo id, like deck_submissions.inks.
    inks           TEXT NOT NULL,
    list           TEXT NOT NULL,
    submitted_at   TEXT NOT NULL,
    submitted_by   INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    UNIQUE (participant_id, slot),
    UNIQUE (participant_id, player_id)
);

CREATE INDEX t_decks_by_player ON t_decks (player_id);

-- A team's registration. The contact's email, name and Discord and the
-- roster are personal data: they go when the registration is declined or the
-- tournament is finished. An approved one keeps them until then, so admins
-- can reach the contact during the tournament.
CREATE TABLE quali_registrations (
    id            INTEGER PRIMARY KEY,
    tournament_id INTEGER NOT NULL REFERENCES tournaments(id) ON DELETE CASCADE,
    team_name     TEXT NOT NULL CHECK (length(team_name) BETWEEN 2 AND 60),
    email         TEXT,
    manager_name  TEXT,
    discord       TEXT,
    -- [{"name", "nickname"}]
    players       TEXT CHECK (players IS NULL OR json_type(players) = 'array'),
    status        TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'declined')),
    created_at    TEXT NOT NULL,
    decided_at    TEXT,
    decided_by    INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    team_id       INTEGER REFERENCES teams(id) ON DELETE SET NULL,
    CHECK ((status = 'pending') = (decided_at IS NULL))
);

CREATE UNIQUE INDEX quali_registrations_by_name ON quali_registrations (tournament_id, lower(team_name))
WHERE status <> 'declined';
