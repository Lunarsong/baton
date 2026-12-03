package identity_test

import (
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestEnrolmentAsksForAttach: an enrolment request may ask for attach, as
// connection.add gives it, and its approval grants it with no tick, since
// attach is no power, or narrows it away (ruling R235).
func TestEnrolmentAsksForAttach(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()

		d := newDevice(96, "box-p")
		ask(t, w, d, askBody(d, "pics-1", true, map[string]string{apitest.PA: "implementer"}, "read", "write", "attach"))
		if v := card(t, lead, d.out.Request.ID); !slices.Contains(v.Scopes, "attach") {
			t.Fatalf("the card shows scopes %v; want attach among them", v.Scopes)
		}
		var out api.EnrolmentApproveOut
		approve(t, lead, d, body{"confirm": newTicks}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if got := one[string](t, w, "SELECT scopes FROM connection WHERE id = ?", out.Connection.ID); got != `["attach","read","write"]` {
			t.Errorf("the connection's scopes are %s; want attach, read and write", got)
		}

		narrow := newDevice(97, "box-q")
		ask(t, w, narrow, askBody(narrow, "pics-2", true, map[string]string{apitest.PA: "implementer"}, "read", "write", "attach"))
		approve(t, lead, narrow, body{"confirm": newTicks, "scopes": []string{"read", "write"}}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if got := one[string](t, w, "SELECT scopes FROM connection WHERE id = ?", out.Connection.ID); got != `["read","write"]` {
			t.Errorf("the narrowed connection's scopes are %s; want read and write", got)
		}

		// An approval that narrows away another permission names attach
		// among those it keeps.
		kept := newDevice(98, "box-r")
		ask(t, w, kept, askBody(kept, "pics-3", true, map[string]string{apitest.PA: "implementer"}, "read", "write", "attach", "decide"))
		approve(t, lead, kept, body{"confirm": newTicks, "scopes": []string{"read", "write", "attach"}}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if got := one[string](t, w, "SELECT scopes FROM connection WHERE id = ?", out.Connection.ID); got != `["attach","read","write"]` {
			t.Errorf("the connection that kept attach has scopes %s; want attach, read and write", got)
		}
		w.Check(t)
	})
}
