package ticket_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// snapshotOf reads key's hand-off snapshot as c, at budget (none for 0).
func snapshotOf(t *testing.T, c *apitest.Client, key string, budget int) (api.Snapshot, []byte) {
	t.Helper()
	q := url.Values{}
	if budget != 0 {
		q.Set("budget", fmt.Sprint(budget))
	}
	r := c.CallQuery("snapshot.get", apitest.P{"key": key}, q, nil).WantStatus(t, http.StatusOK)
	var s api.Snapshot
	if err := json.Unmarshal(r.Body, &s); err != nil {
		t.Fatal(err)
	}
	return s, r.Body
}

// TestSnapshotBudget: snapshot.get answers within its budget, from the
// floor (R61's cap) to 64 KB, 16 KB when none is named, and refuses a
// budget outside that range; what a smaller budget cuts is counted under
// omitted, so each part's rows and count add up to the same at every
// budget; and the snapshot's ticket leaves out who created it and when
// (R174).
func TestSnapshotBudget(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		z := newSizes2a(t, engine, scripts[0])
		fields := body{"stopped_at": z.s.text("A ", 400), "next": []any{z.s.text("1 ", 150), z.s.text("2 ", 150)}}
		z.entryAt(z.impl, "handoff", body{"fields": fields})
		for i := 0; i < 4; i++ {
			z.entryAt(z.impl, "evidence", body{"fields": body{"evidence_key": fmt.Sprintf("%s-%d", strings.Repeat("k", 120), i)}})
			z.entryAt(z.impl, "question", body{"fields": body{"addressee": handle("rev")}})
		}
		for i := 0; i < 20; i++ {
			z.entryAt(z.rev, "finding", body{"fields": body{"severity": "blocker", "at": z.s.text("at ", 200)}})
		}
		for _, b := range []string{"12288", "14335", "65537"} {
			z.impl.CallQuery("snapshot.get", apitest.P{"key": z.key}, url.Values{"budget": {b}}, nil).WantStatus(t, http.StatusBadRequest)
		}
		parts := func(s api.Snapshot) map[string]int {
			return map[string]int{"evidence": len(s.Evidence) + s.Omitted["evidence"], "questions": len(s.Questions) + s.Omitted["questions"],
				"findings": len(s.Findings) + s.Omitted["findings"]}
		}
		var whole map[string]int
		for _, b := range []int{ticket.SnapshotMax, 0, ticket.SnapshotDefault, ticket.SnapshotMin} {
			s, raw := snapshotOf(t, z.impl, z.key, b)
			want := b
			if b == 0 {
				want = ticket.SnapshotDefault
			}
			if s.Budget != want || s.UsedBytes != len(raw) || len(raw) > want {
				t.Errorf("budget %d: the snapshot says budget %d and used_bytes %d, and is %d bytes", want, s.Budget, s.UsedBytes, len(raw))
			}
			tk := rawMembers(t, rawMembers(t, raw)["ticket"])
			for _, m := range []string{"created_by", "created_at"} {
				if _, ok := tk[m]; ok {
					t.Errorf("budget %d: the snapshot's ticket carries %s", want, m)
				}
			}
			cut := s.Omitted["evidence"] + s.Omitted["questions"] + s.Omitted["findings"]
			if whole == nil {
				whole = parts(s)
				if cut != 0 {
					t.Errorf("at %d nothing is cut, but omitted is %v", want, s.Omitted)
				}
				continue
			}
			if got := parts(s); fmt.Sprint(got) != fmt.Sprint(whole) {
				t.Errorf("budget %d: rows and omitted come to %v; at 64 KB, %v", want, got, whole)
			}
			if want == ticket.SnapshotMin && cut == 0 {
				t.Errorf("at the floor nothing is cut: %d bytes", len(raw))
			}
		}
	})
}

