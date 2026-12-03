//go:build darwin || linux

package cli_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"baton/internal/cli"
)

// TestFileAnswersAtATerminal: at a terminal, baton call on a file operation
// refuses before sending anything, naming --out and baton download; baton
// download --out - writes text/plain there, but never a picture, nor text
// holding an escape sequence.
func TestFileAnswersAtATerminal(t *testing.T) {
	srv := newFake(t)
	cfg := waitConfig(t, srv.URL, "bt_s_session1", "")
	master, tty := ptyPair(t)
	scr := watch(master)
	atTerminal := func(args ...string) (int, string) {
		var errb bytes.Buffer
		root := cli.NewRoot(tty, &errb)
		root.SetArgs(append([]string{"--config-dir", cfg}, args...))
		code := 0
		if err := root.ExecuteContext(context.Background()); err != nil {
			fmt.Fprintln(&errb, "baton:", err)
			code = cli.ExitCode(err)
		}
		return code, errb.String()
	}

	pic := smallPNG(t)
	srv.answerWith(fileAt(pic, "image/png", etagOf(pic)))
	code, stderr := atTerminal("call", "attachment.content", "key=PA-7", "id="+fileID)
	if code != cli.ExitRefused || !strings.Contains(stderr, "Fix: pass --out FILE, or use baton download") {
		t.Errorf("call at a terminal: exit %d: %s", code, stderr)
	}
	if n := len(srv.requests()); n != 0 {
		t.Errorf("call at a terminal sent %d requests", n)
	}
	if code, stderr := atTerminal("download", "PA-7", fileID, "--out", "-"); code != cli.ExitRefused || !strings.Contains(stderr, "image/png, which is not written to a terminal") {
		t.Errorf("a picture to a terminal: exit %d: %s", code, stderr)
	}
	escape := []byte("red \x1b[31mwords\n")
	srv.answerWith(fileAt(escape, "text/plain; charset=utf-8", etagOf(escape)))
	if code, stderr := atTerminal("download", "PA-7", fileID, "--out", "-"); code != cli.ExitRefused {
		t.Errorf("an escape sequence to a terminal: exit %d: %s", code, stderr)
	}
	text := []byte("plain words\n")
	srv.answerWith(fileAt(text, "text/plain; charset=utf-8", etagOf(text)))
	if code, stderr := atTerminal("download", "PA-7", fileID, "--out", "-"); code != 0 || !strings.Contains(stderr, `"file":"-"`) {
		t.Errorf("text to a terminal: exit %d: %s", code, stderr)
	}
	scr.waitFor(t, "plain words")
	if s := scr.String(); strings.Contains(s, "PNG") || strings.Contains(s, "\x1b[31m") {
		t.Errorf("the terminal shows %q", s)
	}
}
