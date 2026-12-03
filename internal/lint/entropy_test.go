package lint

import (
	"math/rand/v2"
	"strings"
	"testing"
	"time"
)

// TestSecretEntropyRates pins what the rule's comment claims: random strings
// of 32 or more characters, in the alphabets keys and passwords use, are
// secret-like at least 99% of the time. The generator is seeded, so the run
// is the same every time; at the time of writing the worst rate missed was
// under 0.5%.
func TestSecretEntropyRates(t *testing.T) {
	alphabets := map[string]string{
		"base64":       "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/",
		"base64url":    "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_",
		"alphanumeric": "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789",
		"base32":       "0123456789ABCDEFGHJKMNPQRSTVWXYZ",
		"rfc4648-32":   "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567",
		"lower+digits": "abcdefghijklmnopqrstuvwxyz0123456789",
		"upper+digits": "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789",
	}
	rng := rand.New(rand.NewPCG(1, 2))
	const n = 2000
	for name, alpha := range alphabets {
		for _, length := range []int{32, 40, 64} {
			missed := 0
			for range n {
				b := make([]byte, length)
				for i := range b {
					b[i] = alpha[rng.IntN(len(alpha))]
				}
				if !secretLike(string(b)) {
					missed++
				}
			}
			if rate := float64(missed) / n; rate > 0.01 {
				t.Errorf("%s, %d characters: missed %.1f%%", name, length, 100*rate)
			} else {
				t.Logf("%s, %d characters: missed %.2f%%", name, length, 100*rate)
			}
		}
	}
}

// TestIdentifiersNearKeywordsPass: identifiers and repository paths of 32 or
// more characters, with digits, right beside a keyword, are not secrets.
// Known limits, which the word test does not catch: identifiers made mostly
// of abbreviations (pkg/cfg/ctx/mgr/svc_v2_impl), target triples such as
// x86_64-unknown-linux-gnu with a word that ends in a digit, and two Baton
// ids joined into one run with "_".
func TestIdentifiersNearKeywordsPass(t *testing.T) {
	for _, id := range []string{
		"internal/auth/session_v2/token_store_test",
		"src/main/java/com/example/auth/TokenService2",
		"oauth2_client_credentials_grant_type_v2",
		"SessionTokenRefreshIntervalMilliseconds2",
		"session-token-refresh-interval-ms-v2-default",
		"checkout/payments/discount_code_handler_v3",
		"web/src/components/SessionTokenDialog2",
		"TestRevokeConnectionEndsSessionsAndPolls2",
		"internal/identity/session_start_test_2",
		"SESSION_TOKEN_REFRESH_INTERVAL_MS_V2",
		"HTTPServerSessionKeyRotation2Handler",
		"TestSessionTokenAddressBinding/subnet/ipv6",
		"TestEnrolmentCodeVoidAfterFiveFailures2",
		"key_rotation_2026_10_10_session_tokens_v2",
		"internal/auth/csrf_token_derivation_test2",
		"api_key_header_name_x_checkout_client_v1",
		"sessions/2026/10/10/auth-log-checkout-v2",
		"docs/phase-2/slice-1-plan/section-4/auth",
		"TestUnseenSessionEndsAfter30Minutes_sqlite",
		"useSessionTokenRefreshHook2WithRetryBackoff",
		"Authorization-Header-Forwarding-Middleware2",
		"refresh_token_rotation_grace_period_ms_300",
	} {
		if g := got("session " + id); len(g) > 0 {
			t.Errorf("%s matched %v (entropy %.2f, word share %.2f)", id, g, entropy(id), wordShare(id))
		}
	}
}

// TestLinearTime: the lint's time grows in proportion to its input, also
// when nearly every word of it matches, so a 1 MB body cannot stall a
// writer. Eight times the text must take well under 32 times as long
// (linear is 8; a quadratic step would be 64). The best of three runs is
// compared, so that a busy host does not fail it.
func TestLinearTime(t *testing.T) {
	if testing.Short() {
		t.Skip("times the lint")
	}
	units := map[string]string{
		"clean":   "Checkout flow: the discount code and gift card total is wrong; see checkout/build.log line 42. ",
		"secrets": "token aB3dE5fG7hJ9kL1mN3pQ5rS7tU9vW1xY3zQ ",
		"paths":   "/home/alice/checkout ~bob/x C:\\Users\\carol\\y /tmp/z ",
		"emails":  "dev@team-a.net https://u:p4ss@code.team-a.net/ alice@box-a:~$ [bob@box-b x]$ a@b ~ % c@d ",
		"tokens":  tokShortest + " Authorization: Bearer 9f8Zk2LmQ4xR7tW1 " + jwtSigned + " ",
	}
	best := func(body string) time.Duration {
		fields := []Field{{Name: "body", Value: body}}
		var min time.Duration
		for i := range 3 {
			start := time.Now()
			Check(fields)
			if d := time.Since(start); i == 0 || d < min {
				min = d
			}
		}
		return min
	}
	for name, unit := range units {
		small := strings.Repeat(unit, (16<<10)/len(unit))
		large := strings.Repeat(unit, (128<<10)/len(unit))
		ds, dl := best(small), best(large)
		ratio := float64(dl) / float64(max(ds, time.Microsecond))
		if ratio > 32 {
			t.Errorf("%s: 16 KB took %v, 128 KB took %v: %.0f times as long", name, ds, dl, ratio)
		} else {
			t.Logf("%s: 16 KB %v, 128 KB %v (%.1fx)", name, ds, dl, ratio)
		}
	}
}

// BenchmarkCheck lints a 16 KB entry body (C1's limit) of ordinary text with
// a few matches in it.
func BenchmarkCheck(b *testing.B) {
	line := "Checkout flow: the discount code and gift card total is wrong; see checkout/build.log line 42. "
	body := ""
	for len(body) < 16<<10 {
		body += line
	}
	body += " /home/alice/checkout/build.log alice@team-a.net token " + secretMixed
	fields := []Field{{Name: "body", Value: body}}
	b.SetBytes(int64(len(body)))
	for b.Loop() {
		Check(fields)
	}
}
