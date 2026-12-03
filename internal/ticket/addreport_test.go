package ticket_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestAddReport (find-step plan, section 4; R432, R434): an agent's
// ticket.create with duplicate_of files no ticket. The report becomes a
// note on the open ticket named, its signals rows of that ticket sourced
// from the note, the ticket's version untouched, and ticket.report_added
// carries the ticket and the note. A done or closed ticket takes no
// report, and a merged one's refusal names the ticket it went into.
// Guards dup_add_report and add_report_open_only.
func TestAddReport(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		holder := w.Agent("impl-2", "box-b", "implementer")
		w.Human("pat", apitest.Member, apitest.PA)
		tb := findBody("Gift card total wrong after a discount code",
			"A gift card applied after a discount code leaves the order total wrong.", sigTotals, testTotals)
		tb["assignees"] = []any{"pat"}
		target := w.create(w.lead, apitest.PA, tb)
		holder.Call("claim.take", apitest.P{"key": target}, body{}).WantSuccess(t)
		version := w.version(target)
		ctx, ws, id := context.Background(), w.WS(apitest.PA), w.ticketID(target)
		tickets := func() (n int) {
			if err := w.Store().R.QueryRowContext(ctx, "SELECT COUNT(*) FROM ticket WHERE workspace_id = ?", ws).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		filed := tickets()
		b := findBody("Checkout sum off once a voucher follows a promo", "Vouchers redeemed after promotions keep the sum right.",
			sigTotals, testTotals, "checkout/vouchers.go")
		b["duplicate_of"] = target
		var out api.TicketCreateOut
		fileAs(impl, "PA:report:open", b).WantStatus(t, http.StatusCreated).JSON(t, &out)
		if n := tickets() - filed; out.AddedTo != target || out.Ticket != (api.TicketRef{Key: target, Version: version}) || n != 0 {
			t.Fatalf("the reply is %+v, %d tickets filed; want ticket and added_to %s at version %d, none filed (R446)", out, n, target, version)
		}
		if v := w.version(target); v != version {
			t.Errorf("%s is at version %d after the report; want %d, untouched", target, v, version)
		}
		ev := w.lastEventOf(target, "ticket.report_added")
		entryID, _ := ev.Payload["entry"].(string)
		if ev.Payload["to"] != target || !strings.HasPrefix(entryID, "e_") || len(ev.Payload) != 2 {
			t.Fatalf("ticket.report_added carries %v; want exactly to %s and the note's entry", ev.Payload, target)
		}
		// ticket.report_added reaches the target's assignee and holder, as
		// the note's entry.appended does (R446).
		for _, e := range []event{ev, w.objectEvents(apitest.PA, entryID)[0]} {
			heard := map[string]bool{}
			rows, err := w.Store().R.QueryContext(ctx, "SELECT party FROM event_audience WHERE workspace_id = ? AND seq = ?", ws, e.Seq)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var p string
				if err := rows.Scan(&p); err != nil {
					t.Fatal(err)
				}
				heard[p] = true
			}
			if err := rows.Close(); err != nil {
				t.Fatal(err)
			}
			if !heard["actor:"+w.ActorID("pat")] || !heard["actor:"+w.ActorID("impl-2")] {
				t.Errorf("%s at %d is addressed to %v; want the assignee pat and the holder impl-2 among them", e.Type, e.Seq, heard)
			}
		}
		var typ, text, on string
		if err := w.Store().R.QueryRowContext(ctx, "SELECT type, body, ticket_id FROM entry WHERE workspace_id = ? AND id = ?",
			ws, entryID).Scan(&typ, &text, &on); err != nil {
			t.Fatal(err)
		}
		if typ != api.EntryNote || on != id || !strings.Contains(text, "Checkout sum off once a voucher follows a promo") ||
			!strings.Contains(text, "Vouchers redeemed after promotions") {
			t.Errorf("the report is a %s on %s: %q; want a note on %s with the report's title and goal", typ, on, text, target)
		}
		var n int
		if err := w.Store().R.QueryRowContext(ctx, `SELECT COUNT(*) FROM ticket_signal WHERE workspace_id = ? AND ticket_id = ?
			AND source = ? AND source_id = ? AND value = ?`, ws, id, api.SignalFromEntry, entryID, "checkout/vouchers.go").Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("%s has %d signal rows of the report's path sourced from the note; want 1", target, n)
		}

		closed := w.create(w.lead, apitest.PA, findBody("Export of orders drops the refunds", "Refunds are exported with their orders.",
			sigExport, testExport))
		w.move(w.lead, closed, "wont-fix", body{"fields": body{"wont_fix_reason": "Superseded"}})
		c := findBody("Order export leaves out refunded lines", "Refunded lines appear in the export.", sigExport, testExport)
		c["duplicate_of"] = closed
		p := fileAs(impl, "PA:report:closed", c).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDuplicateOfClosed)
		if p.Field != "duplicate_of" || !strings.Contains(p.Fix, "relates_to") || !strings.Contains(p.Detail, closed) {
			t.Errorf("a report to closed %s: field %q, %q, fix %q; want duplicate_of, naming it, the fix relates_to", closed, p.Field, p.Detail, p.Fix)
		}

		dup := w.create(w.lead, apitest.PA, findBody("Gift card total off when a promo code comes first",
			"Totals are right whatever order the codes come in.", sigTotals, testTotals))
		w.lead.Call("ticket.mark_duplicate", apitest.P{"key": dup}, body{"idempotency_key": "PA:report:merge", "expected_version": w.version(dup),
			"of": target, "reason": "Same failure as " + target}).WantSuccess(t)
		m := findBody("Totals drift after stacking a voucher on a promo", "Stacked codes keep the total right.", sigTotals, testTotals)
		m["duplicate_of"] = dup
		p = fileAs(impl, "PA:report:merged", m).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDuplicateOfClosed)
		if !strings.Contains(p.Detail, target) || !strings.Contains(p.Fix, "duplicate_of "+target) {
			t.Errorf("a report to merged %s: %q, fix %q; want both naming %s, the ticket it went into", dup, p.Detail, p.Fix, target)
		}
	})
}

