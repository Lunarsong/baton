package lint

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// A host mark (R209, BAT-29) is a path a reader needs, written as a
// markdown link whose target names the host the path is on:
// [C:\Dev\tools\clean-captures.ps1](host:win-1). In a field that takes
// marks (Field.Marks: an entry's body), the path rules do not run on the
// path of a mark whose host the rules accept (WithHosts): home-path,
// abs-path, file-url, and user-name's account name in a home path. Every
// other rule does, the secret rules first among them.
var hostMark = regexp.MustCompile(`\[([^\[\]\n]{1,1000})\]\(host:([A-Za-z0-9][A-Za-z0-9._-]{0,39})\)`)

// hostTarget is what every mark holds, for a cheap test before the regexp.
const hostTarget = "](host:"

// Mark is one host mark in a text, in byte offsets: the whole mark, and
// its path.
type Mark struct {
	Path, Host         string
	Start, End         int
	PathStart, PathEnd int
}

// Marks returns every host mark in v outside its code, in order. code is
// the byte ranges of v's code spans and code blocks (mdref.Code), where
// the web draws a mark as code text: a mark starting there is not one.
// Nor is a mark whose "[" is escaped by a backslash, \[PATH](host:LABEL),
// which the web draws as the text typed; \\[PATH](host:LABEL) is one, its
// backslash escaped.
func Marks(v string, code [][2]int) []Mark {
	if !strings.Contains(v, hostTarget) {
		return nil
	}
	var out []Mark
	for _, m := range hostMark.FindAllStringSubmatchIndex(v, -1) {
		if inCode(code, m[0]) && !guardOff("lint_mark_code") {
			continue
		}
		if escaped(v, m[0]) && !guardOff("lint_mark_escaped") {
			continue
		}
		out = append(out, Mark{Path: v[m[2]:m[3]], Host: v[m[4]:m[5]], Start: m[0], End: m[1], PathStart: m[2], PathEnd: m[3]})
	}
	return out
}

// escaped reports whether the character at offset i is escaped: an odd
// run of backslashes stands before it.
func escaped(v string, i int) bool {
	n := 0
	for j := i - 1; j >= 0 && v[j] == '\\'; j-- {
		n++
	}
	return n%2 == 1
}

// inCode reports whether offset i is inside one of the code ranges.
func inCode(code [][2]int, i int) bool {
	for _, r := range code {
		if r[0] <= i && i < r[1] {
			return true
		}
	}
	return false
}

// pathRules are the rules a mark stops: the path rules.
var pathRules = map[string]bool{"home-path": true, "abs-path": true, "file-url": true, "user-name": true}

// isPath reports whether a hit is a path rule's: home-path, abs-path,
// file-url, or user-name's account name in a home path (not a pasted
// prompt's user name).
func (h hit) isPath() bool {
	if h.rule.id == "user-name" {
		return h.homeName
	}
	return pathRules[h.rule.id]
}

// IsPathRule reports whether id is one of the rules a host mark stops.
func IsPathRule(id string) bool { return pathRules[id] }

// WithHosts returns a copy of the rules that accepts a host mark naming
// one of hosts, the workspace's live connections' host labels, or self,
// the writer's own connection's host label (an agent's), which is always
// accepted. A path rule's fix then offers the marked form with self, or
// with LABEL for a person to choose one.
func (r *Rules) WithHosts(hosts []string, self string) *Rules {
	c := *r
	c.hosts = map[string]bool{}
	for _, h := range hosts {
		c.hosts[h] = true
	}
	if self != "" {
		c.hosts[self] = true
	}
	c.self = self
	return &c
}

// Accepts reports whether a host mark may name host.
func (r *Rules) Accepts(host string) bool { return r != nil && r.hosts[host] }

// markHits drops the path rules' hits inside an accepted mark that holds
// one path alone, and gives every other path rule's hit the fix of a field
// that takes marks. A home
// path's account name is not listed beside its home-path match: the one
// fix covers both, so a refusal names every path within its size.
func markHits(f Field, hits []hit, ws *Rules) []hit {
	marks := Marks(f.Value, f.Code)
	homes := homePaths(f.Value)
	var homeHits [][2]int
	for _, h := range hits {
		if h.rule.id == "home-path" {
			homeHits = append(homeHits, [2]int{h.start, h.end})
		}
	}
	alone := map[int]bool{}
	for _, m := range marks {
		alone[m.Start] = holdsOnePath(f.Value, m, hits) || guardOff("lint_mark_alone")
	}
	out := hits[:0]
	for _, h := range hits {
		if !h.isPath() {
			out = append(out, h)
			continue
		}
		if h.rule.id == "user-name" && within(homeHits, h.start, h.end) && !guardOff("lint_home_one_fix") {
			continue
		}
		m := markHolding(marks, h.start, h.end)
		switch {
		case m == nil:
			h.fix = markFix(f.Value, h, homes, ws)
		case !ws.Accepts(m.Host) || guardOff("lint_host_mark"):
			h.fix = unknownHostFix(m, ws)
		case alone[m.Start]:
			continue
		default:
			h.fix = fmt.Sprintf(fixMarkAlone, "["+shownPath(f.Value[h.start:h.end])+"](host:"+m.Host+")")
		}
		out = append(out, h)
	}
	return out
}

