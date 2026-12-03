package proposal_test

import (
	"context"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDoneForYouUndecodable: a proposal a coordinator approved whose
// stored body no longer decodes fails closed for that row alone. pam, a
// member who could have approved it, is no longer shown it, and her
// needs.get and notification.list still answer; lead, an admin, sees it.
func TestDoneForYouUndecodable(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		pam := w.Human("pam", apitest.Member, apitest.PA)
		key := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		w.name(nil)
		w.lc.Call("ticket.transition", w.params(key), w.approval(key)).WantStatus(t, http.StatusOK)
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE proposal SET body = ? WHERE workspace_id = ? AND operation = ?",
			"{", w.WS(apitest.PA), "ticket.transition"); err != nil {
			t.Fatal(err)
		}
		for who, c := range map[string]*apitest.Client{"pam": pam, "lead": w.lead} {
			c.Call("notification.list", nil, nil).WantStatus(t, http.StatusOK)
			rows := doneFor(t, c)
			if want := who == "lead"; (len(rows) == 1) != want || len(rows) > 1 {
				t.Fatalf("%s's Done for you lists %+v for an undecodable %s; want a row: %v", who, rows, key, want)
			}
		}
		var out api.NeedsGetOut
		pam.Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	})
}
