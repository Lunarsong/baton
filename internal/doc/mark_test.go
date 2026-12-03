package doc_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// raiseFor is a decision plan-1 raises for addressee, by its key.
func (w *staleWorld) raiseFor(addressee, question string) string {
	w.t.Helper()
	var out api.DecisionRaiseOut
	w.plan.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("raise"), "kind": "technical",
		"addressee": addressee, "question": question,
		"options": []any{body{"key": "A", "label": "Email", "explanation": "Sent by email.", "trade_off": "Needs an address"},
			body{"key": "B", "label": "Page", "explanation": "Shown on the page.", "trade_off": "Lost on close"}},
		"recommendation": body{"option": "A", "reason": "Guests keep it."}}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Decision.Key
}

// answerAs is c's answer to decision key: an option, or an override.
func (w *staleWorld) answerAs(c *apitest.Client, key string, b body) {
	w.t.Helper()
	var d api.DecisionGetOut
	w.lead.Call("decision.get", apitest.P{"key": key}, nil).WantSuccess(w.t).JSON(w.t, &d)
	b["expected_version"], b["idempotency_key"] = d.Decision.Version, w.key("answer")
	c.Call("decision.answer", apitest.P{"key": key}, b).WantStatus(w.t, http.StatusCreated)
}

// stillRight is c's doc.still_right of section, the document read at
// version, through what lead's read of the section reports now (0 when it
// reports nothing).
func (w *staleWorld) stillRight(c *apitest.Client, doc string, version any, section string) *apitest.Response {
	var through int64
	if r := w.lead.Call("doc.read", apitest.P{"ws": apitest.PA, "doc": doc, "section": section}, nil); r.Status == http.StatusOK {
		var out api.DocReadOut
		if r.JSON(w.t, &out); out.NeedsUpdating != nil {
			through = out.NeedsUpdating.Through
		}
	}
	return w.stillRightThrough(c, doc, version, section, through)
}

// stillRightThrough is c's doc.still_right of section, the document read at
// version, through through; nil leaves either out.
func (w *staleWorld) stillRightThrough(c *apitest.Client, doc string, version any, section string, through any) *apitest.Response {
	b := body{"idempotency_key": w.key("still"), "section": section}
	if version != nil {
		b["expected_version"] = version
	}
	if through != nil {
		b["through"] = through
	}
	return c.Call("doc.still_right", apitest.P{"ws": apitest.PA, "doc": doc}, b)
}

// lastSeq is the seq of the workspace's last event of type typ.
func (w *staleWorld) lastSeq(typ string) int64 {
	w.t.Helper()
	var seq int64
	if err := w.Store().W.QueryRowContext(context.Background(), "SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ? AND type = ?",
		w.WS(apitest.PA), typ).Scan(&seq); err != nil {
		w.t.Fatal(err)
	}
	return seq
}

