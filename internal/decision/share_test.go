package decision_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/decision"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// share sends decision.share as c at the decision's current version.
func (w *world) share(c *apitest.Client, key, level string, confirm bool, to ...string) *apitest.Response {
	w.t.Helper()
	b := body{"idempotency_key": w.key("share"), "expected_version": w.get(w.lead, key).Version, "to": to, "level": level}
	if confirm {
		b["confirm"] = true
	}
	return c.Call("decision.share", apitest.P{"key": key}, b)
}

// lean sends decision.lean as c.
func (w *world) lean(c *apitest.Client, key, option, line string) *apitest.Response {
	w.t.Helper()
	return c.Call("decision.lean", apitest.P{"key": key}, body{"idempotency_key": w.key("lean"), "option": option, "line": line})
}

// decideRows returns c's needs.get Decide rows for key, and Decide's count.
func (w *world) decideRows(c *apitest.Client, key string) ([]api.OwedRow, int) {
	w.t.Helper()
	var out api.NeedsGetOut
	c.CallQuery("needs.get", nil, map[string][]string{"section": {"decide"}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	var rows []api.OwedRow
	for _, s := range out.Sections {
		for _, r := range s.Rows {
			if r.Object == key {
				rows = append(rows, r)
			}
		}
	}
	return rows, out.Counts.Decide
}

// TestShareWho (R406 part 4): its raiser, a person it asks and an admin
// share a decision; a member it does not ask is refused 403 not_raiser,
// and so is a share of an answered one (409). Guard share_who.
func TestShareWho(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pat := w.Human("pat", apitest.Member, "PA")
		w.Human("ann", apitest.Member, "PA")
		dee := w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, "PA")
		key := w.raise(w.impl, w.request("scope", "pat", nil, nil)).Decision.Key
		w.share(dee, key, "weigh_in", false, "ann").WantProblem(t, http.StatusForbidden, problem.CodeNotRaiser)
		w.share(w.impl, key, "weigh_in", false, "role:designer").WantStatus(t, http.StatusOK)
		w.share(pat, key, "weigh_in", false, "ann").WantStatus(t, http.StatusOK)
		var out api.DecisionShareOut
		w.share(w.lead, key, "decide", false, "dee").WantStatus(t, http.StatusOK).JSON(t, &out)
		if !slices.Equal(out.Addressees, []string{"pat", "dee"}) || !slices.Equal(out.WeighsIn, []string{"role:designer", "ann"}) || !slices.Equal(out.Added, []string{"dee"}) {
			t.Errorf("lead's share: %+v; want pat and dee asked, designer and ann weighing in, dee added", out)
		}
		w.answered(pat, key, body{"kind": "option", "option": "A"})
		w.share(w.lead, key, "weigh_in", false, "dee").WantProblem(t, http.StatusConflict, problem.CodeDecisionClosed)
		w.Check(t)
	})
}

// TestShareDecide (R406 part 4): a share to decide adds each to whom it
// asks, and they count it as "for you, shared by lead"; one who may not
// answer the kind is refused as raise refuses them (422
// no_eligible_answerer, naming who may), as is an agent's handle and the
// raiser. Guards share_decide and addressee_may_answer.
func TestShareDecide(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pat := w.Human("pat", apitest.Member, "PA")
		dee := w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, "PA")
		key := w.raise(w.impl, w.request("scope", "lead", nil, nil)).Decision.Key
		if rows, _ := w.decideRows(dee, key); len(rows) != 0 {
			t.Errorf("dee's Decide before the share: %+v; want none", rows)
		}
		w.share(w.lead, key, "decide", false, "role:designer").WantStatus(t, http.StatusOK)
		if got := w.get(w.lead, key).Addressees; !slices.Equal(got, []string{"lead", "role:designer"}) {
			t.Errorf("after the share it asks %v; want lead and role:designer", got)
		}
		rows, n := w.decideRows(dee, key)
		if len(rows) != 1 || rows[0].For != "role" || rows[0].SharedBy != "lead" || rows[0].Lean || n != 1 {
			t.Errorf("dee's Decide: %+v, count %d; want one row for the role, shared by lead, counted", rows, n)
		}
		pd := w.raise(w.impl, w.request("product-direction", "lead", nil, nil)).Decision.Key
		p := w.share(w.lead, pd, "decide", false, "pat").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer)
		if len(p.Violations) != 1 || p.Violations[0].Field != "to[0]" {
			t.Errorf("pat to decide %s: %+v; want to[0] refused", pd, p.Violations)
		}
		w.share(w.lead, pd, "decide", false, "impl-1").WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		w.share(w.lead, key, "decide", false, "impl-1").WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		if rows, _ := w.decideRows(pat, key); len(rows) != 0 {
			t.Errorf("pat's Decide after designer's share: %+v; want none (scope asks lead and designer)", rows)
		}
		w.answered(dee, key, body{"kind": "option", "option": "B"})
		w.Check(t)
	})
}

