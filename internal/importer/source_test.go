package importer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var png1x1 = []byte("\x89\x50\x4e\x47\x0d\x0a\x1a\x0a\x00\x00\x00\x0d\x49\x48\x44\x52\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90\x77\x53\xde\x00\x00\x00\x10\x49\x44\x41\x54\x78\x9c\x62\xfa\xbf\x9f\x01\x10\x00\x00\xff\xff\x04\x87\x01\xc1\x1b\x71\x6b\x28\x00\x00\x00\x00\x49\x45\x4e\x44\xae\x42\x60\x82")

func newHTTP(t *testing.T, base string) *httpSource {
	t.Helper()
	h := NewHTTP(base, "Inkwell test").(*httpSource)
	h.spacing = 0
	h.backoff = time.Millisecond
	return h
}

func TestHTTPSendsUserAgentAndSpacesRequests(t *testing.T) {
	var mu sync.Mutex
	var agents []string
	var arrived []time.Time
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		agents = append(agents, r.UserAgent())
		arrived = append(arrived, time.Now())
		mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/api/") {
			fmt.Fprint(w, `{"ok":true}`)
			return
		}
		w.Write(png1x1)
	}))
	defer srv.Close()

	src := NewHTTP(srv.URL, "Inkwell importer (+https://inkwell.siebert.ai)")
	ctx := context.Background()
	var v struct{ OK bool }
	if err := src.JSON(ctx, "/api/teams", &v); err != nil || !v.OK {
		t.Fatalf("JSON = %v, %+v", err, v)
	}
	data, ct, err := src.File(ctx, "/team-logo/owls")
	if err != nil || !bytes.Equal(data, png1x1) || ct != "image/png" {
		t.Fatalf("File = %d bytes, %q, %v", len(data), ct, err)
	}
	if err := src.JSON(ctx, "/api/public/matches", &v); err != nil {
		t.Fatal(err)
	}

	for _, ua := range agents {
		if ua != "Inkwell importer (+https://inkwell.siebert.ai)" {
			t.Errorf("User-Agent = %q", ua)
		}
	}
	for i := 1; i < len(arrived); i++ {
		if gap := arrived[i].Sub(arrived[i-1]); gap < requestSpacing {
			t.Errorf("request %d came %v after the previous one", i, gap)
		}
	}
}

func TestHTTPRetriesOverloadedServer(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			w.WriteHeader(http.StatusServiceUnavailable)
		case 2:
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			fmt.Fprint(w, `[1,2]`)
		}
	}))
	defer srv.Close()

	start := time.Now()
	var v []int
	if err := newHTTP(t, srv.URL).JSON(context.Background(), "/api/teams", &v); err != nil || len(v) != 2 {
		t.Fatalf("JSON = %v, %v", err, v)
	}
	if calls.Load() != 3 {
		t.Errorf("%d requests, want 3", calls.Load())
	}
	if elapsed := time.Since(start); elapsed < time.Second {
		t.Errorf("done after %v, Retry-After: 1 not honoured", elapsed)
	}
}

func TestHTTPGivesUpAfterRetries(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	err := newHTTP(t, srv.URL).JSON(context.Background(), "/api/teams", new(any))
	if err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if n := calls.Load(); n < 2 || n > 5 {
		t.Errorf("%d requests", n)
	}
}

func TestHTTPNotFound(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, `{"error":"Spieler nicht gefunden"}`, http.StatusNotFound)
	}))
	defer srv.Close()

	h := newHTTP(t, srv.URL)
	if err := h.JSON(context.Background(), "/api/player/nobody", new(any)); !errors.Is(err, ErrNotFound) {
		t.Errorf("JSON err = %v, want ErrNotFound", err)
	}
	if _, _, err := h.File(context.Background(), "/player-image/1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("File err = %v, want ErrNotFound", err)
	}
	if calls.Load() != 2 {
		t.Errorf("%d requests, want 2 (no retries)", calls.Load())
	}
}

