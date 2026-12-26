package link_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

func waitOn(target string) body       { return body{"kind": "ticket", "target": target} }
func linkTo(kind, target string) body { return body{"kind": kind, "target": target} }
func inProject(p, t string) string    { return p + " is a project, finished only when " + t + " is" }
func (w *world) restore(p string) api.TicketTransitionOut {
	w.t.Helper()
	return w.move(w.lead, p, "idea", body{"reason": "Taken up again."})
}

func (w *world) drop(p string) {
	w.t.Helper()
	w.move(w.lead, p, "dropped", body{"reason": "Not now."})
}

// TestNoLoopThroughAProject (BAT-287; guard wait_loop_refused): a project is
// finished only when the tickets in it are, so a ticket in it, another that
// one waits on and the project would wait on each other for ever once the
// other waits on the project. The wait that would close the loop is refused
// whichever comes last and wherever it could be made, with each step in
// words and the standing wait to end. Nothing is recorded.
func TestNoLoopThroughAProject(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a := w.project("")
		b := w.project(a)
		type refused struct {
			call func() *apitest.Response
			// who would wait on on for ever, for the steps words; end is the
			// standing wait to end, and path what the refusal's names.
			who, on, words, end string
			path                []string
		}
		cases := []struct {
			name string
			make func() refused
		}{
			{"the wait on the project last", func() refused {
				k, x := w.ticket(w.impl, in(a, nil)), w.ticket(w.impl, nil)
				w.added(w.impl, k, waitOn(x))
				return refused{func() *apitest.Response { return w.addWait(w.impl, x, waitOn(a)) }, x, a,
					inProject(a, k) + ", and " + k + " waits on " + x, k + "'s wait on " + x, []string{x, a, k, x}}
			}},
			{"the wait of the ticket in it last", func() refused {
				k, x := w.ticket(w.impl, in(a, nil)), w.ticket(w.impl, nil)
				w.added(w.impl, x, waitOn(a))
				return refused{func() *apitest.Response { return w.addWait(w.impl, k, waitOn(x)) }, k, x,
					x + " waits on " + a + ", and " + inProject(a, k), x + "'s wait on " + a, []string{k, x, a, k}}
			}},
			{"link.add blocked-by", func() refused {
				k, x := w.ticket(w.impl, in(a, nil)), w.ticket(w.impl, nil)
				w.added(w.impl, x, waitOn(a))
				return refused{func() *apitest.Response { return w.addLink(w.impl, k, linkTo("blocked-by", x)) }, k, x,
					x + " waits on " + a + ", and " + inProject(a, k), x + "'s wait on " + a, []string{k, x, a, k}}
			}},
			{"link.add blocks, from the project", func() refused {
				k, x := w.ticket(w.impl, in(a, nil)), w.ticket(w.impl, nil)
				w.added(w.impl, k, waitOn(x))
				return refused{func() *apitest.Response { return w.addLink(w.lead, a, linkTo("blocks", x)) }, x, a,
					inProject(a, k) + ", and " + k + " waits on " + x, k + "'s wait on " + x, []string{x, a, k, x}}
			}},
			{"claim.break's wait", func() refused {
				k, x := w.ticket(w.impl, in(a, nil)), w.ticket(w.impl, nil)
				w.added(w.impl, x, waitOn(a))
				var held api.ClaimOut
				w.impl.Call("claim.take", apitest.P{"key": k}, body{}).WantSuccess(t).JSON(t, &held)
				return refused{func() *apitest.Response {
					return w.lead.Call("claim.break", apitest.P{"key": k}, body{"expected_claim_id": held.Claim, "expected_claim_version": held.Version,
						"reason": "Needed elsewhere.", "wait": waitOn(x)})
				}, k, x, x + " waits on " + a + ", and " + inProject(a, k), x + "'s wait on " + a, []string{k, x, a, k}}
			}},
			{"through an effort and two others", func() refused {
				k, x, y := w.ticket(w.impl, in(b, nil)), w.ticket(w.impl, nil), w.ticket(w.impl, nil)
				w.added(w.impl, x, waitOn(y))
				w.added(w.impl, y, waitOn(a))
				return refused{func() *apitest.Response { return w.addWait(w.impl, k, waitOn(x)) }, k, x,
					x + " waits on " + y + ", " + y + " waits on " + a + ", " + inProject(a, b) + ", and " + inProject(b, k),
					y + "'s wait on " + a, []string{k, x, y, a, b, k}}
			}},
			{"through another project", func() refused {
				other := w.project("")
				k, x := w.ticket(w.impl, in(a, nil)), w.ticket(w.impl, in(other, nil))
				w.added(w.impl, x, waitOn(a))
				return refused{func() *apitest.Response { return w.addWait(w.impl, k, waitOn(other)) }, k, other,
					inProject(other, x) + ", " + x + " waits on " + a + ", and " + inProject(a, k), x + "'s wait on " + a, []string{k, other, x, a, k}}
			}},
			{"seven steps, the last three counted", func() refused {
				k := w.ticket(w.impl, in(b, nil))
				var xs, words []string
				for range 5 {
					xs = append(xs, w.ticket(w.impl, nil))
				}
				for i, x := range xs {
					next := a
					if i < len(xs)-1 {
						next = xs[i+1]
					}
					w.added(w.impl, x, waitOn(next))
					words = append(words, x+" waits on "+next)
				}
				return refused{func() *apitest.Response { return w.addWait(w.impl, k, waitOn(xs[0])) }, k, xs[0],
					strings.Join(words, ", ") + ", and so on in 2 more steps to " + k, xs[4] + "'s wait on " + a,
					slices.Concat([]string{k}, xs, []string{a, b, k})}
			}},
		}
		for _, tc := range cases {
			r := tc.make()
			head := w.head(apitest.PA)
			res := r.call()
			if res.Status != http.StatusUnprocessableEntity {
				t.Errorf("%s: status %d; want 422", tc.name, res.Status)
				continue
			}
			if n := w.head(apitest.PA); n != head {
				t.Errorf("%s: refused, it recorded %d events", tc.name, n-head)
			}
			p := res.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDependencyCycle)
			if want := r.who + " waiting on " + r.on + " would never end: " + r.words + "."; p.Detail != want {
				t.Errorf("%s: detail\n %s\nwant\n %s", tc.name, p.Detail, want)
			}
			if want := "Nothing was changed. Wait on the ticket whose work you need instead, or withdraw or cancel " + r.end + " first."; p.Fix != want || p.Field != "target" {
				t.Errorf("%s: field %q, fix\n %s\nwant target and\n %s", tc.name, p.Field, p.Fix, want)
			}
			var got []string
			for _, k := range p.Extra["path"].([]any) {
				got = append(got, k.(string))
			}
			if !slices.Equal(got, r.path) {
				t.Errorf("%s: path %v; want %v", tc.name, got, r.path)
			}
		}
		w.Check(t)
	})
}