// TestShareWeighIn (R406 part 4): a share to weigh in asks for a leaning,
// never an answer: the person counts it as "lead asks your view" until
// they lean, an answer from them is refused (403 weigh_in_only), one
// leaning each is kept and replaced, decision.get carries them by name,
// and the answer closes them (a later leaning is 409) and lists them.
// Guards weigh_in_only, lean_row and lean_closed.
func TestShareWeighIn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ines := w.HumanWithRoles("ines", apitest.Member, []string{"designer"}, "PA")
		omar := w.HumanWithRoles("omar", apitest.Member, []string{"designer"}, "PA")
		pat := w.Human("pat", apitest.Member, "PA")
		key := w.raise(w.impl, w.request("scope", "lead", nil, nil)).Decision.Key
		w.lean(ines, key, "B", "").WantProblem(t, http.StatusForbidden, problem.CodeNotAddressee)
		w.share(w.lead, key, "weigh_in", false, "role:designer").WantStatus(t, http.StatusOK)
		rows, n := w.decideRows(ines, key)
		if len(rows) != 1 || !rows[0].Lean || rows[0].SharedBy != "lead" || rows[0].OwedBy != "role:designer" || n != 1 {
			t.Errorf("ines's Decide: %+v, count %d; want one lean row, lead asks, counted", rows, n)
		}
		// The Decide tab's list holds what its count counts: decision.list
		// waiting_on=me lists it, marked lean, with who asks; the quiet
		// line (others) does not (review 38d, F2). Guard list_lean.
		listed := func(c *apitest.Client, others bool) []api.DecisionRow {
			t.Helper()
			q := map[string][]string{"waiting_on": {"me"}, "limit": {"50"}}
			if others {
				q["others"] = []string{"true"}
			}
			var out api.DecisionListOut
			c.CallQuery("decision.list", nil, q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out.Decisions
		}
		if l := listed(ines, false); len(l) != 1 || l[0].Key != key || l[0].WaitingFor != "lean" || l[0].SharedBy != "lead" {
			t.Errorf("ines's decision.list waiting_on=me: %+v; want %s, lean, shared by lead", l, key)
		}
		if l := listed(ines, true); len(l) != 0 {
			t.Errorf("ines's quiet line: %+v; want none", l)
		}
		w.answer(ines, key, body{"kind": "option", "option": "B"}).WantProblem(t, http.StatusForbidden, problem.CodeWeighInOnly)
		w.lean(pat, key, "B", "").WantProblem(t, http.StatusForbidden, problem.CodeNotAddressee)
		w.lean(ines, key, "Z", "").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		w.lean(ines, key, "A", "Quickest to build.").WantStatus(t, http.StatusOK)
		var out api.DecisionLeanOut
		w.lean(ines, key, "B", "It matches the shop's other empty pages.").WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Replaced != "A" {
			t.Errorf("ines's second leaning replaced %q; want A", out.Replaced)
		}
		w.lean(omar, key, "B", "").WantStatus(t, http.StatusOK)
		if rows, n := w.decideRows(ines, key); len(rows) != 0 || n != 0 {
			t.Errorf("ines's Decide after leaning: %+v, count %d; want none", rows, n)
		}
		if l := listed(ines, false); len(l) != 0 {
			t.Errorf("ines's decision.list after leaning: %+v; want none", l)
		}
		want := []api.DecisionLeaning{{By: "ines", Option: "B", Line: "It matches the shop's other empty pages."}, {By: "omar", Option: "B"}}
		got := w.get(w.lead, key).Leanings
		for i := range got {
			got[i].At = 0
		}
		if !slices.Equal(got, want) {
			t.Errorf("leanings %+v; want %+v", got, want)
		}
		w.answered(w.lead, key, body{"kind": "option", "option": "B"})
		w.lean(ines, key, "A", "").WantProblem(t, http.StatusConflict, problem.CodeDecisionClosed)
		if n := w.count(`SELECT COUNT(*) FROM event WHERE type = 'decision.answered' AND payload LIKE '%"leanings":[%"by":"ines"%'`); n != 1 {
			t.Errorf("the answer's event lists the leanings %d times; want 1", n)
		}
		w.Check(t)

		// Replay rebuilds the leanings from their events: a leaning whose
		// option or line was changed behind its event is reported, guard
		// replay_leanings (review 38d, F3).
		ctx := context.Background()
		tamper := func(what, do, undo string) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(ctx, do); err != nil {
				t.Fatal(err)
			}
			if err := decision.Replay(ctx, w.Store().R); err == nil || !strings.Contains(err.Error(), "leaning holds") {
				t.Errorf("%s: the check says %v", what, err)
			}
			if _, err := w.Store().W.ExecContext(ctx, undo); err != nil {
				t.Fatal(err)
			}
		}
		tamper("ines's option changed", "UPDATE leaning SET option_key = 'A' WHERE subject = 'decision' AND line <> ''",
			"UPDATE leaning SET option_key = 'B' WHERE subject = 'decision' AND line <> ''")
		tamper("ines's line changed", "UPDATE leaning SET line = 'Quickest to build.' WHERE subject = 'decision' AND line <> ''",
			"UPDATE leaning SET line = 'It matches the shop''s other empty pages.' WHERE subject = 'decision' AND line <> ''")
		if err := decision.Replay(ctx, w.Store().R); err != nil {
			t.Errorf("the check after the rows are put back: %v", err)
		}

		// A person asked to weigh in on a product-direction decision counts
		// it in needs.get's Decide as "lead asks your view", and
		// decision.list waiting_on=me lists it marked lean, never only on
		// the quiet line of decisions they may answer (BAT-201): an admin
		// whose role label is none of the kind's roles, and a member whose
		// label is the kind's role. Asked of any_human, the share makes such
		// an admin someone who weighs in too (R427): before it, no row and
		// no leaning; after it, counted, listed and leaning, never
		// answering.
		for _, c := range []struct {
			who, handle string
			access      apitest.Access
			label, to   string
			quiet       string // the kind of a decision asked of lead they may answer
		}{
			{"an admin labelled admin", "pat", apitest.Admin, "admin", "lead", "scope"},
			{"a member labelled owner", "ines", apitest.Member, "owner", "lead", "product-direction"},
			{"an admin labelled admin, asked of any_human", "pat", apitest.Admin, "admin", "any_human", "scope"},
		} {
			w := newWorld(t, engine)
			p, me := w.HumanWithRoles(c.handle, c.access, []string{c.label}, "PA"), c.handle
			shared := w.raise(w.impl, w.request("product-direction", c.to, nil, nil)).Decision.Key
			other := w.raise(w.impl, w.request(c.quiet, "lead", nil, nil)).Decision.Key
			if rows, _ := w.decideRows(p, shared); len(rows) != 0 {
				t.Errorf("%s: a Decide row before the share: %+v", c.who, rows)
			}
			w.lean(p, shared, "A", "").WantProblem(t, http.StatusForbidden, problem.CodeNotAddressee)
			w.share(w.lead, shared, "weigh_in", false, me).WantStatus(t, http.StatusOK)

			var out api.NeedsGetOut
			p.CallQuery("needs.get", nil, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			var got []string
			for _, s := range out.Sections {
				if s.Section != api.SectionDecide {
					continue
				}
				for _, r := range s.Rows {
					got = append(got, fmt.Sprintf("%s lean=%v shared_by=%s owed_by=%s", r.Object, r.Lean, r.SharedBy, r.OwedBy))
				}
				got = append(got, fmt.Sprintf("count=%d others=%d of=%v", s.Count, s.Others, s.OthersOf))
			}
			lean := shared + " lean=true shared_by=lead owed_by=" + me
			if fmt.Sprint(got) != fmt.Sprint([]string{lean, "count=1 others=1 of=[lead]"}) || out.Counts.Decide != 1 {
				t.Errorf("%s: needs.get's Decide: %q, counted %d; want %s, counted, and the other on the quiet line", c.who, got, out.Counts.Decide, lean)
			}
			list := func(others bool) string {
				t.Helper()
				q := map[string][]string{"waiting_on": {"me"}, "limit": {"50"}}
				if others {
					q["others"] = []string{"true"}
				}
				var l api.DecisionListOut
				p.CallQuery("decision.list", nil, q, nil).WantStatus(t, http.StatusOK).JSON(t, &l)
				var keys []string
				for _, d := range l.Decisions {
					keys = append(keys, d.Key+" "+d.WaitingFor+" "+d.SharedBy)
				}
				return fmt.Sprint(keys)
			}
			if got, want := list(false), fmt.Sprint([]string{shared + " lean lead"}); got != want {
				t.Errorf("%s: decision.list waiting_on=me: %s; want %s", c.who, got, want)
			}
			if got, want := list(true), fmt.Sprint([]string{other + " answer "}); got != want {
				t.Errorf("%s: the quiet line: %s; want %s", c.who, got, want)
			}
			w.answer(p, shared, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeWeighInOnly)
			w.lean(p, shared, "A", "").WantStatus(t, http.StatusOK)
			w.lean(p, other, "A", "").WantStatus(t, http.StatusForbidden)
			w.Check(t)
		}
	})
}

