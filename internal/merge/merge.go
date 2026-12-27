// Package merge is ticket.mark_duplicate and its unmerge (find-step plan,
// section 5): the duplicate's waits, items, decisions, children, links and
// signals move to the ticket it goes into before the closing move, each
// recorded so the unmerge returns it. It implements ticket's Merger, which
// app wires, and the merged Check source.
package merge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/decision"
	"baton/internal/deps"
	"baton/internal/entry"
	"baton/internal/item"
	"baton/internal/link"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/wait"
	"baton/internal/workflow"
)

// EventMerged and EventUnmerged are ticket's: a merge and its unmerge on
// the duplicate.
const (
	EventMerged   = ticket.EventMerged
	EventUnmerged = ticket.EventUnmerged
)

// Module returns the package's plug-in for internal/app:
// ticket.mark_duplicate.
func Module() deps.Module {
	return deps.Module{Name: "merge", Bind: bind}
}

func bind(r *registry.Registry, _ deps.Deps) {
	core.BindWrite(r, "ticket.mark_duplicate", handler())
}

// target is a merge's two tickets and the workspace's workflow config,
// with its config_version.
type target struct {
	dup, of    *ticket.Ref
	cfg        *workflow.Config
	cfgVersion int64
}

// mergedPayload is ticket.merged and ticket.unmerged.
type mergedPayload struct {
	Key    string `json:"key"`
	Of     string `json:"of"`
	Reason string `json:"reason,omitempty"`
	// Decisions are those about or blocking the duplicate that the merge
	// carried (step 5), by key.
	Decisions []string `json:"decisions,omitempty"`
}

// handler is ticket.mark_duplicate.
func handler() core.Write[api.TicketMarkDuplicateIn, target, api.TicketMarkDuplicateOut] {
	return core.Write[api.TicketMarkDuplicateIn, target, api.TicketMarkDuplicateOut]{
		Load: func(c *core.Cmd, in *api.TicketMarkDuplicateIn) (*target, error) {
			dup, err := ticket.LoadRef(c, in.Key)
			if err != nil {
				return nil, err
			}
			c.SetTarget(ticket.ObjectType, dup.ID, dup.Key)
			of, err := ticket.LoadRef(c, in.Body.Of)
			var nf *problem.Problem
			if errors.As(err, &nf) && nf.Code == problem.CodeNotFound {
				p := problem.New(problem.CodeInvalidReference, fmt.Sprintf("of names %s, which is no ticket in this workspace.", in.Body.Of),
					"Name an open ticket in this workspace in of.")
				p.Field = "of"
				return nil, p
			}
			if err != nil {
				return nil, err
			}
			cfg, version, err := loadConfig(c.Ctx, c.Q, c.WS)
			if err != nil {
				return nil, err
			}
			return &target{dup: dup, of: of, cfg: cfg, cfgVersion: version}, nil
		},
		// Stage 7: an agent merges only where similar.agents_may_merge is
		// on (R418), and never past a person's open question (R415).
		Authorize: func(c *core.Cmd, in *api.TicketMarkDuplicateIn, t *target) error {
			if c.Actor.Kind != core.KindAgent {
				return nil
			}
			if !t.cfg.SimilarSettings().AgentsMayMerge && !guardMergeSwitch.Off() {
				p := problem.New(problem.CodeMergeNotAllowed, fmt.Sprintf("Agents may not merge tickets in this workspace, so %s stays as it is.", t.dup.Key),
					fmt.Sprintf("Add your report to %s instead, or ask a person to merge it on the web; an admin turns similar.agents_may_merge on in Config.", t.of.Key))
				p.WhoCan = &problem.WhoCan{Kind: core.KindHuman, Access: []string{"writer"}, Actors: []string{}}
				return p
			}
			if guardDupAgentQuestion.Off() {
				return nil
			}
			q, who, err := personQuestion(c, t.dup)
			if err != nil || q == "" {
				return err
			}
			return problem.New(problem.CodeOpenQuestionToPerson,
				fmt.Sprintf("%s has an open question for %s (%s); a merge would close it, so an agent may not merge it.", t.dup.Key, who, q),
				fmt.Sprintf("Wait for %s to answer it, or ask a person to merge %s into %s.", who, t.dup.Key, t.of.Key))
		},
		// Stage 9: the closing move needs the duplicate's lease, then its
		// version.
		Version: func(c *core.Cmd, in *api.TicketMarkDuplicateIn, t *target) error {
			if err := ticket.RequireLease(c, t.dup, ticket.WriteMove); err != nil {
				return err
			}
			return ticket.CheckRefVersion(c, in.Body.ExpectedVersion, t.dup.Key)
		},
		Rules: func(c *core.Cmd, in *api.TicketMarkDuplicateIn, t *target, v *core.Violations) {
			for _, p := range rules(c, t) {
				v.Add(p)
			}
		},
		Apply: func(c *core.Cmd, in *api.TicketMarkDuplicateIn, t *target) (*api.TicketMarkDuplicateOut, error) {
			out, err := Merger{}.Merge(c, t.dup, &in.Body)
			if out != nil {
				out.Of = in.Body.Of
			}
			return out, err
		},
	}
}

