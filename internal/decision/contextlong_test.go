package decision_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/decision"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// longWarnings is a reply's context_long warnings, its status checked.
func longWarnings(t *testing.T, r *apitest.Response, status int) []problem.Violation {
	t.Helper()
	r.WantStatus(t, status)
	var got struct {
		Warnings []problem.Violation `json:"warnings"`
	}
	r.JSON(t, &got)
	var out []problem.Violation
	for _, v := range got.Warnings {
		if v.Code == decision.WarnContextLong {
			out = append(out, v)
		}
	}
	return out
}

// wantLong says the warnings hold one context_long counting n characters
// as read, or none when n is 0.
func wantLong(t *testing.T, what string, got []problem.Violation, n int) {
	t.Helper()
	switch {
	case n == 0 && len(got) > 0:
		t.Errorf("%s: warns %+v; want no context_long", what, got)
	case n == 0:
	case len(got) != 1:
		t.Errorf("%s: %d context_long warnings %+v; want one", what, len(got), got)
	case got[0].Field != "fields.context" || got[0].Detail != decision.ContextLongDetail(n):
		t.Errorf("%s: warns %+v; want on fields.context, counting %d characters, with the writing rule", what, got[0], n)
	}
}

// A long context (R466, R467): decision.raise, and decision.amend when the
// context it leaves passes 600 characters, answer with one context_long on
// fields.context whose detail counts the characters and gives the writing
// rule, an agent's write and a person's alike; the write succeeds, under
// agent_checks: refuse too. Characters, not bytes: 600 two-byte letters
// are not warned. Guard decision_context_long.
func TestDecisionContextLong(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": "PA"}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.AgentChecks = "refuse"
		w.lead.Call("config.change", apitest.P{"ws": "PA"}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)

		raise := func(c *apitest.Client, context string) ([]problem.Violation, string) {
			t.Helper()
			r := w.tryRaise(c, w.request("", "role:owner", nil, body{"context": context}))
			v := longWarnings(t, r, http.StatusCreated)
			var out api.DecisionRaiseOut
			r.JSON(t, &out)
			return v, out.Decision.Key
		}
		at600, at601 := strings.Repeat("é", 600), strings.Repeat("é", 601)
		v, _ := raise(w.impl, at600)
		wantLong(t, "an agent's raise of 600 characters", v, 0)
		v, long := raise(w.impl, at601)
		wantLong(t, "an agent's raise of 601 characters", v, 601)
		v, theirs := raise(w.lead, strings.TrimSpace(strings.Repeat("Why now. ", 150)))
		wantLong(t, "a person's raise of 1,349 characters", v, 1349)
		if d := decision.ContextLongDetail(1349); !strings.HasPrefix(d, "The context is 1,349 characters as read") ||
			!strings.Contains(d, "plain words") || !strings.Contains(d, "decision.amend") {
			t.Errorf("the detail %q; want the count with its comma, plain words and decision.amend", d)
		}
		if w.get(w.lead, long).Context != at601 {
			t.Errorf("%s's context was not kept as written", long)
		}

		amend := func(c *apitest.Client, key string, b body) []problem.Violation {
			t.Helper()
			b["expected_version"] = w.get(w.lead, key).Version
			return longWarnings(t, c.Call("decision.amend", apitest.P{"key": key}, b), http.StatusOK)
		}
		wantLong(t, "an amendment leaving a long context", amend(w.impl, long, body{"options": options()}), 601)
		wantLong(t, "an amendment shortening it", amend(w.impl, long, body{"fields": body{"context": at600}}), 0)
		wantLong(t, "a person's amendment shortening theirs", amend(w.lead, theirs, body{"fields": body{"context": at600}}), 0)
		wantLong(t, "a person's amendment lengthening it", amend(w.lead, theirs, body{"fields": body{"context": at601 + "é"}}), 602)
		w.Check(t)
	})
}

// The count is of the context as a person reads it (R466): Markdown's
// marks, links' addresses and the pictures' references are not read. A
// context of 520 characters as read, with four pictures, bold leads and a
// link, passes 600 as written and is not warned; one of 601 as read, with
// the same pictures, is warned for 601. Guard decision_context_long_as_read.
func TestDecisionContextLongAsRead(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pa4 := w.ticket()
		var pics string
		for i := 0; i < 4; i++ {
			id := w.InsertAttachment(t, pa4, "image/png", 1280, 800, "impl-1")
			pics += fmt.Sprintf("\n\n![The payment step, view %d](attachment:%s)", i+1, id)
		}
		// lead is 43 characters as read, 47 as written; the link 35 as
		// read.
		const lead = "**What changes for you.** The field moves here."
		const link = " See [the measurements](https://example.org/notes/gift-cards/measurements) for the rest."
		read := func(text string) string { return lead + link + "\n\n" + text + pics }
		raise := func(context string) []problem.Violation {
			t.Helper()
			if n := len([]rune(context)); n <= decision.ContextLongMax {
				t.Fatalf("the context is %d characters as written; the case needs more than %d", n, decision.ContextLongMax)
			}
			return longWarnings(t, w.tryRaise(w.impl, w.request("", "role:owner", nil, body{"about": []string{pa4}, "context": context})), http.StatusCreated)
		}
		const read78 = 43 + 35
		wantLong(t, "520 characters as read, more as written", raise(read(strings.Repeat("a", 520-read78))), 0)
		wantLong(t, "601 characters as read", raise(read(strings.Repeat("a", 601-read78))), 601)
	})
}
