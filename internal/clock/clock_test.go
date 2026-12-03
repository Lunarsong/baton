package clock

import (
	"strings"
	"testing"
	"time"
)

// Ids are a prefix, "_" and 26 characters of Crockford base32 (48 bits of
// milliseconds and 80 random bits): 28 bytes with a one-letter prefix, as
// appendix C1 measured. Later ids sort after earlier ones, also within one
// millisecond.
func TestIDFormatAndOrder(t *testing.T) {
	prev := ""
	for i := 0; i < 2000; i++ {
		id := NewID(TicketPrefix)
		if len(id) != 28 || !ValidID(TicketPrefix, id) {
			t.Fatalf("id %q: length %d, valid %v", id, len(id), ValidID(TicketPrefix, id))
		}
		if id <= prev {
			t.Fatalf("id %q does not sort after %q", id, prev)
		}
		prev = id
	}
	for _, bad := range []string{"t_", "x_" + strings.Repeat("0", 26), "t_" + strings.Repeat("0", 25), "t_" + strings.Repeat("U", 26), "t_8" + strings.Repeat("0", 25)} {
		if ValidID(TicketPrefix, bad) {
			t.Errorf("%q passes ValidID", bad)
		}
	}
	if got := ShortID("s_01JB8Z3M7K2F00000000007K2F"); got != "s_…7K2F" {
		t.Errorf("ShortID = %q", got)
	}
	ms := time.Now().UnixMilli()
	id := NewID(SessionPrefix)
	var decoded int64
	for _, c := range id[2:12] { // the first 10 characters hold the 48-bit time, after 2 pad bits
		decoded = decoded<<5 | int64(strings.IndexRune(alphabet, c))
	}
	if d := decoded - ms; d < 0 || d > 1000 {
		t.Errorf("the id's time is %d, the clock's %d", decoded, ms)
	}
}

// Crockford base32, most significant bits first, with zero bits in front so
// the input fits; never "_", never I, L, O or U.
func TestBase32(t *testing.T) {
	for _, c := range []struct {
		in   []byte
		want string
	}{
		{[]byte{0xff}, "7Z"},
		{make([]byte, 16), strings.Repeat("0", 26)},
		{[]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, "7" + strings.Repeat("Z", 25)},
		{[]byte{0x01, 0x23, 0x45, 0x67, 0x89}, "04HMASW9"},
	} {
		if got := Base32(c.in); got != c.want {
			t.Errorf("Base32(%x) = %s, want %s", c.in, got, c.want)
		}
	}
	if strings.ContainsAny(alphabet, "_ILOU") || len(alphabet) != 32 {
		t.Fatalf("alphabet %q", alphabet)
	}
}

// A secret shown once is "bt_", a kind, "_" and 256 random bits in base32
// (E5), so the lint's token-baton rule catches a pasted copy; it is stored
// only as its hex SHA-256.
func TestTokenFormat(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		tok := NewToken("s")
		rest, ok := strings.CutPrefix(tok, "bt_s_")
		if !ok || len(rest) != 52 || strings.Trim(rest, alphabet) != "" {
			t.Fatalf("token %q", tok)
		}
		if seen[tok] {
			t.Fatalf("token %q issued twice", tok)
		}
		seen[tok] = true
	}
	if got := TokenHash("bt_s_TEST"); got != "aafd2ca06ad4cb3cba6b9526791f3d96d3de473d89791436edb103266d12294b" {
		t.Fatalf("TokenHash = %s", got)
	}
}

// The fake clock moves only when told to, forwards or backwards.
func TestFakeClock(t *testing.T) {
	c := NewFake(TestEpoch)
	c.Advance(time.Minute)
	if c.NowMs() != TestEpoch+60000 {
		t.Fatalf("NowMs = %d", c.NowMs())
	}
	c.Advance(-2 * time.Minute)
	c.Set(TestEpoch)
	if c.NowMs() != TestEpoch {
		t.Fatalf("NowMs = %d", c.NowMs())
	}
}
