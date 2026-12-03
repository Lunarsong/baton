package ticket_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// autoFile files a ticket with assign auto as c and returns its state and
// the auto_not_ready warning's detail ("" when there is none).
func (w *world) autoFile(c *apitest.Client, b body) (string, string) {
	w.t.Helper()
	w.keys++
	b["assign"], b["idempotency_key"] = "auto", fmt.Sprintf("auto:%d", w.keys)
	if _, ok := b["title"]; !ok {
		b["title"] = apitest.NextTitle(w.t)
	}
	b["summary"] = body{"goal": "Order totals follow the decided rule for discount codes with gift cards."}
	var out api.TicketCreateOut
	c.Call("ticket.create", apitest.P{"ws": apitest.PA}, b).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	key := out.Ticket.Key
	detail := ""
	for _, x := range out.Warnings {
		if x.Code == api.WarnAutoNotReady {
			detail = x.Detail
		}
	}
	return w.get(w.lead, key, nil).Ticket.State, detail
}

// autoPreview is assignee.suggest's files_in for the draft autoFile files,
// asked as c: the state and why the ready state keeps it out.
func (w *world) autoPreview(c *apitest.Client, b body) (string, string) {
	w.t.Helper()
	d := body{"text": "Order totals with discount codes and gift cards", "summary": body{"goal": "Order totals follow the decided rule for discount codes with gift cards."}}
	for k, v := range b {
		d[k] = v
	}
	var out api.AssigneeSuggestOut
	c.Call("assignee.suggest", apitest.P{"ws": apitest.PA}, d).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	if out.FilesIn == nil {
		w.t.Fatalf("%s's assignee.suggest for a draft has no files_in", c.Handle)
	}
	if len(out.FilesIn.Why) > api.AutoFilingWhyMax {
		w.t.Errorf("files_in's why is %d bytes, over %d", len(out.FilesIn.Why), api.AutoFilingWhyMax)
	}
	return out.FilesIn.State, out.FilesIn.Why
}

