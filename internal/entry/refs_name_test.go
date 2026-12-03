package entry_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRefsNameTheFile: a read's refs name each attachment, its file name,
// size and kind, so a chip needs no read of its own (R223): whole on
// entry.get, and on entry.list the name's first 45 characters with … where
// it was cut.
func TestRefsNameTheFile(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithScopes("read", "write", "attach"))
		var tk api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "t:1", "title": "Receipt layout"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		key := tk.Ticket.Key
		long := strings.Repeat("receipt-", 7) + "after.png"
		png := tinyPNG(t, 40)
		ids := map[string]string{}
		for _, name := range []string{"before.png", long} {
			var up api.AttachmentUploadOut
			impl.Upload(key, name, png, apitest.UploadForm{IdempotencyKey: "u:" + name}).WantStatus(t, http.StatusCreated).JSON(t, &up)
			ids[name] = up.Attachment.ID
		}
		var note api.EntryAppendOut
		impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": "n:1", "type": "note",
			"body": "Before: " + ids["before.png"] + "\n\nAfter: " + ids[long]}).WantStatus(t, http.StatusCreated).JSON(t, &note)

		check := func(read string, refs []api.AttachmentInfo, longName string) {
			t.Helper()
			want := map[string]string{ids["before.png"]: "before.png", ids[long]: longName}
			if len(refs) != 2 {
				t.Fatalf("%s refs %+v", read, refs)
			}
			for _, r := range refs {
				if r.Filename != want[r.ID] || r.Size != int64(len(png)) || r.Kind != api.AttachmentImage {
					t.Errorf("%s ref %s: filename %q size %d kind %q; want %q, %d, image", read, r.ID, r.Filename, r.Size, r.Kind, want[r.ID], len(png))
				}
			}
		}
		var got api.EntryGetOut
		impl.Call("entry.get", apitest.P{"key": key, "id": note.Entry.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		check("entry.get", got.Entry.Refs, long)
		var page api.EntryListOut
		impl.CallQuery("entry.list", apitest.P{"key": key}, url.Values{}, nil).WantStatus(t, http.StatusOK).JSON(t, &page)
		check("entry.list", page.Refs, string([]rune(long)[:45])+"…")
		w.Check(t)
	})
}
