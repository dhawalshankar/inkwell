package sanitize

import (
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
)

var (
	teamAdjectives = []string{
		"Kobalt", "Zinnober", "Indigo", "Ocker", "Purpur", "Silber", "Kupfer", "Granit", "Nebel", "Polar",
		"Morgen", "Abend", "Sturm", "Funken", "Quarz", "Basalt", "Lehm", "Moos", "Asche", "Glut",
		"Harz", "Birken", "Ahorn", "Eschen", "Kiesel", "Wolken", "Regen", "Frost", "Sonnen", "Mond",
	}
	teamNouns = []string{
		"Kraniche", "Dachse", "Marder", "Otter", "Falken", "Hasen", "Igel", "Luchse", "Molche", "Reiher",
		"Robben", "Schwalben", "Uhus", "Wiesel", "Zaunkoenige", "Elche", "Gemsen", "Hummeln", "Kauze", "Lerchen",
		"Meisen", "Nattern", "Pirole", "Rehe", "Stare", "Tauben", "Unken", "Wachteln", "Zander", "Barsche",
	}
)

// identity is the synthetic name, slug and short name of a team, or the name
// and slug of a player.
type identity struct {
	Name, Slug, Short string
}

type original struct {
	ID         int64
	Name, Slug string
}

// byNameOrder sorts as the standings and the ELO ranking break their last ties
// (lowercased name, then slug), so handing out synthetic names in sorted order
// keeps every tie where it was.
func byNameOrder(list []original) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := strings.ToLower(list[i].Name), strings.ToLower(list[j].Name)
		if a != b {
			return a < b
		}
		return list[i].Slug < list[j].Slug
	})
}

// teamIdentities gives every team a synthetic name. The seed picks the names;
// avoid holds lowercased real values no name may contain.
func teamIdentities(teams []original, seed uint64, avoid []string) (map[int64]identity, error) {
	var pool []string
	for _, a := range teamAdjectives {
		for _, n := range teamNouns {
			name := a + " " + n
			if !containsAnyWord(strings.ToLower(name), avoid) {
				pool = append(pool, name)
			}
		}
	}
	if len(pool) < len(teams) {
		return nil, fmt.Errorf("only %d synthetic team names for %d teams", len(pool), len(teams))
	}
	rng := rand.New(rand.NewPCG(seed, 0x7465616d))
	rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	names := pool[:len(teams)]
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })

	sorted := append([]original(nil), teams...)
	byNameOrder(sorted)
	out := make(map[int64]identity, len(teams))
	for i, t := range sorted {
		words := strings.Fields(names[i])
		out[t.ID] = identity{
			Name:  names[i],
			Slug:  strings.ToLower(strings.Join(words, "-")),
			Short: strings.ToUpper(words[0][:2] + words[1][:1]),
		}
	}
	return out, nil
}

func playerIdentities(players []original) map[int64]identity {
	sorted := append([]original(nil), players...)
	byNameOrder(sorted)
	width := max(3, len(fmt.Sprint(len(sorted))))
	out := make(map[int64]identity, len(sorted))
	for i, p := range sorted {
		n := fmt.Sprintf("%0*d", width, i+1)
		out[p.ID] = identity{Name: "Testspieler " + n, Slug: "testspieler-" + n}
	}
	return out
}

// denseIDs renumbers ids 1…n in their original order, so every ORDER BY id
// still sorts the same way.
func denseIDs(ids []int64) map[int64]int64 {
	sorted := append([]int64(nil), ids...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	out := make(map[int64]int64, len(sorted))
	for i, id := range sorted {
		out[id] = int64(i + 1)
	}
	return out
}
