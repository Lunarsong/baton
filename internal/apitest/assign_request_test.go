package apitest_test

import (
	"context"
	"encoding/json"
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

// unsureDraft files a ticket the board is not sure of: impl-1 worked on one
// similar ticket, and the board picks only after 2.
var unsureDraft = am{"title": "Export columns in the wrong order", "summary": am{"goal": "Columns in order."},
	"signals": am{"paths": []string{"exports/orders.go"}}}

// requestRow is a ticket's request as stored: its question and the record.
type requestRow struct {
	ID, Addressee, Author, State, Reason, Body string
	Fields                                     api.EntryFields
	Asked, Unasked                             string
}

func (a *autoWorld) request(key string) requestRow {
	a.t.Helper()
	ctx, q, ws := context.Background(), a.Store().R, a.WS(apitest.PA)
	var r requestRow
	var asked, unasked *string
	if err := q.QueryRowContext(ctx, `SELECT r.asked_entry_id, r.unasked FROM ticket_auto_assign r JOIN ticket k ON k.workspace_id = r.workspace_id
		AND k.id = r.ticket_id WHERE r.workspace_id = ? AND k.number = ?`, ws, number(key)).Scan(&asked, &unasked); err != nil {
		a.t.Fatal(err)
	}
	if unasked != nil {
		r.Unasked = *unasked
	}
	if asked == nil {
		return r
	}
	r.Asked = *asked
	var fields, reason, addr *string
	if err := q.QueryRowContext(ctx, `SELECT id, addressee, author_id, state, reason, body, fields FROM entry WHERE workspace_id = ? AND id = ?`,
		ws, r.Asked).Scan(&r.ID, &addr, &r.Author, &r.State, &reason, &r.Body, &fields); err != nil {
		a.t.Fatal(err)
	}
	if addr != nil {
		r.Addressee = *addr
	}
	if reason != nil {
		r.Reason = *reason
	}
	if fields != nil {
		if err := json.Unmarshal([]byte(*fields), &r.Fields); err != nil {
			a.t.Fatal(err)
		}
	}
	return r
}

func number(key string) string { return key[strings.IndexByte(key, '-')+1:] }

// questions counts the ticket's questions in each state.
func (a *autoWorld) questions(key string) map[string]int {
	a.t.Helper()
	rows, err := a.Store().R.QueryContext(context.Background(), `SELECT e.state FROM entry e JOIN ticket k ON k.workspace_id = e.workspace_id
		AND k.id = e.ticket_id WHERE e.workspace_id = ? AND k.number = ? AND e.type = ?`, a.WS(apitest.PA), number(key), api.EntryQuestion)
	if err != nil {
		a.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			a.t.Fatal(err)
		}
		out[s]++
	}
	return out
}

// requestView is ticket.get's assign_request in both views, which must
// agree and fit AssignRequestMax.
func (a *autoWorld) requestView(key string) *api.AssignRequestView {
	a.t.Helper()
	var def, cur api.TicketGetOut
	a.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(a.t, http.StatusOK).JSON(a.t, &def)
	a.lead.Call("ticket.get", apitest.P{"key": key, "view": "current"}, nil).WantStatus(a.t, http.StatusOK).JSON(a.t, &cur)
	x, _ := json.Marshal(def.Ticket.AssignRequest)
	y, _ := json.Marshal(cur.Ticket.AssignRequest)
	if string(x) != string(y) {
		a.t.Fatalf("%s's assign_request: %s by default, %s in view=current", key, x, y)
	}
	if len(x) > api.AssignRequestMax {
		a.t.Fatalf("%s's assign_request is %d bytes, over %d", key, len(x), api.AssignRequestMax)
	}
	return def.Ticket.AssignRequest
}

func (a *autoWorld) assign(c *apitest.Client, key string, handles ...string) {
	a.t.Helper()
	c.Call("ticket.update", apitest.P{"key": key}, am{"assignees": append([]string{}, handles...), "expected_version": a.view(key).Version}).WantSuccess(a.t)
}

// stateSets counts the entry.state_set events of entry id.
func (a *autoWorld) stateSets(id string) int {
	a.t.Helper()
	var n int
	if err := a.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM event WHERE workspace_id = ? AND object_id = ? AND type = ?",
		a.WS(apitest.PA), id, "entry.state_set").Scan(&n); err != nil {
		a.t.Fatal(err)
	}
	return n
}

