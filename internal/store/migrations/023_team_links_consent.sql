-- Teams' own links, as on the original's team pages, kept by the team's
-- managers and admins. Shown only once the team has agreed (below).
ALTER TABLE teams ADD COLUMN homepage TEXT;
ALTER TABLE teams ADD COLUMN instagram TEXT;
ALTER TABLE teams ADD COLUMN twitch TEXT;
ALTER TABLE teams ADD COLUMN youtube TEXT;
ALTER TABLE teams ADD COLUMN twitter_x TEXT;

-- Consent to publish personal data on Inkwell (Sebastian, 2026-12-18). Until a
-- team's manager agrees, the team's links and its players' photos are stored
-- but not shown; until a streamer agrees, their photo, bio and links aren't.
-- Results, names and decklists are always public. Withdrawing clears both
-- columns. Imported rows arrive without consent.
ALTER TABLE teams ADD COLUMN publish_consent_at TEXT;
ALTER TABLE teams ADD COLUMN publish_consent_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL;
ALTER TABLE streamers ADD COLUMN publish_consent_at TEXT;
ALTER TABLE streamers ADD COLUMN publish_consent_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL;

-- A tournament taken over from the original (the season-3 qualifier). Its
-- participants and pairings are replaced as a whole on every import, so they
-- need no source ids of their own.
ALTER TABLE tournaments ADD COLUMN source_id TEXT;
CREATE UNIQUE INDEX tournaments_source_id ON tournaments(source_id) WHERE source_id IS NOT NULL;

-- Whether a photo is public depends on the team of the player's latest roster.
CREATE INDEX rosters_by_player ON rosters(player_id);
