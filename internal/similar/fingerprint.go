package similar

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

// signatureMax is a signature's length limit, signals.error.signature's.
const signatureMax = 500

// frameSep joins a signature's message and its frames.
const frameSep = " | "

// Fingerprint is a trace's signature and its fingerprint (design section
// 3, after Sentry and Socorro). The signature keeps the error type and the
// message with URLs, quoted strings, ids, addresses, paths and numbers
// replaced by placeholders, then the top 3 in-app frames as function and
// file base name, without line numbers, skipping runtime, library and
// vendored frames; --- FAIL: TestX/sub gives TestX. The fingerprint is 16
// hex characters of the signature's SHA-256. A signature fingerprints to
// itself, so the server runs the same function on a signature it receives.
// Pure; the CLI runs it on the client. An empty trace gives "", "".
func Fingerprint(trace string) (signature, fingerprint string) {
	sig := signatureOf(strings.ReplaceAll(trace, "\r\n", "\n"))
	if sig == "" {
		return "", ""
	}
	sig = cut(sig, signatureMax)
	sum := sha256.Sum256([]byte(sig))
	return sig, hex.EncodeToString(sum[:])[:16]
}

var (
	goTestFail = regexp.MustCompile(`^\s*--- FAIL: (Test[^\s/]*)`)
	goTestLine = regexp.MustCompile(`^\s+(\S+_test\.go):\d+: (.*)$`)
	goFrameFn  = regexp.MustCompile(`^(\S+)\(.*\)$`)
	goFrameAt  = regexp.MustCompile(`^\t(\S+\.go):\d+`)
	pyFrame    = regexp.MustCompile(`^\s*File "([^"]+)", line \d+, in (\S+)`)
	jsFrame    = regexp.MustCompile(`^\s*at (?:(\S+) \()?([^():]+)(?::\d+)*\)?$`)
	logLine    = regexp.MustCompile(`^\d{4}-\d\d-\d\d[T ][0-9:.,]+(?:Z|[+-]\d\d:?\d\d)?\s+(.*)$`)
	errorLine  = regexp.MustCompile(`^[A-Za-z_][\w.$]*(?:Error|Exception|Failure|Fault)\b.*$|^[A-Za-z_][\w.]*: \S`)
)

// signatureOf finds the error line and the frames of a trace.
func signatureOf(trace string) string {
	lines := strings.Split(trace, "\n")
	var nonEmpty []string
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			nonEmpty = append(nonEmpty, l)
		}
	}
	if len(nonEmpty) == 0 {
		return ""
	}
	if len(nonEmpty) == 1 && strings.Contains(nonEmpty[0], frameSep) {
		// A signature: its message, normalised again, and its frames as
		// they are.
		parts := strings.Split(strings.TrimSpace(nonEmpty[0]), frameSep)
		return join(normalise(parts[0]), parts[1:])
	}
	// go test: --- FAIL: TestX/sub gives TestX, and the first failure line
	// its message and frame.
	for _, l := range lines {
		m := goTestFail.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		test := m[1]
		for _, l2 := range lines {
			if t := goTestLine.FindStringSubmatch(l2); t != nil {
				return join("FAIL "+test+": "+normalise(t[2]), []string{test + " " + path.Base(t[1])})
			}
		}
		return "FAIL " + test
	}
	// A Go panic: its message, then the frames below the goroutine line.
	for i, l := range lines {
		if !strings.HasPrefix(l, "panic: ") {
			continue
		}
		var frames []string
		for j := i + 1; j+1 < len(lines) && len(frames) < 3; j++ {
			fn := goFrameFn.FindStringSubmatch(strings.TrimSpace(lines[j]))
			at := goFrameAt.FindStringSubmatch(lines[j+1])
			if fn == nil || at == nil || strings.HasPrefix(lines[j], "\t") {
				continue
			}
			if f, ok := goFrame(fn[1], at[1]); ok {
				frames = append(frames, f)
			}
			j++
		}
		return join("panic: "+normalise(strings.TrimPrefix(l, "panic: ")), frames)
	}
	// A Python traceback: the last error line, and the innermost frames.
	if strings.HasPrefix(strings.TrimSpace(nonEmpty[0]), "Traceback") {
		var frames []string
		for _, l := range lines {
			if m := pyFrame.FindStringSubmatch(l); m != nil && inApp(m[1]) {
				frames = append(frames, m[2]+" "+base(m[1]))
			}
		}
		if len(frames) > 3 {
			frames = frames[len(frames)-3:]
		}
		for k, n := 0, len(frames); k < n/2; k++ {
			frames[k], frames[n-1-k] = frames[n-1-k], frames[k]
		}
		return join(normalise(strings.TrimSpace(nonEmpty[len(nonEmpty)-1])), frames)
	}
	// Otherwise: the first error line, else the first line, with a
	// log line's time left out, and any JavaScript frames below it.
	head := ""
	for _, l := range nonEmpty {
		if t := strings.TrimSpace(l); errorLine.MatchString(t) || logLine.MatchString(t) {
			head = t
			break
		}
	}
	if head == "" {
		head = strings.TrimSpace(nonEmpty[0])
	}
	if m := logLine.FindStringSubmatch(head); m != nil {
		head = m[1]
	}
	var frames []string
	for _, l := range lines {
		if m := jsFrame.FindStringSubmatch(l); m != nil && len(frames) < 3 && inApp(m[2]) {
			fn := m[1]
			if fn == "" {
				fn = "<anonymous>"
			}
			frames = append(frames, fn+" "+base(m[2]))
		}
	}
	return join(normalise(head), frames)
}

