ALTER TABLE seasons ADD COLUMN source_id TEXT;
CREATE UNIQUE INDEX seasons_source ON seasons (source_id);

ALTER TABLE teams ADD COLUMN short TEXT;
ALTER TABLE teams ADD COLUMN logo_path TEXT;
ALTER TABLE teams ADD COLUMN logo_scale REAL NOT NULL DEFAULT 1 CHECK (logo_scale > 0);
ALTER TABLE teams ADD COLUMN active INTEGER NOT NULL DEFAULT 1;
ALTER TABLE teams ADD COLUMN sort_order INTEGER NOT NULL DEFAULT 0;
ALTER TABLE teams ADD COLUMN discord TEXT;
ALTER TABLE teams ADD COLUMN founded TEXT;
ALTER TABLE teams ADD COLUMN source_id TEXT;
CREATE UNIQUE INDEX teams_source ON teams (source_id);

ALTER TABLE players ADD COLUMN nickname TEXT;
ALTER TABLE players ADD COLUMN discord TEXT;
ALTER TABLE players ADD COLUMN image_path TEXT;
ALTER TABLE players ADD COLUMN image_consent_at TEXT;
ALTER TABLE players ADD COLUMN role TEXT;
ALTER TABLE players ADD COLUMN source_id TEXT;
CREATE UNIQUE INDEX players_source ON players (source_id);

ALTER TABLE rosters ADD COLUMN role TEXT NOT NULL DEFAULT 'player'
    CHECK (role IN ('captain', 'player', 'sub'));

CREATE TABLE matchdays (
    id        INTEGER PRIMARY KEY,
    season_id INTEGER NOT NULL REFERENCES seasons(id),
    no        INTEGER NOT NULL CHECK (no > 0),
    date_from TEXT,
    date_to   TEXT CHECK (date_to >= date_from),
    set_no    INTEGER,
    source_id TEXT UNIQUE,
    UNIQUE (season_id, no),
    -- Target of matches' composite key, so a match can't sit on another season's matchday.
    UNIQUE (season_id, id)
);

INSERT INTO matchdays (season_id, no)
SELECT DISTINCT season_id, matchday FROM matches;

-- Rebuilt to replace matchday/is_playoff with matchday_id/stage. A playoff match from 001
-- can't be given a stage automatically, so it makes stage NULL and fails the migration
-- ("NOT NULL constraint failed: matches_new.stage"): delete or re-enter those matches first.
-- judge_id and streamer_id get their foreign keys once judges and streamers exist (010).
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
    judge_id     INTEGER,
    streamer_id  INTEGER,
    source_id    TEXT UNIQUE,
    CHECK ((score_a IS NULL) = (score_b IS NULL)),
    CHECK (stage <> 'regular' OR matchday_id IS NOT NULL),
    CHECK (NOT (is_live AND has_result)),
    FOREIGN KEY (season_id, matchday_id) REFERENCES matchdays(season_id, id),
    FOREIGN KEY (season_id, team_a) REFERENCES season_teams(season_id, team_id),
    FOREIGN KEY (season_id, team_b) REFERENCES season_teams(season_id, team_id)
);

INSERT INTO matches_new (id, season_id, matchday_id, stage, team_a, team_b, scheduled_at,
                         published, has_result, score_a, score_b)
SELECT m.id, m.season_id, md.id, CASE WHEN m.is_playoff THEN NULL ELSE 'regular' END,
       m.team_a, m.team_b, m.scheduled_at, m.published, m.has_result, m.score_a, m.score_b
FROM matches m
JOIN matchdays md ON md.season_id = m.season_id AND md.no = m.matchday;

DROP TABLE matches;
ALTER TABLE matches_new RENAME TO matches;
CREATE INDEX matches_by_season ON matches (season_id, stage);
CREATE INDEX matches_by_matchday ON matches (matchday_id);

CREATE TABLE pairings_new (
    match_id   INTEGER NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    table_no   INTEGER NOT NULL CHECK (table_no >= 1),
    player_a   INTEGER REFERENCES players(id),
    player_b   INTEGER REFERENCES players(id),
    deck_a     INTEGER REFERENCES decks(id),
    deck_b     INTEGER REFERENCES decks(id),
    -- Pairings after the three tables are deciders (Regelwerk §3.2 (12)).
    is_decider INTEGER GENERATED ALWAYS AS (table_no > 3) VIRTUAL,
    -- The sorted combo id of the player's deck, e.g. 'amber_steel', or one ink for mono decks.
    ink_a      TEXT,
    ink_b      TEXT,
    PRIMARY KEY (match_id, table_no)
);

-- recorded_by gets its foreign key once accounts exist (006).
CREATE TABLE games_new (
    match_id    INTEGER NOT NULL,
    table_no    INTEGER NOT NULL,
    game_no     INTEGER NOT NULL CHECK (game_no IN (1, 2)),
    a_on_play   INTEGER NOT NULL,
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

INSERT INTO pairings_new (match_id, table_no, player_a, player_b, deck_a, deck_b)
SELECT match_id, table_no, player_a, player_b, deck_a, deck_b FROM pairings;
INSERT INTO games_new (match_id, table_no, game_no, a_on_play, winner, awarded)
SELECT match_id, table_no, game_no, a_on_play, winner, awarded FROM games;

DROP TABLE games;
DROP TABLE pairings;
ALTER TABLE pairings_new RENAME TO pairings;
ALTER TABLE games_new RENAME TO games;

-- A team entered only for the qualifier relegation against Div 2, not part of the division's table.
ALTER TABLE season_teams ADD COLUMN is_qualifier INTEGER NOT NULL DEFAULT 0;
