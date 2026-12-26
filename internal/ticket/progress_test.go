package ticket_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// progressWorld is a world whose workflow opens Approve to agents and has
// a move of its own from in-review to done; start is its first day's start.
type progressWorld struct {
	*world
	impl  *apitest.Client
	start int64
	shade uint8
}

func newProgress(t *testing.T, engine store.Engine) *progressWorld {
	t.Helper()
	w := newWorld(t, engine)
	w.setConfig(apitest.PA, func(cfg map[string]any) {
		delete(edge(t, cfg, "awaiting-approval", "approved")["guards"].(map[string]any), "human_only")
		flow := cfg["workflow"].(map[string]any)
		flow["transitions"] = append(flow["transitions"].([]any), map[string]any{"from": []any{"in-review"}, "to": "done"})
		cfg["limits"] = map[string]any{"workspace": 50}
	})
	return &progressWorld{world: w, impl: w.Agent("impl-1", "box-a", "implementer"), start: w.Clock.NowMs()}
}

// finish makes a ticket and takes it to done, approved by who; b adds to
// the create.
func (w *progressWorld) finish(who *apitest.Client, title string, b body) string {
	w.t.Helper()
	all := body{"title": title}
	for k, v := range b {
		all[k] = v
	}
	key := w.create(w.lead, apitest.PA, all)
	w.pass(who, key)
	return key
}

// pass takes a ticket from where it is to done, approved by who.
func (w *progressWorld) pass(who *apitest.Client, key string) {
	w.t.Helper()
	w.walk(w.lead, key, "awaiting-approval")
	w.move(who, key, "approved", nil)
	w.move(w.impl, key, "done", enter("done"))
}

// at takes the clock to ms into day n, with an agent of that day: a session
// ends after 24 hours.
func (w *progressWorld) at(n int, ms int64) {
	w.t.Helper()
	w.Advance(time.Duration(w.start+int64(n)*24*time.Hour.Milliseconds()+ms-w.Clock.NowMs()) * time.Millisecond)
	w.impl = w.Agent(fmt.Sprintf("impl-day-%d", n), fmt.Sprintf("box-%d", n), "implementer")
}

// row sets a ticket done at the clock's time in its row alone, as nobody's
// move: a technical ticket, unless a picture shows it.
func (w *progressWorld) row(title, parent string) string {
	w.t.Helper()
	b := body{"title": title}
	if parent != "" {
		b["parent"] = parent
	}
	key := w.create(w.lead, apitest.PA, b)
	ws, n := splitKey(w.t, key)
	if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = 'done', state_entered_at = ? WHERE workspace_id = ? AND number = ?",
		w.Clock.NowMs(), w.WS(ws), n); err != nil {
		w.t.Fatal(err)
	}
	return key
}

// picture uploads a picture of its own bytes to key.
func (w *progressWorld) picture(key, name string) string {
	w.t.Helper()
	w.shade++
	return w.upload(key, name, picturePNG(w.t, w.shade))
}

func (w *progressWorld) upload(key, name string, b []byte) string {
	w.t.Helper()
	var up api.AttachmentUploadOut
	w.lead.Upload(key, name, b, apitest.UploadForm{IdempotencyKey: "u:" + key + name}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &up)
	return up.Attachment.ID
}

// day is the bounds of day n, from 0.
func (w *progressWorld) day(n int) []string {
	at := func(n int) string {
		return time.UnixMilli(w.start).UTC().Add(time.Duration(n) * 24 * time.Hour).Format(time.RFC3339Nano)
	}
	return []string{"from", at(n), "until", at(n + 1)}
}

