package entry_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/entry"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// waitsOn lists who question id waits on, of the parties named, by the
// owed list a person reads of each, with why each row says it is theirs.
func (w *world) waitsOn(id string, handles ...string) map[string]string {
	w.T.Helper()
	out := map[string]string{}
	for _, h := range handles {
		var l api.OwedListOut
		w.lead.CallQuery("owed.list", nil, url.Values{"party": {"actor:" + h}, "section": {api.SectionAnswer}, "limit": {"50"}}, nil).
			WantStatus(w.T, http.StatusOK).JSON(w.T, &l)
		for _, r := range l.Rows {
			if r.Object == id {
				out[h] = r.Why
			}
		}
	}
	return out
}

// assign makes the members named ticket key's assignees.
func (w *world) assign(key string, handles ...string) {
	w.T.Helper()
	var g api.TicketGetOut
	w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(w.T, http.StatusOK).JSON(w.T, &g)
	w.lead.Call("ticket.update", apitest.P{"key": key}, body{"expected_version": g.Ticket.Version, "assignees": handles}).WantSuccess(w.T)
}

// TestUnnamedQuestionGoesTo (BAT-310): a question an agent asks with no
// addressee goes to the members its text mentions, else to the workspace's
// coordinators, and to the ticket's assigned person, or else the agent's
// responsible person, only while no coordinator but the asker can be
// reached; somebody always has it. A person's question, and one with an
// addressee, stay as they are. Guards: unnamed_mentioned,
// unnamed_coordinator, unnamed_reach.
func TestUnnamedQuestionGoesTo(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		w.Agent("rev-1", "box-b", "reviewer")
		pat := w.Human("pat", apitest.Member, apitest.PA)
		w.Human("sam", apitest.Viewer, apitest.PA)
		all := []string{"impl-1", "rev-1", "coord-1", "pat", "lead", "sam"}
		key := w.ticket(w.lead, apitest.PA)
		w.assign(key, "pat")
		bare := w.ticket(w.lead, apitest.PA)
		want := func(what, id string, want map[string]string) {
			t.Helper()
			if got := w.waitsOn(id, all...); !reflect.DeepEqual(got, want) {
				t.Errorf("%s waits on %v, want %v", what, got, want)
			}
		}
		all = slices.DeleteFunc(all, func(h string) bool { return h == "coord-1" })

		// No coordinator: as ruling 29 has it, unless the text mentions
		// someone who can answer.
		plain := w.question(impl, key, "", "Which rounding does the export use?")
		none := w.question(impl, bare, "", "Which currency does the export use?")
		named := w.question(impl, key, "", "@rev-1 could you check the rounding?")
		both := w.question(impl, key, "", "@rev-1 @pat which of you signs the export off?")
		viewer := w.question(impl, key, "", "@sam is the total right?")
		want("with no coordinator, one on pat's ticket", plain.ID, map[string]string{"pat": api.AskedAssigned})
		want("with no coordinator, one on nobody's ticket", none.ID, map[string]string{"lead": api.AskedResponsible})
		want("one that mentions an agent", named.ID, map[string]string{"rev-1": api.AskedMentioned})
		want("one that mentions an agent and a person", both.ID, map[string]string{"rev-1": api.AskedMentioned, "pat": api.AskedMentioned})
		want("one that mentions a viewer alone", viewer.ID, map[string]string{"pat": api.AskedAssigned})

		// A coordinator, by the role the board asks (assign.unsure_to): those
		// open already follow it at once.
		coord := w.Agent("coord-1", "box-c", "coordinator")
		all = append(all, "coord-1")
		toCoord := map[string]string{"coord-1": api.AskedCoordinator}
		want("with a coordinator, one on pat's ticket", plain.ID, toCoord)
		want("with a coordinator, one on nobody's ticket", none.ID, toCoord)
		want("with a coordinator, one that mentions a viewer alone", viewer.ID, toCoord)
		want("with a coordinator, one that mentions an agent", named.ID, map[string]string{"rev-1": api.AskedMentioned})
		want("the only coordinator's own", w.question(coord, key, "", "Who takes the export next?").ID, map[string]string{"pat": api.AskedAssigned})
		want("one to any human", w.question(impl, key, "any_human", "May the export run tonight?").ID, map[string]string{"pat": "", "lead": ""})
		want("a person's own", w.question(pat, key, "", "When does it run?").ID, map[string]string{"lead": api.AskedAnyHuman})

		// Its session over an hour ago, it is reached at its next; a week on,
		// nobody is.
		w.Clock.Advance(25 * time.Hour)
		want("an hour after the coordinator's session", plain.ID, toCoord)
		w.Clock.Advance(7 * 24 * time.Hour)
		want("a week after the coordinator's session", plain.ID, map[string]string{"pat": api.AskedAssigned})
		w.Check(t)
	})
}

// TestUnnamedQuestionMarkedAnswered (BAT-310): whoever may answer a
// question with no addressee, anyone but its asker, may also mark it
// answered with what was said, and entry.get's moves say so: the person
// its ticket is assigned to, though it waits on a coordinator, and the
// coordinator. Guard: unnamed_marked.
func TestUnnamedQuestionMarkedAnswered(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		coord := w.Agent("coord-1", "box-c", "coordinator")
		pat := w.Human("pat", apitest.Member, apitest.PA)
		key := w.ticket(w.lead, apitest.PA)
		w.assign(key, "pat")
		for _, c := range []*apitest.Client{pat, coord} {
			q := w.question(impl, key, "", "Which rounding does the export use?")
			said := w.note(c, key, "The receipt's: half up.")
			var moves []api.EntryMove
			moves = w.get(c, key, q.ID).Moves
			i := slices.IndexFunc(moves, func(m api.EntryMove) bool { return m.To == api.EntryAnswered })
			if i < 0 || !reflect.DeepEqual(moves[i].WhoCan, problem.WhoCan{Access: []string{"admin", "member", "agent"}, Actors: []string{}}) {
				t.Errorf("the moves name who may mark it answered as %s", jsonOf(t, moves))
			}
			w.set(c, key, q.ID, body{"state": "answered", "answer": said.ID}).WantStatus(t, http.StatusOK)
		}
		w.Check(t)
	})
}

