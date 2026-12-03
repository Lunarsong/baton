package check_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/focus"
	"baton/internal/httpapi"
	"baton/internal/notice"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// The arcs' golden sizes (arcs plan, section 5) that no package test
// measures at its write limits: focus.get within 8 KB at 50 arcs, the arc
// scope's wip_limit_reached and focus_invalid within the 1.5 KB refusal
// envelope, the column's paused count and the pause notice. Each is read
// over HTTP from a world built by real moves, then widened to the limits a
// test cannot write: an arc's key at its pattern's 29 characters, the
// workspace's at 10, handles at 40, who_can at core.MaxWhoCan actors, and
// counts at five digits.
const (
	wideKey    = "ABCDEFGHIJ-999999999999999999"
	focusBytes = 8192
)

var (
	keyRE    = regexp.MustCompile(`\bPA-[1-9][0-9]*\b`)
	wsRE     = regexp.MustCompile(`/workspaces/PA\b|"workspace":"PA"`)
	actorsRE = regexp.MustCompile(`"actors":\[[^\]]*\]`)
	wideName = strings.Repeat("h", 40)
)

// widen is a refusal's bytes with every arc and ticket key at 29
// characters, the workspace's key at 10 and who_can at its five actors of
// 40 characters.
func widen(body []byte) []byte {
	b := keyRE.ReplaceAll(bytes.TrimSpace(body), []byte(wideKey))
	b = wsRE.ReplaceAllFunc(b, func(s []byte) []byte { return bytes.ReplaceAll(s, []byte("PA"), []byte("ABCDEFGHIJ")) })
	actors, _ := json.Marshal([]string{wideName, wideName, wideName, wideName, wideName})
	return actorsRE.ReplaceAll(b, append([]byte(`"actors":`), actors...))
}

// widestFocus is focus.get's answer at the write limits: keys at 29
// characters, handles at 40, every count at its most, the release's name
// at 40 six-byte escapes and each version's change at its 120 bytes of
// them.
func widestFocus(g api.FocusGetOut) api.FocusGetOut {
	g.Workspace, g.Capacity, g.PlacesFree, g.MinimumsWaiting, g.ChangedBy = "ABCDEFGHIJ", 10000, 10000, 400, wideName
	g.Release = &api.FocusRelease{Name: strings.Repeat("\x01", 40), Date: "2026-12-01"}
	for i := range g.Now {
		g.Now[i] = api.FocusNowRow{Arc: wideKey, AtLeast: 20, AtMost: 20, Agents: 10000}
	}
	for i := range g.Next {
		g.Next[i].Arc = wideKey
	}
	for i, p := range g.Paused {
		g.Paused[i] = api.FocusPausedRow{Arc: wideKey, Except: make([]string, len(p.Except)), At: 20, Finishing: 10000,
			PausedAt: 9999999999999, PausedVersion: 9999999, PausedBy: wideName}
		for j := range p.Except {
			g.Paused[i].Except[j] = wideKey
		}
	}
	for i := range g.Warnings {
		g.Warnings[i].Detail = keyRE.ReplaceAllString(g.Warnings[i].Detail, wideKey)
	}
	for i := range g.History {
		g.History[i].By, g.History[i].Change = wideName, strings.Repeat("\x01", 120)
	}
	return g
}

// focusSize reads PA's focus.get and returns its bytes as sent and at the
// write limits, after checking that the answer marshals back to the bytes
// sent, so that the widened answer is measured as the server would send it.
func (w *arcWalk) focusSize(t *testing.T) (got api.FocusGetOut, sent, widest int) {
	t.Helper()
	r := w.lead.Call("focus.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
	r.JSON(t, &got)
	again, _ := json.Marshal(got)
	if body := bytes.TrimSpace(r.Body); !bytes.Equal(again, body) {
		t.Fatalf("focus.get does not marshal back to its bytes: %d sent, %d again", len(body), len(again))
	}
	// Measured as the server sends it: focus.get's cut takes the history
	// from the oldest when the paused arcs' since fields (R279's G23) at
	// their widest leave no room for it.
	widened := widestFocus(got)
	focus.FitGet(&widened)
	wide, _ := json.Marshal(widened)
	return got, len(again), len(wide)
}

// capacity sets PA's workspace capacity by config.change.
func (w *arcWalk) capacity(n int) {
	w.t.Helper()
	var cfg api.ConfigGetOut
	w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &cfg)
	raw, _ := json.Marshal(cfg.Config)
	var c map[string]any
	_ = json.Unmarshal(raw, &c)
	c["limits"] = m{"workspace": n}
	w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, m{"expected_version": cfg.ConfigVersion, "config": c}).
		WantStatus(w.t, http.StatusOK)
}

