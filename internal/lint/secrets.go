package lint

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	// scheme://user:password@ — group 1 is the password. The match runs
	// from the scheme, so a masked refusal shows "post…" or "http…", never
	// the start of the password.
	urlCredentials = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s:/?#@"'<>\[\]]*:([^\s/?#@"'<>]+)@`)

	// Authorization: Bearer|Basic|Token VALUE, also as a JSON member or a
	// code argument ("Authorization", "Bearer …"). Group 1 is the value.
	authorization = regexp.MustCompile(`(?i)\b(?:proxy-)?authorization["']?\s*[:=,]\s*["']?(?:bearer|basic|token)\s+([A-Za-z0-9._~+/-]+=*)`)
	// Cookie: or Set-Cookie: and the header's value (group 2).
	cookieHeader = regexp.MustCompile(`(?i)\b(set-cookie|cookie)["']?\s*[:=]\s*["']?([^\r\n"']*)`)
	cookiePair   = regexp.MustCompile(`[^\s=;,]+=([^\s;,"']+)`)

	// bt_, a kind of one or two letters, "_", and key material. Group 1 is
	// the token.
	tokenBaton = regexp.MustCompile(`(?:^|[^A-Za-z0-9_])(bt_[a-z]{1,2}_[0-9A-Za-z_]{16,})`)

	privateKey = regexp.MustCompile(`-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY(?: BLOCK)?-----`)

	// Three base64url segments whose first starts as a JSON object does:
	// "{" then a quote or white space encode as "ey" or "ew".
	jwtRe = regexp.MustCompile(`e[wy][A-Za-z0-9_-]{6,}={0,2}\.[A-Za-z0-9_-]{2,}={0,2}\.[A-Za-z0-9_-]*`)
)

// minAuthValue and minCookieValue are how long a header's value must be to
// count: an Authorization value of eight characters, and a cookie value of
// sixteen ("Cookie: theme=dark" passes).
const (
	minAuthValue   = 8
	minCookieValue = 16
)

func findURLCredentials(t *text) []hit {
	v := t.v
	if !strings.Contains(v, "://") {
		return nil
	}
	var out []hit
	for _, m := range urlCredentials.FindAllStringSubmatchIndex(v, -1) {
		if placeholder(v[m[2]:m[3]]) {
			continue
		}
		out = append(out, hit{start: m[0], end: m[3], fix: fixURLCreds})
	}
	return out
}

// findAuthHeader reports Authorization headers with a value, and Cookie or
// Set-Cookie headers with a long value.
func findAuthHeader(t *text) []hit {
	return append(authorizationValues(t.v), longCookies(t.v)...)
}

func authorizationValues(v string) []hit {
	if !containsFold(v, "authorization") {
		return nil
	}
	var out []hit
	for _, m := range authorization.FindAllStringSubmatchIndex(v, -1) {
		value := v[m[2]:m[3]]
		if utf8.RuneCountInString(value) < minAuthValue || placeholder(value) || wordLike(value) {
			continue
		}
		out = append(out, hit{start: m[0], end: m[3], fix: fixAuthHeader})
	}
	return out
}

func longCookies(v string) []hit {
	if !containsFold(v, "cookie") {
		return nil
	}
	var out []hit
	for _, m := range cookieHeader.FindAllStringSubmatchIndex(v, -1) {
		setCookie := strings.EqualFold(v[m[2]:m[3]], "set-cookie")
		value := v[m[4]:m[5]]
		pairs := cookiePair.FindAllStringSubmatch(value, -1)
		if setCookie && len(pairs) > 1 {
			pairs = pairs[:1] // the rest are attributes: Path, Expires, …
		}
		long := false
		for _, p := range pairs {
			if utf8.RuneCountInString(p[1]) >= minCookieValue && !placeholder(p[1]) {
				long = true
			}
		}
		if !long {
			continue
		}
		end := m[4] + len(strings.TrimRight(value, " \t"))
		out = append(out, hit{start: m[0], end: end, fix: fixAuthHeader})
	}
	return out
}

func findTokenBaton(t *text) []hit {
	v := t.v
	if !strings.Contains(v, "bt_") {
		return nil
	}
	var out []hit
	for _, m := range tokenBaton.FindAllStringSubmatchIndex(v, -1) {
		start, end := m[2], m[3]
		for end > start && v[end-1] == '_' {
			end--
		}
		material := v[start+len("bt_") : end]
		material = material[strings.IndexByte(material, '_')+1:]
		if len(material) < 16 || !keyMaterial(material) {
			continue
		}
		out = append(out, hit{start: start, end: end, fix: fixTokenBaton})
	}
	return out
}

// keyMaterial reports whether the text after a bt_ prefix holds a digit or a
// capital letter, as Baton's base32 secrets do, so that a snake_case name
// such as bt_db_connection_settings is not a token.
func keyMaterial(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' {
			return true
		}
	}
	return false
}

func findPrivateKey(t *text) []hit {
	v := t.v
	if !strings.Contains(v, "PRIVATE KEY") {
		return nil
	}
	var out []hit
	for _, m := range privateKey.FindAllStringIndex(v, -1) {
		out = append(out, hit{start: m[0], end: m[1], fix: fixPrivateKey})
	}
	return out
}

func findJWT(t *text) []hit {
	v := t.v
	if !strings.Contains(v, ".") || !strings.Contains(v, "e") {
		return nil
	}
	var out []hit
	for _, m := range jwtRe.FindAllStringIndex(v, -1) {
		header := v[m[0]:m[1]]
		header = strings.TrimRight(header[:strings.IndexByte(header, '.')], "=")
		raw, err := base64.RawURLEncoding.DecodeString(header)
		if err != nil {
			continue
		}
		raw = bytes.TrimSpace(raw)
		if len(raw) == 0 || raw[0] != '{' || !json.Valid(raw) {
			continue
		}
		out = append(out, hit{start: m[0], end: m[1], fix: fixJWT})
	}
	return out
}