// progress reads day n as c with more parameters.
func (w *progressWorld) progress(c *apitest.Client, n int, more ...string) api.ProgressGetOut {
	w.t.Helper()
	var out api.ProgressGetOut
	c.CallQuery("progress.get", apitest.P{"ws": apitest.PA}, query(append(w.day(n), more...)...), nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out
}

func rowKeys(out api.ProgressGetOut) []string {
	keys := []string{}
	for _, r := range out.Rows {
		keys = append(keys, r.Key)
	}
	return keys
}

// wantKeys checks a page's rows, by key and in order.
func wantKeys(t *testing.T, what string, out api.ProgressGetOut, want ...string) {
	t.Helper()
	if got := rowKeys(out); !slices.Equal(got, want) {
		t.Errorf("%s: rows %v, want %v", what, got, want)
	}
}

// TestProgressRows (BAT-66; guard progress_by_person): a finished ticket
// has a row when a person approved it, by the kind of whoever made the
// approve move it stands on or, with none, the move that finished it; one
// agents approved or closed is technical, unless a picture shows its result.
// Dropped and merged tickets, documents and open tickets are not counted.
// Every reader gets the same day.
func TestProgressRows(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProgress(t, engine)
		person := w.finish(w.lead, "The total is wrong with a gift card", body{"summary": body{
			"goal": "Checkout shows the same total\nas the receipt, e.g. with a gift card. Refunds stay as they are."}})
		agents := w.finish(w.impl, "Cart tests run in parallel", nil)
		// Sent back after a person's approval, then closed by an agent
		// straight from review: it stands on no approval.
		undone := w.create(w.lead, apitest.PA, body{"title": "Price cache keyed by currency"})
		w.walk(w.lead, undone, "approved")
		w.move(w.lead, undone, "in-review", body{"reason": "The key leaves out the region."})
		w.move(w.impl, undone, "done", enter("done"))
		direct := w.create(w.lead, apitest.PA, body{"title": "Receipts in two languages"})
		w.walk(w.lead, direct, "in-review")
		w.move(w.lead, direct, "done", enter("done"))
		shown := w.create(w.lead, apitest.PA, body{"title": "The card field keeps its outline"})
		pic := w.picture(shown, "after.png")
		w.pass(w.impl, shown)

		w.move(w.lead, w.create(w.lead, apitest.PA, body{"title": "Pay by cheque"}), "wont-fix", enter("wont-fix"))
		merged := w.create(w.lead, apitest.PA, body{"title": "Totals wrong"})
		w.lead.Call("ticket.mark_duplicate", apitest.P{"key": merged}, body{"idempotency_key": "merge-1", "expected_version": w.version(merged),
			"of": w.create(w.lead, apitest.PA, body{"title": "Totals wrong again"}), "reason": "The same failure."}).WantSuccess(t)
		// A document in a state named as the workflow's done.
		w.setState(w.DesignTicket(t, apitest.PA, "Checkout, the design"), "done")

		out := w.progress(w.lead, 0)
		wantKeys(t, "the day", out, shown, direct, person)
		if out.Total != 5 || out.Technical != 2 || out.RowsMore != 0 || out.NextCursor != "" || out.EarlierAt != 0 {
			t.Fatalf("the day: %s; want 5 finished, 2 of them technical, one page and nothing earlier", jsonOf(t, out))
		}
		r := out.Rows[0]
		if r.Passed != "agents" || r.By != "" || len(r.Pictures) != 1 || r.Pictures[0].ID != pic || r.Pictures[0].Ticket != shown ||
			r.Pictures[0].Filename != "after.png" || len(r.Pictures[0].SHA256) != 12 || r.PicturesMore != 0 {
			t.Errorf("a ticket agents approved, with a picture: %s", jsonOf(t, r))
		}
		if r := out.Rows[1]; r.Passed != "person" || r.By != apitest.LeadHandle || len(r.Pictures) != 0 {
			t.Errorf("a ticket a person closed from review: %s", jsonOf(t, r))
		}
		if r := out.Rows[2]; r.Passed != "person" || r.By != apitest.LeadHandle || r.At < w.start || r.Arc != nil || r.ArcFinished ||
			r.Line != "Checkout shows the same total as the receipt, e.g. with a gift card." {
			t.Errorf("a ticket a person approved: %s", jsonOf(t, r))
		}
		tech := w.progress(w.impl, 0, "part", "technical")
		wantKeys(t, "the technical tickets", tech, undone, agents)
		for _, r := range tech.Rows {
			if r.Passed != "agents" || r.By != "" || r.Line != "" || r.Title == "" {
				t.Errorf("a technical ticket: %s; want its title alone", jsonOf(t, r))
			}
		}
		if a, b := jsonOf(t, out), jsonOf(t, w.progress(w.impl, 0)); a != b {
			t.Errorf("a person reads %s, an agent %s", a, b)
		}
	})
}

// TestProgressApprovedAgain: a ticket stands on its newest approval. Sent
// back or reopened, it is judged by what follows, and by names who
// approved, not another person who closed it.
func TestProgressApprovedAgain(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProgress(t, engine)
		back := func(key, to string) { w.move(w.lead, key, to, body{"reason": "The region is missing."}) }
		file := func(who *apitest.Client, title string) string {
			key := w.create(w.lead, apitest.PA, body{"title": title})
			w.walk(w.lead, key, "awaiting-approval")
			w.move(who, key, "approved", nil)
			return key
		}
		agents := file(w.lead, "Approved by a person, sent back, approved by an agent")
		back(agents, "in-review")
		w.pass(w.impl, agents)
		person := file(w.impl, "Approved by an agent, sent back, approved by a person")
		back(person, "in-review")
		w.pass(w.lead, person)
		reopened := w.finish(w.lead, "Approved by a person, reopened, closed by an agent from review", nil)
		back(reopened, "ready")
		w.walk(w.lead, reopened, "in-review")
		w.move(w.impl, reopened, "done", enter("done"))
		closed := file(w.lead, "Approved by one person, closed by another")
		w.move(w.Human("mo", apitest.Member, apitest.PA), closed, "done", enter("done"))

		out := w.progress(w.lead, 0)
		wantKeys(t, "a person's", out, closed, person)
		for _, r := range out.Rows {
			if r.Passed != "person" || r.By != apitest.LeadHandle {
				t.Errorf("%s: passed %s by %q, want person by %s", r.Title, r.Passed, r.By, apitest.LeadHandle)
			}
		}
		wantKeys(t, "the agents'", w.progress(w.lead, 0, "part", "technical"), reopened, agents)
	})
}

// TestProgressApprovedByReview: a ticket approved by review was decided by
// the review's author, whoever finished it: a person's READY gives it a row
// under their handle, and an agent's leaves it technical, though a person
// closes it.
func TestProgressApprovedByReview(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProgress(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["approve_by_review"] = map[string]any{"on": true} })
		mo, rev := w.Human("mo", apitest.Member, apitest.PA), w.Agent("rev-2", "box-r", "implementer")
		file := func(reviewer, closer *apitest.Client, title string) string {
			key := w.create(w.impl, apitest.PA, body{"title": title, "priority": "normal"})
			w.walk(w.impl, key, "awaiting-approval")
			var out api.ReviewSubmitOut
			reviewer.Call("review.submit", apitest.P{"key": key}, body{"verdict": "READY", "body": "Checked the change against its goal."}).WantSuccess(t).JSON(t, &out)
			if out.Approves != "now" {
				t.Fatalf("%s: the review approves %q, want now", title, out.Approves)
			}
			w.move(closer, key, "done", enter("done"))
			return key
		}
		person := file(mo, w.impl, "Read by a person, closed by an agent")
		agents := file(rev, w.lead, "The gift card total rounds up")

		out := w.progress(w.lead, 0)
		wantKeys(t, "a person's", out, person)
		if len(out.Rows) == 1 && (out.Rows[0].Passed != "person" || out.Rows[0].By != "mo" || !out.Rows[0].Approved) {
			t.Errorf("a person's review: passed %q by %q, approved %v; want person by mo, approved", out.Rows[0].Passed, out.Rows[0].By, out.Rows[0].Approved)
		}
		if out.Total != 2 || out.Technical != 1 {
			t.Errorf("counted %d, %d technical; want 2, 1", out.Total, out.Technical)
		}
		wantKeys(t, "the agents'", w.progress(w.lead, 0, "part", "technical"), agents)
	})
}