// TestWaitsThatEndAroundAProject (BAT-287): the same shapes with a way to
// end are left alone: the project dropped, a parent that is no project, an
// effort dropped between the project and the ticket, a project that waits
// on the ticket in it, and two tickets of one project on another project.
func TestWaitsThatEndAroundAProject(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		add := func(k, on string) {
			t.Helper()
			w.addWait(w.impl, k, waitOn(on)).WantStatus(t, http.StatusCreated)
		}
		dropped, plain := w.project(""), w.ticket(w.impl, nil)
		for _, parent := range []string{dropped, plain} {
			k, x := w.ticket(w.impl, in(parent, nil)), w.ticket(w.impl, nil)
			add(k, x)
			if parent == dropped {
				w.drop(dropped)
			}
			add(x, parent)
		}
		a, other := w.project(""), w.project("")
		effort := w.project(a)
		k, x, under := w.ticket(w.impl, in(a, nil)), w.ticket(w.impl, nil), w.ticket(w.impl, in(effort, nil))
		add(under, x)
		w.drop(effort)
		add(x, a)
		add(a, k)
		add(k, other)
		add(w.ticket(w.impl, in(a, nil)), other)
		w.Check(t)
	})
}

// TestAProjectsOwnWaitIsNoStep (BAT-287): a project is finished with its
// own ticket waits open, and so is an effort, so none of them is a step of
// a loop. A ticket in a project may wait on another that waits on that
// project, itself or through a third ticket, whichever wait comes last; a
// new parent and a restore that bring the same about say nothing. The other
// project is then finished, which ends the wait on it.
func TestAProjectsOwnWaitIsNoStep(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		for _, kind := range []string{"a project", "an effort"} {
			other := func() string {
				if kind == "an effort" {
					return w.project(w.project(""))
				}
				return w.project("")
			}
			add := func(what, k, on string) {
				t.Helper()
				if r := w.addWait(w.lead, k, waitOn(on)); r.Status != http.StatusCreated {
					t.Errorf("%s, %s: %s waiting on %s: %d %s; want 201", kind, what, k, on, r.Status, r.Body)
				}
			}
			silent := func(what string, got []problem.Violation) {
				t.Helper()
				if len(got) != 0 {
					t.Errorf("%s, %s: warnings %+v; want none", kind, what, got)
				}
			}

			p, o := w.project(""), other()
			k := w.ticket(w.impl, in(p, nil))
			add("its wait first", o, p)
			add("its wait first", k, o)
			for _, to := range []string{"to-shape", "shaping", "plan-review", "building", "checking", "done"} {
				if n := len(w.waits(k, "open")); n != 1 {
					t.Errorf("%s: %s has %d open waits before %s is %s; want 1", kind, k, n, o, to)
				}
				w.move(w.lead, o, to, nil)
			}
			if n := len(w.waits(k, "open")); n != 0 {
				t.Errorf("%s: %s is done, and %s has %d open waits; want 0", kind, o, k, n)
			}

			p, o = w.project(""), other()
			k = w.ticket(w.impl, in(p, nil))
			add("its wait last", k, o)
			add("its wait last", o, p)

			p, o = w.project(""), other()
			k, x := w.ticket(w.impl, in(p, nil)), w.ticket(w.impl, nil)
			add("its wait first, through a third", o, x)
			add("its wait first, through a third", x, p)
			add("its wait first, through a third", k, o)

			p, o = w.project(""), other()
			k, x = w.ticket(w.impl, in(p, nil)), w.ticket(w.impl, nil)
			add("its wait last, through a third", k, o)
			add("its wait last, through a third", x, p)
			add("its wait last, through a third", o, x)

			p, o = w.project(""), other()
			k = w.ticket(w.impl, nil)
			add("a new parent", o, p)
			add("a new parent", k, o)
			silent("a new parent", w.link(w.lead, k, linkTo("child-of", p)).Warnings)
			w.drop(p)
			silent("a restore", w.restore(p).Warnings)

			p, o = w.project(""), other()
			k, x = w.ticket(w.impl, nil), w.ticket(w.impl, nil)
			add("a new parent, through a third", o, x)
			add("a new parent, through a third", x, p)
			add("a new parent, through a third", k, o)
			silent("a new parent, through a third", w.link(w.lead, k, linkTo("child-of", p)).Warnings)
		}
		w.Check(t)
	})
}

