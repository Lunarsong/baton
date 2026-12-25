package identity_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/identity"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// technical raises a technical decision in PA as lead, addressed to an
// agent, and returns its key: one an agent with the decide scope answers.
func technical(t testing.TB, lead *apitest.Client, addressee string) string {
	t.Helper()
	var out api.DecisionRaiseOut
	lead.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"kind": "technical", "addressee": addressee,
		"question": "With a discount code and a gift card, which applies first?",
		"options": []any{body{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms page"},
			body{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
		"recommendation": body{"option": "A", "reason": "Matches the terms; smallest change."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
	return out.Decision.Key
}

// answerAs answers a decision with option A as c.
func answerAs(t testing.TB, lead, c *apitest.Client, key, idem string) *apitest.Response {
	t.Helper()
	var v api.DecisionGetOut
	lead.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &v)
	return c.Call("decision.answer", apitest.P{"key": key}, body{"expected_version": v.Decision.Version, "kind": "option", "option": "A",
		"idempotency_key": idem})
}

// connectionVersion reads a connection's version as lead.
func connectionVersion(t testing.TB, lead *apitest.Client, id string) (int64, []string) {
	t.Helper()
	var out api.ConnectionGetOut
	lead.Call("connection.get", apitest.P{"id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	return out.Connection.Version, out.Connection.Scopes
}

// TestConnectionUpdateScopes (follow-up plan, section 2 and ruling 8; the 2b
// results' open point): an admin of every workspace a connection lists, on
// the web, replaces its scopes at its version, recorded as connection.updated
// with what it was. Its token changes with it, so a session started after
// the change has the new scopes (guard connection_update), and so does the
// session live before it, at once (BAT-D123; guard
// connection_update_at_once). A stale version is 409, and a revoked
// connection is refused.
func TestConnectionUpdateScopes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "box-a", "implementer")
		key := technical(t, lead, "impl-1")
		answerAs(t, lead, a, key, "PA:answer:1").WantProblem(t, http.StatusForbidden, "scope_missing")

		v, scopes := connectionVersion(t, lead, a.ConnectionID)
		if strings.Join(scopes, ",") != "read,write" {
			t.Fatalf("the connection's scopes are %v", scopes)
		}
		var out api.ConnectionUpdateOut
		r := lead.Call("connection.update", apitest.P{"id": a.ConnectionID}, body{"expected_version": v, "scopes": []string{"write", "read", "decide"},
			"confirm": []string{"decide"}})
		r.WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Connection.Version != v+1 || len(r.Body) > ackBudget {
			t.Errorf("connection.update answered %s", r.Body)
		}
		if _, scopes = connectionVersion(t, lead, a.ConnectionID); strings.Join(scopes, ",") != "decide,read,write" {
			t.Errorf("the connection's scopes are %v after the update", scopes)
		}
		ev := one[string](t, w, "SELECT payload FROM event WHERE workspace_id = 0 AND type = 'connection.updated' AND object_id = ?", a.ConnectionID)
		if !strings.Contains(ev, `"scopes":["decide","read","write"]`) || !strings.Contains(ev, `"was":{"scopes":["read","write"]}`) {
			t.Errorf("connection.updated %s", ev)
		}

		// The live session has decide at once, and so has a new one.
		answerAs(t, lead, a, key, "PA:answer:2").WantStatus(t, http.StatusCreated)
		restarted := startSession(t, w, a, implementerInPA)
		answerAs(t, lead, restarted, technical(t, lead, "impl-1"), "PA:answer:3").WantStatus(t, http.StatusCreated)

		lead.Call("connection.update", apitest.P{"id": a.ConnectionID}, body{"expected_version": v, "scopes": []string{"read"}}).
			WantProblem(t, http.StatusConflict, "version_conflict")
		lead.Call("connection.revoke", apitest.P{"id": a.ConnectionID}, body{"reason": "Connection retired"}).WantStatus(t, http.StatusOK)
		v, _ = connectionVersion(t, lead, a.ConnectionID)
		lead.Call("connection.update", apitest.P{"id": a.ConnectionID}, body{"expected_version": v, "scopes": []string{"read"}}).
			WantProblem(t, http.StatusBadRequest, "validation_failed")
		w.Check(t)
	})
}

// TestConnectionUpdateNarrowEndsSessions (ruling R82d; finding r-04): an
// admin removing a scope from a connection ends its live sessions in the same
// command, so none keeps the scope: the session that could answer a
// technical decision gets 401 session_ended (scopes_narrowed) at once, for
// an answer and a write alike, and connection.update says how many it ended.
// A session started after has the narrowed scopes, until one is added
// again, which ends nothing. Guard connection_update_narrow.
func TestConnectionUpdateNarrowEndsSessions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "box-a", "implementer", apitest.WithScopes("read", "write", "decide"))
		key := technical(t, lead, "impl-1")
		v, _ := connectionVersion(t, lead, a.ConnectionID)
		var out api.ConnectionUpdateOut
		lead.Call("connection.update", apitest.P{"id": a.ConnectionID}, body{"expected_version": v, "scopes": []string{"read"}}).
			WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.SessionsEnded != 1 {
			t.Errorf("connection.update ended %d sessions, want 1", out.SessionsEnded)
		}
		p := answerAs(t, lead, a, key, "PA:answer:narrow").WantProblem(t, http.StatusUnauthorized, "session_ended")
		if p.Extra["end_reason"] != "scopes_narrowed" {
			t.Errorf("end_reason %v, want scopes_narrowed", p.Extra["end_reason"])
		}
		a.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Still writing", "idempotency_key": "PA:t:narrow"}).
			WantProblem(t, http.StatusUnauthorized, "session_ended")
		if n := count(t, w, "event WHERE workspace_id = 0 AND type = 'session.ended' AND payload LIKE '%scopes_narrowed%'"); n != 1 {
			t.Errorf("%d session.ended for the narrowing, want 1", n)
		}
		// The next session has read only.
		next := startSession(t, w, a, implementerInPA)
		next.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Still writing", "idempotency_key": "PA:t:narrow2"}).
			WantProblem(t, http.StatusForbidden, "scope_missing")
		// Widening ends nothing, and the live session writes at once.
		v, _ = connectionVersion(t, lead, a.ConnectionID)
		out = api.ConnectionUpdateOut{}
		lead.Call("connection.update", apitest.P{"id": a.ConnectionID}, body{"expected_version": v, "scopes": []string{"read", "write"}}).
			WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.SessionsEnded != 0 {
			t.Errorf("widening ended %d sessions", out.SessionsEnded)
		}
		next.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		createTicket(t, next, apitest.PA, "PA:t:narrow3")
		w.Check(t)
	})
}