// TestProgressApproveByAnotherName: an approval is the move the Approve
// button makes, whatever a workspace calls it: tickets approved before the
// move was renamed and after it stand on a person's approval, and the
// ticket itself says so too.
func TestProgressApproveByAnotherName(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProgress(t, engine)
		before := w.finish(w.lead, "Approved before the move was renamed", nil)
		w.setConfig(apitest.PA, func(cfg map[string]any) { edge(t, cfg, "awaiting-approval", "approved")["label"] = "Accept" })
		after := w.finish(w.lead, "Approved along Accept", nil)
		agents := w.finish(w.impl, "Accepted by an agent", nil)
		back := w.create(w.lead, apitest.PA, body{"title": "Accepted by a person, sent back, accepted by an agent"})
		w.walk(w.lead, back, "awaiting-approval")
		w.move(w.lead, back, "approved", nil)
		w.move(w.lead, back, "in-review", body{"reason": "The region is missing."})
		if a := w.get(w.lead, back, nil).Approval; a != nil {
			t.Errorf("%s, sent back: approval %+v, want none", back, a)
		}
		w.pass(w.impl, back)

		wantKeys(t, "a person's", w.progress(w.lead, 0), after, before)
		wantKeys(t, "the agents'", w.progress(w.lead, 0, "part", "technical"), back, agents)
		for key, by := range map[string]string{before: "person", after: "person", back: "agent"} {
			if a := w.get(w.lead, key, nil).Approval; a == nil || a.By != by {
				t.Errorf("%s: approval %+v, want one by %s", key, a, by)
			}
		}
	})
}

// TestProgressSaysWhatHappened: a row says who approved its ticket or, where
// nobody did, who closed it, and nothing of one no move finished. The
// workflow has a state that waits for a person's answer, an open state after
// approved, and moves to done that ask for a review and that ask for none.
func TestProgressSaysWhatHappened(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProgress(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			withInstalling(cfg)
			edge(t, cfg, "in-review", "done")["guards"] = map[string]any{"review_by_other": true}
			flow := cfg["workflow"].(map[string]any)
			states := slices.Insert(flow["states"].([]any), 2, any(map[string]any{"name": "needs-answer", "label": "Needs an answer", "category": "review", "awaits_human": true}))
			at := slices.IndexFunc(states, func(s any) bool { return s.(map[string]any)["name"] == "installing" })
			flow["states"] = slices.Insert(states, at, any(map[string]any{"name": "sign-off", "label": "Sign-off", "category": "review", "awaits_human": true}))
			flow["transitions"] = append(flow["transitions"].([]any),
				map[string]any{"from": []any{"ready"}, "to": "needs-answer"},
				map[string]any{"from": []any{"needs-answer"}, "to": "in-progress", "label": "answer", "guards": map[string]any{"human_only": true}},
				map[string]any{"from": []any{"approved"}, "to": "sign-off"},
				map[string]any{"from": []any{"sign-off"}, "to": "installing", "label": "approve", "guards": map[string]any{"human_only": true}},
				map[string]any{"from": []any{"in-progress"}, "to": "done"})
		})
		rev := w.Agent("rev-2", "box-r", "implementer")
		file := func(state string) string {
			key := w.create(w.lead, apitest.PA, body{"title": "A ticket"})
			w.walk(w.impl, key, state)
			return key
		}
		ready := func(key string) {
			rev.Call("review.submit", apitest.P{"key": key}, body{"verdict": "READY", "body": "Checked the change against its goal."}).WantSuccess(t)
		}
		answered := func() string {
			key := file("ready")
			w.move(w.impl, key, "needs-answer", nil)
			w.move(w.lead, key, "in-progress", nil)
			w.move(w.impl, key, "done", enter("done"))
			return key
		}
		type said struct {
			passed   string
			approved bool
		}
		want := map[string]said{w.row("No move finished it", ""): {}}

		key := file("in-progress")
		ready(key)
		w.move(w.impl, key, "done", enter("done"))
		want[key] = said{"agents", false} // the review is on the ticket, but no move passed on it
		key = file("in-review")
		ready(key)
		w.move(w.impl, key, "done", enter("done"))
		want[key] = said{"agents", true}
		key = file("in-progress")
		w.move(w.lead, key, "done", enter("done"))
		want[key] = said{"person", false}

		onward := file("approved") // walk approves as lead
		w.move(w.impl, onward, "installing", nil)
		if a := w.get(w.lead, onward, nil).Approval; a == nil || a.By != "person" {
			t.Errorf("installing: approval %+v, want lead's", a)
		}
		w.move(w.impl, onward, "done", enter("done"))
		want[onward] = said{"person", true}
		// Approved, then let into work by a second approval, which is none of
		// the result: the first still is.
		for _, back := range []bool{false, true} {
			key = file("approved")
			w.move(w.impl, key, "sign-off", nil)
			w.move(w.lead, key, "installing", nil)
			if back {
				w.move(w.impl, key, "in-review", nil)
				w.move(w.impl, key, "in-progress", nil)
			}
			w.move(w.impl, key, "done", enter("done"))
			want[key] = said{map[bool]string{false: "person", true: "agents"}[back], !back}
		}
		key = file("awaiting-approval")
		w.move(w.impl, key, "approved", nil)
		w.move(w.impl, key, "done", enter("done"))
		want[key] = said{"agents", true}
		back := file("approved")
		w.move(w.impl, back, "installing", nil)
		w.move(w.impl, back, "in-review", nil)
		ready(back)
		w.move(w.impl, back, "in-progress", nil)
		w.move(w.impl, back, "done", enter("done"))
		want[back] = said{"agents", false}

		want[answered()] = said{"agents", false}
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			edge(t, cfg, "needs-answer", "in-progress")["label"] = "approve"
			edge(t, cfg, "awaiting-approval", "approved")["label"] = "Accept"
		})
		plan := answered()
		want[plan] = said{"agents", false}
		if a := w.get(w.lead, plan, nil).Approval; a == nil || a.By != "person" {
			t.Errorf("a ticket whose plan lead approved: approval %+v, want lead's", a)
		}
		renamed := file("approved")
		w.move(w.impl, renamed, "installing", nil)
		w.move(w.impl, renamed, "done", enter("done"))
		want[renamed] = said{"person", true}

		for part, person := range map[string]bool{"rows": true, "technical": false} {
			for _, r := range w.progress(w.lead, 0, "part", part, "limit", "50").Rows {
				by := ""
				if person {
					by = apitest.LeadHandle
				}
				if got := (said{r.Passed, r.Approved}); got != want[r.Key] || (r.Passed == "person") != person || r.By != by {
					t.Errorf("%s, in %s: %+v by %q, want %+v by %q", r.Key, part, got, r.By, want[r.Key], by)
				}
				delete(want, r.Key)
			}
		}
		if len(want) > 0 {
			t.Errorf("not in the day: %v", want)
		}
	})
}

