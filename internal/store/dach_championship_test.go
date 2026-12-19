package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"inkwell/internal/league"
)

// Liga 1 of five teams (ids 1–5, players 11–14 … 51–54) and a Liga 2 team, a
// makeup week 15–21 November and the finals weekend 27–28 November 2027.
// Every Liga 1 pair has a regular match, id 100+10a+b, unplayed.
const championshipFixture = `
	INSERT INTO accounts (id, email, name) VALUES (100, 'a@x.test', 'A'), (101, 'b@x.test', 'B'), (102, 'admin@x.test', 'Admin');
	INSERT INTO seasons (id, name, starts_on, is_current, competition_format) VALUES (4, 'Saison 4', '2027-02-15', 1, 'dach2027');
	INSERT INTO seasons (id, name, starts_on, is_current) VALUES (3, 'Saison 3', '2026-09-01', 0);
	INSERT INTO teams (id, slug, name) VALUES (1, 'one', 'One'), (2, 'two', 'Two'), (3, 'three', 'Three'), (4, 'four', 'Four'),
		(5, 'five', 'Five'), (6, 'six', 'Six');
	INSERT INTO season_teams (season_id, team_id, division) VALUES (4, 1, 1), (4, 2, 1), (4, 3, 1), (4, 4, 1), (4, 5, 1), (4, 6, 2),
		(3, 1, 1), (3, 2, 1), (3, 3, 1), (3, 4, 1);
	INSERT INTO matchdays (id, season_id, no) VALUES (41, 4, 1), (31, 3, 1);
	INSERT INTO season_events (season_id, kind, name, date_from, date_to) VALUES
		(4, 'makeup', 'Nachholwoche', '2027-11-15', '2027-11-21'),
		(4, 'finals', 'Finalwochenende', '2027-11-27', '2027-11-28');
	INSERT INTO accounts (id, email, name) VALUES (201, 'm1@x.test', 'M1'), (202, 'm2@x.test', 'M2'), (203, 'm3@x.test', 'M3'),
		(204, 'm4@x.test', 'M4'), (205, 'm5@x.test', 'M5');
	INSERT INTO team_managers (team_id, account_id, added_at) VALUES (1, 201, '2027-01-01T00:00:00Z'), (2, 202, '2027-01-01T00:00:00Z'),
		(3, 203, '2027-01-01T00:00:00Z'), (4, 204, '2027-01-01T00:00:00Z'), (5, 205, '2027-01-01T00:00:00Z');
	INSERT INTO account_roles (account_id, role) VALUES (102, 'admin'), (201, 'manager'), (202, 'manager'), (203, 'manager'), (204, 'manager'), (205, 'manager');`

var (
	beforeMakeupsEnd = time.Date(2027, 11, 21, 22, 30, 0, 0, time.UTC) // 23:30 in Berlin, still the 21st
	afterMakeups     = time.Date(2027, 11, 22, 9, 0, 0, 0, time.UTC)
)

func championshipStore(t *testing.T) *Store {
	t.Helper()
	s := open(t, filepath.Join(t.TempDir(), "test.db"))
	t.Cleanup(func() { s.Close() })
	exec(t, s, championshipFixture)
	for p := int64(11); p <= 54; p++ {
		if p%10 >= 1 && p%10 <= 4 {
			exec(t, s, "INSERT INTO players (id, slug, name) VALUES (?, ?, ?)", p, fmt.Sprintf("p%d", p), fmt.Sprintf("P%d", p))
		}
	}
	for a := int64(1); a <= 5; a++ {
		for b := a + 1; b <= 5; b++ {
			exec(t, s, `INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b) VALUES (?, 4, 41, 'regular', ?, ?)`, 100+10*a+b, a, b)
		}
	}
	return s
}

func exec(t *testing.T, s *Store, query string, args ...any) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(query, args...)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// sweep is a 4–0 for side, team a's players a*10+1…4 against b's.
func sweep(a, b int64, side string) []DachTable {
	games := "aa"
	if side == "b" {
		games = "bb"
	}
	out := make([]DachTable, 4)
	for i := range out {
		out[i] = bo3(i+1, a*10+int64(i)+1, b*10+int64(i)+1, games, side)
	}
	return out
}

func duel(a, b int64) int64 { return 100 + 10*a + b }

var roomRevision int64 = 1000

