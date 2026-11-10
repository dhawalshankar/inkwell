package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func outcomeSlugs(teams []OutcomeTeam) string {
	slugs := make([]string, len(teams))
	for i, t := range teams {
		slugs[i] = t.Team.Slug
	}
	slices.Sort(slugs)
	return strings.Join(slugs, " ")
}

func entrySlugs(t *testing.T, s *Store, seasonID int64, division int, except string) string {
	t.Helper()
	got := rows(t, s, fmt.Sprintf(`SELECT t.slug FROM season_teams st JOIN teams t ON t.id = st.team_id
		WHERE st.season_id = %d AND st.division = %d AND NOT st.is_qualifier ORDER BY t.slug`, seasonID, division))
	var out []string
	for _, slug := range strings.Split(got, "\n") {
		if slug != "" && slug != except {
			out = append(out, slug)
		}
	}
	return strings.Join(out, " ")
}

// The demo's Saison 2 was entered by hand from Saison 1's table and
// relegation, plus one new team, neulandfahrer.
func TestSeasonOutcomeMatchesTheDemosNextSeason(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	o, err := s.SeasonOutcome(ctx, season(t, s, 1))
	if err != nil {
		t.Fatal(err)
	}
	if !o.Decided() {
		t.Fatalf("Saison 1 open: %v", o.Open)
	}
	if got, want := outcomeSlugs(o.Div1), entrySlugs(t, s, 2, 1, ""); got != want {
		t.Errorf("Division 1:\n got %s\nwant %s", got, want)
	}
	if got, want := outcomeSlugs(o.Div2), entrySlugs(t, s, 2, 2, "neulandfahrer"); got != want {
		t.Errorf("Division 2:\n got %s\nwant %s", got, want)
	}
	// Division 2's last team, and the loser of the qualifier relegation.
	if got := outcomeSlugs(o.Out); got != "die-zauberlehrlinge spaetzuender" {
		t.Errorf("out: %s", got)
	}

	// Saison 2 already has all of it.
	applied, err := s.ApplyOutcome(ctx, season(t, s, 1), 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	if applied.Entered != 0 || applied.Moved != 0 || applied.Kept != 19 || len(applied.Conflicts) != 0 {
		t.Errorf("into Saison 2: %+v", applied)
	}
	// A fresh season gets every entry, and the qualifier team joins the league.
	mustExec(t, s, "INSERT INTO seasons (id, name, starts_on) VALUES (3, 'Saison 3', '2027-09-06')")
	mustExec(t, s, "UPDATE teams SET active = 0 WHERE slug = 'morgentau-muenster'")
	applied, err = s.ApplyOutcome(ctx, season(t, s, 1), 3, nil)
	if err != nil {
		t.Fatal(err)
	}
	if applied.Entered != 19 || applied.Moved != 0 {
		t.Errorf("into Saison 3: %+v", applied)
	}
	if got := entrySlugs(t, s, 3, 2, ""); got != outcomeSlugs(o.Div2) {
		t.Errorf("Saison 3 Division 2: %s", got)
	}
	if got := rows(t, s, "SELECT active FROM teams WHERE slug = 'morgentau-muenster'"); got != "1" {
		t.Errorf("qualifier team active = %s, want 1", got)
	}
	if _, err := s.ApplyOutcome(ctx, season(t, s, 1), 1, nil); !errors.Is(err, ErrOutcomeSeason) {
		t.Errorf("into itself: %v", err)
	}
	if _, err := s.ApplyOutcome(ctx, season(t, s, 2), 3, nil); !errors.Is(err, ErrOutcomeOpen) {
		t.Errorf("Saison 2, still running: %v", err)
	}
}

func TestSeasonOutcomeWaitsForTheRelegation(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	mustExec(t, s, "UPDATE matches SET published = 0 WHERE id = 99")
	o, err := s.SeasonOutcome(ctx, season(t, s, 1))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(o.Open, " ") != OutcomeDiv1 || len(o.Div1) != 0 {
		t.Errorf("unpublished relegation: open %v, %d teams", o.Open, len(o.Div1))
	}
	// A relegation match made from a provisional table no longer fits.
	mustExec(t, s, "UPDATE matches SET published = 1 WHERE id = 99")
	mustExec(t, s, `UPDATE matches SET team_b = (SELECT id FROM teams WHERE slug = 'sternenstaub-leipzig') WHERE id = 99`)
	if o, err = s.SeasonOutcome(ctx, season(t, s, 1)); err != nil || strings.Join(o.Open, " ") != OutcomeMismatch {
		t.Errorf("mismatched relegation: open %v, %v", o.Open, err)
	}
	// Without a qualifier team, Division 2's spot stays.
	mustExec(t, s, `UPDATE matches SET team_b = (SELECT id FROM teams WHERE slug = 'wunderkammer-kiel') WHERE id = 99;
		DELETE FROM matches WHERE id = 100; DELETE FROM rosters WHERE season_id = 1 AND team_id = 22;
		DELETE FROM season_teams WHERE season_id = 1 AND is_qualifier`)
	if o, err = s.SeasonOutcome(ctx, season(t, s, 1)); err != nil || !o.Decided() || !o.NoQualifier {
		t.Fatalf("no qualifier: open %v, no qualifier %v, %v", o.Open, o.NoQualifier, err)
	}
	if !strings.Contains(outcomeSlugs(o.Div2), "spaetzuender") || outcomeSlugs(o.Out) != "die-zauberlehrlinge" {
		t.Errorf("no qualifier: div 2 %s, out %s", outcomeSlugs(o.Div2), outcomeSlugs(o.Out))
	}
}

func TestEnterQualifierWinner(t *testing.T) {
	s := seeded(t)
	ctx := context.Background()
	se := season(t, s, 2)
	if err := s.EnterQualifierWinner(ctx, se, nil); !errors.Is(err, ErrNoQualifierWinner) {
		t.Fatalf("tournament still in setup: %v", err)
	}
	mustExec(t, s, "UPDATE tournaments SET status = 'complete', finished_at = '2026-11-08T20:00:00Z'")
	w, err := s.QualifierWinner(ctx, se.ID)
	if err != nil || w == nil || w.Team.Slug != "wolkenschmiede-wuerzburg" {
		t.Fatalf("winner %+v, %v", w, err)
	}
	if err := s.EnterQualifierWinner(ctx, se, nil); err != nil {
		t.Fatal(err)
	}
	if got := rows(t, s, `SELECT st.division, st.is_qualifier FROM season_teams st JOIN teams t ON t.id = st.team_id
		WHERE st.season_id = 2 AND t.slug = 'wolkenschmiede-wuerzburg'`); got != "2 1" {
		t.Errorf("entry %q, want Division 2 as qualifier", got)
	}
	if err := s.EnterQualifierWinner(ctx, se, nil); !errors.Is(err, ErrQualifierEntered) {
		t.Errorf("twice: %v", err)
	}
	ps, err := s.PostseasonAdmin(ctx, se)
	if err != nil || len(ps.Relegation.Qualifiers) != 1 {
		t.Errorf("qualifiers after entering: %v, %v", ps.Relegation.Qualifiers, err)
	}
}