// TestShareWeighInFirstRows (R427): a weigh-in never waits behind Show
// more. Five decisions asked of lead, then a sixth row, lead asked to
// weigh in: needs.get's Decide lists all six. With a seventh asked of lead,
// the five come first, then the weigh-in, and Show 1 more holds only the
// seventh. A section read of five does the same, its next page holds the
// rest without the weigh-in again, and a read of fifty holds each once.
func TestShareWeighInFirstRows(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ines := w.HumanWithRoles("ines", apitest.Member, []string{"owner"}, "PA")
		var want []string
		for range 5 {
			want = append(want, w.raise(w.impl, w.request("scope", "lead", nil, nil)).Decision.Key)
		}
		lean := w.raise(w.impl, w.request("product-direction", "ines", nil, nil)).Decision.Key
		w.share(ines, lean, "weigh_in", false, "lead").WantStatus(t, http.StatusOK)
		want = append(want, lean+" lean")
		decide := func(q map[string][]string) (string, int, string) {
			t.Helper()
			var out api.NeedsGetOut
			w.lead.CallQuery("needs.get", nil, q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, s := range out.Sections {
				if s.Section != api.SectionDecide {
					continue
				}
				var got []string
				for _, r := range s.Rows {
					if r.Lean {
						r.Object += " lean"
					}
					got = append(got, r.Object)
				}
				return fmt.Sprint(got), s.More, s.NextCursor
			}
			return "", 0, ""
		}
		if got, more, _ := decide(nil); got != fmt.Sprint(want) || more != 0 {
			t.Errorf("lead's Decide: %s, %d more; want %v, none more", got, more, want)
		}
		seventh := w.raise(w.impl, w.request("scope", "lead", nil, nil)).Decision.Key
		if got, more, _ := decide(nil); got != fmt.Sprint(want) || more != 1 {
			t.Errorf("lead's Decide with a seventh: %s, %d more; want %v, 1 more", got, more, want)
		}
		got, more, next := decide(map[string][]string{"section": {"decide"}, "limit": {"5"}})
		if got != fmt.Sprint(want) || more != 1 || next == "" {
			t.Errorf("a section read of five: %s, %d more, next %q; want %v, 1 more, a next page", got, more, next, want)
		}
		if got, more, next := decide(map[string][]string{"section": {"decide"}, "limit": {"5"}, "cursor": {next}}); got != fmt.Sprint([]string{seventh}) || more != 0 || next != "" {
			t.Errorf("its next page: %s, %d more, next %q; want [%s] alone", got, more, next, seventh)
		}
		if got, _, _ := decide(map[string][]string{"section": {"decide"}, "limit": {"50"}}); got != fmt.Sprint(append(slices.Clone(want[:5]), lean+" lean", seventh)) {
			t.Errorf("a section read of fifty: %s; want every row once", got)
		}
		w.Check(t)
	})
}

