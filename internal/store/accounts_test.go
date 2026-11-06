package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

var t0 = time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC)

// signUp invites email and uses the link, returning the account and its session.
func signUp(t *testing.T, s *Store, email string, roles ...string) (*Account, string) {
	t.Helper()
	ctx := context.Background()
	invite, err := s.Invite(ctx, email, roles, nil, t0)
	if err != nil {
		t.Fatal(err)
	}
	acc, session, err := s.UseToken(ctx, TokenInvite, invite, "Kim", "$argon2id$fake", t0)
	if err != nil {
		t.Fatal(err)
	}
	return acc, session
}

func TestInviteAndSignup(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	before, _ := s.DataVersion(ctx)

	invite, err := s.Invite(ctx, "  Kim@Example.org ", []string{"admin", "judge"}, nil, t0)
	if err != nil {
		t.Fatal(err)
	}
	acc, err := s.TokenAccount(ctx, TokenInvite, invite, t0)
	if err != nil || acc.Email != "kim@example.org" || acc.PasswordHash != "" || len(acc.Roles) != 2 {
		t.Fatalf("TokenAccount = %+v, %v", acc, err)
	}
	if _, err := s.TokenAccount(ctx, TokenReset, invite, t0); !errors.Is(err, ErrBadToken) {
		t.Fatalf("invite used as reset link: %v", err)
	}

	acc, session, err := s.UseToken(ctx, TokenInvite, invite, "Kim", "$argon2id$fake", t0.Add(time.Hour))
	if err != nil || acc.Name != "Kim" || session == "" {
		t.Fatalf("UseToken = %+v, %q, %v", acc, session, err)
	}
	if got, err := s.Session(ctx, session, t0.Add(time.Hour)); err != nil || got.ID != acc.ID || !got.HasRole("judge") {
		t.Fatalf("Session = %+v, %v", got, err)
	}
	if _, _, err := s.UseToken(ctx, TokenInvite, invite, "Kim", "x", t0.Add(time.Hour)); !errors.Is(err, ErrBadToken) {
		t.Fatalf("second use: %v", err)
	}
	// An active account gets a reset link, not a new invite that could replace its password.
	if _, err := s.Invite(ctx, "kim@example.org", nil, nil, t0); !errors.Is(err, ErrAccountActive) {
		t.Fatalf("invite of an active account: %v", err)
	}
	if after, _ := s.DataVersion(ctx); after != before {
		t.Fatalf("auth writes bumped data_version %d → %d", before, after)
	}

	var actions []string
	log, err := s.AuditLog(ctx, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range log {
		actions = append(actions, e.Action)
	}
	if len(actions) != 2 || actions[0] != "account.signup" || actions[1] != "account.invite" {
		t.Fatalf("audit log = %v", actions)
	}
}

func TestInviteExpiresAndIsReplaced(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	first, _ := s.Invite(ctx, "kim@example.org", nil, nil, t0)
	second, _ := s.Invite(ctx, "kim@example.org", nil, nil, t0)
	if _, err := s.TokenAccount(ctx, TokenInvite, first, t0); !errors.Is(err, ErrBadToken) {
		t.Fatalf("replaced invite still valid: %v", err)
	}
	if _, err := s.TokenAccount(ctx, TokenInvite, second, t0.Add(InviteTTL-time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TokenAccount(ctx, TokenInvite, second, t0.Add(InviteTTL)); !errors.Is(err, ErrBadToken) {
		t.Fatalf("expired invite: %v", err)
	}
	if _, err := s.Invite(ctx, "kim@example.org", []string{"owner"}, nil, t0); !errors.Is(err, ErrUnknownRole) {
		t.Fatalf("unknown role: %v", err)
	}
}

func TestResetEndsSessions(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	if _, err := s.Invite(ctx, "new@example.org", nil, nil, t0); err != nil {
		t.Fatal(err)
	}
	newAcc, _ := s.AccountByEmail(ctx, "new@example.org")
	if _, err := s.ResetLink(ctx, newAcc.ID, nil, t0); !errors.Is(err, ErrAccountPending) {
		t.Fatalf("reset link for an invited account: %v", err)
	}

	acc, old := signUp(t, s, "kim@example.org")
	reset, err := s.ResetLink(ctx, acc.ID, &acc.ID, t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.UseToken(ctx, TokenInvite, reset, "", "h", t0); !errors.Is(err, ErrBadToken) {
		t.Fatalf("reset link used as invite: %v", err)
	}
	if _, _, err := s.UseToken(ctx, TokenReset, reset, "", "h2", t0.Add(ResetTTL)); !errors.Is(err, ErrBadToken) {
		t.Fatalf("expired reset link: %v", err)
	}
	got, fresh, err := s.UseToken(ctx, TokenReset, reset, "", "h2", t0.Add(time.Minute))
	if err != nil || got.PasswordHash != "h2" || got.Name != "Kim" {
		t.Fatalf("UseToken = %+v, %v", got, err)
	}
	if _, err := s.Session(ctx, old, t0.Add(time.Minute)); !errors.Is(err, ErrNoAccount) {
		t.Fatalf("old session survived the reset: %v", err)
	}
	if _, err := s.Session(ctx, fresh, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}

	// Changing the password ends the other sessions too and returns a new one.
	other, _ := s.Login(ctx, acc.ID, t0)
	mine, err := s.ChangePassword(ctx, acc.ID, "h3", t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, other, t0); !errors.Is(err, ErrNoAccount) {
		t.Fatalf("other session survived the change: %v", err)
	}
	if _, err := s.Session(ctx, mine, t0); err != nil {
		t.Fatal(err)
	}
}

func TestSessionExpiry(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	acc, session := signUp(t, s, "kim@example.org")

	if _, err := s.Session(ctx, session, t0.Add(SessionIdle)); !errors.Is(err, ErrNoAccount) {
		t.Fatalf("idle session still valid: %v", err)
	}

	// Used every week, a session lasts until SessionMax.
	session, _ = s.Login(ctx, acc.ID, t0)
	at := t0
	for at.Add(7 * 24 * time.Hour).Before(t0.Add(SessionMax)) {
		at = at.Add(7 * 24 * time.Hour)
		if _, err := s.Session(ctx, session, at); err != nil {
			t.Fatalf("session used on %v: %v", at, err)
		}
	}
	if _, err := s.Session(ctx, session, t0.Add(SessionMax)); !errors.Is(err, ErrNoAccount) {
		t.Fatalf("session past SessionMax: %v", err)
	}
}

func TestDisable(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	acc, session := signUp(t, s, "kim@example.org", "admin")
	reset, _ := s.ResetLink(ctx, acc.ID, nil, t0)
	if err := s.SetDisabled(ctx, acc.ID, true, nil, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, session, t0); !errors.Is(err, ErrNoAccount) {
		t.Fatalf("disabled account's session: %v", err)
	}
	if _, err := s.TokenAccount(ctx, TokenReset, reset, t0); !errors.Is(err, ErrBadToken) {
		t.Fatalf("disabled account's reset link: %v", err)
	}
	if err := s.SetDisabled(ctx, acc.ID, false, nil, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRoles(ctx, acc.ID, []string{"judge"}, nil); err != nil {
		t.Fatal(err)
	}
	got, _ := s.AccountByID(ctx, acc.ID)
	if got.Disabled || len(got.Roles) != 1 || got.Roles[0] != "judge" {
		t.Fatalf("account = %+v", got)
	}
}
