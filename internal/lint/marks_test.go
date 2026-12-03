package lint

import (
	"reflect"
	"strings"
	"testing"
)

// body is an entry's body, which takes host marks.
func body(v string) []Field { return []Field{{Name: "body", Value: v, Class: Text, Marks: true}} }

func rulesOf(ms []Match) []string {
	out := []string{}
	for _, m := range ms {
		out = append(out, m.Rule)
	}
	return out
}

// TestHostMarks: inside a mark whose host is the workspace's, only the
// path rules stop checking (R209, BAT-29).
func TestHostMarks(t *testing.T) {
	ws := Defaults().WithHosts([]string{"win-1", "box-b"}, "")
	t.Run("a marked path passes", func(t *testing.T) {
		for _, v := range []string{
			`Please run [C:\Dev\tools\clean-captures.ps1](host:win-1) as an administrator.`,
			`Run [C:\Users\sam\Dev\tools\clean-captures.ps1](host:win-1); it empties [D:\captures\run-3](host:win-1).`,
			`Logs are in [/home/sam/proj/logs](host:box-b) and [/srv/app/logs](host:box-b).`,
			`See [\\nas-1\share\captures](host:win-1).`,
		} {
			if ms := ws.Check(body(v)); len(ms) != 0 {
				t.Errorf("%s: %v, want it to pass", v, rulesOf(ms))
			}
		}
	})
	t.Run("a mark holds one path alone", func(t *testing.T) {
		for _, v := range []string{
			`Run ["C:\Users\sam\Dev\x.ps1"](host:win-1) and ['D:\captures\run-3'](host:win-1).`,
			`See [~sam/x](host:box-b), ["/home/sam/a.log"](host:box-b) and [c:/Users/sam/x](host:win-1).`,
			// A path with spaces is one path: the mark starts with it and
			// holds no second path start.
			`Run [C:\Program Files\tool\run.exe](host:win-1) and ["C:\Program Files (x86)\tool\run.exe"](host:win-1).`,
			`Open [C:\Users\sam\My Documents\x.txt](host:win-1) or [/Users/sam/My Files/a b.log](host:box-b).`,
			// Nothing tells " now" from " Files": the mark starts with a path.
			`[D:\captures\run-3 now](host:win-1)`,
			`[C:\` + strings.Repeat("a", 397) + `](host:win-1)`,
		} {
			if ms := ws.Check(body(v)); len(ms) != 0 {
				t.Errorf("%s: %v, want it to pass", v, rulesOf(ms))
			}
		}
		// A mark of more than 400 characters, or across a line, holds more
		// than one path.
		for _, v := range []string{`[C:\` + strings.Repeat("a", 398) + `](host:win-1)`, "[C:\\x\nD:\\y](host:win-1)"} {
			if got := rulesOf(ws.Check(body(v))); len(got) == 0 {
				t.Errorf("%.20s…: passes, want it refused", v)
			}
		}
		for _, c := range []struct {
			v     string
			rules []string
			fixes []string
		}{
			{`[see C:\Users\sam\x and D:\y](host:win-1)`, []string{"home-path", "abs-path"},
				[]string{`Mark the path alone: [C:\Users\sam\x](host:win-1).`, `Mark the path alone: [D:\y](host:win-1).`}},
			{`[C:\x then run D:\y](host:win-1)`, []string{"abs-path", "abs-path"},
				[]string{`Mark the path alone: [C:\x](host:win-1).`, `Mark the path alone: [D:\y](host:win-1).`}},
			{`[C:\Program Files\x ~sam/y](host:win-1)`, []string{"abs-path", "home-path"},
				[]string{`Mark the path alone: [C:\Program](host:win-1).`, `Mark the path alone: [~sam/y](host:win-1).`}},
			{`["D:\captures\run-3](host:win-1)`, []string{"abs-path"}, []string{`Mark the path alone: [D:\captures\run-3](host:win-1).`}},
			// A file URL's match reads past "](host:", so it is not the mark's path.
			{`[file://C:/Users/sam/x](host:win-1)`, []string{"file-url", "home-path"},
				[]string{fixFileURL, `Mark the path alone: [C:/Users/sam/x](host:win-1).`}},
			{`[/srv/a /srv/b](host:box-b)`, []string{"abs-path", "abs-path"},
				[]string{`Mark the path alone: [/srv/a](host:box-b).`, `Mark the path alone: [/srv/b](host:box-b).`}},
		} {
			ms := ws.Check(body(c.v))
			if got := rulesOf(ms); !reflect.DeepEqual(got, c.rules) {
				t.Errorf("%s meets %v, want %v", c.v, got, c.rules)
				continue
			}
			for i, m := range ms {
				if m.Rewrite != c.fixes[i] {
					t.Errorf("%s: %s's fix %q, want %q", c.v, m.Rule, m.Rewrite, c.fixes[i])
				}
			}
		}
	})
	t.Run("a secret inside a mark is refused", func(t *testing.T) {
		v := `Run [C:\Dev\` + jwtSigned + `](host:win-1)`
		ms := ws.Check(body(v))
		if got := rulesOf(ms); !reflect.DeepEqual(got, []string{"jwt"}) {
			t.Errorf("a token in a mark meets %v, want jwt alone", got)
		}
		for _, m := range ms {
			if strings.Contains(m.Rewrite, jwtSigned[:20]) || strings.Contains(m.Text, jwtSigned[:20]) {
				t.Errorf("the refusal copies the token: %+v", m)
			}
		}
	})
	t.Run("a workspace's own rule inside a mark is refused", func(t *testing.T) {
		own, err := Defaults().WithRule("project-name", KindLiteral, "orion", false)
		if err != nil {
			t.Fatal(err)
		}
		own = own.WithHosts([]string{"win-1"}, "")
		if got := rulesOf(own.Check(body(`[C:\Dev\orion\x.ps1](host:win-1)`))); !reflect.DeepEqual(got, []string{"project-name"}) {
			t.Errorf("a name in a mark meets %v, want project-name", got)
		}
	})
	t.Run("an unknown host is refused", func(t *testing.T) {
		ms := ws.Check(body(`Run [C:\Dev\tools\x.ps1](host:win-9).`))
		if len(ms) != 1 || ms[0].Rule != "abs-path" || !strings.Contains(ms[0].Rewrite, "host:win-9 is not one of this workspace's hosts") {
			t.Fatalf("a mark naming win-9: %+v", ms)
		}
		self := Defaults().WithHosts([]string{"win-1"}, "impl-host")
		ms = self.Check(body(`Run [C:\Dev\tools\x.ps1](host:win-9).`))
		if len(ms) != 1 || !strings.Contains(ms[0].Rewrite, "host:impl-host") {
			t.Errorf("an agent's refusal names its own host: %+v", ms)
		}
	})
	t.Run("a field that takes no marks", func(t *testing.T) {
		ms := ws.Check([]Field{{Name: "title", Value: `[C:\Dev\x.ps1](host:win-1)`, Class: Text}})
		if got := rulesOf(ms); !reflect.DeepEqual(got, []string{"abs-path"}) {
			t.Errorf("a mark in a title meets %v, want abs-path", got)
		}
	})
	t.Run("a pasted prompt inside a mark is refused", func(t *testing.T) {
		if got := rulesOf(ws.Check(body(`[sam@box-a:~$ ./x](host:win-1)`))); !reflect.DeepEqual(got, []string{"user-name"}) {
			t.Errorf("a prompt in a mark meets %v, want user-name", got)
		}
	})
}

// TestMarkFix: a path rule's fix in an entry's body offers the marked
// form, with an agent's own host or LABEL for a person, and a home path's
// portable form beside it, in the host's own form.
func TestMarkFix(t *testing.T) {
	for _, c := range []struct {
		self, v, rule string
		want          []string
	}{
		{"win-1", `Run C:\Users\sam\Dev\tools\clean-captures.ps1 please`, "home-path", []string{
			`[C:\Users\sam\Dev\tools\clean-captures.ps1](host:win-1)`, "stored as %USERPROFILE%", `write %USERPROFILE%\Dev\tools\clean-captures.ps1`}},
		{"", `Run C:\Users\sam\Dev\tools\clean-captures.ps1 please`, "home-path", []string{
			`[C:\Users\sam\Dev\tools\clean-captures.ps1](host:LABEL)`, "one of this workspace's hosts"}},
		{"box-b", `Logs: /Users/sam/proj/build.log`, "home-path", []string{`[/Users/sam/proj/build.log](host:box-b)`, "stored as $HOME", "write $HOME/proj/build.log"}},
		{"box-b", `Logs: /home/sam/proj/build.log`, "home-path", []string{`[/home/sam/proj/build.log](host:box-b)`, "stored as $HOME"}},
		{"win-1", `It empties D:\captures\run-3 too`, "abs-path", []string{`[D:\captures\run-3](host:win-1)`, "attach the file"}},
	} {
		ms := Defaults().WithHosts(nil, c.self).Check(body(c.v))
		var fix string
		for _, m := range ms {
			if m.Rule == c.rule {
				fix = m.Rewrite
			}
		}
		for _, w := range c.want {
			if !strings.Contains(fix, w) {
				t.Errorf("%s (%s, self %q): fix %q, want %q in it", c.v, c.rule, c.self, fix, w)
			}
		}
	}
	// A path holding a secret is never copied into the marked form.
	ms := Defaults().WithHosts(nil, "win-1").Check(body(`C:\Dev\` + jwtSigned))
	for _, m := range ms {
		if strings.Contains(m.Rewrite, jwtSigned[:20]) {
			t.Errorf("%s's fix copies the token: %q", m.Rule, m.Rewrite)
		}
	}
}

// TestHomeFixPortable: outside a mark, a home path's fix offers the path
// from the home folder's variable, never a repository-relative path the
// lint cannot know (BAT-56).
func TestHomeFixPortable(t *testing.T) {
	for _, c := range []struct{ v, want string }{
		{`C:\Users\sam\Dev\tools\clean-captures.ps1`, `%USERPROFILE%\Dev\tools\clean-captures.ps1`},
		{`/home/sam/checkout/build.log`, `$HOME/checkout/build.log`},
		{`/Users/sam/proj/x.txt`, `$HOME/proj/x.txt`},
	} {
		ms := Check([]Field{{Name: "title", Value: c.v, Class: Text}})
		for _, m := range ms {
			if strings.Contains(m.Rewrite, "repository-relative") {
				t.Errorf("%s: %s's fix %q offers a repository-relative path", c.v, m.Rule, m.Rewrite)
			}
			if m.Rule == "home-path" && !strings.Contains(m.Rewrite, c.want) {
				t.Errorf("%s: home-path's fix %q, want %q", c.v, m.Rewrite, c.want)
			}
			if m.Rule == "user-name" && strings.HasPrefix(c.v, "C:") && !strings.Contains(m.Rewrite, "%USERPROFILE%") {
				t.Errorf("%s: user-name's fix %q, want %%USERPROFILE%%", c.v, m.Rewrite)
			}
		}
	}
}

// TestStoreMarks: a marked home path's account name is stored as the
// host's home variable (R209, 3b); a path outside the home folder stays as
// written; each mark records the path rules it passed.
func TestStoreMarks(t *testing.T) {
	for _, c := range []struct {
		in, stored string
		want       []StoredMark
	}{
		{`Run [C:\Users\sam\Dev\tools\x.ps1](host:win-1) now.`, `Run [%USERPROFILE%\Dev\tools\x.ps1](host:win-1) now.`,
			[]StoredMark{{Path: `%USERPROFILE%\Dev\tools\x.ps1`, Host: "win-1", Home: "%USERPROFILE%", Rules: []string{"home-path", "user-name"}}}},
		{`See [/Users/sam/proj/a.log](host:mac-1) and [/home/sam/b.log](host:box-b)`, `See [$HOME/proj/a.log](host:mac-1) and [$HOME/b.log](host:box-b)`,
			[]StoredMark{{Path: "$HOME/proj/a.log", Host: "mac-1", Home: "$HOME", Rules: []string{"home-path", "user-name"}},
				{Path: "$HOME/b.log", Host: "box-b", Home: "$HOME", Rules: []string{"home-path", "user-name"}}}},
		{`It empties [D:\captures\run-3](host:win-1).`, `It empties [D:\captures\run-3](host:win-1).`,
			[]StoredMark{{Path: `D:\captures\run-3`, Host: "win-1", Rules: []string{"abs-path"}}}},
		{`[scripts/clean.ps1](host:win-1)`, `[scripts/clean.ps1](host:win-1)`,
			[]StoredMark{{Path: "scripts/clean.ps1", Host: "win-1", Rules: []string{}}}},
		// Every home path in a mark, wherever it stands, loses its account name.
		{`[see "C:\Users\sam\a.ps1" or /home/sam/b](host:win-1)`, `[see "%USERPROFILE%\a.ps1" or $HOME/b](host:win-1)`,
			[]StoredMark{{Path: `see "%USERPROFILE%\a.ps1" or $HOME/b`, Host: "win-1", Home: "%USERPROFILE%", Rules: []string{"home-path", "user-name"}}}},
		{`[c:/Users/sam/x](host:win-1)`, `[%USERPROFILE%/x](host:win-1)`,
			[]StoredMark{{Path: "%USERPROFILE%/x", Host: "win-1", Home: "%USERPROFILE%", Rules: []string{"home-path", "user-name"}}}},
		{`[/mnt/c/Users/sam/x](host:win-1)`, `[/mnt/c/Users/sam/x](host:win-1)`,
			[]StoredMark{{Path: "/mnt/c/Users/sam/x", Host: "win-1", Rules: []string{"home-path", "user-name"}}}},
	} {
		stored, marks := StoreMarks(c.in, nil)
		if stored != c.stored {
			t.Errorf("%s is stored as %s, want %s", c.in, stored, c.stored)
		}
		if !reflect.DeepEqual(marks, c.want) {
			t.Errorf("%s records %+v, want %+v", c.in, marks, c.want)
		}
		// What is stored passes the lint.
		if ms := Defaults().WithHosts([]string{"win-1", "mac-1", "box-b"}, "").Check(body(stored)); len(ms) != 0 {
			t.Errorf("%s as stored meets %v", stored, rulesOf(ms))
		}
	}
}

// TestHomePathOneFix: a home path's account name shares its home-path
// match's fix, so the owner's case, two home paths in one body, is one
// match a path, each named with its marked form.
func TestHomePathOneFix(t *testing.T) {
	v := `Run C:\Users\sam\Dev\tools\clean-captures.ps1, then C:\Users\sam\Dev\tools\upload.ps1.`
	ms := Defaults().WithHosts([]string{"win-1"}, "win-1").Check(body(v))
	if got := rulesOf(ms); !reflect.DeepEqual(got, []string{"home-path", "home-path"}) {
		t.Fatalf("two home paths meet %v, want home-path twice", got)
	}
	for i, p := range []string{`C:\Users\sam\Dev\tools\clean-captures.ps1`, `C:\Users\sam\Dev\tools\upload.ps1`} {
		if !strings.Contains(ms[i].Rewrite, "["+p+"](host:win-1)") || !strings.Contains(ms[i].Rewrite, "%USERPROFILE%") {
			t.Errorf("match %d's fix %q, want the marked form of %s and %%USERPROFILE%%", i, ms[i].Rewrite, p)
		}
	}
}

// TestMarksInCode: a mark in a code span or code block (its range from
// mdref.Code) is code text to a reader, so it is no mark to the server
// either: the path rules apply to its path, and it is stored as written.
func TestMarksInCode(t *testing.T) {
	mark := `[C:\Users\sam\x.ps1](host:win-1)`
	v := "Run `" + mark + "` or [D:\\y](host:win-1)."
	code := [][2]int{{5, 5 + len(mark)}}
	if got := Marks(v, code); len(got) != 1 || got[0].Path != `D:\y` {
		t.Errorf("marks %+v, want D:\\y's alone", got)
	}
	ws := Defaults().WithHosts([]string{"win-1"}, "win-1")
	if got := rulesOf(ws.Check([]Field{{Name: "body", Value: v, Class: Text, Marks: true, Code: code}})); !reflect.DeepEqual(got, []string{"home-path"}) {
		t.Errorf("a mark in code meets %v, want home-path", got)
	}
	if stored, marks := StoreMarks(v, code); stored != v || len(marks) != 1 {
		t.Errorf("stored as %s with %+v, want as written with D:\\y's mark alone", stored, marks)
	}
}

// TestMarksEscaped: a mark whose "[" is escaped by a backslash is text to
// the web's renderer, so it is no mark to the server either; an escaped
// backslash before it escapes nothing.
func TestMarksEscaped(t *testing.T) {
	v := `Run \[C:\Users\sam\x.ps1](host:win-1) or \\[D:\y](host:win-1), not \\\[E:\z](host:win-1).`
	if got := Marks(v, nil); len(got) != 1 || got[0].Path != `D:\y` {
		t.Errorf("marks %+v, want D:\\y's alone", got)
	}
	ws := Defaults().WithHosts([]string{"win-1"}, "win-1")
	if got := rulesOf(ws.Check(body(v))); !reflect.DeepEqual(got, []string{"home-path", "abs-path"}) {
		t.Errorf("escaped marks meet %v, want home-path and abs-path", got)
	}
	if stored, marks := StoreMarks(v, nil); stored != v || len(marks) != 1 {
		t.Errorf("stored as %s with %+v, want as written with D:\\y's mark alone", stored, marks)
	}
}

// TestHomePathOverlap: c:/Users/NAME/x is one home path, a Windows one,
// not also /Users/NAME/x inside it: one match, with %USERPROFILE%'s fix.
func TestHomePathOverlap(t *testing.T) {
	v := `Run c:/Users/sam/x.ps1 now.`
	ms := Defaults().WithHosts([]string{"win-1"}, "win-1").Check(body(v))
	if got := rulesOf(ms); !reflect.DeepEqual(got, []string{"home-path"}) {
		t.Fatalf("%s meets %v, want home-path once", v, got)
	}
	if fix := ms[0].Rewrite; !strings.Contains(fix, "[c:/Users/sam/x.ps1](host:win-1)") || !strings.Contains(fix, "write %USERPROFILE%/x.ps1") || strings.Contains(fix, "$HOME") {
		t.Errorf("its fix %q, want the whole path marked and %%USERPROFILE%%/x.ps1, never $HOME", fix)
	}
	if got := rulesOf(Check([]Field{{Name: "title", Value: v, Class: Text}})); !reflect.DeepEqual(got, []string{"home-path", "user-name"}) {
		t.Errorf("in a title it meets %v, want home-path and user-name once each", got)
	}
}

// TestAllowNeverSecret: an allow entry for a secret rule, stored before
// the rule that refuses one, covers nothing (R209, BAT-55).
func TestAllowNeverSecret(t *testing.T) {
	r := withAllow(t, Defaults(), "private-key", "literal", "-----BEGIN")
	v := "-----BEGIN RSA PRIVATE KEY-----"
	if got := rulesOf(r.Check([]Field{{Name: "body", Value: v, Class: Text}})); !reflect.DeepEqual(got, []string{"private-key"}) {
		t.Errorf("an allowed private key meets %v, want private-key", got)
	}
	r = withAllow(t, Defaults(), "abs-path", "literal", "/srv/app/")
	if ms := r.Check([]Field{{Name: "body", Value: "Logs are in /srv/app/logs.", Class: Text}}); len(ms) != 0 {
		t.Errorf("an allowed path meets %v", rulesOf(ms))
	}
}
