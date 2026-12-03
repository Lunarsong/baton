package lint

import (
	"sort"
	"strings"
)

// rule is one default rule of appendix D1.
type rule struct {
	id    string // the rule id a refusal and the security-event stream name
	guard string // the guard that switches it off in a guardtest build
	order int    // its place in the table: ties at one offset sort by it
	// secret marks a token rule: its match is masked in a refusal (D4).
	secret bool
	// identifier marks the token and email rules, which also run on
	// identifier fields (D2).
	identifier bool
	// since is the defaults version that added the rule: a ruleset whose
	// defaults are older runs without it.
	since int64
	// confidential marks a workspace's confidential rule: its matches
	// carry no text and a neutral fix (D3).
	confidential bool
	find         func(t *text) []hit
}

// text is one field's value as the rules read it. Work that several rules
// share, such as finding home paths, is done once per field.
type text struct {
	v     string
	homes []homeHit
	homed bool
	// defaults is the defaults version the field is linted at.
	defaults int64
}

func (t *text) homePaths() []homeHit {
	if !t.homed {
		t.homes, t.homed = homePaths(t.v), true
	}
	return t.homes
}

// rules is the default rule set, in appendix D1's order. Defaults version
// 1 is every rule but known-key-prefix, which version 2 adds (ruling 7).
var rules = []*rule{
	{id: "home-path", guard: "lint_home_path", find: findHomePath},
	{id: "abs-path", guard: "lint_abs_path", find: findAbsPath},
	{id: "file-url", guard: "lint_file_url", find: findFileURL},
	{id: "user-name", guard: "lint_user_name", find: findUserName},
	{id: "email", guard: "lint_email", identifier: true, find: findEmail},
	{id: "url-credentials", guard: "lint_url_credentials", secret: true, identifier: true, find: findURLCredentials},
	{id: "auth-header", guard: "lint_auth_header", secret: true, identifier: true, find: findAuthHeader},
	{id: "token-baton", guard: "lint_token_baton", secret: true, identifier: true, find: findTokenBaton},
	{id: "private-key", guard: "lint_private_key", secret: true, identifier: true, find: findPrivateKey},
	{id: "jwt", guard: "lint_jwt", secret: true, identifier: true, find: findJWT},
	{id: "known-key-prefix", guard: "lint_known_key_prefix", secret: true, identifier: true, since: 2, find: findKnownKey},
	{id: "secret-entropy", guard: "lint_secret_entropy", secret: true, identifier: true, find: findSecretEntropy},
}

// identifierRules are the rules an identifier field runs: the token and
// email rules (D2).
var identifierRules []*rule

// allRules is rules, for the finders that call other rules (echoSafe); set
// in init, since naming rules there would make its initialiser refer to
// itself.
var allRules []*rule

func init() {
	allRules = rules
	for i, r := range rules {
		r.order = i
		if r.since == 0 {
			r.since = 1
		}
		if r.identifier {
			identifierRules = append(identifierRules, r)
		}
	}
}

// runs reports whether the rule runs at defaults version v.
func (r *rule) runs(v int64) bool { return r.since <= v }

// The suggested rewrites. They never copy text from the field, except the
// rest of a home path after its account name, and only when that rest
// matches no rule itself (echoSafe), and a path into its marked form when no
// secret rule matches it (marks.go).
const (
	fixHome        = "Write ~/ or $HOME in place of the home folder, or attach the file."
	fixHomeWin     = "Write %USERPROFILE% in place of the home folder, or attach the file."
	fixHomeRest    = "Write %s, from the home folder, or attach the file."
	fixHomeOther   = "Remove the account name from the path, or attach the file."
	fixAbsPath     = "Use a repository-relative path, or attach the file."
	fixFileURL     = "Use a repository-relative path or a web URL, or attach the file."
	fixUserHome    = "Remove the account name: write ~/ or $HOME for the home directory."
	fixUserHomeWin = "Remove the account name: write %USERPROFILE% for the home folder."
	fixUserPrompt  = "Remove the user@host prompt from the pasted text; keep the command."
	fixEmail       = "Remove the address; name the person by their handle, or use an example.com address."
	fixURLCreds    = "Remove the password from the URL; supply it through the environment."
	fixAuthHeader  = "Remove the header's value; write <token> in its place."
	fixTokenBaton  = "Remove the Baton token; refer to the credential by its id or label."
	fixPrivateKey  = "Remove the private key block; never paste key material."
	fixJWT         = "Remove the token; describe its claims instead."
	fixSecret      = "Remove the secret; name the variable or vault entry that holds it."
)

// trimEnd drops the punctuation that ends a sentence, closes a bracket or
// ends a shell prompt ("$", "#") from the end of v[start:end], never going
// below min.
func trimEnd(v string, start, end, min int) int {
	for end > min && end > start && strings.IndexByte(".,:;!?)]}'\\#$", v[end-1]) >= 0 {
		end--
	}
	return end
}

// placeholder reports whether a credential value is a stand-in rather than a
// secret: a variable reference ($TOKEN, ${TOKEN}, %TOKEN%, {{token}},
// $(command)) or a run of mask characters (****, xxxx, ..., …).
func placeholder(v string) bool {
	if guardOff("lint_placeholders") {
		return false
	}
	switch {
	case strings.HasPrefix(v, "$"):
		return true
	case strings.HasPrefix(v, "{{") && strings.HasSuffix(v, "}}"):
		return true
	case len(v) > 2 && strings.HasPrefix(v, "%") && strings.HasSuffix(v, "%"):
		return true
	}
	return strings.Trim(v, "*xX.…•-_") == ""
}

// containsFold reports whether s contains sub, ignoring ASCII case. sub is
// lowercase ASCII. It lets a rule skip its regexp when the literal the
// regexp needs is absent, which is most of the time.
func containsFold(s, sub string) bool {
	n := len(sub)
	for i := 0; i+n <= len(s); i++ {
		if s[i]|0x20 != sub[0] {
			continue
		}
		j := 1
		for j < n && s[i+j]|0x20 == sub[j] {
			j++
		}
		if j == n {
			return true
		}
	}
	return false
}

// wordLike reports whether a value is lowercase words joined by - or _, such
// as "followed" or "your-token-here": prose or a placeholder, never a token.
func wordLike(v string) bool {
	for i := 0; i < len(v); i++ {
		c := v[i]
		if !(c >= 'a' && c <= 'z' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// spanIndex answers "does any of these spans overlap [start, end)?" in
// logarithmic time, so that a field with thousands of matches is still
// linted in time linear in its length.
type spanIndex struct {
	starts  []int // sorted
	maxEnds []int // maxEnds[i] is the largest end among the first i+1 spans
}

func newSpanIndex(spans [][2]int) spanIndex {
	sort.Slice(spans, func(i, j int) bool { return spans[i][0] < spans[j][0] })
	x := spanIndex{starts: make([]int, len(spans)), maxEnds: make([]int, len(spans))}
	maxEnd := -1
	for i, s := range spans {
		x.starts[i] = s[0]
		maxEnd = max(maxEnd, s[1])
		x.maxEnds[i] = maxEnd
	}
	return x
}

func (x spanIndex) overlaps(start, end int) bool {
	k := sort.SearchInts(x.starts, end) // the spans that start before end
	return k > 0 && x.maxEnds[k-1] > start
}

func hitSpans(hits []hit) [][2]int {
	out := make([][2]int, len(hits))
	for i, h := range hits {
		out[i] = [2]int{h.start, h.end}
	}
	return out
}
