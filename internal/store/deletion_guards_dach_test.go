package store

import (
	"context"
	"errors"
	"testing"

	"inkwell/internal/elo"
)

// seedDachRevision adds a superseded (reopened) result revision of match with
// one table, as publishing and reopening leave it.
func seedDachRevision(t *testing.T, s *Store, id, match int64, revision int, pa, pb, deckA, deckB any) {
	t.Helper()
	mustExec(t, s, `INSERT INTO dach_results (id, match_id, revision, source, source_revision, digest,
			tables_a, tables_b, tables_drawn, games_a, games_b, points_a, points_b, winner, decided_by,
			published_at, superseded_at, reopen_reason)
		VALUES (?, ?, ?, 'admin', ?, 'x', 1, 0, 0, 2, 0, 3, 0, 'a', 'tables',
			'2027-02-16T22:00:00Z', '2027-02-17T10:00:00Z', 'Einspruch')`, id, match, revision, revision-1)
	mustExec(t, s, `INSERT INTO dach_result_tables (result_id, table_no, kind, status, player_a, player_b, deck_a, deck_b, games_a, games_b, outcome)
		VALUES (?, 1, 'table', 'completed', ?, ?, ?, ?, 2, 0, 'a')`, id, pa, pb, deckA, deckB)
}

// Match 1 has decks 501 (P11), 502 (P21) and a spare 503 (P12). Revision 1
// played 501 against 502, revision 2 corrected the players to P14 and P24
// without decks and was reopened: no revision is current.
func reopenedDachResultWithDecks(t *testing.T) *Store {
	t.Helper()
	s := dachResultStore(t)
	mustExec(t, s, `INSERT INTO deck_submissions (id, match_id, team_id, slot, player_id, inks, list, submitted_at) VALUES
		(501, 1, 1, 1, 11, 'amber', '4 Card 01', '2027-02-15T12:00:00Z'),
		(502, 1, 2, 1, 21, 'amber', '4 Card 01', '2027-02-15T12:00:00Z'),
		(503, 1, 1, 2, 12, 'amber', '4 Card 01', '2027-02-15T12:00:00Z')`)
	seedDachRevision(t, s, 1, 1, 1, 11, 21, 501, 502)
	seedDachRevision(t, s, 2, 1, 2, 14, 24, nil, nil)
	return s
}

func TestDeleteDeckKeepsDecksOfSupersededDachResults(t *testing.T) {
	s := reopenedDachResultWithDecks(t)
	ctx := context.Background()
	if err := s.DeleteDeck(ctx, 1, 1, 1, false, qualiNow, nil); !errors.Is(err, ErrDeckInUse) {
		t.Errorf("deck of a superseded revision: %v", err)
	}
	if err := s.DeleteDeck(ctx, 1, 2, 1, false, qualiNow, nil); !errors.Is(err, ErrDeckInUse) {
		t.Errorf("team B's deck of a superseded revision: %v", err)
	}
	if err := s.DeleteDeck(ctx, 1, 1, 2, false, qualiNow, nil); err != nil {
		t.Errorf("spare deck: %v", err)
	}
}

func TestDeletePlayerKeepsPlayersOfDachResults(t *testing.T) {
	s := reopenedDachResultWithDecks(t)
	ctx := context.Background()
	mustExec(t, s, "DELETE FROM rosters WHERE player_id IN (14, 24)")
	for _, id := range []int64{14, 24} {
		if err := s.DeletePlayer(ctx, id, nil); !errors.Is(err, ErrPlayerInUse) {
			t.Errorf("player %d of a reopened result: %v", id, err)
		}
	}
	if err := s.DeletePlayer(ctx, 15, nil); err != nil {
		t.Errorf("player who never played: %v", err)
	}
}

