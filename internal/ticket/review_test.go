package ticket_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// Tests for the independent review of slice 1.

// TestEmptyTableRowNotFilled: a required table field counts as filled only
// when a row holds a cell that is not blank, so in-review's verification
// cannot be passed with one empty row, or a row of blank cells; a real row
// passes (guard blank_rows; finding
// semantics-empty-table-row-satisfies-required-field).
func TestEmptyTableRowNotFilled(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, nil)
		w.walk(agent, key, "in-progress")
		v := w.version(key)
		for _, rows := range [][]any{
			{body{}},
			{body{"check": " ", "result": "", "evidence": "\t"}},
			{body{}, body{"check": ""}},
		} {
			p := w.try(agent, key, "in-review", body{"fields": body{"head_revision": "a1b2c3d", "verification": rows}}).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
			wantViolations(t, p, "required_fields_missing fields.verification")
			w.wantUnchanged(key, v)
		}
		w.move(agent, key, "in-review", body{"fields": body{"head_revision": "a1b2c3d",
			"verification": []any{body{"check": "unit tests", "result": "", "evidence": ""}}}})

		// Required fields stay filled: an update to a blank row empties it.
		p := w.update(agent, key, body{"fields": body{"verification": []any{body{"check": " "}}}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		wantViolations(t, p, "required_fields_missing fields.verification")
	})
}

// manyFields makes in-progress require n text fields whose names are 40
// characters, and returns their names.
func manyFields(w *world, n int) []string {
	var names []string
	w.setConfig(apitest.PA, func(cfg map[string]any) {
		fields := cfg["fields"].(map[string]any)
		var req []any
		for i := 0; i < n; i++ {
			name := fmt.Sprintf("f%02d_", i) + strings.Repeat("x", 36)
			names = append(names, name)
			fields[name] = map[string]any{"type": "text"}
			req = append(req, name)
		}
		state(w.t, cfg, "in-progress")["required_fields"] = req
	})
	return names
}

// TestManyRequiredFieldsListed: a move that misses many required fields
// still names as many of them as the 1.5 KB refusal holds. When the
// fix_call's body, which repeats them, cannot fit too, it goes first, and
// the violations it crowded out are put back; whatever is left out is
// counted, and the fix says how many are listed and names ticket.get, whose
// next_transitions lists every field the move still needs (guards
// fit_keeps_violations, fit_names_rest; finding
// semantics-refusal-fit-drops-every-missing-field; slice 1 ruling R14).
func TestManyRequiredFieldsListed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, n := range []int{12, 30} {
			w := newWorld(t, engine)
			names := manyFields(w, n)
			agent := w.Agent("impl-1", "box-a", "implementer")
			key := w.create(agent, apitest.PA, nil)
			w.move(agent, key, "ready", nil)
			agent.ClaimFirst(t, key, "in-progress") // a first claim assigns the agent (R367)
			v := w.version(key)
			r := w.try(agent, key, "in-progress", nil)
			p := wantRefusalFits(t, fmt.Sprintf("%d fields", n), r, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
			w.wantUnchanged(key, v)
			omitted := 0
			if o, ok := p.Extra["omitted"].(map[string]any); ok && o["violations"] != nil {
				omitted = int(o["violations"].(float64))
			}
			if len(p.Violations)+omitted != n {
				t.Fatalf("%d fields: %d listed and %d omitted", n, len(p.Violations), omitted)
			}
			for i, x := range p.Violations {
				if x.Field != "fields."+names[i] {
					t.Errorf("%d fields: violation %d names %s, want fields.%s", n, i, x.Field, names[i])
				}
			}
			bodyFields := 0
			if p.FixCall != nil && p.FixCall.Body != nil {
				if f, ok := p.FixCall.Body.(map[string]any)["fields"].(map[string]any); ok {
					bodyFields = len(f)
				}
			}
			switch {
			case bodyFields == n:
				// The fix_call corrects every one; violations may list fewer.
			case bodyFields != 0:
				t.Errorf("%d fields: the fix_call's body names %d of them", n, bodyFields)
			case len(p.Violations) < 8: // 8 of these fit beside the rest (measured)
				t.Errorf("%d fields: without a fix_call body, only %d violations are listed: %s", n, len(p.Violations), r.Body)
			}
			if omitted > 0 {
				want := fmt.Sprintf("violations lists %d of the %d;", len(p.Violations), n)
				if !strings.Contains(p.Fix, want) || (bodyFields == 0 && !strings.Contains(p.Fix, "ticket.get (GET /v1/tickets/"+key+") names them all, as the needs of in-progress in next_transitions.")) {
					t.Errorf("%d fields: fix %q does not say %q and where the rest are", n, p.Fix, want)
				}
			}
			// The pointer works: ticket.get's next_transitions names every
			// field the move still needs (slice 1 ruling R14).
			if bodyFields == 0 {
				needs := map[string]bool{}
				for _, tg := range w.get(agent, key, nil).NextTransitions {
					if tg.To == "in-progress" {
						for _, f := range tg.Needs {
							needs[f] = true
						}
					}
				}
				for _, name := range names {
					if !needs["fields."+name] {
						t.Errorf("%d fields: ticket.get's next_transitions does not name fields.%s for in-progress", n, name)
					}
				}
			}
			t.Logf("%d fields: %d bytes, %d violations listed, %d omitted, fix_call body names %d", n, len(r.Body), len(p.Violations), omitted, bodyFields)
		}
	})
}