// TestUnnamedQuestionTold (BAT-310): the reply to an agent that asks no
// one by name says in a sentence whom it went to and how to ask a person,
// and the coordinator it went to is woken, with why.
// Guard: unnamed_audience.
func TestUnnamedQuestionTold(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		coord := w.Agent("coord-1", "box-c", "coordinator")
		w.Agent("rev-1", "box-b", "reviewer")
		key := w.ticket(w.lead, apitest.PA)
		ask := func(c *apitest.Client, addressee, text string) api.EntryAppendOut {
			t.Helper()
			var out api.EntryAppendOut
			b := body{"type": "question", "body": text}
			if addressee != "" {
				b["fields"] = body{"addressee": addressee}
			}
			w.try(c, key, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out
		}
		woken := func(c *apitest.Client, after int64) []string {
			t.Helper()
			var l api.EventListOut
			c.CallQuery("event.list", nil, url.Values{"after": {fmt.Sprintf("%s:%d", apitest.PA, after)}, "wait": {"0"}, "addressed_to": {"me"}}, nil).
				WantStatus(t, http.StatusOK).JSON(t, &l)
			var out []string
			for _, e := range l.Events {
				out = append(out, e.Why)
			}
			return out
		}
		choices := func(v problem.Violation) bool { return v.Code == problem.CodeChoicesAsQuestion }
		out := ask(impl, "", "Which rounding does the export use?")
		for _, s := range []string{"coord-1", "coordinator", "fields.addressee"} {
			if !strings.Contains(out.WentTo, s) {
				t.Errorf("went_to is %q, which does not say %s", out.WentTo, s)
			}
		}
		if got := woken(coord, out.EventSeq-1); !reflect.DeepEqual(got, []string{"a question that names no one, yours as a coordinator"}) {
			t.Errorf("the coordinator is woken for %q", got)
		}
		// It offers no person a choice, so nothing says to raise a decision;
		// one that mentions a person does.
		choice := "The receipt can show the line totals, the cart total, or both. Which do you prefer?"
		if out := ask(impl, "", choice); slices.ContainsFunc(out.Warnings, choices) {
			t.Errorf("one with choices that went to the coordinator warns %s", jsonOf(t, out.Warnings))
		}
		if out := ask(impl, "", "@lead "+choice); !slices.ContainsFunc(out.Warnings, choices) || !strings.Contains(out.WentTo, "lead") {
			t.Errorf("one with choices that mentions lead: went_to %q, warnings %s", out.WentTo, jsonOf(t, out.Warnings))
		}
		if out := ask(impl, "", "@rev-1 is it half up?"); !strings.Contains(out.WentTo, "rev-1") || len(woken(coord, out.EventSeq-1)) != 0 {
			t.Errorf("one that mentions rev-1: went_to %q, the coordinator woken for %q", out.WentTo, woken(coord, out.EventSeq-1))
		}
		for _, x := range []api.EntryAppendOut{ask(impl, "lead", "May it run tonight?"), ask(w.lead, "", "When does it run?")} {
			if x.WentTo != "" {
				t.Errorf("one that names its addressee, or a person's: went_to %q", x.WentTo)
			}
		}
		w.Check(t)
	})
}

// TestUnnamedQuestionsCost (BAT-310): who the open questions that name no
// one go to is read for all of them at once, so forty take as many
// statements as four, and a workspace with none takes no more than before.
func TestUnnamedQuestionsCost(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		w.Agent("coord-1", "box-c", "coordinator")
		lead := api.Party{Kind: "actor", Actor: w.ActorID("lead"), Handle: "lead", Human: true, Workspaces: []int64{w.WS(apitest.PA)}}
		asked := 0
		cost := func(n int) int {
			t.Helper()
			for ; asked < n; asked++ {
				key := w.ticket(w.lead, apitest.PA)
				w.question(impl, key, "", "Which rounding does it use?")
				w.question(impl, key, "", "@coord-1 is it half up?")
			}
			q := &countingQ{q: w.Store().R}
			if _, err := entry.Answering(core.WithClock(context.Background(), w.Clock), q, lead); err != nil {
				t.Fatal(err)
			}
			return q.n
		}
		none, few, many := cost(0), cost(4), cost(40)
		t.Logf("%s: %d statements with none, %d with a few, %d with many", engine, none, few, many)
		if none != 1 || few != many || many > 6 {
			t.Errorf("%d statements with no question open, %d with a few and %d with many; want 1, and the same few, at most 6", none, few, many)
		}
	})
}

// countingQ counts the statements it runs.
type countingQ struct {
	q store.Queryer
	n int
}

func (c *countingQ) ExecContext(ctx context.Context, s string, a ...any) (sql.Result, error) {
	c.n++
	return c.q.ExecContext(ctx, s, a...)
}

func (c *countingQ) QueryContext(ctx context.Context, s string, a ...any) (*sql.Rows, error) {
	c.n++
	return c.q.QueryContext(ctx, s, a...)
}

func (c *countingQ) QueryRowContext(ctx context.Context, s string, a ...any) *sql.Row {
	c.n++
	return c.q.QueryRowContext(ctx, s, a...)
}
