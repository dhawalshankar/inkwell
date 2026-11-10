-- The account columns that predate accounts get their foreign keys:
-- matches.judge_id, games.recorded_by and pages.updated_by. SQLite can't add a
-- constraint in place, so each table is rebuilt (the runner turns foreign keys
-- off, so dropping the old table cascades nothing). legacy_alter_table keeps the
-- rename from rewriting the triggers of other tables that name matches.
-- A reference to an account that no longer exists becomes NULL first.

UPDATE matches SET judge_id = NULL WHERE judge_id IS NOT NULL AND judge_id NOT IN (SELECT id FROM accounts);
UPDATE games SET recorded_by = NULL WHERE recorded_by IS NOT NULL AND recorded_by NOT IN (SELECT id FROM accounts);
UPDATE pages SET updated_by = NULL WHERE updated_by IS NOT NULL AND updated_by NOT IN (SELECT id FROM accounts);

PRAGMA legacy_alter_table = ON;

CREATE TABLE matches_new (
    id           INTEGER PRIMARY KEY,
    season_id    INTEGER NOT NULL,
    matchday_id  INTEGER,
    stage        TEXT NOT NULL DEFAULT 'regular' CHECK (stage IN (
        'regular', 'semi1', 'semi2', 'final', 'third', 'div1_relegation', 'qualifier_relegation')),
    team_a       INTEGER NOT NULL,
    team_b       INTEGER NOT NULL CHECK (team_b <> team_a),
    scheduled_at TEXT,
    published    INTEGER NOT NULL DEFAULT 0,
    -- Set by whoever enters the result, because overtime and forfeits leave fewer than six games.
    has_result   INTEGER NOT NULL DEFAULT 0,
    -- Official score when it isn't the games played, e.g. a match awarded after a forfeit.
    score_a      INTEGER,
    score_b      INTEGER,
    stream_url   TEXT,
    vod_url      TEXT,
    is_live      INTEGER NOT NULL DEFAULT 0,
    featured     INTEGER NOT NULL DEFAULT 0,
    blind_mode   INTEGER NOT NULL DEFAULT 0,
    judge_id     INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    source_id    TEXT UNIQUE,
    edited_at    TEXT,
    CHECK ((score_a IS NULL) = (score_b IS NULL)),
    CHECK (stage <> 'regular' OR matchday_id IS NOT NULL),
    CHECK (NOT (is_live AND has_result)),
    FOREIGN KEY (season_id, matchday_id) REFERENCES matchdays(season_id, id),
    FOREIGN KEY (season_id, team_a) REFERENCES season_teams(season_id, team_id),
    FOREIGN KEY (season_id, team_b) REFERENCES season_teams(season_id, team_id)
);
INSERT INTO matches_new (id, season_id, matchday_id, stage, team_a, team_b, scheduled_at, published, has_result,
                         score_a, score_b, stream_url, vod_url, is_live, featured, blind_mode, judge_id, source_id, edited_at)
SELECT id, season_id, matchday_id, stage, team_a, team_b, scheduled_at, published, has_result,
       score_a, score_b, stream_url, vod_url, is_live, featured, blind_mode, judge_id, source_id, edited_at
FROM matches;
DROP TABLE matches;
ALTER TABLE matches_new RENAME TO matches;
CREATE INDEX matches_by_season ON matches (season_id, stage);
CREATE INDEX matches_by_matchday ON matches (matchday_id);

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
    recorded_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    recorded_at TEXT,
    PRIMARY KEY (match_id, table_no, game_no),
    CHECK (winner <> 'draw' OR overtime),
    FOREIGN KEY (match_id, table_no) REFERENCES pairings(match_id, table_no) ON DELETE CASCADE
);
INSERT INTO games_new (match_id, table_no, game_no, a_on_play, winner, awarded, overtime, recorded_by, recorded_at)
SELECT match_id, table_no, game_no, a_on_play, winner, awarded, overtime, recorded_by, recorded_at FROM games;
DROP TABLE games;
ALTER TABLE games_new RENAME TO games;

CREATE TABLE pages_new (
    slug       TEXT PRIMARY KEY CHECK (slug GLOB '[a-z]*' AND slug NOT GLOB '*[^a-z0-9-]*'),
    title      TEXT NOT NULL CHECK (title <> ''),
    body       TEXT NOT NULL DEFAULT '', -- Markdown
    updated_at TEXT,
    updated_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL
);
INSERT INTO pages_new (slug, title, body, updated_at, updated_by) SELECT slug, title, body, updated_at, updated_by FROM pages;
DROP TABLE pages;
ALTER TABLE pages_new RENAME TO pages;

PRAGMA legacy_alter_table = OFF;
