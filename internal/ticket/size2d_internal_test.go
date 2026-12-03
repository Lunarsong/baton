package ticket

import (
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/workflow"
)

// TestGoldenSizes2d builds a hand-off snapshot at the write limits, in the
// four texts the contract measured (Latin, a three-byte script, quote-heavy
// text and a six-byte escape): the never-cut set as TestGoldenSizes2c
// builds it, with R106's flag at its three reasons; the ticket's members
// outside it; and every part a cut reaches full. Cut to the floor less
// slice 3's claims, the parts no cut reaches fit (R174, CM2D-G1): the
// never-cut set, the envelope, and nothing of an empty block.
func TestGoldenSizes2d(t *testing.T) {
	const ts = int64(1791715443733)
	const tk, dk = "ABCDEFGHIJ-999999", "ABCDEFGHIJ-D99999"
	id := func(p string) string { return p + "_" + strings.Repeat("0", 26) }
	h40 := strings.Repeat("h", 40)
	compact := api.Actor{Handle: h40, Kind: "agent", Credential: "connection_token", Role: h40, HostLabel: h40, HostLabelReported: true,
		Session: id("s")}
	for _, text := range []struct{ name, fill string }{{"latin", "x"}, {"three-byte", "漢"}, {"quote-heavy", `"`}, {"six-byte", "\x01"}} {
		t.Run(text.name, func(t *testing.T) {
			x := func(n int) string { return strings.Repeat(text.fill, n) }
			// What the contract measured in Latin whatever the text: addresses
			// and option keys. A condition and the work pointer are free text,
			// each at its write limit in this text: a condition as the view
			// keeps it, 100 characters in all, and the pointer at 300 bytes of
			// UTF-8 in all.
			l := func(n int) string { return strings.Repeat("x", n) }
			w := func(n int) string { return strings.Repeat(text.fill, n/len(text.fill)) }
			ev := api.EvidenceRef{URL: "https://" + l(ViewEvidenceChars-8), URLKind: "pull_request"}
			in := api.DecisionBrief{Key: dk, Kind: h40, State: "defaulted", Question: x(160), Answer: &api.DecisionAnswerBrief{Kind: "override",
				Option: l(8), Label: x(80), Text: x(200), Comment: x(200), By: compact, At: ts, ViaToken: true, Truncated: true},
				Supersedes: dk, Truncated: true}
			d := &api.CurrentDecisions{Decisions: []api.DecisionBrief{in, in, in}, MoreCount: 999999, Superseded: 999999}
			for i := 0; i < 10; i++ {
				d.More = append(d.More, dk)
			}
			ext := api.WaitBrief{ID: id("w"), Kind: "external", Condition: &api.WaitCondition{Ref: x(20), Event: x(40), Status: x(40)},
				OwedBy: h40, OwedTo: h40, Since: ts, Truncated: true}
			c := &api.CurrentView{
				Summary: api.SummaryView{Goal: x(300), Status: x(600), StatusConfidence: "verified", StatusEvidence: []api.EvidenceRef{ev, ev, ev},
					NextStep: x(300), Notes: x(ViewNotesChars), Version: 999999, Edited: &api.Changed{At: ts, Seq: 999999999, By: compact}, Truncated: true},
				Flags: api.TicketFlags{SummaryBehind: &api.SummaryBehind{Since: ts, Cause: "transition", Seq: 999999999},
					Behind: &api.Behind{Reasons: []string{"working_unmoved", "items_settled_unmoved", "handoff_unmoved"}, Since: 999999999, By: h40}},
				CurrentEntries: api.CurrentEntries{
					LastHandoff: &api.HandoffBrief{ID: id("e"), CreatedAt: ts, By: compact, HandoffFields: api.HandoffFields{StoppedAt: x(400),
						Next: []string{x(150), x(150), x(150), x(150)}, Work: &api.WorkPointer{Branch: w(150), Head: w(40),
							Paths: []string{w(11), w(11), w(11), w(11), w(11), w(11), w(11), w(11), w(11), w(11)}}}},
					Activity: api.ActivityCounts{Total: 999999, Current: 999999, Collapsed: map[string]int{}},
				},
				Decisions: d,
				Waits:     &api.CurrentWaits{Waits: []api.WaitBrief{ext, ext, ext, ext}, Count: 999999},
				Omitted:   map[string]int{},
			}
			for i := 0; i < maxMissing; i++ {
				c.Flags.FieldsMissing = append(c.Flags.FieldsMissing, "fields."+h40)
			}
			for _, r := range []string{"superseded", "corrected", "resolved", "declined", "withdrawn", "answered", "reply", "before_handoff",
				"aged", "overridden", "reclassified"} {
				c.Activity.Collapsed[r] = 999999
			}
			// Every part a cut reaches, full.
			row := api.EntryRow{ID: id("e"), Type: "finding", State: "open", Version: 999999, Seq: 999999999, CreatedAt: ts, Author: x(20),
				AuthorKind: "agent", Excerpt: x(160), Truncated: true}
			for i := 0; i < 50; i++ {
				c.OpenFindings = append(c.OpenFindings, row)
				c.OpenQuestions = append(c.OpenQuestions, row)
				c.LatestEvidence = append(c.LatestEvidence, row)
			}
			c.Items = &api.CurrentItems{Count: 999999}
			for i := 0; i < api.ItemViewRows; i++ {
				c.Items.Items = append(c.Items.Items, api.ItemBrief{ID: id("i"), Text: x(120), Owner: h40, DoneWhen: x(120), SourceDecision: dk,
					Truncated: true})
			}
			c.Links = &api.CurrentLinks{Parent: tk, Children: 999999, Blocks: []string{tk, tk, tk, tk, tk}, BlocksCount: 999999, Count: 999999}
			for i := 0; i < 5; i++ {
				c.Links.Links = append(c.Links.Links, api.LinkBrief{ID: id("l"), Kind: "external", URL: "https://" + x(150), URLKind: "pull_request"})
			}
			out := &api.TicketGetOut{AsOfSeq: 999999999999, Current: c,
				Ticket: api.TicketView{Key: tk, Title: x(200), Type: h40, State: h40, Category: "review", Priority: h40, Labels: []string{},
					Assignees: []string{}, Fields: map[string]any{}, Version: 999999, StateEnteredAt: ts, CreatedAt: ts, CreatedBy: compact,
					Changed: api.Changed{At: ts, Seq: 999999999, By: compact}, Parent: tk}}
			next := workflow.Target{To: h40, Needs: []string{x(40)}}
			for i := 0; i < 20; i++ {
				out.NextTransitions = append(out.NextTransitions, next)
			}
			budget := SnapshotMin - ClaimsReserve
			s := &api.Snapshot{Budget: SnapshotMax}
			size := func() int {
				flatten(out, s)
				n := core.EncodedLen(s)
				for i := 0; i < 3 && s.UsedBytes != n; i++ {
					s.UsedBytes = n
					n = core.EncodedLen(s)
				}
				return n
			}
			// At the default budget the claims fit beside the parts no cut
			// reaches, so nothing is cut; at the floor the free text is cut
			// to its Latin size (R176, CB1-G1).
			reserveClaims(out, s, SnapshotDefault)
			if c.Omitted["waits.condition"]+c.Omitted["handoff.work"] > 0 {
				t.Errorf("at the default budget free text was cut: omitted %v", c.Omitted)
			}
			reserveClaims(out, s, SnapshotMin)
			fitCurrent(out, budget, size, dropBlocks(out))
			n := size()
			t.Logf("the parts no cut reaches: %d bytes, %d under the floor less the claims' %d", n, budget-n, ClaimsReserve)
			if n > budget {
				t.Errorf("at the write limits the parts no cut reaches are %d bytes; the floor %d less the claims' %d leaves %d",
					n, SnapshotMin, ClaimsReserve, budget)
			}
			if s.Handoff == nil || s.Waits == nil || len(s.Waits.Waits) != 4 || s.Decisions == nil || len(s.Decisions.Decisions) != 3 ||
				s.Flags.Behind == nil || len(s.Flags.FieldsMissing) != maxMissing {
				t.Errorf("a never-cut part was cut: %d bytes left", n)
			}
			// Each block keeps no row; it goes whole, its counts under
			// omitted, only while the snapshot is still over.
			items := s.Items == nil && s.Omitted["items"] == 999999 || s.Items != nil && len(s.Items.Items) == 0 && s.Items.Count == 999999
			links := s.Links == nil && s.Omitted["links"] == 999999 && s.Omitted["links.children"] == 999999 ||
				s.Links != nil && len(s.Links.Links) == 0 && s.Links.Count == 999999
			if !items || !links || s.Omitted["findings"] != 50 || s.Omitted["questions"] != 50 || s.Omitted["evidence"] != 50 {
				t.Errorf("the cut parts are not all cut and counted: omitted %v", s.Omitted)
			}
			// A condition is over its Latin size in each text but Latin; the
			// work pointer only where a byte takes more than one when
			// encoded, since its limit is in bytes.
			conds, work := 4, 1
			switch text.name {
			case "latin":
				conds, work = 0, 0
			case "three-byte":
				work = 0
			}
			if s.Omitted["waits.condition"] != conds || s.Omitted["handoff.work"] != work {
				t.Errorf("free text cut: %d conditions and %d work pointers, want %d and %d", s.Omitted["waits.condition"],
					s.Omitted["handoff.work"], conds, work)
			}
			if conds > 0 && !strings.HasSuffix(s.Waits.Waits[0].Condition.Ref, "…") ||
				work > 0 && !strings.HasSuffix(s.Handoff.Work.Paths[9], "…") {
				t.Errorf("a cut value does not end in …: %+v, %+v", s.Waits.Waits[0].Condition, s.Handoff.Work)
			}
		})
	}
}

