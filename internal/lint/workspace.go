package lint

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"unicode/utf8"
)

// Queryer is what ForWorkspace reads through: store.Queryer's methods, so
// a caller passes the reader pool or a command's transaction (c.Q) as it
// is, and the package keeps to the standard library.
type Queryer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Rules are one workspace's lint at a ruleset version (slice 4 plan,
// sections 2 and 10; rulings 5 to 7; appendix D3): Baton's default rules as
// the ruleset's defaults version has them, then the workspace's own rules,
// with its allow entries letting a pattern pass one rule, never
// token-baton. A confidential rule's matches carry no text and a neutral
// fix, so its pattern never reaches a token.
type Rules struct {
	// Workspace is the workspace's id, 0 for Baton's defaults alone.
	Workspace int64
	// Version is its ruleset version (workspace.lint_version), which each
	// event records as its lint_ruleset_version; DefaultsVersion for
	// Baton's defaults alone.
	Version int64
	// Defaults is the version of Baton's default rules the ruleset
	// applies.
	Defaults int64

	own   []*rule
	allow []allowEntry
	// hosts are the host labels a host mark may name, and self the
	// writer's own (WithHosts).
	hosts map[string]bool
	self  string
}

// allowEntry is one pattern a rule lets pass.
type allowEntry struct {
	rule string
	re   *regexp.Regexp
}

// The fixes a workspace's rules suggest. None names a rule's pattern or
// copies the matched text (D3).
const (
	fixOwnRule      = "Remove or replace the matched text; this workspace's lint refuses it."
	fixConfidential = "Remove or replace the matched text."
	fixOwnEcho      = "Remove or replace the matched text, or attach the file."
)

// The kinds of a workspace rule's or allow entry's pattern.
const (
	KindLiteral = "literal"
	KindRE2     = "re2"
)

// TokenBaton is the default rule no allow entry covers.
const TokenBaton = "token-baton"

// Defaults returns Baton's default rules alone, at DefaultsVersion: what
// the instance stream's writes and a lint.check without a workspace run.
func Defaults() *Rules {
	return &Rules{Version: DefaultsVersion, Defaults: DefaultsVersion}
}

// ErrNoWorkspace is what ForWorkspace answers for a workspace id with no
// row.
var ErrNoWorkspace = errors.New("lint: no such workspace")

// ForWorkspace reads a workspace's rules at its ruleset version through q:
// the reader pool before the lock, or the command's transaction under it,
// where a write that was checked outside the lock checks again if the
// version moved (ruling 5). A workspace id of 0 or less reads Baton's
// defaults alone.
func ForWorkspace(ctx context.Context, q Queryer, ws int64) (*Rules, error) {
	if ws <= 0 {
		return Defaults(), nil
	}
	r := &Rules{Workspace: ws}
	err := q.QueryRowContext(ctx, `SELECT w.lint_version, COALESCE(s.defaults_version, ?) FROM workspace w
		LEFT JOIN lint_ruleset s ON s.workspace_id = w.id AND s.version = w.lint_version WHERE w.id = ?`, DefaultsVersion, ws).
		Scan(&r.Version, &r.Defaults)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoWorkspace
	}
	if err != nil {
		return nil, fmt.Errorf("lint: workspace %d's ruleset: %w", ws, err)
	}
	rows, err := q.QueryContext(ctx, `SELECT rule, kind, pattern, confidential FROM lint_rule
		WHERE workspace_id = ? AND state = 'active' ORDER BY rule`, ws)
	if err != nil {
		return nil, fmt.Errorf("lint: workspace %d's rules: %w", ws, err)
	}
	for rows.Next() {
		var id, kind, pattern string
		var confidential int64
		if err := rows.Scan(&id, &kind, &pattern, &confidential); err != nil {
			rows.Close()
			return nil, err
		}
		re, err := CompilePattern(kind, pattern)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("lint: workspace %d's rule %s: %w", ws, id, err)
		}
		r.own = append(r.own, ownRule(id, re, confidential != 0, len(rules)+len(r.own)))
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = q.QueryContext(ctx, `SELECT rule, kind, pattern FROM lint_allow
		WHERE workspace_id = ? AND state = 'active' ORDER BY id`, ws)
	if err != nil {
		return nil, fmt.Errorf("lint: workspace %d's allow entries: %w", ws, err)
	}
	defer rows.Close()
	for rows.Next() {
		var rule, kind, pattern string
		if err := rows.Scan(&rule, &kind, &pattern); err != nil {
			return nil, err
		}
		re, err := CompilePattern(kind, pattern)
		if err != nil {
			return nil, fmt.Errorf("lint: workspace %d's allow entry for %s: %w", ws, rule, err)
		}
		r.allow = append(r.allow, allowEntry{rule: rule, re: re})
	}
	return r, rows.Err()
}

