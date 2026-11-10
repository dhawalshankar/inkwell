// Package deckpdf prints a deck list as a PDF, for the judge's deck check
// (Regelwerk §3.2 (1)) and for published decks.
package deckpdf

import (
	"bytes"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-pdf/fpdf"

	"inkwell/internal/decks"
)

type Doc struct {
	// The deck's name, or "" for none.
	Title  string
	Player string
	Team   string
	Match  string
	// An ink label such as "Amber / Steel".
	Inks string
	Deck decks.Deck
}

var typeNames = map[string]string{
	"Character": "Charaktere", "Action": "Aktionen", "Item": "Gegenstände", "Location": "Orte", "": "Unbekannte Karten",
}

const (
	margin = 15.0
	width  = 210 - 2*margin
	row    = 5.0
)

func Render(d Doc) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(margin, margin, margin)
	pdf.SetAutoPageBreak(true, margin+5)
	// The core fonts only know a code page; cp1252 covers German and the
	// typographic quotes and dashes card names use. fold handles the rest.
	tr := pdf.UnicodeTranslatorFromDescriptor("cp1252")
	text := func(s string) string { return tr(fold(s)) }
	title := d.Title
	if title == "" {
		title = "Deck von " + d.Player
	}
	pdf.SetTitle(title, true)
	pdf.SetCreator("Inkwell", false)
	pdf.AliasNbPages("")
	pdf.SetFooterFunc(func() {
		pdf.SetY(-margin - 2)
		pdf.SetFont("Helvetica", "", 8)
		pdf.SetTextColor(110, 110, 110)
		pdf.CellFormat(width/2, 4, text(d.Player+" · "+d.Team), "", 0, "L", false, 0, "")
		pdf.CellFormat(width/2, 4, "Seite "+strconv.Itoa(pdf.PageNo())+"/{nb}", "", 0, "R", false, 0, "")
	})
	pdf.AddPage()

	pdf.SetFont("Helvetica", "B", 9)
	pdf.SetTextColor(110, 110, 110)
	pdf.CellFormat(width, 5, "DECKLISTE", "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "B", 18)
	pdf.SetTextColor(0, 0, 0)
	pdf.MultiCell(width, 8, text(title), "", "L", false)
	pdf.Ln(2)
	for _, f := range [][2]string{
		{"Spieler", d.Player}, {"Team", d.Team}, {"Spiel", d.Match}, {"Tinten", d.Inks},
		{"Karten", strconv.Itoa(d.Deck.Total)},
	} {
		if f[1] == "" {
			continue
		}
		pdf.SetFont("Helvetica", "B", 10)
		pdf.CellFormat(22, row, f[0], "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 10)
		pdf.MultiCell(width-22, row, text(f[1]), "", "L", false)
	}
	pdf.Ln(3)
	pdf.SetDrawColor(160, 160, 160)
	pdf.Line(margin, pdf.GetY(), margin+width, pdf.GetY())
	pdf.Ln(3)

	for _, g := range d.Deck.Groups {
		name, ok := typeNames[g.Type]
		if !ok {
			name = g.Type
		}
		pdf.SetFont("Helvetica", "B", 11)
		pdf.CellFormat(width, 7, text(name+" ("+strconv.Itoa(g.Count)+")"), "", 1, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 10)
		for _, e := range g.Entries {
			card, cost := e.Name, ""
			if e.Card != nil {
				card, cost = e.Card.FullName(), strconv.Itoa(e.Card.Cost)
			}
			pdf.CellFormat(10, row, strconv.Itoa(e.Count), "", 0, "R", false, 0, "")
			pdf.CellFormat(4, row, "", "", 0, "", false, 0, "")
			pdf.CellFormat(width-26, row, text(card), "", 0, "L", false, 0, "")
			pdf.CellFormat(12, row, cost, "", 1, "R", false, 0, "")
		}
		pdf.Ln(2)
	}
	var b bytes.Buffer
	err := pdf.Output(&b)
	return b.Bytes(), err
}

const cp1252Extras = "€‚ƒ„…†‡ˆ‰Š‹ŒŽ‘’“”•–—˜™š›œžŸ"

func inCP1252(r rune) bool {
	return r < 0x80 || r >= 0xA0 && r <= 0xFF || strings.ContainsRune(cp1252Extras, r)
}

// fold replaces what cp1252 can't show: a letter by its base letter, as
// decks.Key folds it (lowercase), anything else by "?".
func fold(s string) string {
	var b strings.Builder
	for _, r := range s {
		if inCP1252(r) {
			b.WriteRune(r)
			continue
		}
		f := decks.Key(string(r))
		if base, n := utf8.DecodeRuneInString(f); n == len(f) && n > 0 && inCP1252(base) {
			b.WriteRune(base)
		} else {
			b.WriteByte('?')
		}
	}
	return b.String()
}
