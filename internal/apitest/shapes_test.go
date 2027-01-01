package apitest

// TestFixtureShapesMatchNewWrites (RS-I25; R112e's G8; RT2-08): the
// released slices' fixtures hold events
// and rows in the shapes the server writes today, so no event type, actor
// record or stored answer has two shapes. It compares, by keys and never by
// values, what the four fixtures hold with what this server writes when a
// world is driven through every writer the fixtures' records came from.

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/config"
	"baton/internal/store"
	"baton/internal/testenv"
)

// shapedEvents are the event types P1 to P21, whose
// payloads name a person, an agent, a member, an actor or a connection, or
// an operation or a value about one: each payload's shape is compared
// whole. Every event's actor record is compared too, whatever its type.
var shapedEvents = map[string]bool{
	"connection.added": true, "connection.confirmed": true, "connection.updated": true, "connection.enrolled": true,
	"connection.revoked": true, "session.started": true, "session.ended": true, "credential.issued": true, "credential.revoked": true,
	"enrolment.approved": true, "grant.used": true, "grant.revoked": true, "grant.cascaded": true, "proposal.collected": true,
	"proposal.created": true, "proposal.approved": true, "agent.created": true, "agent.updated": true, "person.created": true,
	"person.updated": true, "person.password_changed": true, "member.added": true, "member.updated": true, "member.removed": true,
	"config.changed": true,
}

// shapedAnswers are the operations whose stored answers and targets name
// a person, an agent or a connection (R3's schema table).
var shapedAnswers = map[string]bool{
	"agent.create": true, "agent.update": true, "person.create": true, "person.update": true, "connection.add": true,
	"connection.confirm": true, "connection.revoke": true, "connection.update": true, "enrolment.approve": true,
	"proposal.collect": true, "provision.connection_add": true, "provision.member_add": true, "grant.revoke": true,
}

// opaque are the keys whose values are user text or a map keyed by
// workspace, whose own keys are not the API's: a workflow config, and the
// acting roles by workspace.
var opaque = map[string]bool{"config": true, "acting_roles": true}

// shapeOf is a JSON value's shape: an object's sorted keys, each with its
// value's shape; a list's distinct element shapes; "_" for a scalar.
func shapeOf(v any) string {
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			if opaque[k] {
				parts[i] = k + ":*"
				continue
			}
			parts[i] = k + ":" + shapeOf(x[k])
		}
		return "{" + strings.Join(parts, ",") + "}"
	case []any:
		seen := map[string]bool{}
		var parts []string
		for _, e := range x {
			if s := shapeOf(e); !seen[s] {
				seen[s] = true
				parts = append(parts, s)
			}
		}
		sort.Strings(parts)
		return "[" + strings.Join(parts, "|") + "]"
	case nil:
		return "null"
	}
	return "_"
}

func shapeOfJSON(t testing.TB, raw string) string {
	t.Helper()
	if raw == "" {
		return "none"
	}
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatalf("%q: %v", raw, err)
	}
	return shapeOf(v)
}

// shapes are the shapes found, each by what it is the shape of.
type shapes map[string]map[string]bool

func (s shapes) add(what, shape string) {
	if s[what] == nil {
		s[what] = map[string]bool{}
	}
	s[what][shape] = true
}

// actorShape names an actor record by its kind and credential, which
// decide its keys.
func actorShape(t testing.TB, raw string) (what, shape string) {
	t.Helper()
	var a map[string]any
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		t.Fatalf("actor %q: %v", raw, err)
	}
	kind, _ := a["kind"].(string)
	cred, _ := a["credential"].(string)
	return "actor " + kind + "/" + cred, shapeOf(a)
}