// maxMarkChars bounds the text of a mark that holds one path.
const maxMarkChars = 400

// holdsOnePath reports whether a mark holds one path: its text, alone or
// inside one pair of quotes, is at most maxMarkChars characters on one line
// (hostMark reads no line break), starts with a path one of the path rules
// finds (home-path, abs-path or file-url), and holds no other path start
// after that match. So a path with spaces, C:\Program Files\tool\run.exe,
// is one path, though the path rules end its match at the space.
func holdsOnePath(v string, m Mark, hits []hit) bool {
	start, end := m.PathStart, m.PathEnd
	if q := v[start]; end-start > 2 && (q == '"' || q == '\'') && v[end-1] == q {
		start, end = start+1, end-1
	}
	if utf8.RuneCountInString(v[start:end]) > maxMarkChars {
		return false
	}
	var paths []hit
	firstEnd := -1
	for _, h := range hits {
		if h.rule.id == "user-name" || !h.isPath() || h.start < start || h.start >= end {
			continue
		}
		if paths = append(paths, h); h.start == start && h.end > firstEnd {
			firstEnd = h.end
		}
	}
	// A match reading past the mark's text, such as a file URL's through
	// "](host:", is not its path.
	if firstEnd < 0 || firstEnd > end {
		return false
	}
	for _, h := range paths {
		if h.start >= firstEnd {
			return false
		}
	}
	return true
}

// within reports whether one of spans holds the span.
func within(spans [][2]int, start, end int) bool {
	for _, s := range spans {
		if s[0] <= start && end <= s[1] {
			return true
		}
	}
	return false
}

// markHolding is the mark whose path holds the span, or nil.
func markHolding(marks []Mark, start, end int) *Mark {
	for i := range marks {
		if marks[i].PathStart <= start && end <= marks[i].PathEnd {
			return &marks[i]
		}
	}
	return nil
}

// The fixes of a path rule in a field that takes marks.
const (
	fixMarkSelf    = "Mark it as a path on its host: %s."
	fixMarkChoose  = "Mark it as a path on one of this workspace's hosts: %s."
	fixMarkHome    = " Its account name is stored as %s."
	fixMarkAttach  = " Or attach the file."
	fixMarkAnyHost = " Or, where the same path works on every host, write %s."
	fixMarkName    = "Mark the path on its host, and the account name is stored as %s; or write %s for the home folder."
	fixHostSelf    = "host:%s is not one of this workspace's hosts: mark the path with your own, host:%s."
	fixHostChoose  = "host:%s is not one of this workspace's hosts: name one of the hosts the refusal lists."
	fixHostUnsafe  = "The mark names no host of this workspace: name one of the hosts the refusal lists."
	fixMarkAlone   = "Mark the path alone: %s."
)

// maxMarkedChars bounds the path a fix copies into its marked form.
const maxMarkedChars = 160

// markFix is a path rule's fix in a field that takes marks: the marked
// form, with the writer's own host label or LABEL for a person to choose;
// for a home path the variable its account name is stored as, and its
// portable form, a suggestion.
func markFix(v string, h hit, homes []homeHit, ws *Rules) string {
	if h.rule.id == "user-name" {
		for _, hp := range homes {
			if hp.nameStart == h.start {
				if home := homeVar(v[hp.start:hp.end]); home != "" {
					return fmt.Sprintf(fixMarkName, home, home)
				}
			}
		}
		return h.fix
	}
	if h.rule.id == "file-url" {
		return h.fix
	}
	p := v[h.start:h.end]
	host, form := "LABEL", fixMarkChoose
	if ws != nil && ws.self != "" {
		host, form = ws.self, fixMarkSelf
	}
	fix := fmt.Sprintf(form, "["+shownPath(p)+"](host:"+host+")")
	if h.rule.id != "home-path" {
		return fix + fixMarkAttach
	}
	if home := homeVar(p); home != "" {
		fix += fmt.Sprintf(fixMarkHome, home)
	}
	if portable := portableForm(p); portable != "" {
		fix += fmt.Sprintf(fixMarkAnyHost, portable)
	}
	return fix
}

// shownPath is a path as a fix copies it into its marked form: PATH when
// it is long or holds a secret.
func shownPath(p string) string {
	if utf8.RuneCountInString(p) <= maxMarkedChars && secretSafe(p) && !guardOff("lint_fix_echo") {
		return p
	}
	return "PATH"
}