// TestViewIsSnapshot: ticket.get?view=current and snapshot.get come from
// one builder (ruling 3): under both budgets, each part the two shapes
// share is the same.
func TestViewIsSnapshot(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		rev := w.Agent("rev-1", "box-b", "reviewer")
		key := w.create(impl, apitest.PA, nil)
		w.appendEntry(impl, key, body{"type": "handoff", "fields": body{"stopped_at": "Half the migration", "next": []any{"Finish it"}}})
		w.appendEntry(impl, key, body{"type": "evidence", "fields": body{"evidence_key": "ci"}, "body": "green"})
		w.appendEntry(impl, key, body{"type": "question", "fields": body{"addressee": "rev-1"}, "body": "Which rule?"})
		w.appendEntry(rev, key, body{"type": "finding", "fields": body{"severity": "major"}, "body": "Rounding is off"})
		w.lead.Call("item.add", apitest.P{"key": key}, body{"text": "Add the migration", "owner": "impl-1"}).WantStatus(t, http.StatusCreated)
		v := w.get(impl, key, query("view", "current"))
		s, _ := snapshotOf(t, impl, key, 0)
		c := v.Current
		for _, p := range []struct {
			name       string
			view, snap any
		}{
			{"summary", c.Summary, s.Summary}, {"last_handoff", c.LastHandoff, s.Handoff}, {"flags", c.Flags, s.Flags},
			{"activity", c.Activity, s.Activity}, {"decisions", c.Decisions, s.Decisions}, {"waits", c.Waits, s.Waits},
			{"items", c.Items, s.Items}, {"evidence", c.LatestEvidence, s.Evidence}, {"questions", c.OpenQuestions, s.Questions},
			{"findings", c.OpenFindings, s.Findings}, {"next_transitions", v.NextTransitions, s.NextTransitions},
			{"ticket", []any{v.Ticket.Key, v.Ticket.Title, v.Ticket.State, v.Ticket.Version, v.Ticket.Changed},
				[]any{s.Ticket.Key, s.Ticket.Title, s.Ticket.State, s.Ticket.Version, s.Ticket.Changed}},
		} {
			if a, b := jsonOf(t, p.view), jsonOf(t, p.snap); a != b {
				t.Errorf("%s: the view has %s; the snapshot %s", p.name, a, b)
			}
		}
		if s.Items == nil || len(s.Items.Items) != 1 || len(s.Evidence) != 1 || len(s.Questions) != 1 || len(s.Findings) != 1 {
			t.Errorf("the snapshot lacks a part: %s", jsonOf(t, s))
		}
		if s.Links != nil {
			t.Errorf("an empty links block is sent: %s", jsonOf(t, s.Links))
		}
	})
}

// TestSnapshotOthersItems (F5; R207, B3-G15; guard snapshot_others_items):
// the live holder's snapshot marks each open item someone else owns, a
// person (an item added with no owner is its adder's), an agent or another
// role, "owned by …"; its own items and its role's carry no mark, and
// nobody else's snapshot marks any.
func TestSnapshotOthersItems(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		rev := w.Agent("rev-1", "box-b", "reviewer")
		key := w.create(w.lead, apitest.PA, nil)
		for _, owner := range []string{"rev-1", "", "impl-1", "role:implementer", "role:reviewer"} {
			b := body{"text": "Step for " + owner}
			if owner != "" {
				b["owner"] = owner
			}
			w.lead.Call("item.add", apitest.P{"key": key}, b).WantStatus(t, http.StatusCreated)
		}
		impl.Call("claim.take", apitest.P{"key": key}, body{}).WantSuccess(t)
		whys := func(c *apitest.Client) map[string]string {
			t.Helper()
			s, _ := snapshotOf(t, c, key, 0)
			out := map[string]string{}
			for _, it := range s.Items.Items {
				out[it.Owner] = it.Why
			}
			return out
		}
		want := map[string]string{"rev-1": "owned by rev-1", "lead": "owned by lead", "impl-1": "", "role:implementer": "", "role:reviewer": "owned by role reviewer"}
		if got := whys(impl); !maps.Equal(got, want) {
			t.Errorf("the holder's snapshot marks %v; want %v", got, want)
		}
		for owner := range want {
			want[owner] = ""
		}
		if got := whys(rev); !maps.Equal(got, want) {
			t.Errorf("another reader's snapshot marks %v; want no marks", got)
		}
	})
}