// confirmed is a room revision both teams' managers confirmed.
func confirmed(t *testing.T, s *Store, match, revision int64, tables []DachTable) DachPublication {
	t.Helper()
	var a, b int64
	if err := s.db.QueryRow("SELECT team_a, team_b FROM matches WHERE id = ?", match).Scan(&a, &b); err != nil {
		t.Fatal(err)
	}
	return DachPublication{MatchID: match, Source: DachFromRoom, SourceRevision: revision, Tables: tables, ConfirmedA: i64(200 + a), ConfirmedB: i64(200 + b)}
}

func publish(t *testing.T, s *Store, match int64, tables []DachTable) DachPublished {
	t.Helper()
	roomRevision++
	got, err := s.PublishDachResult(context.Background(), confirmed(t, s, match, roomRevision, tables))
	if err != nil {
		t.Fatalf("publish %d: %v", match, err)
	}
	return got
}

// playLiga1 plays every Liga 1 duel: the lower id wins, so the table is One,
// Two, Three, Four, Five. skip leaves out one duel.
func playLiga1(t *testing.T, s *Store, skip int64) {
	t.Helper()
	for a := int64(1); a <= 5; a++ {
		for b := a + 1; b <= 5; b++ {
			if duel(a, b) != skip {
				publish(t, s, duel(a, b), sweep(a, b, "a"))
			}
		}
	}
}

var bracket = [2]league.Pairing{{Home: "one", Away: "four"}, {Home: "two", Away: "three"}}

func championship(t *testing.T, s *Store, now time.Time) DachChampionshipAdmin {
	t.Helper()
	ch, err := s.DachChampionship(context.Background(), 4, now)
	if err != nil {
		t.Fatal(err)
	}
	return ch
}

