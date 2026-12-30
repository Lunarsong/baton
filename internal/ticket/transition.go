package ticket

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// FactsFunc fills the evaluator's facts for one ticket.
type FactsFunc func(ctx context.Context, q store.Queryer, ws int64, ticketID string) (workflow.Facts, error)

// factsFor, when set, replaces the facts the operations read with made-up
// ones (export_test.go): the waits of later slices, so that the 409 blocked
// shape and a human's recorded confirmation are tested before waits exist.
var factsFor atomic.Pointer[FactsFunc]

// errNoEntrySource answers a guard that would read a ticket's entries when
// no entry source is registered: an internal error, so the move is refused,
// never passed (ruling R33).
var errNoEntrySource = errors.New("ticket: no entry source is registered, so the guards that read a ticket's entries cannot run")

// inState counts the workspace's tickets in each state, for a column's WIP
// limit: no document, and no paused ticket.
func inState(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config) (map[string]int, error) {
	in := map[string]int{}
	// A column's WIP counts no document, whose one state's name a ticket
	// workflow's state may share (R327).
	notDoc := cfg.DesignType()
	if guardStatesLeaveDocs.Off() {
		notDoc = ""
	}
	rows, err := q.QueryContext(ctx, "SELECT state, COUNT(*) FROM ticket WHERE workspace_id = ? AND type <> ? GROUP BY state", ws, notDoc)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		in[st] = n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Paused tickets leave a column's count (arcs plan, section 0;
	// BAT-D22), read only when a column has a WIP limit.
	if anyWIP(cfg) && !guardPausedOutOfWIP.Off() {
		pw, err := pausedWork(ctx, q, ws, cfg)
		if err != nil {
			return nil, err
		}
		for st, n := range pw.in {
			in[st] -= n
		}
	}
	return in, nil
}

// facts reads what the evaluator needs beyond the ticket (slice 2a plan,
// section 4): the open findings and questions and whether a hand-off was
// written since the ticket entered its state, from its entries; whether the
// summary was edited since then; and the tickets in each state, for a
// column's WIP limit; and the READY review by another actor that
// review_by_other passes on. ef keeps the open findings and questions,
// which a blocked refusal names, and that review.
func facts(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, tk *row, sum *summary) (f workflow.Facts, ef EntryFacts, err error) {
	if hook := factsFor.Load(); hook != nil {
		f, err = (*hook)(ctx, q, ws, tk.ID)
		return f, EntryFacts{}, err
	}
	f.SummaryEdited = sum.EditedSeq > tk.StateEnteredSeq
	if f.InState, err = inState(ctx, q, ws, cfg); err != nil {
		return f, ef, err
	}
	// The review review_by_other passes on is read from the review
	// entries themselves, so it is known without an entry source too.
	review, err := reviewedByOther(ctx, q, ws, cfg, tk)
	if err != nil {
		return f, ef, err
	}
	f.ReviewedByOther, ef.Review = review.actor != "", review.actor
	f.ReviewedBySession, ef.SessionReview = review.session != "", review.session
	// Without an entry source the facts lack the entries' part: a read
	// shows what it can, and a move is refused (ruling R33).
	src := Entries()
	if src == nil {
		return f, ef, errNoEntrySource
	}
	if ef, err = src.Facts(ctx, q, ws, tk.ID, tk.StateEnteredSeq); err != nil {
		return f, ef, err
	}
	ef.Review, ef.SessionReview = review.actor, review.session
	f.OpenFindings = map[string]int{}
	for _, x := range ef.Findings {
		f.OpenFindings[x.Severity]++
	}
	f.OpenQuestions = len(ef.Questions)
	f.HandoffSince = ef.HandoffSince
	// The ticket's open waits, each naming its target and who owes it
	// (slice 2b plan, section 4): without a wait source, as without an
	// entry source, a move is refused, never passed.
	ws0 := Waits()
	if ws0 == nil {
		return f, ef, errNoWaitSource
	}
	if f.OpenWaits, err = ws0.Open(ctx, q, ws, tk.ID); err != nil {
		return f, ef, err
	}
	// Its open items, and those done without evidence or assumed, which
	// no_open.items "unverified" counts too (F2): without an item source a
	// move is refused, never passed.
	items := Items()
	if items == nil {
		return f, ef, errNoItemSource
	}
	if f.OpenItems, err = items.OpenCount(ctx, q, ws, tk.ID, false); err != nil {
		return f, ef, err
	}
	all, err := items.OpenCount(ctx, q, ws, tk.ID, true)
	if err != nil {
		return f, ef, err
	}
	f.UnverifiedItems = all - f.OpenItems
	if f.OpenItems > 0 && cfg.StaysApproved(tk.State) && tk.Type != cfg.ArcType() {
		since, ok := items.(ItemsBlocking)
		if !ok {
			return f, ef, errNoItemSource
		}
		if f.AskedItems, err = since.OpenSince(ctx, q, ws, tk.ID, tk.StateEnteredSeq); err != nil {
			return f, ef, err
		}
	}
	return f, ef, nil
}

// errNoWaitSource answers a move judged when no wait source is registered:
// an internal error, so no_open_waits never passes for want of one (slice
// 2b plan, section 4).
var errNoWaitSource = errors.New("ticket: no wait source is registered, so no_open_waits cannot run")

// evalTicketWith is what the evaluator needs of a ticket, its summary
// included.
func evalTicketWith(wsKey string, r *row, s *summary) workflow.Ticket {
	t := evalTicket(wsKey, r)
	t.Summary = s.texts()
	return t
}

func transitionHandler() core.Write[api.TicketTransitionIn, target, api.TicketTransitionOut] {
	return transitionWith(nil, true)
}

