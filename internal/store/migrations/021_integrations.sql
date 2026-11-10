-- Integrations an admin sets up in /admin/integrationen rather than in the
-- env file: the SMTP server, the Discord webhooks and the Twitch app. A row
-- overrides the env file's values; without one, those apply. value is JSON
-- without secrets; secret is a JSON object of the secrets (passwords, webhook
-- URLs), sealed with INKWELL_SECRET_KEY (internal/secretbox, the key as AAD).
CREATE TABLE settings (
    key        TEXT PRIMARY KEY CHECK (key IN ('mail', 'discord', 'twitch')),
    value      TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(value)),
    secret     BLOB,
    updated_at TEXT NOT NULL,
    updated_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL
) WITHOUT ROWID;

-- A streamer's own Twitch channel, connected by the streamer through OAuth,
-- for the title, commercial and raid buttons on streams on channel 'own'.
-- Tokens sealed like twitch_channels', with 'streamer:<id>' as AAD.
CREATE TABLE streamer_twitch (
    streamer_id    INTEGER PRIMARY KEY REFERENCES streamers(id) ON DELETE CASCADE,
    broadcaster_id TEXT NOT NULL,
    login          TEXT NOT NULL,
    tokens         BLOB NOT NULL,
    expires_at     TEXT NOT NULL,
    connected_at   TEXT NOT NULL
);

-- OAuth states now also start a streamer's own connect (channel 'own' with
-- the streamer). States live ten minutes, so the old ones are dropped.
DROP TABLE twitch_oauth_states;
CREATE TABLE twitch_oauth_states (
    state_hash  BLOB PRIMARY KEY,
    channel     TEXT NOT NULL CHECK (channel IN ('ltd1', 'ltd2', 'own')),
    streamer_id INTEGER REFERENCES streamers(id) ON DELETE CASCADE,
    account_id  INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    expires_at  TEXT NOT NULL,
    CHECK ((channel = 'own') = (streamer_id IS NOT NULL))
) WITHOUT ROWID;
