-- Erasing a player on request (DSGVO, Phase 2.5 step 5). Their results stay
-- under a placeholder name; the importer leaves an erased player alone, so the
-- next import run doesn't bring the name back.
ALTER TABLE players ADD COLUMN erased_at TEXT;

-- The player an entry of the activity log is about, so erasing them scrubs
-- their entries and not those of someone with the same name. No foreign key,
-- like the rest of the log.
ALTER TABLE audit_log ADD COLUMN player_id INTEGER;
CREATE INDEX audit_log_by_player ON audit_log (player_id) WHERE player_id IS NOT NULL;
