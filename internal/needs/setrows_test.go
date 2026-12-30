package needs_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/entry"
	needspkg "baton/internal/needs"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRowsKeepTheirOwn: what is read for a set of rows goes to the row it is
// of. A person's rows over two workspaces hold each question's own waits,
// each Not moved row's own ticket and state, and each review's own cost,
// which names the lowest number it blocks, whatever order the waits came in.
// Two questions a person asks no one on one ticket both wait on its assignee, and one a
// person asked themself shows no newest entry of theirs.
func TestRowsKeepTheirOwn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		waits := func(key, kind, target string) string {
			t.Helper()
			var out api.WaitAddOut
			w.impl.Call("wait.add", apitest.P{"key": key}, body{"idempotency_key": w.key("wait"), "kind": kind, "target": target}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Wait.ID
		}
		var questions, unaddressed, left, reviews []string
		for i, ws := range []string{apitest.PA, apitest.PB} {
			w.ReviewByOther(t, ws)
			for range i { // PB's numbers are not PA's
				w.ticket(ws, "Receipt font")
			}
			asked, first, second := w.ticket(ws, "Gift card totals"), w.ticket(ws, "Refund rows"), w.ticket(ws, "Coupon codes")
			q := w.ask(w.impl, asked, apitest.LeadHandle)
			on := []string{waits(second, "question", q)}
			on = slices.Insert(on, 0, waits(first, "question", q))
			questions = append(questions, fmt.Sprint(asked, " ", on))

			assigned := w.ticket(ws, "Card balance")
			w.exec("INSERT INTO ticket_assignee (workspace_id, ticket_id, actor_id) SELECT workspace_id, id, ? FROM ticket WHERE workspace_id = ? AND number = ?",
				w.ActorID("pat"), w.WS(ws), numberIn(t, assigned))
			for _, q := range []string{w.ask(w.lead, assigned, ""), w.ask(w.lead, assigned, ""), w.ask(w.pat, asked, "pat")} {
				unaddressed = append(unaddressed, q+" <nil>")
			}
			w.pat.Call("entry.append", apitest.P{"key": asked}, body{"idempotency_key": w.key("note"), "type": "note", "body": "The receipt's."}).WantStatus(t, http.StatusCreated)

			stood := w.ticket(ws, "Tax lines")
			w.move(w.lead, stood, "ready", nil)
			w.impl.Call("claim.take", apitest.P{"key": stood}, body{}).WantSuccess(t)
			w.impl.Call("entry.append", apitest.P{"key": stood}, body{"idempotency_key": w.key("note"), "type": "note", "body": "Refunds are rows with a negative total."}).
				WantStatus(t, http.StatusCreated)
			w.impl.Call("claim.release", apitest.P{"key": stood}, body{}).WantSuccess(t)
			left = append(left, stood+" ready: impl-1 worked on this but hasn't moved it out of Ready")

			review, free := w.ticket(ws, "Rounding"), w.ticket(ws, "Till colours")
			for _, key := range []string{review, free} {
				w.exec("INSERT INTO ticket_assignee (workspace_id, ticket_id, actor_id) SELECT workspace_id, id, ? FROM ticket WHERE workspace_id = ? AND number = ?",
					w.ActorID("pat"), w.WS(ws), numberIn(t, key))
				w.exec("UPDATE ticket SET state = 'in-review' WHERE workspace_id = ? AND number = ?", w.WS(ws), numberIn(t, key))
			}
			waits(second, "ticket", review)
			waits(asked, "ticket", review)
			waits(first, "ticket", review)
			reviews = append(reviews, review+" blocks "+asked+" and 2 more", free+" ")
		}

		var got []string
		for _, r := range section(t, needs(t, w.lead, nil), api.SectionAnswer).Rows {
			got = append(got, fmt.Sprint(r.Ticket, " ", r.Waits))
		}
		if !slices.Equal(got, questions) {
			t.Errorf("Answer lists %q, want %q", got, questions)
		}
		got = nil
		for _, r := range section(t, needs(t, w.pat, url.Values{"section": {api.SectionAnswer}}), api.SectionAnswer).Rows {
			got = append(got, fmt.Sprint(r.Object, " ", r.Latest))
		}
		slices.Sort(got)
		if slices.Sort(unaddressed); !slices.Equal(got, unaddressed) {
			t.Errorf("pat's Answer lists %q, want %q", got, unaddressed)
		}
		got = nil
		for _, r := range section(t, needs(t, w.pat, nil), api.SectionReview).Rows {
			got = append(got, r.Ticket+" "+r.Cost)
		}
		slices.Sort(got)
		if slices.Sort(reviews); !slices.Equal(got, reviews) {
			t.Errorf("Review lists %q, want %q", got, reviews)
		}
		w.Advance(25 * time.Hour)
		got = nil
		for _, r := range section(t, needs(t, w.lead, url.Values{"section": {api.SectionCheck}}), api.SectionCheck).Checks {
			if r.Source == api.CheckBehind {
				got = append(got, r.Ticket+" "+r.State+": "+r.What)
			}
		}
		if !slices.Equal(got, left) {
			t.Errorf("Check lists %q, want %q", got, left)
		}
	})
}

