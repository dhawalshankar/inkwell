-- Phase 6 step 4: the community area (stores, their events and results, and
-- a rating per community player) and the league's own calendar entries.
-- A community player is a display name only; an admin may link one to a
-- league player, whose erase then anonymises it too.

CREATE TABLE stores (
    id         INTEGER PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    address    TEXT CHECK (address IS NULL OR length(address) <= 200),
    city       TEXT NOT NULL CHECK (length(city) BETWEEN 1 AND 80),
    -- A Bundesland code like 'NRW' or 'BY', or a country code outside Germany.
    state      TEXT CHECK (state IS NULL OR length(state) BETWEEN 1 AND 8),
    lat        REAL CHECK (lat IS NULL OR lat BETWEEN -90 AND 90),
    lng        REAL CHECK (lng IS NULL OR lng BETWEEN -180 AND 180),
    website    TEXT,
    created_at TEXT NOT NULL,
    CHECK ((lat IS NULL) = (lng IS NULL))
);

CREATE TABLE community_players (
    id         INTEGER PRIMARY KEY,
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
    -- The folded name results are matched by, so "Kim " and "kim" are one player.
    name_key   TEXT NOT NULL UNIQUE,
    player_id  INTEGER UNIQUE REFERENCES players(id) ON DELETE SET NULL,
    erased_at  TEXT,
    created_at TEXT NOT NULL
);

CREATE TABLE community_events (
    id         INTEGER PRIMARY KEY,
    store_id   INTEGER NOT NULL REFERENCES stores(id),
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 120),
    starts_at  TEXT NOT NULL,
    category   TEXT NOT NULL CHECK (category IN ('locals', 'setchamps', 'major', 'dlc', 'euro', 'worlds')),
    format     TEXT CHECK (format IS NULL OR length(format) <= 60),
    capacity   INTEGER CHECK (capacity IS NULL OR capacity BETWEEN 1 AND 10000),
    signup_url TEXT,
    -- An event that doesn't count leaves every rating alone (e.g. a broken report).
    counted    INTEGER NOT NULL DEFAULT 1,
    excluded_reason TEXT CHECK (excluded_reason IS NULL OR length(excluded_reason) <= 200),
    created_at TEXT NOT NULL
);

CREATE INDEX community_events_by_store ON community_events (store_id, starts_at);
CREATE INDEX community_events_by_start ON community_events (starts_at);

CREATE TABLE community_results (
    event_id  INTEGER NOT NULL REFERENCES community_events(id) ON DELETE CASCADE,
    player_id INTEGER NOT NULL REFERENCES community_players(id),
    place     INTEGER NOT NULL CHECK (place >= 1),
    wins      INTEGER NOT NULL DEFAULT 0 CHECK (wins >= 0),
    losses    INTEGER NOT NULL DEFAULT 0 CHECK (losses >= 0),
    draws     INTEGER NOT NULL DEFAULT 0 CHECK (draws >= 0),
    -- Match points in the event; NULL: 3 per win and 1 per draw.
    points    INTEGER CHECK (points IS NULL OR points >= 0),
    PRIMARY KEY (event_id, player_id)
) WITHOUT ROWID;

CREATE INDEX community_results_by_player ON community_results (player_id);

-- Entries for /kalender beside the matchdays: league dates (a break, the
-- playoffs) and outside ones (a set release, a big tournament).
CREATE TABLE calendar_events (
    id         INTEGER PRIMARY KEY,
    title      TEXT NOT NULL CHECK (length(title) BETWEEN 1 AND 120),
    starts_on  TEXT NOT NULL,
    ends_on    TEXT CHECK (ends_on IS NULL OR ends_on >= starts_on),
    kind       TEXT NOT NULL CHECK (kind IN ('league', 'external', 'community')),
    location   TEXT CHECK (location IS NULL OR length(location) <= 120),
    url        TEXT,
    created_at TEXT NOT NULL
);

CREATE INDEX calendar_events_by_day ON calendar_events (starts_on);
