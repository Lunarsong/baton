package entry_test

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// ownWhy is why question id is on c's own Answer list, as c's session reads
// it, and whether it is there.
func (w *world) ownWhy(c *apitest.Client, id string) (string, bool) {
	w.T.Helper()
	var l api.OwedListOut
	c.CallQuery("owed.list", nil, url.Values{"section": {api.SectionAnswer}, "limit": {"50"}}, nil).WantStatus(w.T, http.StatusOK).JSON(w.T, &l)
	for _, r := range l.Rows {
		if r.Object == id {
			return r.Why, true
		}
	}
	return "", false
}

// labels gives the member handle these role labels.
func (w *world) labels(handle string, roles ...string) {
	w.T.Helper()
	w.member(handle, 1, body{"roles": roles})
}

// member changes a member of PA, at this version, as the lead does.
func (w *world) member(handle string, version int, set body) {
	w.T.Helper()
	set["expected_version"] = version
	w.lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": handle}, set).WantSuccess(w.T)
}

// sql runs one statement on the store.
func (w *world) sql(q string, args ...any) {
	w.T.Helper()
	if _, err := w.Store().W.ExecContext(context.Background(), q, args...); err != nil {
		w.T.Fatal(err)
	}
}

// TestUnnamedQuestionMovesOn (BAT-310): a question that names no one stays
// with no agent that does not come back to read it. For pick-up's question
// time it waits for the agent it mentions, then goes to the coordinators,
// and from those to a person, unless they were there since it was asked,
// which keeps it with them until they have been gone for a day; each that
// comes back has it again. One asked later waits pick-up's question time
// for them all the same. One that mentions an agent with no session in 7
// days does not wait for it at all. Guards: unnamed_reach, unnamed_unread,
// unnamed_away.
func TestUnnamedQuestionMovesOn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		rev := w.Agent("rev-1", "box-b", "reviewer")
		coord := w.Agent("coord-1", "box-c", "coordinator")
		w.Human("pat", apitest.Member, apitest.PA)
		all := []string{"impl-1", "rev-1", "coord-1", "pat", "lead"}
		key := w.ticket(w.lead, apitest.PA)
		w.assign(key, "pat")
		want := func(what, id string, want map[string]string) {
			t.Helper()
			if got := w.waitsOn(id, all...); !reflect.DeepEqual(got, want) {
				t.Errorf("%s waits on %v, want %v", what, got, want)
			}
		}
		toRev, toCoord := map[string]string{"rev-1": api.AskedMentioned}, map[string]string{"coord-1": api.AskedCoordinator}
		toPat := map[string]string{"pat": api.AskedAssigned}
		end := func(c *apitest.Client) {
			t.Helper()
			c.Call("session.end", apitest.P{"id": c.SessionID}, body{"abandon": true}).WantSuccess(t)
		}

		w.Clock.Advance(time.Minute)
		impl := w.Agent("impl-1", "box-a", "implementer")
		end(rev)
		w.Clock.Advance(time.Minute)
		q := w.question(impl, key, "", "@rev-1 could you check the rounding?").ID
		want("one that mentions rev-1, whose session just ended", q, toRev)
		w.Clock.Advance(29 * time.Minute)
		want("the same 29 minutes on", q, toRev)
		w.Clock.Advance(time.Minute)
		want("the same after pick-up's 30 minutes", q, toCoord)

		// The coordinator was there since it was asked, so it stays with it
		// when its session ends; one asked after that does not.
		w.sql("INSERT INTO session_seen (session_id, last_seen_at) VALUES (?, ?) ON CONFLICT (session_id) DO UPDATE SET last_seen_at = excluded.last_seen_at",
			coord.SessionID, w.Clock.NowMs())
		end(coord)
		w.Clock.Advance(time.Minute)
		late := w.question(impl, key, "", "Which rounding does the export use?").ID
		want("one asked with the coordinator just gone", late, toCoord)
		w.Clock.Advance(30 * time.Minute)
		want("the one it was there for", q, toCoord)
		want("the one it was not there for, 30 minutes on", late, toPat)
		w.Clock.Advance(24*time.Hour - 32*time.Minute)
		want("the one it was there for, a minute short of a day after", q, toCoord)
		w.Clock.Advance(time.Minute)
		want("the same a day after", q, toPat)
		impl = impl.SecondSession(t, "implementer")
		want("one asked now, that mentions rev-1, gone for longer than a day", w.question(impl, key, "", "@rev-1 is it half even?").ID, toRev)
		again := rev.SecondSession(t, "reviewer")
		back := coord.SecondSession(t, "coordinator")
		want("the first, with rev-1 back", q, toRev)
		want("the second, with the coordinator back", late, toCoord)
		end(again)
		end(back)

		// A week on neither has had a session, and pat has a new one at once.
		w.Clock.Advance(8 * 24 * time.Hour)
		impl = impl.SecondSession(t, "implementer")
		want("one that mentions rev-1 a week after its session", w.question(impl, key, "", "@rev-1 is it half up?").ID, toPat)
		w.Check(t)
	})
}

