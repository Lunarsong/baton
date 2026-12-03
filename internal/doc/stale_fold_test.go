package doc_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/doc"
	"baton/internal/proposal"
	"baton/internal/store"
	"baton/internal/testenv"
)

// docsNotice is the docs line among the notices of c's reply to doc.list,
// "" when there is none.
func docsNotice(t *testing.T, c *apitest.Client) string {
	t.Helper()
	var reply struct {
		Notices []string `json:"notices"`
	}
	if err := json.Unmarshal(c.Call("doc.list", apitest.P{"ws": apitest.PA}, nil).WantSuccess(t).Body, &reply); err != nil {
		t.Fatal(err)
	}
	for _, n := range reply.Notices {
		if strings.HasPrefix(n, "docs: ") {
			return n
		}
	}
	return ""
}

// raiseIn is a decision c raises in ws for lead, with fields such as
// blocks and supersedes, by its key.
func (w *staleWorld) raiseIn(c *apitest.Client, ws string, fields body) string {
	w.t.Helper()
	b := body{"idempotency_key": w.key("raise"), "kind": "technical", "addressee": apitest.LeadHandle,
		"question": "Which receipt does a guest get?",
		"options": []any{body{"key": "A", "label": "Email", "explanation": "Sent by email.", "trade_off": "Needs an address"},
			body{"key": "B", "label": "Page", "explanation": "Shown on the page.", "trade_off": "Lost on close"}},
		"recommendation": body{"option": "A", "reason": "Guests keep it."}}
	if len(fields) > 0 {
		b["fields"] = fields
	}
	var out api.DecisionRaiseOut
	c.Call("decision.raise", apitest.P{"ws": ws}, b).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Decision.Key
}

// ticket is a ticket lead files in PA with a goal, by its key.
func (w *staleWorld) ticket(title string) string {
	w.t.Helper()
	var out api.TicketCreateOut
	w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("ticket"), "title": title,
		"summary": body{"goal": "Guests get a receipt."}}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Ticket.Key
}

// move is lead's move of ticket key to state, with extra fields.
func (w *staleWorld) move(key, to string, extra body) {
	w.t.Helper()
	var got api.TicketGetOut
	w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantSuccess(w.t).JSON(w.t, &got)
	b := body{"expected_version": got.Ticket.Version, "to": to}
	for k, v := range extra {
		b[k] = v
	}
	w.lead.Call("ticket.transition", apitest.P{"key": key}, b).WantSuccess(w.t)
}

// flagsAfter is the outline's flags of a document lead makes whose h2
// alone names name, after change runs.
func (w *staleWorld) flagsAfter(name string, change func()) map[string]bool {
	w.t.Helper()
	d := w.create(w.lead, "# Guest checkout\n\nThe design.\n\n## Flow\n\nAs "+name+" says.\n\n## Receipt\n\nBy email.\n")
	if f := w.flags(d); len(f) != 0 {
		w.t.Fatalf("before the change the outline flags %v, want none", f)
	}
	change()
	return w.flags(d)
}

