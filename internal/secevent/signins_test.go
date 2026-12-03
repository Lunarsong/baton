package secevent_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSignInsRecorded: a sign-in records signed_in with its account, its
// credential and its address; a failed one names the account its handle
// names and auth.login; the operators' list keeps to refusals
// (signin_record, sec_list_refusals).
func TestSignInsRecorded(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.NewReal(t, engine)
		lead := w.ActorID(apitest.LeadHandle)
		w.Anonymous().From("198.51.100.30").Call("auth.login", nil, map[string]any{"handle": "lead", "password": w.Lead().Password}).
			WantStatus(t, http.StatusOK)
		for i := 0; i < 2; i++ {
			w.Anonymous().From("198.51.100.9").Call("auth.login", nil, map[string]any{"handle": "lead", "password": "not the password"}).
				WantProblem(t, 401, "unauthenticated")
		}
		w.RunJob(t, "secevent.flush")
		st := w.Store()
		if got := rows(t, st, "code = ? AND actor_id = ? AND address = '198.51.100.30'", core.SecSignedIn, lead); len(got) != 1 ||
			got[0].CredentialID == "" || got[0].Count != 1 {
			t.Errorf("the sign-in's rows %+v, want one with its credential, counting 1", got)
		}
		if got := rows(t, st, "code = 'unauthenticated' AND actor_id = ? AND operation = 'auth.login'", lead); len(got) != 1 ||
			got[0].Count != 2 || got[0].Address != "198.51.100.9" {
			t.Errorf("the failed sign-ins' rows %+v, want one naming lead's account, counting 2 from 198.51.100.9", got)
		}
		var out api.SecurityEventListOut
		w.Lead().Call("security_event.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		for _, e := range out.Events {
			if e.Code == core.SecSignedIn {
				t.Errorf("security_event.list lists a sign-in: %+v", e)
			}
		}
		if len(out.Events) == 0 {
			t.Error("security_event.list lists no refusal")
		}
	})
}
