package league

import (
	"slices"
	"strings"
)

var inkNames = map[string]string{
	"amber": "Amber", "amethyst": "Amethyst", "emerald": "Emerald",
	"ruby": "Ruby", "sapphire": "Sapphire", "steel": "Steel",
}

// Inks names the inks of a combo id such as "amber_steel" (one ink for mono decks).
// Unknown parts are kept as they are.
func Inks(combo string) []string {
	parts := strings.Split(combo, "_")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if name, ok := inkNames[p]; ok {
			out = append(out, name)
		} else if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// InkLabel is the original's label for a combo, e.g. "Amber / Steel".
func InkLabel(combo string) string { return strings.Join(Inks(combo), " / ") }

// Combo is the canonical id of a combo: its inks sorted alphabetically, so
// "ruby_amethyst" (the original's order) and "amethyst_ruby" are one combo.
func Combo(id string) string {
	parts := strings.Split(id, "_")
	slices.Sort(parts)
	return strings.Join(slices.Compact(parts), "_")
}