// WithRule returns a copy of the rules with one more workspace rule, as
// lint_rule.add makes them, for a dry run.
func (r *Rules) WithRule(id, kind, pattern string, confidential bool) (*Rules, error) {
	re, err := CompilePattern(kind, pattern)
	if err != nil {
		return nil, err
	}
	out := *r
	out.own = append(append([]*rule(nil), r.own...), ownRule(id, re, confidential, len(rules)+len(r.own)))
	return &out, nil
}

func ownRule(id string, re *regexp.Regexp, confidential bool, order int) *rule {
	return &rule{id: id, order: order, since: 1, confidential: confidential, find: func(t *text) []hit {
		var out []hit
		for _, m := range re.FindAllStringIndex(t.v, -1) {
			if m[1] > m[0] {
				out = append(out, hit{start: m[0], end: m[1], fix: fixOwnRule})
			}
		}
		return out
	}}
}

// CompilePattern compiles a rule's or an allow entry's pattern: a literal,
// matched whatever its letters' case, or an RE2 expression. An expression
// that does not compile, or that matches the empty text, is refused, since
// it would match everywhere (422 lint_pattern_invalid).
func CompilePattern(kind, pattern string) (*regexp.Regexp, error) {
	if pattern == "" {
		return nil, errors.New("the pattern is empty")
	}
	var expr string
	switch kind {
	case KindLiteral:
		expr = "(?i)" + regexp.QuoteMeta(pattern)
	case KindRE2:
		expr = pattern
	default:
		return nil, fmt.Errorf("the kind %q is neither literal nor re2", kind)
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return nil, fmt.Errorf("the expression does not compile: %w", err)
	}
	if re.MatchString("") {
		return nil, errors.New("the expression matches the empty text, so it would match everywhere")
	}
	return re, nil
}

// PatternHash is a pattern's SHA-256, its first 12 hexadecimal digits:
// what events and acknowledgements name a pattern by, never its text
// (D3).
func PatternHash(pattern string) string {
	sum := sha256.Sum256([]byte(pattern))
	return hex.EncodeToString(sum[:])[:12]
}

// IsDefault reports whether id is one of Baton's default rules at any
// defaults version.
func IsDefault(id string) bool {
	for _, r := range rules {
		if r.id == id {
			return true
		}
	}
	return false
}

// IsSecret reports whether id is one of Baton's secret rules, whose match
// a refusal masks and no allow entry may cover: token-baton, private-key,
// jwt, url-credentials, auth-header, known-key-prefix and secret-entropy.
func IsSecret(id string) bool {
	for _, r := range rules {
		if r.id == id {
			return r.secret
		}
	}
	return false
}

// IsBuiltin reports whether id is one of Baton's own rules: a default
// text rule at any defaults version, or a picture rule.
func IsBuiltin(id string) bool {
	return IsDefault(id) || id == RuleImageLocation || id == RuleImageEmbedded
}

// DefaultRule is one of Baton's own rules, as a list shows it.
type DefaultRule struct {
	ID string
	// Since is the defaults version that added it.
	Since int64
	// Words say what it refuses.
	Words string
	// Picture marks a picture rule, which reads a picture's metadata at
	// upload and is in no ruleset version.
	Picture bool
}