func TestDachChampionshipSeedsOnlyFromTheCompleteTableAfterTheMakeups(t *testing.T) {
	s := championshipStore(t)
	ctx := context.Background()
	by := i64(102)

	if _, err := s.DachChampionship(ctx, 3, afterMakeups); !errors.Is(err, ErrNotDachSeason) {
		t.Errorf("legacy season: %v", err)
	}
	playLiga1(t, s, duel(4, 5))
	ch := championship(t, s, afterMakeups)
	if ch.Seeded || ch.SeedBlock != SeedBlockIncomplete || ch.Open != 1 || ch.Proposal != nil || ch.AdvanceBlock != AdvanceBlockUnseeded ||
		ch.SemisOn != "2027-11-27" || ch.FinalOn != "2027-11-28" || ch.MakeupsEnd != "2027-11-21" {
		t.Fatalf("incomplete: %+v", ch)
	}
	if err := s.SeedDachChampionship(ctx, 4, bracket, afterMakeups, by); !errors.Is(err, ErrChampionshipIncomplete) {
		t.Errorf("seeded an incomplete table: %v", err)
	}

	// A conceded table counts like any other result: no duel is held for it.
	forfeit := sweep(4, 5, "a")
	forfeit[3] = DachTable{No: 4, Outcome: "a", Forfeit: "b", PlayerA: i64(44)}
	if _, err := s.PublishDachResult(ctx, confirmed(t, s, duel(4, 5), 1000, forfeit)); err != nil {
		t.Fatal(err)
	}
	if ch := championship(t, s, afterMakeups); ch.Held != 0 || ch.Open != 0 || ch.SeedBlock == SeedBlockHeld || ch.SeedBlock == SeedBlockIncomplete {
		t.Errorf("with a conceded table: %+v", ch)
	}
	if err := s.ReopenDachResult(ctx, duel(4, 5), 1, "Aufgabe geprüft", by); err != nil {
		t.Fatal(err)
	}
	publish(t, s, duel(4, 5), sweep(4, 5, "a"))

	if ch := championship(t, s, beforeMakeupsEnd); ch.SeedBlock != SeedBlockMakeups {
		t.Errorf("during the makeups: %+v", ch)
	}
	if err := s.SeedDachChampionship(ctx, 4, bracket, beforeMakeupsEnd, by); !errors.Is(err, ErrChampionshipMakeups) {
		t.Errorf("seeded during the makeups: %v", err)
	}
	ch = championship(t, s, afterMakeups)
	if ch.SeedBlock != "" || ch.Proposal == nil || *ch.Proposal != bracket || len(ch.Division1) != 5 {
		t.Fatalf("ready: %+v", ch)
	}
	stale := [2]league.Pairing{{Home: "one", Away: "three"}, {Home: "two", Away: "four"}}
	if err := s.SeedDachChampionship(ctx, 4, stale, afterMakeups, by); !errors.Is(err, ErrChampionshipStale) {
		t.Errorf("seeded a pairing the table doesn't give: %v", err)
	}
	if err := s.SeedDachChampionship(ctx, 4, bracket, afterMakeups, by); err != nil {
		t.Fatal(err)
	}
	if err := s.SeedDachChampionship(ctx, 4, bracket, afterMakeups, by); !errors.Is(err, ErrChampionshipSeeded) {
		t.Errorf("seeded twice: %v", err)
	}
	ch = championship(t, s, afterMakeups)
	if !ch.Seeded || ch.SeedBlock != SeedBlockSeeded || ch.Semi1 == nil || ch.Semi2 == nil || ch.Final != nil ||
		ch.Semi1.TeamA.Slug != "one" || ch.Semi1.TeamB.Slug != "four" || ch.Semi2.TeamA.Slug != "two" || ch.Semi2.TeamB.Slug != "three" ||
		ch.Semi1.ScheduledAt != nil || ch.AdvanceBlock != AdvanceBlockOpen || ch.SeedingChanged {
		t.Fatalf("seeded: %+v", ch)
	}
	if n := count(t, s, "SELECT count(*) FROM matches WHERE season_id = 4 AND stage <> 'regular' AND competition_format = 'dach2027'"); n != 2 {
		t.Errorf("%d postseason matches", n)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE action = 'championship.seed'"); n != 1 {
		t.Errorf("%d seed audits", n)
	}

	// A late correction: Five beat One after all. The frozen table stays, the
	// bracket is flagged once the table no longer gives its pairings.
	corr := DachPublication{MatchID: duel(1, 5), Source: DachFromAdmin, SourceRevision: 1, Tables: sweep(1, 5, "b"),
		Reason: "Protest stattgegeben", By: by}
	if _, err := s.PublishDachResult(ctx, corr); err != nil {
		t.Fatal(err)
	}
	ch = championship(t, s, afterMakeups)
	if ch.Division1[0].Team.Slug != "one" || ch.Division1[0].Points != 12 || ch.SeedingChanged {
		t.Errorf("frozen table after a correction that keeps the seeds: %+v", ch)
	}
	corr = DachPublication{MatchID: duel(4, 5), Source: DachFromAdmin, SourceRevision: 2, Tables: sweep(4, 5, "b"),
		Reason: "Protest stattgegeben", By: by}
	if _, err := s.PublishDachResult(ctx, corr); err != nil {
		t.Fatal(err)
	}
	if ch := championship(t, s, afterMakeups); !ch.SeedingChanged {
		t.Errorf("seeding change not flagged: %+v", ch)
	}

	// Nobody has played: the bracket can be withdrawn and seeded anew.
	if err := s.DiscardDachChampionship(ctx, 4, afterMakeups, by); err != nil {
		t.Fatal(err)
	}
	reseeded := [2]league.Pairing{{Home: "one", Away: "five"}, {Home: "two", Away: "three"}}
	if ch := championship(t, s, afterMakeups); ch.Seeded || ch.Semi1 != nil || ch.SeedBlock != "" || ch.Proposal == nil || *ch.Proposal != reseeded {
		t.Errorf("after discarding: %+v", ch)
	}
	if err := s.SeedDachChampionship(ctx, 4, reseeded, afterMakeups, by); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE action IN ('championship.seed', 'championship.discard')"); n != 3 {
		t.Errorf("%d seed and discard audits", n)
	}
}

func TestDachChampionshipRefusesAnAmbiguousTable(t *testing.T) {
	s := championshipStore(t)
	for a := int64(1); a <= 5; a++ {
		for b := a + 1; b <= 5; b++ {
			if a == 4 && b == 5 {
				publish(t, s, duel(a, b), levelDuel(40, 50))
			} else {
				publish(t, s, duel(a, b), sweep(a, b, "a"))
			}
		}
	}
	ch := championship(t, s, afterMakeups)
	if ch.SeedBlock != SeedBlockAmbiguous || ch.Proposal != nil {
		t.Fatalf("four and five level: %+v", ch)
	}
	if err := s.SeedDachChampionship(context.Background(), 4, bracket, afterMakeups, i64(102)); !errors.Is(err, ErrChampionshipAmbiguous) {
		t.Errorf("seeded an ambiguous table: %v", err)
	}
}

