-- Page views and the contact form's messages (Phase 2.5). Neither is public
-- data, so writes to them don't bump meta.data_version (Store.writeAuth).

-- Views per day (server time, YYYY-MM-DD) and normalised path, counted on the
-- server: no cookies, IDs, addresses or user agents. A day holds a bounded
-- number of paths; the rest are counted under '(andere)'. Rows older than 400
-- days are deleted nightly.
CREATE TABLE page_views (
    day   TEXT NOT NULL,
    path  TEXT NOT NULL,
    count INTEGER NOT NULL CHECK (count > 0),
    PRIMARY KEY (day, path)
) WITHOUT ROWID;

-- Messages from the contact form (/mitmachen), read in /admin/postfach. A
-- handled message is deleted 180 days after handling, any message after two
-- years.
CREATE TABLE contact_messages (
    id         INTEGER PRIMARY KEY,
    created_at TEXT NOT NULL,
    topic      TEXT NOT NULL CHECK (topic IN ('team', 'question', 'press', 'other')),
    name       TEXT NOT NULL CHECK (name <> '' AND length(name) <= 80),
    email      TEXT NOT NULL CHECK (email <> '' AND email = lower(trim(email))),
    team       TEXT CHECK (team <> '' AND length(team) <= 80),
    message    TEXT NOT NULL CHECK (length(message) BETWEEN 10 AND 5000),
    handled_at TEXT,
    handled_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL
);

CREATE INDEX contact_messages_by_created ON contact_messages (created_at);
CREATE INDEX contact_messages_by_handled ON contact_messages (handled_at);
