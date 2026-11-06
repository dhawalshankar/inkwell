package auth

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"
)

func TestHashVerify(t *testing.T) {
	ctx := context.Background()
	h, err := Hash(ctx, "korrekt pferd batterie")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("hash = %q", h)
	}
	if h2, _ := Hash(ctx, "korrekt pferd batterie"); h2 == h {
		t.Fatal("two hashes of one password are equal: no salt")
	}
	for pw, want := range map[string]bool{"korrekt pferd batterie": true, "korrekt pferd batteri": false, "": false} {
		if ok, err := Verify(ctx, h, pw); err != nil || ok != want {
			t.Errorf("Verify(%q) = %v, %v", pw, ok, err)
		}
	}
	for _, bad := range []string{"", "$argon2i$v=19$m=19456,t=2,p=1$c2FsdA$a2V5", "$argon2id$v=19$m=999999999,t=2,p=1$c2FsdA$a2V5", "plain"} {
		if _, err := Verify(ctx, bad, "x"); err == nil {
			t.Errorf("Verify accepted hash %q", bad)
		}
	}
}

func TestCheckPassword(t *testing.T) {
	if CheckPassword("neun zchn") == nil || CheckPassword("zehn zeich") != nil || CheckPassword("ääääääääää") != nil {
		t.Error("length is counted wrong")
	}
	if CheckPassword(strings.Repeat("x", MaxPasswordBytes+1)) == nil {
		t.Error("overlong password accepted")
	}
}

func TestTokens(t *testing.T) {
	a, ha := NewToken()
	b, _ := NewToken()
	if a == b || len(a) != 43 || string(HashToken(a)) != string(ha) {
		t.Fatalf("tokens %q %q", a, b)
	}
}

// With every slot taken and the queue full, a check fails at once with ErrBusy.
func TestBusy(t *testing.T) {
	for range hashSlots {
		slots <- struct{}{}
	}
	defer func() {
		for range hashSlots {
			<-slots
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	waiting := make(chan error, maxQueued)
	for range maxQueued {
		go func() { waiting <- acquire(ctx) }()
	}
	for queued.Load() < maxQueued {
		runtime.Gosched()
	}
	if _, err := Verify(context.Background(), dummyHash, "x"); !errors.Is(err, ErrBusy) {
		t.Fatalf("Verify with a full queue = %v, want ErrBusy", err)
	}
	cancel()
	for range maxQueued {
		<-waiting
	}
	if queued.Load() != 0 {
		t.Fatalf("queued = %d after the waiters left", queued.Load())
	}
}