func TestHTTPRefusesForeignHosts(t *testing.T) {
	var foreign atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		foreign.Add(1)
		w.Write(png1x1)
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/x.png", http.StatusFound)
	}))
	defer srv.Close()

	h := newHTTP(t, srv.URL)
	ctx := context.Background()
	if _, _, err := h.File(ctx, other.URL+"/x.png"); err == nil {
		t.Error("File fetched from a foreign host")
	}
	if _, _, err := h.File(ctx, "/player-image/1"); err == nil {
		t.Error("File followed a redirect to a foreign host")
	}
	if err := h.JSON(ctx, "/api/teams", new(any)); err == nil {
		t.Error("JSON followed a redirect to a foreign host")
	}
	if foreign.Load() != 0 {
		t.Errorf("foreign host got %d requests", foreign.Load())
	}
}

func TestHTTPAllowedHosts(t *testing.T) {
	h := newHTTP(t, "https://league.example")
	for raw, ok := range map[string]bool{
		"https://league.example/team-logo/owls":       true,
		"https://lh3.googleusercontent.com/d/abc":     true,
		"http://lh3.googleusercontent.com/d/abc":      false,
		"https://googleusercontent.com.evil.test/d/a": false,
		"https://evil.test/x":                         false,
		"http://league.example/team-logo/owls":        false,
		"https://www.league.example/":                 false,
	} {
		u, _ := url.Parse(raw)
		if err := h.allow(u); (err == nil) != ok {
			t.Errorf("allow(%s) = %v, want ok = %v", raw, err, ok)
		}
	}
}

func TestHTTPCapsResponseSize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			fmt.Fprintf(w, `"%s"`, strings.Repeat("x", 200))
			return
		}
		w.Write(png1x1)
		w.Write(make([]byte, 5<<20))
	}))
	defer srv.Close()

	if limit := NewHTTP(srv.URL, "").(*httpSource).fileLimit; limit != 25<<20 {
		t.Errorf("file limit %d, want 25 MB", limit)
	}
	h := newHTTP(t, srv.URL)
	h.fileLimit = 1 << 20
	if _, _, err := h.File(context.Background(), "/team-logo/huge"); err == nil {
		t.Error("File accepted more than its limit")
	}
	h.jsonLimit = 100
	if err := h.JSON(context.Background(), "/api/teams", new(string)); err == nil {
		t.Error("JSON accepted more than its limit")
	}
}

func TestJSONFileName(t *testing.T) {
	for path, want := range map[string]string{
		"/api/table/1?season=2":       "api_table_1_season_2.json",
		"/api/public/calendar-events": "api_public_calendar-events.json",
		"/api/player/owl-nova":        "api_player_owl-nova.json",
		"/api/x?a=1&b=2":              "api_x_a_1_b_2.json",
	} {
		if got := filepath.Base(openLayout("d").jsonFile(path)); got != want {
			t.Errorf("jsonFile(%q) = %q, want %q", path, got, want)
		}
	}
	sum := sha256.Sum256([]byte("/team-logo/owls"))
	if got, want := openLayout("d").file("/team-logo/owls"), filepath.Join("files", hex.EncodeToString(sum[:])); got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestDirSource(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "api_table_1_season_2.json"), []byte(`{"season":2}`), 0o644)
	os.MkdirAll(filepath.Join(dir, "files"), 0o755)
	os.WriteFile(filepath.Join(dir, openLayout(dir).file("/team-logo/owls")), png1x1, 0o644)

	src := NewDir(dir)
	ctx := context.Background()
	var st Standings
	if err := src.JSON(ctx, "/api/table/1?season=2", &st); err != nil || st.Season != 2 {
		t.Fatalf("JSON = %v, %+v", err, st)
	}
	if err := src.JSON(ctx, "/api/table/1?season=3", &st); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing JSON: err = %v", err)
	}
	data, ct, err := src.File(ctx, "/team-logo/owls")
	if err != nil || !bytes.Equal(data, png1x1) || ct != "image/png" {
		t.Errorf("File = %d bytes, %q, %v", len(data), ct, err)
	}
	if _, _, err := src.File(ctx, "/team-logo/foxes"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing file: err = %v", err)
	}
}