// TestProgressDays: a day holds what was done from its start to before its
// end, and names the newest day before it; a reopened ticket leaves its
// day, and comes back on the day it is done again. Bounds that are no day
// are refused.
func TestProgressDays(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProgress(t, engine)
		again := w.finish(w.lead, "Refunds keep their order", nil)
		first := w.finish(w.lead, "Receipts show the shop", nil)
		w.at(3, 0)
		edge := w.row("Done as the day begins", "")
		wantKeys(t, "before the reopen", w.progress(w.lead, 0), first, again)
		if out := w.progress(w.lead, 2); out.Total != 0 || out.EarlierAt < w.start || out.EarlierAt >= w.start+24*time.Hour.Milliseconds() {
			t.Errorf("the empty day before: %s; want nothing, and the first day named", jsonOf(t, out))
		}
		if out := w.progress(w.lead, 3, "part", "technical"); !slices.Equal(rowKeys(out), []string{edge}) || out.Rows[0].At != w.start+3*24*time.Hour.Milliseconds() {
			t.Errorf("the day that begins as it is done: %s", jsonOf(t, out))
		}
		w.move(w.lead, again, "ready", body{"reason": "A partial refund still reorders them."})
		if out := w.progress(w.lead, 0); !slices.Equal(rowKeys(out), []string{first}) || out.Total != 1 {
			t.Errorf("after the reopen: %s; want %s alone", jsonOf(t, out), first)
		}
		w.pass(w.lead, again)
		wantKeys(t, "done again", w.progress(w.lead, 3), again)
		wantKeys(t, "its first day", w.progress(w.lead, 0), first)

		for _, c := range []struct{ name, from, until, field string }{
			{"no time", "yesterday", "2026-11-03T00:00:00Z", "from"},
			{"an end at its start", "2026-11-03T00:00:00Z", "2026-11-03T00:00:00Z", "until"},
			{"27 hours", "2026-11-02T00:00:00Z", "2026-11-03T03:00:00Z", "until"},
		} {
			r := w.lead.CallQuery("progress.get", apitest.P{"ws": apitest.PA}, query("from", c.from, "until", c.until), nil)
			if r.Status != http.StatusBadRequest || !strings.Contains(string(r.Body), c.field) {
				t.Errorf("%s: %d %s; want 400 on %s", c.name, r.Status, r.Body, c.field)
			}
		}
		w.lead.CallQuery("progress.get", apitest.P{"ws": apitest.PA}, query("from", "2026-11-02T00:00:00Z"), nil).WantStatus(t, http.StatusBadRequest)
		// The day clocks go back is 25 hours.
		w.lead.CallQuery("progress.get", apitest.P{"ws": apitest.PA}, query("from", "2026-10-25T00:00:00+02:00", "until", "2026-10-26T00:00:00+01:00"), nil).WantStatus(t, http.StatusOK)
	})
}