// TestShareWeighInOther (R422): a weigh-in leans toward an option with its
// line, or toward Other with the person's own words, never both: neither,
// both, a line with other, blank words and words over 4,096 bytes are
// refused, each naming the fix. An Other leaning replaces an option's and
// is replaced in turn; decision.get, its card and the answer's event carry
// the words whole; replay rebuilds them and reports words changed behind
// their event.
func TestShareWeighInOther(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ines := w.HumanWithRoles("ines", apitest.Member, []string{"designer"}, "PA")
		omar := w.HumanWithRoles("omar", apitest.Member, []string{"designer"}, "PA")
		key := w.raise(w.impl, w.request("scope", "lead", nil, nil)).Decision.Key
		w.share(w.lead, key, "weigh_in", false, "role:designer").WantStatus(t, http.StatusOK)
		lean := func(c *apitest.Client, b body) *apitest.Response {
			t.Helper()
			b["idempotency_key"] = w.key("lean")
			return c.Call("decision.lean", apitest.P{"key": key}, b)
		}
		refused := func(b body, status int, code, field string) {
			t.Helper()
			p := lean(ines, b).WantProblem(t, status, code)
			if p.Field != field || p.Fix == "" {
				t.Errorf("%v: field %q, fix %q; want field %s and a fix", b, p.Field, p.Fix, field)
			}
		}
		refused(body{}, http.StatusBadRequest, problem.CodeValidationFailed, "option")
		refused(body{"option": "B", "other": "Neither: a link to the shop."}, http.StatusBadRequest, problem.CodeValidationFailed, "other")
		refused(body{"other": "Neither: a link to the shop.", "line": "Why not."}, http.StatusBadRequest, problem.CodeValidationFailed, "line")
		refused(body{"other": " \n "}, http.StatusBadRequest, problem.CodeValidationFailed, "other")
		refused(body{"other": strings.Repeat("€", 1400)}, http.StatusRequestEntityTooLarge, problem.CodeTooLarge, "other")

		words := "Neither: show the shop's best seller,\nwith a link to add it."
		var out api.DecisionLeanOut
		lean(ines, body{"option": "A", "line": "Quickest to build."}).WantStatus(t, http.StatusOK)
		lean(ines, body{"other": words}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Option != "" || !out.Other || out.Replaced != "A" || out.ReplacedOther {
			t.Errorf("ines's Other leaning: %+v; want other, replacing A", out)
		}
		out = api.DecisionLeanOut{}
		lean(ines, body{"option": "B"}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Option != "B" || out.Other || out.Replaced != "" || !out.ReplacedOther {
			t.Errorf("ines's leaning after Other: %+v; want B, replacing other", out)
		}
		lean(ines, body{"other": words}).WantStatus(t, http.StatusOK)
		long := strings.Repeat("A longer thought on the empty cart. ", 100)
		lean(omar, body{"other": long}).WantStatus(t, http.StatusOK)
		want := []api.DecisionLeaning{{By: "ines", Other: words}, {By: "omar", Other: long}}
		got := w.get(w.lead, key).Leanings
		for i := range got {
			got[i].At = 0
		}
		if !slices.Equal(got, want) {
			t.Errorf("leanings %+v; want %+v", got, want)
		}
		var card api.DecisionGetOut
		w.lead.CallQuery("decision.get", apitest.P{"key": key}, map[string][]string{"view": {"card"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &card)
		if l := card.Decision.Leanings; len(l) != 2 || l[1].Other != long {
			t.Errorf("the card's leanings %+v; want omar's words whole", l)
		}
		w.answered(w.lead, key, body{"kind": "option", "option": "B"})
		if n := w.count(`SELECT COUNT(*) FROM event WHERE type = 'decision.answered' AND payload LIKE '%"leanings":[%"other":"Neither: show%'`); n != 1 {
			t.Errorf("the answer's event lists the Other words %d times; want 1", n)
		}
		w.Check(t)
		ctx := context.Background()
		if _, err := w.Store().W.ExecContext(ctx, "UPDATE leaning SET other = 'Something else.' WHERE subject = 'decision' AND other LIKE 'Neither%'"); err != nil {
			t.Fatal(err)
		}
		if err := decision.Replay(ctx, w.Store().R); err == nil || !strings.Contains(err.Error(), "leaning holds") {
			t.Errorf("ines's words changed behind their event: the check says %v", err)
		}
	})
}

// TestShareWeighInEscalates (R406 parts 1 and 4): a weigh-in narrows only
// the path where others may answer, never escalation's. An admin asked to
// weigh in is refused an answer and counts a leaning until the decision
// escalates; then it is an answer row, and they answer. So too when that
// admin is the workspace's only one, whom nothing else lets settle it
// (review 38d, F4). Guard weigh_in_escalated.
func TestShareWeighInEscalates(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		// ops-1, an admin without role owner, asked to weigh in on a
		// product-direction decision asked of role:owner.
		w := newWorld(t, engine)
		admin := w.Human("ops-1", apitest.Admin, "PA")
		key := w.raise(w.impl, w.request("product-direction", "role:owner", nil, w.withDefault(time.Hour, "apply_default", nil))).Decision.Key
		w.share(w.lead, key, "weigh_in", false, "ops-1").WantStatus(t, http.StatusOK)
		w.answer(admin, key, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeWeighInOnly)
		if rows, n := w.decideRows(admin, key); len(rows) != 1 || !rows[0].Lean || n != 1 {
			t.Errorf("ops-1's Decide before escalation: %+v, count %d; want one lean row, counted", rows, n)
		}
		w.Clock.Advance(time.Hour + time.Second)
		w.tick()
		if rows, n := w.decideRows(admin, key); len(rows) != 1 || rows[0].Lean || rows[0].SharedBy != "" || n != 1 {
			t.Errorf("ops-1's Decide after escalation: %+v, count %d; want one answer row, counted", rows, n)
		}
		w.answered(admin, key, body{"kind": "option", "option": "A"})
		w.Check(t)

		// lead, the workspace's only admin, asked by impl-1 to weigh in on
		// a scope decision asked of pat, who stays silent.
		w2 := newWorld(t, engine)
		w2.Human("pat", apitest.Member, "PA")
		k2 := w2.raise(w2.impl, w2.request("scope", "pat", nil, w2.withDefault(time.Hour, "apply_default", nil))).Decision.Key
		w2.share(w2.impl, k2, "weigh_in", false, "lead").WantStatus(t, http.StatusOK)
		w2.answer(w2.lead, k2, body{"kind": "option", "option": "B"}).WantProblem(t, http.StatusForbidden, problem.CodeWeighInOnly)
		w2.Clock.Advance(time.Hour + time.Second)
		w2.tick()
		if d := w2.get(w2.lead, k2); d.State != api.DecisionOpen || d.EscalatedAt == 0 {
			t.Fatalf("%s after its deadline: %s, escalated_at %d; want open, escalated", k2, d.State, d.EscalatedAt)
		}
		w2.answered(w2.lead, k2, body{"kind": "option", "option": "B"})
		w2.Check(t)
	})
}