// TestConnectionUpdateReachesLiveSessions (BAT-D123): what is added to a
// connection holds at once in each of its live sessions, and
// connection.updated's gained names each with what it gained, a session
// that held less than its connection included. Another connection of the
// agent's and an ended session gain nothing. Raising the arcs level takes
// nothing away, so it ends no session and holds at once (guard
// connection_update_raise); lowering it, or taking one away in the same
// save as adding another, ends them all, and none gains.
func TestConnectionUpdateReachesLiveSessions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "box-a", "implementer")
		second, over := startSession(t, w, a, implementerInPA), startSession(t, w, a, implementerInPA)
		over.Call("session.end", apitest.P{"id": over.SessionID}, body{}).WantStatus(t, http.StatusOK)
		other := w.Agent("impl-1", "box-b", "implementer")
		held := func(c *apitest.Client) string {
			t.Helper()
			return one[string](t, w, "SELECT scopes FROM credential WHERE session_id = ? AND kind = 'session_token'", c.SessionID)
		}
		save := func(confirm []string, scopes ...string) (int, map[string][]string) {
			t.Helper()
			v, _ := connectionVersion(t, lead, a.ConnectionID)
			var out api.ConnectionUpdateOut
			lead.Call("connection.update", apitest.P{"id": a.ConnectionID}, body{"expected_version": v, "scopes": scopes, "confirm": confirm}).
				WantStatus(t, http.StatusOK).JSON(t, &out)
			var p struct {
				Gained map[string][]string `json:"gained"`
			}
			if err := json.Unmarshal([]byte(one[string](t, w, "SELECT payload FROM event WHERE workspace_id = 0 AND seq = ?", out.EventSeq)), &p); err != nil {
				t.Fatal(err)
			}
			return out.SessionsEnded, p.Gained
		}
		want := func(what string, ended int, gained map[string][]string, wantEnded int, wantGained map[string][]string) {
			t.Helper()
			if ended != wantEnded || !maps.EqualFunc(gained, wantGained, slices.Equal) {
				t.Errorf("%s: ended %d, gained %v; want %d, %v", what, ended, gained, wantEnded, wantGained)
			}
		}

		// The second session holds less than its connection: it gets the same.
		exec(t, w, `UPDATE credential SET scopes = '["read"]' WHERE session_id = ? AND kind = 'session_token'`, second.SessionID)
		ended, gained := save(nil, "read", "write", "attach")
		want("attach added", ended, gained, 0, map[string][]string{a.SessionID: {"attach"}, second.SessionID: {"attach", "write"}})
		for _, c := range []*apitest.Client{a, second} {
			if got := held(c); got != `["attach","read","write"]` {
				t.Errorf("a live session holds %s", got)
			}
		}
		if held(other) != `["read","write"]` || held(over) != `["read","write"]` {
			t.Errorf("the other connection's session holds %s, the ended one %s; neither gains", held(other), held(over))
		}
		ended, gained = save(nil, "read", "write", "attach")
		want("nothing added", ended, gained, 0, nil)

		ended, gained = save([]string{"arcs_propose"}, "read", "write", "arcs_propose", "attach")
		want("an arcs level added", ended, gained, 0, map[string][]string{a.SessionID: {"arcs_propose"}, second.SessionID: {"arcs_propose"}})
		ended, gained = save([]string{"arcs"}, "read", "write", "arcs", "attach")
		want("the level raised", ended, gained, 0, map[string][]string{a.SessionID: {"arcs"}, second.SessionID: {"arcs"}})
		if got := held(a); got != `["arcs","attach","read","write"]` {
			t.Errorf("after the raise the live session holds %s", got)
		}
		ended, gained = save([]string{"arcs_propose"}, "read", "write", "arcs_propose", "attach")
		want("the level lowered", ended, gained, 2, nil)
		a.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantProblem(t, http.StatusUnauthorized, "session_ended")

		third := startSession(t, w, a, implementerInPA)
		ended, gained = save([]string{"decide"}, "read", "write", "decide", "arcs_propose")
		want("decide added and attach taken away", ended, gained, 1, nil)
		third.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantProblem(t, http.StatusUnauthorized, "session_ended")
		w.Check(t)
	})
}

