package entry_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/entry"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// waitOn adds a wait to key as c and returns its id.
func (w *world) waitOn(c *apitest.Client, key string, b body) string {
	w.t.Helper()
	b["idempotency_key"] = w.key(key + ":wait")
	var out api.WaitAddOut
	c.Call("wait.add", apitest.P{"key": key}, b).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Wait.ID
}

// waitNow reads a wait.
func (w *world) waitNow(key, id string) api.WaitView {
	w.t.Helper()
	var out api.WaitGetOut
	w.lead.Call("wait.get", apitest.P{"key": key, "id": id}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.Wait
}

// TestEntrySatisfiesWaits (BAT-49): satisfies closes each wait it names in
// the entry's own command, with no version, and lists them within the reply's budget: one on the writer and one on a
// role it acts as, by either party, and an external one by a person. Each
// records wait.closed, addressed to whoever waited, as wait.close does, and
// wait.get and the waiter's news name the entry. A repeated id counts once.
// Guards: entry_satisfies, entry_satisfies_fit.
func TestEntrySatisfiesWaits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl, rev := w.Agent("impl-1", "box-a", "implementer"), w.Agent("rev-1", "box-b", "reviewer")
		key := w.ticket(impl, apitest.PA)
		onRev := w.waitOn(impl, key, body{"kind": "actor", "target": "rev-1", "reason": "Send the sample"})
		onRole := w.waitOn(impl, key, body{"kind": "role", "target": "reviewer"})
		left := w.waitOn(impl, key, body{"kind": "actor", "target": "lead"})

		var out api.EntryAppendOut
		w.try(rev, key, body{"type": "evidence", "body": "The sample: 50 orders, all paid.", "fields": body{"evidence_key": "sample"}, "satisfies": []string{onRev, onRole, onRev}}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		if out.Waits == nil || out.Waits.Count != 2 || len(out.Waits.IDs) == 0 || !slices.Equal(out.Waits.IDs, []string{onRev, onRole}[:len(out.Waits.IDs)]) || len(out.Warnings) != 0 {
			t.Errorf("the reply: waits %+v, warnings %+v; want both closed, once each, and no warning", out.Waits, out.Warnings)
		}
		for _, id := range []string{onRev, onRole} {
			v := w.waitNow(key, id)
			if v.State != "satisfied" || v.Entry != out.Entry.ID || v.Closed == nil || v.Closed.By.Handle != "rev-1" ||
				v.SatisfiedBySeq != v.Closed.Seq || v.Closed.Seq <= out.EventSeq {
				t.Errorf("wait %s after its result: %+v, closed %+v; want closed by rev-1 with %s", id, v, v.Closed, out.Entry.ID)
			}
		}
		if v := w.waitNow(key, left); v.State != "open" {
			t.Errorf("the wait on lead, not named: %s; want open", v.State)
		}
		var page api.EventListOut
		impl.CallQuery("event.list", nil, url.Values{"after": {"PA:0"}, "addressed_to": {"me"}, "types": {"wait.closed"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &page)
		if len(page.Events) != 2 {
			t.Errorf("wait.closed events addressed to impl-1, who waited: %d; want 2", len(page.Events))
		}
		news := impl.CallQuery("needs.get", nil, url.Values{"since": {api.SinceSession}}, nil).WantStatus(t, http.StatusOK)
		if want := "your wait on rev-1 was closed with entry " + out.Entry.ID; !strings.Contains(string(news.Body), want) {
			t.Errorf("impl-1's news: %s\nwant %q", news.Body, want)
		}

		// The party it is owed to closes its own; a person an external one,
		// and one on them.
		mine := w.waitOn(impl, key, body{"kind": "actor", "target": "rev-1"})
		w.try(impl, key, body{"type": "note", "body": "Found the sample in the archive.", "satisfies": []string{mine}}).WantStatus(t, http.StatusCreated)
		ext := w.waitOn(impl, key, body{"kind": "external", "condition": body{"ref": "9c41e7a", "event": "run.completed"}})
		w.try(w.lead, key, body{"type": "note", "body": "The run is green.", "satisfies": []string{ext, left}}).WantStatus(t, http.StatusCreated)
		for _, id := range []string{mine, ext, left} {
			if v := w.waitNow(key, id); v.State != "satisfied" || v.Entry == "" {
				t.Errorf("wait %s: %s, entry %q; want satisfied with its entry", id, v.State, v.Entry)
			}
		}

		// Many at once: the reply keeps to its budget, with their count.
		var many []string
		for _, ref := range []string{"a1", "b2", "c3", "d4", "e5", "f6"} {
			many = append(many, w.waitOn(impl, key, body{"kind": "external", "condition": body{"ref": ref, "event": "run.completed"}}))
		}
		r := w.try(w.lead, key, body{"type": "note", "body": "All six runs are green.", "satisfies": many}).WantStatus(t, http.StatusCreated)
		var six api.EntryAppendOut
		if r.JSON(t, &six); len(r.Body) > entry.AckBudget || six.Waits == nil || six.Waits.Count != 6 || len(six.Waits.IDs) == 0 {
			t.Errorf("the reply to six: %d bytes, %s; want at most %d, a count of 6 and an id", len(r.Body), r.Body, entry.AckBudget)
		}
		w.Check(t)
	})
}

// TestEntrySatisfiesRefused (BAT-49): satisfies is refused as wait.close
// refuses: anyone but a party (403 not_wait_party, naming who can), an
// agent on an external wait, a kind that closes itself (422
// reserved_wait_kind, saying what closes it) and a wait closed already; and
// an id of another ticket (422 invalid_reference). Nothing is stored.
// Guards: wait_party, reserved_wait_kind, entry_satisfies_unknown.
func TestEntrySatisfiesRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl, rev, other := w.Agent("impl-1", "box-a", "implementer"), w.Agent("rev-1", "box-b", "reviewer"), w.Agent("impl-2", "box-c", "implementer")
		key, elsewhere := w.ticket(impl, apitest.PA), w.ticket(impl, apitest.PA)
		onRev := w.waitOn(impl, key, body{"kind": "actor", "target": "rev-1"})
		onRole := w.waitOn(impl, key, body{"kind": "role", "target": "reviewer"})
		ext := w.waitOn(impl, key, body{"kind": "external", "condition": body{"ref": "9c41e7a", "event": "run.completed"}})
		onTicket := w.waitOn(impl, key, body{"kind": "ticket", "target": elsewhere})
		away := w.waitOn(impl, elsewhere, body{"kind": "actor", "target": "rev-1"})
		over := w.waitOn(impl, key, body{"kind": "actor", "target": "impl-2"})
		w.try(other, key, body{"type": "note", "body": "Done.", "satisfies": []string{over}}).WantStatus(t, http.StatusCreated)
		before := w.list(w.lead, key, query("state", "all")).Total

		send := func(c *apitest.Client, ids ...string) *apitest.Response {
			t.Helper()
			return w.try(c, key, body{"type": "note", "body": "The result.", "satisfies": ids})
		}
		p := send(other, onRev).WantProblem(t, http.StatusForbidden, problem.CodeNotWaitParty)
		if p.WhoCan == nil || !slices.Contains(p.WhoCan.Actors, "rev-1") || !slices.Contains(p.WhoCan.Actors, "impl-1") {
			t.Errorf("who_can %+v; want rev-1 and impl-1", p.WhoCan)
		}
		send(other, onRole).WantProblem(t, http.StatusForbidden, problem.CodeNotWaitParty)
		send(rev, onRev, ext).WantProblem(t, http.StatusForbidden, problem.CodeNotWaitParty)
		p = send(rev, onRev, onTicket).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReservedWaitKind)
		if want := "Wait " + onTicket + " closes itself: it closes when " + elsewhere + " is done or closed."; p.Detail != want || p.Field != "satisfies" {
			t.Errorf("a ticket wait: %q on %q; want %q on satisfies", p.Detail, p.Field, want)
		}
		p = send(other, over).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if !strings.Contains(p.Detail, "is satisfied already") {
			t.Errorf("a closed wait: %q", p.Detail)
		}
		p = send(rev, away).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if !strings.Contains(p.Detail, "satisfies names "+away+", which is no wait of "+key) {
			t.Errorf("another ticket's wait: %q", p.Detail)
		}
		if n := w.list(w.lead, key, query("state", "all")).Total; n != before {
			t.Errorf("%d entries after the refusals; want %d", n, before)
		}
		for _, id := range []string{onRev, onRole, ext, onTicket} {
			if v := w.waitNow(key, id); v.State != "open" {
				t.Errorf("wait %s after the refusals: %s; want open", id, v.State)
			}
		}
		w.Check(t)
	})
}

