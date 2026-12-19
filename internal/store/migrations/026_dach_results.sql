-- Ligakonzept 2027 duel results (season-4.md §3). A duel is four individual
-- Bo3 tables, plus a captains' Bo1 in a level championship knockout; the legacy
-- pairings and games tables can't hold that (game_no 1–2, decider tables > 3),
-- so legacy matches keep them and dach2027 matches use these.
--
-- Every published revision is kept for the audit trail. At most one revision
-- of a match is current (superseded_at IS NULL); none while the result is
-- reopened. Revisions are only ever added, so matches, players and deck lists
-- referenced by a published result can't be deleted (no ON DELETE action).
CREATE TABLE dach_results (
    id              INTEGER PRIMARY KEY,
    match_id        INTEGER NOT NULL REFERENCES matches(id),
    revision        INTEGER NOT NULL CHECK (revision >= 1),
    -- 'room': confirmed by both teams in the live room, source_revision is the
    -- room's result revision. 'admin': a correction, source_revision is the
    -- revision it replaces (0 for none), so concurrent corrections conflict.
    source          TEXT NOT NULL CHECK (source IN ('room', 'admin')),
    source_revision INTEGER NOT NULL CHECK (source_revision >= 0),
    -- Hash of the result's content: a repeated submission is recognised by it.
    digest          TEXT NOT NULL,
    no_show         TEXT CHECK (no_show IN ('a', 'b')),
    tables_a        INTEGER NOT NULL,
    tables_b        INTEGER NOT NULL,
    tables_drawn    INTEGER NOT NULL,
    games_a         INTEGER NOT NULL,
    games_b         INTEGER NOT NULL,
    points_a        INTEGER NOT NULL,
    points_b        INTEGER NOT NULL,
    -- NULL for a drawn league duel and for a level relegation duel awaiting
    -- the league's ruling (season-4.md §3: advancement stays blocked).
    winner          TEXT CHECK (winner IN ('a', 'b')),
    decided_by      TEXT NOT NULL CHECK (decided_by IN (
        'tables', 'games', 'draw', 'no_show', 'captain', 'ruling', 'pending_ruling')),
    ruling_note     TEXT,
    ruling_by       INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    ruling_at       TEXT,
    confirmed_a     INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    confirmed_b     INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    reason          TEXT,
    published_by    INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    published_at    TEXT NOT NULL,
    superseded_at   TEXT,
    reopened_by     INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    reopen_reason   TEXT,
    UNIQUE (match_id, revision),
    UNIQUE (match_id, source, source_revision),
    CHECK ((winner IS NULL) = (decided_by IN ('draw', 'pending_ruling'))),
    CHECK ((decided_by = 'ruling') = (ruling_note IS NOT NULL)),
    CHECK ((decided_by = 'no_show') = (no_show IS NOT NULL))
);
CREATE UNIQUE INDEX dach_results_current ON dach_results(match_id) WHERE superseded_at IS NULL;

CREATE TABLE dach_result_tables (
    result_id INTEGER NOT NULL REFERENCES dach_results(id),
    -- 1–4 the individual Bo3s, 5 the captains' Bo1.
    table_no  INTEGER NOT NULL CHECK (table_no BETWEEN 1 AND 5),
    kind      TEXT NOT NULL CHECK (kind IN ('table', 'captain_decider')),
    status    TEXT NOT NULL CHECK (status IN ('completed', 'forfeit')),
    -- The players as they played, whatever rosters say later.
    player_a  INTEGER REFERENCES players(id),
    player_b  INTEGER REFERENCES players(id),
    deck_a    INTEGER REFERENCES deck_submissions(id),
    deck_b    INTEGER REFERENCES deck_submissions(id),
    games_a   INTEGER NOT NULL CHECK (games_a BETWEEN 0 AND 2),
    games_b   INTEGER NOT NULL CHECK (games_b BETWEEN 0 AND 2),
    -- Explicit: a timed Bo3 is a draw even at 1–0.
    outcome   TEXT NOT NULL CHECK (outcome IN ('a', 'b', 'draw')),
    forfeit   TEXT CHECK (forfeit IN ('a', 'b')),
    PRIMARY KEY (result_id, table_no),
    CHECK ((kind = 'captain_decider') = (table_no = 5)),
    CHECK ((status = 'forfeit') = (forfeit IS NOT NULL)),
    CHECK (status = 'forfeit' OR (player_a IS NOT NULL AND player_b IS NOT NULL AND player_a <> player_b))
);
CREATE INDEX dach_result_tables_by_player_a ON dach_result_tables(player_a);
CREATE INDEX dach_result_tables_by_player_b ON dach_result_tables(player_b);

CREATE TABLE dach_result_games (
    result_id INTEGER NOT NULL,
    table_no  INTEGER NOT NULL,
    game_no   INTEGER NOT NULL CHECK (game_no BETWEEN 1 AND 3),
    winner    TEXT NOT NULL CHECK (winner IN ('a', 'b')),
    on_play   TEXT CHECK (on_play IN ('a', 'b')),
    PRIMARY KEY (result_id, table_no, game_no),
    FOREIGN KEY (result_id, table_no) REFERENCES dach_result_tables(result_id, table_no)
);
