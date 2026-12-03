package lint

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	// A shell prompt: USER@HOST, at the start of a line or after a bracket,
	// then the cwd after ":" ("alice@box:~/src$"), "$" or "#" with nothing
	// but space after it ("root@box# "), a bracketed prompt
	// ("[alice@box src]$") or a zsh one ("alice@box ~ %"). The host starts
	// with a letter, so "name@1.2.3" is never a prompt; "name@latest" is
	// followed by none of these. The directory in the last two forms is one
	// word of at most 64 characters: an unbounded one would let each
	// "user@host " rescan the rest of the text.
	prompt = regexp.MustCompile(`(?:^|[\s\[("'>]|\\[nrt])([\p{L}_][\p{L}\p{N}._-]*)@[A-Za-z][A-Za-z0-9.-]*` +
		`(?::(?:~|/|\\/)|[$#](?:\s|$)|\s[^\]\s]{1,64}\][$#]|\s+\S{1,64}\s+%(?:\s|$))`)

	emailRe = regexp.MustCompile(`[\p{L}\p{N}._%+-]+@([\p{L}\p{N}-]+(?:\.[\p{L}\p{N}-]+)+)`)

	// The user information of a URL ("https://user@" or
	// "https://user:password@"): not an address.
	urlUserInfo = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://[^\s/?#@"'<>]*@`)

	// An image asset's scale suffix: "logo@2x.png".
	assetScale = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)?x\.`)
)

// findUserName reports the account name in each home path, and the user in
// each shell prompt.
func findUserName(t *text) []hit {
	v := t.v
	var out []hit
	for _, h := range t.homePaths() {
		fix := fixUserHome
		if homeVar(v[h.start:h.end]) == HomeWindows {
			fix = fixUserHomeWin
		}
		out = append(out, hit{start: h.nameStart, end: h.nameEnd, fix: fix, homeName: true})
	}
	if !strings.Contains(v, "@") {
		return out
	}
	for _, m := range prompt.FindAllStringSubmatchIndex(v, -1) {
		out = append(out, hit{start: m[2], end: m[3], fix: fixUserPrompt})
	}
	return out
}

// findEmail reports addresses whose domain ends in an alphabetic top-level
// domain of two or more letters, except at a reserved example domain, in a
// URL's user information, as an SSH remote ("git@host:team/repo.git") and
// as an image's scale suffix.
func findEmail(t *text) []hit {
	v := t.v
	if !strings.Contains(v, "@") {
		return nil
	}
	var userInfo [][2]int
	if strings.Contains(v, "://") {
		for _, m := range urlUserInfo.FindAllStringIndex(v, -1) {
			userInfo = append(userInfo, [2]int{m[0], m[1]})
		}
	}
	inUserInfo := newSpanIndex(userInfo)
	var out []hit
	for _, m := range emailRe.FindAllStringSubmatchIndex(v, -1) {
		start, end := m[0], m[1]
		domain := v[m[2]:m[3]]
		at := m[2] - 1
		labels := strings.Split(domain, ".")
		if !alphabetic(labels[len(labels)-1]) {
			continue // a version, such as checkout-sdk@4.2.10
		}
		if reserved(labels) && !guardOff("lint_reserved_domains") {
			continue
		}
		if assetScale.MatchString(domain) {
			continue
		}
		if end+1 < len(v) && v[end] == ':' && !unicode.IsSpace(rune(v[end+1])) {
			continue // an SSH or scp remote; a prompt is user-name's
		}
		if inUserInfo.overlaps(at, at+1) {
			continue
		}
		out = append(out, hit{start: start, end: end, fix: fixEmail})
	}
	return out
}

// alphabetic reports whether a top-level domain is two or more letters.
func alphabetic(label string) bool {
	n := 0
	for _, r := range label {
		if !unicode.IsLetter(r) {
			return false
		}
		n++
	}
	return n >= 2
}

// reserved reports a domain reserved for examples and tests (RFC 2606 and
// RFC 6761): the example, test, invalid and localhost top-level domains, and
// example.com, example.net and example.org with their subdomains.
func reserved(labels []string) bool {
	tld := strings.ToLower(labels[len(labels)-1])
	switch tld {
	case "example", "test", "invalid", "localhost":
		return true
	case "com", "net", "org":
		return len(labels) >= 2 && strings.EqualFold(labels[len(labels)-2], "example")
	}
	return false
}
