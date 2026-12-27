package workspace_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
	"baton/internal/workspace"
)

// The API tests run through the real HTTP handler on both engines, in a
// world from apitest.New: PA and PB with the Basic workflow, lead an
// operator and admin of both. PA's and PB's rows were inserted without
// events, so the rows-against-events checks run on the workspaces a test
// makes through workspace.create.

// event is one event row, as the tests read it.
type event struct {
	Seq          int64
	Type         string
	ObjectType   string
	ObjectID     string
	VersionAfter int64
	Payload      map[string]any
	Actor        map[string]any
}

// events returns a stream's events after seq.
func events(t *testing.T, w *apitest.World, stream, after int64) []event {
	t.Helper()
	rows, err := w.Store().R.QueryContext(context.Background(), `SELECT seq, type, object_type, object_id, version_after, payload, actor
		FROM event WHERE workspace_id = ? AND seq > ? ORDER BY seq`, stream, after)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []event
	for rows.Next() {
		var e event
		var payload, actor string
		if err := rows.Scan(&e.Seq, &e.Type, &e.ObjectType, &e.ObjectID, &e.VersionAfter, &payload, &actor); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(payload), &e.Payload); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(actor), &e.Actor); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func head(t *testing.T, w *apitest.World, stream int64) int64 {
	t.Helper()
	table, id := "workspace", stream
	if stream == 0 {
		table, id = "instance", 1
	}
	var seq int64
	if err := w.Store().R.QueryRowContext(context.Background(), "SELECT event_seq FROM "+table+" WHERE id = ?", id).Scan(&seq); err != nil {
		t.Fatal(err)
	}
	return seq
}

func wsID(t *testing.T, w *apitest.World, key string) int64 {
	t.Helper()
	var id int64
	if err := w.Store().R.QueryRowContext(context.Background(), "SELECT id FROM workspace WHERE key = ?", key).Scan(&id); err != nil {
		t.Fatalf("workspace %s: %v", key, err)
	}
	return id
}

// checkMade runs the package's rows-against-events checks on the named
// workspaces, which the test made through the operations.
func checkMade(t *testing.T, w *apitest.World, keys ...string) {
	t.Helper()
	ids := map[int64]bool{}
	for _, k := range keys {
		ids[wsID(t, w, k)] = true
	}
	if err := workspace.CheckOnly(context.Background(), w.Store().R, func(ws int64) bool { return ids[ws] }); err != nil {
		t.Errorf("checks: %v", err)
	}
}

// create makes a workspace through workspace.create as lead.
func create(t *testing.T, w *apitest.World, key, name, admin string) api.WorkspaceCreateOut {
	t.Helper()
	var out api.WorkspaceCreateOut
	w.Lead().Call("workspace.create", nil, map[string]any{"key": key, "name": name, "admin": admin}).WantStatus(t, http.StatusCreated).JSON(t, &out)
	return out
}

