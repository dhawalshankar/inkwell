package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"inkwell/internal/decks"
)

func deckStore(t *testing.T) *Store {
	t.Helper()
	s := managerLeague(t)
	mustExec(t, s, `
		INSERT INTO players (id, slug, name) VALUES (7, 'fay', 'Fay');
		INSERT INTO rosters (season_id, player_id, team_id, role) VALUES (2, 7, 2, 'player');
		INSERT INTO sets (code, lorcast_id, name, released_at) VALUES
			('1', 'set_1', 'The First Chapter', '2023-08-18'), ('9', 'set_9', 'Fabled', '2025-08-29'),
			('10', 'set_10', 'Whispers in the Well', '2025-11-07');
		INSERT INTO cards (id, set_code, collector_number, name, version, match_key, cost, ink, inkable, types, rarity, core_legality) VALUES
			('c1', '1', '1', 'Develop Your Brain', NULL, 'develop your brain', 1, 'sapphire', 1, 'Action', 'Common', 'not_legal'),
			('c9', '9', '1', 'Develop Your Brain', NULL, 'develop your brain', 1, 'sapphire', 1, 'Action', 'Common', 'legal'),
			('c10', '10', '2', 'Goofy', 'Ghost Hunter', 'goofy - ghost hunter', 3, 'amber', 1, 'Character', 'Common', 'legal');`)
	return s
}

