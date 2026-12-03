package decision_test

import (
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/decision"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDecisionQuestionCut (BAT-119): decision.raise, and decision.amend
// when it changes the question, warn question_cut on question when the
// question does not end with a question mark (closing quotes or brackets
// may follow it), and say it looks cut when it is at the 300-character
// limit, counted in characters as the schema counts them, and ends
// mid-word. The warning's detail ends with the fix that moves the
// background into fields.context. It never refuses, under agent_checks
// refuse too, and a person's raise gets it as an agent's does. Guard
// decision_question_cut.
func TestDecisionQuestionCut(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": "PA"}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.AgentChecks = "refuse"
		w.lead.Call("config.change", apitest.P{"ws": "PA"}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)

		// cut is the reply's question_cut warning, or nil.
		cut := func(what string, r *apitest.Response, status int) *problem.Violation {
			t.Helper()
			r.WantStatus(t, status)
			var got struct {
				Warnings []problem.Violation `json:"warnings"`
			}
			r.JSON(t, &got)
			for _, v := range got.Warnings {
				if v.Code == decision.WarnQuestionCut {
					return &v
				}
			}
			return nil
		}
		const plain, atLimit = `The question does not end with "?"`, "is 300 characters, the limit, and ends mid-word"
		want := func(what string, v *problem.Violation, words string) {
			t.Helper()
			switch {
			case words == "" && v != nil:
				t.Errorf("%s: warns %+v; want no question_cut", what, *v)
			case words != "" && v == nil:
				t.Errorf("%s: no question_cut; want one saying %q", what, words)
			case words != "" && (v.Field != "question" || !strings.Contains(v.Detail, words) || !strings.HasSuffix(v.Detail, api.QuestionFix)):
				t.Errorf("%s: warns %+v; want on question, saying %q and ending with the fix", what, *v, words)
			}
		}
		raise := func(c *apitest.Client, q string) *apitest.Response {
			b := w.request("", "role:owner", nil, nil)
			b["question"] = q
			return w.tryRaise(c, b)
		}

		// A question of 300 characters, more bytes, cut mid-word; one
		// character shorter, it is no longer at the limit.
		long := strings.Repeat("Quelle règle s'applique d'abord, la remise ou la carte cadeau ", 6)
		long = string([]rune(long)[:300])
		if !strings.HasSuffix(long, "ou la car") || utf8.RuneCountInString(long) != 300 || len(long) <= 300 {
			t.Fatalf("the long question is %q (%d characters, %d bytes)", long, utf8.RuneCountInString(long), len(long))
		}
		for _, c := range []struct {
			what, q, words string
		}{
			{"a question", "With a discount code and a gift card, which applies first?", ""},
			{"a question in quotes", `Which receipt line ships: "the discount first?"`, ""},
			{"a question in brackets", "Which receipt line ships (the discount first?) ", ""},
			{"a question, a space, then its closing quote", `Which receipt line ships: "the discount first? "`, ""},
			{"a question in bold", "Which receipt line ships, **the discount first?**", ""},
			{"a question in corner brackets", "どちらを先に適用しますか「割引ですか？」", ""},
			{"a question in full-width brackets", "どちらを先に適用しますか（割引ですか？）", ""},
			{"an interrobang", "Which applies first, the code or the card‽", ""},
			{"a question mark emoji", "Which applies first, the code or the card ❓", ""},
			{"no question mark", "With a discount code and a gift card, which applies first", plain},
			{"at the limit, mid-word", long, atLimit},
			{"one short of the limit, mid-word", string([]rune(long)[:299]), plain},
			{"at the limit, with a question mark", string([]rune(long)[:299]) + "?", ""},
		} {
			want(c.what, cut(c.what, raise(w.impl, c.q), http.StatusCreated), c.words)
		}
		want("a person's", cut("a person's", raise(w.lead, "Which applies first, the code or the card"), http.StatusCreated), plain)
		// decision.record does not warn: its question is the one already
		// decided. (decision.reclassify's reply carries no warnings.)
		want("a record", cut("record", w.lead.Call("decision.record", apitest.P{"ws": "PA"}, body{"idempotency_key": w.key("record"),
			"kind": "scope", "question": "Which applies first, the code or the card", "options": options(),
			"answer": body{"option": "A", "text": "The code."}, "source": "Planning call"}), http.StatusCreated), "")

		out := w.raise(w.impl, w.request("", "role:owner", nil, nil))
		amend := func(b body) *apitest.Response {
			b["expected_version"] = w.get(w.lead, out.Decision.Key).Version
			return w.impl.Call("decision.amend", apitest.P{"key": out.Decision.Key}, b)
		}
		want("an amendment cutting the question", cut("amend", amend(body{"question": long}), http.StatusOK), atLimit)
		want("an amendment resending it", cut("resend", amend(body{"question": long}), http.StatusOK), "")
		want("an amendment of the options", cut("options", amend(body{"options": options()}), http.StatusOK), "")
		want("an amendment ending it with a mark", cut("mark", amend(body{"question": "Which applies first?"}), http.StatusOK), "")
	})
}