// fixtureShapes reads the shapes of the four fixtures' events, proposals
// and stored answers.
func fixtureShapes(t *testing.T) shapes {
	out := shapes{}
	for _, spec := range []*fixtureSpec{slice1World, slice2aWorld, slice2bWorld, followupWorld} {
		fx := readFixture(t, spec)
		for _, e := range fx.Tables["event"] {
			what, shape := actorShape(t, text(e, "actor"))
			out.add(what, shape)
			if ty := text(e, "type"); shapedEvents[ty] && num(t, e, "redacted") == 0 {
				out.add("event "+ty, shapeOfJSON(t, text(e, "payload")))
			}
		}
		for _, p := range fx.Tables["proposal"] {
			out.add("proposal "+text(p, "operation"), shapeOfJSON(t, text(p, "params"))+" "+shapeOfJSON(t, text(p, "body")))
		}
		for _, r := range fx.Tables["idempotency"] {
			if op := text(r, "op"); shapedAnswers[op] {
				out.add("answer "+op, shapeOfJSON(t, text(r, "target"))+" "+shapeOfJSON(t, text(r, "response_body")))
			}
		}
	}
	return out
}

// storedShapes reads the same shapes from a world's database.
func storedShapes(t *testing.T, q store.Queryer) shapes {
	ctx := context.Background()
	out := shapes{}
	rows, err := q.QueryContext(ctx, "SELECT type, actor, payload, redacted FROM event ORDER BY workspace_id, seq")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var ty, actor, payload string
		var redacted int64
		if err := rows.Scan(&ty, &actor, &payload, &redacted); err != nil {
			t.Fatal(err)
		}
		what, shape := actorShape(t, actor)
		out.add(what, shape)
		if shapedEvents[ty] && redacted == 0 {
			out.add("event "+ty, shapeOfJSON(t, payload))
		}
	}
	rows.Close()
	rows, err = q.QueryContext(ctx, "SELECT operation, params, body FROM proposal")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var op, params, body string
		if err := rows.Scan(&op, &params, &body); err != nil {
			t.Fatal(err)
		}
		out.add("proposal "+op, shapeOfJSON(t, params)+" "+shapeOfJSON(t, body))
	}
	rows.Close()
	rows, err = q.QueryContext(ctx, "SELECT op, target, COALESCE(response_body, '') FROM idempotency")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var op, target, body string
		if err := rows.Scan(&op, &target, &body); err != nil {
			t.Fatal(err)
		}
		if shapedAnswers[op] {
			out.add("answer "+op, shapeOfJSON(t, target)+" "+shapeOfJSON(t, body))
		}
	}
	rows.Close()
	return out
}

// TestFixtureShapesMatchNewWrites: every shape the four fixtures hold, of
// an actor record by its kind and credential, of the payload of each event
// type P1 to P21, of a proposal's params and body by its
// operation, and of a stored answer's target and body by its operation,
// is one this server writes. The world below is driven through each writer
// those records came from, approvals of proposals among them, so that an
// approved write is compared with an approved write.
func TestFixtureShapesMatchNewWrites(t *testing.T) {
	want := fixtureShapes(t)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := NewReal(t, engine)
		everyWriter(t, w)
		got := storedShapes(t, w.Store().R)
		// The seed writes only with --demo, whose Project A has no admin
		// until setup.complete makes the operator its admin (R364): a
		// demo world of its own drives both writers.
		demo := NewBare(t, engine, WithConfig(func(c *config.Config) { c.Demo = true }))
		demo.Anonymous().WithToken(LinkToken(demo.SetupLink())).Call("setup.complete", nil, map[string]any{"handle": LeadHandle,
			"password": password(), "workspace_key": "ACME", "workspace_name": "Acme"}).WantStatus(t, http.StatusCreated)
		for what, set := range storedShapes(t, demo.Store().R) {
			for shape := range set {
				got.add(what, shape)
			}
		}
		var missing []string
		for what, set := range want {
			for shape := range set {
				if !got[what][shape] {
					missing = append(missing, what+" "+shape)
				}
			}
		}
		sort.Strings(missing)
		for _, m := range missing {
			t.Errorf("the fixtures hold a shape this server does not write: %s", m)
		}
		n := 0
		for _, set := range want {
			n += len(set)
		}
		t.Logf("%d shapes in %d groups compared", n, len(want))
	})
}

