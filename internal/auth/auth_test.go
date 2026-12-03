package auth

import (
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"baton/internal/clock"
	"baton/internal/problem"
)

// TestSameAddress pins the address bindings (plan section 4): subnet is the
// same /24 for IPv4 or /64 for IPv6, exact the whole address, off anything;
// an IPv4-mapped IPv6 address compares as IPv4.
func TestSameAddress(t *testing.T) {
	for _, c := range []struct {
		binding, bound, addr string
		want                 bool
	}{
		{BindSubnet, "192.0.2.10", "192.0.2.10", true},
		{BindSubnet, "192.0.2.10", "192.0.2.250", true},
		{BindSubnet, "192.0.2.10", "192.0.3.10", false},
		{BindSubnet, "192.0.2.10", "::ffff:192.0.2.99", true},
		{BindSubnet, "2001:db8:1:2::1", "2001:db8:1:2:ffff::9", true},
		{BindSubnet, "2001:db8:1:2::1", "2001:db8:1:3::1", false},
		{BindSubnet, "192.0.2.10", "2001:db8::1", false},
		{BindExact, "192.0.2.10", "192.0.2.10", true},
		{BindExact, "192.0.2.10", "192.0.2.11", false},
		{BindExact, "2001:db8::1", "2001:db8::1", true},
		{BindOff, "192.0.2.10", "198.51.100.7", true},
		{BindOff, "", "198.51.100.7", true},
		{BindSubnet, "", "192.0.2.10", false},
		{BindExact, "not an address", "192.0.2.10", false},
	} {
		addr := netip.MustParseAddr(c.addr)
		if got := SameAddress(c.binding, c.bound, addr); got != c.want {
			t.Errorf("SameAddress(%s, %q, %s) = %v, want %v", c.binding, c.bound, c.addr, got, c.want)
		}
	}
	if SameAddress(BindSubnet, "192.0.2.10", netip.Addr{}) {
		t.Error("an unknown client address matched under subnet")
	}
	if got := AddrString(netip.MustParseAddr("::ffff:192.0.2.1")); got != "192.0.2.1" {
		t.Errorf("AddrString of a mapped address = %q", got)
	}
	if AddrString(netip.Addr{}) != "" {
		t.Error("AddrString of no address is not empty")
	}
}

// TestArgon2idParameters pins the password hash (plan section 4): argon2id,
// two passes over 19 MiB with one thread, a 16-byte salt and a 32-byte key,
// in the PHC string format; each hash has its own salt; the right password
// verifies and a wrong or empty one does not; and a malformed hash matches
// nothing.
func TestArgon2idParameters(t *testing.T) {
	if ArgonTime != 2 || ArgonMemory != 19456 || ArgonThreads != 1 || ArgonSaltLen != 16 || ArgonKeyLen != 32 {
		t.Fatalf("argon2id parameters t=%d m=%d p=%d salt=%d key=%d; want t=2 m=19456 p=1 salt=16 key=32",
			ArgonTime, ArgonMemory, ArgonThreads, ArgonSaltLen, ArgonKeyLen)
	}
	h, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("hash %q does not name argon2id v=19 m=19456,t=2,p=1", h)
	}
	m, passes, threads, salt, key, err := HashParams(h)
	if err != nil || m != 19456 || passes != 2 || threads != 1 || salt != 16 || key != 32 {
		t.Errorf("HashParams = %d %d %d %d %d %v", m, passes, threads, salt, key, err)
	}
	h2, _ := HashPassword("correct horse battery")
	if h == h2 {
		t.Error("two hashes of one password are equal: no salt")
	}
	if !VerifyPassword(h, "correct horse battery") || !VerifyPassword(h2, "correct horse battery") {
		t.Error("the right password does not verify")
	}
	for _, wrong := range []string{"", "correct horse batterY", "correct horse battery "} {
		if VerifyPassword(h, wrong) {
			t.Errorf("%q verifies", wrong)
		}
	}
	for _, bad := range []string{"", "plain", "$argon2i$v=19$m=19456,t=2,p=1$c2FsdA$a2V5", "$argon2id$v=19$m=0,t=2,p=1$c2FsdA$a2V5a2V5a2V5a2V5a2V5"} {
		if VerifyPassword(bad, "anything at all") {
			t.Errorf("malformed hash %q matched", bad)
		}
	}
}

