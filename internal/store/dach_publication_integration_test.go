package store

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"

	"inkwell/internal/elo"
	"inkwell/internal/league"
)

// Season 3 is legacy, season 4 dach2027. Match 30 is a played legacy match of
// season 3, 15 a match of season 4 pinned to legacy. In season 4, 10 and 11 are
// league duels of division 1, 13 the final and 14 the division 1 relegation
// duel against team 3 of division 2. Accounts: 1 admin, 2, 3 and 4 manage
// teams 1, 2 and 3.
func dachPublicationFixture(t *testing.T) *Store {
	t.Helper()
	s := openTest(t)
	mustExec(t, s, `
		INSERT INTO seasons (id, name, starts_on, is_current, competition_format) VALUES
			(3, 'Saison 3', '2026-02-01', 0, 'legacy'), (4, 'Saison 4', '2027-02-15', 1, 'dach2027');
		INSERT INTO teams (id, slug, name) VALUES (1, 'crows', 'Crows'), (2, 'badgers', 'Badgers'), (3, 'ducks', 'Ducks');
		INSERT INTO season_teams (season_id, team_id, division) VALUES
			(3, 1, 1), (3, 2, 1), (4, 1, 1), (4, 2, 1), (4, 3, 2);
		INSERT INTO accounts (id, email, name, password_hash) VALUES
			(1, 'admin@example.org', 'A', 'x'), (2, 'c1@example.org', 'C1', 'x'), (3, 'c2@example.org', 'C2', 'x'),
			(4, 'c3@example.org', 'C3', 'x');
		INSERT INTO account_roles (account_id, role) VALUES (1, 'admin'), (2, 'manager'), (3, 'manager'), (4, 'manager');
		INSERT INTO team_managers (team_id, account_id, added_at) VALUES
			(1, 2, '2027-01-01T00:00:00Z'), (2, 3, '2027-01-01T00:00:00Z'), (3, 4, '2027-01-01T00:00:00Z');
		INSERT INTO matchdays (id, season_id, no) VALUES (31, 3, 1), (41, 4, 1), (42, 4, 2);
		INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b, scheduled_at) VALUES
			(30, 3, 31, 'regular', 1, 2, '2026-03-01T18:00:00Z'),
			(10, 4, 41, 'regular', 1, 2, '2027-03-01T18:00:00Z'),
			(11, 4, 42, 'regular', 2, 1, '2027-03-20T18:00:00Z'),
			(13, 4, NULL, 'final', 1, 2, '2027-11-28T18:00:00Z'),
			(14, 4, NULL, 'div1_relegation', 1, 3, '2027-02-07T18:00:00Z');
		INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b, scheduled_at, competition_format) VALUES
			(15, 4, 42, 'regular', 1, 2, '2027-03-21T18:00:00Z', 'legacy');`)
	for id := 1; id <= 12; id++ {
		mustExec(t, s, "INSERT INTO players (id, slug, name) VALUES (?, ?, ?)", id, fmt.Sprintf("pl%d", id), fmt.Sprintf("Player %d", id))
		team := 1 + (id-1)/4
		mustExec(t, s, "INSERT INTO rosters (season_id, player_id, team_id) VALUES (4, ?, ?)", id, team)
		if team < 3 {
			mustExec(t, s, "INSERT INTO rosters (season_id, player_id, team_id) VALUES (3, ?, ?)", id, team)
		}
	}
	mustExec(t, s, `
		INSERT INTO pairings (match_id, table_no, player_a, player_b) VALUES (30, 1, 1, 5), (30, 2, 2, 6);
		INSERT INTO games (match_id, table_no, game_no, winner, recorded_at) VALUES
			(30, 1, 1, 'a', '2026-03-01T18:10:00Z'), (30, 1, 2, 'a', '2026-03-01T18:40:00Z'),
			(30, 2, 1, 'b', '2026-03-01T18:10:00Z'), (30, 2, 2, 'b', '2026-03-01T18:40:00Z');
		UPDATE matches SET has_result = 1, published = 1, score_a = 1, score_b = 1 WHERE id = 30;`)
	return s
}

// dachTbl seats player pa (side a) against pb (side b); games are the
// winners in order. The outcome follows the games unless given as "draw".
func dachTbl(no int, pa, pb int64, games string, outcome ...string) DachTable {
	t := DachTable{No: no, PlayerA: &pa, PlayerB: &pb}
	var a, b int
	for i, w := range games {
		t.Games = append(t.Games, DachGame{No: i + 1, Winner: string(w)})
		if w == 'a' {
			a++
		} else {
			b++
		}
	}
	switch {
	case len(outcome) > 0:
		t.Outcome = outcome[0]
	case a > b:
		t.Outcome = "a"
	default:
		t.Outcome = "b"
	}
	return t
}

