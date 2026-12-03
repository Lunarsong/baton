package entry_test

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/entry"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestReviewSubmit: review.submit writes, in one command, a review entry
// with its verdict and body and each finding as a finding entry numbered
// after the ticket's findings and pointing at the review; the small
// acknowledgement names the review and counts the findings (R200 CM3-G8).
// No caller appends a review entry, none moves one, and a correction leaves
// it current; a blank finding stores nothing.
func TestReviewSubmit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("rev-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		w.finding(w.lead, key, "minor", "Earlier finding.")

		var out api.ReviewSubmitOut
		agent.Call("review.submit", apitest.P{"key": key}, body{"idempotency_key": "PA:review:1", "verdict": "NOT-READY",
			"body": "Two problems remain.", "findings": []body{{"text": "Totals round half down.", "severity": "major"},
				{"text": "No test covers a gift card."}}}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Entry == "" || out.FindingsCount != 2 || out.EventSeq == 0 {
			t.Fatalf("acknowledgement %+v; want the review's id, 2 findings and its event", out)
		}
		rv := w.get(w.lead, key, out.Entry)
		if rv.Type != api.EntryReview || rv.Verdict != "NOT-READY" || rv.Body != "Two problems remain." || rv.State != api.EntryCurrent {
			t.Errorf("review entry %s %s %q %s; want review NOT-READY with its body, current", rv.Type, rv.Verdict, rv.Body, rv.State)
		}
		// Its list row carries the verdict, so the activity shows it without entry.get.
		if rows := w.list(w.lead, key, url.Values{"type": {"review"}}).Entries; len(rows) != 1 || rows[0].Verdict != "NOT-READY" {
			t.Errorf("entry.list type=review rows %+v; want the one review, verdict NOT-READY", rows)
		}
		fs := w.list(w.lead, key, url.Values{"type": {"finding"}})
		got := map[string]string{}
		for _, r := range fs.Entries {
			e := w.get(w.lead, key, r.ID)
			if e.Fields.Target == out.Entry {
				got[e.Number] = e.Body + "|" + e.Fields.Severity + "|" + e.State
			}
		}
		want := map[string]string{"F2": "Totals round half down.|major|open", "F3": "No test covers a gift card.||open"}
		if len(got) != len(want) || got["F2"] != want["F2"] || got["F3"] != want["F3"] {
			t.Errorf("the review's findings %v; want %v", got, want)
		}

		w.try(agent, key, body{"type": "review", "body": "READY."}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReservedEntryType)
		w.set(w.lead, key, out.Entry, body{"state": "withdrawn", "expected_version": 1}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReservedEntryType)
		w.add(w.lead, key, body{"type": "correction", "body": "The rounding is half up.", "fields": body{"target": out.Entry}})
		if rv := w.get(w.lead, key, out.Entry); rv.State != api.EntryCurrent {
			t.Errorf("after a correction the review is %s; want current", rv.State)
		}

		agent.Call("review.submit", apitest.P{"key": key}, body{"verdict": "READY", "findings": []body{{"text": "​"}}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		var n int
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM entry WHERE type = 'review'").Scan(&n); err != nil || n != 1 {
			t.Errorf("%d review entries (%v); want the one submitted", n, err)
		}
	})
}