func TestRecordReplaysOffline(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.RequestURI() {
		case "/api/table/1?season=2":
			fmt.Fprint(w, `{"division":"Division 1","season":2,"rows":[{"team":"Amber Owls","rank":1}]}`)
		case "/player-image/7":
			w.Write(png1x1)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	rec := Record(newHTTP(t, srv.URL), dir)
	ctx := context.Background()
	var live Standings
	if err := rec.JSON(ctx, "/api/table/1?season=2", &live); err != nil || len(live.Rows) != 1 {
		t.Fatalf("JSON = %v, %+v", err, live)
	}
	if _, _, err := rec.File(ctx, "/player-image/7"); err != nil {
		t.Fatal(err)
	}
	if err := rec.JSON(ctx, "/api/player/nobody", new(any)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("404: err = %v", err)
	}
	srv.Close()

	replay := NewDir(dir)
	var again Standings
	if err := replay.JSON(ctx, "/api/table/1?season=2", &again); err != nil || again.Rows[0].Team != "Amber Owls" || again.Division != "Division 1" {
		t.Errorf("replayed JSON = %v, %+v", err, again)
	}
	if data, ct, err := replay.File(ctx, "/player-image/7"); err != nil || !bytes.Equal(data, png1x1) || ct != "image/png" {
		t.Errorf("replayed File = %d bytes, %q, %v", len(data), ct, err)
	}
	if err := replay.JSON(ctx, "/api/player/nobody", new(any)); !errors.Is(err, ErrNotFound) {
		t.Errorf("replayed 404: err = %v", err)
	}
}

func writeArchive(t *testing.T, files map[string][]byte, manifest string) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range files {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if manifest != "" {
		os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o644)
	}
	return dir
}

func TestDirReadsAnArchive(t *testing.T) {
	sum := sha256.Sum256(png1x1)
	hash := hex.EncodeToString(sum[:])
	photo := []byte("\xff\xd8\xff\xe0 not really a jpeg")
	photoSum := sha256.Sum256(photo)
	fallbackURL := "/player-image/99"
	dir := writeArchive(t, map[string][]byte{
		"api/api_teams.json":           []byte(`[{"id":1,"name":"Amber Owls"}]`),
		"logos/owls.png":               png1x1,
		"players/hoot.jpg":             photo,
		"players/pip.png":              png1x1,
		"files/" + hexSHA(fallbackURL): png1x1,
	}, `{"source":"https://league.example","players":[
		{"slug":"hoot","sourceUrl":"https://lh3.googleusercontent.com/d/hoot","file":"players/hoot.jpg","sha256":"`+hex.EncodeToString(photoSum[:])+`"},
		{"slug":"pip","sourceUrl":"https://league.example/player-image/3","file":"players/pip.png","sha256":"`+strings.Repeat("0", 64)+`"},
		{"slug":null,"sourceUrl":"https://league.example/player-image/4","file":"../outside.png","sha256":"`+hash+`"},
		{"slug":"none","sourceUrl":null,"file":null}],
	 "teams":[{"id":1,"logoSlug":"owls","sourceUrl":"https://league.example/team-logo/owls","file":"logos/owls.png","sha256":"`+hash+`"},
		{"id":21,"logoSlug":null,"sourceUrl":null,"file":null}]}`)

	src := NewDir(dir)
	ctx := context.Background()
	var teams []Team
	if err := src.JSON(ctx, "/api/teams", &teams); err != nil || len(teams) != 1 {
		t.Fatalf("JSON from api/ = %v, %+v", err, teams)
	}
	for _, url := range []string{"/team-logo/owls", "https://league.example/team-logo/owls"} {
		if data, ct, err := src.File(ctx, url); err != nil || !bytes.Equal(data, png1x1) || ct != "image/png" {
			t.Errorf("File(%s) = %d bytes, %q, %v", url, len(data), ct, err)
		}
	}
	if data, _, err := src.File(ctx, "https://lh3.googleusercontent.com/d/hoot"); err != nil || !bytes.Equal(data, photo) {
		t.Errorf("photo = %d bytes, %v", len(data), err)
	}
	if _, _, err := src.File(ctx, "/player-image/3"); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("a file whose sha256 differs: err = %v", err)
	}
	if _, _, err := src.File(ctx, "/player-image/4"); err == nil {
		t.Error("read a manifest file outside the archive")
	}
	if data, _, err := src.File(ctx, fallbackURL); err != nil || !bytes.Equal(data, png1x1) {
		t.Errorf("fallback to files/ = %d bytes, %v", len(data), err)
	}
	if _, _, err := src.File(ctx, "/team-logo/foxes"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown URL: err = %v", err)
	}
}

