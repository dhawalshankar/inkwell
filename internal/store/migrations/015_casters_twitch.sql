-- Phase 5 steps 2 and 3: caster briefing links and the league's Twitch channels.

-- A read-only briefing link for one match (/caster#<token>), made by the
-- match's streamer or an admin. Only the token's SHA-256 is kept.
CREATE TABLE caster_links (
    id         INTEGER PRIMARY KEY,
    match_id   INTEGER NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    token_hash BLOB NOT NULL UNIQUE,
    label      TEXT CHECK (label IS NULL OR length(label) <= 100),
    created_at TEXT NOT NULL,
    created_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    expires_at TEXT NOT NULL
);

CREATE INDEX caster_links_by_match ON caster_links (match_id);

-- An admin connects ltd1/ltd2 through Twitch OAuth. The tokens are sealed with
-- AES-256-GCM under INKWELL_SECRET_KEY (additional data: the channel).
CREATE TABLE twitch_channels (
    channel          TEXT PRIMARY KEY CHECK (channel IN ('ltd1', 'ltd2')),
    broadcaster_id   TEXT NOT NULL,
    login            TEXT NOT NULL,
    tokens           BLOB NOT NULL,
    expires_at       TEXT NOT NULL,
    connected_at     TEXT NOT NULL,
    connected_by     INTEGER REFERENCES accounts(id) ON DELETE SET NULL
) WITHOUT ROWID;

-- The OAuth state between the redirect to Twitch and the callback (10 minutes).
CREATE TABLE twitch_oauth_states (
    state_hash BLOB PRIMARY KEY,
    channel    TEXT NOT NULL CHECK (channel IN ('ltd1', 'ltd2')),
    account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    expires_at TEXT NOT NULL
) WITHOUT ROWID;
