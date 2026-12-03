//go:build guardtest

package lint

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// guards lists every guard of the lint that a test build may switch off,
// with what removing it means. guardcases.txt names the test that fails
// without each one.
//
// The lint keeps its own switch rather than importing internal/guard, because
// it is a leaf that depends on the standard library alone (plan section 12).
// The switch works as internal/guard's does: the guardtest tag and
// BATON_GUARD_OFF. Other packages' guard names in the variable are ignored
// here, since this code is linked into their test binaries too; the lint's
// own test binary refuses a name the lint does not declare (TestMain).
var guards = map[string]string{
	// Host marks (R209, BAT-29).
	"lint_host_mark":    "a path in a host mark whose host is accepted is still refused by the path rules",
	"lint_mark_rewrite": "a marked home path is stored with its account name",
	"lint_home_one_fix": "a home path's account name is listed as its own user-name match beside its home-path match",
	"lint_allow_secret": "an allow entry for a secret rule other than token-baton lets its match pass",
	"lint_mark_alone":   "a mark holding more than one path, such as a sentence with two paths, lets every path in it pass",
	"lint_mark_code":    "a mark in a code span or code block, which a reader sees as code, is a mark: stored, listed and let past the path rules",
	"lint_mark_escaped": "a mark whose [ is escaped by a backslash, which a reader sees as text, is a mark: stored, listed and let past the path rules",
	"lint_home_overlap": "c:/Users/NAME/x is two home paths, itself and /Users/NAME/x inside it, each with its own fix",
	// One per default rule (appendix D1).
	"lint_home_path":        "the home-path rule finds nothing",
	"lint_abs_path":         "the abs-path rule finds nothing",
	"lint_file_url":         "the file-url rule finds nothing",
	"lint_user_name":        "the user-name rule finds nothing",
	"lint_email":            "the email rule finds nothing",
	"lint_url_credentials":  "the url-credentials rule finds nothing",
	"lint_auth_header":      "the auth-header rule finds nothing",
	"lint_token_baton":      "the token-baton rule finds nothing",
	"lint_private_key":      "the private-key rule finds nothing",
	"lint_jwt":              "the jwt rule finds nothing",
	"lint_secret_entropy":   "the secret-entropy rule finds nothing",
	"lint_known_key_prefix": "the known-key-prefix rule finds nothing",

	// How the rules read text.
	"lint_json_escaped":         "paths written with JSON-escaped separators (\\/ and \\\\) are not recognised",
	"lint_path_boundary":        "a well-known root inside a URL or a relative path counts as an absolute path",
	"lint_universal_paths":      "/dev/null, /bin/sh, /usr/bin/env and the like count as local paths",
	"lint_reserved_domains":     "addresses at reserved example domains count as email addresses",
	"lint_placeholders":         "a placeholder such as $TOKEN or **** counts as a credential",
	"lint_keyword_near":         "secret-entropy needs no keyword within 20 characters",
	"lint_hex_passes":           "secret-entropy treats revisions and hashes (hexadecimal) as secrets",
	"lint_words":                "secret-entropy treats identifiers and paths made of words as secrets",
	"lint_one_match_per_secret": "secret-entropy reports a token that a more specific rule already names",

	// Which fields are linted, and by which rules (appendix D2).
	"lint_identifier_rules": "identifier fields skip every rule, the token and email rules included",
	"lint_other_classes":    "a field of class json, or of no class, is not linted",
	"lint_secret_exempt":    "secret fields are linted like text",

	// What a refusal carries (appendix D4).
	"lint_char_offsets": "offsets are in bytes, not characters",
	"lint_mask":         "token matches carry their text unmasked",
	"lint_echo_mask":    "a path or address match that contains a token carries it unmasked",
	"lint_fix_echo":     "a suggested rewrite may copy a token from the text",
	"lint_cap":          "a refusal lists every match, not the first 20",
	"lint_counts_all":   "the counts per rule cover only the matches listed",

	// A workspace's rules and allow entries (appendix D3; slice 4 plan,
	// section 4).
	"lint_confidential": "a confidential rule's match, or a match holding one, carries its text and the rule's own fix",
	"allow_not_token":   "an allow entry for token-baton lets a Baton token pass",
}

var guardsOff = func() map[string]bool {
	off := map[string]bool{}
	for _, name := range strings.Split(os.Getenv("BATON_GUARD_OFF"), ",") {
		if name = strings.TrimSpace(name); name != "" {
			off[name] = true
		}
	}
	return off
}()

// guardOff reports whether BATON_GUARD_OFF names the guard. A name the code
// asks about but never declared is a bug in this package.
func guardOff(name string) bool {
	if _, ok := guards[name]; !ok {
		panic(fmt.Sprintf("lint.guardOff: unknown guard %q", name))
	}
	return guardsOff[name]
}

// checkGuardEnv reports a BATON_GUARD_OFF entry that names no guard of the
// lint: a misspelt case, or a case run against the wrong package's test
// binary, would otherwise pass with every guard on. The message holds the
// words scripts/guard-check.sh looks for.
func checkGuardEnv() error {
	var unknown []string
	for n := range guardsOff {
		if _, ok := guards[n]; !ok {
			unknown = append(unknown, n)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	return fmt.Errorf("BATON_GUARD_OFF names guards this binary does not declare: %s", strings.Join(unknown, ", "))
}