// TestShareWeighInCard (R406 part 4): the card of a ticket a decision
// blocks marks the one asked to weigh in on the decision lean, on the
// decision: board.get's card and ticket.list's row name its key in
// lean_on, so the For you chip opens the decision's card, not the ticket
// for its approval; the one it is addressed to owes the action, with no
// lean_on. Guard owed_lean_on.
func TestShareWeighInCard(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ines := w.HumanWithRoles("ines", apitest.Member, []string{"designer"}, "PA")
		tk := w.ticket()
		key := w.raise(w.impl, w.request("scope", "lead", []string{tk}, nil)).Decision.Key
		w.share(w.lead, key, "weigh_in", false, "ines").WantStatus(t, http.StatusOK)
		marks := func(c *apitest.Client) (card, row string) {
			t.Helper()
			var b api.BoardGetOut
			c.Call("board.get", apitest.P{"ws": "PA"}, nil).WantStatus(t, http.StatusOK).JSON(t, &b)
			for _, col := range b.Columns {
				for _, k := range col.Cards {
					if k.Key == tk {
						card = k.OwedByMe + " on " + k.LeanOn
					}
				}
			}
			var l api.TicketListOut
			c.CallQuery("ticket.list", apitest.P{"ws": "PA"}, map[string][]string{"limit": {"200"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &l)
			for _, r := range l.Tickets {
				if r.Key == tk {
					row = r.OwedByMe + " on " + r.LeanOn
				}
			}
			return card, row
		}
		if card, row := marks(ines); card != "lean on "+key || row != "lean on "+key {
			t.Errorf("ines's card for %s: %q, row %q; want lean on %s", tk, card, row, key)
		}
		if card, row := marks(w.lead); card != "decide on " || row != "decide on " {
			t.Errorf("lead's card for %s: %q, row %q; want decide, no lean_on", tk, card, row)
		}
	})
}

