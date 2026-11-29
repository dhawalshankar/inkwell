-- The gaps to the league's old tool in the manager and judge areas.

-- The match timer the judge runs in the draft room and streamers show through
-- an OBS browser source. elapsed_ms is what ran before started_at; started_at
-- is set only while it runs. table_no says which table it counts for (NULL:
-- the match as a whole).
CREATE TABLE match_timers (
    match_id   INTEGER PRIMARY KEY REFERENCES matches(id) ON DELETE CASCADE,
    table_no   INTEGER CHECK (table_no IS NULL OR table_no BETWEEN 1 AND 9),
    duration_s INTEGER NOT NULL DEFAULT 2400 CHECK (duration_s BETWEEN 60 AND 14400),
    started_at TEXT,
    elapsed_ms INTEGER NOT NULL DEFAULT 0 CHECK (elapsed_ms >= 0),
    updated_at TEXT NOT NULL,
    updated_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL
);

-- A team's shipping address (prizes) and billing address (the season fee),
-- kept by its managers. address is the JSON address sealed with AES-256-GCM
-- under INKWELL_SECRET_KEY, bound to the team and kind.
CREATE TABLE team_addresses (
    team_id    INTEGER NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('shipping', 'billing')),
    address    BLOB NOT NULL,
    updated_at TEXT NOT NULL,
    updated_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    PRIMARY KEY (team_id, kind)
);

-- How many matches of the season managers may put on one day (German time),
-- over all divisions: what the league can stream and judge in an evening.
-- 0 is no limit. Admins set dates beyond it in the Spielplan.
ALTER TABLE seasons ADD COLUMN max_matches_per_day INTEGER NOT NULL DEFAULT 0 CHECK (max_matches_per_day BETWEEN 0 AND 20);