// TestDocStillRight (R351; appendix A6, doc_still_right): rev-1 answers a
// decision a section of plan-1's document names, so the section needs
// updating, and its Needs updating names rev-1, not the document's saver,
// with when and the answer. lead marks it still right: the mark clears,
// Baton's ask and lead's own ask of plan-1 close, and the event records
// lead and the time. lead's answer given again marks it again, naming lead,
// when, and the answer it replaced.
func TestDocStillRight(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		rev := w.Agent("rev-1", "box-c", "reviewer", apitest.WithScopes("read", "write", "decide"))
		d1 := w.raiseFor("role:reviewer", "Which receipt does a guest get?")
		doc := w.create(w.plan, staleText(d1, "nothing"))
		var ask api.DocAskOut
		w.lead.Call("doc.ask", apitest.P{"ws": apitest.PA, "doc": doc}, body{"idempotency_key": w.key("ask"), "agent": "plan-1",
			"sections": []string{"h2"}, "note": "Check the flow."}).WantStatus(t, http.StatusCreated).JSON(t, &ask)
		w.Advance(time.Minute)
		answeredAt := w.Clock.NowMs()
		w.answerAs(rev, d1, body{"kind": "option", "option": "A"})
		w.Advance(time.Hour)
		want := api.DocChange{Kind: "decision", Name: d1, Change: "answered", By: "rev-1", At: answeredAt, Answer: "Email",
			Seq: w.lastSeq("decision.answered")}
		if nu := section(t, w.lead, doc, 1, "h2").NeedsUpdating; nu == nil || !slices.Equal(nu.Changed, []api.DocChange{want}) || nu.Through != want.Seq {
			t.Fatalf("h2 needs updating %+v, want %+v through its seq: rev-1 changed it, not plan-1, the document's saver", nu, want)
		}
		if rows, _ := staleOf(t, w.plan); !slices.Equal(rows, []string{doc + "/h2/" + apitest.LeadHandle}) {
			t.Fatalf("before the mark plan-1's doc.stale = %v, want h2, asked by lead", rows)
		}

		markedAt := w.Clock.NowMs()
		var ack api.DocAck
		w.stillRight(w.lead, doc, 1, "h2").WantStatus(t, http.StatusOK).JSON(t, &ack)
		if ack.Doc != doc || ack.Version != 1 || ack.EventSeq == 0 {
			t.Errorf("doc.still_right answered %+v, want %s version 1 and its event", ack, doc)
		}
		if f := w.flags(doc); f["h2"] {
			t.Errorf("after the mark the outline flags %v, want h2 clear", f)
		}
		if nu := section(t, w.lead, doc, 1, "h2").NeedsUpdating; nu != nil {
			t.Errorf("after the mark h2 needs updating %+v, want none", nu)
		}
		for _, c := range []*apitest.Client{w.plan, w.lead} {
			if rows, _ := staleOf(t, c); len(rows) != 0 {
				t.Errorf("after the mark doc.stale = %v, want nothing: Baton's ask and lead's are closed", rows)
			}
		}
		var typ, actor, payload string
		var at, closed int64
		if err := w.Store().W.QueryRowContext(context.Background(), "SELECT type, actor_id, at, payload FROM event WHERE workspace_id = ? AND seq = ?", w.WS(apitest.PA), ack.EventSeq).
			Scan(&typ, &actor, &at, &payload); err != nil || typ != "doc.marked_still_right" || actor != w.ActorID(apitest.LeadHandle) || at != markedAt ||
			!strings.Contains(payload, `"names":[{"kind":"decision","name":"`+d1+`","seq":`) || !strings.Contains(payload, `"names_more":0`) {
			t.Errorf("event %d: %s by %s at %d, %s (%v), want doc.marked_still_right by lead at %d, naming %s", ack.EventSeq, typ, actor, at, payload, err, markedAt, d1)
		}
		if err := w.Store().W.QueryRowContext(context.Background(), "SELECT COALESCE(closed_seq, 0) FROM document_ask WHERE id = ?", ask.ID).Scan(&closed); err != nil || closed != ack.EventSeq {
			t.Errorf("lead's ask closed at %d (%v), want the mark's event %d", closed, err, ack.EventSeq)
		}

		// A later change marks the section again.
		w.Advance(time.Hour)
		againAt := w.Clock.NowMs()
		w.answerAs(w.lead, d1, body{"kind": "override", "option": "B", "text": "A link in the receipt email."})
		if f := w.flags(doc); !f["h2"] {
			t.Errorf("after the answer given again the outline flags %v, want h2 marked again", f)
		}
		want = api.DocChange{Kind: "decision", Name: d1, Change: "answered_again", By: apitest.LeadHandle, At: againAt,
			Answer: "A link in the receipt email.", Replaced: "Email", Seq: w.lastSeq("decision.answered")}
		if nu := section(t, w.lead, doc, 1, "h2").NeedsUpdating; nu == nil || !slices.Equal(nu.Changed, []api.DocChange{want}) || nu.Through != want.Seq {
			t.Errorf("after the answer given again h2 needs updating %+v, want %+v", nu, want)
		}
		if rows, _ := staleOf(t, w.plan); !slices.Equal(rows, []string{doc + "/h2/"}) {
			t.Errorf("after the answer given again plan-1's doc.stale = %v, want h2, Baton's ask", rows)
		}
		w.Check(t)
	})
}