// TestShareConfirm (R406 part 4): a person's share to decide with confirm
// makes the sharer ratify the answer those shared with give, a person's
// answer on the web too, and the tickets it blocks wait until they do; an
// agent's share with confirm is refused. Guard confirm_ratifies.
func TestShareConfirm(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ines := w.HumanWithRoles("ines", apitest.Member, []string{"designer"}, "PA")
		tk := w.ticket()
		key := w.raise(w.impl, w.request("scope", "lead", []string{tk}, nil)).Decision.Key
		w.share(w.impl, key, "decide", true, "ines").WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision)
		w.share(w.lead, key, "decide", true, "role:designer").WantStatus(t, http.StatusOK)
		w.answered(ines, key, body{"kind": "option", "option": "B"})
		d := w.get(w.lead, key)
		if d.Ratification != api.RatificationPending || d.RatifiedBy != "lead" || !slices.Equal(d.Blocks, []string{tk}) {
			t.Errorf("after ines's answer: ratification %q by %q, blocks %v; want pending by lead, blocking %s", d.Ratification, d.RatifiedBy, d.Blocks, tk)
		}
		w.answered(w.lead, key, body{"kind": "ratify"})
		if d := w.get(w.lead, key); d.Ratification != api.RatificationRatified || len(d.Blocks) != 0 {
			t.Errorf("after lead ratifies: ratification %q, blocks %v; want ratified, none", d.Ratification, d.Blocks)
		}

		// I confirm on a share that asks no one new is refused, never
		// dropped: pat is asked already (review 38d, F5). Guard confirm_adds.
		pat := w.Human("pat", apitest.Member, "PA")
		k2 := w.raise(w.impl, w.request("scope", "lead", nil, nil)).Decision.Key
		w.share(w.lead, k2, "decide", false, "pat").WantStatus(t, http.StatusOK)
		version := w.get(w.lead, k2).Version
		p := w.share(w.lead, k2, "decide", true, "pat").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeConfirmAddsNoOne)
		if !strings.Contains(p.Detail, "Everyone named is asked "+k2+" already") || !strings.Contains(p.Detail, "confirm needs someone new") || p.Field != "confirm" {
			t.Errorf("the refusal: %q on %q", p.Detail, p.Field)
		}
		if d := w.get(w.lead, k2); d.Version != version {
			t.Errorf("the refused share changed the version: %d, was %d", d.Version, version)
		}
		w.answered(pat, k2, body{"kind": "option", "option": "B"})
		if d := w.get(w.lead, k2); d.State != api.DecisionAnswered || d.Ratification != "" {
			t.Errorf("after pat's answer: %s, ratification %q; want answered, none asked", d.State, d.Ratification)
		}
		w.Check(t)
	})
}