// TestEntrySatisfiesByCoordinator (BAT-49, BAT-D46): a coordinator's entry
// closes an external wait only while the close_external power is on, as
// wait.close does. The close is the act for people: its wait.closed carries
// as_coordinator, and neither the entry nor a wait on the coordinator
// itself, closed beside it, does.
func TestEntrySatisfiesByCoordinator(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		coord := w.Agent("lead-coord", "box-k", "coordinator", apitest.WithScopes("read", "write"))
		power := func(on bool) {
			t.Helper()
			var got api.ConfigGetOut
			w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			got.Config.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"}, Powers: map[string]bool{workflow.PowerCloseExternal: on}}
			w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": got.Config}).WantStatus(t, http.StatusOK)
		}
		marked := func(typ, object string) bool {
			t.Helper()
			var p string
			if err := w.Store().R.QueryRowContext(context.Background(), "SELECT payload FROM event WHERE workspace_id = ? AND type = ? AND object_id = ?",
				w.WS(apitest.PA), typ, object).Scan(&p); err != nil {
				t.Fatal(err)
			}
			return strings.Contains(p, `"as_coordinator":true`)
		}
		key := w.ticket(impl, apitest.PA)
		ext := w.waitOn(impl, key, body{"kind": "external", "condition": body{"ref": "9c41e7a", "event": "run.completed"}})
		own := w.waitOn(impl, key, body{"kind": "actor", "target": "lead-coord"})
		result := func() *apitest.Response {
			return w.try(coord, key, body{"type": "note", "body": "The run is green.", "satisfies": []string{ext, own}})
		}
		power(false)
		result().WantProblem(t, http.StatusForbidden, problem.CodeNotWaitParty)
		if v := w.waitNow(key, own); v.State != "open" {
			t.Errorf("the coordinator's own wait after the refusal: %s; want open", v.State)
		}
		power(true)
		var out api.EntryAppendOut
		result().WantStatus(t, http.StatusCreated).JSON(t, &out)
		if out.Waits == nil || out.Waits.Count != 2 {
			t.Errorf("the reply's waits: %+v; want both", out.Waits)
		}
		if e, x, o := marked("entry.appended", out.Entry.ID), marked("wait.closed", ext), marked("wait.closed", own); e || !x || o {
			t.Errorf("as_coordinator on the note %v, the external wait's close %v, its own wait's %v; want the external one's alone", e, x, o)
		}
		w.Check(t)
	})
}