// goFrame is a Go frame as function and file base name, or false for a
// runtime, standard library or vendored one: shop/jobs.(*Runner).run in
// shop/jobs/runner.go gives "(*Runner).run runner.go".
func goFrame(fn, file string) (string, bool) {
	pkgPath := fn
	if i := strings.LastIndex(fn, "/"); i >= 0 {
		pkgPath = fn[:i]
	}
	first := strings.SplitN(pkgPath, "/", 2)[0]
	if i := strings.Index(first, "."); i >= 0 && !strings.Contains(fn, "/") {
		first = first[:i]
	}
	if stdlib[first] || !inApp(file) {
		return "", false
	}
	name := fn[strings.LastIndex(fn, "/")+1:]
	if i := strings.Index(name, "."); i >= 0 {
		name = name[i+1:]
	}
	return name + " " + base(file), true
}

// stdlib are the Go standard library's top-level packages a frame may
// name; their frames are not the app's.
var stdlib = map[string]bool{
	"runtime": true, "net": true, "testing": true, "reflect": true, "sync": true, "internal": true, "os": true,
	"io": true, "fmt": true, "encoding": true, "crypto": true, "database": true, "context": true, "bufio": true,
	"strings": true, "strconv": true, "errors": true, "log": true, "time": true, "syscall": true, "sort": true,
	"bytes": true, "math": true, "html": true, "text": true, "mime": true, "path": true, "regexp": true,
}

// inApp says a frame's file is the app's own: not vendored, not a
// dependency's, not the language's runtime.
func inApp(file string) bool {
	for _, s := range []string{"vendor/", "node_modules/", "site-packages/", "dist-packages/", "/lib/python", "node:internal",
		"/usr/lib/", "/usr/local/go/", "/go/pkg/mod/", "GOROOT", "<frozen"} {
		if strings.Contains(file, s) {
			return false
		}
	}
	return true
}

// base is a file's base name, whichever separator its path uses.
func base(file string) string {
	file = strings.ReplaceAll(file, `\`, "/")
	return path.Base(file)
}

// join is a signature from its message and frames.
func join(head string, frames []string) string {
	if len(frames) > 3 {
		frames = frames[:3]
	}
	return strings.Join(append([]string{head}, frames...), frameSep)
}

var (
	reURL    = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s"'<>]+`)
	reQuoted = regexp.MustCompile("\"[^\"\n]*\"|'[^'\n]*'|`[^`\n]*`")
	reUUID   = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	reAddr   = regexp.MustCompile(`(?i)\b0x[0-9a-f]+\b`)
	rePath   = regexp.MustCompile(`(?:[A-Za-z]:)?(?:[\w.~@-]*[/\\])+[\w.~@-]+`)
	reHexID  = regexp.MustCompile(`(?i)\b[0-9a-f]*[0-9][0-9a-f]*[a-f][0-9a-f]*\b|\b[0-9a-f]*[a-f][0-9a-f]*[0-9][0-9a-f]*\b`)
	reNumber = regexp.MustCompile(`\d+(?:\.\d+)?`)
	reSpace  = regexp.MustCompile(`\s+`)
)

// normalise replaces what differs between two reports of one failure: URLs,
// quoted strings, UUIDs, addresses, paths, hex ids and numbers, in that
// order, by placeholders that hold none of them, so normalising twice
// changes nothing.
func normalise(s string) string {
	if guardFpNormalise.Off() {
		return strings.TrimSpace(s)
	}
	s = reURL.ReplaceAllString(s, "<url>")
	s = reQuoted.ReplaceAllString(s, "<s>")
	s = reUUID.ReplaceAllString(s, "<id>")
	s = reAddr.ReplaceAllString(s, "<addr>")
	s = rePath.ReplaceAllString(s, "<path>")
	s = reHexID.ReplaceAllStringFunc(s, func(m string) string {
		if len(m) >= 8 {
			return "<id>"
		}
		return m
	})
	s = reNumber.ReplaceAllString(s, "<n>")
	return strings.TrimSpace(reSpace.ReplaceAllString(s, " "))
}

// cut is s within n bytes, on a rune boundary.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}