// TestDocStillRightRefused (R351): a viewer, an agent, a person of another
// workspace only, a stale or missing
// version, a section the version lacks, a section that needs no update and
// a document that does not exist are refused, and nothing is recorded.
func TestDocStillRightRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		viewer := w.Human("vic", apitest.Viewer, apitest.PA)
		d1 := w.raise()
		doc := w.create(w.plan, staleText(d1, "nothing"))
		w.answer(d1)
		events := func() int {
			var n int
			if err := w.Store().W.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM event WHERE type = 'doc.marked_still_right'").Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		w.stillRight(viewer, doc, 1, "h2").WantStatus(t, http.StatusForbidden)
		w.stillRight(w.plan, doc, 1, "h2").WantStatus(t, http.StatusForbidden)
		w.stillRight(w.Human("outsider", apitest.Admin, apitest.PB), doc, 1, "h2").WantStatus(t, http.StatusNotFound)
		w.stillRight(w.lead, doc, nil, "h2").WantStatus(t, http.StatusPreconditionRequired)
		if r := w.stillRightThrough(w.lead, doc, 1, "h2", nil); r.Status != http.StatusBadRequest ||
			!strings.Contains(string(r.Body), `"validation_failed"`) || !strings.Contains(string(r.Body), "through") {
			t.Errorf("the mark without through: %d %s, want 400 validation_failed naming through", r.Status, r.Body)
		}
		if p := w.stillRightThrough(w.lead, doc, 1, "h2", int64(1)<<40).WantProblem(t, http.StatusBadRequest, "validation_failed"); p.Field != "through" ||
			!strings.Contains(p.Detail, "past "+apitest.PA+"'s last event") {
			t.Errorf("a through past the workspace's last event: field %q, detail %q; want through, naming the last event", p.Field, p.Detail)
		}
		save(t, w.lead, doc, 1, staleText(d1, "nothing")+"\nMore.\n")
		w.stillRight(w.lead, doc, 1, "h2").WantProblem(t, http.StatusConflict, "version_conflict")
		w.stillRight(w.lead, doc, 2, "h9").WantProblem(t, http.StatusUnprocessableEntity, "doc_section_unknown")
		w.stillRight(w.lead, doc, 2, "h3").WantProblem(t, http.StatusConflict, "doc_not_marked")
		w.stillRight(w.lead, apitest.PA+"-999", 2, "h2").WantStatus(t, http.StatusNotFound)
		if n := events(); n != 0 {
			t.Errorf("the refusals recorded %d doc.marked_still_right events, want none", n)
		}
		if f := w.flags(doc); !f["h2"] {
			t.Errorf("after the refusals the outline flags %v, want h2 still marked", f)
		}
		// One past the workspace's last event is refused, and the last
		// event itself is taken.
		var head int64
		if err := w.Store().W.QueryRowContext(context.Background(), "SELECT event_seq FROM workspace WHERE id = ?", w.WS(apitest.PA)).Scan(&head); err != nil {
			t.Fatal(err)
		}
		w.stillRightThrough(w.lead, doc, 2, "h2", head+1).WantProblem(t, http.StatusBadRequest, "validation_failed")
		w.stillRightThrough(w.lead, doc, 2, "h2", head).WantStatus(t, http.StatusOK)
		w.stillRight(w.lead, doc, 2, "h2").WantProblem(t, http.StatusConflict, "doc_not_marked")
		w.Check(t)
	})
}

