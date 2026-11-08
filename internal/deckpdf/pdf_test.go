package deckpdf

import (
	"bytes"
	"strings"
	"testing"

	"inkwell/internal/decks"
)

func TestFold(t *testing.T) {
	for in, want := range map[string]string{
		"Félix Madrigal – Fun-Loving Family Man": "Félix Madrigal – Fun-Loving Family Man",
		"General’s Son € Œuvre":                  "General’s Son € Œuvre",
		"Ōkami Łucja":                            "okami lucja",
		"Stern ★":                                "Stern ?",
	} {
		if got := fold(in); got != want {
			t.Errorf("fold(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRender(t *testing.T) {
	cards := map[string]decks.Card{}
	for _, c := range []decks.Card{
		{Name: "Ariel", Version: "On Human Legs", Cost: 4, Ink: "amber", Types: []string{"Character"}},
		{Name: "Ōkami", Version: "Sun ★", Cost: 2, Ink: "steel", Types: []string{"Action", "Song"}},
	} {
		cards[decks.Key(c.FullName())] = c
	}
	var lines []string
	for range 40 {
		lines = append(lines, "4 Ariel - On Human Legs", "2 Ōkami - Sun ★", "1 Somebody Unknown")
	}
	deck := decks.Build(decks.Parse(strings.Join(lines, "\n")), cards)
	out, err := Render(Doc{Title: "Steel Ariel", Player: "Ann Ōta", Team: "Soot Crows", Match: "Soot Crows vs Bramble Badgers · Spieltag 2",
		Inks: "Amber / Steel", Deck: deck})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out, []byte("%PDF-")) || !bytes.Contains(out, []byte("%%EOF")) {
		t.Fatalf("not a PDF: %q…", out[:min(len(out), 20)])
	}
}
