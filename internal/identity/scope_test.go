package identity_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// pbState is everything workspace PB depends on, as the A2 test compares
// it: PB's own rows and events, PB's entry in each connection's and
// credential's workspace list with its live state, each session's PB
// acting role with its live state, and the live credentials of each
// connection that lists PB.
type pbState struct {
	Workspace      string
	Members        []string
	Tickets        []string
	Events         []string
	Connections    map[string]string
	Credentials    map[string]string
	Sessions       map[string]string
	ConnectionLive map[string][]string
}

func snapshotPB(t testing.TB, w *apitest.World) pbState {
	t.Helper()
	ctx := context.Background()
	q := w.Store().R
	pb := w.WS(apitest.PB)
	s := pbState{Connections: map[string]string{}, Credentials: map[string]string{}, Sessions: map[string]string{}, ConnectionLive: map[string][]string{}}
	rows := func(query string, args ...any) []string {
		t.Helper()
		rs, err := q.QueryContext(ctx, query, args...)
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		defer rs.Close()
		cols, _ := rs.Columns()
		var out []string
		for rs.Next() {
			vals := make([]sql.NullString, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rs.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			var parts []string
			for _, v := range vals {
				parts = append(parts, v.String)
			}
			out = append(out, strings.Join(parts, "|"))
		}
		return out
	}
	s.Workspace = strings.Join(rows(`SELECT key, name, config, config_version, version, event_seq, head_hash, next_ticket_no
		FROM workspace WHERE id = ?`, pb), "")
	s.Members = rows("SELECT actor_id, access, role_labels, version FROM membership WHERE workspace_id = ? ORDER BY actor_id", pb)
	s.Tickets = rows("SELECT id, state, title, version FROM ticket WHERE workspace_id = ? ORDER BY id", pb)
	s.Events = rows("SELECT seq, type, hash FROM event WHERE workspace_id = ? ORDER BY seq", pb)
	hasPB := func(list string) bool {
		var ids []int64
		_ = json.Unmarshal([]byte(list), &ids)
		return slices.Contains(ids, pb)
	}
	for _, r := range rows("SELECT id, workspaces, revoked_at FROM connection ORDER BY id") {
		f := strings.Split(r, "|")
		s.Connections[f[0]] = fmt.Sprintf("pb=%v live=%v", hasPB(f[1]), f[2] == "")
		if hasPB(f[1]) {
			s.ConnectionLive[f[0]] = rows("SELECT id FROM credential WHERE connection_id = ? AND revoked_at IS NULL ORDER BY id", f[0])
		}
	}
	for _, r := range rows("SELECT id, workspaces, revoked_at FROM credential ORDER BY id") {
		f := strings.Split(r, "|")
		s.Credentials[f[0]] = fmt.Sprintf("pb=%v live=%v", hasPB(f[1]), f[2] == "")
	}
	for _, r := range rows("SELECT id, acting_roles, ended_at FROM session ORDER BY id") {
		f := strings.Split(r, "|")
		var roles map[string]string
		_ = json.Unmarshal([]byte(f[1]), &roles)
		s.Sessions[f[0]] = fmt.Sprintf("pb=%q live=%v", roles[strconv.FormatInt(pb, 10)], f[2] == "")
	}
	return s
}

// diffPB describes how two snapshots differ, leaving out objects the
// command created (it may add rows of its own, never change PB's).
func diffPB(before, after pbState) []string {
	var out []string
	if before.Workspace != after.Workspace {
		out = append(out, "PB's workspace row changed")
	}
	for _, f := range []struct {
		name string
		a, b []string
	}{{"memberships", before.Members, after.Members}, {"tickets", before.Tickets, after.Tickets}, {"events", before.Events, after.Events}} {
		if !reflect.DeepEqual(f.a, f.b) {
			out = append(out, fmt.Sprintf("PB's %s changed:\n  %v\n  %v", f.name, f.a, f.b))
		}
	}
	for _, m := range []struct {
		name string
		a, b map[string]string
	}{{"connection", before.Connections, after.Connections}, {"credential", before.Credentials, after.Credentials}, {"session", before.Sessions, after.Sessions}} {
		keys := make([]string, 0, len(m.b))
		for k := range m.b {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			was, ok := m.a[k]
			switch {
			case !ok && strings.HasPrefix(m.b[k], "pb=true") || !ok && strings.HasPrefix(m.b[k], `pb="`) && !strings.HasPrefix(m.b[k], `pb=""`):
				out = append(out, fmt.Sprintf("a new %s %s lists PB: %s", m.name, k, m.b[k]))
			case ok && was != m.b[k]:
				out = append(out, fmt.Sprintf("%s %s: %s became %s", m.name, k, was, m.b[k]))
			}
		}
	}
	for id, live := range before.ConnectionLive {
		if !reflect.DeepEqual(live, after.ConnectionLive[id]) {
			out = append(out, fmt.Sprintf("connection %s's live credentials %v became %v", id, live, after.ConnectionLive[id]))
		}
	}
	return out
}

// TestWorkspaceAdminTouchesNoOtherWorkspace is appendix A2's rule, driven
// by the registry: every Admin operation, and session.revoke, run by an
// admin of PA alone in a world where a connection, an agent's membership and a
// live session span PA and PB, changes nothing PB depends on, whether it
// succeeds or is refused (guard admin_scope). An Admin operation without a
// case here fails the test.
func TestWorkspaceAdminTouchesNoOtherWorkspace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "box-a", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		pending := addConnection(t, lead, "impl-1", "box-p", []string{apitest.PA, apitest.PB}, "lead", nil)
		pbTicket := createTicket(t, lead, apitest.PB, "PB:a2:1")
		dev := w.Human("dev-1", apitest.Admin, apitest.PA)
		w.Human("dev-2", apitest.Member)
		// Provisioning grants on in both, and lead's grant to impl-1 over
		// both (follow-up plan, 1c).
		setGrants(t, lead, apitest.PA, true)
		setGrants(t, lead, apitest.PB, true)
		both := newGrant(t, lead, grantBody(body{"grantee": "impl-1", "workspaces": []string{apitest.PA, apitest.PB}}))

		memberVersion := func(handle string) int64 {
			var ml api.MemberListOut
			dev.Call("member.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &ml)
			for _, m := range ml.Members {
				if m.Handle == handle {
					return m.Version
				}
			}
			t.Fatalf("%s is not a member of PA", handle)
			return 0
		}
		// Slice 4's lint rules, allow entries and redactions: a rule and an
		// entry in each workspace, made by lead, an admin of both, and a
		// ticket in PA whose title dev-1 redacts. Each case tries PB, PB's
		// object under PA's route, and PA's own, which succeeds.
		paTicket := createTicket(t, lead, apitest.PA, "PA:a4:1")
		lintRule := func(ws string) string {
			var out api.LintRuleAddOut
			lead.Call("lint_rule.add", apitest.P{"ws": ws}, body{"rule": "internal-host", "kind": "literal", "pattern": "internal.example.org",
				"reason": "Internal host names stay out of tickets."}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Rule.ID
		}
		allowEntry := func(ws string) string {
			var out api.LintAllowAddOut
			lead.Call("lint_allow.add", apitest.P{"ws": ws}, body{"rule": "home-path", "kind": "literal", "pattern": "/home/app/",
				"reason": "The container's own home, the same on every host."}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Allow.ID
		}
		paRule, pbRule := lintRule(apitest.PA), lintRule(apitest.PB)
		paAllow, pbAllow := allowEntry(apitest.PA), allowEntry(apitest.PB)
		refusedHere := func(op string, r *apitest.Response) *apitest.Response {
			t.Helper()
			if r.Status < 400 || r.Status >= 500 {
				t.Errorf("%s by an admin of PA alone: %d %s, want a refusal", op, r.Status, r.Body)
			}
			return r
		}
		done := func(op string, r *apitest.Response) *apitest.Response {
			t.Helper()
			if r.Status >= 300 {
				t.Errorf("%s in PA by its admin: %d %s", op, r.Status, r.Body)
			}
			return r
		}
		// lintEdit tries op on PB's id in PB, on PB's id under PA's route,
		// then on PA's own, which is at version v (the update before a
		// removal makes it 2).
		lintEdit := func(op, pb, pa string, v int64, b body) []*apitest.Response {
			b["expected_version"] = v
			return []*apitest.Response{
				refusedHere(op, dev.Call(op, apitest.P{"ws": apitest.PB, "id": pb}, b)),
				refusedHere(op, dev.Call(op, apitest.P{"ws": apitest.PA, "id": pb}, b)),
				done(op, dev.Call(op, apitest.P{"ws": apitest.PA, "id": pa}, b)),
			}
		}
		title := func(key string) []map[string]string {
			return []map[string]string{{"object": "ticket", "id": key, "field": "title"}}
		}
		cases := map[string]func() []*apitest.Response{
			"workspace.storage": func() []*apitest.Response {
				return []*apitest.Response{refusedHere("workspace.storage", dev.Call("workspace.storage", apitest.P{"ws": apitest.PB}, nil)),
					done("workspace.storage", dev.Call("workspace.storage", apitest.P{"ws": apitest.PA}, nil))}
			},
			"lint_rule.add": func() []*apitest.Response {
				b := body{"rule": "build-host", "kind": "literal", "pattern": "build.example.org", "reason": "Build hosts stay out of tickets."}
				return []*apitest.Response{refusedHere("lint_rule.add", dev.Call("lint_rule.add", apitest.P{"ws": apitest.PB}, b)),
					done("lint_rule.add", dev.Call("lint_rule.add", apitest.P{"ws": apitest.PA}, b))}
			},
			"lint_rule.update": func() []*apitest.Response {
				return lintEdit("lint_rule.update", pbRule, paRule, 1, body{"pattern": "internal.example.net", "reason": "The new internal domain."})
			},
			"lint_rule.remove": func() []*apitest.Response {
				return lintEdit("lint_rule.remove", pbRule, paRule, 2, body{"reason": "No longer needed."})
			},
			"lint_allow.add": func() []*apitest.Response {
				b := body{"rule": "abs-path", "kind": "literal", "pattern": "/workspace/", "reason": "The build container's own paths."}
				return []*apitest.Response{refusedHere("lint_allow.add", dev.Call("lint_allow.add", apitest.P{"ws": apitest.PB}, b)),
					done("lint_allow.add", dev.Call("lint_allow.add", apitest.P{"ws": apitest.PA}, b))}
			},
			"lint_allow.update": func() []*apitest.Response {
				return lintEdit("lint_allow.update", pbAllow, paAllow, 1, body{"pattern": "/home/runner/", "reason": "The runner's home."})
			},
			"lint_allow.remove": func() []*apitest.Response {
				return lintEdit("lint_allow.remove", pbAllow, paAllow, 2, body{"reason": "No longer needed."})
			},
			"redaction.plan": func() []*apitest.Response {
				return []*apitest.Response{
					refusedHere("redaction.plan", dev.Call("redaction.plan", apitest.P{"ws": apitest.PB}, body{"targets": title(pbTicket)})),
					refusedHere("redaction.plan", dev.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": title(pbTicket)})),
					done("redaction.plan", dev.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": title(paTicket)})),
				}
			},
			"redaction.apply": func() []*apitest.Response {
				var plan api.RedactionPlanOut
				dev.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": title(paTicket)}).WantStatus(t, http.StatusOK).JSON(t, &plan)
				apply := func(key string) body {
					return body{"targets": title(key), "reason": "token in the title", "as_of_seq": plan.AsOfSeq}
				}
				return []*apitest.Response{
					refusedHere("redaction.apply", dev.Call("redaction.apply", apitest.P{"ws": apitest.PB}, apply(pbTicket))),
					refusedHere("redaction.apply", dev.Call("redaction.apply", apitest.P{"ws": apitest.PA}, apply(pbTicket))),
					done("redaction.apply", dev.Call("redaction.apply", apitest.P{"ws": apitest.PA}, apply(paTicket))),
				}
			},
			"connection.add": func() []*apitest.Response {
				// lead is a human member of both, so only the admin's scope
				// stands in the way.
				both := body{"host_label": "box-x", "workspaces": []string{apitest.PA, apitest.PB}, "scopes": []string{"read"},
					"responsible": "lead"}
				only := body{"host_label": "box-y", "workspaces": []string{apitest.PA}, "scopes": []string{"read"},
					"responsible": "dev-1"}
				impl := apitest.P{"handle": "impl-1"}
				return []*apitest.Response{dev.Call("connection.add", impl, both), dev.Call("connection.add", impl, only)}
			},
			"connection.update": func() []*apitest.Response {
				v, _ := connectionVersion(t, lead, a.ConnectionID)
				return []*apitest.Response{dev.Call("connection.update", apitest.P{"id": a.ConnectionID}, body{"expected_version": v,
					"scopes": []string{"read", "write", "decide"}})}
			},
			"connection.update_batch": func() []*apitest.Response {
				v, _ := connectionVersion(t, lead, a.ConnectionID)
				return []*apitest.Response{dev.Call("connection.update_batch", nil, body{"idempotency_key": "dev-batch-1", "updates": []body{
					{"handle": "impl-1", "id": a.ConnectionID, "expected_version": v, "scopes": []string{"read", "write", "attach"}}}})}
			},
			"connection.reissue_code": func() []*apitest.Response {
				return []*apitest.Response{dev.Call("connection.reissue_code", apitest.P{"id": pending.Connection.ID}, nil)}
			},
			// PB on a connection: the admin of PA alone is refused.
			"connection.add_workspace": func() []*apitest.Response {
				v, _ := connectionVersion(t, lead, pending.Connection.ID)
				return []*apitest.Response{dev.Call("connection.add_workspace", apitest.P{"id": pending.Connection.ID}, body{"expected_version": v,
					"workspace": apitest.PB, "roles": []string{"implementer"}})}
			},
			"connection.revoke": func() []*apitest.Response {
				return []*apitest.Response{dev.Call("connection.revoke", apitest.P{"id": a.ConnectionID}, body{"reason": "Leaving PA"}),
					dev.Call("connection.revoke", apitest.P{"id": pending.Connection.ID}, body{"reason": "Leaving PA"})}
			},
			"person.list": func() []*apitest.Response {
				return []*apitest.Response{dev.Call("person.list", nil, nil)}
			},
			"person.get": func() []*apitest.Response {
				return []*apitest.Response{dev.Call("person.get", apitest.P{"handle": "lead"}, nil)}
			},
			"agent.list": func() []*apitest.Response {
				return []*apitest.Response{dev.Call("agent.list", nil, nil)}
			},
			"agent.get": func() []*apitest.Response {
				return []*apitest.Response{dev.Call("agent.get", apitest.P{"handle": "impl-1"}, nil)}
			},
			"config.change": func() []*apitest.Response {
				var cfg api.ConfigGetOut
				dev.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
				var c map[string]any
				raw, _ := json.Marshal(cfg.Config)
				_ = json.Unmarshal(raw, &c)
				c["labels"] = []string{"checkout", "docs", "billing"}
				return []*apitest.Response{dev.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": c})}
			},
			"member.add": func() []*apitest.Response {
				return []*apitest.Response{dev.Call("member.add", apitest.P{"ws": apitest.PA}, body{"handle": "dev-2", "access": "member"}),
					dev.Call("member.add", apitest.P{"ws": apitest.PB}, body{"handle": "dev-2", "access": "member"})}
			},
			"member.update": func() []*apitest.Response {
				v := memberVersion("impl-1")
				return []*apitest.Response{dev.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "impl-1"},
					body{"expected_version": v, "roles": []string{"implementer", "reviewer"}})}
			},
			"member.remove": func() []*apitest.Response {
				v := memberVersion("impl-1")
				return []*apitest.Response{dev.Call("member.remove", apitest.P{"ws": apitest.PA, "handle": "impl-1"}, body{"expected_version": v})}
			},
			"session.revoke": func() []*apitest.Response {
				return []*apitest.Response{dev.Call("session.revoke", apitest.P{"id": a.SessionID}, body{"reason": "Left running"})}
			},
			// A request for impl-1 in PA and PB: approved as asked it needs
			// an admin of both; narrowed to PA, dev-1 may approve it, and
			// it then adds nothing in PB.
			"agent.create": func() []*apitest.Response {
				return []*apitest.Response{makes(dev, "new-pb", apitest.PB, nil), makes(dev, "new-pa", apitest.PA, nil)}
			},
			"enrolment.approve": func() []*apitest.Response {
				d := newDevice(7, "box-q")
				ask(t, w, d, askBody(d, "impl-1", false, map[string]string{apitest.PA: "implementer", apitest.PB: "implementer"}))
				ticks := []string{"new_address", "existing_agent"}
				return []*apitest.Response{approve(t, dev, d, body{"confirm": ticks}),
					approve(t, dev, d, body{"confirm": ticks, "responsible": "dev-1",
						"workspaces": []map[string]string{{"workspace": apitest.PA, "role": "implementer"}}})}
			},
			// A grant over PA and PB needs an admin of both; one over PA
			// alone touches nothing in PB.
			"grant.create": func() []*apitest.Response {
				return []*apitest.Response{dev.Call("grant.create", nil, grantBody(body{"grantee": "impl-1", "workspaces": []string{apitest.PA, apitest.PB}})),
					dev.Call("grant.create", nil, grantBody(body{"grantee": "impl-1"}))}
			},
			"grant.revoke": func() []*apitest.Response {
				return []*apitest.Response{dev.Call("grant.revoke", apitest.P{"id": both}, body{"reason": "Leaving PA", "cascade": true})}
			},
			// Denying a request for PA and PB records only the instance's
			// enrolment.denied.
			"enrolment.deny": func() []*apitest.Response {
				d := newDevice(8, "box-r")
				ask(t, w, d, askBody(d, "impl-1", false, map[string]string{apitest.PA: "implementer", apitest.PB: "implementer"}))
				return []*apitest.Response{dev.Call("enrolment.deny", apitest.P{"id": d.out.Request.ID}, body{"reason": "Not one of ours"})}
			},
		}
		// Every Admin operation has a case. They run in an order that keeps
		// the PA and PB spans in place for as long as possible: the session
		// and the pending connection are tried before connection.revoke takes PA
		// off the agent's connection and session, and the removal is last.
		order := []string{"person.list", "person.get", "agent.list", "agent.get", "config.change", "workspace.storage", "lint_rule.add", "lint_rule.update",
			"lint_rule.remove", "lint_allow.add", "lint_allow.update", "lint_allow.remove", "redaction.plan", "redaction.apply",
			"member.add", "member.update", "connection.add", "connection.update", "connection.update_batch", "connection.reissue_code", "connection.add_workspace",
			"agent.create", "enrolment.approve", "enrolment.deny", "grant.create", "grant.revoke", "session.revoke", "connection.revoke", "member.remove"}
		for _, spec := range w.Registry().Specs() {
			if spec.Access == registry.Admin && !slices.Contains(order, spec.Name) && !slices.Contains(adminNotBuilt, spec.Name) {
				t.Errorf("the Admin operation %s has no case in this test", spec.Name)
			}
		}
		for _, op := range order {
			if _, ok := cases[op]; !ok {
				t.Fatalf("no case for %s", op)
			}
		}
		refused := 0
		for _, op := range order {
			before := snapshotPB(t, w)
			for _, r := range cases[op]() {
				if r.Status >= 500 {
					t.Fatalf("%s: %d %s", op, r.Status, r.Body)
				}
				if r.Status >= 400 {
					refused++
				}
			}
			for _, d := range diffPB(before, snapshotPB(t, w)) {
				t.Errorf("%s by an admin of PA alone: %s", op, d)
			}
		}
		if refused < 4 {
			t.Errorf("only %d of the admin's calls were refused; the cases reach PB too rarely", refused)
		}
		// The agent's session still acts in PB.
		createTicket(t, a, apitest.PB, "PB:a2:2")
		w.Check(t)
	})
}

// adminNotBuilt are the Admin operations the slice 2b follow-up's contract
// declares whose handlers come in B1's later steps (follow-up plan,
// section 10): until then each answers its stub's 500, which
// TestAdminNotBuiltYet checks, so that one built without its case in
// TestWorkspaceAdminTouchesNoOtherWorkspace fails there. Each leaves this
// list in the commit that builds it, with its case.
var adminNotBuilt = []string{}

// TestAdminNotBuiltYet: every Admin operation adminNotBuilt names still
// answers its stub's 500, as an admin of every workspace, so none is built
// without its case in TestWorkspaceAdminTouchesNoOtherWorkspace.
func TestAdminNotBuiltYet(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		w.AllowInternal()
		lead := w.Lead()
		for _, op := range adminNotBuilt {
			spec, ok := w.Registry().Spec(op)
			if !ok || spec.Access != registry.Admin {
				t.Errorf("%s is not a declared Admin operation; take it out of adminNotBuilt", op)
				continue
			}
			params, b := apitest.Example(spec)
			r := lead.Call(op, params, b)
			if r.Status != http.StatusInternalServerError || !strings.Contains(string(r.Body), "its handler is not built yet") {
				t.Errorf("%s answers %d %s: it is built, so give it a case in TestWorkspaceAdminTouchesNoOtherWorkspace and "+
					"take it out of adminNotBuilt", op, r.Status, r.Body)
			}
		}
	})
}
