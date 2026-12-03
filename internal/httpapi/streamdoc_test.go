package httpapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"baton/internal/store"
)

// TestStreamOpenAPI (R207, B3-G1, B3-G2): the description says event.stream
// answers server-sent events, and that it may refuse 404 not_found.
func TestStreamOpenAPI(t *testing.T) {
	w := newWorld(t, store.SQLite)
	r := w.do(req{method: http.MethodGet, path: "/v1/openapi.json"})
	r.want(t, http.StatusOK, "")
	var doc struct {
		Paths map[string]map[string]struct {
			Responses map[string]struct {
				Content map[string]json.RawMessage `json:"content"`
			} `json:"responses"`
		} `json:"paths"`
	}
	r.json(t, &doc)
	op := doc.Paths["/v1/events/stream"]["get"]
	var types []string
	for k := range op.Responses["200"].Content {
		types = append(types, k)
	}
	if len(types) != 1 || types[0] != "text/event-stream" {
		t.Fatalf("event.stream's 200 is described as %v; want text/event-stream only", types)
	}
	if _, ok := op.Responses["404"]; !ok {
		t.Fatalf("event.stream's description has no 404")
	}
}
