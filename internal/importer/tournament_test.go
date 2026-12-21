package importer

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"inkwell/internal/store"
)

func TestFetchReadsTheQualifier(t *testing.T) {
	snap, paths := fetchFixture(t)
	q := snap.Tournament
	if q == nil || q.Tournament == nil {
		t.Fatalf("tournament = %+v", q)
	}
	if i := q.Tournament; i.ID != 4 || i.Name != "Qualifikation S2" || i.Status != "complete" || i.RoundsTotal != 3 ||
		!bool(i.PublicVisible) || i.TimerEndsAt == nil {
		t.Errorf("tournament = %+v", i)
	}
	if len(q.Standings) != 5 || q.Standings[0].Name != "Tide turtles" || !bool(q.Standings[3].Dropped) {
		t.Errorf("standings = %+v", q.Standings)
	}
	if len(q.Rounds) != 3 || len(q.Rounds[2].Pairings) != 2 {
		t.Fatalf("rounds = %+v", q.Rounds)
	}
	if bye := q.Rounds[0].Pairings[2]; bye.BParticipantID != nil || bye.Table != nil || bye.AGameWins != 6 {
		t.Errorf("bye = %+v", bye)
	}
	if paths[tournamentPath] != 1 {
		t.Errorf("%s fetched %d times", tournamentPath, paths[tournamentPath])
	}
}

type withoutQualifier struct{ Source }

func (w withoutQualifier) JSON(ctx context.Context, path string, v any) error {
	if path == tournamentPath {
		return ErrNotFound
	}
	return w.Source.JSON(ctx, path, v)
}