func TestDirRefusesABrokenManifest(t *testing.T) {
	dir := writeArchive(t, map[string][]byte{"api/api_teams.json": []byte(`[]`)}, `{"source":`)
	if _, _, err := NewDir(dir).File(context.Background(), "/team-logo/owls"); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want the manifest's error", err)
	}
}

func hexSHA(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestDirStaysInsideTheArchive(t *testing.T) {
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "secret.png"), png1x1, 0o644)
	os.WriteFile(filepath.Join(outside, "secret.json"), []byte(`[]`), 0o644)
	os.WriteFile(filepath.Join(outside, hexSHA("/x")), png1x1, 0o644)
	sum := sha256.Sum256(png1x1)
	dir := writeArchive(t, map[string][]byte{"api/api_teams.json": []byte(`[]`)}, `{"source":"https://league.example","players":[
		{"sourceUrl":"/player-image/1","file":"players/link.png","sha256":"`+hex.EncodeToString(sum[:])+`"},
		{"sourceUrl":"/player-image/2","file":"players/huge.png","sha256":"`+hex.EncodeToString(sum[:])+`"}]}`)
	os.MkdirAll(filepath.Join(dir, "players"), 0o755)
	if err := os.Symlink(filepath.Join(outside, "secret.png"), filepath.Join(dir, "players", "link.png")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	os.Symlink(filepath.Join(outside, "secret.json"), filepath.Join(dir, "api", "api_players_index.json"))
	os.Symlink(outside, filepath.Join(dir, "files"))
	huge := filepath.Join(dir, "players", "huge.png")
	os.WriteFile(huge, png1x1, 0o644)
	os.Truncate(huge, 25<<20+1)
	os.WriteFile(filepath.Join(dir, "api", "api_public_matches.json"), nil, 0o644)
	os.Truncate(filepath.Join(dir, "api", "api_public_matches.json"), 10<<20+1)

	src := NewDir(dir)
	ctx := context.Background()
	if _, _, err := src.File(ctx, "/player-image/1"); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("a symlink out of the archive: err = %v", err)
	}
	if err := src.JSON(ctx, "/api/players/index", new(any)); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("a JSON symlink out of the archive: err = %v", err)
	}
	if _, _, err := src.File(ctx, "/x"); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("files/ symlinked out of the archive: err = %v", err)
	}
	if _, _, err := src.File(ctx, "/player-image/2"); err == nil || !strings.Contains(err.Error(), "bytes") {
		t.Errorf("a file over 25 MB: err = %v", err)
	}
	if err := src.JSON(ctx, "/api/public/matches", new(any)); err == nil || !strings.Contains(err.Error(), "bytes") {
		t.Errorf("JSON over 10 MB: err = %v", err)
	}
}

func TestHTTPRetriesDroppedConnections(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				conn.Close()
			}
			return
		}
		fmt.Fprint(w, `[1]`)
	}))
	defer srv.Close()

	var v []int
	if err := newHTTP(t, srv.URL).JSON(context.Background(), "/api/teams", &v); err != nil || len(v) != 1 {
		t.Fatalf("JSON = %v, %v", err, v)
	}
	if calls.Load() != 2 {
		t.Errorf("%d requests, want 2", calls.Load())
	}
}

