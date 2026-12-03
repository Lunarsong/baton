package apitest

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"baton/internal/canon"
)

// ReviewByOther turns review_by_other on for workspace ws's move from
// in-review to awaiting-approval, where an admin who wants the rule ticks
// it: the Basic workflow ships with it off (R302). A test of the review
// rule calls it before it creates its tickets; the workspace's
// config_version moves on by one, as config.change would move it.
func (w *World) ReviewByOther(t testing.TB, ws string) {
	t.Helper()
	w.ReviewByOtherAs(t, ws, true)
}

// ReviewByOtherAs sets review_by_other to v on that move: true counts a
// review by another actor, "session" one by another session (R305); any
// other value is stored as it is, for a test of what reads it. In a world
// built through the real operations, lead sends the change with
// config.change, so it has its config.changed event as an admin's would.
func (w *World) ReviewByOtherAs(t testing.TB, ws string, v any) {
	t.Helper()
	w.editConfig(t, ws, func(cfg map[string]any) { setReviewByOther(t, ws, cfg, v) })
}

// AssignOnClaimOff sets workspace ws's assign_on_claim false, so a claim
// assigns no one (R367): for a test about something else, whose tickets
// its claims would otherwise assign (R368).
func (w *World) AssignOnClaimOff(t testing.TB, ws string) {
	t.Helper()
	w.editConfig(t, ws, func(cfg map[string]any) { cfg["assign_on_claim"] = false })
}

// editConfig edits workspace ws's config: through config.change by lead
// in a world built through the real operations, else in place, its
// config_version moved on by one.
func (w *World) editConfig(t testing.TB, ws string, edit func(cfg map[string]any)) {
	t.Helper()
	if w.real && w.Built("config.change") {
		var got struct {
			ConfigVersion int64          `json:"config_version"`
			Config        map[string]any `json:"config"`
		}
		w.lead.Call("config.get", P{"ws": ws}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		edit(got.Config)
		w.lead.Call("config.change", P{"ws": ws}, map[string]any{"expected_version": got.ConfigVersion, "config": got.Config}).
			WantStatus(t, http.StatusOK)
		return
	}
	ctx := context.Background()
	var raw string
	if err := w.store.R.QueryRowContext(ctx, "SELECT config FROM workspace WHERE key = ?", ws).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	edit(cfg)
	b, err := canon.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	w.exec(ctx, "UPDATE workspace SET config = ?, config_version = config_version + 1 WHERE key = ?", string(b), ws)
}

// setReviewByOther sets the guard on cfg's moves from in-review to
// awaiting-approval.
func setReviewByOther(t testing.TB, ws string, cfg map[string]any, v any) {
	t.Helper()
	on := 0
	for _, x := range cfg["workflow"].(map[string]any)["transitions"].([]any) {
		e := x.(map[string]any)
		if e["to"] != "awaiting-approval" || !slices.Contains(e["from"].([]any), any("in-review")) {
			continue
		}
		g, _ := e["guards"].(map[string]any)
		if g == nil {
			g = map[string]any{}
			e["guards"] = g
		}
		g["review_by_other"] = v
		on++
	}
	if on == 0 {
		t.Fatalf("apitest: %s has no move from in-review to awaiting-approval", ws)
	}
}

// ReviewFirst has reviewer submit a READY review of ticket key before c's
// move to state to, when that move needs one, as a real team does (slice 3
// plan, ruling 5): ticket.get's next_transitions, as c reads it, lists
// "review" among the target's needs while review_by_other has no review
// to pass on. The reviewer is an actor that has held no claim on the
// ticket since its work began, or its review does not count. A test of
// review_by_other itself never calls it.
func (c *Client) ReviewFirst(t testing.TB, reviewer *Client, key, to string) {
	t.Helper()
	var got struct {
		Next []struct {
			To    string   `json:"to"`
			Needs []string `json:"needs"`
		} `json:"next_transitions"`
	}
	c.Call("ticket.get", P{"key": key}, nil).WantSuccess(t).JSON(t, &got)
	for _, n := range got.Next {
		if n.To == to && slices.Contains(n.Needs, "review") {
			reviewer.Call("review.submit", P{"key": key}, map[string]any{"verdict": "READY", "body": "Reviewed before the move."}).WantSuccess(t)
			return
		}
	}
}

// EditConfig changes workspace ws's config with edit, as its admin.
func (w *World) EditConfig(t testing.TB, ws string, edit func(cfg map[string]any)) {
	t.Helper()
	w.editConfig(t, ws, edit)
}

// SetPickup sets workspace ws's pickup block, turning pick-up on (R481);
// nil removes it, turning it off.
func (w *World) SetPickup(t testing.TB, ws string, block map[string]any) {
	t.Helper()
	w.editConfig(t, ws, func(cfg map[string]any) {
		if block == nil {
			delete(cfg, "pickup")
			return
		}
		cfg["pickup"] = block
	})
}