// TestDocStillRightRace (R356): lead reads h2, rev-1's answer through its
// seq, and answers again before marking it. The mark through the read
// answers 200 with changed_since naming lead's answer, clears nothing, and
// h2 stays marked with the answer given again; a mark through the new read
// clears it, with no warning.
func TestDocStillRightRace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		rev := w.Agent("rev-1", "box-c", "reviewer", apitest.WithScopes("read", "write", "decide"))
		d1 := w.raiseFor("role:reviewer", "Which receipt does a guest get?")
		doc := w.create(w.plan, staleText(d1, "nothing"))
		w.answerAs(rev, d1, body{"kind": "option", "option": "A"})
		read := section(t, w.lead, doc, 1, "h2").NeedsUpdating
		if read == nil || len(read.Changed) != 1 {
			t.Fatalf("h2 needs updating %+v, want rev-1's answer", read)
		}
		if s := w.lastSeq("decision.answered"); read.Changed[0].Seq != s || read.Through != s {
			t.Errorf("the read gives seq %d through %d, want rev-1's answer's %d", read.Changed[0].Seq, read.Through, s)
		}
		// The change lands between the read and the mark.
		w.answerAs(w.lead, d1, body{"kind": "override", "option": "B", "text": "A link in the receipt email."})
		var ack api.DocAck
		w.stillRightThrough(w.lead, doc, 1, "h2", read.Through).WantStatus(t, http.StatusOK).JSON(t, &ack)
		if f := w.flags(doc); !f["h2"] {
			t.Errorf("the answer given after the read was cleared by the mark: flags %v, want h2 still marked", f)
		}
		if len(ack.Warnings) != 1 || ack.Warnings[0].Code != "changed_since" || ack.Warnings[0].Field != "through" ||
			!strings.Contains(ack.Warnings[0].Detail, d1+" answered again by "+apitest.LeadHandle+" (seq "+strconv.FormatInt(w.lastSeq("decision.answered"), 10)+")") {
			t.Errorf("the mark warned %+v, want changed_since under through naming %s answered again by lead", ack.Warnings, d1)
		}
		now := section(t, w.lead, doc, 1, "h2").NeedsUpdating
		if now == nil || len(now.Changed) != 1 || now.Changed[0].Change != "answered_again" || now.Through <= read.Through {
			t.Fatalf("after the mark h2 needs updating %+v, want lead's answer given again, through past %d", now, read.Through)
		}
		var payload string
		if err := w.Store().W.QueryRowContext(context.Background(), "SELECT payload FROM event WHERE workspace_id = ? AND seq = ?", w.WS(apitest.PA), ack.EventSeq).
			Scan(&payload); err != nil || !strings.Contains(payload, `"names":[]`) || !strings.Contains(payload, `"through":`+strconv.FormatInt(read.Through, 10)) {
			t.Errorf("event %d: %s (%v), want no names cleared, through %d", ack.EventSeq, payload, err, read.Through)
		}
		ack = api.DocAck{}
		w.stillRightThrough(w.lead, doc, 1, "h2", now.Through).WantStatus(t, http.StatusOK).JSON(t, &ack)
		if f := w.flags(doc); f["h2"] || len(ack.Warnings) != 0 {
			t.Errorf("the mark through the new read: flags %v, warnings %+v; want h2 clear and no warning", f, ack.Warnings)
		}
		w.Check(t)
	})
}

