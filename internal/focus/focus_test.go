package focus

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"baton/internal/core"
)

// TestMayShapeFailsClosed (R222, R232): an agent's ready list offers an
// arc in To shape only when its session's scopes hold the arcs permission
// at propose or higher; an agent with no scope list may not shape.
func TestMayShapeFailsClosed(t *testing.T) {
	for _, c := range []struct {
		scopes []string
		want   bool
	}{
		{nil, false},
		{[]string{}, false},
		{[]string{"read", "write"}, false},
		{[]string{"read", "arcs_propose"}, true},
		{[]string{"arcs"}, true},
		{[]string{"arcs_approve"}, true},
	} {
		if got := mayShape(&core.Actor{Kind: core.KindAgent, Scopes: c.scopes}); got != c.want {
			t.Errorf("mayShape with scopes %q = %v; want %v", c.scopes, got, c.want)
		}
	}
}

// TestChangeLine (R257, arcs.html's Focus versions): a version's change
// line is sentences, as the Arcs page's Focus versions read: the release
// with its day, Now's size and loose work's row, the arcs' moves in one
// sentence, an arc taken above another "ahead of" it, each pause with
// Hold, the smaller arcs it holds when its version records them (none
// before Holds) and those it keeps running, an approval's or a
// reopen's why; never a field's name or a place as Changes words it, and
// cut with "…" within ChangeLineBytes.
func TestChangeLine(t *testing.T) {
	at := time.Date(2026, 10, 28, 10, 30, 0, 0, time.UTC).UnixMilli()
	for _, c := range []struct {
		p    ChangedPayload
		why  string
		want string
	}{
		{ChangedPayload{Changes: []string{`release: none to "Release 1.4" "2026-10-30"`, "PA-10: later to now #1 (at least 1)",
			"PA-20: next #1 to now #2 (at least 1)", "PA-30: now #1 (at least 1) to paused #1", "PA-38: later to except #1 of PA-30"}}, "",
			"Release 1.4, due Fri 30 Oct. PA-10 to Now 1, PA-20 to Now 2. PA-30 paused, with Hold, but PA-38 runs on."},
		{ChangedPayload{Changes: []string{"PA-50: later to next #1"}, Arc: "PA-50", Place: "next #1"}, PlacedApproved,
			"PA-50 into Next, as its plan is approved."},
		{ChangedPayload{Changes: []string{"PA-30: now #2 (at least 1) to now #1 (at least 1)", "PA-10: now #1 (at least 1) to now #2 (at least 1)"}}, "",
			"PA-30 to Now 1, ahead of PA-10."},
		{ChangedPayload{Changes: []string{"PA-1: now #1 (at least 1) to next #1", "PA-5: next #1 to next #2"}, Arc: "PA-1", Place: "next #1"}, PlacedReopened,
			"PA-1 into Next, ahead of PA-5, as it is reopened."},
		{ChangedPayload{Changes: []string{"loose_at: 2 to 1", "PA-3: now #3 (at least 1) to now #2 (at least 1)", "PA-2: now #2 (at least 1) to later"}, Arc: "PA-2", Place: "later"}, LeftDone,
			"PA-2 is done, so it leaves Now."},
		{ChangedPayload{Changes: []string{"PA-5: next #1 to now #1 (at least 1)", "PA-6: next #2 to next #1", "PA-2: now #1 (at least 1) to later"}, Arc: "PA-2", Place: "later"}, LeftDone,
			"PA-2 is done, so it leaves Now; PA-5 moves up from Next."},
		{ChangedPayload{Changes: []string{"PA-30: paused #1 to later", "PA-38: except #1 of PA-30 to later"}, Arc: "PA-30", Place: "later"}, LeftDropped,
			"PA-30 is dropped, so it leaves Paused; PA-38 leaves with it."},
		{ChangedPayload{Changes: []string{"PA-20: paused #1 to later", "PA-22: except #2 of PA-20 to next #2", "PA-21: except #1 of PA-20 to next #1", "PA-5: next #1 to next #3"}, Arc: "PA-20", Place: "later"}, LeftDropped,
			"PA-20 is dropped, so it leaves Paused; its exceptions PA-21 and PA-22 go to the top of Next."},
		{ChangedPayload{Changes: []string{"PA-20: paused #1 to later", "PA-21: except #1 of PA-20 to next #1", "PA-23: except #2 of PA-20 to later"}, Arc: "PA-20", Place: "later"}, LeftDropped,
			"PA-20 is dropped, so it leaves Paused; its exception PA-21 goes to the top of Next; PA-23 leaves with it."},
		{ChangedPayload{Changes: []string{"PA-38: except #1 of PA-30 to later"}, Arc: "PA-38", Place: "later"}, LeftDone,
			"PA-38 is done, so it no longer runs on while PA-30 is paused."},
		{ChangedPayload{Changes: []string{"now_max: 3 to 4", "loose_at: 0 to 2", "PA-10: now #1 (at least 1) to now #1 (at least 2, at most 3)"}}, "",
			"Now holds 4 arcs. Loose work to row 3 of Now. PA-10 keeps at least 2 agents, at most 3."},
		{ChangedPayload{Changes: []string{`release: "Release 1.4" "2026-10-30" to none`, "PA-30: paused #1 to later", "PA-38: except #1 of PA-30 to later"}}, "",
			"No release. PA-30 to Later, PA-38 to Later."},
		{ChangedPayload{Changes: []string{`release: none to "Release 2.0" "2027-01-08"`, "PA-31: later to except #2 of PA-30", "PA-40: later to paused #2"}}, "",
			"Release 2.0, due Fri 8 Jan 2027. PA-40 paused, with Hold. PA-31 runs on while PA-30 is paused."},
		{ChangedPayload{Changes: []string{"PA-30: later to paused #1", "PA-38: later to except #1 of PA-30", "PA-39: later to except #2 of PA-30"}}, "",
			"PA-30 paused, with Hold, but PA-38 and PA-39 run on."},
		{ChangedPayload{Changes: []string{`release: none to "Release 1.4" "2026-10-30"`, "PA-10: later to now #1 (at least 1)",
			"PA-20: next #1 to now #2 (at least 1)", "PA-30: now #1 (at least 1) to paused #1"}, Holds: map[string][]string{"PA-30": {"PA-38"}}}, "",
			"Release 1.4, due Fri 30 Oct. PA-10 to Now 1, PA-20 to Now 2. PA-30 paused, with Hold, holding PA-38."},
		{ChangedPayload{Changes: []string{"PA-30: later to paused #1", "PA-38: later to except #1 of PA-30", "PA-40: later to paused #2"},
			Holds: map[string][]string{"PA-30": {"PA-36", "PA-37"}, "PA-40": {"PA-41"}}}, "",
			"PA-30 paused, with Hold, holding PA-36 and PA-37, but PA-38 runs on. PA-40 paused, with Hold, holding PA-41."},
		{ChangedPayload{Changes: []string{"PA-30: paused #1 to paused #2", "PA-40: paused #2 to paused #1"}, Holds: map[string][]string{"PA-30": {"PA-38"}}}, "",
			"PA-30 to Paused 2, PA-40 to Paused 1."},
		{ChangedPayload{Body: json.RawMessage(`{}`)}, "", fmt.Sprintf("More than %d changes.", MaxListedChanges)},
	} {
		got := ChangeLine(c.p, at, c.why, nil)
		if got != c.want {
			t.Errorf("ChangeLine(%q) = %q; want %q", c.p.Changes, got, c.want)
		}
		for _, raw := range []string{"now_max", "loose_at", "#", "(at least", "except ", "later", "next ", "paused #"} {
			if strings.Contains(got, raw) {
				t.Errorf("ChangeLine(%q) = %q holds %q, a field's name or a place as Changes words it", c.p.Changes, got, raw)
			}
		}
	}
	var many []string
	for i := range 12 {
		many = append(many, fmt.Sprintf("PA-%d: later to now #%d (at least 1)", 100+i, i+1))
	}
	got := ChangeLine(ChangedPayload{Changes: append([]string{`release: none to "` + strings.Repeat("é", 30) + `" "2026-10-30"`}, many...)}, at, "", nil)
	if !strings.HasSuffix(got, core.Ellipsis) || core.EncodedLen(got)-2 > ChangeLineBytes || core.EncodedLen(got)-2 < ChangeLineBytes-2 {
		t.Errorf("a long change: %q, %d bytes; want it cut with %q to at most %d", got, core.EncodedLen(got)-2, core.Ellipsis, ChangeLineBytes)
	}
	// A closed arc listed as an exception is listed inside the paused arc,
	// never running on (R409): in a new pause and in a rank move alike.
	closed := map[string]bool{"PA-17": true}
	for _, c := range []struct {
		changes []string
		want    string
	}{
		{[]string{"PA-30: later to paused #1", "PA-26: later to except #1 of PA-30", "PA-17: later to except #2 of PA-30"},
			"PA-30 paused, with Hold, but PA-26 runs on. PA-17 is listed inside PA-30."},
		{[]string{"PA-17: except #2 of PA-30 to except #1 of PA-30", "PA-26: except #1 of PA-30 to later"},
			"PA-26 to Later. PA-17 is listed inside PA-30."},
	} {
		if got := ChangeLine(ChangedPayload{Changes: c.changes}, at, "", closed); got != c.want {
			t.Errorf("ChangeLine(%q) with PA-17 closed = %q; want %q", c.changes, got, c.want)
		}
	}
}

