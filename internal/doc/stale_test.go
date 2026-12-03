package doc_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/doc"
	"baton/internal/store"
	"baton/internal/testenv"
)

// staleWorld is lead, plan-1 (an agent with write) and a decision plan-1
// raised for lead; answering it changes what a section naming it says.
type staleWorld struct {
	*apitest.World
	t          *testing.T
	lead, plan *apitest.Client
	keys       int
}

func newStaleWorld(t *testing.T, engine store.Engine) *staleWorld {
	w := apitest.New(t, engine)
	return &staleWorld{World: w, t: t, lead: w.Lead(), plan: w.Agent("plan-1", "box-l", "coordinator", apitest.WithScopes("read", "write"))}
}

func (w *staleWorld) key(what string) string {
	w.keys++
	return fmt.Sprintf("%s-%d", what, w.keys)
}

// raise is a decision plan-1 raises for lead, by its key.
func (w *staleWorld) raise() string {
	w.t.Helper()
	var out api.DecisionRaiseOut
	w.plan.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("raise"), "kind": "technical",
		"addressee": apitest.LeadHandle, "question": "Which receipt does a guest get?",
		"options": []any{body{"key": "A", "label": "Email", "explanation": "Sent by email.", "trade_off": "Needs an address"},
			body{"key": "B", "label": "Page", "explanation": "Shown on the page.", "trade_off": "Lost on close"}},
		"recommendation": body{"option": "A", "reason": "Guests keep it."}}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Decision.Key
}

// answer is lead's answer to decision key.
func (w *staleWorld) answer(key string) {
	w.t.Helper()
	var d api.DecisionGetOut
	w.lead.Call("decision.get", apitest.P{"key": key}, nil).WantSuccess(w.t).JSON(w.t, &d)
	w.lead.Call("decision.answer", apitest.P{"key": key}, body{"expected_version": d.Decision.Version, "kind": "option",
		"option": "A", "idempotency_key": w.key("answer")}).WantStatus(w.t, http.StatusCreated)
}

// text is a document whose h2 (Flow) names d1 and h3 (Receipt) names d2.
func staleText(d1, d2 string) string {
	return "# Guest checkout\n\nThe design.\n\n## Flow\n\nAs " + d1 + " says.\n\n## Receipt\n\nAs " + d2 + " says.\n"
}

func (w *staleWorld) create(c *apitest.Client, text string) string {
	w.t.Helper()
	return create(w.t, c, w.key("doc"), "Guest checkout", text).Doc
}

func (w *staleWorld) flags(doc string) map[string]bool {
	w.t.Helper()
	var r api.DocReadOut
	w.lead.Call("doc.read", apitest.P{"ws": apitest.PA, "doc": doc}, nil).WantSuccess(w.t).JSON(w.t, &r)
	out := map[string]bool{}
	for _, o := range r.Outline {
		if o.Stale {
			out[o.ID] = true
		}
	}
	return out
}

// sorted is rows in order, as staleOf gives them.
func sorted(rows ...string) []string { slices.Sort(rows); return rows }

// staleOf is c's doc.stale, each row as doc/section/asked_by.
func staleOf(t *testing.T, c *apitest.Client) ([]string, api.DocStaleOut) {
	t.Helper()
	var s api.DocStaleOut
	c.Call("doc.stale", apitest.P{"ws": apitest.PA}, nil).WantSuccess(t).JSON(t, &s)
	var rows []string
	for _, r := range s.Sections {
		rows = append(rows, r.Doc+"/"+r.Section+"/"+r.AskedBy)
	}
	slices.Sort(rows)
	return rows, s
}

// TestRefsMarkSections (appendix A6, doc_refs_marks_sections): an answered decision
// marks the section that names it, and only that one, in the outline,
// doc.refs and doc.stale; a save of that section's text clears it.
func TestRefsMarkSections(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		d1, d2 := w.raise(), w.raise()
		doc := w.create(w.lead, staleText(d1, d2))
		if f := w.flags(doc); len(f) != 0 {
			t.Fatalf("before any answer the outline flags %v, want none", f)
		}
		w.answer(d1)
		if f := w.flags(doc); len(f) != 1 || !f["h2"] {
			t.Fatalf("after %s's answer the outline flags %v, want h2 alone", d1, f)
		}
		var refs api.DocRefsOut
		w.plan.CallQuery("doc.refs", apitest.P{"ws": apitest.PA}, map[string][]string{"kind": {"decision"}, "name": {d1}}, nil).
			WantSuccess(t).JSON(t, &refs)
		if len(refs.Sections) != 1 || refs.Sections[0].Section != "h2" || refs.Sections[0].Doc != doc {
			t.Errorf("doc.refs %s = %+v, want %s's h2 alone", d1, refs.Sections, doc)
		}
		rows, s := staleOf(t, w.lead)
		if !slices.Equal(rows, []string{doc + "/h2/"}) || !slices.Contains(s.Sections[0].Changed, d1+" answered") {
			t.Errorf("lead's doc.stale = %v %+v, want %s/h2 with %s answered", rows, s.Sections, doc, d1)
		}
		save(t, w.lead, doc, 1, strings.Replace(staleText(d1, d2), "As "+d1+" says.", "Email, as "+d1+" says.", 1))
		if f := w.flags(doc); len(f) != 0 {
			t.Errorf("after h2's save the outline flags %v, want none", f)
		}
		w.Check(t)
	})
}