// weighsIn sets kind's weighs_in in the config change.
func weighsIn(kind string, entries ...string) func(*workflow.Config) {
	return func(c *workflow.Config) {
		for i := range c.DecisionKinds {
			if c.DecisionKinds[i].Name == kind {
				c.DecisionKinds[i].WeighsIn = entries
			}
		}
	}
}

// TestWeighsInKind (R407, R406 part 4): a kind's weighs_in asks people
// and roles to weigh in on each raise of it, skipping whom it asks to
// decide and the raiser, with weighs_in_added naming them; they count it
// as "impl-1 asks your view". config.change refuses an entry that names
// no person or held role. Guards weighs_in_added and weighs_in_checked.
func TestWeighsInKind(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("pat", apitest.Member, "PA")
		dee := w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, "PA")
		for _, c := range []struct{ entry, says string }{
			{"impl-1", "weighs_in of 'scope' names impl-1: impl-1 is an agent: weighs_in names people and roles."},
			{"any_human", "Weighs in names people and roles; any_human is not one."},
			{"role:nobody", "No member who can write holds the role nobody."},
		} {
			p := w.tryConfig(weighsIn("scope", "pat", c.entry)).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeConfigInvalid)
			if len(p.Violations) != 1 || !strings.HasSuffix(p.Violations[0].Field, ".weighs_in[1]") || !strings.Contains(p.Violations[0].Detail, c.says) {
				t.Errorf("weighs_in %s: %+v; want weighs_in[1] refused: %s", c.entry, p.Violations, c.says)
			}
		}
		w.changeConfig(weighsIn("scope", "pat", "role:designer"))
		out := w.raise(w.impl, w.request("scope", "lead", nil, nil))
		var says string
		for _, v := range out.Warnings {
			if v.Code == decision.WarnWeighsInAdded && v.Field == "kind" {
				says = v.Detail
			}
		}
		if !strings.Contains(says, "Asked pat and role:designer to weigh in: a 'scope' decision asks their leaning") {
			t.Errorf("weighs_in_added: %q", says)
		}
		d := w.get(w.lead, out.Decision.Key)
		if len(d.Shared) != 2 || d.Shared[0].To != "pat" || d.Shared[1].To != "role:designer" || !d.Shared[1].ByKind || d.Shared[1].By != "impl-1" || d.Shared[1].Level != "weigh_in" {
			t.Errorf("shared %+v; want pat and role:designer to weigh in, by the kind, by impl-1", d.Shared)
		}
		if rows, _ := w.decideRows(dee, out.Decision.Key); len(rows) != 1 || !rows[0].Lean || rows[0].SharedBy != "impl-1" {
			t.Errorf("dee's Decide: %+v; want impl-1 asks dee's view", rows)
		}
		to := w.raise(w.impl, w.request("scope", "pat", nil, nil))
		if d := w.get(w.lead, to.Decision.Key); len(d.Shared) != 1 || d.Shared[0].To != "role:designer" {
			t.Errorf("a raise to pat shares %+v; want role:designer alone (pat decides)", d.Shared)
		}
		w.Check(t)
	})
}