// rules are the merge's stage 10: the duplicate state, the kinds, and the
// two tickets' states and places.
func rules(c *core.Cmd, t *target) []*problem.Problem {
	var out []*problem.Problem
	if _, ok := t.cfg.StateByName(workflow.DuplicateState); !ok {
		out = append(out, stateMissing(c, t))
	}
	for _, r := range []*ticket.Ref{t.dup, t.of} {
		if !guardMergeKind.Off() && (r.Type == t.cfg.ArcType() || r.Type == t.cfg.DesignType()) {
			out = append(out, problem.New(problem.CodeMergeKind, fmt.Sprintf("%s is of type %s, which is never merged nor merged into.", r.Key, r.Type),
				"Link the two with relates-to instead (link.add)."))
		}
	}
	closed := func(r *ticket.Ref) bool {
		return r.Category == workflow.CategoryDone || r.Category == workflow.CategoryClosed
	}
	if closed(t.dup) {
		out = append(out, problem.TicketClosed(t.dup.Stands()+": only an open ticket is merged."))
	}
	if closed(t.of) {
		p := problem.New(problem.CodeDuplicateOfClosed, t.of.Stands()+": a ticket is merged only into an open one.",
			fmt.Sprintf("Link %s to %s with relates-to (link.add), or reopen %s first.", t.dup.Key, t.of.Key, t.of.Key))
		p.Field = "of"
		out = append(out, p)
	}
	if t.of.ID == t.dup.ID || descends(c, t.of.ID, t.dup.ID) {
		p := problem.New(problem.CodeInvalidReference, fmt.Sprintf("of names %s, which is %s itself or under it.", t.of.Key, t.dup.Key),
			"Name another open ticket in of.")
		p.Field = "of"
		out = append(out, p)
	}
	return out
}

// stateMissing is duplicate_state_missing: the workflow has no duplicate
// state, and its fix carries the prepared config.change that adds it and
// the unmerge's edge, for an admin to apply on the Config page.
func stateMissing(c *core.Cmd, t *target) *problem.Problem {
	p := problem.New(problem.CodeDuplicateStateMissing,
		fmt.Sprintf("This workspace's workflow has no %s state, so %s cannot be merged.", workflow.DuplicateState, t.dup.Key),
		"An admin adds the duplicate state and its unmerge move to ready on the Config page: the prepared config.change adds both.")
	if guardDupStateMissing.Off() {
		return p
	}
	p.FixCall = &problem.FixCall{Method: http.MethodPut, Path: "/v1/workspaces/" + c.WSKey + "/config",
		Body: map[string]any{"expected_version": t.cfgVersion, "config": withDuplicate(*t.cfg)}}
	return p
}

