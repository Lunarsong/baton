package link_test

import (
	"net/http"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestFixedBy (find-step plan, sections 2 and 6; appendix B): fixed-by is
// drawn from the fixed ticket to the work that fixed it and joins I21's
// relation beside supersedes and duplicates. A fixed-by link that would
// close a cycle of them is refused 422 dependency_cycle, a link to itself
// included, and so is a duplicates link closing one through fixed-by, and
// a merge whose copied fixed-by link would close one (R437), which changes
// nothing. An agent's fixed-by link with no reason is refused 422
// required_fields_missing naming reason; a person's needs none; link.added
// records the reason. Guards cycle_fixed_by and fixed_by_reason.
func TestFixedBy(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a, b, c := w.ticket(w.impl, nil), w.ticket(w.impl, nil), w.ticket(w.impl, nil)
		p := w.addLink(w.impl, a, body{"kind": "fixed-by", "target": b}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		if len(p.Violations) != 1 || p.Violations[0].Field != "reason" {
			t.Errorf("an agent's fixed-by with no reason: %+v; want one violation naming reason", p.Violations)
		}
		if out := w.link(w.impl, a, body{"kind": "fixed-by", "target": b, "reason": "The rounding fix covers this total."}); out.Link == nil {
			t.Fatalf("fixed-by with a reason: %+v", out)
		}
		if n := w.count("SELECT COUNT(*) FROM event WHERE type = 'link.added' AND payload LIKE ?", "%The rounding fix covers this total.%"); n != 1 {
			t.Errorf("link.added events recording the reason: %d, want 1", n)
		}
		w.link(w.lead, b, body{"kind": "fixed-by", "target": c})
		// a fixed-by b fixed-by c: c fixed-by a, a fixed-by itself and c
		// duplicates a would each close a cycle.
		cycle := w.addLink(w.lead, c, body{"kind": "fixed-by", "target": a}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDependencyCycle)
		if path, _ := cycle.Extra["path"].([]any); len(path) != 4 || path[0] != c || path[3] != c {
			t.Errorf("the fixed-by cycle's path: %v; want %s, %s, %s, %s", cycle.Extra["path"], c, a, b, c)
		}
		w.addLink(w.lead, a, body{"kind": "fixed-by", "target": a}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDependencyCycle)
		w.addLink(w.lead, c, body{"kind": "duplicates", "target": a}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDependencyCycle)
		// d fixed-by v fixed-by o: merging d into o would copy o fixed-by v.
		d, v, o := w.ticket(w.impl, nil), w.ticket(w.impl, nil), w.ticket(w.impl, nil)
		w.link(w.lead, d, body{"kind": "fixed-by", "target": v})
		w.link(w.lead, v, body{"kind": "fixed-by", "target": o})
		ver, _ := w.version(d)
		head := w.head(apitest.PA)
		w.lead.Call("ticket.mark_duplicate", apitest.P{"key": d}, body{"idempotency_key": w.key("merge"), "expected_version": ver, "of": o,
			"reason": "Same failure as " + o}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDependencyCycle)
		if after := w.head(apitest.PA); after != head {
			t.Errorf("the refused merge moved the head from %d to %d", head, after)
		}
		w.Check(t)
	})
}
