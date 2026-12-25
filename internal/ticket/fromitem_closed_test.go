package ticket_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// fromStep sends ticket.create of a task as lead under arc, made from the
// step id, with a key of its own.
func (w *world) fromStep(arc, id, title string) *apitest.Response {
	w.t.Helper()
	w.keys++
	return w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": title, "parent": arc, "fields": body{"from_item": id},
		"summary": body{"goal": title + ", as the customer expects."}, "idempotency_key": fmt.Sprintf("PA:from-step:%d", w.keys)})
}

// setStep moves arc's step id into state as lead, with a reason for
// dropped.
func (w *world) setStep(arc, id, state string) {
	w.t.Helper()
	var it struct{ Item struct{ Version int64 } }
	w.lead.Call("item.get", apitest.P{"key": arc, "id": id}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &it)
	b := body{"expected_version": it.Item.Version, "state": state}
	if state == "dropped" {
		b["reason"] = "Not needed now."
	}
	w.lead.Call("item.update", apitest.P{"key": arc, "id": id}, b).WantStatus(w.t, http.StatusOK)
}

// TestFromItemStepClosed (R408; guard from_item_open): a ticket is made
// from an open step only: from a done or a dropped step ticket.create is
// refused 422 invalid_reference on fields.from_item, its fix saying to
// reopen the step first; ticket.update's move onto one says so too. An
// open step of the same arc makes one.
func TestFromItemStepClosed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		f := w.fromItemArc()
		w.setStep(f.arc, f.c, "dropped")
		w.setStep(f.arc, f.d, "done")
		for id, state := range map[string]string{f.c: "dropped", f.d: "done"} {
			p := stepRefused(t, "made from a "+state+" step", w.fromStep(f.arc, id, "Gift card in the receipt footer"), id+", a step of "+f.arc+", is "+state)
			if p != nil && !strings.Contains(p.Fix, "Reopen the step first") {
				t.Errorf("made from a %s step: the fix %q does not say to reopen the step first", state, p.Fix)
			}
			p = stepRefused(t, "moved onto a "+state+" step", w.moveStep(w.lead, f.child, id), id+", a step of "+f.arc+", is "+state)
			if p != nil && !strings.Contains(p.Fix, "reopen the step first") {
				t.Errorf("moved onto a %s step: the fix %q does not say to reopen the step first", state, p.Fix)
			}
		}
		w.fromStep(f.arc, f.b, "Refund to the gift card").WantStatus(t, http.StatusCreated)
	})
}

// TestFromItemArcClosed (R408; guard from_item_arc_closed): an arc that is
// done or dropped takes no new ticket from its steps, as it takes no new
// step: ticket.create from its open step and ticket.update's move onto one
// are refused 422 ticket_closed, naming the arc and its state; so is one
// from its done step, whose own refusal (reopen it) would not clear.
func TestFromItemArcClosed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		f := w.fromItemArc()
		w.setStep(f.arc, f.d, "done")
		for state, label := range map[string]string{"done": "Done", "dropped": "Dropped"} {
			w.setState(f.arc, state)
			want := f.arc + " is " + label
			for what, r := range map[string]*apitest.Response{
				"made from its step":      w.fromStep(f.arc, f.b, "Refund to the gift card"),
				"moved onto its step":     w.moveStep(w.lead, f.child, f.b),
				"made from its done step": w.fromStep(f.arc, f.d, "Gift card in the receipt footer"),
			} {
				p := r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTicketClosed)
				if p != nil && !strings.Contains(p.Detail, want) {
					t.Errorf("a %s arc, %s: the detail %q does not say %q", state, what, p.Detail, want)
				}
			}
		}
		w.setState(f.arc, "building")
		w.fromStep(f.arc, f.b, "Refund to the gift card").WantStatus(t, http.StatusCreated)
	})
}