func TestHTTPDoesNotRetryACanceledRequest(t *testing.T) {
	var calls atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		cancel()
		<-r.Context().Done()
	}))
	defer srv.Close()

	if err := newHTTP(t, srv.URL).JSON(ctx, "/api/teams", new(any)); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	if calls.Load() != 1 {
		t.Errorf("%d requests, want 1", calls.Load())
	}
}

func TestHTTPSpacesRedirects(t *testing.T) {
	var mu sync.Mutex
	arrived := map[string]time.Time{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		arrived[r.URL.Path] = time.Now()
		mu.Unlock()
		if r.URL.Path == "/player-image/1" {
			http.Redirect(w, r, "/player-image/1.png", http.StatusFound)
			return
		}
		w.Write(png1x1)
	}))
	defer srv.Close()

	if _, _, err := NewHTTP(srv.URL, "test").File(context.Background(), "/player-image/1"); err != nil {
		t.Fatal(err)
	}
	if gap := arrived["/player-image/1.png"].Sub(arrived["/player-image/1"]); gap < requestSpacing {
		t.Errorf("redirect followed after %v", gap)
	}
}

func TestHTTPSpacesFromTheResponse(t *testing.T) {
	const slow = 200 * time.Millisecond
	var mu sync.Mutex
	var arrived []time.Time
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		arrived = append(arrived, time.Now())
		first := len(arrived) == 1
		mu.Unlock()
		if first {
			time.Sleep(slow)
		}
		fmt.Fprint(w, `{}`)
	}))
	defer srv.Close()

	h := newHTTP(t, srv.URL)
	h.spacing = 100 * time.Millisecond
	for range 2 {
		if err := h.JSON(context.Background(), "/api/teams", new(any)); err != nil {
			t.Fatal(err)
		}
	}
	if gap := arrived[1].Sub(arrived[0]); gap < slow+h.spacing {
		t.Errorf("second request came %v after the first, want at least %v", gap, slow+h.spacing)
	}
}

func TestRecordForgetsWhatIsGone(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	dir := t.TempDir()
	l := openLayout(dir)
	os.WriteFile(filepath.Join(dir, l.jsonFile("/api/player/gone")), []byte(`{"slug":"gone"}`), 0o644)
	os.MkdirAll(filepath.Join(dir, "files"), 0o755)
	os.WriteFile(filepath.Join(dir, l.file("/player-image/9")), png1x1, 0o644)

	rec := Record(newHTTP(t, srv.URL), dir)
	ctx := context.Background()
	if err := rec.JSON(ctx, "/api/player/gone", new(any)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("JSON err = %v", err)
	}
	if _, _, err := rec.File(ctx, "/player-image/9"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("File err = %v", err)
	}
	replay := NewDir(dir)
	if err := replay.JSON(ctx, "/api/player/gone", new(any)); !errors.Is(err, ErrNotFound) {
		t.Errorf("replayed JSON err = %v, want ErrNotFound", err)
	}
	if _, _, err := replay.File(ctx, "/player-image/9"); !errors.Is(err, ErrNotFound) {
		t.Errorf("replayed File err = %v, want ErrNotFound", err)
	}
}

func TestHTTPConcurrentSlowBody(t *testing.T) {
	headers := make(chan struct{})
	end := make(chan time.Time, 1)
	next := make(chan time.Time, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			w.(http.Flusher).Flush()
			close(headers)
			time.Sleep(150 * time.Millisecond)
			end <- time.Now()
		} else {
			next <- time.Now()
		}
		fmt.Fprint(w, "{}")
	}))
	defer srv.Close()
	h := newHTTP(t, srv.URL)
	h.spacing = 50 * time.Millisecond
	errs := make(chan error, 2)
	go func() { errs <- h.JSON(context.Background(), "/slow", new(any)) }()
	select {
	case <-headers:
	case err := <-errs:
		t.Fatalf("first request ended before headers: %v", err)
	}
	go func() { errs <- h.JSON(context.Background(), "/next", new(any)) }()
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if gap := (<-next).Sub(<-end); gap < h.spacing {
		t.Fatalf("gap after slow body: %v, want at least %v", gap, h.spacing)
	}
}
