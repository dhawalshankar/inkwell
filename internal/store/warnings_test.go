package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

// warningLeague is a season with three teams in division 1 (a beat b 4:2, b
// beat c 4:2), players 1 and 2 on a's roster and 3 on b's, and one account.
func warningLeague(t *testing.T) (*Store, *int64) {
	t.Helper()
	s := openTest(t)
	acc, _ := signUp(t, s, "judge@example.org", "admin")
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`
			INSERT INTO seasons (id, name, is_current) VALUES (1, 'Saison 3', 1);
			INSERT INTO teams (id, slug, name) VALUES (1, 'a', 'Alpha'), (2, 'b', 'Beta'), (3, 'c', 'Gamma');
			INSERT INTO season_teams (season_id, team_id, division) VALUES (1, 1, 1), (1, 2, 1), (1, 3, 1);
			INSERT INTO players (id, slug, name) VALUES (1, 'kim', 'Kim'), (2, 'alex', 'Alex'), (3, 'sam', 'Sam');
			INSERT INTO rosters (season_id, player_id, team_id) VALUES (1, 1, 1), (1, 2, 1), (1, 3, 2);
			INSERT INTO matchdays (id, season_id, no) VALUES (1, 1, 1), (2, 1, 2);
			INSERT INTO matches (id, season_id, matchday_id, team_a, team_b, published, has_result, score_a, score_b) VALUES
				(1, 1, 1, 1, 2, 1, 1, 4, 2), (2, 1, 2, 2, 3, 1, 1, 4, 2);`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return s, &acc.ID
}