// TestAssignRequest: an assign auto the board is not sure of asks the
// assign.unsure_to role (role:coordinator) to assign the ticket, in the
// create's command: a question asked by the creator, marked
// assign_request, its id on the record; the reply and both views carry it.
// Assigning someone withdraws it, naming whom and by whom, once; a later
// change leaves it as it is; the coordinator's answer after it is kept. A
// sure pick asks nobody. Guards: assign_request, assign_request_closes.
func TestAssignRequest(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		a := newAutoWorld(t, engine)
		plan := a.Agent("plan-1", "host-3", "coordinator")
		out := a.created(a.lead, unsureDraft)
		key := out.Ticket.Key
		r := a.request(key)
		if out.Assigned == nil || out.Assigned.Reason != api.AssignNotSure || r.Asked == "" {
			t.Fatalf("%s: assigned %+v, record asked %q; want not_sure and a question", key, out.Assigned, r.Asked)
		}
		if r.Addressee != "role:coordinator" || r.Author != a.ActorID("lead") || r.State != api.EntryOpen || !r.Fields.AssignRequest ||
			r.Fields.Addressee != "role:coordinator" {
			t.Fatalf("the request: %+v; want open, to role:coordinator, asked by lead, marked assign_request", r)
		}
		want := "Who should take " + key + "? The board is not sure: its best match is impl-1, which worked on 1 similar ticket ("
		if !strings.HasPrefix(r.Body, want) || !strings.HasSuffix(r.Body, "Set the assignee, then answer with whom and why.") {
			t.Fatalf("the request's body: %q; want it to start %q", r.Body, want)
		}
		open := &api.AssignRequestView{Entry: r.ID, To: "role:coordinator", State: api.EntryOpen}
		if !sameRequest(out.AssignRequest, open) || !sameRequest(a.requestView(key), open) {
			t.Fatalf("assign_request: reply %+v, view %+v; want %+v", out.AssignRequest, a.requestView(key), open)
		}

		// plan-1 assigns impl-1: the request is withdrawn, once.
		a.assign(plan, key, "impl-1")
		r = a.request(key)
		if r.State != api.EntryWithdrawn || r.Reason != "assigned to impl-1 by plan-1" {
			t.Fatalf("after plan-1 assigned impl-1: %s, %q; want withdrawn, assigned to impl-1 by plan-1", r.State, r.Reason)
		}
		closed := &api.AssignRequestView{Entry: r.ID, To: "role:coordinator", State: api.EntryWithdrawn, Reason: "assigned to impl-1 by plan-1"}
		if v := a.requestView(key); !sameRequest(v, closed) {
			t.Fatalf("assign_request once assigned: %+v; want %+v", v, closed)
		}
		a.assign(a.lead, key, "impl-2")
		if n := a.stateSets(r.ID); n != 1 || a.request(key).Reason != closed.Reason {
			t.Fatalf("a second change: %d entry.state_set, reason %q; want 1 and the first", n, a.request(key).Reason)
		}
		// The body says to answer once assigned: the answer is kept.
		plan.Call("entry.append", apitest.P{"key": key}, am{"idempotency_key": "ans-" + key, "type": "answer",
			"body": "impl-1: it knows the export code.", "fields": am{"target": r.ID}}).WantStatus(t, http.StatusCreated)

		// Unassigned and assigned again: nothing more to close.
		a.assign(a.lead, key)
		a.assign(a.lead, key, "impl-1")
		if n := a.stateSets(r.ID); n != 1 {
			t.Fatalf("assigned again: %d entry.state_set; want 1", n)
		}

		// A sure pick asks nobody.
		sure := a.created(a.lead, giftDraft)
		if sure.AssignRequest != nil || a.request(sure.Ticket.Key).Asked != "" || a.requestView(sure.Ticket.Key) != nil {
			t.Fatalf("a sure pick: assign_request %+v; want none", sure.AssignRequest)
		}
		a.Check(t)
	})
}

