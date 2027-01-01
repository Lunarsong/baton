package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/lint"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
)

// A workspace's own lint (appendix D3; slice 4 plan, section 2): rules
// beside Baton's defaults and allow entries, each changed by one command,
// a literal or an RE2 pattern with a reason. Every change makes the
// workspace's next ruleset version, which its later events record and its
// writes are linted against, again under the lock if it moved while they
// waited. A pattern is never in an event, only its hash, and a
// confidential rule's pattern is shown to a web session alone.

// The events and object types of the lint's rules and allow entries.
const (
	EventLintRuleAdded     = "lint_rule.added"
	EventLintRuleUpdated   = "lint_rule.updated"
	EventLintRuleRemoved   = "lint_rule.removed"
	EventLintAllowAdded    = "lint_allow.added"
	EventLintAllowUpdated  = "lint_allow.updated"
	EventLintAllowRemoved  = "lint_allow.removed"
	ObjectLintRule         = "lint_rule"
	ObjectLintAllow        = "lint_allow"
	lintRuleIDPrefix       = "lr"
	lintAllowIDPrefix      = "la"
	stateActive            = "active"
	stateRemoved           = "removed"
	lintFixFile            = "Rewrite each match; for a file, run baton lint file FILE."
	lintFixClean           = "Nothing to rewrite."
	lintPatternInvalidHint = "Send a literal, or an RE2 expression that compiles and matches some text."
)

var guardPatternInEvent = guard.Declare("lint_pattern_hash",
	"a lint rule's or allow entry's event carries its pattern's text, not only its hash")

var (
	guardRuleEditOwed = guard.Declare("rule_edit_owed",
		"a lint rule or allow entry that held redacted words is edited and nothing is owed: its old pattern stays in the unused parts of the database's files, and every page says that no redacted text is left")
	guardRuleEditPattern = guard.Declare("rule_edit_pattern",
		"an edit of why a lint rule is, which leaves its pattern as it was, has the database's files cleared, while people's saves wait")
)

// patternLeft owes the workspace's latest redaction a clear again
// (redaction.cleared_at), for the event of an edit that wrote another pattern
// over was: SQLite leaves the old one in the unused parts of the database's
// files, as it leaves a redacted text. Whether it held redacted words can't be
// told, since Baton keeps them nowhere, and a redaction names only the rules
// it is sure of; so each such edit counts, and none in a workspace that has
// redacted nothing. A removed rule keeps its pattern, and owes nothing. On
// PostgreSQL, whose files Baton doesn't clear, nothing is owed.
func patternLeft(c *core.Cmd, was, is string, seq int64) error {
	if c.Engine().Store().Engine != store.SQLite || was == is && !guardRuleEditPattern.Off() || guardRuleEditOwed.Off() {
		return nil
	}
	_, err := c.Q.ExecContext(c.Ctx, `UPDATE redaction SET again_first = CASE WHEN cleared_at IS NULL THEN again_first ELSE ? END, again_seq = ?,
		cleared_at = NULL WHERE id = (SELECT id FROM redaction WHERE workspace_id = ? ORDER BY seq DESC LIMIT 1)`, seq, seq, c.WS)
	return err
}

// LintRuleChanged is the payload of lint_rule.added, .updated and
// .removed: the rule by its id and its pattern's hash, never the pattern
// (D3), and the ruleset version the change made.
type LintRuleChanged struct {
	Rule         string `json:"rule"`
	Kind         string `json:"kind,omitempty"`
	Pattern      string `json:"pattern,omitempty"`
	PatternHash  string `json:"pattern_hash"`
	Confidential bool   `json:"confidential,omitempty"`
	Reason       string `json:"reason"`
	Ruleset      int64  `json:"ruleset"`
}

// LintAllowChanged is the payload of lint_allow.added, .updated and
// .removed.
type LintAllowChanged struct {
	Rule        string `json:"rule"`
	Kind        string `json:"kind,omitempty"`
	Pattern     string `json:"pattern,omitempty"`
	PatternHash string `json:"pattern_hash"`
	Reason      string `json:"reason"`
	Proposal    string `json:"proposal,omitempty"`
	Ruleset     int64  `json:"ruleset"`
}

func bindLint(r *registry.Registry) {
	core.BindRead(r, "lint.check", checkLint)
	core.BindRead(r, "lint_rule.list", listLintRules)
	core.BindRead(r, "lint_rule.get", getLintRule)
	core.BindRead(r, "lint_allow.list", listLintAllow)
	core.BindRead(r, "lint_allow.get", getLintAllow)
	core.BindRead(r, "lint_mark.list", listLintMarks)
	core.BindRead(r, "agent_check.counts", countAgentChecks)
	core.BindWrite(r, "lint_rule.add", lintRuleAddHandler())
	core.BindWrite(r, "lint_rule.update", lintRuleUpdateHandler())
	core.BindWrite(r, "lint_rule.remove", lintRuleRemoveHandler())
	core.BindWrite(r, "lint_allow.add", lintAllowAddHandler())
	core.BindWrite(r, "lint_allow.update", lintAllowUpdateHandler())
	core.BindWrite(r, "lint_allow.remove", lintAllowRemoveHandler())
	core.UseProposedCheck("lint_allow.add", checkProposedAllow)
}

// checkProposedAllow is lint_allow.add's rules over a proposed entry, which
// proposal.create runs when it is proposed (R158): the rule it names, never
// token-baton, and a pattern that compiles, refused as the approval would
// be.
func checkProposedAllow(c *core.Cmd, in any) ([]*problem.Problem, error) {
	a, ok := in.(*api.LintAllowAddIn)
	if !ok {
		return nil, fmt.Errorf("lint_allow.add's proposed input is %T", in)
	}
	v := &core.Violations{}
	allowRules(c, a, v)
	return v.Problems(), nil
}

