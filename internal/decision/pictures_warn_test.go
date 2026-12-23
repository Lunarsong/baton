package decision_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/decision"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDecisionPictureWarnings (R203): decision.raise, decision.amend and
// decision.record store a decision whose options' pictures do not line up,
// and answer with a warning: pictures_missing when an option has none and
// another has some, captions_out_of_order when two options show the
// captions they share in different orders; options that line up draw
// none. Each acknowledgement stays within its budget. Guard
// decision_picture_warnings.
func TestDecisionPictureWarnings(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		// Each decision has a ticket and pictures of its own, so none is
		// spared a picture that another shows (BAT-229).
		shoot := func() (string, []string) {
			tk := w.ticket()
			var shots []string
			for i := 0; i < 4; i++ {
				shots = append(shots, w.InsertAttachment(t, tk, "image/png", 1280, 800, "impl-1"))
			}
			return tk, shots
		}
		pa7, shots := shoot()
		desk, phone := "On a desktop", "On a phone"
		// uncited counts the pictures impl-1 attached in the last 6 hours
		// that the decision cites nowhere: R297's pictures_not_in_decision
		// then follows the R203 warning, sent whole after the budget as
		// bare_attachment is, so the acknowledgement less it fits (R298).
		want := func(what string, r *apitest.Response, code, field string, uncited int) {
			t.Helper()
			var got struct {
				Warnings []problem.Violation `json:"warnings"`
			}
			r.JSON(t, &got)
			if uncited > 0 {
				last := got.Warnings[len(got.Warnings)-1]
				if last.Code != problem.CodePicturesNotInDecision || !strings.Contains(last.Detail, fmt.Sprintf("none of %d pictures", uncited)) {
					t.Errorf("%s: last warning %+v; want %s for %d pictures", what, last, problem.CodePicturesNotInDecision, uncited)
				}
				// An agent's pictures_missing is sent whole too (R328).
				n := len(r.Body)
				for _, v := range got.Warnings {
					if v.Code == last.Code || v.Code == decision.WarnPicturesMissing {
						enc, _ := json.Marshal(v)
						n -= len(enc) + 1
					}
				}
				if n > api.DecisionAckMax {
					t.Errorf("%s: the acknowledgement less its whole warnings is %d bytes; the budget is %d", what, n, api.DecisionAckMax)
				}
				got.Warnings = got.Warnings[:len(got.Warnings)-1]
			} else {
				wantAck(t, what, r)
			}
			if code == "" && len(got.Warnings) != 0 || code != "" && (len(got.Warnings) != 1 ||
				got.Warnings[0].Code != code || got.Warnings[0].Field != field || got.Warnings[0].Detail == "") {
				t.Errorf("%s warns %+v; want %q on %s", what, got.Warnings, code, field)
			}
			if code == decision.WarnPicturesMissing && len(got.Warnings) > 0 && !strings.HasSuffix(got.Warnings[0].Detail, decision.PicturesFix) {
				t.Errorf("%s: pictures_missing says %q; want its fix, %q (R328)", what, got.Warnings[0].Detail, decision.PicturesFix)
			}
		}

		b := w.request("", "role:owner", nil, body{"about": []string{pa7}, "context": "Phones show the desktop view today."})
		b["options"] = pictureOptions([]body{pic(shots[0], desk, ""), pic(shots[1], phone, "")},
			[]body{pic(shots[2], desk, ""), pic(shots[3], phone, "")})
		raised := w.tryRaise(w.impl, b)
		want("lined up", raised, "", "", 0)
		var out api.DecisionRaiseOut
		raised.JSON(t, &out)

		pa8, own := shoot()
		b = w.request("", "role:owner", nil, body{"about": []string{pa8}, "context": "Phones show the desktop view today."})
		b["options"] = pictureOptions([]body{pic(own[0], desk, ""), pic(own[1], phone, "")}, nil)
		want("B with none", w.tryRaise(w.impl, b), decision.WarnPicturesMissing, "options[1].images", 2)

		pa9, own := shoot()
		b = w.request("", "role:owner", nil, body{"about": []string{pa9}, "context": "Phones show the desktop view today."})
		b["options"] = pictureOptions([]body{pic(own[0], desk, ""), pic(own[1], phone, "")},
			[]body{pic(own[3], phone, ""), pic(own[2], desk, "")})
		want("B's order", w.tryRaise(w.impl, b), decision.WarnCaptionsOrder, "options[1].images", 0)

		want("the amendment", w.impl.Call("decision.amend", apitest.P{"key": out.Decision.Key},
			body{"expected_version": w.get(w.lead, out.Decision.Key).Version, "options": pictureOptions(nil, []body{pic(shots[2], desk, "")})}),
			decision.WarnPicturesMissing, "options[0].images", 3)

		rec := body{"idempotency_key": w.key("record"), "kind": "product-direction", "question": "Which view ships first?",
			"options": pictureOptions([]body{pic(shots[0], desk, "")}, nil), "answer": body{"text": "The desktop view first."},
			"source": "Planning call", "fields": body{"about": []string{pa7}}}
		want("the record", w.lead.Call("decision.record", apitest.P{"ws": "PA"}, rec), decision.WarnPicturesMissing, "options[1].images", 0)
		w.Check(t)
	})
}
