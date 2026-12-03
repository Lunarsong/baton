package focus_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/focus"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

type body = map[string]any

// world is a workspace with six tickets: PA-1, PA-2 and PA-3 arcs, PA-3
// inside PA-2; PA-4 a task under PA-1; PA-5 a task under no arc; PA-6 a
// task under PA-3. The arc
// type is set in the rows, since ticket.create files no arc until the
// arc type is built.
type world struct {
	*apitest.World
	lead *apitest.Client
	keys []string
}

func newWorld(t *testing.T, engine store.Engine) *world {
	t.Helper()
	w := &world{World: apitest.New(t, engine)}
	w.lead = w.Lead()
	parents := []int{-1, -1, 1, 0, -1, 2}
	for i, p := range parents {
		b := body{"idempotency_key": fmt.Sprintf("focus-test-%d", i), "title": fmt.Sprintf("Focus test ticket %d", i),
			"summary": body{"goal": "A ticket the focus ranks."}}
		if p >= 0 {
			b["parent"] = w.keys[p]
		}
		var out api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
		w.keys = append(w.keys, out.Ticket.Key)
	}
	for _, k := range w.keys[:3] {
		w.exec(t, "UPDATE ticket SET type = 'arc', state = 'building' WHERE workspace_id = ? AND number = ?", w.WS(apitest.PA), number(k))
	}
	return w
}

func number(key string) int64 {
	var n int64
	fmt.Sscanf(key[len(apitest.PA)+1:], "%d", &n)
	return n
}

