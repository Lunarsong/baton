package app

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/digest"
	"baton/internal/doc"
	"baton/internal/guard"
	"baton/internal/notice"
	"baton/internal/redact"
	"baton/internal/registry"
	"baton/internal/workflow"
)

// guardDocRefHook is the fail-closed start for design documents
// (design-docs plan, section 4; R33): doc asks when the things a section
// names last changed through the hook app wires, and the server never
// starts without it, nor without the docs line the digest and the notice
// read (R316 G).
var guardDocRefHook = guard.Declare("doc_ref_hook",
	"app.New starts with no reference hook registered with the doc package, so doc.stale could read every section as current")

// docRegistry is the registry the hook reads operations from, kept by the
// module's Bind.
var docRegistry atomic.Pointer[registry.Registry]

// docHooks is the module that wires the doc package's reference hook, the
// docs line into the digest and the notices, which may import neither doc
// nor the things documents name, and hands redaction doc's rebuild of a
// redacted version's names (R335).
func docHooks() deps.Module {
	return deps.Module{Name: "doc-hooks",
		Bind: func(r *registry.Registry, _ deps.Deps) { docRegistry.Store(r) },
		Provide: func(*deps.Deps) {
			doc.UseRefChanges(docRefChanges)
			digest.UseDocsLine(doc.DocsLine)
			// Every reply carries the notice, so this server keeps each
			// agent's line until its workspaces record an event (R339).
			lines := &doc.DocsLines{}
			notice.UseDocs(lines.Line)
			redact.UseNamesRebuild(doc.RebuildRedacted)
		}}
}

// decisionEvents are the events that change a decision as a section
// reads it: those that answer it, as the checks read them (internal/check's
// AnswerEvents), and its withdrawal, supersession and reopening (R339).
var decisionEvents = []any{"decision.answered", "decision.recorded", "decision.defaulted",
	"decision.withdrawn", "decision.superseded", "decision.reopened"}

// docRefChanges is when each named thing of workspace c.WS last changed,
// by event sequence (design-docs plan, section 3; R339): a ticket's move
// into or out of a done or closed state, so a reopen too; an arc's too,
// and its sending back, or its move out of a review state (its plan
// approved); a decision's answer, withdrawal, supersession or reopening; a
// workflow state's config change, once no workflow has it; an operation
// the registry no longer has, in a family it still has, which no event
// records, so always (doc.Gone; a save keeps out of its names one that
// does not resolve then, R336). A file, and any name not found, never
// changes. It reads by kind with IN lists, so its queries do not grow with
// the names (R339): the workspace, its config changes once, the tickets,
// their moves and the decisions' events. Its operations are the module's
// registry's.
func docRefChanges(c *core.Cmd, refs []doc.Ref) (map[doc.Ref]int64, error) {
	return refChangesIn(c, docRegistry.Load(), refs)
}

// auditRefHook is the reference hook `baton audit verify` reads while no
// server has set one: it runs the checks without New, so neither the
// doc-hooks module's Provide nor its Bind has run, and doc_refs_match
// would read an operation that never resolved, which a save keeps out of
// the names (R336), as one the index lacks (R485). Its operations are a
// registry of every declared operation, as New's is before its Bind. The
// restore takes away the hook it set, and leaves a hook it found.
func auditRefHook() (restore func()) {
	if doc.RefChanges() != nil {
		return func() {}
	}
	reg := registry.New()
	declareOperations(reg)
	doc.UseRefChanges(func(c *core.Cmd, refs []doc.Ref) (map[doc.Ref]int64, error) { return refChangesIn(c, reg, refs) })
	return func() { doc.UseRefChanges(nil) }
}

