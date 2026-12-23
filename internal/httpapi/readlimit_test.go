package httpapi

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"baton/internal/api"
	"baton/internal/registry"
)

// Baton-Read-Limit asks for whole seconds on a GET that is not held by
// design; anything else asks for nothing, and is never refused.
func TestAskedReadLimit(t *testing.T) {
	needs := &registry.Spec{Name: "needs.get", In: api.NeedsGetIn{}}
	events := &registry.Spec{Name: "event.list", In: api.EventListIn{}}
	for _, c := range []struct {
		name, method, target, header string
		spec                         *registry.Spec
		want                         time.Duration
	}{
		{"seconds", "GET", "/v1/needs", "30", needs, 30 * time.Second},
		{"more than the server gives: the engine's to cut", "GET", "/v1/needs", "600", needs, 600 * time.Second},
		{"no header", "GET", "/v1/needs", "", needs, 0},
		{"a write", "POST", "/v1/needs", "30", needs, 0},
		{"not whole seconds", "GET", "/v1/needs", "2.5", needs, 0},
		{"a unit", "GET", "/v1/needs", "30s", needs, 0},
		{"negative", "GET", "/v1/needs", "-1", needs, 0},
		{"past any number of seconds", "GET", "/v1/needs", "99999999999999999999", needs, 0},
		{"a long-poll", "GET", "/v1/events?wait=25", "30", events, 0},
		{"a one-shot read of the feed", "GET", "/v1/events?wait=0", "30", events, 30 * time.Second},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(c.method, c.target, nil)
			if c.header != "" {
				r.Header.Set(ReadLimitHeader, c.header)
			}
			hc := humago.NewContext(&huma.Operation{}, r, httptest.NewRecorder())
			if got := askedReadLimit(hc, c.spec); got != c.want {
				t.Errorf("asked for %v, want %v", got, c.want)
			}
		})
	}
}