func (w *world) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := w.Store().W.ExecContext(context.Background(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func (w *world) get(t *testing.T, c *apitest.Client) api.FocusGetOut {
	t.Helper()
	var out api.FocusGetOut
	c.Call("focus.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	return out
}

func change(c *apitest.Client, version int64, b body) *apitest.Response {
	b["expected_version"] = version
	return c.Call("focus.change", apitest.P{"ws": apitest.PA}, b)
}

func codes(vs []problem.Violation) []string {
	var out []string
	for _, v := range vs {
		out = append(out, v.Code+"@"+v.Field)
	}
	return out
}

// TestFocusChangeAndGet (arcs plan, section 2): no focus reads as version
// 0 with Now's limit 3; a change stores the whole focus at version 1, an
// arc entering Now with no at least takes 1 (BAT-D38), and focus.get
// reads it back with who changed it; the same focus again records
// nothing; focus.changed's changes rebuild the stored row; a stale
// version is a conflict; a focus naming a task or no ticket is refused
// focus_invalid, each violation at its arc's place; focus.validate words
// the change and counts the places, storing nothing.
func TestFocusChangeAndGet(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.keys
		if g := w.get(t, w.lead); g.Version != 0 || g.NowMax != focus.DefaultNowMax || len(g.Now)+len(g.Next)+len(g.Paused) != 0 || g.ChangedBy != "" {
			t.Fatalf("no focus: %+v", g)
		}
		want := body{"release": body{"name": "Release 1.4", "date": "2026-12-01"}, "now": []body{{"arc": k[0], "at_most": 2}},
			"paused": []body{{"arc": k[1], "except": []string{k[2]}}}}
		var v api.FocusValidateOut
		r := w.lead.Call("focus.validate", apitest.P{"ws": apitest.PA}, want).WantStatus(t, http.StatusOK)
		r.JSON(t, &v)
		// R218: a valid change's ready lists' counts are given, 0 included.
		var effects map[string]json.RawMessage
		if err := json.Unmarshal(r.Body, &struct {
			Effects *map[string]json.RawMessage `json:"effects"`
		}{&effects}); err != nil || effects["leaving_ready"] == nil || effects["joining_ready"] == nil || effects["holders_told"] == nil {
			t.Errorf("focus.validate's effects: %s", r.Body)
		}
		if !v.Valid || v.Version != 0 || !slices.Contains(v.Changes, k[0]+": later to now #1 (at least 1, at most 2)") || v.Effects.PlacesUsed != 1 {
			t.Errorf("focus.validate: %+v", v)
		}
		if g := w.get(t, w.lead); g.Version != 0 {
			t.Errorf("focus.validate stored a version: %d", g.Version)
		}
		var out api.FocusChangeOut
		change(w.lead, 0, want).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Version != 1 || out.EventSeq == 0 || out.Unchanged {
			t.Fatalf("focus.change: %+v", out)
		}
		g := w.get(t, w.lead)
		if g.Version != 1 || g.Release == nil || g.Release.Name != "Release 1.4" || g.NowMax != 3 || g.ChangedBy != apitest.LeadHandle ||
			!reflect.DeepEqual(g.Now, []api.FocusNowRow{{Arc: k[0], AtLeast: 1, AtMost: 2}}) ||
			!reflect.DeepEqual(g.Paused, []api.FocusPausedRow{{Arc: k[1], Except: []string{k[2]}, PausedAt: g.ChangedAt, PausedVersion: 1, PausedBy: apitest.LeadHandle}}) ||
			g.MinimumsWaiting != 1 {
			t.Errorf("focus.get after the change: %+v", g)
		}
		// The event's changes rebuild the stored body from the empty focus.
		var payload, stored string
		q := w.Store().R
		if err := q.QueryRowContext(context.Background(), "SELECT payload FROM event WHERE type = ? AND object_id = ?", focus.EventChanged, apitest.PA).Scan(&payload); err != nil {
			t.Fatal(err)
		}
		if err := q.QueryRowContext(context.Background(), "SELECT body FROM focus").Scan(&stored); err != nil {
			t.Fatal(err)
		}
		var pl focus.ChangedPayload
		if err := json.Unmarshal([]byte(payload), &pl); err != nil {
			t.Fatal(err)
		}
		replayed, err := focus.Apply(focus.Focus{}, pl.Changes)
		if err != nil || string(focus.Encode(replayed)) != stored || pl.Version != 1 {
			t.Errorf("replay: %s, %v; stored %s; payload %s", focus.Encode(replayed), err, stored, payload)
		}
		// The same focus again, with the at least it now has: nothing recorded.
		want["now"] = []body{{"arc": k[0], "at_least": 1, "at_most": 2}}
		var same api.FocusChangeOut
		change(w.lead, 1, want).WantStatus(t, http.StatusOK).JSON(t, &same)
		if !same.Unchanged || same.Version != 1 || same.EventSeq != 0 {
			t.Errorf("a no-op: %+v", same)
		}
		change(w.lead, 0, want).WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		p := change(w.lead, 1, body{"now": []body{{"arc": k[3]}}, "next": []body{{"arc": apitest.PA + "-99"}}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeFocusInvalid)
		if got := codes(p.Violations); !reflect.DeepEqual(got, []string{focus.ProblemNotAnArc + "@now[0].arc", focus.ProblemArcUnknown + "@next[0].arc"}) {
			t.Errorf("focus_invalid: %v", got)
		}
		if p.WhoCan == nil || !slices.Contains(p.WhoCan.Actors, apitest.LeadHandle) {
			t.Errorf("focus_invalid who_can: %+v", p.WhoCan)
		}
		// R218: pausing k0 from Now's #1 keeps that rank as its at, where
		// its exceptions run; k1, paused from outside Now, keeps none.
		change(w.lead, 1, body{"paused": []body{{"arc": k[0]}, {"arc": k[1], "except": []string{k[2]}}}}).WantStatus(t, http.StatusOK)
		if g := w.get(t, w.lead); len(g.Paused) != 2 || g.Paused[0].Arc != k[0] || g.Paused[0].At != 1 || g.Paused[1].Arc != k[1] || g.Paused[1].At != 0 {
			t.Errorf("a pause from Now: %+v", g.Paused)
		}
		// A closed arc still listed is a warning, never a refusal.
		w.exec(t, "UPDATE ticket SET state = 'done' WHERE workspace_id = ? AND number = ?", w.WS(apitest.PA), number(k[0]))
		change(w.lead, 2, body{"next": []body{{"arc": k[0]}}}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Version != 3 || len(out.Warnings) != 1 || out.Warnings[0].Code != focus.WarningArcClosed {
			t.Errorf("a closed arc: %+v", out)
		}
	})
}

// TestFocusChangeNeedsEdit (arcs plan, section 4; guard focus_edit_only):
// a person changes the focus at the arcs permission's edit level, or as
// an admin; propose only validates and is refused focus.change with
// arcs_permission_required, needed edit, naming who holds it; none is
// refused focus.validate, needed propose. An agent's connection needs
// arcs for focus.change and arcs_propose for focus.validate.
func TestFocusChangeNeedsEdit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ann := w.Human("ann", apitest.Member, apitest.PA)
		set := func(level string) {
			w.exec(t, "UPDATE membership SET arcs = ? WHERE workspace_id = ? AND actor_id = ?", level, w.WS(apitest.PA), w.ActorID("ann"))
		}
		f := body{"next": []body{{"arc": w.keys[0]}}}
		validate := func(c *apitest.Client) *apitest.Response {
			return c.Call("focus.validate", apitest.P{"ws": apitest.PA}, f)
		}
		refused := func(step string, r *apitest.Response, needed string) {
			t.Helper()
			p := r.WantProblem(t, http.StatusForbidden, problem.CodeArcsPermissionRequired)
			if p.Extra["needed"] != needed || p.WhoCan == nil || !slices.Contains(p.WhoCan.Actors, apitest.LeadHandle) {
				t.Errorf("%s: needed %v, who_can %+v", step, p.Extra["needed"], p.WhoCan)
			}
		}
		refused("none validates", validate(ann), "propose")
		refused("none changes", change(ann, 0, f), "edit")
		set("propose")
		validate(ann).WantStatus(t, http.StatusOK)
		refused("propose only changes", change(ann, 0, f), "edit")
		set("edit")
		change(ann, 0, f).WantStatus(t, http.StatusOK)
		// An admin holds edit whatever is stored.
		change(w.lead, 1, body{}).WantStatus(t, http.StatusOK)
		proposer := w.Agent("coord-1", "host-1", "implementer", apitest.WithScopes("read", "write", "arcs_propose"))
		validate(proposer).WantStatus(t, http.StatusOK)
		change(proposer, 2, f).WantProblem(t, http.StatusForbidden, problem.CodeScopeMissing)
		plain := w.Agent("impl-1", "host-2", "implementer")
		validate(plain).WantProblem(t, http.StatusForbidden, problem.CodeScopeMissing)
		editor := w.Agent("coord-2", "host-3", "implementer", apitest.WithScopes("read", "write", "arcs"))
		change(editor, 2, f).WantStatus(t, http.StatusOK)
	})
}

