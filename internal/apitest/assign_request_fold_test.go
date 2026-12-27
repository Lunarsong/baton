package apitest_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// setConfig changes the workspace's config as the lead.
func (a *autoWorld) setConfig(f func(c *workflow.Config)) {
	a.t.Helper()
	var cfg api.ConfigGetOut
	a.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(a.t, http.StatusOK).JSON(a.t, &cfg)
	f(&cfg.Config)
	a.lead.Call("config.change", apitest.P{"ws": apitest.PA}, am{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(a.t, http.StatusOK)
}

// exportDraft is an unsure draft under a title of its own, so an agent's
// create is not refused as a possible duplicate of the last.
func exportDraft(title string) am {
	return am{"title": title, "summary": am{"goal": "The export is right."}, "signals": am{"paths": []string{"exports/orders.go"}}}
}

// wantUnasked says c's create of body asked nobody, and why.
func (a *autoWorld) wantUnasked(c *apitest.Client, body am, why, to string) api.TicketCreateOut {
	a.t.Helper()
	out := a.created(c, body)
	want := &api.AssignRequestView{To: to, Unasked: why}
	if r := a.request(out.Ticket.Key); r.Asked != "" || r.Unasked != why || !sameRequest(out.AssignRequest, want) ||
		!sameRequest(a.requestView(out.Ticket.Key), want) {
		a.t.Fatalf("%s: record %+v, reply %+v; want no question, unasked %s", out.Ticket.Key, r, out.AssignRequest, why)
	}
	return out
}

// wantAsked says c's create of body asked to, by a question c asked.
func (a *autoWorld) wantAsked(c *apitest.Client, asker string, body am, to string) (api.TicketCreateOut, requestRow) {
	a.t.Helper()
	out := a.created(c, body)
	r := a.request(out.Ticket.Key)
	if r.Asked == "" || r.Unasked != "" || r.Author != a.ActorID(asker) || r.Addressee != to || r.State != api.EntryOpen ||
		!r.Fields.AssignRequest {
		a.t.Fatalf("%s: assigned %+v, request %+v; want an open question to %s asked by %s", out.Ticket.Key, out.Assigned, r, to, asker)
	}
	return out, r
}

// TestAssignRequestSelf: the request is asked by the ticket's creator,
// whether or not it holds the assign.unsure_to role (a client's
// assign_request: TestAssignRequestRefused). The creator who is the only
// member who can write holding the role asks nobody (unasked self), a
// person or an agent; once anyone else who can write holds it, the
// creator asks.
// Under human_only_fields naming assignees only people count: an agent
// creator alone in the role records human_only, and a person creator
// whose co-holders are all agents records self.
func TestAssignRequestSelf(t *testing.T) {
	a := newAutoWorld(t, store.SQLite)
	ann := a.HumanWithRoles("ann", apitest.Member, []string{"coordinator"}, apitest.PA)
	a.wantUnasked(ann, unsureDraft, api.UnaskedSelf, "role:coordinator")
	plan := a.Agent("plan-1", "host-3", "coordinator")
	a.wantAsked(ann, "ann", unsureDraft, "role:coordinator")
	a.wantAsked(plan, "plan-1", exportDraft("Export header row is missing"), "role:coordinator")
	a.wantAsked(a.impl2, "impl-2", exportDraft("Export drops the totals row"), "role:coordinator")

	// An agent alone in the role asks nobody either.
	a.setConfig(func(c *workflow.Config) { c.Assign = &workflow.Assign{UnsureTo: "role:triage"} })
	tri := a.Agent("tri-1", "host-4", "triage")
	a.wantUnasked(tri, exportDraft("Export totals use the wrong currency"), api.UnaskedSelf, "role:triage")

	// Under human_only_fields only people can set the assignee, so only
	// they count: the agent alone in the role is human_only; a person
	// whose only co-holder is an agent asks nobody (self), and asks once
	// another person holds it; the agent beside one person asks that person.
	a.setConfig(func(c *workflow.Config) { c.HumanOnlyFields = append(c.HumanOnlyFields, "assignees") })
	a.wantUnasked(tri, exportDraft("Export dates lose their time zone"), api.UnaskedHumanOnly, "role:triage")
	pam := a.HumanWithRoles("pam", apitest.Member, []string{"triage"}, apitest.PA)
	a.wantUnasked(pam, unsureDraft, api.UnaskedSelf, "role:triage")
	a.wantAsked(tri, "tri-1", exportDraft("Export pages repeat the last row"), "role:triage")
	a.HumanWithRoles("sam", apitest.Member, []string{"triage"}, apitest.PA)
	a.wantAsked(pam, "pam", unsureDraft, "role:triage")
}

// TestAssignRequestReasons: busy, no_agent and no_history each ask the
// role end to end, with their own words; a retried create adds no second
// question; the coordinator's digest (owed) and needs.get (Answer) list
// the request once, and neither its mentions nor its FYI does.
func TestAssignRequestReasons(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		a := newAutoWorld(t, engine)
		plan := a.Agent("plan-1", "host-3", "coordinator")
		says := func(out api.TicketCreateOut, r requestRow, reason, words string) {
			t.Helper()
			if out.Assigned == nil || out.Assigned.Reason != reason || !strings.Contains(r.Body, words) {
				t.Fatalf("%s: assigned %+v, body %q; want %s, %q", out.Ticket.Key, out.Assigned, r.Body, reason, words)
			}
		}
		out, r := a.wantAsked(a.lead, "lead", am{"title": "Password reset mail never arrives", "summary": am{"goal": "Mail arrives."},
			"signals": am{"paths": []string{"accounts/reset.go"}}}, "role:coordinator")
		says(out, r, api.AssignNoHistory, "no agent has worked on its similar tickets.")

		// The coordinator sees the not_sure request once: owed in its
		// digest and Answer in needs.get, not in mentions or FYI.
		_, nr := a.wantAsked(a.lead, "lead", unsureDraft, "role:coordinator")
		var d api.Digest
		plan.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		owed, ment := 0, 0
		for _, row := range d.Owed.Rows {
			if row.Entry == nr.ID {
				owed++
			}
		}
		for _, row := range d.Mentions.Rows {
			if row.Entry == nr.ID {
				ment++
			}
		}
		var ans, fyi api.NeedsGetOut
		plan.CallQuery("needs.get", nil, url.Values{"section": {api.SectionAnswer}}, nil).WantSuccess(t).JSON(t, &ans)
		plan.CallQuery("needs.get", nil, url.Values{"section": {api.SectionFYI}}, nil).WantSuccess(t).JSON(t, &fyi)
		answer, fy := 0, 0
		for _, s := range ans.Sections {
			for _, row := range s.Rows {
				if row.Object == nr.ID {
					answer++
				}
			}
		}
		for _, s := range fyi.Sections {
			for _, row := range s.Checks {
				if row.Object == nr.ID {
					fy++
				}
			}
		}
		if owed != 1 || ment != 0 || answer != 1 || fy != 0 {
			t.Fatalf("plan-1 sees %s: owed %d, mentions %d, Answer %d, FYI %d; want 1, 0, 1, 0", nr.ID, owed, ment, answer, fy)
		}

		// Five sure picks make impl-2 busy: the next asks.
		for range 5 {
			a.created(a.lead, giftDraft)
		}
		busy := am{"idempotency_key": "busy-once"}
		for k, v := range giftDraft {
			busy[k] = v
		}
		out, r = a.wantAsked(a.lead, "lead", busy, "role:coordinator")
		says(out, r, api.AssignBusy, "but it has 5 open assigned tickets.")

		// The same create again adds no second question.
		before := a.allQuestions()
		var again api.TicketCreateOut
		a.auto(a.lead, busy).WantSuccess(t).JSON(t, &again)
		if again.Ticket != out.Ticket || !sameRequest(again.AssignRequest, out.AssignRequest) || a.allQuestions() != before ||
			a.questions(out.Ticket.Key)[api.EntryOpen] != 1 {
			t.Fatalf("the retry: %+v, assign_request %+v, questions %d then %d; want %+v, %+v, no new one", again.Ticket,
				again.AssignRequest, before, a.allQuestions(), out.Ticket, out.AssignRequest)
		}

		// A week on, nobody has started a session: no_agent asks.
		a.Advance(8 * 24 * time.Hour)
		out, r = a.wantAsked(a.lead, "lead", giftDraft, "role:coordinator")
		says(out, r, api.AssignNoAgent, "but it has had no session in 7 days.")
		a.Check(t)
	})
}