// TestBatonAsksDocAgent (appendix A6, doc_agent_ask): Baton asks the
// document's agent to update its sections that need it; a document with no
// agent asks nobody; a person's ask reaches the agent it names, and the
// agent's proposal for those sections closes it.
func TestBatonAsksDocAgent(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		other := w.Agent("write-2", "box-w", "coordinator", apitest.WithScopes("read", "write"))
		d1 := w.raise()
		mine := w.create(w.plan, staleText(d1, "nothing"))
		leads := w.create(w.lead, staleText(d1, "nothing"))
		w.answer(d1)
		if rows, _ := staleOf(t, w.plan); !slices.Equal(rows, []string{mine + "/h2/"}) {
			t.Errorf("plan-1's doc.stale = %v, want its own document's h2 alone", rows)
		}
		if rows, _ := staleOf(t, other); len(rows) != 0 {
			t.Errorf("write-2's doc.stale = %v, want nothing: it is no document's agent", rows)
		}
		if rows, _ := staleOf(t, w.lead); !slices.Equal(rows, sorted(leads+"/h2/", mine+"/h2/")) {
			t.Errorf("lead's doc.stale = %v, want both documents' h2", rows)
		}
		ask := func(agent string, sections ...string) *apitest.Response {
			return w.lead.Call("doc.ask", apitest.P{"ws": apitest.PA, "doc": leads}, body{"idempotency_key": w.key("ask"),
				"agent": agent, "sections": sections, "note": "The receipt changed."})
		}
		ask(apitest.LeadHandle, "h3").WantProblem(t, http.StatusForbidden, "not_an_agent")
		ask("plan-1", "h9").WantProblem(t, http.StatusUnprocessableEntity, "doc_section_unknown")
		var out api.DocAskOut
		ask("plan-1", "h3").WantStatus(t, http.StatusCreated).JSON(t, &out)
		if !strings.HasPrefix(out.ID, "da_") || out.EventSeq == 0 {
			t.Errorf("doc.ask answered %+v, want an ask id and its event", out)
		}
		if rows, _ := staleOf(t, w.plan); !slices.Equal(rows, sorted(leads+"/h3/"+apitest.LeadHandle, mine+"/h2/")) {
			t.Errorf("after lead's ask plan-1's doc.stale = %v, want lead's h3 asked and its own h2", rows)
		}
		w.plan.Call("doc.propose", apitest.P{"ws": apitest.PA, "doc": leads}, body{"idempotency_key": w.key("propose"), "read": 1,
			"sections": []string{"h3"}, "text": strings.Replace(staleText(d1, "nothing"), "As nothing says.", "Sent by email.", 1),
			"reason": "The receipt is sent by email."}).WantStatus(t, http.StatusCreated)
		if rows, _ := staleOf(t, w.plan); !slices.Equal(rows, []string{mine + "/h2/"}) {
			t.Errorf("after its proposal plan-1's doc.stale = %v, want its own h2 alone: the proposal closes the ask", rows)
		}
		w.Check(t)
	})
}

// TestDocNoticeWithoutClaim (appendix A6, doc_notice): the document's
// agent, holding no claim, hears on its next call that sections need an
// update, and its digest carries the same line, within 80 bytes.
func TestDocNoticeWithoutClaim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		d1, d2 := w.raise(), w.raise()
		w.create(w.plan, staleText(d1, d2))
		w.answer(d1)
		w.answer(d2)
		const line = "docs: Baton asks you to update 2 sections in PA (doc.stale)"
		var reply struct {
			Notices []string `json:"notices"`
		}
		r := w.plan.Call("doc.list", apitest.P{"ws": apitest.PA}, nil).WantSuccess(t)
		if err := json.Unmarshal(r.Body, &reply); err != nil || !slices.Contains(reply.Notices, line) {
			t.Errorf("plan-1's reply carries notices %q, want %q", reply.Notices, line)
		}
		var d api.Digest
		w.plan.Call("digest.get", nil, nil).WantSuccess(t).JSON(t, &d)
		if d.Docs != line || len(d.Docs) > 80 {
			t.Errorf("plan-1's digest's docs line is %q, want %q within 80 bytes", d.Docs, line)
		}
		w.Check(t)
	})
}

