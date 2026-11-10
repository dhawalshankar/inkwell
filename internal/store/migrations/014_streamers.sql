-- Phase 5 step 3: streamers. A streamer profile is public (/streamer-team);
-- imported profiles have no account until an admin links one. A streamed
-- match has one streams row, which replaces matches.streamer_id (an account
-- id that nothing but the admin's spielplan ever set).

CREATE TABLE streamers (
    id          INTEGER PRIMARY KEY,
    account_id  INTEGER UNIQUE REFERENCES accounts(id) ON DELETE SET NULL,
    source_id   TEXT UNIQUE,
    slug        TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    bio         TEXT CHECK (bio IS NULL OR length(bio) <= 1000),
    photo_path  TEXT,
    twitch      TEXT,
    youtube     TEXT,
    instagram   TEXT,
    twitter_x   TEXT,
    facebook    TEXT,
    stream_url  TEXT,
    -- Never public.
    discord     TEXT,
    public      INTEGER NOT NULL DEFAULT 1,
    -- SHA-256 of the secret in the streamer's OBS overlay URLs.
    overlay_hash BLOB UNIQUE,
    -- The match the overlays show; NULL: the streamer's next or running match.
    active_match_id INTEGER REFERENCES matches(id) ON DELETE SET NULL,
    created_at  TEXT NOT NULL,
    edited_at   TEXT
);

CREATE TABLE streamer_slots (
    id          INTEGER PRIMARY KEY,
    streamer_id INTEGER NOT NULL REFERENCES streamers(id) ON DELETE CASCADE,
    starts_at   TEXT NOT NULL,
    ends_at     TEXT NOT NULL CHECK (ends_at > starts_at),
    note        TEXT CHECK (note IS NULL OR length(note) <= 200),
    created_at  TEXT NOT NULL
);

CREATE INDEX streamer_slots_by_streamer ON streamer_slots (streamer_id, starts_at);

-- Only the steps ticked by hand (by the streamer, or by an admin for the
-- call with the league); the others follow from the profile.
CREATE TABLE streamer_onboarding (
    streamer_id INTEGER NOT NULL REFERENCES streamers(id) ON DELETE CASCADE,
    step        TEXT NOT NULL,
    done_at     TEXT NOT NULL,
    done_by     INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    PRIMARY KEY (streamer_id, step)
) WITHOUT ROWID;

-- channel: the league's channels ltd1/ltd2, or the streamer's own. The stats
-- are what the streamer reports after the stream (all NULL until then).
CREATE TABLE streams (
    match_id     INTEGER PRIMARY KEY REFERENCES matches(id) ON DELETE CASCADE,
    streamer_id  INTEGER NOT NULL REFERENCES streamers(id),
    co_streamer  TEXT CHECK (co_streamer IS NULL OR length(co_streamer) <= 100),
    channel      TEXT CHECK (channel IN ('ltd1', 'ltd2', 'own')),
    source_id    TEXT UNIQUE,
    claimed_at   TEXT NOT NULL,
    stats_at     TEXT,
    started_at   TEXT,
    ended_at     TEXT,
    peak_viewers INTEGER CHECK (peak_viewers >= 0),
    unique_viewers INTEGER CHECK (unique_viewers >= 0),
    unique_chatters INTEGER CHECK (unique_chatters >= 0),
    live_views   INTEGER CHECK (live_views >= 0),
    followers    INTEGER CHECK (followers >= 0),
    subs         INTEGER CHECK (subs >= 0),
    CHECK (ended_at IS NULL OR started_at IS NULL OR ended_at > started_at)
);

CREATE INDEX streams_by_streamer ON streams (streamer_id);

-- Compensation per stream on a league channel with reported stats, in cents.
ALTER TABLE seasons ADD COLUMN stream_rate_cents INTEGER NOT NULL DEFAULT 0 CHECK (stream_rate_cents >= 0);

-- What the league paid a streamer for a season (status set by admins).
CREATE TABLE streamer_payouts (
    streamer_id INTEGER NOT NULL REFERENCES streamers(id) ON DELETE CASCADE,
    season_id   INTEGER NOT NULL REFERENCES seasons(id) ON DELETE CASCADE,
    paid_cents  INTEGER NOT NULL CHECK (paid_cents >= 0),
    paid_at     TEXT NOT NULL,
    note        TEXT CHECK (note IS NULL OR length(note) <= 200),
    PRIMARY KEY (streamer_id, season_id)
) WITHOUT ROWID;

-- The live lore counters the overlay shows (two players, 0-20), per stream.
CREATE TABLE stream_lore (
    match_id   INTEGER NOT NULL REFERENCES streams(match_id) ON DELETE CASCADE,
    table_no   INTEGER NOT NULL CHECK (table_no >= 1),
    lore_a     INTEGER NOT NULL DEFAULT 0 CHECK (lore_a BETWEEN 0 AND 20),
    lore_b     INTEGER NOT NULL DEFAULT 0 CHECK (lore_b BETWEEN 0 AND 20),
    updated_at TEXT NOT NULL,
    PRIMARY KEY (match_id, table_no)
) WITHOUT ROWID;

ALTER TABLE matches DROP COLUMN streamer_id;
