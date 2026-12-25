package decision_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDecisionAboutWritesEntries (R105): a decision about tickets puts no
// wait on them; its answer writes the decision entry on each, byte for
// byte the same as on the tickets it blocks, and a ticket may be both;
// decision.get names them; an amendment replaces them while it is open.
// Guard decision_about.
func TestDecisionAboutWritesEntries(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		blocked, about1, about2 := w.ticket(), w.ticket(), w.ticket()
		key := w.raise(w.impl, w.request("technical", "role:reviewer", []string{blocked}, body{"about": []string{about1, blocked}})).Decision.Key
		if n := w.count("SELECT COUNT(*) FROM wait WHERE state = 'open'"); n != 1 {
			t.Fatalf("%d open waits; about adds none", n)
		}
		v := w.get(w.lead, key)
		if len(v.About) != 2 {
			t.Fatalf("about: %v", v.About)
		}
		// An amendment replaces them while the decision is open.
		w.impl.Call("decision.amend", apitest.P{"key": key}, body{"expected_version": v.Version, "fields": body{"about": []string{about1, about2}}}).
			WantStatus(t, http.StatusOK)
		if v = w.get(w.lead, key); len(v.About) != 2 || v.About[1] != about2 {
			t.Fatalf("after the amendment: %v", v.About)
		}
		out := w.answered(w.rev, key, body{"kind": "option", "option": "A", "comment": "As the terms say."})
		var bodies []string
		for _, k := range []string{blocked, about1, about2} {
			found := false
			for _, e := range w.entries(k) {
				if e.Type == "decision" {
					found = true
					bodies = append(bodies, w.entry(k, e.ID).Body)
				}
			}
			if !found {
				t.Errorf("%s has no decision entry", k)
			}
		}
		if len(bodies) == 3 && (bodies[0] != bodies[1] || bodies[1] != bodies[2]) {
			t.Errorf("the entries differ: %q", bodies)
		}
		if out.EntriesCreatedCount != 3 {
			t.Errorf("entries created: %+v", out.EntriesCreated)
		}
		// Recorded decisions take about under fields too.
		var rec api.DecisionRecordOut
		w.lead.Call("decision.record", apitest.P{"ws": "PA"}, body{"idempotency_key": w.key("record"), "kind": "scope", "question": "Which receipt?",
			"answer": body{"text": "The short one."}, "source": "A call", "fields": body{"about": []string{about2}}}).
			WantStatus(t, http.StatusCreated).JSON(t, &rec)
		if rec.EntriesCreatedCount != 1 || rec.EntriesCreated[0].Ticket != about2 {
			t.Errorf("the record's entries: %+v", rec.EntriesCreated)
		}
		w.Check(t)
	})
}