// TestSnapshotSinceSeq (F6, CM3-G5; guard snapshot_since): snapshot.get
// with since_seq names what changed on the ticket after it, up to its
// as_of_seq: the summary, then the items and waits whose events name the
// ticket, newest first, five ids in all and a count of the rest; another
// ticket's changes are not its. Nothing changed answers changed empty, and
// without since_seq there is no changed.
func TestSnapshotSinceSeq(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.create(w.lead, apitest.PA, nil)
		other := w.create(w.lead, apitest.PA, nil)
		since := func(seq int64) *api.SnapshotChanged {
			t.Helper()
			r := w.lead.CallQuery("snapshot.get", apitest.P{"key": key}, url.Values{"since_seq": {fmt.Sprint(seq)}}, nil).WantStatus(t, http.StatusOK)
			var s api.Snapshot
			if err := json.Unmarshal(r.Body, &s); err != nil {
				t.Fatal(err)
			}
			return s.Changed
		}
		first, _ := snapshotOf(t, w.lead, key, 0)
		if first.Changed != nil {
			t.Fatalf("without since_seq: changed %+v", first.Changed)
		}
		if got := since(first.AsOfSeq); got == nil || got.Summary || got.Count != 0 || len(got.Items)+len(got.Waits)+len(got.Decisions) != 0 {
			t.Fatalf("nothing changed since %d: changed %+v; want it empty", first.AsOfSeq, got)
		}
		var items []string
		for i := range 6 {
			var out api.ItemAddOut
			w.lead.Call("item.add", apitest.P{"key": key}, body{"text": fmt.Sprintf("Step %d", i)}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			items = append(items, out.Item.ID)
		}
		var wait api.WaitAddOut
		w.lead.Call("wait.add", apitest.P{"key": key}, body{"kind": "external", "reason": "CI on the fix.",
			"condition": body{"ref": "9c41e7a", "event": "run.completed", "status": "success"}}).WantStatus(t, http.StatusCreated).JSON(t, &wait)
		w.lead.Call("item.add", apitest.P{"key": other}, body{"text": "Another ticket's step"}).WantStatus(t, http.StatusCreated)
		w.lead.Call("summary.update", apitest.P{"key": key}, body{"expected_version": first.Summary.Version, "goal": "Exports finish."}).WantSuccess(t)

		got := since(first.AsOfSeq)
		want := &api.SnapshotChanged{Summary: true, Waits: []string{wait.Wait.ID}, Items: []string{items[5], items[4], items[3], items[2]}, Count: 2}
		if got == nil || got.Summary != want.Summary || !slices.Equal(got.Waits, want.Waits) || !slices.Equal(got.Items, want.Items) ||
			len(got.Decisions) != 0 || got.Count != want.Count {
			t.Fatalf("changed since %d: %+v; want %+v", first.AsOfSeq, got, want)
		}

		// A decision blocking the ticket is named by its key, read back
		// from the decision event's object id, beside its decision wait.
		// (decision.raised names the tickets it blocks; one it is only
		// about is named when its answer is written there.)
		mid, _ := snapshotOf(t, w.lead, key, 0)
		var dec api.DecisionRaiseOut
		w.lead.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"kind": "technical", "addressee": "lead",
			"question": "With a discount code and a gift card, which applies first?",
			"options": []any{body{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms page"},
				body{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
			"recommendation": body{"option": "A", "reason": "Matches the terms; smallest change."},
			"fields":         body{"blocks": []string{key}}}).WantStatus(t, http.StatusCreated).JSON(t, &dec)
		if got := since(mid.AsOfSeq); got == nil || got.Summary || got.Count != 0 || len(got.Items) != 0 || len(got.Waits) != 1 ||
			!slices.Equal(got.Decisions, []string{dec.Decision.Key}) {
			t.Fatalf("changed since %d: %+v; want one wait and decisions [%s]", mid.AsOfSeq, got, dec.Decision.Key)
		}
	})
}

// TestSnapshotMyItemsFirst: the reader's open items come first in the
// snapshot and the view (F4), its own by handle and by its acting role,
// then the others, each by position; another reader sees its own first.
func TestSnapshotMyItemsFirst(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		rev := w.Agent("rev-1", "box-b", "reviewer")
		key := w.create(impl, apitest.PA, nil)
		for _, it := range [][2]string{{"rev's first", "rev-1"}, {"nobody's", ""}, {"impl's", "impl-1"}, {"the implementer's", "role:implementer"},
			{"rev's second", "rev-1"}} {
			b := body{"text": it[0]}
			if it[1] != "" {
				b["owner"] = it[1]
			}
			w.lead.Call("item.add", apitest.P{"key": key}, b).WantStatus(t, http.StatusCreated)
		}
		texts := func(ci *api.CurrentItems) string {
			var out []string
			for _, b := range ci.Items {
				out = append(out, b.Text)
			}
			return strings.Join(out, ", ")
		}
		for _, r := range []struct {
			who  *apitest.Client
			want string
		}{
			{impl, "impl's, the implementer's, rev's first, nobody's, rev's second"},
			{rev, "rev's first, rev's second, nobody's, impl's, the implementer's"},
		} {
			s, _ := snapshotOf(t, r.who, key, 0)
			if got := texts(s.Items); got != r.want {
				t.Errorf("the snapshot lists %s; want %s", got, r.want)
			}
			if got := texts(w.get(r.who, key, query("view", "current")).Current.Items); got != r.want {
				t.Errorf("the view lists %s; want %s", got, r.want)
			}
		}
	})
}
