-- Whether the player was created for this roster entry, so that they can go
-- with it if nothing else names them. Until now every entry made its player,
-- except the imported ones.
ALTER TABLE t_roster ADD COLUMN new_player INTEGER NOT NULL DEFAULT 0;

UPDATE t_roster SET new_player = 1 WHERE player_id IN (SELECT id FROM players WHERE source_id IS NULL);