// TestFocusGetHistory (R257, arcs B2-G3): focus.get lists the focus's last
// three versions, newest first, each with when, by whom and its change in
// sentences, as the Arcs page's Focus versions read: a release and a
// pause keeping a smaller arc running, an approval's place and a reopen's,
// the reopened arc ahead of the one it moved down, then that arc's leave
// by the system when it is dropped (R409), each saying why. None
// while no focus is set; the newest is the row's changed_at and
// changed_by.
func TestFocusGetHistory(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.keys
		if g := w.get(t, w.lead); len(g.History) != 0 {
			t.Fatalf("no focus, history %+v", g.History)
		}
		ann := w.Human("ann", apitest.Member, apitest.PA)
		w.exec(t, "UPDATE membership SET arcs = 'edit' WHERE workspace_id = ? AND actor_id = ?", w.WS(apitest.PA), w.ActorID("ann"))
		change(w.lead, 0, body{"now": []body{{"arc": k[0]}}}).WantStatus(t, http.StatusOK)
		change(w.lead, 1, body{"now": []body{{"arc": k[0]}}, "next": []body{{"arc": k[1]}, {"arc": k[2]}}}).WantStatus(t, http.StatusOK)
		change(ann, 2, body{"release": body{"name": "Release 1.4", "date": "2026-12-01"}, "now": []body{{"arc": k[0]}},
			"paused": []body{{"arc": k[1], "except": []string{k[2]}}}}).WantStatus(t, http.StatusOK)
		// move takes arc, an arc in state from, to building as lead: an
		// approval or a reopen, which writes the focus's next version.
		move := func(arc, from string, b body) {
			t.Helper()
			w.exec(t, "UPDATE ticket SET type = 'arc', state = ? WHERE workspace_id = ? AND number = ?", from, w.WS(apitest.PA), number(arc))
			w.lead.ClaimFirst(t, arc, "building")
			var tk api.TicketGetOut
			w.lead.Call("ticket.get", apitest.P{"key": arc}, nil).WantStatus(t, http.StatusOK).JSON(t, &tk)
			b["to"], b["expected_version"] = "building", tk.Ticket.Version
			w.lead.Call("ticket.transition", apitest.P{"key": arc}, b).WantStatus(t, http.StatusOK)
		}
		move(k[4], "plan-review", body{"place": "next"})
		move(k[0], "done", body{"reason": "Refunds came back."})

		g := w.get(t, ann)
		var got []string
		for _, v := range g.History {
			got = append(got, fmt.Sprintf("%d %s %s", v.Version, v.By, v.Change))
		}
		lead := apitest.LeadHandle
		want := []string{
			fmt.Sprintf("5 %s %s into Next, ahead of %s, as it is reopened.", lead, k[0], k[4]),
			fmt.Sprintf("4 %s %s into Next, as its plan is approved.", lead, k[4]),
			fmt.Sprintf("3 ann Release 1.4, due Tue 1 Dec. %s paused, with Hold, but %s runs on.", k[1], k[2]),
		}
		if !slices.Equal(got, want) {
			t.Fatalf("history:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if g.History[0].At != g.ChangedAt || g.History[0].By != g.ChangedBy || g.History[1].At > g.History[0].At {
			t.Errorf("the newest at %d by %s; changed_at %d by %s; the one before at %d", g.History[0].At, g.History[0].By, g.ChangedAt, g.ChangedBy, g.History[1].At)
		}
		var tk api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": k[0]}, nil).WantStatus(t, http.StatusOK).JSON(t, &tk)
		w.lead.Call("ticket.transition", apitest.P{"key": k[0]}, body{"to": "dropped", "reason": "Refunds moved to billing.", "expected_version": tk.Ticket.Version}).WantStatus(t, http.StatusOK)
		if h := w.get(t, ann).History[0]; fmt.Sprintf("%d %s %s", h.Version, h.By, h.Change) != fmt.Sprintf("6 system %s is dropped, so it leaves Next.", k[0]) {
			t.Errorf("after the drop, the newest version: %d %s %s", h.Version, h.By, h.Change)
		}
	})
}