// allowRules are lint_allow.add's rules: the rule it names, never
// token-baton, and a pattern that compiles.
func allowRules(c *core.Cmd, in *api.LintAllowAddIn, v *core.Violations) {
	allowRuleKnown(c, in.Body.Rule, v)
	if err := compile(in.Body.Kind, in.Body.Pattern); err != nil {
		v.Add(problem.As(err))
	}
}

// readableWorkspace is the id of a workspace the caller may read, by its
// key: a member's, within a token's workspaces. A member's workspace that
// its connection holds and its session does not act in is 403
// workspace_not_in_session (ruling R224); anything else is the 404 of an
// unknown key.
func readableWorkspace(ctx context.Context, q store.Queryer, a *core.Actor, key string) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT w.id FROM workspace w JOIN membership m ON m.workspace_id = w.id
		WHERE w.key = ? AND m.actor_id = ?`, key, a.ID).Scan(&id)
	if store.IsNoRows(err) {
		return 0, problem.NotFound("Workspace " + key)
	}
	if err != nil {
		return 0, err
	}
	if a.Workspaces != nil {
		for _, w := range a.Workspaces {
			if w == id {
				return id, nil
			}
		}
		if p, err := core.NotInSession(ctx, q, a, id); err != nil || p != nil {
			if err != nil {
				return 0, err
			}
			return 0, p
		}
		return 0, problem.NotFound("Workspace " + key)
	}
	return id, nil
}

// checkLint is lint.check: fields or a text linted as a write would lint
// them, with a workspace's rules when named, storing nothing (at most
// 1.5 KB).
func checkLint(ctx context.Context, c *core.ReadCmd, in *api.LintCheckIn) (*api.LintCheckOut, error) {
	var out *api.LintCheckOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		rules := lint.Defaults()
		if in.Body.Workspace != "" {
			ws, err := readableWorkspace(ctx, q, c.Actor, in.Body.Workspace)
			if err != nil {
				return err
			}
			// Only an operator reads an archived workspace (R364).
			if !c.Actor.ReadsArchived() {
				if err := core.RefuseArchived(ctx, q, ws, in.Body.Workspace); err != nil {
					return err
				}
			}
			if rules, err = lint.ForWorkspace(ctx, q, ws); err != nil {
				return err
			}
		}
		var fields []lint.Field
		for _, f := range in.Body.Fields {
			class := lint.Class(f.Class)
			if class == "" {
				class = lint.Text
			}
			fields = append(fields, lint.Field{Name: f.Name, Value: f.Value, Class: class})
		}
		matches := rules.Check(fields)
		if in.Body.Text != "" {
			more, err := rules.CheckText("text", strings.NewReader(in.Body.Text))
			if err != nil {
				return err
			}
			matches = append(matches, more...)
		}
		out = LintResult(matches, rules.Version)
		return nil
	})
	return out, err
}

// LintResult is lint.check's answer for a set of matches, fitted to
// LintCheckMax: at most 20 matches, the counts per rule, and the fix; the
// last matches listed are left out first, counted under omitted.
func LintResult(matches []lint.Match, ruleset int64) *api.LintCheckOut {
	out := &api.LintCheckOut{Clean: len(matches) == 0, Matches: []api.LintMatch{}, Ruleset: int(ruleset), Fix: lintFixClean}
	if len(matches) == 0 {
		return out
	}
	listed, counts := lint.Summarise(matches)
	for _, m := range listed {
		out.Matches = append(out.Matches, api.LintMatch{Field: m.Field, Line: m.Line, Start: m.Start, End: m.End, Rule: m.Rule,
			Match: m.Text, Fix: m.Rewrite})
	}
	out.Counts, out.Fix = counts, lintFixFile
	out.Omitted = len(matches) - len(out.Matches)
	for len(out.Matches) > 0 && core.EncodedLen(out) > api.LintCheckMax {
		out.Matches = out.Matches[:len(out.Matches)-1]
		out.Omitted++
	}
	return out
}

// lintEntry is a rule's or an allow entry's row.
type lintEntry struct {
	ID, Rule, Kind, Pattern, Hash, Reason, State, Proposal string
	Confidential                                           bool
	Version, CreatedAt                                     int64
	CreatedBy                                              string
}

func readLintEntries(ctx context.Context, q store.Queryer, table string, ws int64, state string) ([]lintEntry, error) {
	return queryLintEntries(ctx, q, table, ws, state, "")
}

// readLintEntry reads one rule's or allow entry's row by its id, or nil.
func readLintEntry(ctx context.Context, q store.Queryer, table string, ws int64, id string) (*lintEntry, error) {
	es, err := queryLintEntries(ctx, q, table, ws, "all", id)
	if err != nil || len(es) == 0 {
		return nil, err
	}
	return &es[0], nil
}

// queryLintEntries reads a workspace's rules or allow entries, by rule id
// and id: those in a state, or all, or the one whose id is id.
func queryLintEntries(ctx context.Context, q store.Queryer, table string, ws int64, state, id string) ([]lintEntry, error) {
	conf := "confidential"
	prop := "''"
	if table == "lint_allow" {
		conf, prop = "0", "COALESCE(proposal_id, '')"
	}
	query := `SELECT id, rule, kind, pattern, pattern_hash, reason, state, ` + prop + `, ` + conf + `, version, created_at, created_by
		FROM ` + table + ` WHERE workspace_id = ?`
	args := []any{ws}
	if state != "all" {
		if state == "" {
			state = stateActive
		}
		query += " AND state = ?"
		args = append(args, state)
	}
	if id != "" {
		query += " AND id = ?"
		args = append(args, id)
	}
	rows, err := q.QueryContext(ctx, query+" ORDER BY rule, id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []lintEntry
	for rows.Next() {
		var e lintEntry
		var confidential int64
		if err := rows.Scan(&e.ID, &e.Rule, &e.Kind, &e.Pattern, &e.Hash, &e.Reason, &e.State, &e.Proposal, &confidential,
			&e.Version, &e.CreatedAt, &e.CreatedBy); err != nil {
			return nil, err
		}
		e.Confidential = confidential != 0
		out = append(out, e)
	}
	// By rule id and id in bytes, whatever the database's collation, so a
	// list's cursor compares as its rows are ordered.
	sort.Slice(out, func(i, j int) bool {
		if out[i].Rule != out[j].Rule {
			return out[i].Rule < out[j].Rule
		}
		return out[i].ID < out[j].ID
	})
	return out, rows.Err()
}

// addedBy is the event that added a rule or an allow entry, compact.
func addedBy(ctx context.Context, q store.Queryer, ws int64, objectType, id, eventType string) (*api.Changed, error) {
	var seq, at int64
	var actor string
	err := q.QueryRowContext(ctx, `SELECT seq, at, actor FROM event WHERE workspace_id = ? AND object_type = ? AND object_id = ? AND type || '' = ?
		ORDER BY seq LIMIT 1`, ws, objectType, id, eventType).Scan(&seq, &at, &actor)
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var a api.Actor
	if err := json.Unmarshal([]byte(actor), &a); err != nil {
		return nil, fmt.Errorf("event %d actor: %w", seq, err)
	}
	a = api.Actor{Handle: a.Handle, Kind: a.Kind, Credential: a.Credential, Role: a.Role, HostLabel: a.HostLabel,
		HostLabelReported: a.HostLabelReported, Session: a.Session}
	return &api.Changed{At: at, Seq: seq, By: a}, nil
}

func rulesetHead(ctx context.Context, q store.Queryer, ws int64) (ruleset, head int64, err error) {
	err = q.QueryRowContext(ctx, "SELECT lint_version, event_seq FROM workspace WHERE id = ?", ws).Scan(&ruleset, &head)
	return ruleset, head, err
}

// lintRuleView is a workspace's own rule as its reads show it: the
// pattern of a confidential rule only to a web session (D3), and the
// event that added it.
func lintRuleView(ctx context.Context, c *core.ReadCmd, q store.Queryer, e lintEntry) (api.LintRuleView, error) {
	v := api.LintRuleView{ID: e.ID, Rule: e.Rule, Kind: e.Kind, PatternHash: e.Hash, Confidential: e.Confidential,
		Reason: e.Reason, State: e.State, Version: e.Version}
	if !e.Confidential || c.Actor.Cred == core.CredWebSession {
		v.Pattern = e.Pattern
	}
	var err error
	v.Added, err = addedBy(ctx, q, c.WS, ObjectLintRule, e.ID, EventLintRuleAdded)
	return v, err
}

// lintAllowView is an allow entry as its reads show it.
func lintAllowView(ctx context.Context, c *core.ReadCmd, q store.Queryer, e lintEntry) (api.LintAllowView, error) {
	v := api.LintAllowView{ID: e.ID, Rule: e.Rule, Kind: e.Kind, Pattern: e.Pattern, PatternHash: e.Hash, Reason: e.Reason,
		State: e.State, Version: e.Version, NoEffect: lint.IsSecret(e.Rule)}
	var err error
	v.Added, err = addedBy(ctx, q, c.WS, ObjectLintAllow, e.ID, EventLintAllowAdded)
	return v, err
}

var guardBuiltinRules = guard.Declare("lint_builtin_rules",
	"lint_rule.list leaves out Baton's picture rules and its own rules' words, so the Lint page keeps them in constants")

// defaultRuleViews are Baton's own rules at the workspace's ruleset, as
// its reads show them (R159): its default text rules, then its picture
// rules, read-only, built in, each with its words and no pattern.
func defaultRuleViews(defaults int64) []api.LintRuleView {
	var out []api.LintRuleView
	list := lint.BuiltinRules(defaults)
	if guardBuiltinRules.Off() {
		list = lint.DefaultRules(defaults)
	}
	for _, d := range list {
		v := api.LintRuleView{ID: d.ID, Rule: d.ID, Default: !d.Picture, Builtin: true, Kind: lint.KindRE2, Reason: d.Words,
			State: stateActive, Version: d.Since}
		if guardBuiltinRules.Off() {
			v.Builtin, v.Reason = false, ""
		}
		out = append(out, v)
	}
	return out
}

// lintCursor is where a lint list's page ends: a default rule's id after
// "/", or a workspace's own row's rule id and id, joined by "/". Rule ids
// hold no "/", and the defaults come first, so a cursor names its place
// even when its row has gone.
func lintCursor(rule, id string, isDefault bool) string {
	if isDefault {
		return "/" + id
	}
	return rule + "/" + id
}

// lintStart is the index of the first row after cursor in a list of rows
// whose first ndefaults are Baton's defaults, in their order, and the rest
// a workspace's own by rule id and id (key gives each row's).
func lintStart(cursor, op string, n, ndefaults int, key func(i int) (rule, id string)) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	rule, id, ok := strings.Cut(cursor, "/")
	if !ok || id == "" {
		return 0, problem.Validation("cursor", "The cursor is not one "+op+" gave.")
	}
	if rule == "" {
		for i := 0; i < ndefaults; i++ {
			if _, d := key(i); d == id {
				return i + 1, nil
			}
		}
		return ndefaults, nil
	}
	for i := ndefaults; i < n; i++ {
		r, x := key(i)
		if r > rule || (r == rule && x > id) {
			return i, nil
		}
	}
	return n, nil
}

var guardLintRowFit = guard.Declare("lint_row_fit",
	"a lint rule's or allow entry's list row carries its pattern, reason and adder whole, past 360 bytes")

// fitLintRow keeps a lint list's row within LintRowMax (slice 4 plan,
// section 5; R157): its adder by handle alone, then, when still over, its
// reason cut to 40 bytes, its pattern to what is left, and its reason to
// what is left, each cut marked truncated; the get of its id returns it
// whole. At the write limits a row with both cut to the ellipsis is
// within the budget (TestLintRowsFit).
func fitLintRow(size func() int, added **api.Changed, pattern, reason *string, truncated *bool) {
	if guardLintRowFit.Off() {
		return
	}
	if *added != nil {
		a := **added
		a.By = api.Actor{Handle: a.By.Handle}
		*added = &a
	}
	over := func() int { return size() - api.LintRowMax }
	shorten := func(s *string, floor int) func() {
		return func() {
			if *s == "" {
				return
			}
			n := core.EncodedLen(*s) - 2 - over()
			*s, _ = core.CutText(*s, max(n, floor))
		}
	}
	core.Fit(size, api.LintRowMax, truncated,
		func() { *reason, _ = core.CutText(*reason, core.DisplayBytes) },
		shorten(pattern, core.DisplayBytes),
		shorten(reason, 0),
		shorten(pattern, 0))
}

// listLintRules is lint_rule.list: Baton's own rules at the workspace's
// ruleset, read-only, then its own by rule id; a confidential rule's
// pattern only to a web session (D3). A page holds limit rows or 8 KB.
func listLintRules(ctx context.Context, c *core.ReadCmd, in *api.LintRuleListIn) (*api.LintRuleListOut, error) {
	var out *api.LintRuleListOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		rules, err := lint.ForWorkspace(ctx, q, c.WS)
		if err != nil {
			return err
		}
		ruleset, head, err := rulesetHead(ctx, q, c.WS)
		if err != nil {
			return err
		}
		var defaults []api.LintRuleView
		if in.State != stateRemoved {
			defaults = defaultRuleViews(rules.Defaults)
		}
		entries, err := readLintEntries(ctx, q, "lint_rule", c.WS, in.State)
		if err != nil {
			return err
		}
		n := len(defaults) + len(entries)
		start, err := lintStart(in.Cursor, "lint_rule.list", n, len(defaults), func(i int) (string, string) {
			if i < len(defaults) {
				return "", defaults[i].ID
			}
			e := entries[i-len(defaults)]
			return e.Rule, e.ID
		})
		if err != nil {
			return err
		}
		limit := in.Limit
		if limit <= 0 {
			limit = 20
		}
		end := min(start+limit, n)
		page := []api.LintRuleView{}
		for i := start; i < end; i++ {
			if i < len(defaults) {
				page = append(page, defaults[i])
				continue
			}
			v, err := lintRuleView(ctx, c, q, entries[i-len(defaults)])
			if err != nil {
				return err
			}
			fitLintRow(func() int { return core.EncodedLen(&v) }, &v.Added, &v.Pattern, &v.Reason, &v.Truncated)
			page = append(page, v)
		}
		out = &api.LintRuleListOut{Rules: page, Total: n, Ruleset: int(ruleset), AsOfSeq: head}
		k := core.FitPage(len(page), core.PageBudget, func(k int) int {
			p := *out
			p.Rules = page[:k]
			if k > 0 {
				p.NextCursor = lintCursor(page[k-1].Rule, page[k-1].ID, start+k-1 < len(defaults))
			}
			return core.EncodedLen(&p)
		})
		out.Rules = page[:k]
		if k > 0 && start+k < n {
			last := page[k-1]
			out.NextCursor = lintCursor(last.Rule, last.ID, start+k-1 < len(defaults))
		}
		return nil
	})
	return out, err
}

// getLintRule is lint_rule.get: one rule whole, a workspace's own or one
// of Baton's; a confidential rule's pattern only to a web session.
func getLintRule(ctx context.Context, c *core.ReadCmd, in *api.LintRuleGetIn) (*api.LintRuleGetOut, error) {
	var out *api.LintRuleGetOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		ruleset, head, err := rulesetHead(ctx, q, c.WS)
		if err != nil {
			return err
		}
		out = &api.LintRuleGetOut{Ruleset: int(ruleset), AsOfSeq: head}
		if !strings.HasPrefix(in.ID, lintRuleIDPrefix+"_") {
			rules, err := lint.ForWorkspace(ctx, q, c.WS)
			if err != nil {
				return err
			}
			for _, d := range defaultRuleViews(rules.Defaults) {
				if d.ID == in.ID {
					out.Rule = d
					return nil
				}
			}
			return problem.NotFound("Lint rule " + in.ID)
		}
		e, err := readLintEntry(ctx, q, "lint_rule", c.WS, in.ID)
		if err != nil {
			return err
		}
		if e == nil {
			return problem.NotFound("Lint rule " + in.ID)
		}
		out.Rule, err = lintRuleView(ctx, c, q, *e)
		return err
	})
	return out, err
}

// listLintAllow is lint_allow.list: the workspace's allow entries by rule
// id, in pages of limit rows or 8 KB.
func listLintAllow(ctx context.Context, c *core.ReadCmd, in *api.LintAllowListIn) (*api.LintAllowListOut, error) {
	var out *api.LintAllowListOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		ruleset, head, err := rulesetHead(ctx, q, c.WS)
		if err != nil {
			return err
		}
		entries, err := readLintEntries(ctx, q, "lint_allow", c.WS, in.State)
		if err != nil {
			return err
		}
		start, err := lintStart(in.Cursor, "lint_allow.list", len(entries), 0, func(i int) (string, string) {
			return entries[i].Rule, entries[i].ID
		})
		if err != nil {
			return err
		}
		limit := in.Limit
		if limit <= 0 {
			limit = 20
		}
		page := []api.LintAllowView{}
		for _, e := range entries[start:min(start+limit, len(entries))] {
			v, err := lintAllowView(ctx, c, q, e)
			if err != nil {
				return err
			}
			fitLintRow(func() int { return core.EncodedLen(&v) }, &v.Added, &v.Pattern, &v.Reason, &v.Truncated)
			page = append(page, v)
		}
		out = &api.LintAllowListOut{Allow: page, Total: len(entries), Ruleset: int(ruleset), AsOfSeq: head}
		k := core.FitPage(len(page), core.PageBudget, func(k int) int {
			p := *out
			p.Allow = page[:k]
			if k > 0 {
				p.NextCursor = lintCursor(page[k-1].Rule, page[k-1].ID, false)
			}
			return core.EncodedLen(&p)
		})
		out.Allow = page[:k]
		if k > 0 && start+k < len(entries) {
			out.NextCursor = lintCursor(page[k-1].Rule, page[k-1].ID, false)
		}
		return nil
	})
	return out, err
}

// getLintAllow is lint_allow.get: one allow entry whole.
func getLintAllow(ctx context.Context, c *core.ReadCmd, in *api.LintAllowGetIn) (*api.LintAllowGetOut, error) {
	var out *api.LintAllowGetOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		ruleset, head, err := rulesetHead(ctx, q, c.WS)
		if err != nil {
			return err
		}
		e, err := readLintEntry(ctx, q, "lint_allow", c.WS, in.ID)
		if err != nil {
			return err
		}
		if e == nil {
			return problem.NotFound("Allow entry " + in.ID)
		}
		v, err := lintAllowView(ctx, c, q, *e)
		if err != nil {
			return err
		}
		out = &api.LintAllowGetOut{Allow: v, Ruleset: int(ruleset), AsOfSeq: head}
		return nil
	})
	return out, err
}

// nextRuleset makes the workspace's next ruleset version, after a rule or
// allow entry changed in the command: Baton's defaults at the version the
// current one applies, and the hash of the workspace's active rules and
// allow entries. It returns the new version, now in force.
func nextRuleset(c *core.Cmd) (int64, error) {
	var cur, defaults int64
	if err := c.Q.QueryRowContext(c.Ctx, `SELECT w.lint_version, COALESCE(s.defaults_version, ?) FROM workspace w
		LEFT JOIN lint_ruleset s ON s.workspace_id = w.id AND s.version = w.lint_version WHERE w.id = ?`, lint.DefaultsVersion, c.WS).
		Scan(&cur, &defaults); err != nil {
		return 0, err
	}
	hash, err := rulesHash(c)
	if err != nil {
		return 0, err
	}
	next := cur + 1
	if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO lint_ruleset (workspace_id, version, defaults_version, rules_hash, created_seq, created_at)
		VALUES (?, ?, ?, ?, 0, ?)`, c.WS, next, defaults, hash, c.Now); err != nil {
		return 0, err
	}
	if _, err := c.Q.ExecContext(c.Ctx, "UPDATE workspace SET lint_version = ? WHERE id = ?", next, c.WS); err != nil {
		return 0, err
	}
	return next, nil
}

