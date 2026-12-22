package importer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFetchReadsStreamersAndStreams(t *testing.T) {
	snap, _ := fetchFixture(t)
	if len(snap.Streamers) != 3 || len(snap.Streams) != 7 {
		t.Fatalf("%d streamers, %d streams", len(snap.Streamers), len(snap.Streams))
	}
	if s := snap.Streamers[0]; s.ID != 3 || s.Name != "Inky Fox" || deref(s.PhotoURL) != "/streamer-photo/3" || deref(s.YouTube) == nil {
		t.Errorf("streamer = %+v", s)
	}
	if s := snap.Streams[4]; s.TeamAName != "" || s.MainStreamer != "" || deref(s.ChannelType) != "ltd2" {
		t.Errorf("stream 5 = %+v", s)
	}
}

func planStream(t *testing.T, p *Plan, sourceID string) StreamRow {
	t.Helper()
	for _, s := range p.Streams {
		if s.SourceID == sourceID {
			return s
		}
	}
	t.Fatalf("%s not in the plan", sourceID)
	return StreamRow{}
}

func TestMapStreamers(t *testing.T) {
	p := mapFixture(t, novaAlias)
	if len(p.Streamers) != 3 {
		t.Fatalf("streamers %+v", p.Streamers)
	}
	inky := p.Streamers[0]
	if inky.SourceID != "streamer:3" || inky.Slug != "inky-fox" || inky.Name != "Inky Fox" ||
		deref(inky.Bio) != "Streams every league night." || deref(inky.Twitch) != "https://www.twitch.tv/inky_fixture" ||
		deref(inky.YouTube) != "https://www.youtube.com/@inky_fixture" || inky.Instagram != nil ||
		deref(inky.StreamURL) != "https://www.twitch.tv/inky_fixture" {
		t.Errorf("inky = %+v", inky)
	}
	photos := 0
	for _, f := range p.Files {
		if f.Kind == FileStreamerPhoto {
			photos++
			if f.OwnerSourceID == "streamer:5" && f.URL != "/streamer-photo/5" {
				t.Errorf("photo %+v", f)
			}
		}
	}
	if photos != 3 {
		t.Errorf("%d streamer photos", photos)
	}
}

func TestMapStreams(t *testing.T) {
	p := mapFixture(t, novaAlias)
	if len(p.Streams) != 4 {
		t.Errorf("streams %+v", p.Streams)
	}
	for id, want := range map[string]StreamRow{
		"stream:1": {MatchSourceID: "match:17", StreamerSourceID: "streamer:3", CoStreamer: ptr("Echo"), Channel: ptr("ltd1"),
			StreamURL: ptr("https://www.twitch.tv/inkwell_fixture1"), VodURL: ptr("https://www.twitch.tv/videos/9001")},
		"stream:2": {MatchSourceID: "match:18", StreamerSourceID: "streamer:5", Channel: ptr("own"),
			StreamURL: ptr("https://www.twitch.tv/quill_fixture"), VodURL: ptr("https://www.twitch.tv/videos/9002")},
		"stream:3": {MatchSourceID: "match:2", StreamerSourceID: "streamer:8", StreamURL: ptr("https://www.twitch.tv/inkwell_fixture2")},
		"stream:7": {MatchSourceID: "relegation:1:2", StreamerSourceID: "streamer:8", Channel: ptr("ltd1"),
			StreamURL: ptr("https://www.twitch.tv/inkwell_fixture1"), VodURL: ptr("https://www.twitch.tv/videos/9007")},
	} {
		got := planStream(t, p, id)
		if got.MatchSourceID != want.MatchSourceID || got.StreamerSourceID != want.StreamerSourceID ||
			deref(got.CoStreamer) != deref(want.CoStreamer) || deref(got.Channel) != deref(want.Channel) ||
			deref(got.StreamURL) != deref(want.StreamURL) || deref(got.VodURL) != deref(want.VodURL) {
			t.Errorf("%s = %+v\nwant %+v", id, got, want)
		}
	}
	for _, want := range []string{
		"1 streams name a streamer not in /api/public/streamers, skipped: stream:4 (Ghost Caster)",
		"2 streams match no imported match, skipped: stream:5 (2026-10-22, no teams), stream:6 (2026-10-15 Amber Owls – Copper Foxes)",
	} {
		if !hasWarning(p, want) {
			t.Errorf("warning %q missing: %q", want, p.Warnings)
		}
	}
}

