// Package auth hashes passwords and makes the random tokens behind sessions and
// one-time links.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Argon2id with OWASP's first recommended setting (19 MiB, 2 passes, 1 lane).
// A hash needs its memory while it runs, so at most hashSlots run at once: with
// the 512 MB container limit, a burst of logins must queue, not allocate.
const (
	argonMemory  = 19 * 1024 // KiB
	argonTime    = 2
	argonThreads = 1
	argonKeyLen  = 32
	saltLen      = 16
	hashSlots    = 2
	// At most this many hashes wait for a slot; more get ErrBusy at once, so a
	// flood of logins fails fast instead of queueing everyone else behind it.
	maxQueued = 16
)

var (
	slots  = make(chan struct{}, hashSlots)
	queued atomic.Int32
)

// ErrBusy: too many hashes are already waiting.
var ErrBusy = errors.New("auth: too many password checks at once")

func acquire(ctx context.Context) error {
	select {
	case slots <- struct{}{}:
		return nil
	default:
	}
	if queued.Add(1) > maxQueued {
		queued.Add(-1)
		return ErrBusy
	}
	defer queued.Add(-1)
	select {
	case slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func release() { <-slots }

const (
	MinPasswordLen = 10
	// Bytes, not characters: Argon2 hashes any length, but there is no reason to
	// accept megabytes.
	MaxPasswordBytes = 256
)

var (
	ErrPasswordShort = fmt.Errorf("Das Passwort braucht mindestens %d Zeichen.", MinPasswordLen)
	ErrPasswordLong  = fmt.Errorf("Das Passwort darf höchstens %d Byte lang sein.", MaxPasswordBytes)
)

// CheckPassword is the password policy: a length range, nothing else, as NIST
// SP 800-63B recommends.
func CheckPassword(pw string) error {
	if utf8.RuneCountInString(pw) < MinPasswordLen {
		return ErrPasswordShort
	}
	if len(pw) > MaxPasswordBytes {
		return ErrPasswordLong
	}
	return nil
}

// Hash returns pw's Argon2id hash in PHC string format.
func Hash(ctx context.Context, pw string) (string, error) {
	salt := make([]byte, saltLen)
	rand.Read(salt)
	if err := acquire(ctx); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(pw), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	release()
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads,
		b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

var b64 = base64.RawStdEncoding

var errBadHash = errors.New("auth: malformed password hash")

// Verify reports whether pw matches the PHC hash, using the parameters stored in it.
func Verify(ctx context.Context, hash, pw string) (bool, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errBadHash
	}
	var version int
	var memory, passes uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errBadHash
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &passes, &threads); err != nil ||
		memory == 0 || memory > 256*1024 || passes == 0 || passes > 10 || threads == 0 {
		return false, errBadHash
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false, errBadHash
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false, errBadHash
	}
	if err := acquire(ctx); err != nil {
		return false, err
	}
	got := argon2.IDKey([]byte(pw), salt, passes, memory, threads, uint32(len(want)))
	release()
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// dummyHash is verified against when an email has no account (or no password
// yet), so a login takes as long whether or not the account exists.
var dummyHash = func() string {
	h, err := Hash(context.Background(), "inkwell-dummy-password")
	if err != nil {
		panic(err)
	}
	return h
}()

// VerifyDummy spends the time of one Verify and always fails. Its error is
// Verify's (ErrBusy, a cancelled context), so a caller answers it the same way
// as for a real account.
func VerifyDummy(ctx context.Context, pw string) error {
	_, err := Verify(ctx, dummyHash, pw)
	return err
}

// NewToken returns a random URL-safe token (256 bits) and the hash to store.
func NewToken() (token string, hash []byte) {
	b := make([]byte, 32)
	rand.Read(b)
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token)
}

// HashToken is how a session or link token is stored and looked up. Tokens are
// random, so a plain SHA-256 suffices; no salt or slow hash is needed.
func HashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}