// rulesetEvent records the event that made a ruleset version.
func rulesetEvent(c *core.Cmd, version, seq int64) error {
	_, err := c.Q.ExecContext(c.Ctx, "UPDATE lint_ruleset SET created_seq = ? WHERE workspace_id = ? AND version = ?", seq, c.WS, version)
	return err
}

// rulesHash is the SHA-256 of the workspace's active rules and allow
// entries, in a fixed order.
func rulesHash(c *core.Cmd) (string, error) {
	type entry struct {
		Table, Rule, Kind, Pattern string
		Confidential               bool
	}
	var all []entry
	for _, table := range []string{"lint_rule", "lint_allow"} {
		es, err := readLintEntries(c.Ctx, c.Q, table, c.WS, stateActive)
		if err != nil {
			return "", err
		}
		for _, e := range es {
			all = append(all, entry{table, e.Rule, e.Kind, e.Pattern, e.Confidential})
		}
	}
	if len(all) == 0 {
		return "", nil
	}
	sort.Slice(all, func(i, j int) bool {
		a, b := all[i], all[j]
		return a.Table+"\x00"+a.Rule+"\x00"+a.Pattern < b.Table+"\x00"+b.Rule+"\x00"+b.Pattern
	})
	return canon.SHA256(canon.MustMarshal(all)), nil
}

