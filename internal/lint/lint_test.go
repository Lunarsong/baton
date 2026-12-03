package lint

import (
	"fmt"
	"os/exec"
	"slices"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"
)

// got runs Check on one text field and returns each match as its rule and
// the text its offsets cover.
func got(text string) []want {
	runes := []rune(text)
	var out []want
	for _, m := range Check([]Field{{Name: "body", Value: text, Class: Text}}) {
		if m.Start < 0 || m.End > len(runes) || m.Start >= m.End {
			out = append(out, w(m.Rule, fmt.Sprintf("<bad offsets %d..%d>", m.Start, m.End)))
			continue
		}
		out = append(out, w(m.Rule, string(runes[m.Start:m.End])))
	}
	return out
}

// sortedWants orders matches by text then rule, so a fixture lists them in
// any order.
func sortedWants(ws []want) []want {
	out := slices.Clone(ws)
	sort.Slice(out, func(i, j int) bool {
		if out[i].text != out[j].text {
			return out[i].text < out[j].text
		}
		return out[i].rule < out[j].rule
	})
	return out
}

func checkFixtures(t *testing.T, fixtures []fixture) {
	t.Helper()
	for _, f := range fixtures {
		g := got(f.text)
		if !slices.Equal(sortedWants(g), sortedWants(f.want)) {
			t.Errorf("%q:\n got  %v\n want %v", f.text, g, f.want)
		}
	}
}

// TestRules runs every default rule's fixtures: each match fixture must give
// exactly its matches, and each near-miss exactly its own (usually none).
func TestRules(t *testing.T) {
	for _, r := range rules {
		fx, ok := ruleFixtures[r.id]
		if !ok {
			t.Errorf("rule %s has no fixtures", r.id)
			continue
		}
		t.Run(r.id, func(t *testing.T) {
			t.Run("match", func(t *testing.T) {
				if len(fx.match) == 0 {
					t.Fatal("no match fixtures")
				}
				checkFixtures(t, fx.match)
			})
			t.Run("pass", func(t *testing.T) {
				if len(fx.pass) == 0 {
					t.Fatal("no near-miss fixtures")
				}
				checkFixtures(t, fx.pass)
			})
		})
	}
	for id := range ruleFixtures {
		if !slices.ContainsFunc(rules, func(r *rule) bool { return r.id == id }) {
			t.Errorf("fixtures for unknown rule %s", id)
		}
	}
}

// TestD1PassesColumn checks the near-misses appendix D1 names, entry by
// entry: none of them matches any rule.
func TestD1PassesColumn(t *testing.T) {
	for _, r := range rules {
		passes, ok := d1Passes[r.id]
		if !ok && r.id != "jwt" && r.id != "known-key-prefix" { // their column says "None"
			t.Errorf("rule %s has no entry from D1's Passes column", r.id)
		}
		for _, text := range passes {
			if g := got(text); len(g) > 0 {
				t.Errorf("%s: %q matched %v", r.id, text, g)
			}
		}
	}
}

// TestRuleTable pins the rule set: D1's rules in D1's order, known-key-prefix
// from defaults version 2 (ruling 7).
func TestRuleTable(t *testing.T) {
	var ids []string
	for _, r := range rules {
		ids = append(ids, r.id)
	}
	want := []string{"home-path", "abs-path", "file-url", "user-name", "email", "url-credentials",
		"auth-header", "token-baton", "private-key", "jwt", "known-key-prefix", "secret-entropy"}
	if !slices.Equal(ids, want) {
		t.Errorf("rules %v, want %v", ids, want)
	}
	if DefaultsVersion != 2 {
		t.Errorf("DefaultsVersion %d, want 2", DefaultsVersion)
	}
	var v1 []string
	for _, r := range DefaultRules(1) {
		v1 = append(v1, r.ID)
	}
	if want1 := slices.DeleteFunc(slices.Clone(want), func(id string) bool { return id == "known-key-prefix" }); !slices.Equal(v1, want1) {
		t.Errorf("defaults version 1: %v, want %v", v1, want1)
	}
	for _, r := range rules {
		wantSecret := !slices.Contains([]string{"home-path", "abs-path", "file-url", "user-name", "email"}, r.id)
		if r.secret != wantSecret {
			t.Errorf("%s: secret %v, want %v", r.id, r.secret, wantSecret)
		}
	}
}