// TestConflictYoursOnlyForOwnSession: a version conflict marks yours only
// the caller's own session's events. The same agent on another connection is
// another session: its change is not marked yours, and the fix names it as
// another session's to merge. The detail names the ticket by its key
// (guard yours_session; findings tests-demo-conflict-marks-other-connection-
// yours and semantics-yours-marks-other-sessions).
func TestConflictYoursOnlyForOwnSession(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		boxA := w.Agent("impl-1", "box-a", "implementer")
		boxB := w.Agent("impl-1", "box-b", "implementer")
		key := w.create(boxA, apitest.PA, nil)
		w.update(boxB, key, body{"expected_version": 1, "title": "Checkout flow: changed on box-b"}).WantStatus(t, http.StatusOK)

		p := w.update(boxA, key, body{"expected_version": 1, "title": "Checkout flow: changed on box-a"}).
			WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		if len(p.EventsSince) != 1 || p.EventsSince[0].Yours || p.EventsSince[0].Actor["host_label"] != "box-b" {
			t.Fatalf("box-a: events_since %s; want box-b's change, not marked yours", jsonOf(t, p.EventsSince))
		}
		if p.Detail != key+" is at version 2; you sent 1." {
			t.Errorf("detail %q; want it to name %s", p.Detail, key)
		}
		if !strings.HasPrefix(p.Fix, "Another session of impl-1 (on box-b, session ") || strings.Contains(p.Fix, "nothing is left to resend") {
			t.Errorf("box-a: fix %q; want another session's change to merge", p.Fix)
		}

		// box-b's own change, refused to box-b's stale resend, is yours.
		p = w.update(boxB, key, body{"expected_version": 1, "title": "Checkout flow: changed on box-b"}).
			WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		if len(p.EventsSince) != 1 || !p.EventsSince[0].Yours || !strings.Contains(p.Fix, "nothing is left to resend") {
			t.Errorf("box-b: events_since %s, fix %q; want its own change marked yours", jsonOf(t, p.EventsSince), p.Fix)
		}
	})
}

// TestHumanRolesOnEvent: a human's event records the role labels it held in
// the workspace at write time, since humans act with all their labels, so
// the log still shows which role authorised an allowed_roles move after the
// label is removed; the full feed shows them, the compact one leaves them
// out (guard human_roles; finding semantics-human-actor-records-no-role).
func TestHumanRolesOnEvent(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			guards, _ := edge(t, cfg, "in-review", "awaiting-approval")["guards"].(map[string]any)
			guards["allowed_roles"] = []any{"reviewer"}
		})
		qa := w.HumanWithRoles("qa-1", apitest.Member, []string{"reviewer"}, apitest.PA)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, nil)
		w.walk(agent, key, "in-review")
		w.move(qa, key, "awaiting-approval", nil)
		e := w.lastEvent(key)
		if got := jsonOf(t, e.Actor["roles"]); got != `["reviewer"]` {
			t.Fatalf("the move's actor %s; want roles [\"reviewer\"]", jsonOf(t, e.Actor))
		}
		if _, ok := w.events(key)[0].Actor["roles"]; ok {
			t.Errorf("an agent's event records roles: %s", jsonOf(t, w.events(key)[0].Actor))
		}
		// The label is removed later; the event keeps it.
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE membership SET role_labels = '[]' WHERE actor_id = ?",
			w.ActorID("qa-1")); err != nil {
			t.Fatal(err)
		}
		if got := jsonOf(t, w.lastEvent(key).Actor["roles"]); got != `["reviewer"]` {
			t.Errorf("after the label was removed: roles %s", got)
		}
		var full, compact struct {
			Events []struct {
				Actor map[string]any `json:"actor"`
			} `json:"events"`
		}
		w.lead.CallQuery("event.read", apitest.P{"ws": apitest.PA}, query("ticket", key, "full", "true"), nil).WantStatus(t, http.StatusOK).JSON(t, &full)
		w.lead.CallQuery("event.read", apitest.P{"ws": apitest.PA}, query("ticket", key), nil).WantStatus(t, http.StatusOK).JSON(t, &compact)
		n := len(full.Events)
		if n == 0 || n != len(compact.Events) || jsonOf(t, full.Events[n-1].Actor["roles"]) != `["reviewer"]` || compact.Events[n-1].Actor["roles"] != nil {
			t.Errorf("feed: full %s, compact %s", jsonOf(t, full.Events[n-1].Actor), jsonOf(t, compact.Events[n-1].Actor))
		}
	})
}
