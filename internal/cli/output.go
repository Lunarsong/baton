package cli

import (
	"fmt"
	"io"
	"unicode"
	"unicode/utf8"
)

// peopleWriter writes what a command prints for a person. A title, a note or
// a name in it is somebody's text, and a control character there would act
// on the terminal: move the cursor, clear the screen, set the window's title.
// So each is shown as its code, [U+001B], as the web's pages show it
// (ruleWords.ts, seen), and so is each character that turns the direction of
// what follows it; the marks that only say a letter's direction stay, since
// right-to-left text needs them. NewRoot gives every command one for
// standard output and one for standard error; baton prints no control
// character of its own but line ends and tabs.
//
// Each Write must hold whole characters, as fmt's and io.WriteString's do.
type peopleWriter struct {
	io.Writer
	bare func() bool // whether to write as it is: standard output with --json
}

func (w peopleWriter) Write(p []byte) (int, error) {
	if w.bare() {
		return w.Writer.Write(p)
	}
	var out []byte // nil until a character is shown as its code
	from := 0
	for at := 0; at < len(p); {
		r, n := utf8.DecodeRune(p[at:])
		if acts(r) && !(r == '\r' && at+1 < len(p) && p[at+1] == '\n') {
			out = fmt.Appendf(append(out, p[from:at]...), "[U+%04X]", r)
			from = at + n
		}
		at += n
	}
	if out == nil {
		return w.Writer.Write(p)
	}
	if _, err := w.Writer.Write(append(out, p[from:]...)); err != nil {
		return 0, err
	}
	return len(p), nil
}

// acts reports whether a terminal acts on r where it should show it.
func acts(r rune) bool {
	return unicode.IsControl(r) && r != '\n' && r != '\t' || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069
}

// people is w for text that a command prints for a person whatever --json
// says: an error, or baton needs's words off a terminal.
func people(w io.Writer) io.Writer {
	return peopleWriter{bare(w), func() bool { return false }}
}

// bare is the writer under a command's own, for a file's bytes and to ask
// whether it is a terminal.
func bare(w io.Writer) io.Writer {
	if p, ok := w.(peopleWriter); ok {
		return p.Writer
	}
	return w
}