func TestDachChampionshipWithoutFinalsOrWithManualMatches(t *testing.T) {
	s := championshipStore(t)
	playLiga1(t, s, 0)
	exec(t, s, "DELETE FROM season_events WHERE kind = 'finals'")
	if ch := championship(t, s, afterMakeups); ch.SeedBlock != SeedBlockNoFinals {
		t.Errorf("no finals weekend: %+v", ch)
	}
	if err := s.SeedDachChampionship(context.Background(), 4, bracket, afterMakeups, nil); !errors.Is(err, ErrChampionshipNoFinals) {
		t.Errorf("seeded without finals: %v", err)
	}
	exec(t, s, "INSERT INTO season_events (season_id, kind, name, date_from, date_to) VALUES (4, 'finals', 'F', '2027-11-27', '2027-11-28')")
	exec(t, s, "INSERT INTO matches (id, season_id, stage, team_a, team_b) VALUES (500, 4, 'semi1', 1, 4)")
	if ch := championship(t, s, afterMakeups); ch.SeedBlock != SeedBlockManual {
		t.Errorf("manual semi: %+v", ch)
	}
	if err := s.SeedDachChampionship(context.Background(), 4, bracket, afterMakeups, nil); !errors.Is(err, ErrChampionshipManual) {
		t.Errorf("seeded next to a manual semi: %v", err)
	}
	// Database guards: one semi 1 per dach2027 season, no third place match.
	for _, q := range []string{
		"INSERT INTO matches (season_id, stage, team_a, team_b) VALUES (4, 'semi1', 2, 3)",
		"INSERT INTO matches (season_id, stage, team_a, team_b) VALUES (4, 'third', 2, 3)",
	} {
		if err := s.Write(context.Background(), func(tx *sql.Tx) error { _, err := tx.Exec(q); return err }); err == nil {
			t.Errorf("%s: accepted", q)
		}
	}
	exec(t, s, "INSERT INTO matches (season_id, stage, team_a, team_b) VALUES (3, 'third', 2, 3)")
}

