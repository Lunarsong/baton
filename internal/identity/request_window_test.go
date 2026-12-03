package identity_test

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRequestWindowGivesBack (BAT-14, R198): the window of 5 requests
// every 10 minutes from one address counts only those still pending. An
// approved or a denied request gives its place back, so four approved and
// one denied, one after the other from one address, never hold it back:
// a sixth and a seventh are taken.
func TestRequestWindowGivesBack(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		for i := 0; i < 5; i++ {
			d := &device{addr: "10.203.0.10", install: newInstall(), host: "box-" + itoa(i)}
			ask(t, w, d, askBody(d, "impl-"+itoa(i), true, map[string]string{apitest.PA: "implementer"}))
			if i == 4 {
				lead.Call("enrolment.deny", apitest.P{"id": d.out.Request.ID}, body{"reason": "Not this one"}).WantStatus(t, http.StatusOK)
				continue
			}
			approve(t, lead, d, body{"confirm": allTicks}).WantStatus(t, http.StatusOK)
		}
		for i := 5; i < 7; i++ {
			d := &device{addr: "10.203.0.10", install: newInstall(), host: "box-" + itoa(i)}
			ask(t, w, d, askBody(d, "impl-"+itoa(i), true, map[string]string{apitest.PA: "implementer"}))
		}
		w.Check(t)
	})
}

// TestRequestWindowGivesBackOnCommit (R202 F5): a request's place is given
// back only once its approval or denial has committed. Three requests wait
// from one address, and two more refused by the pending cap still take
// their places, so the window of 5 is full. An approval and a denial that
// fail before their commit give nothing back: the next request is refused
// by the window, not by the pending cap. Once the approval commits, a
// request is taken.
func TestRequestWindowGivesBackOnCommit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var armed atomic.Bool
		w := realWorld(t, engine, apitest.WithHooks(&core.Hooks{BeforeCommit: func(op string) {
			if armed.Load() && (op == "enrolment.approve" || op == "enrolment.deny") {
				panic("injected fault before the commit")
			}
		}}))
		w.AllowInternal()
		lead := w.Lead()
		const addr = "10.204.0.10"
		var ds []*device
		for i := 0; i < 3; i++ {
			d := &device{addr: addr, install: newInstall(), host: "box-" + itoa(i)}
			ds = append(ds, ask(t, w, d, askBody(d, "impl-"+itoa(i), true, map[string]string{apitest.PA: "implementer"})))
		}
		// refused asks once more from addr and returns the refusal's detail.
		refused := func(i int) string {
			t.Helper()
			d := &device{addr: addr, install: newInstall(), host: "box-" + itoa(i)}
			return w.Anonymous().From(addr).Call("enrolment.request", nil, askBody(d, "impl-"+itoa(i), true, map[string]string{apitest.PA: "implementer"})).
				WantProblem(t, http.StatusTooManyRequests, "rate_limited").Detail
		}
		const pendingCap, window = "may wait at once", "taken from one address"
		for i := 3; i < 5; i++ {
			if d := refused(i); !strings.Contains(d, pendingCap) {
				t.Fatalf("request %d: %q, want the pending cap's refusal", i, d)
			}
		}
		if d := refused(5); !strings.Contains(d, window) {
			t.Fatalf("with the window full: %q, want the window's refusal", d)
		}
		armed.Store(true)
		approve(t, lead, ds[0], body{"confirm": allTicks}).WantStatus(t, http.StatusInternalServerError)
		lead.Call("enrolment.deny", apitest.P{"id": ds[1].out.Request.ID}, body{"reason": "Not this one"}).WantStatus(t, http.StatusInternalServerError)
		armed.Store(false)
		for _, d := range ds[:2] {
			if s := card(t, lead, d.out.Request.ID).State; s != "pending" {
				t.Fatalf("the failed decision left request %s %s", d.out.Request.ID, s)
			}
		}
		if d := refused(6); !strings.Contains(d, window) {
			t.Fatalf("after a failed approval and denial: %q, want the window's refusal (a place was given back)", d)
		}
		approve(t, lead, ds[0], body{"confirm": allTicks}).WantStatus(t, http.StatusOK)
		next := &device{addr: addr, install: newInstall(), host: "box-7"}
		ask(t, w, next, askBody(next, "impl-7", true, map[string]string{apitest.PA: "implementer"}))
	})
}
