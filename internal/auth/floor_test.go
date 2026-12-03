package auth_test

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/auth"
	"baton/internal/core"
	"baton/internal/registry"
)

// floorFile is testdata/floor.json: the human-only web-session floor, the
// owner's decision, as the registry declares it and as the credential maps
// decide which secret is a web session.
type floorFile struct {
	About      string            `json:"about"`
	Operations []floorOp         `json:"operations"`
	RowKinds   map[string]string `json:"row_kinds"`
	CredKinds  map[string]string `json:"cred_kinds"`
	// RegistryCreds maps "<actor credential>/<actor kind>" to the registry
	// credential kind it is admitted as, none_of_them for 0.
	RegistryCreds map[string]string `json:"registry_creds"`
}

// floorOp is one operation on the floor.
type floorOp struct {
	Name   string   `json:"name"`
	Creds  []string `json:"creds"`
	Access string   `json:"access"`
	Scope  string   `json:"scope"`
}

func (o floorOp) String() string {
	return "credentials [" + strings.Join(o.Creds, ",") + "], access " + o.Access + ", scope " + o.Scope
}

func readFloorFile(t *testing.T) floorFile {
	t.Helper()
	raw, err := os.ReadFile("testdata/floor.json")
	if err != nil {
		t.Fatal(err)
	}
	var f floorFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Operations) == 0 || len(f.RowKinds) == 0 || len(f.CredKinds) == 0 || len(f.RegistryCreds) == 0 {
		t.Fatalf("testdata/floor.json is incomplete: %d operations, %d row kinds, %d credential kinds, %d registry credentials",
			len(f.Operations), len(f.RowKinds), len(f.CredKinds), len(f.RegistryCreds))
	}
	return f
}

// TestFloorPinned pins the human-only web-session floor, the owner's
// decision (R117c): only a person, in a web session, does what is on it.
// The registry puts exactly the operations testdata/floor.json lists on the
// floor, each with the same credential kinds, access and scope, so no
// operation enters or leaves the floor unseen, and each accepts a web
// session alone. The three maps that decide a secret's credential match it
// too: each token letter's row kind (auth.RowKinds; c and m a connection
// token, w alone a web session), each row kind's actor credential
// (auth.CredKinds), and each actor credential's registry kind
// (core.CredKindOf), which the floor compares; only a web session is
// admitted as the web. The floor only grows (TestFloorSetOnlyGrows): an
// operation that joins it is added to the file in the same change. Guard
// floor_pinned.
func TestFloorPinned(t *testing.T) {
	f := readFloorFile(t)
	want := map[string]floorOp{}
	for _, o := range f.Operations {
		if _, dup := want[o.Name]; dup {
			t.Fatalf("testdata/floor.json lists %s twice", o.Name)
		}
		want[o.Name] = o
	}
	got := map[string]floorOp{}
	for _, s := range append(api.Specs(), api.SystemSpecs()...) {
		if !s.IsFloor() {
			continue
		}
		got[s.Name] = floorOp{Name: s.Name, Creds: s.Creds.Kinds(), Access: s.Access.String(), Scope: s.Scope.String()}
		if s.Creds&^registry.None != registry.Web {
			t.Errorf("%s is on the floor but accepts %v", s.Name, s.Creds.Kinds())
		}
	}
	var left, joined, differ []string
	for n, w := range want {
		o, ok := got[n]
		switch {
		case !ok:
			left = append(left, n)
		case o.String() != w.String():
			differ = append(differ, n+": "+o.String()+", want "+w.String())
		}
	}
	for n := range got {
		if _, ok := want[n]; !ok {
			joined = append(joined, n)
		}
	}
	sort.Strings(left)
	sort.Strings(joined)
	sort.Strings(differ)
	for _, n := range left {
		t.Errorf("%s is not on the floor; testdata/floor.json puts it there", n)
	}
	for _, n := range joined {
		t.Errorf("%s is on the floor but not in testdata/floor.json", n)
	}
	for _, d := range differ {
		t.Errorf("%s", d)
	}
	t.Logf("%d operations on the floor (testdata/floor.json: %d)", len(got), len(want))

	rows, creds := auth.RowKinds(), auth.CredKinds()
	equalKinds(t, "auth.RowKinds", rows, f.RowKinds)
	equalKinds(t, "auth.CredKinds", creds, f.CredKinds)

	// Every actor credential a row kind identifies as, and those no
	// request carries, is pinned for every actor kind.
	actorCreds := map[string]bool{core.CredSystem: true, core.CredSeed: true, core.CredNone: true}
	for _, c := range creds {
		actorCreds[c] = true
	}
	for c := range actorCreds {
		for _, kind := range []string{core.KindHuman, core.KindAgent, core.KindSystem} {
			if _, ok := f.RegistryCreds[c+"/"+kind]; !ok {
				t.Errorf("testdata/floor.json has no registry credential for %s/%s", c, kind)
			}
		}
	}
	keys := make([]string, 0, len(f.RegistryCreds))
	for k := range f.RegistryCreds {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		cred, kind, _ := strings.Cut(key, "/")
		k := core.CredKindOf(&core.Actor{Cred: cred, Kind: kind})
		name := "none_of_them"
		if k != 0 {
			name = k.String()
		}
		if name != f.RegistryCreds[key] {
			t.Errorf("core.CredKindOf(%s, %s) is %s, want %s", cred, kind, name, f.RegistryCreds[key])
		}
		if k == registry.Web && cred != core.CredWebSession {
			t.Errorf("the actor credential %s is admitted as the web", cred)
		}
	}

	// A web session: the letter w alone, its row kind, its actor
	// credential, and the registry's web.
	if rows[auth.KindWeb] != "web_session" || creds["web_session"] != core.CredWebSession ||
		core.CredKindOf(&core.Actor{Cred: core.CredWebSession, Kind: core.KindHuman}) != registry.Web {
		t.Error("the web session's letter, row kind, actor credential and registry kind are not w, web_session, web_session and the web")
	}
	for letter, row := range rows {
		if row == "web_session" && letter != auth.KindWeb {
			t.Errorf("the letter %s also names a web session", letter)
		}
	}
	for row, cred := range creds {
		if cred == core.CredWebSession && row != "web_session" {
			t.Errorf("the row kind %s also identifies as a web session", row)
		}
	}
}

// equalKinds reports each key whose value differs between got and want.
func equalKinds(t *testing.T, what string, got, want map[string]string) {
	t.Helper()
	keys := map[string]bool{}
	for k := range got {
		keys[k] = true
	}
	for k := range want {
		keys[k] = true
	}
	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	for _, k := range sorted {
		if got[k] != want[k] {
			t.Errorf("%s[%q] is %q, want %q", what, k, got[k], want[k])
		}
	}
}
