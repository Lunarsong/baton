package clock

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"time"
)

// The id and token alphabet: Crockford's base32, digits and capital letters
// without I, L, O and U. It never contains "_", so a prefixed value splits at
// its last "_".
const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// IDLen is the length of an id after its prefix and "_": 48 bits of
// milliseconds and 80 random bits in base32.
const IDLen = 26

// Id prefixes (appendix E, plan section 3). Workspace ids are integers.
// A connection id starts c_ or m_, and a person's or an agent's a_ or p_;
// ids are opaque, and nothing reads their letter but a connection id's
// pattern, which takes c and m (R115a, ruling 21). New ids take these prefixes.
const (
	ActorPrefix         = "a"
	ConnectionPrefix    = "c"
	CredentialPrefix    = "cr"
	SessionPrefix       = "s"
	TicketPrefix        = "t"
	SecurityEventPrefix = "se"
)

var idState struct {
	sync.Mutex
	ms   int64
	rand [10]byte
}

// NewID returns prefix, "_" and a 26-character sortable id: ids made later
// sort after earlier ones, also within one millisecond, where the random part
// counts up. With the two-character prefixes the result is 28 or 29 bytes,
// as appendix C1 measured.
func NewID(prefix string) string {
	var b [16]byte
	idState.Lock()
	ms := time.Now().UnixMilli()
	if ms <= idState.ms {
		ms = idState.ms
		increment(&idState.rand)
	} else {
		idState.ms = ms
		if _, err := rand.Read(idState.rand[:]); err != nil {
			idState.Unlock()
			panic(err)
		}
	}
	b[0], b[1], b[2], b[3], b[4], b[5] = byte(ms>>40), byte(ms>>32), byte(ms>>24), byte(ms>>16), byte(ms>>8), byte(ms)
	copy(b[6:], idState.rand[:])
	idState.Unlock()
	return prefix + "_" + Base32(b[:])
}

func increment(r *[10]byte) {
	for i := len(r) - 1; i >= 0; i-- {
		r[i]++
		if r[i] != 0 {
			return
		}
	}
}

// ValidID reports whether s is prefix, "_" and a well-formed id.
func ValidID(prefix, s string) bool {
	rest, ok := strings.CutPrefix(s, prefix+"_")
	if !ok || len(rest) != IDLen {
		return false
	}
	for i := 0; i < len(rest); i++ {
		if strings.IndexByte(alphabet, rest[i]) < 0 {
			return false
		}
	}
	return rest[0] <= '7' // 130 bits encode 128: the first character holds 3
}

// ShortID is how the UI shows an id: its prefix and its last four characters
// ("s_…7K2F").
func ShortID(id string) string {
	i := strings.LastIndexByte(id, '_')
	if i < 0 || len(id)-i-1 < 4 {
		return id
	}
	return id[:i+1] + "…" + id[len(id)-4:]
}

// Base32 encodes b in Crockford's base32, most significant bits first, with
// zero bits in front so the whole input fits: 16 bytes give 26 characters and
// 32 bytes give 52.
func Base32(b []byte) string {
	n := (len(b)*8 + 4) / 5
	out := make([]byte, n)
	pad := n*5 - len(b)*8
	var acc uint64
	bits := pad // the leading zero bits count as already read
	j := 0
	for _, c := range b {
		acc = acc<<8 | uint64(c)
		bits += 8
		for bits >= 5 {
			bits -= 5
			out[j] = alphabet[(acc>>uint(bits))&31]
			j++
		}
	}
	return string(out)
}

// Secret returns n random bytes in base32.
func Secret(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return Base32(b)
}

// NewToken returns a secret shown once: "bt_", a kind ("m" connection, "s"
// session, "p" personal, and so on), "_" and 256 random bits in base32. The
// "bt_" prefix lets the lint's token-baton rule catch a pasted copy (E5).
func NewToken(kind string) string { return "bt_" + kind + "_" + Secret(32) }

// TokenHash is how a secret is stored: the hex SHA-256 of the whole token.
func TokenHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}
