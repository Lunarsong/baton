package item_test

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// handoff sends handoff.write as c with b, under a fresh idempotency key.
func (w *world) handoff(c *apitest.Client, key string, b body) *apitest.Response {
	w.t.Helper()
	b["idempotency_key"] = w.key("handoff")
	return c.Call("handoff.write", apitest.P{"key": key}, b)
}

// eventsAfter lists the types of a workspace's events after seq, in order.
func (w *world) eventsAfter(ws string, seq int64) []string {
	w.t.Helper()
	rows, err := w.Store().R.QueryContext(context.Background(), `SELECT e.type FROM event e JOIN workspace s ON s.id = e.workspace_id
		WHERE s.key = ? AND e.seq > ? ORDER BY e.seq`, ws, seq)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var typ string
		if err := rows.Scan(&typ); err != nil {
			w.t.Fatal(err)
		}
		out = append(out, typ)
	}
	return out
}

// reviewFields are what entering the Basic in-review state requires.
func reviewFields() body {
	return body{"head_revision": "a1b2c3d", "verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "run 12"}}}
}

// TestHandoffWriteOneCommand: handoff.write settles the writer's items,
// writes a hand-off that supersedes the current one, edits the summary and
// moves, in that order, as one command; a refused move writes nothing; the
// acknowledgement fits 200 bytes; the audit counts handoff.written as the
// hand-off entry's one creating event and rebuilds it (handoff_atomic,
// CT2D-G8).
func TestHandoffWriteOneCommand(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		mine := w.item(w.impl, tk, body{"text": "Add the migration"})
		w.walk(tk, "in-progress")
		var first api.HandoffWriteOut
		w.handoff(w.impl, tk, body{"stopped_at": "Migration drafted."}).WantStatus(t, http.StatusCreated).JSON(t, &first)
		v, sv := w.version(tk)
		head := w.head(apitest.PA)
		b := body{"stopped_at": "F3 fixed at 9c41e7a; CI green.", "next": []any{"Reviewer re-checks F3"}, "body": "Totals follow PA-D7.",
			"settle":     []any{body{"id": mine.Item.ID, "to": "keep"}},
			"summary":    body{"expected_version": sv, "status": "Ready for review."},
			"transition": body{"expected_version": v, "to": "in-review"}}
		p := w.handoff(w.impl, tk, b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		if !slices.ContainsFunc(p.Violations, func(x problem.Violation) bool { return x.Field == "transition.fields.head_revision" }) {
			t.Errorf("violations %+v", p.Violations)
		}
		if got := w.eventsAfter(apitest.PA, head); len(got) > 0 {
			t.Errorf("a refused hand-off recorded %v", got)
		}
		b["transition"].(body)["fields"] = reviewFields()
		r := w.handoff(w.impl, tk, b).WantStatus(t, http.StatusCreated)
		var out api.HandoffWriteOut
		r.JSON(t, &out)
		// The acknowledgement keeps 200 bytes; the notices beside it keep
		// their own (slice 3 plan, section 5).
		own, notices := r.OwnBytes()
		if len(own) > 200 || notices > 200 || out.Settled != 1 || out.Summary == nil || out.Summary.Version != sv+1 || out.Ticket.Version != v+1 ||
			out.Handoff == "" {
			t.Errorf("acknowledgement (%d bytes, notices %d) %s", len(own), notices, r.Body)
		}
		want := []string{"item.updated", "handoff.written", "summary.updated", "ticket.transitioned"}
		if got := w.eventsAfter(apitest.PA, head); !slices.Equal(got, want) {
			t.Errorf("events %v, want %v", got, want)
		}
		if n := w.count("SELECT COUNT(*) FROM entry WHERE id = ? AND state = 'superseded' AND superseded_by = ?", first.Handoff, out.Handoff); n != 1 {
			t.Errorf("the first hand-off is not superseded by the second")
		}
		w.Check(t)
	})
}