// patternInEvent is the pattern an event carries: none, by its hash alone,
// unless the guard is off.
func patternInEvent(p string) string {
	if guardPatternInEvent.Off() {
		return p
	}
	return ""
}

// compile refuses a pattern that is no literal and no RE2 expression
// that compiles (422 lint_pattern_invalid).
func compile(kind, pattern string) error {
	if _, err := lint.CompilePattern(kind, pattern); err != nil {
		p := problem.LintPatternInvalid("The pattern is not valid: " + err.Error() + ".")
		p.Fix, p.Field = lintPatternInvalidHint, "pattern"
		return p
	}
	return nil
}

func loadLintEntry(c *core.Cmd, table, objectType, id string) (*lintEntry, error) {
	c.SetTarget(objectType, id)
	es, err := readLintEntries(c.Ctx, c.Q, table, c.WS, "all")
	if err != nil {
		return nil, err
	}
	for i := range es {
		if es[i].ID == id {
			return &es[i], nil
		}
	}
	what := "Lint rule "
	if table == "lint_allow" {
		what = "Lint allow entry "
	}
	return nil, problem.NotFound(what + id)
}

func ack(e *lintEntry, ruleset int64) api.LintRuleAck {
	return api.LintRuleAck{ID: e.ID, PatternHash: e.Hash, State: e.State, Ruleset: int(ruleset), Version: e.Version}
}