// TestReviewMentions (BAT-99): an @handle in a review's body or in one of
// its findings is a mention, as in entry.append's text. rev-1's review
// names @dev-2 and its finding @lead: each entry records the member it
// names, its event is addressed to that member, and each person's FYI
// shows that entry as a mention.
func TestReviewMentions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		rev := w.Agent("rev-1", "box-a", "implementer")
		dev := w.Human("dev-2", apitest.Member, apitest.PA)
		key := w.ticket(w.lead, apitest.PA)
		var out api.ReviewSubmitOut
		submit := body{"idempotency_key": "PA:review:m", "verdict": "NOT-READY", "body": "Over to @dev-2 and @nobody for the totals.",
			"findings": []body{{"text": "@lead, the gift card rounds down.", "severity": "major"}}}
		rev.Call("review.submit", apitest.P{"key": key}, submit).WantStatus(t, http.StatusOK).JSON(t, &out)
		// An unknown handle is no mention and is warned of on the text that
		// writes it, as in entry.append; the finding's @lead is a member.
		if len(out.Warnings) != 1 || out.Warnings[0].Code != entry.UnknownMentionCode || out.Warnings[0].Field != "body" ||
			!strings.Contains(out.Warnings[0].Detail, "@nobody names no member of PA") {
			t.Errorf("review.submit warns %+v; want one unknown_mention on body naming @nobody", out.Warnings)
		}
		// A replay records nothing again, and answers with the stored warnings.
		var replay struct {
			api.ReviewSubmitOut
			Replayed bool `json:"replayed"`
		}
		rev.Call("review.submit", apitest.P{"key": key}, submit).WantStatus(t, http.StatusOK).JSON(t, &replay)
		if !replay.Replayed || !reflect.DeepEqual(replay.Warnings, out.Warnings) {
			t.Errorf("a replay answers replayed %v, warnings %+v; want true and the first answer's %+v", replay.Replayed, replay.Warnings, out.Warnings)
		}
		var n int
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM entry_mention").Scan(&n); err != nil || n != 2 {
			t.Errorf("%d mentions recorded after a replay (%v); want 2, @dev-2's and @lead's", n, err)
		}
		var finding string
		for _, r := range w.list(w.lead, key, url.Values{"type": {"finding"}}).Entries {
			finding = r.ID
		}
		ctx, q := context.Background(), w.Store().R
		for _, c := range []struct{ entry, handle string }{{out.Entry, "dev-2"}, {finding, "lead"}} {
			var id string
			var mentioned, addressed int
			if err := q.QueryRowContext(ctx, "SELECT id FROM actor WHERE handle = ?", c.handle).Scan(&id); err != nil {
				t.Fatal(err)
			}
			if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM entry_mention WHERE entry_id = ? AND actor_id = ?", c.entry, id).Scan(&mentioned); err != nil {
				t.Fatal(err)
			}
			if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM entry e JOIN event_audience v ON v.workspace_id = e.workspace_id AND v.seq = e.created_seq
				WHERE e.id = ? AND v.party = ?`, c.entry, core.AudienceActor+id).Scan(&addressed); err != nil {
				t.Fatal(err)
			}
			if mentioned != 1 || addressed != 1 {
				t.Errorf("entry %s records @%s %d times and its event is addressed to it %d times; want once each", c.entry, c.handle, mentioned, addressed)
			}
		}
		fyi := func(c *apitest.Client) map[string]string {
			t.Helper()
			var got api.NeedsGetOut
			c.CallQuery("needs.get", nil, url.Values{"section": {api.SectionFYI}}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			m := map[string]string{}
			for _, s := range got.Sections {
				for _, r := range s.Checks {
					if r.Source == api.CheckMention {
						m[r.Object] = r.EntryType
					}
				}
			}
			return m
		}
		if got := fyi(dev); got[out.Entry] != api.EntryReview {
			t.Errorf("dev-2's FYI mentions %v; want the review %s", got, out.Entry)
		}
		if got := fyi(w.lead); got[finding] != api.EntryFinding {
			t.Errorf("lead's FYI mentions %v; want the finding %s", got, finding)
		}
		// A finding's unknown handle is warned of on that finding's text; a
		// body that names only members carries no warning.
		var again api.ReviewSubmitOut
		rev.Call("review.submit", apitest.P{"key": key}, body{"idempotency_key": "PA:review:m2", "verdict": "NOT-READY", "body": "Over to @dev-2.",
			"findings": []body{{"text": "The totals round.", "severity": "minor"}, {"text": "@ghost and @nobody, the tax line.", "severity": "minor"}}}).
			WantStatus(t, http.StatusOK).JSON(t, &again)
		if len(again.Warnings) != 1 || again.Warnings[0].Code != entry.UnknownMentionCode || again.Warnings[0].Field != "findings[1].text" ||
			!strings.Contains(again.Warnings[0].Detail, "@ghost, @nobody name no member of PA") {
			t.Errorf("review.submit warns %+v; want one unknown_mention on findings[1].text naming @ghost and @nobody", again.Warnings)
		}
	})
}
