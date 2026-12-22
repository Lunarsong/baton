package apitest

import (
	"context"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/app"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// slice4World is slice 4's world, at migration 08104, which the owner's
// Baton runs when slice 2d is installed (slice 2d plan, section 7): made by
// scripts/make-upgrade-fixture.sh at slice 4's confirmed commit, which its
// meta names, from that commit's demo/slice-4.sh --keep and
// scripts/upgrade-worlds/2d.sh.
var slice4World = &fixtureSpec{path: "testdata/4-world.json", migration: 8104,
	tables: []string{"actor", "workspace", "provisioning_grant", "connection", "credential", "session", "enrolment_request", "membership",
		"ticket", "ticket_label", "ticket_assignee", "summary", "decision", "decision_about", "decision_answer", "entry", "wait", "item",
		"link", "proposal", "event", "event_audience", "idempotency", "security_event", "session_seen", "credential_use", "read_marker",
		"blob", "attachment", "attachment_ref", "attachment_ref_start", "blob_job", "lint_rule", "lint_allow", "lint_ruleset", "template",
		"template_version", "redaction"},
	deferred: map[string][]string{"actor": {"grant_id"}, "connection": {"request_id"}, "entry": {"superseded_by"},
		"decision": {"superseded_by_id", "reclassified_to_id"}, "ticket": {"parent_id"}},
	// 08105, which names a refused operation in its security event, then
	// the migrations slice 2d's plan, section 3, names.
	next: []int64{8105, 8200, 8201}}

// TestUpgradeFromSlice4World: the owner's Baton is at 08104 when slice 2d
// is installed (slice 2d plan, section 7). On slice 4's world, baton
// migrate --plan lists 08105, 08200 and 08201 and no event is written; the
// chains and every check pass; session_seq is empty and no item names a
// source; every state reads as its key, with no label; config.validate
// finds no violation in any workspace's stored config: Basic's, the --demo
// one, and PC's, shaped as an owner shapes one; the owner's next saves on
// PC pass: labels added, then sign-off, which holds a ticket awaiting a
// human, removed with that ticket mapped to an open state, its approval
// wait cancelled in the command; an agent's first digest holds PC's
// window from its start to its head; baton audit verify passes; and the
// residue scan finds nothing on the loaded or the migrated database.
func TestUpgradeFromSlice4World(t *testing.T) {
	fx := readFixture(t, slice4World)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w, events := upgradedWorld(t, engine, fx)
		q := w.Store().R

		// No event is added: every stream's head is the fixture's.
		if events != len(fx.Tables["event"]) || events != fx.Meta.Events {
			t.Fatalf("after loading there are %d events; the fixture holds %d", events, fx.Meta.Events)
		}
		for _, row := range fx.Tables["workspace"] {
			key := text(row, "key")
			if h := streamHead(t, q, w.WS(key)); h.seq != num(t, row, "event_seq") || h.hash != text(row, "head_hash") {
				t.Fatalf("%s's head is %+v; the fixture's is %d", key, h, num(t, row, "event_seq"))
			}
		}
		verifyChains(t, q)
		w.Check(t)

		// 08200: no session has a window yet. 08201: no item names the
		// item it came from.
		var seqs, items, sourced int
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM session_seq").Scan(&seqs); err != nil {
			t.Fatal(err)
		}
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*), COUNT(source_item) FROM item").Scan(&items, &sourced); err != nil {
			t.Fatal(err)
		}
		if seqs != 0 || items == 0 || items != len(fx.Tables["item"]) || sourced != 0 {
			t.Errorf("after the upgrade session_seq holds %d rows, and %d of %d items (the fixture's %d) name a source", seqs, sourced, items,
				len(fx.Tables["item"]))
		}

		// Every state reads as its key, and each stored config, as it
		// stands, passes 2d's checks.
		for _, row := range fx.Tables["workspace"] {
			key := text(row, "key")
			var got api.ConfigGetOut
			w.Lead().Call("config.get", P{"ws": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			if len(got.Config.Workflow.States) == 0 {
				t.Fatalf("%s's config reads no states", key)
			}
			for _, s := range got.Config.Workflow.States {
				if s.Label != "" || s.Description != "" {
					t.Errorf("%s's state %s reads the label %q and the description %q; slice 4 stored neither", key, s.Name, s.Label, s.Description)
				}
			}
			var v api.ConfigValidateOut
			w.Lead().Call("config.validate", P{"ws": key}, map[string]any{"config": got.Config}).WantStatus(t, http.StatusOK).JSON(t, &v)
			if !v.Valid || v.Problems != 0 || len(v.Violations) != 0 || len(v.Changes) != 0 || v.ConfigVersion != got.ConfigVersion {
				t.Errorf("config.validate of %s's stored config: valid %v, %d problems %+v, %d changes", key, v.Valid, v.Problems, v.Violations,
					len(v.Changes))
			}
		}

		// The owner's next save on PC: labels and a description.
		var pc api.ConfigGetOut
		w.Lead().Call("config.get", P{"ws": "PC"}, nil).WantStatus(t, http.StatusOK).JSON(t, &pc)
		cfg := pc.Config
		awaits := false
		for i, s := range cfg.Workflow.States {
			awaits = awaits || s.AwaitsHuman
			switch s.Name {
			case "doing":
				cfg.Workflow.States[i].Label = "In progress"
			case "sign-off":
				cfg.Workflow.States[i].Label = "Owner sign-off"
				cfg.Workflow.States[i].Description = "The owner reads the change before it ships."
			}
		}
		if !awaits || cfg.Columns["doing"].WIP != 3 {
			t.Fatalf("PC's config is not the owner-shaped one scripts/upgrade-worlds/2d.sh writes: %+v", cfg.Workflow.States)
		}
		var out api.ConfigChangeOut
		w.Lead().Call("config.change", P{"ws": "PC"}, map[string]any{"expected_version": pc.ConfigVersion, "config": cfg}).
			WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Remapped != 0 || out.WaitsAdded != 0 || out.WaitsCancelled != 0 {
			t.Errorf("labels moved tickets: %+v", out)
		}

		// Then sign-off removed, checking going straight to shipped. Its
		// ticket needs a map, and doing takes it. (PC's approve goes to a
		// done state, shipped, and F10 reads that edge, so checking, its
		// reject's target, may take it too: R189's B3-G10.)
		var signoff, id string
		if err := q.QueryRowContext(ctx, `SELECT 'PC-' || CAST(t.number AS TEXT), t.id FROM ticket t JOIN workspace w ON w.id = t.workspace_id
			WHERE w.key = 'PC' AND t.state = 'sign-off'`).Scan(&signoff, &id); err != nil {
			t.Fatalf("PC's ticket in sign-off: %v", err)
		}
		next := withoutState(cfg, "sign-off")
		next.Workflow.Transitions = append(next.Workflow.Transitions, workflow.Transition{From: []string{"checking"}, To: "shipped"})
		p := w.Lead().Call("config.change", P{"ws": "PC"}, map[string]any{"expected_version": out.ConfigVersion, "config": next}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeConfigInvalid)
		if len(p.Violations) != 1 || p.Violations[0].Code != workflow.ProblemStateInUse || p.Violations[0].Field != "workflow.states.sign-off" {
			t.Errorf("sign-off removed with no map: %+v", p.Violations)
		}
		var toChecking api.ConfigValidateOut
		w.Lead().Call("config.validate", P{"ws": "PC"}, map[string]any{"config": next, "state_map": map[string]string{"sign-off": "checking"}}).
			WantStatus(t, http.StatusOK).JSON(t, &toChecking)
		if !toChecking.Valid {
			t.Errorf("sign-off mapped to checking, its reject's target: %+v", toChecking.Violations)
		}
		m := map[string]string{"sign-off": "doing"}
		var pre api.ConfigValidateOut
		w.Lead().Call("config.validate", P{"ws": "PC"}, map[string]any{"config": next, "state_map": m}).WantStatus(t, http.StatusOK).JSON(t, &pre)
		if !pre.Valid || len(pre.Effects) != 1 || pre.Effects[0].Remapped != 1 || pre.Effects[0].WaitsCancelled != 1 {
			t.Errorf("config.validate with the map: valid %v %+v, effects %+v", pre.Valid, pre.Violations, pre.Effects)
		}
		head := streamHead(t, q, w.WS("PC"))
		w.Lead().Call("config.change", P{"ws": "PC"}, map[string]any{"expected_version": out.ConfigVersion, "config": next, "state_map": m}).
			WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Remapped != 1 || out.WaitsCancelled != 1 {
			t.Errorf("the remap's acknowledgement: %+v", out)
		}
		var state string
		var open, remapped int
		if err := q.QueryRowContext(ctx, "SELECT state FROM ticket WHERE id = ?", id).Scan(&state); err != nil {
			t.Fatal(err)
		}
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM wait WHERE ticket_id = ? AND kind = 'approval' AND state = 'open'", id).
			Scan(&open); err != nil {
			t.Fatal(err)
		}
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM event WHERE workspace_id = ? AND seq > ? AND type = 'ticket.state_remapped'",
			w.WS("PC"), head.seq).Scan(&remapped); err != nil {
			t.Fatal(err)
		}
		if state != "doing" || open != 0 || remapped != 1 {
			t.Errorf("%s after the remap: in %s with %d open approval waits; %d ticket.state_remapped", signoff, state, open, remapped)
		}
		w.Check(t)

		// The first digest after the upgrade has a window (section 7): no
		// session has a mark, so the digest session.start answers reads PC
		// from its start to its head.
		mu := w.Agent("impl-u", "box-u", "implementer", OnWorkspaces("PC")).Connection()
		var started api.SessionStartOut
		mu.Call("session.start", nil, map[string]any{"acting_roles": map[string]string{"PC": "implementer"},
			"install_id": mu.InstallID, "host_label": mu.HostLabel, "client_version": ClientVersion}).
			WantStatus(t, http.StatusCreated).JSON(t, &started)
		want := api.DigestWindow{Workspace: "PC", Since: 0, AsOfSeq: streamHead(t, q, w.WS("PC")).seq}
		if d := started.Digest; started.DigestOmitted || d == nil || len(d.Header.Workspaces) != 1 || d.Header.Workspaces[0] != want ||
			d.UsedBytes > 6144 {
			t.Errorf("the first digest after the upgrade: omitted %v, %+v; want one window %+v", started.DigestOmitted, d, want)
		}
		w.Check(t)

		st := w.OpenReadOnly(t)
		r, err := app.AuditVerify(ctx, st, w.Config())
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range r.Streams {
			if s.Err != nil {
				t.Errorf("baton audit verify: %s: %v", s.Name, s.Err)
			}
		}
		for _, c := range r.Checks {
			if c.Err != nil {
				t.Errorf("baton audit verify: %s: %v", c.Name, c.Err)
			}
		}
		residueScanMigrated(t, engine, w.cfg.DSN(), "slice 4 world")
	})
}

// withoutState is cfg with state and the moves into it removed, and state
// taken out of every other move's sources.
func withoutState(cfg workflow.Config, state string) workflow.Config {
	var states []workflow.State
	for _, s := range cfg.Workflow.States {
		if s.Name != state {
			states = append(states, s)
		}
	}
	var moves []workflow.Transition
	for _, e := range cfg.Workflow.Transitions {
		var from []string
		for _, f := range e.From {
			if f != state {
				from = append(from, f)
			}
		}
		if e.To == state || len(from) == 0 {
			continue
		}
		e.From = from
		moves = append(moves, e)
	}
	cfg.Workflow.States, cfg.Workflow.Transitions = states, moves
	return cfg
}