// DefaultRules lists Baton's default rules at defaults version v, in
// appendix D1's order.
func DefaultRules(v int64) []DefaultRule {
	var out []DefaultRule
	for _, r := range rules {
		if r.runs(v) {
			out = append(out, DefaultRule{ID: r.id, Since: r.since, Words: words[r.id]})
		}
	}
	return out
}

// The picture rules (slice 4 plan, ruling 33): Baton's refusals of a
// picture's metadata, which an upload meets before any text rule
// (internal/decode reads the metadata; these are its rule ids). They are
// always on and in no ruleset version.
const (
	RuleImageLocation = "image-location"
	RuleImageEmbedded = "image-embedded"
)

// BuiltinRules lists every rule Baton itself holds at defaults version v,
// read only, as lint_rule.list gives them (R159): the default text rules,
// then the two picture rules, each with its words.
func BuiltinRules(v int64) []DefaultRule {
	out := DefaultRules(v)
	for _, id := range []string{RuleImageLocation, RuleImageEmbedded} {
		out = append(out, DefaultRule{ID: id, Since: 1, Words: words[id], Picture: true})
	}
	return out
}

// words are Baton's rules in words, as the Lint page lists them.
var words = map[string]string{
	"home-path":        "A path in a home directory",
	"abs-path":         "Any other absolute path",
	"file-url":         "A file: address",
	"user-name":        "An account name in a path or a prompt",
	"email":            "An email address",
	"url-credentials":  "A password inside an address",
	"auth-header":      "An authorization header’s value",
	"token-baton":      "A Baton token",
	"private-key":      "A private key block",
	"jwt":              "A signed web token",
	"secret-entropy":   "A string that looks like a secret",
	"known-key-prefix": "A key in a well-known service’s format",
	RuleImageLocation:  "A picture’s location, in its metadata",
	RuleImageEmbedded:  "A picture inside a picture’s metadata",
}

// Check runs the rules on every field, as the package's Check runs the
// defaults, and returns every match in the same order.
func (r *Rules) Check(fields []Field) []Match {
	var out []Match
	for _, f := range fields {
		out = append(out, checkField(f, r.defaults(), r)...)
	}
	return out
}

func (r *Rules) defaults() int64 {
	if r == nil || r.Defaults == 0 {
		return DefaultsVersion
	}
	return r.Defaults
}

// ownHits adds the workspace's own rules' hits to the default rules' hits
// on a field, then drops each hit whose start an allow entry for its rule
// matches. The
// own rules run on text, json and unclassed fields, never on identifiers or
// secrets (D2).
func (r *Rules) ownHits(f Field, hits []hit) []hit {
	if f.Class != Secret && f.Class != Identifier {
		t := &text{v: f.Value, defaults: r.defaults()}
		for _, o := range r.own {
			for _, h := range o.find(t) {
				h.rule = o
				hits = append(hits, h)
			}
		}
	}
	if len(r.allow) == 0 || len(hits) == 0 {
		return hits
	}
	spans := map[string]spanCover{}
	out := hits[:0]
	for _, h := range hits {
		// Secrets never pass (R209, BAT-55): an allow entry stored for a
		// secret rule stays stored and covers nothing.
		if (h.rule.id == TokenBaton && !guardOff("allow_not_token")) ||
			(h.rule.id != TokenBaton && h.rule.secret && !guardOff("lint_allow_secret")) {
			out = append(out, h)
			continue
		}
		cover, ok := spans[h.rule.id]
		if !ok {
			cover = r.allowSpans(h.rule.id, f.Value)
			spans[h.rule.id] = cover
		}
		if !cover.covers(h.start, h.end) {
			out = append(out, h)
		}
	}
	return out
}

// spanCover is the spans an allow entry's patterns match in a field.
type spanCover [][2]int

// covers reports whether an allowed span holds the match's start: the
// allowed text begins the match, as /home/app/ begins a path under it, or
// holds it whole.
func (c spanCover) covers(start, end int) bool {
	for _, s := range c {
		if s[0] <= start && start < s[1] {
			return true
		}
	}
	return false
}