func TestImportStreamersAndStreams(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	must(t, db.st.AddAlias(ctx, "nova", "owl-nova", ""))
	dataDir := t.TempDir()
	var log strings.Builder
	res := run(t, db, fixtureOptions(t, dataDir, &log))
	if res.Report.Failed() {
		t.Fatalf("report:\n%s", res.Report)
	}
	for q, want := range map[string]string{
		"SELECT source_id, slug, name, public, account_id IS NULL FROM streamers ORDER BY id": "streamer:3|inky-fox|Inky Fox|1|1 streamer:5|quill-cast|Quill Cast|1|1 streamer:8|paper-lantern|Paper Lantern|1|1",
		"SELECT count(*) FROM streamers WHERE photo_path LIKE 'uploads/streamers/%'":          "3",
		`SELECT s.source_id, m.id, st.slug, coalesce(s.co_streamer, '-'), coalesce(s.channel, '-'), s.claimed_at <> ''
			FROM streams s JOIN matches m ON m.id = s.match_id JOIN streamers st ON st.id = s.streamer_id ORDER BY s.source_id`: "stream:1|17|inky-fox|Echo|ltd1|1 stream:2|18|quill-cast|-|own|1 stream:3|2|paper-lantern|-|-|1 stream:7|29|paper-lantern|-|ltd1|1",
		"SELECT stream_url, coalesce(vod_url, '-') FROM matches WHERE id IN (2, 17) ORDER BY id": "https://www.twitch.tv/inkwell_fixture2|- https://www.twitch.tv/inkwell_fixture2|https://www.twitch.tv/videos/9001",
	} {
		if got := db.query(t, q); got != want {
			t.Errorf("%s\n= %s\nwant %s", q, got, want)
		}
	}
	var photo string
	must(t, db.ro.QueryRow("SELECT photo_path FROM streamers WHERE source_id = 'streamer:3'").Scan(&photo))
	if _, err := os.Stat(filepath.Join(dataDir, photo)); err != nil {
		t.Errorf("photo: %v", err)
	}
	for name, want := range map[string]string{"streamers": "+3 ~0 =0 −0 stale 0", "streams": "+4 ~0 =0 −0 stale 0"} {
		if got := counts(tableDiff(t, res.Diff, name)); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
	if out := res.Report.String(); !strings.Contains(out, "streams        3 of 3 streamers and 4 of 7 streams imported\n") {
		t.Errorf("report:\n%s", out)
	}

	db.adminWrite(t, `UPDATE streamers SET name = 'Inky', edited_at = '2026-11-08T10:00:00Z' WHERE source_id = 'streamer:3';
		UPDATE streams SET co_streamer = 'Echo II' WHERE source_id = 'stream:1';
		UPDATE matches SET edited_at = '2026-11-08T10:00:00Z' WHERE id = 17`)
	for i := 1; i <= 2; i++ {
		again := run(t, db, fixtureOptions(t, dataDir, &log))
		if got := db.query(t, "SELECT st.name, s.co_streamer FROM streams s JOIN streamers st ON st.id = s.streamer_id WHERE s.source_id = 'stream:1'"); got != "Inky|Echo II" {
			t.Errorf("run %d: stream:1 = %s", i, got)
		}
		out := again.Diff.String()
		for _, want := range []string{
			"streamers      +0 ~0 =2 stale 0 kept 1\n",
			"  kept streamer:3  Inky (admin edit)\n",
			"streams        +0 ~0 =3 stale 0 kept 1\n",
			"  kept stream:1  Inky, Amber Owls – Copper Foxes (admin edit of match:17)\n",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("run %d: diff lacks %q:\n%s", i, want, out)
			}
		}
		if i == 2 && !again.Diff.Empty() {
			t.Errorf("re-import:\n%s", out)
		}
	}
}

func TestImportGivesStreamsToAStreamerCreatedHereWithTheSlug(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	must(t, db.st.AddAlias(ctx, "nova", "owl-nova", ""))
	db.adminWrite(t, `INSERT INTO streamers (slug, name, created_at) VALUES ('quill-cast', 'Quill', '2026-11-01T10:00:00Z')`)
	var log strings.Builder
	opt := fixtureOptions(t, t.TempDir(), &log)
	opt.NoFiles = true
	res := run(t, db, opt)
	if got := db.query(t, `SELECT st.name, coalesce(st.source_id, '-') FROM streams s JOIN streamers st ON st.id = s.streamer_id
		WHERE s.source_id = 'stream:2'`); got != "Quill|-" {
		t.Errorf("stream:2 by %s", got)
	}
	if !strings.Contains(res.Diff.String(), "streamer:5 not imported: a streamer created here has the slug quill-cast and gets its streams") {
		t.Errorf("diff:\n%s", res.Diff)
	}
	if again := run(t, db, opt); !again.Diff.Empty() {
		t.Errorf("re-import:\n%s", again.Diff)
	}
}