// lint_rule.add

func lintRuleAddHandler() core.Write[api.LintRuleAddIn, struct{}, api.LintRuleAddOut] {
	return core.Write[api.LintRuleAddIn, struct{}, api.LintRuleAddOut]{
		Rules: func(c *core.Cmd, in *api.LintRuleAddIn, _ *struct{}, v *core.Violations) {
			b := in.Body
			if lint.IsBuiltin(b.Rule) {
				v.Add(problem.Validation("rule", fmt.Sprintf("%s is one of Baton's own rules; a workspace's rule takes an id of its own.", b.Rule)))
			}
			var n int
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM lint_rule WHERE workspace_id = ? AND rule = ? AND state = 'active'",
				c.WS, b.Rule).Scan(&n); err == nil && n > 0 {
				v.Add(problem.Validation("rule", fmt.Sprintf("%s already has an active rule %s; change it, or remove it first.", c.WSKey, b.Rule)))
			}
			if err := compile(b.Kind, b.Pattern); err != nil {
				v.Add(problem.As(err))
			}
		},
		Apply: func(c *core.Cmd, in *api.LintRuleAddIn, _ *struct{}) (*api.LintRuleAddOut, error) {
			b := in.Body
			e := &lintEntry{ID: clock.NewID(lintRuleIDPrefix), Rule: b.Rule, Kind: b.Kind, Pattern: b.Pattern, Hash: lint.PatternHash(b.Pattern),
				Reason: b.Reason, State: stateActive, Confidential: b.Confidential, Version: 1}
			c.SetTarget(ObjectLintRule, e.ID)
			if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO lint_rule (id, workspace_id, rule, kind, pattern, pattern_hash, confidential, reason, state,
				version, created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'active', 1, ?, ?, ?, ?)`,
				e.ID, c.WS, e.Rule, e.Kind, e.Pattern, e.Hash, boolInt(e.Confidential), e.Reason, c.Now, c.Actor.ID, c.Now, c.Actor.ID); err != nil {
				return nil, err
			}
			ruleset, err := nextRuleset(c)
			if err != nil {
				return nil, err
			}
			seq, err := c.Emit(core.EventIn{Type: EventLintRuleAdded, ObjectType: ObjectLintRule, ObjectID: e.ID, VersionAfter: 1,
				Payload: LintRuleChanged{Rule: e.Rule, Kind: e.Kind, Pattern: patternInEvent(e.Pattern), PatternHash: e.Hash,
					Confidential: e.Confidential, Reason: e.Reason, Ruleset: ruleset}})
			if err != nil {
				return nil, err
			}
			if err := rulesetEvent(c, ruleset, seq); err != nil {
				return nil, err
			}
			return &api.LintRuleAddOut{Rule: ack(e, ruleset), EventSeq: seq}, nil
		},
	}
}

// lint_rule.update

func lintRuleUpdateHandler() core.Write[api.LintRuleUpdateIn, lintEntry, api.LintRuleUpdateOut] {
	return core.Write[api.LintRuleUpdateIn, lintEntry, api.LintRuleUpdateOut]{
		Load: func(c *core.Cmd, in *api.LintRuleUpdateIn) (*lintEntry, error) {
			return loadLintEntry(c, "lint_rule", ObjectLintRule, in.ID)
		},
		Version: func(c *core.Cmd, in *api.LintRuleUpdateIn, e *lintEntry) error {
			return c.CheckVersion(in.Body.ExpectedVersion, e.Version, ack(e, 0))
		},
		Rules: func(c *core.Cmd, in *api.LintRuleUpdateIn, e *lintEntry, v *core.Violations) {
			if e.State != stateActive {
				v.Add(problem.Validation("id", fmt.Sprintf("Lint rule %s is removed; add a new rule instead.", e.ID)))
			}
			kind, pattern := e.Kind, e.Pattern
			if in.Body.Kind != "" {
				kind = in.Body.Kind
			}
			if in.Body.Pattern != nil {
				pattern = *in.Body.Pattern
			}
			if err := compile(kind, pattern); err != nil {
				v.Add(problem.As(err))
			}
		},
		Apply: func(c *core.Cmd, in *api.LintRuleUpdateIn, e *lintEntry) (*api.LintRuleUpdateOut, error) {
			was := e.Pattern
			if in.Body.Kind != "" {
				e.Kind = in.Body.Kind
			}
			if in.Body.Pattern != nil {
				e.Pattern = *in.Body.Pattern
			}
			if in.Body.Confidential != nil {
				e.Confidential = *in.Body.Confidential
			}
			e.Hash, e.Reason, e.Version = lint.PatternHash(e.Pattern), in.Body.Reason, e.Version+1
			if _, err := c.Q.ExecContext(c.Ctx, `UPDATE lint_rule SET kind = ?, pattern = ?, pattern_hash = ?, confidential = ?, reason = ?,
				version = ?, updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND version = ?`,
				e.Kind, e.Pattern, e.Hash, boolInt(e.Confidential), e.Reason, e.Version, c.Now, c.Actor.ID, c.WS, e.ID, e.Version-1); err != nil {
				return nil, err
			}
			ruleset, err := nextRuleset(c)
			if err != nil {
				return nil, err
			}
			seq, err := c.Emit(core.EventIn{Type: EventLintRuleUpdated, ObjectType: ObjectLintRule, ObjectID: e.ID, VersionAfter: e.Version,
				Payload: LintRuleChanged{Rule: e.Rule, Kind: e.Kind, Pattern: patternInEvent(e.Pattern), PatternHash: e.Hash,
					Confidential: e.Confidential, Reason: e.Reason, Ruleset: ruleset}})
			if err != nil {
				return nil, err
			}
			if err := rulesetEvent(c, ruleset, seq); err != nil {
				return nil, err
			}
			if err := patternLeft(c, was, e.Pattern, seq); err != nil {
				return nil, err
			}
			return &api.LintRuleUpdateOut{Rule: ack(e, ruleset), EventSeq: seq}, nil
		},
	}
}

// lint_rule.remove

func lintRuleRemoveHandler() core.Write[api.LintRuleRemoveIn, lintEntry, api.LintRuleRemoveOut] {
	return core.Write[api.LintRuleRemoveIn, lintEntry, api.LintRuleRemoveOut]{
		Load: func(c *core.Cmd, in *api.LintRuleRemoveIn) (*lintEntry, error) {
			return loadLintEntry(c, "lint_rule", ObjectLintRule, in.ID)
		},
		Version: func(c *core.Cmd, in *api.LintRuleRemoveIn, e *lintEntry) error {
			return c.CheckVersion(in.Body.ExpectedVersion, e.Version, ack(e, 0))
		},
		Rules: func(c *core.Cmd, in *api.LintRuleRemoveIn, e *lintEntry, v *core.Violations) {
			if e.State != stateActive {
				v.Add(problem.Validation("id", fmt.Sprintf("Lint rule %s is already removed.", e.ID)))
			}
		},
		Apply: func(c *core.Cmd, in *api.LintRuleRemoveIn, e *lintEntry) (*api.LintRuleRemoveOut, error) {
			return removeLintEntry(c, "lint_rule", e, in.Body.Reason, func(ruleset, seq int64) *api.LintRuleRemoveOut {
				return &api.LintRuleRemoveOut{Rule: ack(e, ruleset), EventSeq: seq}
			})
		},
	}
}

func removeLintEntry[O any](c *core.Cmd, table string, e *lintEntry, reason string, out func(ruleset, seq int64) *O) (*O, error) {
	e.State, e.Reason, e.Version = stateRemoved, reason, e.Version+1
	if _, err := c.Q.ExecContext(c.Ctx, `UPDATE `+table+` SET state = 'removed', reason = ?, version = ?, updated_at = ?, updated_by = ?
		WHERE workspace_id = ? AND id = ? AND version = ?`, reason, e.Version, c.Now, c.Actor.ID, c.WS, e.ID, e.Version-1); err != nil {
		return nil, err
	}
	ruleset, err := nextRuleset(c)
	if err != nil {
		return nil, err
	}
	in := core.EventIn{ObjectID: e.ID, VersionAfter: e.Version}
	if table == "lint_rule" {
		in.Type, in.ObjectType = EventLintRuleRemoved, ObjectLintRule
		in.Payload = LintRuleChanged{Rule: e.Rule, PatternHash: e.Hash, Confidential: e.Confidential, Reason: reason, Ruleset: ruleset}
	} else {
		in.Type, in.ObjectType = EventLintAllowRemoved, ObjectLintAllow
		in.Payload = LintAllowChanged{Rule: e.Rule, PatternHash: e.Hash, Reason: reason, Ruleset: ruleset}
	}
	seq, err := c.Emit(in)
	if err != nil {
		return nil, err
	}
	if _, err := c.Q.ExecContext(c.Ctx, `UPDATE `+table+` SET removed_seq = ? WHERE workspace_id = ? AND id = ?`, seq, c.WS, e.ID); err != nil {
		return nil, err
	}
	if err := rulesetEvent(c, ruleset, seq); err != nil {
		return nil, err
	}
	return out(ruleset, seq), nil
}

// allowRuleKnown refuses an allow entry for a secret rule, which no entry
// covers (BAT-55), or for a rule the workspace does not have.
func allowRuleKnown(c *core.Cmd, rule string, v *core.Violations) {
	if rule == lint.TokenBaton {
		v.Add(problem.Validation("rule", "No allow entry covers token-baton: remove the Baton token instead."))
		return
	}
	if lint.IsSecret(rule) && !guardAllowSecret.Off() {
		v.Add(problem.Validation("rule", fmt.Sprintf("No allow entry covers %s, a secret rule: remove the secret instead.", rule)))
		return
	}
	if lint.IsDefault(rule) {
		return
	}
	var n int
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM lint_rule WHERE workspace_id = ? AND rule = ? AND state = 'active'",
		c.WS, rule).Scan(&n); err == nil && n == 0 {
		p := problem.InvalidReference(fmt.Sprintf("%s has no lint rule %s.", c.WSKey, rule),
			"Name one of Baton's default rules or one of the workspace's own (lint_rule.list).")
		p.Field = "rule"
		v.Add(p)
	}
}

// lint_allow.add

func lintAllowAddHandler() core.Write[api.LintAllowAddIn, struct{}, api.LintAllowAddOut] {
	return core.Write[api.LintAllowAddIn, struct{}, api.LintAllowAddOut]{
		Rules: func(c *core.Cmd, in *api.LintAllowAddIn, _ *struct{}, v *core.Violations) {
			allowRules(c, in, v)
		},
		Apply: func(c *core.Cmd, in *api.LintAllowAddIn, _ *struct{}) (*api.LintAllowAddOut, error) {
			b := in.Body
			e := &lintEntry{ID: clock.NewID(lintAllowIDPrefix), Rule: b.Rule, Kind: b.Kind, Pattern: b.Pattern, Hash: lint.PatternHash(b.Pattern),
				Reason: b.Reason, State: stateActive, Version: 1}
			if p := c.Proposal(); p != nil {
				e.Proposal = p.Key
			}
			c.SetTarget(ObjectLintAllow, e.ID)
			var proposal any
			if e.Proposal != "" {
				proposal = e.Proposal
			}
			if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO lint_allow (id, workspace_id, rule, kind, pattern, pattern_hash, reason, state,
				proposal_id, version, created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, ?, 'active', ?, 1, ?, ?, ?, ?)`,
				e.ID, c.WS, e.Rule, e.Kind, e.Pattern, e.Hash, e.Reason, proposal, c.Now, c.Actor.ID, c.Now, c.Actor.ID); err != nil {
				return nil, err
			}
			ruleset, err := nextRuleset(c)
			if err != nil {
				return nil, err
			}
			seq, err := c.Emit(core.EventIn{Type: EventLintAllowAdded, ObjectType: ObjectLintAllow, ObjectID: e.ID, VersionAfter: 1,
				Payload: LintAllowChanged{Rule: e.Rule, Kind: e.Kind, Pattern: patternInEvent(e.Pattern), PatternHash: e.Hash, Reason: e.Reason,
					Proposal: e.Proposal, Ruleset: ruleset}})
			if err != nil {
				return nil, err
			}
			if err := rulesetEvent(c, ruleset, seq); err != nil {
				return nil, err
			}
			return &api.LintAllowAddOut{Allow: ack(e, ruleset), EventSeq: seq}, nil
		},
	}
}