// TestAssignRequestHoldersAway: an open request says whether the role's
// holders are away, read when the reply or the view is made: true while
// every holder is an agent with no live session acting in the workspace
// (a session past its expires_at, or acting only in another workspace,
// is not one), so a member who is no admin reads it too; a person holding
// the role makes it false, signed in or not; the view keeps within
// AssignRequestMax. Guard: assign_request_away.
func TestAssignRequestHoldersAway(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		a := newAutoWorld(t, engine)
		plan := a.Agent("plan-1", "host-3", "coordinator")
		dev := a.Human("dev-1", apitest.Member, apitest.PA)
		plan.Call("session.end", apitest.P{"id": plan.SessionID}, am{}).WantStatus(t, http.StatusOK)
		out := a.created(a.lead, unsureDraft)
		key := out.Ticket.Key
		if out.AssignRequest == nil || out.AssignRequest.State != api.EntryOpen || !out.AssignRequest.HoldersAway {
			t.Fatalf("the reply's assign_request: %+v; want open, holders_away", out.AssignRequest)
		}
		if v := a.requestView(key); v == nil || !v.HoldersAway {
			t.Fatalf("the view's assign_request: %+v; want holders_away", v)
		}
		var got api.TicketGetOut
		dev.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if r := got.Ticket.AssignRequest; r == nil || !r.HoldersAway {
			t.Fatalf("a member's view: %+v; want holders_away", r)
		}
		// The agent starts a session again: not away.
		back := plan.SecondSession(t, "coordinator")
		if v := a.requestView(key); v == nil || v.HoldersAway {
			t.Fatalf("with the agent's new session live: %+v; want not away", v)
		}
		back.Call("session.end", apitest.P{"id": back.SessionID}, am{}).WantStatus(t, http.StatusOK)
		// A session not ended but past its expires_at is not live: away.
		late := plan.SecondSession(t, "coordinator")
		a.exec("UPDATE session SET expires_at = 1 WHERE id = ?", late.SessionID)
		if v := a.requestView(key); v == nil || !v.HoldersAway {
			t.Fatalf("with the agent's session expired, not ended: %+v; want holders_away", v)
		}
		// A live session acting only in another workspace: away.
		elsewhere := plan.SecondSession(t, "coordinator")
		a.exec("UPDATE session SET acting_roles = ? WHERE id = ?", fmt.Sprintf(`{"%d":"coordinator"}`, a.WS(apitest.PB)), elsewhere.SessionID)
		if v := a.requestView(key); v == nil || !v.HoldersAway {
			t.Fatalf("with the agent's live session acting only in %s: %+v; want holders_away", apitest.PB, v)
		}
		// A person who holds the role may read it now: not away.
		sam := a.HumanWithRoles("sam", apitest.Member, []string{"coordinator"}, apitest.PA)
		if v := a.requestView(key); v == nil || v.HoldersAway || v.State != api.EntryOpen {
			t.Fatalf("with a person holding the role: %+v; want open, not away", v)
		}
		// Signed out, the person still holds the role: away is said of agents only.
		sam.Call("auth.logout", nil, am{}).WantStatus(t, http.StatusOK)
		if v := a.requestView(key); v == nil || v.HoldersAway {
			t.Fatalf("with a person holding the role, signed out: %+v; want not away", v)
		}
	})
}

func sameRequest(a, b *api.AssignRequestView) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// TestAssignRequestClaim: a claim that makes its claimer the assignee
// (assign_on_claim) withdraws the request; a question that is not the
// request stays open, even where the record names it. Guards:
// assign_request_closes, assign_request_only.
func TestAssignRequestClaim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		a := newAutoWorld(t, engine)
		a.Agent("plan-1", "host-3", "coordinator")
		// A record that names another question closes nothing.
		key := a.created(a.lead, unsureDraft).Ticket.Key
		var other api.EntryAppendOut
		a.lead.Call("entry.append", apitest.P{"key": key}, am{"idempotency_key": "q-" + key, "type": "question",
			"body": "Does the export keep the header row?", "fields": am{"addressee": "role:coordinator"}}).WantStatus(t, http.StatusCreated).JSON(t, &other)
		if _, err := a.Store().W.ExecContext(context.Background(), "UPDATE ticket_auto_assign SET asked_entry_id = ? WHERE workspace_id = ? AND asked_entry_id = ?",
			other.Entry.ID, a.WS(apitest.PA), a.request(key).Asked); err != nil {
			t.Fatal(err)
		}
		a.assign(a.lead, key, "impl-2")
		if q := a.questions(key); q[api.EntryOpen] != 2 {
			t.Fatalf("a record naming another question: questions %v; want both open", q)
		}
		// A claim that assigns withdraws the request, and only it.
		key = a.created(a.lead, unsureDraft).Ticket.Key
		a.lead.Call("entry.append", apitest.P{"key": key}, am{"idempotency_key": "q-" + key, "type": "question",
			"body": "Does the export keep the header row?", "fields": am{"addressee": "impl-2"}}).WantStatus(t, http.StatusCreated)
		a.impl1.Call("claim.take", apitest.P{"key": key}, am{}).WantSuccess(t)
		r := a.request(key)
		if r.State != api.EntryWithdrawn || r.Reason != "assigned to impl-1 by impl-1" {
			t.Fatalf("after impl-1's claim: %s, %q; want withdrawn, assigned to impl-1 by impl-1", r.State, r.Reason)
		}
		if q := a.questions(key); q[api.EntryOpen] != 1 || q[api.EntryWithdrawn] != 1 {
			t.Fatalf("questions %v; want the other open, the request withdrawn", q)
		}
	})
}