// dachSeats builds the four tables of a duel with side a's players a0..a0+3
// against side b's b0..b0+3.
func dachSeats(a0, b0 int64, games ...string) []DachTable {
	out := make([]DachTable, 0, len(games))
	for i, g := range games {
		if g == "draw" {
			out = append(out, dachTbl(i+1, a0+int64(i), b0+int64(i), "ab", "draw"))
			continue
		}
		out = append(out, dachTbl(i+1, a0+int64(i), b0+int64(i), g))
	}
	return out
}

func roomPub(t *testing.T, s *Store, match, rev int64, tables []DachTable) DachPublication {
	t.Helper()
	return fromRoom(t, s, match, rev, tables)
}

func adminPub(match, base int64, tables []DachTable, reason string) DachPublication {
	return DachPublication{MatchID: match, Source: DachFromAdmin, SourceRevision: base, Tables: tables,
		Reason: reason, By: ptr[int64](1)}
}

func mustPublish(t *testing.T, s *Store, p DachPublication) DachPublished {
	t.Helper()
	r, err := s.PublishDachResult(context.Background(), p)
	if err != nil {
		t.Fatalf("publish %+v: %v", p, err)
	}
	return r
}

func count(t *testing.T, s *Store, query string, args ...any) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

// Tied relegation: 1–1 tables with two drawn, 4–4 games.
func tiedRelegation() []DachTable { return dachSeats(1, 9, "aa", "bb", "draw", "draw") }

