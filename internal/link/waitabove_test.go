package link_test

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// project makes a project in Idea, in the project under when one is named.
func (w *world) project(under string) string {
	w.t.Helper()
	return w.ticket(w.lead, in(under, body{"type": "arc"}))
}

// in adds the parent under to a create's body.
func in(under string, b body) body {
	if b == nil {
		b = body{}
	}
	if under != "" {
		b["parent"] = under
	}
	return b
}

// TestNoWaitOnTheProjectAbove (BAT-278; guard wait_above): a project cannot
// be finished while a ticket in it is open, so a ticket's wait on the
// project it is part of, or on one that project is part of, would never
// end. It is refused, with words that say why and what to do, wherever it
// could be made: by a new wait, and by a new parent for a ticket that waits
// on it already, or that holds a ticket that does. Nothing is recorded.
func TestNoWaitOnTheProjectAbove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		on := func(target string) body { return body{"kind": "ticket", "target": target} }
		link := func(kind, target string) body { return body{"kind": kind, "target": target} }
		// a holds the effort b; c is another effort of a.
		a := w.project("")
		b, c := w.project(a), w.project(a)
		// The words of a new wait, and of a new parent.
		part := func(who, on, through string) string {
			return who + " is part of " + on + through + ", so " + on + " cannot be finished while " + who + " is open: " + who + " would wait for ever."
		}
		moved := func(who, waits, child, parent, on string) string {
			return who + waits + ". With " + child + " part of " + parent + ", " + on + " could not be finished while " + who + " is open: " + who + " would wait for ever."
		}
		instead := func(string) string { return "Wait on the ticket whose work you need instead." }
		cancel := func(who string) string {
			return "Withdraw or cancel " + who + "'s wait on " + a + " first, or choose another parent."
		}
		cases := []struct {
			name string
			// make returns the call to refuse, the ticket that would wait for
			// ever and what the refusal says, and its path after that ticket.
			make func() (call func() *apitest.Response, who, detail string, path []string)
			fix  func(who string) string
		}{
			{"wait.add", func() (func() *apitest.Response, string, string, []string) {
				k := w.ticket(w.impl, in(a, nil))
				return func() *apitest.Response { return w.addWait(w.impl, k, on(a)) }, k, part(k, a, ""), []string{a}
			}, instead},
			{"link.add blocked-by", func() (func() *apitest.Response, string, string, []string) {
				k := w.ticket(w.impl, in(a, nil))
				return func() *apitest.Response { return w.addLink(w.impl, k, link("blocked-by", a)) }, k, part(k, a, ""), []string{a}
			}, instead},
			{"link.add blocks, from the project", func() (func() *apitest.Response, string, string, []string) {
				k := w.ticket(w.impl, in(a, nil))
				return func() *apitest.Response { return w.addLink(w.lead, a, link("blocks", k)) }, k, part(k, a, ""), []string{a}
			}, instead},
			{"claim.break's wait", func() (func() *apitest.Response, string, string, []string) {
				k := w.ticket(w.impl, in(a, nil))
				var held api.ClaimOut
				w.impl.Call("claim.take", apitest.P{"key": k}, body{}).WantSuccess(t).JSON(t, &held)
				return func() *apitest.Response {
					return w.lead.Call("claim.break", apitest.P{"key": k}, body{"expected_claim_id": held.Claim, "expected_claim_version": held.Version,
						"reason": "Needed elsewhere.", "wait": on(a)})
				}, k, part(k, a, ""), []string{a}
			}, instead},
			{"an effort's wait on its project", func() (func() *apitest.Response, string, string, []string) {
				return func() *apitest.Response { return w.addWait(w.lead, b, on(a)) }, b, part(b, a, ""), []string{a}
			}, instead},
			{"two levels up", func() (func() *apitest.Response, string, string, []string) {
				k := w.ticket(w.impl, in(b, nil))
				return func() *apitest.Response { return w.addWait(w.impl, k, on(a)) }, k, part(k, a, " (through "+b+")"), []string{a, b}
			}, instead},
			{"three levels up", func() (func() *apitest.Response, string, string, []string) {
				inner := w.project(b)
				k := w.ticket(w.impl, in(inner, nil))
				return func() *apitest.Response { return w.addLink(w.impl, k, link("blocked-by", a)) }, k, part(k, a, " (through "+inner+" and 1 more)"), []string{a, b, inner}
			}, instead},
			{"child-of", func() (func() *apitest.Response, string, string, []string) {
				k := w.ticket(w.impl, nil)
				w.added(w.impl, k, on(a))
				return func() *apitest.Response { return w.addLink(w.lead, k, link("child-of", a)) }, k, moved(k, " waits on "+a, k, a, a), []string{a}
			}, cancel},
			{"parent-of", func() (func() *apitest.Response, string, string, []string) {
				k := w.ticket(w.impl, nil)
				w.added(w.impl, k, on(a))
				return func() *apitest.Response { return w.addLink(w.lead, a, link("parent-of", k)) }, k, moved(k, " waits on "+a, k, a, a), []string{a}
			}, cancel},
			{"child-of an effort of the project it waits on", func() (func() *apitest.Response, string, string, []string) {
				k := w.ticket(w.impl, nil)
				w.added(w.impl, k, on(a))
				return func() *apitest.Response { return w.addLink(w.lead, k, link("child-of", c)) }, k, moved(k, " waits on "+a+", and "+c+" is part of "+a, k, c, a), []string{a, c}
			}, cancel},
			{"an effort that holds a ticket that waits", func() (func() *apitest.Response, string, string, []string) {
				e := w.project("")
				k := w.ticket(w.impl, in(e, nil))
				w.added(w.impl, k, on(a))
				return func() *apitest.Response { return w.addLink(w.lead, e, link("child-of", a)) }, k, moved(k, " (part of "+e+") waits on "+a, e, a, a), []string{a, e}
			}, cancel},
		}
		for _, tc := range cases {
			call, who, detail, path := tc.make()
			head := w.head(apitest.PA)
			res := call()
			if res.Status != http.StatusUnprocessableEntity {
				t.Errorf("%s: status %d; want 422", tc.name, res.Status)
				continue
			}
			if n := w.head(apitest.PA); n != head {
				t.Errorf("%s: refused, it recorded %d events", tc.name, n-head)
			}
			p := res.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDependencyCycle)
			if p.Detail != detail {
				t.Errorf("%s: detail\n %s\nwant\n %s", tc.name, p.Detail, detail)
			}
			if want := "Nothing was changed. " + tc.fix(who); p.Fix != want || p.Field != "target" {
				t.Errorf("%s: field %q, fix\n %s\nwant target and\n %s", tc.name, p.Field, p.Fix, want)
			}
			var got []string
			for _, k := range p.Extra["path"].([]any) {
				got = append(got, k.(string))
			}
			if want := append(append([]string{who}, path...), who); !slices.Equal(got, want) {
				t.Errorf("%s: path %v; want %v", tc.name, got, want)
			}
		}
		w.Check(t)
	})
}

