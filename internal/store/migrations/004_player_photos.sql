-- Player photos in the admin (Phase 2 step 3). Set when an admin uploads or
-- removes a player's photo: from then on the importer leaves image_path (and
-- the consent that goes with it) alone, so a photo removed at a player's
-- request doesn't come back with the next import run.
ALTER TABLE players ADD COLUMN image_set_at TEXT;
