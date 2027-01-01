// Package digest reads the session-start digest (slice 2d plan, sections 2
// and 5; appendix C3; slice 3's ruling 18): answers, the claims it lost
// and those its other sessions hold, the session's Not moved tickets, what
// it owes, its open items, what is ready for it, the document comments
// that mention it and the related tickets its replies listed that it has
// not answered, at most 6,144 bytes. It reads ticket, decision, wait,
// needs, similar and seen, and identity for the session it reads for; none of them
// imports it. Its Provide registers Read with
// identity's UseDigest, and internal/app registers it last.
package digest

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/decision"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/identity"
	"baton/internal/mdref"
	"baton/internal/needs"
	"baton/internal/problem"
	"baton/internal/proposal"
	"baton/internal/registry"
	"baton/internal/seen"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/wait"
	"baton/internal/workflow"
)

// Module is the digest package's wiring: session.start's digest through
// identity's hook, digest.get, and the session windows seen holds
// (session_seq), written every seen.FlushEvery and once more when the
// server stops.
func Module() deps.Module {
	return deps.Module{
		Name: "digest",
		Provide: func(d *deps.Deps) {
			identity.UseDigest(func(ctx context.Context, q store.Queryer, s identity.SessionRef) (*api.Digest, error) {
				return Read(ctx, q, s, nil, d.Clock.NowMs())
			})
		},
		Bind: func(r *registry.Registry, _ deps.Deps) { core.BindRead(r, "digest.get", digestGet) },
		Jobs: func(d deps.Deps) []deps.Job {
			return []deps.Job{{Name: "seen.flush", Every: seen.FlushEvery, Run: func(ctx context.Context) error {
				return seen.Flush(ctx, d.Store, d.Clock.NowMs())
			}}}
		},
		Stop: func(ctx context.Context, d deps.Deps) error { return seen.Flush(ctx, d.Store, d.Clock.NowMs()) },
	}
}

// The digest's shape (plan section 5; R170): up to 5 rows a part, a row at
// most 160 bytes, the windows of at most 10 workspaces.
const (
	PartRows   = 5
	RowBudget  = 160
	MaxWindows = 10
	// MayAlsoRows is may_also_resolve's rows (find-step plan, section 6).
	MayAlsoRows = 3
)

// The calls that list each part's rows in all.
const (
	CallAnswered   = "decision.list"
	CallWaiting    = "needs.get"
	CallClaims     = "ticket.list claimed_by=me"
	CallPassedOn   = "inbox.list"
	CallSuperseded = "decision.list"
	CallBehind     = "ticket.list behind=me"
	CallOwed       = "owed.list"
	// CallItems lists the items it owes, a ticket's in one row: item.list
	// reads one ticket's.
	CallItems    = "owed.list section=" + api.SectionUnblock
	CallReady    = "ticket.list ready_for=me"
	CallMentions = "needs.get section=fyi"
	// CallLost is the claims part's call when it holds more lost tickets
	// than it shows: they are not mine to list by claimed_by.
	CallLost = "needs.get section=" + api.SectionCheck
	// CallOwedReviews is the owed part's call when it holds a review, which
	// owed.list never lists (R226): needs.get lists both (R353).
	CallOwedReviews = "needs.get"
	// CallForPeople lists the questions a coordinator may answer for
	// people, which owed.list never lists, with its own (BAT-53).
	CallForPeople = "needs.get section=" + api.SectionAnswer
)

// AnswerWith says how a question under owed is answered, once for them all:
// the operation, its type, its target and the entry whose words the row has.
// The CLI prints the whole command under each (api.AnswerCommand).
var AnswerWith = api.AnswerWith("entry")

var (
	guardDigestWindow = guard.Declare("digest_window",
		"a digest never raises its session's window, so every digest starts where the session's first one did")
	guardDigestFit = guard.Declare("digest_fit",
		"the digest is never cut, so a session with many rows answers digest_omitted")
	guardDigestReady = guard.Declare("digest_ready",
		"a ready row carries neither why its ticket is ready nor what blocks its next move (R75)")
	guardItemsOrphaned = guard.Declare("items_orphaned",
		"an open item on a ticket someone else holds reads in its owner's digest like any other (O11 F5)")
	guardDigestClaims = guard.Declare("digest_claims",
		"the digest has no claims part: an agent is not told of the claims it lost or of those its other sessions hold (ruling 18)")
	guardDigestQuestions = guard.Declare("digest_questions",
		"the digest lists no open question the agent answers, to it or to the role it acts in, so an agent that reads only its digest never sees one (BAT-228)")
	guardDigestForPeople = guard.Declare("digest_questions_for_people",
		"a coordinator's digest lists no question to any person that it answers for people, though its needs.get does (BAT-53)")
	guardDigestClaimsLine = guard.Declare("digest_claims_line",
		"the digest's header has no claims line: an agent is not told how many claims it holds against its limits (ruling 18)")
)