// TestCheckPassword pins the password rules: 12 to 256 characters, counted
// as characters, with no composition rules, never the handle.
func TestCheckPassword(t *testing.T) {
	for _, c := range []struct {
		pw string
		ok bool
	}{
		{strings.Repeat("a", 11), false},
		{strings.Repeat("a", 12), true},
		{strings.Repeat("é", 12), true},
		{strings.Repeat("é", 11), false},
		{strings.Repeat("a", 256), true},
		{strings.Repeat("a", 257), false},
		{"lead-the-way", false}, // the handle
		{"LEAD-THE-WAY", false},
	} {
		err := CheckPassword("password", "lead-the-way", c.pw)
		if (err == nil) != c.ok {
			t.Errorf("CheckPassword(%d characters %q…) = %v, want ok %v", len([]rune(c.pw)), c.pw[:4], err, c.ok)
		}
		if err != nil {
			if p := problem.As(err); p == nil || p.Code != problem.CodeValidationFailed || p.Field != "password" {
				t.Errorf("refusal %v is not validation_failed on password", err)
			}
		}
	}
}

// TestCSRFTokenDerivation pins the CSRF token (plan section 4, decision
// 14): HMAC-SHA256 of "baton-csrf-v1" keyed by the session's cookie value,
// in base64url without padding; the same cookie always gives the same
// token, another cookie another; the check compares the whole token and
// refuses an empty one.
func TestCSRFTokenDerivation(t *testing.T) {
	// A fixed vector, computed independently: printf baton-csrf-v1 |
	// openssl dgst -sha256 -hmac bt_w_TESTCOOKIE -binary | base64url.
	if got, want := CSRFToken("bt_w_TESTCOOKIE"), "WjIOJ-ByN4iWjwj-TrYaaZqssUxiv3_crU7ztOLL9tA"; got != want {
		t.Errorf("CSRFToken = %q, want %q", got, want)
	}
	a, b := clock.NewToken(KindWeb), clock.NewToken(KindWeb)
	ta := CSRFToken(a)
	if ta != CSRFToken(a) {
		t.Error("the same cookie gives two tokens")
	}
	if ta == CSRFToken(b) {
		t.Error("two cookies give one token")
	}
	if len(ta) != 43 || strings.ContainsAny(ta, "+/=") {
		t.Errorf("token %q is not 32 bytes of base64url without padding", ta)
	}
	if !CSRFValid(a, ta) {
		t.Error("the session's own token is refused")
	}
	for _, bad := range []string{"", CSRFToken(b), ta[:42], ta + "A", strings.ToUpper(ta)} {
		if bad != ta && CSRFValid(a, bad) {
			t.Errorf("token %q is accepted for another session", bad)
		}
	}
	if CSRFValid("", CSRFToken("")) {
		t.Error("an empty cookie validates")
	}
}

// TestSessionCookie pins the cookie (plan section 4): __Host-baton_session,
// HttpOnly, Secure, SameSite=Lax, Path=/, for 30 days; on a plain-HTTP
// loopback origin it is baton_session without Secure; clearing it expires
// it under the same name.
func TestSessionCookie(t *testing.T) {
	parse := func(v string) *http.Cookie {
		t.Helper()
		c, err := http.ParseSetCookie(v)
		if err != nil {
			t.Fatalf("Set-Cookie %q: %v", v, err)
		}
		return c
	}
	for _, c := range []struct {
		url, name string
		secure    bool
	}{
		{"https://baton.example", CookieName, true},
		{"http://localhost:8080", CookieNameLoopback, false},
		{"http://127.0.0.1:9", CookieNameLoopback, false},
		{"http://[::1]:9", CookieNameLoopback, false},
		{"https://localhost:8443", CookieName, true},
		{"http://baton.example", CookieName, true},
	} {
		ck := parse(SessionCookie(c.url, "bt_w_X"))
		if ck.Name != c.name || ck.Secure != c.secure || !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode || ck.Path != "/" ||
			ck.Value != "bt_w_X" || ck.MaxAge != int(WebAbsolute/time.Second) {
			t.Errorf("%s: cookie %+v", c.url, ck)
		}
		cl := parse(ClearCookie(c.url))
		if cl.Name != c.name || cl.MaxAge >= 0 || cl.Value != "" {
			t.Errorf("%s: clearing cookie %+v", c.url, cl)
		}
	}
	if maxAgeSeconds() != "2592000" {
		t.Errorf("Max-Age %s, want 30 days", maxAgeSeconds())
	}
}