// commandLine is lead in a session a personal token started.
func (w *world) commandLine() *apitest.Client {
	w.t.Helper()
	var made api.TokenCreateOut
	w.lead.Call("token.create", nil, body{"label": "laptop", "workspaces": []string{apitest.PA}, "scopes": []string{"read", "write"},
		"expires_in_days": 30}).WantSuccess(w.t).JSON(w.t, &made)
	var s api.SessionStartOut
	w.Token(made.PersonalToken).Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PA: "owner"}, "install_id": clock.Secret(16), "host_label": "laptop",
		"client_version": "1.0.0"}).WantSuccess(w.t).JSON(w.t, &s)
	return w.Token(s.SessionToken)
}

// loopCall is the call a wait_loop warning gives: withdraw or cancel, the
// ticket and the wait.
var loopCall = regexp.MustCompile(`baton call (wait\.withdraw|wait\.cancel) key=(\S+) id=(\S+) --body '(.*)'\.$`)

// loopAsk is the wait whose end a wait_loop warning has its reader ask for.
var loopAsk = regexp.MustCompile(`, who added (\S+)'s wait on (\S+), to withdraw it`)

// ended is what a wait_loop warning tells by before its call, and sends the
// call as printed, as by. A warning that gives by no call is whole, and the
// wait it names is cancelled by lead, on the web.
func (w *world) ended(by *apitest.Client, v problem.Violation) string {
	w.t.Helper()
	if n := len(v.Detail); n > 1024 {
		w.t.Errorf("a warning of %d bytes; want at most 1 KB: %s", n, v.Detail)
	}
	at := loopCall.FindStringIndex(v.Detail)
	if v.Code != ticket.WarnWaitLoop || v.Field != "waits" || at == nil && !loopAsk.MatchString(v.Detail) {
		w.t.Fatalf("warning %+v; want a wait_loop on waits, with a call or whom to ask", v)
	}
	if at != nil {
		m := loopCall.FindStringSubmatch(v.Detail)
		var b body
		if err := json.Unmarshal([]byte(m[4]), &b); err != nil {
			w.t.Fatalf("the call's body %s: %v", m[4], err)
		}
		by.Call(m[1], apitest.P{"key": m[2], "id": m[3]}, b).WantSuccess(w.t)
		return v.Detail[:at[0]]
	}
	m := loopAsk.FindStringSubmatch(v.Detail)
	w.cancelWait(m[1], m[2])
	return v.Detail
}

