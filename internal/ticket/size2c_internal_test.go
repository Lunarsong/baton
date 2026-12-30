package ticket

import (
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
)

// The never-cut set's figures (appendix C1; R61, R150): measured at the
// write limits with 2c's waits block, and the room it leaves slice 3's
// claims under the 14 KB cap.
const (
	// NeverCut2c is the set measured at the contract (the slice 2c
	// results, Contract measurements): four external waits, each condition
	// cut to 100 characters in all.
	NeverCut2c = 10703
	// autoAssignedRoom is the view's auto_assigned at its widest (BAT-225),
	// which the set carries beside 2c's parts.
	autoAssignedRoom = 210
	// assignRequestRoom is the view's assign_request at its widest
	// (BAT-225, step 2): a withdrawn request, its reason cut to fit.
	assignRequestRoom = 217
	// reviewUnheldRoom is the flags' review_unheld at its cap (BAT-167):
	// maxReviewUnheld roles of 40 characters.
	reviewUnheldRoom = 147
	// claimsRoom is slice 3's claims row (C1).
	claimsRoom = 2350
)

// TestGoldenSizes2c builds the current-state view's never-cut parts at
// their write limits with the API's own types, as C1 measures them: the
// header with auto_assigned at its widest, the summary (the description
// at ViewNotesChars), the last
// hand-off, the flags (fields_missing at its cap), the activity counts,
// the decisions block at its row cap, and the waits block of four
// external waits (the largest row), each condition cut to 100 characters
// in all; a wait of any other kind, its reason cut to 40 characters, is
// no larger. The set is the figure recorded, and leaves slice 3's claims
// room under the cap: never a fixed 12 KB.
func TestGoldenSizes2c(t *testing.T) {
	x := func(n int) string { return strings.Repeat("x", n) }
	id := func(p string) string { return p + "_" + strings.Repeat("0", 26) }
	const ts = int64(1791715443733)
	const tk, dk = "ABCDEFGHIJ-999999", "ABCDEFGHIJ-D99999"
	h40 := x(40)
	compact := api.Actor{Handle: h40, Kind: "agent", Credential: "connection_token", Role: h40, HostLabel: h40, HostLabelReported: true,
		Session: id("s")}
	ev := api.EvidenceRef{URL: "https://" + x(ViewEvidenceChars-8), URLKind: "pull_request"}
	nc := neverCut{Key: tk, Title: x(200), State: h40, Type: h40, Priority: h40, Version: 999999,
		Summary: api.SummaryView{Goal: x(300), Status: x(600), StatusConfidence: "verified", StatusEvidence: []api.EvidenceRef{ev, ev, ev},
			NextStep: x(300), Notes: x(ViewNotesChars), Version: 999999, Edited: &api.Changed{At: ts, Seq: 999999999, By: compact}, Truncated: true},
		LastHandoff: &api.HandoffBrief{ID: id("e"), CreatedAt: ts, By: compact, HandoffFields: api.HandoffFields{StoppedAt: x(400),
			Next: []string{x(150), x(150), x(150), x(150)}, Work: &api.WorkPointer{Branch: x(150), Head: strings.Repeat("f", 40),
				Paths: []string{x(11), x(11), x(11), x(11), x(11), x(11), x(11), x(11), x(11), x(11)}}}},
		Flags:    api.TicketFlags{SummaryBehind: &api.SummaryBehind{Since: ts, Cause: "transition", Seq: 999999999}},
		Activity: api.ActivityCounts{Total: 999999, Current: 999999, Collapsed: map[string]int{}},
	}
	for i := 0; i < maxMissing; i++ {
		nc.Flags.FieldsMissing = append(nc.Flags.FieldsMissing, "fields."+h40)
	}
	for i := 0; i < maxReviewUnheld; i++ {
		nc.Flags.ReviewUnheld = append(nc.Flags.ReviewUnheld, h40)
	}
	for _, r := range []string{"superseded", "corrected", "resolved", "declined", "withdrawn", "answered", "reply", "before_handoff", "aged",
		"overridden", "reclassified"} {
		nc.Activity.Collapsed[r] = 999999
	}
	briefBy := api.Actor{Handle: h40, Kind: "agent", Credential: "connection_token", HostLabel: h40, Session: id("s")}
	in := api.DecisionBrief{Key: dk, Kind: h40, State: "defaulted", Question: x(160), Answer: &api.DecisionAnswerBrief{Kind: "override",
		Option: x(8), Label: x(80), Text: x(200), Comment: x(200), By: briefBy, At: ts, ViaToken: true, Truncated: true}, Supersedes: dk, Truncated: true}
	d := &api.CurrentDecisions{Decisions: []api.DecisionBrief{in, in, in}, MoreCount: 999999, Superseded: 999999}
	for i := 0; i < 10; i++ {
		d.More = append(d.More, dk)
	}
	// An open request carries no answer: asking ten at their longest
	// (R406), its brief is no larger than the answered one measured.
	open := api.DecisionBrief{Key: dk, Kind: h40, State: "delegated", Question: x(160), Urgency: "normal", Deadline: ts, Addressee: "role:" + h40,
		Supersedes: dk, Truncated: true}
	for i := 0; i < 10; i++ {
		open.Addressees = append(open.Addressees, "role:"+h40)
	}
	if n, m := core.EncodedLen(open), core.EncodedLen(in); n > m {
		t.Errorf("an open brief asking ten: %d bytes, over the answered brief's %d", n, m)
	}
	nc.Decisions = d
	ext := api.WaitBrief{ID: id("w"), Kind: "external", Condition: &api.WaitCondition{Ref: x(20), Event: x(40), Status: x(40)},
		OwedBy: h40, OwedTo: h40, Since: ts, Truncated: true}
	// Every other kind, its reason cut to 40 characters, stays within the
	// external wait's row, so four external waits are the block's largest.
	reason := x(api.WaitReasonCut)
	for _, b := range []api.WaitBrief{
		{ID: id("w"), Kind: "actor", Target: h40, Reason: reason, OwedBy: h40, OwedTo: h40, Since: ts, Truncated: true},
		{ID: id("w"), Kind: "role", Target: "role:" + x(35), Reason: reason, OwedBy: "role:" + x(35), OwedTo: h40, Since: ts, Truncated: true},
		{ID: id("w"), Kind: "ticket", Target: tk, Reason: reason, OwedBy: h40, OwedTo: h40, Since: ts, Truncated: true},
		{ID: id("w"), Kind: "question", Target: id("e"), Reason: reason, OwedBy: "role:" + x(35), OwedTo: h40, Since: ts, Truncated: true},
		{ID: id("w"), Kind: "decision", Target: dk, Reason: reason, OwedBy: "role:" + x(35), OwedTo: h40, Since: ts, Truncated: true},
		{ID: id("w"), Kind: "approval", Target: h40, Reason: reason, OwedBy: "role:" + x(35), OwedTo: h40, Since: ts, Truncated: true},
	} {
		if n, m := core.EncodedLen(b), core.EncodedLen(ext); n > m {
			t.Errorf("a %s wait with its reason is %d bytes in the view; an external wait's, the largest, is %d", b.Kind, n, m)
		}
	}
	nc.Waits = &api.CurrentWaits{Waits: []api.WaitBrief{ext, ext, ext, ext}, Count: 999999}
	// auto_assigned at its widest, held within AutoAssignedMax.
	nc.AutoAssigned = &api.AssignedView{To: h40, Sure: true, Reason: api.AssignNotSure, Detail: api.AssignDetailUnworked, Best: h40,
		Tickets: []string{tk, tk, tk}, N: 999999}
	fitAutoAssigned(nc.AutoAssigned)
	if n := core.EncodedLen(nc.AutoAssigned); n > api.AutoAssignedMax {
		t.Errorf("auto_assigned at its widest is %d bytes, over %d", n, api.AutoAssignedMax)
	}
	// assign_request at its widest, held within AssignRequestMax.
	nc.AssignRequest = &api.AssignRequestView{Entry: id("e"), To: "role:" + h40, State: api.EntryWithdrawn, Reason: x(200)}
	fitAssignRequest(nc.AssignRequest)
	if n := core.EncodedLen(nc.AssignRequest); n > api.AssignRequestMax {
		t.Errorf("assign_request at its widest is %d bytes, over %d", n, api.AssignRequestMax)
	}
	size := core.EncodedLen(nc)
	block := core.EncodedLen(map[string]any{"waits": nc.Waits}) - len(`{"waits":}`)
	t.Logf("never-cut %d bytes at the write limits; waits block %d; cap %d", size, block, NeverCutBudget)
	if size != NeverCut2c+autoAssignedRoom+assignRequestRoom+reviewUnheldRoom {
		t.Errorf("the never-cut set is %d bytes; C1 records %d, auto_assigned adds %d, assign_request %d and review_unheld %d", size, NeverCut2c,
			autoAssignedRoom, assignRequestRoom, reviewUnheldRoom)
	}
	if size > NeverCutBudget-claimsRoom {
		t.Errorf("the never-cut set is %d bytes; with slice 3's claims (%d) it passes the cap %d", size, claimsRoom, NeverCutBudget)
	}
	if block > 1500 {
		t.Errorf("the waits block is %d bytes; C1's row is 1,500", block)
	}
}

