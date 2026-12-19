-- The individual Bo3s of a dach2027 qualifier pairing, entered by a league
-- admin for the ELO (season-4.md, provisional pending the council: every
-- confirmed, completed individual Bo3 of every Season 4 event is rated). They
-- are entered, never derived from t_pairings' game totals, and nothing here
-- fixes the qualifier's format or its number of tables.
--
-- A submission is a pairing's complete set of tables. Corrections add a
-- submission with the next revision and the revision they replace, so two
-- concurrent ones conflict; earlier revisions stay for the audit trail (no ON
-- DELETE action on the pairing, players or accounts that entered them).
CREATE TABLE qualifier_bo3_submissions (
    id            INTEGER PRIMARY KEY,
    pairing_id    INTEGER NOT NULL REFERENCES t_pairings(id),
    revision      INTEGER NOT NULL CHECK (revision >= 1),
    base_revision INTEGER NOT NULL CHECK (base_revision = revision - 1),
    -- Hash of the tables' content: a repeated submission is recognised by it.
    digest        TEXT NOT NULL,
    reason        TEXT CHECK (reason IS NULL OR (reason <> '' AND reason = trim(reason) AND length(reason) <= 1000)),
    entered_by    INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    entered_at    TEXT NOT NULL,
    UNIQUE (pairing_id, revision),
    CHECK (revision = 1 OR reason IS NOT NULL)
);

CREATE TABLE qualifier_bo3_tables (
    submission_id INTEGER NOT NULL REFERENCES qualifier_bo3_submissions(id),
    table_no      INTEGER NOT NULL CHECK (table_no >= 1),
    kind          TEXT NOT NULL CHECK (kind IN ('table', 'captain_decider')),
    status        TEXT NOT NULL CHECK (status IN ('completed', 'forfeit', 'conceded')),
    -- player_a for the pairing's a_participant, player_b for b_participant,
    -- as they played whatever the rosters say later.
    player_a      INTEGER REFERENCES players(id),
    player_b      INTEGER REFERENCES players(id),
    games_a       INTEGER NOT NULL CHECK (games_a BETWEEN 0 AND 2),
    games_b       INTEGER NOT NULL CHECK (games_b BETWEEN 0 AND 2),
    -- Explicit: a Bo3 level when time ran out is a draw even at 1–0.
    outcome       TEXT CHECK (outcome IN ('a', 'b', 'draw')),
    forfeit_by    TEXT CHECK (forfeit_by IN ('a', 'b', 'both')),
    PRIMARY KEY (submission_id, table_no),
    CHECK ((status = 'completed') = (outcome IS NOT NULL)),
    CHECK ((status = 'completed') = (forfeit_by IS NULL)),
    CHECK (player_a IS NULL OR player_a IS NOT player_b),
    CHECK (status <> 'completed' OR (player_a IS NOT NULL AND player_b IS NOT NULL))
);
CREATE INDEX qualifier_bo3_tables_by_player_a ON qualifier_bo3_tables(player_a);
CREATE INDEX qualifier_bo3_tables_by_player_b ON qualifier_bo3_tables(player_b);
