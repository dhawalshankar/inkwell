-- The 2027 duel room (internal/draft/dach2027.go) writes room_events too, with
-- its own types. SQLite can't widen a CHECK in place, so the table is rebuilt.
-- The triggers keep each match's events to the types of its pinned format, so
-- a legacy replay never meets a duel event and the other way round.
CREATE TABLE room_events_new (
    match_id   INTEGER NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    seq        INTEGER NOT NULL CHECK (seq >= 1),
    type       TEXT NOT NULL CHECK (type IN ('open', 'deck_approve', 'deck_reject', 'deck_resubmit', 'deck_override',
        'roll', 'roll_result', 'pick', 'reveal', 'seated', 'game', 'game_void', 'table_end', 'decider_open',
        'decider_seated', 'warning', 'finish', 'reset',
        'lineup', 'check_in', 'observer', 'seat', 'table_start', 'play_choice', 'extra_turn', 'time', 'escalate',
        'escalation_closed', 'captain', 'confirm', 'dispute', 'dispute_closed', 'no_show', 'no_show_void', 'publish', 'reopen')),
    team_id    INTEGER REFERENCES teams(id),
    account_id INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    payload    TEXT NOT NULL DEFAULT '{}' CHECK (json_type(payload) = 'object'),
    created_at TEXT NOT NULL,
    PRIMARY KEY (match_id, seq)
) WITHOUT ROWID;
INSERT INTO room_events_new SELECT match_id, seq, type, team_id, account_id, payload, created_at FROM room_events;
DROP TABLE room_events;
ALTER TABLE room_events_new RENAME TO room_events;

CREATE TRIGGER room_events_duel_types BEFORE INSERT ON room_events
WHEN (SELECT competition_format FROM matches WHERE id = NEW.match_id) = 'dach2027'
    AND NEW.type NOT IN ('open', 'lineup', 'check_in', 'observer', 'roll', 'roll_result', 'seat', 'table_start',
        'play_choice', 'game', 'game_void', 'extra_turn', 'time', 'escalate', 'escalation_closed', 'captain', 'confirm',
        'dispute', 'dispute_closed', 'no_show', 'no_show_void', 'publish', 'reopen', 'reset')
BEGIN
    SELECT RAISE(ABORT, 'room_events.type is not a dach2027 duel event');
END;

CREATE TRIGGER room_events_legacy_types BEFORE INSERT ON room_events
WHEN coalesce((SELECT competition_format FROM matches WHERE id = NEW.match_id), 'legacy') = 'legacy'
    AND NEW.type NOT IN ('open', 'deck_approve', 'deck_reject', 'deck_resubmit', 'deck_override', 'roll', 'roll_result',
        'pick', 'reveal', 'seated', 'game', 'game_void', 'table_end', 'decider_open', 'decider_seated', 'warning',
        'finish', 'reset')
BEGIN
    SELECT RAISE(ABORT, 'room_events.type is not a legacy room event');
END;

-- A match's format is pinned once its room has events: changing it would
-- replay them under the other rules.
CREATE TRIGGER matches_format_pinned_by_room BEFORE UPDATE OF competition_format ON matches
WHEN NEW.competition_format IS NOT OLD.competition_format
    AND EXISTS (SELECT 1 FROM room_events WHERE match_id = OLD.id)
BEGIN
    SELECT RAISE(ABORT, 'matches.competition_format is pinned by its room events');
END;
