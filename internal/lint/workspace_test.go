package lint

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// withAllow returns the rules with an allow entry, as ForWorkspace reads
// one.
func withAllow(t *testing.T, r *Rules, rule, kind, pattern string) *Rules {
	t.Helper()
	re, err := CompilePattern(kind, pattern)
	if err != nil {
		t.Fatal(err)
	}
	out := *r
	out.allow = append(append([]allowEntry(nil), r.allow...), allowEntry{rule: rule, re: re})
	return &out
}

func mustRule(t *testing.T, r *Rules, id, kind, pattern string, confidential bool) *Rules {
	t.Helper()
	out, err := r.WithRule(id, kind, pattern, confidential)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func rules1(ms []Match) []string {
	var out []string
	for _, m := range ms {
		out = append(out, m.Rule)
	}
	return out
}

// TestWorkspaceRules: a workspace's literal and RE2 rules refuse text
// beside Baton's defaults, a literal whatever its case; identifiers and
// secrets are left to the defaults (D2, D3).
func TestWorkspaceRules(t *testing.T) {
	r := mustRule(t, Defaults(), "internal-host", "literal", "build-17.corp.example.org", false)
	r = mustRule(t, r, "ticket-ref", "re2", `INC-[0-9]{5}`, false)
	ms := r.Check([]Field{{Name: "body", Value: "Ran on BUILD-17.corp.example.org for INC-12345.", Class: Text}})
	if got := strings.Join(rules1(ms), ","); got != "internal-host,ticket-ref" {
		t.Fatalf("matches %v", ms)
	}
	if ms[0].Text != "BUILD-17.corp.example.org" || ms[0].Rewrite != fixOwnRule {
		t.Errorf("match %+v", ms[0])
	}
	if ms := r.Check([]Field{{Name: "idempotency_key", Value: "INC-12345", Class: Identifier}}); len(ms) != 0 {
		t.Errorf("an identifier ran the workspace's rules: %v", ms)
	}
	if ms := r.Check([]Field{{Name: "password", Value: "INC-12345", Class: Secret}}); len(ms) != 0 {
		t.Errorf("a secret ran the workspace's rules: %v", ms)
	}
	if ms := Check([]Field{{Name: "body", Value: "INC-12345", Class: Text}}); len(ms) != 0 {
		t.Errorf("the defaults ran a workspace's rule: %v", ms)
	}
}

// TestConfidentialNeverToTokens: a confidential rule's match, and any
// other match holding one, carries no text and a neutral fix, and no
// rewrite copies it back (D3); no allow entry lets a Baton token pass
// (slice 4 plan, section 4).
func TestConfidentialNeverToTokens(t *testing.T) {
	t.Run("confidential", func(t *testing.T) {
		r := mustRule(t, Defaults(), "internal-host", "literal", "corp.example.org", true)
		v := "See build-17.corp.example.org and /home/alice/corp.example.org/build.log, then /srv/corp.example.org/x."
		ms := r.Check([]Field{{Name: "body", Value: v, Class: Text}})
		if len(ms) == 0 {
			t.Fatal("no match")
		}
		for _, m := range ms {
			if strings.Contains(m.Text, "corp") || strings.Contains(m.Rewrite, "corp") {
				t.Errorf("%s's match carries the confidential text: %+v", m.Rule, m)
			}
			if m.Rule == "internal-host" && (m.Text != "" || m.Rewrite != fixConfidential) {
				t.Errorf("the confidential rule's match: %+v", m)
			}
		}
	})
	t.Run("token", func(t *testing.T) {
		r := withAllow(t, Defaults(), TokenBaton, "re2", `bt_[a-z]_[0-9A-Za-z_]+`)
		if ms := r.Check([]Field{{Name: "body", Value: "use " + tokSession, Class: Text}}); len(rules1(ms)) != 1 || ms[0].Rule != TokenBaton {
			t.Errorf("an allow entry let a Baton token pass: %v", ms)
		}
	})
}

// TestAllowEntries: an allow entry lets its pattern pass its one rule,
// literal or RE2, and no other rule: a match passes when the allowed text
// holds its start.
func TestAllowEntries(t *testing.T) {
	r := withAllow(t, Defaults(), "home-path", "literal", "/home/app/")
	v := "The container's /home/app/build.log and /home/alice/build.log"
	if got := strings.Join(rules1(r.Check([]Field{{Name: "body", Value: v, Class: Text}})), ","); got != "user-name,home-path,user-name" {
		t.Errorf("with home-path's entry alone: %s", got)
	}
	r = withAllow(t, r, "user-name", "literal", "/home/app/")
	ms := r.Check([]Field{{Name: "body", Value: v, Class: Text}})
	for _, m := range ms {
		if strings.Contains(m.Text, "/home/app") || m.Text == "app" {
			t.Errorf("the allowed path still matched: %+v", m)
		}
	}
	if len(ms) != 2 {
		t.Errorf("the other home path: %v", ms)
	}
	r = withAllow(t, Defaults(), "abs-path", "re2", `/opt/tool/[a-z]+`)
	if ms := r.Check([]Field{{Name: "body", Value: "ran /opt/tool/bin", Class: Text}}); len(ms) != 0 {
		t.Errorf("the RE2 entry did not pass its path: %v", ms)
	}
	if ms := r.Check([]Field{{Name: "body", Value: "ran /opt/other/bin", Class: Text}}); len(ms) == 0 {
		t.Error("the entry passed a path it does not match")
	}
}

// TestDefaultsVersions: known-key-prefix runs from defaults version 2 only.
func TestDefaultsVersions(t *testing.T) {
	v := "key " + keyCloudID
	if ms := (&Rules{Defaults: 1}).Check([]Field{{Name: "body", Value: v, Class: Text}}); len(ms) != 0 {
		t.Errorf("version 1 matched %v", ms)
	}
	if ms := (&Rules{Defaults: 2}).Check([]Field{{Name: "body", Value: v, Class: Text}}); len(ms) != 1 || ms[0].Rule != "known-key-prefix" {
		t.Errorf("version 2 matched %v", ms)
	}
}

// TestCompilePattern: a pattern that does not compile, or matches the
// empty text, is refused.
func TestCompilePattern(t *testing.T) {
	for _, c := range []struct{ kind, pattern string }{{"re2", "("}, {"re2", "a*"}, {"literal", ""}, {"glob", "x"}, {"re2", `(?P<x>`}} {
		if _, err := CompilePattern(c.kind, c.pattern); err == nil {
			t.Errorf("%s %q compiled", c.kind, c.pattern)
		}
	}
	re, err := CompilePattern("literal", "a.b")
	if err != nil || re.MatchString("axb") || !re.MatchString("A.B") {
		t.Errorf("a literal is matched as written, whatever its case: %v", err)
	}
	if h := PatternHash("x"); !regexp.MustCompile(`^[0-9a-f]{12}$`).MatchString(h) {
		t.Errorf("hash %q", h)
	}
}

// TestCheckTextLines: CheckText gives each match its line and its offsets
// in characters within the line, a CRLF ending included.
func TestCheckTextLines(t *testing.T) {
	text := "first line\r\nsecond: /home/alice/x.log\nthird é: /home/bob/y\n"
	ms, err := Defaults().CheckText("build.log", strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range ms {
		if m.Rule == "home-path" {
			got = append(got, fmt.Sprintf("%d:%d-%d", m.Line, m.Start, m.End))
		}
	}
	if strings.Join(got, " ") != "2:8-25 3:9-20" {
		t.Errorf("home-path matches %v (all: %+v)", got, ms)
	}
}

// TestCheckTextLongLines: a line past 64 KB is linted in windows that
// overlap by 1 KB: a match near its end, and one across a window's edge,
// are each found once, with their line and their offset in the line.
func TestCheckTextLongLines(t *testing.T) {
	pad := strings.Repeat(`{"k":"v"},`, 20_000) // 200 KB of minified JSON
	path := "/home/alice/x.log"
	edge := textWindow - 5 // the path starts 5 bytes before the first window's edge
	line := pad[:edge] + path + pad[edge:] + path
	ms, err := Defaults().CheckText("data.json", strings.NewReader("{}\n"+line+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range ms {
		if m.Rule == "home-path" {
			got = append(got, fmt.Sprintf("%d:%d", m.Line, m.Start))
		}
	}
	want := fmt.Sprintf("2:%d 2:%d", edge, len(line)-len(path))
	if strings.Join(got, " ") != want {
		t.Errorf("home-path matches %v, want %s", got, want)
	}
}
