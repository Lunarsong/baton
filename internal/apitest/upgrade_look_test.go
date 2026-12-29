package apitest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/app"
	"baton/internal/config"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/tools/namescan"
)

// lookWorld is the look step's world, at migration 07500, which the owner's
// Baton runs when slice 2c is installed (slice 2c plan, section 7; ruling
// 15): made by scripts/make-upgrade-fixture.sh at the look step's confirmed
// commit, 2ff6f79, from its follow-up demo and scripts/upgrade-worlds/2c.sh.
var lookWorld = &fixtureSpec{path: "testdata/look-world.json", migration: 7500,
	tables: followupWorld.tables, deferred: followupWorld.deferred,
	// The migrations slice 2c's plan, section 3, names.
	next: []int64{8000, 8001, 8002, 8003, 8004, 8005, 8006, 8007}}

// approvalWaitRow is one of 08006's approval waits, with its ticket.
type approvalWaitRow struct {
	ticket, state, target, owedTo string
	createdAt, enteredAt          int64
}

// approvalWaits reads 08006's approval waits by ticket key.
func approvalWaits(t *testing.T, q store.Queryer) map[string]approvalWaitRow {
	t.Helper()
	rows, err := q.QueryContext(context.Background(), `SELECT w.key, t.number, t.state, x.target, COALESCE(x.owed_to, ''), x.created_at,
		t.state_entered_at FROM wait x JOIN ticket t ON t.workspace_id = x.workspace_id AND t.id = x.ticket_id
		JOIN workspace w ON w.id = x.workspace_id WHERE x.kind = 'approval' AND x.created_seq = 0`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]approvalWaitRow{}
	for rows.Next() {
		var ws string
		var n int64
		var r approvalWaitRow
		if err := rows.Scan(&ws, &n, &r.state, &r.target, &r.owedTo, &r.createdAt, &r.enteredAt); err != nil {
			t.Fatal(err)
		}
		r.ticket = fmt.Sprintf("%s-%d", ws, n)
		out[r.ticket] = r
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// residueScanMigrated runs the residue scan on the migrated database
// (R117b): its second form, which checks no row counts, since the upgrade
// adds 08006's rows.
func residueScanMigrated(t *testing.T, engine store.Engine, dsn, what string) {
	t.Helper()
	read := namescan.ReadSQLite
	if engine == store.Postgres {
		read = namescan.ReadPostgres
	}
	ds, err := read(dsn)
	if err != nil {
		t.Fatalf("the residue scan cannot read the migrated %s: %v", what, err)
	}
	r := namescan.Residue(ds, namescan.Default())
	for _, f := range r.Findings {
		t.Errorf("the residue scan on the migrated %s: %s holds word %d", what, f.What, f.Word)
	}
	if r.Values == 0 {
		t.Fatalf("the residue scan read no string in the migrated %s", what)
	}
}

// TestUpgradeFromLookWorld: the owner's Baton is at 07500 when slice 2c is
// installed (slice 2c plan, sections 0, 3 and 7; rulings 15, 17, 29 and
// 32). On the look step's world, baton migrate --plan lists 08000 to 08007
// and no event is written; the chains and every check pass; each ticket in
// a state that awaits a person, by its own workspace's config (PA's
// awaiting-approval, PB's sign-off), has one approval wait the system wrote,
// owed to the actor whose move put it there and dated from its entry; every
// decision reads no looks; and the residue scan finds nothing on the loaded
// or the migrated database.
func TestUpgradeFromLookWorld(t *testing.T) {
	fx := readFixture(t, lookWorld)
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

		// 08006: PA's three tickets in awaiting-approval and PB's one in
		// sign-off each have one approval wait, and nothing else does.
		if n := backfilled(t, q); n != 4 {
			t.Fatalf("the upgrade gave %d tickets an approval wait; the look world has 3 in PA's awaiting-approval and 1 in PB's sign-off", n)
		}
		waits := approvalWaits(t, q)
		impl, lead := w.ActorID("impl-1"), w.ActorID(LeadHandle)
		for key, want := range map[string]struct{ state, owedTo string }{
			"PA-7": {"awaiting-approval", impl}, // moved there by impl-1
			"PA-8": {"awaiting-approval", lead}, // moved there by lead on the web
			"PB-1": {"sign-off", lead},
		} {
			got, ok := waits[key]
			if !ok {
				t.Fatalf("%s has no approval wait: %v", key, waits)
			}
			if got.state != want.state || got.target != want.state || got.owedTo != want.owedTo || got.createdAt != got.enteredAt {
				t.Errorf("%s's approval wait: %+v; want its state %s as the target, owed to %s, dated from its entry", key, got, want.state, want.owedTo)
			}
		}
		// PA-6, which the seed created in awaiting-approval, dates from its
		// creation too.
		if got := waits["PA-6"]; got.target != "awaiting-approval" || got.createdAt != got.enteredAt {
			t.Errorf("PA-6's approval wait: %+v", got)
		}

		// In lead's Waiting on you, under Approve and counted: the four tickets
		// waiting, beside the pending requests and the proposal.
		var needs api.NeedsGetOut
		w.Lead().CallQuery("needs.get", nil, url.Values{"section": {api.SectionApprove}, "limit": {"50"}}, nil).
			WantStatus(t, http.StatusOK).JSON(t, &needs)
		var approvals []string
		for _, r := range needs.Sections[0].Rows {
			if r.Kind == "approval" {
				approvals = append(approvals, r.Ticket)
				if r.Ticket == "PA-7" && r.By != "impl-1" || r.Ticket == "PA-8" && r.By != LeadHandle {
					t.Errorf("%s's row says it was moved there by %q", r.Ticket, r.By)
				}
			}
		}
		sort.Strings(approvals)
		if strings.Join(approvals, ",") != "PA-6,PA-7,PA-8,PB-1" || needs.Counts.Approve != 4+needs.Counts.Requests ||
			needs.Counts.Requests == 0 || needs.Counts.Total < needs.Counts.Approve {
			t.Fatalf("lead's Approve: %v, counts %+v; want PA-6, PA-7, PA-8 and PB-1 beside the requests, counted", approvals, needs.Counts)
		}
		// PB-1's wait is owed by the union of its approving edges' roles:
		// pat holds approver, which only the reject edge names.
		var pats api.OwedListOut
		w.Lead().CallQuery("owed.list", nil, url.Values{"party": {"actor:pat"}, "limit": {"50"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &pats)
		owes := map[string]bool{}
		for _, r := range pats.Rows {
			owes[r.Kind+" "+r.Ticket] = true
		}
		// pat, a person in PA and PB, owes PA-6, which the seed created in
		// awaiting-approval and nobody sent for approval, and PB-1; not
		// PA-7 or PA-8, which impl-1 and lead sent, so they are owed by
		// impl-1's responsible person and by lead (R406). The question
		// impl-1 asked with no addressee on PA-9, which pat is assigned,
		// goes to coord-1, the coordinator, and to no person (BAT-310).
		for _, want := range []string{"approval PA-6", "approval PB-1"} {
			if !owes[want] {
				t.Errorf("pat does not owe %s: %v", want, owes)
			}
		}
		for _, not := range []string{"approval PA-7", "approval PA-8", "question PA-9"} {
			if owes[not] {
				t.Errorf("pat owes %s, which was sent for approval by someone else or is the coordinator's: %v", not, owes)
			}
		}
		var coords api.OwedListOut
		w.Lead().CallQuery("owed.list", nil, url.Values{"party": {"actor:coord-1"}, "section": {api.SectionAnswer}, "limit": {"50"}}, nil).
			WantStatus(t, http.StatusOK).JSON(t, &coords)
		if !slices.ContainsFunc(coords.Rows, func(r api.OwedRow) bool { return r.Ticket == "PA-9" && r.Why == api.AskedCoordinator }) {
			t.Errorf("coord-1 does not owe the question on PA-9 as the coordinator: %+v", coords.Rows)
		}
		var leads api.OwedListOut
		w.Lead().CallQuery("owed.list", nil, url.Values{"section": {api.SectionAnswer}, "limit": {"50"}}, nil).WantStatus(t, http.StatusOK).
			JSON(t, &leads)
		for _, r := range leads.Rows {
			if r.Ticket == "PA-9" {
				t.Errorf("lead owes the question on PA-9, which has no addressee and is the coordinator's: %+v", r)
			}
		}

		// Every decision reads no looks (08007's default).
		var looked int
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM decision WHERE looks <> '[]'").Scan(&looked); err != nil {
			t.Fatal(err)
		}
		if looked != 0 || len(fx.Tables["decision"]) == 0 {
			t.Fatalf("%d of the world's %d decisions read looks after the upgrade", looked, len(fx.Tables["decision"]))
		}
		w.Lead().Call("ticket.get", P{"key": "PB-1"}, nil).WantStatus(t, http.StatusOK)

		// A link, an item and lead's approval extend PA's chain, and the
		// approval satisfies PA-8's backfilled wait.
		if w.Built("link.add") && w.Built("item.add") {
			before := streamHead(t, q, w.WS(PA))
			w.Lead().Call("link.add", P{"key": "PA-7"}, map[string]any{"idempotency_key": "look:link", "kind": "relates-to", "target": "PA-8"}).
				WantStatus(t, http.StatusCreated)
			w.Lead().Call("item.add", P{"key": "PA-7"}, map[string]any{"idempotency_key": "look:item", "text": "Receipt shows the gift card line",
				"owner": "impl-1"}).WantStatus(t, http.StatusCreated)
			var g api.TicketGetOut
			w.Lead().Call("ticket.get", P{"key": "PA-8"}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
			w.Lead().Call("ticket.transition", P{"key": "PA-8"}, map[string]any{"expected_version": g.Ticket.Version, "to": "approved"}).
				WantStatus(t, http.StatusOK)
			if h := streamHead(t, q, w.WS(PA)); h.seq < before.seq+3 {
				t.Fatalf("PA's head moved from %d to %d; a link, an item and a move write at least 3 events", before.seq, h.seq)
			}
			var state string
			if err := q.QueryRowContext(ctx, `SELECT x.state FROM wait x JOIN ticket t ON t.workspace_id = x.workspace_id AND t.id = x.ticket_id
				WHERE x.workspace_id = ? AND t.number = 8 AND x.kind = 'approval' AND x.created_seq = 0`, w.WS(PA)).Scan(&state); err != nil {
				t.Fatal(err)
			}
			if state != "satisfied" {
				t.Fatalf("PA-8's backfilled approval wait is %s after lead's approval; want satisfied", state)
			}
			verifyChains(t, q)
			w.Check(t)
		} else {
			t.Logf("link.add or item.add is not bound in this build: the chain's extension is not run")
		}

		residueScanMigrated(t, engine, w.cfg.DSN(), lookWorld.path)
	})
}

// TestUpgradeNamesApprovalWithNoExit (2c's review round 1, S3): a config
// made before slice 2c may leave a state that awaits a person with no
// human-only edge out, which only 2c's config.change refuses. On the look
// world with PB's sign-off so changed, baton migrate --plan names PB's
// sign-off and the fix before 08006 runs, baton migrate names it again
// once it has, and baton audit verify reports approval_no_exit with the
// same fix. Only the plan, made while 08000 is pending, also offers
// turning awaits_human off, which 2c's config.change refuses for an
// occupied state (2c's review round 2, N1). The fixture can only be made by the look step's build, which
// accepts such a config through config.change, so the test changes PB's
// stored config under its events, which the audit reports too. Guard
// approval_no_exit_named.
func TestUpgradeNamesApprovalWithNoExit(t *testing.T) {
	const noExitFix = "give the state a human-only edge out, to approve or reject, with config.change"
	const beforeMigrating = "before migrating, turning its awaits_human off also does"
	fx := readFixture(t, lookWorld)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		cfg := config.Default()
		cfg.Data = t.TempDir()
		cfg.NonDurable = true
		if engine == store.Postgres {
			cfg.DatabaseURL = testenv.DSN(t, engine)
		}
		loadFixture(t, engine, cfg.DSN(), fx)

		// The test makes PB's approve and reject out of sign-off moves an
		// agent may make too, so sign-off has no approving edge out.
		st, err := app.OpenStore(ctx, cfg, true)
		if err != nil {
			t.Fatal(err)
		}
		var raw string
		if err := st.R.QueryRowContext(ctx, "SELECT config FROM workspace WHERE key = ?", "PB").Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var c map[string]any
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			t.Fatal(err)
		}
		for _, e := range c["workflow"].(map[string]any)["transitions"].([]any) {
			edge := e.(map[string]any)
			if from, _ := edge["from"].([]any); len(from) == 1 && from[0] == "sign-off" {
				edge["guards"].(map[string]any)["human_only"] = false
			}
		}
		b, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.W.ExecContext(ctx, "UPDATE workspace SET config = ? WHERE key = ?", string(b), "PB"); err != nil {
			t.Fatal(err)
		}
		st.Close()

		named := func(what string, r *app.MigrateResult, offersOff bool) {
			t.Helper()
			if len(r.Warnings) != 1 {
				t.Fatalf("%s names %+v; want PB's sign-off alone", what, r.Warnings)
			}
			w := r.Warnings[0]
			if w.Workspace != "PB" || w.State != "sign-off" || w.Code != problem.CodeApprovalNoExit || !strings.HasPrefix(w.Fix, noExitFix) ||
				!strings.Contains(w.Detail, "no human-only edge leads out of it") {
				t.Fatalf("%s names %+v", what, w)
			}
			if strings.Contains(w.Fix, beforeMigrating) != offersOff || strings.Contains(w.Fix, "slice") {
				t.Fatalf("%s's fix reads %q; want turning awaits_human off offered %v, and no release named", what, w.Fix, offersOff)
			}
		}
		plan, err := app.Migrate(ctx, cfg, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(plan.Migrations) == 0 || plan.Migrations[0].Version != 8000 {
			t.Fatalf("baton migrate --plan lists %+v", plan.Migrations)
		}
		named("baton migrate --plan", plan, true)
		done, err := app.Migrate(ctx, cfg, false)
		if err != nil {
			t.Fatal(err)
		}
		named("baton migrate", done, false)

		ro, err := app.OpenStoreReadOnly(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer ro.Close()
		r, err := app.AuditVerify(ctx, ro, cfg)
		if err != nil {
			t.Fatal(err)
		}
		var said bool
		for _, c := range r.Checks {
			if c.Err != nil && strings.Contains(c.Err.Error(), "workspace PB: the stored config does not validate") &&
				strings.Contains(c.Err.Error(), "(approval_no_exit). Fix: "+noExitFix) {
				said = true
				if strings.Contains(c.Err.Error(), beforeMigrating) {
					t.Fatalf("baton audit verify, after migrating, offers turning awaits_human off: %v", c.Err)
				}
			}
		}
		if !said {
			t.Fatalf("baton audit verify did not report PB's approval_no_exit with its fix: %+v", r.Checks)
		}
	})
}
