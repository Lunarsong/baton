package apitest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/app"
	"baton/internal/problem"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
)

// designWorld is the world installed at 0a550364, at migration 11702, which
// the find step upgrades (find-step plan, section 10 and appendix D): made by
// scripts/make-upgrade-fixture.sh at that commit, from
// that commit's demo/docs.sh --keep and scripts/upgrade-worlds/find.sh.
var designWorld = &fixtureSpec{path: "testdata/design-world.json", migration: 11702,
	tables:   append(append([]string{}, arcsWorld.tables...), designWorldTables...),
	deferred: arcsWorld.deferred,
	// Hotfix batch 47c's 11703 (R422), then the find step's migrations.
	next: []int64{11703, 11800, 11801}}

// designWorldTables are the tables the installed world holds beyond the
// arcs world's, in an order their references allow.
var designWorldTables = []string{"design_type_upgrade", "document", "document_version", "document_comment", "document_comment_mention",
	"document_ref", "document_ask", "item_mention", "summary_mention", "leaning", "shared_with"}

// findRows is a ticket's waits and items, each by its table and id, with
// its moved_from, "" for none.
func findRows(t *testing.T, q store.Queryer, ws int64, number int) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, table := range []string{"wait", "item"} {
		rows, err := q.QueryContext(context.Background(), `SELECT x.id, COALESCE(x.moved_from, '') FROM `+table+` x
			JOIN ticket t ON t.workspace_id = x.workspace_id AND t.id = x.ticket_id WHERE t.workspace_id = ? AND t.number = ?`, ws, number)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var id, from string
			if err := rows.Scan(&id, &from); err != nil {
				t.Fatal(err)
			}
			out[table+":"+id] = from
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// profiles is every ticket's profile row, in order, as text.
func profiles(t *testing.T, q store.Queryer) []string {
	t.Helper()
	rows, err := q.QueryContext(context.Background(), `SELECT workspace_id, ticket_id, updated_seq, term_count, terms FROM ticket_profile
		ORDER BY workspace_id, ticket_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var ws, seq, n int64
		var id, terms string
		if err := rows.Scan(&ws, &id, &seq, &n, &terms); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("%d/%s at %d, %d terms: %s", ws, id, seq, n, terms))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestUpgradeFromDesignWorld (find-step plan, section 10 and appendix D;
// R413.1, R414): on the world installed at 0a550364, baton migrate --plan lists 11703,
// 11800 and 11801 and no event is written; the first start builds a profile for
// every ticket, each with no signals, holds no postings and writes no
// event; similar_consistent, the chains and every check pass; no wait or
// item written before the upgrade carries a mark. FD's workflow has no
// duplicate state, so a merge of FD-2 into FD-1 gets
// duplicate_state_missing with the prepared change, which lead applies;
// the merge moves FD-2's wait and item onto FD-1, marked, and the unmerge
// moves them back, never FD-1's own, unmarked rows. An agent's near
// duplicate of PA's receipt ticket is refused, listing it, and the resend
// naming the listed keys files; PA's postings are held from that first
// ranking. A second start builds nothing.
func TestUpgradeFromDesignWorld(t *testing.T) {
	fx := readFixture(t, designWorld)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w, events := upgradedWorld(t, engine, fx)
		q := w.Store().R

		// No event from the migrations or the first start, beyond the
		// server.restarted a start with live claims writes.
		var restarts int
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM event WHERE type = 'server.restarted'").Scan(&restarts); err != nil {
			t.Fatal(err)
		}
		for _, row := range fx.Tables["event"] {
			if text(row, "type") == "server.restarted" {
				restarts--
			}
		}
		if events-restarts != len(fx.Tables["event"]) || len(fx.Tables["event"]) != fx.Meta.Events || restarts > 1 {
			t.Fatalf("after the start there are %d events, %d of them a server.restarted the fixture lacks; the fixture holds %d (meta %d)",
				events, restarts, len(fx.Tables["event"]), fx.Meta.Events)
		}

		// The first start built a profile for every ticket, none of which
		// has signals, and holds no postings.
		var tickets, withSignals, built int
		for _, c := range []struct {
			n   *int
			sql string
		}{{&tickets, "SELECT COUNT(*) FROM ticket"}, {&withSignals, "SELECT COUNT(*) FROM ticket WHERE signals IS NOT NULL"},
			{&built, `SELECT COUNT(*) FROM ticket t JOIN ticket_profile p ON p.workspace_id = t.workspace_id AND p.ticket_id = t.id`}} {
			if err := q.QueryRowContext(ctx, c.sql).Scan(c.n); err != nil {
				t.Fatal(err)
			}
		}
		if tickets != len(fx.Tables["ticket"]) || withSignals != 0 || built != tickets {
			t.Fatalf("after the first start, %d tickets (the fixture holds %d), %d with signals, %d with a profile",
				tickets, len(fx.Tables["ticket"]), withSignals, built)
		}
		for _, row := range fx.Tables["workspace"] {
			if similar.HeldPostings(w.Store(), w.WS(text(row, "key"))) {
				t.Errorf("%s's postings are held before any ranking", text(row, "key"))
			}
		}
		if err := similar.Consistent(ctx, q, true); err != nil {
			t.Fatal(err)
		}
		verifyChains(t, q)
		w.Check(t)

		// No wait or item from before the upgrade carries a mark.
		for _, c := range []string{"SELECT COUNT(*) FROM wait WHERE moved_from IS NOT NULL OR moved_seq IS NOT NULL OR retargeted_from IS NOT NULL",
			"SELECT COUNT(*) FROM item WHERE moved_from IS NOT NULL OR moved_seq IS NOT NULL"} {
			var n int
			if err := q.QueryRowContext(ctx, c).Scan(&n); err != nil || n != 0 {
				t.Fatalf("%s: %d (%v), want none", c, n, err)
			}
		}

		// A merge in FD, whose workflow has no duplicate state: refused
		// with the prepared change; lead applies it and merges.
		fd := w.WS("FD")
		into, dup := findRows(t, q, fd, 1), findRows(t, q, fd, 2)
		if len(into) != 2 || len(dup) != 2 {
			t.Fatalf("FD-1 holds %v and FD-2 %v; the world gives each a wait and an item", into, dup)
		}
		version := func(key string) int64 {
			var g api.TicketGetOut
			w.Lead().Call("ticket.get", P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
			return g.Ticket.Version
		}
		merge := func() *Response {
			return w.Lead().Call("ticket.mark_duplicate", P{"key": "FD-2"}, map[string]any{"idempotency_key": "upgrade-find-merge",
				"expected_version": version("FD-2"), "of": "FD-1", "reason": "The same stale total"})
		}
		p := merge().WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDuplicateStateMissing)
		if p.FixCall == nil || p.FixCall.Path != "/v1/workspaces/FD/config" {
			t.Fatalf("duplicate_state_missing carries the prepared change %+v, want FD's config.change", p.FixCall)
		}
		w.Lead().Call("config.change", P{"ws": "FD"}, p.FixCall.Body).WantStatus(t, http.StatusOK)
		var merged api.TicketMarkDuplicateOut
		merge().WantStatus(t, http.StatusOK).JSON(t, &merged)
		after := findRows(t, q, fd, 1)
		for id, from := range into {
			if got, ok := after[id]; !ok || got != from {
				t.Errorf("after the merge FD-1's own %s is %q (on FD-1: %v), want it there unmarked", id, got, ok)
			}
		}
		for id := range dup {
			if after[id] == "" {
				t.Errorf("after the merge FD-2's %s is not on FD-1 marked as moved: %v", id, after)
			}
		}
		if merged.Items != 1 || merged.Waits != 1 || len(findRows(t, q, fd, 2)) != 0 {
			t.Errorf("the merge moved %d waits and %d items, leaving FD-2 %v; want one of each moved", merged.Waits, merged.Items,
				findRows(t, q, fd, 2))
		}

		// The unmerge moves FD-2's rows back and never FD-1's unmarked ones.
		w.Lead().Call("ticket.transition", P{"key": "FD-2"}, map[string]any{"idempotency_key": "upgrade-find-unmerge",
			"expected_version": version("FD-2"), "to": "ready", "reason": "A different total after all"}).WantStatus(t, http.StatusOK)
		if got := findRows(t, q, fd, 1); !reflect.DeepEqual(got, into) {
			t.Errorf("after the unmerge FD-1 holds %v, want its own rows alone, unmarked: %v", got, into)
		}
		back := findRows(t, q, fd, 2)
		if !reflect.DeepEqual(slices.Sorted(maps.Keys(back)), slices.Sorted(maps.Keys(dup))) {
			t.Errorf("after the unmerge FD-2 holds %v, want its own rows back: %v", back, dup)
		}

		// An agent's near duplicate of PA's receipt ticket is refused,
		// listing it; the resend naming the listed keys files. PA's
		// postings are held from that first ranking.
		var receipt int64
		if err := q.QueryRowContext(ctx, "SELECT number FROM ticket WHERE workspace_id = ? AND title = ?", w.WS(PA),
			"Receipt email shows the wrong currency symbol").Scan(&receipt); err != nil {
			t.Fatal(err)
		}
		impl := w.Agent("impl-9", "box-f", "implementer")
		create := map[string]any{"idempotency_key": "upgrade-find-receipt", "title": "Receipt email shows the wrong currency symbol",
			"type": "task", "summary": map[string]any{"goal": "Receipt emails show the shop's own currency symbol."}}
		p = impl.Call("ticket.create", P{"ws": PA}, create).WantProblem(t, http.StatusUnprocessableEntity, problem.CodePossibleDuplicate)
		raw, err := p.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		var refusal struct {
			Candidates []struct {
				Key string `json:"key"`
			} `json:"candidates"`
		}
		if err := json.Unmarshal(raw, &refusal); err != nil {
			t.Fatal(err)
		}
		var keys []string
		for _, c := range refusal.Candidates {
			keys = append(keys, c.Key)
		}
		if want := fmt.Sprintf("%s-%d", PA, receipt); !slices.Contains(keys, want) || !strings.Contains(p.Fix, "not_duplicate_of") {
			t.Fatalf("the refusal lists %v with the fix %q; want %s listed and the three ways through", keys, p.Fix, want)
		}
		if !similar.HeldPostings(w.Store(), w.WS(PA)) {
			t.Errorf("PA's postings are not held after its first ranking")
		}
		create["not_duplicate_of"] = map[string]any{"keys": keys, "because": "A different email: the order receipt, not the refund."}
		impl.Call("ticket.create", P{"ws": PA}, create).WantStatus(t, http.StatusCreated)
		if err := similar.Consistent(ctx, q, true); err != nil {
			t.Fatal(err)
		}
		verifyChains(t, q)
		w.Check(t)

		// A second start builds nothing.
		before := profiles(t, q)
		w.close()
		w.App = nil
		again, err := app.New(ctx, w.cfg, app.Options{Clock: w.Clock.Fake, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
		if err != nil {
			t.Fatalf("the second start: %v", err)
		}
		defer again.Close()
		if got := profiles(t, again.Deps.Store.R); !reflect.DeepEqual(got, before) {
			t.Errorf("the second start changed the profiles: %d rows, %d before", len(got), len(before))
		}
		if err := similar.Consistent(ctx, again.Deps.Store.R, true); err != nil {
			t.Fatal(err)
		}
	})
}