// TestProgressPictures (guard progress_result_pictures): a row's pictures
// are its live images of the result, the newest three and a count of the
// rest. One a decision or its answer cites is what might be built, as are
// an arc's fields.pictures and what a step's detail shows; none of those,
// nor one redacted, by its own upload or another of the same bytes, or
// withdrawn, gives a ticket a row or a picture.
func TestProgressPictures(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProgress(t, engine)
		file := func(title string) string { return w.create(w.lead, apitest.PA, body{"title": title}) }

		many := file("The receipt fits a phone")
		var ids []string
		for i := range 5 {
			ids = append(ids, w.picture(many, fmt.Sprintf("after-%d.png", i)))
		}
		w.InsertAttachment(t, many, "text/plain", 0, 0, "impl-1")

		asked := file("The gift card has a look")
		cite := func(name string) body { return body{"image": "attachment:" + w.picture(asked, name), "caption": name} }
		var dec api.DecisionRaiseOut
		w.impl.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"kind": "product-direction", "addressee": "lead", "idempotency_key": "look-1",
			"question": "Which look should the gift card take?", "recommendation": body{"option": "A", "reason": "It stands apart from the buttons."},
			"options": []any{body{"key": "A", "label": "Pill", "explanation": "Rounded ends.", "trade_off": "Wider", "images": []any{cite("pill.png")}},
				body{"key": "B", "label": "Square", "explanation": "Square ends.", "trade_off": "Plain", "images": []any{cite("square.png")}}},
			"fields": body{"about": []string{asked}, "context": "The card as it is: ![Now](attachment:" + w.picture(asked, "now.png") + ")"}}).
			WantStatus(t, http.StatusCreated).JSON(t, &dec)
		w.lead.Call("decision.answer", apitest.P{"key": dec.Decision.Key}, body{"expected_version": dec.Decision.Version, "kind": "option", "option": "A",
			"idempotency_key": "chosen-1", "comment": "Like this.", "images": []any{cite("like-this.png")}}).WantSuccess(t)

		stepped := file("The basket has a plan")
		w.lead.Call("item.add", apitest.P{"key": stepped}, body{"text": "The basket shows its total",
			"detail": "![Drawn](attachment:" + w.picture(stepped, "drawn.png") + ")"}).WantStatus(t, http.StatusCreated)

		gone := file("The login page loads once")
		w.lead.Call("attachment.withdraw", apitest.P{"key": gone, "id": w.picture(gone, "wrong.png")}, body{"idempotency_key": "back-1"}).WantSuccess(t)
		same := picturePNG(t, 200)
		w.upload(gone, "token.png", same)
		redacted := w.upload(w.create(w.lead, apitest.PA, body{"title": "Another ticket"}), "token.png", same)
		target := []any{body{"object": "attachment", "id": redacted, "field": "content"}}
		var plan api.RedactionPlanOut
		w.lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		w.lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a token", "as_of_seq": plan.AsOfSeq,
			"idempotency_key": "redact-1"}).WantStatus(t, http.StatusCreated)

		for _, key := range []string{many, asked, gone} {
			w.pass(w.impl, key)
		}
		// Its step is open still, which only the move straight from review allows.
		w.walk(w.lead, stepped, "in-review")
		w.move(w.impl, stepped, "done", enter("done"))
		arc := w.arcIn("checking", "Gift cards")
		w.update(w.lead, arc, body{"fields": body{"pictures": []any{body{"image": "attachment:" + w.picture(arc, "planned.png"), "caption": "The page as planned"}}}}).
			WantStatus(t, http.StatusOK)
		built := w.picture(arc, "built.png")
		w.move(w.lead, arc, "done", nil)

		out := w.progress(w.lead, 0)
		wantKeys(t, "the day", out, arc, many)
		if out.Total != 5 || out.Technical != 3 {
			t.Fatalf("the day: %d finished, %d technical; want 5 and 3", out.Total, out.Technical)
		}
		if r := out.Rows[0]; len(r.Pictures) != 1 || r.Pictures[0].ID != built {
			t.Errorf("the project's pictures: %s; want %s alone", jsonOf(t, r.Pictures), built)
		}
		r := out.Rows[1]
		if len(r.Pictures) != 3 || r.PicturesMore != 2 || r.Pictures[0].ID != ids[4] || r.Pictures[1].ID != ids[3] || r.Pictures[2].ID != ids[2] {
			t.Errorf("five pictures: %s and %d more; want the newest three, and 2 more", jsonOf(t, r.Pictures), r.PicturesMore)
		}
	})
}

// TestProgressProjects: the day divides into its projects, each ticket
// under its nearest arc and an accepted arc, always a row, under itself.
// By project, those with a row come first and then those that finished
// most; by pictures, those with most technical tickets, so the technical
// line names its largest. Four are named, and no project; the rest are
// counted. arc= reads one project alone, or none.
func TestProgressProjects(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProgress(t, engine)
		arc := func(title string) string { return w.arcIn("building", title) }
		gift, codes, tax := arc("Gift cards"), arc("Discount codes"), arc("Tax")
		refunds := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Gift card refunds", "parent": gift})
		search, receipts := arc("Search"), w.arcIn("checking", "Receipts")

		card := w.finish(w.lead, "The card shows its balance", body{"parent": gift})
		part := w.row("Balance rounded once", card)
		for i := range 3 {
			w.row(fmt.Sprintf("Code table, part %d", i), codes)
		}
		w.row("Rates per region", tax)
		w.row("Rates cached", tax)
		w.row("Refund ledger", refunds)
		w.row("Index the titles", search)
		w.move(w.lead, receipts, "done", nil)
		loose := w.finish(w.lead, "The menu closes on Escape", nil)
		w.row("Flaky tests", "")

		project := func(key, title string, finished, technical int) api.ProgressProject {
			return api.ProgressProject{Key: key, Title: title, Finished: finished, Technical: technical}
		}
		want := func(what string, out api.ProgressGetOut, more *api.ProgressMore, projects ...api.ProgressProject) {
			t.Helper()
			if !slices.Equal(out.Projects, projects) {
				t.Errorf("%s: projects %s, want %s", what, jsonOf(t, out.Projects), jsonOf(t, projects))
			}
			if jsonOf(t, out.MoreProjects) != jsonOf(t, more) {
				t.Errorf("%s: left out %s, want %s", what, jsonOf(t, out.MoreProjects), jsonOf(t, more))
			}
		}
		none := project("", "", 2, 1)
		by := w.progress(w.lead, 0, "order", "project")
		wantKeys(t, "by project", by, card, receipts, loose)
		want("by project", by, &api.ProgressMore{Projects: 2, Finished: 2, Technical: 2},
			project(gift, "Gift cards", 2, 1), project(receipts, "Receipts", 1, 0), project(codes, "Discount codes", 3, 3), project(tax, "Tax", 2, 2), none)
		if r := by.Rows[0]; r.Arc == nil || *r.Arc != (api.ProgressArc{Key: gift, Title: "Gift cards"}) || r.ArcFinished {
			t.Errorf("a project's ticket: %s", jsonOf(t, r))
		}
		if r := by.Rows[1]; !r.ArcFinished || r.Type != "arc" || r.Arc == nil || r.Arc.Key != receipts {
			t.Errorf("an accepted project: %s; want a row that says it finished", jsonOf(t, r))
		}

		plain := w.progress(w.lead, 0)
		wantKeys(t, "by pictures", plain, loose, receipts, card)
		want("by pictures", plain, &api.ProgressMore{Projects: 2, Finished: 2, Technical: 1},
			project(codes, "Discount codes", 3, 3), project(tax, "Tax", 2, 2), project(gift, "Gift cards", 2, 1), project(refunds, "Gift card refunds", 1, 1), none)

		one := w.progress(w.lead, 0, "arc", gift)
		wantKeys(t, "one project", one, card)
		want("one project", one, nil, project(gift, "Gift cards", 2, 1))
		if one.Total != 2 || one.Technical != 1 {
			t.Errorf("one project: %d finished, %d technical; want 2 and 1", one.Total, one.Technical)
		}
		wantKeys(t, "its technical tickets", w.progress(w.lead, 0, "arc", gift, "part", "technical"), part)
		wantKeys(t, "an accepted project alone", w.progress(w.lead, 0, "arc", receipts), receipts)
		out := w.progress(w.lead, 0, "arc", "none")
		wantKeys(t, "no project", out, loose)
		want("no project", out, nil, none)
		for _, no := range []string{"PA-99999", card} {
			if out := w.progress(w.lead, 0, "arc", no); out.Total != 0 || len(out.Rows)+len(out.Projects) != 0 {
				t.Errorf("arc=%s, no project: %s; want nothing", no, jsonOf(t, out))
			}
		}
		// The technical tickets come project by project, the largest first.
		var titles []string
		for _, r := range w.progress(w.lead, 0, "part", "technical", "limit", "50").Rows {
			titles = append(titles, r.Title)
		}
		if want := []string{"Code table, part 2", "Code table, part 1", "Code table, part 0", "Rates cached", "Rates per region",
			"Balance rounded once", "Refund ledger", "Index the titles", "Flaky tests"}; !slices.Equal(titles, want) {
			t.Errorf("the technical tickets: %q, want %q", titles, want)
		}

		// earlier_at is of the project asked for.
		next := w.start + 24*time.Hour.Milliseconds()
		w.at(1, 1000)
		w.row("Lint rules", "")
		if at := w.progress(w.lead, 2, "arc", gift).EarlierAt; at < w.start || at >= next {
			t.Errorf("the project's earlier_at %d; want one in its own day", at)
		}
		if at := w.progress(w.lead, 2).EarlierAt; at != next+1000 {
			t.Errorf("earlier_at %d, want %d", at, next+1000)
		}
		// A project under another is one of its own, once accepted too.
		w.setState(refunds, "checking")
		w.move(w.lead, refunds, "done", nil)
		wantKeys(t, "the project above an accepted one", w.progress(w.lead, 1, "arc", gift))
		wantKeys(t, "a project under another, accepted", w.progress(w.lead, 1, "arc", refunds), refunds)
	})
}