func TestDachTiedRelegationWaitsForTheRuling(t *testing.T) {
	s := dachPublicationFixture(t)
	ctx := context.Background()

	ruled := DachRuling{Winner: "b", Note: "Ruled on deck registration", By: 1}
	withRuling := roomPub(t, s, 14, 1, tiedRelegation())
	withRuling.Ruling = &ruled
	if _, err := s.PublishDachResult(ctx, withRuling); !errors.Is(err, ErrInvalidDachResult) {
		t.Fatalf("room sends a ruling: %v", err)
	}

	r := mustPublish(t, s, roomPub(t, s, 14, 1, tiedRelegation()))
	if !r.Changed || r.Revision != 1 || r.Winner != "" || r.DecidedBy != DachPendingRuling || !r.AwaitingRuling() ||
		r.TablesA != 1 || r.TablesB != 1 || r.TablesDrawn != 2 || r.GamesA != 4 || r.GamesB != 4 || r.PointsA != 0 || r.PointsB != 0 {
		t.Fatalf("tied relegation = %+v", r)
	}
	if _, err := s.DachDuelWinner(ctx, 14); !errors.Is(err, league.ErrOfficialRulingNeeded) {
		t.Fatalf("winner before the ruling: %v", err)
	}
	if o, err := s.DachResultOutcome(ctx, 14); err != nil || !o.AwaitingRuling() {
		t.Fatalf("outcome before the ruling: %+v %v", o, err)
	}
	// A retry of the room's confirmation must not decide it either.
	if r := mustPublish(t, s, roomPub(t, s, 14, 1, tiedRelegation())); r.Changed || !r.AwaitingRuling() {
		t.Fatalf("room retry = %+v", r)
	}

	if _, err := s.RecordDachRuling(ctx, 14, 1, DachRuling{Winner: "b", Note: "  ", By: 1}); !errors.Is(err, ErrInvalidDachResult) {
		t.Fatalf("ruling without a note: %v", err)
	}
	if _, err := s.RecordDachRuling(ctx, 14, 1, DachRuling{Winner: "draw", Note: "x", By: 1}); !errors.Is(err, ErrInvalidDachResult) {
		t.Fatalf("ruling without a winner: %v", err)
	}
	if _, err := s.RecordDachRuling(ctx, 14, 2, ruled); !errors.Is(err, ErrDachStaleRevision) {
		t.Fatalf("ruling on an unknown revision: %v", err)
	}
	if _, err := s.DachDuelWinner(ctx, 14); !errors.Is(err, league.ErrOfficialRulingNeeded) {
		t.Fatalf("refused rulings unblocked it: %v", err)
	}

	o, err := s.RecordDachRuling(ctx, 14, 1, ruled)
	if err != nil || o.Winner != "b" || o.DecidedBy != DachByRuling || o.AwaitingRuling() || o.Revision != 1 {
		t.Fatalf("ruling = %+v %v", o, err)
	}
	if w, err := s.DachDuelWinner(ctx, 14); err != nil || w != "b" {
		t.Fatalf("winner after the ruling = %q %v", w, err)
	}
	if o, err := s.RecordDachRuling(ctx, 14, 1, DachRuling{Winner: "b", Note: " Ruled on deck registration ", By: 1}); err != nil || o.Winner != "b" {
		t.Fatalf("same ruling again = %+v %v", o, err)
	}
	if _, err := s.RecordDachRuling(ctx, 14, 1, DachRuling{Winner: "a", Note: "Changed my mind", By: 1}); !errors.Is(err, ErrDachRulingRecorded) {
		t.Fatalf("different ruling: %v", err)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE action = 'match.dach_ruling'"); n != 1 {
		t.Errorf("%d ruling audit entries", n)
	}
	// The room re-sending the revision it confirmed keeps the ruling.
	if r := mustPublish(t, s, roomPub(t, s, 14, 1, tiedRelegation())); r.Changed || r.Winner != "b" || r.DecidedBy != DachByRuling {
		t.Fatalf("room retry after the ruling = %+v", r)
	}
	if w, _ := s.DachDuelWinner(ctx, 14); w != "b" {
		t.Fatalf("room retry undid the ruling: %q", w)
	}

	// A new, still level revision: the ruling was on other tables, so the
	// duel is blocked again, and the ruled revision stays in the history.
	retied := dachSeats(1, 9, "aba", "bab", "draw", "draw")
	if r := mustPublish(t, s, roomPub(t, s, 14, 2, retied)); !r.Changed || r.Revision != 2 || !r.AwaitingRuling() {
		t.Fatalf("new tied revision = %+v", r)
	}
	if _, err := s.DachDuelWinner(ctx, 14); !errors.Is(err, league.ErrOfficialRulingNeeded) {
		t.Fatalf("ruling carried over to a new revision: %v", err)
	}
	if _, err := s.RecordDachRuling(ctx, 14, 1, ruled); !errors.Is(err, ErrDachStaleRevision) {
		t.Fatalf("ruling on the superseded revision: %v", err)
	}
	if got := rows(t, s, "SELECT revision, decided_by, coalesce(winner, '-'), coalesce(ruling_note, '-'), superseded_at IS NULL FROM dach_results WHERE match_id = 14 ORDER BY revision"); got !=
		"1 ruling b Ruled on deck registration 0\n2 pending_ruling - - 1" {
		t.Errorf("history:\n%s", got)
	}

	// An admin correction may carry the ruling itself.
	fix := adminPub(14, 2, retied, "Ruling of the league board")
	fix.Ruling = &DachRuling{Winner: "a", Note: "Board decision", By: 1}
	if r := mustPublish(t, s, fix); r.Revision != 3 || r.Winner != "a" || r.DecidedBy != DachByRuling {
		t.Fatalf("correction with a ruling = %+v", r)
	}
	if w, err := s.DachDuelWinner(ctx, 14); err != nil || w != "a" {
		t.Fatalf("winner after the correction = %q %v", w, err)
	}
	if got := rows(t, s, "SELECT ruling_note, ruling_by, ruling_at IS NOT NULL FROM dach_results WHERE match_id = 14 AND revision = 3"); got != "Board decision 1 1" {
		t.Errorf("ruling of the correction: %s", got)
	}
}