// TestAssignAutoReadyMove: assign auto files in Ready only through the move
// ticket.transition would let its creator make: a member without the
// edge's allowed role, an edge that requires a reason or a claim, which a
// create cannot give, and a full column each file the ticket in Backlog
// with auto_not_ready naming the guard; a member who holds the role files
// in Ready. A plain field Ready requires keeps a draft without it in
// Backlog, a template's draft too. assignee.suggest's files_in says the
// same of each draft before it is filed, as New ticket's preview shows
// it. Guard: assign_ready_move.
func TestAssignAutoReadyMove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		qa := w.HumanWithRoles("qa-1", apitest.Member, []string{"triager"}, apitest.PA)
		guards := func(g workflow.Guards) {
			w.changeConfig(apitest.PA, func(cfg *workflow.Config) { edgeOf(t, cfg, "backlog", "ready").Guards = g })
		}
		// The preview and the create, each of the same draft (draft makes a
		// fresh body for each: autoFile adds to it).
		wantDraft := func(c *apitest.Client, draft func() body, state, guard string) {
			t.Helper()
			pst, why := w.autoPreview(c, draft())
			if pst != state || (guard == "") != (why == "") || !strings.HasPrefix(why, guard) {
				t.Errorf("%s's preview of %v files in %s, why %q; want %s, naming %q", c.Handle, draft(), pst, why, state, guard)
			}
			st, detail := w.autoFile(c, draft())
			if st != state || (guard == "") != (detail == "") || !strings.Contains(detail, guard) {
				t.Errorf("%s's %v files in %s, auto_not_ready %q; want %s, naming %q", c.Handle, draft(), st, detail, state, guard)
			}
		}
		want := func(c *apitest.Client, state, guard string) {
			t.Helper()
			wantDraft(c, func() body { return body{} }, state, guard)
		}
		guards(workflow.Guards{AllowedRoles: []string{"triager"}})
		want(dev, "backlog", "role_not_held")
		want(qa, "ready", "")
		guards(workflow.Guards{AllowedRoles: []string{"triager"}, RequiresReason: true})
		want(qa, "backlog", "requires_reason")
		guards(workflow.Guards{RequiresClaim: true})
		want(qa, "backlog", "requires_claim")
		guards(workflow.Guards{})
		// A draft with no goal, which Ready requires, is previewed in Backlog.
		if st, why := w.autoPreview(qa, body{"summary": body{"notes": "No goal yet."}}); st != "backlog" || !strings.HasPrefix(why, "required_fields_missing") {
			t.Errorf("a draft with no goal is previewed in %s, why %q; want backlog, required_fields_missing", st, why)
		}
		// A plain field Ready requires: without it, Backlog; with it, Ready.
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			if cfg.Fields == nil {
				cfg.Fields = map[string]workflow.Field{}
			}
			cfg.Fields["component"] = workflow.Field{Type: "text", Max: 40}
			for i := range cfg.Workflow.States {
				if cfg.Workflow.States[i].Name == "ready" {
					cfg.Workflow.States[i].RequiredFields = append(cfg.Workflow.States[i].RequiredFields, "component")
				}
			}
		})
		component := body{"component": "checkout"}
		want(qa, "backlog", "required_fields_missing")
		wantDraft(qa, func() body { return body{"fields": component} }, "ready", "")
		// A template's draft: its type is the template's target, its own
		// fields join the config's, and Ready's required field still counts.
		w.lead.Call("template.edit", apitest.P{"ws": apitest.PA, "key": "checkout-bug"}, body{"idempotency_key": "auto:tpl", "target_kind": "ticket", "target": "bug",
			"fields": []body{{"name": "repro", "type": "text"}}, "sections": []body{}, "activate": true}).WantStatus(t, http.StatusOK)
		repro := "Pay with a code and a gift card."
		wantDraft(qa, func() body { return body{"template": "checkout-bug", "fields": body{"repro": repro}} }, "backlog", "required_fields_missing")
		wantDraft(qa, func() body {
			return body{"template": "checkout-bug", "fields": body{"repro": repro, "component": "checkout"}}
		}, "ready", "")
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			cfg.Columns = map[string]workflow.Column{"ready": {WIP: 1}}
		})
		wantDraft(qa, func() body { return body{"fields": component} }, "backlog", "wip_limit_reached")
	})
}

// TestAssignAutoArc: an arc with assign auto files in To shape through
// Shape this as ticket.transition judges it: a person on the web files it
// there at the arcs permission's edit, and not below it
// (arcs_permission_required); a person's token from the CLI does not
// (human_only); an agent
// whose connection holds the arcs permission at edit does once the
// workspace's agents_may_shape is on (R477), and not before.
func TestAssignAutoArc(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		edit := w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		cli := w.humanCLI("dev-1", apitest.PA)
		arc := func(c *apitest.Client, state, guard string) {
			t.Helper()
			// assignee.suggest's files_in judges the arc workflow, as the create does.
			if pst, why := w.autoPreview(c, body{"type": "arc"}); pst != state || !strings.HasPrefix(why, guard) {
				t.Errorf("%s's arc preview files in %s, why %q; want %s, naming %q", c.Handle, pst, why, state, guard)
			}
			st, detail := w.autoFile(c, body{"type": "arc"})
			if st != state || (guard == "") != (detail == "") || !strings.Contains(detail, guard) {
				t.Errorf("%s's arc files in %s, auto_not_ready %q; want %s, naming %q", c.Handle, st, detail, state, guard)
			}
		}
		arc(w.lead, "to-shape", "")
		// A member on the web below the arcs permission at edit may not
		// make Shape this; at edit it may.
		member := w.Human("dev-2", apitest.Member, apitest.PA)
		arc(member, "idea", "arcs_permission_required")
		w.setArcs("dev-2", "edit")
		arc(member, "to-shape", "")
		arc(cli, "idea", "human_only")
		arc(edit, "idea", "human_only")
		on := true
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) { cfg.AgentsMayShape = &on })
		arc(edit, "to-shape", "")
	})
}