// TestEntrySatisfiesReplay (BAT-49): the same entry sent again under its
// key answers as it did the first time, though the wait it names is closed
// by then, and closes nothing twice.
func TestEntrySatisfiesReplay(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl, rev := w.Agent("impl-1", "box-a", "implementer"), w.Agent("rev-1", "box-b", "reviewer")
		key := w.ticket(impl, apitest.PA)
		id := w.waitOn(impl, key, body{"kind": "actor", "target": "rev-1"})
		b := body{"type": "note", "body": "Here it is.", "satisfies": []string{id}, "idempotency_key": key + ":result:" + id}
		var first, again api.EntryAppendOut
		w.try(rev, key, b).WantStatus(t, http.StatusCreated).JSON(t, &first)
		v := w.waitNow(key, id)
		w.try(rev, key, b).JSON(t, &again)
		if again.Entry.ID != first.Entry.ID || again.Waits == nil || !slices.Equal(again.Waits.IDs, []string{id}) {
			t.Errorf("sent again: %+v, waits %+v; want the first reply, %s", again.Entry, again.Waits, first.Entry.ID)
		}
		if g := w.waitNow(key, id); g.Version != v.Version || g.Entry != first.Entry.ID {
			t.Errorf("the wait after it: version %d, entry %s; want %d, %s", g.Version, g.Entry, v.Version, first.Entry.ID)
		}
		w.Check(t)
	})
}

// closeCall is a wait.close the wait_open warning gives.
var closeCall = regexp.MustCompile(`baton call wait\.close key=(\S+) id=(\S+) --body '([^']*)'`)

