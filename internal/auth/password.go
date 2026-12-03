package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"baton/internal/problem"
)

// Argon2id's parameters (plan section 4): two passes over 19 MiB with one
// thread, the widely published minimum, a 16-byte salt and a 32-byte key.
// TestArgon2idParameters pins them; a stored hash names its own, so a later
// change still verifies older hashes.
const (
	ArgonTime    = 2
	ArgonMemory  = 19 * 1024 // KiB
	ArgonThreads = 1
	ArgonSaltLen = 16
	ArgonKeyLen  = 32
)

// Password lengths, in characters (plan section 4). No composition rules.
const (
	MinPassword = 12
	MaxPassword = 256
)

// HashSlots is how many argon2id computations run at once: a burst of
// sign-ins, each 15 to 50 ms of CPU and 19 MiB of memory, queues here
// instead of taking every CPU. Every password check and hash passes it.
var HashSlots = max(2, runtime.GOMAXPROCS(0)/2)

var hashSlots = make(chan struct{}, HashSlots)

// slot waits for a free hash slot, or for ctx to end.
func slot(ctx context.Context) (release func(), err error) {
	select {
	case hashSlots <- struct{}{}:
		return func() { <-hashSlots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// HashPasswordContext is HashPassword through the hash slots: it waits for
// one until ctx ends.
func HashPasswordContext(ctx context.Context, pw string) (string, error) {
	release, err := slot(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	return HashPassword(pw)
}

// VerifyPasswordContext is VerifyPassword through the hash slots: it waits
// for one until ctx ends.
func VerifyPasswordContext(ctx context.Context, encoded, pw string) (bool, error) {
	release, err := slot(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	return VerifyPassword(encoded, pw), nil
}

// HashPassword returns the argon2id hash of pw in the PHC string format:
// $argon2id$v=19$m=19456,t=2,p=1$<salt>$<key>, both in unpadded base64. The
// server's operations call HashPasswordContext, outside the write lock.
func HashPassword(pw string) (string, error) {
	salt := make([]byte, ArgonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(pw), salt, ArgonTime, ArgonMemory, ArgonThreads, ArgonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, ArgonMemory, ArgonTime, ArgonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// dummyHash is verified against when there is no account, so that a wrong
// handle costs the same time as a wrong password. It is made on first use,
// so a binary that never checks a password never pays for it.
var dummyHash = sync.OnceValue(func() string {
	h, err := HashPassword("an unused password for a missing account")
	if err != nil {
		panic(err)
	}
	return h
})

// VerifyPassword reports whether pw matches the stored hash, comparing in
// constant time. An empty or malformed hash matches nothing, after the same
// work as a real one.
func VerifyPassword(encoded, pw string) bool {
	p, err := parseHash(encoded)
	if err != nil {
		p, _ = parseHash(dummyHash())
		argon2.IDKey([]byte(pw), p.salt, p.time, p.memory, p.threads, uint32(len(p.key)))
		return false
	}
	key := argon2.IDKey([]byte(pw), p.salt, p.time, p.memory, p.threads, uint32(len(p.key)))
	return subtle.ConstantTimeCompare(key, p.key) == 1
}

type hashParams struct {
	time, memory uint32
	threads      uint8
	salt, key    []byte
}

func parseHash(encoded string) (*hashParams, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return nil, errors.New("not an argon2id hash")
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return nil, errors.New("unknown argon2 version")
	}
	p := &hashParams{}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.time, &p.threads); err != nil {
		return nil, err
	}
	if p.time == 0 || p.memory == 0 || p.threads == 0 || p.memory > 1<<21 || p.time > 64 {
		return nil, errors.New("argon2 parameters out of range")
	}
	var err error
	if p.salt, err = base64.RawStdEncoding.DecodeString(parts[4]); err != nil {
		return nil, err
	}
	if p.key, err = base64.RawStdEncoding.DecodeString(parts[5]); err != nil || len(p.key) < 16 {
		return nil, errors.New("bad key")
	}
	return p, nil
}

// HashParams reports the argon2id parameters a stored hash was made with:
// memory in KiB, passes, threads, salt and key lengths in bytes.
func HashParams(encoded string) (memory, passes uint32, threads uint8, saltLen, keyLen int, err error) {
	p, err := parseHash(encoded)
	if err != nil {
		return 0, 0, 0, 0, 0, err
	}
	return p.memory, p.time, p.threads, len(p.salt), len(p.key), nil
}

// CheckPassword refuses a new password that is too short or too long, or
// equal to the handle, with 400 validation_failed on field.
func CheckPassword(field, handle, pw string) error {
	n := utf8.RuneCountInString(pw)
	switch {
	case n < MinPassword:
		return problem.Validation(field, fmt.Sprintf("A password has at least %d characters; this one has %d.", MinPassword, n))
	case n > MaxPassword:
		return problem.Validation(field, fmt.Sprintf("A password has at most %d characters.", MaxPassword))
	case strings.EqualFold(pw, handle):
		return problem.Validation(field, "A password must not be the handle.")
	}
	return nil
}