// TestWaitsAroundAProjectStand (BAT-278): the waits that do end are left
// alone: on another ticket of the same project, a project's own wait on a
// ticket in it, one on a parent that is no project, which finishes with its
// tickets open, and one on a project the ticket is not part of. A wait that
// stands already, opened again when its project reopened, is answered when
// it is added again, and can be cancelled.
func TestWaitsAroundAProjectStand(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		on := func(target string) body { return body{"kind": "ticket", "target": target} }
		link := func(kind, target string) body { return body{"kind": kind, "target": target} }
		a, other := w.project(""), w.project("")
		one, two := w.ticket(w.impl, in(a, nil)), w.ticket(w.impl, in(a, nil))
		w.added(w.impl, one, on(two))
		w.added(w.impl, one, on(other))
		// A project waits on its own tickets, added from either end.
		w.added(w.lead, a, on(one))
		w.link(w.lead, two, link("blocks", a))
		waiting := w.ticket(w.impl, nil)
		w.added(w.lead, a, on(waiting))
		w.link(w.lead, waiting, link("child-of", a))
		// A ticket that waits on one project moves into another.
		loose := w.ticket(w.impl, nil)
		w.added(w.impl, loose, on(a))
		w.link(w.lead, loose, link("child-of", other))

		// A parent that is no project finishes with its ticket open, and so
		// holds no project above it open for that ticket.
		plain := w.ticket(w.impl, nil)
		under, late := w.ticket(w.impl, in(plain, nil)), w.ticket(w.impl, nil)
		ends := w.added(w.impl, under, on(plain))
		w.added(w.impl, late, on(plain))
		w.link(w.lead, late, link("child-of", plain))
		w.walk(plain, "done")
		if v := w.getWait(under, ends.Wait.ID); v.State != "satisfied" {
			t.Errorf("the wait on a parent that is no project, finished with its ticket open, is %s; want satisfied", v.State)
		}
		middle := w.ticket(w.impl, in(a, nil))
		w.added(w.impl, w.ticket(w.impl, in(middle, nil)), on(a))
		// So with a new parent: a parent that is no project comes between the
		// ticket that waits and the project, below the move and above it.
		holds := w.ticket(w.impl, nil)
		w.added(w.impl, w.ticket(w.impl, in(holds, nil)), on(a))
		w.link(w.lead, holds, link("child-of", a))
		inner, mover := w.project(middle), w.ticket(w.impl, nil)
		w.added(w.impl, mover, on(a))
		w.link(w.lead, mover, link("child-of", inner))

		// A dropped project ends a wait on it, whoever is part of it.
		why := body{"reason": "Not this season"}
		x := w.project("")
		w.move(w.lead, x, "dropped", why)
		kept := w.ticket(w.impl, nil)
		wait := w.added(w.impl, kept, on(x))
		if !wait.AlreadySatisfied {
			t.Errorf("a wait on a dropped project: %+v; want it satisfied at once", wait)
		}
		w.link(w.lead, kept, link("child-of", x))
		if out := w.added(w.impl, w.ticket(w.impl, in(x, nil)), on(x)); !out.AlreadySatisfied {
			t.Errorf("a wait of a dropped project's own ticket on it: %+v; want it satisfied at once", out)
		}

		// Restored, the project opens the wait again. It stands: adding it
		// again answers it, naming the same parent again changes nothing,
		// and a person cancels it.
		w.move(w.lead, x, "idea", why)
		stands := func(when string) {
			t.Helper()
			if v := w.getWait(kept, wait.Wait.ID); v.State != "open" {
				t.Errorf("%s: the wait on the restored project is %s; want open", when, v.State)
			}
		}
		stands("restored")
		if out := w.added(w.impl, kept, on(x)); !out.Existing || out.Wait.ID != wait.Wait.ID {
			t.Errorf("wait.add of the wait that stands: %+v; want it answered", out)
		}
		if out := w.link(w.impl, kept, link("blocked-by", x)); !out.Existing || out.Wait == nil || out.Wait.ID != wait.Wait.ID {
			t.Errorf("blocked-by of the wait that stands: %+v; want it answered", out)
		}
		if out := w.link(w.lead, kept, link("child-of", x)); !out.Existing {
			t.Errorf("child-of the parent it has: %+v; want it answered", out)
		}
		stands("added again")
		w.lead.Call("wait.cancel", apitest.P{"key": kept, "id": wait.Wait.ID}, body{"expected_version": w.getWait(kept, wait.Wait.ID).Version,
			"reason": "It would never end."}).WantSuccess(t)
		w.Check(t)
	})
}

