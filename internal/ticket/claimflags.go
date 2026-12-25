package ticket

import (
	"context"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

var guardClaimFlags = guard.Declare("claim_flags",
	"board.get's cards and ticket.list's flag= leave out the claim flags (stale, unheld, stranded, idle, parked)")

var guardHandedOff = guard.Declare("claim_flag_handed_off",
	"a ticket handed off and released, waiting to be picked up, carries no handed_off claim flag (R384)")

// The claim flags (ruling 21), each a badge of its own beside "Not moved",
// in the order a card lists them.
const (
	FlagStale    = "stale"
	FlagUnheld   = "unheld"
	FlagStranded = "stranded"
	FlagIdle     = "idle"
	FlagParked   = "parked"
	// FlagHandedOff is beside unheld: its last hand-off came after its
	// last claim was taken, and nobody has taken it since (R384, R389).
	FlagHandedOff = api.FlagHandedOff
	// FlagQuiet is in stranded's place until the workspace's quiet hours
	// are over (BAT-D121).
	FlagQuiet = api.FlagQuiet
)

var guardQuietFlag = guard.Declare("claim_flag_quiet",
	"a ticket whose claim ran out, or ended with its session, reads stranded at once, and its person's stale row comes, while it is only quiet (BAT-238)")

// claimFlags is a ticket's claim flags, when its idle and stale flags
// began, since when it is quiet and until when it waits, and when it last
// changed substantively.
type claimFlags struct {
	Flags                  []string
	IdleSince, StaleSince  int64
	QuietSince, QuietUntil int64
	Changed                int64
}

func (f *claimFlags) has(flag string) bool {
	return f != nil && strings.Contains(","+strings.Join(f.Flags, ",")+",", ","+flag+",")
}

// readClaimFlags reads the claim flags of the workspace's tickets in an
// active or review state at now, by ticket id (appendix A4; design 7.6),
// with held the live claims as liveClaims reads them:
//   - stale: no substantive change (SettledSince's: its state's entry, its
//     summary's edit, an evidence or hand-off entry) for the workspace's
//     stale_active_s in an active state, stale_review_s in review; a parked
//     ticket is never stale;
//   - unheld: in an active state with no live claim and no open wait;
//     stranded in its place when its last claim expired or was revoked (or
//     is dead, which the reaper records so) with no hand-off since it began;
//     quiet in stranded's place for the workspace's quiet hours (QuietOf),
//     with since when and, for a lapse, when it goes back to ready;
//   - idle: an agent holds it, stopped at an idle limit or quiet for half
//     of it, as claim's holder health judges it;
//   - parked: no live claim, an open wait, and its last claim released
//     parked;
//   - handed_off, beside unheld: a hand-off since it entered its state,
//     after its last claim was taken, until someone takes it; after
//     BehindCheckAfter it is Not moved · handed off too (handoffUnmoved;
//     R384, R389).
//
// A ticket a pause holds (pw, as pausedWork reads it) raises none but
// parked (arcs plan, section 0: a paused arc raises no alarms).
func readClaimFlags(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, held map[string]*liveClaim, pw *paused, now int64) (map[string]*claimFlags, error) {
	if guardClaimFlags.Off() {
		return nil, nil
	}
	cond, states := InStates(cfg, workflow.CategoryActive, workflow.CategoryReview)
	if cond == "" {
		return nil, nil
	}
	by, in := byState(cfg, workflow.CategoryActive, workflow.CategoryReview)
	cond, states = by+" AND "+cond, append(in, states...)
	// A ticket's newest evidence and hand-off are read by the ticket (entry_ticket_type_state), not grouped from
	// the workspace's every entry of the type, which SQLite, with no statistics, walks by the workspace alone.
	rows, err := q.QueryContext(ctx, `SELECT t.id, t.type, t.state, t.state_entered_at, COALESCE(m.edited_at, 0),
		COALESCE((SELECT MAX(n.created_at) FROM entry n WHERE n.workspace_id = t.workspace_id AND n.ticket_id = t.id AND n.type = 'evidence'), 0),
		COALESCE((SELECT MAX(n.created_at) FROM entry n WHERE n.workspace_id = t.workspace_id AND n.ticket_id = t.id AND n.type = 'handoff'), 0),
		(SELECT COUNT(*) FROM wait w WHERE w.workspace_id = t.workspace_id AND w.ticket_id = t.id AND w.state = 'open'),
		COALESCE(lc.state, ''), COALESCE(lc.end_reason, ''), COALESCE(lc.taken_at, 0)
		FROM ticket t
		LEFT JOIN summary m ON m.workspace_id = t.workspace_id AND m.ticket_id = t.id
		LEFT JOIN claim lc ON lc.id = (SELECT c.id FROM claim c WHERE c.workspace_id = t.workspace_id AND c.ticket_id = t.id
			ORDER BY c.taken_at DESC, c.id DESC LIMIT 1)
		WHERE t.workspace_id = ? AND `+cond, append([]any{ws}, states...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tm := cfg.TimingSet()
	out := map[string]*claimFlags{}
	var dead []string // the stranded, which may be only quiet
	for rows.Next() {
		var id, typ, state, lastState, lastReason string
		var entered, edited, evidence, handoff, lastTaken int64
		var open int
		if err := rows.Scan(&id, &typ, &state, &entered, &edited, &evidence, &handoff, &open, &lastState, &lastReason, &lastTaken); err != nil {
			return nil, err
		}
		category := categoryOf(cfg.ForType(typ), state)
		changed := max(entered, edited, evidence, handoff)
		f := &claimFlags{Changed: changed}
		l := held[id]
		parked := l == nil && open > 0 && lastState == "released" && lastReason == FlagParked
		if !parked && pw != nil && pw.by[id] != "" && !guardPausedNotFlagged.Off() {
			continue
		}
		stale := int64(tm.StaleActiveS)
		if category == workflow.CategoryReview {
			stale = int64(tm.StaleReviewS)
		}
		if since := changed + stale*1000; !parked && now >= since {
			f.Flags, f.StaleSince = append(f.Flags, FlagStale), since
		}
		if l == nil && open == 0 && category == workflow.CategoryActive {
			died := lastState == "expired" || lastState == "revoked" || lastState == "active"
			if died && handoff < lastTaken {
				f.Flags = append(f.Flags, FlagStranded)
				dead = append(dead, id)
			} else {
				f.Flags = append(f.Flags, FlagUnheld)
			}
			if handoff >= entered && handoff >= lastTaken && !guardHandedOff.Off() {
				f.Flags = append(f.Flags, FlagHandedOff)
			}
		}
		if l != nil && !l.Human {
			if since := l.RunActive + int64(tm.IdleLimitS)*1000/2; now >= since {
				f.Flags, f.IdleSince = append(f.Flags, FlagIdle), since
			} else if l.IdleStoppedAt > 0 {
				f.Flags, f.IdleSince = append(f.Flags, FlagIdle), l.IdleStoppedAt
			}
		}
		if parked {
			f.Flags = append(f.Flags, FlagParked)
		}
		if len(f.Flags) > 0 {
			out[id] = f
		}
	}
	if err := rows.Err(); err != nil || guardQuietFlag.Off() {
		return out, err
	}
	rows.Close()
	quiet, err := QuietOf(ctx, q, ws, dead, now)
	if err != nil {
		return nil, err
	}
	for id, x := range quiet {
		due := x.Due(cfg)
		if now >= due {
			continue
		}
		f := out[id]
		f.Flags[slices.Index(f.Flags, FlagStranded)] = FlagQuiet
		f.QuietSince = x.Since
		back, err := x.BackTo(cfg)
		if err != nil {
			return nil, err
		}
		if back != "" {
			f.QuietUntil = due
		}
	}
	return out, nil
}

// Unheld lists, by ticket id, the tickets of workspace ws in an active
// state that nobody holds at now, with no open wait (flagged unheld or
// stranded), each with when it last changed substantively, as the stale
// flag reads it: Check's stale rows (R226). Work a pause holds is not
// listed, as it raises no flag (arcs plan, section 0; BAT-D22).
func Unheld(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, now int64) (map[string]int64, error) {
	held, err := liveClaims(ctx, q, ws, now)
	if err != nil {
		return nil, err
	}
	pw, err := pausedWork(ctx, q, ws, cfg)
	if err != nil {
		return nil, err
	}
	flags, err := readClaimFlags(ctx, q, ws, cfg, held, pw, now)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for id, f := range flags {
		if f.has(FlagUnheld) || f.has(FlagStranded) {
			out[id] = f.Changed
		}
	}
	return out, nil
}

// flagFilter is ticket.list's flag= (ruling 21): the tickets with that
// claim flag at now. empty reports that none has it.
func flagFilter(ctx context.Context, q store.Queryer, c *core.ReadCmd, cfg *workflow.Config, flag string, where []string, args []any) ([]string, []any, bool, error) {
	held, err := liveClaims(ctx, q, c.WS, c.Now)
	if err != nil {
		return nil, nil, false, err
	}
	pw, err := pausedWork(ctx, q, c.WS, cfg)
	if err != nil {
		return nil, nil, false, err
	}
	flags, err := readClaimFlags(ctx, q, c.WS, cfg, held, pw, c.Now)
	if err != nil {
		return nil, nil, false, err
	}
	var ids []any
	for id, f := range flags {
		if f.has(flag) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, nil, true, nil
	}
	return append(where, "t.id IN ("+placeholders(len(ids))+")"), append(args, ids...), false, nil
}

// setCardFlags puts f on card k.
func setCardFlags(k *api.Card, f *claimFlags) {
	if f == nil {
		return
	}
	k.ClaimFlags, k.IdleSince, k.StaleSince = f.Flags, f.IdleSince, f.StaleSince
	k.QuietSince, k.QuietUntil = f.QuietSince, f.QuietUntil
}
