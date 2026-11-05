-- Inkwell's schema, squashed on 2026-11-05 from the skeleton's 001 and Phase 0-1's
-- 002-007, before any database held real data. Changes from here on are new
-- migrations (002_…); this file must not change once deployed.
--
-- Conventions: imported rows keep the original site's id in source_id (unique) for
-- idempotent re-import. Times are RFC 3339 text, calendar days 'YYYY-MM-DD'.

-- Server state: data_version (bumped by every Store.Write, so public ETags change),
-- cards_synced_at (Unix time of the last Lorcast sync), demo_seed (set only by the
-- demo seed, see store.SeedDemo) and schema_baseline (see below).
CREATE TABLE meta (
    key   TEXT PRIMARY KEY,
    value INTEGER NOT NULL
) WITHOUT ROWID;

-- Marks a database created from this squashed schema. A database migrated by the
-- pre-squash files has applied migrations but not this row, and store.Open refuses
-- it instead of treating its old schema as this one.
INSERT INTO meta (key, value) VALUES ('data_version', 1), ('cards_synced_at', 0), ('schema_baseline', 1);

-- League ---------------------------------------------------------------------

CREATE TABLE seasons (
    id                    INTEGER PRIMARY KEY,
    name                  TEXT NOT NULL,
    starts_on             TEXT,
    is_current            INTEGER NOT NULL DEFAULT 0,
    -- The top N divisions play playoffs (Regelwerk §2.2); today both do.
    playoff_divisions     INTEGER NOT NULL DEFAULT 2 CHECK (playoff_divisions >= 0),
    -- Teams per division boundary that move directly; the next one plays relegation
    -- (§2.4): 1 through the original's Saison 2, 2 from the end of Saison 3.
    direct_moves          INTEGER NOT NULL DEFAULT 2 CHECK (direct_moves IN (1, 2)),
    -- ELO (/ranking): everyone starts at start_elo, and each game moves both ratings
    -- by k_factor * (score - expected), a drawn overtime game scoring half.
    start_elo             INTEGER NOT NULL DEFAULT 1200 CHECK (start_elo > 0),
    k_factor              INTEGER NOT NULL DEFAULT 32 CHECK (k_factor > 0),
    -- Playoff and relegation games count too.
    elo_includes_playoffs INTEGER NOT NULL DEFAULT 1,
    -- Prizes for the top places as a JSON array of amounts, e.g. '[25,15,10]'; NULL for none.
    elo_prizes            TEXT CHECK (elo_prizes IS NULL OR json_type(elo_prizes) = 'array'),
    source_id             TEXT UNIQUE
);

CREATE UNIQUE INDEX one_current_season ON seasons (is_current) WHERE is_current;

CREATE TABLE teams (
    id         INTEGER PRIMARY KEY,
    slug       TEXT NOT NULL UNIQUE,
    name       TEXT NOT NULL,
    short      TEXT,
    logo_path  TEXT,
    logo_scale REAL NOT NULL DEFAULT 1 CHECK (logo_scale > 0),
    active     INTEGER NOT NULL DEFAULT 1,
    sort_order INTEGER NOT NULL DEFAULT 0,
    discord    TEXT,
    founded    TEXT,
    source_id  TEXT UNIQUE
);

CREATE TABLE players (
    id               INTEGER PRIMARY KEY,
    slug             TEXT NOT NULL UNIQUE,
    name             TEXT NOT NULL,
    nickname         TEXT,
    discord          TEXT,
    -- Photos are stored but only shown once image_consent_at is set.
    image_path       TEXT,
    image_consent_at TEXT,
    role             TEXT,
    source_id        TEXT UNIQUE
);

CREATE TABLE season_teams (
    season_id    INTEGER NOT NULL REFERENCES seasons(id),
    team_id      INTEGER NOT NULL REFERENCES teams(id),
    division     INTEGER NOT NULL,
    -- Entered only for the qualifier relegation against Div 2, not part of the division's table.
    is_qualifier INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (season_id, team_id)
);

CREATE TABLE rosters (
    season_id INTEGER NOT NULL REFERENCES seasons(id),
    player_id INTEGER NOT NULL REFERENCES players(id),
    team_id   INTEGER NOT NULL REFERENCES teams(id),
    role      TEXT NOT NULL DEFAULT 'player' CHECK (role IN ('captain', 'player', 'sub')),
    PRIMARY KEY (season_id, player_id),
    FOREIGN KEY (season_id, team_id) REFERENCES season_teams(season_id, team_id)
);

CREATE TABLE matchdays (
    id        INTEGER PRIMARY KEY,
    season_id INTEGER NOT NULL REFERENCES seasons(id),
    no        INTEGER NOT NULL CHECK (no > 0),
    date_from TEXT,
    date_to   TEXT CHECK (date_to >= date_from),
    -- The Lorcana set played (the stats filter by it).
    set_no    INTEGER,
    source_id TEXT UNIQUE,
    UNIQUE (season_id, no),
    -- Target of matches' composite key, so a match can't sit on another season's matchday.
    UNIQUE (season_id, id)
);

-- judge_id and streamer_id get their foreign keys once judges and streamers exist.
CREATE TABLE matches (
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

CREATE INDEX matches_by_season ON matches (season_id, stage);
CREATE INDEX matches_by_matchday ON matches (matchday_id);

-- A team's decks for one match, in the order submitted (slot, the original's
-- slotIndex), each played by its player. pairings.deck_a/deck_b say which deck sat
-- at which table. The list text is what was submitted and stays the source of
-- truth; it is parsed when read, so a deck entered before its cards were synced
-- resolves once they are. Approval and reveal columns come with Phase 3.
CREATE TABLE deck_submissions (
    id           INTEGER PRIMARY KEY,
    match_id     INTEGER NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    team_id      INTEGER NOT NULL REFERENCES teams(id),
    slot         INTEGER NOT NULL CHECK (slot >= 1),
    player_id    INTEGER NOT NULL REFERENCES players(id),
    name         TEXT,
    -- The sorted combo id, like pairings.ink_a.
    inks         TEXT NOT NULL,
    list         TEXT NOT NULL,
    submitted_at TEXT,
    source_id    TEXT UNIQUE,
    UNIQUE (match_id, team_id, slot)
);