// TestSnapshotClaimsLine (R179, CB1-G5; guard snapshot_latin_cut): at the
// floor, tickets are swept across the line where the parts no cut reaches
// and the claims' reserve meet the budget, a byte at a time, from 300 bytes
// under it to 20 over. Each ticket carries every part a cut reaches, with
// counts of several digits, and four waits whose conditions are in a
// three-byte script. Each answer, cut beside the claims' reserve, fits:
// the trigger counts what the cuts add under omitted, at its largest.
func TestSnapshotClaimsLine(t *testing.T) {
	const ts = int64(1791715443733)
	const tk, dk = "ABCDEFGHIJ-999999", "ABCDEFGHIJ-D99999"
	x := func(n int) string { return strings.Repeat("x", n) }
	h40 := x(40)
	compact := api.Actor{Handle: h40, Kind: "agent", Credential: "connection_token", Role: h40, HostLabel: h40, HostLabelReported: true,
		Session: "s_" + strings.Repeat("0", 26)}
	// build is a ticket at the write limits whose free text is extra Latin
	// characters long: the notes, where it stopped, the goal, the status,
	// the next step, then the hand-off's next steps.
	build := func(extra int) *api.TicketGetOut {
		take := func(n int) string {
			k := min(extra, n)
			extra -= k
			return x(k)
		}
		notes, stopped, goal, status, nextStep := take(ViewNotesChars), take(400), take(300), take(600), take(300)
		next := []string{take(150), take(150), take(150), take(150)}
		ans := &api.DecisionAnswerBrief{Kind: "override", Option: "A", Label: x(80), Text: strings.Repeat("漢", 200), Comment: x(200), By: compact, At: ts}
		d := api.DecisionBrief{Key: dk, Kind: h40, State: "answered", Question: x(160), Answer: ans, Supersedes: dk}
		dec := &api.CurrentDecisions{Decisions: []api.DecisionBrief{d, d, d}, MoreCount: 99999, Superseded: 99999}
		for i := 0; i < 10; i++ {
			dec.More = append(dec.More, dk)
		}
		ext := api.WaitBrief{ID: "w_" + strings.Repeat("0", 26), Kind: "external", Since: ts, OwedBy: h40, OwedTo: h40,
			Condition: &api.WaitCondition{Ref: strings.Repeat("漢", 20), Event: strings.Repeat("漢", 40), Status: strings.Repeat("漢", 40)}}
		row := api.EntryRow{ID: "e_" + strings.Repeat("0", 26), Type: "finding", State: "open", Version: 9, Seq: 99, CreatedAt: ts, Author: h40,
			AuthorKind: "agent", Excerpt: x(160)}
		ev := api.EvidenceRef{URL: "https://" + x(ViewEvidenceChars-8), URLKind: "pull_request"}
		c := &api.CurrentView{
			Summary: api.SummaryView{Goal: goal, Status: status, StatusConfidence: "verified", StatusEvidence: []api.EvidenceRef{ev, ev, ev},
				NextStep: nextStep, Notes: notes, Version: 99, Edited: &api.Changed{At: ts, Seq: 99, By: compact}},
			Flags: api.TicketFlags{SummaryBehind: &api.SummaryBehind{Since: ts, Cause: "transition", Seq: 99},
				Behind: &api.Behind{Reasons: []string{"working_unmoved", "items_settled_unmoved", "handoff_unmoved"}, Since: 99, By: h40}},
			CurrentEntries: api.CurrentEntries{
				LastHandoff: &api.HandoffBrief{ID: "e_" + strings.Repeat("1", 26), CreatedAt: ts, By: compact, HandoffFields: api.HandoffFields{
					StoppedAt: stopped, Next: next, Work: &api.WorkPointer{Branch: x(150), Head: x(40), Paths: []string{x(11), x(11)}}}},
				Activity: api.ActivityCounts{Total: 9999, Current: 999, Collapsed: map[string]int{"superseded": 99, "corrected": 99, "resolved": 99,
					"declined": 99, "withdrawn": 99, "answered": 99, "reply": 99, "before_handoff": 99, "aged": 99, "overridden": 99, "reclassified": 99}},
			},
			Decisions: dec,
			Waits:     &api.CurrentWaits{Waits: []api.WaitBrief{ext, ext, ext, ext}, Count: 4},
			Items:     &api.CurrentItems{Count: 99999},
			Links:     &api.CurrentLinks{Parent: tk, Children: 99999, Blocks: []string{tk}, BlocksCount: 99999, Count: 99999},
			Omitted:   map[string]int{},
		}
		for i := 0; i < 50; i++ {
			c.OpenFindings, c.OpenQuestions, c.LatestEvidence = append(c.OpenFindings, row), append(c.OpenQuestions, row), append(c.LatestEvidence, row)
		}
		for i := 0; i < api.ItemViewRows; i++ {
			c.Items.Items = append(c.Items.Items, api.ItemBrief{ID: "i_" + strings.Repeat("0", 26), Text: x(120), Owner: h40})
			c.Links.Links = append(c.Links.Links, api.LinkBrief{ID: "l_" + strings.Repeat("0", 26), Kind: "external", URL: "https://" + x(150)})
		}
		out := &api.TicketGetOut{AsOfSeq: 999999, Current: c,
			Ticket: api.TicketView{Key: tk, Title: x(200), Type: h40, State: h40, Category: "active", Priority: h40,
				Labels: []string{h40, h40, h40}, Assignees: []string{h40, h40}, Fields: map[string]any{"a": x(100), "b": x(100)}, Version: 99,
				StateEnteredAt: ts, CreatedAt: ts, CreatedBy: compact, Changed: api.Changed{At: ts, Seq: 99, By: compact}}}
		for i := 0; i < 20; i++ {
			out.NextTransitions = append(out.NextTransitions, workflow.Target{To: h40, Needs: []string{x(40)}})
		}
		return out
	}
	measure := func(out *api.TicketGetOut, s *api.Snapshot) func() int {
		return func() int {
			flatten(out, s)
			n := core.EncodedLen(s)
			for i := 0; i < 3 && s.UsedBytes != n; i++ {
				s.UsedBytes = n
				n = core.EncodedLen(s)
			}
			return n
		}
	}
	// The line: the parts no cut reaches, with no count under omitted,
	// and the claims' reserve at the floor. Each extra character is a byte.
	plain := func(out *api.TicketGetOut) int {
		s := &api.Snapshot{Budget: SnapshotMin}
		measure(out, s)()
		s.Evidence, s.Questions, s.Findings, s.NextTransitions, s.Refs, s.Items, s.Links, s.Omitted = nil, nil, nil, nil, nil, nil, nil, nil
		s.Ticket.Fields, s.Ticket.Labels, s.Ticket.Assignees = map[string]any{}, []string{}, []string{}
		return core.EncodedLen(s)
	}
	limit := SnapshotMin - ClaimsReserve
	line := limit - plain(build(0))
	if line < 300 || line+20 > ViewNotesChars+400+300+600+300+4*150 {
		t.Fatalf("the line is at %d extra characters; the sweep needs 300 under it and 20 over", line)
	}
	// The claims block full in a three-byte script stands in the reserve
	// (slice 3 plan, section 5): with it, each answer cut to the floor fits.
	id := func(p string) string { return p + "_" + strings.Repeat("0", 26) }
	kanji := func(n int) string { return strings.Repeat("漢", n) }
	full := fullClaims(kanji, func(n int) string { return kanji(n / 3) }, id, h40, ts)
	over, withBlock, cut := []int{}, []int{}, 0
	for extra := line - 300; extra <= line+20; extra++ {
		out := build(extra)
		s := &api.Snapshot{Budget: SnapshotMin}
		size := measure(out, s)
		reserveClaims(out, s, SnapshotMin)
		fitCurrent(out, limit, size, dropBlocks(out))
		if s.Omitted["waits.condition"] > 0 {
			cut++
		}
		if n := size(); n > limit {
			over = append(over, extra-line)
		}
		out = build(extra)
		s = &api.Snapshot{Budget: SnapshotMin, Claim: fullClaims(kanji, func(n int) string { return kanji(n / 3) }, id, h40, ts)}
		size = measure(out, s)
		reserveClaims(out, s, SnapshotMin)
		fitCurrent(out, SnapshotMin, size, dropBlocks(out))
		if n := size(); n > SnapshotMin || s.Claim.Active == nil || s.Claim.Last == nil || len(s.Claim.Progress) == 0 {
			withBlock = append(withBlock, extra-line)
		}
	}
	t.Logf("the line at %d extra characters; conditions cut in %d of 321 tickets; the full block %d bytes before its cut",
		line, cut, core.EncodedLen(full)-core.EncodedLen(api.SnapshotClaim{}))
	if len(over) > 0 {
		t.Errorf("%d answers pass the floor less the claims' %d, from %d to %d bytes from the line", len(over), ClaimsReserve, over[0], over[len(over)-1])
	}
	if len(withBlock) > 0 {
		t.Errorf("%d answers with the claims block full pass the floor %d or lost the block, from %d to %d bytes from the line",
			len(withBlock), SnapshotMin, withBlock[0], withBlock[len(withBlock)-1])
	}
}