func TestDeletePlayerKeepsPlayersOfQualifierCaptures(t *testing.T) {
	s := qualifierRatingStore(t)
	ctx := context.Background()
	first := QualifierBo3Entry{Tournament: 7, Pairing: 1, Tables: []QualifierBo3Table{
		qt(1, elo.StatusCompleted, 11, 21, 2, 1, elo.OutcomeA),
	}}
	if _, _, err := s.SubmitQualifierBo3s(ctx, first, nil, qualiNow); err != nil {
		t.Fatal(err)
	}
	correction := QualifierBo3Entry{Tournament: 7, Pairing: 1, BaseRevision: 1, Reason: "Falsche Spieler", Tables: []QualifierBo3Table{
		qt(1, elo.StatusCompleted, 12, 22, 2, 1, elo.OutcomeA),
	}}
	if _, _, err := s.SubmitQualifierBo3s(ctx, correction, nil, qualiNow); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{11, 21, 12, 22} {
		if err := s.DeletePlayer(ctx, id, nil); !errors.Is(err, ErrPlayerInUse) {
			t.Errorf("captured player %d: %v", id, err)
		}
	}
	if err := s.DeletePlayer(ctx, 31, nil); err != nil {
		t.Errorf("uncaptured player: %v", err)
	}
}

func TestDeleteScheduledMatchKeepsReopenedDachResults(t *testing.T) {
	s := dachResultStore(t)
	ctx := context.Background()
	mustExec(t, s, `INSERT INTO dach_results (id, match_id, revision, source, source_revision, digest, no_show,
			tables_a, tables_b, tables_drawn, games_a, games_b, points_a, points_b, winner, decided_by,
			published_at, superseded_at, reopen_reason)
		VALUES (1, 2, 1, 'admin', 0, 'x', 'b', 4, 0, 0, 8, 0, 3, 0, 'a', 'no_show',
			'2027-02-17T22:00:00Z', '2027-02-18T10:00:00Z', 'Einspruch')`)
	mustExec(t, s, "UPDATE matches SET published = 0 WHERE id = 2")
	wantProblem(t, s.DeleteScheduledMatch(ctx, 2, nil), ProblemHasResult, "")
	if err := s.DeleteScheduledMatch(ctx, 7, nil); err != nil {
		t.Errorf("untouched match: %v", err)
	}
}

func TestDeleteKnockoutKeepsReopenedDachResultsWhateverTheFormat(t *testing.T) {
	s := dachResultStore(t)
	ctx := context.Background()
	seedDachRevision(t, s, 1, 3, 1, 11, 41, nil, nil)
	if err := s.DeleteKnockout(ctx, 3, nil); !errors.Is(err, ErrKnockoutPlayed) {
		t.Errorf("reopened knockout: %v", err)
	}
	mustExec(t, s, "UPDATE matches SET competition_format = 'legacy' WHERE id = 3")
	if err := s.DeleteKnockout(ctx, 3, nil); !errors.Is(err, ErrKnockoutPlayed) {
		t.Errorf("knockout with results outside dach2027: %v", err)
	}
}

