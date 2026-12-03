package lint

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// Paths are found by where they start: a separator, a home or system root,
// then anything up to white space, a quote, an angle or square bracket, a
// pipe, a comma, a semicolon or a colon (so "main.go:42:7" and the parts of
// "PATH=a:b" end where they should). Each separator may also be written
// JSON-escaped ("\/" for "/", "\\" for "\"), as in a log line that holds
// JSON.
const (
	unixSep  = `(?:\\/|/)`
	winSep   = `(?:\\\\|\\|/)`
	anySep   = `(?:\\\\|\\/|\\|/)`
	pathRest = "[^\\s\"'`<>|,;:\\[\\]]"

	// pathLead is what may stand before a path's first separator: the start
	// of the text, or a character that cannot continue a word, a URL or a
	// relative path. So /etc/hosts in "https://example.com/etc/hosts",
	// "checkout/etc/config" or "#/home" (a page route) is not a local path.
	pathLead = `(?:^|[^\p{L}\p{N}_.~/\\%$@+#\]-])`
	// driveLead keeps a drive letter from being the last letter of a word
	// or a host name, such as the scheme in "http://" or "box-a:/srv".
	driveLead = `(?:^|[^\p{L}\p{N}_.@-])`
	// shareLead keeps a network share from starting inside a longer run of
	// backslashes, or after a drive letter's colon.
	shareLead = `(?:^|[^\\\p{L}\p{N}_:])`

	accountName = `([\p{L}\p{N}_][\p{L}\p{N}._-]*)`
)

type pathRegexps struct {
	homeUnix, homeTilde, absRoot *regexp.Regexp
}

func buildPathRegexps(lead string) *pathRegexps {
	return &pathRegexps{
		// /home/NAME, /Users/NAME, and a Windows home seen from WSL.
		homeUnix: regexp.MustCompile(lead + `(` + unixSep + `(?:home|Users|mnt` + unixSep + `[A-Za-z]` + unixSep + `Users)` + unixSep +
			accountName + `(?:` + unixSep + pathRest + `*)?)`),
		// ~NAME/, which needs a separator after the name, so that "~ten
		// minutes" and "~5 s" are prose.
		homeTilde: regexp.MustCompile(lead + `(~([\p{L}_][\p{L}\p{N}._-]*)` + anySep + pathRest + `*)`),
		// System, temporary, mount, volume and application roots, followed
		// by at least one more component.
		absRoot: regexp.MustCompile(lead + `(` + unixSep +
			`(?:etc|usr|bin|sbin|lib|lib32|lib64|libx32|opt|var|srv|root|boot|dev|proc|sys|run|snap|nix|tmp|mnt|media|private|cores|System|Library|Applications|Volumes)` +
			unixSep + pathRest + `+)`),
	}
}

var (
	strictPaths = buildPathRegexps(pathLead)

	loosePathsOnce sync.Once
	loosePaths     *pathRegexps

	// C:\Users\NAME and C:\Documents and Settings\NAME, in any case.
	homeWin = regexp.MustCompile(driveLead + `([A-Za-z]:` + winSep + `(?i:users|documents and settings)` + winSep +
		accountName + `(?:` + winSep + pathRest + `*)?)`)
	absDrive = regexp.MustCompile(driveLead + `([A-Za-z]:` + winSep + pathRest + `+)`)
	// \\host\share, or \\\\host\\share JSON-escaped.
	absShare = regexp.MustCompile(shareLead + `((?:\\\\\\\\|\\\\)[\p{L}\p{N}._$-]+(?:\\\\|\\)` + pathRest + `+)`)
	fileURL  = regexp.MustCompile(`(?:^|[^\p{L}\p{N}+.-])((?i:file):(?:\\\\|\\/|\\|/)+[^\\/\s"'` + "`" + `<>|][^\s"'` + "`" + `<>|]*)`)

	// Paths that name a standard interface rather than this host's
	// layout: the same on every host, and in nearly every pasted shell
	// line ("2>/dev/null", "#!/usr/bin/env bash").
	universalPaths = map[string]bool{
		"/dev/null": true, "/dev/zero": true, "/dev/random": true, "/dev/urandom": true,
		"/dev/stdin": true, "/dev/stdout": true, "/dev/stderr": true, "/dev/tty": true,
		"/bin/sh": true, "/bin/bash": true, "/usr/bin/env": true,
	}
	devFD = regexp.MustCompile(`^/dev/fd/[0-9]+$`)
)

// paths returns the regexps for paths that start with a separator or a
// tilde. A guardtest build with lint_path_boundary off drops their lead, so
// a root inside a URL or a relative path counts.
func paths() *pathRegexps {
	if guardOff("lint_path_boundary") {
		loosePathsOnce.Do(func() { loosePaths = buildPathRegexps(`(?:)`) })
		return loosePaths
	}
	return strictPaths
}

// homeHit is one home path: its span and its account name's span, in
// bytes.
type homeHit struct {
	start, end         int
	nameStart, nameEnd int
}