func TestFetchSkipsAMissingQualifier(t *testing.T) {
	snap, err := Fetch(context.Background(), withoutQualifier{NewDir(fixtureSite)}, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Tournament != nil || !slices.Contains(snap.NotFound, tournamentPath) {
		t.Errorf("tournament %+v, not found %v", snap.Tournament, snap.NotFound)
	}
	p, err := Map(snap, novaAlias, MapOptions{OldRulesThrough: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Tournaments) != 0 {
		t.Errorf("tournaments %+v", p.Tournaments)
	}
}

func fixtureQualifier() TournamentRow {
	pairing := func(round int, table *int, a string, b *string, ga, gb int, intentional bool) TPairingRow {
		return TPairingRow{Round: round, TableNo: table, TeamASourceID: a, TeamBSourceID: b, GamesA: ga, GamesB: gb,
			IntentionalDraw: intentional}
	}
	quokkas, lynx, turtles, moths, ravens := "team:name:Quill Quokkas", "team:8", "team:3", "team:name:Paper Moths", "team:name:Rust Ravens"
	return TournamentRow{
		SourceID: "tournament:4", Slug: "qualifikation-s2", Name: "Qualifikation S2", SeasonID: ptr(int64(1)), Public: true,
		RoundsTotal: 3, StartsAt: "2026-07-31T22:00:00Z", FinishedAt: "2026-08-01T19:40:00Z", Rounds: 3,
		Participants: []ParticipantRow{
			{11, quokkas, 1, nil}, {12, lynx, 2, nil}, {13, turtles, 3, nil}, {14, moths, 4, nil}, {15, ravens, 5, ptr(2)},
		},
		Pairings: []TPairingRow{
			pairing(1, ptr(1), quokkas, &lynx, 4, 2, false),
			pairing(1, ptr(2), turtles, &moths, 3, 3, false),
			pairing(1, nil, ravens, nil, 6, 0, false),
			pairing(2, ptr(1), quokkas, &turtles, 2, 3, false),
			pairing(2, ptr(2), ravens, &lynx, 0, 0, true),
			pairing(2, nil, moths, nil, 6, 0, false),
			pairing(3, ptr(1), turtles, &lynx, 4, 2, false),
			pairing(3, ptr(2), quokkas, &moths, 5, 1, false),
		},
	}
}

func TestMapQualifier(t *testing.T) {
	p := mapFixture(t, novaAlias)
	if len(p.Tournaments) != 1 {
		t.Fatalf("tournaments %+v", p.Tournaments)
	}
	if got, want := p.Tournaments[0], fixtureQualifier(); !reflect.DeepEqual(got, want) {
		t.Errorf("tournament\n%+v\nwant\n%+v", got, want)
	}
	i := slices.IndexFunc(p.Teams, func(tm TeamRow) bool { return tm.SourceID == "team:name:Rust Ravens" })
	if i < 0 || p.Teams[i].Active || p.Teams[i].Slug != "rust-ravens" {
		t.Errorf("teams %+v", p.Teams)
	}
	for _, w := range []string{
		"team:name:Rust Ravens is not in /api/teams, imported by name as inactive",
		"tournament:4 names team Tide turtles, taken as Tide Turtles",
	} {
		if !hasWarning(p, w) {
			t.Errorf("warning %q missing: %q", w, p.Warnings)
		}
	}
}

func TestMapSkipsAQualifierThatIsntComplete(t *testing.T) {
	snap, _ := fetchFixture(t)
	snap.Tournament.Tournament.Status = "running"
	p, err := Map(snap, novaAlias, MapOptions{OldRulesThrough: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Tournaments) != 0 || !hasWarning(p, "tournament:4 Qualifikation S2 is running, not complete: skipped") {
		t.Errorf("tournaments %+v, warnings %q", p.Tournaments, p.Warnings)
	}
	if slices.ContainsFunc(p.Teams, func(tm TeamRow) bool { return tm.SourceID == "team:name:Rust Ravens" }) {
		t.Error("a team of the skipped tournament was imported")
	}
}

func TestMapSkipsAQualifierWithAnUnconfirmedResult(t *testing.T) {
	snap, _ := fetchFixture(t)
	snap.Tournament.Rounds[1].Pairings[0].ResultStatus = "reported"
	p, err := Map(snap, novaAlias, MapOptions{OldRulesThrough: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Tournaments) != 0 || !hasWarning(p, "tournament:4: round 2 pairing 4 is reported, not confirmed: skipped") {
		t.Errorf("tournaments %+v, warnings %q", p.Tournaments, p.Warnings)
	}
}

const (
	qualiRow          = "SELECT source_id, slug, name, season_id, status, rounds_total, public, starts_at, created_at, finished_at, registration_open FROM tournaments WHERE source_id IS NOT NULL"
	qualiParticipants = `SELECT t.slug, p.seed, coalesce(p.dropped_after, '-'), coalesce(p.dropped_at, '-'), coalesce(p.checked_in_at, '-')
		FROM participants p JOIN teams t ON t.id = p.team_id JOIN tournaments tn ON tn.id = p.tournament_id
		WHERE tn.source_id IS NOT NULL ORDER BY p.seed`
	qualiPairings = `SELECT pr.round_no, coalesce(pr.table_no, '-'), ta.slug, coalesce(tb.slug, '-'), pr.games_a, pr.games_b,
			pr.intentional_draw, pr.status, coalesce(pr.confirmed_at, '-')
		FROM t_pairings pr JOIN tournaments tn ON tn.id = pr.tournament_id
		JOIN participants pa ON pa.id = pr.a_participant JOIN teams ta ON ta.id = pa.team_id
		LEFT JOIN participants pb ON pb.id = pr.b_participant LEFT JOIN teams tb ON tb.id = pb.team_id
		WHERE tn.source_id IS NOT NULL ORDER BY pr.round_no, pr.table_no IS NULL, pr.table_no`
)

func TestApplyQualifier(t *testing.T) {
	db := newTestDB(t)
	diff := apply(t, db, mapFixture(t, novaAlias))
	if got := counts(tableDiff(t, diff, "tournaments")); got != "+1 ~0 =0 −0 stale 0" {
		t.Errorf("tournaments diff %s", got)
	}
	start := "2026-07-31T22:00:00Z"
	if got := db.query(t, qualiRow); got != "tournament:4|qualifikation-s2|Qualifikation S2|1|complete|3|1|"+start+"|"+start+"|2026-08-01T19:40:00Z|0" {
		t.Errorf("tournament = %s", got)
	}
	if got := db.query(t, qualiParticipants); got != "quill-quokkas|1|-|-|- lantern-lynx|2|-|-|- tide-turtles|3|-|-|- "+
		"paper-moths|4|-|-|- rust-ravens|5|2|"+start+"|-" {
		t.Errorf("participants = %s", got)
	}
	if got := db.query(t, "SELECT no, started_at, coalesce(timer_ends_at, '-') FROM rounds ORDER BY no"); got !=
		"1|"+start+"|- 2|"+start+"|- 3|"+start+"|-" {
		t.Errorf("rounds = %s", got)
	}
	c := "|confirmed|" + start
	if got, want := db.query(t, qualiPairings), strings.Join([]string{
		"1|1|quill-quokkas|lantern-lynx|4|2|0" + c, "1|2|tide-turtles|paper-moths|3|3|0" + c, "1|-|rust-ravens|-|6|0|0" + c,
		"2|1|quill-quokkas|tide-turtles|2|3|0" + c, "2|2|rust-ravens|lantern-lynx|0|0|1" + c, "2|-|paper-moths|-|6|0|0" + c,
		"3|1|tide-turtles|lantern-lynx|4|2|0" + c, "3|2|quill-quokkas|paper-moths|5|1|0" + c,
	}, " "); got != want {
		t.Errorf("pairings\n%s\nwant\n%s", got, want)
	}
	if got := db.query(t, "SELECT active, coalesce(logo_path, '-') FROM teams WHERE source_id = 'team:name:Rust Ravens'"); got != "0|-" {
		t.Errorf("Rust Ravens = %s", got)
	}

	if again := apply(t, db, mapFixture(t, novaAlias)); !again.Empty() {
		t.Errorf("re-import:\n%s", again)
	}

	plan := mapFixture(t, novaAlias)
	q := &plan.Tournaments[0]
	q.Pairings[0].GamesA, q.Pairings[0].GamesB = 1, 4
	q.Participants[4].DroppedAfter = nil
	diff = apply(t, db, plan)
	td := tableDiff(t, diff, "tournaments")
	if counts(td) != "+0 ~1 =0 −0 stale 0" || len(td.Changed[0].Columns) != 2 {
		t.Errorf("tournaments diff %s %+v", counts(td), td.Changed)
	}
	if got := db.query(t, "SELECT count(*), sum(games_a) FROM t_pairings"); got != "8|27" {
		t.Errorf("pairings after the second import: %s", got)
	}
	if got := db.query(t, "SELECT count(*) FROM participants WHERE dropped_at IS NOT NULL"); got != "0" {
		t.Errorf("%s participants dropped", got)
	}
}

func TestApplyKeepsTheQualifiersSettingsChangedHere(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	apply(t, db, mapFixture(t, novaAlias))
	id := db.id(t, "SELECT id FROM tournaments WHERE source_id = 'tournament:4'")
	tn, err := db.st.Tournament(ctx, id)
	must(t, err)
	settings := tn.TournamentSettings
	settings.Name, settings.Public, settings.Info = "Quali 2026", false, ptr("Gespielt auf dem Original.")
	must(t, db.st.UpdateTournament(ctx, id, settings, nil))

	plan := mapFixture(t, novaAlias)
	plan.Tournaments[0].Pairings[0].GamesA = 5
	diff := apply(t, db, plan)
	if got := db.query(t, "SELECT name, public, info FROM tournaments"); got != "Quali 2026|0|Gespielt auf dem Original." {
		t.Errorf("tournament = %s", got)
	}
	if got := db.query(t, "SELECT games_a FROM t_pairings WHERE round_no = 1 AND table_no = 1"); got != "5" {
		t.Errorf("result not replaced: %s", got)
	}
	td := tableDiff(t, diff, "tournaments")
	if keptCounts(td) != "+0 ~1 =0 −0 stale 0 kept 1" || td.Kept[0].Label != "Quali 2026 (settings differ from the original's)" {
		t.Errorf("tournaments diff %s %+v", keptCounts(td), td.Kept)
	}
	if again := apply(t, db, plan); !again.Empty() {
		t.Errorf("re-import:\n%s", again)
	}
}

func TestApplyLeavesInkwellsOwnTournamentsAlone(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	own, err := db.st.CreateTournament(ctx, store.TournamentSettings{Name: "Qualifikation S2", Public: true, RoundsTotal: 4,
		RoundMinutes: 90}, nil, time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC))
	must(t, err)
	const q = "SELECT id, slug, name, status, rounds_total, coalesce(source_id, '-') FROM tournaments ORDER BY id"
	before := db.query(t, q)

	diff := apply(t, db, mapFixture(t, novaAlias))
	if got := db.query(t, q+" LIMIT 1"); got != before {
		t.Errorf("own tournament %s, was %s", got, before)
	}
	if got := db.query(t, "SELECT slug FROM tournaments WHERE source_id = 'tournament:4'"); got != "qualifikation-s2-2" {
		t.Errorf("imported slug %s", got)
	}
	if got := db.query(t, "SELECT count(*) FROM participants WHERE tournament_id = ?", own); got != "0" {
		t.Errorf("own tournament has %s participants", got)
	}
	td := tableDiff(t, diff, "tournaments")
	if counts(td) != "+1 ~0 =0 −0 stale 1" || !strings.HasPrefix(td.Stale[0].Key, "tournaments#") {
		t.Errorf("tournaments diff %s %+v", counts(td), td.Stale)
	}
	if again := apply(t, db, mapFixture(t, novaAlias)); !again.Empty() {
		t.Errorf("re-import:\n%s", again)
	}
}

func TestVerifyComparesTheQualifiersStandings(t *testing.T) {
	db := newTestDB(t)
	plan := mapFixture(t, novaAlias)
	apply(t, db, plan)
	snap, _ := fetchFixture(t)
	quali := func(r *Report) []string {
		var out []string
		for _, f := range r.Failures {
			if strings.Contains(f, "tournament:4") {
				out = append(out, f)
			}
		}
		return out
	}
	r := verify(t, db, snap, plan)
	if f := quali(r); len(f) != 0 {
		t.Errorf("failures %q", f)
	}
	checks := r.Checks

	st := snap.Tournament.Standings
	st[0].MatchPoints++
	st[1].OMW += 0.01
	st[2].Rank, st[3].Rank = st[3].Rank, st[2].Rank
	r = verify(t, db, snap, plan)
	want := []string{
		"tournament:4 tide-turtles: matchPoints 7 here, 8 on the original",
		"tournament:4 quill-quokkas: omw 0.4815 here, 0.4915 on the original",
		"tournament:4 paper-moths: rank 3 here, 4 on the original",
		"tournament:4 rust-ravens: rank 4 here, 3 on the original",
	}
	if got := quali(r); !reflect.DeepEqual(got, want) {
		t.Errorf("failures\n%q\nwant\n%q", got, want)
	}
	if r.Checks != checks || checks < 5 {
		t.Errorf("checks %d, then %d", checks, r.Checks)
	}
}
