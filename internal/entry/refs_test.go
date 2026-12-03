package entry_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/url"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

func tinyPNG(t *testing.T, shade uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 12, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 12; x++ {
			img.Set(x, y, color.RGBA{shade, uint8(x * 20), uint8(y * 30), 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestAttachmentRefs: every attachment: image in markdown, and every
// evidence reference naming an attachment, resolves in its command to an
// attachment of the workspace and is recorded; a read lists it in refs
// (full on a whole read, compact on a page or the view), never one it
// does not show; a reference in a code span is text; an unknown one is
// refused naming its field; an attachment satisfies a verified tag (I19)
// (slice 4 plan, sections 2 and 4; ruling 34; R156).
func TestAttachmentRefs(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithScopes("read", "write", "attach"))
		var tk api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "t:1", "title": "Receipt layout"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		key := tk.Ticket.Key
		upload := func(name string, shade uint8) string {
			var up api.AttachmentUploadOut
			impl.Upload(key, name, tinyPNG(t, shade), apitest.UploadForm{IdempotencyKey: "u:" + name}).WantStatus(t, http.StatusCreated).JSON(t, &up)
			return up.Attachment.ID
		}
		before, after := upload("before.png", 10), upload("after.png", 200)

		var note api.EntryAppendOut
		impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": "n:1", "type": "evidence",
			"body":     "Before and after:\n\n![Before](attachment:" + before + ")\n\nQuoted: `![x](attachment:" + after + ")`",
			"evidence": []any{body{"attachment": after}}, "confidence": "verified", "fields": body{"evidence_key": "receipts"}}).
			WantStatus(t, http.StatusCreated).JSON(t, &note)
		var got api.EntryGetOut
		impl.Call("entry.get", apitest.P{"key": key, "id": note.Entry.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if r := got.Entry.Refs; len(r) != 2 || r[0].ID != before || r[1].ID != after || r[0].Attached == nil {
			t.Errorf("entry.get refs %+v", r)
		}
		var page api.EntryListOut
		impl.CallQuery("entry.list", apitest.P{"key": key}, url.Values{}, nil).WantStatus(t, http.StatusOK).JSON(t, &page)
		if len(page.Refs) != 1 || page.Refs[0].ID != before || page.Refs[0].Attached != nil {
			t.Errorf("entry.list refs %+v", page.Refs)
		}
		p := impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": "n:2", "type": "note",
			"body": "![gone](attachment:at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y)"}).WantProblem(t, 422, "invalid_reference")
		if p.Field != "body" {
			t.Errorf("refusal field %q", p.Field)
		}

		// The summary: its notes' image, listed whole on summary.get and
		// compact on the view.
		var s api.SummaryGetOut
		impl.Call("summary.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
		notes := "The after shot: ![After](attachment:" + after + ")"
		impl.Call("summary.update", apitest.P{"key": key}, body{"idempotency_key": "s:1", "expected_version": s.Summary.Version, "notes": notes}).
			WantStatus(t, http.StatusOK)
		impl.Call("summary.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
		if len(s.Refs) != 1 || s.Refs[0].ID != after {
			t.Errorf("summary.get refs %+v", s.Refs)
		}
		var view api.TicketGetOut
		impl.CallQuery("ticket.get", apitest.P{"key": key}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &view)
		if view.Current == nil || len(view.Current.Refs) != 1 || view.Current.Refs[0].Attached != nil {
			t.Errorf("the view's refs %+v", view.Current)
		}

		// An item's evidence.
		var it api.ItemAddOut
		impl.Call("item.add", apitest.P{"key": key}, body{"idempotency_key": "i:1", "text": "Check the receipt",
			"evidence": []any{body{"attachment": before}}, "confidence": "verified"}).WantStatus(t, http.StatusCreated).JSON(t, &it)
		var ig api.ItemGetOut
		impl.Call("item.get", apitest.P{"key": key, "id": it.Item.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &ig)
		if len(ig.Refs) != 1 || ig.Refs[0].ID != before {
			t.Errorf("item.get refs %+v", ig.Refs)
		}
		w.Check(t)
	})
}