func TestDachRulingOnlyDecidesALevelRelegationDuel(t *testing.T) {
	s := dachPublicationFixture(t)
	ctx := context.Background()
	ruling := DachRuling{Winner: "a", Note: "Board decision", By: 1}

	decided := dachSeats(1, 9, "aa", "aa", "bb", "draw")
	if r := mustPublish(t, s, roomPub(t, s, 14, 1, decided)); r.Winner != "a" || r.DecidedBy != DachByTables || r.AwaitingRuling() {
		t.Fatalf("decided relegation = %+v", r)
	}
	if w, err := s.DachDuelWinner(ctx, 14); err != nil || w != "a" {
		t.Fatalf("decided relegation winner = %q %v", w, err)
	}
	if _, err := s.RecordDachRuling(ctx, 14, 1, ruling); !errors.Is(err, ErrDachRulingNotTied) {
		t.Fatalf("ruling a decided relegation: %v", err)
	}
	fix := adminPub(14, 1, decided, "overrule")
	fix.Ruling = &ruling
	if _, err := s.PublishDachResult(ctx, fix); !errors.Is(err, ErrDachRulingNotTied) {
		t.Fatalf("correction rules a decided relegation: %v", err)
	}

	// Level on tables, decided on games: no ruling.
	byGames := dachSeats(1, 9, "aa", "bab", "draw", "draw")
	if r := mustPublish(t, s, adminPub(14, 1, byGames, "scoresheet")); r.Winner != "a" || r.DecidedBy != DachByGames {
		t.Fatalf("relegation by games = %+v", r)
	}

	level := dachSeats(1, 5, "aa", "bb", "draw", "draw")
	if r := mustPublish(t, s, roomPub(t, s, 10, 1, level)); r.DecidedBy != DachDraw || r.Winner != "" || r.PointsA != 1 || r.PointsB != 1 {
		t.Fatalf("drawn league duel = %+v", r)
	}
	if _, err := s.RecordDachRuling(ctx, 10, 1, ruling); !errors.Is(err, ErrDachRulingNotTied) {
		t.Fatalf("ruling a league draw: %v", err)
	}
	if _, err := s.PublishDachResult(ctx, DachPublication{MatchID: 13, Source: DachFromAdmin, Tables: level,
		Ruling: &ruling, Reason: "x", By: ptr[int64](1)}); !errors.Is(err, ErrDachRulingNotTied) {
		t.Fatalf("ruling the final: %v", err)
	}
	if _, err := s.PublishDachResult(ctx, roomPub(t, s, 13, 1, level)); !errors.Is(err, ErrInvalidDachResult) ||
		!errors.Is(err, league.ErrCaptainDeciderNeeded) {
		t.Fatalf("level final without a decider: %v", err)
	}
	if _, err := s.PublishDachResult(ctx, roomPub(t, s, 14, 9, append(tiedRelegation(), dachTbl(5, 1, 9, "a")))); !errors.Is(err, ErrDachDeciderStage) {
		t.Fatalf("captain decider in a relegation duel: %v", err)
	}
}

func TestDachConcurrentRulingsRecordOne(t *testing.T) {
	s := dachPublicationFixture(t)
	ctx := context.Background()
	mustPublish(t, s, roomPub(t, s, 14, 1, tiedRelegation()))

	var wg sync.WaitGroup
	errs := make([]error, 6)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = s.RecordDachRuling(ctx, 14, 1, DachRuling{Winner: []string{"a", "b"}[i%2], Note: fmt.Sprintf("ruling %d", i), By: 1})
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, ErrDachRulingRecorded):
			t.Errorf("concurrent ruling: %v", err)
		}
	}
	if ok != 1 || count(t, s, "SELECT count(*) FROM audit_log WHERE action = 'match.dach_ruling'") != 1 {
		t.Fatalf("%d rulings recorded", ok)
	}
	if _, err := s.DachDuelWinner(ctx, 14); err != nil {
		t.Fatalf("winner after the ruling: %v", err)
	}
}

// The stages rated are the season policy's business; these tests rate all.
var allDachStages = DachEloStages(func(string) bool { return true })

func dachRatings(t *testing.T, s *Store, season int64) (elo.Bo3Rating, []elo.Bo3) {
	t.Helper()
	tables, err := s.DachEloTables(context.Background(), season, allDachStages)
	if err != nil {
		t.Fatal(err)
	}
	r, err := elo.RateBo3(elo.Config{Start: 1000, K: 32}, tables)
	if err != nil {
		t.Fatal(err)
	}
	return r, tables
}

func division1(t *testing.T, s *Store) map[string]league.DuelRow {
	t.Helper()
	tables, held, err := s.DachStandings(context.Background(), 4, league.DACH2027Policy{})
	if err != nil || len(held) != 0 {
		t.Fatalf("standings: held %v, %v", held, err)
	}
	out := map[string]league.DuelRow{}
	for _, d := range tables {
		if d.Division == 1 {
			for _, r := range d.Rows {
				out[r.Team.Slug] = r
			}
		}
	}
	return out
}