// TestProgressPages: the pages of a day hold each of its rows once, in the
// order of one long page, whatever is finished between them, since they
// read as of the first. A cursor of another query is refused.
func TestProgressPages(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProgress(t, engine)
		one, two := w.arcIn("building", "Gift cards"), w.arcIn("building", "Discount codes")
		for i, arc := range []string{two, one, one, two, two, one, ""} {
			b := body{}
			if arc != "" {
				b["parent"] = arc
			}
			key := w.finish(w.lead, fmt.Sprintf("Outcome %d", i), b)
			if i%3 == 1 {
				w.InsertAttachment(t, key, "image/png", 16, 10, "impl-1")
			}
		}
		for _, order := range []string{"pictures", "project"} {
			whole := w.progress(w.lead, 0, "order", order, "limit", "50")
			total := whole.Total
			if len(whole.Rows) != total || total < 7 {
				t.Fatalf("%s: %d rows of %d", order, len(whole.Rows), total)
			}
			var got []string
			page := w.progress(w.lead, 0, "order", order, "limit", "2")
			first := page
			for {
				got = append(got, rowKeys(page)...)
				if page.RowsMore != total-len(got) || page.Total != total || page.AsOfSeq != first.AsOfSeq {
					t.Fatalf("%s: after %d rows of %d: %d more, total %d, as of %d", order, len(got), total, page.RowsMore, page.Total, page.AsOfSeq)
				}
				if page.NextCursor == "" {
					break
				}
				if len(got) == 2 {
					// Now the second project has finished most.
					w.finish(w.lead, "Codes in the basket, by "+order, body{"parent": two})
				}
				page = w.progress(w.lead, 0, "order", order, "limit", "2", "cursor", page.NextCursor)
			}
			if want := rowKeys(whole); !slices.Equal(got, want) {
				t.Errorf("%s: pages %v, want %v", order, got, want)
			}
			for _, bad := range []string{"%%", "e30", first.NextCursor} {
				w.lead.CallQuery("progress.get", apitest.P{"ws": apitest.PA}, query(append(w.day(0), "order", order, "arc", one, "cursor", bad)...), nil).
					WantStatus(t, http.StatusBadRequest)
			}
		}
		// A ticket reopened between the pages of one project changes how much
		// it finished, and the place of none of its rows.
		for i := range 3 {
			w.row(fmt.Sprintf("Code table, part %d", i), two)
		}
		for _, part := range []string{"rows", "technical"} {
			read := func(more ...string) api.ProgressGetOut {
				return w.progress(w.lead, 0, append([]string{"arc", two, "order", "project", "part", part}, more...)...)
			}
			all, page := rowKeys(read("limit", "50")), read("limit", "2")
			w.setState(all[len(all)-1], "ready")
			got := append(rowKeys(page), rowKeys(read("limit", "50", "cursor", page.NextCursor))...)
			if want := all[:len(all)-1]; !slices.Equal(got, want) {
				t.Errorf("%s of one project, a ticket reopened between: pages %v, want %v", part, got, want)
			}
		}
	})
}