func memberVersion(t *testing.T, w *apitest.World, c *apitest.Client, ws, handle string) int64 {
	t.Helper()
	var out api.MemberListOut
	c.Call("member.list", apitest.P{"ws": ws}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	for _, m := range out.Members {
		if m.Handle == handle {
			return m.Version
		}
	}
	t.Fatalf("%s is not a member of %s", handle, ws)
	return 0
}

// configVersion is a workspace's config_version as config.get reports it:
// 1 in a world whose rows were inserted, more where the world declared
// labels through config.change.
func configVersion(t *testing.T, c *apitest.Client, ws string) int64 {
	t.Helper()
	var out api.ConfigGetOut
	c.Call("config.get", apitest.P{"ws": ws}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	return out.ConfigVersion
}

func exec(t *testing.T, w *apitest.World, q string, args ...any) {
	t.Helper()
	if _, err := w.Store().W.ExecContext(context.Background(), q, args...); err != nil {
		t.Fatalf("%v\n%s", err, q)
	}
}

// insertTicket adds a ticket row directly, for the reads and rules that
// count tickets by state; the ticket operations are another package's. Its
// title has no folded copy, so it is named as still to be filled.
func insertTicket(t *testing.T, w *apitest.World, ws, state string, number int64) {
	t.Helper()
	id, now := clock.NewID(clock.TicketPrefix), w.Clock.NowMs()
	exec(t, w, "INSERT INTO search_fill (workspace_id, ticket_id) VALUES (?, ?)", wsID(t, w, ws), id)
	exec(t, w, `INSERT INTO ticket (id, workspace_id, number, type, title, state, priority, fields, state_entered_at, updated_seq,
		version, created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, 'task', 'Checkout flow: one ticket', ?, 'normal', '{}',
		?, 0, 1, ?, 'system', ?, 'system')`, id, wsID(t, w, ws), number, state, now, now, now)
}

// TestWorkspaceCreate: an operator creates a workspace with the Basic
// config, naming a human as its first admin with role owner; the instance
// stream records workspace.created, and the new workspace's stream
// config.changed and member.added. A keyed retry replays; a taken key, an
// unknown or unsuitable admin, a non-operator and a token are refused.
func TestWorkspaceCreate(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		before := head(t, w, 0)
		body := map[string]any{"idempotency_key": "create-PC", "key": "PC", "name": "Project C", "admin": "lead"}
		var out api.WorkspaceCreateOut
		lead.Call("workspace.create", nil, body).WantStatus(t, http.StatusCreated).JSON(t, &out)
		if out.Workspace.Key != "PC" || out.Workspace.Version != 1 || out.EventSeq != before+1 {
			t.Errorf("reply %+v (instance head was %d)", out, before)
		}
		pc := wsID(t, w, "PC")
		if pc <= w.WS(apitest.PB) {
			t.Errorf("PC has id %d, not after PB's %d", pc, w.WS(apitest.PB))
		}

		inst := events(t, w, 0, before)
		if len(inst) != 1 || inst[0].Type != "workspace.created" || inst[0].ObjectType != "workspace" || inst[0].ObjectID != "PC" ||
			inst[0].VersionAfter != 1 || !reflect.DeepEqual(inst[0].Payload, map[string]any{"key": "PC", "name": "Project C", "admin": "lead"}) {
			t.Errorf("instance stream: %+v", inst)
		}
		if inst[0].Actor["handle"] != "lead" || inst[0].Actor["credential"] != "web_session" {
			t.Errorf("actor %v", inst[0].Actor)
		}
		evs := events(t, w, pc, 0)
		if len(evs) != 2 || evs[0].Type != "config.changed" || evs[1].Type != "member.added" {
			t.Fatalf("PC's stream: %+v", evs)
		}
		if evs[0].ObjectType != "config" || evs[0].ObjectID != "PC" || evs[0].VersionAfter != 1 || evs[0].Payload["config_version"] != float64(1) {
			t.Errorf("config.changed %+v", evs[0])
		}
		if p := evs[1].Payload; evs[1].ObjectID != w.ActorID("lead") || p["access"] != "admin" || p["handle"] != "lead" ||
			!reflect.DeepEqual(p["roles"], []any{"owner"}) || p["kind"] != "human" {
			t.Errorf("member.added %+v", evs[1])
		}

		// The Basic config, at version 1.
		var cfg api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": "PC"}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		if cfg.ConfigVersion != 1 || !reflect.DeepEqual(cfg.Config, workflow.Normalise(workflow.Basic())) {
			t.Errorf("config v%d: %+v", cfg.ConfigVersion, cfg.Config)
		}
		// lead is admin with role owner.
		var ml api.MemberListOut
		lead.Call("member.list", apitest.P{"ws": "PC"}, nil).WantStatus(t, http.StatusOK).JSON(t, &ml)
		if len(ml.Members) != 1 || ml.Members[0].Handle != "lead" || ml.Members[0].Access != "admin" ||
			!reflect.DeepEqual(ml.Members[0].Roles, []string{"owner"}) || ml.Members[0].Version != 1 {
			t.Errorf("members %+v", ml.Members)
		}

		// A keyed retry replays: no second workspace, no new event.
		r := lead.Call("workspace.create", nil, body).WantStatus(t, http.StatusOK)
		if !strings.Contains(string(r.Body), `"replayed":true`) || head(t, w, 0) != before+1 {
			t.Errorf("replay: %s; instance head %d", r.Body, head(t, w, 0))
		}

		// Refusals. The cast is made first: in a world built through the
		// real operations, making it records events of its own.
		a := w.Agent("impl-1", "box-a", "implementer")
		dev := w.Human("dev-1", apitest.Admin, apitest.PA)
		before = head(t, w, 0)
		p := lead.Call("workspace.create", nil, map[string]any{"key": "PC", "name": "Another", "admin": "lead"}).WantProblem(t, 400, "validation_failed")
		if p.Field != "key" || !strings.Contains(p.Detail, "PC is already used") {
			t.Errorf("taken key: %+v", p)
		}
		p = lead.Call("workspace.create", nil, map[string]any{"key": "PD", "name": "Project D", "admin": "nobody"}).WantProblem(t, 422, "invalid_reference")
		if p.Field != "admin" {
			t.Errorf("unknown admin: %+v", p)
		}
		p = lead.Call("workspace.create", nil, map[string]any{"key": "PD", "name": "Project D", "admin": "impl-1"}).WantProblem(t, 422, "invalid_reference")
		if !strings.Contains(p.Detail, "impl-1 is an agent") {
			t.Errorf("agent admin: %+v", p)
		}
		dev.Call("workspace.create", nil, map[string]any{"key": "PD", "name": "Project D", "admin": "dev-1"}).WantProblem(t, 403, "access_required")
		a.Call("workspace.create", nil, map[string]any{"key": "PD", "name": "Project D", "admin": "lead"}).WantProblem(t, 403, "human_only")
		if n := head(t, w, 0); n != before {
			t.Errorf("refusals recorded events: instance head %d, want %d", n, before)
		}
		// A workspace's admin need not be the operator who creates it.
		create(t, w, "PD", "Project D", "dev-1")
		var ws api.WorkspaceGetOut
		dev.Call("workspace.get", apitest.P{"ws": "PD"}, nil).WantStatus(t, http.StatusOK).JSON(t, &ws)
		if ws.Workspace.Membership == nil || ws.Workspace.Membership.Access != "admin" {
			t.Errorf("dev-1 in PD: %+v", ws.Workspace)
		}
		checkMade(t, w, "PC", "PD")
		w.Check(t)
	})
}