// transitionWith is ticket.transition's handler. settled, when not nil, is
// the mark settle_items reads in place of the ticket's settled-since as it
// stands: handoff.write's, read before its command settled items and wrote
// the hand-off, so the items it settled count as settled. related says a
// move into review, done or closed lists related_open; handoff.write's
// move does not, as its hand-off lists them for the command (R450).
func transitionWith(settled *int64, related bool) core.Write[api.TicketTransitionIn, target, api.TicketTransitionOut] {
	return core.Write[api.TicketTransitionIn, target, api.TicketTransitionOut]{
		// related_open's ranking, outside the lock (R448).
		Prepare: relatedMovePrepare,
		Load: func(c *core.Cmd, in *api.TicketTransitionIn) (*target, error) {
			if _, _, err := parsePlace(in.Body.Place); err != nil {
				return nil, err
			}
			t, err := loadTarget(c, in.Key)
			if err != nil {
				return nil, err
			}
			if t.openChildren, err = openChildren(c, t.sp, t.tk, in.Body.To); err != nil {
				return nil, err
			}
			if t.restoreTo, err = restoreTo(c.Ctx, c.Q, c.WS, &t.sp.Config, t.tk); err != nil {
				return nil, err
			}
			m, err := mover(c.Ctx, c.Q, c.Actor, c.WS)
			if err != nil {
				return nil, err
			}
			m.Passes = coordinatorPasses(c, &t.sp.Config)
			if t.sum, err = loadSummary(c.Ctx, c.Q, c.WS, t.tk.ID); err != nil {
				return nil, err
			}
			f, ef, err := facts(c.Ctx, c.Q, c.WS, &t.sp.Config, t.tk, t.sum)
			switch {
			case errors.Is(err, errNoWaitSource), errors.Is(err, errNoItemSource):
				t.noSource = true
			case errors.Is(err, errNoEntrySource) && !guardEntrySourceClosed.Off():
				// Refused at Apply, after authority and the version, so
				// the caller still learns those first (ruling R33).
				t.noSource = true
			case errors.Is(err, errNoEntrySource):
			case err != nil:
				return nil, err
			}
			t.ef = ef
			if t.writers, err = writersAmong(c, ef); err != nil {
				return nil, err
			}
			b := &in.Body
			if settlesItems(&t.sp.Config, t.tk.State, b.To) {
				var since int64
				if settled != nil {
					since = *settled
				} else if since, err = SettledSince(c.Ctx, c.Q, c.WS, t.tk.ID); err != nil {
					return nil, err
				}
				t.unsettled, t.unsettledN, err = Unsettled(c, t.tk.ID, since)
				switch {
				case errors.Is(err, errNoItemSource):
					t.noSource = true
				case err != nil:
					return nil, err
				}
				f.UnsettledItems = t.unsettledN
			}
			if src := Claims(); src != nil && c.Actor != nil && c.Actor.SessionID != "" {
				h, err := src.Live(c.Ctx, c.Q, c.WS, t.tk.ID)
				if err != nil {
					return nil, err
				}
				f.HoldsClaim = h != nil && h.Session == c.Actor.SessionID || arcApproval(&t.sp.Config, t.tk)
			}
			tk := evalTicketWith(c.WSKey, t.tk, t.sum)
			move := workflow.Move{To: b.To, Fields: b.Fields, Reason: b.Reason, ConfirmOpenWaits: b.ConfirmOpenWaits, ConfirmWIP: b.ConfirmWIP,
				ConfirmReview: b.ConfirmReview}
			if b.Summary != nil {
				// A summary edit made in the same command (slice 2a plan,
				// section 2): what it changes counts toward the move's
				// summary guards; an edit of nothing counts as none.
				t.sumCh = diffSummary(t.sum, &b.Summary.SummaryFields)
				if t.sumCh.changed() {
					move.Summary = t.sumCh.texts()
					f.EditsSummary = true
					t.sumProbs, err = CheckEvidence(c.Ctx, c.Q, c.WS, t.tk.ID, t.sumCh.next.StatusConfidence,
						t.sumCh.next.StatusEvidence, "summary.status_evidence", "summary.status_confidence")
					if err != nil {
						return nil, err
					}
				}
			}
			if t.refProbs, err = checkRefs(c, &t.sp.Config, t.tk.ID, b.Fields); err != nil {
				return nil, err
			}
			t.res = workflow.Evaluate(t.sp.Config, tk, move, m, f)
			if t.res.Open["items"]+t.res.Open[workflow.OpenItemsUnverified] > 0 {
				if lister, ok := Items().(ItemsBlocking); ok {
					unverified := t.res.Open[workflow.OpenItemsUnverified] > 0
					// Where the edge names no items, only those asked for stop it.
					var since int64
					if on, _ := t.res.Edge.Guards.NoOpen.ItemsRule(); !on {
						since = t.tk.StateEnteredSeq
					}
					if t.items, err = lister.Blocking(c.Ctx, c.Q, c.WS, t.tk.ID, since, unverified, maxBlockingItems); err != nil {
						return nil, err
					}
				}
			}
			if t.res.WIP != nil {
				if t.column, err = columnKeys(c, &t.sp.Config, t.res.WIP.State); err != nil {
					return nil, err
				}
			}
			if t.place, err = arcPlace(c, &t.sp.Config, t.tk, b, &t.res); err != nil {
				return nil, err
			}
			if t.asks, err = loadAsks(c, t, b); err != nil {
				return nil, err
			}
			if b.ConfirmOpenWaits {
				// The waits a confirmation passes are those the same move
				// without it is blocked by; the event records them.
				move.ConfirmOpenWaits = false
				t.confirmed = workflow.Evaluate(t.sp.Config, tk, move, m, f).Blocked
			}
			return t, nil
		},
		// Stage 7, before the version: the edge's human-only and
		// allowed_roles guards, human-only fields the move sets, and a
		// confirmation past open waits or a column's WIP limit, which only
		// a human in a web session gives.
		Authorize: func(c *core.Cmd, in *api.TicketTransitionIn, t *target) error {
			key, b := t.tk.key(c.WSKey), &in.Body
			if t.res.Edge != nil {
				// A human-only edge with allowed_roles needs both: a human
				// in a web session who holds one of the roles. An arc's
				// Shape this is an agent's too where agents_may_shape lets
				// it (agentShapes).
				// A coordinator makes it where the move's power is on
				// (coordinatorMoves).
				humanOnly := t.res.HumanOnly && !agentShapes(c.Actor, &t.sp.Config, t.tk, b.To)
				t.opened = humanOnly && coordinatorMoves(c, &t.sp.Config, t.tk, b.To)
				humanOnly = humanOnly && !t.opened
				// A coordinator's opened move out of a dropped arc goes only
				// to where it was dropped from; a person's goes anywhere.
				if p := restoreRefusal(c, t, b.To); t.opened && p != nil {
					return p
				}
				// Its opened approve or send back of its own work needs
				// own_work (coordinatorOwnWork).
				if t.opened {
					if err := coordinatorOwnWork(c, &t.sp.Config, t.tk, b.To); err != nil {
						return err
					}
				}
				if humanOnly && !guardFloorEdge.Off() {
					if err := c.RequireHumanOr(fmt.Sprintf("Moving %s to %s", key, t.sp.Config.StateLabel(b.To)), proposeWay(c, &t.sp.Config, t.tk, b, &t.res),
						t.res.AllowedRoles...); err != nil {
						return err
					}
				}
				if len(t.res.AllowedRoles) > 0 && !guardAllowedRoles.Off() {
					if err := c.RequireRole(t.res.AllowedRoles); err != nil && !coordinatorRoles(c, &t.sp.Config) {
						return err
					}
				}
				// An opened move keeps arcMove's refusal only where it
				// approves the arc (approvalForward).
				if err := arcMove(c, &t.sp.Config, t.tk, b.To, humanOnly); err != nil && (!t.opened || approvalForward(&t.sp.Config, t.tk, b.To)) {
					return err
				}
				// Asked only to weigh in on the approval: lean, and
				// whoever owes it makes the move (R406 part 4).
				if wi, ok := Waits().(ApprovalWeighIn); ok {
					p, err := wi.WeighInOnly(c, t.tk.ID, t.tk.State, b.To)
					if err != nil {
						return err
					}
					if p != nil {
						return c.Refuse(p)
					}
				}
			}
			if !guardFloorField.Off() {
				for _, name := range sortedKeys(b.Fields) {
					if humanOnlyField(&t.sp.Config, name) && !sameValue(t.tk.Fields[name], b.Fields[name]) && !coordinatorField(&t.sp.Config, t.tk, b.To, name, t.opened) {
						return c.RequireHuman(fmt.Sprintf("Setting fields.%s of %s", name, key))
					}
				}
			}
			// Each confirmation needs a person on the web, or a coordinator
			// with that guard's own power (BAT-D41).
			cfg := &t.sp.Config
			if b.ConfirmOpenWaits && !coordinatorConfirms(c, cfg, workflow.PowerPassWaits, len(t.confirmed) > 0) {
				return c.RequireHuman(fmt.Sprintf("Confirming %s's move past open waits", key))
			}
			if b.ConfirmWIP && !guardWIPConfirmFloor.Off() && !coordinatorConfirms(c, cfg, workflow.PowerPassWIP, t.res.ConfirmedWIP != nil) {
				return c.RequireHuman(fmt.Sprintf("Confirming %s's move past %s's WIP limit", key, t.sp.Config.StateLabel(b.To)))
			}
			if b.ConfirmReview && !coordinatorConfirms(c, cfg, workflow.PowerPassReview, t.res.SelfReviewed) {
				return c.RequireHuman(fmt.Sprintf("Confirming %s's move to %s without a review by someone else", key, t.sp.Config.StateLabel(b.To)))
			}
			return nil
		},
		// Stage 9: the ticket's version, then, for a move that carries a
		// summary edit, the summary's own (slice 2a plan, section 2).
		Version: func(c *core.Cmd, in *api.TicketTransitionIn, t *target) error {
			// An arc's approval needs no claim (R221), but is refused,
			// as the lease is, while no claim source is registered (R222).
			if !arcApproval(&t.sp.Config, t.tk) {
				if err := lease(c, t.tk, t.sp, WriteMove); err != nil {
					return err
				}
			} else if Claims() == nil {
				return errNoClaims
			}
			if err := checkVersion(c, in.Body.ExpectedVersion, t.tk); err != nil {
				return err
			}
			key := t.tk.key(c.WSKey)
			if err := checkMoveRedacted(c, in.Body.Fields, t.tk, key); err != nil {
				return err
			}
			if in.Body.Summary == nil {
				return nil
			}
			err := checkSummaryVersion(c, in.Body.Summary, "summary", t.tk, key, t.sum, t.sumCh)
			c.SetTarget(ObjectType, t.tk.ID, key)
			return err
		},
		// Stage 10: every broken rule at once, the top-level code the first
		// in the order transition_not_allowed, required_fields_missing,
		// summary_edit_required, handoff_required, blocked,
		// wip_limit_reached; a missing edge is reported alone.
		Rules: func(c *core.Cmd, in *api.TicketTransitionIn, t *target, v *core.Violations) {
			r := rules{ws: c.WSKey}
			transitionRules(c, in, t, &r)
			r.report(v)
		},
		Apply: func(c *core.Cmd, in *api.TicketTransitionIn, t *target) (*api.TicketTransitionOut, error) {
			if t.noSource {
				switch {
				case Waits() == nil:
					return nil, errNoWaitSource
				case Items() == nil:
					return nil, errNoItemSource
				}
				return nil, errNoEntrySource
			}
			r, b := t.tk, &in.Body
			key := r.key(c.WSKey)
			// The move's summary edit, in the same command (slice 2a plan,
			// section 2), recorded first: it describes the state being left,
			// so it never counts as an edit made since entering the next.
			// A handle it names that names no member warns (BAT-168).
			edited := t.sumCh.changed() && !guardTransitionSummary.Off()
			var warns []problem.Violation
			if edited {
				_, unknown, err := emitSummary(c, r, key, t.sum, t.sumCh, summaryPending(c.Actor, t.sp.category(r.State)))
				if err != nil {
					return nil, err
				}
				warns = underSummary(unknown)
			}
			next := r.Version + 1
			set, was := map[string]any{}, map[string]any{}
			for _, name := range sortedKeys(b.Fields) {
				to := b.Fields[name]
				if sameValue(r.Fields[name], to) {
					continue
				}
				set[name], was[name] = to, r.Fields[name]
				if to == nil {
					delete(t.fields, name)
				} else {
					t.fields[name] = to
				}
			}
			pl := transitionedPayload{Key: key, From: r.State, To: b.To, Reason: b.Reason, PendingGuards: nonNil(t.res.Pending), AsCoordinator: c.ActedForPeople()}
			if len(set) > 0 {
				pl.Fields, pl.Was = set, was
			}
			if b.ConfirmOpenWaits && len(t.confirmed) > 0 {
				pl.ConfirmedWaits = t.confirmed
			}
			if t.res.ConfirmedWIP != nil && !guardWIPConfirmRecorded.Off() {
				pl.ConfirmedWIP = t.res.ConfirmedWIP
			}
			// review_by_other (ruling 5): the move names the review it
			// passed on, or a person's confirmation past it.
			if kind := edgeReviewKind(t.res.Edge); kind != "" {
				pl.SelfReviewed = t.res.SelfReviewed
				if !pl.SelfReviewed {
					pl.Review = t.ef.Review
					if kind == workflow.ReviewBySession {
						pl.Review = t.ef.SessionReview
					}
				}
			}
			if rv := t.byReview; rv != nil {
				pl.Via, pl.Review, pl.Reviewer, pl.SettingVersion = ViaApproveByReview, rv.review, &rv.reviewer, rv.settingVer
			}
			// A release's move back drops the agent its own claim assigned
			// (R483).
			if t.unassign != nil {
				pl.Unassigned = []assignee{*t.unassign}
				if pl.Reason == "" {
					pl.Reason = unassignReason(t.unassign)
				}
			}
			sb, err := sendsBackReview(c, r.ID, r.State, b.To, t.sp.forType(r.Type))
			pl.SendsBack = sb
			if err != nil {
				return nil, err
			}
			seq, err := c.Emit(core.EventIn{Type: EventTransitioned, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: next,
				TicketIDs: []string{r.ID}, Payload: pl})
			if err != nil {
				return nil, err
			}
			fields, err := canon.Marshal(t.fields)
			if err != nil {
				return nil, fmt.Errorf("ticket fields: %w", err)
			}
			// A state change the summary does not reflect marks it, unless
			// the move edited it (design 7.1; ruling 4).
			unsummarised := `unsummarised_seq = CASE WHEN unsummarised_since IS NULL THEN ? ELSE unsummarised_seq END,
				unsummarised_since = COALESCE(unsummarised_since, ?)`
			uargs := []any{seq, c.Now}
			switch {
			case guardSummaryBehind.Off():
				unsummarised, uargs = "unsummarised_seq = unsummarised_seq", nil
			case edited:
				unsummarised, uargs = "unsummarised_seq = NULL, unsummarised_since = NULL", nil
			}
			args := append([]any{b.To, c.Now, seq, string(fields), seq, next, c.Now, c.Actor.ID, selfReviewedSeq(&pl, r.SelfReviewedSeq, seq)}, uargs...)
			args = append(args, c.WS, r.ID, r.Version)
			res, err := c.Q.ExecContext(c.Ctx, `UPDATE ticket SET state = ?, state_entered_at = ?, state_entered_seq = ?, fields = ?,
				updated_seq = ?, version = ?, updated_at = ?, updated_by = ?, self_reviewed_seq = ?, `+unsummarised+`
				WHERE workspace_id = ? AND id = ? AND version = ?`, args...)
			if err := oneRow(res, err, key); err != nil {
				return nil, err
			}
			if len(b.Fields) > 0 {
				if err := CopyText(c, TextTicket, r.ID, ""); err != nil {
					return nil, err
				}
			}
			if err := dropAssignee(c, r.ID, t.unassign); err != nil {
				return nil, err
			}
			// An arc's plan sent back tells the holders of the work under
			// it to finish their step and hand off (R245), as a pause does.
			if err := sentBack(c, &t.sp.Config, r, r.State, b.To, next); err != nil {
				return nil, err
			}
			// An approval's place or a reopen's, in the same command
			// (arcs plan, section 2), its focus.changed next to the move.
			if t.place != nil && t.place.Write != nil {
				if err := t.place.Write(c); err != nil {
					return nil, err
				}
			}
			// The move's effects on waits and items, in the same command
			// (slice 2c plan, section 2): the approval wait of a state that
			// awaits a human closes with the move out of it and opens with
			// the move in; a move into a done or closed state cancels the
			// ticket's open waits, each recorded as wait.cancelled ("ticket
			// closed"), so a closed ticket waits on nothing (I17), a
			// decision losing its last wait so becoming moot (appendix A5,
			// A6), satisfies the ticket waits on it and drops its open
			// items (F1); a reopen reopens those waits and restores those
			// items.
			cat := t.sp.category(b.To)
			ref := &Ref{ID: r.ID, Key: key, State: b.To, Category: cat, WS: c.WS, Version: next, StateEnteredSeq: seq, LeftSeq: r.StateEnteredSeq}
			if t.byReview != nil {
				ref.ByReview = t.byReview.review
			}
			if err := moved(c, &t.sp.Config, ref, r.State, b.To, t.res.HumanOnly); err != nil {
				return nil, err
			}
			// What its approver still wants of it, items from now on: after
			// the move, so the acknowledgement lists them (BAT-187).
			if t.asks != nil && t.asks.add != nil {
				if err := t.asks.add(c); err != nil {
					return nil, err
				}
			}
			// The move out of duplicate into an open state is the unmerge
			// (find-step plan, section 5): the merger returns what the
			// merge moved. transitionRules refuses any other (R437).
			if r.State == workflow.DuplicateState && b.To != r.State && !closedCategory(cat) {
				m := MergerHook()
				if m == nil {
					return nil, errNoMerger
				}
				if err := m.Unmerge(c, ref, b.Reason); err != nil {
					return nil, err
				}
			}
			out := &api.TicketTransitionOut{Ticket: api.TicketRef{Key: key, Version: next}, EventSeq: seq}
			if err := effects(c, out, r.ID, seq); err != nil {
				return nil, err
			}
			if b.Summary != nil {
				v := t.sum.Version
				if edited {
					v++
				}
				out.Summary = &api.SummaryRef{Version: v}
			}
			out.PendingGuards = fitPending(out, t.res.Pending)
			// A move into an approving state is approved, in this command,
			// by a qualifying review already written (BAT-249).
			if t.byReview == nil {
				if st, ok := t.sp.forType(r.Type).StateByName(b.To); ok && st.OpensApproval() {
					approves, rv, err := approveByReview(c, key)
					if err != nil {
						return nil, err
					}
					if approves == "now" {
						out.Ticket.Version++
						r := rv.reviewer
						out.ApprovedByReview = &api.ReviewApproval{Review: rv.review, Reviewer: api.ApprovalReviewer{Handle: r.Handle, Kind: r.Kind, Session: r.Session}}
					}
				}
			}
			// The members a review now waits on hear of the move (BAT-240).
			if err := addressReview(c, t.sp, r.Type, r.ID, b.To, seq); err != nil {
				return nil, err
			}
			// After the fit: warnings are sent outside the budget. An arc's
			// move into plan review warns on its plan (R408).
			if r.Type == t.sp.forType("").ArcType() && IntoPlanReview(t.sp.forType(r.Type), b.To) {
				plan, err := PlanWarnings(c.Ctx, c.Q, c.WS, c.WSKey, &Ref{ID: r.ID, Key: key, Type: r.Type})
				if err != nil {
					return nil, err
				}
				if err := AgentWarned(c, plan, "plan", r.ID, r.ID); err != nil {
					return nil, err
				}
				warns = append(warns, plan...)
			}
			if t.place != nil && t.place.Warning != nil {
				warns = append(warns, *t.place.Warning)
			}
			// A reopen opens the waits on it again, and an unmerge returns
			// what the merge moved: either may have tickets wait on each
			// other for ever (BAT-287).
			if closedCategory(t.sp.category(r.State)) && !closedCategory(cat) {
				loops, err := LoopWarnings(c, ref)
				if err != nil {
					return nil, err
				}
				warns = append(warns, loops...)
			}
			// A look was chosen and nothing shows how it came out (R216). A
			// project's result is its tickets', which are asked themselves.
			if !t.sp.Config.OffBoard(r.Type) {
				unseen, err := resultPictureWarning(c.Ctx, c.Q, c.Actor, c.WS, c.WSKey, r.ID, key, t.sp.category(r.State), cat)
				if err != nil {
					return nil, err
				}
				if unseen != nil {
					warns = append(warns, *unseen)
				}
			}
			// A move into review, done or closed lists the open tickets
			// the work may also resolve (find-step plan, section 6).
			if related && relatedMove(t.sp.category(r.State), cat) {
				rel, err := Evidence(c, ref, api.SignalSource{Kind: api.SignalFromMove, ID: r.ID})
				if err != nil {
					return nil, err
				}
				out.RelatedOpen = rel
			}
			out.Warnings = warns
			return out, nil
		},
	}
}