// The claims part's rows' why: a lost claim's end, or a claim another
// session of the actor holds and how to resume it.
const (
	WhyTakenOver = "taken_over"
	WhyBroken    = "broken"
	WhyResume    = "resume"
	// WhyElsewhere is a claim held by a session of another connection of
	// the agent's, which only that connection's session resumes.
	WhyElsewhere = "on another connection"
)

// claimsOf reads workspace sp's claims for actor a's session: the claims a
// lost in (from, sp.head], newest first (a takeover by a itself, a resume,
// is not a loss); the live claims a's other sessions hold, oldest first;
// and its header line. Live is claim.Live's condition at now.
func claimsOf(ctx context.Context, q store.Queryer, sp space, a *core.Actor, session string, from, now int64) (lost, held []api.DigestRow, line api.DigestClaimsLine, err error) {
	const live = ` FROM claim c JOIN session s ON s.id = c.session_id WHERE c.workspace_id = ? AND c.state = 'active'
		AND c.expires_at > ? AND s.ended_at IS NULL AND s.expires_at > ?`
	line = api.DigestClaimsLine{Workspace: sp.key, Role: a.Roles[sp.id]}
	if err = q.QueryRowContext(ctx, `SELECT COUNT(CASE WHEN c.actor_id = ? THEN 1 END), COUNT(CASE WHEN c.acting_role = ? AND ? <> '' THEN 1 END)`+live,
		a.ID, line.Role, line.Role, sp.id, now, now).Scan(&line.Held, &line.RoleHeld); err != nil {
		return nil, nil, line, err
	}
	lim := sp.cfg.ClaimLimits()
	if a.Kind != core.KindHuman {
		line.Limit = lim.Agents[a.Handle]
	}
	line.RoleLimit = lim.Roles[line.Role]
	if guardDigestClaims.Off() {
		return nil, nil, line, nil
	}

	// +seq keeps SQLite, which has no statistics, on event_type: ORDER BY seq would walk the window's every
	// event by seq to skip a sort, and a first digest's window is the workspace's every event.
	rows, err := q.QueryContext(ctx, `SELECT seq, at, type, actor, payload FROM event WHERE workspace_id = ? AND seq > ? AND seq <= ?
		AND type IN (?, ?) ORDER BY +seq DESC`, sp.id, from, sp.head, "claim.taken_over", "claim.broken")
	if err != nil {
		return nil, nil, line, err
	}
	defer rows.Close()
	for rows.Next() {
		var seq, at int64
		var typ, actor, payload string
		if err = rows.Scan(&seq, &at, &typ, &actor, &payload); err != nil {
			return nil, nil, line, err
		}
		var by struct {
			Handle string `json:"handle"`
		}
		var p struct {
			Ticket string `json:"ticket"`
			Reason string `json:"reason"`
			From   struct {
				Actor string `json:"actor"`
			} `json:"from"`
			To struct {
				Actor string `json:"actor"`
			} `json:"to"`
			Holder struct {
				Actor string `json:"actor"`
			} `json:"holder"`
		}
		_ = json.Unmarshal([]byte(actor), &by)
		if err = json.Unmarshal([]byte(payload), &p); err != nil {
			return nil, nil, line, fmt.Errorf("digest claims: event %d's payload: %w", seq, err)
		}
		hhmm := time.UnixMilli(at).UTC().Format("15:04")
		switch {
		case typ == "claim.taken_over" && p.From.Actor == a.ID && p.To.Actor != a.ID:
			lost = append(lost, api.DigestRow{Ticket: p.Ticket, Text: "lost: " + by.Handle + " took it over at " + hhmm + ", " + strconv.Quote(p.Reason),
				Why: WhyTakenOver, Seq: seq})
		case typ == "claim.broken" && p.Holder.Actor == a.ID:
			lost = append(lost, api.DigestRow{Ticket: p.Ticket, Text: "lost: " + by.Handle + " broke your claim at " + hhmm + ", " + strconv.Quote(p.Reason),
				Why: WhyBroken, Seq: seq})
		}
	}
	if err = rows.Err(); err != nil {
		return nil, nil, line, err
	}
	rows.Close()

	rs, err := q.QueryContext(ctx, `SELECT t.number, c.id, c.version, c.session_id, COALESCE(c.connection_id, ''), c.expires_at FROM claim c
		JOIN ticket t ON t.workspace_id = c.workspace_id AND t.id = c.ticket_id
		JOIN session s ON s.id = c.session_id WHERE c.workspace_id = ? AND c.actor_id = ? AND c.session_id <> ? AND c.state = 'active'
		AND c.expires_at > ? AND s.ended_at IS NULL AND s.expires_at > ? ORDER BY c.taken_at, t.number`, sp.id, a.ID, session, now, now)
	if err != nil {
		return nil, nil, line, err
	}
	defer rs.Close()
	for rs.Next() {
		var n, version, expires int64
		var id, session, connection string
		if err = rs.Scan(&n, &id, &version, &session, &connection, &expires); err != nil {
			return nil, nil, line, err
		}
		mins := (expires - now + 59_999) / 60_000
		r := api.DigestRow{Ticket: fmt.Sprintf("%s-%d", sp.key, n),
			Text: fmt.Sprintf("held by your session %s, lease %d min left", clock.ShortID(session), mins), Why: WhyElsewhere}
		if connection != "" && connection == a.ConnectionID {
			r.Why, r.Claim, r.ClaimVersion = WhyResume, id, version
		}
		held = append(held, r)
	}
	return lost, held, line, rs.Err()
}