// TestDocStillRightRaceOtherName (R356): h2 names two decisions. Lead reads
// h2 with rev-1's answer to the first, and rev-1 answers the second before
// the mark. The mark clears the first, its event naming it alone, and the
// changed_since warning names the second alone, which keeps h2 marked.
func TestDocStillRightRaceOtherName(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		rev := w.Agent("rev-1", "box-c", "reviewer", apitest.WithScopes("read", "write", "decide"))
		d1 := w.raiseFor("role:reviewer", "Which receipt does a guest get?")
		d2 := w.raiseFor("role:reviewer", "Which email does a guest get?")
		doc := w.create(w.plan, "# Guest checkout\n\nThe design.\n\n## Flow\n\nAs "+d1+" and "+d2+" say.\n")
		w.answerAs(rev, d1, body{"kind": "option", "option": "A"})
		read := section(t, w.lead, doc, 1, "h2").NeedsUpdating
		if read == nil || len(read.Changed) != 1 || read.Changed[0].Name != d1 {
			t.Fatalf("h2 needs updating %+v, want rev-1's answer to %s", read, d1)
		}
		w.answerAs(rev, d2, body{"kind": "option", "option": "A"})
		var ack api.DocAck
		w.stillRightThrough(w.lead, doc, 1, "h2", read.Through).WantStatus(t, http.StatusOK).JSON(t, &ack)
		later := d2 + " answered by rev-1 (seq " + strconv.FormatInt(w.lastSeq("decision.answered"), 10) + ")"
		if len(ack.Warnings) != 1 || !strings.Contains(ack.Warnings[0].Detail, later) || strings.Contains(ack.Warnings[0].Detail, d1+" answered") {
			t.Errorf("the mark warned %+v, want changed_since naming %s alone", ack.Warnings, later)
		}
		var payload string
		if err := w.Store().W.QueryRowContext(context.Background(), "SELECT payload FROM event WHERE workspace_id = ? AND seq = ?", w.WS(apitest.PA), ack.EventSeq).
			Scan(&payload); err != nil || !strings.Contains(payload, `"names":[{"kind":"decision","name":"`+d1+`","seq":`+strconv.FormatInt(read.Through, 10)+`}],"names_more":0`) {
			t.Errorf("event %d: %s (%v), want %s cleared alone", ack.EventSeq, payload, err, d1)
		}
		if now := section(t, w.lead, doc, 1, "h2").NeedsUpdating; now == nil || len(now.Changed) != 1 || now.Changed[0].Name != d2 || now.Changed[0].Change != "answered" {
			t.Errorf("after the mark h2 needs updating %+v, want %s answered alone", now, d2)
		}
		w.Check(t)
	})
}

// TestDocNeedsUpdatingRedacted (R351, B1g review): both answers redacted,
// Needs updating's answer and replaced read as redaction's marker, and
// neither text shows in the section's read.
func TestDocNeedsUpdatingRedacted(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		rev := w.Agent("rev-1", "box-c", "reviewer", apitest.WithScopes("read", "write", "decide"))
		d1 := w.raiseFor("role:reviewer", "Which receipt does a guest get?")
		doc := w.create(w.plan, staleText(d1, "nothing"))
		w.answerAs(rev, d1, body{"kind": "option", "option": "A", "text": "The zebrasecret code."})
		w.answerAs(w.lead, d1, body{"kind": "override", "option": "B", "text": "The okapisecret link."})
		number, err := strconv.ParseInt(strings.TrimPrefix(d1, apitest.PA+"-D"), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := w.Store().W.QueryContext(context.Background(), `SELECT x.id FROM decision_answer x JOIN decision d ON d.id = x.decision_id
			WHERE d.workspace_id = ? AND d.number = ? ORDER BY x.seq`, w.WS(apitest.PA), number)
		if err != nil {
			t.Fatal(err)
		}
		var targets []any
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			targets = append(targets, body{"object": "decision_answer", "id": id, "field": "text"})
		}
		rows.Close()
		if len(targets) != 2 {
			t.Fatalf("%d answers, want 2", len(targets))
		}
		var plan api.RedactionPlanOut
		w.lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		w.lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": "a secret",
			"as_of_seq": plan.AsOfSeq, "idempotency_key": "r:1"}).WantStatus(t, http.StatusCreated)
		r := w.lead.Call("doc.read", apitest.P{"ws": apitest.PA, "doc": doc, "section": "h2"}, nil).WantSuccess(t)
		if s := string(r.Body); strings.Contains(s, "zebrasecret") || strings.Contains(s, "okapisecret") {
			t.Errorf("a redacted answer shows through: %s", s)
		}
		var out api.DocReadOut
		r.JSON(t, &out)
		if nu := out.NeedsUpdating; nu == nil || len(nu.Changed) != 1 || !strings.HasPrefix(nu.Changed[0].Replaced, "redacted by") ||
			!strings.HasPrefix(nu.Changed[0].Answer, "redacted by") {
			t.Errorf("h2 needs updating %+v, want both answers as redaction's marker", nu)
		}
		w.Check(t)
	})
}