// TestActsOfEachWorkspace: a workspace's marked events are its own newest
// coordScan, newest first, whether an answer's or another act's, and one
// workspace's past, longer than another's whole stream, leaves out none of
// the other's.
func TestActsOfEachWorkspace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		since := w.Clock.NowMs() + 3*store.SeqMargin
		by := w.ActorID("coord-1")
		want := map[int64][]int64{}
		mark := func(ws, typ string, n int) {
			ticket, seq := w.WS(ws), headSeq(t, w, ws)+1
			w.exec(`INSERT INTO event (workspace_id, seq, at, actor_id, actor_kind, actor, type, object_type, object_id, version_after, payload, payload_hash, prev_hash, hash)
				VALUES (?, ?, ?, ?, 'agent', '{"handle":"coord-1"}', ?, 'entry', ?, 1, '{"as_coordinator":true}', '', '', '')`, ticket, seq, since+int64(n), by, typ, fmt.Sprintf("n_mark_%d_%d", ticket, seq))
			if typ == "entry.appended" {
				w.exec(`INSERT INTO entry (id, workspace_id, ticket_id, type, state, created_seq, author_id, author_kind, created_at, created_by, updated_at, updated_by)
					SELECT ?, workspace_id, id, 'answer', 'current', ?, ?, 'agent', ?, ?, ?, ? FROM ticket WHERE workspace_id = ? AND number = 1`,
					fmt.Sprintf("n_mark_%d_%d", ticket, seq), seq, by, since+int64(n), by, since+int64(n), by, ticket)
			}
			w.exec("UPDATE workspace SET event_seq = ? WHERE id = ?", seq, ticket)
			want[ticket] = append([]int64{seq}, want[ticket]...)
		}
		w.ticket(apitest.PA, "Gift card totals")
		w.ticket(apitest.PB, "Refund rows")
		for range 40 {
			w.event(apitest.PA, "entry.appended", "entry", "n_past", since-2*store.SeqMargin, body{})
		}
		for n := range needspkg.CoordScan + 40 {
			mark(apitest.PA, []string{"entry.appended", "entry.state_set"}[n%2], n)
		}
		for n := range 4 {
			mark(apitest.PB, []string{"entry.appended", "entry.state_set"}[n%2], n)
		}
		pa, pb := w.WS(apitest.PA), w.WS(apitest.PB)
		want[pa] = want[pa][:needspkg.CoordScan]
		got, err := needspkg.ActSeqs(context.Background(), w.Store().R, []int64{pa, pb}, since)
		if err != nil {
			t.Fatal(err)
		}
		for _, ws := range []int64{pa, pb} {
			if !slices.Equal(got[ws], want[ws]) {
				t.Errorf("workspace %d's acts are of the events %v, want %v", ws, got[ws], want[ws])
			}
		}
	})
}

// TestActingRoleOfEachWorkspace: a session that acts in one role in one
// workspace and in another elsewhere answers each workspace's questions to
// the role it acts in there alone.
func TestActingRoleOfEachWorkspace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		p := api.Party{Kind: "actor", Actor: w.ActorID("impl-1"), Handle: "impl-1", Acting: map[int64]string{w.WS(apitest.PA): "implementer", w.WS(apitest.PB): "reviewer"}}
		w.exec(`UPDATE membership SET role_labels = '["implementer","reviewer"]' WHERE actor_id = ?`, p.Actor)
		var want []string
		for _, x := range []struct{ ws, acts, not string }{{apitest.PA, "implementer", "reviewer"}, {apitest.PB, "reviewer", "implementer"}} {
			p.Workspaces = append(p.Workspaces, w.WS(x.ws))
			key := w.ticket(x.ws, "Gift card totals")
			want = append(want, w.ask(w.lead, key, "role:"+x.acts))
			w.ask(w.lead, key, "role:"+x.not)
		}
		rows, err := entry.Owed(context.Background(), w.Store().R, p, api.OwedDirBy, api.OwedCursor{}, 0)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, r := range rows {
			got = append(got, r.Object)
		}
		slices.Sort(got)
		if slices.Sort(want); !slices.Equal(got, want) {
			t.Errorf("impl-1 owes an answer to %v, want %v", got, want)
		}
	})
}

func numberIn(t *testing.T, key string) (n int64) {
	t.Helper()
	if _, err := fmt.Sscanf(key[len(apitest.PA):], "-%d", &n); err != nil {
		t.Fatal(err)
	}
	return n
}
