package lint

import (
	"regexp"
	"strings"
)

// knownKeyFormats are the published access-key formats known-key-prefix
// refuses (appendix D1; slice 4 plan, ruling 7): each a fixed prefix and
// key material of a published length, as cloud, code-hosting, package,
// payment, mail, chat and model services issue them. The list is compiled
// into each release and never fetched. Each entry is a format, never a
// product's name: a name in prose matches none of them.
var knownKeyFormats = []string{
	`(?:AKIA|ASIA)[0-9A-Z]{16}`,                // a cloud access key id: four capitals, then 16 capitals or digits
	`AIza[0-9A-Za-z_-]{35}`,                    // a cloud API key: AIza and 35 base64url characters
	`gh[pousr]_[A-Za-z0-9]{36}`,                // a code host's token: gh, a kind letter, _ and 36 letters or digits
	`github_pat_[A-Za-z0-9_]{82}`,              // a code host's fine-grained token
	`glpat-[A-Za-z0-9_-]{20}`,                  // a code host's personal token
	`npm_[A-Za-z0-9]{36}`,                      // a package registry's token
	`(?:sk|rk)_live_[A-Za-z0-9]{24,}`,          // a payment service's live secret or restricted key
	`SG\.[A-Za-z0-9_-]{22}\.[A-Za-z0-9_-]{43}`, // a mail service's API key
	`xox[abposr]-[A-Za-z0-9-]{10,}`,            // a chat service's token
	`sk-(?:ant|proj)-[A-Za-z0-9_-]{32,}`,       // a model service's API key
	`hf_[A-Za-z0-9]{34}`,                       // a model hub's token
	`dop_v1_[a-f0-9]{64}`,                      // a cloud's personal token
	`shpat_[a-fA-F0-9]{32}`,                    // a commerce service's admin token
}

// knownKey matches any of the formats as a word: not preceded by a letter,
// digit or _ (group 1 is the key).
var knownKey = regexp.MustCompile(`(?:^|[^A-Za-z0-9_])(` + strings.Join(knownKeyFormats, "|") + `)`)

const fixKnownKey = "Remove the key; name the variable or vault entry that holds it."

// findKnownKey reports each published access-key format in the text.
func findKnownKey(t *text) []hit {
	var out []hit
	for _, m := range knownKey.FindAllStringSubmatchIndex(t.v, -1) {
		out = append(out, hit{start: m[2], end: m[3], fix: fixKnownKey})
	}
	return out
}
