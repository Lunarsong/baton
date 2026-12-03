package doc_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/doc"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDocStillRightGoneOperation (R362): a section naming an operation
// gone since it was saved needs updating, and Mark as still right clears
// it. doc.marked_still_right names the operation without a seq, as the
// section's read gives its change, since no event dates its going; neither
// carries Gone's seq, 9223372036854775807, which a JavaScript number can't
// hold exactly.
func TestDocStillRightGoneOperation(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		key := w.create(w.plan, "# Guest checkout\n\nThe design.\n\n## Flow\n\nCall `ticket.create` first.\n")
		prev := doc.RefChanges()
		t.Cleanup(func() { doc.UseRefChanges(prev) })
		doc.UseRefChanges(func(c *core.Cmd, refs []doc.Ref) (map[doc.Ref]int64, error) {
			out, err := prev(c, refs)
			if out == nil {
				out = map[doc.Ref]int64{}
			}
			for _, r := range refs {
				if r.Kind == "operation" {
					out[r] = doc.Gone
				}
			}
			return out, err
		})
		if f := w.flags(key); !f["h2"] {
			t.Fatalf("with ticket.create gone the outline flags %v, want h2", f)
		}
		const gone = "9223372036854775807"
		read := w.lead.Call("doc.read", apitest.P{"ws": apitest.PA, "doc": key, "section": "h2"}, nil).WantSuccess(t)
		if body := string(read.Body); strings.Contains(body, gone) || !strings.Contains(body, `"name":"ticket.create","change":"gone"`) {
			t.Errorf("the section's read %s: want ticket.create gone, with no seq", body)
		}
		w.stillRight(w.lead, key, 1, "h2").WantStatus(t, http.StatusOK)
		var payload string
		if err := w.Store().W.QueryRowContext(context.Background(), "SELECT payload FROM event WHERE type = 'doc.marked_still_right'").
			Scan(&payload); err != nil || strings.Contains(payload, gone) || !strings.Contains(payload, `{"kind":"operation","name":"ticket.create"}`) {
			t.Errorf("doc.marked_still_right's payload %s (%v): want ticket.create named without a seq", payload, err)
		}
		if f := w.flags(key); f["h2"] {
			t.Errorf("after the mark the outline flags %v, want h2 cleared", f)
		}
		w.Check(t)
	})
}