// TestDocStillRightLeavesProposal (R351): marking a section still right
// leaves plan-1's pending edit of it pending, its text unchanged, and
// another document's ask about its own h2 open.
func TestDocStillRightLeavesProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		d1 := w.raise()
		doc := w.create(w.plan, staleText(d1, "nothing"))
		w.answer(d1)
		var p api.DocProposeOut
		w.plan.Call("doc.propose", apitest.P{"ws": apitest.PA, "doc": doc}, body{"idempotency_key": w.key("propose"), "read": 1,
			"sections": []string{"h2"}, "text": strings.Replace(staleText(d1, "nothing"), "As "+d1+" says.", "Email, as "+d1+" says.", 1),
			"reason": "Guests get an email receipt."}).WantStatus(t, http.StatusCreated).JSON(t, &p)
		if nu := section(t, w.lead, doc, 1, "h2").NeedsUpdating; nu == nil || nu.Proposal != p.Proposal {
			t.Fatalf("h2 needs updating %+v, want plan-1's %s waiting", nu, p.Proposal)
		}
		number, err := strconv.ParseInt(strings.TrimPrefix(p.Proposal, apitest.PA+"-P"), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		proposal := func() (state, body string) {
			if err := w.Store().W.QueryRowContext(context.Background(), "SELECT state, body FROM proposal WHERE workspace_id = ? AND number = ?",
				w.WS(apitest.PA), number).Scan(&state, &body); err != nil {
				t.Fatal(err)
			}
			return state, body
		}
		state, before := proposal()
		// Another document's ask about its own h2 stays open.
		var other api.DocAskOut
		w.lead.Call("doc.ask", apitest.P{"ws": apitest.PA, "doc": w.create(w.plan, staleText(d1, "nothing"))}, body{"idempotency_key": w.key("ask"),
			"agent": "plan-1", "sections": []string{"h2"}, "note": "Check the flow."}).WantStatus(t, http.StatusCreated).JSON(t, &other)
		w.stillRight(w.lead, doc, 1, "h2").WantStatus(t, http.StatusOK)
		if s, after := proposal(); s != state || s != "pending" || after != before {
			t.Errorf("after the mark %s is %s, its body changed %v; want pending and unchanged", p.Proposal, s, after != before)
		}
		var closed int64
		if err := w.Store().W.QueryRowContext(context.Background(), "SELECT COALESCE(closed_seq, 0) FROM document_ask WHERE id = ?", other.ID).Scan(&closed); err != nil || closed != 0 {
			t.Errorf("another document's ask closed at %d (%v), want open", closed, err)
		}
		w.Check(t)
	})
}

