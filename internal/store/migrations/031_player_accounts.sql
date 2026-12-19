-- Which account is a player's own, as an admin verified it. Operational
-- roster grants (team_deputies) count only for an account linked to their
-- player here; team_staff observers need no link. Migrations run by
-- position and 030 is reserved, so this must not ship before 030 exists.
--
-- A player has at most one account and an account at most one player. A link
-- is never edited: revoking sets revoked_at, and a new link is a new row.
-- account_id is NULL only once the account is deleted; such rows are history.
CREATE TABLE player_accounts (
    id          INTEGER PRIMARY KEY,
    player_id   INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    account_id  INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    reason      TEXT NOT NULL CHECK (reason <> '' AND reason = trim(reason) AND length(reason) <= 500),
    verified_at TEXT NOT NULL,
    verified_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    revoked_at  TEXT CHECK (revoked_at IS NULL OR revoked_at >= verified_at),
    revoked_by  INTEGER REFERENCES accounts(id) ON DELETE SET NULL
);
CREATE UNIQUE INDEX player_accounts_one_account ON player_accounts(player_id) WHERE revoked_at IS NULL AND account_id IS NOT NULL;
CREATE UNIQUE INDEX player_accounts_one_player ON player_accounts(account_id) WHERE revoked_at IS NULL AND account_id IS NOT NULL;