// lint_allow.update

func lintAllowUpdateHandler() core.Write[api.LintAllowUpdateIn, lintEntry, api.LintAllowUpdateOut] {
	return core.Write[api.LintAllowUpdateIn, lintEntry, api.LintAllowUpdateOut]{
		Load: func(c *core.Cmd, in *api.LintAllowUpdateIn) (*lintEntry, error) {
			return loadLintEntry(c, "lint_allow", ObjectLintAllow, in.ID)
		},
		Version: func(c *core.Cmd, in *api.LintAllowUpdateIn, e *lintEntry) error {
			return c.CheckVersion(in.Body.ExpectedVersion, e.Version, ack(e, 0))
		},
		Rules: func(c *core.Cmd, in *api.LintAllowUpdateIn, e *lintEntry, v *core.Violations) {
			if e.State != stateActive {
				v.Add(problem.Validation("id", fmt.Sprintf("Lint allow entry %s is removed; add a new entry instead.", e.ID)))
			}
			kind, pattern := e.Kind, e.Pattern
			if in.Body.Kind != "" {
				kind = in.Body.Kind
			}
			if in.Body.Pattern != nil {
				pattern = *in.Body.Pattern
			}
			if err := compile(kind, pattern); err != nil {
				v.Add(problem.As(err))
			}
		},
		Apply: func(c *core.Cmd, in *api.LintAllowUpdateIn, e *lintEntry) (*api.LintAllowUpdateOut, error) {
			was := e.Pattern
			if in.Body.Kind != "" {
				e.Kind = in.Body.Kind
			}
			if in.Body.Pattern != nil {
				e.Pattern = *in.Body.Pattern
			}
			e.Hash, e.Reason, e.Version = lint.PatternHash(e.Pattern), in.Body.Reason, e.Version+1
			if _, err := c.Q.ExecContext(c.Ctx, `UPDATE lint_allow SET kind = ?, pattern = ?, pattern_hash = ?, reason = ?,
				version = ?, updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND version = ?`,
				e.Kind, e.Pattern, e.Hash, e.Reason, e.Version, c.Now, c.Actor.ID, c.WS, e.ID, e.Version-1); err != nil {
				return nil, err
			}
			ruleset, err := nextRuleset(c)
			if err != nil {
				return nil, err
			}
			seq, err := c.Emit(core.EventIn{Type: EventLintAllowUpdated, ObjectType: ObjectLintAllow, ObjectID: e.ID, VersionAfter: e.Version,
				Payload: LintAllowChanged{Rule: e.Rule, Kind: e.Kind, Pattern: patternInEvent(e.Pattern), PatternHash: e.Hash, Reason: e.Reason,
					Ruleset: ruleset}})
			if err != nil {
				return nil, err
			}
			if err := rulesetEvent(c, ruleset, seq); err != nil {
				return nil, err
			}
			if err := patternLeft(c, was, e.Pattern, seq); err != nil {
				return nil, err
			}
			return &api.LintAllowUpdateOut{Allow: ack(e, ruleset), EventSeq: seq}, nil
		},
	}
}

