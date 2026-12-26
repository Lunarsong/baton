package httpapi

import (
	"strings"
	"testing"

	"baton/internal/api"
)

// A frame's id is the cursor map to resume after its event: a workspace
// with a later event in the page sits just before it, and the last frame's
// id is next_after.
func TestStreamFrameIDs(t *testing.T) {
	out := &api.EventListOut{NextAfter: "PA:20,PB:9,PC:4", Events: []api.Event{
		{Workspace: "PA", Seq: 11, Type: "ticket.created", Before: api.Place{Seq: 10}},
		{Workspace: "PB", Seq: 7, Type: "ticket.created", Before: api.Place{Seq: 6}},
		{Workspace: "PA", Seq: 15, Type: "ticket.updated", Before: api.Place{Seq: 14, Mark: "1a2b3c4d"}},
	}}
	b, err := streamFrames(out)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, line := range strings.Split(string(b), "\n") {
		if id, ok := strings.CutPrefix(line, "id: "); ok {
			ids = append(ids, id)
		}
	}
	want := []string{"PA:14-1a2b3c4d,PB:6,PC:4", "PA:14-1a2b3c4d,PB:9,PC:4", "PA:20,PB:9,PC:4"}
	if strings.Join(ids, " ") != strings.Join(want, " ") {
		t.Fatalf("ids %q; want %q", ids, want)
	}
	if strings.Contains(string(b), "event: ") || !strings.HasSuffix(string(b), "}\n\n") {
		t.Fatalf("frames carry an event: line or end badly: %q", b)
	}
}

// A frame at 50 workspaces, each key and sequence at its limit, with a
// compact event at the identity limits, is within StreamFrameBudget (R200,
// CM3-G7).
func TestStreamFrameBudget(t *testing.T) {
	h40 := strings.Repeat("h", 40)
	key := "ABCDEFGHIJ-999999"
	ev := api.Event{Workspace: "ABCDEFGHIJ", Seq: 999999999999999999, At: 1791715443733, Type: "ticket.state_remapped",
		ObjectType: "ticket", Object: key, Version: 999999999, Tickets: []string{key, key},
		Actor: api.Actor{Handle: h40, Kind: "agent", Credential: "connection_token", Role: h40, HostLabel: h40,
			HostLabelReported: true, Session: "s_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"}}
	for _, n := range []int{1, 10, 50} {
		cursors := make([]string, n)
		for i := range cursors {
			cursors[i] = "ABCDEFGHIJ:999999999999999999-1a2b3c4d"
		}
		b, err := streamFrames(&api.EventListOut{NextAfter: strings.Join(cursors, ","), Events: []api.Event{ev}})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("a frame at %2d cursors: %4d bytes", n, len(b))
		if len(b) > StreamFrameBudget {
			t.Errorf("a frame at %d cursors is %d bytes, over %d", n, len(b), StreamFrameBudget)
		}
	}
}
