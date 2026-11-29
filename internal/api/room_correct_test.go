package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"inkwell/internal/cards"
	"inkwell/internal/draft"
)

// Sixty legal cards from the Lorcast fixture, in two inks.
const correctedList = `4 Higgins - Undercover Officer
4 Goofy - Ghost Hunter
4 Simba - King in the Making
4 Gosalyn Mallard - The Quiverwing Quack
4 Bullseye - Loyal Horse
4 Dale - Excited Friend
4 Dolores Madrigal - Hears Everything
4 Isabela Madrigal - Kind Cultivator
4 Inspector Tezuka - Resolute Officer
4 Hudson - Determined Reader
4 Zeus - Missing His Spark
4 Mother Will Protect You
4 Besties, Assemble!
4 Powhatan's Staff
4 Atlantica - Concert Hall`

func correction(list string) string {
	body, _ := json.Marshal(map[string]string{"list": list})
	return string(body)
}

// The judge sees the full lists from the deadline on and can correct one
// during the deck check; the deck then waits for approval again.
func TestRoomJudgeCorrectsADecklist(t *testing.T) {
	f := roomAPI(t, "regular")
	if _, err := cards.Sync(context.Background(), f.s, cards.DirSource("../../testdata/lorcast")); err != nil {
		t.Fatal(err)
	}
	const path = "/api/room/1/decks/7101/correct"
	slot := func(v draft.View) draft.Slot { return v.Decks.A[0] }

	// Before the lists' deadline the judge can't read the deck, so can't correct it either.
	at(f.a, roomKickoff.Add(-2*time.Hour))
	wantStatus(t, post(t, f.a, path, correction(correctedList), f.judge...), http.StatusNotFound, "not_found")

	at(f.a, roomKickoff.Add(-50*time.Minute))
	if v := roomView(t, f.a, f.judge); slot(v).List == nil || *slot(v).List != "4 SECRET-A1" {
		t.Fatalf("the judge's view of deck 7101 = %+v", slot(v))
	}
	roomPost(t, f, f.judge, "/decks/7101/approve", `{}`)

	// Only the match's judge and admins, and only a list that follows the rules.
	// Whoever can't read the list gets the same answer as for no deck; its own team is told who corrects.
	wantStatus(t, post(t, f.a, path, correction(correctedList), f.ma...), http.StatusForbidden, "forbidden")
	for _, who := range [][]string{nil, f.mb, f.otherJudge, f.plainAccount} {
		wantStatus(t, post(t, f.a, path, correction(correctedList), who...), http.StatusNotFound, "not_found")
	}
	wantStatus(t, post(t, f.a, path, correction(" "), f.judge...), http.StatusBadRequest, "bad_request")
	rec := post(t, f.a, path, correction("4 Goofy - Ghost Hunter\n5 Not A Card"), f.judge...)
	wantStatus(t, rec, http.StatusBadRequest, "invalid_deck")
	if !strings.Contains(rec.Body.String(), "unbekannte Karte: Not A Card") || !strings.Contains(rec.Body.String(), `"field":"list"`) {
		t.Fatal(rec.Body)
	}

	rec = post(t, f.a, path, correction(correctedList), f.judge...)
	wantStatus(t, rec, http.StatusOK, "")
	got := slot(decode[draft.View](t, rec.Body.Bytes()))
	if got.List == nil || !strings.HasPrefix(*got.List, "4 Higgins") || got.Status != draft.StatusPending || got.Late ||
		got.Player == nil || got.Player.Name != "Pia Eins" || got.Ink == nil || *got.Ink != "amber_steel" {
		t.Fatalf("after the correction = %+v", got)
	}
	if e := hasAudit(t, f.s, "deck.correct"); e == nil || e.Detail == nil || !strings.Contains(*e.Detail, "Pia Eins") {
		t.Fatalf("audit entry = %+v", e)
	}
	// The team sees the corrected list as its own.
	own := decode[managerDecksJSON](t, get(t, f.a, "/api/manager/team/crows/matches/1/decks", f.ma...).Body.Bytes()).Own
	if own[0].Approved || own[0].Rejected || !strings.HasPrefix(own[0].List, "4 Higgins") {
		t.Fatalf("the team's deck = %+v", own[0])
	}

	// Once the seeding has begun, lists are final.
	f.toPickStart(t)
	wantStatus(t, post(t, f.a, path, correction(correctedList), f.judge...), http.StatusConflict, "conflict")
}