// lint_allow.remove

func lintAllowRemoveHandler() core.Write[api.LintAllowRemoveIn, lintEntry, api.LintAllowRemoveOut] {
	return core.Write[api.LintAllowRemoveIn, lintEntry, api.LintAllowRemoveOut]{
		Load: func(c *core.Cmd, in *api.LintAllowRemoveIn) (*lintEntry, error) {
			return loadLintEntry(c, "lint_allow", ObjectLintAllow, in.ID)
		},
		Version: func(c *core.Cmd, in *api.LintAllowRemoveIn, e *lintEntry) error {
			return c.CheckVersion(in.Body.ExpectedVersion, e.Version, ack(e, 0))
		},
		Rules: func(c *core.Cmd, in *api.LintAllowRemoveIn, e *lintEntry, v *core.Violations) {
			if e.State != stateActive {
				v.Add(problem.Validation("id", fmt.Sprintf("Lint allow entry %s is already removed.", e.ID)))
			}
		},
		Apply: func(c *core.Cmd, in *api.LintAllowRemoveIn, e *lintEntry) (*api.LintAllowRemoveOut, error) {
			return removeLintEntry(c, "lint_allow", e, in.Body.Reason, func(ruleset, seq int64) *api.LintAllowRemoveOut {
				return &api.LintAllowRemoveOut{Allow: ack(e, ruleset), EventSeq: seq}
			})
		},
	}
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