// TestConfigChange: an admin replaces the config whole against its
// config_version; config.get shows it; a stale or missing version, a
// token, and a member who is not an admin are refused; an identical config
// changes nothing.
func TestConfigChange(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		create(t, w, "PC", "Project C", "lead")
		pc := wsID(t, w, "PC")

		cfg := workflow.Basic()
		cfg.Labels = []string{"checkout", "docs"}
		cfg.Columns = map[string]workflow.Column{"in-review": {WIP: 3}}
		var out api.ConfigChangeOut
		lead.Call("config.change", apitest.P{"ws": "PC"}, map[string]any{"expected_version": 1, "config": cfg}).
			WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.ConfigVersion != 2 || out.Workspace != "PC" || out.EventSeq != head(t, w, pc) {
			t.Errorf("reply %+v", out)
		}
		var got api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": "PC"}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		// config.get reads the config with its defaults filled, slice 2b's
		// seed authority among them (ruling R36).
		if got.ConfigVersion != 2 || !reflect.DeepEqual(got.Config, workflow.Normalise(cfg)) {
			t.Errorf("config.get v%d %+v", got.ConfigVersion, got.Config)
		}
		evs := events(t, w, pc, out.EventSeq-1)
		if len(evs) != 1 || evs[0].Type != "config.changed" || evs[0].VersionAfter != 2 || evs[0].ObjectID != "PC" {
			t.Errorf("events %+v", evs)
		}
		var ws api.WorkspaceGetOut
		lead.Call("workspace.get", apitest.P{"ws": "PC"}, nil).WantStatus(t, http.StatusOK).JSON(t, &ws)
		if ws.Workspace.ConfigVersion != 2 || ws.Workspace.Version != 2 || ws.Workspace.HeadSeq != out.EventSeq {
			t.Errorf("workspace %+v", ws.Workspace)
		}

		// A stale version: 409 with the current version and the change
		// since, marked as the caller's.
		cfg.Labels = []string{"checkout"}
		p := lead.Call("config.change", apitest.P{"ws": "PC"}, map[string]any{"expected_version": 1, "config": cfg}).WantProblem(t, 409, "version_conflict")
		cur, _ := json.Marshal(p.Current)
		if string(cur) != `{"config_version":2,"workspace":"PC"}` || len(p.EventsSince) != 1 || p.EventsSince[0].Type != "config.changed" ||
			!p.EventsSince[0].Yours || p.EventsSince[0].Actor["handle"] != "lead" {
			t.Errorf("conflict: current %s, since %+v", cur, p.EventsSince)
		}
		lead.Call("config.change", apitest.P{"ws": "PC"}, map[string]any{"config": cfg}).WantProblem(t, 428, "version_required")
		// Only an admin, in a web session.
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		lead.Call("member.add", apitest.P{"ws": "PC"}, map[string]any{"handle": "dev-1", "access": "member"}).WantStatus(t, http.StatusCreated)
		p = dev.Call("config.change", apitest.P{"ws": "PC"}, map[string]any{"expected_version": 2, "config": cfg}).WantProblem(t, 403, "access_required")
		if !reflect.DeepEqual(p.WhoCan.Actors, []string{"lead"}) {
			t.Errorf("who_can %+v", p.WhoCan)
		}
		a := w.Agent("impl-1", "box-a", "implementer")
		a.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": 1, "config": cfg}).WantProblem(t, 403, "human_only")
		// Any member reads it.
		dev.Call("config.get", apitest.P{"ws": "PC"}, nil).WantStatus(t, http.StatusOK)
		a.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)

		// The same config again: no event, the version stays.
		before := head(t, w, pc)
		cfg.Labels = []string{"checkout", "docs"}
		lead.Call("config.change", apitest.P{"ws": "PC"}, map[string]any{"expected_version": 2, "config": cfg}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.ConfigVersion != 2 || head(t, w, pc) != before || out.EventSeq != evs[0].Seq {
			t.Errorf("an identical config: %+v, head %d → %d", out, before, head(t, w, pc))
		}
		checkMade(t, w, "PC")
	})
}

// TestMapKeysLinted: the lint covers map keys as well as values. A config
// whose field names hold an email address or a home path is refused with
// 422 redaction_lint at those keys, and nothing is stored; an agent's ticket
// whose fields use such a key is refused the same way (core's guard
// lint_map_keys; security review finding security-lint-skips-map-keys).
func TestMapKeysLinted(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		pa := w.WS(apitest.PA)
		version := configVersion(t, lead, apitest.PA)
		before := head(t, w, pa)

		cfg := workflow.Basic()
		cfg.Fields["alice@team-a.net"] = workflow.Field{Type: "text"}
		cfg.Fields["/home/alice/notes"] = workflow.Field{Type: "text"}
		matches := func(r *apitest.Response) []string {
			t.Helper()
			r.WantProblem(t, 422, "redaction_lint")
			var got struct {
				Matches []struct{ Field, Rule string } `json:"matches"`
			}
			r.JSON(t, &got)
			var out []string
			for _, m := range got.Matches {
				out = append(out, m.Field+" "+m.Rule)
			}
			sort.Strings(out)
			return out
		}
		fields := matches(lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": version, "config": cfg}))
		want := []string{"config.fields./home/alice/notes#key home-path", "config.fields./home/alice/notes#key user-name",
			"config.fields.alice@team-a.net#key email"}
		if !reflect.DeepEqual(fields, want) {
			t.Errorf("matches %v; want %v", fields, want)
		}
		if configVersion(t, lead, apitest.PA) != version || head(t, w, pa) != before {
			t.Error("a refused config was stored")
		}

		a := w.Agent("impl-1", "box-a", "implementer")
		// Built through the operations (BATON_APITEST_REAL=1), adding the
		// agent records member.added on PA.
		before = head(t, w, pa)
		got := matches(a.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"title": "Checkout flow: wrong total",
			"idempotency_key": "PA:map-key:1", "fields": map[string]any{"alice@team-a.net": "hello"}}))
		if !reflect.DeepEqual(got, []string{"fields.alice@team-a.net#key email"}) {
			t.Errorf("ticket.create matches %v", got)
		}
		if head(t, w, pa) != before {
			t.Error("a refused ticket was stored")
		}
	})
}

// TestConfigAgentRulesRoundTrip (R297): a workspace starts with the seeded
// agent rules; config.change stores agent_rules of 2,000 characters and
// agent_checks refuse, and config.get gives them back whole; 2,001
// characters is 422 config_invalid, agent_checks never is 400
// validation_failed (the schema's enum), each on its field, and rules
// holding an email address, a local path or a token are 422
// redaction_lint, as the config's other text; nothing refused is stored.
func TestConfigAgentRulesRoundTrip(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		var got api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Config.AgentRules != workflow.SeedAgentRules || got.Config.AgentChecks != "" {
			t.Errorf("a new workspace's agent rules %q and checks %q; want the seeded rules, checks unset", got.Config.AgentRules, got.Config.AgentChecks)
		}
		cfg := got.Config
		cfg.AgentRules = "- Ask a person in a question entry.\n" + strings.Repeat("r", 2000-36)
		cfg.AgentChecks = "refuse"
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": got.ConfigVersion, "config": cfg}).WantStatus(t, http.StatusOK)
		var back api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &back)
		if back.Config.AgentRules != cfg.AgentRules || back.Config.AgentChecks != "refuse" {
			t.Errorf("config.get gave back rules of %d characters and checks %q; want %d and refuse",
				len([]rune(back.Config.AgentRules)), back.Config.AgentChecks, len([]rune(cfg.AgentRules)))
		}
		for _, x := range []struct {
			what, rules, checks string
			status              int
			code, field         string
		}{
			{"2,001 characters", cfg.AgentRules + "r", "refuse", 422, "config_invalid", "agent_rules"},
			{"agent_checks never", "- Ask a person.", "never", 400, "validation_failed", "agent_checks"},
			{"an email address", "- Ask alice@team-a.net in a question entry.", "warn", 422, "redaction_lint", "agent_rules"},
			{"a local path", "- Read /Users/alice/checkout/RULES.md first.", "warn", 422, "redaction_lint", "agent_rules"},
			{"a token", "- Start with BATON_TOKEN=bt_p_7k2f9q4m8n1p3r5t6v0w2x4y set.", "warn", 422, "redaction_lint", "agent_rules"},
		} {
			bad := back.Config
			bad.AgentRules, bad.AgentChecks = x.rules, x.checks
			r := lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": back.ConfigVersion, "config": bad})
			r.WantProblem(t, x.status, x.code)
			if !strings.Contains(string(r.Body), x.field) {
				t.Errorf("%s: %s; want %s on %s", x.what, r.Body, x.code, x.field)
			}
			if configVersion(t, lead, apitest.PA) != back.ConfigVersion {
				t.Errorf("%s: a refused config was stored", x.what)
			}
		}
	})
}

