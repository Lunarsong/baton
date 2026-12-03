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

// TestMeUpdateNeedsGroup (R464, R469): a person's Dashboard grouping is
// kind until they choose; me.update sets it to project and back, alone or
// with another setting, each change raising the version by one and
// recording one person.updated whose changes name it; auth.session and a
// sign-in read it back. A grouping the API does not ship is refused as a
// validation problem on needs_group and changes nothing. Guard
// me_update_needs_group.
func TestMeUpdateNeedsGroup(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		if got := me(t, dev).Person.NeedsGroup; got != "kind" {
			t.Fatalf("a new person's grouping is %q, want kind", got)
		}
		updated := func() int { return count(t, w, "event WHERE workspace_id = 0 AND type = 'person.updated'") }
		for _, b := range []body{{"needs_group": "project"}, {"needs_group": "kind", "palette": "graphite"}, {"needs_group": "project"}} {
			v, events := me(t, dev).Person.Version, updated()
			send := body{"expected_version": v}
			for k, val := range b {
				send[k] = val
			}
			var out api.MeUpdateOut
			dev.Call("me.update", nil, send).WantStatus(t, http.StatusOK).JSON(t, &out)
			got := me(t, dev).Person
			if got.NeedsGroup != b["needs_group"] || out.Person.Version != v+1 || got.Version != v+1 {
				t.Errorf("me.update %v: auth.session reads %s at version %d (reply %d); want %s at %d", b, got.NeedsGroup, got.Version,
					out.Person.Version, b["needs_group"], v+1)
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
		if in.Person.NeedsGroup != "project" {
			t.Errorf("a sign-in reads the grouping %q, want project", in.Person.NeedsGroup)
		}

		v, events := me(t, dev).Person.Version, updated()
		for _, g := range []string{"goal", "Kind", ""} {
			p := dev.Call("me.update", nil, body{"expected_version": v, "needs_group": g}).WantProblem(t, http.StatusBadRequest, "validation_failed")
			if g != "" && !strings.HasSuffix(p.Field, "needs_group") {
				t.Errorf("needs_group %q: refused %+v; want it on needs_group", g, p)
			}
		}
		if p := me(t, dev).Person; p.Version != v || p.NeedsGroup != "project" || updated() != events {
			t.Errorf("after the refusals: %+v, %d person.updated events more", p, updated()-events)
		}
		w.Check(t)
	})
}
