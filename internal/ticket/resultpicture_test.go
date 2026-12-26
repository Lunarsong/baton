package ticket_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestResultPictureWarned (R216; guard result_picture_warned): an agent
// that moves a ticket into review is asked for a picture of the result
// when a look was chosen on it from pictures and every image it holds is
// one the decision shows, by handoff.write's move too; a person's move, a
// project's, a move of a ticket with no look
// chosen, or with a picture of its own, and a move on within review say
// nothing. The move itself always stands.
func TestResultPictureWarned(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["limits"] = map[string]any{"workspace": 12} })
		impl := w.Agent("impl-1", "box-a", "implementer")
		shade := uint8(20)
		picture := func(key, name string) string {
			t.Helper()
			shade += 9
			var up api.AttachmentUploadOut
			w.lead.Upload(key, name, picturePNG(t, shade), apitest.UploadForm{IdempotencyKey: "u:" + key + name}).WantStatus(t, http.StatusCreated).JSON(t, &up)
			return up.Attachment.ID
		}
		// look asks lead which look key's card takes, a picture on each
		// option, or with context the one picture beside the words.
		look := func(key string, answered, context bool) {
			t.Helper()
			a, b := body{"key": "A", "label": "Pill", "explanation": "Rounded ends.", "trade_off": "Wider"}, body{"key": "B", "label": "Square", "explanation": "Square ends.", "trade_off": "Plain"}
			fields := body{"about": []string{key}}
			if context {
				fields["context"] = "The card as it is: ![Now](attachment:" + picture(key, "now.png") + ")"
			} else {
				a["images"] = []any{body{"image": "attachment:" + picture(key, "pill.png"), "caption": "Pill"}}
				b["images"] = []any{body{"image": "attachment:" + picture(key, "square.png"), "caption": "Square"}}
			}
			var dec api.DecisionRaiseOut
			impl.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"kind": "product-direction", "addressee": "lead", "idempotency_key": "look:" + key,
				"question": "Which look should the gift card take?", "options": []any{a, b},
				"recommendation": body{"option": "A", "reason": "It stands apart from the buttons."}, "fields": fields}).WantStatus(t, http.StatusCreated).JSON(t, &dec)
			if answered {
				w.lead.Call("decision.answer", apitest.P{"key": dec.Decision.Key}, body{"expected_version": dec.Decision.Version, "kind": "option", "option": "A", "idempotency_key": "chosen:" + key}).WantSuccess(t)
			}
		}
		// second is another decision on key once its look is chosen: after,
		// the picture of the result, in its context or on its first option.
		second := func(key, after string, onOption, answered bool) {
			t.Helper()
			a, b := body{"key": "A", "label": "Keep it"}, body{"key": "B", "label": "Change it"}
			fields := body{"about": []string{key}, "unrelated_to_all": true}
			if onOption {
				a["images"] = []any{body{"image": "attachment:" + after, "caption": "As built"}}
				b["images"] = []any{body{"image": "attachment:" + picture(key, "bolder.png"), "caption": "Bolder"}}
			} else {
				fields["context"] = "The card as it is: ![Now](attachment:" + after + ")"
			}
			var dec api.DecisionRaiseOut
			impl.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"kind": "product-direction", "addressee": "lead", "idempotency_key": "second:" + key,
				"question": "Is the gift card right as built?", "options": []any{a, b},
				"recommendation": body{"option": "A", "reason": "It matches the choice."}, "fields": fields}).WantStatus(t, http.StatusCreated).JSON(t, &dec)
			if answered {
				w.lead.Call("decision.answer", apitest.P{"key": dec.Decision.Key}, body{"expected_version": dec.Decision.Version, "kind": "option", "option": "B", "idempotency_key": "again:" + key}).WantSuccess(t)
			}
		}
		asked := func(out api.TicketTransitionOut) string {
			for _, v := range out.Warnings {
				if v.Code == ticket.WarnResultPicture {
					return v.Detail
				}
			}
			return ""
		}
		start := func() string {
			key := w.create(impl, apitest.PA, body{})
			w.walk(impl, key, "in-progress")
			return key
		}

		key := start()
		look(key, true, false)
		// A log beside the options' pictures shows no one the result.
		w.lead.Upload(key, "run.log", []byte("12 passed\n"), apitest.UploadForm{IdempotencyKey: "log:" + key}).WantStatus(t, http.StatusCreated)
		if got := asked(w.move(impl, key, "in-review", enter("in-review"))); !strings.Contains(got, "PA-D1") || !strings.Contains(got, "baton attach "+key+" ") {
			t.Errorf("a look chosen and no picture of the result: %q; want PA-D1 and the command", got)
		}
		if got := asked(w.move(impl, key, "awaiting-approval", nil)); got != "" {
			t.Errorf("on within review it is told again: %q", got)
		}

		for name, prepare := range map[string]func(string){
			"no decision and no picture":           func(string) {},
			"the look not chosen yet":              func(k string) { look(k, false, false) },
			"pictures only beside the words":       func(k string) { look(k, true, true) },
			"a picture of the result, uncited":     func(k string) { look(k, true, false); picture(k, "after.png") },
			"a picture with no decision beside it": func(k string) { picture(k, "after.png") },
			"the result in a later decision's context": func(k string) {
				look(k, true, false)
				second(k, picture(k, "after.png"), false, true)
			},
			"the result on a later decision's option, not answered yet": func(k string) {
				look(k, true, false)
				second(k, picture(k, "after.png"), true, false)
			},
		} {
			key := start()
			prepare(key)
			if got := asked(w.move(impl, key, "in-review", enter("in-review"))); got != "" {
				t.Errorf("%s: warned %q", name, got)
			}
		}

		// A hand-off that makes the move passes the reminder on.
		key = start()
		look(key, true, false)
		var hand api.HandoffWriteOut
		move := enter("in-review")
		move["to"], move["expected_version"] = "in-review", w.version(key)
		impl.Call("handoff.write", apitest.P{"key": key}, body{"idempotency_key": "ho:" + key, "stopped_at": "The card is built.",
			"summary": body{"expected_version": w.summaryVersion(key), "status": "Built, ready to be read."}, "transition": move}).WantSuccess(t).JSON(t, &hand)
		if len(hand.Warnings) != 1 || hand.Warnings[0].Code != ticket.WarnResultPicture {
			t.Errorf("a hand-off into review: warnings %+v; want %s alone", hand.Warnings, ticket.WarnResultPicture)
		}

		// A project's plan goes to review with nothing built yet.
		plan := w.Agent("plan-1", "box-p", "coordinator")
		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Gift cards"})
		w.move(w.lead, arc, "to-shape", nil)
		plan.Call("claim.take", apitest.P{"key": arc}, body{"move_to": "shaping", "expected_version": w.version(arc)}).WantSuccess(t)
		look(arc, true, false)
		if got := asked(w.move(plan, arc, "plan-review", nil)); got != "" {
			t.Errorf("a project's move into plan review is warned: %q", got)
		}

		// Another look chosen since: the picture it was chosen from is of
		// what was there before it.
		key = start()
		look(key, true, false)
		second(key, picture(key, "after.png"), true, true)
		if asked(w.move(impl, key, "in-review", enter("in-review"))) == "" {
			t.Error("a second look was chosen and nothing shows how it came out, and the move says nothing")
		}

		// A picture taken back is none.
		key = start()
		look(key, true, false)
		after := picture(key, "after.png")
		w.lead.Call("attachment.withdraw", apitest.P{"key": key, "id": after}, body{"idempotency_key": "back:" + key}).WantSuccess(t)
		if asked(w.move(impl, key, "in-review", enter("in-review"))) == "" {
			t.Error("the result's picture was withdrawn, and the move says nothing")
		}

		// A person reads the ticket and decides; no reminder for them.
		key = w.create(w.lead, apitest.PA, body{})
		w.walk(w.lead, key, "in-progress")
		look(key, true, false)
		if got := asked(w.move(w.lead, key, "in-review", enter("in-review"))); got != "" {
			t.Errorf("a person's move is warned: %q", got)
		}
		w.Check(t)
	})
}

// TestResultPicturePlan: on SQLite the reminder reads each picture's own
// references, never every decision's in the workspace.
func TestResultPicturePlan(t *testing.T) {
	w := newWorld(t, store.SQLite)
	rows, err := w.Store().R.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+ticket.ResultPictureSQL, 1, "t")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	own, plan := 0, ""
	for rows.Next() {
		var id, parent, x int
		var step string
		if err := rows.Scan(&id, &parent, &x, &step); err != nil {
			t.Fatal(err)
		}
		plan += step + "\n"
		if strings.Contains(step, "attachment_ref_attachment (workspace_id=? AND attachment_id=?)") {
			own++
		}
	}
	if err := rows.Err(); err != nil || own != 2 {
		t.Errorf("%d of the 2 reads go by the picture (%v):\n%s", own, err, plan)
	}
}
