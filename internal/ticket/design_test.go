package ticket_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/canon"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestDesignOneState (design-docs plan, section 3; R316 B; guard
// design_one_state): ForType gives the design type, by its configured name,
// one state in the backlog category and no moves, and leaves the arc type
// and every other type as they were. A document sits in that state, lists
// no move, and ticket.transition finds none.
func TestDesignOneState(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		// ForType itself, inside each engine's subtest, where guard-check
		// reads the case's result.
		for _, cfg := range []*workflow.Config{{}, {DesignTypeName: "spec"}} {
			typ := cfg.DesignType()
			wf := cfg.ForType(typ).Workflow
			if wf.Initial != workflow.DesignState || len(wf.States) != 1 || wf.States[0].Name != workflow.DesignState ||
				wf.States[0].Category != workflow.CategoryBacklog || len(wf.Transitions) != 0 {
				t.Errorf("ForType(%q): %+v, want the one state %s in backlog with no moves", typ, wf, workflow.DesignState)
			}
			if cfg.ForType("task") != cfg || cfg.ForType(cfg.ArcType()).Workflow.Initial != "idea" {
				t.Errorf("ForType changed a type other than %q", typ)
			}
		}
		if spec := (&workflow.Config{DesignTypeName: "spec"}); spec.ForType("design") != spec {
			t.Errorf("with design_type spec, the type design reads the config's workflow")
		}
		w := newWorld(t, engine)
		key := w.DesignTicket(t, apitest.PA, "Checkout design")
		var got struct {
			Ticket struct {
				State string `json:"state"`
			} `json:"ticket"`
			NextTransitions []workflow.Target `json:"next_transitions"`
		}
		w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Ticket.State != workflow.DesignState || len(got.NextTransitions) != 0 {
			t.Errorf("%s: state %q, next_transitions %+v; want %s and none", key, got.Ticket.State, got.NextTransitions, workflow.DesignState)
		}
		w.lead.Call("ticket.transition", apitest.P{"key": key}, body{"to": "ready", "expected_version": 1}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
	})
}

// TestDocTypeNotCreatable (design-docs plan, section 3; guard
// doc_type_create): ticket.create refuses the design type 422
// invalid_reference, naming doc.create, whether the config lists types or
// none, and by the design type's configured name; with design_type spec,
// design is an ordinary type again.
func TestDocTypeNotCreatable(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		n := 0
		create := func(typ string) *apitest.Response {
			n++
			return w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA},
				body{"idempotency_key": "PA:doc-type:" + strings.Repeat("x", n), "type": typ, "title": "Checkout design"})
		}
		refused := func(typ string) {
			t.Helper()
			p := create(typ).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
			if !strings.Contains(p.Fix, "doc.create") || p.Field != "type" {
				t.Errorf("ticket.create type %q: field %q, fix %q; want type, naming doc.create", typ, p.Field, p.Fix)
			}
		}
		refused("design") // Basic lists task and bug
		// config.change refuses a config that lists no types, so only a
		// stored older config reaches that case: written directly (R323).
		ctx := context.Background()
		var raw string
		if err := w.Store().R.QueryRowContext(ctx, "SELECT config FROM workspace WHERE key = ?", apitest.PA).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var stored map[string]any
		if err := json.Unmarshal([]byte(raw), &stored); err != nil {
			t.Fatal(err)
		}
		delete(stored, "types")
		b, err := canon.Marshal(stored)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Store().W.ExecContext(ctx, "UPDATE workspace SET config = ?, config_version = config_version + 1 WHERE key = ?",
			string(b), apitest.PA); err != nil {
			t.Fatal(err)
		}
		refused("design") // a config that lists no types takes any other
		create("bug").WantStatus(t, http.StatusCreated)
		var got struct {
			ConfigVersion int64          `json:"config_version"`
			Config        map[string]any `json:"config"`
		}
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		got.Config["types"], got.Config["design_type"] = []string{"task", "bug", "design"}, "spec"
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": got.Config}).
			WantStatus(t, http.StatusOK)
		refused("spec")
		create("design").WantStatus(t, http.StatusCreated)
	})
}

// TestDocTypeNotChangeable (design-docs plan, section 3; R323; R331; guard
// doc_type_create): ticket.update refuses a change of type to the design
// type or from it, and any type sent to a document, its own included,
// 422 invalid_reference on type, naming doc.create, as ticket.create
// does; the ticket keeps its type.
func TestDocTypeNotChangeable(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		bug := w.create(w.lead, apitest.PA, body{"type": "bug"})
		doc := w.DesignTicket(t, apitest.PA, "Checkout design")
		for _, c := range []struct{ key, to, kept string }{{bug, "design", "bug"}, {doc, "task", "design"}, {doc, "design", "design"}} {
			p := w.lead.Call("ticket.update", apitest.P{"key": c.key}, body{"expected_version": 1, "type": c.to}).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
			if !strings.Contains(p.Fix, "doc.create") || p.Field != "type" {
				t.Errorf("ticket.update %s to %q: field %q, fix %q; want type, naming doc.create", c.key, c.to, p.Field, p.Fix)
			}
			if got := w.get(w.lead, c.key, nil).Ticket.Type; got != c.kept {
				t.Errorf("%s: type %q after the refusal, want %q", c.key, got, c.kept)
			}
		}
	})
}