// Erased streamers stay erased when the original site still has them: one
// imported from there, and one created here who got the original's streams.
func TestImportLeavesErasedStreamersOut(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	must(t, db.st.AddAlias(ctx, "nova", "owl-nova", ""))
	db.adminWrite(t, `INSERT INTO streamers (slug, name, created_at) VALUES ('quill-cast', 'Quill Cast', '2026-11-01T10:00:00Z')`)
	var log strings.Builder
	opt := fixtureOptions(t, t.TempDir(), &log)
	run(t, db, opt)
	for i, slug := range []string{"inky-fox", "quill-cast"} {
		email := slug + "@example.org"
		if _, err := db.st.Invite(ctx, email, nil, nil, time.Now()); err != nil {
			t.Fatal(err)
		}
		a, err := db.st.AccountByEmail(ctx, email)
		must(t, err)
		db.adminWrite(t, fmt.Sprintf("UPDATE streamers SET account_id = %d WHERE slug = '%s'", a.ID, slug))
		if i == 1 {
			db.adminWrite(t, "UPDATE streams SET co_streamer = 'Quill Cast' WHERE source_id = 'stream:3'")
		}
		must(t, db.st.EraseAccount(ctx, a.ID, nil, time.Now()))
	}
	const state = `SELECT slug, name, coalesce(twitch, '-'), coalesce(photo_path, '-') FROM streamers ORDER BY id`
	const streams = `SELECT s.match_id, st.slug, coalesce(s.co_streamer, '-'), coalesce(m.stream_url, '-'), coalesce(m.vod_url, '-')
		FROM streams s JOIN streamers st ON st.id = s.streamer_id JOIN matches m ON m.id = s.match_id ORDER BY s.match_id`
	before := db.query(t, state) + "\n" + db.query(t, streams)
	if strings.Contains(strings.ToLower(before), "quill") || strings.Contains(strings.ToLower(before), "inky") {
		t.Fatalf("after erasing:\n%s", before)
	}
	res := run(t, db, opt)
	if after := db.query(t, state) + "\n" + db.query(t, streams); after != before {
		t.Errorf("after importing again:\n%s\nwant:\n%s", after, before)
	}
	if out := res.Diff.String(); !strings.Contains(out, "streamer:3 not imported: erased here") || !strings.Contains(out, "streamer:5 not imported: erased here") {
		t.Errorf("diff:\n%s", out)
	}
}

func TestImportWithoutStreamFiles(t *testing.T) {
	dir := t.TempDir()
	must(t, os.CopyFS(dir, os.DirFS(fixtureSite)))
	must(t, os.Remove(filepath.Join(dir, "api_public_streamers.json")))
	must(t, os.Remove(filepath.Join(dir, "api_public_streams.json")))

	ctx := context.Background()
	db := newTestDB(t)
	must(t, db.st.AddAlias(ctx, "nova", "owl-nova", ""))
	var log strings.Builder
	opt := fixtureOptions(t, t.TempDir(), &log)
	opt.Source = NewDir(dir)
	res := run(t, db, opt)
	if res.Report.Failed() || !res.Applied {
		t.Fatalf("applied %v, report:\n%s", res.Applied, res.Report)
	}
	if got := db.query(t, "SELECT (SELECT count(*) FROM streamers) || ' ' || (SELECT count(*) FROM streams)"); got != "0 0" {
		t.Errorf("streamers, streams = %s", got)
	}
	out := res.Diff.String() + res.Report.String()
	for _, want := range []string{
		"/api/public/streamers is not in the source: no streamers imported",
		"/api/public/streams is not in the source: no streams imported",
		"streams        not in the source, skipped\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestImportKeepsAStreamEditedHere(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	must(t, db.st.AddAlias(ctx, "nova", "owl-nova", ""))
	var log strings.Builder
	opt := fixtureOptions(t, t.TempDir(), &log)
	opt.NoFiles = true
	run(t, db, opt)
	db.adminWrite(t, "UPDATE streams SET channel = 'ltd2', co_streamer = 'Hier', source_id = NULL WHERE source_id = 'stream:2'")
	again := run(t, db, opt)
	if got := db.query(t, "SELECT channel, co_streamer, coalesce(source_id, '-') FROM streams WHERE match_id = 18"); got != "ltd2|Hier|-" {
		t.Errorf("stream of match 18 = %s", got)
	}
	if out := again.Diff.String(); !strings.Contains(out, "  kept stream:2 ") {
		t.Errorf("diff:\n%s", out)
	}
}
