package lint

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// secret-entropy (appendix D1): a string of 32 or more characters above an
// entropy threshold, within 20 characters of one of the keywords below.
//
// Entropy alone cannot tell a secret from an identifier: a repository path
// or a long CamelCase name near "auth" or "session" scores about as high as
// a random base32 string of the same length. So a candidate must also be
// mostly made of something other than words, and revisions and hashes
// (hexadecimal) always pass, as D1's "Passes" column asks. Measured while
// building the rule with random strings of 32 characters in base64, base32,
// lowercase and uppercase alphabets with digits: fewer than 1 in 200 is
// missed (none at 64 characters), while identifiers such as
// internal/auth/session_v2/token_store_test pass.
const (
	minSecretChars = 32
	keywordWindow  = 20  // characters between a keyword and the candidate
	minEntropy     = 3.5 // bits per character
	maxWordShare   = 0.5 // of a candidate's letters, in word-shaped pieces
)

var (
	// A run of base64, base64url or hex characters, with its padding.
	secretCandidate = regexp.MustCompile(`[A-Za-z0-9+/_-]{32,}={0,2}`)
	secretKeyword   = regexp.MustCompile(`(?i)key|token|secret|password|passwd|pwd|apikey|bearer|authorization|auth|cookie|session|credential`)
)

func findSecretEntropy(t *text) []hit {
	v := t.v
	if len(v) < minSecretChars {
		return nil
	}
	cands := secretCandidate.FindAllStringIndex(v, -1)
	if len(cands) == 0 {
		return nil
	}
	keywords := secretKeyword.FindAllStringIndex(v, -1)
	if len(keywords) == 0 && !guardOff("lint_keyword_near") {
		return nil
	}
	var named spanIndex
	if !guardOff("lint_one_match_per_secret") {
		named = newSpanIndex(hitSpans(namedSecrets(t)))
	}
	var out []hit
	for _, c := range cands {
		if !guardOff("lint_keyword_near") && !keywordNear(v, keywords, c[0], c[1]) {
			continue
		}
		if named.overlaps(c[0], c[1]) {
			continue // a more specific rule already names this secret
		}
		if !secretLike(v[c[0]:c[1]]) {
			continue
		}
		out = append(out, hit{start: c[0], end: c[1], fix: fixSecret})
	}
	return out
}

// namedSecrets are the secrets the structured token rules find: a refusal
// names each secret once, by its most specific rule. The finders run
// whether or not their guards are on, so switching one off never makes
// secret-entropy report in its place.
func namedSecrets(t *text) []hit {
	var out []hit
	for _, find := range []func(*text) []hit{findTokenBaton, findJWT, findAuthHeader, findURLCredentials} {
		out = append(out, find(t)...)
	}
	if t.defaults >= 2 {
		out = append(out, findKnownKey(t)...)
	}
	return out
}

// keywordNear reports whether a keyword lies within keywordWindow characters
// of v[start:end], or inside it. keywords are in order and do not overlap,
// so only the last one starting before end and the first one after it can
// be nearest.
func keywordNear(v string, keywords [][]int, start, end int) bool {
	k := sort.Search(len(keywords), func(i int) bool { return keywords[i][0] >= end })
	if k < len(keywords) && withinWindow(v[end:keywords[k][0]]) {
		return true
	}
	if k > 0 {
		before := keywords[k-1]
		if before[1] > start {
			return true // it overlaps the candidate
		}
		return withinWindow(v[before[1]:start])
	}
	return false
}

// withinWindow reports whether gap is at most keywordWindow characters,
// without counting a gap that is plainly longer.
func withinWindow(gap string) bool {
	if len(gap) > keywordWindow*utf8.UTFMax {
		return false
	}
	return utf8.RuneCountInString(gap) <= keywordWindow
}