// TestWeighsInKindChange (R407): a new kind's weighs_in asks its people
// too, on an amendment and on a reclassification, in place or by a
// successor, past those it is shared with already, with weighs_in_added;
// replay rebuilds every share from the events, and finds a row they do
// not say. Guards weighs_in_added and replay_shares.
func TestWeighsInKindChange(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("pat", apitest.Member, "PA")
		w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, "PA")
		w.changeConfig(weighsIn("scope", "pat", "role:designer"))
		w.changeConfig(weighsIn("product-direction", "pat"))
		said := func(ws []problem.Violation) string {
			for _, v := range ws {
				if v.Code == decision.WarnWeighsInAdded {
					return v.Detail
				}
			}
			return ""
		}
		parties := func(key string) (out []string) {
			for _, s := range w.get(w.lead, key).Shared {
				out = append(out, fmt.Sprintf("%s %s by %s kind=%v", s.To, s.Level, s.By, s.ByKind))
			}
			return out
		}
		// An amendment to scope: lead shared it with pat already, so the
		// kind asks role:designer alone.
		key := w.raise(w.impl, w.request("technical", "lead", nil, nil)).Decision.Key
		w.share(w.lead, key, "weigh_in", false, "pat").WantStatus(t, http.StatusOK)
		var am api.DecisionAmendOut
		w.impl.Call("decision.amend", apitest.P{"key": key}, body{"expected_version": w.get(w.lead, key).Version, "kind": "scope"}).
			WantStatus(t, http.StatusOK).JSON(t, &am)
		if got, want := parties(key), []string{"pat weigh_in by lead kind=false", "role:designer weigh_in by impl-1 kind=true"}; !slices.Equal(got, want) ||
			!strings.HasPrefix(said(am.Warnings), "Asked role:designer to weigh in") {
			t.Errorf("after the amendment: shared %v, warning %q; want %v", got, said(am.Warnings), want)
		}
		// An open decision reclassified in place.
		open := w.raise(w.impl, w.request("technical", "lead", nil, nil)).Decision.Key
		var rc api.DecisionReclassifyOut
		w.reclassify(w.lead, open, "product-direction").WantStatus(t, http.StatusOK).JSON(t, &rc)
		if got := parties(open); !slices.Equal(got, []string{"pat weigh_in by lead kind=true"}) || !strings.HasPrefix(said(rc.Warnings), "Asked pat to weigh in") {
			t.Errorf("reclassified in place: shared %v, warning %q", got, said(rc.Warnings))
		}
		// An answered one: its successor asks pat to weigh in.
		answered := w.raise(w.impl, w.request("technical", "role:reviewer", []string{w.ticket()}, nil)).Decision.Key
		w.answered(w.rev, answered, body{"kind": "option", "option": "B"})
		rc = api.DecisionReclassifyOut{}
		w.reclassify(w.lead, answered, "product-direction").WantStatus(t, http.StatusOK).JSON(t, &rc)
		if rc.Successor == nil {
			t.Fatalf("no successor: %+v", rc)
		}
		if got := parties(rc.Successor.Key); !slices.Equal(got, []string{"pat weigh_in by lead kind=true"}) || !strings.HasPrefix(said(rc.Warnings), "Asked pat to weigh in") {
			t.Errorf("the successor: shared %v, warning %q", got, said(rc.Warnings))
		}
		w.Check(t)
		// A share its events do not say: replay finds it.
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE shared_with SET confirm = 1 WHERE party = 'role:designer'"); err != nil {
			t.Fatal(err)
		}
		if err := decision.Replay(context.Background(), w.Store().R); err == nil || !strings.Contains(err.Error(), "role:designer") {
			t.Errorf("replay after a share's row changed: %v; want it named", err)
		}
	})
}
