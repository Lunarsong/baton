package ticket

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"baton/internal/api"
)

// TestApprovalPartCutFirst (R406 part 4): ticket.get's approval part is
// cut whole before any other part, counted under omitted's approval, since
// wait.get reads it: at the write limits the view with it cut is the view
// without it; with room it stays and nothing is counted.
func TestApprovalPartCutFirst(t *testing.T) {
	const ts = int64(1791715443733)
	const tk, dk = "ABCDEFGHIJ-999999", "ABCDEFGHIJ-D99999"
	id := func(p string) string { return p + "_" + strings.Repeat("0", 26) }
	h40 := strings.Repeat("h", 40)
	compact := api.Actor{Handle: h40, Kind: "agent", Credential: "connection_token", Role: h40, HostLabel: h40, HostLabelReported: true,
		Session: id("s")}
	x := func(n int) string { return strings.Repeat("x", n) }
	part := func() *api.CurrentApproval {
		a := &api.CurrentApproval{Wait: id("w"), OwedBy: api.OwedBy{Party: "role:" + h40, Actors: []string{h40}}}
		for i := 0; i < 10; i++ {
			a.Shared = append(a.Shared, api.ApprovalShare{To: h40, Level: "weigh_in", By: h40, At: ts})
			a.Leanings = append(a.Leanings, api.ApprovalLeaning{By: h40, Lean: "send_back", Line: x(200), At: ts})
		}
		return a
	}
	encode := func(v any) []byte {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	got, want := goldenOut3(x, x, x, ts, tk, dk, id, h40, compact), goldenOut3(x, x, x, ts, tk, dk, id, h40, compact)
	got.Current.Approval = part()
	want.Current.Omitted["approval"] = 1
	fitView(got)
	fitView(want)
	if got.Current.Approval != nil {
		t.Fatal("the view at the write limits kept its approval part")
	}
	if g, h := encode(got), encode(want); !bytes.Equal(g, h) {
		t.Errorf("the view with its approval part cut differs from the view without it: %d bytes, omitted %v; want %d bytes, omitted %v",
			len(g), got.Current.Omitted, len(h), want.Current.Omitted)
	}

	roomy := &api.TicketGetOut{Current: &api.CurrentView{Omitted: map[string]int{}, Approval: part()}}
	fitView(roomy)
	if roomy.Current.Approval == nil || roomy.Current.Omitted["approval"] != 0 {
		t.Errorf("a view with room: approval part kept %v, omitted %v", roomy.Current.Approval != nil, roomy.Current.Omitted)
	}
}
