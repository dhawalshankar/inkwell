-- Phase 4: the live draft room. internal/draft replays a match's room_events
-- (after its last 'reset'); the rows a room writes elsewhere (deck approval
-- below, pairings and games, matches.is_live/published) follow from them, so
-- /api/admin/reconstruct-drafts can write them again.
CREATE TABLE room_events (
    match_id   INTEGER NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    seq        INTEGER NOT NULL CHECK (seq >= 1),
    type       TEXT NOT NULL CHECK (type IN ('open', 'deck_approve', 'deck_reject', 'deck_resubmit', 'deck_override',
        'roll', 'roll_result', 'pick', 'reveal', 'seated', 'game', 'game_void', 'table_end', 'decider_open',
        'decider_seated', 'warning', 'finish', 'reset')),
    team_id    INTEGER REFERENCES teams(id),
    -- NULL for the server's own events (roll_result, reveal, seated, …).
    account_id INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    payload    TEXT NOT NULL DEFAULT '{}' CHECK (json_type(payload) = 'object'),
    created_at TEXT NOT NULL,
    PRIMARY KEY (match_id, seq)
) WITHOUT ROWID;

-- The judge's check (§3.2 (1)): at most one of approved and rejected is set;
-- replacing the deck clears both.
ALTER TABLE deck_submissions ADD COLUMN approved_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL;
ALTER TABLE deck_submissions ADD COLUMN approved_at TEXT;
ALTER TABLE deck_submissions ADD COLUMN rejected_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL;
ALTER TABLE deck_submissions ADD COLUMN rejected_at TEXT;
ALTER TABLE deck_submissions ADD COLUMN rejected_reason TEXT CHECK (rejected_reason IS NULL OR length(rejected_reason) BETWEEN 1 AND 500);
