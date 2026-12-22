-- An account erased at its owner's request (Store.EraseAccount) stays as an
-- empty row: a deleted row's id could be given to a later account, which would
-- inherit the activity log and the room events of the erased one.
ALTER TABLE accounts ADD COLUMN erased_at TEXT;

-- SHA-256 hashes (JSON array) of the names and links an erased streamer had,
-- so that an import from the original site doesn't bring them back.
ALTER TABLE streamers ADD COLUMN erased_keys TEXT;
