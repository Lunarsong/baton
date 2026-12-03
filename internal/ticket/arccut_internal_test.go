package ticket

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"baton/internal/api"
)

// TestArcPartsCutFirst (R239, R240; B1-G27): at the write limits in 2d's
// four texts, ticket.get's current view and the snapshot cut an arc's
// parts first, each whole, the arc block then the rollup, both counted
// under omitted's one key arc: what is left is the response with no arc
// parts and arc 2 under omitted, every other part as it is then. With
// room, both stay and nothing is counted. A view that fits with its arc
// parts and no refs cuts the arc block, not a ref, when its refs come.
// It logs what the floor at SnapshotMin leaves in each text.
func TestArcPartsCutFirst(t *testing.T) {
	const ts = int64(1791715443733)
	const tk, dk = "ABCDEFGHIJ-999999", "ABCDEFGHIJ-D99999"
	id := func(p string) string { return p + "_" + strings.Repeat("0", 26) }
	h40 := strings.Repeat("h", 40)
	compact := api.Actor{Handle: h40, Kind: "agent", Credential: "connection_token", Role: h40, HostLabel: h40, HostLabelReported: true,
		Session: id("s")}
	encode := func(v any) []byte {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for _, text := range []struct{ name, fill string }{{"latin", "x"}, {"three-byte", "漢"}, {"quote-heavy", `"`}, {"six-byte", "\x01"}} {
		t.Run(text.name, func(t *testing.T) {
			x := func(n int) string { return strings.Repeat(text.fill, n) }
			l := func(n int) string { return strings.Repeat("x", n) }
			w := func(n int) string { return strings.Repeat(text.fill, n/len(text.fill)) }
			// build is the view at the write limits: with its arc parts at
			// their largest, or with none and their names under omitted, as
			// a cut that takes them first leaves it.
			build := func(arc bool) *api.TicketGetOut {
				out := goldenOut3(x, l, w, ts, tk, dk, id, h40, compact)
				if arc {
					out.Arc, out.Rollup = largestArcBlock(x), largestRollup()
				} else {
					out.Current.Omitted["arc"] = 2
				}
				return out
			}

			got, want := build(true), build(false)
			fitView(got)
			fitView(want)
			if got.Arc != nil || got.Rollup != nil {
				t.Errorf("the view at the write limits kept its arc block %v or rollup %v", got.Arc != nil, got.Rollup != nil)
			}
			if g, h := encode(got), encode(want); !bytes.Equal(g, h) {
				t.Errorf("the view with its arc parts cut differs from the view without them: %d bytes, omitted %v; want %d bytes, omitted %v",
					len(g), got.Current.Omitted, len(h), want.Current.Omitted)
			}

			for _, budget := range []int{SnapshotDefault, SnapshotMin} {
				snap := func(out *api.TicketGetOut) *api.Snapshot {
					s := &api.Snapshot{Budget: budget, Claim: fullClaims(x, w, id, h40, ts)}
					fitClaims(&s.Claim)
					size := func() int {
						flatten(out, s)
						n := len(encode(s))
						for i := 0; i < 3 && s.UsedBytes != n; i++ {
							s.UsedBytes = n
							n = len(encode(s))
						}
						return n
					}
					reserveClaims(out, s, budget)
					fitCurrent(out, budget, size, dropBlocks(out))
					if n := size(); n > budget {
						t.Errorf("the snapshot at budget %d is %d bytes", budget, n)
					} else if out.Arc == nil && budget == SnapshotMin {
						// The floor's margin (R240 asks 64 bytes): the answer at
						// the write limits cut to SnapshotMin, and the parts no
						// cut reaches with the claims' reserve, as reserveClaims
						// judges the floor.
						block := s.Claim
						s.Claim = api.SnapshotClaim{}
						f := floorSize(out, s) + ClaimsReserve
						s.Claim = block
						t.Logf("at SnapshotMin %d: the answer cut is %d bytes, %d to spare; the floor with the claims' reserve %d, %d to spare",
							budget, n, budget-n, f, budget-f)
					}
					return s
				}
				got, want := snap(build(true)), snap(build(false))
				if got.Arc != nil || got.Rollup != nil || got.Omitted["arc"] != 2 || got.Omitted["rollup"] != 0 {
					t.Errorf("the snapshot at budget %d: arc block %v, rollup %v, omitted %v; want both cut and named", budget,
						got.Arc != nil, got.Rollup != nil, got.Omitted)
				}
				if g, h := encode(got), encode(want); !bytes.Equal(g, h) {
					t.Errorf("the snapshot at budget %d with its arc parts cut differs from the one without them: %d bytes; want %d",
						budget, len(g), len(h))
				}
			}

			roomy := build(true)
			fitCurrent(roomy, 1<<20, func() int { return len(encode(roomy)) }, nil)
			if roomy.Arc == nil || roomy.Rollup == nil || roomy.Current.Omitted["arc"] != 0 || roomy.Current.Omitted["rollup"] != 0 {
				t.Errorf("with room: arc block %v, rollup %v, omitted %v; want both kept, neither counted", roomy.Arc != nil,
					roomy.Rollup != nil, roomy.Current.Omitted)
			}

			// The refs come after C2's cut (viewRefs, fitRefs): at a budget
			// the view fills with its arc parts, two refs cut the arc
			// block, and both refs stay.
			fit := len(encode(roomy))
			ref := api.AttachmentInfo{ID: id("at"), Ticket: tk, State: "ready", MediaType: "image/png", Width: 1600, Height: 1200}
			roomy.Current.Refs = []api.AttachmentInfo{ref, ref}
			cutRefs(roomy, fit, func() int { return len(encode(roomy)) })
			if c := roomy.Current; roomy.Arc != nil || roomy.Rollup == nil || len(c.Refs) != 2 || c.Omitted["arc"] != 1 || c.Omitted["refs"] != 0 {
				t.Errorf("two refs at a full view: arc block %v, rollup %v, %d refs, omitted %v; want the arc block cut, the rollup and both refs kept",
					roomy.Arc != nil, roomy.Rollup != nil, len(c.Refs), c.Omitted)
			}
		})
	}
}

// largestArcBlock is a child's arc block at its largest (CMA-G1): a key of
// 29 characters, each text at 120 bytes in the text x writes, and the
// place at its widest, "Next #50, <key>" (R240).
func largestArcBlock(x func(int) string) *api.SnapshotArc {
	key := "ABCDEFGHIJ-" + strings.Repeat("9", 18)
	text, _ := cutBytes(x(120), 120)
	return &api.SnapshotArc{Key: key, Goal: text, NoGos: text, DoneWhen: text, Place: "Next #50, " + key}
}

// largestRollup is an arc's rollup at its largest (CMA-G2), as
// TestRollupBudget measures it.
func largestRollup() *api.ArcRollup {
	r := &api.ArcRollup{States: map[string]int{}, Offered: 99999, BlockedCount: 99999, AddedAfterPlan: 99999, OnDroppedStep: 99999, MadeBeforeApproval: 99999,
		Hill: "downhill", Quiet: true, LastAt: 9999999999999}
	for _, c := range []string{"backlog", "ready", "active", "review", "done", "closed"} {
		r.States[c] = 99999
	}
	for range RollupBlocked {
		r.Blocked = append(r.Blocked, api.ArcBlockedChild{Key: "ABCDEFGHIJ-" + strings.Repeat("9", 18),
			OwedBy: "role:" + strings.Repeat("r", RollupOwedBy-5)})
	}
	return r
}
