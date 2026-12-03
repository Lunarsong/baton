package link_test

import (
	"net/http"
	"net/url"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestLinksAndParents (design 2; R149): typed links read from both ends
// ("duplicated by PA-9"); relates-to is stored once, its reverse add
// returning it; an external link names its address; blocks and blocked-by
// add ticket waits, and child-of and parent-of set a parent, neither with
// a link row; link.remove marks a link removed and parent clears a parent;
// ticket.list?parent= lists the children. Guard link_once.
func TestLinksAndParents(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a, b, c := w.ticket(w.impl, nil), w.ticket(w.impl, nil), w.ticket(w.impl, nil)
		dup := w.link(w.impl, a, body{"kind": "duplicates", "target": b})
		if dup.Link == nil {
			t.Fatalf("duplicates: %+v", dup)
		}
		from := w.links(b, "")
		if len(from.Links) != 1 || from.Links[0].Ticket != a || !from.Links[0].Reverse || from.Links[0].Kind != "duplicates" {
			t.Errorf("read from %s: %+v", b, from.Links)
		}
		rel := w.link(w.impl, a, body{"kind": "relates-to", "target": c})
		again := w.link(w.impl, c, body{"kind": "relates-to", "target": a})
		if !again.Existing || again.Link.ID != rel.Link.ID {
			t.Errorf("relates-to from its other end: %+v", again)
		}
		ext := w.link(w.impl, a, body{"kind": "external", "url": "https://git.example.org/acme/shop/pull/88", "url_kind": "pull_request"})
		w.addLink(w.impl, a, body{"kind": "external", "url": "https://name@git.example.org/x"}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		// blocks: c waits on a.
		blk := w.link(w.impl, a, body{"kind": "blocks", "target": c, "reason": "Needs the schema"})
		if blk.Wait == nil || blk.Link != nil {
			t.Fatalf("blocks: %+v", blk)
		}
		if n := w.count("SELECT COUNT(*) FROM wait WHERE kind = 'ticket' AND state = 'open'"); n != 1 {
			t.Errorf("%d open ticket waits", n)
		}
		// child-of and parent-of set a parent.
		ch := w.link(w.impl, b, body{"kind": "child-of", "target": a})
		if ch.Child == nil || ch.Child.Key != b {
			t.Fatalf("child-of: %+v", ch)
		}
		w.link(w.impl, a, body{"kind": "parent-of", "target": c})
		var list api.TicketListOut
		w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"parent": {a}}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if len(list.Tickets) != 2 {
			t.Errorf("%s's children: %+v", a, list.Tickets)
		}
		if l := w.links(a, ""); l.Children != 2 || len(l.Links) != 3 {
			t.Errorf("%s's links: %+v", a, l)
		}
		var tv api.TicketGetOut
		w.lead.CallQuery("ticket.get", apitest.P{"key": b}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &tv)
		if tv.Ticket.Parent != a || tv.Current.Links == nil || tv.Current.Links.Parent != a {
			t.Errorf("%s's parent: %q, links %+v", b, tv.Ticket.Parent, tv.Current.Links)
		}
		w.lead.CallQuery("ticket.get", apitest.P{"key": a}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &tv)
		if l := tv.Current.Links; l == nil || l.Children != 2 || len(l.Blocks) != 1 || l.Blocks[0] != c {
			t.Errorf("%s's links line: %+v", a, l)
		}
		// Removing: a link by id, a parent by "parent".
		w.lead.Call("link.remove", apitest.P{"key": a, "id": ext.Link.ID}, body{"expected_version": 1}).WantStatus(t, http.StatusOK)
		if l := w.links(a, "removed"); len(l.Links) != 1 || !l.Links[0].Removed {
			t.Errorf("removed: %+v", l.Links)
		}
		v := w.ticketVersion(b)
		w.impl.Call("link.remove", apitest.P{"key": b, "id": "parent"}, body{"expected_version": v}).WantStatus(t, http.StatusOK)
		var after api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": b}, nil).WantStatus(t, http.StatusOK).JSON(t, &after)
		if after.Ticket.Parent != "" {
			t.Errorf("the parent stayed: %q", after.Ticket.Parent)
		}
		w.Check(t)
	})
}