// secretLike reports whether a candidate reads as key material: long enough,
// letters and digits both, not hexadecimal, above the entropy threshold, and
// not made of words.
func secretLike(s string) bool {
	if utf8.RuneCountInString(s) < minSecretChars {
		return false
	}
	letters, digits, hex := 0, 0, true
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case unicode.IsLetter(r):
			letters++
			if !strings.ContainsRune("abcdefABCDEF", r) {
				hex = false
			}
		}
	}
	if letters == 0 || digits == 0 {
		return false
	}
	if hex && !guardOff("lint_hex_passes") {
		return false // a revision, a hash or a UUID
	}
	if entropy(s) < minEntropy {
		return false
	}
	if !guardOff("lint_words") && wordShare(s) >= maxWordShare {
		return false
	}
	return true
}

// entropy is the Shannon entropy of s, in bits per character.
func entropy(s string) float64 {
	counts := map[rune]int{}
	n := 0
	for _, r := range s {
		counts[r]++
		n++
	}
	h := 0.0
	for _, k := range counts {
		p := float64(k) / float64(n)
		h -= p * math.Log2(p)
	}
	return h
}

// wordShare is the share of s's letters that sit in word-shaped pieces. s is
// cut into pieces of letters at every other character and at each change
// from lower to upper case ("TokenStore" gives Token and Store, "HTTPServer"
// gives HTTP and Server). A piece is word-shaped when it has three or more
// letters and at least three quarters of its adjacent letter pairs are among
// the commonest in English text. Words almost always are; runs of random
// characters rarely are.
func wordShare(s string) float64 {
	r := []rune(s)
	letters, inWords := 0, 0
	start := -1
	flush := func(end int) {
		if start >= 0 && wordShaped(r[start:end]) {
			inWords += end - start
		}
		start = -1
	}
	for i, c := range r {
		if !unicode.IsLetter(c) {
			flush(i)
			continue
		}
		letters++
		switch {
		case start < 0:
			start = i
		case unicode.IsLower(r[i-1]) && unicode.IsUpper(c),
			unicode.IsUpper(r[i-1]) && unicode.IsUpper(c) && i+1 < len(r) && unicode.IsLower(r[i+1]):
			flush(i)
			start = i
		}
	}
	flush(len(r))
	if letters == 0 {
		return 0
	}
	return float64(inWords) / float64(letters)
}

func wordShaped(piece []rune) bool {
	if len(piece) < 3 {
		return false
	}
	common := 0
	for i := 0; i+1 < len(piece); i++ {
		a, b := unicode.ToLower(piece[i]), unicode.ToLower(piece[i+1])
		if a < 'a' || a > 'z' || b < 'a' || b > 'z' {
			continue
		}
		if commonBigram[(a-'a')*26+(b-'a')] {
			common++
		}
	}
	return 4*common >= 3*(len(piece)-1)
}

// commonBigrams are the 200 commonest letter pairs in English text, most
// common first.
const commonBigrams = "th he in er an re on at en nd ti es or te of ed is it al ar st to nt ng se " +
	"ha as ou io le ve co me de hi ri ro ic ne ea ra ce li ch ll be ma si om ur " +
	"ca el ta la ns di fo ho pe ec pr no ct us ac ot il tr ly nc et ut ss so rs " +
	"un lo wa ge ie wh ee wi em ad ol rt po we na ul ni ts mo ow pa im mi ai sh " +
	"ir su id os iv ia am fi ci vi pl ig tu ev ld ry mp fe bl ab gh ty op wo sa " +
	"ay ex ke fr oo av ag if ap gr od bo sp rd do uc bu ei ov by rm ep tt oc fa " +
	"ef cu rn sc gi da yo cr cl du ga qu ue ff ba ey ls va um pp ua up lu go ht " +
	"ru ug ds lt pi rc rr eg au ck ew mu br bi pt ak pu ui rg ib tl ny ki rk ys"

var commonBigram = func() (set [26 * 26]bool) {
	for _, b := range strings.Fields(commonBigrams) {
		set[rune(b[0]-'a')*26+rune(b[1]-'a')] = true
	}
	return set
}()