// TestDocNeverParent (R327, R331; guard doc_no_parent): no path makes a
// document a parent or a child. link.add's child-of and parent-of with a
// document at either end, and ticket.create naming a document as its
// parent, are each refused 422 invalid_reference, naming the document,
// with the one fix that names relates-to, and no ticket gets a parent.
// Two tickets still link as parent and child.
func TestDocNeverParent(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		bug := w.create(w.lead, apitest.PA, body{"type": "bug"})
		doc := w.DesignTicket(t, apitest.PA, "Checkout design")
		refused := func(what, field string, r *apitest.Response) {
			t.Helper()
			p := r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
			if !strings.Contains(p.Detail, doc) || !strings.Contains(p.Fix, "relates-to") || p.Field != field {
				t.Errorf("%s: field %q, detail %q, fix %q; want field %q, %s named and relates-to", what, p.Field, p.Detail, p.Fix, field, doc)
			}
		}
		for _, c := range []struct{ key, kind, target, field string }{
			{bug, "child-of", doc, "target"}, {bug, "parent-of", doc, "target"}, {doc, "child-of", bug, ""}, {doc, "parent-of", bug, ""}} {
			refused("link.add "+c.key+" "+c.kind+" "+c.target, c.field,
				w.lead.Call("link.add", apitest.P{"key": c.key}, body{"kind": c.kind, "target": c.target}))
		}
		refused("ticket.create under "+doc, "parent",
			w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Under a document", "parent": doc}))
		var parents int
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM ticket WHERE parent_id IS NOT NULL").
			Scan(&parents); err != nil {
			t.Fatal(err)
		}
		if parents != 0 {
			t.Errorf("%d tickets have a parent after the refusals, want 0", parents)
		}
		other := w.create(w.lead, apitest.PA, nil)
		w.lead.Call("link.add", apitest.P{"key": bug}, body{"kind": "child-of", "target": other}).WantStatus(t, http.StatusCreated)
	})
}

// TestDocNotClaimable (design-docs plan, section 4; R319; R323; guard
// doc_not_claimable): nobody claims a document. claim.take and
// claim.takeover, by an agent and by a person, are refused 409
// doc_not_claimable with no focus set, and record no claim; a takeover of
// a live claim on a document, as a store written before documents might
// hold, is refused too, and the holder keeps it. A claim on a ticket is
// taken.
func TestDocNotClaimable(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "host-1", "implementer", apitest.WithScopes("read", "write"))
		coord := w.Agent("coord-1", "host-2", "coordinator", apitest.WithScopes("read", "write"))
		bug := w.create(w.lead, apitest.PA, nil)
		doc := w.DesignTicket(t, apitest.PA, "Checkout design")
		refused := func(what string, r *apitest.Response) {
			t.Helper()
			p := r.WantProblem(t, http.StatusConflict, problem.CodeDocNotClaimable)
			if !strings.Contains(p.Detail, doc) || !strings.Contains(p.Fix, "doc.propose") {
				t.Errorf("%s: the refusal %q, fix %q; want %s named and doc.propose", what, p.Detail, p.Fix, doc)
			}
		}
		takeover := func(c *apitest.Client, claim string) *apitest.Response {
			return c.Call("claim.takeover", apitest.P{"key": doc}, body{"expected_claim_id": claim, "expected_claim_version": 1,
				"force": true, "reason": "Its holder stopped."})
		}
		type who struct {
			name string
			c    *apitest.Client
		}
		for _, s := range []who{{"an agent", impl}, {"a person", w.lead}} {
			refused(s.name+"'s claim.take", s.c.Call("claim.take", apitest.P{"key": doc}, body{}))
			refused(s.name+"'s claim.takeover", takeover(s.c, "c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"))
		}
		var claims int
		if err := w.Store().R.QueryRowContext(ctx, `SELECT COUNT(*) FROM claim c JOIN ticket t
			ON t.workspace_id = c.workspace_id AND t.id = c.ticket_id WHERE t.type = 'design'`).Scan(&claims); err != nil {
			t.Fatal(err)
		}
		if claims != 0 {
			t.Errorf("%d claims on %s, want none", claims, doc)
		}
		var held struct {
			Claim string `json:"claim"`
		}
		impl.Call("claim.take", apitest.P{"key": bug}, body{}).WantSuccess(t).JSON(t, &held)
		if _, err := w.Store().W.ExecContext(ctx, `UPDATE claim SET ticket_id = (SELECT id FROM ticket WHERE type = 'design')
			WHERE id = ?`, held.Claim); err != nil {
			t.Fatal(err)
		}
		for _, s := range []who{{"an agent", coord}, {"a person", w.lead}} {
			refused(s.name+"'s takeover of a live claim", takeover(s.c, held.Claim))
		}
		var state string
		if err := w.Store().R.QueryRowContext(ctx, "SELECT state FROM claim WHERE id = ?", held.Claim).Scan(&state); err != nil {
			t.Fatal(err)
		}
		if state != "active" {
			t.Errorf("the live claim on %s is %s after the refusals, want active", doc, state)
		}
	})
}
