package entry_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestBareAttachmentIDs (R223.2): a note that names attachments by bare
// id, as "after.png (at_…)", is kept, and the reply's bare_attachment
// warning names the ids and the line that cites the first, with its
// file's name; entry.get and entry.list list in refs each id's attachment
// of the workspace, so the web shows it as its chip, and nothing records
// a reference. An id in code, in a link or in an image is no bare id; an
// id of another workspace is warned of but never listed. Guards
// bare_attachment_warning and bare_attachment_refs.
func TestBareAttachmentIDs(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pa := w.ticket(w.lead, "PA")
		pa2 := w.ticket(w.lead, "PA")
		after := w.InsertAttachment(t, pa, "image/png", 640, 400, "lead")
		log := w.InsertAttachment(t, pa2, "text/plain", 0, 0, "lead")
		other := w.InsertAttachment(t, w.ticket(w.lead, "PB"), "image/png", 640, 400, "lead")
		count := func(query string, args ...any) (n int) {
			t.Helper()
			if err := w.Store().R.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		var name string
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT filename FROM attachment WHERE id = ?", after).Scan(&name); err != nil {
			t.Fatal(err)
		}

		text := "The total after the fix: after.png (" + after + "), the build log " + log + ", and " + other + "."
		var out api.EntryAppendOut
		w.try(w.lead, pa, body{"type": "note", "body": text}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		if len(out.Warnings) != 1 {
			t.Fatalf("warnings %+v; want one bare_attachment", out.Warnings)
		}
		v := out.Warnings[0]
		cite := "![" + name + "](attachment:" + after + ")"
		if v.Code != "bare_attachment" || v.Field != "body" || !strings.Contains(v.Detail, after) || !strings.Contains(v.Detail, log) ||
			!strings.Contains(v.Detail, other) || !strings.Contains(v.Detail, cite) || !strings.Contains(v.Detail, "each file of this workspace shows as a small chip") ||
			!strings.Contains(v.Detail, other+" is no file of this workspace and stays text") {
			t.Errorf("the warning %+v; want bare_attachment on body naming the three ids, each file's chip, %s as text and %s", v, other, cite)
		}
		if n := count("SELECT COUNT(*) FROM attachment_ref"); n != 0 {
			t.Errorf("%d attachment_ref rows for bare ids; want none", n)
		}

		listed := func(what string, refs []api.AttachmentInfo) {
			t.Helper()
			var ids []string
			for _, r := range refs {
				ids = append(ids, r.ID)
			}
			if strings.Join(ids, ",") != after+","+log {
				t.Errorf("%s refs %v; want %s then %s, never %s", what, ids, after, log, other)
			}
		}
		listed("entry.get", w.get(w.lead, pa, out.Entry.ID).Refs)
		listed("entry.list", w.list(w.lead, pa, url.Values{}).Refs)

		// Code, a link, an image's alt text and a cited picture name no id
		// bare.
		var quiet api.EntryAppendOut
		// The address holds a fixed id of low entropy: with a random one,
		// a keyword of the secret-entropy rule in it or in the id after it
		// can make the address look secret.
		w.try(w.lead, pa, body{"type": "note", "body": "`" + after + "` and [the log](https://example.org/at_00000000000000000000000000) and ![" + log +
			"](attachment:" + after + ")"}).WantStatus(t, http.StatusCreated).JSON(t, &quiet)
		if len(quiet.Warnings) != 0 {
			t.Errorf("warnings %+v for ids in code, a link and an image", quiet.Warnings)
		}
		w.Check(t)
	})
}