// errNoMerger answers the unmerge when no merger is registered: refused,
// never passed (R33).
var errNoMerger = errors.New("ticket: no merger is registered, so the move out of duplicate cannot return what the merge moved")

// MergeMove is ticket.mark_duplicate's closing move (find-step plan,
// section 5, step 9): dup into the duplicate state, recorded as
// ticket.transitioned with the merge's reason, in the merge's command
// after its steps 0 to 8, so the close hook finds no wait or question open
// and ends only the claim (R414). The merge checked the lease and the
// version at its own stage 9; no edge leads into duplicate, so no edge's
// guards apply. It returns the move's ref, LeftSeq the state it left.
func MergeMove(c *core.Cmd, dup *Ref, reason string) (*Ref, error) {
	t, err := loadTarget(c, dup.Key)
	if err != nil {
		return nil, err
	}
	r, to := t.tk, workflow.DuplicateState
	key, next := r.key(c.WSKey), r.Version+1
	pl := transitionedPayload{Key: key, From: r.State, To: to, Reason: reason, PendingGuards: nonNil(nil)}
	seq, err := c.Emit(core.EventIn{Type: EventTransitioned, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: next,
		TicketIDs: []string{r.ID}, Payload: pl})
	if err != nil {
		return nil, err
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE ticket SET state = ?, state_entered_at = ?, state_entered_seq = ?, updated_seq = ?, version = ?,
		updated_at = ?, updated_by = ?, unsummarised_seq = CASE WHEN unsummarised_since IS NULL THEN ? ELSE unsummarised_seq END,
		unsummarised_since = COALESCE(unsummarised_since, ?) WHERE workspace_id = ? AND id = ? AND version = ?`,
		to, c.Now, seq, seq, next, c.Now, c.Actor.ID, seq, c.Now, c.WS, r.ID, r.Version)
	if err := oneRow(res, err, key); err != nil {
		return nil, err
	}
	ref := &Ref{ID: r.ID, Key: key, Type: r.Type, State: to, Category: t.sp.category(to), WS: c.WS, Version: next, StateEnteredSeq: seq,
		LeftSeq: r.StateEnteredSeq}
	if err := moved(c, &t.sp.Config, ref, r.State, to, false); err != nil {
		return nil, err
	}
	return ref, nil
}

// movedMomentAgo is how recently, in milliseconds, a ticket entered the
// state a refused move names for the refusal to say someone moved it there
// a moment ago: five minutes.
const movedMomentAgo = 5 * 60 * 1000

// enteredByMove reports whether the event that put a ticket in its state,
// at seq, was a move, not the ticket's creation. A failed read says no:
// the refusal then says the ticket is there already.
func enteredByMove(c *core.Cmd, seq int64) bool {
	var typ string
	err := c.Q.QueryRowContext(c.Ctx, "SELECT type FROM event WHERE workspace_id = ? AND seq = ?", c.WS, seq).Scan(&typ)
	return err == nil && typ == EventTransitioned
}

// transitionRules turns the evaluator's verdict and the fields' own checks
// into the refusals of stage 10.
func transitionRules(c *core.Cmd, in *api.TicketTransitionIn, t *target, r *rules) {
	key, b, res := t.tk.key(c.WSKey), &in.Body, t.res
	// Only ticket.mark_duplicate's merge enters duplicate (find-step plan,
	// section 2), whatever edges a config draws into it: a plain move
	// would close the ticket's questions, cancel its waits and satisfy the
	// waits on it, none of which the merge does.
	if b.To == workflow.DuplicateState && t.tk.State != b.To && !guardUseMarkDuplicate.Off() {
		if _, ok := t.sp.Config.StateByName(b.To); ok {
			p := problem.New(problem.CodeUseMarkDuplicate, fmt.Sprintf("%s moves into %s only by a merge into the ticket it duplicates.", key, t.sp.Config.StateLabel(b.To)),
				fmt.Sprintf("Merge it with ticket.mark_duplicate (POST /v1/tickets/%s/duplicate), naming that ticket in of.", key))
			p.FixCall = &problem.FixCall{Method: http.MethodPost, Path: "/v1/tickets/" + key + "/duplicate",
				Body: map[string]any{"expected_version": t.tk.Version, "of": "…", "reason": "…"}}
			r.add(p)
			return
		}
	}
	// The move out of duplicate is the unmerge, into an open state only
	// (R437), whatever edges a config draws from it: a move into a done or
	// closed state would leave what the merge moved on the other ticket.
	if t.tk.State == workflow.DuplicateState && b.To != t.tk.State && closedCategory(t.sp.category(b.To)) {
		r.add(problem.New(problem.CodeTransitionNotAllowed,
			fmt.Sprintf("%s leaves %s only by an unmerge, a move into an open state; %s is a %s state.", key, t.sp.Config.StateLabel(t.tk.State), t.sp.Config.StateLabel(b.To), t.sp.category(b.To)),
			fmt.Sprintf("Unmerge %s with a move to ready and a reason, then move it on from there.", key)))
		return
	}
	if res.Edge == nil || res.Code == problem.CodeTransitionNotAllowed {
		allowed := res.Allowed
		if allowed == nil {
			allowed = []workflow.Target{}
		}
		cfg := &t.sp.Config
		detail := fmt.Sprintf("%s cannot move from %s to %s.", key, cfg.StateLabel(t.tk.State), cfg.StateLabel(b.To))
		for _, x := range res.Violations {
			if x.Code == problem.CodeTransitionNotAllowed && x.Detail != "" {
				detail = strings.TrimSuffix(x.Detail, ".") + "."
			}
		}
		// A move to where the ticket went a moment ago: someone else's
		// move, or this caller's from another tab, landed first (BAT-128).
		// A ticket created in its state was moved there by no one.
		moved := t.tk.State == b.To && c.Now-t.tk.StateEnteredAt <= movedMomentAgo && enteredByMove(c, t.tk.StateEnteredSeq)
		if moved {
			detail = fmt.Sprintf("Someone moved %s to %s a moment ago, so it is there already.", key, cfg.StateLabel(b.To))
		}
		p := problem.TransitionNotAllowed(detail, t.tk.State, b.To, allowed)
		p.Fix = fmt.Sprintf("Move %s to one of the allowed states.", key)
		// Nothing is left to move (BAT-153): no other state is offered.
		if moved {
			p.Fix = fmt.Sprintf("Nothing to move: ticket.get (GET /v1/tickets/%s) reads %s as it is now.", key, key)
		}
		r.add(p)
		r.moves = fmt.Sprintf("ticket.get (GET /v1/tickets/%s) lists every one in next_transitions.", key)
		return
	}
	// An arc's open children are reported alone: the move waits on them,
	// whatever else it lacks.
	if len(t.openChildren) > 0 {
		r.add(childrenOpenRefusal(c.WSKey, key, t.sp.Config.StateLabel(b.To), t.openChildren))
		return
	}
	var missing, blocked []problem.Violation
	var needEdit, needHandoff, wip *problem.Violation
	for i, x := range res.Violations {
		switch x.Code {
		case problem.CodeRequiredFieldsMissing:
			missing = append(missing, x)
		case problem.CodeBlocked:
			blocked = append(blocked, x)
		case problem.CodeSummaryEditRequired:
			needEdit = &res.Violations[i]
		case problem.CodeHandoffRequired:
			needHandoff = &res.Violations[i]
		case problem.CodeWIPLimitReached:
			wip = &res.Violations[i]
		case problem.CodeItemsUnsettled:
			r.add(unsettledRefusal(c, key, x, t.unsettled, t.unsettledN))
		case problem.CodeClaimRequired:
			if openedUnclaimed(t) {
				continue
			}
			// claim.take claims the ticket; with move_to it makes this move
			// in the same command.
			p := problem.New(problem.CodeClaimRequired, x.Detail, "Claim the ticket with claim.take, with move_to to make this move in the same command.")
			p.Field = x.Field
			p.FixCall = &problem.FixCall{Method: http.MethodPost, Path: "/v1/tickets/" + key + "/claim", Body: map[string]any{}}
			r.add(p)
		case problem.CodeReviewRequired:
			// Another actor reviews with review.submit; a person in a web
			// session may move past it, on the record (ruling 5).
			p := problem.New(problem.CodeReviewRequired, x.Detail, reviewFix(c.Actor, res.Edge, ""))
			p.Field = x.Field
			who := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Credential: core.CredWebSession, Access: []string{"admin", "member"}})
			p.WhoCan = &who
			r.add(p)
		default:
			r.add(problem.New(x.Code, x.Detail, ""))
		}
	}
	moveCall := func(body any) *problem.FixCall {
		return &problem.FixCall{Method: http.MethodPost, Path: "/v1/tickets/" + key + "/transition", Body: body}
	}
	if len(missing) > 0 {
		// A required_one_of's fields (R208): the refusal names the sets,
		// its fix shows each form, and its fix_call fills the nearest set.
		plain, oneOf := workflow.SplitOneOf(missing)
		fill := append(append([]problem.Violation(nil), plain...), workflow.NearestOneOf(res.OneOf, missing, oneOf)...)
		full, small := transitionFix(key, t.tk.Version, t.sum.Version, b, &t.sp.Config, fill, needEdit != nil)
		p := problem.RequiredFieldsMissing(fmt.Sprintf("Moving %s to %s needs %s.", key, t.sp.Config.StateLabel(b.To), needsWords(plain, oneOf, res.OneOf)), missing, moveCall(full))
		p.Fix = "Resend once with " + resendWords(&t.sp.Config, plain, missing, oneOf, res.OneOf) + "."
		for _, x := range missing {
			if workflow.IsSummaryField(x.Field) {
				// Any writer fills a summary field, the caller included
				// (slice 2a plan, section 4).
				who := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Access: []string{"admin", "member", "agent"}})
				p.WhoCan = &who
				break
			}
		}
		r.add(p)
		r.small = small
		r.rest = fmt.Sprintf("ticket.get (GET /v1/tickets/%s) names them all, as the needs of %s in next_transitions.", key, b.To)
		if len(oneOf) > 0 {
			r.rest = fmt.Sprintf("ticket.get (GET /v1/tickets/%s) names them all, as the needs and needs_one_of of %s in next_transitions.", key, b.To)
		}
	}
	// An agent leaving a state whose edge requires a summary edit, or a
	// hand-off (rulings 2 and 3): humans in a web session are not bound.
	human := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Credential: core.CredWebSession, Access: []string{"admin", "member"}})
	if needEdit != nil {
		full, _ := transitionFix(key, t.tk.Version, t.sum.Version, b, &t.sp.Config, nil, true)
		detail := needEdit.Detail
		if b.Summary != nil {
			// An edit of nothing counts as none: say so, since one was sent (BAT-110).
			detail = fmt.Sprintf("The summary edit sent with the move repeats the current text, so it counts as none. Leaving %s for %s needs an edit that changes the text since %s entered %s.",
				t.sp.Config.StateLabel(t.tk.State), t.sp.Config.StateLabel(b.To), key, t.sp.Config.StateLabel(t.tk.State))
		}
		p := problem.New(problem.CodeSummaryEditRequired, detail,
			"Resend the move with a summary edit that changes what the summary says of where the work stands: summary, with the summary's expected_version.")
		p.Field, p.FixCall, p.WhoCan = "summary", moveCall(full), &human
		r.add(p)
	}
	if needHandoff != nil {
		p := problem.New(problem.CodeHandoffRequired, needHandoff.Detail,
			"Write a hand-off and make the move in one call: handoff.write, with stopped_at and the move as transition.")
		p.Field, p.WhoCan = "handoff", &human
		// handoff.write (slice 2d plan, section 2): the hand-off, the
		// summary edit the move asks for, and the move itself.
		full, _ := transitionFix(key, t.tk.Version, t.sum.Version, b, &t.sp.Config, nil, needEdit != nil)
		move := map[string]any{"expected_version": t.tk.Version, "to": b.To}
		for _, name := range []string{"fields", "reason"} {
			if x, ok := full[name]; ok {
				move[name] = x
			}
		}
		body := map[string]any{"idempotency_key": fmt.Sprintf("%s:handoff:%d", key, t.tk.StateEnteredSeq), "stopped_at": "…", "transition": move}
		if s, ok := full["summary"]; ok {
			body["summary"] = s
		}
		p.FixCall = &problem.FixCall{Method: http.MethodPost, Path: "/v1/tickets/" + key + "/handoff", Body: body}
		r.add(p)
	}
	if len(res.Blocked) > 0 {
		to := t.sp.Config.StateLabel(b.To)
		detail := fmt.Sprintf("%s has %s that stop the move to %s.", key, countText(len(res.Blocked), "open wait", "open waits"), to)
		if len(res.Blocked) == 1 {
			detail = fmt.Sprintf("%s has 1 open wait that stops the move to %s.", key, to)
		}
		p := problem.Blocked(detail, res.Blocked)
		for _, x := range blocked {
			if x.Field == "waits" {
				p.Violations = append(p.Violations, x)
			}
		}
		r.add(p)
	}
	for _, x := range blocked {
		if x.Field == "no_open" {
			r.add(openBlocked(c, key, x, t))
		}
	}
	if wip != nil && res.WIP != nil {
		fix := fmt.Sprintf("Move a ticket out of %s first, or raise its WIP limit (config.change); a human in a web session may move past it, on the record, with confirm_wip.", t.sp.Config.StateLabel(res.WIP.State))
		// The column's tickets past those listed are counted (R245): its
		// count leaves paused work out, as columnKeys does.
		rest := res.WIP.Count - len(t.column)
		if rest > 0 {
			fix += fmt.Sprintf(" tickets lists %d of the %d; ticket.list (GET /v1/workspaces/%s/tickets?state=%s) lists them all.",
				len(t.column), res.WIP.Count, c.WSKey, url.QueryEscape(res.WIP.State))
		}
		p := problem.New(problem.CodeWIPLimitReached, wip.Detail, fix)
		p.WhoCan = &human
		p.Field = "wip"
		p = p.With("wip", res.WIP).With("tickets", t.column)
		if rest > 0 {
			p = p.With("omitted", map[string]int{"tickets": rest})
		}
		r.add(p)
	}
	// The fields the move sets must be defined and fit their types; a
	// summary edit's evidence must name this ticket's entries.
	r.add(checkFields(&t.sp.Config, t.tk.Type, false, b.Fields)...)
	r.add(picturesOnMove(key, b.Fields), fromItemOnMove(key, b.Fields))
	r.add(t.refProbs...)
	r.add(checkImmutable(t.tpl, t.tk.Fields, b.Fields)...)
	r.add(t.sumProbs...)
	if t.asks != nil {
		r.add(t.asks.probs...)
	}
	// A place the focus refuses refuses the approval: the arc stays,
	// and so does the focus (arcs plan, section 2).
	if t.place != nil && t.place.Refusal != nil {
		if !guardApprovePlaceAtomic.Off() {
			r.add(t.place.Refusal)
		} else {
			t.place = nil
		}
	}
}

// columnKeys lists the keys of the first tickets in a state, by number, at
// most maxColumnKeys: a wip_limit_reached refusal names them. Paused
// tickets are left out, as the column's WIP count leaves them (R245); the
// read stops at maxColumnKeys rows past the paused ones in the state.
func columnKeys(c *core.Cmd, cfg *workflow.Config, state string) ([]string, error) {
	var held map[string]string
	limit := maxColumnKeys
	if !guardPausedOutOfWIP.Off() {
		pw, err := pausedWork(c.Ctx, c.Q, c.WS, cfg)
		if err != nil {
			return nil, err
		}
		held, limit = pw.by, maxColumnKeys+pw.in[state]
	}
	// No document is listed, as the column's count leaves documents out
	// (R327).
	notDoc := cfg.DesignType()
	if guardStatesLeaveDocs.Off() {
		notDoc = ""
	}
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT id, number FROM ticket WHERE workspace_id = ? AND state = ? AND type <> ? ORDER BY number LIMIT ?",
		c.WS, state, notDoc, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for len(out) < maxColumnKeys && rows.Next() {
		var id string
		var n int64
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		if _, ok := held[id]; ok {
			continue
		}
		out = append(out, fmt.Sprintf("%s-%d", c.WSKey, n))
	}
	return out, rows.Err()
}

// openRef is an open finding or question a blocked refusal names (slice 2a
// plan, section 4): its id, a finding's number and severity, a question's
// addressee, and its author.
type openRef struct {
	ID        string `json:"id"`
	Number    string `json:"number,omitempty"`
	Severity  string `json:"severity,omitempty"`
	Addressee string `json:"addressee,omitempty"`
	Author    string `json:"author"`
}

// openBlocked is the 409 blocked of an edge's no_open guard: the open
// findings of the severities it names and the open questions, those that
// fit listed and the rest counted under omitted, the fix naming entry.list,
// and who_can naming who may close them: any writer resolves a finding,
// its author, a human or a granted role declines it; a question's
// addressee answers it, its asker withdraws it.
func openBlocked(c *core.Cmd, key string, x problem.Violation, t *target) *problem.Problem {
	var findings, questions []openRef
	names := []string{}
	add := func(h string) {
		// Only someone who can still write closes what is open: a viewer
		// or a disabled actor is not named (the review of slice 2a).
		if h != "" && !contains(names, h) && (t.writers[h] || guardBlockedNamesWriters.Off()) {
			names = append(names, h)
		}
	}
	var roles []string
	nf := t.res.Edge.Guards.NoOpen
	sevs := []string{}
	if nf != nil {
		sevs = nf.Findings
	}
	for _, f := range t.ef.Findings {
		if contains(sevs, f.Severity) && t.res.Open["findings."+f.Severity] > 0 {
			findings = append(findings, openRef{ID: f.ID, Number: f.Number, Severity: f.Severity, Author: f.Author})
			add(f.Author)
		}
	}
	var items []BlockingItem
	if t.res.Open["items"]+t.res.Open[workflow.OpenItemsUnverified] > 0 {
		items = t.items
		// An item's owner ticks it (a holder of its role, for a role's),
		// or a human.
		for _, it := range items {
			if label, ok := strings.CutPrefix(it.Owner, "role:"); ok {
				roles = append(roles, label)
			} else if it.Owner != "" && !contains(names, it.Owner) {
				names = append(names, it.Owner)
			}
		}
	}
	if t.res.Open["questions"] > 0 {
		for _, q := range t.ef.Questions {
			questions = append(questions, openRef{ID: q.ID, Addressee: q.Addressee, Author: q.Author})
			switch {
			case strings.HasPrefix(q.Addressee, "role:"):
				roles = append(roles, strings.TrimPrefix(q.Addressee, "role:"))
			case q.Addressee != "" && q.Addressee != "any_human":
				add(q.Addressee)
			}
			add(q.Author)
		}
	}
	if len(findings) > 0 && t.sp.Config.Grants != nil {
		roles = append(roles, t.sp.Config.Grants.FindingDecline...)
	}
	fix := "Close what is still open, then resend; nothing was changed."
	switch {
	case len(findings) > 0 && len(questions) > 0:
		fix = fmt.Sprintf("Resolve or decline each finding and answer or withdraw each question, then resend; nothing was changed. "+
			"entry.list (GET /v1/tickets/%s/entries?type=finding&state=open, and ?type=question&state=open) lists them all.", key)
	case len(findings) > 0:
		fix = fmt.Sprintf("Resolve each finding (any writer) or decline it (its author, a human or a granted role), then resend; nothing was changed. "+
			"entry.list (GET /v1/tickets/%s/entries?type=finding&state=open) lists them all.", key)
	case len(questions) > 0:
		fix = fmt.Sprintf("Have each question answered by its addressee, or withdrawn by its asker, then resend; nothing was changed. "+
			"entry.list (GET /v1/tickets/%s/entries?type=question&state=open) lists them all.", key)
	case len(items) > 0:
		fix = fmt.Sprintf("Have each item ticked done, with evidence where it is done without, by its owner or a human, or dropped with a reason, then resend; nothing was changed. "+
			"item.list (GET /v1/tickets/%s/items?state=all) lists them all.", key)
	}
	p := problem.New(problem.CodeBlocked, x.Detail, fix)
	p.Violations = []problem.Violation{x}
	if len(names) > core.MaxWhoCan {
		names = names[:core.MaxWhoCan]
	}
	p.WhoCan = &problem.WhoCan{Access: []string{"admin", "member", "agent"}, Roles: uniq(roles), Actors: names}
	p = p.With("open", t.res.Open)
	if len(findings) > 0 {
		p = p.With("findings", findings)
	}
	if len(questions) > 0 {
		p = p.With("questions", questions)
	}
	if len(items) > 0 {
		p = p.With("items", items)
	}
	return p
}

// maxBlockingItems is how many items a blocked refusal names; the rest
// are counted under open.
const maxBlockingItems = 5

// writersAmong reads which of the people the open findings and questions
// name (their authors, and the questions' handle addressees) can still
// write in the workspace: members who are not viewers, not disabled.
func writersAmong(c *core.Cmd, ef EntryFacts) (map[string]bool, error) {
	var handles []string
	for _, f := range ef.Findings {
		handles = append(handles, f.Author)
	}
	for _, q := range ef.Questions {
		handles = append(handles, q.Author)
		if q.Addressee != "" && q.Addressee != "any_human" && !strings.HasPrefix(q.Addressee, "role:") {
			handles = append(handles, q.Addressee)
		}
	}
	handles = uniq(handles)
	out := map[string]bool{}
	if len(handles) == 0 {
		return out, nil
	}
	args := []any{c.WS}
	for _, h := range handles {
		args = append(args, h)
	}
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT p.handle FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id = ? AND m.access <> 'viewer' AND p.disabled_at IS NULL AND p.handle IN (`+placeholders(len(handles))+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		out[h] = true
	}
	return out, rows.Err()
}

