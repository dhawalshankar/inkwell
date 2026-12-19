package league

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func duelRows(prefix string, n int) []DuelRow {
	out := make([]DuelRow, n)
	for i, r := range rows(prefix, n) {
		r.Played = n - 1
		out[i] = DuelRow{StandingRow: r}
	}
	return out
}

func TestSeedFinals(t *testing.T) {
	got, err := SeedFinals(duelRows("a", 12))
	if err != nil || got != [2]Pairing{{"a1", "a4"}, {"a2", "a3"}} {
		t.Errorf("SeedFinals = %v, %v", got, err)
	}

	tiedAtCut := duelRows("a", 12)
	tiedAtCut[4].Rank, tiedAtCut[3].Unresolved, tiedAtCut[4].Unresolved = 4, true, true
	tiedInside := duelRows("a", 12)
	tiedInside[2].Rank = 2
	tiedBelow := duelRows("a", 12)
	tiedBelow[5].Rank = 5
	incomplete := duelRows("a", 12)
	incomplete[7].Played = 10
	for name, tc := range map[string]struct {
		rows []DuelRow
		err  error
	}{
		"tie between #4 and #5": {tiedAtCut, ErrAmbiguousPosition},
		"tie between #2 and #3": {tiedInside, ErrAmbiguousPosition},
		"missing result":        {incomplete, ErrIncompleteTable},
		"short table":           {duelRows("a", 3), ErrIncompleteTable},
		"tie between #5 and #6": {tiedBelow, nil},
	} {
		if _, err := SeedFinals(tc.rows); !errors.Is(err, tc.err) || (tc.err == nil) != (err == nil) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.err)
		}
	}
}

func qualifiers(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("q%d", i+1)
	}
	return out
}

func placed(ps []Placement) string {
	var s []string
	for _, p := range ps {
		s = append(s, p.Team)
	}
	return strings.Join(s, " ")
}

func sorted(s []string) []string {
	s = slices.Clone(s)
	slices.Sort(s)
	return s
}

func TestTransitionBetween(t *testing.T) {
	for _, tc := range []struct {
		from, to CompetitionFormat
		want     TransitionKind
	}{
		{FormatLegacy, FormatDACH2027, TransitionExpansion2027},
		{FormatDACH2027, FormatDACH2027, TransitionRegular},
		{FormatLegacy, FormatLegacy, ""},
		{FormatDACH2027, FormatLegacy, ""},
	} {
		got, err := TransitionBetween(tc.from, tc.to)
		if got != tc.want || (tc.want == "") != errors.Is(err, ErrNoTransition) {
			t.Errorf("TransitionBetween(%q, %q) = %q, %v", tc.from, tc.to, got, err)
		}
	}
}

func TestExpansion2027AllWinnerCombinations(t *testing.T) {
	in := TransitionInput{Division1: rows("a", 10), Division2: rows("b", 10), Qualifier: qualifiers(7)}
	p, err := PreviewTransition(TransitionExpansion2027, in)
	if err != nil {
		t.Fatal(err)
	}
	if placed(p.Division1) != "a1 a2 a3 a4 a5 a6 a7 a8 a9 b1 b2" ||
		placed(p.Division2) != "b4 b5 b6 b7 b8 b9 q1 q2 q3 q4" || len(p.Out) != 0 {
		t.Fatalf("preview = %+v", p)
	}
	if len(p.Ties) != 2 ||
		p.Ties[0] != (RelegationTie{TieDivision1Division2, Placement{LevelDivision1, 10, "a10"}, Placement{LevelDivision2, 3, "b3"}}) ||
		p.Ties[1] != (RelegationTie{TieDivision2Qualifier, Placement{LevelDivision2, 10, "b10"}, Placement{LevelQualifier, 5, "q5"}}) {
		t.Fatalf("ties = %+v", p.Ties)
	}

	for _, tc := range []struct {
		w1, w2        string
		in1, in2, out string
	}{
		{"a10", "b10", "a10", "b3 b10", ""},
		{"a10", "q5", "a10", "b3 q5", "b10"},
		{"b3", "b10", "b3", "a10 b10", ""},
		{"b3", "q5", "b3", "a10 q5", "b10"},
	} {
		res, err := p.Resolve(map[string]string{TieDivision1Division2: tc.w1, TieDivision2Qualifier: tc.w2})
		if err != nil {
			t.Fatalf("%s/%s: %v", tc.w1, tc.w2, err)
		}
		if len(res.Division1) != 12 || len(res.Division2) != 12 {
			t.Errorf("%s/%s: %d and %d teams", tc.w1, tc.w2, len(res.Division1), len(res.Division2))
		}
		if res.Division1[11] != tc.in1 || strings.Join(res.Division2[10:], " ") != tc.in2 || strings.Join(res.Out, " ") != tc.out {
			t.Errorf("%s/%s = %+v", tc.w1, tc.w2, res)
		}
		all := append(slices.Clone(res.Division1), res.Division2...)
		if len(slices.Compact(sorted(all))) != 24 {
			t.Errorf("%s/%s: duplicate team in %v", tc.w1, tc.w2, all)
		}
	}
}

