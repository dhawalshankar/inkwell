package decks

import (
	"fmt"
	"strings"
	"testing"
)

var fillerInks = []string{"amber", "sapphire", "ruby"}

func validationCards() (map[string]Card, map[string][]Printing) {
	cards := map[string]Card{}
	printings := map[string][]Printing{}
	add := func(name, version, ink string, p ...Printing) {
		card := Card{Name: name, Version: version, Ink: ink}
		key := Key(card.FullName())
		cards[key], printings[key] = card, p
	}
	for _, ink := range fillerInks {
		for i := 1; i <= 15; i++ {
			add(ink+" filler", fmt.Sprint(i), ink, Printing{"10", "legal"})
		}
	}
	add("Ariel", "On Human Legs", "amber", Printing{"9", "legal"})
	add("Simba", "King in the Making", "amber", Printing{"10", "legal"})
	add("Develop Your Brain", "", "sapphire", Printing{"1", "not_legal"}, Printing{"9", "legal"})
	add("Mad Hatter", "Unruly Eccentric", "emerald_ruby", Printing{"D23", "legal"})
	add("Brooklyn", "Second in Command", "ruby", Printing{"10", "legal"})
	add("Félix Madrigal", "Fun-Loving Family Man", "amber", Printing{"4", "not_legal"})
	add("Hiram Flaversham", "Toymaker", "amber", Printing{"1", "banned"}, Printing{"9", "legal"})
	return cards, printings
}

// fill is copies cards of an ink, four of each filler card.
func fill(ink string, copies int) []string {
	var out []string
	for i := 1; copies > 0; i++ {
		n := min(copies, 4)
		out = append(out, fmt.Sprintf("%d %s filler - %d", n, ink, i))
		copies -= n
	}
	return out
}

func list(parts ...[]string) List {
	var lines []string
	for _, p := range parts {
		lines = append(lines, p...)
	}
	return Parse(strings.Join(lines, "\n"))
}

func line(s string) []string { return []string{s} }

func codes(c Check) string {
	var out []string
	for _, p := range c.Problems {
		s := p.Code
		if p.Card != "" {
			s += " " + p.Card
		}
		if p.Count != 0 {
			s += fmt.Sprintf(" %d", p.Count)
		}
		out = append(out, s)
	}
	return strings.Join(out, "; ")
}

func TestValidate(t *testing.T) {
	cards, printings := validationCards()
	base := func(extra string) List {
		return list(line("Characters"), fill("amber", 32), fill("sapphire", 24), line(extra))
	}
	core := Format{}
	for _, c := range []struct {
		name     string
		list     List
		format   Format
		problems string
		ink      string
	}{
		{"valid", base("4 sapphire filler - 7"), core, "", "amber_sapphire"},
		{"59 cards", base("3 sapphire filler - 7"), core, "too_few 59", "amber_sapphire"},
		{"five copies", list(fill("amber", 31), line("5 Simba - King in the Making"), fill("sapphire", 24)), core,
			"too_many_copies Simba - King in the Making 5", "amber_sapphire"},
		{"three inks", base("4 Brooklyn - Second in Command"), core, "inks 3", "amber_ruby_sapphire"},
		{"a dual-ink card counts both inks", list(line("4 Mad Hatter - Unruly Eccentric"), fill("ruby", 56)),
			core, "", "emerald_ruby"},
		{"a dual-ink card in a mono deck", list(line("4 Mad Hatter - Unruly Eccentric"), fill("amber", 56)),
			core, "inks 3", "amber_emerald_ruby"},
		{"unknown", base("4 Ariel - Spectacular Singer"), core, "unknown_card Ariel - Spectacular Singer", "amber_sapphire"},
		{"not legal in core", base("4 Felix Madrigal – Fun-Loving Family Man"), core,
			"not_legal Félix Madrigal - Fun-Loving Family Man", "amber_sapphire"},
		{"not legal in sets mode", base("4 Ariel - On Human Legs"), Format{LegalSets: []string{"10", "11"}},
			"not_legal Ariel - On Human Legs", "amber_sapphire"},
		{"a reprint is legal through the newer set", base("4 Develop Your Brain"),
			Format{LegalSets: []string{"9", "10"}}, "", "amber_sapphire"},
		{"a reprint is legal in core", base("4 Develop Your Brain"), core, "", "amber_sapphire"},
		{"banned by the season", base("4 Develop Your Brain"), Format{BannedCards: []string{"Develop your Brain"}},
			"banned Develop Your Brain", "amber_sapphire"},
		{"banned in core", base("4 Hiram Flaversham - Toymaker"), core, "banned Hiram Flaversham - Toymaker", "amber_sapphire"},
		{"a set format ignores core bans", base("4 Hiram Flaversham - Toymaker"), Format{LegalSets: []string{"9", "10"}},
			"", "amber_sapphire"},
		{"empty", list(), core, "too_few; inks", ""},
	} {
		got := Validate(c.list, cards, printings, c.format)
		if p := codes(got); p != c.problems || got.Ink != c.ink || got.Valid != (c.problems == "") {
			t.Errorf("%s: valid %v, ink %q, problems %q; want ink %q, problems %q", c.name, got.Valid, got.Ink, p, c.ink, c.problems)
		}
	}
}

func TestValidateCards(t *testing.T) {
	cards, printings := validationCards()
	got := Validate(list(line("4 ariel - on human legs"), line("2 Nobody"), line("3 Felix Madrigal - Fun-Loving Family Man")),
		cards, printings, Format{})
	want := "[{Ariel - On Human Legs 4 true true} {Nobody 2 false false} {Félix Madrigal - Fun-Loving Family Man 3 true false}]"
	if fmt.Sprint(got.Cards) != want || got.Total != 9 {
		t.Errorf("cards %v, total %d", got.Cards, got.Total)
	}
}