// TestHandoffOneOfNamesTransition (R208): handoff.write's move into done
// that fills none of done's field sets is refused naming each set's fields
// as the hand-off's body does, transition.fields.<name>, in the violation's
// field and in its one_of.
func TestHandoffOneOfNamesTransition(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			wf := cfg["workflow"].(map[string]any)
			wf["transitions"] = append(wf["transitions"].([]any), map[string]any{"from": []any{"in-progress"}, "to": "done"})
		})
		tk := w.ticket(w.impl, nil)
		w.walk(tk, "in-progress")
		v, _ := w.version(tk)
		p := w.handoff(w.impl, tk, body{"stopped_at": "Released.", "transition": body{"expected_version": v, "to": "done"}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		sets := [][]string{{"transition.fields.merged_revision"}, {"transition.fields.result_ref"}}
		var fields []string
		for _, x := range p.Violations {
			fields = append(fields, x.Field)
			if !reflect.DeepEqual(x.OneOf, sets) {
				t.Errorf("%s: one_of %v, want %v", x.Field, x.OneOf, sets)
			}
		}
		if !slices.Equal(fields, []string{"transition.fields.merged_revision", "transition.fields.result_ref"}) {
			t.Errorf("violations %+v", p.Violations)
		}
		w.Check(t)
	})
}

// TestHandoffWriteVersionCodes (R180, RI7): handoff.write's move without
// the ticket's expected_version is refused 428 version_required, and a move
// or a summary edit at a stale version 409 version_conflict, writing
// nothing; handoff.write declares both codes, so neither is an undeclared
// refusal, which fails any test.
func TestHandoffWriteVersionCodes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		w.walk(tk, "in-progress")
		_, old := w.version(tk)
		w.handoff(w.impl, tk, body{"stopped_at": "Migration drafted.", "summary": body{"expected_version": old, "status": "Migration drafted."}}).
			WantStatus(t, http.StatusCreated)
		v, sv := w.version(tk)
		head := w.head(apitest.PA)
		move := func(version any) body {
			m := body{"to": "in-review", "fields": reviewFields()}
			if version != nil {
				m["expected_version"] = version
			}
			return body{"stopped_at": "Ready for review.", "summary": body{"expected_version": sv, "status": "Ready for review."}, "transition": m}
		}
		w.handoff(w.impl, tk, move(nil)).WantProblem(t, http.StatusPreconditionRequired, problem.CodeVersionRequired)
		w.handoff(w.impl, tk, move(v-1)).WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		stale := move(v)
		stale["summary"].(body)["expected_version"] = old
		w.handoff(w.impl, tk, stale).WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		if got := w.eventsAfter(apitest.PA, head); len(got) > 0 {
			t.Errorf("refused hand-offs recorded %v", got)
		}
		w.handoff(w.impl, tk, move(v)).WantStatus(t, http.StatusCreated)
		w.Check(t)
	})
}

// TestHandoffSatisfiesRequiresHandoff: on an edge with requires_handoff an
// agent's move is refused with a fix_call to handoff.write, and that call,
// filled in, writes the hand-off before the move, so it passes
// (handoff_order).
func TestHandoffSatisfiesRequiresHandoff(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			e := edgeOf(t, cfg, "in-progress", "in-review")
			g, _ := e["guards"].(map[string]any)
			if g == nil {
				g = map[string]any{}
				e["guards"] = g
			}
			g["requires_handoff"] = true
		})
		tk := w.ticket(w.impl, nil)
		w.walk(tk, "in-progress")
		p := w.try(w.impl, tk, "in-review", nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeHandoffRequired)
		if p.FixCall == nil || p.FixCall.Method != http.MethodPost || p.FixCall.Path != "/v1/tickets/"+tk+"/handoff" {
			t.Fatalf("fix_call %+v", p.FixCall)
		}
		fb, _ := p.FixCall.Body.(map[string]any)
		move, _ := fb["transition"].(map[string]any)
		if move == nil || move["to"] != "in-review" || fb["stopped_at"] == nil {
			t.Fatalf("fix_call body %v", fb)
		}
		fb["stopped_at"] = "Ready for review."
		w.handoff(w.impl, tk, fb).WantStatus(t, http.StatusCreated)
		var got api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": tk}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Ticket.State != "in-review" {
			t.Errorf("state %s", got.Ticket.State)
		}
		w.Check(t)
	})
}