// TestConfigInvalidReportsEveryProblem: config.change validates the whole
// config and reports every problem at once (422 config_invalid), each
// naming its place; nothing is stored. Guard: config_validate.
func TestConfigInvalidReportsEveryProblem(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		pa := w.WS(apitest.PA)
		version := configVersion(t, lead, apitest.PA)
		before := head(t, w, pa)

		cfg := workflow.Basic()
		cfg.Workflow.Initial = "triage"
		cfg.Workflow.States[1].Category = "someday"
		cfg.Workflow.Transitions[0].To = "redy"
		cfg.Workflow.Transitions[1].Guards.NoOpenWaits = []string{"approvals"}
		cfg.Workflow.States[3].RequiredFields = []string{"head_revison", "verification"}
		cfg.Labels = []string{"checkout", "checkout"}
		cfg.HumanOnlyFields = []string{"priority", "approver_sig"}
		cfg.Types = []string{strings.Repeat("t", 41)}
		r := lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": version, "config": cfg})
		p := r.WantProblem(t, 422, "config_invalid")
		var fields []string
		for _, v := range p.Violations {
			if v.Code != "config_invalid" || v.Detail == "" {
				t.Errorf("violation %+v", v)
			}
			fields = append(fields, v.Field)
		}
		want := []string{"workflow.states[1].category", "workflow.states[3].required_fields[0]", "workflow.initial",
			"workflow.transitions[0].to", "workflow.transitions[1].guards.no_open_waits[0]", "types[0]", "labels[1]", "human_only_fields[1]"}
		if !reflect.DeepEqual(fields, want) {
			t.Errorf("violations at\n %v\nwant\n %v", fields, want)
		}
		if p.Detail != "The config has 8 problems." {
			t.Errorf("detail %q", p.Detail)
		}
		// Nothing was stored.
		var got api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.ConfigVersion != version || head(t, w, pa) != before {
			t.Errorf("after the refusal: config_version %d, want %d; head %d → %d", got.ConfigVersion, version, before, head(t, w, pa))
		}
	})
}

// TestConfigUnknownKeysRefused: a guard kind, or any other key, that the
// config does not define is refused with 400 validation_failed naming its
// place, never dropped: a config that names a guard Baton does not know
// would otherwise be stored without it. Nothing is stored.
func TestConfigUnknownKeysRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		version := configVersion(t, lead, apitest.PA)
		before := head(t, w, w.WS(apitest.PA))
		for _, field := range []string{
			"config.workflow.transitions[1].guards.requires_sign_off",
			"config.workflow.transitions[4].guards.no_open.decisions",
			"config.workflow.states[0].colour",
			"config.fields.head_revision.required",
			"config.limits.wip",
		} {
			var cfg map[string]any
			b, _ := json.Marshal(workflow.Basic())
			if err := json.Unmarshal(b, &cfg); err != nil {
				t.Fatal(err)
			}
			// Walk to the object that gets the unknown key: each part is
			// a key, or a key and a list index ("states[0]").
			parts := strings.Split(strings.TrimPrefix(field, "config."), ".")
			obj := cfg
			for _, part := range parts[:len(parts)-1] {
				name, index, isList := strings.Cut(part, "[")
				next := obj[name]
				if isList {
					var n int
					fmt.Sscanf(index, "%d]", &n)
					next = next.([]any)[n]
				}
				obj = next.(map[string]any)
			}
			obj[parts[len(parts)-1]] = true
			p := lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": version, "config": cfg}).
				WantProblem(t, 400, "validation_failed")
			if p.Field != field || !strings.Contains(p.Detail, "unexpected property") {
				t.Errorf("%s: field %q, detail %q", field, p.Field, p.Detail)
			}
		}
		if got := configVersion(t, lead, apitest.PA); got != version || head(t, w, w.WS(apitest.PA)) != before {
			t.Errorf("after the refusals: config_version %d, want %d", got, version)
		}
	})
}

// TestConfigKeepsStatesInUse: a config that drops a state while tickets
// are in it is refused with the other problems, naming the state and its
// tickets.
func TestConfigKeepsStatesInUse(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		insertTicket(t, w, apitest.PA, "approved", 1)
		insertTicket(t, w, apitest.PA, "approved", 2)
		cfg := workflow.Basic()
		// Drop "approved", and the edges through it: awaiting-approval
		// goes straight to done.
		var states []workflow.State
		for _, s := range cfg.Workflow.States {
			if s.Name != "approved" {
				states = append(states, s)
			}
		}
		cfg.Workflow.States = states
		var edges []workflow.Transition
		for _, e := range cfg.Workflow.Transitions {
			switch {
			case e.To == "approved":
				e.To = "done"
			case len(e.From) == 1 && e.From[0] == "approved":
				continue
			}
			var from []string
			for _, f := range e.From {
				if f != "approved" {
					from = append(from, f)
				}
			}
			e.From = from
			edges = append(edges, e)
		}
		cfg.Workflow.Transitions = edges
		if vs := workflow.Validate(cfg); len(vs) > 0 {
			t.Fatalf("the test's config does not validate: %+v", vs)
		}
		p := w.Lead().Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": configVersion(t, w.Lead(), apitest.PA),
			"config": cfg}).WantProblem(t, 422, "config_invalid")
		if len(p.Violations) != 1 || p.Violations[0].Code != workflow.ProblemStateInUse || p.Violations[0].Field != "workflow.states.approved" ||
			!strings.Contains(p.Violations[0].Detail, `"approved" is removed while 2 tickets are in it`) {
			t.Errorf("violations %+v", p.Violations)
		}
	})
}