// TestRelatesToLinks (find-step plan, section 4; R434): ticket.create's
// relates_to files the ticket and links it relates-to each ticket named,
// through link's add, each recorded as link.added after ticket.created.
func TestRelatesToLinks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		a := w.create(w.lead, apitest.PA, findBody("Gift card total wrong after a discount code",
			"A gift card applied after a discount code leaves the order total wrong.", sigTotals, testTotals))
		b := w.create(w.lead, apitest.PA, findBody("Receipt footer prints the old store address",
			"Printed receipts name the store's current address.", "", ""))
		nb := findBody("Checkout sum off once a voucher follows a promo", "Vouchers redeemed after promotions keep the sum right.",
			sigTotals, testTotals)
		nb["relates_to"] = []any{a, b}
		var out api.TicketCreateOut
		fileAs(impl, "PA:relates", nb).WantStatus(t, http.StatusCreated).JSON(t, &out)
		rows, err := w.Store().R.QueryContext(context.Background(), `SELECT t.number, l.created_seq FROM link l
			JOIN ticket t ON t.workspace_id = l.workspace_id AND t.id = l.target_ticket_id
			WHERE l.workspace_id = ? AND l.ticket_id = ? AND l.kind = ? AND l.removed_at IS NULL ORDER BY t.number`,
			w.WS(apitest.PA), w.ticketID(out.Ticket.Key), api.LinkRelatesTo)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var got []string
		for rows.Next() {
			var n, seq int64
			if err := rows.Scan(&n, &seq); err != nil {
				t.Fatal(err)
			}
			got = append(got, apitest.PA+"-"+itoa(n))
			if seq <= out.EventSeq {
				t.Errorf("the link to %s-%d was added at seq %d, not after ticket.created's %d", apitest.PA, n, seq, out.EventSeq)
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if strings.Join(got, ",") != a+","+b {
			t.Errorf("%s relates to %v; want [%s %s]", out.Ticket.Key, got, a, b)
		}
	})
}