// unknownHostFix is the fix of a path in a mark whose host is not one of
// the workspace's.
func unknownHostFix(m *Mark, ws *Rules) string {
	if !secretSafe(m.Host) {
		return fixHostUnsafe
	}
	if ws != nil && ws.self != "" {
		return fmt.Sprintf(fixHostSelf, m.Host, ws.self)
	}
	return fmt.Sprintf(fixHostChoose, m.Host)
}

// secretSafe reports whether text may be copied into a fix: no secret
// rule matches it.
func secretSafe(s string) bool {
	t := &text{v: s, defaults: DefaultsVersion}
	for _, r := range allRules {
		if r.secret && len(r.find(t)) > 0 {
			return false
		}
	}
	return true
}

// The home folder's variables, in the host's own form.
const (
	HomeWindows = "%USERPROFILE%"
	HomeUnix    = "$HOME"
)

// homeVar is the variable for the home folder a home path starts in:
// %USERPROFILE% for C:\Users\NAME, $HOME for /Users/NAME, /home/NAME and
// ~NAME/; empty for a Windows home seen from WSL, which has neither.
func homeVar(p string) string {
	switch {
	case len(p) > 1 && p[1] == ':':
		return HomeWindows
	case strings.HasPrefix(p, "/mnt/"):
		return ""
	case strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\/`) || strings.HasPrefix(p, "~"):
		return HomeUnix
	}
	return ""
}

// rewriteHome writes each home path in p, wherever it stands, from its
// home variable: C:\Users\sam\x and c:/Users/sam/x become %USERPROFILE%\x
// and %USERPROFILE%/x, /Users/sam/x and /home/sam/x become $HOME/x. A WSL
// /mnt/c/Users/sam/x has no variable and stays. It returns the first
// variable written, empty when it wrote none.
func rewriteHome(p string) (string, string) {
	homes := homePaths(p)
	sort.Slice(homes, func(i, j int) bool { return homes[i].start < homes[j].start })
	var b strings.Builder
	first, last, covered := "", 0, 0
	for _, h := range homes {
		home := homeVar(p[h.start:])
		if h.start < covered {
			continue
		}
		if covered = h.end; home == "" {
			continue
		}
		b.WriteString(p[last:h.start] + home)
		last = h.nameEnd
		if first == "" {
			first = home
		}
	}
	return b.String() + p[last:], first
}

// portableForm is a home path written from its home variable, when the
// rest of it is safe to copy into a fix; empty otherwise.
func portableForm(p string) string {
	homes := homePaths(p)
	if len(homes) == 0 {
		return ""
	}
	return portableOf(p, homes[0])
}

// StoredMark is one marked path as an entry stores it: its path with a
// home folder's account name written as the host's home variable, its
// host, the path rules its path met, and the variable written, if any.
type StoredMark struct {
	Path, Host, Home string
	Rules            []string
}

// StoreMarks rewrites the account name of each marked home path in v to
// its home variable (R209, 3b): the text to store, and each mark as
// stored, in order. A path outside a home folder stays as written; a mark
// in code (code, as Marks reads it) is not one and stays as written.
func StoreMarks(v string, code [][2]int) (string, []StoredMark) {
	marks := Marks(v, code)
	if len(marks) == 0 {
		return v, nil
	}
	out := make([]StoredMark, len(marks))
	var b strings.Builder
	last := 0
	for i, m := range marks {
		path, home := m.Path, ""
		if !guardOff("lint_mark_rewrite") {
			path, home = rewriteHome(m.Path)
		}
		out[i] = StoredMark{Path: path, Host: m.Host, Home: home, Rules: pathRulesOf(m.Path)}
		b.WriteString(v[last:m.PathStart])
		b.WriteString(path)
		last = m.PathEnd
	}
	b.WriteString(v[last:])
	return b.String(), out
}

// pathRulesOf lists the path rules a path meets on its own, in the rule
// table's order: the rules a mark let it pass.
func pathRulesOf(p string) []string {
	t := &text{v: p, defaults: DefaultsVersion}
	out := []string{}
	for _, r := range allRules {
		if !pathRules[r.id] {
			continue
		}
		for _, h := range r.find(t) {
			h.rule = r
			if h.isPath() {
				out = append(out, r.id)
				break
			}
		}
	}
	return out
}

// HostLabels returns the host labels of the workspace's live connections,
// enrolled, not revoked and not expired at now, sorted and each once.
func HostLabels(ctx context.Context, q Queryer, ws, now int64) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT host_label, workspaces FROM connection WHERE revoked_at IS NULL AND enrolled_at IS NOT NULL
		AND (expires_at IS NULL OR expires_at > ?)`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	out := []string{}
	for rows.Next() {
		var label, list string
		if err := rows.Scan(&label, &list); err != nil {
			return nil, err
		}
		var ids []int64
		if err := json.Unmarshal([]byte(list), &ids); err != nil {
			return nil, fmt.Errorf("a connection's workspaces: %w", err)
		}
		for _, id := range ids {
			if id == ws && !seen[label] {
				seen[label] = true
				out = append(out, label)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}
