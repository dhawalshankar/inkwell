package cards

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"inkwell/internal/decks"
	"inkwell/internal/store"
)

const fixture = "../../testdata/lorcast"

func openStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func syncFixture(t *testing.T, st *store.Store) Result {
	t.Helper()
	res, err := Sync(context.Background(), st, DirSource(fixture))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestCopyLimit(t *testing.T) {
	for text, want := range map[string]int{
		"You may have up to 99 copies of this character in your deck.": 99,
		"You may have 2 copies of this item in your deck.":             2,
		"A maximum of 3 copies is allowed.":                            3,
		"You may have any number of this item in your deck.":           0,
		"No more than 5 copies.":                                       5,
	} {
		got := copyLimit(text)
		if got == nil || *got != want {
			t.Errorf("copyLimit(%q) = %v, want %d", text, got, want)
		}
	}
	if got := copyLimit("This character costs 2 ink."); got != nil {
		t.Errorf("ordinary text got limit %d", *got)
	}
}

func TestSync(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()
	if last, _ := st.CardsSyncedAt(ctx); !last.IsZero() {
		t.Fatalf("synced at %v before any sync", last)
	}
	res := syncFixture(t, st)
	if res.Sets != 9 || res.Cards != 81 || len(res.ChangedImages) != 0 {
		t.Fatalf("sync = %+v", res)
	}
	if last, _ := st.CardsSyncedAt(ctx); time.Since(last) > time.Minute {
		t.Errorf("synced at %v", last)
	}

	keys := []string{
		decks.Key("Hades - Infernal Schemer"), decks.Key("Mickey Mouse - Detective"), decks.Key("Mad Hatter - Unruly Eccentric"),
		decks.Key("Li Shang - General's Son"), decks.Key("Felix Madrigal - Fun-Loving Family Man"), decks.Key("One Jump Ahead"),
		decks.Key("Nobody - Nowhere"),
	}
	cards, err := st.CardsByKey(ctx, keys)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		// Reprinted in Fabled (9): the newer printing.
		keys[0]: "9 sapphire Character",
		// A promo and two main sets: the newest main set's.
		keys[1]: "10 sapphire Character",
		// Dual-ink.
		keys[2]: "D23 emerald_ruby Character",
		keys[3]: "4 ruby Character",
		keys[4]: "4 amber Character",
		keys[5]: "9 sapphire Action",
	} {
		c, ok := cards[key]
		if got := c.SetCode + " " + c.Ink + " " + c.Type(); !ok || got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if !cards[keys[5]].IsSong() || !cards[keys[5]].HasImage || len(cards) != 6 {
		t.Errorf("cards %+v", cards)
	}

	// A second sync updates in place and reports changed images.
	dir := t.TempDir()
	copyDir(t, fixture, dir)
	p := filepath.Join(dir, "sets", "9", "cards.json")
	body, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(body), "digital/normal/", "digital/normal/v2/", 1)), 0o644)
	res, err = Sync(ctx, st, DirSource(dir))
	if err != nil || res.Cards != 81 || len(res.ChangedImages) != 1 {
		t.Fatalf("resync = %+v, %v", res, err)
	}
}

func TestSyncFailureKeepsTheCatalogue(t *testing.T) {
	st := openStore(t)
	syncFixture(t, st)
	dir := t.TempDir()
	copyDir(t, fixture, dir)
	os.Remove(filepath.Join(dir, "sets", "13", "cards.json"))
	if _, err := Sync(context.Background(), st, DirSource(dir)); err == nil {
		t.Fatal("sync with a missing set succeeded")
	}
	cards, _ := st.CardsByKey(context.Background(), []string{decks.Key("Potato")})
	if len(cards) != 1 {
		t.Error("failed sync lost cards")
	}
}

func TestHTTPSource(t *testing.T) {
	var ua string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua = r.UserAgent()
		if r.URL.Path == "/v0/sets" {
			w.Write([]byte(`{"results":[]}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	src := HTTPSource{Base: srv.URL + "/v0/", UserAgent: "Inkwell (+https://liga.example)"}
	body, err := src.Fetch(context.Background(), "sets")
	if err != nil || string(body) != `{"results":[]}` || ua != "Inkwell (+https://liga.example)" {
		t.Errorf("fetch = %q, %v, UA %q", body, err, ua)
	}
	if _, err := src.Fetch(context.Background(), "sets/x/cards"); err == nil {
		t.Error("a 404 is no error")
	}
	if _, err := Sync(context.Background(), openStore(t), src); err == nil {
		t.Error("an empty catalogue synced")
	}
}

type fakeCDN struct {
	hits atomic.Int32
	ct   string
}

func (f *fakeCDN) RoundTrip(r *http.Request) (*http.Response, error) {
	f.hits.Add(1)
	time.Sleep(20 * time.Millisecond)
	if r.URL.Host != ImageHost {
		return nil, io.ErrUnexpectedEOF
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {f.ct}},
		Body: io.NopCloser(strings.NewReader("image " + r.URL.Path)), Request: r}, nil
}

const hades = "crd_c8c53c6d6e8a4c6c8fd0d3d1f87b4b2e"

func TestImages(t *testing.T) {
	st := openStore(t)
	syncFixture(t, st)
	cards, _ := st.CardsByKey(context.Background(), []string{decks.Key("Hades - Infernal Schemer")})
	id := cards[decks.Key("Hades - Infernal Schemer")].ID
	cdn := &fakeCDN{ct: "image/avif"}
	im := &Images{Dir: t.TempDir(), Store: st, Client: &http.Client{Transport: cdn}}
	mux := http.NewServeMux()
	mux.Handle("GET /media/cards/{id}", im)

	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest("GET", "/media/cards/"+id, nil))
			if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/avif" ||
				!strings.HasPrefix(rec.Body.String(), "image /card/digital/normal/"+id) {
				t.Errorf("GET = %d %q %q", rec.Code, rec.Header(), rec.Body)
			}
		})
	}
	wg.Wait()
	if n := cdn.hits.Load(); n != 1 {
		t.Errorf("%d upstream fetches for one image", n)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/media/cards/"+id, nil))
	if rec.Code != 200 || cdn.hits.Load() != 1 || rec.Header().Get("Cache-Control") != "public, max-age=604800" {
		t.Errorf("cached GET = %d after %d fetches, %q", rec.Code, cdn.hits.Load(), rec.Header())
	}

	im.Forget([]string{id})
	mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/media/cards/"+id, nil))
	if cdn.hits.Load() != 2 {
		t.Error("a forgotten image isn't fetched again")
	}

	for path, want := range map[string]int{
		"/media/cards/" + hades:      404, // no such card
		"/media/cards/crd_..%2fdata": 404,
		"/media/cards/x":             404,
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != want {
			t.Errorf("GET %s = %d, want %d", path, rec.Code, want)
		}
	}

	cdn.ct = "text/html"
	im.Forget([]string{id})
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/media/cards/"+id, nil))
	if rec.Code != http.StatusBadGateway || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("non-image upstream = %d %q", rec.Code, rec.Header())
	}
}

func copyDir(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		body, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), body, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}