// TestHistoryListsClosedExceptions (R409): a closed arc a version lists
// as a paused arc's exception is listed inside it, never running on: in a
// new pause's own sentence and when only its rank among the exceptions
// moves, while an open exception runs on in both.
func TestHistoryListsClosedExceptions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.keys
		// k[2] sits in k[1], and k[5], in k[2], is a done arc.
		w.exec(t, "UPDATE ticket SET type = 'arc', state = 'done' WHERE workspace_id = ? AND number = ?", w.WS(apitest.PA), number(k[5]))
		change(w.lead, 0, body{"paused": []body{{"arc": k[1], "except": []string{k[2], k[5]}}}}).WantStatus(t, http.StatusOK)
		change(w.lead, 1, body{"paused": []body{{"arc": k[1], "except": []string{k[5], k[2]}}}}).WantStatus(t, http.StatusOK)
		var got []string
		for _, v := range w.get(t, w.lead).History {
			got = append(got, v.Change)
		}
		want := []string{
			fmt.Sprintf("%s is listed inside %s. %s runs on while %s is paused.", k[5], k[1], k[2], k[1]),
			fmt.Sprintf("Now holds 3 arcs. %s paused, with Hold, but %s runs on. %s is listed inside %s.", k[1], k[2], k[5], k[1]),
		}
		if !slices.Equal(got, want) {
			t.Fatalf("history:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
}

// TestPauseRecordsHolds (arcs.html's Focus versions): a pause's
// focus.changed records the smaller arcs it holds when it is written, an
// arc inside a smaller arc among them and a closed one not, and the
// history says "paused, with Hold, holding" them. A pause excepting the
// smaller arc holds neither it nor the arc inside it; a change that
// pauses nothing records none.
func TestPauseRecordsHolds(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.keys
		// k[2] sits in k[1] and k[5] in k[2]; k[3], in k[0], is a done arc.
		w.exec(t, "UPDATE ticket SET type = 'arc', state = 'building' WHERE workspace_id = ? AND number = ?", w.WS(apitest.PA), number(k[5]))
		w.exec(t, "UPDATE ticket SET type = 'arc', state = 'done' WHERE workspace_id = ? AND number = ?", w.WS(apitest.PA), number(k[3]))
		change(w.lead, 0, body{"paused": []body{{"arc": k[0]}, {"arc": k[1]}}}).WantStatus(t, http.StatusOK)
		change(w.lead, 1, body{"paused": []body{{"arc": k[0]}}}).WantStatus(t, http.StatusOK)
		change(w.lead, 2, body{"paused": []body{{"arc": k[0]}, {"arc": k[1], "except": []string{k[2]}}}}).WantStatus(t, http.StatusOK)

		rows, err := w.Store().R.QueryContext(context.Background(), "SELECT payload FROM event WHERE type = ? AND object_id = ? ORDER BY seq",
			focus.EventChanged, apitest.PA)
		if err != nil {
			t.Fatal(err)
		}
		var holds []map[string][]string
		for rows.Next() {
			var payload string
			var pl focus.ChangedPayload
			if err := rows.Scan(&payload); err != nil || json.Unmarshal([]byte(payload), &pl) != nil {
				t.Fatalf("payload %s: %v", payload, err)
			}
			holds = append(holds, pl.Holds)
		}
		rows.Close()
		if want := []map[string][]string{{k[1]: {k[2], k[5]}}, nil, nil}; !reflect.DeepEqual(holds, want) {
			t.Errorf("the versions' holds %v; want %v", holds, want)
		}
		var got []string
		for _, v := range w.get(t, w.lead).History {
			got = append(got, v.Change)
		}
		want := []string{
			fmt.Sprintf("%s paused, with Hold, but %s runs on.", k[1], k[2]),
			fmt.Sprintf("%s to Later.", k[1]),
			fmt.Sprintf("Now holds 3 arcs. %s paused, with Hold. %s paused, with Hold, holding %s and %s.", k[0], k[1], k[2], k[5]),
		}
		if !slices.Equal(got, want) {
			t.Fatalf("history:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
}

// TestFocusGetCounts (arcs plan, section 2): focus.get counts the agents
// holding claims under each arc in Now, a smaller arc's work under the
// listed arc it sits in, the minimums no claim holds yet, and those
// finishing a step under a paused arc; a person's claim is not counted.
func TestFocusGetCounts(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.keys
		// The claims come first: a paused arc refuses an agent's new claim,
		// and its holders finish their step.
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		a.Call("claim.take", apitest.P{"key": k[3]}, body{}).WantSuccess(t)
		b.Call("claim.take", apitest.P{"key": k[5]}, body{}).WantSuccess(t)
		w.lead.Call("claim.take", apitest.P{"key": k[4]}, body{}).WantSuccess(t)
		change(w.lead, 0, body{"now": []body{{"arc": k[0], "at_least": 2}}, "paused": []body{{"arc": k[1]}}}).WantStatus(t, http.StatusOK)
		g := w.get(t, w.lead)
		if len(g.Now) != 1 || g.Now[0].Agents != 1 || g.MinimumsWaiting != 1 || len(g.Paused) != 1 || g.Paused[0].Finishing != 1 {
			t.Errorf("focus.get counts: %+v", g)
		}
	})
}

// TestHeldByFailsClosed (R245): HeldBy, which the ticket package's paused
// work calls, fails closed on a missing arc tree, with an error and never
// a panic, before any focus is set and under a pause.
func TestHeldByFailsClosed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.keys
		held := func() (panicked bool, err error) {
			defer func() {
				if r := recover(); r != nil {
					panicked, err = true, fmt.Errorf("%v", r)
				}
			}()
			_, err = focus.HeldBy(context.Background(), w.Store().R, w.WS(apitest.PA), nil, []string{k[0], k[1]})
			return
		}
		if panicked, err := held(); panicked || err == nil {
			t.Errorf("before any focus, with no tree: panicked %v, error %v; want an error", panicked, err)
		}
		change(w.lead, 0, body{"paused": []body{{"arc": k[0]}}}).WantStatus(t, http.StatusOK)
		if panicked, err := held(); panicked || err == nil {
			t.Errorf("under a pause, with no tree: panicked %v, error %v; want an error, never a panic", panicked, err)
		}
	})
}