// goneOf reads the tickets agent a lost when its claim ran out or its
// session ended (BAT-D121): those nobody has taken since, the newest first,
// each until someone does or it moves on, then those another took after its
// workspace's place in froms.
func goneOf(ctx context.Context, q store.Queryer, a *core.Actor, ids []int64, froms map[int64]int64, now int64) ([]api.DigestRow, error) {
	if a.Kind != core.KindAgent || guardDigestClaims.Off() {
		return nil, nil
	}
	lost, err := ticket.Lost(ctx, q, a.ID, ids, "", now)
	if err != nil {
		return nil, err
	}
	slices.Reverse(lost)
	taken, err := ticket.LostTo(ctx, q, a.ID, ids, "", now)
	if err != nil {
		return nil, err
	}
	for _, l := range taken {
		if l.HeldSeq > froms[l.WorkspaceID] {
			lost = append(lost, l)
		}
	}
	rows := make([]api.DigestRow, len(lost))
	for i := range lost {
		l := &lost[i]
		rows[i] = api.DigestRow{Ticket: l.Ticket, Text: l.Words(), Why: l.Code(), MoveTo: l.MoveTo, TicketVersion: l.Version}
	}
	return rows, nil
}

// holder is a ticket's live holder as items_orphaned reads it: its handle
// and its acting role, empty for a person.
type holder struct{ handle, role string }

