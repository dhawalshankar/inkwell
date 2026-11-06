-- Admin edits the importer keeps (Phase 2.5 step 9). Set when an admin changes
-- a row: from then on an import run leaves the row as the admin left it, like
-- players.image_set_at does for photos, so admin work before the final import
-- isn't lost. season_teams.roster_edited_at covers the team's roster in that
-- season, which the importer otherwise replaces as a whole.
ALTER TABLE seasons ADD COLUMN edited_at TEXT;
ALTER TABLE teams ADD COLUMN edited_at TEXT;
ALTER TABLE players ADD COLUMN edited_at TEXT;
ALTER TABLE matchdays ADD COLUMN edited_at TEXT;
ALTER TABLE season_teams ADD COLUMN edited_at TEXT;
ALTER TABLE season_teams ADD COLUMN roster_edited_at TEXT;