// TestDocStaleSizes (appendix A3): doc.stale and doc.refs keep 3 KB, 20
// sections and then a count, at 40 sections with long headings.
func TestDocStaleSizes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		d1 := w.raise()
		var b strings.Builder
		b.WriteString("# " + strings.Repeat("Title words ", 10) + "\n\nIntro.\n")
		for i := 1; i <= 40; i++ {
			fmt.Fprintf(&b, "\n## Section %d %s\n\nAs %s says.\n", i, strings.Repeat("heading words ", 12), d1)
		}
		w.create(w.plan, b.String())
		w.answer(d1)
		_, s := staleOf(t, w.plan)
		var refs api.DocRefsOut
		w.plan.CallQuery("doc.refs", apitest.P{"ws": apitest.PA}, map[string][]string{"kind": {"decision"}, "name": {d1}}, nil).
			WantSuccess(t).JSON(t, &refs)
		sb, _ := json.Marshal(s)
		if len(sb) > 3<<10 || len(s.Sections) == 0 || len(s.Sections) > 20 || len(s.Sections)+s.More != 40 {
			t.Errorf("doc.stale: %d bytes, %d sections and %d more, want at most 3 KB and 20, 40 in all", len(sb), len(s.Sections), s.More)
		}
		rb, _ := json.Marshal(refs)
		if len(rb) > 3<<10 || len(refs.Sections) == 0 || len(refs.Sections)+refs.More != 40 {
			t.Errorf("doc.refs: %d bytes, %d sections and %d more, want at most 3 KB, 40 in all", len(rb), len(refs.Sections), refs.More)
		}
		w.Check(t)
	})
}

// TestDocListFlagsFit (R333): doc.list measures each row with its arcs and
// its needs-updating count, so every page of 55 documents, 54 of them
// flagged, keeps 16 KB; needs=updating pages through the 54 alone.
func TestDocListFlagsFit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		d1 := w.raise()
		title := strings.Repeat("Title words ", 8)
		plain := create(t, w.lead, w.key("doc"), title, "# Plain\n\nNothing named.\n").Doc
		for i := 0; i < 54; i++ {
			create(t, w.plan, w.key("doc"), title, "# Intro\n\n"+strings.Repeat("A first line that runs long. ", 8)+"\n\n## Flow\n\nAs "+d1+" says.\n")
		}
		w.answer(d1)
		list := func(needs string) (map[string]bool, int) {
			seen, pages := map[string]bool{}, 0
			for cursor := ""; pages < 10; pages++ {
				q := map[string][]string{}
				if cursor != "" {
					q["cursor"] = []string{cursor}
				}
				if needs != "" {
					q["needs"] = []string{needs}
				}
				r := w.lead.CallQuery("doc.list", apitest.P{"ws": apitest.PA}, q, nil).WantSuccess(t)
				var page api.DocListOut
				r.JSON(t, &page)
				if len(r.Body) > 16<<10 {
					t.Errorf("doc.list needs=%q: a page is %d bytes with %d rows, want at most 16 KB", needs, len(r.Body), len(page.Docs))
				}
				for _, d := range page.Docs {
					if seen[d.Key] || (d.Key != plain) != (d.NeedUpdate == 1) {
						t.Errorf("doc.list needs=%q: %s again or with %d sections needing an update", needs, d.Key, d.NeedUpdate)
					}
					seen[d.Key] = true
				}
				if cursor = page.Next; cursor == "" {
					return seen, pages + 1
				}
			}
			return seen, pages
		}
		if seen, pages := list(""); len(seen) != 55 || pages < 2 {
			t.Errorf("doc.list gave %d documents over %d pages, want 55 over at least 2", len(seen), pages)
		}
		if seen, _ := list("updating"); len(seen) != 54 || seen[plain] {
			t.Errorf("doc.list needs=updating gave %d documents, want the 54 flagged ones", len(seen))
		}
		w.Check(t)
	})
}

// notices is the notices on c's reply to a doc.list.
func notices(t *testing.T, c *apitest.Client) []string {
	t.Helper()
	var reply struct {
		Notices []string `json:"notices"`
	}
	r := c.Call("doc.list", apitest.P{"ws": apitest.PA}, nil).WantSuccess(t)
	if err := json.Unmarshal(r.Body, &reply); err != nil {
		t.Fatalf("doc.list's reply: %v", err)
	}
	return reply.Notices
}

