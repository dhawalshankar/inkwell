-- Card data, synced from Lorcast by internal/cards. One row per printing: a card
-- reprinted in a later set has a row for each set.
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

-- The skeleton's decks become submissions: a team's decks for one match, in the
-- order submitted (slot, the original's slotIndex), each played by its player.
-- pairings.deck_a/deck_b still say which deck sat at which table. The list text is
-- what was submitted and stays the source of truth; it is parsed when read, so a
-- deck entered before its cards were synced resolves once they are.
-- Renaming carries the pairings' foreign keys along (SQLite >= 3.26).
ALTER TABLE decks RENAME TO deck_submissions;
ALTER TABLE deck_submissions ADD COLUMN match_id INTEGER REFERENCES matches(id) ON DELETE CASCADE;
ALTER TABLE deck_submissions ADD COLUMN team_id INTEGER REFERENCES teams(id);
ALTER TABLE deck_submissions ADD COLUMN slot INTEGER CHECK (slot >= 1);
ALTER TABLE deck_submissions ADD COLUMN name TEXT;
ALTER TABLE deck_submissions ADD COLUMN submitted_at TEXT;
ALTER TABLE deck_submissions ADD COLUMN source_id TEXT;
CREATE UNIQUE INDEX deck_submissions_source ON deck_submissions (source_id);
CREATE UNIQUE INDEX deck_submissions_slot ON deck_submissions (match_id, team_id, slot);
CREATE INDEX deck_submissions_by_player ON deck_submissions (player_id);

-- A skeleton deck belongs to the first match whose pairings use it, on that side,
-- with its table as the slot.
WITH used AS (
    SELECT p.deck_a AS deck, p.match_id, m.team_a AS team, p.table_no
    FROM pairings p JOIN matches m ON m.id = p.match_id WHERE p.deck_a IS NOT NULL
    UNION ALL
    SELECT p.deck_b, p.match_id, m.team_b, p.table_no
    FROM pairings p JOIN matches m ON m.id = p.match_id WHERE p.deck_b IS NOT NULL
), first_use AS (
    SELECT deck, match_id, team, table_no,
           ROW_NUMBER() OVER (PARTITION BY deck ORDER BY match_id, table_no) AS n
    FROM used
)
UPDATE deck_submissions SET match_id = f.match_id, team_id = f.team, slot = f.table_no
FROM first_use f WHERE f.deck = deck_submissions.id AND f.n = 1;

-- Unix time of the last card sync; the sync runs again once it is a day old.
INSERT INTO meta (key, value) VALUES ('cards_synced_at', 0);
