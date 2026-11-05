package league

import "testing"

func TestCombo(t *testing.T) {
	for in, want := range map[string]string{
		"ruby_amethyst": "amethyst_ruby", "amethyst_ruby": "amethyst_ruby", "steel": "steel",
		"steel_steel": "steel", "sapphire_amber": "amber_sapphire",
	} {
		if got := Combo(in); got != want {
			t.Errorf("Combo(%q) = %q, want %q", in, got, want)
		}
	}
}
