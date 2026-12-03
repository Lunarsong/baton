package attach_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/attach"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestCachedByContent (R212 item 5): a picture's content and thumbnails
// at an address whose v names the current content are answered
// private, max-age=31536000, immutable; any other address revalidates as
// before. The refs and rows carry the hash only while the picture is live,
// and a redacted or withdrawn picture answers 410 at its old address.
func TestCachedByContent(t *testing.T) {
	const forever, revalidate = "private, max-age=31536000, immutable", "private, no-cache"
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		bytesA, bytesB := pngBytes(t, 16, 16), pngBytes(t, 24, 12)
		pic := w.uploaded(w.impl, pa7, "shot.png", bytesA).Attachment
		other := w.uploaded(w.impl, pa7, "other.png", bytesB).Attachment
		w.RunJob(t, attach.JobBlobs)
		v := sum(bytesA)[:12]
		cache := func(op, id string, q map[string][]string) string {
			t.Helper()
			return w.lead.CallQuery(op, apitest.P{"key": pa7, "id": id}, q, nil).WantStatus(t, http.StatusOK).Header.Get("Cache-Control")
		}
		for _, c := range []struct {
			name, op string
			q        map[string][]string
			want     string
		}{
			{"content at its hash", "attachment.content", map[string][]string{"v": {v}}, forever},
			{"thumbnail at its hash", "attachment.thumbnail", map[string][]string{"v": {v}}, forever},
			{"800-pixel thumbnail at its hash", "attachment.thumbnail", map[string][]string{"size": {"800"}, "v": {v}}, forever},
			{"content with no hash", "attachment.content", nil, revalidate},
			{"thumbnail with no hash", "attachment.thumbnail", map[string][]string{"size": {"800"}}, revalidate},
			{"content at another file's hash", "attachment.content", map[string][]string{"v": {sum(bytesB)[:12]}}, revalidate},
			{"thumbnail at a stale hash", "attachment.thumbnail", map[string][]string{"v": {"000000000000"}}, revalidate},
			{"content at the whole hash", "attachment.content", map[string][]string{"v": {sum(bytesA)}}, revalidate},
			{"content at its hash in capitals", "attachment.content", map[string][]string{"v": {strings.ToUpper(v)}}, revalidate},
			{"content at an empty v", "attachment.content", map[string][]string{"v": {""}}, revalidate},
		} {
			if got := cache(c.op, pic.ID, c.q); got != c.want {
				t.Errorf("%s: Cache-Control %q, want %q", c.name, got, c.want)
			}
		}

		// The row and the ref carry the hash while the picture is live.
		ref := "![The shot](attachment:" + pic.ID + ")"
		var s api.SummaryGetOut
		w.lead.Call("summary.get", apitest.P{"key": pa7}, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
		w.lead.Call("summary.update", apitest.P{"key": pa7}, body{"idempotency_key": w.key("s"), "expected_version": s.Summary.Version,
			"notes": "Seen here: " + ref}).WantStatus(t, http.StatusOK)
		hashes := func() (row, refHash string) {
			t.Helper()
			var list api.AttachmentListOut
			w.lead.CallQuery("attachment.list", apitest.P{"key": pa7}, map[string][]string{"state": {"all"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
			row = "not listed"
			for _, r := range list.Attachments {
				if r.ID == pic.ID {
					row = r.SHA256
				}
			}
			var got api.SummaryGetOut
			w.lead.Call("summary.get", apitest.P{"key": pa7}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			for _, r := range got.Refs {
				if r.ID == pic.ID {
					refHash = r.SHA256
				}
			}
			return row, refHash
		}
		if row, refHash := hashes(); row != v || refHash != v {
			t.Errorf("a live picture's row carries %q and its ref %q, want %q", row, refHash, v)
		}

		// Redacted: 410 at its old address, and no hash to build one from.
		target := []any{body{"object": "attachment", "id": pic.ID, "field": "content"}}
		var plan api.RedactionPlanOut
		w.lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		w.lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a token", "as_of_seq": plan.AsOfSeq,
			"idempotency_key": w.key("r")}).WantStatus(t, http.StatusCreated)
		for _, op := range []string{"attachment.content", "attachment.thumbnail"} {
			w.lead.CallQuery(op, apitest.P{"key": pa7, "id": pic.ID}, map[string][]string{"v": {v}}, nil).
				WantProblem(t, http.StatusGone, problem.CodeGone)
		}
		if row, refHash := hashes(); row != "" || refHash != "" {
			t.Errorf("a redacted picture's row carries %q and its ref %q, want none", row, refHash)
		}

		// Withdrawn: 410 at its old address too.
		w.impl.Call("attachment.withdraw", apitest.P{"key": pa7, "id": other.ID}, body{"idempotency_key": w.key("w")}).
			WantStatus(t, http.StatusOK)
		w.lead.CallQuery("attachment.content", apitest.P{"key": pa7, "id": other.ID}, map[string][]string{"v": {sum(bytesB)[:12]}}, nil).
			WantProblem(t, http.StatusGone, problem.CodeGone)
		var list api.AttachmentListOut
		w.lead.CallQuery("attachment.list", apitest.P{"key": pa7}, map[string][]string{"state": {"all"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		found := false
		for _, r := range list.Attachments {
			if r.ID == other.ID {
				found = true
				if r.State != api.AttachmentWithdrawn || r.SHA256 != "" {
					t.Errorf("a withdrawn picture's row is %s with hash %q, want withdrawn with none", r.State, r.SHA256)
				}
			}
		}
		if !found {
			t.Errorf("no row of the withdrawn picture in %+v", list.Attachments)
		}
		w.Check(t)
	})
}
