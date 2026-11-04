CREATE TABLE seasons (
    id         INTEGER PRIMARY KEY,
    name       TEXT NOT NULL,
    starts_on  TEXT,
    is_current INTEGER NOT NULL DEFAULT 0
);

CREATE UNIQUE INDEX one_current_season ON seasons (is_current) WHERE is_current;

CREATE TABLE teams (
    id   INTEGER PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL
);

CREATE TABLE players (
    id   INTEGER PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL
);

CREATE TABLE season_teams (
    season_id INTEGER NOT NULL REFERENCES seasons(id),
    team_id   INTEGER NOT NULL REFERENCES teams(id),
    division  INTEGER NOT NULL,
    PRIMARY KEY (season_id, team_id)
);

CREATE TABLE rosters (
    season_id INTEGER NOT NULL REFERENCES seasons(id),
    player_id INTEGER NOT NULL REFERENCES players(id),
    team_id   INTEGER NOT NULL REFERENCES teams(id),
    PRIMARY KEY (season_id, player_id),
    FOREIGN KEY (season_id, team_id) REFERENCES season_teams(season_id, team_id)
);

CREATE TABLE matches (
    id           INTEGER PRIMARY KEY,
    season_id    INTEGER NOT NULL,
    matchday     INTEGER NOT NULL,
    team_a       INTEGER NOT NULL,
    team_b       INTEGER NOT NULL CHECK (team_b <> team_a),
    scheduled_at TEXT,
    is_playoff   INTEGER NOT NULL DEFAULT 0,
    published    INTEGER NOT NULL DEFAULT 0,
    -- Set by whoever enters the result, because forfeits leave fewer than six games.
    has_result   INTEGER NOT NULL DEFAULT 0,
    -- Official score when it isn't the games played, e.g. a match awarded after a forfeit.
    score_a      INTEGER,
    score_b      INTEGER,
    CHECK ((score_a IS NULL) = (score_b IS NULL)),
    FOREIGN KEY (season_id, team_a) REFERENCES season_teams(season_id, team_id),
    FOREIGN KEY (season_id, team_b) REFERENCES season_teams(season_id, team_id)
);

CREATE TABLE decks (
    id        INTEGER PRIMARY KEY,
    player_id INTEGER NOT NULL REFERENCES players(id),
    inks      TEXT NOT NULL,
    list      TEXT NOT NULL
);

CREATE TABLE pairings (
    match_id INTEGER NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    table_no INTEGER NOT NULL CHECK (table_no BETWEEN 1 AND 3),
    player_a INTEGER REFERENCES players(id),
    player_b INTEGER REFERENCES players(id),
    deck_a   INTEGER REFERENCES decks(id),
    deck_b   INTEGER REFERENCES decks(id),
    PRIMARY KEY (match_id, table_no)
);

CREATE TABLE games (
    match_id  INTEGER NOT NULL,
    table_no  INTEGER NOT NULL,
    game_no   INTEGER NOT NULL CHECK (game_no IN (1, 2)),
    a_on_play INTEGER NOT NULL,
    winner    TEXT NOT NULL CHECK (winner IN ('a', 'b')),
    -- Counts for the result but wasn't played, so play/draw statistics leave it out.
    awarded   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (match_id, table_no, game_no),
    FOREIGN KEY (match_id, table_no) REFERENCES pairings(match_id, table_no) ON DELETE CASCADE
);

CREATE INDEX matches_by_season ON matches (season_id, matchday);
