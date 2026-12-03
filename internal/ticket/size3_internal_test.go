package ticket

import (
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/workflow"
)

// TestGoldenSizes3 (slice 3 plan, section 5; R184, RA3-G1) measures the
// claims block at the write limits in 2d's four texts, at the floor and in
// the never-cut set as slice 3 grows it: 2d's snapshot as TestGoldenSizes2d
// builds it, with R106's flag at its five reasons and the five claim flags
// of ruling 21 on the flags line, and the claims block full. The block's
// free text (three progress notes, the work pointer and the end reason) is
// cut to its Latin size, as the waits' conditions and the hand-off's work
// pointer are (R176, CB1-G1). Handles, roles, host labels and ids are
// Latin in every text. Cut to SnapshotMin, the parts no cut reaches fit.
func TestGoldenSizes3(t *testing.T) {
	const ts = int64(1791715443733)
	const tk, dk = "ABCDEFGHIJ-999999", "ABCDEFGHIJ-D99999"
	id := func(p string) string { return p + "_" + strings.Repeat("0", 26) }
	h40 := strings.Repeat("h", 40)
	compact := api.Actor{Handle: h40, Kind: "agent", Credential: "connection_token", Role: h40, HostLabel: h40, HostLabelReported: true,
		Session: id("s")}
	for _, text := range []struct{ name, fill string }{{"latin", "x"}, {"three-byte", "漢"}, {"quote-heavy", `"`}, {"six-byte", "\x01"}} {
		t.Run(text.name, func(t *testing.T) {
			x := func(n int) string { return strings.Repeat(text.fill, n) }
			l := func(n int) string { return strings.Repeat("x", n) }
			w := func(n int) string { return strings.Repeat(text.fill, n/len(text.fill)) }
			out := goldenOut3(x, l, w, ts, tk, dk, id, h40, compact)
			c := out.Current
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
			// The claims block at the write limits in this text: a progress
			// note 200 characters, the end reason 120, the work pointer 200
			// bytes of UTF-8 in all, as many paths as it may have.
			claim := fullClaims(x, w, id, h40, ts)
			null := core.EncodedLen(api.SnapshotClaim{})
			full := core.EncodedLen(claim)
			cuts := fitClaims(&claim)
			s.Claim = claim
			block := core.EncodedLen(claim) - null
			// 2d's floor cut (the waits' conditions and the hand-off's work
			// pointer to their Latin size), then C2's order to the floor.
			reserveClaims(out, s, SnapshotMin)
			fitCurrent(out, SnapshotMin, size, dropBlocks(out))
			n := size()
			// What a compact actor in place of the four flat members would add
			// to each claim (CM-G6's question).
			flat := core.EncodedLen(map[string]string{"actor": h40, "host_label": h40, "session": id("s"), "role": h40})
			asActor := core.EncodedLen(map[string]api.Actor{"actor": compact})
			t.Logf("claims block %d bytes (%d before the Latin cut, %d values cut); the floor with it %d of %d, %d to spare; "+
				"compact actors would add %d", block, full-null, cuts, n, SnapshotMin, SnapshotMin-n, 2*(asActor-flat))
			if block > ClaimsReserve {
				t.Logf("the claims block passes C1's row of %d by %d", ClaimsReserve, block-ClaimsReserve)
			}
			if n > SnapshotMin {
				t.Errorf("at the write limits the parts no cut reaches, with the claims block, are %d bytes, over the floor %d by %d",
					n, SnapshotMin, n-SnapshotMin)
			}
			if s.Handoff == nil || s.Waits == nil || len(s.Waits.Waits) != 4 || s.Decisions == nil || len(s.Decisions.Decisions) != 3 ||
				s.Flags.Behind == nil || len(s.Flags.Behind.Reasons) != 5 || len(s.Flags.Claim) != 5 || s.Claim.Active == nil ||
				s.Claim.Last == nil || len(s.Claim.Progress) != 3 || len(c.Flags.FieldsMissing) != maxMissing {
				t.Errorf("a never-cut part was cut: %d bytes left", n)
			}
		})
	}
}

// TestFitClaimsOverrun (slice 3 plan, section 5): a claims block still past
// ClaimsReserve after its Latin cut keeps its 2 newest progress notes and
// cuts its end reasons to 60 bytes. At the write limits the cut block has
// about 180 bytes to spare (TestGoldenSizes3), so the block here is grown
// past them through its roles, which no cut reaches.
func TestFitClaimsOverrun(t *testing.T) {
	x := func(n int) string { return strings.Repeat("x", n) }
	id := func(p string) string { return p + "_" + strings.Repeat("0", 26) }
	b := fullClaims(x, x, id, x(40), 1)
	b.Active.Role, b.Last.Role = x(200), x(200)
	fitClaims(&b)
	r := b.Last.EndReason
	if len(b.Progress) != 2 || len(r) > 60 || !strings.HasSuffix(r, "…") || !b.Last.Truncated {
		t.Fatalf("an overrun block: %d progress notes, end reason %d bytes %q", len(b.Progress), len(r), r)
	}
}

// fullClaims is the claims block at the write limits in the text x writes
// (w fills bytes): the live and the last claim with every member, a
// progress note 200 characters with its quiet_until, the end reason 120,
// the work pointer 200 bytes of UTF-8 in all with as many paths as it may
// have, and the notes' and the claims' counts at six digits (R275).
func fullClaims(x, w func(int) string, id func(string) string, h40 string, ts int64) api.SnapshotClaim {
	brief := func(active bool) *api.ClaimBrief {
		b := &api.ClaimBrief{ID: id("c"), Actor: h40, HostLabel: h40, Session: id("s"), Role: h40, State: "taken_over", TakenAt: ts,
			ProgressAt: ts, EndedAt: ts, Version: 999999, EndedBy: h40, EndReason: x(120), Truncated: true}
		if active {
			b.State, b.EndedAt, b.ExpiresAt, b.LeaseS, b.EndedBy, b.EndReason, b.Responsible = "active", 0, ts, 7200, "", "", h40
			b.Flags = []string{"idle", "checkpoint_behind", "forced", "resumed"}
		}
		return b
	}
	age := int64(999999)
	claim := api.SnapshotClaim{Active: brief(true), Last: brief(false), CheckpointAgeS: &age, HandoffSinceClaim: true,
		Work: &api.WorkPointer{Branch: w(90), Head: w(40), Paths: []string{w(7), w(7), w(7), w(7), w(7), w(7), w(7), w(7), w(7), w(7)}}}
	for i := 0; i < 3; i++ {
		claim.Progress = append(claim.Progress, api.ClaimProgress{At: ts, Claim: id("c"), Note: x(200), QuietUntil: ts, Truncated: true})
	}
	claim.ProgressCount, claim.ClaimsCount = 999999, 999999
	return claim
}

// goldenOut3 is TestGoldenSizes2d's ticket at the write limits with slice
// 3's flags: R106's five reasons and ruling 21's five claim flags.
func goldenOut3(x, l, w func(int) string, ts int64, tk, dk string, id func(string) string, h40 string, compact api.Actor) *api.TicketGetOut {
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
			Behind: &api.Behind{Reasons: []string{api.BehindWorking, api.BehindItemsSettled, api.BehindHandoff, api.BehindClaimed,
				api.BehindItemsUntouched}, Since: 999999999, By: h40},
			Claim: []string{api.FlagStale, api.FlagUnheld, api.FlagStranded, api.FlagIdle, api.FlagParked}},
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
	return out
}