// everyWriter drives a world through every writer whose records the
// fixtures hold: direct writes, keyed so that their answers are stored;
// a grant's uses; an enrolment request approved and picked up; a proposal
// of every proposable operation, approved; a person's own sign-ins, link
// and CLI session; and the system's jobs.
func everyWriter(t *testing.T, w *World) {
	t.Helper()
	ctx := context.Background()
	lead := w.Lead()
	keys := 0
	key := func(tag string) string {
		keys++
		return PA + ":" + tag + ":" + strconv.Itoa(keys)
	}
	q := w.Store().R
	one := func(query string, args ...any) string {
		t.Helper()
		var v string
		if err := q.QueryRowContext(ctx, query, args...).Scan(&v); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return v
	}
	connectionVersion := func(id string) int64 {
		t.Helper()
		v, err := strconv.ParseInt(one("SELECT CAST(version AS TEXT) FROM connection WHERE id = ?", id), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	memberVersion := func(ws, handle string) int64 {
		t.Helper()
		v, err := strconv.ParseInt(one(`SELECT CAST(m.version AS TEXT) FROM membership m JOIN actor a ON a.id = m.actor_id
			WHERE m.workspace_id = ? AND a.handle = ?`, w.WS(ws), handle), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	agentVersion := func(handle string) int64 {
		t.Helper()
		var out api.AgentGetOut
		lead.Call("agent.get", P{"handle": handle}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		return out.Agent.Version
	}

	// The cast: coord-1 proposes and provisions; impl-1 decides; rev-1
	// reviews; mix-1 works in PA and PB; adm-1 administers PA alone.
	coord := w.Agent("coord-1", "box-k", "coordinator", WithScopes("read", "write", "propose", "provision"))
	impl := w.Agent("impl-1", "box-a", "implementer", WithScopes("read", "write", "decide"))
	rev := w.Agent("rev-1", "box-r", "reviewer")
	mix := w.Agent("mix-1", "box-x", "implementer", OnWorkspaces(PA, PB))
	adm := w.Human("adm-1", Admin, PA)
	impl.Call("ticket.create", P{"ws": PA}, map[string]any{"idempotency_key": key("ticket"), "title": "Checkout flow: wrong total"}).
		WantStatus(t, http.StatusCreated)

	// Direct writes, keyed.
	lead.Call("agent.create", nil, map[string]any{"idempotency_key": key("agent"), "handle": "impl-2", "display_name": "Implementer 2"}).
		WantStatus(t, http.StatusCreated)
	lead.Call("agent.update", P{"handle": "impl-2"}, map[string]any{"idempotency_key": key("agent"), "expected_version": agentVersion("impl-2"),
		"disabled": true}).WantStatus(t, http.StatusOK)
	lead.Call("agent.update", P{"handle": "impl-2"}, map[string]any{"idempotency_key": key("agent"), "expected_version": agentVersion("impl-2"),
		"disabled": false}).WantStatus(t, http.StatusOK)
	var invited api.PersonCreateOut
	lead.Call("person.create", nil, map[string]any{"idempotency_key": key("person"), "handle": "dev-1"}).WantStatus(t, http.StatusCreated).
		JSON(t, &invited)
	var dev api.PersonGetOut
	lead.Call("person.get", P{"handle": "dev-1"}, nil).WantStatus(t, http.StatusOK).JSON(t, &dev)
	lead.Call("person.update", P{"handle": "dev-1"}, map[string]any{"idempotency_key": key("person"), "expected_version": dev.Person.Version,
		"display_name": "Dev One"}).WantStatus(t, http.StatusOK)
	pw := password()
	r := w.Anonymous().WithToken(LinkToken(invited.InvitationLink)).Call("password.link_accept", nil, map[string]any{"password": pw}).
		WantStatus(t, http.StatusOK)
	w.signedIn(r, "dev-1", pw)
	w.Anonymous().Call("auth.login", nil, map[string]any{"handle": "dev-1", "password": pw}).WantStatus(t, http.StatusOK)
	lead.Call("member.add", P{"ws": PA}, map[string]any{"handle": "dev-1", "access": "viewer"}).WantStatus(t, http.StatusCreated)
	lead.Call("member.remove", P{"ws": PA, "handle": "dev-1"}, map[string]any{"expected_version": memberVersion(PA, "dev-1"),
		"reason": "Joined by mistake"}).WantStatus(t, http.StatusOK)

	var added api.ConnectionAddOut
	lead.Call("connection.add", P{"handle": "impl-1"}, map[string]any{"idempotency_key": key("connection"), "host_label": "box-b",
		"workspaces": []string{PA}, "scopes": []string{"read", "write"}, "responsible": LeadHandle}).WantStatus(t, http.StatusCreated).JSON(t, &added)
	lead.Call("connection.revoke", P{"handle": "impl-1", "id": added.Connection.ID}, map[string]any{"idempotency_key": key("connection"),
		"reason": "Never enrolled"}).WantStatus(t, http.StatusOK)
	lead.Call("connection.update", P{"handle": "impl-1", "id": impl.ConnectionID}, map[string]any{"idempotency_key": key("connection"),
		"expected_version": connectionVersion(impl.ConnectionID), "scopes": []string{"read", "write"}}).WantStatus(t, http.StatusOK)
	lead.Call("connection.revoke", P{"handle": "rev-1", "id": rev.ConnectionID}, map[string]any{"idempotency_key": key("connection"),
		"reason": "Retired"}).WantStatus(t, http.StatusOK)
	adm.Call("connection.revoke", P{"handle": "mix-1", "id": mix.ConnectionID}, map[string]any{"reason": "Leaves PA"}).WantStatus(t, http.StatusOK)

	// A connection confirmed with a key: a fresh one, enrolled.
	var fresh api.ConnectionAddOut
	lead.Call("connection.add", P{"handle": "rev-1"}, map[string]any{"host_label": "box-r2", "workspaces": []string{PA},
		"scopes": []string{"read"}, "responsible": LeadHandle}).WantStatus(t, http.StatusCreated).JSON(t, &fresh)
	var enrolled api.ConnectionEnrollOut
	w.Token(fresh.EnrolmentCode).From("10.40.0.2").Call("connection.enroll", nil, map[string]any{"install_id": clock.Secret(16),
		"host_label": "box-r2", "client_version": ClientVersion}).WantStatus(t, http.StatusCreated).JSON(t, &enrolled)
	lead.Call("connection.confirm", P{"handle": "rev-1", "id": fresh.Connection.ID}, map[string]any{"idempotency_key": key("connection"),
		"expected_version": enrolled.Connection.Version}).WantStatus(t, http.StatusOK)

	// A person's CLI session, from a personal token.
	var tok api.TokenCreateOut
	lead.Call("token.create", nil, map[string]any{"label": "laptop CLI", "workspaces": []string{PA}, "scopes": []string{"read", "write"},
		"expires_in_days": 30}).WantStatus(t, http.StatusCreated).JSON(t, &tok)
	var cli api.SessionStartOut
	w.Token(tok.PersonalToken).From("192.0.2.10").Call("session.start", nil, map[string]any{"acting_roles": map[string]string{PA: "owner"},
		"install_id": clock.Secret(16), "host_label": "box-l", "client_version": ClientVersion}).WantStatus(t, http.StatusCreated).JSON(t, &cli)
	var tk api.TicketCreateOut
	lead.Call("ticket.create", P{"ws": PA}, map[string]any{"title": "Refunds round down"}).WantStatus(t, http.StatusCreated).JSON(t, &tk)
	var tv api.TicketGetOut
	lead.Call("ticket.get", P{"key": tk.Ticket.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &tv)
	w.Token(cli.SessionToken).From("192.0.2.10").Call("ticket.update", P{"key": tk.Ticket.Key}, map[string]any{"expected_version": tv.Ticket.Version,
		"title": "Refunds round down to the cent"}).WantStatus(t, http.StatusOK)

	// A grant: a new agent, an existing agent's added role and a
	// connection, then revoked with cascade.
	var cfg api.ConfigGetOut
	lead.Call("config.get", P{"ws": PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
	on := true
	c := cfg.Config
	c.ProvisioningGrants = &on
	lead.Call("config.change", P{"ws": PA}, map[string]any{"expected_version": cfg.ConfigVersion, "config": c}).WantStatus(t, http.StatusOK)
	var grant api.GrantCreateOut
	lead.Call("grant.create", nil, map[string]any{"grantee": "coord-1", "workspaces": []string{PA}, "scopes": []string{"read", "write"},
		"roles": []string{"implementer"}, "agents": []string{"rev-1"}, "new_agents": true, "max_count": 10, "expires_in_days": 1}).
		WantStatus(t, http.StatusCreated).JSON(t, &grant)
	coord.Call("provision.member_add", nil, map[string]any{"idempotency_key": key("use"), "grant": grant.Grant.ID, "agent": "impl-g",
		"new_agent": true, "workspace": PA, "roles": []string{"implementer"}}).WantStatus(t, http.StatusCreated)
	coord.Call("provision.member_add", nil, map[string]any{"idempotency_key": key("use"), "grant": grant.Grant.ID, "agent": "rev-1",
		"new_agent": false, "workspace": PA, "roles": []string{"implementer"}}).WantStatus(t, http.StatusCreated)
	var provisioned api.ProvisionConnectionAddOut
	coord.Call("provision.connection_add", nil, map[string]any{"idempotency_key": key("use"), "grant": grant.Grant.ID, "agent": "impl-g",
		"host_label": "box-g", "workspaces": []string{PA}, "scopes": []string{"read", "write"}}).WantStatus(t, http.StatusCreated).JSON(t, &provisioned)
	ginstall := clock.Secret(16)
	var genrolled api.ConnectionEnrollOut
	w.Token(provisioned.EnrolmentCode).From("10.40.0.3").Call("connection.enroll", nil, map[string]any{"install_id": ginstall,
		"host_label": "box-g", "client_version": ClientVersion}).WantStatus(t, http.StatusCreated).JSON(t, &genrolled)
	w.Token(genrolled.ConnectionToken).From("10.40.0.3").Call("session.start", nil, map[string]any{"acting_roles": map[string]string{PA: "implementer"},
		"install_id": ginstall, "host_label": "box-g", "client_version": ClientVersion}).WantStatus(t, http.StatusCreated)
	lead.Call("grant.revoke", P{"id": grant.Grant.ID}, map[string]any{"idempotency_key": key("grant"), "reason": "The setup is done",
		"cascade": true}).WantStatus(t, http.StatusOK)

	// Enrolment requests: a new agent's for one workspace, which its account
	// is then made for, one for two, made for neither, and an existing
	// agent's, each approved with a key, and the first picked up.
	request := func(addr, host, agent string, newAgent bool, more ...string) (api.EnrolmentRequestOut, string) {
		t.Helper()
		install := clock.Secret(16)
		var out api.EnrolmentRequestOut
		ws := []map[string]string{{"workspace": PA, "role": "coordinator"}}
		for _, k := range more {
			ws = append(ws, map[string]string{"workspace": k, "role": "coordinator"})
		}
		w.Anonymous().From(addr).Call("enrolment.request", nil, map[string]any{"install_id": install, "host_label": host,
			"client_version": ClientVersion, "agent": agent, "new_agent": newAgent,
			"workspaces": ws, "scopes": []string{"read", "write"}}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		return out, install
	}
	approve := func(out api.EnrolmentRequestOut, ticks ...string) {
		t.Helper()
		var card api.EnrolmentGetOut
		lead.Call("enrolment.get", P{"id": out.Request.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &card)
		lead.Call("enrolment.approve", P{"id": out.Request.ID}, map[string]any{"idempotency_key": key("approve"), "expected_version": card.Request.Version,
			"user_code": out.UserCode, "confirm": ticks}).WantStatus(t, http.StatusOK)
	}
	asked, install := request("10.200.1.10", "box-n", "coord-2", true)
	approve(asked, "new_address", "new_agent")
	w.Token(asked.RequestCode).From("10.200.1.10").Call("connection.enroll", nil, map[string]any{"install_id": install, "host_label": "box-n",
		"client_version": ClientVersion}).WantStatus(t, http.StatusCreated)
	both, _ := request("10.200.3.10", "box-r", "coord-3", true, PB)
	approve(both, "new_address", "new_agent")
	again, _ := request("10.200.2.10", "box-o", "coord-1", false)
	approve(again, "new_address", "existing_agent")

	// A proposal of every proposable operation, each approved by lead.
	propose := func(op string, params map[string]string, b map[string]any) string {
		t.Helper()
		var out api.ProposalCreateOut
		req := map[string]any{"idempotency_key": key("propose"), "operation": op, "body": b, "reason": "Needed for the release."}
		if params != nil {
			req["params"] = params
		}
		coord.Call("proposal.create", P{"ws": PA}, req).WantStatus(t, http.StatusCreated).JSON(t, &out)
		return out.Proposal.Key
	}
	approveProposal := func(pkey string, extra map[string]any) {
		t.Helper()
		var v struct {
			Proposal struct {
				Operation string            `json:"operation"`
				Params    map[string]string `json:"params"`
				Body      map[string]any    `json:"body"`
			} `json:"proposal"`
		}
		lead.Call("proposal.get", P{"key": pkey}, nil).WantStatus(t, http.StatusOK).JSON(t, &v)
		b := v.Proposal.Body
		b["proposal"] = pkey
		for k, x := range extra {
			b[k] = x
		}
		params := P{}
		for k, x := range v.Proposal.Params {
			params[k] = x
		}
		lead.Call(v.Proposal.Operation, params, b).WantSuccess(t)
	}
	approveProposal(propose("agent.create", nil, map[string]any{"handle": "impl-p", "display_name": "Implementer P"}), nil)
	approveProposal(propose("member.add", nil, map[string]any{"handle": "impl-p", "access": "agent", "roles": []string{"implementer"}}), nil)
	approveProposal(propose("member.update", map[string]string{"handle": "impl-p"}, map[string]any{"expected_version": memberVersion(PA, "impl-p"),
		"roles": []string{"implementer", "reviewer"}}), nil)
	approveProposal(propose("member.remove", map[string]string{"handle": "impl-p"}, map[string]any{"expected_version": memberVersion(PA, "impl-p"),
		"reason": "Moved to PB"}), nil)
	lead.Call("config.get", P{"ws": PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
	cfg.Config.Labels = append(cfg.Config.Labels, "release")
	approveProposal(propose("config.change", nil, map[string]any{"expected_version": cfg.ConfigVersion, "config": cfg.Config}), nil)
	collect := propose("connection.add", map[string]string{"handle": "coord-1"}, map[string]any{"host_label": "box-k2", "workspaces": []string{PA},
		"scopes": []string{"read", "write"}, "responsible": LeadHandle})
	approveProposal(collect, nil)
	coord.Call("proposal.collect", P{"key": collect}, map[string]any{"idempotency_key": key("collect")}).WantStatus(t, http.StatusCreated)
	approveProposal(propose("connection.update", map[string]string{"handle": "impl-1", "id": impl.ConnectionID},
		map[string]any{"expected_version": connectionVersion(impl.ConnectionID), "scopes": []string{"decide", "read", "write"}}),
		map[string]any{"confirm": []string{"decide"}})
	approveProposal(propose("connection.revoke", map[string]string{"handle": "impl-1", "id": impl.ConnectionID},
		map[string]any{"reason": "Moved to another host"}), nil)

	// The system's own writes: a web session left unseen is ended by the
	// session sweep.
	w.Clock.Idle(13 * time.Hour)
	w.RunJob(t, "identity.session_sweep")
	if n := one("SELECT CAST(COUNT(*) AS TEXT) FROM event WHERE actor_kind = 'system'"); n == "0" {
		t.Fatalf("no event by the system after the sweep (%s)", n)
	}
}