// Players 51–55 are on no legacy roster; each has one trace DeletePlayer
// refuses but ErasePlayer accepts.
func TestDeletePlayerRefusesDachRosterAndAccountHistory(t *testing.T) {
	s := dachResultStore(t)
	ctx := context.Background()
	mustExec(t, s, `INSERT INTO players (id, slug, name) VALUES
		(51, 'p51', 'P51'), (52, 'p52', 'P52'), (53, 'p53', 'P53'), (54, 'p54', 'P54'), (55, 'p55', 'P55'), (56, 'p56', 'P56');
		INSERT INTO roster_memberships (season_id, team_id, player_id, kind, joined_at, left_at)
			VALUES (4, 1, 51, 'initial', '2027-01-01T00:00:00Z', '2027-01-10T00:00:00Z');
		INSERT INTO team_deputies (season_id, team_id, account_id, player_id, permissions, granted_at, revoked_at)
			VALUES (4, 1, NULL, 52, '["result"]', '2027-01-01T00:00:00Z', '2027-01-02T00:00:00Z');
		INSERT INTO player_accounts (player_id, account_id, reason, verified_at, revoked_at)
			VALUES (53, 100, 'Discord', '2027-01-01T00:00:00Z', '2027-01-02T00:00:00Z');
		INSERT INTO player_accounts (player_id, account_id, reason, verified_at) VALUES (54, 101, 'Discord', '2027-01-01T00:00:00Z');
		INSERT INTO player_attestations (player_id, kind, attested_at, attested_by) VALUES (55, 'min_age_13', '2027-01-01T00:00:00Z', 100)`)
	for id, want := range map[int64]error{51: ErrPlayerRostered, 52: ErrPlayerRostered, 53: ErrPlayerAccountHistory, 54: ErrPlayerAccountHistory, 55: ErrPlayerAccountHistory} {
		err := s.DeletePlayer(ctx, id, nil)
		if !errors.Is(err, want) || !errors.Is(err, ErrPlayerInUse) {
			t.Errorf("delete player %d: %v, want %v", id, err, want)
		}
		if _, err := s.ErasePlayer(ctx, id, nil); err != nil {
			t.Errorf("erase player %d: %v", id, err)
		}
	}
	if err := s.DeletePlayer(ctx, 56, nil); err != nil {
		t.Errorf("player without history: %v", err)
	}
	if _, err := s.ErasePlayer(ctx, 15, nil); !errors.Is(err, ErrPlayerUnused) {
		t.Errorf("erasing a player without history: %v", err)
	}
}

func TestDeleteScheduledDuelRefusesLiveAndOpenedRooms(t *testing.T) {
	s := dachResultStore(t)
	ctx := context.Background()
	mustExec(t, s, "UPDATE matches SET is_live = 1 WHERE id = 5")
	wantProblem(t, s.DeleteScheduledMatch(ctx, 5, nil), ProblemLive, "")

	mustExec(t, s, `INSERT INTO room_events (match_id, seq, type, created_at) VALUES (6, 1, 'open', '2027-02-24T18:00:00Z')`)
	wantProblem(t, s.DeleteScheduledMatch(ctx, 6, nil), ProblemHasRoom, "")

	mustExec(t, s, `INSERT INTO room_events (match_id, seq, type, team_id, account_id, created_at)
			VALUES (7, 1, 'confirm', 1, 102, '2027-02-24T18:00:00Z');
		INSERT INTO duel_admin_confirmations (match_id, event_seq, team_id, revision, account_id, reason, confirmed_at)
			VALUES (7, 1, 1, 1, 102, 'Manager krank', '2027-02-24T18:00:00Z')`)
	wantProblem(t, s.DeleteScheduledMatch(ctx, 7, nil), ProblemHasRoom, "")

	if err := s.DeleteScheduledMatch(ctx, 2, nil); err != nil {
		t.Errorf("untouched duel: %v", err)
	}
}

func TestDeleteScheduledLegacyMatchRefusesLiveAndOpenedRooms(t *testing.T) {
	s := scheduleStore(t)
	ctx := context.Background()
	live, err := s.CreateScheduledMatch(ctx, 1, MatchSettings{MatchdayID: 11, TeamA: 1, TeamB: 2}, nil)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := s.CreateScheduledMatch(ctx, 1, MatchSettings{MatchdayID: 11, TeamA: 3, TeamB: 4}, nil)
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, "UPDATE matches SET is_live = 1 WHERE id = ?", live)
	mustExec(t, s, "INSERT INTO room_events (match_id, seq, type, created_at) VALUES (?, 1, 'open', '2026-09-08T18:00:00Z')", opened)
	wantProblem(t, s.DeleteScheduledMatch(ctx, live, nil), ProblemLive, "")
	wantProblem(t, s.DeleteScheduledMatch(ctx, opened, nil), ProblemHasRoom, "")
	mustExec(t, s, "UPDATE matches SET is_live = 0 WHERE id = ?", live)
	if err := s.DeleteScheduledMatch(ctx, live, nil); err != nil {
		t.Errorf("match no longer live: %v", err)
	}
}
