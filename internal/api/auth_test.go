package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"inkwell/internal/store"
)

const cookie = "__Host-inkwell_session"

type sentMail struct{ to, subject, body string }

type fakeMail struct{ sent chan sentMail }

func (f *fakeMail) Send(_ context.Context, to, subject, body string) error {
	f.sent <- sentMail{to, subject, body}
	return nil
}

func post(t *testing.T, h http.Handler, path, body string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.RemoteAddr = "192.0.2.1:1234"
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == cookie {
			if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
				t.Fatalf("session cookie attributes: %+v", c)
			}
			return c.Value
		}
	}
	t.Fatalf("no session cookie in %v", rec.Result().Header["Set-Cookie"])
	return ""
}

func me(t *testing.T, a *API, session string) *accountJSON {
	t.Helper()
	rec := get(t, a, "/api/auth/me", "Cookie", cookie+"="+session)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("me = %d %v\n%s", rec.Code, rec.Header(), rec.Body)
	}
	var resp meResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp.Account
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status || (code != "" && !strings.Contains(rec.Body.String(), `"code":"`+code+`"`)) {
		t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, status, code)
	}
}

func TestSignupLoginLogout(t *testing.T) {
	a, s := newTestAPI(t)
	invite, err := s.Invite(context.Background(), "kim@example.org", []string{"admin"}, nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if me(t, a, "") != nil {
		t.Fatal("anonymous me isn't null")
	}

	rec := post(t, a, "/api/auth/link", `{"kind":"invite","token":"`+invite+`"}`)
	wantStatus(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"email":"kim@example.org"`) {
		t.Fatalf("link = %s", rec.Body)
	}
	wantStatus(t, post(t, a, "/api/auth/link", `{"kind":"invite","token":"nope"}`), http.StatusGone, "link_invalid")

	wantStatus(t, post(t, a, "/api/auth/signup", `{"token":"`+invite+`","name":"Kim","password":"short"}`), http.StatusBadRequest, "bad_request")
	wantStatus(t, post(t, a, "/api/auth/signup", `{"token":"`+invite+`","name":"  ","password":"lang genug, wirklich"}`), http.StatusBadRequest, "bad_request")
	rec = post(t, a, "/api/auth/signup", `{"token":"`+invite+`","name":" Kim   Doe ","password":"lang genug, wirklich"}`)
	wantStatus(t, rec, http.StatusOK, "")
	session := sessionCookie(t, rec)
	if acc := me(t, a, session); acc == nil || acc.Name != "Kim Doe" || acc.Roles[0] != "admin" {
		t.Fatalf("me after signup = %+v", acc)
	}
	wantStatus(t, post(t, a, "/api/auth/signup", `{"token":"`+invite+`","name":"Kim","password":"lang genug, wirklich"}`), http.StatusGone, "link_invalid")

	wantStatus(t, post(t, a, "/api/auth/logout", `{}`, "Cookie", cookie+"="+session), http.StatusOK, "")
	if me(t, a, session) != nil {
		t.Fatal("session survived logout")
	}

	wantStatus(t, post(t, a, "/api/auth/login", `{"email":"kim@example.org","password":"falsch, ganz falsch"}`), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, post(t, a, "/api/auth/login", `{"email":"nobody@example.org","password":"lang genug, wirklich"}`), http.StatusUnauthorized, "unauthorized")
	rec = post(t, a, "/api/auth/login", `{"email":" KIM@example.org","password":"lang genug, wirklich"}`)
	wantStatus(t, rec, http.StatusOK, "")
	if acc := me(t, a, sessionCookie(t, rec)); acc == nil || acc.Email != "kim@example.org" {
		t.Fatalf("me after login = %+v", acc)
	}
}

func TestLoginRateLimit(t *testing.T) {
	a, s := newTestAPI(t)
	invite, _ := s.Invite(context.Background(), "kim@example.org", nil, nil, time.Now())
	wantStatus(t, post(t, a, "/api/auth/signup", `{"token":"`+invite+`","name":"Kim","password":"lang genug, wirklich"}`), http.StatusOK, "")

	now := time.Now()
	a.now = func() time.Time { return now }
	right := `{"email":"kim@example.org","password":"lang genug, wirklich"}`
	// A right password takes its attempt back, so it doesn't count towards the limit.
	for range 2 * loginPerEmailAddr {
		wantStatus(t, post(t, a, "/api/auth/login", right), http.StatusOK, "")
	}
	for range loginPerEmailAddr {
		wantStatus(t, post(t, a, "/api/auth/login", `{"email":"kim@example.org","password":"daneben daneben"}`), http.StatusUnauthorized, "")
	}
	// Locked now from this address, even with the right password, until the window has passed.
	wantStatus(t, post(t, a, "/api/auth/login", right), http.StatusTooManyRequests, "too_many_requests")
	// The owner, logging in from elsewhere, isn't locked out by someone else's guesses.
	wantStatus(t, post(t, a, "/api/auth/login", right, "X-Forwarded-For", "198.51.100.7"), http.StatusOK, "")
	now = now.Add(loginWindow)
	wantStatus(t, post(t, a, "/api/auth/login", right), http.StatusOK, "")
}

// Guesses sent at the same moment are counted before any of them is checked,
// so they can't all slip past the limit.
func TestLoginRateLimitConcurrent(t *testing.T) {
	a, s := newTestAPI(t)
	invite, _ := s.Invite(context.Background(), "kim@example.org", nil, nil, time.Now())
	wantStatus(t, post(t, a, "/api/auth/signup", `{"token":"`+invite+`","name":"Kim","password":"lang genug, wirklich"}`), http.StatusOK, "")

	const n = 30
	codes := make(chan int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- post(t, a, "/api/auth/login", fmt.Sprintf(`{"email":"kim@example.org","password":"daneben %d daneben"}`, i)).Code
		}()
	}
	wg.Wait()
	close(codes)
	checked := 0
	for c := range codes {
		if c == http.StatusUnauthorized {
			checked++
		} else if c != http.StatusTooManyRequests && c != http.StatusServiceUnavailable {
			t.Errorf("status %d", c)
		}
	}
	if checked > loginPerEmailAddr {
		t.Errorf("%d of %d parallel guesses were checked, limit %d", checked, n, loginPerEmailAddr)
	}
}

// A failed login is recorded whether or not the account exists, so both cost the same.
func TestLoginFailureAudited(t *testing.T) {
	a, s := newTestAPI(t)
	wantStatus(t, post(t, a, "/api/auth/login", `{"email":"nobody@example.org","password":"lang genug, wirklich"}`), http.StatusUnauthorized, "")
	log, err := s.AuditLog(context.Background(), 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != 1 || log[0].Action != "account.login_failed" || log[0].AccountID != nil || log[0].Target == nil || *log[0].Target != "nobody@example.org" {
		t.Fatalf("audit log = %+v", log)
	}
}

func TestMutationGuard(t *testing.T) {
	a, _ := newTestAPI(t)
	body := `{"email":"kim@example.org","password":"x"}`
	wantStatus(t, post(t, a, "/api/auth/login", body, "Sec-Fetch-Site", "cross-site"), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, "/api/auth/login", body, "Sec-Fetch-Site", "same-site"), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, "/api/auth/login", body, "Sec-Fetch-Site", "", "Origin", "https://evil.example"), http.StatusForbidden, "forbidden")
	wantStatus(t, post(t, a, "/api/auth/login", body, "Content-Type", "text/plain"), http.StatusUnsupportedMediaType, "")
	wantStatus(t, post(t, a, "/api/auth/login", body, "Sec-Fetch-Site", "", "Origin", "https://liga.example"), http.StatusUnauthorized, "")
	wantStatus(t, post(t, a, "/api/auth/login", body, "Sec-Fetch-Site", "", "Origin", "http://example.com"), http.StatusUnauthorized, "") // the request's own host
	wantStatus(t, post(t, a, "/api/auth/password", `{}`), http.StatusUnauthorized, "unauthorized")
}

func TestPasswordReset(t *testing.T) {
	a, s := newTestAPI(t)
	mails := &fakeMail{sent: make(chan sentMail, 4)}
	a.WithMail(mails)
	invite, _ := s.Invite(context.Background(), "kim@example.org", nil, nil, time.Now())
	rec := post(t, a, "/api/auth/signup", `{"token":"`+invite+`","name":"Kim","password":"lang genug, wirklich"}`)
	old := sessionCookie(t, rec)

	// An unknown address gets the same answer as a known one, and no mail.
	wantStatus(t, post(t, a, "/api/auth/reset-request", `{"email":"nobody@example.org"}`), http.StatusNoContent, "")
	wantStatus(t, post(t, a, "/api/auth/reset-request", `{"email":"Kim@Example.org"}`), http.StatusNoContent, "")
	var m sentMail
	select {
	case m = <-mails.sent:
	case <-time.After(5 * time.Second):
		t.Fatal("no reset mail")
	}
	if m.to != "kim@example.org" || m.subject != ResetMailSubject || !strings.Contains(m.body, "Hallo Kim,") {
		t.Fatalf("mail = %+v", m)
	}
	select {
	case extra := <-mails.sent:
		t.Fatalf("unexpected mail %+v", extra)
	default:
	}
	_, token, ok := strings.Cut(m.body, "https://liga.example/passwort-reset#")
	if !ok {
		t.Fatalf("no link in %q", m.body)
	}
	token = strings.Fields(token)[0]

	wantStatus(t, post(t, a, "/api/auth/link", `{"kind":"reset","token":"`+token+`"}`), http.StatusOK, "")
	rec = post(t, a, "/api/auth/reset", `{"token":"`+token+`","password":"ganz neues Passwort"}`)
	wantStatus(t, rec, http.StatusOK, "")
	if me(t, a, old) != nil {
		t.Fatal("old session survived the reset")
	}
	if me(t, a, sessionCookie(t, rec)) == nil {
		t.Fatal("no session after the reset")
	}
	wantStatus(t, post(t, a, "/api/auth/login", `{"email":"kim@example.org","password":"ganz neues Passwort"}`), http.StatusOK, "")

	// Per address, a fourth request in the hour sends nothing but answers the same.
	for range resetPerEmail {
		wantStatus(t, post(t, a, "/api/auth/reset-request", `{"email":"kim@example.org"}`), http.StatusNoContent, "")
	}
	time.Sleep(50 * time.Millisecond)
	if n := len(mails.sent); n != resetPerEmail-1 {
		t.Fatalf("%d more mails, want %d", n, resetPerEmail-1)
	}
}

func TestChangePassword(t *testing.T) {
	a, s := newTestAPI(t)
	invite, _ := s.Invite(context.Background(), "kim@example.org", nil, nil, time.Now())
	session := sessionCookie(t, post(t, a, "/api/auth/signup", `{"token":"`+invite+`","name":"Kim","password":"lang genug, wirklich"}`))
	other := sessionCookie(t, post(t, a, "/api/auth/login", `{"email":"kim@example.org","password":"lang genug, wirklich"}`))
	c := cookie + "=" + session

	wantStatus(t, post(t, a, "/api/auth/password", `{"current":"falsch falsch","password":"ganz neues Passwort"}`, "Cookie", c), http.StatusBadRequest, "wrong_password")
	wantStatus(t, post(t, a, "/api/auth/password", `{"current":"lang genug, wirklich","password":"kurz"}`, "Cookie", c), http.StatusBadRequest, "bad_request")
	rec := post(t, a, "/api/auth/password", `{"current":"lang genug, wirklich","password":"ganz neues Passwort"}`, "Cookie", c)
	wantStatus(t, rec, http.StatusOK, "")
	if me(t, a, other) != nil || me(t, a, session) != nil {
		t.Fatal("sessions survived the password change")
	}
	if me(t, a, sessionCookie(t, rec)) == nil {
		t.Fatal("no new session after the change")
	}
}

func TestAuthedRoles(t *testing.T) {
	a, s := newTestAPI(t)
	ctx := context.Background()
	ok := handlerFunc(func(w http.ResponseWriter, r *http.Request) error {
		writeJSON(w, accountFrom(r).Email)
		return nil
	})
	h := a.authed("judge", ok)
	sessions := map[string]string{}
	for _, tc := range []struct{ email, role string }{{"judge@example.org", "judge"}, {"admin@example.org", "admin"}, {"m@example.org", "manager"}} {
		invite, _ := s.Invite(ctx, tc.email, []string{tc.role}, nil, time.Now())
		_, session, err := s.UseToken(ctx, store.TokenInvite, invite, "X", "h", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		sessions[tc.role] = session
	}
	wantStatus(t, get(t, h, "/x"), http.StatusUnauthorized, "unauthorized")
	wantStatus(t, get(t, h, "/x", "Cookie", cookie+"="+sessions["manager"]), http.StatusForbidden, "forbidden")
	wantStatus(t, get(t, h, "/x", "Cookie", cookie+"="+sessions["judge"]), http.StatusOK, "")
	wantStatus(t, get(t, h, "/x", "Cookie", cookie+"="+sessions["admin"]), http.StatusOK, "")
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "10.0.0.5:4000"
	if ip := clientIP(r); ip != "10.0.0.5" {
		t.Fatalf("clientIP = %q", ip)
	}
	r.Header.Set("X-Forwarded-For", "1.2.3.4, 198.51.100.7")
	if ip := clientIP(r); ip != "198.51.100.7" {
		t.Fatalf("clientIP = %q", ip)
	}
}