func TestDachChampionshipFinalFromConfirmedWinners(t *testing.T) {
	s := championshipStore(t)
	ctx := context.Background()
	by := i64(102)
	playLiga1(t, s, 0)
	if err := s.AdvanceDachChampionship(ctx, 4, 0, 0, afterMakeups, by); !errors.Is(err, ErrChampionshipUnseeded) {
		t.Errorf("advanced unseeded: %v", err)
	}
	if err := s.SeedDachChampionship(ctx, 4, bracket, afterMakeups, by); err != nil {
		t.Fatal(err)
	}
	ch := championship(t, s, afterMakeups)
	semi1, semi2 := ch.Semi1.ID, ch.Semi2.ID

	// The legacy steps stay off the season.
	se := Season{ID: 4, Name: "Saison 4", Rules: league.DACH2027Rules}
	if err := s.SeedPlayoffs(ctx, se, 1, by); !errors.Is(err, ErrDachChampionshipOnly) {
		t.Errorf("legacy seeding: %v", err)
	}
	if err := s.AdvancePlayoffs(ctx, se, 1, by); !errors.Is(err, ErrDachChampionshipOnly) {
		t.Errorf("legacy advancing: %v", err)
	}

	// Each match on its day, in Berlin time.
	if err := s.ScheduleKnockout(ctx, semi1, ptr("2027-11-28T15:00:00Z"), by); !errors.Is(err, ErrChampionshipDay) {
		t.Errorf("semi on the final's day: %v", err)
	}
	if err := s.ScheduleKnockout(ctx, semi1, ptr("2027-11-26T23:30:00Z"), by); err != nil {
		t.Errorf("semi at 00:30 on the 27th in Berlin: %v", err)
	}
	if err := s.ScheduleKnockout(ctx, semi2, ptr("2027-11-27T18:00:00Z"), by); err != nil {
		t.Fatal(err)
	}

	if err := s.AdvanceDachChampionship(ctx, 4, 0, 0, afterMakeups, by); !errors.Is(err, ErrSemisOpen) {
		t.Errorf("advanced with open semis: %v", err)
	}
	publish(t, s, semi1, sweep(1, 4, "b"))
	// Level after tables and games: the captains' Bo1 decides, and only then.
	if _, err := s.PublishDachResult(ctx, confirmed(t, s, semi2, 990, levelDuel(20, 30))); !errors.Is(err, league.ErrCaptainDeciderNeeded) {
		t.Errorf("level semi without decider: %v", err)
	}
	if _, err := s.PublishDachResult(ctx, confirmed(t, s, semi2, 991, append(sweep(2, 3, "a"), bo3(5, 21, 31, "a", "a")))); !errors.Is(err, ErrInvalidDachResult) {
		t.Errorf("decider in a decided semi: %v", err)
	}
	publish(t, s, semi2, append(levelDuel(20, 30), bo3(5, 21, 31, "b", "b")))
	ch = championship(t, s, afterMakeups)
	if ch.AdvanceBlock != "" || ch.Semi1.DuelWinner != "b" || ch.Semi2.DuelWinner != "b" || ch.Semi2.DecidedBy != DachByCaptain {
		t.Fatalf("semis played: %+v %+v %+v", ch, ch.Semi1, ch.Semi2)
	}
	if err := s.AdvanceDachChampionship(ctx, 4, ch.Semi1.Revision, ch.Semi2.Revision+1, afterMakeups, by); !errors.Is(err, ErrChampionshipStale) {
		t.Errorf("advanced from an outdated view: %v", err)
	}
	if err := s.AdvanceDachChampionship(ctx, 4, ch.Semi1.Revision, ch.Semi2.Revision, afterMakeups, by); err != nil {
		t.Fatal(err)
	}
	if err := s.AdvanceDachChampionship(ctx, 4, ch.Semi1.Revision, ch.Semi2.Revision, afterMakeups, by); !errors.Is(err, ErrChampionshipAdvanced) {
		t.Errorf("advanced twice: %v", err)
	}
	ch = championship(t, s, afterMakeups)
	f := ch.Final
	if f == nil || f.TeamA.Slug != "four" || f.TeamB.Slug != "three" || ch.FinalStale || ch.Champion != nil || ch.AdvanceBlock != AdvanceBlockAdvanced {
		t.Fatalf("final: %+v %+v", ch, f)
	}
	if err := s.ScheduleKnockout(ctx, f.ID, ptr("2027-11-27T18:00:00Z"), by); !errors.Is(err, ErrChampionshipDay) {
		t.Errorf("final on the semis' day: %v", err)
	}
	if err := s.DiscardDachChampionship(ctx, 4, afterMakeups, by); !errors.Is(err, ErrKnockoutHasNextOne) {
		t.Errorf("discarded under a final: %v", err)
	}
	if err := s.DeleteKnockout(ctx, semi1, by); !errors.Is(err, ErrChampionshipLinked) {
		t.Errorf("deleted a semi: %v", err)
	}

	// A correction of semi 1 hands the win to One: the final is stale, can go
	// while unplayed, and is drawn again from the corrected result.
	corr := DachPublication{MatchID: semi1, Source: DachFromAdmin, SourceRevision: 1, Tables: sweep(1, 4, "a"), Reason: "Korrektur", By: by}
	if _, err := s.PublishDachResult(ctx, corr); err != nil {
		t.Fatal(err)
	}
	if ch := championship(t, s, afterMakeups); !ch.FinalStale || ch.Champion != nil {
		t.Errorf("stale final not flagged: %+v", ch)
	}
	if err := s.DeleteKnockout(ctx, f.ID, by); err != nil {
		t.Fatal(err)
	}
	ch = championship(t, s, afterMakeups)
	if ch.Final != nil || ch.AdvanceBlock != "" {
		t.Fatalf("after deleting the final: %+v", ch)
	}
	if err := s.AdvanceDachChampionship(ctx, 4, ch.Semi1.Revision, ch.Semi2.Revision, afterMakeups, by); err != nil {
		t.Fatal(err)
	}
	ch = championship(t, s, afterMakeups)
	if ch.Final.TeamA.Slug != "one" || ch.Final.TeamB.Slug != "three" {
		t.Fatalf("redrawn final: %+v", ch.Final)
	}
	publish(t, s, ch.Final.ID, sweep(1, 3, "a"))
	if err := s.DeleteKnockout(ctx, ch.Final.ID, by); !errors.Is(err, ErrKnockoutPlayed) {
		t.Errorf("deleted a played final: %v", err)
	}
	ch = championship(t, s, afterMakeups)
	if ch.Champion == nil || ch.Champion.Slug != "one" {
		t.Errorf("champion: %+v", ch.Champion)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE action = 'championship.advance'"); n != 2 {
		t.Errorf("%d advance audits", n)
	}
}