// TestFixturesAreSecretLike keeps the secret-entropy fixtures honest: each
// random string is secret-like on its own, so a fixture that passes does so
// because of the keyword window or the word test, not its string.
func TestFixturesAreSecretLike(t *testing.T) {
	for _, s := range []string{secretMixed, secretMixed2, secretB64, secretLower, secretUpper, secretLong} {
		if !secretLike(s) {
			t.Errorf("%s is not secret-like: entropy %.2f, word share %.2f", s, entropy(s), wordShare(s))
		}
	}
}

// TestOffsetsInCharacters: offsets count Unicode code points, not bytes.
func TestOffsetsInCharacters(t *testing.T) {
	text := "Résumé — 日本語のログ: /home/alice/checkout/build.log"
	ms := Check([]Field{{Name: "body", Value: text}})
	if len(ms) != 2 {
		t.Fatalf("got %d matches, want 2: %+v", len(ms), ms)
	}
	start := utf8.RuneCountInString(text[:strings.Index(text, "/home")])
	if m := ms[0]; m.Rule != "home-path" || m.Start != start || m.End != utf8.RuneCountInString(text) {
		t.Errorf("home-path at %d..%d, want %d..%d", m.Start, m.End, start, utf8.RuneCountInString(text))
	}
	if m := ms[1]; m.Rule != "user-name" || m.Start != start+len("/home/") || m.End != start+len("/home/alice") {
		t.Errorf("user-name at %d..%d, want %d..%d", m.Start, m.End, start+6, start+11)
	}
}

// TestTokenMatchesMasked: a token rule's match carries its first four
// characters and its length, never the secret (D4).
func TestTokenMatchesMasked(t *testing.T) {
	cases := []struct{ text, rule, match string }{
		{"export BATON_TOKEN=" + tokSession, "token-baton", fmt.Sprintf("bt_s…(%d characters)", len(tokSession))},
		{"token " + jwtSigned, "jwt", fmt.Sprintf("eyJh…(%d characters)", len(jwtSigned))},
		{"postgres://app:s3cr3t-Pa55@db.team-a.net/checkout", "url-credentials", "post…(26 characters)"},
		{"Authorization: Bearer 9f8Zk2LmQ4xR7tW1", "auth-header", "Auth…(38 characters)"},
		{"-----BEGIN PRIVATE KEY-----", "private-key", "----…(27 characters)"},
		{"api_key=" + secretMixed, "secret-entropy", "Zx8k…(32 characters)"},
	}
	for _, c := range cases {
		ms := Check([]Field{{Name: "body", Value: c.text}})
		if len(ms) != 1 || ms[0].Rule != c.rule {
			t.Errorf("%q: got %+v, want one %s match", c.text, ms, c.rule)
			continue
		}
		if ms[0].Text != c.match {
			t.Errorf("%s: match text %q, want %q", c.rule, ms[0].Text, c.match)
		}
	}
	if got := mask("bt_s_x"); got != "…(6 characters)" {
		t.Errorf("a short secret shows none of itself: got %q", got)
	}
}

// TestNoSecretEchoed: a refusal never copies a token back, also through
// another rule's match or its suggested rewrite.
func TestNoSecretEchoed(t *testing.T) {
	text := "/home/alice/" + tokShortest
	ms := Check([]Field{{Name: "body", Value: text}})
	secret := tokShortest[5:]
	t.Run("match", func(t *testing.T) {
		for _, m := range ms {
			if strings.Contains(m.Text, secret[:8]) {
				t.Errorf("%s match carries the token: %q", m.Rule, m.Text)
			}
		}
		if !slices.ContainsFunc(ms, func(m Match) bool { return m.Rule == "home-path" && strings.HasPrefix(m.Text, "/hom…(") }) {
			t.Errorf("home-path match not masked: %+v", ms)
		}
	})
	t.Run("fix", func(t *testing.T) {
		for _, m := range ms {
			if strings.Contains(m.Rewrite, secret[:8]) {
				t.Errorf("%s fix carries the token: %q", m.Rule, m.Rewrite)
			}
		}
		if !slices.ContainsFunc(ms, func(m Match) bool { return m.Rule == "home-path" && m.Rewrite == fixHome }) {
			t.Errorf("home-path fix is not the generic one: %+v", ms)
		}
	})
}

