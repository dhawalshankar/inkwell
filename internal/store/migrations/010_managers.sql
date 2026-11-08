-- Team managers (Phase 3 step 1): the accounts with the manager role that look
-- after a team, and the onboarding steps a manager ticked by hand. Neither is
-- public data, so writes to them don't bump meta.data_version (Store.writeAuth).

CREATE TABLE team_managers (
    team_id    INTEGER NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    added_at   TEXT NOT NULL,
    added_by   INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    PRIMARY KEY (team_id, account_id)
) WITHOUT ROWID;

CREATE INDEX team_managers_by_account ON team_managers (account_id);

-- Only the steps a manager ticks; the others (profile, logo, roster) are
-- worked out from the team's data.
CREATE TABLE onboarding_steps (
    team_id INTEGER NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    step    TEXT NOT NULL,
    done_at TEXT NOT NULL,
    done_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    PRIMARY KEY (team_id, step)
) WITHOUT ROWID;