// TestCardTitleAtWriteLimits: a board card with every member at its write
// limit, in Latin, fits CardBudget; with slice 3's claim members typed and
// at their longest, it keeps 61 characters of its title (appendix C1's card
// row; R174, CM2D-G4; ruling 22). A member a later card gains raises the
// budget, or is cut first, as the holder's responsible human (R367) and
// who made the Not moved change (R386) are.
func TestCardTitleAtWriteLimits(t *testing.T) {
	x := func(n int) string { return strings.Repeat("x", n) }
	h40 := x(40)
	card := func() api.Card {
		return api.Card{Key: "ABCDEFGHIJ-999999", Title: x(200), Type: h40, Priority: h40, Labels: []string{h40, h40, h40}, Assignees: []string{h40, h40},
			Version: 999999, Behind: api.BehindItemsSettled, BehindBy: h40, FieldsMissing: true,
			Changed: api.Changed{At: 1791715443733, Seq: 999999999, By: api.Actor{Handle: h40, Kind: "agent", Credential: "connection_token", Role: h40,
				HostLabel: h40, HostLabelReported: true, Session: "s_" + strings.Repeat("0", 26)}},
			SummaryBehind: true, Wait: &api.CardWait{Kind: "external", Target: x(200)}, OwedByMe: "unblock",
			Arc: "ABCDEFGHIJ-" + strings.Repeat("9", 18), Paused: true}
	}
	// The arcs' members at their widest (CMA-G3): the card's nearest arc
	// with a 29-character key, and paused.
	c := card()
	plain := c
	plain.Arc, plain.Paused = "", false
	if arcMembers := encodedLen(&c) - encodedLen(&plain); arcMembers != 52 {
		t.Errorf("arc and paused at their widest are %d bytes; CMA-G3 measured 52", arcMembers)
	}
	fitCard(&c)
	n := encodedLen(&c)
	t.Logf("a card at the write limits: %d bytes; title %d characters, %d labels, %d assignees", n, len(c.Title), len(c.Labels), len(c.Assignees))
	if n > CardBudget || !c.Truncated {
		t.Fatalf("a card at the write limits: %d bytes, over %d or not cut: %+v", n, CardBudget, c)
	}
	// The same card with slice 3's claim members typed and at their
	// longest (R200, CM3-G9): an agent's holder line with a 40-character
	// handle, host label and responsible human (R367), the hold's start, a
	// two-hour lease not renewing, all five claim flags, both dates and
	// self_reviewed; they are 398 bytes. fitCard cuts the hold's start, its
	// 25, and the responsible human, its 57, first, and keeps 61 title
	// characters beside the rest and the arc's.
	r := card()
	r.Holder = &api.CardHolder{Actor: h40, HostLabel: h40, Responsible: h40, TakenAt: 1791715443733, ExpiresAt: 1791715443733, LeaseS: 7200, NotRenewing: true}
	r.ClaimFlags = []string{api.FlagStale, api.FlagUnheld, api.FlagStranded, api.FlagIdle, api.FlagParked}
	r.IdleSince, r.StaleSince, r.SelfReviewed = 1791715443733, 1791715443733, true
	members := encodedLen(&r) - func() int { s := card(); return encodedLen(&s) }()
	// The same card asked only to weigh in on a decision, lean_on at its
	// widest, a 30-character key: 40 bytes over unblock's.
	lean := r
	lean.OwedByMe, lean.LeanOn = api.OwedLean, "ABCDEFGHIJ-D"+strings.Repeat("9", 18)
	if d := encodedLen(&lean) - encodedLen(&r); d != 40 {
		t.Errorf("lean and lean_on at their widest are %d bytes over unblock; want 40", d)
	}
	fitCard(&r)
	t.Logf("with the claim members (%d bytes): %d bytes; title %d characters", members, encodedLen(&r), len(r.Title))
	if members != 398 {
		t.Errorf("the claim members at their longest are %d bytes; the contract's 316, the responsible human's 57 and the hold's start's 25 make 398", members)
	}
	// handed_off goes only beside unheld and stale (R384): with them it is
	// shorter than the five flags measured, so the measure stands.
	if with, five := encodedLen(&[]string{api.FlagStale, api.FlagUnheld, api.FlagHandedOff}), encodedLen(&r.ClaimFlags); with >= five {
		t.Errorf("stale, unheld and handed_off are %d bytes, the five flags %d", with, five)
	}
	// quiet goes only on a card nobody holds: at its longest it is shorter
	// than the holder's line it stands in for.
	if q, h := encodedLen(&api.QuietTicket{Since: 1791715443733, Until: 1791715443733, BackTo: h40, Actor: h40, SessionEnded: true}),
		encodedLen(&api.CardHolder{Actor: h40, HostLabel: h40, Responsible: h40, ExpiresAt: 1791715443733, LeaseS: 7200, NotRenewing: true}); q >= h {
		t.Errorf("a card's quiet part is %d bytes, its holder's line %d", q, h)
	}
	if q, h := encodedLen(&api.QuietTicket{Since: 1791715443733, Until: 1791715443733, Actor: h40, SessionEnded: true, Asks: h40}),
		encodedLen(&api.CardHolder{Actor: h40, HostLabel: h40, Responsible: h40, ExpiresAt: 1791715443733, LeaseS: 7200, NotRenewing: true}); q >= h {
		t.Errorf("the quiet part of a card that stays is %d bytes, its holder's line %d", q, h)
	}
	if n := encodedLen(&r); n > CardBudget || len(r.Title) < 61 || r.Holder == nil || r.Holder.Responsible != "" || len(r.ClaimFlags) != 5 || len(r.Arc) != 29 || !r.Paused {
		t.Fatalf("a card with its claim and arc members at the write limits is %d bytes with %d title characters (holder %v, flags %v, arc %q, paused %v); want at most %d and at least 61, the members kept",
			n, len(r.Title), r.Holder, r.ClaimFlags, r.Arc, r.Paused, CardBudget)
	}
	// to_do goes on an approved ticket alone, whose longest Not moved reason
	// beside open items is approved_unmoved: with every item a ticket may
	// have open it is 6 bytes over the card above, which CardBudget holds
	// (BAT-187).
	toDo := card()
	toDo.Holder = &api.CardHolder{Actor: h40, HostLabel: h40, Responsible: h40, TakenAt: 1791715443733, ExpiresAt: 1791715443733, LeaseS: 7200, NotRenewing: true}
	toDo.ClaimFlags = []string{api.FlagStale, api.FlagUnheld, api.FlagStranded, api.FlagIdle, api.FlagParked}
	toDo.IdleSince, toDo.StaleSince, toDo.SelfReviewed = 1791715443733, 1791715443733, true
	toDo.Behind, toDo.ToDo = api.BehindApproved, 50
	fitCard(&toDo)
	if n := encodedLen(&toDo); n > CardBudget || len(toDo.Title) < 61 || toDo.ToDo != 50 || toDo.Holder == nil {
		t.Errorf("an approved card with items to do at the write limits is %d bytes with %d title characters, to_do %d; want at most %d, at least 61, to_do kept", n, len(toDo.Title), toDo.ToDo, CardBudget)
	}
	// fitCard cuts lean_on whole after the wait's target, so the card keeps
	// its 61 title characters, and its For you opens the ticket.
	fitCard(&lean)
	if n := encodedLen(&lean); n > CardBudget || len(lean.Title) < 61 || lean.LeanOn != "" || lean.OwedByMe != api.OwedLean || !lean.Truncated {
		t.Errorf("a lean card at the write limits is %d bytes with %d title characters, lean_on %q; want at most %d, at least 61, lean_on cut", n, len(lean.Title), lean.LeanOn, CardBudget)
	}
}

