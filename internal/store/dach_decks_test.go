package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"inkwell/internal/decks"
	"inkwell/internal/roster"
)

func TestDACHDeckEligibility(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()
	manager, rival, deputy, nobody, admin := ptr[int64](2), ptr[int64](3), ptr[int64](4), ptr[int64](5), ptr[int64](1)
	mustJoin(t, s, 1, preseason, span(1, 8)...)
	mustJoin(t, s, 2, preseason, span(13, 18)...)
	mustJoin(t, s, 1, inMD1, 9)
	if err := s.LeaveDACHRoster(ctx, 4, 1, 8, nil, inMD1); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, "DELETE FROM player_attestations WHERE player_id = 7")

	save := func(match int64, slot int, player int64, by *int64, at time.Time) error {
		_, err := s.SaveDeck(ctx, DeckWrite{MatchID: match, TeamID: 1, Slot: slot, PlayerID: player, Inks: "amber", List: "4 Card", At: at, Open: true}, by)
		return err
	}
	at := inMD1.Add(time.Hour)
	if err := save(10, 1, 1, manager, at); err != nil {
		t.Fatalf("initial player: %v", err)
	}
	var ie *IneligibleError
	if err := save(10, 2, 9, manager, at); !errors.As(err, &ie) || ie.PlayerID != 9 ||
		!errors.Is(err, ErrDeckPlayerIneligible) || !errors.Is(err, roster.ErrNotYetEligible) {
		t.Fatalf("addition in its own matchday: %v", err)
	}
	// Match 10 belongs to matchday 1 but is scheduled inside matchday 2's window.
	if err := save(10, 2, 9, manager, inMD2); !errors.Is(err, roster.ErrNotYetEligible) {
		t.Fatalf("postponed fixture keeps its matchday: %v", err)
	}
	if err := save(11, 1, 9, manager, inMD2); err != nil {
		t.Fatalf("addition from the next matchday: %v", err)
	}
	if err := save(11, 4, 2, manager, inMD2); err != nil {
		t.Fatalf("fourth slot: %v", err)
	}
	if err := save(11, 5, 3, manager, inMD2); !errors.Is(err, ErrDeckSlot) {
		t.Fatalf("fifth slot: %v", err)
	}
	if err := save(10, 2, 7, manager, at); !errors.Is(err, ErrDeckPlayerIneligible) || !errors.Is(err, roster.ErrNotAttested) {
		t.Fatalf("unattested player: %v", err)
	}
	if err := save(10, 2, 8, manager, at); !errors.Is(err, ErrDeckPlayerNotRostered) {
		t.Fatalf("departed player: %v", err)
	}
	if err := save(10, 2, 13, manager, at); !errors.Is(err, ErrDeckPlayerNotRostered) {
		t.Fatalf("opponent's player: %v", err)
	}
	if err := save(10, 2, 2, admin, at); err != nil {
		t.Fatalf("admin: %v", err)
	}

	for name, by := range map[string]*int64{"other team's manager": rival, "stranger": nobody, "deputy without a grant": deputy} {
		if err := save(10, 3, 3, by, at); !errors.Is(err, roster.ErrForbidden) {
			t.Fatalf("%s saves: %v", name, err)
		}
		if err := s.DeleteDeck(ctx, 10, 1, 1, true, at, by); !errors.Is(err, roster.ErrForbidden) {
			t.Fatalf("%s deletes: %v", name, err)
		}
	}
	if _, err := s.VerifyPlayerAccount(ctx, 4, 2, "confirmed in person", admin, preseason); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GrantDeputy(ctx, 4, 1, 4, 2, []roster.Permission{roster.PermResult}, manager, preseason); err != nil {
		t.Fatal(err)
	}
	if err := save(10, 3, 3, deputy, at); !errors.Is(err, roster.ErrForbidden) {
		t.Fatalf("deputy for results only: %v", err)
	}
	if _, err := s.GrantDeputy(ctx, 4, 1, 4, 2, []roster.Permission{roster.PermLineup}, manager, preseason.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := save(10, 3, 3, deputy, at); err != nil {
		t.Fatalf("deputy with the lineup right: %v", err)
	}
	if err := s.DeleteDeck(ctx, 10, 1, 3, true, at, deputy); err != nil {
		t.Fatalf("deputy deletes: %v", err)
	}

	players := func(match int64, at time.Time) []int64 {
		t.Helper()
		got, err := s.MatchDeckPlayers(ctx, match, 1, at)
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, p := range got {
			ids = append(ids, p.ID)
		}
		return ids
	}
	if got := players(10, inMD2); !slices.Equal(got, []int64{1, 2, 3, 4, 5, 6}) {
		t.Fatalf("players for the postponed matchday 1 fixture: %v", got)
	}
	if got := players(11, inMD2); !slices.Equal(got, []int64{1, 2, 3, 4, 5, 6, 9}) {
		t.Fatalf("players for matchday 2: %v", got)
	}
}

