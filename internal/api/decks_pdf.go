package api

import (
	"context"
	"net/http"
	"strconv"

	"inkwell/internal/deckpdf"
	"inkwell/internal/decks"
	"inkwell/internal/league"
)

type deckPDFDoc struct {
	name                      *string
	player, team, match, inks string
}

func (a *API) deckPDFBytes(ctx context.Context, list string, d deckPDFDoc) ([]byte, error) {
	l := decks.Parse(list)
	keys := make([]string, len(l.Lines))
	for i, line := range l.Lines {
		keys[i] = line.Key
	}
	cards, err := a.store.CardsByKey(ctx, keys)
	if err != nil {
		return nil, err
	}
	return deckpdf.Render(deckpdf.Doc{
		Title: deref(d.name), Player: d.player, Team: d.team, Match: d.match, Inks: league.InkLabel(d.inks),
		Deck: decks.Build(l, cards),
	})
}

func writePDF(w http.ResponseWriter, filename string, pdf []byte) {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="`+filename+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(pdf)))
	w.Write(pdf)
}

// deckPDF is a public deck as a PDF, once the deck itself is public.
func (a *API) deckPDF(w http.ResponseWriter, r *http.Request) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return BadRequest("Die Deck-ID muss eine positive Zahl sein")
	}
	d, err := a.store.PublicDeck(r.Context(), id)
	if err != nil {
		return err
	}
	if d == nil {
		return NotFound("Dieses Deck gibt es nicht oder es ist noch nicht öffentlich")
	}
	m := d.Match
	pdf, err := a.deckPDFBytes(r.Context(), d.List, deckPDFDoc{
		name: d.Name, player: d.Owner.Name, team: d.Team.Name, inks: d.Inks,
		match: matchLabelOf(m.TeamA.Name, m.TeamB.Name, m.Stage, m.MatchdayNo) + " (" + m.SeasonName + ")",
	})
	if err != nil {
		return err
	}
	writePDF(w, "deck-"+strconv.FormatInt(id, 10)+".pdf", pdf)
	return nil
}
