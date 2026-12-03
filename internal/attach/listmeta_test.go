package attach_test

import (
	"maps"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// attachment.list read with meta: each live row carries its metadata and
// what an archive's lint read as attachment.get's view does, so a gallery
// reads one page and no attachment.get for each tile; a row read without
// meta carries neither, and a redacted row never.
func TestListRowsCarryMeta(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		up := func(name string, data []byte, meta map[string]string) string {
			var out api.AttachmentUploadOut
			w.upload(w.impl, pa7, name, data, meta).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Attachment.ID
		}
		shot := up("shot.png", pngBytes(t, 16, 16), map[string]string{"revision": "9c41e7a", "screen": "checkout"})
		logs := up("logs.gz", gzipped([]byte("the build passed\n")), map[string]string{"run": "41"})
		gone := up("gone.png", pngBytes(t, 8, 8), map[string]string{"revision": "1111111"})
		target := []any{body{"object": "attachment", "id": gone, "field": "content"}}
		var plan api.RedactionPlanOut
		w.lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		w.lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a token", "as_of_seq": plan.AsOfSeq,
			"idempotency_key": w.key("r")}).WantStatus(t, http.StatusCreated)

		var with, without api.AttachmentListOut
		w.lead.Call("attachment.list", apitest.P{"key": pa7, "state": "all", "meta": "true"}, nil).WantStatus(t, http.StatusOK).JSON(t, &with)
		w.lead.Call("attachment.list", apitest.P{"key": pa7, "state": "all"}, nil).WantStatus(t, http.StatusOK).JSON(t, &without)
		if len(with.Attachments) != 3 || len(without.Attachments) != 3 {
			t.Fatalf("%d and %d rows; want 3 each", len(with.Attachments), len(without.Attachments))
		}
		for _, r := range without.Attachments {
			if r.Meta != nil || r.LintedInside != "" {
				t.Errorf("%s read without meta carries %v and %q", r.Filename, r.Meta, r.LintedInside)
			}
		}
		for _, r := range with.Attachments {
			if r.ID == gone {
				if r.Meta != nil || r.LintedInside != "" {
					t.Errorf("the redacted row carries %v and %q", r.Meta, r.LintedInside)
				}
				continue
			}
			var get api.AttachmentGetOut
			w.lead.Call("attachment.get", apitest.P{"key": pa7, "id": r.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &get)
			if !maps.Equal(r.Meta, get.Attachment.Meta) || r.LintedInside != get.Attachment.LintedInside {
				t.Errorf("%s's row carries %v and %q; attachment.get %v and %q", r.Filename, r.Meta, r.LintedInside, get.Attachment.Meta, get.Attachment.LintedInside)
			}
			if r.ID == shot && r.Meta["screen"] != "checkout" || r.ID == logs && r.Meta["run"] != "41" {
				t.Errorf("%s's row carries %v", r.Filename, r.Meta)
			}
		}
	})
}