// TestDocNeedsUpdatingFits (R351, R356; appendix A3): a section's read
// stays within 24 KB with Needs updating's fields at their longest: 5 names
// with 18-digit decision numbers, answered again by a 40-character handle,
// each answer and the one it replaced cut to 80 bytes, each with its seq,
// and through, beside a 16 KB section and 10 long comments, which give way.
// The parts that never give way fit too with a 10-character workspace key
// and 19-digit seqs.
func TestDocNeedsUpdatingFits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		rev := w.Agent("rev-1", "box-c", "reviewer", apitest.WithScopes("read", "write", "decide"))
		long := w.Human(strings.Repeat("l", 40), apitest.Admin, apitest.PA)
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE workspace SET next_decision_no = 999999999999999990 WHERE id = ?", w.WS(apitest.PA)); err != nil {
			t.Fatal(err)
		}
		var keys []string
		for i := 0; i < 6; i++ {
			k := w.raiseFor("role:reviewer", "Which receipt does a guest get?")
			w.answerAs(rev, k, body{"kind": "option", "option": "A", "text": strings.Repeat("e", 120)})
			keys = append(keys, k)
		}
		text := "# Guest checkout\n\nThe design.\n\n## Flow\n\nAs " + strings.Join(keys, ", ") + " say. "
		head := "# Guest checkout\n\nThe design.\n\n"
		text += strings.Repeat("word ", (16<<10+len(head)-len(text))/5)
		text += strings.Repeat("x", 16<<10+len(head)-len(text)-1) + "\n"
		doc := w.create(w.plan, text)
		for _, k := range keys {
			w.answerAs(long, k, body{"kind": "override", "option": "B", "text": strings.Repeat("é", 100)})
		}
		for i := 0; i < 10; i++ {
			w.lead.Call("doc.comment", apitest.P{"ws": apitest.PA, "doc": doc}, body{"section": "h2", "body": strings.Repeat("c", 1000)}).
				WantStatus(t, http.StatusCreated)
		}
		r := w.lead.Call("doc.read", apitest.P{"ws": apitest.PA, "doc": doc, "section": "h2"}, nil).WantSuccess(t)
		var out api.DocReadOut
		r.JSON(t, &out)
		nu := out.NeedsUpdating
		if nu == nil || len(nu.Changed) != 5 || nu.ChangedMore != 1 || nu.Through != w.lastSeq("decision.answered") {
			t.Fatalf("h2 needs updating %+v, want 5 names and 1 more, through the last answer's seq, the one left out", nu)
		}
		// At their longest a workspace key has 10 characters, not PA's 2,
		// and a seq 19 digits.
		widen := 0
		for _, c := range nu.Changed {
			if c.Change != "answered_again" || c.By != strings.Repeat("l", 40) || c.At == 0 || len(c.Answer) < 78 || len(c.Answer) > 80 ||
				len(c.Replaced) < 78 || len(c.Replaced) > 80 || len(c.Name) != 22 || c.Seq == 0 || c.Seq > nu.Through {
				t.Errorf("%s: %s by %q at %d, answer %d bytes, replaced %d, seq %d through %d; want a 22-byte key answered again by the 40-character handle, both cut to 80 bytes, a seq at most through",
					c.Name, c.Change, c.By, c.At, len(c.Answer), len(c.Replaced), c.Seq, nu.Through)
			}
			widen += 19 - len(strconv.FormatInt(c.Seq, 10))
		}
		widen += 19 - len(strconv.FormatInt(nu.Through, 10))
		if len(out.Text) != 16<<10 || out.Text != text[strings.Index(text, "## Flow"):] {
			t.Errorf("the section's text reads %d bytes, want the whole 16 KB section", len(out.Text))
		}
		if len(r.Body) > 24<<10 || len(out.Comments) == 10 {
			t.Errorf("the section reads %d bytes with %d comments; want at most 24 KB, the comments giving way", len(r.Body), len(out.Comments))
		}
		out.Comments, out.Names, out.NamesMore = nil, nil, 0
		fixed, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		widen += 8 * strings.Count(string(fixed), apitest.PA+"-")
		if n := len(fixed) + widen; n > 24<<10 {
			t.Errorf("the parts that never give way read %d bytes at their longest, want at most 24 KB", n)
		}
		t.Logf("the section reads %d bytes; the parts that never give way %d, %d at their longest", len(r.Body), len(fixed), len(fixed)+widen)
		w.Check(t)
	})
}
