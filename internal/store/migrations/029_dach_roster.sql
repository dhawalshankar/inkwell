-- Season 4 rosters (season-4.md §2, Ligakonzept 2027 §§2, 9). 028 is reserved
-- for another change; migrations run by position, so this must not ship
-- before 028 exists.
--
-- The legacy rosters table (one team per player and season) stays as it is
-- for Saison 1–3. dach2027 seasons keep their rosters here instead, as dated
-- memberships, because a player may change teams during the season and
-- earlier lineups must keep naming the team they played for.

-- §2: DACH teams; all three countries count the same. NULL for teams that
-- haven't said, which keeps them from being ready for a dach2027 season.
ALTER TABLE teams ADD COLUMN country TEXT CHECK (country IS NULL OR country IN ('DE', 'AT', 'CH'));

-- §2 minimum age 13: an account attests it for the player. No birth date is
-- kept. Attested once per player, not per season.
CREATE TABLE player_attestations (
    player_id   INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    kind        TEXT NOT NULL CHECK (kind IN ('min_age_13')),
    attested_at TEXT NOT NULL,
    attested_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    PRIMARY KEY (player_id, kind)
) WITHOUT ROWID;

-- §9: a player's stint on a team's roster in a season. kind: 'initial' joined
-- before the first matchday window, 'addition' and 'transfer' after it (both
-- count against the team's two additions). effective_matchday is the first
-- fixture slot the player may play: 0 before matchday 1, a matchday number,
-- or the slot after the last matchday for the finals; NULL until an admin
-- rules on a change the concept leaves open (ruling says how). A stint is
-- never deleted: leaving sets left_at.
CREATE TABLE roster_memberships (
    id                 INTEGER PRIMARY KEY,
    season_id          INTEGER NOT NULL,
    team_id            INTEGER NOT NULL,
    player_id          INTEGER NOT NULL REFERENCES players(id),
    kind               TEXT NOT NULL CHECK (kind IN ('initial', 'addition', 'transfer')),
    joined_at          TEXT NOT NULL,
    effective_matchday INTEGER CHECK (effective_matchday >= 0),
    ruling             TEXT,
    ruled_by           INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    left_at            TEXT CHECK (left_at IS NULL OR left_at >= joined_at),
    -- The stint a transfer ended on the other team.
    transfer_from      INTEGER REFERENCES roster_memberships(id),
    created_by         INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    left_by            INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    FOREIGN KEY (season_id, team_id) REFERENCES season_teams(season_id, team_id)
);
CREATE UNIQUE INDEX roster_memberships_one_team ON roster_memberships(season_id, player_id) WHERE left_at IS NULL;
CREATE INDEX roster_memberships_by_team ON roster_memberships(season_id, team_id);

-- §9 deputies: a roster player whose account stands in for the manager in
-- the duties listed in permissions (roster.Permissions). A grant is never
-- edited: changing it revokes the row and adds a new one, so the history
-- stays, also past a deleted account (account_id NULL). It lapses with the
-- player's membership. A grant counts only while the account is the one an
-- admin verified as the player's own (player_accounts, migration 031).
CREATE TABLE team_deputies (
    id          INTEGER PRIMARY KEY,
    season_id   INTEGER NOT NULL,
    team_id     INTEGER NOT NULL,
    account_id  INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    player_id   INTEGER NOT NULL REFERENCES players(id),
    permissions TEXT NOT NULL CHECK (json_type(permissions) = 'array'),
    granted_at  TEXT NOT NULL,
    granted_by  INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    revoked_at  TEXT CHECK (revoked_at IS NULL OR revoked_at >= granted_at),
    revoked_by  INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    FOREIGN KEY (season_id, team_id) REFERENCES season_teams(season_id, team_id)
);
CREATE UNIQUE INDEX team_deputies_one_grant ON team_deputies(season_id, team_id, account_id) WHERE revoked_at IS NULL AND account_id IS NOT NULL;
CREATE INDEX team_deputies_by_account ON team_deputies(account_id) WHERE revoked_at IS NULL;