func TestDachCorrectionsReplacePriorRatingsAndStandings(t *testing.T) {
	s := dachPublicationFixture(t)
	ctx := context.Background()

	mustPublish(t, s, roomPub(t, s, 10, 1, dachSeats(1, 5, "aa", "aa", "aba", "bb")))
	before, _ := dachRatings(t, s, 4)
	if before.Ratings[1].Rating <= 1000 || before.Ratings[5].Rating >= 1000 {
		t.Fatalf("first revision: p1 %v, p5 %v", before.Ratings[1], before.Ratings[5])
	}
	if d := division1(t, s); d["crows"].Points != 3 || d["badgers"].Points != 0 || d["crows"].Played != 1 {
		t.Fatalf("standings after the first revision: %+v", d)
	}

	// The room publishes a newer revision: table 1 went the other way, so the
	// duel is now level on tables and goes to team b on games.
	second := dachSeats(1, 5, "bb", "aa", "aba", "bb")
	r := mustPublish(t, s, roomPub(t, s, 10, 2, second))
	if !r.Changed || r.Revision != 2 || r.Winner != "b" || r.DecidedBy != DachByGames || r.PointsB != 3 {
		t.Fatalf("second revision = %+v", r)
	}
	after, tables := dachRatings(t, s, 4)
	for _, b := range tables {
		if b.Revision != 2 {
			t.Fatalf("superseded revision rated: %+v", b)
		}
	}
	if len(tables) != 4 {
		t.Fatalf("%d rated tables, want only the current revision's 4", len(tables))
	}
	fresh, err := elo.RateBo3(elo.Config{Start: 1000, K: 32}, []elo.Bo3{
		{Duel: 10, Table: 1, Kind: elo.KindTable, Revision: 1, Status: elo.StatusCompleted, PlayerA: 1, PlayerB: 5, GamesA: 0, GamesB: 2, Winner: elo.OutcomeB},
		{Duel: 10, Table: 2, Kind: elo.KindTable, Revision: 1, Status: elo.StatusCompleted, PlayerA: 2, PlayerB: 6, GamesA: 2, GamesB: 0, Winner: elo.OutcomeA},
		{Duel: 10, Table: 3, Kind: elo.KindTable, Revision: 1, Status: elo.StatusCompleted, PlayerA: 3, PlayerB: 7, GamesA: 2, GamesB: 1, Winner: elo.OutcomeA},
		{Duel: 10, Table: 4, Kind: elo.KindTable, Revision: 1, Status: elo.StatusCompleted, PlayerA: 4, PlayerB: 8, GamesA: 0, GamesB: 2, Winner: elo.OutcomeB},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []int64{1, 2, 3, 4, 5, 6, 7, 8} {
		if after.Ratings[p].Rating != fresh.Ratings[p].Rating || after.Ratings[p].Games != 1 {
			t.Errorf("player %d: %+v, rated from scratch %+v", p, after.Ratings[p], fresh.Ratings[p])
		}
	}
	if after.Ratings[1].Rating >= 1000 || after.Ratings[5].Rating <= 1000 {
		t.Errorf("correction not reflected: p1 %v, p5 %v", after.Ratings[1].Rating, after.Ratings[5].Rating)
	}
	if d := division1(t, s); d["crows"].Points != 0 || d["badgers"].Points != 3 || d["crows"].Played != 1 || d["badgers"].Played != 1 {
		t.Fatalf("standings after the second revision: %+v", d)
	}

	// An admin correction swaps a player at table 4: the replaced player
	// loses the rated table, the substitute gains it.
	sub := dachSeats(1, 5, "bb", "aa", "aba", "bb")
	sub[3].PlayerB = ptr[int64](12)
	if _, err := s.PublishDachResult(ctx, adminPub(10, 1, sub, "wrong player on table 4")); !errors.Is(err, ErrDachStaleRevision) {
		t.Fatalf("correction from an outdated view: %v", err)
	}
	if _, err := s.PublishDachResult(ctx, adminPub(10, 2, sub, "  ")); !errors.Is(err, ErrInvalidDachResult) {
		t.Fatalf("correction without a reason: %v", err)
	}
	r = mustPublish(t, s, adminPub(10, 2, sub, "wrong player on table 4"))
	if r.Revision != 3 {
		t.Fatalf("correction = %+v", r)
	}
	after, _ = dachRatings(t, s, 4)
	if _, rated := after.Ratings[8]; rated {
		t.Errorf("replaced player 8 still rated: %+v", after.Ratings[8])
	}
	if after.Ratings[12] == nil || after.Ratings[12].Games != 1 {
		t.Errorf("substitute 12 not rated: %+v", after.Ratings[12])
	}
	if got := rows(t, s, "SELECT revision, source, source_revision, superseded_at IS NULL FROM dach_results WHERE match_id = 10 ORDER BY revision"); got !=
		"1 room 1 0\n2 room 2 0\n3 admin 2 1" {
		t.Errorf("revisions:\n%s", got)
	}
	if got := rows(t, s, "SELECT has_result, published, score_a, score_b FROM matches WHERE id = 10"); got != "1 1 2 2" {
		t.Errorf("match row: %s", got)
	}

	// Reopening withdraws the result from ratings and standings until the
	// room publishes again.
	if err := s.ReopenDachResult(ctx, 10, 2, "dispute", ptr[int64](1)); !errors.Is(err, ErrDachStaleRevision) {
		t.Fatalf("reopening an old revision: %v", err)
	}
	if err := s.ReopenDachResult(ctx, 10, 3, "dispute", ptr[int64](1)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DachDuelWinner(ctx, 10); !errors.Is(err, ErrNoDachResult) {
		t.Fatalf("winner while reopened: %v", err)
	}
	if after, tables := dachRatings(t, s, 4); len(tables) != 0 || len(after.Ratings) != 0 {
		t.Errorf("reopened result still rated: %d tables", len(tables))
	}
	if d := division1(t, s); d["crows"].Played != 0 {
		t.Errorf("reopened result still in the standings: %+v", d["crows"])
	}
	if _, err := s.PublishDachResult(ctx, roomPub(t, s, 10, 2, second)); !errors.Is(err, ErrDachStaleRevision) {
		t.Fatalf("room re-sends a superseded revision after reopening: %v", err)
	}
	if r := mustPublish(t, s, roomPub(t, s, 10, 3, second)); r.Revision != 4 || r.Winner != "b" {
		t.Fatalf("republished = %+v", r)
	}
}

func TestDachDuplicatePublicationIsIdempotent(t *testing.T) {
	s := dachPublicationFixture(t)
	ctx := context.Background()
	tables := dachSeats(1, 5, "aa", "aa", "aba", "bb")

	first := mustPublish(t, s, roomPub(t, s, 10, 3, tables))
	again := mustPublish(t, s, roomPub(t, s, 10, 3, dachSeats(1, 5, "aa", "aa", "aba", "bb")))
	if !first.Changed || again.Changed || again.DachOutcome != first.DachOutcome {
		t.Fatalf("first %+v, again %+v", first, again)
	}
	if n := count(t, s, "SELECT count(*) FROM dach_results WHERE match_id = 10"); n != 1 {
		t.Errorf("%d revisions stored", n)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE action = 'match.dach_result'"); n != 1 {
		t.Errorf("%d audit entries", n)
	}

	// Table order and a nil games slice vs an empty one don't make a
	// different result.
	reordered := []DachTable{tables[3], tables[1], tables[0], tables[2]}
	if r := mustPublish(t, s, roomPub(t, s, 10, 3, reordered)); r.Changed {
		t.Errorf("reordered tables published as new: %+v", r)
	}

	changed := dachSeats(1, 5, "aa", "aa", "aba", "aa")
	if _, err := s.PublishDachResult(ctx, roomPub(t, s, 10, 3, changed)); !errors.Is(err, ErrDachRevisionClash) {
		t.Fatalf("same revision, different content: %v", err)
	}
	if _, err := s.PublishDachResult(ctx, roomPub(t, s, 10, 2, changed)); !errors.Is(err, ErrDachStaleRevision) {
		t.Fatalf("older room revision: %v", err)
	}
	unconfirmed := roomPub(t, s, 10, 4, changed)
	unconfirmed.ConfirmedB = nil
	if _, err := s.PublishDachResult(ctx, unconfirmed); !errors.Is(err, ErrDachUnconfirmed) {
		t.Fatalf("one-sided confirmation: %v", err)
	}
	if o, err := s.DachResultOutcome(ctx, 10); err != nil {
		t.Fatalf("read outcome after refused submissions: %v", err)
	} else if o != first.DachOutcome {
		t.Fatalf("refused submissions changed the result: %+v", o)
	}

	fix := adminPub(10, 1, changed, "scoresheet")
	r := mustPublish(t, s, fix)
	if retry := mustPublish(t, s, fix); retry.Changed || retry.DachOutcome != r.DachOutcome {
		t.Fatalf("admin retry = %+v, first %+v", retry, r)
	}
	if n := count(t, s, "SELECT count(*) FROM dach_results WHERE match_id = 10"); n != 2 {
		t.Errorf("%d revisions after the admin retry", n)
	}
	// The room re-sending its old confirmation must not undo the correction.
	if _, err := s.PublishDachResult(ctx, roomPub(t, s, 10, 3, tables)); !errors.Is(err, ErrDachStaleRevision) {
		t.Fatalf("room retry after a correction: %v", err)
	}
	if o, err := s.DachResultOutcome(ctx, 10); err != nil {
		t.Fatalf("read outcome after stale room retry: %v", err)
	} else if o.Revision != 2 || o.TablesA != 4 {
		t.Fatalf("correction undone: %+v", o)
	}
}

func TestDachConcurrentRetriesAreSafe(t *testing.T) {
	s := dachPublicationFixture(t)
	ctx := context.Background()
	tables := dachSeats(1, 5, "aa", "aa", "aba", "bb")

	run := func(n int, f func(i int) (DachPublished, error)) ([]DachPublished, []error) {
		res, errs := make([]DachPublished, n), make([]error, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				res[i], errs[i] = f(i)
			}()
		}
		wg.Wait()
		return res, errs
	}

	res, errs := run(8, func(int) (DachPublished, error) { return s.PublishDachResult(ctx, roomPub(t, s, 10, 1, tables)) })
	changed := 0
	for i, err := range errs {
		if err != nil {
			t.Errorf("identical retry %d: %v", i, err)
			continue
		}
		if res[i].Changed {
			changed++
		}
		if res[i].Revision != 1 || res[i].Winner != "a" {
			t.Errorf("identical retry %d = %+v", i, res[i])
		}
	}
	if changed != 1 || count(t, s, "SELECT count(*) FROM dach_results WHERE match_id = 10") != 1 ||
		count(t, s, "SELECT count(*) FROM audit_log WHERE action = 'match.dach_result'") != 1 {
		t.Fatalf("%d of the identical retries changed something", changed)
	}

	// Room revisions 2–9 racing: whatever order they land in, the newest wins.
	variant := func(rev int) []DachTable {
		v := dachSeats(1, 5, "aa", "aa", "aba", "bb")
		v[0].Games[0].OnPlay = []string{"a", "b"}[rev%2]
		v[0].Games[1].OnPlay = []string{"a", "b"}[(rev/2)%2]
		v[1].Games[0].OnPlay = []string{"a", "b"}[(rev/4)%2]
		return v
	}
	_, errs = run(8, func(i int) (DachPublished, error) {
		return s.PublishDachResult(ctx, roomPub(t, s, 10, int64(i+2), variant(i+2)))
	})
	for i, err := range errs {
		if err != nil && !errors.Is(err, ErrDachStaleRevision) {
			t.Errorf("room revision %d: %v", i+2, err)
		}
	}
	if got := rows(t, s, "SELECT source, source_revision FROM dach_results WHERE match_id = 10 AND superseded_at IS NULL"); got != "room 9" {
		t.Fatalf("current after racing room revisions: %q", got)
	}
	want, err := scoreDach("regular", roomPub(t, s, 10, 9, variant(9)))
	if err != nil {
		t.Fatal(err)
	}
	if got := rows(t, s, "SELECT digest FROM dach_results WHERE match_id = 10 AND superseded_at IS NULL"); got != want.digest {
		t.Errorf("current content is not revision 9's")
	}
	if n := count(t, s, "SELECT count(*) FROM dach_results WHERE match_id = 10 AND superseded_at IS NULL"); n != 1 {
		t.Errorf("%d current revisions", n)
	}
	latest := count(t, s, "SELECT max(revision) FROM dach_results WHERE match_id = 10")
	if n := count(t, s, "SELECT count(DISTINCT revision) FROM dach_results WHERE match_id = 10"); n != latest {
		t.Errorf("revisions not contiguous: %d distinct, max %d", n, latest)
	}

	// Admin corrections from the same view: exactly one lands.
	_, errs = run(6, func(i int) (DachPublished, error) {
		v := variant(9)
		v[3].Games = []DachGame{{No: 1, Winner: "b"}, {No: 2, Winner: "a"}}
		v[3].Outcome = "draw"
		v[0].Games[0].OnPlay = []string{"", "a", "b"}[i%3]
		v[0].Games[1].OnPlay = []string{"a", "b"}[i/3]
		return s.PublishDachResult(ctx, adminPub(10, int64(latest), v, fmt.Sprintf("correction %d", i)))
	})
	ok := 0
	for i, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, ErrDachStaleRevision):
			t.Errorf("correction %d: %v", i, err)
		}
	}
	if ok != 1 || count(t, s, "SELECT count(*) FROM dach_results WHERE match_id = 10 AND source = 'admin'") != 1 {
		t.Fatalf("%d concurrent corrections landed", ok)
	}

	// Identical admin retries racing: one change, the rest no-ops.
	base := count(t, s, "SELECT max(revision) FROM dach_results WHERE match_id = 10")
	res, errs = run(6, func(int) (DachPublished, error) {
		return s.PublishDachResult(ctx, adminPub(10, int64(base), tables, "back to the scoresheet"))
	})
	changed = 0
	for i, err := range errs {
		if err != nil {
			t.Errorf("identical correction %d: %v", i, err)
		} else if res[i].Changed {
			changed++
		}
	}
	if changed != 1 {
		t.Errorf("%d identical corrections changed something", changed)
	}
	if _, rated := dachRatings(t, s, 4); len(rated) != 4 {
		t.Errorf("%d rated tables after the races", len(rated))
	}
}

