package cli_test

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/cli"
)

// What baton prints for a person shows a control character that somebody's
// text holds as its code, and so a character that turns the direction of
// what follows; line ends, tabs and right-to-left marks stay. An error,
// which holds the server's words, does so with --json too. With --json the
// answer is printed as the server gave it, and so are a file's bytes always.
func TestPeopleOutput(t *testing.T) {
	srv := newFake(t)
	cfg := waitConfig(t, srv.URL, "bt_s_session1", "")
	baton := func(want int, args ...string) (stdout, stderr string) {
		t.Helper()
		var out, errb bytes.Buffer
		if code := cli.Main(context.Background(), append([]string{"--config-dir", cfg}, args...), &out, &errb); code != want {
			t.Fatalf("baton %s: exit %d, want %d\n%q\n%q", strings.Join(args, " "), code, want, out.String(), errb.String())
		}
		return out.String(), errb.String()
	}

	srv.answerWith(func(w http.ResponseWriter, _ seen) {
		writeJSON(w, http.StatusOK, api.SearchQueryOut{Rows: []api.SearchRow{{Key: "PA-1", State: "ready", In: "goal",
			Title: "\x1b]0;mine\x07Plum\u009b2J\x7f", Text: "a\tb\r\nc\rd \u202egnp.exe\u2066 \u200f\u05d0 \u00e9\U0001f41d"}}})
	})
	got, _ := baton(0, "--json=false", "search", "plum")
	if want := "PA-1  ready  [U+001B]]0;mine[U+0007]Plum[U+009B]2J[U+007F]\n" +
		"      goal: a\tb\r\nc[U+000D]d [U+202E]gnp.exe[U+2066] \u200f\u05d0 \u00e9\U0001f41d\n"; got != want {
		t.Errorf("a person reads\n%q; want\n%q", got, want)
	}
	if got, _ = baton(0, "--json", "search", "plum"); !strings.Contains(got, "Plum\u009b2J\x7f") || !strings.Contains(got, "\u202egnp") {
		t.Errorf("--json prints %q; want the answer as it came", got)
	}

	srv.answerWith(func(w http.ResponseWriter, _ seen) {
		writeProblem(w, http.StatusConflict, map[string]any{"code": "duplicate", "status": 409, "detail": "PA-1 is \x1b[2JPlum.", "fix": "Read it."})
	})
	for _, mode := range []string{"--json", "--json=false"} {
		if _, said := baton(cli.ExitConflict, mode, "search", "plum"); !strings.Contains(said, "PA-1 is [U+001B][2JPlum.") {
			t.Errorf("a refusal with %s says %q", mode, said)
		}
	}

	file := []byte("a \x1b[31mred\x1b[0m\r\nb\r\u009b\u202e\x00\xff")
	srv.answerWith(fileAt(file, "text/plain; charset=utf-8", etagOf(file)))
	for _, args := range [][]string{{"download", "PA-7", fileID, "--out", "-"}, {"call", "attachment.content", "key=PA-7", "id=" + fileID}} {
		if got, _ := baton(0, append([]string{"--json=false"}, args...)...); got != string(file) {
			t.Errorf("baton %s writes %q; want the file's bytes %q", args[0], got, file)
		}
	}

	// baton needs prints words off a terminal too, unless --json is given.
	section := newsSection(41, 1, 0)
	section["checks"].([]any)[0].(map[string]any)["what"] = "Plum\u009b2J"
	needs := newNeedsFake(t, func(w http.ResponseWriter, _ url.Values, _ int) {
		writeWaitJSON(w, http.StatusOK, needsAnswer("PA:41", nil, section))
	})
	cfg = waitConfig(t, needs.URL, "bt_s_fake", "")
	if got, _ := baton(0, "needs"); !strings.Contains(got, "Plum[U+009B]2J") {
		t.Errorf("baton needs prints %q", got)
	}
}
