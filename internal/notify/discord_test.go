package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type hook struct {
	calls   atomic.Int32
	replies []func(w http.ResponseWriter)
	last    atomic.Value
}

func (h *hook) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	n := int(h.calls.Add(1))
	body, _ := io.ReadAll(r.Body)
	h.last.Store(string(body))
	reply := h.replies[min(n, len(h.replies))-1]
	reply(w)
}

func status(code int, body string) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		io.WriteString(w, body)
	}
}

func testDiscord(t *testing.T, replies ...func(w http.ResponseWriter)) (*Discord, *hook) {
	t.Helper()
	h := &hook{replies: replies}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	d := NewDiscord(srv.URL + "/api/webhooks/1/secret-token")
	d.MaxWait = time.Second
	return d, h
}

func TestDiscordPost(t *testing.T) {
	d, h := testDiscord(t, status(http.StatusNoContent, ""))
	if err := d.Post(context.Background(), "Ergebnis: @everyone 4:2"); err != nil {
		t.Fatal(err)
	}
	var msg struct {
		Content         string `json:"content"`
		AllowedMentions struct {
			Parse []string `json:"parse"`
		} `json:"allowed_mentions"`
	}
	if err := json.Unmarshal([]byte(h.last.Load().(string)), &msg); err != nil {
		t.Fatal(err)
	}
	if msg.Content != "Ergebnis: @everyone 4:2" || msg.AllowedMentions.Parse == nil || len(msg.AllowedMentions.Parse) != 0 {
		t.Fatalf("sent %+v", msg)
	}
}

func TestDiscordWaitsOutOneRateLimit(t *testing.T) {
	d, h := testDiscord(t, status(http.StatusTooManyRequests, `{"retry_after": 0.05, "global": false}`), status(http.StatusNoContent, ""))
	start := time.Now()
	if err := d.Post(context.Background(), "hallo"); err != nil {
		t.Fatal(err)
	}
	if h.calls.Load() != 2 || time.Since(start) < 50*time.Millisecond {
		t.Fatalf("%d calls in %s", h.calls.Load(), time.Since(start))
	}
}

func TestDiscordGivesUpAfterTheRetry(t *testing.T) {
	d, h := testDiscord(t, status(http.StatusTooManyRequests, `{"retry_after": 0.01}`))
	if err := d.Post(context.Background(), "hallo"); err == nil {
		t.Fatal("no error after two rate limits")
	}
	if h.calls.Load() != 2 {
		t.Fatalf("%d calls, want the post and one retry", h.calls.Load())
	}
}

func TestDiscordDoesntWaitLong(t *testing.T) {
	d, h := testDiscord(t, status(http.StatusTooManyRequests, `{"retry_after": 600}`))
	if err := d.Post(context.Background(), "hallo"); err == nil || h.calls.Load() != 1 {
		t.Fatalf("%d calls, %v", h.calls.Load(), err)
	}
}

func TestDiscordErrorsDontRetryOrLeakTheURL(t *testing.T) {
	d, h := testDiscord(t, status(http.StatusInternalServerError, ""))
	if err := d.Post(context.Background(), "hallo"); err == nil || h.calls.Load() != 1 {
		t.Fatalf("%d calls, %v", h.calls.Load(), err)
	}
	gone := NewDiscord("http://127.0.0.1:1/api/webhooks/1/secret-token")
	err := gone.Post(context.Background(), "hallo")
	if err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("error %v", err)
	}
}

func TestNewDiscordOff(t *testing.T) {
	if NewDiscord("") != nil {
		t.Fatal("an empty URL turns Discord on")
	}
}
