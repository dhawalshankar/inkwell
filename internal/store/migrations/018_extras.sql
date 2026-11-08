-- Phase 6 steps 3 and 5: Set Champs, contests, sponsors and recruit links.

-- A store's Set Championship. Results are entered or pasted by admins; only
-- the top 8 are kept, under the names the event published.
CREATE TABLE set_champs_events (
    id           INTEGER PRIMARY KEY,
    set_number   INTEGER NOT NULL CHECK (set_number > 0),
    name         TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    store_name   TEXT,
    city         TEXT,
    country      TEXT NOT NULL DEFAULT 'DE',
    region       TEXT,
    event_date   TEXT NOT NULL, -- YYYY-MM-DD
    player_count INTEGER CHECK (player_count IS NULL OR player_count >= 0),
    top_cut_size INTEGER CHECK (top_cut_size IS NULL OR top_cut_size >= 0),
    event_url    TEXT,
    -- The event's id where it came from (the play hub), for re-imports.
    source_id    TEXT UNIQUE,
    created_at   TEXT NOT NULL,
    updated_at   TEXT
);

CREATE INDEX set_champs_events_by_set ON set_champs_events (set_number, event_date);

CREATE TABLE set_champs_top8 (
    event_id    INTEGER NOT NULL REFERENCES set_champs_events(id) ON DELETE CASCADE,
    place       INTEGER NOT NULL CHECK (place BETWEEN 1 AND 8),
    player_name TEXT NOT NULL CHECK (length(player_name) BETWEEN 1 AND 100),
    gamertag    TEXT CHECK (gamertag IS NULL OR length(gamertag) <= 100),
    wins        INTEGER CHECK (wins IS NULL OR wins >= 0),
    losses      INTEGER CHECK (losses IS NULL OR losses >= 0),
    draws       INTEGER CHECK (draws IS NULL OR draws >= 0),
    PRIMARY KEY (event_id, place)
) WITHOUT ROWID;

-- Ranking points per top-8 place.
CREATE TABLE set_champs_points (
    place  INTEGER PRIMARY KEY CHECK (place BETWEEN 1 AND 8),
    points INTEGER NOT NULL CHECK (points BETWEEN 0 AND 1000)
);

INSERT INTO set_champs_points (place, points) VALUES (1, 10), (2, 7), (3, 5), (4, 5), (5, 3), (6, 3), (7, 3), (8, 3);

-- Giveaways (/gewinnspiel). Entrants leave a name and an email; winners get a
-- link to a shipping form whose address is sealed with INKWELL_SECRET_KEY
-- (additional data: the entry) and deleted once the prize is sent.
CREATE TABLE contests (
    id             INTEGER PRIMARY KEY,
    slug           TEXT NOT NULL UNIQUE,
    title          TEXT NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    description    TEXT NOT NULL DEFAULT '', -- Markdown
    prize          TEXT,
    question       TEXT,
    -- If set, only entries with this answer (case and spaces aside) are drawn.
    correct_answer TEXT,
    winners        INTEGER NOT NULL DEFAULT 1 CHECK (winners BETWEEN 1 AND 100),
    starts_at      TEXT NOT NULL,
    ends_at        TEXT NOT NULL CHECK (ends_at > starts_at),
    published      INTEGER NOT NULL DEFAULT 0,
    drawn_at       TEXT,
    created_at     TEXT NOT NULL,
    updated_at     TEXT
);

CREATE TABLE contest_entries (
    id              INTEGER PRIMARY KEY,
    contest_id      INTEGER NOT NULL REFERENCES contests(id) ON DELETE CASCADE,
    name            TEXT NOT NULL,
    email           TEXT NOT NULL,
    answer          TEXT,
    created_at      TEXT NOT NULL,
    disqualified_at TEXT,
    won_at          TEXT,
    notified_at     TEXT,
    ship_token_hash BLOB UNIQUE,
    address         BLOB,
    address_at      TEXT,
    shipped_at      TEXT,
    UNIQUE (contest_id, email)
);

CREATE INDEX contest_entries_winners ON contest_entries (contest_id, won_at);

-- The league's sponsors (/sponsoren). Logos under uploads/sponsors.
CREATE TABLE sponsors (
    id          INTEGER PRIMARY KEY,
    slug        TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    tier        TEXT NOT NULL DEFAULT 'partner' CHECK (tier IN ('main', 'gold', 'silver', 'partner')),
    tagline     TEXT,
    description TEXT NOT NULL DEFAULT '', -- Markdown
    url         TEXT,
    logo_path   TEXT,
    position    INTEGER NOT NULL DEFAULT 0,
    active      INTEGER NOT NULL DEFAULT 1,
    created_at  TEXT NOT NULL,
    updated_at  TEXT
);

-- The intro above the sponsor list, kept in /admin/seiten.
INSERT INTO pages (slug, title) VALUES ('sponsoren', 'Sponsoren');

-- Recruit links (/r#<token>): an admin hands one out to find judges or
-- streamers; whoever follows it applies, and the admin invites them or not.
-- Accounts still exist only by invite. Only the token's SHA-256 is kept.
CREATE TABLE recruit_links (
    id         INTEGER PRIMARY KEY,
    token_hash BLOB NOT NULL UNIQUE,
    kind       TEXT NOT NULL CHECK (kind IN ('judge', 'streamer')),
    label      TEXT NOT NULL CHECK (length(label) BETWEEN 1 AND 100),
    max_uses   INTEGER CHECK (max_uses IS NULL OR max_uses > 0),
    uses       INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    created_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    expires_at TEXT NOT NULL,
    revoked_at TEXT
);

CREATE TABLE recruit_applications (
    id            INTEGER PRIMARY KEY,
    link_id       INTEGER REFERENCES recruit_links(id) ON DELETE SET NULL,
    kind          TEXT NOT NULL CHECK (kind IN ('judge', 'streamer')),
    name          TEXT NOT NULL,
    email         TEXT NOT NULL,
    discord       TEXT NOT NULL,
    stream_url    TEXT,
    message       TEXT,
    judge_test_id INTEGER REFERENCES judge_tests(id) ON DELETE SET NULL,
    created_at    TEXT NOT NULL,
    status        TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'invited', 'declined')),
    handled_at    TEXT,
    handled_by    INTEGER REFERENCES accounts(id) ON DELETE SET NULL
);
