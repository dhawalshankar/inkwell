package importer

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"inkwell/internal/store"
)

func (db *testDB) id(t *testing.T, q string, args ...any) int64 {
	t.Helper()
	var id int64
	if err := db.ro.QueryRow(q, args...).Scan(&id); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return id
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestApplyKeepsWhatAnAdminEdited(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	apply(t, db, testPlan())
	st := db.st

	se, err := st.SeasonAdmin(ctx, 1)
	must(t, err)
	se.Name, se.KFactor = "Saison Eins", 24
	must(t, st.UpdateSeason(ctx, 1, se.SeasonSettings, nil))
	foxes := db.id(t, "SELECT id FROM teams WHERE source_id = 'team:2'")
	must(t, st.UpdateTeam(ctx, foxes, store.TeamSettings{Slug: "kupferfuechse", Name: "Kupferfüchse", LogoScale: 1.2, Active: true, SortOrder: 2}, nil))
	owls := db.id(t, "SELECT id FROM teams WHERE source_id = 'team:1'")
	must(t, st.SetTeamLogo(ctx, owls, nil, nil))
	pip := db.id(t, "SELECT id FROM players WHERE source_id = 'player:pip'")
	must(t, st.UpdatePlayer(ctx, pip, store.PlayerSettings{Slug: "pippa", Name: "Pippa"}, nil))
	md := db.id(t, "SELECT id FROM matchdays WHERE source_id = 'matchday:1:1'")
	must(t, st.UpdateMatchday(ctx, md, store.MatchdaySettings{No: 1, DateFrom: "2026-06-02", DateTo: "2026-06-15", SetNo: ptr(5)}, nil))

	plan := testPlan()
	plan.Players[5].Name = "Toddy"
	plan.Matches[1].Published, plan.Matches[1].HasResult = true, true
	plan.Matches[1].Tables = []PairingRow{table(1, "kit", "nova", nil, nil, "b", "b")}
	diff := apply(t, db, plan)

	for q, want := range map[string]string{
		"SELECT name, k_factor, is_current FROM seasons":                                 "Saison Eins|24|1",
		"SELECT slug, name, logo_path FROM teams ORDER BY id":                            "amber-owls|Amber Owls|NULL kupferfuechse|Kupferfüchse|NULL",
		"SELECT slug, name FROM players WHERE source_id IN ('player:pip', 'player:tod')": "pippa|Pippa tod|Toddy",
		"SELECT date_from, date_to FROM matchdays":                                       "2026-06-02|2026-06-15",
		"SELECT count(*) FROM teams":                                                     "2",
	} {
		if got := db.query(t, q); got != want {
			t.Errorf("%s = %s, want %s", q, got, want)
		}
	}
	if got, want := db.query(t, "SELECT team_a, team_b, has_result FROM matches WHERE source_id = 'match:5'"), fmt.Sprintf("%d|%d|1", foxes, owls); got != want {
		t.Errorf("match 5 = %s, want %s", got, want)
	}
	if got := db.query(t, "SELECT count(*) FROM games WHERE match_id = 5"); got != "2" {
		t.Errorf("match 5 has %s games", got)
	}

	for name, want := range map[string]string{
		"seasons": "+0 ~0 =0 −0 stale 0 kept 1", "teams": "+0 ~0 =0 −0 stale 0 kept 2",
		"players": "+0 ~1 =4 −0 stale 0 kept 1", "matchdays": "+0 ~0 =0 −0 stale 0 kept 1",
	} {
		if got := keptCounts(tableDiff(t, diff, name)); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
	out := diff.String()
	for _, want := range []string{
		"teams          +0 ~0 =0 stale 0 kept 2\n",
		"  kept team:2  Kupferfüchse (admin edit)\n",
		"  kept season:1  Saison Eins (admin edit)\n",
		"  kept player:pip  Pippa (admin edit)\n",
		"  kept matchday:1:1  Saison 1, Spieltag 1 (admin edit)\n",
		"  ~ player:tod  name Tod→Toddy\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("diff lacks %q:\n%s", want, out)
		}
	}

	if again := apply(t, db, plan); !again.Empty() {
		t.Errorf("re-import:\n%s", again)
	}
}

func keptCounts(td TableDiff) string {
	return fmt.Sprintf("%s kept %d", counts(td), len(td.Kept))
}

func TestApplyKeepsARosterAnAdminEdited(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	apply(t, db, testPlan())
	st := db.st
	foxes := db.id(t, "SELECT id FROM teams WHERE source_id = 'team:2'")
	rex, err := st.CreatePlayer(ctx, store.PlayerSettings{Slug: "rex", Name: "Rex"}, nil)
	must(t, err)
	must(t, st.SetRoster(ctx, rex, 1, foxes, "sub", nil))

	plan := testPlan()
	plan.Rosters[1].Role = "captain"
	plan.Rosters[4].Role = "sub"
	diff := apply(t, db, plan)

	const q = `SELECT t.source_id, p.slug, r.role FROM rosters r JOIN players p ON p.id = r.player_id JOIN teams t ON t.id = r.team_id
		ORDER BY t.source_id, p.slug`
	if got, want := db.query(t, q),
		"team:1|hoot|captain team:1|nova|player team:1|pip|player team:2|kit|captain team:2|rex|sub team:2|tod|player team:2|vixen|player"; got != want {
		t.Errorf("rosters = %s\nwant %s", got, want)
	}
	rosters := tableDiff(t, diff, "rosters")
	if got := keptCounts(rosters); got != "+0 ~1 =2 −0 stale 1 kept 1" {
		t.Errorf("rosters: %s\n%s", got, diff)
	}
	if !strings.Contains(diff.String(), "  kept 1 team:2  Copper Foxes (admin edit)\n") {
		t.Errorf("diff:\n%s", diff)
	}
}

func TestAdminRosterChangesMarkBothTeams(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	apply(t, db, testPlan())
	st := db.st
	owls := db.id(t, "SELECT id FROM teams WHERE source_id = 'team:1'")
	foxes := db.id(t, "SELECT id FROM teams WHERE source_id = 'team:2'")
	rex, err := st.CreatePlayer(ctx, store.PlayerSettings{Slug: "rex", Name: "Rex"}, nil)
	must(t, err)
	const q = "SELECT team_id, roster_edited_at IS NOT NULL FROM season_teams ORDER BY team_id"
	must(t, st.SetRoster(ctx, rex, 1, owls, "player", nil))
	if got := db.query(t, q); got != "1|1 2|0" {
		t.Fatalf("after putting rex on the owls: %s", got)
	}
	must(t, st.SetRoster(ctx, rex, 1, foxes, "player", nil))
	if got := db.query(t, q); got != "1|1 2|1" {
		t.Fatalf("after moving rex to the foxes: %s", got)
	}

	db2 := newTestDB(t)
	apply(t, db2, testPlan())
	rex2, err := db2.st.CreatePlayer(ctx, store.PlayerSettings{Slug: "rex", Name: "Rex"}, nil)
	must(t, err)
	must(t, db2.st.SetRoster(ctx, rex2, 1, foxes, "player", nil))
	must(t, db2.st.RemoveRoster(ctx, rex2, 1, nil))
	if got := db2.query(t, q); got != "1|0 2|1" {
		t.Fatalf("after a roster removal: %s", got)
	}
}

func TestApplyKeepsAnEntryAndTheCurrentSeasonAnAdminChose(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	first := testPlan()
	first.Teams = append(first.Teams, TeamRow{SourceID: "team:3", Slug: "jade-otters", Name: "Jade Otters", LogoScale: 1, Active: true})
	first.SeasonTeams = append(first.SeasonTeams, SeasonTeamRow{SeasonID: 1, TeamSourceID: "team:3", Division: 2})
	apply(t, db, first)
	otters := db.id(t, "SELECT id FROM teams WHERE source_id = 'team:3'")
	must(t, db.st.SetTeamEntry(ctx, otters, 1, store.TeamEntry{Division: 1}, nil))
	next, err := db.st.CreateSeason(ctx, store.SeasonSettings{Name: "Saison 9", StartsOn: "2027-01-01", PlayoffDivisions: 2,
		DirectMoves: 2, StartElo: 1200, KFactor: 32}, true, nil)
	must(t, err)

	plan := testPlan()
	plan.Teams, plan.SeasonTeams = first.Teams, first.SeasonTeams
	plan.Seasons = append(plan.Seasons, SeasonRow{ID: 5, SourceID: "season:5", Name: "Saison 5", IsCurrent: true,
		PlayoffDivisions: 2, DirectMoves: 2, StartElo: 1200, KFactor: 32})
	plan.Seasons[0].IsCurrent = false
	diff := apply(t, db, plan)
	if got := db.query(t, "SELECT division FROM season_teams WHERE team_id = ?", otters); got != "1" {
		t.Errorf("otters' division %s, want the admin's 1", got)
	}
	if got := db.query(t, "SELECT id FROM seasons WHERE is_current"); got != strconv.FormatInt(next, 10) {
		t.Errorf("current season %s, want the admin's %d", got, next)
	}
	if want := "  kept 1 team:3  Jade Otters (admin edit)\n"; !strings.Contains(diff.String(), want) {
		t.Errorf("diff lacks %q:\n%s", want, diff)
	}
	// Season 5 was written, only not made current: a warning, not kept.
	if want := "season:5 not made current: an admin chose Saison 9"; !slices.Contains(diff.Warnings, want) {
		t.Errorf("warnings lack %q:\n%s", want, diff)
	}
	if kept := tableDiff(t, diff, "seasons").Kept; len(kept) != 0 {
		t.Errorf("seasons kept: %v", kept)
	}

	// Made current again by an admin, an imported season stays current; the
	// plan's current season, edited too, is kept for both reasons.
	se, err := db.st.SeasonAdmin(ctx, 5)
	must(t, err)
	se.Name = "Saison Fünf"
	must(t, db.st.UpdateSeason(ctx, 5, se.SeasonSettings, nil))
	must(t, db.st.SetCurrentSeason(ctx, 1, nil))
	diff = apply(t, db, plan)
	if got := db.query(t, "SELECT id FROM seasons WHERE is_current"); got != "1" {
		t.Errorf("current season %s, want 1", got)
	}
	if want := "  kept season:5  Saison Fünf (admin edit; not made current: an admin chose Saison 1)\n"; !strings.Contains(diff.String(), want) {
		t.Errorf("diff lacks %q:\n%s", want, diff)
	}
}

func TestApplyMovesTheCurrentSeasonToAnEditedOne(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	plan := testPlan()
	plan.Seasons = append(plan.Seasons, SeasonRow{ID: 2, SourceID: "season:2", Name: "Saison 2",
		PlayoffDivisions: 2, DirectMoves: 2, StartElo: 1200, KFactor: 32})
	apply(t, db, plan)
	se, err := db.st.SeasonAdmin(ctx, 2)
	must(t, err)
	se.Name = "Saison Zwei"
	must(t, db.st.UpdateSeason(ctx, 2, se.SeasonSettings, nil))

	plan.Seasons[0].IsCurrent, plan.Seasons[1].IsCurrent = false, true
	diff := apply(t, db, plan)
	if got := db.query(t, "SELECT id, name, is_current FROM seasons ORDER BY id"); got != "1|Saison 1|0 2|Saison Zwei|1" {
		t.Errorf("seasons = %s", got)
	}
	if want := "  kept season:2  Saison Zwei (admin edit)\n"; !strings.Contains(diff.String(), want) {
		t.Errorf("diff lacks %q:\n%s", want, diff)
	}
}

func TestApplyAdoptsATeamWhoseSlugAnAdminChanged(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	first := testPlan()
	renameTeam(first, "team:2", "team:name:Copper Foxes")
	apply(t, db, first)
	foxes := db.id(t, "SELECT id FROM teams WHERE source_id = 'team:name:Copper Foxes'")
	must(t, db.st.UpdateTeam(ctx, foxes, store.TeamSettings{Slug: "foxes", Name: "Copper Foxes", LogoScale: 1.2, Active: true, SortOrder: 2}, nil))

	apply(t, db, testPlan())
	if got := db.query(t, "SELECT id || ':' || source_id || ':' || slug FROM teams ORDER BY id"); got != "1:team:1:amber-owls 2:team:2:foxes" {
		t.Errorf("teams = %s", got)
	}
}

func TestRunVerifiesAndAppliesAroundAdminEdits(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	must(t, db.st.AddAlias(ctx, "nova", "owl-nova", ""))
	var log strings.Builder
	opt := fixtureOptions(t, t.TempDir(), &log)
	opt.NoFiles = true
	if res := run(t, db, opt); !res.Applied {
		t.Fatalf("first run:\n%s", res.Report)
	}
	team := db.id(t, "SELECT id FROM teams WHERE source_id LIKE 'team:%' ORDER BY id LIMIT 1")
	ta, err := db.st.TeamAdmin(ctx, team, 0)
	must(t, err)
	ta.Slug, ta.Name = "umbenannt", "Umbenannt"
	must(t, db.st.UpdateTeam(ctx, team, ta.TeamSettings, nil))
	player := db.id(t, `SELECT p.id FROM players p WHERE EXISTS (SELECT 1 FROM pairings WHERE p.id IN (player_a, player_b))
		ORDER BY p.id LIMIT 1`)
	pa, err := db.st.PlayerAdmin(ctx, player, 0)
	must(t, err)
	pa.Slug = "neu-" + pa.Slug
	must(t, db.st.UpdatePlayer(ctx, player, pa.PlayerSettings, nil))
	se, err := db.st.SeasonAdmin(ctx, 2)
	must(t, err)
	se.KFactor = 20
	must(t, db.st.UpdateSeason(ctx, 2, se.SeasonSettings, nil))

	opt.DryRun = true
	dry := run(t, db, opt)
	opt.DryRun = false
	res := run(t, db, opt)
	if res.Report.Failed() || !res.Applied {
		t.Fatalf("applied %v, report:\n%s", res.Applied, res.Report)
	}
	for _, d := range []*Diff{dry.Diff, res.Diff} {
		out := d.String()
		for _, want := range []string{"  Umbenannt (admin edit)\n", "  " + pa.Name + " (admin edit)\n", "kept season:2  "} {
			if !strings.Contains(out, want) {
				t.Errorf("diff lacks %q:\n%s", want, out)
			}
		}
	}
	if !slices.ContainsFunc(res.Report.Expected, func(e string) bool { return strings.Contains(e, "kept: admin edit") }) {
		t.Errorf("no expected difference for the edits:\n%s", res.Report)
	}
	if got := db.query(t, "SELECT slug FROM teams WHERE id = ?", team); got != "umbenannt" {
		t.Errorf("team slug %s", got)
	}
}

// withoutTeam is the fixture with a team no longer in /api/teams.
type withoutTeam struct {
	Source
	name string
}

func (w withoutTeam) JSON(ctx context.Context, path string, v any) error {
	err := w.Source.JSON(ctx, path, v)
	if teams, ok := v.(*[]Team); ok && err == nil && path == "/api/teams" {
		*teams = slices.DeleteFunc(*teams, func(t Team) bool { return t.Name == w.name })
	}
	return err
}

func TestRunVerifiesATeamThatLeftAPITeamsAfterAnAdminEdit(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	must(t, db.st.AddAlias(ctx, "nova", "owl-nova", ""))
	var log strings.Builder
	opt := fixtureOptions(t, t.TempDir(), &log)
	opt.NoFiles = true
	run(t, db, opt)
	foxes := db.id(t, "SELECT id FROM teams WHERE name = 'Copper Foxes'")
	ta, err := db.st.TeamAdmin(ctx, foxes, 0)
	must(t, err)
	ta.Slug = "kupferfuechse"
	must(t, db.st.UpdateTeam(ctx, foxes, ta.TeamSettings, nil))

	opt.Source = withoutTeam{opt.Source, "Copper Foxes"}
	res := run(t, db, opt)
	if res.Report.Failed() || !res.Applied {
		t.Fatalf("applied %v, report:\n%s", res.Applied, res.Report)
	}
	if got := db.query(t, "SELECT count(*) || ' ' || max(slug) FROM teams WHERE name = 'Copper Foxes'"); got != "1 kupferfuechse" {
		t.Errorf("foxes = %s", got)
	}
}

func TestVerifyComparesTheImportedTeamNotAnAdminsNamesake(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	must(t, db.st.AddAlias(ctx, "nova", "owl-nova", ""))
	settings := store.TeamSettings{Slug: "kupfer", Name: "Copper Foxes", LogoScale: 1, Active: true}
	id, err := db.st.CreateTeam(ctx, settings, nil)
	must(t, err)
	settings.SortOrder = 9
	must(t, db.st.UpdateTeam(ctx, id, settings, nil))

	var log strings.Builder
	opt := fixtureOptions(t, t.TempDir(), &log)
	opt.NoFiles = true
	opt.Source = withoutTeam{opt.Source, "Copper Foxes"}
	res := run(t, db, opt)
	if res.Report.Failed() || !res.Applied {
		t.Fatalf("applied %v, report:\n%s", res.Applied, res.Report)
	}
	if got := db.query(t, "SELECT coalesce(source_id, '-') || ':' || slug FROM teams WHERE name = 'Copper Foxes' ORDER BY id"); got != "-:kupfer team:name:Copper Foxes:copper-foxes" {
		t.Errorf("foxes = %s", got)
	}
}

// wrongElo is the fixture with one player's rating off in Saison 2.
type wrongElo struct{ Source }

func (w wrongElo) JSON(ctx context.Context, path string, v any) error {
	err := w.Source.JSON(ctx, path, v)
	if e, ok := v.(*EloRanking); ok && err == nil && path == "/api/public/elo?season=2" {
		e.Divisions[1].Players[0].Elo += 50
	}
	return err
}

func TestVerifyExpectsRankShiftsFromAMovedRosterPlayer(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	must(t, db.st.AddAlias(ctx, "nova", "owl-nova", ""))
	var log strings.Builder
	opt := fixtureOptions(t, t.TempDir(), &log)
	opt.NoFiles = true
	run(t, db, opt)
	// The admin pages refuse to move a player who has played, so this stands
	// in for a move made before their games were imported.
	must(t, db.st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE rosters SET team_id = (SELECT id FROM teams WHERE name = 'Tide Turtles')
				WHERE season_id = 1 AND player_id = (SELECT id FROM players WHERE slug = 'owl-nova');
			UPDATE season_teams SET roster_edited_at = '2026-11-01T00:00:00Z'
				WHERE season_id = 1 AND team_id IN (SELECT id FROM teams WHERE name IN ('Amber Owls', 'Tide Turtles'))`)
		return err
	}))

	opt.Source = wrongElo{opt.Source}
	res := run(t, db, opt)
	var unexpected []string
	for _, f := range res.Report.Failures {
		if !strings.HasPrefix(f, "elo S2 D2 frost: ") {
			unexpected = append(unexpected, f)
		}
	}
	if len(unexpected) > 0 || len(res.Report.Failures) == 0 {
		t.Errorf("failures %q, want only the wrong rating in Saison 2:\n%s", unexpected, res.Report)
	}
}

func TestVerifyDowngradesOnlyWhatAnAdminEdit(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	must(t, db.st.AddAlias(ctx, "nova", "owl-nova", ""))
	var log strings.Builder
	opt := fixtureOptions(t, t.TempDir(), &log)
	opt.NoFiles = true
	run(t, db, opt)
	owls := db.id(t, "SELECT id FROM teams WHERE name = 'Amber Owls'")
	rex, err := db.st.CreatePlayer(ctx, store.PlayerSettings{Slug: "rex", Name: "Rex"}, nil)
	must(t, err)
	must(t, db.st.SetRoster(ctx, rex, 1, owls, "sub", nil))
	se, err := db.st.SeasonAdmin(ctx, 2)
	must(t, err)
	se.KFactor = 20
	must(t, db.st.UpdateSeason(ctx, 2, se.SeasonSettings, nil))

	opt.Source = wrongTable{opt.Source}
	res := run(t, db, opt)
	if !slices.ContainsFunc(res.Report.Failures, func(f string) bool { return strings.HasPrefix(f, "table S1 D1 ") }) {
		t.Errorf("the wrong table S1 D1 passed in a season with an edited roster:\n%s", res.Report)
	}
	if !slices.ContainsFunc(res.Report.Expected, func(e string) bool {
		return strings.HasPrefix(e, "elo S2: kFactor 20 here") && strings.HasSuffix(e, "(kept: admin edit)")
	}) {
		t.Errorf("K-factor edit not expected:\n%s", res.Report)
	}
	if res.Report.Kept == 0 || !strings.Contains(res.Report.String(), fmt.Sprintf(", %d of them from admin edits\n", res.Report.Kept)) {
		t.Errorf("no count of admin edits:\n%s", res.Report)
	}
}

func TestApplyStillImportsTheNewPhotoOfAnEditedPlayer(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	apply(t, db, testPlan())
	pip := db.id(t, "SELECT id FROM players WHERE source_id = 'player:pip'")
	must(t, db.st.UpdatePlayer(ctx, pip, store.PlayerSettings{Slug: "pippa", Name: "Pippa"}, nil))

	plan := testPlan()
	plan.Files = append(plan.Files, FileRow{Kind: FilePhoto, OwnerSourceID: "player:pip", URL: "/pip.png"})
	sink := stubSink{"/pip.png": {Path: "private/players/pip.png", New: true}}
	diff, err := Apply(ctx, db.st, plan, sink, false)
	must(t, err)
	if got := db.query(t, "SELECT slug, name, image_path FROM players WHERE id = ?", pip); got != "pippa|Pippa|private/players/pip.png" {
		t.Errorf("pip = %s", got)
	}
	out := diff.String()
	for _, want := range []string{"  ~ player:pip  image_path NULL→private/players/pip.png\n", "  kept player:pip  Pippa (admin edit)\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("diff lacks %q:\n%s", want, out)
		}
	}
}