func TestLegacyDecksKeepTheSeasonRoster(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()
	mustExec(t, s, `
		INSERT INTO matchdays (id, season_id, no, date_from, date_to, set_no) VALUES (31, 3, 1, '2026-02-15', '2026-03-01', 1);
		INSERT INTO season_teams (season_id, team_id, division) VALUES (3, 2, 1);
		INSERT INTO matches (id, season_id, matchday_id, team_a, team_b) VALUES (30, 3, 31, 1, 2);
		INSERT INTO rosters (season_id, player_id, team_id) VALUES (3, 1, 1), (3, 2, 1);
		INSERT INTO sets (code, lorcast_id, name, released_at) VALUES ('1', 's1', 'One', '2023-08-18');`)
	got, err := s.MatchDeckPlayers(ctx, 30, 1, inMD1)
	if err != nil || len(got) != 2 {
		t.Fatalf("legacy players: %+v %v", got, err)
	}
	// Legacy matches leave authorization to the manager area.
	if _, err := s.SaveDeck(ctx, DeckWrite{MatchID: 30, TeamID: 1, Slot: 1, PlayerID: 1, Inks: "amber", List: "x", At: inMD1}, ptr[int64](5)); err != nil {
		t.Fatalf("legacy deck: %v", err)
	}
	if _, err := s.SaveDeck(ctx, DeckWrite{MatchID: 30, TeamID: 1, Slot: 2, PlayerID: 3, Inks: "amber", List: "x", At: inMD1}, nil); !errors.Is(err, ErrDeckPlayerNotRostered) {
		t.Fatalf("legacy player off the roster: %v", err)
	}
	md, err := s.MatchDecks(ctx, 30)
	if err != nil || md.DACH || md.Slots != 3 || md.SetNo != nil || md.Format.ReleasedSets != nil {
		t.Fatalf("legacy deck rules: %+v %v", md, err)
	}
}

func TestDACHDecksUseTheMatchdaySet(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()
	mustExec(t, s, `
		INSERT INTO sets (code, lorcast_id, name, released_at) VALUES
			('8', 's8', 'Eight', '2025-05-30'), ('9', 's9', 'Nine', '2025-08-29'), ('10', 's10', 'Ten', '2025-11-14'),
			('P2', 'sp2', 'Promo Two', '2025-06-01'), ('P3', 'sp3', 'Promo Three', '2025-12-01'), ('Q', 'sq', 'Undated', NULL);
		UPDATE matchdays SET set_no = 9 WHERE id = 41;
		UPDATE matchdays SET set_no = 10 WHERE id = 42;
		INSERT INTO cards (id, set_code, collector_number, name, match_key, cost, ink, inkable, types, rarity, core_legality) VALUES
			('c9', '9', '1', 'Old Card', 'old card', 1, 'amber', 1, 'Character', 'Common', 'legal'),
			('c10', '10', '1', 'New Card', 'new card', 1, 'amber', 1, 'Character', 'Common', 'legal');`)

	md, err := s.MatchDecks(ctx, 10)
	if err != nil || !md.DACH || md.Slots != 4 || md.SetNo == nil || *md.SetNo != 9 ||
		md.Cutoff != CutoffMatchday || !slices.Equal(md.Format.ReleasedSets, []string{"8", "9"}) || md.Format.NoCutoff {
		t.Fatalf("postponed matchday 1 fixture: %+v %v", md, err)
	}
	md, err = s.MatchDecks(ctx, 11)
	if err != nil || *md.SetNo != 10 || !slices.Equal(md.Format.ReleasedSets, []string{"8", "9", "10"}) {
		t.Fatalf("matchday 2: %+v %v", md, err)
	}
	md, err = s.MatchDecks(ctx, 13)
	if err != nil || md.SetNo != nil || md.Format.ReleasedSets != nil || !md.Format.NoCutoff || md.Cutoff != CutoffFinals || md.Slots != 4 {
		t.Fatalf("final without a finals event: %+v %v", md, err)
	}

	problems := func(match int64, list string) []string {
		t.Helper()
		md, err := s.MatchDecks(ctx, match)
		if err != nil {
			t.Fatal(err)
		}
		l := decks.Parse(list)
		keys := []string{l.Lines[0].Key}
		cards, err := s.CardsByKey(ctx, keys)
		if err != nil {
			t.Fatal(err)
		}
		printings, err := s.Printings(ctx, keys)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, p := range decks.Validate(l, cards, printings, md.Format).Problems {
			if p.Card != "" {
				out = append(out, p.Code)
			}
		}
		return out
	}
	if got := problems(10, "4 Old Card"); len(got) != 0 {
		t.Fatalf("set 9 card on matchday 1: %v", got)
	}
	if got := problems(10, "4 New Card"); !slices.Equal(got, []string{"not_released"}) {
		t.Fatalf("set 10 card on the postponed matchday 1 fixture: %v", got)
	}
	if got := problems(11, "4 New Card"); len(got) != 0 {
		t.Fatalf("set 10 card on matchday 2: %v", got)
	}
}

