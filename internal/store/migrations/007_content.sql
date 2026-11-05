-- Content (Phase 1 step 6): the static pages and the news posts written by hand.
-- Matchday recaps aren't stored; /api/public/news builds them from the results.

-- One row per static page; the routes are fixed in the frontend, so the rows are
-- created here and only their text changes. An empty body shows as "follows soon".
CREATE TABLE pages (
    slug TEXT PRIMARY KEY CHECK (slug GLOB '[a-z]*' AND slug NOT GLOB '*[^a-z0-9-]*'),
    title TEXT NOT NULL CHECK (title <> ''),
    body TEXT NOT NULL DEFAULT '', -- Markdown
    updated_at TEXT,
    updated_by INTEGER -- accounts.id once accounts exist (008)
);

INSERT INTO pages (slug, title) VALUES
    ('regelwerk', 'Regelwerk'),
    ('mitmachen', 'Mitmachen'),
    ('ueber-uns', 'Über uns'),
    ('partner', 'Partner'),
    ('mediakit', 'Mediakit'),
    ('impressum', 'Impressum'),
    ('datenschutz', 'Datenschutz');

-- A post is public once published_at is set and reached.
CREATE TABLE news (
    id INTEGER PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE CHECK (slug GLOB '[a-z0-9]*' AND slug NOT GLOB '*[^a-z0-9-]*'),
    title TEXT NOT NULL CHECK (title <> ''),
    body TEXT NOT NULL DEFAULT '', -- Markdown
    season_id INTEGER REFERENCES seasons(id),
    published_at TEXT, -- RFC 3339; NULL for a draft
    pinned INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at TEXT,
    source_id TEXT UNIQUE
);
CREATE INDEX news_published ON news (published_at);