func TestRegularTransition2028(t *testing.T) {
	in := TransitionInput{Division1: rows("a", 12), Division2: rows("b", 12), Qualifier: qualifiers(8)}
	p, err := PreviewTransition(TransitionRegular, in)
	if err != nil {
		t.Fatal(err)
	}
	if placed(p.Division1) != "a1 a2 a3 a4 a5 a6 a7 a8 a9 b1 b2" ||
		placed(p.Division2) != "a11 a12 b4 b5 b6 b7 b8 b9 q1 q2" || placed(p.Out) != "b11 b12" {
		t.Fatalf("preview = %+v", p)
	}
	if p.Ties[0].Upper.Team != "a10" || p.Ties[0].Lower.Team != "b3" || p.Ties[1].Upper.Team != "b10" || p.Ties[1].Lower.Team != "q3" {
		t.Fatalf("ties = %+v", p.Ties)
	}
	res, err := p.Resolve(map[string]string{TieDivision1Division2: "b3", TieDivision2Qualifier: "q3"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Division1) != 12 || len(res.Division2) != 12 || res.Division1[11] != "b3" ||
		strings.Join(res.Division2[10:], " ") != "a10 q3" || strings.Join(res.Out, " ") != "b11 b12 b10" {
		t.Errorf("result = %+v", res)
	}
}

func TestExpansionCannotRecur(t *testing.T) {
	// A DACH 2027 season only ever leads into the regular transition, and the
	// expansion refuses 12-team tables.
	if kind, _ := TransitionBetween(FormatDACH2027, FormatDACH2027); kind == TransitionExpansion2027 {
		t.Fatal("expansion after a DACH 2027 season")
	}
	_, err := PreviewTransition(TransitionExpansion2027, TransitionInput{Division1: rows("a", 12), Division2: rows("b", 12), Qualifier: qualifiers(5)})
	if !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("expansion of 12-team tables: err = %v", err)
	}
}

func TestPreviewTransitionRefusesBadInput(t *testing.T) {
	dupe := rows("b", 10)
	dupe[5].Team.Slug = "a1"
	dupeQualifier := qualifiers(5)
	dupeQualifier[2] = "b4"
	tiedAt9 := rows("a", 10)
	tiedAt9[9].Rank = 9
	tiedAt3 := rows("b", 10)
	tiedAt3[3].Rank = 3
	tiedAt5 := rows("a", 10)
	tiedAt5[5].Rank = 5
	for name, tc := range map[string]struct {
		kind TransitionKind
		in   TransitionInput
		err  error
	}{
		"unknown kind":       {"swap", TransitionInput{rows("a", 10), rows("b", 10), qualifiers(5)}, ErrInvalidTransition},
		"short division":     {TransitionExpansion2027, TransitionInput{rows("a", 9), rows("b", 10), qualifiers(5)}, ErrInvalidTransition},
		"short qualifier":    {TransitionExpansion2027, TransitionInput{rows("a", 10), rows("b", 10), qualifiers(4)}, ErrInvalidTransition},
		"team in two levels": {TransitionExpansion2027, TransitionInput{rows("a", 10), dupe, qualifiers(5)}, ErrInvalidTransition},
		"qualifier in Liga":  {TransitionExpansion2027, TransitionInput{rows("a", 10), rows("b", 10), dupeQualifier}, ErrInvalidTransition},
		"tie at the cut":     {TransitionExpansion2027, TransitionInput{tiedAt9, rows("b", 10), qualifiers(5)}, ErrAmbiguousPosition},
		"tie at #3/#4":       {TransitionExpansion2027, TransitionInput{rows("a", 10), tiedAt3, qualifiers(5)}, ErrAmbiguousPosition},
		"tie inside a zone":  {TransitionExpansion2027, TransitionInput{tiedAt5, rows("b", 10), qualifiers(5)}, nil},
	} {
		if _, err := PreviewTransition(tc.kind, tc.in); !errors.Is(err, tc.err) || (tc.err == nil) != (err == nil) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.err)
		}
	}
}

func TestResolveRefusesBadResults(t *testing.T) {
	p, err := PreviewTransition(TransitionExpansion2027, TransitionInput{rows("a", 10), rows("b", 10), qualifiers(5)})
	if err != nil {
		t.Fatal(err)
	}
	for name, winners := range map[string]map[string]string{
		"missing result": {TieDivision1Division2: "a10"},
		"wrong team":     {TieDivision1Division2: "a9", TieDivision2Qualifier: "q5"},
		"swapped ties":   {TieDivision1Division2: "q5", TieDivision2Qualifier: "a10"},
		"unknown tie":    {TieDivision1Division2: "a10", TieDivision2Qualifier: "q5", "extra": "q1"},
	} {
		if _, err := p.Resolve(winners); !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
