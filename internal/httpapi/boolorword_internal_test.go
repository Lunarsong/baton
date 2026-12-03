package httpapi

import (
	"net/http"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"baton/internal/api"
	"baton/internal/registry"
)

// TestReviewByOtherSchema (R305): the description gives a move's
// review_by_other as one of a boolean and "session", so the UI's types read
// boolean | "session", and the schema check holds a request to those.
func TestReviewByOtherSchema(t *testing.T) {
	r := registry.New()
	api.Register(r)
	hapi, err := build(http.NewServeMux(), r, nil)
	if err != nil {
		t.Fatal(err)
	}
	hreg := hapi.OpenAPI().Components.Schemas
	guards := hreg.Map()["Guards"]
	if guards == nil {
		t.Fatal("no Guards schema")
	}
	p := guards.Properties["review_by_other"]
	if p == nil || len(p.OneOf) != 2 || p.OneOf[0].Type != huma.TypeBoolean ||
		len(p.OneOf[1].Enum) != 1 || p.OneOf[1].Enum[0] != "session" {
		t.Fatalf("review_by_other is described as %+v; want one of a boolean and \"session\"", p)
	}
	for _, c := range []struct {
		v  any
		ok bool
	}{{true, true}, {false, true}, {"session", true}, {"actor", false}, {1, false}} {
		res := &huma.ValidateResult{}
		huma.Validate(hreg, guards, huma.NewPathBuffer([]byte{}, 0), huma.ModeWriteToServer,
			map[string]any{"review_by_other": c.v}, res)
		if (len(res.Errors) == 0) != c.ok {
			t.Errorf("review_by_other %#v: errors %v; want ok=%v", c.v, res.Errors, c.ok)
		}
	}
}