func TestSaveDeck(t *testing.T) {
	s := deckStore(t)
	ctx := context.Background()
	admin, _ := signUp(t, s, "admin@example.org", "admin")
	at := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	name := "Blaue Brille"
	w := DeckWrite{MatchID: 12, TeamID: 1, Slot: 1, PlayerID: 2, Name: &name, Inks: "amber_sapphire",
		List: "4 Goofy - Ghost Hunter", At: at, Open: true}

	v0, _ := s.DataVersion(ctx)
	created, err := s.SaveDeck(ctx, w, &admin.ID)
	if err != nil || !created {
		t.Fatalf("submit: %v %v", created, err)
	}
	if v, _ := s.DataVersion(ctx); v == v0 {
		t.Error("data_version unchanged")
	}
	action, target, detail := lastAudit(t, s)
	if action != "deck.submit" || target != "Spieltag 1: Soot Crows – Bramble Badgers" ||
		detail != `{"forced":false,"ink":"amber_sapphire","player":"Bo","slot":1,"team":"Soot Crows"}` {
		t.Errorf("audit %s %s %s", action, target, detail)
	}
	list, err := s.TeamDecks(ctx, 12, 1)
	if err != nil || len(list) != 1 || list[0].Player.Slug != "bo" || *list[0].Name != name ||
		*list[0].SubmittedAt != "2026-09-01T10:00:00Z" {
		t.Fatalf("decks %+v %v", list, err)
	}
	first := list[0].ID
	var edited, by *string
	if err := s.db.QueryRow(`SELECT m.edited_at, d.submitted_by FROM matches m JOIN deck_submissions d ON d.match_id = m.id
		WHERE m.id = 12`).Scan(&edited, &by); err != nil || edited == nil || by == nil {
		t.Errorf("edited_at %v, submitted_by %v, %v", edited, by, err)
	}

	w.PlayerID, w.Name, w.Forced = 1, nil, true
	if created, err := s.SaveDeck(ctx, w, &admin.ID); err != nil || created {
		t.Fatalf("replace: %v %v", created, err)
	}
	if action, _, detail := lastAudit(t, s); action != "deck.update" || !strings.Contains(detail, `"forced":true`) {
		t.Errorf("audit %s %s", action, detail)
	}
	if list, _ := s.TeamDecks(ctx, 12, 1); len(list) != 1 || list[0].ID != first || list[0].Name != nil || list[0].Player.ID != 1 {
		t.Errorf("replaced %+v", list)
	}

	for _, c := range []struct {
		name   string
		change func(*DeckWrite)
		want   error
	}{
		{"not rostered", func(w *DeckWrite) { w.Slot, w.PlayerID = 2, 7 }, ErrDeckPlayerNotRostered},
		{"erased", func(w *DeckWrite) { w.Slot, w.PlayerID = 2, 5 }, ErrDeckPlayerNotRostered},
		{"other slot", func(w *DeckWrite) { w.Slot = 2 }, ErrDeckPlayerTaken},
		{"result", func(w *DeckWrite) { w.MatchID = 13 }, ErrDeckLocked},
	} {
		cw := w
		c.change(&cw)
		if _, err := s.SaveDeck(ctx, cw, &admin.ID); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
	cw := w
	cw.MatchID, cw.Open = 13, false
	if _, err := s.SaveDeck(ctx, cw, &admin.ID); err != nil {
		t.Errorf("admin after the result: %v", err)
	}
	cw = w
	cw.Slot, cw.PlayerID = 2, 2
	if created, err := s.SaveDeck(ctx, cw, &admin.ID); err != nil || !created {
		t.Errorf("fill an empty slot: %v %v", created, err)
	}

	if err := s.DeleteDeck(ctx, 12, 1, 1, true, at, &admin.ID); err != nil {
		t.Fatal(err)
	}
	if action, _, detail := lastAudit(t, s); action != "deck.delete" || !strings.Contains(detail, `"player":"Ann"`) {
		t.Errorf("audit %s %s", action, detail)
	}
	if err := s.DeleteDeck(ctx, 12, 1, 1, true, at, &admin.ID); !errors.Is(err, ErrNoDeck) {
		t.Errorf("delete twice: %v", err)
	}
	if err := s.DeleteDeck(ctx, 13, 1, 1, true, at, &admin.ID); !errors.Is(err, ErrDeckLocked) {
		t.Errorf("delete after the result: %v", err)
	}
	mustExec(t, s, "INSERT INTO pairings (match_id, table_no, deck_a) VALUES (13, 1, ?)", lastDeck(t, s, 13))
	if err := s.DeleteDeck(ctx, 13, 1, 1, false, at, &admin.ID); !errors.Is(err, ErrDeckInUse) {
		t.Errorf("delete a paired deck: %v", err)
	}
}

func lastDeck(t *testing.T, s *Store, match int64) int64 {
	t.Helper()
	var id int64
	if err := s.db.QueryRow("SELECT max(id) FROM deck_submissions WHERE match_id = ?", match).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestDeckPlayers(t *testing.T) {
	s := deckStore(t)
	got, err := s.DeckPlayers(context.Background(), 2, 1)
	if err != nil || len(got) != 4 || got[0].Name != "Ann" || got[3].Slug != "di" {
		t.Fatalf("players %+v %v", got, err)
	}
}

func TestPrintings(t *testing.T) {
	s := deckStore(t)
	got, err := s.Printings(context.Background(), []string{"develop your brain", "goofy - ghost hunter", "nobody"})
	if err != nil || len(got) != 2 || len(got["develop your brain"]) != 2 ||
		got["develop your brain"][1] != (decks.Printing{Set: "9", Core: "legal"}) {
		t.Fatalf("printings %+v %v", got, err)
	}
}

func TestSeasonFormat(t *testing.T) {
	s := deckStore(t)
	ctx := context.Background()
	f, err := s.SeasonFormat(ctx, 2)
	if err != nil || f.LegalSets != nil || f.BannedCards == nil || len(f.BannedCards) != 0 {
		t.Fatalf("default format %+v %v", f, err)
	}
	if _, err := s.SeasonFormat(ctx, 9); !errors.Is(err, ErrNoSeason) {
		t.Errorf("unknown season: %v", err)
	}

	err = s.SetSeasonFormat(ctx, 2, decks.Format{LegalSets: []string{"10", "9", "10"}, BannedCards: []string{"goofy – ghost  hunter"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	f, _ = s.SeasonFormat(ctx, 2)
	if strings.Join(f.LegalSets, ",") != "9,10" || strings.Join(f.BannedCards, ",") != "Goofy - Ghost Hunter" {
		t.Errorf("format %+v", f)
	}
	action, target, detail := lastAudit(t, s)
	if action != "season.format" || target != "Saison 2" ||
		detail != `{"from":{"bannedCards":"–","legalSets":"Kernformat"},"to":{"bannedCards":"Goofy - Ghost Hunter","legalSets":"9, 10"}}` {
		t.Errorf("audit %s %s %s", action, target, detail)
	}
	if err := s.SetSeasonFormat(ctx, 2, decks.Format{LegalSets: []string{"9", "10"}, BannedCards: []string{"Goofy - Ghost Hunter"}}, nil); err != nil {
		t.Fatal(err)
	}
	var formats int
	if err := s.db.QueryRow("SELECT count(*) FROM audit_log WHERE action = 'season.format'").Scan(&formats); err != nil || formats != 1 {
		t.Errorf("an unchanged format was audited: %d %v", formats, err)
	}

	var setErr *UnknownSetError
	if err := s.SetSeasonFormat(ctx, 2, decks.Format{LegalSets: []string{"9", "77"}}, nil); !errors.As(err, &setErr) || setErr.Code != "77" {
		t.Errorf("unknown set: %v", err)
	}
	var cardErr *UnknownCardError
	if err := s.SetSeasonFormat(ctx, 2, decks.Format{BannedCards: []string{"Nobody"}}, nil); !errors.As(err, &cardErr) || cardErr.Name != "Nobody" {
		t.Errorf("unknown card: %v", err)
	}
	if err := s.SetSeasonFormat(ctx, 9, decks.Format{}, nil); !errors.Is(err, ErrNoSeason) {
		t.Errorf("unknown season: %v", err)
	}
	if err := s.SetSeasonFormat(ctx, 2, decks.Format{BannedCards: []string{}}, nil); err != nil {
		t.Fatal(err)
	}
	if f, _ := s.SeasonFormat(ctx, 2); f.LegalSets != nil || len(f.BannedCards) != 0 {
		t.Errorf("reset format %+v", f)
	}
}

func TestSets(t *testing.T) {
	s := deckStore(t)
	got, err := s.Sets(context.Background())
	if err != nil || len(got) != 3 || got[0].Code != "10" || got[2].Code != "1" {
		t.Fatalf("sets %+v %v", got, err)
	}
}

func TestDeckRulesInsideTheWrite(t *testing.T) {
	s := deckStore(t)
	ctx := context.Background()
	start := time.Date(2026, 10, 1, 18, 0, 0, 0, time.UTC)
	mustExec(t, s, "UPDATE matches SET scheduled_at = '2026-10-01T18:00:00Z' WHERE id = 12")
	w := DeckWrite{MatchID: 12, TeamID: 1, Slot: 1, PlayerID: 1, Inks: "amber", List: "4 Goofy - Ghost Hunter",
		At: start.Add(-time.Hour), Open: true}
	if _, err := s.SaveDeck(ctx, w, nil); err != nil {
		t.Fatal(err)
	}
	// The API read the match while it was still fully open; the write comes after T-30.
	w.At = start.Add(-29 * time.Minute)
	if _, err := s.SaveDeck(ctx, w, nil); !errors.Is(err, ErrDeckSlotTaken) {
		t.Errorf("replace after T-30: %v", err)
	}
	if err := s.DeleteDeck(ctx, 12, 1, 1, true, w.At, nil); !errors.Is(err, ErrDeckSlotTaken) {
		t.Errorf("delete after T-30: %v", err)
	}
	empty := w
	empty.Slot, empty.PlayerID = 2, 2
	if created, err := s.SaveDeck(ctx, empty, nil); err != nil || !created {
		t.Errorf("fill an empty slot after T-30: %v %v", created, err)
	}
	empty.Slot, empty.PlayerID, empty.At = 3, 3, start
	if _, err := s.SaveDeck(ctx, empty, nil); !errors.Is(err, ErrDeckLocked) {
		t.Errorf("fill at T: %v", err)
	}
	admin := w
	admin.Open = false
	if _, err := s.SaveDeck(ctx, admin, nil); err != nil {
		t.Errorf("admin after T-30: %v", err)
	}
	if err := s.DeleteDeck(ctx, 12, 1, 2, false, start.Add(time.Hour), nil); err != nil {
		t.Errorf("admin delete after T: %v", err)
	}
}