// TestWaitOpenWarning (BAT-49): an agent's entry on a ticket that waits on
// it, or on the role it acts as, sent without satisfies, is kept, closes
// nothing and carries wait_open: the waits' ids and reasons, the satisfies
// to send with a result, and the calls that close them now, which work as
// given. It is the entry's one warning: a reply to whoever waits is not
// work on an unclaimed ticket. None for a person, for the one who waits,
// for anyone else, and once satisfies is sent. Guards: wait_open_warning,
// awaited_replies.
func TestWaitOpenWarning(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl, rev, other := w.Agent("impl-1", "box-a", "implementer"), w.Agent("rev-1", "box-b", "reviewer"), w.Agent("impl-2", "box-c", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		onRev := w.waitOn(impl, key, body{"kind": "actor", "target": "rev-1", "reason": "Send the\nsample"})
		w.waitOn(impl, key, body{"kind": "actor", "target": "lead"})
		open := func(o api.EntryAppendOut) []problem.Violation {
			return slices.DeleteFunc(slices.Clone(o.Warnings), func(v problem.Violation) bool { return v.Code != "wait_open" })
		}

		out := w.noteOut(rev, key, "Not yet: the export is still running.")
		if len(out.Warnings) != 1 || len(open(out)) != 1 {
			t.Fatalf("rev-1's note: warnings %+v; want wait_open alone", out.Warnings)
		}
		v := out.Warnings[0]
		for _, want := range []string{key + " still has a wait open on you", onRev + `, for impl-1: "Send the sample"`, `"satisfies":["` + onRev + `"]`} {
			if v.Field != "satisfies" || !strings.Contains(v.Detail, want) {
				t.Errorf("wait_open on %q: %q; want it to hold %q", v.Field, v.Detail, want)
			}
		}
		if g := w.waitNow(key, onRev); g.State != "open" {
			t.Errorf("the wait after a note: %s; want open", g.State)
		}

		// A role's wait beside it: two, each with its call.
		onRole := w.waitOn(impl, key, body{"kind": "role", "target": "reviewer"})
		out = w.noteOut(rev, key, "The sample is up.")
		if len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0].Detail, "still has 2 waits open on you") ||
			!strings.Contains(out.Warnings[0].Detail, onRole+", on role reviewer, which you act as, for impl-1") {
			t.Fatalf("rev-1's note with two waits: %+v", out.Warnings)
		}
		calls := closeCall.FindAllStringSubmatch(out.Warnings[0].Detail, -1)
		if len(calls) != 2 {
			t.Fatalf("%d wait.close calls in %q; want 2", len(calls), out.Warnings[0].Detail)
		}
		for _, name := range []struct {
			who string
			c   *apitest.Client
		}{{"the one who waits", impl}, {"another agent", other}, {"a person waited on", w.lead}} {
			if o := w.noteOut(name.c, key, "Thanks."); len(open(o)) != 0 {
				t.Errorf("%s's note: warnings %+v; want no wait_open", name.who, o.Warnings)
			}
		}
		for _, m := range calls {
			var b body
			if err := json.Unmarshal([]byte(m[3]), &b); err != nil || m[1] != key {
				t.Fatalf("the call %q: %v", m[0], err)
			}
			rev.Call("wait.close", apitest.P{"key": m[1], "id": m[2]}, b).WantStatus(t, http.StatusOK)
			if g := w.waitNow(key, m[2]); g.State != "satisfied" {
				t.Errorf("wait %s after the warning's call: %s", m[2], g.State)
			}
		}
		if o := w.noteOut(rev, key, "Nothing else is on me."); len(open(o)) != 0 {
			t.Errorf("rev-1's note once both are closed: %+v; want no wait_open", o.Warnings)
		}

		// Its own wait on the role it acts as is on the role's others.
		mine := w.waitOn(rev, key, body{"kind": "role", "target": "reviewer"})
		if o := w.noteOut(rev, key, "Another reviewer reads it too."); len(open(o)) != 0 {
			t.Errorf("rev-1's note beside its own wait %s on its role: %+v; want no wait_open", mine, o.Warnings)
		}

		// With satisfies, no warning at all, on a ticket it never claimed.
		var sent api.EntryAppendOut
		last := w.waitOn(impl, key, body{"kind": "actor", "target": "rev-1"})
		w.try(rev, key, body{"type": "note", "body": "Here it is.", "satisfies": []string{last}}).WantStatus(t, http.StatusCreated).JSON(t, &sent)
		if len(sent.Warnings) != 0 {
			t.Errorf("a note with satisfies: warnings %+v; want none", sent.Warnings)
		}
		w.Check(t)
	})
}