// TestTokenFormats pins the secrets Baton issues (appendix E5, plan section
// 4): bt_<kind>_ and 52 characters of Crockford's base32 (256 bits); an
// enrolment code bt_e_<credential id>_<26 characters> (128 bits) that
// splits at its last "_"; and the kind read back from each.
func TestTokenFormats(t *testing.T) {
	for _, kind := range []string{KindSession, KindConnection, KindPersonal, KindWeb, KindSetup, KindInvitation, KindReset} {
		tok, hash := NewToken(kind)
		if !strings.HasPrefix(tok, "bt_"+kind+"_") || len(tok) != len("bt_"+kind+"_")+52 {
			t.Errorf("%s token %q", kind, tok)
		}
		if hash != clock.TokenHash(tok) || len(hash) != 64 {
			t.Errorf("%s token hash %q", kind, hash)
		}
		if TokenKind(tok) != kind {
			t.Errorf("TokenKind(%q) = %q", tok, TokenKind(tok))
		}
	}
	id := clock.NewID(clock.CredentialPrefix)
	code, hash := NewCode(id)
	if !strings.HasPrefix(code, "bt_e_"+id+"_") || len(code) != len("bt_e_"+id+"_")+26 || hash != clock.TokenHash(code) {
		t.Errorf("code %q", code)
	}
	if got, ok := CodeCredentialID(code); !ok || got != id {
		t.Errorf("CodeCredentialID(%q) = %q %v", code, got, ok)
	}
	if TokenKind(code) != KindCode {
		t.Errorf("TokenKind of a code = %q", TokenKind(code))
	}
	for _, bad := range []string{"", "bt_e_", "bt_e_cr_X_SECRET", "bt_e_" + id, "bt_m_" + id + "_SECRET", "xx_e_" + id + "_SECRET"} {
		if _, ok := CodeCredentialID(bad); ok {
			t.Errorf("CodeCredentialID(%q) accepted", bad)
		}
	}
	for _, bad := range []string{"", "bt_", "bt_zz_ABC", "token", "Bearer bt_s_X"} {
		if TokenKind(bad) != "" {
			t.Errorf("TokenKind(%q) = %q", bad, TokenKind(bad))
		}
	}
	if got := Link("http://127.0.0.1:9/", SetupPath, "bt_su_X"); got != "http://127.0.0.1:9/setup#bt_su_X" {
		t.Errorf("Link = %q", got)
	}
}

// TestThrottleBackOff pins the back-off (plan section 4): 5 free failures,
// then 1 s doubling to 15 minutes; keys are independent; a reset forgets;
// a key starts afresh an hour after its last failure.
func TestThrottleBackOff(t *testing.T) {
	th := NewThrottle()
	now := int64(1_000_000)
	for i := 0; i < 5; i++ {
		if w := th.Wait("k", now); w != 0 {
			t.Fatalf("failure %d: wait %d before the sixth", i, w)
		}
		th.Fail("k", now)
	}
	if w := th.Wait("k", now); w != 0 {
		t.Fatalf("after 5 failures: wait %d, want 0 (5 are free)", w)
	}
	want := []int64{1000, 2000, 4000, 8000, 16000, 32000, 64000, 128000, 256000, 512000, 900000, 900000}
	for i, ms := range want {
		th.Fail("k", now)
		if w := th.Wait("k", now); w != ms {
			t.Fatalf("failure %d: wait %d ms, want %d", 6+i, w, ms)
		}
	}
	if w := th.Wait("other", now); w != 0 {
		t.Errorf("another key waits %d", w)
	}
	if w := th.Wait("k", now+900000); w != 0 {
		t.Errorf("after the wait: %d", w)
	}
	th.Reset("k")
	if w := th.Wait("k", now); w != 0 {
		t.Errorf("after a reset: %d", w)
	}
	for i := 0; i < 6; i++ {
		th.Fail("j", now)
	}
	later := now + time.Hour.Milliseconds() + 1
	th.Fail("j", later)
	if w := th.Wait("j", later); w != 0 {
		t.Errorf("an hour after the last failure, one more failure waits %d", w)
	}
}

// TestWindowGivesOneBack (BAT-14): Give drops the one place taken nearest
// its time, so a full window admits one more, then waits on its oldest.
func TestWindowGivesOneBack(t *testing.T) {
	w, span := NewRequestWindow(), RequestWindow.Milliseconds()
	for at := int64(1); at <= 5; at++ {
		w.Take("k", at)
	}
	w.Give("k", 5)
	if a, b := w.Take("k", 6), w.Take("k", 7); a != 0 || b != 1+span-7 {
		t.Errorf("after one place given back: waits %d then %d, want 0 then %d", a, b, 1+span-7)
	}
}