// TestDocsLineQueryBound (R339): an agent holding 10 documents in each of 3
// workspaces, each naming four decisions and tickets of its own, gets its
// docs line in at most 3 queries and 9 a workspace, whatever the documents
// name; a second line, with no event since, is kept and costs 2; an event
// in one workspace is never answered with the kept line. With the keys too
// long for 80 bytes, the line says "in 3 workspaces".
func TestDocsLineQueryBound(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		spaces := []string{"LONGKEYAA", "LONGKEYBB", apitest.PA}
		for _, k := range spaces[:2] {
			w.lead.Call("workspace.create", nil, body{"key": k, "name": "Project " + k, "admin": apitest.LeadHandle}).
				WantStatus(t, http.StatusCreated)
		}
		agent := w.Agent("doc-3", "box-d", "coordinator", apitest.WithScopes("read", "write"), apitest.OnWorkspaces(spaces...))
		var later string
		for _, k := range spaces {
			d1, d2 := w.raiseIn(agent, k, nil), w.raiseIn(agent, k, nil)
			for i := 0; i < 10; i++ {
				text := fmt.Sprintf("# Doc %d\n\nThe design.\n\n## Flow\n\nAs %s-D%d and %s-D%d say, for %s-%d and %s-%d.\n",
					i, k, 100+2*i, k, 101+2*i, k, 100+2*i, k, 101+2*i)
				if i < 2 {
					text += "\n## Receipt\n\nAs " + []string{d1, d2}[i] + " says.\n"
				}
				agent.Call("doc.create", apitest.P{"ws": k}, body{"idempotency_key": w.key("doc"), "title": fmt.Sprintf("Doc %d", i),
					"text": text}).WantStatus(t, http.StatusCreated)
			}
			w.answer(d1)
			if k == "LONGKEYBB" {
				later = d2
			}
		}
		const bound = 3 + 9*3
		ctx, lines, id := core.WithClock(context.Background(), w.Clock), &doc.DocsLines{}, w.ActorID("doc-3")
		line := func(want string, most int, what string) {
			t.Helper()
			q := &countQ{Queryer: w.Store().R}
			got, err := lines.Line(ctx, q, id)
			t.Logf("%s: %d queries", what, q.n)
			if err != nil || got != want || q.n > most {
				t.Errorf("%s doc-3's docs line = %q, %v after %d queries, want %q after at most %d", what, got, err, q.n, want, most)
			}
		}
		line("docs: Baton asks you to update 3 sections in 3 workspaces (doc.stale)", bound, "first,")
		line("docs: Baton asks you to update 3 sections in 3 workspaces (doc.stale)", 2, "with no event since,")
		w.answer(later)
		line("docs: Baton asks you to update 4 sections in 3 workspaces (doc.stale)", bound, "after an answer in LONGKEYBB,")
		w.Check(t)
	})
}

// TestDocsLineKeptUntilExpiry (R339): with no clock the docs line is
// refused, as claim.Live refuses; a kept line that a pending proposal
// shortened is not kept past the proposal's expiry, which records no event.
func TestDocsLineKeptUntilExpiry(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		d1, d2 := w.raise(), w.raise()
		mine := w.create(w.plan, staleText(d1, d2))
		w.answer(d1)
		w.answer(d2)
		w.plan.Call("doc.propose", apitest.P{"ws": apitest.PA, "doc": mine}, body{"idempotency_key": w.key("propose"), "read": 1,
			"sections": []string{"h2"}, "text": strings.Replace(staleText(d1, d2), "As "+d1+" says.", "Email, as "+d1+" says.", 1),
			"reason": "Guests get an email receipt."}).WantStatus(t, http.StatusCreated)
		id := w.ActorID("plan-1")
		if line, err := doc.DocsLine(context.Background(), w.Store().R, id, nil); err == nil {
			t.Errorf("plan-1's docs line with no clock = %q, want it refused", line)
		}
		ctx, lines := core.WithClock(context.Background(), w.Clock), &doc.DocsLines{}
		if line, err := lines.Line(ctx, w.Store().R, id); err != nil || line != "docs: Baton asks you to update 1 section in PA (doc.stale)" {
			t.Fatalf("while its proposal waits plan-1's docs line = %q, %v, want 1 section", line, err)
		}
		w.Advance(proposal.Life + time.Minute)
		if line, err := lines.Line(ctx, w.Store().R, id); err != nil || line != "docs: Baton asks you to update 2 sections in PA (doc.stale)" {
			t.Errorf("after its proposal expires plan-1's docs line = %q, %v, want 2 sections", line, err)
		}
		w.Check(t)
	})
}

// TestTicketReopenMarksSection (R339): a ticket's move out of a closed
// state flags the section that names it, which says the ticket ended.
func TestTicketReopenMarksSection(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		tk := w.ticket("Receipts")
		w.move(tk, "wont-fix", body{"fields": body{"wont_fix_reason": "Not needed."}})
		if f := w.flagsAfter(tk, func() { w.move(tk, "ready", body{"reason": "Needed after all."}) }); len(f) != 1 || !f["h2"] {
			t.Errorf("after %s's reopen the outline flags %v, want h2 alone", tk, f)
		}
		w.Check(t)
	})
}

