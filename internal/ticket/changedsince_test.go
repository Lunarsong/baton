package ticket_test

import (
	"net/http"
	"reflect"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestChangedSinceTime (slice 3 plan, ruling 11): changed_since takes an
// RFC 3339 time, resolved under the server's time to the first sequence
// number at or after it and echoed as resolved_seq; the list holds the
// tickets changed at or after it, one changed at that very time among them
// (changed_since_time), and every page of it resolves alike. With no change
// since, the list is empty and resolved_seq is the next sequence number. A
// time after the server's is refused (changed_since_future), as are a time
// that is not RFC 3339 and changed_since beside changed_since_seq.
func TestChangedSinceTime(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		before := w.create(w.lead, apitest.PA, nil)
		w.Clock.Advance(time.Minute)
		at := w.Clock.NowMs()
		atKey := w.create(w.lead, apitest.PA, nil)
		w.Clock.Advance(time.Minute)
		later := w.create(w.lead, apitest.PA, nil)
		since := func(ms int64) string { return time.UnixMilli(ms).UTC().Format(time.RFC3339Nano) }
		list := func(kv ...string) (out api.TicketListOut) {
			t.Helper()
			w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, query(kv...), nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out
		}
		seqs := map[string]int64{}
		for _, r := range list().Tickets {
			seqs[r.Key] = r.UpdatedSeq
		}

		out := list("changed_since", since(at))
		var keys []string
		for _, r := range out.Tickets {
			keys = append(keys, r.Key)
		}
		if !reflect.DeepEqual(keys, []string{atKey, later}) {
			t.Errorf("changed_since at %s's time lists %v, want %v", atKey, keys, []string{atKey, later})
		}
		if out.ResolvedSeq <= seqs[before] || out.ResolvedSeq > seqs[atKey] {
			t.Errorf("resolved_seq %d, want after %s's %d and at most %s's %d", out.ResolvedSeq, before, seqs[before], atKey, seqs[atKey])
		}

		p1 := list("changed_since", since(at), "limit", "1")
		p2 := list("changed_since", since(at), "limit", "1", "cursor", p1.NextCursor)
		if len(p2.Tickets) != 1 || p2.Tickets[0].Key != later || p2.ResolvedSeq != out.ResolvedSeq || p2.AsOfSeq != p1.AsOfSeq {
			t.Errorf("second page: %+v, resolved_seq %d (first %d)", p2.Tickets, p2.ResolvedSeq, out.ResolvedSeq)
		}
		w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, query("changed_since", since(at-1), "cursor", p1.NextCursor), nil).
			WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)

		w.Clock.Advance(time.Minute)
		if none := list("changed_since", since(w.Clock.NowMs())); len(none.Tickets) != 0 || none.ResolvedSeq != none.AsOfSeq+1 {
			t.Errorf("no change since: %d rows, resolved_seq %d, as_of_seq %d", len(none.Tickets), none.ResolvedSeq, none.AsOfSeq)
		}

		for what, q := range map[string][]string{
			"a time after the server's": {"changed_since", since(w.Clock.NowMs() + 60*1000)},
			"not RFC 3339":              {"changed_since", "yesterday"},
			"beside changed_since_seq":  {"changed_since", since(at), "changed_since_seq", "1"},
		} {
			p := w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, query(q...), nil).
				WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
			if p.Detail == "" && len(p.Violations) == 0 {
				t.Errorf("%s: a refusal that names nothing", what)
			}
		}
	})
}