// cardProblems are the codes of the card problems, and no_cutoff, decks.Validate
// finds in list for the match.
func cardProblems(t *testing.T, s *Store, match int64, list string) []string {
	t.Helper()
	ctx := context.Background()
	md, err := s.MatchDecks(ctx, match)
	if err != nil {
		t.Fatal(err)
	}
	l := decks.Parse(list)
	var keys []string
	for _, line := range l.Lines {
		keys = append(keys, line.Key)
	}
	cards, err := s.CardsByKey(ctx, keys)
	if err != nil {
		t.Fatal(err)
	}
	printings, err := s.Printings(ctx, keys)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, p := range decks.Validate(l, cards, printings, md.Format).Problems {
		if p.Card != "" || p.Code == "no_cutoff" {
			out = append(out, p.Code)
		}
	}
	return out
}

func TestDACHDeckEventCutoffs(t *testing.T) {
	s := dachLeague(t)
	ctx := context.Background()
	mustExec(t, s, `
		INSERT INTO matches (id, season_id, matchday_id, stage, team_a, team_b, scheduled_at, competition_format) VALUES
			(15, 4, NULL, 'semi1', 1, 4, '2027-11-27T13:00:00Z', 'dach2027'), (16, 4, NULL, 'semi2', 2, 3, '2027-11-27T16:00:00Z', 'dach2027');
		INSERT INTO season_events (season_id, kind, name, date_from, date_to) VALUES
			(4, 'relegation', 'Relegation', '2027-02-07', '2027-02-07'),
			(4, 'finals', 'Finalwochenende', '2027-11-27', '2027-11-28');
		INSERT INTO sets (code, lorcast_id, name, released_at) VALUES
			('10', 's10', 'Ten', '2025-11-14'),
			('11', 's11', 'Eleven', '2027-02-06T23:30:00Z'),
			('12', 's12', 'Twelve', '2027-02-19'),
			('15', 's15', 'Fifteen', '2027-11-27T22:30:00Z'),
			('16', 's16', 'Sixteen', '2027-11-28'),
			('P1', 'sp1', 'Early Promo', '2026-12-01'),
			('P9', 'sp9', 'Late Promo', '2027-12-01');
		UPDATE matchdays SET set_no = 10 WHERE id = 42;
		INSERT INTO cards (id, set_code, collector_number, name, match_key, cost, ink, inkable, types, rarity, core_legality) VALUES
			('c10', '10', '1', 'Old Card', 'old card', 1, 'amber', 1, 'Character', 'Common', 'legal'),
			('p10', 'P9', '1', 'Old Card', 'old card', 1, 'amber', 1, 'Character', 'Common', 'legal'),
			('c11', '11', '1', 'Day One Card', 'day one card', 1, 'amber', 1, 'Character', 'Common', 'legal'),
			('c12', '12', '1', 'Spring Card', 'spring card', 1, 'amber', 1, 'Character', 'Common', 'legal'),
			('p12', 'P1', '1', 'Spring Card', 'spring card', 1, 'amber', 1, 'Character', 'Common', 'legal'),
			('c16', '16', '1', 'Finals Card', 'finals card', 1, 'amber', 1, 'Character', 'Common', 'legal');`)
	var format string
	if err := s.db.QueryRow("SELECT competition_format FROM matches WHERE id = 13").Scan(&format); err != nil || format != "dach2027" {
		t.Fatalf("fixture final format %q %v", format, err)
	}

	for _, c := range []struct {
		match       int64
		cutoff, day string
		setNo       int
	}{
		{14, CutoffRelegation, "2027-02-07", 11},
		{15, CutoffFinals, "2027-11-27", 15},
		{16, CutoffFinals, "2027-11-27", 15},
		// Played on 28 November, still cut off at the weekend's opening.
		{13, CutoffFinals, "2027-11-27", 15},
		// A window without a pinned set: the set out when it opened.
		{10, CutoffMatchday, "", 11},
		// A pinned set stays, though a later one was out when the window opened.
		{11, CutoffMatchday, "", 10},
	} {
		md, err := s.MatchDecks(ctx, c.match)
		if err != nil || md.Cutoff != c.cutoff || md.CutoffDay != c.day || md.SetNo == nil || *md.SetNo != c.setNo || md.Format.NoCutoff {
			t.Errorf("match %d: %+v %v", c.match, md, err)
		}
	}

	for _, c := range []struct {
		match int64
		list  string
		want  []string
	}{
		{14, "4 Day One Card", []string{}},
		{14, "4 Spring Card", []string{"not_released"}},
		{14, "4 Old Card", []string{}},
		{15, "4 Spring Card", []string{}},
		{15, "4 Finals Card", []string{"not_released"}},
		{13, "4 Finals Card", []string{"not_released"}},
		{13, "4 Old Card", []string{}},
		{11, "4 Day One Card", []string{"not_released"}},
		{10, "4 Day One Card", []string{}},
	} {
		if got := cardProblems(t, s, c.match, c.list); !slices.Equal(got, c.want) {
			t.Errorf("match %d, %s: %v, want %v", c.match, c.list, got, c.want)
		}
	}

	mustExec(t, s, "DELETE FROM season_events WHERE kind = 'finals'")
	md, err := s.MatchDecks(ctx, 13)
	if err != nil || !md.Format.NoCutoff || md.SetNo != nil || md.CutoffDay != "" || md.Format.ReleasedSets != nil {
		t.Fatalf("final without a finals event: %+v %v", md, err)
	}
	if got := cardProblems(t, s, 13, "4 Old Card"); !slices.Equal(got, []string{"no_cutoff"}) {
		t.Fatalf("deck for a final without a finals event: %v", got)
	}

	mustExec(t, s, "UPDATE sets SET released_at = NULL")
	md, err = s.MatchDecks(ctx, 14)
	if err != nil || !md.Format.NoCutoff || md.SetNo != nil || md.CutoffDay != "2027-02-07" {
		t.Fatalf("relegation without a set out by its opening: %+v %v", md, err)
	}
	if md, err = s.MatchDecks(ctx, 11); err != nil || md.Format.NoCutoff || *md.SetNo != 10 {
		t.Fatalf("a pinned set needs no release date: %+v %v", md, err)
	}
	mustExec(t, s, "UPDATE matchdays SET set_no = NULL WHERE id = 42")
	if md, err = s.MatchDecks(ctx, 11); err != nil || !md.Format.NoCutoff || md.Cutoff != CutoffMatchday {
		t.Fatalf("matchday without a set or a set out by its opening: %+v %v", md, err)
	}
}

// The duel room checks decks with the same cutoff as the manager area.
func TestDuelRoomDeckCutoff(t *testing.T) {
	s := duelLeague(t)
	ctx := context.Background()
	legal := func() bool {
		t.Helper()
		got, err := s.legality(ctx, s.db, 10, []string{legalList})
		if err != nil {
			t.Fatal(err)
		}
		return got[0]
	}
	if !legal() {
		t.Fatal("deck with set 1 out when matchday 1 opened")
	}
	mustExec(t, s, "UPDATE sets SET released_at = NULL")
	if legal() {
		t.Fatal("deck legal without a set for matchday 1")
	}
	mustExec(t, s, "UPDATE matchdays SET set_no = 1 WHERE id = 41")
	if !legal() {
		t.Fatal("deck with matchday 1's pinned set")
	}
}
