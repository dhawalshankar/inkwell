package store

import (
	"context"
	"errors"
	"testing"
)

func TestCommunitySeed(t *testing.T) {
	s := seeded(t)
	d, err := s.Community(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Stores) != 4 || len(d.Events) != 10 || len(d.Players) != 8 || len(d.Results) != 27 {
		t.Fatalf("stores %d, events %d, players %d, results %d", len(d.Stores), len(d.Events), len(d.Players), len(d.Results))
	}
	if d.Events[0].ID != 1 || d.Events[9].ID != 10 || d.Events[5].Counted {
		t.Fatalf("events = %+v", d.Events)
	}
	anton := d.Players[3]
	if anton.Name != "Anton W." || anton.PlayerSlug == nil || *anton.PlayerSlug != "anton-wolf" {
		t.Fatalf("anton = %+v", anton)
	}
	if st := d.Stores[3]; st.Lat != nil || st.City != "Leipzig" {
		t.Fatalf("store 4 = %+v", st)
	}
}

func TestCommunityResultsMatchNames(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	by := ptr(int64(1))
	err := s.SetCommunityResults(ctx, 6, []ResultEntry{
		{Name: "  mira   K. ", Place: 1, Wins: 2},
		{Name: "Neu Hier", Place: 2, Losses: 2, Points: ptr(0)},
	}, by)
	if err != nil {
		t.Fatal(err)
	}
	d, _ := s.Community(ctx)
	var got []CommunityResult
	for _, r := range d.Results {
		if r.EventID == 6 {
			got = append(got, r)
		}
	}
	if len(got) != 2 || got[0].PlayerID != 1 || got[0].Wins != 2 || got[1].PlayerID != 9 || *got[1].Points != 0 {
		t.Fatalf("results = %+v", got)
	}
	if d.Players[8].Name != "Neu Hier" {
		t.Fatalf("new player = %+v", d.Players[8])
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_log WHERE action = 'community.results' AND target = 'Probelauf, 05.11.2026'"); n != 1 {
		t.Fatalf("audit entries = %d", n)
	}

	if err := s.SetCommunityResults(ctx, 6, []ResultEntry{{Name: "A", Place: 1}, {Name: "a", Place: 2}}, by); !errors.Is(err, ErrDuplicateResult) {
		t.Fatalf("duplicate = %v", err)
	}
	if err := s.SetCommunityResults(ctx, 99, nil, by); !errors.Is(err, ErrNoCommunityEvent) {
		t.Fatalf("unknown event = %v", err)
	}
	if err := s.SetCommunityResults(ctx, 6, nil, by); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, s, "SELECT count(*) FROM community_results WHERE event_id = 6"); n != 0 {
		t.Fatalf("results left = %d", n)
	}
}

func TestCommunityPlayerLinkAndErase(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	by := ptr(int64(1))
	if err := s.UpdateCommunityPlayer(ctx, 1, "Mira K.", ptr("rieke-huber"), by); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateCommunityPlayer(ctx, 2, "Lumen", ptr("rieke-huber"), by); !errors.Is(err, ErrPlayerLinked) {
		t.Fatalf("second link = %v", err)
	}
	if err := s.UpdateCommunityPlayer(ctx, 2, "lumen", ptr("niemand"), by); !errors.Is(err, ErrNoPlayer) {
		t.Fatalf("unknown player = %v", err)
	}
	if err := s.UpdateCommunityPlayer(ctx, 2, "Pixelfuchs", nil, by); !errors.Is(err, ErrCommunityNameTaken) {
		t.Fatalf("taken name = %v", err)
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_log WHERE action = 'community.player_link' AND player_id = 2"); n != 1 {
		t.Fatalf("link audits = %d", n)
	}

	if _, err := s.ErasePlayer(ctx, 2, by); err != nil {
		t.Fatal(err)
	}
	d, _ := s.Community(ctx)
	mira := d.Players[0]
	if mira.Name != ErasedName || !mira.Erased || mira.PlayerID != nil {
		t.Fatalf("erased league player's community player = %+v", mira)
	}
	if n := countRows(t, s, "SELECT count(*) FROM community_results WHERE player_id = 1"); n != 4 {
		t.Fatalf("results of the erased player = %d, want them kept anonymously", n)
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_log WHERE action = 'community.player_link' AND target = 'Gelöschte Person' AND detail IS NULL"); n != 1 {
		t.Fatalf("scrubbed link audits = %d", n)
	}
	if err := s.UpdateCommunityPlayer(ctx, 1, "Mira", nil, by); !errors.Is(err, ErrCommunityPlayerErased) {
		t.Fatalf("rename an erased player = %v", err)
	}

	if err := s.EraseCommunityPlayer(ctx, 3, by); err != nil {
		t.Fatal(err)
	}
	d, _ = s.Community(ctx)
	if d.Players[2].Name != ErasedName || !d.Players[2].Erased {
		t.Fatalf("erased community player = %+v", d.Players[2])
	}
	if err := s.SetCommunityResults(ctx, 6, []ResultEntry{{Name: "Pixelfuchs", Place: 1}}, by); err != nil {
		t.Fatal(err)
	}
	if d, _ = s.Community(ctx); len(d.Players) != 9 || d.Players[8].Name != "Pixelfuchs" {
		t.Fatalf("the name is free again: %+v", d.Players)
	}

	// Event 5 has both erased players. Saving it again, with their lines sent
	// back as the editor shows them, keeps their results and makes nobody new.
	if err := s.SetCommunityResults(ctx, 5, []ResultEntry{{Name: "Ole B.", Place: 1}, {Name: ErasedName, Place: 2},
		{Name: " gelöschte  person ", Place: 5}}, by); err != nil {
		t.Fatal(err)
	}
	if got := countRows(t, s, "SELECT count(*) FROM community_results WHERE event_id = 5 AND player_id IN (1, 3)"); got != 2 {
		t.Fatalf("erased players' results after a new save = %d, want both kept", got)
	}
	if got := countRows(t, s, "SELECT count(*) FROM community_results WHERE event_id = 5"); got != 3 {
		t.Fatalf("results of event 5 = %d, want Ole B. and the two kept", got)
	}
	if got := countRows(t, s, "SELECT count(*) FROM community_players WHERE erased_at IS NULL AND name_key = 'gelöschte person'"); got != 0 {
		t.Fatalf("players named like the erased = %d, want none", got)
	}
}