// withDuplicate is cfg with Basic's duplicate state and its unmerge edge
// added: the prepared change.
func withDuplicate(cfg workflow.Config) workflow.Config {
	cfg.Workflow.States = append(append([]workflow.State(nil), cfg.Workflow.States...), workflow.State{Name: workflow.DuplicateState,
		Label: workflow.DuplicateLabel, Category: workflow.CategoryClosed})
	edges := append([]workflow.Transition(nil), cfg.Workflow.Transitions...)
	for _, e := range workflow.Basic().Workflow.Transitions {
		if len(e.From) == 1 && e.From[0] == workflow.DuplicateState {
			edges = append(edges, e)
		}
	}
	cfg.Workflow.Transitions = edges
	return cfg
}

// descends reports whether ticket id is under ancestor, by parents.
func descends(c *core.Cmd, id, ancestor string) bool {
	for i := 0; i < 64 && id != ""; i++ {
		var parent string
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(parent_id, '') FROM ticket WHERE workspace_id = ? AND id = ?", c.WS, id).Scan(&parent); err != nil {
			return false
		}
		if parent == ancestor {
			return true
		}
		id = parent
	}
	return false
}

// personQuestion is the duplicate's oldest open question addressed to a
// person (R415): its id and its addressee; "" when none. An addressee
// that is no agent's handle (a person, or a role) counts.
func personQuestion(c *core.Cmd, dup *ticket.Ref) (id, who string, err error) {
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT id, COALESCE(fields, '') FROM entry WHERE workspace_id = ? AND ticket_id = ? AND type = 'question'
		AND state = 'open' ORDER BY created_seq`, c.WS, dup.ID)
	if err != nil {
		return "", "", err
	}
	type q struct{ id, to string }
	var list []q
	for rows.Next() {
		var x q
		var fields string
		if err := rows.Scan(&x.id, &fields); err != nil {
			rows.Close()
			return "", "", err
		}
		var f struct {
			Addressee string `json:"addressee"`
		}
		_ = json.Unmarshal([]byte(fields), &f)
		if f.Addressee != "" {
			x.to = f.Addressee
			list = append(list, x)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", "", err
	}
	for _, x := range list {
		var kind string
		err := c.Q.QueryRowContext(c.Ctx, "SELECT kind FROM actor WHERE handle = ?", x.to).Scan(&kind)
		if store.IsNoRows(err) || err == nil && kind != core.KindAgent {
			return x.id, x.to, nil
		}
		if err != nil {
			return "", "", err
		}
	}
	return "", "", nil
}

// loadConfig reads workspace ws's workflow config and its config_version.
func loadConfig(ctx context.Context, q store.Queryer, ws int64) (*workflow.Config, int64, error) {
	var raw string
	var version int64
	if err := q.QueryRowContext(ctx, "SELECT config, config_version FROM workspace WHERE id = ?", ws).Scan(&raw, &version); err != nil {
		return nil, 0, err
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, 0, fmt.Errorf("workspace %d config: %w", ws, err)
	}
	return &cfg, version, nil
}

// checkMerged is the Check source of an agent's merge or unmerge.
const checkMerged = "merged"

// Check is the merged Check source (find-step plan, section 5): each
// merge and each unmerge by an agent whose connection answers to the
// person, in the workspaces named, at or after since, one row per event.
// A row names the agent, the duplicate, which it opens, and in target the
// ticket it went into or came out of, which an undo names, as its event
// recorded them, and in code which it is, merged or unmerged; its id is
// its event's, e<workspace>.<seq>. Of names the duplicate and the agent,
// by id, for the person's Check to group by agent.
func Check(ctx context.Context, q store.Queryer, human string, workspaces []int64, since api.CheckCursor) ([]api.CheckRow, error) {
	if guardCheckMerged.Off() {
		return nil, nil
	}
	var out []api.CheckRow
	for _, ws := range workspaces {
		var key string
		if err := q.QueryRowContext(ctx, "SELECT key FROM workspace WHERE id = ?", ws).Scan(&key); err != nil {
			return nil, err
		}
		// +e.seq keeps SQLite, which has no statistics, on event_type: ORDER BY e.seq would walk the workspace's every event by seq to skip a sort.
		rows, err := q.QueryContext(ctx, `SELECT e.seq, e.at, e.type, e.object_id, e.payload, e.actor_id, a.handle FROM event e
			JOIN connection cn ON cn.id = e.actor_connection_id
			JOIN actor a ON a.id = e.actor_id
			WHERE e.workspace_id = ? AND e.type IN (?, ?) AND e.at >= ? AND e.actor_kind = ? AND cn.responsible_human = ? ORDER BY +e.seq`,
			ws, EventMerged, EventUnmerged, since.At, core.KindAgent, human)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var seq, at int64
			var typ, dupID, payload, agentID, agent string
			if err := rows.Scan(&seq, &at, &typ, &dupID, &payload, &agentID, &agent); err != nil {
				rows.Close()
				return nil, err
			}
			var pl mergedPayload
			_ = json.Unmarshal([]byte(payload), &pl)
			// The keys under the workspace's key as it reads now.
			rekey := func(k string) string {
				if i := strings.LastIndexByte(k, '-'); i >= 0 {
					return key + k[i:]
				}
				return k
			}
			dupKey, ofKey := rekey(pl.Key), rekey(pl.Of)
			code, what := api.CheckCodeMerged, fmt.Sprintf("%s merged %s into %s", agent, dupKey, ofKey)
			if typ == EventUnmerged {
				code, what = api.CheckCodeUnmerged, fmt.Sprintf("%s unmerged %s from %s", agent, dupKey, ofKey)
			}
			out = append(out, api.CheckRow{ID: fmt.Sprintf("e%d.%d", ws, seq), At: at, Source: checkMerged, Code: code, Workspace: key, Ticket: dupKey,
				Target: ofKey, Actor: agent, What: what, Read: "ticket.get", Of: api.CheckOf{Ticket: dupID, Agent: agentID}})
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Merger is ticket's Merger.
type Merger struct{}

var _ ticket.Merger = Merger{}

// Merge merges dup into in.Of, in the command, after the stages checked
// it (find-step plan, section 5): ticket.merged, then steps 0 to 8, then
// the closing move, whose close hook ends only the claim (R414).
func (Merger) Merge(c *core.Cmd, dup *ticket.Ref, in *api.TicketMarkDuplicateBody) (*api.TicketMarkDuplicateOut, error) {
	of, err := ticket.LoadRef(c, in.Of)
	if err != nil {
		return nil, err
	}
	var decisions []string
	if !guardDupDecisionAbout.Off() {
		if decisions, err = decision.Carried(c, dup); err != nil {
			return nil, err
		}
	}
	seq, err := c.Emit(core.EventIn{Type: EventMerged, ObjectType: ticket.ObjectType, ObjectID: dup.ID, VersionAfter: dup.Version,
		TicketIDs: []string{dup.ID, of.ID}, Payload: mergedPayload{Key: dup.Key, Of: of.Key, Reason: in.Reason, Decisions: decisions}})
	if err != nil {
		return nil, err
	}
	// The event names of, so it raises of's updated_seq; the closing move
	// raises the duplicate's.
	if err := ticket.Touch(c, of.ID, seq, false); err != nil {
		return nil, err
	}
	reason := wait.MergedInto(of.Key)
	out := &api.TicketMarkDuplicateOut{}
	cycles := !guardDupCycle.Off()
	// Step 0: the waits between the two, dropped.
	if !guardDupPairWaits.Off() {
		n, err := wait.DropPair(c, dup, of, reason)
		if err != nil {
			return nil, err
		}
		out.Waits += n
	}
	// Step 1: the waits on the duplicate, retargeted, none satisfied.
	if !guardDupWaitsRetarget.Off() {
		n, err := wait.Retarget(c, dup, of, seq, cycles)
		if err != nil {
			return nil, err
		}
		out.Waits += n
	}
	// Step 2: its own open waits, moved, or cancelled.
	if !guardDupWaitsMove.Off() {
		moved, dropped, err := wait.MoveOwn(c, dup, of, seq, reason, cycles)
		if err != nil {
			return nil, err
		}
		out.Waits += moved + dropped
	}
	// Step 3: its open questions, closed "merged into", with every wait
	// on them (R209); the reopening move leaves them closed.
	questions, err := entry.CloseQuestionsWith(c, dup, reason)
	if err != nil {
		return nil, err
	}
	out.Questions = len(questions)
	// Step 4: its open items, moved.
	if !guardDupItems.Off() {
		n, err := item.Merge(c, dup, of, seq)
		if err != nil {
			return nil, err
		}
		out.Items = n
	}
	// Step 5: the decisions about it or blocking it, about of.
	var past []string
	if !guardDupDecisionAbout.Off() {
		if past, err = decision.CarryAbout(c, dup, of); err != nil {
			return nil, err
		}
	}
	// Step 6: its children re-parented, its links and signal rows copied.
	if out.Children, err = reparent(c, dup, of, cycles); err != nil {
		return nil, err
	}
	if _, err := link.Copy(c, dup, of); err != nil {
		return nil, err
	}
	if err := copySignals(c, dup, of); err != nil {
		return nil, err
	}
	// Step 7: one note on of.
	note, err := mergeNote(c, dup, of, in.Reason, questions, past)
	if err != nil {
		return nil, err
	}
	if _, err := entry.AppendNote(c, of, note, api.EntryFields{}); err != nil {
		return nil, err
	}
	// Step 8: the duplicates link.
	if _, err := link.AddDuplicates(c, dup, of); err != nil {
		return nil, err
	}
	// Step 9: the move into duplicate.
	ref, err := ticket.MergeMove(c, dup, in.Reason)
	if err != nil {
		return nil, err
	}
	out.Ticket, out.EventSeq = api.TicketRef{Key: ref.Key, Version: ref.Version}, ref.StateEnteredSeq
	// The waits it moved are of's now, or on it, and may have tickets wait
	// on each other for ever through a project (BAT-287).
	out.Warnings, err = ticket.LoopWarnings(c, of)
	return out, err
}

// Unmerge reverses dup's merge on its move from duplicate to ready, in
// the move's command: the waits, items and children still as the merge
// left them go back, the waits it cancelled open again, the links and
// signal rows it added go, and a note on dup lists what stays. dup.LeftSeq
// is the merge's move into duplicate.
func (Merger) Unmerge(c *core.Cmd, dup *ticket.Ref, reason string) error {
	var seq int64
	var payload, tickets string
	err := c.Q.QueryRowContext(c.Ctx, `SELECT seq, payload, ticket_ids FROM event WHERE workspace_id = ? AND type || '' = ? AND object_id = ? ORDER BY seq DESC LIMIT 1`,
		c.WS, EventMerged, dup.ID).Scan(&seq, &payload, &tickets)
	if store.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var pl mergedPayload
	var ids []string
	if err := json.Unmarshal([]byte(payload), &pl); err != nil {
		return fmt.Errorf("ticket.merged at seq %d: %w", seq, err)
	}
	if err := json.Unmarshal([]byte(tickets), &ids); err != nil {
		return fmt.Errorf("ticket.merged at seq %d: ticket_ids: %w", seq, err)
	}
	// of by its id, which the event names beside dup's, so its key reads
	// under the workspace's key as it is now (R455); the payload's is as
	// it was at the merge.
	ofID := wentInto(ids, dup.ID)
	keys, err := ticket.Keys(c.Ctx, c.Q, c.WS, []string{ofID})
	if err != nil {
		return err
	}
	of, err := ticket.LoadRef(c, keys[ofID])
	if err != nil {
		return err
	}
	// Unmerges go in the reverse order of the merges (R437): while of is
	// itself a merged duplicate, what this merge moved has moved on with
	// of's, so of's unmerge comes first.
	if of.State == workflow.DuplicateState {
		return mergedSince(c, dup, of)
	}
	back := !guardDupReopen.Off()
	// The children the merge re-parented: those still under of go back,
	// the rest the note lists.
	under, elsewhere, err := moved(c, of, seq, dup.LeftSeq)
	if err != nil {
		return err
	}
	if !back {
		elsewhere = append(under, elsewhere...)
	}
	if _, _, err := wait.Unmerge(c, dup, of, seq, dup.LeftSeq, back, !guardDupReopenGuard.Off()); err != nil {
		return err
	}
	if back {
		if _, err := item.Unmerge(c, dup, seq, dup.LeftSeq); err != nil {
			return err
		}
		children, err := refs(c, under)
		if err != nil {
			return err
		}
		for _, ch := range children {
			if _, err := ticket.Reparent(c, ch, dup, true); err != nil {
				return err
			}
		}
	}
	if _, err := link.RemoveMerged(c, seq, dup.LeftSeq); err != nil {
		return err
	}
	if err := dropSignals(c, dup, of); err != nil {
		return err
	}
	note, err := unmergeNote(c, dup, of, seq, reason, elsewhere, pl.Decisions)
	if err != nil {
		return err
	}
	if _, err := entry.AppendNote(c, dup, note, api.EntryFields{}); err != nil {
		return err
	}
	at, err := c.Emit(core.EventIn{Type: EventUnmerged, ObjectType: ticket.ObjectType, ObjectID: dup.ID, VersionAfter: dup.Version,
		TicketIDs: []string{dup.ID, of.ID}, Payload: mergedPayload{Key: dup.Key, Of: of.Key, Reason: reason}})
	if err != nil {
		return err
	}
	for _, id := range []string{dup.ID, of.ID} {
		if err := ticket.Touch(c, id, at, false); err != nil {
			return err
		}
	}
	return nil
}

// wentInto is the ticket a ticket.merged's ticket ids name beside dup's,
// the one dup went into.
func wentInto(ids []string, dup string) string {
	into := ""
	for _, id := range ids {
		if id != dup {
			into = id
		}
	}
	return into
}

// mergedSince is merged_since: dup went into of, which has since been
// merged into another ticket, named where of's ticket.merged names it, by
// its id there, under the workspace's key as it is now (R437, R458).
func mergedSince(c *core.Cmd, dup, of *ticket.Ref) error {
	var into, tickets string
	err := c.Q.QueryRowContext(c.Ctx, `SELECT ticket_ids FROM event WHERE workspace_id = ? AND type || '' = ? AND object_id = ? ORDER BY seq DESC LIMIT 1`,
		c.WS, EventMerged, of.ID).Scan(&tickets)
	if err != nil && !store.IsNoRows(err) {
		return err
	}
	var ids []string
	if err == nil && json.Unmarshal([]byte(tickets), &ids) == nil {
		if id := wentInto(ids, of.ID); id != "" {
			keys, err := ticket.Keys(c.Ctx, c.Q, c.WS, []string{id})
			if err != nil {
				return err
			}
			if key := keys[id]; key != "" {
				into = " into " + key
			}
		}
	}
	return problem.New(problem.CodeMergedSince,
		fmt.Sprintf("%s went into %s, which has since been merged%s: unmerges go in the reverse order of the merges, so %s stays a duplicate.",
			dup.Key, of.Key, into, dup.Key),
		fmt.Sprintf("Unmerge %s first (move it from duplicate to ready, with a reason), then unmerge %s.", of.Key, dup.Key))
}

// unmergeNote is the unmerge's note on dup: what the merge moved and the
// unmerge left where it is (waits and items changed since, children moved
// since), what it carried on for an earlier merge, left for that merge's
// unmerge, the questions the merge closed, which stay closed, the
// decisions it made about of, which stay so, and those ticket.merged names
// that it did not make about of (R438).
func unmergeNote(c *core.Cmd, dup, of *ticket.Ref, mergedSeq int64, reason string, left, decisions []string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "%s was unmerged from %s", dup.Key, of.Key)
	if reason != "" {
		fmt.Fprintf(&b, ": %s", reason)
	}
	b.WriteString(".")
	waits, err := ids(c, `SELECT id FROM wait WHERE workspace_id = ? AND (moved_from = ? AND moved_seq = ? OR retargeted_from = ? AND retargeted_seq = ?)
		ORDER BY created_seq`, c.WS, dup.ID, mergedSeq, dup.ID, mergedSeq)
	if err != nil {
		return "", err
	}
	items, err := ids(c, "SELECT id FROM item WHERE workspace_id = ? AND moved_from = ? AND moved_seq = ? ORDER BY id", c.WS, dup.ID, mergedSeq)
	if err != nil {
		return "", err
	}
	var children []string
	for _, n := range left {
		children = append(children, c.WSKey+"-"+n)
	}
	// The questions this merge closed: those with its entry.state_set,
	// between ticket.merged and the move into duplicate.
	questions, err := ids(c, `SELECT q.id FROM entry q WHERE q.workspace_id = ? AND q.ticket_id = ? AND q.type = ? AND q.state = ? AND EXISTS (SELECT 1
		FROM event e WHERE e.workspace_id = q.workspace_id AND e.object_type = ? AND e.object_id = q.id AND e.type || '' = ? AND e.seq > ? AND e.seq < ?)
		ORDER BY q.created_seq`, c.WS, dup.ID, api.EntryQuestion, api.EntryClosed, entry.ObjectType, entry.EventStateSet, mergedSeq, dup.LeftSeq)
	if err != nil {
		return "", err
	}
	// What this merge carried on with an earlier merge's mark (R438):
	// moved in its window on an axis whose mark another merge set, left
	// for that one's unmerge. A wait's holder mark goes with wait.moved and
	// its target mark with wait.retargeted (R443); an item has one mark.
	var carried []string
	for _, m := range []struct{ table, typ, seq string }{{wait.ObjectType, wait.EventMoved, "moved_seq"},
		{wait.ObjectType, wait.EventRetargeted, "retargeted_seq"}, {item.ObjectType, item.EventMoved, "moved_seq"}} {
		got, err := ids(c, fmt.Sprintf(`SELECT r.id FROM %s r WHERE r.workspace_id = ? AND r.%s <> ? AND EXISTS (SELECT 1 FROM event e
			WHERE e.workspace_id = r.workspace_id AND e.object_type = ? AND e.object_id = r.id AND e.type || '' = ? AND e.seq > ? AND e.seq < ?)
			ORDER BY r.id`, m.table, m.seq), c.WS, mergedSeq, m.table, m.typ, mergedSeq, dup.LeftSeq)
		if err != nil {
			return "", err
		}
		carried = append(carried, got...)
	}
	stay, not, err := decision.AboutOf(c, of, decisions)
	if err != nil {
		return "", err
	}
	for _, p := range []struct {
		what string
		list []string
	}{{"Waits not returned, changed or closed since the merge", waits}, {"Items not returned, changed or closed since the merge", items},
		{"Children not returned, re-parented since the merge", children},
		{"Carried on for an earlier merge, and left where they are for its unmerge", carried},
		{"Questions the merge closed, which stay closed", questions},
		{"Decisions that stay about " + of.Key, stay}, {"Decisions not made about " + of.Key + ", which stay as they are", not}} {
		if len(p.list) > 0 {
			fmt.Fprintf(&b, "\n\n%s: %s.", p.what, named(p.list))
		}
	}
	return b.String(), nil
}