// TestSummariseCapsAt20WithCounts: a refusal lists at most 20 matches, and
// its counts per rule cover every match (D4).
func TestSummariseCapsAt20WithCounts(t *testing.T) {
	var b strings.Builder
	for i := range 25 {
		fmt.Fprintf(&b, "dev%d@team-a.net ", i)
	}
	b.WriteString("/home/alice/a /home/alice/b /home/alice/c")
	all := Check([]Field{{Name: "body", Value: b.String()}})
	if len(all) != 31 {
		t.Fatalf("Check found %d matches, want 31", len(all))
	}
	listed, counts := Summarise(all)
	if len(listed) != MaxMatches || MaxMatches != 20 {
		t.Errorf("listed %d matches, want 20", len(listed))
	}
	want := map[string]int{"email": 25, "home-path": 3, "user-name": 3}
	if fmt.Sprint(counts) != fmt.Sprint(want) {
		t.Errorf("counts %v, want %v", counts, want)
	}
	if few, counts := Summarise(all[:2]); len(few) != 2 || counts["email"] != 2 {
		t.Errorf("two matches: listed %d, counts %v", len(few), counts)
	}
}

// TestMatchOrder: field order, then start offset, then the rule table's
// order.
func TestMatchOrder(t *testing.T) {
	ms := Check([]Field{
		{Name: "title", Value: "alice@team-a.net and /home/bob"},
		{Name: "fields.notes", Value: "/tmp/x.log", Class: JSON},
	})
	var got []string
	for _, m := range ms {
		got = append(got, m.Field+":"+m.Rule)
	}
	want := []string{"title:email", "title:home-path", "title:user-name", "fields.notes:abs-path"}
	if !slices.Equal(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
}

// TestClasses: text, json and unclassified fields run every rule;
// identifiers run the token and email rules; secrets are exempt (D2).
func TestClasses(t *testing.T) {
	path := "/home/alice/checkout"
	rules := func(c Class, v string) []string {
		var out []string
		for _, m := range Check([]Field{{Name: "f", Value: v, Class: c}}) {
			out = append(out, m.Rule)
		}
		return out
	}
	t.Run("text", func(t *testing.T) {
		if got := rules(Text, path); !slices.Equal(got, []string{"home-path", "user-name"}) {
			t.Errorf("got %v", got)
		}
	})
	t.Run("json-and-unclassified", func(t *testing.T) {
		for _, c := range []Class{JSON, "", "prose"} {
			if got := rules(c, path); !slices.Equal(got, []string{"home-path", "user-name"}) {
				t.Errorf("class %q: got %v", c, got)
			}
		}
	})
	t.Run("identifier", func(t *testing.T) {
		if got := rules(Identifier, tokSession); !slices.Equal(got, []string{"token-baton"}) {
			t.Errorf("token in an identifier: got %v", got)
		}
		if got := rules(Identifier, "alice@team-a.net"); !slices.Equal(got, []string{"email"}) {
			t.Errorf("email in an identifier: got %v", got)
		}
		if got := rules(Identifier, jwtSigned); !slices.Equal(got, []string{"jwt"}) {
			t.Errorf("jwt in an identifier: got %v", got)
		}
		if got := rules(Identifier, path); len(got) != 0 {
			t.Errorf("identifiers skip the path rules: got %v", got)
		}
	})
	t.Run("secret", func(t *testing.T) {
		if got := rules(Secret, path+" "+tokSession); len(got) != 0 {
			t.Errorf("secrets are exempt: got %v", got)
		}
	})
}

// TestJSONEscapedSeparators: a path inside JSON text, its separators
// escaped, is still a path.
func TestJSONEscapedSeparators(t *testing.T) {
	cases := map[string]string{
		`{"log":"\/home\/alice\/checkout\/build.log"}`: "home-path",
		`{"log":"C:\\Users\\alice\\checkout"}`:         "home-path",
		`{"log":"\/var\/log\/checkout.log"}`:           "abs-path",
		`{"log":"D:\\work\\checkout"}`:                 "abs-path",
		`{"log":"\\\\fileserver\\share\\checkout"}`:    "abs-path",
	}
	for text, rule := range cases {
		if g := got(text); !slices.ContainsFunc(g, func(x want) bool { return x.rule == rule }) {
			t.Errorf("%s: got %v, want a %s match", text, g, rule)
		}
	}
}

// TestRewrites: each match suggests a rewrite; a home path's names the
// path from the home folder's variable (appendix F12; BAT-56).
func TestRewrites(t *testing.T) {
	ms := Check([]Field{{Name: "body", Value: "Full log at /home/alice/checkout/build.log shows the rounding step."}})
	if len(ms) == 0 || ms[0].Rewrite != "Write $HOME/checkout/build.log, from the home folder, or attach the file." {
		t.Errorf("home-path fix: %+v", ms)
	}
	ms = Check([]Field{{Name: "body", Value: `{"log":"\/home\/alice\/checkout\/build.log"}`}})
	if len(ms) == 0 || ms[0].Rewrite != "Write $HOME/checkout/build.log, from the home folder, or attach the file." {
		t.Errorf("escaped home-path fix: %+v", ms)
	}
	ms = Check([]Field{{Name: "body", Value: "cd /home/alice"}})
	if len(ms) == 0 || ms[0].Rewrite != fixHome {
		t.Errorf("home-path fix with no rest: %+v", ms)
	}
	for id, fx := range ruleFixtures {
		for _, f := range fx.match {
			for _, m := range Check([]Field{{Name: "body", Value: f.text}}) {
				if m.Rewrite == "" || len(m.Rewrite) > 100 {
					t.Errorf("%s: %s match has fix %q", id, m.Rule, m.Rewrite)
				}
			}
		}
	}
}

// TestMatchTextCut: an unmasked match's text is cut to MaxTextChars; its
// offsets still cover all of it.
func TestMatchTextCut(t *testing.T) {
	long := "/tmp/" + strings.Repeat("checkout-", 10) + "build.log"
	ms := Check([]Field{{Name: "body", Value: long}})
	if len(ms) != 1 {
		t.Fatalf("got %+v", ms)
	}
	if n := utf8.RuneCountInString(ms[0].Text); n != MaxTextChars || !strings.HasSuffix(ms[0].Text, "…") {
		t.Errorf("text %q has %d characters, want %d ending in …", ms[0].Text, n, MaxTextChars)
	}
	if ms[0].End-ms[0].Start != len(long) {
		t.Errorf("offsets %d..%d, want 0..%d", ms[0].Start, ms[0].End, len(long))
	}
}

// TestCleanText: ticket text of the kind slice 1 stores matches nothing.
func TestCleanText(t *testing.T) {
	for _, text := range []string{
		"Checkout flow: wrong total when a discount code and a gift card are combined",
		"go test ./internal/lint/... passed; see checkout/build.log line 42",
		"PA-7 moved from in-progress to in-review by impl-1 (implementer) on box-b, session s_…7K2F",
		"head_revision 3f9a2c4e8b1d7f6a5c3e9b2d4f8a1c6e7b9d3f5a, verification: rounding check passed",
		"Duplicate of PA-3; the docs at https://example.com/docs/checkout cover it.",
		"Run `baton call ticket.get key=PA-7` with your session token.",
		"Raised the session idle limit to 30 minutes; the auth tests cover it.",
		"checkout-sdk@4.2.10 fixes the rounding; upgrade with npm install checkout-sdk@latest",
		"POST /v1/tickets/PA-7/transition returned 422 required_fields_missing",
		"Ratio 3:2, about ~10% slower, ~/checkout unchanged, $HOME untouched.",
		"Note for lead: the key rotation runbook lives in docs/runbooks/key-rotation.md",
	} {
		if g := got(text); len(g) > 0 {
			t.Errorf("%q matched %v", text, g)
		}
	}
}

// TestStandardLibraryOnly: the lint is a leaf with no dependency outside the
// standard library (plan section 12).
func TestStandardLibraryOnly(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", ".").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	deps := strings.Fields(string(out))
	if len(deps) != 1 || deps[0] != "baton/internal/lint" {
		t.Errorf("non-standard dependencies: %v", deps)
	}
}

// TestRulesStandAlone: each rule decides alone, so switching one off (or, in
// slice 4, allow-listing a match for one) leaves the others as they were:
// user-name still finds the account name in a home path, and abs-path still
// leaves a home path to the home rules.
func TestRulesStandAlone(t *testing.T) {
	text := "/home/alice/checkout, /mnt/c/Users/bob/build.log and /tmp/checkout.log"
	var users, abs []string
	for _, m := range got(text) {
		switch m.rule {
		case "user-name":
			users = append(users, m.text)
		case "abs-path":
			abs = append(abs, m.text)
		}
	}
	if !slices.Equal(users, []string{"alice", "bob"}) {
		t.Errorf("user-name found %v, want alice and bob", users)
	}
	if !slices.Equal(abs, []string{"/tmp/checkout.log"}) {
		t.Errorf("abs-path found %v, want /tmp/checkout.log alone", abs)
	}
}
