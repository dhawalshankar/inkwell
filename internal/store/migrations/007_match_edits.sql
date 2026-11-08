-- Set when an admin changes a match (schedule, result, publishing), like
-- 006's markers: an import run then keeps the match with its tables, games and
-- decks as the admin left them.
ALTER TABLE matches ADD COLUMN edited_at TEXT;