func TestDachPublicationLeavesLegacyAlone(t *testing.T) {
	s := dachPublicationFixture(t)
	ctx := context.Background()
	legacyState := func() ([]EloGame, []DivisionTable, string) {
		games, err := s.EloGames(ctx, 3, true)
		if err != nil {
			t.Fatal(err)
		}
		table, err := s.Standings(ctx, 3)
		if err != nil {
			t.Fatal(err)
		}
		return games, table, rows(t, s, "SELECT has_result, published, score_a, score_b, competition_format FROM matches WHERE id IN (15, 30) ORDER BY id")
	}
	games, table, matches := legacyState()
	if len(games) != 4 || matches != "0 0 <nil> <nil> legacy\n1 1 1 1 legacy" {
		t.Fatalf("legacy fixture: %d games, %q", len(games), matches)
	}

	tables := dachSeats(1, 5, "aa", "aa", "aba", "bb")
	for _, id := range []int64{30, 15} {
		if _, err := s.PublishDachResult(ctx, roomPub(t, s, id, 1, tables)); !errors.Is(err, ErrNotDACHMatch) {
			t.Errorf("publish on legacy match %d: %v", id, err)
		}
		if _, err := s.PublishDachResult(ctx, adminPub(id, 0, tables, "x")); !errors.Is(err, ErrNotDACHMatch) {
			t.Errorf("correction on legacy match %d: %v", id, err)
		}
		if _, err := s.RecordDachRuling(ctx, id, 1, DachRuling{Winner: "a", Note: "x", By: 1}); !errors.Is(err, ErrNotDACHMatch) {
			t.Errorf("ruling on legacy match %d: %v", id, err)
		}
		if err := s.ReopenDachResult(ctx, id, 1, "x", ptr[int64](1)); !errors.Is(err, ErrNotDACHMatch) {
			t.Errorf("reopen on legacy match %d: %v", id, err)
		}
		if _, err := s.DachResultOutcome(ctx, id); !errors.Is(err, ErrNotDACHMatch) {
			t.Errorf("outcome of legacy match %d: %v", id, err)
		}
	}
	if _, err := s.PublishDachResult(ctx, roomPub(t, s, 999, 1, tables)); !errors.Is(err, ErrUnknownMatch) {
		t.Errorf("unknown match: %v", err)
	}

	mustPublish(t, s, roomPub(t, s, 10, 1, tables))
	mustPublish(t, s, roomPub(t, s, 11, 1, dachSeats(5, 1, "aa", "bb", "draw", "draw")))
	mustPublish(t, s, roomPub(t, s, 14, 1, tiedRelegation()))
	if n := count(t, s, "SELECT count(*) FROM dach_results r JOIN matches m ON m.id = r.match_id WHERE m.competition_format <> 'dach2027'"); n != 0 {
		t.Errorf("%d dach results on legacy matches", n)
	}
	g2, t2, m2 := legacyState()
	if !reflect.DeepEqual(g2, games) || !reflect.DeepEqual(t2, table) || m2 != matches {
		t.Errorf("legacy season changed:\n%v\n%v\n%q", g2, t2, m2)
	}
	if legacy, err := s.DachEloTables(ctx, 3, allDachStages); err != nil || len(legacy) != 0 {
		t.Errorf("legacy season in the dach ratings: %v %v", legacy, err)
	}
	// Season 4's legacy-pinned match stays out of the dach readers too.
	if d := division1(t, s); d["crows"].Played != 2 || d["badgers"].Played != 2 {
		t.Errorf("division 1 = %+v", d)
	}
	_, rated := dachRatings(t, s, 4)
	for _, b := range rated {
		if b.Duel == 15 || b.Duel == 30 {
			t.Errorf("legacy match %d rated as a dach2027 duel", b.Duel)
		}
	}
	// A dach2027 season's own legacy reader never sees dach results.
	if g, err := s.EloGames(ctx, 4, true); err != nil || len(g) != 0 {
		t.Errorf("legacy EloGames of season 4: %d games, %v", len(g), err)
	}
}