// TestProgressBudget: at the widest text a day's first six rows, four
// projects, no project and the rest fit 8 KB, each row in 1,100 bytes and
// marked truncated; a row of ordinary length is whole.
func TestProgressBudget(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProgress(t, engine)
		wide := strings.Repeat("𝕏", 200)
		who := w.Human(strings.Repeat("p", 40), apitest.Member, apitest.PA)
		file := func(b body, name string) {
			t.Helper()
			key := w.finish(who, b["title"].(string), b)
			for range 5 {
				id := w.InsertAttachment(t, key, "image/png", 16, 10, "impl-1")
				if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE attachment SET filename = ? WHERE id = ?", name, id); err != nil {
					t.Fatal(err)
				}
			}
		}
		file(body{"title": "The total is wrong when a gift card and a discount code are combined at checkout", "summary": body{
			"goal": "Checkout shows the same total as the receipt, whatever gift cards and discount codes were combined to reach it."},
			"parent": w.arcIn("building", "Gift cards and discount codes work together at checkout")}, "checkout-after-on-a-phone.png")
		if out := w.progress(w.lead, 0); len(out.Rows) != 1 || out.Rows[0].Truncated || core.EncodedLen(out.Rows[0]) > api.ProgressRowBudget {
			t.Fatalf("an ordinary row, %d bytes: %s; want it whole", core.EncodedLen(out.Rows[0]), jsonOf(t, out.Rows[0]))
		}
		w.at(1, 0)
		for i := range 7 {
			b := body{"title": wide, "summary": body{"goal": wide}}
			if i < 6 {
				b["parent"] = w.arcIn("building", wide)
			}
			file(b, wide+".png")
		}
		for _, order := range []string{"pictures", "project"} {
			out := w.progress(w.lead, 1, "order", order)
			if len(out.Rows) != 6 || out.RowsMore != 1 || len(out.Projects) != 5 || out.MoreProjects == nil || out.EarlierAt == 0 {
				t.Fatalf("%s: %d rows, %d more, %d projects, %+v left out; want the first six, whole", order, len(out.Rows), out.RowsMore, len(out.Projects), out.MoreProjects)
			}
			most := 0
			for _, r := range out.Rows {
				most = max(most, core.EncodedLen(r))
				if !r.Truncated || len(r.Pictures) != 3 || r.PicturesMore != 2 || r.Line == "" {
					t.Errorf("%s: a wide row: %s", order, jsonOf(t, r))
				}
			}
			t.Logf("%s by %s: %d bytes, the widest row %d", engine, order, core.EncodedLen(out), most)
			if n := core.EncodedLen(out); n > core.PageBudget || most > api.ProgressRowBudget {
				t.Errorf("%s: %d bytes, the widest row %d; want at most %d and %d", order, n, most, core.PageBudget, api.ProgressRowBudget)
			}
		}
	})
}

// TestProgressStatements: a day takes as many statements with 80 tickets
// under 13 projects as with five, and at most eight, in either order and
// part, of the workspace or of one project.
func TestProgressStatements(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProgress(t, engine)
		w.row("Before the first day", "")
		w.start += 24 * time.Hour.Milliseconds()
		var arcs []string
		for i := range 13 {
			arcs = append(arcs, w.arcIn("building", fmt.Sprintf("Checkout redesign %d", i)))
		}
		for day, n := range []int{5, 80} {
			w.at(day, 1000)
			parent := arcs[0]
			for i := range n {
				key := w.row(fmt.Sprintf("Part %d of day %d", i, day), parent)
				if i%2 == 0 {
					w.InsertAttachment(t, key, "image/png", 16, 10, "impl-1")
				}
				if parent = arcs[i%len(arcs)]; i%5 == 4 {
					parent = key
				}
			}
			w.finish(w.lead, fmt.Sprintf("Outcome of day %d", day), body{"parent": arcs[0]})
		}
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
		read := func(day int, in api.ProgressGetIn) (total, n int) {
			t.Helper()
			at := w.day(day)
			in.From, in.Until = at[1], at[3]
			c := &core.ReadCmd{Actor: lead, WS: w.WS(apitest.PA), WSKey: apitest.PA, Now: w.Clock.NowMs()}
			out, err := ticket.ProgressThrough(core.WithClock(context.Background(), w.Clock), c, &in, rollupReads{w.Store().R, &n})
			if err != nil {
				t.Fatal(err)
			}
			return out.Total, n
		}
		for _, in := range []api.ProgressGetIn{{}, {Order: "project"}, {Order: "project", Limit: 50}, {Arc: arcs[0]}, {Part: "technical", Limit: 50}} {
			few, a := read(0, in)
			many, b := read(1, in)
			t.Logf("%s, order %q, part %q, arc %q: %d statements for %d tickets, %d for %d", engine, in.Order, in.Part, in.Arc, a, few, b, many)
			if in.Arc == "" && (few != 6 || many != 81) {
				t.Fatalf("days of %d and %d tickets; want 6 and 81", few, many)
			}
			if a != b || b > 8 {
				t.Errorf("%+v: %d statements for %d tickets, %d for %d; want the same, at most 8", in, a, few, b, many)
			}
		}
	})
}

// keptReads keeps the statements a read makes, with their arguments.
type keptReads struct {
	store.Queryer
	kept *[][]any
}

func (r keptReads) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	*r.kept = append(*r.kept, append([]any{q}, args...))
	return r.Queryer.QueryContext(ctx, q, args...)
}

