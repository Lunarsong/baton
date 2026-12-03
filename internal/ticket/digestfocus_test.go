package ticket_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDigestFocusLine (arcs plan, section 2; CMA-G6): an agent's digest,
// through digest.get and session.start, names no focus before one is set,
// then the release, Now's arcs by rank and the paused arcs by key.
func TestDigestFocusLine(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		focusOf := func() string {
			t.Helper()
			var d api.Digest
			impl.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
			return d.Focus
		}
		if got := focusOf(); got != "" {
			t.Fatalf("the digest's focus before any focus is set: %q; want none", got)
		}
		a, b, c := w.arcIn("building", "Checkout redesign"), w.arcIn("building", "Search revamp"), w.arcIn("building", "Gift cards")
		w.changeFocus(body{"release": body{"name": "Release 1.4"}, "now": []body{{"arc": b}, {"arc": a}}, "paused": []body{{"arc": c}}})
		want := "Release 1.4: " + b + ", " + a + " now; " + c + " paused"
		if got := focusOf(); got != want {
			t.Errorf("digest.get's focus: %q; want %q", got, want)
		}
		m := impl.Connection()
		var started api.SessionStartOut
		m.Call("session.start", nil, map[string]any{"acting_roles": map[string]string{apitest.PA: "implementer"},
			"install_id": m.InstallID, "host_label": m.HostLabel, "client_version": "1.0.0"}).
			WantStatus(t, http.StatusCreated).JSON(t, &started)
		if started.Digest == nil || started.Digest.Focus != want {
			t.Errorf("session.start's digest: %+v; want the focus %q", started.Digest, want)
		}
	})
}