// TestDecisionReopenMarksSection (R339): a decision withdrawn, superseded
// or reopened flags the section that names it.
func TestDecisionReopenMarksSection(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		version := func(key string) int64 {
			var d api.DecisionGetOut
			w.lead.Call("decision.get", apitest.P{"key": key}, nil).WantSuccess(t).JSON(t, &d)
			return d.Decision.Version
		}
		withdrawn := w.raise()
		if f := w.flagsAfter(withdrawn, func() {
			w.plan.Call("decision.withdraw", apitest.P{"key": withdrawn}, body{"expected_version": version(withdrawn),
				"reason": "Settled in review."}).WantSuccess(t)
		}); len(f) != 1 || !f["h2"] {
			t.Errorf("after %s is withdrawn the outline flags %v, want h2 alone", withdrawn, f)
		}
		superseded := w.raise()
		w.answer(superseded)
		if f := w.flagsAfter(superseded, func() {
			w.answer(w.raiseIn(w.plan, apitest.PA, body{"supersedes": superseded}))
		}); len(f) != 1 || !f["h2"] {
			t.Errorf("after %s is superseded the outline flags %v, want h2 alone", superseded, f)
		}
		t1, t2 := w.ticket("Receipts"), w.ticket("Refunds")
		w.move(t1, "ready", nil)
		w.move(t2, "ready", nil)
		reopened := w.raiseIn(w.plan, apitest.PA, body{"blocks": []string{t1}})
		w.move(t1, "wont-fix", body{"fields": body{"wont_fix_reason": "Not needed."}})
		if f := w.flagsAfter(reopened, func() {
			w.plan.Call("decision.reopen", apitest.P{"key": reopened}, body{"expected_version": version(reopened),
				"blocks": []string{t2}, "reason": "The work moved to " + t2 + "."}).WantSuccess(t)
		}); len(f) != 1 || !f["h2"] {
			t.Errorf("after %s is reopened the outline flags %v, want h2 alone", reopened, f)
		}
		w.Check(t)
	})
}

// TestArcAndStateMarkSections (design-docs plan, section 3): an arc's drop
// flags the section that names it, and so does a state the workflows no
// longer have.
func TestArcAndStateMarkSections(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		var arc api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("arc"), "type": "arc", "title": "Receipts"}).
			WantStatus(t, http.StatusCreated).JSON(t, &arc)
		if f := w.flagsAfter(arc.Ticket.Key, func() { w.move(arc.Ticket.Key, "dropped", body{"reason": "Not needed."}) }); len(f) != 1 || !f["h2"] {
			t.Errorf("after arc %s's drop the outline flags %v, want h2 alone", arc.Ticket.Key, f)
		}
		change := func(edit func(wf map[string]any)) {
			var got struct {
				ConfigVersion int64          `json:"config_version"`
				Config        map[string]any `json:"config"`
			}
			w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantSuccess(t).JSON(t, &got)
			edit(got.Config["workflow"].(map[string]any))
			w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": got.Config}).
				WantSuccess(t)
		}
		change(func(wf map[string]any) {
			wf["states"] = append(wf["states"].([]any), body{"name": "parked", "category": "backlog"})
			wf["transitions"] = append(wf["transitions"].([]any), body{"from": []string{"backlog"}, "to": "parked"},
				body{"from": []string{"parked"}, "to": "backlog"})
		})
		if f := w.flagsAfter("`parked`", func() {
			change(func(wf map[string]any) {
				states := wf["states"].([]any)
				wf["states"] = states[:len(states)-1]
				ts := wf["transitions"].([]any)
				wf["transitions"] = ts[:len(ts)-2]
			})
		}); len(f) != 1 || !f["h2"] {
			t.Errorf("after the state parked is gone the outline flags %v, want h2 alone", f)
		}
		w.Check(t)
	})
}

// TestDocStaleRowCapsNames (appendix A3): a doc.stale row lists 5 changed
// names, then a count.
func TestDocStaleRowCapsNames(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		var keys []string
		for i := 0; i < 7; i++ {
			keys = append(keys, w.raise())
		}
		w.create(w.plan, "# Guest checkout\n\nThe design.\n\n## Flow\n\nAs "+strings.Join(keys, ", ")+" say.\n")
		for _, k := range keys {
			w.answer(k)
		}
		_, s := staleOf(t, w.plan)
		if len(s.Sections) != 1 || len(s.Sections[0].Changed) != 6 || s.Sections[0].Changed[5] != "2 more" {
			t.Errorf("doc.stale = %+v, want one row with 5 names and \"2 more\"", s.Sections)
		}
		w.Check(t)
	})
}
