package attach_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// fitScripts are the four scripts the golden size tests write in (slice 4
// plan, section 5): Latin, a three-byte script, quote-heavy text and a
// character JSON writes as a six-byte escape.
var fitScripts = []struct{ name, c string }{{"latin", "x"}, {"three-byte", "語"}, {"quotes", `"`}, {"escape", "<"}}

// TestGoldenSizesAttach (attach_fit; guard attach_meta_limits): an upload
// at the write limits, its filename 200 characters and its metadata 20
// pairs of 40-character names and 200-character values, in each script,
// or, where the form passes AttachmentFormMax first (the six-byte escape),
// refused 413 naming meta and then sent with its values cut to fit it,
// is acknowledged within AttachmentAckMax, listed in a row within
// AttachmentRowMax and read whole by attachment.get within
// AttachmentGetMax, every pair still named. Past the limits, 21 pairs, a
// name of 41 characters or of other characters, or a value of 201, is
// refused with validation_failed naming meta, and nothing is stored
// (review round 1, S7).
func TestGoldenSizesAttach(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		for _, s := range fitScripts {
			t.Run(s.name, func(t *testing.T) {
				pairs := func(n int) map[string]string {
					meta := map[string]string{}
					for i := 0; i < api.AttachmentMetaMax; i++ {
						meta[fmt.Sprintf("k%02d-%s", i, strings.Repeat("a", api.AttachmentMetaKeyMax-4))] = strings.Repeat(s.c, n)
					}
					return meta
				}
				form := func(meta map[string]string, key string) int {
					b, _ := json.Marshal(meta)
					return len(b) + len(key)
				}
				meta := pairs(api.AttachmentMetaValueMax)
				name := strings.Repeat(s.c, api.AttachmentFilenameMax-4) + ".log"
				if key := w.key("fit"); form(meta, key) > api.AttachmentFormMax {
					// The form's parts pass their 16 KB before a pair passes
					// its limit, as a six-byte escape does at 20 values of
					// 200: refused naming meta, nothing stored; cut to fit,
					// the upload is stored, as template_fit's escape is.
					before := w.count("SELECT COUNT(*) FROM attachment")
					p := w.impl.Upload(pa7, name, []byte("past the form, "+s.name+"\n"), apitest.UploadForm{IdempotencyKey: key, Meta: meta,
						FileType: "text/plain"}).WantProblem(t, http.StatusRequestEntityTooLarge, problem.CodeTooLarge)
					if stored := w.count("SELECT COUNT(*) FROM attachment") - before; p.Field != "meta" || stored != 0 {
						t.Errorf("the form past its budget: refused on %q with %d stored; want meta and none", p.Field, stored)
					}
					n := api.AttachmentMetaValueMax
					for form(pairs(n), key) > api.AttachmentFormMax {
						n--
					}
					meta = pairs(n)
					t.Logf("%s: 20 values of %d characters fill the form", s.name, n)
				}
				res := w.impl.Upload(pa7, name, []byte("at the limits, "+s.name+"\n"), apitest.UploadForm{IdempotencyKey: w.key("fit"), Meta: meta,
					FileType: "text/plain"}).WantStatus(t, http.StatusCreated)
				if n := ackLen(t, res.Body); n > api.AttachmentAckMax {
					t.Errorf("the acknowledgement takes %d bytes, past %d", n, api.AttachmentAckMax)
				}
				var ack api.AttachmentUploadOut
				res.JSON(t, &ack)
				get := w.lead.Call("attachment.get", apitest.P{"key": pa7, "id": ack.Attachment.ID}, nil).WantStatus(t, http.StatusOK)
				var got api.AttachmentGetOut
				get.JSON(t, &got)
				if len(get.Body) > api.AttachmentGetMax || len(got.Attachment.Meta) != api.AttachmentMetaMax {
					t.Errorf("attachment.get takes %d bytes with %d pairs; want at most %d with all %d", len(get.Body), len(got.Attachment.Meta),
						api.AttachmentGetMax, api.AttachmentMetaMax)
				}
				list := w.lead.Call("attachment.list", apitest.P{"key": pa7}, nil).WantStatus(t, http.StatusOK)
				var rows struct {
					Attachments []json.RawMessage `json:"attachments"`
				}
				list.JSON(t, &rows)
				for _, r := range rows.Attachments {
					if len(r) > api.AttachmentRowMax {
						t.Errorf("a row takes %d bytes, past %d: %s", len(r), api.AttachmentRowMax, r)
					}
				}
				t.Logf("%s: ack %d bytes, attachment.get %d, rows up to %d", s.name, len(res.Body), len(get.Body), api.AttachmentRowMax)
			})
		}
		before := w.count("SELECT COUNT(*) FROM attachment")
		over := func(what string, meta map[string]string) {
			t.Helper()
			p := w.upload(w.impl, pa7, "over.log", []byte("over\n"), meta).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
			if p.Field != "meta" {
				t.Errorf("%s: refused on %q, want meta", what, p.Field)
			}
		}
		many := map[string]string{}
		for i := 0; i <= api.AttachmentMetaMax; i++ {
			many[fmt.Sprintf("k%d", i)] = "v"
		}
		over("21 pairs", many)
		over("a name of 41 characters", map[string]string{strings.Repeat("a", api.AttachmentMetaKeyMax+1): "v"})
		over("a name with a capital and a space", map[string]string{"Build Host": "v"})
		over("a value of 201 characters", map[string]string{"note": strings.Repeat("語", api.AttachmentMetaValueMax+1)})
		if after := w.count("SELECT COUNT(*) FROM attachment"); after != before {
			t.Errorf("%d attachments stored past the limits", after-before)
		}
	})
}
