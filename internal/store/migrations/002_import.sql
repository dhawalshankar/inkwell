-- For the import from the original site (internal/importer).

-- a_on_play becomes nullable: NULL = not recorded, as the original site never
-- recorded who was on the play. SQLite can't drop NOT NULL in place, so the table
-- is rebuilt; nothing references games.
CREATE TABLE games_new (
    match_id    INTEGER NOT NULL,
    table_no    INTEGER NOT NULL,
    game_no     INTEGER NOT NULL CHECK (game_no IN (1, 2)),
    a_on_play   INTEGER,
    -- 'draw': still unfinished after the five overtime turns, so nobody wins it (§3.2 (9)).
    winner      TEXT NOT NULL CHECK (winner IN ('a', 'b', 'draw')),
    -- Counts for the result but wasn't played, so play/draw statistics leave it out.
    awarded     INTEGER NOT NULL DEFAULT 0,
    overtime    INTEGER NOT NULL DEFAULT 0,
    recorded_by INTEGER,
    recorded_at TEXT,
    PRIMARY KEY (match_id, table_no, game_no),
    CHECK (winner <> 'draw' OR overtime),
    FOREIGN KEY (match_id, table_no) REFERENCES pairings(match_id, table_no) ON DELETE CASCADE
);
INSERT INTO games_new SELECT match_id, table_no, game_no, a_on_play, winner, awarded, overtime, recorded_by, recorded_at FROM games;
DROP TABLE games;
ALTER TABLE games_new RENAME TO games;

-- A player's old slug and the canonical (latest) one, so a player who changed slug
-- on the original site is one player here and old links still work. slug is text,
-- not a foreign key: the canonical player may not exist before the first import.
-- The store refuses chains (an alias of an alias).
CREATE TABLE player_aliases (
    alias TEXT PRIMARY KEY,
    slug  TEXT NOT NULL,
    note  TEXT,
    CHECK (alias <> slug)
) WITHOUT ROWID;