// TestHoldsStartCostsACardNothing (BAT-293): a held card with room for when
// its hold began carries it; one without leaves it out and is otherwise the
// card it would be without the member, no word cut and none marked cut for
// it, whatever its title's length.
func TestHoldsStartCostsACardNothing(t *testing.T) {
	const at = 1791715443733
	x := func(n int) string { return strings.Repeat("x", n) }
	card := func(title int, taken int64) api.Card {
		c := api.Card{Key: "PA-7", Title: x(title), Type: "task", Priority: "normal", Labels: []string{x(40), x(40), x(40)}, Assignees: []string{x(40), x(40)},
			Version: 7, Changed: api.Changed{At: at, Seq: 99, By: api.Actor{Handle: x(40), Kind: "agent", Role: x(40), HostLabel: x(40)}},
			Wait:   &api.CardWait{Kind: "external", Target: x(200)},
			Holder: &api.CardHolder{Actor: x(40), HostLabel: x(40), Responsible: x(40), TakenAt: taken, ExpiresAt: at, LeaseS: 7200}}
		fitCard(&c)
		return c
	}
	kept, left := 0, 0
	for title := 1; title <= 200; title++ {
		with, without := card(title, at), card(title, 0)
		if encodedLen(&without)+len(`,"taken_at":1791715443733`) <= CardBudget && !without.Truncated {
			kept++
			if with.Holder.TakenAt != at {
				t.Fatalf("a title of %d: the card has room for its hold's start and leaves it out", title)
			}
			with.Holder.TakenAt = 0
		} else {
			left++
		}
		if !reflect.DeepEqual(with, without) {
			t.Fatalf("a title of %d: the card is %+v with its hold's start; want %+v", title, with, without)
		}
	}
	if kept == 0 || left < 25 {
		t.Fatalf("%d cards kept their hold's start and %d left it out; the titles must reach both", kept, left)
	}
}