// TestMembers: an admin adds actors with an access level and free role
// labels, changes them against the membership's version, and removes them;
// an actor added again continues its membership's version. Unknown
// actors, existing members and access that does not suit the
// actor's kind are refused, as are non-admins and tokens.
func TestMembers(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		create(t, w, "PC", "Project C", "lead")
		pc := wsID(t, w, "PC")
		w.Agent("impl-1", "box-a", "implementer") // a member of PA, not yet of PC
		w.Human("dev-1", apitest.Member)          // no workspace yet

		var add api.MemberAddOut
		lead.Call("member.add", apitest.P{"ws": "PC"}, map[string]any{"handle": "impl-1", "access": "agent", "roles": []string{"implementer", "reviewer"}}).
			WantStatus(t, http.StatusCreated).JSON(t, &add)
		if add.Member != (api.MemberRef{Workspace: "PC", Handle: "impl-1", Version: 1}) || add.EventSeq != head(t, w, pc) {
			t.Errorf("add %+v", add)
		}
		lead.Call("member.add", apitest.P{"ws": "PC"}, map[string]any{"handle": "dev-1", "access": "viewer"}).WantStatus(t, http.StatusCreated)
		var ml api.MemberListOut
		lead.Call("member.list", apitest.P{"ws": "PC"}, nil).WantStatus(t, http.StatusOK).JSON(t, &ml)
		want := []api.MemberView{
			{Handle: "dev-1", Kind: "human", Access: "viewer", Roles: []string{}, Version: 1},
			{Handle: "impl-1", Kind: "agent", Access: "agent", Roles: []string{"implementer", "reviewer"}, Version: 1},
			{Handle: "lead", Kind: "human", Access: "admin", Arcs: "edit", Roles: []string{"owner"}, Version: 1},
		}
		// Display names are the cast's own; each is listed.
		for i := range ml.Members {
			if ml.Members[i].DisplayName == "" {
				t.Errorf("%s has no display name", ml.Members[i].Handle)
			}
			ml.Members[i].DisplayName = ""
		}
		if !reflect.DeepEqual(ml.Members, want) {
			t.Errorf("members\n got %+v\nwant %+v", ml.Members, want)
		}

		// Update: roles replaced, access changed; values unchanged record
		// nothing.
		var up api.MemberUpdateOut
		lead.Call("member.update", apitest.P{"ws": "PC", "handle": "impl-1"}, map[string]any{"expected_version": 1, "roles": []string{"reviewer"}}).
			WantStatus(t, http.StatusOK).JSON(t, &up)
		if up.Member.Version != 2 {
			t.Errorf("update %+v", up)
		}
		lead.Call("member.update", apitest.P{"ws": "PC", "handle": "dev-1"}, map[string]any{"expected_version": 1, "access": "member", "roles": []string{"owner"}}).
			WantStatus(t, http.StatusOK)
		h := head(t, w, pc)
		lead.Call("member.update", apitest.P{"ws": "PC", "handle": "dev-1"}, map[string]any{"expected_version": 2, "access": "member"}).
			WantStatus(t, http.StatusOK).JSON(t, &up)
		if up.Member.Version != 2 || head(t, w, pc) != h || up.EventSeq != h {
			t.Errorf("an unchanged update: %+v, head %d → %d", up, h, head(t, w, pc))
		}
		evs := events(t, w, pc, add.EventSeq)
		if len(evs) != 3 || evs[1].Type != "member.updated" || evs[1].VersionAfter != 2 ||
			!reflect.DeepEqual(evs[1].Payload["was"], map[string]any{"access": "agent", "roles": []any{"implementer", "reviewer"}}) {
			t.Errorf("events %+v", evs)
		}
		// A stale version names the change since.
		p := lead.Call("member.update", apitest.P{"ws": "PC", "handle": "impl-1"}, map[string]any{"expected_version": 1, "roles": []string{}}).
			WantProblem(t, 409, "version_conflict")
		if len(p.EventsSince) != 1 || p.EventsSince[0].Type != "member.updated" {
			t.Errorf("since %+v", p.EventsSince)
		}
		lead.Call("member.update", apitest.P{"ws": "PC", "handle": "impl-1"}, map[string]any{"roles": []string{}}).WantProblem(t, 428, "version_required")
		lead.Call("member.update", apitest.P{"ws": "PC", "handle": "impl-1"}, map[string]any{"expected_version": 2}).WantProblem(t, 400, "validation_failed")

		// Refusals.
		p = lead.Call("member.add", apitest.P{"ws": "PC"}, map[string]any{"handle": "nobody", "access": "member"}).WantProblem(t, 422, "invalid_reference")
		if p.Field != "handle" {
			t.Errorf("unknown actor: %+v", p)
		}
		lead.Call("member.add", apitest.P{"ws": "PC"}, map[string]any{"handle": "dev-1", "access": "member"}).WantProblem(t, 400, "validation_failed")
		w.Human("dev-2", apitest.Member)
		p = lead.Call("member.add", apitest.P{"ws": "PC"}, map[string]any{"handle": "dev-2", "access": "agent"}).WantProblem(t, 400, "validation_failed")
		if p.Field != "access" {
			t.Errorf("a human as agent: %+v", p)
		}
		// An agent's access is agent or admin (BAT-D48 B), never member.
		lead.Call("member.update", apitest.P{"ws": "PC", "handle": "impl-1"}, map[string]any{"expected_version": 2, "access": "member"}).
			WantProblem(t, 400, "validation_failed")
		lead.Call("member.update", apitest.P{"ws": "PC", "handle": "dev-2"}, map[string]any{"expected_version": 1, "access": "admin"}).
			WantProblem(t, 404, "not_found")
		dev := w.Human("dev-1", apitest.Member)
		dev.Call("member.add", apitest.P{"ws": "PC"}, map[string]any{"handle": "dev-2", "access": "member"}).WantProblem(t, 403, "access_required")
		w.Agent("impl-1", "box-b", "implementer").Call("member.add", apitest.P{"ws": apitest.PA}, map[string]any{"handle": "dev-2", "access": "member"}).
			WantProblem(t, 403, "human_only")
		// A member reads the list; an outsider gets the 404 of an unknown
		// workspace.
		dev.Call("member.list", apitest.P{"ws": "PC"}, nil).WantStatus(t, http.StatusOK)
		w.Human("dev-3", apitest.Member, apitest.PB).Call("member.list", apitest.P{"ws": "PC"}, nil).WantProblem(t, 404, "not_found")

		// Remove, then add again: the version continues.
		var rm api.MemberRemoveOut
		lead.Call("member.remove", apitest.P{"ws": "PC", "handle": "impl-1"}, map[string]any{"expected_version": 2, "reason": "Moved to Project B"}).
			WantStatus(t, http.StatusOK).JSON(t, &rm)
		if rm.Member != (api.MemberRemoved{Workspace: "PC", Handle: "impl-1", Removed: true}) {
			t.Errorf("remove %+v", rm)
		}
		rmEv := events(t, w, pc, rm.EventSeq-1)
		if len(rmEv) != 1 || rmEv[0].Type != "member.removed" || rmEv[0].VersionAfter != 3 || rmEv[0].Payload["reason"] != "Moved to Project B" {
			t.Errorf("member.removed %+v", rmEv)
		}
		lead.Call("member.remove", apitest.P{"ws": "PC", "handle": "impl-1"}, map[string]any{"expected_version": 3}).WantProblem(t, 404, "not_found")
		lead.Call("member.add", apitest.P{"ws": "PC"}, map[string]any{"handle": "impl-1", "access": "agent", "roles": []string{"implementer"}}).
			WantStatus(t, http.StatusCreated).JSON(t, &add)
		if add.Member.Version != 4 {
			t.Errorf("re-added at version %d, want 4", add.Member.Version)
		}
		if v := memberVersion(t, w, lead, "PC", "impl-1"); v != 4 {
			t.Errorf("listed at version %d", v)
		}
		checkMade(t, w, "PC")
	})
}