// TestUnnamedQuestionOtherRole (BAT-310): a coordinator by its role reads
// the question on its own list in whichever role its session acts, while no
// session of it acts as the coordinator; with one that does, that one alone
// has it. Guard: unnamed_other_role.
func TestUnnamedQuestionOtherRole(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		coord := w.Agent("coord-1", "box-c", "coordinator")
		w.labels("coord-1", "coordinator", "implementer")
		id := w.question(impl, w.ticket(w.lead, apitest.PA), "", "Which rounding does the export use?").ID
		lane := coord.SecondSession(t, "implementer")
		has := func(what string, c *apitest.Client, want bool) {
			t.Helper()
			if why, ok := w.ownWhy(c, id); ok != want || ok && why != api.AskedCoordinator {
				t.Errorf("%s has it: %v (%q), want %v", what, ok, why, want)
			}
		}
		has("the coordinator's session", coord, true)
		has("its session as an implementer, beside it", lane, false)
		coord.Call("session.end", apitest.P{"id": coord.SessionID}, body{"abandon": true}).WantSuccess(t)
		has("its session as an implementer, alone", lane, true)
		w.Check(t)
	})
}

// TestUnnamedQuestionPersonGone (BAT-310): with no coordinator and nobody
// assigned, a question whose agent's responsible person may no longer write
// here waits on every person who may, never on that one alone, on whose
// list it is not; and the reply says the same. Guard: unnamed_person.
func TestUnnamedQuestionPersonGone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("pat", apitest.Member, apitest.PA)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.RunBy("pat"))
		key := w.ticket(w.lead, apitest.PA)
		ask := func() (string, string) {
			t.Helper()
			var out api.EntryAppendOut
			w.try(impl, key, body{"type": "question", "body": "Which currency does it use?"}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Entry.ID, out.WentTo
		}
		const to = "It names no one in fields.addressee, so it went to "
		const how = ". To ask a person, name them there, or any_human."
		id, went := ask()
		if got, want := w.waitsOn(id, "pat", "lead"), map[string]string{"pat": api.AskedResponsible}; !reflect.DeepEqual(got, want) || went != to+"pat, the person responsible for you"+how {
			t.Errorf("with pat responsible it waits on %v and went to %q", got, went)
		}
		wants := func(what string) {
			t.Helper()
			next, went := ask()
			for _, id := range []string{id, next} {
				if got, want := w.waitsOn(id, "pat", "lead"), map[string]string{"lead": api.AskedAnyHuman}; !reflect.DeepEqual(got, want) {
					t.Errorf("%s: it waits on %v, want %v", what, got, want)
				}
			}
			if went != to+"any person here"+how {
				t.Errorf("%s: the reply says %q", what, went)
			}
		}
		w.member("pat", 1, body{"access": "viewer"})
		wants("pat may only view")
		// A member again, so that being disabled is all that leaves pat out.
		w.member("pat", 2, body{"access": "member"})
		var pv api.PersonGetOut
		w.lead.Call("person.get", apitest.P{"handle": "pat"}, nil).WantStatus(t, http.StatusOK).JSON(t, &pv)
		w.lead.Call("person.update", apitest.P{"handle": "pat"}, body{"expected_version": pv.Person.Version, "disabled": true}).WantSuccess(t)
		wants("pat is disabled")
		w.Check(t)
	})
}

// TestUnnamedQuestionMarkedBy (BAT-310): a question that names no one is marked
// answered by a member who may write here alone: a viewer, a member of
// another workspace and, once its ticket is closed, anyone are refused.
func TestUnnamedQuestionMarkedBy(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		pat := w.Human("pat", apitest.Member, apitest.PA)
		sam := w.Human("sam", apitest.Viewer, apitest.PA)
		out := w.Human("kit", apitest.Member, apitest.PB)
		key := w.ticket(w.lead, apitest.PA)
		id := w.question(impl, key, "", "Which rounding does the export use?").ID
		said := w.note(w.lead, key, "Half up.").ID
		mark := body{"state": "answered", "answer": said}
		w.set(sam, key, id, mark).WantStatus(t, http.StatusForbidden)
		if r := w.set(out, key, id, mark); r.Status != http.StatusNotFound && r.Status != http.StatusForbidden {
			t.Errorf("a member of another workspace: %d %s", r.Status, r.Body)
		}
		if v := w.get(w.lead, key, id); v.State != api.EntryOpen {
			t.Fatalf("after the refusals it is %s", v.State)
		}
		w.move(w.lead, key, "wont-fix")
		if r := w.set(pat, key, id, mark); r.Status < 400 {
			t.Errorf("on a closed ticket: %d %s", r.Status, r.Body)
		}
		w.Check(t)
	})
}