// refChangesIn is docRefChanges with the operations of reg, none when it
// is nil.
func refChangesIn(c *core.Cmd, reg *registry.Registry, refs []doc.Ref) (map[doc.Ref]int64, error) {
	var wsKey, raw string
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT key, config FROM workspace WHERE id = ?", c.WS).Scan(&wsKey, &raw); err != nil {
		return nil, err
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, err
	}
	out := map[doc.Ref]int64{}
	keys, decisions := map[int64][]doc.Ref{}, map[int64][]doc.Ref{}
	states := map[string]bool{}
	for _, wf := range []workflow.Workflow{cfg.Workflow, cfg.ArcWorkflowOf()} {
		for _, s := range wf.States {
			states[s.Name] = true
		}
	}
	families := map[string]bool{}
	if reg != nil {
		for _, s := range reg.AllSpecs() {
			f, _, _ := strings.Cut(s.Name, ".")
			families[f] = true
		}
	}
	var gone []doc.Ref
	for _, r := range refs {
		switch r.Kind {
		case "ticket", "arc":
			if n, ok := keyNumber(wsKey+"-", r.Name); ok {
				keys[n] = append(keys[n], r)
			}
		case "decision":
			if n, ok := keyNumber(wsKey+"-D", r.Name); ok {
				decisions[n] = append(decisions[n], r)
			}
		case "state":
			if !states[r.Name] {
				gone = append(gone, r)
			}
		case "operation":
			if f, _, _ := strings.Cut(r.Name, "."); reg != nil && families[f] {
				if _, ok := reg.Spec(r.Name); !ok {
					out[r] = doc.Gone
				}
			}
		}
	}
	if len(gone) > 0 {
		var seq int64
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ? AND type = 'config.changed'",
			c.WS).Scan(&seq); err != nil {
			return nil, err
		}
		for _, r := range gone {
			out[r] = seq
		}
	}
	if len(keys) > 0 {
		changed, err := ticketsChanged(c, &cfg, keys)
		if err != nil {
			return nil, err
		}
		for n, rs := range keys {
			for _, r := range rs {
				out[r] = changed[n]
			}
		}
	}
	if len(decisions) > 0 {
		args := append(slices.Clone(decisionEvents), c.WS)
		for n := range decisions {
			args = append(args, n)
		}
		rows, err := c.Q.QueryContext(c.Ctx, `SELECT d.number, MAX(e.seq) FROM decision d JOIN event e ON e.workspace_id = d.workspace_id
			AND e.object_id = d.id AND e.type || '' IN (`+placeholders(len(decisionEvents))+`)
			WHERE d.workspace_id = ? AND d.number IN (`+placeholders(len(decisions))+`) GROUP BY d.number`, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var n, seq int64
			if err := rows.Scan(&n, &seq); err != nil {
				return nil, err
			}
			for _, r := range decisions[n] {
				out[r] = seq
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ticketsChanged is when each ticket of c.WS whose number keys holds last
// changed as a document reads it, by number, in two queries: its last move
// into or out of a done or closed state, so a reopen as much as a close
// (R339); for an arc also its sending back, or its move out of a review
// state. A ticket not found, or one that has not changed, is absent.
func ticketsChanged(c *core.Cmd, cfg *workflow.Config, keys map[int64][]doc.Ref) (map[int64]int64, error) {
	args := []any{c.WS}
	for n := range keys {
		args = append(args, n)
	}
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT id, number, type FROM ticket WHERE workspace_id = ? AND number IN ("+placeholders(len(keys))+")", args...)
	if err != nil {
		return nil, err
	}
	type found struct {
		n   int64
		typ string
	}
	byID := map[string]found{}
	for rows.Next() {
		var id string
		var f found
		if err := rows.Scan(&id, &f.n, &f.typ); err != nil {
			rows.Close()
			return nil, err
		}
		byID[id] = f
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := map[int64]int64{}
	if len(byID) == 0 {
		return out, nil
	}
	ids := []any{c.WS}
	for id := range byID {
		ids = append(ids, id)
	}
	// +seq sorts the tickets' few events, where SQLite would read the
	// workspace's every one in the order of seq.
	rows, err = c.Q.QueryContext(c.Ctx, `SELECT object_id, seq, type, payload FROM event WHERE workspace_id = ?
		AND object_id IN (`+placeholders(len(byID))+`) AND type || '' IN ('ticket.transitioned', 'ticket.sent_back') ORDER BY +seq DESC`, ids...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, typ, payload string
		var seq int64
		if err := rows.Scan(&id, &seq, &typ, &payload); err != nil {
			return nil, err
		}
		f := byID[id]
		if _, ok := out[f.n]; ok {
			continue
		}
		arc := f.typ == cfg.ArcType()
		if typ == "ticket.sent_back" {
			if arc {
				out[f.n] = seq
			}
			continue
		}
		var move struct{ From, To string }
		if err := json.Unmarshal([]byte(payload), &move); err != nil {
			return nil, err
		}
		wf := cfg.ForType(f.typ)
		ended := func(name string) bool {
			s, ok := wf.StateByName(name)
			return ok && (s.Category == workflow.CategoryDone || s.Category == workflow.CategoryClosed)
		}
		from, ok := wf.StateByName(move.From)
		if ended(move.From) || ended(move.To) || arc && ok && from.Category == workflow.CategoryReview {
			out[f.n] = seq
		}
	}
	return out, rows.Err()
}

// placeholders is n comma-separated parameters for an IN list.
func placeholders(n int) string { return strings.TrimSuffix(strings.Repeat("?, ", n), ", ") }

// keyNumber is the number of a key with prefix, as PA-12's 12 after "PA-".
func keyNumber(prefix, key string) (int64, bool) {
	s, ok := strings.CutPrefix(key, prefix)
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil && n > 0
}
