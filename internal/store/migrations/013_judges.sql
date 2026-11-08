-- Phase 5 step 1: judges. A judge says when they can judge, claims matches
-- (matches.judge_id), and may leave a shipping address for the judge kit (kit_addresses, which
-- streamers use too).
-- Candidates take the judge test through a link.

CREATE TABLE judge_slots (
    id         INTEGER PRIMARY KEY,
    account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    starts_at  TEXT NOT NULL,
    ends_at    TEXT NOT NULL CHECK (ends_at > starts_at),
    note       TEXT CHECK (note IS NULL OR length(note) <= 200),
    created_at TEXT NOT NULL
);

CREATE INDEX judge_slots_by_account ON judge_slots (account_id, starts_at);

-- A judge's or streamer's shipping address for the kit the league sends them.
-- address is the JSON address sealed with AES-256-GCM under INKWELL_SECRET_KEY
-- (nonce first, the account id as additional data). It goes once the kit is
-- shipped, or when its owner deletes it.
CREATE TABLE kit_addresses (
    account_id INTEGER PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    address    BLOB,
    updated_at TEXT,
    shipped_at TEXT
);

-- options and correct are JSON arrays: the option texts and the indices of
-- the correct ones.
CREATE TABLE judge_questions (
    id         INTEGER PRIMARY KEY,
    prompt     TEXT NOT NULL CHECK (length(prompt) BETWEEN 1 AND 1000),
    options    TEXT NOT NULL CHECK (json_type(options) = 'array'),
    correct    TEXT NOT NULL CHECK (json_type(correct) = 'array' AND json_array_length(correct) >= 1),
    points     INTEGER NOT NULL CHECK (points BETWEEN 1 AND 100),
    active     INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL
);

-- One test link for a candidate. questions is the snapshot of the active
-- questions when it was made ([{prompt, options, correct, points}]), so later
-- edits don't change a test that went out; answers holds the chosen indices
-- per question (null: unanswered). Only the token's SHA-256 is kept.
CREATE TABLE judge_tests (
    id           INTEGER PRIMARY KEY,
    token_hash   BLOB NOT NULL UNIQUE,
    name         TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    email        TEXT,
    questions    TEXT NOT NULL CHECK (json_type(questions) = 'array'),
    max_score    INTEGER NOT NULL CHECK (max_score > 0),
    pass_percent INTEGER NOT NULL CHECK (pass_percent BETWEEN 1 AND 100),
    created_at   TEXT NOT NULL,
    created_by   INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    expires_at   TEXT NOT NULL,
    submitted_at TEXT,
    answers      TEXT CHECK (answers IS NULL OR json_type(answers) = 'array'),
    score        INTEGER,
    CHECK ((submitted_at IS NULL) = (score IS NULL) AND (submitted_at IS NULL) = (answers IS NULL))
);
