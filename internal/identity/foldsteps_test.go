package identity_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestMeUpdateFoldSteps (BAT-D113): which steps a project's page folds for
// a person follows the workspace until they choose; me.update sets
// all_but_active, finished and workspace again, alone or with another
// setting, each change raising the version by one and recording one
// person.updated whose changes name it; auth.session and a sign-in read it
// back. A value the API does not ship is refused as a validation problem on
// fold_steps and changes nothing. Guard me_update_fold_steps.
func TestMeUpdateFoldSteps(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		if got := me(t, dev).Person.FoldSteps; got != "workspace" {
			t.Fatalf("a new person's fold_steps is %q, want workspace", got)
		}
		updated := func() int { return count(t, w, "event WHERE workspace_id = 0 AND type = 'person.updated'") }
		for _, b := range []body{{"fold_steps": "all_but_active"}, {"fold_steps": "finished", "palette": "graphite"}, {"fold_steps": "workspace"}, {"fold_steps": "all_but_active"}} {
			v, events := me(t, dev).Person.Version, updated()
			send := body{"expected_version": v}
			for k, val := range b {
				send[k] = val
			}
			var out api.MeUpdateOut
			dev.Call("me.update", nil, send).WantStatus(t, http.StatusOK).JSON(t, &out)
			got := me(t, dev).Person
			if got.FoldSteps != b["fold_steps"] || out.Person.Version != v+1 || got.Version != v+1 {
				t.Errorf("me.update %v: auth.session reads %s at version %d (reply %d); want %s at %d", b, got.FoldSteps, got.Version,
					out.Person.Version, b["fold_steps"], v+1)
			}
			if n := updated() - events; n != 1 {
				t.Errorf("me.update %v: %d person.updated events, want 1", b, n)
			}
			var p struct {
				Changes map[string]any `json:"changes"`
			}
			raw := one[string](t, w, `SELECT payload FROM event WHERE workspace_id = 0 AND type = 'person.updated' ORDER BY seq DESC LIMIT 1`)
			if err := json.Unmarshal([]byte(raw), &p); err != nil || !reflect.DeepEqual(p.Changes, map[string]any(b)) {
				t.Errorf("me.update %v: person.updated's changes are %v (%v)", b, p.Changes, err)
			}
		}
		var in api.SignedIn
		login(w, "dev-1", dev.Password).WantStatus(t, http.StatusOK).JSON(t, &in)
		if in.Person.FoldSteps != "all_but_active" {
			t.Errorf("a sign-in reads fold_steps %q, want all_but_active", in.Person.FoldSteps)
		}

		v, events := me(t, dev).Person.Version, updated()
		for _, g := range []string{"all", "Finished", "none"} {
			p := dev.Call("me.update", nil, body{"expected_version": v, "fold_steps": g}).WantProblem(t, http.StatusBadRequest, "validation_failed")
			if !strings.HasSuffix(p.Field, "fold_steps") {
				t.Errorf("fold_steps %q: refused %+v; want it on fold_steps", g, p)
			}
		}
		if p := me(t, dev).Person; p.Version != v || p.FoldSteps != "all_but_active" || updated() != events {
			t.Errorf("after the refusals: %+v, %d person.updated events more", p, updated()-events)
		}
		w.Check(t)
	})
}
