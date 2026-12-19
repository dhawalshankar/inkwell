-- Season 4 stakeholders (season-4.md §3). Rights stay with team_managers and
-- the deputy grants of the roster schema; nothing here grants any.

-- People a team names to watch its tables as nonplaying observers who are
-- neither on its roster nor its manager: off-roster deputies and other staff.
-- A designation is never edited: changing it revokes the row and adds a new
-- one. An account serves one team per season (store.DesignateStaff also
-- refuses managers and deputies of other teams). account_id is NULL only
-- once the account is deleted; such rows are history, never observers.
CREATE TABLE team_staff (
    id            INTEGER PRIMARY KEY,
    season_id     INTEGER NOT NULL,
    team_id       INTEGER NOT NULL,
    account_id    INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    role          TEXT NOT NULL CHECK (role IN ('staff', 'deputy')),
    -- Shown in rooms and overlays instead of the account's email.
    display_name  TEXT NOT NULL CHECK (display_name <> '' AND display_name = trim(display_name) AND length(display_name) <= 60),
    designated_at TEXT NOT NULL,
    designated_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    revoked_at    TEXT CHECK (revoked_at IS NULL OR revoked_at >= designated_at),
    revoked_by    INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    FOREIGN KEY (season_id, team_id) REFERENCES season_teams(season_id, team_id)
);
CREATE UNIQUE INDEX team_staff_one_team ON team_staff(season_id, account_id) WHERE revoked_at IS NULL AND account_id IS NOT NULL;
CREATE INDEX team_staff_by_team ON team_staff(season_id, team_id) WHERE revoked_at IS NULL;

-- A league admin confirming a duel result for a team (§3: only as an
-- exception, with a reason). Written in the transaction that appends the
-- room's confirm event, which it names, so neither exists without the other.
-- Kept for the audit trail: no ON DELETE action on the match or its events.
CREATE TABLE duel_admin_confirmations (
    id           INTEGER PRIMARY KEY,
    match_id     INTEGER NOT NULL,
    event_seq    INTEGER NOT NULL,
    team_id      INTEGER NOT NULL REFERENCES teams(id),
    revision     INTEGER NOT NULL CHECK (revision >= 1),
    account_id   INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    reason       TEXT NOT NULL CHECK (reason <> '' AND reason = trim(reason) AND length(reason) <= 1000),
    confirmed_at TEXT NOT NULL,
    UNIQUE (match_id, event_seq),
    UNIQUE (match_id, team_id, revision),
    FOREIGN KEY (match_id, event_seq) REFERENCES room_events(match_id, seq)
);