// cancelWait cancels, as lead, k's open wait on on.
func (w *world) cancelWait(k, on string) {
	w.t.Helper()
	for _, r := range w.waits(k, "open") {
		if r.Target == on {
			w.lead.Call("wait.cancel", apitest.P{"key": k, "id": r.ID}, body{"expected_version": w.getWait(k, r.ID).Version,
				"reason": "It would never end."}).WantSuccess(w.t)
		}
	}
}

// TestLoopsMadeOtherwiseWarn (BAT-287; guard wait_loop_warned): a restore
// that opens the waits on a project again, and a new parent for a ticket
// that waits through another, are made though the tickets then wait on each
// other for ever; the answer says each step, the wait whose end breaks it
// and the call by which its reader ends it, which does break it, or, to a
// reader who may not end it, who can.
func TestLoopsMadeOtherwiseWarn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		const forEver = ": they wait on each other for ever. "
		cancel := func(who, on string) string {
			return "Cancel " + who + "'s wait on " + on + " to end this: "
		}
		want := func(what string, by *apitest.Client, got []problem.Violation, words ...string) {
			t.Helper()
			if len(got) != len(words) {
				t.Fatalf("%s: warnings %+v; want %d", what, got, len(words))
			}
			for i, v := range got {
				if said := w.ended(by, v); said != words[i] {
					t.Errorf("%s: warning\n %s\nwant\n %s", what, said, words[i])
				}
			}
		}
		again := func(what, p string) {
			t.Helper()
			w.drop(p)
			want(what+", with the wait ended", w.lead, w.restore(p).Warnings)
		}

		// A wait on the project, dropped since, of a ticket in it now.
		p, x := w.project(""), w.ticket(w.impl, nil)
		w.added(w.impl, x, waitOn(p))
		w.drop(p)
		w.link(w.lead, x, linkTo("child-of", p))
		out := w.restore(p)
		if n := len(w.waits(x, "open")); n != 1 {
			t.Errorf("the restore left %s %d open waits; want its wait on %s", x, n, p)
		}
		want("a restore", w.lead, out.Warnings, inProject(p, x)+", and "+x+" waits on "+p+forEver+cancel(x, p))
		again("a restore", p)

		// Through a ticket outside it; the lead's own wait is the lead's to withdraw.
		p, x = w.project(""), w.ticket(w.impl, nil)
		k := w.ticket(w.impl, in(p, nil))
		w.added(w.lead, x, waitOn(p))
		w.drop(p)
		w.added(w.impl, k, waitOn(x))
		want("a restore through a third", w.lead, w.restore(p).Warnings,
			inProject(p, k)+", "+k+" waits on "+x+", and "+x+" waits on "+p+forEver+"Withdraw "+x+"'s wait on "+p+" to end this: ")
		again("a restore through a third", p)

		// The same restore as one of a batch, and as a hand-off's move.
		p, x = w.project(""), w.ticket(w.impl, nil)
		w.added(w.impl, x, waitOn(p))
		w.drop(p)
		w.link(w.lead, x, linkTo("child-of", p))
		direct := inProject(p, x) + ", and " + x + " waits on " + p + forEver + cancel(x, p)
		other := w.project("")
		w.drop(other)
		v, _ := w.version(p)
		ov, _ := w.version(other)
		var many api.ArcsMoveOut
		w.lead.Call("arcs.move", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("moves"), "moves": []any{
			body{"key": other, "to": "idea", "expected_version": ov, "reason": "Again."},
			body{"key": p, "to": "idea", "expected_version": v, "reason": "Again."}}}).WantSuccess(t).JSON(t, &many)
		if len(many.Moved) != 2 || len(many.Warnings) != 1 || many.Warnings[0].Field != "moves[1].waits" || !strings.HasPrefix(many.Warnings[0].Detail, direct) {
			t.Errorf("arcs.move: %+v; want both moved, and one warning on moves[1].waits\n %s", many, direct)
		}
		w.drop(p)
		v, _ = w.version(p)
		var handed api.HandoffWriteOut
		w.lead.Call("handoff.write", apitest.P{"key": p}, body{"idempotency_key": w.key("handoff"), "stopped_at": "The plan is agreed.",
			"transition": body{"expected_version": v, "to": "idea", "reason": "Again."}}).WantSuccess(t).JSON(t, &handed)
		want("handoff.write's move", w.lead, handed.Warnings, direct)

		// A new parent, from either end. Who may cancel the wait is told to,
		// a coordinator with that power as a person on the web; an agent, a
		// coordinator without it and a person on the command line are told
		// whom to ask, and given no call.
		for _, r := range []struct {
			who, kind string
			by        *apitest.Client
			powers    body
			may       bool
		}{
			{"a person on the web", "child-of", w.lead, nil, true},
			{"an agent", "parent-of", w.rev, nil, false},
			{"a person on the command line", "child-of", w.commandLine(), nil, false},
			{"a coordinator that may cancel no wait", "child-of", w.rev, body{"cancel_wait": false}, false},
			{"a coordinator that may cancel a wait", "child-of", w.rev, body{"cancel_wait": true}, true},
		} {
			if r.powers != nil {
				w.setConfig(apitest.PA, func(c map[string]any) { c["coordinators"] = body{"agents": []any{"rev-1"}, "powers": r.powers} })
			}
			p, k, x := w.project(""), w.ticket(w.impl, nil), w.ticket(w.impl, nil)
			w.added(w.impl, x, waitOn(p))
			w.added(w.impl, k, waitOn(x))
			from, to := k, p
			if r.kind == "parent-of" {
				from, to = p, k
			}
			end := "To end this, ask impl-1, who added " + x + "'s wait on " + p + ", to withdraw it, or a person on the web to cancel it."
			if r.may {
				end = cancel(x, p)
			}
			out := w.link(r.by, from, linkTo(r.kind, to))
			// The two waits stand: added again, each is answered as it is.
			if a := w.link(w.impl, k, linkTo("blocked-by", x)); !a.Existing {
				t.Errorf("%s: %s blocked by %s again is not the standing wait", r.who, k, x)
			}
			if a := w.added(w.impl, x, waitOn(p)); !a.Existing {
				t.Errorf("%s: %s waiting on %s again is not the standing wait", r.who, x, p)
			}
			if again := w.link(w.lead, from, linkTo(r.kind, to)); !again.Existing || len(again.Warnings) != 0 {
				t.Errorf("%s, %s again: %+v; want the parent it has, and no warning", r.who, r.kind, again)
			}
			want(r.who, r.by, out.Warnings, k+" waits on "+x+", "+x+" waits on "+p+", and "+inProject(p, k)+forEver+end)
		}

		// Ten tickets in the project wait on it: three told in full, five
		// named and the rest counted.
		p = w.project("")
		var all []string
		for range 10 {
			k := w.ticket(w.impl, nil)
			w.added(w.impl, k, waitOn(p))
			all = append(all, k)
		}
		w.drop(p)
		for _, k := range all {
			w.link(w.lead, k, linkTo("child-of", p))
		}
		got := w.restore(p).Warnings
		if len(got) != 4 {
			t.Fatalf("ten loops: %d warnings; want 3 and the rest in one", len(got))
		}
		rest := slices.Clone(all)
		drop := func(k string) { rest = slices.DeleteFunc(rest, func(x string) bool { return x == k }) }
		for _, v := range got[:3] {
			k := loopCall.FindStringSubmatch(v.Detail)[2]
			drop(k)
			if said, words := w.ended(w.lead, v), inProject(p, k)+", and "+k+" waits on "+p+forEver+cancel(k, p); said != words {
				t.Errorf("ten loops: warning\n %s\nwant\n %s", said, words)
			}
		}
		var named []string
		for _, m := range regexp.MustCompile(`(\S+)'s wait on `+p).FindAllStringSubmatch(got[3].Detail, -1) {
			named = append(named, m[1]+"'s wait on "+p)
			drop(m[1])
		}
		if words := "7 more loops like these go through " + p + ", until these end: " + strings.Join(named, ", ") + " and 2 more."; len(named) != 5 ||
			got[3].Detail != words || got[3].Code != ticket.WarnWaitLoop || len(rest) != 2 {
			t.Fatalf("ten loops: the last warning is\n %s\nwant\n %s\n%d of the ten unnamed; want 2", got[3].Detail, words, len(rest))
		}
		// Three more ended, four are left.
		for _, k := range all[3:6] {
			w.cancelWait(k, p)
		}
		w.drop(p)
		if got = w.restore(p).Warnings; len(got) != 4 || got[3].Detail != "1 more loop like these goes through "+p+", until this ends: "+all[9]+"'s wait on "+p+"." {
			t.Errorf("four loops: warnings %+v; want 3 and the last by its wait", got)
		}
		w.Check(t)
	})
}