func (w *world) ticketVersion(key string) int64 {
	v, _ := w.version(key)
	return v
}

// TestNoCycleAnyRelation (I21; section 4): a ticket wait, a parent, or a
// supersedes or duplicates link that would close a cycle of its own
// relation is refused, 422 dependency_cycle with its path, storing no row
// and no event; a ticket's link or wait on itself included. One combined
// graph is not checked: a parent may wait on its child. Guards cycle_waits,
// cycle_parent and cycle_links.
func TestNoCycleAnyRelation(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a, b, c := w.ticket(w.impl, nil), w.ticket(w.impl, nil), w.ticket(w.impl, nil)
		w.added(w.impl, a, body{"kind": "ticket", "target": b})
		w.added(w.impl, b, body{"kind": "ticket", "target": c})
		head := w.head(apitest.PA)
		p := w.addWait(w.impl, c, body{"kind": "ticket", "target": a}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDependencyCycle)
		if path, _ := p.Extra["path"].([]any); len(path) != 4 || path[0] != c || path[3] != c {
			t.Errorf("the wait cycle's path: %v", p.Extra["path"])
		}
		w.addWait(w.impl, a, body{"kind": "ticket", "target": a}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDependencyCycle)
		w.addLink(w.impl, a, body{"kind": "blocks", "target": c}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDependencyCycle)
		// Parents.
		w.link(w.impl, b, body{"kind": "child-of", "target": a})
		w.link(w.impl, c, body{"kind": "child-of", "target": b})
		w.addLink(w.impl, a, body{"kind": "child-of", "target": c}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDependencyCycle)
		w.addLink(w.impl, a, body{"kind": "parent-of", "target": a}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDependencyCycle)
		// Supersedes and duplicates, drawn from the obsolete to the
		// canonical ticket.
		w.link(w.impl, a, body{"kind": "duplicates", "target": b})
		w.link(w.impl, c, body{"kind": "supersedes", "target": b})
		w.addLink(w.impl, c, body{"kind": "duplicates", "target": a}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDependencyCycle)
		w.addLink(w.impl, a, body{"kind": "supersedes", "target": a}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDependencyCycle)
		// The relations are apart: a parent may wait on its child.
		d := w.ticket(w.impl, nil)
		w.link(w.impl, d, body{"kind": "child-of", "target": c})
		w.added(w.impl, c, body{"kind": "ticket", "target": d})
		if n := w.count("SELECT COUNT(*) FROM event WHERE workspace_id = (SELECT id FROM workspace WHERE key = 'PA') AND seq > ? AND type LIKE 'wait.%' AND payload LIKE ?",
			head, "%"+a+"%"); n != 0 {
			t.Errorf("a refused cycle recorded %d wait events naming %s", n, a)
		}
		w.Check(t)
	})
}

// TestLinkLimits: a ticket's 51st live link is refused, 422
// too_many_links, and the same live link added twice is returned. Guards
// too_many_links and link_once.
func TestLinkLimits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a := w.ticket(w.impl, nil)
		first := w.link(w.impl, a, body{"kind": "external", "url": "https://ci.example.org/runs/0"})
		if again := w.link(w.impl, a, body{"kind": "external", "url": "https://ci.example.org/runs/0"}); !again.Existing || again.Link.ID != first.Link.ID {
			t.Errorf("the same link: %+v", again)
		}
		for i := 1; i < api.LinksLiveMax; i++ {
			w.link(w.impl, a, body{"kind": "external", "url": "https://ci.example.org/runs/" + string(rune('a'+i%26)) + string(rune('a'+i/26))})
		}
		w.addLink(w.impl, a, body{"kind": "external", "url": "https://ci.example.org/runs/last"}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTooManyLinks)
		w.Check(t)
	})
}