// TestLastAdminCannotLeave: neither member.update nor member.remove may
// leave a workspace with no active human admin (422 last_admin); a
// disabled admin does not count. Guard: last_admin.
func TestLastAdminCannotLeave(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		create(t, w, "PC", "Project C", "lead")
		pc := wsID(t, w, "PC")

		p := lead.Call("member.remove", apitest.P{"ws": "PC", "handle": "lead"}, map[string]any{"expected_version": 1}).WantProblem(t, 422, "last_admin")
		if !strings.Contains(p.Detail, "no human admin") {
			t.Errorf("detail %q", p.Detail)
		}
		lead.Call("member.update", apitest.P{"ws": "PC", "handle": "lead"}, map[string]any{"expected_version": 1, "access": "member"}).
			WantProblem(t, 422, "last_admin")
		// Roles may change; access stays admin.
		lead.Call("member.update", apitest.P{"ws": "PC", "handle": "lead"}, map[string]any{"expected_version": 1, "roles": []string{"owner", "reviewer"}}).
			WantStatus(t, http.StatusOK)

		// A disabled admin does not count.
		w.Human("dev-2", apitest.Member)
		lead.Call("member.add", apitest.P{"ws": "PC"}, map[string]any{"handle": "dev-2", "access": "admin"}).WantStatus(t, http.StatusCreated)
		exec(t, w, "UPDATE actor SET disabled_at = ? WHERE handle = 'dev-2'", w.Clock.NowMs())
		lead.Call("member.remove", apitest.P{"ws": "PC", "handle": "lead"}, map[string]any{"expected_version": 2}).WantProblem(t, 422, "last_admin")

		// With another active human admin, lead may step down.
		dev := w.Human("dev-1", apitest.Member)
		lead.Call("member.add", apitest.P{"ws": "PC"}, map[string]any{"handle": "dev-1", "access": "admin"}).WantStatus(t, http.StatusCreated)
		lead.Call("member.update", apitest.P{"ws": "PC", "handle": "lead"}, map[string]any{"expected_version": 2, "access": "member"}).
			WantStatus(t, http.StatusOK)
		// Now dev-1 is the last, and may not leave either.
		dev.Call("member.remove", apitest.P{"ws": "PC", "handle": "dev-1"}, map[string]any{"expected_version": 1}).WantProblem(t, 422, "last_admin")
		// But may remove the disabled admin.
		dev.Call("member.remove", apitest.P{"ws": "PC", "handle": "dev-2"}, map[string]any{"expected_version": 1}).WantStatus(t, http.StatusOK)
		var n int
		if err := w.Store().R.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM membership m JOIN actor p ON p.id = m.actor_id
			WHERE m.workspace_id = ? AND m.access = 'admin' AND p.kind = 'human' AND p.disabled_at IS NULL`, pc).Scan(&n); err != nil || n != 1 {
			t.Errorf("active human admins of PC: %d %v", n, err)
		}
		checkMade(t, w, "PC")
	})
}

// TestRemovedMemberLosesAccess: a removed member's session keeps no acting
// role in the workspace: its next write there is refused, and it reads the
// workspace no more.
func TestRemovedMemberLosesAccess(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "box-a", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		a.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		v := memberVersion(t, w, lead, apitest.PA, "impl-1")
		lead.Call("member.remove", apitest.P{"ws": apitest.PA, "handle": "impl-1"}, map[string]any{"expected_version": v}).WantStatus(t, http.StatusOK)

		a.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantProblem(t, 404, "not_found")
		a.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:after-removal", "title": "Checkout flow: a late write"}).
			WantProblem(t, 404, "not_found")
		var list api.WorkspaceListOut
		a.Call("workspace.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if len(list.Workspaces) != 1 || list.Workspaces[0].Key != apitest.PB {
			t.Errorf("after removal from PA: %+v", list.Workspaces)
		}
		// Its other workspace is untouched.
		a.Call("workspace.get", apitest.P{"ws": apitest.PB}, nil).WantStatus(t, http.StatusOK)
	})
}

// TestMemberChangeReachesLiveSessions: member.update takes effect on the
// next write of the member's live sessions, which core rechecks under the
// lock: an agent whose acting role is dropped gets 403 role_not_held, and a
// human made a viewer gets 403 access_required; restoring them lets them
// write again.
func TestMemberChangeReachesLiveSessions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "box-a", "implementer")
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		n := 0
		write := func(c *apitest.Client) *apitest.Response {
			n++
			return c.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{
				"idempotency_key": fmt.Sprintf("PA:member-change-%d", n), "title": fmt.Sprintf("Checkout flow: write %d after a member change", 100+n)})
		}
		write(a).WantStatus(t, http.StatusCreated)
		write(dev).WantStatus(t, http.StatusCreated)

		v := memberVersion(t, w, lead, apitest.PA, "impl-1")
		lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "impl-1"}, map[string]any{"expected_version": v, "roles": []string{"reviewer"}}).
			WantStatus(t, http.StatusOK)
		p := write(a).WantProblem(t, 403, "role_not_held")
		if !strings.Contains(p.Detail, "implementer") {
			t.Errorf("role_not_held detail %q", p.Detail)
		}
		dv := memberVersion(t, w, lead, apitest.PA, "dev-1")
		lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "dev-1"}, map[string]any{"expected_version": dv, "access": "viewer"}).
			WantStatus(t, http.StatusOK)
		write(dev).WantProblem(t, 403, "access_required")
		// Reads still pass for both.
		a.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		dev.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)

		// Restored, they write again.
		lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "impl-1"}, map[string]any{"expected_version": v + 1, "roles": []string{"implementer"}}).
			WantStatus(t, http.StatusOK)
		lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "dev-1"}, map[string]any{"expected_version": dv + 1, "access": "member"}).
			WantStatus(t, http.StatusOK)
		write(a).WantStatus(t, http.StatusCreated)
		write(dev).WantStatus(t, http.StatusCreated)
	})
}

// TestWorkspaceListAndGet: workspace.list shows the caller's workspaces by
// key with access, roles and open-ticket counts; an operator's shows every
// workspace; a token limited to some workspaces shows only those.
// workspace.get shows the caller's own membership.
func TestWorkspaceListAndGet(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		insertTicket(t, w, apitest.PA, "backlog", 1)
		insertTicket(t, w, apitest.PA, "in-progress", 2)
		insertTicket(t, w, apitest.PA, "done", 3)
		insertTicket(t, w, apitest.PA, "wont-fix", 4)
		insertTicket(t, w, apitest.PA, "a-state-since-removed", 5)

		keys := func(l api.WorkspaceListOut) []string {
			var out []string
			for _, s := range l.Workspaces {
				out = append(out, s.Key)
			}
			return out
		}
		var l api.WorkspaceListOut
		w.Lead().Call("workspace.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &l)
		var seeded []string // the first-start seed's workspaces, if any
		for _, k := range keys(l) {
			if k != apitest.PA && k != apitest.PB {
				seeded = append(seeded, k)
			}
		}
		pa := l.Workspaces[indexOf(keys(l), apitest.PA)]
		if pa.Name != "Project A" || pa.Access != "admin" || !reflect.DeepEqual(pa.Roles, []string{"owner"}) || pa.OpenTickets != 3 {
			t.Errorf("PA for lead: %+v", pa)
		}

		dev := w.HumanWithRoles("dev-1", apitest.Member, []string{"reviewer"}, apitest.PA)
		dev.Call("workspace.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &l)
		if !reflect.DeepEqual(l.Workspaces, []api.WorkspaceSummary{{Key: "PA", Name: "Project A", Access: "member", Roles: []string{"reviewer"}, OpenTickets: 3}}) {
			t.Errorf("dev-1 sees %+v", l.Workspaces)
		}
		// An operator who is a member of nothing sees every workspace.
		op := w.Human("op-2", apitest.Member)
		exec(t, w, "UPDATE actor SET operator = 1 WHERE handle = 'op-2'")
		var ol api.WorkspaceListOut
		op.Call("workspace.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &ol)
		if got := keys(ol); !reflect.DeepEqual(got, sortedWith(seeded, "PA", "PB")) {
			t.Errorf("an operator sees %v", got)
		}
		for _, s := range ol.Workspaces {
			if s.Access != "" || s.Roles != nil {
				t.Errorf("an operator's own access in %s: %+v", s.Key, s)
			}
		}
		// An agent, a member of both, whose token is limited to PA, lists
		// only PA. (The identifier fills the token's workspaces; this runs
		// the read as such an actor directly.)
		a := w.Agent("impl-1", "box-a", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		actor := &core.Actor{ID: w.ActorID("impl-1"), Handle: "impl-1", Kind: core.KindAgent, Cred: core.CredSessionToken,
			Scopes: []string{"read", "write"}, Workspaces: []int64{w.WS(apitest.PA)}}
		reply, err := w.App.Deps.Core.ExecuteAs(context.Background(), "workspace.list", actor, &api.WorkspaceListIn{})
		if err != nil {
			t.Fatal(err)
		}
		limited := reply.Value.(*api.WorkspaceListOut)
		if got := keys(*limited); !reflect.DeepEqual(got, []string{"PA"}) || limited.Workspaces[0].Access != "agent" {
			t.Errorf("a token limited to PA sees %+v", limited.Workspaces)
		}
		var al api.WorkspaceListOut
		a.Call("workspace.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &al)
		if got := keys(al); !reflect.DeepEqual(got, []string{"PA", "PB"}) {
			t.Errorf("an agent on both sees %v", got)
		}
		a.Connection().Call("workspace.list", nil, nil).WantStatus(t, http.StatusOK)

		var g api.WorkspaceGetOut
		dev.Call("workspace.get", apitest.P{"ws": "PA"}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
		if g.Workspace.Key != "PA" || g.Workspace.Name != "Project A" || g.Workspace.ConfigVersion != configVersion(t, dev, apitest.PA) ||
			g.Workspace.Membership == nil || g.Workspace.Membership.Access != "member" || g.Workspace.Membership.Workspace != "PA" {
			t.Errorf("workspace.get %+v (membership %+v)", g.Workspace, g.Workspace.Membership)
		}
		// Outside the caller's scope: the 404 of an unknown key.
		unknown := dev.Call("workspace.get", apitest.P{"ws": "ZZ"}, nil)
		unknown.WantProblem(t, 404, "not_found")
		pb := dev.Call("workspace.get", apitest.P{"ws": "PB"}, nil)
		pb.WantProblem(t, 404, "not_found")
		if strings.Replace(string(pb.Body), "PB", "ZZ", 1) != string(unknown.Body) {
			t.Errorf("out of scope:\n%s\nunknown:\n%s", pb.Body, unknown.Body)
		}
	})
}

func indexOf(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	panic(fmt.Sprintf("%s not in %v", s, list))
}

// sortedWith returns list and more, sorted.
func sortedWith(list []string, more ...string) []string {
	out := append(append([]string(nil), list...), more...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

// TestChecksCatchDrift: the rows-against-events checks pass on rows the
// operations wrote, and fail once a membership or a config differs from
// what its events rebuild.
func TestChecksCatchDrift(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		create(t, w, "PC", "Project C", "lead")
		w.Human("dev-1", apitest.Member)
		w.Lead().Call("member.add", apitest.P{"ws": "PC"}, map[string]any{"handle": "dev-1", "access": "member"}).WantStatus(t, http.StatusCreated)
		pc := wsID(t, w, "PC")
		keep := func(ws int64) bool { return ws == pc }
		ctx := context.Background()
		if err := workspace.CheckOnly(ctx, w.Store().R, keep); err != nil {
			t.Fatalf("checks on rows the operations wrote: %v", err)
		}
		for _, c := range []struct{ name, tamper, undo string }{
			{"access", "UPDATE membership SET access = 'viewer' WHERE workspace_id = ? AND access = 'member'",
				"UPDATE membership SET access = 'member' WHERE workspace_id = ? AND access = 'viewer'"},
			{"roles", `UPDATE membership SET role_labels = '["owner","x"]' WHERE workspace_id = ? AND access = 'admin'`,
				`UPDATE membership SET role_labels = '["owner"]' WHERE workspace_id = ? AND access = 'admin'`},
			{"version", "UPDATE membership SET version = 7 WHERE workspace_id = ? AND access = 'member'",
				"UPDATE membership SET version = 1 WHERE workspace_id = ? AND access = 'member'"},
			{"config", `UPDATE workspace SET config = REPLACE(config, '"limits":{"workspace":6}', '"limits":{"workspace":9}') WHERE id = ?`,
				`UPDATE workspace SET config = REPLACE(config, '"limits":{"workspace":9}', '"limits":{"workspace":6}') WHERE id = ?`},
			{"config_version", "UPDATE workspace SET config_version = 2 WHERE id = ?", "UPDATE workspace SET config_version = 1 WHERE id = ?"},
			{"a row without events", `INSERT INTO membership (workspace_id, actor_id, access, role_labels, created_at, created_by, updated_at, updated_by)
				SELECT ?, id, 'agent', '[]', 0, 'system', 0, 'system' FROM actor WHERE handle = 'nobody-yet'`, ""},
		} {
			if c.name == "a row without events" {
				w.Agent("impl-9", "box-z", "implementer", apitest.OnWorkspaces(apitest.PB))
				exec(t, w, strings.Replace(c.tamper, "'nobody-yet'", "'impl-9'", 1), pc)
			} else {
				exec(t, w, c.tamper, pc)
			}
			if err := workspace.CheckOnly(ctx, w.Store().R, keep); err == nil {
				t.Errorf("%s: the checks pass on a tampered row", c.name)
			}
			if c.undo != "" {
				exec(t, w, c.undo, pc)
				if err := workspace.CheckOnly(ctx, w.Store().R, keep); err != nil {
					t.Fatalf("%s: undone, the checks still fail: %v", c.name, err)
				}
			}
		}
	})
}

// TestConfigFoldStepsRoundTrip (BAT-D113): a workspace's fold_steps is
// unset (finished) until an admin sets it; config.change stores
// all_but_active and finished, and config.get gives each back; a value the
// schema does not ship is 400 validation_failed on fold_steps, and nothing
// refused is stored.
func TestConfigFoldStepsRoundTrip(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		read := func() (map[string]any, int64) {
			var got struct {
				ConfigVersion int64          `json:"config_version"`
				Config        map[string]any `json:"config"`
			}
			lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			return got.Config, got.ConfigVersion
		}
		cfg, v := read()
		if got, ok := cfg["fold_steps"]; ok {
			t.Errorf("a new workspace's fold_steps is %v, want it unset", got)
		}
		for _, want := range []string{"all_but_active", "finished"} {
			cfg["fold_steps"] = want
			lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": v, "config": cfg}).WantStatus(t, http.StatusOK)
			cfg, v = read()
			if cfg["fold_steps"] != want {
				t.Errorf("config.get gave back fold_steps %v, want %s", cfg["fold_steps"], want)
			}
		}
		for _, bad := range []string{"all", "Finished", "none"} {
			cfg["fold_steps"] = bad
			r := lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": v, "config": cfg})
			r.WantProblem(t, http.StatusBadRequest, "validation_failed")
			if !strings.Contains(string(r.Body), "fold_steps") {
				t.Errorf("fold_steps %s: %s; want it refused on fold_steps", bad, r.Body)
			}
			if configVersion(t, lead, apitest.PA) != v {
				t.Errorf("fold_steps %s: a refused config was stored", bad)
			}
		}
	})
}