// TestCutCardSaysItsTitleIsWhole (BAT-293): a card says title_whole when
// something else was cut and its title was not, and never otherwise, at every
// length of title and of host label, those the mark's own bytes push over
// the budget among them; it stays within the budget.
func TestCutCardSaysItsTitleIsWhole(t *testing.T) {
	const at = 1791715443733
	x := func(n int) string { return strings.Repeat("x", n) }
	whole, cut, uncut := 0, 0, 0
	for host := 1; host <= 40; host++ {
		for title := 1; title <= 700; title += 3 {
			c := api.Card{Key: "PA-7", Title: x(title), Type: "task", Priority: "normal", Labels: []string{x(40), x(40), x(40)}, Assignees: []string{x(40), x(40)},
				Version: 7, Changed: api.Changed{At: at, Seq: 99, By: api.Actor{Handle: x(40), Kind: "agent", Role: x(40), HostLabel: x(host)}},
				Wait:   &api.CardWait{Kind: "external", Target: x(200)},
				Holder: &api.CardHolder{Actor: x(40), HostLabel: x(host), Responsible: x(40), ExpiresAt: at, LeaseS: 7200}}
			fitCard(&c)
			if isWhole := len(c.Title) == title; c.TitleWhole != (c.Truncated && isWhole) || !c.Truncated && !isWhole {
				t.Fatalf("a title of %d, a host label of %d: title_whole %v, truncated %v, %d characters kept", title, host, c.TitleWhole, c.Truncated, len(c.Title))
			}
			if n := encodedLen(&c); n > CardBudget {
				t.Fatalf("a title of %d, a host label of %d: %d bytes, over %d", title, host, n, CardBudget)
			} else if title == 700 && n != CardBudget {
				t.Fatalf("a title of %d, a host label of %d: %d bytes; a title cut keeps every character of the %d", title, host, n, CardBudget)
			}
			switch {
			case c.TitleWhole:
				whole++
			case c.Truncated:
				cut++
			default:
				uncut++
			}
		}
	}
	if whole == 0 || cut == 0 || uncut == 0 {
		t.Fatalf("%d cards say their title is whole, %d were cut in it, %d not cut; the lengths must reach all three", whole, cut, uncut)
	}
}

// TestNeverCutCountsAutoAssigned: the view's auto_assigned, which no cut
// reaches, is measured with the never-cut set.
func TestNeverCutCountsAutoAssigned(t *testing.T) {
	out := &api.TicketGetOut{Current: &api.CurrentView{}}
	without := NeverCutSize(out)
	out.Ticket.AutoAssigned = &api.AssignedView{To: "impl-2", Sure: true, Reason: api.AssignSimilar, Tickets: []string{"PA-1", "PA-3"}, N: 3}
	// It replaces the null the set measures without it.
	if grew, n := NeverCutSize(out)-without, core.EncodedLen(out.Ticket.AutoAssigned); grew != n-len("null") {
		t.Errorf("auto_assigned (%d bytes) grows the never-cut set by %d", n, grew)
	}
}