// TestBatonStopsAskingWhileProposed (R336): once the document's agent
// proposes an update of a section, Baton leaves that section out of its
// ask, the docs line and the notice while the proposal waits on a person,
// and asks again after a deny; the outline still flags it.
func TestBatonStopsAskingWhileProposed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		d1, d2 := w.raise(), w.raise()
		mine := w.create(w.plan, staleText(d1, d2))
		w.answer(d1)
		w.answer(d2)
		const two, one = "docs: Baton asks you to update 2 sections in PA (doc.stale)", "docs: Baton asks you to update 1 section in PA (doc.stale)"
		if rows, _ := staleOf(t, w.plan); !slices.Equal(rows, sorted(mine+"/h2/", mine+"/h3/")) || !slices.Contains(notices(t, w.plan), two) {
			t.Fatalf("before a proposal plan-1's doc.stale = %v, want h2 and h3, with the notice %q", rows, two)
		}
		var p api.DocProposeOut
		w.plan.Call("doc.propose", apitest.P{"ws": apitest.PA, "doc": mine}, body{"idempotency_key": w.key("propose"), "read": 1,
			"sections": []string{"h2"}, "text": strings.Replace(staleText(d1, d2), "As "+d1+" says.", "Email, as "+d1+" says.", 1),
			"reason": "Guests get an email receipt."}).WantStatus(t, http.StatusCreated).JSON(t, &p)
		if rows, _ := staleOf(t, w.plan); !slices.Equal(rows, []string{mine + "/h3/"}) {
			t.Errorf("while its proposal waits plan-1's doc.stale = %v, want h3 alone", rows)
		}
		if n := notices(t, w.plan); !slices.Contains(n, one) {
			t.Errorf("while its proposal waits plan-1's notices = %q, want %q", n, one)
		}
		if f := w.flags(mine); !f["h2"] || !f["h3"] {
			t.Errorf("while the proposal waits the outline flags %v, want h2 and h3: the section still needs its update", f)
		}
		w.lead.Call("proposal.deny", apitest.P{"key": p.Proposal}, body{"reason": "Not email."}).WantStatus(t, http.StatusOK)
		if rows, _ := staleOf(t, w.plan); !slices.Equal(rows, sorted(mine+"/h2/", mine+"/h3/")) {
			t.Errorf("after the deny plan-1's doc.stale = %v, want h2 and h3 again", rows)
		}
		if n := notices(t, w.plan); !slices.Contains(n, two) {
			t.Errorf("after the deny plan-1's notices = %q, want %q", n, two)
		}
		w.Check(t)
	})
}

// TestNeverKnownNameUnchanged (R336): a code span naming an operation
// never registered, in a family that exists, did not resolve when its
// version was saved, so it never marks its section.
func TestNeverKnownNameUnchanged(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		d := w.create(w.plan, "# Guest checkout\n\nThe design.\n\n## Flow\n\nCalls `ticket.frobnicate`, then `ticket.create`.\n")
		if f := w.flags(d); len(f) != 0 {
			t.Errorf("the outline flags %v, want none: ticket.frobnicate was never an operation", f)
		}
		if rows, _ := staleOf(t, w.plan); len(rows) != 0 {
			t.Errorf("plan-1's doc.stale = %v, want nothing", rows)
		}
		w.Check(t)
	})
}

// countQ counts the queries sent through it.
type countQ struct {
	store.Queryer
	n int
}

func (q *countQ) QueryContext(ctx context.Context, s string, args ...any) (*sql.Rows, error) {
	q.n++
	return q.Queryer.QueryContext(ctx, s, args...)
}

func (q *countQ) QueryRowContext(ctx context.Context, s string, args ...any) *sql.Row {
	q.n++
	return q.Queryer.QueryRowContext(ctx, s, args...)
}

// TestDocsLineCheapWithoutDocs (R336): the docs line of an agent that is
// no document's agent and is asked nothing costs one query.
func TestDocsLineCheapWithoutDocs(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		w.Agent("write-2", "box-w", "coordinator", apitest.WithScopes("read", "write"))
		d1 := w.raise()
		w.create(w.plan, staleText(d1, "nothing"))
		w.answer(d1)
		q := &countQ{Queryer: w.Store().R}
		if line, err := doc.DocsLine(context.Background(), q, w.ActorID("write-2"), nil); err != nil || line != "" || q.n != 1 {
			t.Errorf("write-2's docs line = %q, %v after %d queries, want none after 1", line, err, q.n)
		}
		q = &countQ{Queryer: w.Store().R}
		if line, err := doc.DocsLine(core.WithClock(context.Background(), w.Clock), q, w.ActorID("plan-1"), nil); err != nil || line == "" || q.n < 2 {
			t.Errorf("plan-1's docs line = %q, %v after %d queries, want one after several", line, err, q.n)
		}
		w.Check(t)
	})
}
