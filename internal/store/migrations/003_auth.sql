-- Accounts and sessions (Phase 2 step 2). None of these tables are public data,
-- so writes to them don't bump meta.data_version (Store.writeAuth).

-- An account is created by an invite and has no password until the invite is
-- used (/account-signup#<token>). A disabled account can't log in and its
-- sessions are deleted.
CREATE TABLE accounts (
    id            INTEGER PRIMARY KEY,
    -- Stored lowercased and trimmed (store.NormalizeEmail), so UNIQUE is case-insensitive.
    email         TEXT NOT NULL UNIQUE CHECK (email <> '' AND email = lower(trim(email))),
    name          TEXT NOT NULL DEFAULT '',
    password_hash TEXT, -- argon2id in PHC format; NULL until the invite is used
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    password_at   TEXT,
    disabled_at   TEXT
);

-- Roles grant areas: admin (/admin), manager (/manager, the team link comes with
-- 004), judge (/judge), streamer (/streamer).
CREATE TABLE account_roles (
    account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    role       TEXT NOT NULL CHECK (role IN ('admin', 'manager', 'judge', 'streamer')),
    PRIMARY KEY (account_id, role)
) WITHOUT ROWID;

-- The cookie holds a random token; only its SHA-256 is stored, so a copy of the
-- database can't be used to log in. A session ends at expires_at, which each
-- use moves forward (idle timeout) up to a fixed maximum after created_at.
CREATE TABLE sessions (
    token_hash   BLOB PRIMARY KEY,
    account_id   INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    created_at   TEXT NOT NULL,
    last_seen_at TEXT NOT NULL,
    expires_at   TEXT NOT NULL
) WITHOUT ROWID;

CREATE INDEX sessions_by_account ON sessions (account_id);

-- One-time links: an invite (/account-signup#<token>) or a password reset
-- (/passwort-reset#<token>). Stored as SHA-256 like sessions. Using a token sets
-- used_at; a newer token of the same kind for the account replaces older ones.
CREATE TABLE tokens (
    token_hash BLOB PRIMARY KEY,
    kind       TEXT NOT NULL CHECK (kind IN ('invite', 'reset')),
    account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    used_at    TEXT,
    created_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL
) WITHOUT ROWID;

CREATE INDEX tokens_by_account ON tokens (account_id, kind);

-- Who did what, for the admin activity log (Phase 2 step 3). account_id is the
-- actor (NULL: the system or the command line); target says what was acted on.
-- Rows outlive the account, so there is no foreign key.
CREATE TABLE audit_log (
    id         INTEGER PRIMARY KEY,
    at         TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    account_id INTEGER,
    action     TEXT NOT NULL CHECK (action <> ''),
    target     TEXT,
    detail     TEXT -- JSON
);

CREATE INDEX audit_log_by_at ON audit_log (at);
