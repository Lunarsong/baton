package identity_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/clock"
	"baton/internal/lint"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSetupToRevocation is P3's end-to-end acceptance on the real
// operations alone, from a first start: setup, invite, accept, login, add a
// connection, enrol, confirm, start a session, write, then revoke the connection,
// and an open long-poll of the session gets 401 session_ended within 1 s.
// Every check holds, the identity checks included.
func TestSetupToRevocation(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.NewBare(t, engine)
		const ws = "BASIC"
		lpw := newPassword()
		lead := w.SignedIn(w.Anonymous().WithToken(apitest.LinkToken(w.SetupLink())).Call("setup.complete", nil,
			body{"handle": "lead", "password": lpw, "workspace_key": "BASIC", "workspace_name": "Basic"}).WantStatus(t, http.StatusCreated), "lead", lpw)

		var created api.PersonCreateOut
		lead.Call("person.create", nil, body{"handle": "dev-1", "idempotency_key": "invite:dev-1"}).
			WantStatus(t, http.StatusCreated).JSON(t, &created)
		dpw := newPassword()
		w.Anonymous().WithToken(apitest.LinkToken(created.InvitationLink)).Call("password.link_accept", nil, body{"password": dpw}).
			WantStatus(t, http.StatusOK)
		dev := w.SignedIn(login(w, "dev-1", dpw).WantStatus(t, http.StatusOK), "dev-1", dpw)
		lead.Call("member.add", apitest.P{"ws": ws}, body{"handle": "dev-1", "access": "member"}).WantStatus(t, http.StatusCreated)

		lead.Call("agent.create", nil, body{"handle": "impl-1"}).WantStatus(t, http.StatusCreated)
		lead.Call("member.add", apitest.P{"ws": ws}, body{"handle": "impl-1", "access": "agent", "roles": []string{"implementer"}}).
			WantStatus(t, http.StatusCreated)
		added := addConnection(t, lead, "impl-1", "box-b", []string{ws}, "dev-1", nil)
		install, addr := newInstall(), "10.40.0.10"
		var enrolled api.ConnectionEnrollOut
		enroll(w, added.EnrolmentCode, addr, install, "box-b").WantStatus(t, http.StatusCreated).JSON(t, &enrolled)
		dev.Call("connection.confirm", apitest.P{"id": added.Connection.ID}, body{"expected_version": enrolled.Connection.Version}).
			WantStatus(t, http.StatusOK)
		var started api.SessionStartOut
		w.Token(enrolled.ConnectionToken).From(addr).Call("session.start", nil, body{"acting_roles": map[string]string{ws: "implementer"},
			"install_id": install, "host_label": "box-b", "client_version": "1.0.0", "model": "model-x", "harness": "harness-y"}).
			WantStatus(t, http.StatusCreated).JSON(t, &started)
		agent := w.Token(started.SessionToken).From(addr)
		agent.Handle = "impl-1"
		key := createTicket(t, agent, ws, "BASIC:flow:1")

		var page api.EventReadOut
		agent.Call("event.read", apitest.P{"ws": ws}, nil).WantStatus(t, http.StatusOK).JSON(t, &page)
		last := page.Events[len(page.Events)-1]
		if last.Type != "ticket.created" || last.Actor.HostLabel != "box-b" || last.Actor.Session != started.Session.ID ||
			last.Actor.Role != "implementer" {
			t.Errorf("%s's event: %+v", key, last)
		}

		poll := longPoll(t, w, agent, ws)
		settle()
		lead.Call("connection.revoke", apitest.P{"id": added.Connection.ID}, body{"reason": "Connection retired"}).WantStatus(t, http.StatusOK)
		revokedAt := time.Now()
		select {
		case got := <-poll:
			p := got.r.WantProblem(t, 401, "session_ended")
			if p.Extra["end_reason"] != "connection_revoked" {
				t.Errorf("end_reason %v", p.Extra["end_reason"])
			}
			if d := got.at.Sub(revokedAt); d > time.Second {
				t.Errorf("the long-poll closed %v after the revocation, want within 1 s", d)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the long-poll is still open 5 s after the revocation")
		}
		w.Token(enrolled.ConnectionToken).From(addr).Call("workspace.get", apitest.P{"ws": ws}, nil).WantProblem(t, 401, "token_revoked")
		dev.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestNoStoredSecret runs the identity flows that show a secret once, each
// keyed where the operation takes a key and replayed, then scans every
// stored idempotency response and every event's payload and actor with the
// lint's token-baton rule: no bt_ secret is stored (plan section 3). Each
// replay says what it withheld.
func TestNoStoredSecret(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "box-a", "implementer")
		w.Human("dev-1", apitest.Member, apitest.PA)

		replay := func(op string, p apitest.P, b body, withheld ...string) {
			t.Helper()
			first := lead.Call(op, p, b)
			if first.Status != http.StatusCreated && first.Status != http.StatusOK {
				t.Fatalf("%s: %d %s", op, first.Status, first.Body)
			}
			var again struct {
				Replayed bool     `json:"replayed"`
				Withheld []string `json:"withheld"`
			}
			lead.Call(op, p, b).WantStatus(t, http.StatusOK).JSON(t, &again)
			if !again.Replayed || strings.Join(again.Withheld, ",") != strings.Join(withheld, ",") {
				t.Errorf("%s's replay: replayed %v, withheld %v; want %v", op, again.Replayed, again.Withheld, withheld)
			}
		}
		replay("person.create", nil, body{"handle": "dev-2", "idempotency_key": "secret:1"}, "invitation_link")
		replay("connection.add", apitest.P{"handle": "impl-1"}, body{"host_label": "box-s", "workspaces": []string{apitest.PA},
			"scopes": []string{"read"}, "responsible": "lead", "idempotency_key": "secret:2"}, "enroll_command", "enrolment_code")
		replay("token.create", nil, body{"label": "laptop CLI", "workspaces": []string{apitest.PA}, "scopes": []string{"read"},
			"expires_in_days": 7, "idempotency_key": "secret:3"}, "personal_token")
		lead.Call("person.reset_link", apitest.P{"handle": "dev-1"}, nil).WantStatus(t, http.StatusCreated)
		startSession(t, w, a, implementerInPA)
		var reissued api.ConnectionReissueCodeOut
		added := addConnection(t, lead, "impl-1", "box-t", []string{apitest.PA}, "lead", nil)
		lead.Call("connection.reissue_code", apitest.P{"id": added.Connection.ID}, nil).WantStatus(t, http.StatusCreated).JSON(t, &reissued)
		enroll(w, reissued.EnrolmentCode, "10.50.0.1", newInstall(), "box-t").WantStatus(t, http.StatusCreated)
		// An enrolment request's code is shown once, to the device, and
		// stored only as its hash (follow-up plan, section 7); the keyed
		// approval, its replay and the pickup store none.
		d := newDevice(110, "box-q")
		ask(t, w, d, askBody(d, "coord-1", true, map[string]string{apitest.PA: "coordinator"}))
		ab := body{"expected_version": card(t, lead, d.out.Request.ID).Version, "user_code": d.out.UserCode, "confirm": newTicks,
			"idempotency_key": "secret:4"}
		lead.Call("enrolment.approve", apitest.P{"id": d.out.Request.ID}, ab).WantStatus(t, http.StatusOK)
		lead.Call("enrolment.approve", apitest.P{"id": d.out.Request.ID}, ab).WantStatus(t, http.StatusOK)
		pickup(w, d).WantStatus(t, http.StatusCreated)
		if n := count(t, w, "credential WHERE id = ? AND secret_hash = ? AND secret_hash <> ?", requestCred(d),
			clock.TokenHash(d.out.RequestCode), d.out.RequestCode); n != 1 {
			t.Errorf("the request code's credential does not hold its hash alone")
		}

		// A grant's connection use shows its code once, to the grantee; a
		// keyed replay withholds it.
		setGrants(t, lead, apitest.PA, true)
		coord := w.Agent("coord-2", "box-c", "coordinator", apitest.WithScopes("read", "write", "provision"))
		g := newGrant(t, lead, grantBody(body{"grantee": "coord-2"}))
		pb := body{"idempotency_key": "secret:5", "grant": g, "agent": "coord-2", "host_label": "box-g", "workspaces": []string{apitest.PA},
			"scopes": []string{"read"}}
		coord.Call("provision.connection_add", nil, pb).WantStatus(t, http.StatusCreated)
		var again struct {
			Replayed bool     `json:"replayed"`
			Withheld []string `json:"withheld"`
		}
		coord.Call("provision.connection_add", nil, pb).WantStatus(t, http.StatusOK).JSON(t, &again)
		if !again.Replayed || strings.Join(again.Withheld, ",") != "enroll_command,enrolment_code" {
			t.Errorf("provision.connection_add's replay: %+v", again)
		}
		if n := count(t, w, "idempotency"); n < 5 {
			t.Fatalf("only %d idempotency records to scan", n)
		}
		noStoredSecret(t, w)
	})
}

// noStoredSecret scans every stored idempotency response and every event's
// payload and actor with the lint's token-baton rule: no bt_ secret is
// stored (plan section 3).
func noStoredSecret(t testing.TB, w *apitest.World) {
	t.Helper()
	ctx := context.Background()
	var fields []lint.Field
	scan := func(query string) {
		rows, err := w.Store().R.QueryContext(ctx, query)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var name, v string
			if err := rows.Scan(&name, &v); err != nil {
				t.Fatal(err)
			}
			fields = append(fields, lint.Field{Name: name, Value: v, Class: lint.Text})
		}
	}
	scan("SELECT 'idempotency ' || key, response_body FROM idempotency")
	scan("SELECT 'event payload ' || type, payload FROM event")
	scan("SELECT 'event actor ' || type, actor FROM event")
	for _, m := range lint.Check(fields) {
		if m.Rule == "token-baton" {
			t.Errorf("%s stores a Baton secret (%s)", m.Field, m.Text)
		}
	}
}