func categoryID(t *testing.T, s *Store, name string) int64 {
	t.Helper()
	var id int64
	if err := s.db.QueryRow("SELECT id FROM warning_categories WHERE name = ?", name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func ptr[T any](v T) *T { return &v }

func TestMigrationSeedsWarningCategories(t *testing.T) {
	s := openTest(t)
	cats, err := s.WarningCategories(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) < 5 || cats[0].Name != "Kamera und Technik" || !cats[0].Active {
		t.Fatalf("categories = %+v", cats)
	}
	for _, c := range cats {
		if (c.Penalty == PenaltyPointDeduction) != (c.Points != nil) {
			t.Errorf("%s: penalty %s with points %v", c.Name, c.Penalty, c.Points)
		}
	}
}

func TestDeductionsLowerTheStandings(t *testing.T) {
	s, by := warningLeague(t)
	ctx := context.Background()
	order := func() string {
		tables, err := s.Standings(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		out := ""
		for _, r := range tables[0].Rows {
			out += r.Team.Slug
		}
		return out
	}
	if got := order(); got != "abc" {
		t.Fatalf("before = %s", got)
	}
	// Two deductions add up: Alpha drops from 3 to -1 points, below Gamma's 0.
	if _, err := s.CreatePointDeduction(ctx, 1, DeductionSettings{TeamID: 1, Points: 1, Reason: "erster"}, by); err != nil {
		t.Fatal(err)
	}
	id, err := s.CreatePointDeduction(ctx, 1, DeductionSettings{TeamID: 1, Points: 3, Reason: "zweiter"}, by)
	if err != nil {
		t.Fatal(err)
	}
	tables, _ := s.Standings(ctx, 1)
	if got := order(); got != "bca" || tables[0].Rows[2].Points != -1 || tables[0].Rows[2].PointDeduction != 4 {
		t.Fatalf("after = %s, rows %+v", got, tables[0].Rows)
	}
	if err := s.DeletePointDeduction(ctx, id, by); err != nil {
		t.Fatal(err)
	}
	if got := order(); got != "bac" {
		t.Fatalf("after deleting one = %s", got)
	}
	if _, err := s.CreatePointDeduction(ctx, 1, DeductionSettings{TeamID: 9, Points: 1}, by); !errors.Is(err, ErrTeamNotEntered) {
		t.Errorf("team not in the season: %v", err)
	}
}

func TestWarningChecksTeamPlayerAndMatch(t *testing.T) {
	s, by := warningLeague(t)
	ctx := context.Background()
	late := categoryID(t, s, "Verspätung")
	for _, tc := range []struct {
		w    WarningSettings
		want error
	}{
		{WarningSettings{TeamID: 9, CategoryID: late}, ErrTeamNotEntered},
		{WarningSettings{TeamID: 1, PlayerID: ptr[int64](3), CategoryID: late}, ErrNotOnTeam},
		{WarningSettings{TeamID: 3, MatchID: ptr[int64](1), CategoryID: late}, ErrMatchNotTeams},
		{WarningSettings{TeamID: 1, MatchID: ptr[int64](99), CategoryID: late}, ErrMatchNotTeams},
		{WarningSettings{TeamID: 1, CategoryID: 999}, ErrNoWarningCategory},
	} {
		if _, err := s.CreateWarning(ctx, 1, tc.w, nil, by); !errors.Is(err, tc.want) {
			t.Errorf("%+v: err = %v, want %v", tc.w, err, tc.want)
		}
	}
	if _, err := s.CreateWarning(ctx, 1, WarningSettings{TeamID: 1, PlayerID: ptr[int64](1), MatchID: ptr[int64](1), CategoryID: late}, nil, by); err != nil {
		t.Fatal(err)
	}
	// A deduction comes only with a deduction category.
	if _, err := s.CreateWarning(ctx, 1, WarningSettings{TeamID: 1, CategoryID: late}, &DeductionSettings{Points: 2}, by); !errors.Is(err, ErrNotADeduction) {
		t.Errorf("deduction with a plain warning: %v", err)
	}
}

func TestWarningWithDeductionRevokeAndDelete(t *testing.T) {
	s, by := warningLeague(t)
	ctx := context.Background()
	cat := categoryID(t, s, "Punktabzug")
	id, err := s.CreateWarning(ctx, 1, WarningSettings{TeamID: 1, PlayerID: ptr[int64](2), CategoryID: cat, Note: "Alex hat gemogelt"}, &DeductionSettings{Points: 2, Reason: "Alex"}, by)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := s.Warnings(ctx, 1)
	if err != nil || len(ws) != 1 || ws[0].DeductionPoints == nil || *ws[0].DeductionPoints != 2 || *ws[0].PlayerName != "Alex" ||
		ws[0].IssuedByName == nil || *ws[0].IssuedByName != "Kim" {
		t.Fatalf("warnings = %+v (%v)", ws, err)
	}
	ds, _ := s.PointDeductions(ctx, 1)
	if len(ds) != 1 || ds[0].TeamID != 1 || *ds[0].WarningID != id {
		t.Fatalf("deductions = %+v", ds)
	}

	// Revoking keeps the deduction unless asked; restoring brings the warning back.
	if err := s.RevokeWarning(ctx, id, false, by); err != nil {
		t.Fatal(err)
	}
	if ws, _ := s.Warnings(ctx, 1); ws[0].RevokedAt == nil {
		t.Fatal("not revoked")
	}
	if ds, _ := s.PointDeductions(ctx, 1); len(ds) != 1 {
		t.Fatal("revoke dropped the deduction")
	}
	if err := s.RestoreWarning(ctx, id, by); err != nil {
		t.Fatal(err)
	}
	if err := s.RevokeWarning(ctx, id, true, by); err != nil {
		t.Fatal(err)
	}
	if ds, _ := s.PointDeductions(ctx, 1); len(ds) != 0 {
		t.Fatal("revoke kept the deduction it should drop")
	}

	// Deleting is for mistakes, right after issuing.
	issued, _ := time.Parse(time.RFC3339, ws[0].IssuedAt)
	if err := s.DeleteWarning(ctx, id, false, issued.Add(25*time.Hour), by); !errors.Is(err, ErrWarningTooOld) {
		t.Errorf("late delete: %v", err)
	}
	if err := s.DeleteWarning(ctx, id, false, issued.Add(time.Hour), by); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWarning(ctx, id, false, issued, by); !errors.Is(err, ErrNoWarning) {
		t.Errorf("second delete: %v", err)
	}

	// Deleting a warning can leave its deduction standing, unlinked.
	id, _ = s.CreateWarning(ctx, 1, WarningSettings{TeamID: 1, CategoryID: cat}, &DeductionSettings{Points: 1}, by)
	if err := s.DeleteWarning(ctx, id, false, time.Now(), by); err != nil {
		t.Fatal(err)
	}
	if ds, _ := s.PointDeductions(ctx, 1); len(ds) != 1 || ds[0].WarningID != nil {
		t.Fatalf("deductions after delete = %+v", ds)
	}
}

func TestUpdateWarningMovesItsDeduction(t *testing.T) {
	s, by := warningLeague(t)
	ctx := context.Background()
	cat := categoryID(t, s, "Punktabzug")
	id, err := s.CreateWarning(ctx, 1, WarningSettings{TeamID: 1, CategoryID: cat}, &DeductionSettings{Points: 1}, by)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateWarning(ctx, id, WarningSettings{TeamID: 2, PlayerID: ptr[int64](3), CategoryID: cat, Note: "Sam"}, by); err != nil {
		t.Fatal(err)
	}
	if ds, _ := s.PointDeductions(ctx, 1); ds[0].TeamID != 2 {
		t.Fatalf("deduction stayed with team %d", ds[0].TeamID)
	}
	// A linked deduction keeps its warning's team.
	ds, _ := s.PointDeductions(ctx, 1)
	if err := s.UpdatePointDeduction(ctx, ds[0].ID, DeductionSettings{TeamID: 1, Points: 2}, by); !errors.Is(err, ErrDeductionTeam) {
		t.Errorf("moving a linked deduction: %v", err)
	}
}

func TestCategoriesInUseStay(t *testing.T) {
	s, by := warningLeague(t)
	ctx := context.Background()
	id, err := s.CreateWarningCategory(ctx, CategorySettings{Name: "Lautstärke", Penalty: PenaltyWarning, Active: true}, by)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateWarningCategory(ctx, CategorySettings{Name: "Lautstärke", Penalty: PenaltyWarning}, by); !errors.Is(err, ErrCategoryNameTaken) {
		t.Errorf("same name: %v", err)
	}
	w, err := s.CreateWarning(ctx, 1, WarningSettings{TeamID: 2, CategoryID: id}, nil, by)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWarningCategory(ctx, id, by); !errors.Is(err, ErrCategoryInUse) {
		t.Errorf("delete in use: %v", err)
	}
	if err := s.UpdateWarningCategory(ctx, id, CategorySettings{Name: "Lautstärke", Penalty: PenaltyWarning, Active: false}, by); err != nil {
		t.Fatal(err)
	}
	// An inactive category can't be picked anew, but its warnings keep it.
	if _, err := s.CreateWarning(ctx, 1, WarningSettings{TeamID: 2, CategoryID: id}, nil, by); !errors.Is(err, ErrCategoryInactive) {
		t.Errorf("inactive category: %v", err)
	}
	if err := s.UpdateWarning(ctx, w, WarningSettings{TeamID: 2, CategoryID: id, Note: "neu"}, by); err != nil {
		t.Errorf("editing a warning in an inactive category: %v", err)
	}
	cats, _ := s.WarningCategories(ctx)
	for _, c := range cats {
		if c.ID == id && (c.Uses != 1 || c.Active) {
			t.Errorf("category = %+v", c)
		}
	}
	unused, _ := s.CreateWarningCategory(ctx, CategorySettings{Name: "Leer", Penalty: PenaltyPointDeduction, Points: ptr(2), Active: true}, by)
	if err := s.DeleteWarningCategory(ctx, unused, by); err != nil {
		t.Errorf("delete unused: %v", err)
	}
}

func TestWarningsKeepTeamsAndPlayersAndEraseScrubsNotes(t *testing.T) {
	s, by := warningLeague(t)
	ctx := context.Background()
	cat := categoryID(t, s, "Punktabzug")
	if _, err := s.CreateWarning(ctx, 1, WarningSettings{TeamID: 1, PlayerID: ptr[int64](2), CategoryID: cat, Note: "Alex wieder"}, &DeductionSettings{Points: 1, Reason: "Alex"}, by); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveRoster(ctx, 2, 1, by); err != nil {
		t.Fatal(err)
	}
	if err := s.DeletePlayer(ctx, 2, by); !errors.Is(err, ErrPlayerInUse) {
		t.Errorf("delete a warned player: %v", err)
	}
	if _, err := s.CreateWarning(ctx, 1, WarningSettings{TeamID: 3, CategoryID: cat}, &DeductionSettings{Points: 1}, by); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveTeamEntry(ctx, 3, 1, by); !errors.Is(err, ErrEntryInUse) {
		t.Errorf("remove a warned team's entry: %v", err)
	}

	// Only someone with results is erased rather than deleted.
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO deck_submissions (match_id, team_id, slot, player_id, inks, list) VALUES (1, 1, 1, 2, 'amber_steel', '')")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ErasePlayer(ctx, 2, by); err != nil {
		t.Fatal(err)
	}
	ws, _ := s.Warnings(ctx, 1)
	ds, _ := s.PointDeductions(ctx, 1)
	for _, w := range ws {
		if w.PlayerID != nil && (*w.PlayerName != ErasedName || w.Note != "") {
			t.Errorf("erased player's warning = %+v", w)
		}
	}
	for _, d := range ds {
		if d.TeamID == 1 && d.Reason != "" {
			t.Errorf("erased player's deduction reason = %q", d.Reason)
		}
	}
}

func TestErasingEitherPlayerOfAMovedWarningLeavesNoNameInTheLog(t *testing.T) {
	for _, erased := range []struct {
		id   int64
		name string
	}{{1, "Kim"}, {2, "Alex"}} {
		s, by := warningLeague(t)
		ctx := context.Background()
		cat := categoryID(t, s, "Punktabzug")
		id, err := s.CreateWarning(ctx, 1, WarningSettings{TeamID: 1, PlayerID: ptr[int64](1), CategoryID: cat}, nil, by)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.UpdateWarning(ctx, id, WarningSettings{TeamID: 1, PlayerID: ptr[int64](2), CategoryID: cat}, by); err != nil {
			t.Fatal(err)
		}
		mustExec(t, s, "INSERT INTO deck_submissions (match_id, team_id, slot, player_id, inks, list) VALUES (1, 1, 1, ?, 'amber_steel', '')", erased.id)
		if _, err := s.ErasePlayer(ctx, erased.id, by); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := s.db.QueryRow(`SELECT count(*) FROM audit_log WHERE action LIKE 'warning.%'
			AND (instr(coalesce(target, ''), ?1) > 0 OR instr(coalesce(detail, ''), ?1) > 0)`, erased.name).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("after erasing %s, %d warning entries still name them", erased.name, n)
		}
	}
}