// fakeProposals stands in for the proposal module (builder B3's): its hook
// consumes any proposal key, naming coord-1 as the proposer, and remembers
// the connection an approved connection.add made; its proposal.collect issues
// that connection's code through identity.IssueCode.
type fakeProposals struct {
	mu          sync.Mutex
	connections map[string]string
}

func (f *fakeProposals) Consume(c *core.Cmd, _ *registry.Spec, key string, _ []byte) (*core.ProposalRef, error) {
	wsKey, _, _ := core.SplitProposalKey(key)
	ws, err := core.WorkspaceID(c.Ctx, c.Q, wsKey)
	if err != nil {
		return nil, err
	}
	return &core.ProposalRef{Key: key, Proposer: "coord-1", WS: ws}, nil
}

func (f *fakeProposals) Approved(c *core.Cmd, p *core.ProposalRef) error {
	var id string
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT object_id FROM event WHERE workspace_id = 0 AND type = 'connection.added' ORDER BY seq DESC LIMIT 1").
		Scan(&id); err != nil {
		return err
	}
	f.mu.Lock()
	f.connections[p.Key] = id
	f.mu.Unlock()
	return nil
}

func (f *fakeProposals) module() deps.Module {
	return deps.Module{Name: "proposal-fake",
		Provide: func(*deps.Deps) { core.UseProposals(f) },
		Bind: func(r *registry.Registry, _ deps.Deps) {
			core.BindWrite(r, "proposal.collect", core.Write[api.ProposalCollectIn, struct{}, api.ProposalCollectOut]{
				Apply: func(c *core.Cmd, in *api.ProposalCollectIn, _ *struct{}) (*api.ProposalCollectOut, error) {
					f.mu.Lock()
					id := f.connections[in.Key]
					f.mu.Unlock()
					code, expires, err := identity.IssueCode(c, id)
					if err != nil {
						return nil, err
					}
					return &api.ProposalCollectOut{Connection: api.ConnectionRef{ID: id, Version: 1}, EnrolmentCode: code, CodeExpiresAt: expires}, nil
				}})
		}}
}