// TestWaitLoopStatements (BAT-287): what the two add to a command under the
// workspace's lock: two statements a step, however many tickets the project
// holds, and one for the workspace's config where a ticket on the way has a
// parent or another waits on it.
func TestWaitLoopStatements(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a := w.project("")
		b := w.project(a)
		loose, target, k, x := w.ticket(w.impl, nil), w.ticket(w.impl, nil), w.ticket(w.impl, in(b, nil)), w.ticket(w.impl, nil)
		for range 5 {
			w.ticket(w.impl, in(b, nil))
		}
		w.added(w.impl, x, waitOn(a))
		w.statements("a wait of a ticket alone", 2, func(c *core.Cmd, ref func(string) *ticket.Ref) (any, error) {
			p, err := ticket.WaitLoop(c, ref(loose), ref(target).ID)
			return p, noProblem(p, err)
		})
		// k, its effort, the project and the ticket that waits on it.
		w.statements("a wait of a ticket two projects down", 9, func(c *core.Cmd, ref func(string) *ticket.Ref) (any, error) {
			p, err := ticket.WaitLoop(c, ref(k), ref(target).ID)
			return p, noProblem(p, err)
		})
		w.statements("a new parent for a ticket two projects down", 9, func(c *core.Cmd, ref func(string) *ticket.Ref) (any, error) {
			vs, err := ticket.LoopWarnings(c, ref(k))
			if len(vs) > 0 {
				return vs, fmt.Errorf("warnings %+v", vs)
			}
			return vs, err
		})
	})
}

func noProblem(p *problem.Problem, err error) error {
	if err == nil && p != nil {
		return p
	}
	return err
}
