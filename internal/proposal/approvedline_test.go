package proposal_test

import (
	"context"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/proposal"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestApprovedLine: once approved, a proposal's line says what the
// approval did and nothing read of the workspace since: a member's update
// without what they hold now, a config change by name. One who may not
// read the proposal, and a stored body that no longer decodes, get none.
func TestApprovedLine(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("dev", apitest.Member, apitest.PA)
		member := w.proposed(w.coord, apitest.PA, "member.update", map[string]string{"handle": "impl-1"}, body{"expected_version": 1, "roles": []string{"reviewer"}})
		w.lead.Call("member.update", w.params(member), w.approval(member)).WantStatus(t, http.StatusOK)
		cfg, v := w.labelsConfig(apitest.PA, "needs-copy")
		config := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(config)).WantStatus(t, http.StatusOK)
		line := func(who, key string) string {
			t.Helper()
			a := &core.Actor{ID: w.ActorID(who), Handle: who, Kind: core.KindHuman, Cred: core.CredWebSession}
			got, err := proposal.ApprovedLine(context.Background(), w.Store().R, a, w.WS(apitest.PA), apitest.PA, key)
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
		if got, want := line("lead", member), "Give impl-1 in PA roles reviewer"; got != want {
			t.Errorf("%s: %q, want %q", member, got, want)
		}
		if got, want := line("lead", config), "Change PA's config"; got != want {
			t.Errorf("%s: %q, want %q", config, got, want)
		}
		if got := line("dev", config); got != "" {
			t.Errorf("dev, who may not read %s, is told %q", config, got)
		}
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE proposal SET body = ? WHERE workspace_id = ? AND operation = ?",
			"{", w.WS(apitest.PA), "config.change"); err != nil {
			t.Fatal(err)
		}
		if got := line("lead", config); got != "" {
			t.Errorf("an undecodable %s reads %q, want nothing", config, got)
		}
	})
}

// TestApprovedLineSaysWhatWasDone: the line of each other operation once
// approved. An item is not named by the words the approval gave it, and
// arcs.move names only the moves the approval made, not one unticked or
// refused. pat, a member who may approve none but the item's, is told
// nothing of the rest.
func TestApprovedLineSaysWhatWasDone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("pat", apitest.Member, apitest.PA)
		var tk api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("t"), "title": "Totals wrong"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		item := func(op string, change body) string {
			t.Helper()
			var it api.ItemAddOut
			w.lead.Call("item.add", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": w.key("i"), "text": "Reproduce the bug", "owner": "impl-1"}).
				WantStatus(t, http.StatusCreated).JSON(t, &it)
			change["expected_version"] = 1
			p := w.proposed(w.coord, apitest.PA, op, map[string]string{"key": tk.Ticket.Key, "id": it.Item.ID}, change)
			w.lead.Call(op, w.params(p), w.approval(p)).WantStatus(t, http.StatusOK)
			return p
		}
		reworded := item("item.update", body{"fields": body{"text": "Reproduce it on a clean install"}})
		dropped := item("item.update", body{"state": "dropped", "reason": "Not needed."})
		a, b, c := w.arc("Checkout redesign"), w.arc("Seats for four"), w.arc("Gift cards")
		shape := func(key string) body { return body{"key": key, "to": "to-shape", "expected_version": 1} }
		arcs := w.proposed(w.coord, apitest.PA, "arcs.move", nil, body{"moves": []body{shape(a), shape(b), shape(c)}})
		w.lead.Call("ticket.update", apitest.P{"key": c}, body{"idempotency_key": w.key("u"), "expected_version": 1, "title": "Gift cards for teams"}).
			WantStatus(t, http.StatusOK)
		ap := w.approval(arcs)
		ap["skip"] = []string{a}
		w.lead.Call("arcs.move", w.params(arcs), ap).WantStatus(t, http.StatusOK)
		line := func(who, key string) string {
			t.Helper()
			x := &core.Actor{ID: w.ActorID(who), Handle: who, Kind: core.KindHuman, Cred: core.CredWebSession}
			got, err := proposal.ApprovedLine(context.Background(), w.Store().R, x, w.WS(apitest.PA), apitest.PA, key)
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
		for _, x := range []struct{ key, want string }{
			{reworded, "On " + tk.Ticket.Key + `'s item, reword it to "Reproduce it on a clean install"`},
			{dropped, "On " + tk.Ticket.Key + `'s item "Reproduce the bug", drop it`},
			{arcs, "Move 1 project: " + b + " to To shape"},
		} {
			if got := line("lead", x.key); got != x.want {
				t.Errorf("%s: %q, want %q", x.key, got, x.want)
			}
		}
		if got := line("pat", arcs); got != "" {
			t.Errorf("pat, who may not read %s, is told %q", arcs, got)
		}
	})
}

// TestApprovedLineNamesItsObject: the lines of an approved connection's
// scopes, its agent named as before the approval; an approved template
// edit, active or not; an approved change to a document; and a workspace.
func TestApprovedLineNamesItsObject(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newDocWorld(t, engine)
		till := w.Agent("till-1", "box-t", "implementer")
		approved := func(op, key string) string {
			t.Helper()
			w.lead.Call(op, w.params(key), w.approval(key)).WantSuccess(t)
			return key
		}
		scopes := approved("connection.update", w.proposed(w.coord, apitest.PA, "connection.update",
			map[string]string{"handle": "till-1", "id": till.ConnectionID}, body{"expected_version": w.connVersion(till.ConnectionID), "scopes": []string{"read", "write"}}))
		edit := func(key string, activate bool) string {
			t.Helper()
			return approved("template.edit", w.proposed(w.coord, apitest.PA, "template.edit", map[string]string{"key": key},
				body{"target_kind": "ticket", "target": "task", "fields": []any{}, "sections": []any{}, "activate": activate}))
		}
		draft, active := edit("chore", false), edit("errand", true)
		doc := approved("doc.save", w.docProposal(w.plan))
		space := approved("workspace.create", w.proposed(w.coord, apitest.PA, "workspace.create", nil, newSpace("NEW", "New port", "lead")))
		lead := &core.Actor{ID: w.ActorID("lead"), Handle: "lead", Kind: core.KindHuman, Cred: core.CredWebSession, Operator: true}
		for _, x := range []struct{ key, want string }{
			{scopes, "Set connection box-t (till-1)'s scopes to read, write"},
			{draft, "Write a version of template chore in PA"},
			{active, "Write a version of template errand in PA, and make it the active one"},
			{doc, `Change to the document "Guest checkout" (` + w.doc + ")"},
			{space, "Create the workspace NEW, New port"},
		} {
			got, err := proposal.ApprovedLine(context.Background(), w.Store().R, lead, w.WS(apitest.PA), apitest.PA, x.key)
			if err != nil {
				t.Fatal(err)
			}
			if got != x.want {
				t.Errorf("%s: %q, want %q", x.key, got, x.want)
			}
		}
	})
}