// manyMore gives PA, inside tx on PostgreSQL, 4,000 more tickets like its
// newest, one in twenty finished on an earlier day, with ten moves each, and
// gathers the statistics a server's own autovacuum would: a workspace of a
// real size to plan by. As in a real one, a ticket's updated_seq is its last
// move's seq: were they all below the moves', a merge join by seq would look
// cheap or not by the rows ANALYZE happens to sample.
func manyMore(t *testing.T, w *world, tx *store.Tx) {
	t.Helper()
	ctx := context.Background()
	exec := func(stmt string, args ...any) {
		t.Helper()
		if _, err := tx.ExecContext(ctx, stmt, args...); err != nil {
			t.Fatal(err)
		}
	}
	var names string
	if err := tx.QueryRowContext(ctx, `SELECT string_agg(column_name, ',') FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'ticket' AND is_generated = 'NEVER'`).Scan(&names); err != nil {
		t.Fatal(err)
	}
	more := map[string]string{"id": "'more-' || g", "number": "t.number + 1000 * g", "parent_id": "NULL",
		"state": "CASE WHEN g % 20 = 0 THEN 'done' ELSE 'backlog' END", "state_entered_at": "t.state_entered_at - 864000000", "updated_seq": "1036000 + g"}
	from := strings.Split(names, ",")
	for i, name := range from {
		if from[i] = more[name]; from[i] == "" {
			from[i] = "t." + name
		}
	}
	exec("INSERT INTO ticket ("+names+") SELECT "+strings.Join(from, ", ")+" FROM (SELECT * FROM ticket WHERE workspace_id = ? ORDER BY number DESC LIMIT 1) t, generate_series(1, 4000) g",
		w.WS(apitest.PA))
	exec(`INSERT INTO event (workspace_id, seq, at, actor_id, actor_kind, actor, type, object_type, object_id, version_after, payload, payload_hash, prev_hash, hash)
		SELECT CAST(? AS BIGINT), 1000000 + g, 0, CAST(? AS TEXT), 'human', '{}', 'ticket.transitioned', 'ticket', 'more-' || ((g - 1) % 4000 + 1), 1, '{}', '', '', '' FROM generate_series(1, 40000) g`,
		w.WS(apitest.PA), w.ActorID(apitest.LeadHandle))
	// Of every table, it would hold the cluster's shared catalogs until the rollback, which other test processes analyze too.
	exec("ANALYZE ticket, event")
}

// everyRow is a plan step, SQLite's or PostgreSQL's, that reads every ticket
// or event of a workspace.
var everyRow = regexp.MustCompile(`INDEX \w+ \(workspace_id=\?\)|Seq Scan on (ticket|event)\b`)

// TestProgressReadsItsOwn: each statement of a day finds its tickets, moves,
// pictures and steps by their indexes, and a picture's own references, never
// every reference of the workspace. SQLite plans as a server runs it, with
// no statistics. PostgreSQL plans by its own, so there the workspace first
// gets many more tickets and moves (manyMore); the reads that grow with them
// are the ones held.
func TestProgressReadsItsOwn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProgress(t, engine)
		w.InsertAttachment(t, w.row("The receipt fits a phone", w.arcIn("building", "Receipts")), "image/png", 16, 10, "impl-1")
		at := w.day(0)
		var kept [][]any
		c := &core.ReadCmd{WS: w.WS(apitest.PA), WSKey: apitest.PA, Now: w.Clock.NowMs()}
		if _, err := ticket.ProgressThrough(context.Background(), c, &api.ProgressGetIn{From: at[1], Until: at[3]}, keptAll{keptReads{w.Store().R, &kept}}); err != nil {
			t.Fatal(err)
		}
		tx, err := w.Store().W.BeginTx(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		explain := "EXPLAIN QUERY PLAN "
		if engine == store.Postgres {
			explain = "EXPLAIN "
			manyMore(t, w.world, tx)
		}
		var plan strings.Builder
		for _, k := range kept {
			rows, err := tx.QueryContext(context.Background(), explain+k[0].(string), k[1:]...)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var id, parent, unused int
				var detail string
				into := []any{&id, &parent, &unused, &detail}
				if engine == store.Postgres {
					into = into[3:]
				}
				if err := rows.Scan(into...); err != nil {
					t.Fatal(err)
				}
				plan.WriteString(detail + "\n")
			}
			rows.Close()
		}
		if step := everyRow.FindString(plan.String()); step != "" {
			t.Errorf("a day reads every ticket or event of its workspace (%s):\n%s", step, plan.String())
		}
		if engine == store.Postgres {
			for index, by := range map[string]string{"ticket_state": "state", "event_object": "object_id"} {
				if !regexp.MustCompile(`(using|on) ` + index + `\b.*\n\s*Index Cond: \(.*\(` + by + ` = `).MatchString(plan.String()) {
					t.Errorf("no read finds its rows by %s's %s:\n%s", index, by, plan.String())
				}
			}
			return
		}
		for _, want := range []string{"SEARCH t USING INDEX ticket_state (workspace_id=? AND state=?)", "SEARCH e USING INDEX event_object (workspace_id=? AND object_id=?)",
			"SEARCH a USING INDEX attachment_ticket (workspace_id=? AND ticket_id=?)", "SEARCH r USING INDEX attachment_ref_attachment (workspace_id=? AND attachment_id=?)",
			"SEARCH i USING INDEX item_ticket_state (workspace_id=? AND ticket_id=?)"} {
			if !strings.Contains(plan.String(), want) {
				t.Errorf("no step %q in the plans:\n%s", want, plan.String())
			}
		}
	})
}

// TestFirstSentence: a row's line is its goal's first sentence, on one
// line, and never ends inside an abbreviation or a version.
func TestFirstSentence(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"", ""},
		{"Totals match", "Totals match"},
		{"Totals match. Refunds too.", "Totals match."},
		{"Does it match? Yes.", "Does it match?"},
		{" Totals\nmatch the\n receipt. Then more", "Totals match the receipt."},
		{"Totals match, e.g. with v1.2 of the cart. More.", "Totals match, e.g. with v1.2 of the cart."},
		{"Totals match\n\nRefunds are out of scope.", "Totals match"},
		{"Totals match. É is kept.", "Totals match."},
		{"1. Totals match. 2. Refunds do.", "1. Totals match."},
	} {
		if got := ticket.FirstSentence(c.text); got != c.want {
			t.Errorf("%q: %q, want %q", c.text, got, c.want)
		}
	}
}