// heldByOthers reads items_orphaned's holders (O11 F5): for each ticket of
// sp with an open item, its live holder when that is not a, keyed by the
// ticket's key. Live is claim.Live's condition (I7) at the digest's now:
// active, its lease not run out, its session open. A holder of any kind
// counts; a holder that is a in another session does not. One query a
// workspace, none when a owns no open item there.
func heldByOthers(ctx context.Context, q store.Queryer, sp space, a *core.Actor, items int, now int64) (map[string]holder, error) {
	if items == 0 || guardItemsOrphaned.Off() {
		return nil, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT t.number, h.handle, c.acting_role FROM claim c
		JOIN ticket t ON t.workspace_id = c.workspace_id AND t.id = c.ticket_id
		JOIN session s ON s.id = c.session_id JOIN actor h ON h.id = c.actor_id
		WHERE c.workspace_id = ? AND c.actor_id <> ? AND c.state = 'active' AND c.expires_at > ?
		AND s.ended_at IS NULL AND s.expires_at > ?
		AND EXISTS (SELECT 1 FROM item i WHERE i.workspace_id = c.workspace_id AND i.ticket_id = c.ticket_id AND i.state = ?)`,
		sp.id, a.ID, now, now, api.ItemOpen)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]holder{}
	for rows.Next() {
		var n int64
		var h holder
		if err := rows.Scan(&n, &h.handle, &h.role); err != nil {
			return nil, err
		}
		out[fmt.Sprintf("%s-%d", sp.key, n)] = h
	}
	return out, rows.Err()
}

// digestGet is digest.get: the caller's session's digest, since= setting
// a named workspace's window.
func digestGet(ctx context.Context, c *core.ReadCmd, in *api.DigestGetIn) (*api.Digest, error) {
	since, err := parseSince(in.Since)
	if err != nil {
		return nil, err
	}
	ref := identity.SessionRef{SessionID: c.Actor.SessionID, ActorID: c.Actor.ID}
	var out *api.Digest
	err = c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		var err error
		out, err = Read(ctx, q, ref, since, c.Now)
		return err
	})
	return out, err
}

// parseSince reads since=KEY:seq,... (the spec's pattern holds its form);
// a mark after the number is not checked.
func parseSince(s string) (map[string]int64, error) {
	if s == "" {
		return nil, nil
	}
	out := map[string]int64{}
	for _, part := range strings.Split(s, ",") {
		key, at, ok := api.ParsePlace(part)
		if !ok {
			return nil, problem.Validation("since", "since is KEY:seq, comma-separated, as PA:1088.")
		}
		out[key] = at.Seq
	}
	return out, nil
}

// space is one workspace the session acts in.
type space struct {
	id   int64
	key  string
	head int64
	cfg  workflow.Config
}

// Read reads session s's digest at now: for each workspace the session
// acts in, its window (since, when it names the workspace, else seen.Since)
// and the parts in R170's order, cut to identity.DigestBudget. Once the
// digest fits, each window is raised to the workspace's head with
// seen.Saw, so a digest never answered never moves a window.
func Read(ctx context.Context, q store.Queryer, s identity.SessionRef, since map[string]int64, now int64) (*api.Digest, error) {
	focusLine := FocusLineHook()
	if focusLine == nil {
		return nil, errNoFocusLine
	}
	a, err := identity.SessionActor(ctx, q, s)
	if err != nil {
		return nil, err
	}
	spaces, err := spacesOf(ctx, q, a.ID, a.Workspaces)
	if err != nil {
		return nil, err
	}
	d := &api.Digest{Header: api.DigestHeader{Workspaces: []api.DigestWindow{}}}
	var answered, waiting, superseded, passed, lost, held, behind, owed, items, ready []api.DigestRow
	// asked is the open questions it answers, in every workspace: its own,
	// which the owed part lists ahead of its other rows (BAT-228), and
	// those for people, a part of their own (BAT-53); answering is
	// them by entry id, which the mentions part leaves out.
	var asked []needs.Question
	answering := map[string]bool{}
	reviewed := 0
	var focus []string
	readyN := 0
	froms, wsIDs := map[int64]int64{}, []int64{}
	var flows [][2]string
	for _, sp := range spaces {
		if g := ticket.FlowGuide(&sp.cfg); g != "" {
			flows = append(flows, [2]string{sp.key, g})
		}
		fl, err := focusLine(ctx, q, sp.id, FocusBudget)
		if err != nil {
			return nil, fmt.Errorf("digest focus: %w", err)
		}
		if fl != "" {
			focus = append(focus, fl)
		}
		from, ok := since[sp.key]
		if !ok {
			if from, err = seen.Since(ctx, q, s.SessionID, s.ActorID, sp.id); err != nil {
				return nil, err
			}
		}
		lo, he, line, err := claimsOf(ctx, q, sp, a, s.SessionID, from, now)
		if err != nil {
			return nil, fmt.Errorf("digest claims: %w", err)
		}
		lost, held = append(lost, lo...), append(held, he...)
		froms[sp.id], wsIDs = from, append(wsIDs, sp.id)
		po, err := passedOf(ctx, q, sp, a, from)
		if err != nil {
			return nil, fmt.Errorf("digest passed on: %w", err)
		}
		passed = append(passed, po...)
		if len(d.Header.Workspaces) < MaxWindows {
			d.Header.Workspaces = append(d.Header.Workspaces, api.DigestWindow{Workspace: sp.key, Since: from, AsOfSeq: sp.head})
			if !guardDigestClaimsLine.Off() {
				d.Header.Claims = append(d.Header.Claims, line)
			}
		} else {
			d.Header.More++
		}
		an, wa, su, err := decision.DigestAnswers(ctx, q, sp.id, sp.key, a, from)
		if err != nil {
			return nil, fmt.Errorf("digest answers: %w", err)
		}
		answered, waiting, superseded = append(answered, an...), append(waiting, wa...), append(superseded, su...)

		ids, err := ticket.BehindMine(ctx, q, sp.id, &sp.cfg, a, now)
		if err != nil {
			return nil, fmt.Errorf("digest behind: %w", err)
		}
		// With none of its own, Behind would read the workspace's every
		// ticket again.
		var flags map[string]*ticket.BehindFlag
		if len(ids) > 0 {
			if flags, err = ticket.Behind(ctx, q, sp.id, &sp.cfg, ids, now); err != nil {
				return nil, err
			}
		}
		tickets, err := ticketsOf(ctx, q, sp, ids)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if f := flags[id]; f != nil {
				tk := tickets[id]
				r := api.DigestRow{Ticket: tk.key, Text: tk.title, Why: f.Newest, Seq: f.Since,
					Move: ticket.NotMovedMove(&sp.cfg, tk.typ, tk.state, f.Newest, f.ToDo())}
				// working_unmoved's row names the agent that worked on it
				// and the state it stands in (R381); handoff_unmoved's, the
				// agent that handed it off (R389).
				if i := slices.Index(f.Reasons, f.Newest); (f.Newest == api.BehindWorking || f.Newest == api.BehindHandoff) && i >= 0 {
					if err := q.QueryRowContext(ctx, `SELECT handle FROM actor WHERE id = ?`, f.Marks[i].Actor).Scan(&r.By); err != nil {
						return nil, fmt.Errorf("digest behind: %w", err)
					}
					if f.Newest == api.BehindWorking {
						r.State = sp.cfg.StateLabel(tk.state)
					}
				}
				// The flow checks' rows name the state it stands in.
				if f.Newest == api.BehindUnheld || f.Newest == api.BehindDone {
					r.State = sp.cfg.StateLabel(tk.state)
				}
				behind = append(behind, r)
			}
		}

		p := api.Party{Kind: "actor", Actor: a.ID, Handle: a.Handle, Human: a.Kind == core.KindHuman, Workspaces: []int64{sp.id}}
		// The open questions that wait on it, to it or to the role it acts
		// in, and those to any person that it answers for people, each
		// once, as needs.get's Answer lists them.
		if !guardDigestQuestions.Off() {
			questions, err := needs.Questions(ctx, q, sp.id, a, &sp.cfg)
			if err != nil {
				return nil, fmt.Errorf("digest questions: %w", err)
			}
			for _, x := range questions {
				if x.ForPeople && guardDigestForPeople.Off() {
					continue
				}
				asked = append(asked, x)
				answering[x.ID] = true
			}
		}
		waits, err := wait.Owed(ctx, q, p, api.OwedDirBy, api.OwedCursor{}, 0)
		if err != nil {
			return nil, fmt.Errorf("digest owed: %w", err)
		}
		for _, r := range waits {
			owed = append(owed, api.DigestRow{Ticket: r.Ticket, Text: r.What, Why: r.Section})
		}
		// The proposals it may approve, as needs.get's Approve lists
		// them, leaving out one whose time is up: for an agent at the arcs
		// permission's edit and approve, the focus changes (R257).
		proposals, err := proposal.Owed(ctx, q, p, api.OwedDirBy, api.OwedCursor{}, 0)
		if err != nil {
			return nil, fmt.Errorf("digest proposals: %w", err)
		}
		for _, r := range proposals {
			if r.DueAt == 0 || r.DueAt > now {
				owed = append(owed, api.DigestRow{Proposal: r.Object, Text: r.What, Why: r.Section})
			}
		}
		// The reviews that wait on it, as needs.get's Review lists them,
		// each saying what to do (R353).
		reviews, err := ticket.ReviewsMine(ctx, q, sp.id, a, now)
		if err != nil {
			return nil, fmt.Errorf("digest reviews: %w", err)
		}
		ids = ids[:0]
		for _, r := range reviews {
			ids = append(ids, r.ID)
		}
		if tickets, err = ticketsOf(ctx, q, sp, ids); err != nil {
			return nil, err
		}
		for _, r := range reviews {
			owed = append(owed, api.DigestRow{Ticket: tickets[r.ID].key, Text: tickets[r.ID].title, Why: r.Why})
		}
		reviewed += len(reviews)
		mine, err := ticket.OpenItemsMine(ctx, q, sp.id, sp.key, a)
		if err != nil {
			return nil, fmt.Errorf("digest items: %w", err)
		}
		held, err := heldByOthers(ctx, q, sp, a, len(mine), now)
		if err != nil {
			return nil, fmt.Errorf("digest items: %w", err)
		}
		for _, it := range mine {
			row := api.DigestRow{Ticket: it.Ticket, Item: it.ID, Text: it.Text}
			var why []string
			if r, ok := strings.CutPrefix(it.Owner, "role:"); ok {
				why = append(why, "role "+r)
			}
			if h, ok := held[it.Ticket]; ok && it.Owner != h.handle && (h.role == "" || it.Owner != "role:"+h.role) {
				why = append(why, "held by "+h.handle)
			}
			row.Why = strings.Join(why, ", ")
			items = append(items, row)
		}

		// The ready part places the reviews the owed part read (R353).
		rs, err := ticket.ReadyMine(ctx, q, sp.id, &sp.cfg, a)
		if err != nil {
			return nil, fmt.Errorf("digest ready: %w", err)
		}
		rs = ticket.WithReviews(rs, reviews)
		ids = ids[:0]
		for _, r := range rs {
			ids = append(ids, r.ID)
		}
		if tickets, err = ticketsOf(ctx, q, sp, ids); err != nil {
			return nil, err
		}
		for _, r := range rs {
			row := api.DigestRow{Ticket: tickets[r.ID].key, Text: tickets[r.ID].title}
			if !guardDigestReady.Off() {
				row.Why = r.Why
			}
			// A review's row says what to do; its next move waits on it.
			if readyN < PartRows && !r.Review && !guardDigestReady.Off() {
				if row.Blocks, err = ticket.WhatBlocks(ctx, q, sp.id, sp.key, &sp.cfg, a, r.ID); err != nil {
					return nil, fmt.Errorf("digest blocks: %w", err)
				}
			}
			readyN++
			ready = append(ready, row)
		}
	}
	d.Answers = api.DigestAnswers{Answered: part(answered, CallAnswered), Waiting: part(waiting, CallWaiting),
		Superseded: part(superseded, CallSuperseded)}
	d.PassedOn = part(passed, CallPassedOn)
	gone, err := goneOf(ctx, q, a, wsIDs, froms, now)
	if err != nil {
		return nil, fmt.Errorf("digest lost tickets: %w", err)
	}
	d.Claims = part(slices.Concat(gone, lost, held), CallClaims)
	if len(gone) > PartRows {
		d.Claims.Call = CallLost
	}
	d.Behind, d.MyOpenItems, d.ReadyForMe = part(behind, CallBehind), part(items, CallItems), part(ready, CallReady)
	d.Flow = flowOf(flows)
	mine, people := questionRows(asked, now)
	d.Owed = part(append(mine, owed...), CallOwed)
	d.ForPeople = peoplePart(people, len(mine))
	if len(asked) > 0 {
		d.AnswerWith = AnswerWith
	}
	if reviewed > 0 {
		d.Owed.Call = CallOwedReviews
	}
	d.Owed.Count += len(items)
	d.Focus = joinFocus(focus, FocusBudget)
	ids := make([]int64, len(spaces))
	keys := make([]string, len(spaces))
	for i, sp := range spaces {
		ids[i], keys[i] = sp.id, sp.key
	}
	if docs := DocsLineHook(); docs != nil {
		if d.Docs, err = docs(ctx, q, a.ID, ids); err != nil {
			return nil, fmt.Errorf("digest docs: %w", err)
		}
	}
	// The day's acts coordinators did for people, by workspace (design
	// section 3).
	if d.Coordinators, err = needs.CoordinatorLine(ctx, q, ids, keys, now); err != nil {
		return nil, fmt.Errorf("digest coordinators: %w", err)
	}
	// What mentions it, as its FYI shows it, the newest first, each with
	// the call that opens it: a document comment (R365), an entry or a
	// summary's field (R376), or a step's detail (R390).
	mentions, err := needs.Mentions(ctx, q, a, ids, now, true)
	if err != nil {
		return nil, fmt.Errorf("digest mentions: %w", err)
	}
	var heard []api.DigestRow
	for _, m := range slices.Backward(mentions) {
		if m.Read == "entry.get" && answering[m.Object] {
			continue
		}
		r := api.DigestRow{Ticket: m.Ticket, Section: m.Section, Read: m.Read, Text: m.Actor + ": " + m.What}
		if m.Step != "" {
			// A step's mention names the step (R393).
			r.Text = m.Actor + " in “" + m.Step + "”: " + m.What
		}
		switch m.Read {
		case "doc.read":
			r.Comment = m.Object
		case "entry.get":
			r.Entry = m.Object
		case "item.get":
			r.Item = m.Object
		}
		heard = append(heard, r)
	}
	d.Mentions = part(heard, CallMentions)
	// The related open tickets its replies listed that it has not
	// answered, the newest first (find-step plan, section 6; R447).
	var also []similar.Suggestion
	for _, sp := range spaces {
		got, err := similar.Unanswered(ctx, q, sp.id, a.ID, now)
		if err != nil {
			return nil, fmt.Errorf("digest may_also_resolve: %w", err)
		}
		also = append(also, got...)
	}
	slices.SortStableFunc(also, func(x, y similar.Suggestion) int { return int(y.At - x.At) })
	resolve := make([]api.DigestRow, len(also))
	for i, s := range also {
		resolve[i] = api.DigestRow{Ticket: s.Listed, Text: s.Title, Why: similar.MayAlsoFix(s.By)}
	}
	d.MayAlsoResolve = part(resolve[:min(len(resolve), MayAlsoRows)], "")
	d.MayAlsoResolve.Count = len(resolve)
	if err := fit(d, identity.DigestBudget); err != nil {
		return nil, err
	}
	for _, sp := range spaces {
		if !guardDigestWindow.Off() {
			seen.Saw(s.SessionID, sp.id, sp.head)
		}
	}
	return d, nil
}

// questionRows is the rows of the open questions asked: mine, those to the
// agent or its role, which it owes, and people's, those to any person that
// it may answer for people; each oldest first, across its workspaces. A
// row's text is who asked, when and the question's first words. Only the
// rows a part can show carry their text.
func questionRows(asked []needs.Question, now int64) (mine, people []api.DigestRow) {
	slices.SortStableFunc(asked, func(x, y needs.Question) int { return cmp.Compare(x.At, y.At) })
	for _, x := range asked {
		rows := &mine
		if x.ForPeople {
			rows = &people
		}
		r := api.DigestRow{Ticket: x.Ticket, Entry: x.ID, Read: "entry.get", Why: api.SectionAnswer}
		if x.Read != x.ID {
			r.Correction = x.Read
		}
		if role, ok := strings.CutPrefix(x.Addressee, core.AudienceRole); ok {
			r.Why += ", role " + role
		}
		if x.Why == api.AskedCoordinator {
			r.Why += ", as coordinator"
		}
		if len(*rows) < PartRows {
			words, _ := core.CutText(mdref.OwnWordsFirst(x.Body), RowBudget)
			r.Text = x.By + ", " + askedAt(x.At, now) + ": " + words
		}
		*rows = append(*rows, r)
	}
	return mine, people
}

// peoplePart is the for_people part of the questions rows, nil when there
// is none: with the mine questions the owed part has, at most PartRows
// questions are shown, its own first, each of which the CLI prints a
// command under.
func peoplePart(rows []api.DigestRow, mine int) *api.DigestPart {
	if len(rows) == 0 {
		return nil
	}
	p := part(rows, CallForPeople)
	p.Rows = p.Rows[:min(len(p.Rows), max(PartRows-mine, 0))]
	return &p
}

// askedAt is when a question was asked, in UTC, as short as says it at now:
// the time today, else the day, with its year once that is a year ago.
func askedAt(at, now int64) string {
	t, n := time.UnixMilli(at).UTC(), time.UnixMilli(now).UTC()
	switch {
	case t.Format(time.DateOnly) == n.Format(time.DateOnly):
		return t.Format("15:04")
	case t.After(n.AddDate(-1, 0, 0)):
		return t.Format("2 Jan")
	}
	return t.Format("2 Jan 2006")
}

// flowOf is the digest's flow paragraph from each workspace's: the first
// workspace's alone, then each that differs from it, named before its own,
// at most 3; a count of the rest.
func flowOf(flows [][2]string) string {
	if len(flows) == 0 {
		return ""
	}
	out := flows[0][1]
	shown, more := 0, 0
	for _, f := range flows[1:] {
		if f[1] == flows[0][1] {
			continue
		}
		if shown == 2 {
			more++
			continue
		}
		out += "\nIn " + f[0] + ": " + f[1]
		shown++
	}
	if more == 1 {
		out += "\n1 more workspace moves tickets differently: see its workflow with config.get."
	} else if more > 1 {
		out += fmt.Sprintf("\n%d more workspaces move tickets differently: see their workflow with config.get.", more)
	}
	return out
}

// spacesOf reads the workspaces ids names that actor is still a member of,
// by key: a session's acting roles can name a workspace the actor has left.
func spacesOf(ctx context.Context, q store.Queryer, actor string, ids []int64) ([]space, error) {
	var out []space
	for _, id := range ids {
		sp := space{id: id}
		var raw string
		err := q.QueryRowContext(ctx, `SELECT w.key, w.event_seq, w.config FROM workspace w
			JOIN membership m ON m.workspace_id = w.id AND m.actor_id = ? WHERE w.id = ? AND `+core.LiveWorkspace("w"), actor, id).Scan(&sp.key, &sp.head, &raw)
		if store.IsNoRows(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &sp.cfg); err != nil {
			return nil, fmt.Errorf("workspace %s: config: %w", sp.key, err)
		}
		out = append(out, sp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].key < out[j].key })
	return out, nil
}

type named struct{ key, title, typ, state string }

// ticketsOf reads the keys, titles, types and states of the tickets ids
// names in sp.
func ticketsOf(ctx context.Context, q store.Queryer, sp space, ids []string) (map[string]named, error) {
	out := map[string]named{}
	if len(ids) == 0 {
		return out, nil
	}
	args := []any{sp.id}
	for _, id := range ids {
		args = append(args, id)
	}
	rows, err := q.QueryContext(ctx, "SELECT id, number, title, type, state FROM ticket WHERE workspace_id = ? AND id IN (?"+
		strings.Repeat(", ?", len(ids)-1)+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, title, typ, state string
		var n int64
		if err := rows.Scan(&id, &n, &title, &typ, &state); err != nil {
			return nil, err
		}
		out[id] = named{key: sp.key + "-" + strconv.FormatInt(n, 10), title: title, typ: typ, state: state}
	}
	return out, rows.Err()
}

// part is one list part: its first PartRows rows, each within RowBudget,
// the count of them all and the call that lists them.
func part(rows []api.DigestRow, call string) api.DigestPart {
	p := api.DigestPart{Rows: []api.DigestRow{}, Count: len(rows), Call: call}
	for _, r := range rows[:min(len(rows), PartRows)] {
		fitRow(&r)
		p.Rows = append(p.Rows, r)
	}
	return p
}

// fitRow cuts a row's longest text, ending it in "…", until the row is
// within RowBudget bytes. A character costs one to six bytes marshalled (a
// quote two, a control character six), so each round cuts a sixth of what
// is over: no round cuts more than one escape's width past the budget. A
// correction's id is beside the budget: a question's words keep their room
// once it is corrected (BAT-326).
func fitRow(r *api.DigestRow) {
	budget := RowBudget
	if r.Correction != "" {
		budget += len(`"correction":"",`) + len(r.Correction)
	}
	for {
		b, err := canon.Marshal(r)
		over := len(b) - budget
		if err != nil || over <= 0 {
			return
		}
		long := &r.Text
		for _, f := range []*string{&r.Why, &r.Blocks, &r.Move} {
			if len(*f) > len(*long) {
				long = f
			}
		}
		if *long == "" {
			return
		}
		// The cut is made on the text without the "…" a round before
		// added, which the cut adds back.
		text, cutBefore := strings.CutSuffix(*long, "…")
		if !cutBefore {
			over += len("…")
		}
		next := cut(text, len(text)-(over+5)/6)
		if next == *long {
			return
		}
		*long = next
	}
}

// cut keeps at most n bytes of s, at a character's boundary, and ends what
// it cut in "…".
func cut(s string, n int) string {
	if n >= len(s) {
		return s
	}
	n = max(n, 0)
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

// fit cuts the digest to budget bytes: may_also_resolve's rows first,
// whole, its count kept (find-step plan, section 6); the focus line next,
// whole, as the arc parts are cut first (arcs plan, section 5; R239,
// R240); then
// from the end (R170, R481): the mentions part, the ready part, my open
// items, the questions for people, owed, behind, the claims, passed on and
// the answers' three lists, each keeping its
// first row, its count and its call; then the last question for people, and how a question is answered, which
// the reference says too; the header, its claims lines among
// it, the flow paragraph and the warning are never cut. used_bytes is the size it answers.
func fit(d *api.Digest, budget int) error {
	people := d.ForPeople
	if people == nil {
		people = &api.DigestPart{}
	}
	parts := []*api.DigestPart{&d.Answers.Answered, &d.Answers.Waiting, &d.Answers.Superseded, &d.PassedOn, &d.Claims, &d.Behind, &d.Owed,
		people, &d.MyOpenItems, &d.ReadyForMe, &d.Mentions}
	size := func() int {
		d.UsedBytes = budget
		b, err := canon.Marshal(d)
		if err != nil {
			return budget + 1
		}
		return len(b)
	}
	if len(d.MayAlsoResolve.Rows) > 0 && size() > budget && !guardDigestFit.Off() {
		d.MayAlsoResolve.Rows = []api.DigestRow{}
	}
	if d.Focus != "" && size() > budget && !guardDigestFit.Off() {
		d.Focus = ""
	}
	if d.Docs != "" && size() > budget && !guardDigestFit.Off() {
		d.Docs = ""
	}
	if d.Coordinators != "" && size() > budget && !guardDigestFit.Off() {
		d.Coordinators = ""
	}
	for i := len(parts) - 1; i >= 0 && size() > budget && !guardDigestFit.Off(); i-- {
		for len(parts[i].Rows) > 1 && size() > budget {
			parts[i].Rows = parts[i].Rows[:len(parts[i].Rows)-1]
		}
	}
	if len(people.Rows) > 0 && size() > budget && !guardDigestFit.Off() {
		people.Rows = []api.DigestRow{}
	}
	if d.AnswerWith != "" && size() > budget && !guardDigestFit.Off() {
		d.AnswerWith = ""
	}
	n := size()
	if n > budget {
		return fmt.Errorf("the digest's floor is %d bytes, over its %d", n, budget)
	}
	for d.UsedBytes = n; ; d.UsedBytes = n {
		b, err := canon.Marshal(d)
		if err != nil {
			return err
		}
		if len(b) == n {
			return nil
		}
		n = len(b)
	}
}