// TestPausedSince (R279's G23): focus.get says of each paused arc the
// focus version that paused it, when and by whom, as the pause panel's
// "since … · focus version … · by …" reads. A version that moves it within
// Paused, or changes only something else, keeps the version that paused
// it; an arc paused again after a version took it out gets the version
// that paused it again.
func TestPausedSince(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.keys
		ann := w.Human("ann", apitest.Member, apitest.PA)
		w.exec(t, "UPDATE membership SET arcs = 'edit' WHERE workspace_id = ? AND actor_id = ?", w.WS(apitest.PA), w.ActorID("ann"))
		release := body{"name": "Release 1.4", "date": "2026-12-01"}
		for i, c := range []struct {
			by *apitest.Client
			b  body
		}{
			{w.lead, body{"paused": []body{{"arc": k[0]}}}},
			{ann, body{"paused": []body{{"arc": k[1]}, {"arc": k[0]}}}},
			{w.lead, body{"next": []body{{"arc": k[1]}}, "paused": []body{{"arc": k[0]}}}},
			{ann, body{"paused": []body{{"arc": k[0]}, {"arc": k[1]}}}},
			{w.lead, body{"release": release, "paused": []body{{"arc": k[0]}, {"arc": k[1]}}}},
		} {
			change(c.by, int64(i), c.b).WantStatus(t, http.StatusOK)
			w.Advance(time.Minute)
		}
		at := func(version int64) int64 {
			var v int64
			if err := w.Store().R.QueryRowContext(context.Background(), "SELECT at FROM event WHERE type = ? AND object_id = ? AND version_after = ?",
				focus.EventChanged, apitest.PA, version).Scan(&v); err != nil {
				t.Fatal(err)
			}
			return v
		}
		g := w.get(t, ann)
		var got []string
		for _, p := range g.Paused {
			got = append(got, fmt.Sprintf("%s %d %d %s", p.Arc, p.PausedVersion, p.PausedAt, p.PausedBy))
		}
		want := []string{fmt.Sprintf("%s 1 %d %s", k[0], at(1), apitest.LeadHandle), fmt.Sprintf("%s 4 %d ann", k[1], at(4))}
		if !slices.Equal(got, want) {
			t.Fatalf("paused:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
}