// allQuestions counts the workspace's questions.
func (a *autoWorld) allQuestions() int {
	a.t.Helper()
	var n int
	if err := a.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM entry WHERE workspace_id = ? AND type = ?",
		a.WS(apitest.PA), api.EntryQuestion).Scan(&n); err != nil {
		a.t.Fatal(err)
	}
	return n
}

// TestAssignRequestRefused: assign_request is the server's; a client that
// sends it on a question is refused, naming the field.
func TestAssignRequestRefused(t *testing.T) {
	a := newAutoWorld(t, store.SQLite)
	a.Agent("plan-1", "host-3", "coordinator")
	key := a.created(a.lead, unsureDraft).Ticket.Key
	r := a.lead.Call("entry.append", apitest.P{"key": key}, am{"idempotency_key": "mark-" + key, "type": "question",
		"body": "Who takes this?", "fields": am{"addressee": "role:coordinator", "assign_request": true}})
	var p problem.Problem
	if r.Status != http.StatusUnprocessableEntity || json.Unmarshal(r.Body, &p) != nil {
		t.Fatalf("a client's assign_request: %d %s; want 422", r.Status, r.Body)
	}
	named := strings.Contains(p.Field, "assign_request")
	for _, v := range p.Violations {
		named = named || strings.Contains(v.Field, "assign_request") || strings.Contains(v.Detail, "assign_request")
	}
	if !named {
		t.Fatalf("a client's assign_request: %s; want the refusal to name assign_request", r.Body)
	}
}