// TestReadyRowAtWriteLimits (R180, B1R-G1; guard row_fit): a ready_for=me
// row never carries an open wait (B1R-G2), so it is measured at the write
// limits, in Latin, without one, with owed_by_me (an open item owes
// unblock with no wait) and the longest why, its role at 40 characters
// and its focus place at its longest (R206's CMA-G4). ReadyRowBudget is
// the smallest budget at which it keeps the title a plain row keeps within
// RowBudget, that row with its wait; the test sweeps the budgets from
// RowBudget up and logs the measurement. A role in a three-byte script is
// cut as C1 cuts a name where the why is written (whyRole), so why never
// takes more than WhyBytes, and keeps its place.
func TestReadyRowAtWriteLimits(t *testing.T) {
	x := func(n int) string { return strings.Repeat("x", n) }
	h40 := x(40)
	place := "; Next #50, ABCDEFGHIJ-" + strings.Repeat("9", 18)
	if len(place) != WhyPlaceBytes {
		t.Fatalf("the longest place %q is %d bytes; WhyPlaceBytes is %d", place, len(place), WhyPlaceBytes)
	}
	// A plain row is held by another session, not renewing (R200,
	// CM3-G1); a ready row has no holder, which its why says (ruling 20),
	// and keeps the lease.
	row := func(wait, why string) api.TicketRow {
		r := api.TicketRow{Key: "ABCDEFGHIJ-999999", Title: x(200), Type: h40, State: h40, Priority: h40, Labels: []string{h40, h40, h40},
			Assignees: []string{h40, h40}, Version: 999999, UpdatedSeq: 999999999, Wait: wait, OwedByMe: "unblock", Why: why,
			Lease: api.RowLeaseNotRenewing}
		if why == "" {
			r.Holder = api.RowHolderOther
		}
		return r
	}
	plain, bare := row("external", ""), row("", "")
	fitRow(&plain)
	fitRow(&bare)
	if encodedLen(&plain) > RowBudget || encodedLen(&bare) > RowBudget || len(plain.Title) < 68 || plain.Holder == "" || plain.Lease == "" {
		t.Fatalf("plain rows of %d and %d bytes, title %d characters, holder %q, lease %q; want at most %d, 68 characters and both kept",
			encodedLen(&plain), encodedLen(&bare), len(plain.Title), plain.Holder, plain.Lease, RowBudget)
	}
	// A row asked only to weigh in on a decision names it, lean_on at its
	// widest: fitRow cuts it first, whole, so the row keeps the plain row's
	// title.
	lean := row("external", "")
	lean.OwedByMe, lean.LeanOn = api.OwedLean, "ABCDEFGHIJ-D"+strings.Repeat("9", 18)
	fitRow(&lean)
	if encodedLen(&lean) > RowBudget || len(lean.Title) < len(plain.Title) || lean.LeanOn != "" || !lean.Truncated {
		t.Errorf("a lean row at the write limits is %d bytes with %d title characters, lean_on %q; want at most %d, at least %d, lean_on cut",
			encodedLen(&lean), len(lean.Title), lean.LeanOn, RowBudget, len(plain.Title))
	}
	smallest, at360 := 0, row("", whyHandoffRole+whyRole(h40)+place)
	fitRowTo(&at360, RowBudget)
	for b := RowBudget; smallest == 0 && b <= RowBudget+len(`,"why":""`)+WhyBytes; b++ {
		r := row("", whyHandoffRole+whyRole(h40)+place)
		fitRowTo(&r, b)
		if encodedLen(&r) <= b && len(r.Title) >= len(plain.Title) {
			smallest = b
		}
	}
	t.Logf("a plain row at the write limits keeps %d title characters with its wait, %d without; a ready row without a wait keeps %d at %d bytes (%d bytes long), and %d from %d bytes",
		len(plain.Title), len(bare.Title), len(at360.Title), RowBudget, encodedLen(&at360), len(plain.Title), smallest)
	if smallest != ReadyRowBudget {
		t.Errorf("the smallest budget that keeps a plain row's %d title characters is %d; ReadyRowBudget is %d", len(plain.Title), smallest, ReadyRowBudget)
	}
	for _, role := range []string{h40, strings.Repeat("漢", 40)} {
		r := row("", whyHandoffRole+whyRole(role)+place)
		fitRow(&r)
		if n := encodedLen(&r); n > ReadyRowBudget || len(r.Why) > WhyBytes || !strings.HasPrefix(r.Why, whyHandoffRole) ||
			!strings.HasSuffix(r.Why, place) || !r.Truncated ||
			len(r.Title) < len(plain.Title) {
			t.Errorf("a ready row at the write limits is %d bytes with why %q (%d bytes), title %d characters; want at most %d, why within %d, title %d",
				n, r.Why, len(r.Why), len(r.Title), ReadyRowBudget, WhyBytes, len(plain.Title))
		}
	}
}