// TestApprovedConnectionAddWithholdsCode (follow-up plan, section 2 and ruling
// 7): connection.add approving a proposal adds the connection, but withholds its
// enrolment code from the approver: its answer carries none and no code
// exists (guard withhold_code). identity.IssueCode then issues the code to
// whoever collects it, which enrols the connection, recorded as
// credential.issued; once the connection is enrolled there is none to issue.
func TestApprovedConnectionAddWithholdsCode(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		f := &fakeProposals{connections: map[string]string{}}
		w := realWorld(t, engine, apitest.WithModule(f.module(), "proposal"))
		lead := w.Lead()
		w.Agent("impl-1", "box-a", "implementer")
		coord := w.Agent("coord-1", "box-c", "coordinator", apitest.WithScopes("read", "write", "propose"))
		var out api.ConnectionAddOut
		r := lead.Call("connection.add", apitest.P{"handle": "impl-1"}, body{"proposal": "PA-P1", "host_label": "box-m", "workspaces": []string{apitest.PA},
			"scopes": []string{"read", "write"}, "responsible": "lead"}).WantStatus(t, http.StatusCreated)
		r.JSON(t, &out)
		if out.EnrolmentCode != "" || out.EnrollCommand != "" || strings.Contains(string(r.Body), "bt_") {
			t.Fatalf("the approval showed the approver a code: %s", r.Body)
		}
		if n := count(t, w, "credential WHERE connection_id = ?", out.Connection.ID); n != 0 {
			t.Fatalf("the approval issued %d credentials", n)
		}
		var got api.ProposalCollectOut
		coord.Call("proposal.collect", apitest.P{"key": "PA-P1"}, body{}).WantStatus(t, http.StatusCreated).JSON(t, &got)
		if !strings.HasPrefix(got.EnrolmentCode, "bt_e_") || got.CodeExpiresAt != w.Clock.NowMs()+15*60*1000 {
			t.Fatalf("collected %+v", got)
		}
		if n := count(t, w, "event WHERE workspace_id = 0 AND type = 'credential.issued' AND payload LIKE ?", "%"+out.Connection.ID+"%"); n != 1 {
			t.Errorf("%d credential.issued for the collected code, want 1", n)
		}
		enroll(w, got.EnrolmentCode, "10.60.0.1", newInstall(), "box-m").WantStatus(t, http.StatusCreated)
		coord.Call("proposal.collect", apitest.P{"key": "PA-P1"}, body{}).WantProblem(t, http.StatusConflict, "request_closed")
		// The collected code is stored only as its hash (follow-up plan,
		// section 7's TestNoStoredSecret row).
		noStoredSecret(t, w)
		w.Check(t)
	})
}

