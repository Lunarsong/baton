package focus_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestEventsByProject (BAT-82): event.read by a project's key answers the
// versions of the focus that move it, in both forms their payload has, with
// or without types: its page says from them that it was paused and brought
// back. Another project's moves stay out, also those of a key its own
// begins (PA-1, PA-10), as does every version for a ticket the focus never
// named. The events still name no ticket, and a project's place in the
// focus moves nothing that tells its last change.
func TestEventsByProject(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		for i := range 22 {
			var out api.TicketCreateOut
			w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": fmt.Sprintf("by-project-%d", i),
				"title": fmt.Sprintf("Project %d", i), "summary": body{"goal": "A project the focus ranks."}}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			w.keys = append(w.keys, out.Ticket.Key)
			w.exec(t, "UPDATE ticket SET type = 'arc', state = 'building' WHERE workspace_id = ? AND number = ?", w.WS(apitest.PA), number(out.Ticket.Key))
		}
		one, two, ten, task := w.keys[0], w.keys[1], w.keys[9], w.keys[3]
		if !strings.HasPrefix(ten, one) {
			t.Fatalf("%s does not begin with %s", ten, one)
		}
		seqOf := func(key string) (updated, version int64) {
			t.Helper()
			if err := w.Store().W.QueryRowContext(t.Context(), "SELECT updated_seq, version FROM ticket WHERE workspace_id = ? AND number = ?",
				w.WS(apitest.PA), number(key)).Scan(&updated, &version); err != nil {
				t.Fatal(err)
			}
			return updated, version
		}
		wasSeq, wasVersion := seqOf(one)

		many := func(first ...string) []body { // more changes than a version lists
			var next []body
			for _, k := range append(first, w.keys[10:]...) {
				next = append(next, body{"arc": k})
			}
			return next
		}
		change(w.lead, 0, body{"now": []body{{"arc": one}}}).WantStatus(t, http.StatusOK)
		change(w.lead, 1, body{"paused": []body{{"arc": one}}}).WantStatus(t, http.StatusOK)
		change(w.lead, 2, body{"paused": []body{{"arc": one}}, "next": []body{{"arc": ten}}}).WantStatus(t, http.StatusOK)
		change(w.lead, 3, body{"next": many(one, ten, two)}).WantStatus(t, http.StatusOK)
		change(w.lead, 4, body{"next": many(ten, two)}).WantStatus(t, http.StatusOK) // one leaves, and a version stored whole does not list it

		read := func(key string, types ...string) []string {
			t.Helper()
			q := url.Values{"ticket": {key}, "full": {"true"}}
			if len(types) > 0 {
				q["types"] = types
			}
			var out struct {
				Events []struct {
					Type    string          `json:"type"`
					Tickets []string        `json:"tickets"`
					Data    json.RawMessage `json:"data"`
				} `json:"events"`
			}
			w.lead.CallQuery("event.read", apitest.P{"ws": apitest.PA}, q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			var got []string
			for _, e := range out.Events {
				if e.Type != "focus.changed" {
					continue
				}
				if len(e.Tickets) > 0 {
					t.Errorf("a version of the focus names %v among its tickets", e.Tickets)
				}
				var p struct {
					Version int             `json:"version"`
					Changes []string        `json:"changes"`
					Body    json.RawMessage `json:"body"`
				}
				if err := json.Unmarshal(e.Data, &p); err != nil {
					t.Fatal(err)
				}
				line := fmt.Sprintf("v%d", p.Version)
				for _, c := range p.Changes {
					if rest, ok := strings.CutPrefix(c, key+": "); ok {
						line += " " + rest
					}
				}
				if len(p.Body) > 0 {
					line += " whole"
				}
				got = append(got, line)
			}
			return got
		}
		for _, c := range []struct {
			key  string
			want []string
		}{
			{one, []string{"v1 later to now #1 (at least 1)", "v2 now #1 (at least 1) to paused #1", "v4 whole", "v5 whole"}},
			{ten, []string{"v3 later to next #1", "v4 whole", "v5 whole"}},
			{two, []string{"v4 whole", "v5 whole"}},
			{task, nil},
		} {
			for _, types := range [][]string{nil, {"focus.changed"}, {"ticket.*,focus.changed"}} {
				if got := read(c.key, types...); !slices.Equal(got, c.want) {
					t.Errorf("event.read ticket=%s types=%v: %q; want %q", c.key, types, got, c.want)
				}
			}
		}
		if got := read(one, "ticket.*"); got != nil {
			t.Errorf("types=ticket.* answers versions of the focus: %q", got)
		}
		if seq, version := seqOf(one); seq != wasSeq || version != wasVersion {
			t.Errorf("the focus moved %s's updated_seq %d to %d, version %d to %d", one, wasSeq, seq, wasVersion, version)
		}
	})
}