// TestWaitAboveStatements (BAT-278): what the check adds to a command under
// the workspace's lock: one statement to a new ticket wait, two to a new
// parent, whatever the depth; more only where a wait on the project stands.
func TestWaitAboveStatements(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a := w.project("")
		b := w.project(a)
		deep, loose, target := w.ticket(w.impl, in(b, nil)), w.ticket(w.impl, nil), w.ticket(w.impl, nil)
		read := func(what string, want int, f func(c *core.Cmd, ref func(string) *ticket.Ref) (*problem.Problem, error)) {
			t.Helper()
			w.statements(what, want, func(c *core.Cmd, ref func(string) *ticket.Ref) (any, error) {
				p, err := f(c, ref)
				return p, noProblem(p, err)
			})
		}
		for _, key := range []string{loose, deep} {
			read("a wait of "+key, 1, func(c *core.Cmd, ref func(string) *ticket.Ref) (*problem.Problem, error) {
				return ticket.WaitAbove(c, ref(key), ref(target).ID)
			})
		}
		for _, parent := range []string{a, b} {
			read("a parent for "+loose, 2, func(c *core.Cmd, ref func(string) *ticket.Ref) (*problem.Problem, error) {
				return ticket.ParentAwaited(c, ref(loose), ref(parent))
			})
		}
	})
}

// statements runs f, which must answer no error, on a command of PA that
// only reads, and checks how many statements it sends; ref reads a ticket
// uncounted.
func (w *world) statements(what string, want int, f func(c *core.Cmd, ref func(string) *ticket.Ref) (any, error)) {
	w.t.Helper()
	ctx := context.Background()
	tx, err := w.Store().R.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		w.t.Fatal(err)
	}
	defer tx.Rollback()
	var ws int64
	if err := tx.QueryRowContext(ctx, "SELECT id FROM workspace WHERE key = ?", apitest.PA).Scan(&ws); err != nil {
		w.t.Fatal(err)
	}
	n := 0
	c := &core.Cmd{Ctx: ctx, Q: tx, WS: ws, WSKey: apitest.PA}
	ref := func(key string) *ticket.Ref {
		r, err := ticket.LoadRef(c, key)
		if err != nil {
			w.t.Fatal(err)
		}
		return r
	}
	if got, err := f(&core.Cmd{Ctx: ctx, Q: counted{tx, &n}, WS: ws, WSKey: apitest.PA}, ref); err != nil {
		w.t.Fatalf("%s: %v, %v; want it allowed", what, got, err)
	}
	w.t.Logf("%s: %d statements", what, n)
	if n != want {
		w.t.Errorf("%s: %d statements; want %d", what, n, want)
	}
}

// counted counts the statements a command sends.
type counted struct {
	store.Queryer
	n *int
}

func (c counted) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	*c.n++
	return c.Queryer.QueryContext(ctx, q, args...)
}

func (c counted) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	*c.n++
	return c.Queryer.QueryRowContext(ctx, q, args...)
}