// TestConnectionPowersNeedConfirm (R95(a)):
// connection.add and connection.update refuse to give decide, propose or
// provision unless confirm lists it, with 422 confirmation_required
// naming what is missing, and record nothing. connection.add needs every
// power its scopes give, connection.update only those it adds; taking a
// power away needs nothing. An approval of a proposal sends confirm too:
// the proposal's body never holds it (guard connection_confirm).
func TestConnectionPowersNeedConfirm(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		w.Agent("impl-1", "box-a", "implementer")
		coord := w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "propose"))
		needs := func(r *apitest.Response, want ...string) {
			t.Helper()
			p := r.WantProblem(t, http.StatusUnprocessableEntity, "confirmation_required")
			got, _ := p.Extra["needed"].([]any)
			var names []string
			for _, n := range got {
				s, _ := n.(string)
				names = append(names, s)
			}
			if strings.Join(names, ",") != strings.Join(want, ",") {
				t.Errorf("%s: needed %v, want %v (%s)", r.Op, names, want, p.Detail)
			}
		}
		add := func(scopes, confirm []string) *apitest.Response {
			b := body{"host_label": "box-c", "workspaces": []string{apitest.PA}, "scopes": scopes, "responsible": apitest.LeadHandle}
			if confirm != nil {
				b["confirm"] = confirm
			}
			return lead.Call("connection.add", apitest.P{"handle": "impl-1"}, b)
		}
		before := head(t, w, 0)
		for _, power := range []string{"decide", "propose", "provision"} {
			needs(add([]string{"read", power}, nil), power)
			needs(add([]string{"read", power}, []string{}), power)
		}
		needs(add([]string{"read", "decide", "propose", "provision"}, []string{"propose"}), "decide", "provision")
		if got := head(t, w, 0); got != before {
			t.Errorf("the refused additions recorded events: head %d, want %d", got, before)
		}
		var added api.ConnectionAddOut
		add([]string{"read", "decide"}, []string{"decide"}).WantStatus(t, http.StatusCreated).JSON(t, &added)
		add([]string{"read", "write"}, nil).WantStatus(t, http.StatusCreated)

		id := added.Connection.ID
		update := func(scopes, confirm []string) *apitest.Response {
			v, _ := connectionVersion(t, lead, id)
			b := body{"expected_version": v, "scopes": scopes}
			if confirm != nil {
				b["confirm"] = confirm
			}
			return lead.Call("connection.update", apitest.P{"handle": "impl-1", "id": id}, b)
		}
		before = head(t, w, 0)
		needs(update([]string{"read", "decide", "propose"}, nil), "propose")
		needs(update([]string{"read", "decide", "provision"}, []string{"decide"}), "provision")
		needs(update([]string{"read", "decide", "propose", "provision"}, []string{"propose"}), "provision")
		if got := head(t, w, 0); got != before {
			t.Errorf("the refused updates recorded events: head %d, want %d", got, before)
		}
		update([]string{"read", "decide", "propose"}, []string{"propose"}).WantStatus(t, http.StatusOK)
		update([]string{"read"}, nil).WantStatus(t, http.StatusOK)
		if _, scopes := connectionVersion(t, lead, id); strings.Join(scopes, ",") != "read" {
			t.Fatalf("the connection's scopes are %v", scopes)
		}

		// A proposal to add decide: its body holds no confirm, so the
		// approval must send it.
		v, _ := connectionVersion(t, lead, id)
		var proposed api.ProposalCreateOut
		coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "PA:propose:decide", "operation": "connection.update",
			"params": body{"handle": "impl-1", "id": id}, "body": body{"expected_version": v, "scopes": []string{"read", "decide"},
				"confirm": []string{"decide"}}, "reason": "impl-1 answers the technical decisions."}).
			WantStatus(t, http.StatusCreated).JSON(t, &proposed)
		_, number, _ := core.SplitProposalKey(proposed.Proposal.Key)
		stored := one[string](t, w, "SELECT body FROM proposal WHERE number = ? AND workspace_id = ?", number, w.WS(apitest.PA))
		if strings.Contains(stored, "confirm") {
			t.Errorf("the proposal's stored body holds confirm: %s", stored)
		}
		approve := body{"expected_version": v, "scopes": []string{"read", "decide"}, "proposal": proposed.Proposal.Key}
		before = head(t, w, 0)
		needs(lead.Call("connection.update", apitest.P{"handle": "impl-1", "id": id}, approve), "decide")
		if got := head(t, w, 0); got != before {
			t.Errorf("the refused approval recorded events: head %d, want %d", got, before)
		}
		approve["confirm"] = []string{"decide"}
		lead.Call("connection.update", apitest.P{"handle": "impl-1", "id": id}, approve).WantStatus(t, http.StatusOK)
		if _, scopes := connectionVersion(t, lead, id); strings.Join(scopes, ",") != "decide,read" {
			t.Errorf("after the approval the connection's scopes are %v", scopes)
		}
		if st := one[string](t, w, "SELECT state FROM proposal WHERE number = ? AND workspace_id = ?", number, w.WS(apitest.PA)); st != "approved" {
			t.Errorf("the proposal is %s after its approval", st)
		}
		w.Check(t)
	})
}

// TestConnectionUpdateWhileSessionStarts: a session start that was let in
// before a save, and waits for it, begins with what the connection holds
// after it: a permission added is not missed, and one taken away is not
// kept, which the save could not end a session for. The start reads its
// token again under the lock (guard credential_recheck).
func TestConnectionUpdateWhileSessionStarts(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var armed atomic.Bool
		saving, starting := make(chan struct{}, 1), make(chan struct{}, 1)
		hooks := &core.Hooks{BeforeLock: func(op string) {
			if op == "session.start" && armed.Load() {
				starting <- struct{}{}
			}
		}, AfterRecheck: func(op string) {
			if op == "connection.update" && armed.Load() {
				saving <- struct{}{}
				select {
				case <-starting:
				case <-time.After(10 * time.Second):
				}
			}
		}}
		w := realWorld(t, engine, apitest.WithHooks(hooks))
		a := w.Agent("impl-1", "box-a", "implementer")
		for _, scopes := range [][]string{{"attach", "read", "write"}, {"read"}} {
			v, _ := connectionVersion(t, w.Lead(), a.ConnectionID)
			armed.Store(true)
			saved := make(chan *apitest.Response, 1)
			go func() {
				saved <- w.Lead().Call("connection.update", apitest.P{"id": a.ConnectionID}, body{"expected_version": v, "scopes": scopes})
			}()
			<-saving
			started := startSession(t, w, a, implementerInPA)
			armed.Store(false)
			(<-saved).WantStatus(t, http.StatusOK)
			var held []string
			if err := json.Unmarshal([]byte(one[string](t, w, "SELECT scopes FROM credential WHERE session_id = ?", started.SessionID)), &held); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(held, scopes) || sessionEnd(t, w, started.SessionID) != "" {
				t.Errorf("a session that started behind the save to %v holds %v, ended %q", scopes, held, sessionEnd(t, w, started.SessionID))
			}
		}
	})
}