func uniq(list []string) []string {
	var out []string
	for _, s := range list {
		if !contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// transitionFix returns the corrected request for a move that misses
// required fields, summary fields or a reason, or a summary edit an agent
// owes: full is the caller's body with a placeholder for each; small keeps
// only the move itself (expected_version, to), its idempotency key and
// confirmation, and the placeholders, the reason's included, for a refusal
// that would be over its budget with the caller's whole body echoed. A
// summary placeholder carries the summary's own expected_version.
func transitionFix(key string, version, sumVersion int64, b *api.TicketTransitionBody, cfg *workflow.Config, missing []problem.Violation, edit bool) (full, small map[string]any) {
	full = bodyMap(b)
	full["expected_version"] = version
	small = map[string]any{"expected_version": version, "to": b.To}
	if b.IdempotencyKey != "" {
		small["idempotency_key"] = b.IdempotencyKey
	}
	if b.ConfirmOpenWaits {
		small["confirm_open_waits"] = true
	}
	if b.ConfirmWIP {
		small["confirm_wip"] = true
	}
	if b.ConfirmReview {
		small["confirm_review"] = true
	}
	fields, _ := full["fields"].(map[string]any)
	if fields == nil {
		fields = map[string]any{}
	}
	sum, _ := full["summary"].(map[string]any)
	if sum == nil {
		sum = map[string]any{}
	}
	smallFields, smallSum := map[string]any{}, map[string]any{}
	for _, x := range missing {
		switch {
		case x.Field == "reason":
			full["reason"], small["reason"] = "…", "…"
		case workflow.IsSummaryField(x.Field):
			name := strings.TrimPrefix(x.Field, workflow.SummaryPrefix)
			sum[name], smallSum[name] = summaryPlaceholder(x.Field), summaryPlaceholder(x.Field)
		case strings.HasPrefix(x.Field, "fields."):
			name := strings.TrimPrefix(x.Field, "fields.")
			fields[name] = placeholder(cfg.Fields[name])
			smallFields[name] = fields[name]
		}
	}
	if edit && len(smallSum) == 0 {
		if _, ok := sum["status"]; !ok {
			sum["status"] = "…"
		}
		smallSum["status"] = sum["status"]
	}
	if len(fields) > 0 {
		full["fields"] = fields
	}
	if len(smallFields) > 0 {
		small["fields"] = smallFields
	}
	if len(sum) > 0 {
		sum["expected_version"] = sumVersion
		full["summary"] = sum
	}
	if len(smallSum) > 0 {
		smallSum["expected_version"] = sumVersion
		small["summary"] = smallSum
	}
	return full, small
}

// needsWords says what a move misses, naming a required_one_of's sets in
// words (R208): "merged_revision, or result_ref", "1 field; and a, or b".
func needsWords(plain, oneOf []problem.Violation, sets [][]string) string {
	words := ""
	if len(plain) > 0 || len(oneOf) == 0 {
		words = needsText(plain)
	}
	return withSets(words, oneOf, sets)
}

// withSets adds a required_one_of's sets in words to what a refusal says of
// the plain fields it misses (R208): "1 field; and a, or b", or the sets
// alone when it says nothing of them. needsWords and item.make_tickets's
// one refusal both word a first state's needs with it.
func withSets(plain string, oneOf []problem.Violation, sets [][]string) string {
	switch {
	case len(oneOf) == 0:
		return plain
	case plain == "":
		return workflow.OneOfText(sets)
	}
	return plain + "; and " + workflow.OneOfText(sets)
}

// resendWords names what the resend adds, showing each form of a
// required_one_of: `"fields": {"merged_revision": "…"}, or "fields":
// {"result_ref": "…"}`.
func resendWords(cfg *workflow.Config, plain, missing, oneOf []problem.Violation, sets [][]string) string {
	switch {
	case len(oneOf) == 0:
		return resendText(plain)
	case len(plain) == 0:
		return workflow.OneOfForms(*cfg, sets, missing)
	}
	return resendText(plain) + "; and " + workflow.OneOfForms(*cfg, sets, missing)
}

// needsText says what a move misses: "2 fields", "a reason", "1 field and a
// reason".
func needsText(missing []problem.Violation) string {
	fields, reason := 0, false
	for _, x := range missing {
		if x.Field == "reason" {
			reason = true
		} else {
			fields++
		}
	}
	switch {
	case fields == 0:
		return "a reason"
	case !reason:
		return countText(fields, "field", "fields")
	}
	return countText(fields, "field", "fields") + " and a reason"
}

// resendText names what the resend adds: "the field listed", "both fields",
// "all 3 fields", "the reason", "the 2 fields and the reason".
func resendText(missing []problem.Violation) string {
	fields, reason := 0, false
	for _, x := range missing {
		if x.Field == "reason" {
			reason = true
		} else {
			fields++
		}
	}
	var f string
	switch fields {
	case 0:
	case 1:
		f = "the field listed"
	case 2:
		f = "both fields"
	default:
		f = fmt.Sprintf("all %d fields", fields)
	}
	switch {
	case f == "":
		return "a reason"
	case reason:
		return f + " and a reason"
	}
	return f
}

// AckBudget is a write acknowledgement's budget (appendix C2).
const AckBudget = 200

// fitPending keeps the pending guards an acknowledgement can carry within
// AckBudget bytes; the event records every one. When some are left out,
// the last entry says how many: "+3 more".
func fitPending(out *api.TicketTransitionOut, pending []string) []string {
	if len(pending) == 0 {
		return nil
	}
	size := func(list []string) int {
		o := *out
		o.PendingGuards = list
		return encodedLen(o)
	}
	if guardAckFit.Off() || size(pending) <= AckBudget {
		return pending
	}
	for n := len(pending) - 1; n >= 0; n-- {
		list := append(append([]string(nil), pending[:n]...), fmt.Sprintf("+%d more", len(pending)-n))
		if size(list) <= AckBudget {
			return list
		}
	}
	return nil
}

// compactRow is a ticket's compact form, a version conflict's current.
func compactRow(wsKey string, r *row) api.TicketRow {
	return listRow(wsKey, r)
}

// eventActor decodes an event's actor JSON into the API's actor.
func eventActor(actorJSON string, compact bool) api.Actor {
	var a api.Actor
	_ = json.Unmarshal([]byte(actorJSON), &a)
	if compact {
		a = api.Actor{Handle: a.Handle, Kind: a.Kind, Credential: a.Credential, Role: a.Role, HostLabel: a.HostLabel,
			HostLabelReported: a.HostLabelReported, Session: a.Session}
	}
	return a
}

// moved tells the waits, items and questions of a move or a create, in its
// command, after the ticket's row changed: the wait source's Moved first
// (the approval wait, the ticket waits on it), then, into a done or closed
// state, the ticket's own waits cancelled, its open items dropped and its
// open questions closed, and out of one, its dropped items restored and
// its closed questions opened again. from is "" for a create.
func moved(c *core.Cmd, cfg *workflow.Config, ref *Ref, from, to string, humanOnly bool) error {
	src := Waits()
	if src == nil {
		return errNoWaitSource
	}
	items := Items()
	if items == nil {
		return errNoItemSource
	}
	var fs, ts workflow.State
	if from != "" {
		fs, _ = cfg.StateByName(from)
	}
	ts, _ = cfg.StateByName(to)
	if err := src.Moved(c, ref, fs, ts, humanOnly); err != nil {
		return err
	}
	closed := func(s workflow.State) bool {
		return s.Name != "" && (s.Category == workflow.CategoryDone || s.Category == workflow.CategoryClosed)
	}
	// The open questions close with the ticket and reopen with it, the
	// waits on them with them, so they close before the ticket's own waits
	// are cancelled; this package's tests run with no entry source.
	questions, _ := Entries().(QuestionsClosing)
	switch {
	case closed(ts) && !closed(fs):
		if questions != nil {
			if err := questions.CloseQuestions(c, ref, false); err != nil {
				return err
			}
		}
		if err := src.CloseTicket(c, ref); err != nil {
			return err
		}
		claims := Claims()
		if claims == nil {
			return errNoClaimSource
		}
		if err := claims.EndOnClose(c, ref); err != nil {
			return err
		}
		if err := items.CloseItems(c, ref, false); err != nil {
			return err
		}
	case closed(fs) && !closed(ts):
		if err := items.CloseItems(c, ref, true); err != nil {
			return err
		}
		if questions != nil {
			return questions.CloseQuestions(c, ref, true)
		}
	case c.Actor.Kind == core.KindHuman && fs.Category == workflow.CategoryActive && ts.Category != workflow.CategoryActive:
		e, ok := Claims().(ClaimMoveEnder)
		if !ok {
			return errNoClaimSource
		}
		return e.EndOnMove(c, ref, ts.Name)
	}
	return nil
}

// errNoItemSource answers a move when no item source is registered: an
// internal error, so no_open items never passes for want of one, and a
// close never leaves items open.
var errNoItemSource = errors.New("ticket: no item source is registered, so no_open items and a close's items cannot run")

// errNoClaimSource answers a move into done or closed when no claim source
// is registered, so a close never leaves its claim live (I17).
var errNoClaimSource = errors.New("ticket: no claim source is registered, so a close cannot end its claim")

// effects lists, in a move's acknowledgement, the waits, items and
// questions its command changed after the move's own event at seq: at most
// AckEffects ids of each and their counts (slice 2c plan, section 5;
// R209 for the questions, by their own query); and, when the
// ticket has more open waits than a ticket may add (a reopen may pass
// them, P-27), how many it has.
func effects(c *core.Cmd, out *api.TicketTransitionOut, ticketID string, seq int64) error {
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT object_type, object_id FROM event WHERE workspace_id = ? AND seq > ?
		AND object_type IN ('wait', 'item') ORDER BY seq`, c.WS, seq)
	if err != nil {
		return err
	}
	var waits, items []string
	for rows.Next() {
		var typ, id string
		if err := rows.Scan(&typ, &id); err != nil {
			rows.Close()
			return err
		}
		if typ == "wait" && !contains(waits, id) {
			waits = append(waits, id)
		}
		if typ == "item" && !contains(items, id) {
			items = append(items, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	list := func(ids []string) *api.Effects {
		if len(ids) == 0 {
			return nil
		}
		e := &api.Effects{IDs: ids, Count: len(ids)}
		if len(ids) > api.AckListMax {
			e.IDs = ids[:api.AckListMax]
		}
		return e
	}
	// The questions it closed with the ticket or opened again: each moved
	// by one entry.state_set after the move, in the same command.
	rows, err = c.Q.QueryContext(c.Ctx, `SELECT object_id FROM event WHERE workspace_id = ? AND seq > ?
		AND object_type = 'entry' AND type = 'entry.state_set' ORDER BY seq`, c.WS, seq)
	if err != nil {
		return err
	}
	var questions []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		if !contains(questions, id) {
			questions = append(questions, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	out.Waits, out.Items, out.Questions = list(waits), list(items), list(questions)
	// Within the acknowledgement's budget: the ids go, the last first,
	// items, then questions, then waits; the counts stay.
fit:
	for !guardAckFit.Off() && encodedLen(*out) > AckBudget {
		switch {
		case out.Items != nil && len(out.Items.IDs) > 0:
			out.Items.IDs = out.Items.IDs[:len(out.Items.IDs)-1]
		case out.Questions != nil && len(out.Questions.IDs) > 0:
			out.Questions.IDs = out.Questions.IDs[:len(out.Questions.IDs)-1]
		case out.Waits != nil && len(out.Waits.IDs) > 0:
			out.Waits.IDs = out.Waits.IDs[:len(out.Waits.IDs)-1]
		default:
			break fit
		}
	}
	var open int
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM wait WHERE workspace_id = ? AND ticket_id = ? AND state = 'open'", c.WS, ticketID).
		Scan(&open); err != nil {
		return err
	}
	if open > MaxOpenWaits {
		out.OpenWaits = open
	}
	return nil
}

// MaxOpenWaits is the most open waits a ticket may be given (appendix A5,
// C1); a reopen may pass it, and its acknowledgement then counts them.
const MaxOpenWaits = 20