// TestAssignRequestNotWhen: no request where nobody could act on it, and
// the record and the view say why: human_only when human_only_fields
// names assignees and every holder of the role is an agent (a person
// holding it is still asked); no_holder when no member who can write (not
// a viewer, not disabled) holds the role; none
// when assign.unsure_to is none. An agent's create under human_only_fields
// (reason human_only, no pick) asks a person holding the role, in words
// of its own, and nobody while only agents hold it. Guard:
// assign_request_human_only.
func TestAssignRequestNotWhen(t *testing.T) {
	a := newAutoWorld(t, store.SQLite)
	unasked := func(why, to string) {
		t.Helper()
		a.wantUnasked(a.lead, unsureDraft, why, to)
	}
	// A viewer holding the role cannot write: nobody holds it.
	a.HumanWithRoles("vic", apitest.Viewer, []string{"coordinator"}, apitest.PA)
	unasked(api.UnaskedNoHolder, "role:coordinator")
	// Nor can a disabled agent holding it.
	a.Agent("plan-0", "host-9", "coordinator")
	a.exec("UPDATE actor SET disabled_at = ? WHERE handle = 'plan-0'", a.Clock.NowMs())
	unasked(api.UnaskedNoHolder, "role:coordinator")
	a.Agent("plan-1", "host-3", "coordinator")
	a.setConfig(func(c *workflow.Config) { c.HumanOnlyFields = append(c.HumanOnlyFields, "assignees") })
	unasked(api.UnaskedHumanOnly, "role:coordinator")
	if out := a.wantUnasked(a.impl1, exportDraft("Export rounds the totals down"), api.UnaskedHumanOnly, "role:coordinator"); out.Assigned == nil ||
		out.Assigned.Reason != api.AssignHumanOnly {
		t.Fatalf("impl-1's create under human_only_fields: assigned %+v; want human_only", out.Assigned)
	}
	a.HumanWithRoles("ann", apitest.Member, []string{"coordinator"}, apitest.PA)
	if r := a.request(a.created(a.lead, unsureDraft).Ticket.Key); r.Asked == "" {
		t.Fatalf("a person holds the role: record %+v; want a question", r)
	}
	out, r := a.wantAsked(a.impl1, "impl-1", exportDraft("Export skips the last page"), "role:coordinator")
	if want := "Who should take " + out.Ticket.Key + "? An admin has made assignees a person's choice"; out.Assigned == nil ||
		out.Assigned.Reason != api.AssignHumanOnly || !strings.HasPrefix(r.Body, want) {
		t.Fatalf("impl-1's create with ann holding the role: assigned %+v, body %q; want human_only, %q", out.Assigned, r.Body, want)
	}
	a.setConfig(func(c *workflow.Config) { c.Assign = &workflow.Assign{UnsureTo: "none"} })
	unasked(api.UnaskedNone, "")
}

// TestAssignRequestRoleLabels: a member's role labels that do not read as
// a list fail the create, rather than count as holding no role.
func TestAssignRequestRoleLabels(t *testing.T) {
	a := newAutoWorld(t, store.SQLite)
	a.HumanWithRoles("ann", apitest.Member, []string{"coordinator"}, apitest.PA)
	a.AllowInternal()
	a.exec("UPDATE membership SET role_labels = '{}' WHERE actor_id = ?", a.ActorID("ann"))
	a.auto(a.lead, unsureDraft).WantStatus(t, http.StatusInternalServerError)
}

// exec runs a statement on the world's store, as a test's setup.
func (a *autoWorld) exec(query string, args ...any) {
	a.t.Helper()
	if _, err := a.Store().W.ExecContext(context.Background(), query, args...); err != nil {
		a.t.Fatal(err)
	}
}