// TestArcGoldenSizes: focus.get at 50 arcs, 20 in Now and 30 paused with
// the release and three versions of history, within 8 KB at the write
// limits; and at 50 arcs with 46 exceptions that parent moves took out of
// their paused arcs, which focus.get warns of once per paused arc, within
// 8 KB sent and at the write limits, or cut to 8 KB with truncated set.
// focus_invalid at 50 unknown arcs of 29 characters within 1,536 bytes,
// the violations it leaves out counted. The
// arc scope's wip_limit_reached at its widest reason, sent_back, within
// 1,536 at the limits; the column's paused count; the pause notice within
// a reply's notices budget.
func TestArcGoldenSizes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		t.Run("focus.get, 20 in Now and 30 paused", func(t *testing.T) {
			w := newArcWalk(t, engine)
			// Twenty arcs of up to 20 agents each need a capacity over the
			// Basic seed's limits.workspace of 6: lift it for this walk.
			noClaimLimit(t, w)
			var now, paused []m
			for i := range 50 {
				k := w.file(w.lead, m{"type": "arc", "title": fmt.Sprintf("Arc %d", i)})
				if i < 20 {
					now = append(now, m{"arc": k, "at_most": 20})
				} else {
					paused = append(paused, m{"arc": k})
				}
			}
			w.focus(m{"now_max": 20, "now": now})
			w.focus(m{"now_max": 20, "now": now, "paused": paused})
			w.focus(m{"now_max": 20, "now": now, "paused": paused, "release": m{"name": strings.Repeat("漢", 40), "date": "2026-12-01"}})
			g, sent, widest := w.focusSize(t)
			if len(g.Now) != 20 || len(g.Paused) != 30 || len(g.History) != 3 {
				t.Fatalf("focus.get: %d in Now, %d paused, %d versions; want 20, 30, 3", len(g.Now), len(g.Paused), len(g.History))
			}
			t.Logf("focus.get, 20 in Now and 30 paused: %d bytes sent, %d at the write limits, of %d", sent, widest, focusBytes)
			if widest > focusBytes {
				t.Errorf("focus.get at the write limits is %d bytes, over %d", widest, focusBytes)
			}
			w.checked("50 arcs in the focus")
		})

		t.Run("focus.get, 46 exceptions out of their arcs", func(t *testing.T) {
			w := newArcWalk(t, engine)
			n1 := w.file(w.lead, m{"type": "arc", "title": "Now arc"})
			var paused []m
			var moved []string
			for i, size := range []int{20, 20, 6} {
				p := w.file(w.lead, m{"type": "arc", "title": fmt.Sprintf("Paused arc %d", i)})
				var except []string
				for j := range size {
					except = append(except, w.file(w.lead, m{"type": "arc", "title": fmt.Sprintf("Smaller arc %d.%d", i, j), "parent": p}))
				}
				paused, moved = append(paused, m{"arc": p, "except": except}), append(moved, except...)
			}
			now := []m{{"arc": n1, "at_least": 2}}
			w.focus(m{"now": now})
			w.focus(m{"now": now, "paused": paused})
			w.focus(m{"now": now, "paused": paused, "release": m{"name": strings.Repeat("漢", 40)}})
			w.capacity(1)
			for _, k := range moved {
				w.lead.Call("link.add", apitest.P{"key": k}, m{"kind": "child-of", "target": n1}).WantStatus(t, http.StatusCreated)
			}
			g, sent, widest := w.focusSize(t)
			if len(g.Warnings) != 4 {
				t.Errorf("focus.get: %d warnings; want 4, one per paused arc with exceptions moved out and one for the minimums", len(g.Warnings))
			}
			t.Logf("focus.get, 46 exceptions out of their arcs: %d bytes sent, %d at the write limits, of %d, truncated %v",
				sent, widest, focusBytes, g.Truncated)
			// Sent, focus.get is within 8 KB, cut to it with truncated set
			// when it would be over; an answer that is not cut fits at the
			// write limits too.
			if sent > focusBytes || (!g.Truncated && widest > focusBytes) {
				t.Errorf("focus.get is %d bytes sent and %d at the write limits, over %d, truncated %v", sent, widest, focusBytes, g.Truncated)
			}
		})

		t.Run("focus_invalid at 50 arcs", func(t *testing.T) {
			w := newArcWalk(t, engine)
			// Keys at the pattern's 29 characters, each unknown here: one
			// violation per arc.
			var next []m
			for i := range 50 {
				next = append(next, m{"arc": fmt.Sprintf("ABCDEFGHIJ-%d", 999999999999999900+i)})
			}
			g := w.focus(nil)
			r := w.lead.Call("focus.change", apitest.P{"ws": apitest.PA}, m{"expected_version": g.Version, "next": next})
			p := r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeFocusInvalid)
			omitted, _ := p.Extra["omitted"].(map[string]any)
			counted, _ := omitted["violations"].(float64)
			sent := len(bytes.TrimSpace(r.Body))
			// The fit keeps at least one violation: that floor with who_can
			// at five 40-character handles.
			var floor map[string]any
			_ = json.Unmarshal(r.Body, &floor)
			floor["violations"] = floor["violations"].([]any)[:1]
			one, _ := json.Marshal(floor)
			t.Logf("focus_invalid at 50 unknown arcs of 29 characters: %d violations listed, %v counted, %d bytes sent; one violation with who_can at its widest %d; of %d",
				len(p.Violations), counted, sent, len(widen(one)), core.RefusalBudget)
			if sent > core.RefusalBudget || len(p.Violations)+int(counted) != 50 || len(widen(one)) > core.RefusalBudget {
				t.Errorf("focus_invalid: %d bytes, %d violations listed and %v counted; want within %d, all 50 listed or counted", sent, len(p.Violations), counted, core.RefusalBudget)
			}
		})

		t.Run("wip_limit_reached, the column's paused count and the pause notice", func(t *testing.T) {
			w := newArcWalk(t, engine)
			planner := w.Agent("plan-1", "box-p", "coordinator", apitest.WithScopes("read", "write", "arcs_propose"))
			impl1, impl2 := w.Agent("impl-1", "box-a", "implementer"), w.Agent("impl-2", "box-b", "implementer")
			arc := w.file(w.lead, m{"type": "arc", "title": "Checkout redesign"})
			w.shape(planner, arc, "Totals for gift cards")
			w.move(w.lead, arc, "building", m{"place": "now:1"})
			t1, t2 := w.file(w.lead, m{"title": "Gift card totals", "parent": arc}), w.file(w.lead, m{"title": "Gift card refunds", "parent": arc})
			w.ready(t1)
			w.ready(t2)
			w.claim(impl1, t1, "in-progress").WantSuccess(t)

			w.focus(m{"paused": []m{{"arc": arc}}})
			var heard struct{ Notices []string }
			impl1.Call("ticket.get", apitest.P{"key": t1}, nil).WantStatus(t, http.StatusOK).JSON(t, &heard)
			if len(heard.Notices) != 1 || !strings.HasPrefix(heard.Notices[0], arc+" paused:") {
				t.Fatalf("impl-1's notices after the pause: %q", heard.Notices)
			}
			for _, what := range []string{" paused", " went back to shaping"} {
				wide := []string{wideKey + what + ": finish this step, then hand off."}
				t.Logf("the notice %q: %d bytes; its member at the write limits %d, of %d", heard.Notices[0], len(heard.Notices[0]),
					notice.Member(wide), httpapi.NoticeBudget)
				if notice.Member(wide) > httpapi.NoticeBudget {
					t.Errorf("the notice%s at the write limits takes %d bytes, over %d", what, notice.Member(wide), httpapi.NoticeBudget)
				}
			}
			var board api.BoardGetOut
			w.lead.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &board)
			for _, col := range board.Columns {
				if col.State == "in-progress" && (col.Paused != 1 || col.Count != len(col.Cards)-1) {
					t.Errorf("in-progress: count %d, paused %d, %d cards; want the paused card counted apart", col.Count, col.Paused, len(col.Cards))
				}
			}
			t.Logf("the column's paused count: %d bytes at one digit, %d at five", len(`,"paused":1`), len(`,"paused":99999`))

			// The widest reason, sent_back, after the arc resumes and a
			// person sends its plan back.
			w.focus(m{"now": []m{{"arc": arc}}})
			w.move(w.lead, arc, "shaping", m{"reason": "The plan leaves out refunds."})
			r := w.claim(impl2, t2, "in-progress")
			refusedArc(t, "impl-2's claim under the arc sent back", r, "sent_back", arc)
			sent, widest := len(bytes.TrimSpace(r.Body)), len(widen(r.Body))
			t.Logf("wip_limit_reached, sent_back: %d bytes sent, %d at the write limits, of %d", sent, widest, core.RefusalBudget)
			if widest > core.RefusalBudget {
				t.Errorf("wip_limit_reached at the write limits is %d bytes, over %d: %s", widest, core.RefusalBudget, widen(r.Body))
			}
			w.checked("the sizes' moves")
		})
	})
}

// noClaimLimit clears PA's claim limits, so the focus's capacity has no
// workspace bound, through config.change as a person.
func noClaimLimit(t *testing.T, w *arcWalk) {
	t.Helper()
	var got api.ConfigGetOut
	w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
	got.Config.Limits = &workflow.Limits{}
	w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, m{"expected_version": got.ConfigVersion, "config": got.Config}).WantSuccess(t)
}
