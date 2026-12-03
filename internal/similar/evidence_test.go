package similar_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDuplicateRace (similar's): a ticket.update that adds a fingerprint
// marks the ticket's profile with its seq, so a re-score from a ranking
// taken before it scores the fingerprint. Guard profile_seq.
func TestDuplicateRace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		a := x.file(apitest.PA, filing{Title: "Ledger close posts twice", Type: "bug", Goal: "One post per close."})
		ctx, st, ws := context.Background(), x.w.Store(), x.w.WS(apitest.PA)
		in := api.SimilarQuery{Text: "Gift card total wrong at checkout", Error: totalsPanic}
		rows, asOf, err := similar.Rank(ctx, st.R, ws, in)
		if err != nil {
			t.Fatal(err)
		}
		sig, fp := similar.Fingerprint(totalsPanic)
		var g api.TicketGetOut
		x.lead.Call("ticket.get", apitest.P{"key": a}, nil).WantSuccess(t).JSON(t, &g)
		x.lead.Call("ticket.update", apitest.P{"key": a}, map[string]any{"expected_version": g.Ticket.Version,
			"signals": map[string]any{"error": map[string]any{"signature": sig, "fingerprint": fp}}}).WantSuccess(t)
		got, err := similar.Rescore(&core.Cmd{Ctx: ctx, Q: st.R, WS: ws}, in, rows, asOf)
		if err != nil {
			t.Fatal(err)
		}
		fresh, _, err := similar.Rank(ctx, st.R, ws, in)
		if err != nil {
			t.Fatal(err)
		}
		if score(fresh, a) <= score(rows, a) || score(got, a) != score(fresh, a) {
			t.Errorf("Rescore from as_of %d scores %s at %d, Rank after the update at %d, before it at %d; want Rescore at Rank's, above the earlier score",
				asOf, a, score(got, a), score(fresh, a), score(rows, a))
		}
	})
}

// TestEvidenceRows: a finding's at, a hand-off's work paths and head, and
// a commit link become the ticket's signal rows, each sourced from its
// entry or link, and the ticket's profile takes the command's seq after
// entry.append's finding, handoff.write's hand-off and the link; a note
// and a pull-request link add none.
func TestEvidenceRows(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		k := x.file(apitest.PA, filing{Title: "Receipt rounding is off", Type: "bug", Goal: "Receipts round right."})
		id := x.ticketID(k)
		ctx, st, ws := context.Background(), x.w.Store(), x.w.WS(apitest.PA)
		call := func(op string, b map[string]any) {
			t.Helper()
			x.lead.Call(op, apitest.P{"key": k}, b).WantStatus(t, http.StatusCreated)
		}
		marked := func(after string) {
			t.Helper()
			var mark, head int64
			if err := st.R.QueryRowContext(ctx, "SELECT updated_seq FROM ticket_profile WHERE workspace_id = ? AND ticket_id = ?", ws, id).Scan(&mark); err != nil {
				t.Fatal(err)
			}
			if err := st.R.QueryRowContext(ctx, "SELECT MAX(seq) FROM event WHERE workspace_id = ?", ws).Scan(&head); err != nil {
				t.Fatal(err)
			}
			if mark != head {
				t.Errorf("after %s, the profile's updated_seq is %d; want %d, the command's", after, mark, head)
			}
		}
		call("entry.append", map[string]any{"idempotency_key": "ev:finding", "type": "finding", "body": "Rounds half down.",
			"fields": map[string]any{"severity": "major", "at": "shop/receipt/round.go:41:7"}})
		marked("entry.append's finding")
		call("handoff.write", map[string]any{"idempotency_key": "ev:handoff", "stopped_at": "Rounding found.",
			"work": map[string]any{"head": "9C41E7A0", "paths": []string{"./shop/receipt/print.go"}}})
		marked("handoff.write")
		call("entry.append", map[string]any{"idempotency_key": "ev:note", "type": "note", "body": "See shop/receipt/tax.go."})
		call("link.add", map[string]any{"idempotency_key": "ev:commit", "kind": "external", "url": "https://example.com/shop/commit/0b1d2e3f4a5/", "url_kind": "commit"})
		call("link.add", map[string]any{"idempotency_key": "ev:pr", "kind": "external", "url": "https://example.com/shop/pull/12", "url_kind": "pull_request"})
		q, err := st.R.QueryContext(ctx, `SELECT source, kind, value FROM ticket_signal WHERE workspace_id = ? AND ticket_id = ? AND source <> 'field'
			ORDER BY source, kind, value`, ws, id)
		if err != nil {
			t.Fatal(err)
		}
		defer q.Close()
		var got []string
		for q.Next() {
			var s, k, v string
			if err := q.Scan(&s, &k, &v); err != nil {
				t.Fatal(err)
			}
			got = append(got, s+" "+k+" "+v)
		}
		// The finding and the hand-off each source a dir row.
		want := []string{"entry commit 9c41e7a", "entry dir shop/receipt", "entry dir shop/receipt", "entry path shop/receipt/print.go",
			"entry path shop/receipt/round.go", "link commit 0b1d2e3"}
		if !slices.Equal(got, want) {
			t.Errorf("signal rows %q; want %q", got, want)
		}
		var mark, commit int64
		if err := st.R.QueryRowContext(ctx, "SELECT updated_seq FROM ticket_profile WHERE workspace_id = ? AND ticket_id = ?", ws, id).Scan(&mark); err != nil {
			t.Fatal(err)
		}
		if err := st.R.QueryRowContext(ctx, "SELECT created_seq FROM link WHERE workspace_id = ? AND url_kind = 'commit'", ws).Scan(&commit); err != nil {
			t.Fatal(err)
		}
		if mark != commit {
			t.Errorf("the profile's updated_seq is %d; want %d, the commit link's, the last write of its rows", mark, commit)
		}
	})
}

// score is a ranking's score for key, 0 when it is not listed.
func score(rows []api.SimilarRow, key string) int {
	for _, r := range rows {
		if r.Key == key {
			return r.Score
		}
	}
	return 0
}