func TestCommunityStoresAndEvents(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	by := ptr(int64(1))
	id, err := s.CreateCommunityStore(ctx, CommunityStoreSettings{Name: "Neuer Laden", City: "Bonn", Lat: ptr(50.73), Lng: ptr(7.1)}, by)
	if err != nil {
		t.Fatal(err)
	}
	ev, err := s.CreateCommunityEvent(ctx, CommunityEventSettings{StoreID: id, Name: "Eröffnung", StartsAt: "2027-01-02T15:00:00Z", Category: "locals", Counted: true}, by)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteCommunityStore(ctx, id, by); !errors.Is(err, ErrStoreInUse) {
		t.Fatalf("delete a store with events = %v", err)
	}
	if err := s.UpdateCommunityEvent(ctx, ev, CommunityEventSettings{StoreID: 99, Name: "x", StartsAt: "2027-01-02T15:00:00Z", Category: "locals"}, by); !errors.Is(err, ErrNoCommunityStore) {
		t.Fatalf("event at an unknown store = %v", err)
	}
	if err := s.UpdateCommunityEvent(ctx, ev, CommunityEventSettings{StoreID: id, Name: "Eröffnung", StartsAt: "2027-01-02T16:00:00Z", Category: "locals", Counted: true}, by); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteCommunityEvent(ctx, ev, by); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateCommunityStore(ctx, id, CommunityStoreSettings{Name: "Neuer Laden", City: "Bonn"}, by); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteCommunityStore(ctx, id, by); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"community.store_create", "community.event_create", "community.event_update", "community.event_delete", "community.store_update", "community.store_delete"} {
		if n := countRows(t, s, "SELECT count(*) FROM audit_log WHERE action = '"+want+"'"); n != 1 {
			t.Errorf("%s audits = %d", want, n)
		}
	}
	if n := countRows(t, s, `SELECT count(*) FROM audit_log WHERE action = 'community.event_update' AND detail = '{"from":{"startsAt":"2027-01-02T15:00:00Z"},"to":{"startsAt":"2027-01-02T16:00:00Z"}}'`); n != 1 {
		t.Error("the event update audits only what changed")
	}
}

func TestCalendarEntries(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	by := ptr(int64(1))
	list, err := s.CalendarEntries(ctx)
	if err != nil || len(list) != 3 || list[0].Title != "Winterpause" || *list[0].EndsOn != "2027-01-04" {
		t.Fatalf("entries = %+v, %v", list, err)
	}
	id, err := s.CreateCalendarEntry(ctx, CalendarSettings{Title: "Playoffs", StartsOn: "2026-12-12", Kind: "league"}, by)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateCalendarEntry(ctx, id, CalendarSettings{Title: "Playoffs", StartsOn: "2026-12-13", Kind: "league"}, by); err != nil {
		t.Fatal(err)
	}
	if list, _ = s.CalendarEntries(ctx); list[0].ID != id || list[0].StartsOn != "2026-12-13" {
		t.Fatalf("entries = %+v", list)
	}
	if err := s.DeleteCalendarEntry(ctx, id, by); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteCalendarEntry(ctx, id, by); !errors.Is(err, ErrNoCalendarEntry) {
		t.Fatalf("delete twice = %v", err)
	}
}

func countRows(t *testing.T, s *Store, query string) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