CREATE INDEX deck_submissions_by_player ON deck_submissions (player_id);

-- A submission's team plays in its match. A foreign key can't say "team A or B".
CREATE TRIGGER deck_submissions_team_insert BEFORE INSERT ON deck_submissions
WHEN NOT EXISTS (SELECT 1 FROM matches m WHERE m.id = NEW.match_id AND NEW.team_id IN (m.team_a, m.team_b))
BEGIN
    SELECT RAISE(ABORT, 'deck_submissions.team_id does not play in match_id');
END;

CREATE TRIGGER deck_submissions_team_update BEFORE UPDATE OF match_id, team_id ON deck_submissions
WHEN NOT EXISTS (SELECT 1 FROM matches m WHERE m.id = NEW.match_id AND NEW.team_id IN (m.team_a, m.team_b))
BEGIN
    SELECT RAISE(ABORT, 'deck_submissions.team_id does not play in match_id');
END;

-- One deck per team side, by table; tables after the third are deciders (Regelwerk §3.2 (12)).
CREATE TABLE pairings (
    match_id   INTEGER NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    table_no   INTEGER NOT NULL CHECK (table_no >= 1),
    player_a   INTEGER REFERENCES players(id),
    player_b   INTEGER REFERENCES players(id),
    deck_a     INTEGER REFERENCES deck_submissions(id),
    deck_b     INTEGER REFERENCES deck_submissions(id),
    is_decider INTEGER GENERATED ALWAYS AS (table_no > 3) VIRTUAL,
    -- The sorted combo id of the player's deck, e.g. 'amber_steel', or one ink for mono decks.
    ink_a      TEXT,
    ink_b      TEXT,
    PRIMARY KEY (match_id, table_no)
);

-- recorded_by gets its foreign key once accounts exist.
CREATE TABLE games (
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

-- Cards, synced from Lorcast by internal/cards ------------------------------
-- One row per printing: a card reprinted in a later set has a row for each set.

CREATE TABLE sets (
    code        TEXT PRIMARY KEY,  -- Lorcast's set code: '1'…'14', 'P1', 'D23', …
    lorcast_id  TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL,
    released_at TEXT
) WITHOUT ROWID;

CREATE TABLE cards (
    id               TEXT PRIMARY KEY,  -- Lorcast's card id, 'crd_…'
    set_code         TEXT NOT NULL REFERENCES sets(code),
    collector_number TEXT NOT NULL,
    name             TEXT NOT NULL,
    version          TEXT,
    -- "name - version" folded by decks.Key; a deck line matches a card by it.
    match_key        TEXT NOT NULL,
    cost             INTEGER NOT NULL,
    -- A combo id like pairings.ink_a: 'amber', or 'emerald_ruby' for a dual-ink card.
    ink              TEXT,
    inkable          INTEGER NOT NULL,
    -- Lorcast's types joined by commas: 'Character', or 'Action,Song'.
    types            TEXT NOT NULL,
    rarity           TEXT NOT NULL,
    -- Lorcast's legality in the core format: 'legal', 'not_legal' or 'banned'.
    core_legality    TEXT,
    -- Only ever fetched by /media/cards/{id}, which caches it.
    image_url        TEXT,
    released_at      TEXT
) WITHOUT ROWID;

CREATE INDEX cards_by_key ON cards (match_key);

-- Content --------------------------------------------------------------------
-- Matchday recaps aren't stored; /api/public/news builds them from the results.

-- One row per static page; the routes are fixed in the frontend, so the rows are
-- created here and only their text changes. An empty body shows as "follows soon".
CREATE TABLE pages (
    slug       TEXT PRIMARY KEY CHECK (slug GLOB '[a-z]*' AND slug NOT GLOB '*[^a-z0-9-]*'),
    title      TEXT NOT NULL CHECK (title <> ''),
    body       TEXT NOT NULL DEFAULT '', -- Markdown
    updated_at TEXT,
    updated_by INTEGER -- accounts.id once accounts exist
);

INSERT INTO pages (slug, title) VALUES
    ('regelwerk', 'Regelwerk'),
    ('mitmachen', 'Mitmachen'),
    ('ueber-uns', 'Über uns'),
    ('partner', 'Partner'),
    ('mediakit', 'Mediakit'),
    ('impressum', 'Impressum'),
    ('datenschutz', 'Datenschutz');

-- News posts written by hand. A post is public once published_at is set and reached.
CREATE TABLE news (
    id           INTEGER PRIMARY KEY,
    slug         TEXT NOT NULL UNIQUE CHECK (slug GLOB '[a-z0-9]*' AND slug NOT GLOB '*[^a-z0-9-]*'),
    title        TEXT NOT NULL CHECK (title <> ''),
    body         TEXT NOT NULL DEFAULT '', -- Markdown
    season_id    INTEGER REFERENCES seasons(id),
    published_at TEXT, -- RFC 3339; NULL for a draft
    pinned       INTEGER NOT NULL DEFAULT 0,
    created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at   TEXT,
    source_id    TEXT UNIQUE
);

CREATE INDEX news_published ON news (published_at);
