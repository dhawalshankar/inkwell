-- Background jobs (internal/jobs): one row per run, kept 90 days, so admins
-- see when each job last ran and how it went, and a daily job that already ran
-- today doesn't run again after a restart. status 'running' left behind by a
-- restart is marked 'error' when the scheduler starts.
CREATE TABLE job_runs (
    id           INTEGER PRIMARY KEY,
    job          TEXT NOT NULL CHECK (job <> ''),
    started_at   TEXT NOT NULL,
    finished_at  TEXT,
    status       TEXT NOT NULL CHECK (status IN ('running', 'ok', 'error')),
    error        TEXT,
    detail       TEXT,
    -- Set when an admin started the run by hand.
    triggered_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    CHECK ((status = 'running') = (finished_at IS NULL))
);

CREATE INDEX job_runs_by_job ON job_runs (job, started_at);

-- What internal/notify sent (mail, Discord) and the Twitch titles the jobs
-- set, so nothing goes out twice. key names the event and the recipient, e.g.
-- 'proposal.created:12:account:7'; no address is stored. 'skipped': not sent
-- on purpose (the channel was off, or the event predates the first run).
CREATE TABLE notifications_sent (
    key        TEXT PRIMARY KEY,
    channel    TEXT NOT NULL CHECK (channel IN ('mail', 'discord', 'twitch')),
    status     TEXT NOT NULL CHECK (status IN ('sent', 'error', 'skipped')),
    attempts   INTEGER NOT NULL DEFAULT 1 CHECK (attempts >= 1),
    error      TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
) WITHOUT ROWID;