// TestDecisionLooks (ruling 33): a decision's looks (at most four, each an
// address, a label and a kind, with why to look at it, R467) and an option's look naming one of them are
// stored under its version, given whole by decision.get and kept once it
// is answered; an address with user information, and an option naming no
// look, are refused; decision.list's row counts them; the card keeps them
// before the evidence, counting under looks_omitted any its budget cuts.
// Guard decision_looks.
func TestDecisionLooks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		looks := []any{
			body{"url": "https://design.example.org/checkout/v3", "label": "Checkout mock-up v3", "kind": "design", "why": "Shows where the code goes in each option"},
			body{"url": "https://git.example.org/acme/shop/pull/88", "label": "The change", "kind": "pull_request"},
		}
		b := w.request("technical", "role:reviewer", []string{tk}, body{"looks": looks})
		b["options"].([]any)[0].(body)["look"] = body{"n": 1, "fragment": "#steps"}
		key := w.raise(w.impl, b).Decision.Key
		v := w.get(w.lead, key)
		if len(v.Looks) != 2 || v.Looks[0].Label != "Checkout mock-up v3" || v.Options[0].Look == nil || v.Options[0].Look.Fragment != "#steps" {
			t.Fatalf("the looks: %+v, option A's look %+v", v.Looks, v.Options[0].Look)
		}
		if v.Looks[0].Why != "Shows where the code goes in each option" || v.Looks[1].Why != "" {
			t.Errorf("why to look: %+v", v.Looks)
		}
		rows := w.list(w.lead, url.Values{"q": {"discount code"}}).Decisions
		if len(rows) != 1 || rows[0].Looks != 2 {
			t.Errorf("the row: %+v", rows)
		}
		// Refused: user information in an address; an option naming no look.
		bad := w.request("technical", "role:reviewer", nil, body{"looks": []any{body{"url": "https://name@design.example.org/x", "label": "x", "kind": "page"}}})
		w.tryRaise(w.impl, bad).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		bad = w.request("technical", "role:reviewer", nil, body{"looks": looks})
		bad["options"].([]any)[1].(body)["look"] = body{"n": 3}
		p := w.tryRaise(w.impl, bad).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if !strings.Contains(p.Detail, "look 3") {
			t.Errorf("the refusal: %s", p.Detail)
		}
		// Kept once answered.
		w.answered(w.rev, key, body{"kind": "option", "option": "A"})
		if v = w.get(w.lead, key); len(v.Looks) != 2 || v.Looks[0].Why == "" {
			t.Errorf("after the answer: %+v", v.Looks)
		}
		// A card at its budget keeps the looks before the evidence.
		big := []any{}
		for i := 0; i < api.DecisionLooksMax; i++ {
			big = append(big, body{"url": "https://design.example.org/" + strings.Repeat("x", 950), "label": strings.Repeat("L", 80), "kind": "design"})
		}
		ev := []any{}
		for i := 0; i < 10; i++ {
			ev = append(ev, body{"url": "https://ci.example.org/" + strings.Repeat("y", 970)})
		}
		bb := w.request("technical", "role:reviewer", nil, body{"looks": big, "evidence": ev, "context": strings.Repeat("c ", 2000)})
		k2 := w.raise(w.impl, bb).Decision.Key
		var card api.DecisionGetOut
		r := w.lead.CallQuery("decision.get", apitest.P{"key": k2}, url.Values{"view": {"card"}}, nil).WantStatus(t, http.StatusOK)
		r.JSON(t, &card)
		if len(r.Body) > 8*1024 {
			t.Errorf("the card is %d bytes", len(r.Body))
		}
		if len(card.Decision.Looks)+card.Decision.LooksOmitted != api.DecisionLooksMax {
			t.Errorf("the card keeps %d looks and counts %d omitted", len(card.Decision.Looks), card.Decision.LooksOmitted)
		}
		if len(card.Decision.Looks) == 0 {
			t.Errorf("the card cut every look: %+v", card.Omitted)
		}
		w.Check(t)
	})
}

// TestDecisionBlocksLeaving: the decision view names, by each blocked
// ticket's key, the state whose moves out wait on it, so a person reads
// "PA-21 leaving ready": a ticket in ready, whose move to in-progress
// names decision waits, says ready; a ticket in backlog, whose move to
// ready names none, says nothing. The card says the same of the tickets it
// keeps.
func TestDecisionBlocksLeaving(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		inReady := w.ticket()
		var out api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": "PA"}, body{"idempotency_key": w.key("PA:ticket"), "title": "Receipt shows the gift card total"}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		inBacklog := out.Ticket.Key
		key := w.raise(w.impl, w.request("technical", "role:reviewer", []string{inReady, inBacklog}, nil)).Decision.Key
		if v := w.get(w.lead, key); len(v.Blocks) != 2 || len(v.BlocksLeaving) != 1 || v.BlocksLeaving[inReady] != "ready" {
			t.Fatalf("blocks %v leaving %v; want %s leaving ready, and nothing for %s", v.Blocks, v.BlocksLeaving, inReady, inBacklog)
		}
		var card api.DecisionGetOut
		w.lead.CallQuery("decision.get", apitest.P{"key": key}, url.Values{"view": {"card"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &card)
		if got := card.Decision.BlocksLeaving; len(got) != 1 || got[inReady] != "ready" {
			t.Errorf("the card's blocks leaving: %v", got)
		}
		w.Check(t)
	})
}

// TestDecisionAsked (R2-24; ruling 30): a decision the caller raised and
// addressed to another named person or agent reads asked in decision.list,
// unless it waits for the caller's ratification; one addressed to a role
// or to any human does not. Guard asked.
func TestDecisionAsked(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pat := w.Human("pat", apitest.Member, "PA")
		k1 := w.raise(w.lead, w.request("technical", "pat", nil, nil)).Decision.Key
		k2 := w.raise(w.lead, w.request("technical", "role:reviewer", nil, nil)).Decision.Key
		asked := map[string]bool{}
		for _, r := range w.list(w.lead, url.Values{}).Decisions {
			asked[r.Key] = r.Asked
		}
		if !asked[k1] || asked[k2] {
			t.Errorf("asked: %v; want %s only", asked, k1)
		}
		// Once pat answers, it no longer waits on anyone: not asked.
		w.answered(pat, k1, body{"kind": "option", "option": "A"})
		for _, r := range w.list(w.lead, url.Values{}).Decisions {
			if r.Key == k1 && r.Asked {
				t.Errorf("%s reads asked once answered", k1)
			}
		}
		w.Check(t)
	})
}