// homePaths finds every home path in v, in order and none overlapping:
// /home/NAME, /Users/NAME, a WSL /mnt/c/Users/NAME, C:\Users\NAME and
// ~NAME/. home-path reports the path, user-name the account name, and
// abs-path skips what starts here.
func homePaths(v string) []homeHit {
	var res []*regexp.Regexp
	if strings.Contains(v, "home") || strings.Contains(v, "Users") {
		res = append(res, paths().homeUnix)
	}
	if strings.Contains(v, ":") && (containsFold(v, "users") || containsFold(v, "documents and settings")) {
		res = append(res, homeWin)
	}
	if strings.Contains(v, "~") {
		res = append(res, paths().homeTilde)
	}
	var out []homeHit
	for _, re := range res {
		for _, m := range re.FindAllStringSubmatchIndex(v, -1) {
			h := homeHit{start: m[2], nameStart: m[4], nameEnd: m[5]}
			h.end = trimEnd(v, h.start, m[3], h.nameStart+1)
			if h.nameEnd > h.end {
				h.nameEnd = h.end
			}
			if jsonEscaped(v[h.start:h.end]) && guardOff("lint_json_escaped") {
				continue
			}
			out = append(out, h)
		}
	}
	if guardOff("lint_home_overlap") {
		return out
	}
	// Two forms may find one home path: c:/Users/NAME/x is a Windows home
	// and holds /Users/NAME/x. The match that starts first is the home path,
	// and one that overlaps it is dropped, so the path has one fix.
	sort.SliceStable(out, func(i, j int) bool { return out[i].start < out[j].start })
	kept := out[:0]
	for _, h := range out {
		if len(kept) > 0 && h.start < kept[len(kept)-1].end {
			continue
		}
		kept = append(kept, h)
	}
	return kept
}

// jsonEscaped reports whether a path is written with JSON-escaped
// separators.
func jsonEscaped(p string) bool {
	return strings.Contains(p, `\/`) || strings.Contains(p, `\\`)
}

func findHomePath(t *text) []hit {
	v := t.v
	var out []hit
	for _, h := range t.homePaths() {
		var fix string
		switch home := homeVar(v[h.start:h.end]); {
		case home == "":
			fix = fixHomeOther
		case portableOf(v, h) != "":
			fix = fmt.Sprintf(fixHomeRest, portableOf(v, h))
		case home == HomeWindows:
			fix = fixHomeWin
		default:
			fix = fixHome
		}
		out = append(out, hit{start: h.start, end: h.end, fix: fix})
	}
	return out
}

// portableOf is a home path written from its home folder's variable, in
// the host's own form (BAT-56): %USERPROFILE%\Dev\x from C:\Users\NAME\Dev\x,
// $HOME/checkout/build.log from /home/NAME/checkout/build.log. It is empty
// when the path has no variable or no rest, or when its rest is not safe to
// copy (homeRest). A repository-relative path is never offered: the lint
// cannot know the repository.
func portableOf(v string, h homeHit) string {
	home := homeVar(v[h.start:h.end])
	rest := homeRest(v[h.nameEnd:h.end])
	if home == "" || rest == "" {
		return ""
	}
	sep := "/"
	if home == HomeWindows {
		sep = `\`
	}
	switch after := v[h.nameEnd:h.end]; {
	case strings.HasPrefix(after, `\/`):
		sep = "/"
	case strings.HasPrefix(after, "/") || strings.HasPrefix(after, `\`):
		sep = after[:1]
	}
	return home + sep + rest
}

// homeRest is the part of a home path after the account name:
// "checkout/build.log" from "/home/NAME/checkout/build.log". It is empty when
// there is none, when it is longer than maxRestChars, or when it would copy
// something another rule matches, such as a token in a file name.
func homeRest(rest string) string {
	rest = strings.NewReplacer(`\/`, "/", `\\`, `\`).Replace(rest)
	rest = strings.TrimLeft(rest, `/\`)
	if rest == "" || len([]rune(rest)) > maxRestChars {
		return ""
	}
	if !guardOff("lint_fix_echo") && !echoSafe(rest) {
		return ""
	}
	return rest
}

// maxRestChars bounds the path a home-path fix suggests, so that a refusal
// stays small.
const maxRestChars = 40

// echoSafe reports whether text may be copied into a suggested rewrite: no
// rule matches it.
func echoSafe(s string) bool {
	t := &text{v: s, defaults: DefaultsVersion}
	for _, r := range allRules {
		if len(r.find(t)) > 0 {
			return false
		}
	}
	return true
}

func findAbsPath(t *text) []hit {
	v := t.v
	homes := map[int]bool{}
	for _, h := range t.homePaths() {
		homes[h.start] = true
	}
	var out []hit
	add := func(re *regexp.Regexp) {
		for _, m := range re.FindAllStringSubmatchIndex(v, -1) {
			start := m[2]
			end := trimEnd(v, start, m[3], start+1)
			p := v[start:end]
			switch {
			case homes[start]:
				// A home path is home-path's (and user-name's) to report.
				continue
			case jsonEscaped(p) && guardOff("lint_json_escaped") && re != absShare:
				continue
			case re == absShare && strings.HasPrefix(p, `\\\\`) && guardOff("lint_json_escaped"):
				continue
			case (universalPaths[p] || devFD.MatchString(p)) && !guardOff("lint_universal_paths"):
				continue
			}
			out = append(out, hit{start: start, end: end, fix: fixAbsPath})
		}
	}
	add(paths().absRoot)
	if strings.Contains(v, ":/") || strings.Contains(v, `:\`) {
		add(absDrive)
	}
	if strings.Contains(v, `\\`) {
		add(absShare)
	}
	return out
}

func findFileURL(t *text) []hit {
	v := t.v
	if !containsFold(v, "file:") {
		return nil
	}
	var out []hit
	for _, m := range fileURL.FindAllStringSubmatchIndex(v, -1) {
		start := m[2]
		end := trimEnd(v, start, m[3], start+len("file:/"))
		out = append(out, hit{start: start, end: end, fix: fixFileURL})
	}
	return out
}