// TestValidateCountsExceptions (arcs plan, section 3; R206, CMA-G5): a
// focus names at most 50 arcs, each paused arc's exceptions counted among
// them, so focus.get stays within 8 KB. Past 50, Validate reports
// too_many_arcs, naming the count and a fix, beside its not-built
// refusal; at 50 it reports the not-built refusal alone.
func TestValidateCountsExceptions(t *testing.T) {
	keys := 0
	key := func() string { keys++; return fmt.Sprintf("PA-%d", keys) }
	places := func(n int) []Place {
		var out []Place
		for range n {
			out = append(out, Place{Arc: key()})
		}
		return out
	}
	build := func(except int) Focus {
		f := Focus{Now: places(10), Next: places(10)}
		for range 10 {
			f.Paused = append(f.Paused, Pause{Arc: key()})
		}
		for i := range except {
			p := &f.Paused[i%len(f.Paused)]
			p.Except = append(p.Except, key())
		}
		return f
	}
	// Every key is an arc, each exception inside its paused arc.
	arcsOf := func(f Focus) map[string]ArcRef {
		arcs := map[string]ArcRef{}
		for _, l := range [][]Place{f.Now, f.Next} {
			for _, p := range l {
				arcs[p.Arc] = ArcRef{Key: p.Arc, Arc: true}
			}
		}
		for _, p := range f.Paused {
			arcs[p.Arc] = ArcRef{Key: p.Arc, Arc: true}
			for _, e := range p.Except {
				arcs[e] = ArcRef{Key: e, Arc: true, Parent: p.Arc}
			}
		}
		return arcs
	}
	codes := func(f Focus) []string {
		f.NowMax = 10
		problems, _ := Validate(f, arcsOf(f))
		var out []string
		for _, v := range problems {
			out = append(out, v.Code)
		}
		return out
	}
	// 10 in Now, 10 in Next, 10 paused and 20 exceptions: 50.
	if got := codes(build(20)); len(got) != 0 {
		t.Errorf("50 arcs counting exceptions: %v, want none", got)
	}
	// One exception more: 51, though no list passes its own limit.
	f := build(21)
	problems, _ := Validate(f, arcsOf(f))
	if got := codes(f); strings.Join(got, ",") != "too_many_arcs" {
		t.Fatalf("51 arcs counting exceptions: %v, want too_many_arcs", got)
	}
	if d := problems[0].Detail; !strings.Contains(d, "51 arcs") || !strings.Contains(d, "at most 50") || !strings.Contains(d, "Fix: take 1 out") {
		t.Errorf("too_many_arcs names the count and a fix: %q", d)
	}
}

// TestChangedPayloadForms (R206, AC-G16): focus.changed carries its
// changes listed or the whole body, never both, and an empty form is
// left out of the JSON.
func TestChangedPayloadForms(t *testing.T) {
	listed, _ := json.Marshal(ChangedPayload{Version: 2, Changes: []string{"PA-30: now #2 to paused"}})
	whole, _ := json.Marshal(ChangedPayload{Version: 3, Body: json.RawMessage(`{"now":[{"arc":"PA-20"}]}`), Proposal: "PA-P7"})
	if got := string(listed); got != `{"version":2,"changes":["PA-30: now #2 to paused"]}` {
		t.Errorf("listed form: %s", got)
	}
	if got := string(whole); got != `{"version":3,"body":{"now":[{"arc":"PA-20"}]},"proposal":"PA-P7"}` {
		t.Errorf("body form: %s", got)
	}
}