func (r *Rules) allowSpans(rule, v string) spanCover {
	var out spanCover
	for _, a := range r.allow {
		if a.rule != rule {
			continue
		}
		for _, m := range a.re.FindAllStringIndex(v, -1) {
			out = append(out, [2]int{m[0], m[1]})
		}
	}
	return out
}

// echoes reports whether a suggested rewrite holds text one of the
// workspace's own rules matches, so it must not be copied back.
func (r *Rules) echoes(fix string) bool {
	if fix == "" || len(r.own) == 0 {
		return false
	}
	t := &text{v: fix, defaults: r.defaults()}
	for _, o := range r.own {
		if len(o.find(t)) > 0 {
			return true
		}
	}
	return false
}

// The windows CheckText reads a long line in (slice 4 plan, section 4).
const (
	textWindow  = 64 << 10
	textOverlap = 1 << 10
)

// CheckText lints a text read from rd as one field, giving each match its
// line, from 1, and its offsets in characters within that line (slice 4
// plan, section 4). A line is read up to 64 KB; a longer one is linted in
// 64 KB windows that overlap by 1 KB, so only a match longer than 1 KB
// across a window's edge can be missed. A line's ending (\n or \r\n) is not
// part of it.
func (r *Rules) CheckText(field string, rd io.Reader) ([]Match, error) {
	br := bufio.NewReaderSize(rd, textWindow)
	var out []Match
	for line := 1; ; line++ {
		lw := lineWindows{r: r, field: field, line: line}
		ended, eof := false, false
		for !ended {
			frag, err := br.ReadSlice('\n')
			switch {
			case err == nil:
				ended = true
			case errors.Is(err, bufio.ErrBufferFull):
			case errors.Is(err, io.EOF):
				ended, eof = true, true
			default:
				return out, err
			}
			if ended {
				frag = trimLineEnd(frag)
			}
			lw.buf = append(lw.buf, frag...)
			out = append(out, lw.lint(ended)...)
		}
		if eof {
			return out, nil
		}
	}
}

func trimLineEnd(b []byte) []byte {
	if n := len(b); n > 0 && b[n-1] == '\n' {
		b = b[:n-1]
		if n := len(b); n > 0 && b[n-1] == '\r' {
			b = b[:n-1]
		}
	}
	return b
}

// lineWindows lints one line in windows as its bytes arrive.
type lineWindows struct {
	r     *Rules
	field string
	line  int
	buf   []byte
	// before counts the line's characters before buf; carried counts
	// buf's first characters, which the previous window linted.
	before, carried int
}

// lint lints what the line holds once it passes a window or ends, and
// keeps each window's last 1 KB to start the next one.
func (lw *lineWindows) lint(ended bool) []Match {
	var out []Match
	for len(lw.buf) > textWindow || (ended && len(lw.buf) > 0) {
		cut := len(lw.buf)
		if cut > textWindow {
			cut = textWindow
			for cut > 0 && !utf8.RuneStart(lw.buf[cut]) {
				cut--
			}
			if cut == 0 { // no character starts in the window: not UTF-8
				cut = textWindow
			}
		}
		for _, m := range checkField(Field{Name: lw.field, Value: string(lw.buf[:cut]), Class: Text}, lw.r.defaults(), lw.r) {
			if m.End <= lw.carried {
				continue // the previous window reported it
			}
			m.Line = lw.line
			m.Start += lw.before
			m.End += lw.before
			out = append(out, m)
		}
		if cut == len(lw.buf) {
			lw.buf = nil
			break
		}
		keep := cut - textOverlap
		for keep > 0 && !utf8.RuneStart(lw.buf[keep]) {
			keep--
		}
		lw.before += utf8.RuneCount(lw.buf[:keep])
		lw.carried = utf8.RuneCount(lw.buf[keep:cut])
		lw.buf = append([]byte(nil), lw.buf[keep:]...)
	}
	return out
}
