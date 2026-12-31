package feed

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/entry"
	"baton/internal/guard"
	"baton/internal/store"
)

// whyWords name, for an event read with addressed_to=me, why it concerns
// the caller when no closer reason does: the kind of object it is about.
var whyWords = map[string]string{
	"ticket":       "your ticket",
	"entry":        "your ticket",
	"decision":     "a decision",
	"wait":         "a wait",
	"item":         "an item",
	proposalObject: "a proposal",
}

// LostNow reads what became of the ticket key that agent actorID lost its
// claim on, nil when it is not lost (BAT-D121): internal/ticket's LostNow,
// wired by internal/app.
type LostNow func(ctx context.Context, q store.Queryer, actorID, key string) (*api.LostTicket, error)

var lostNow LostNow

// UseLostNow sets the read that why names a lost ticket by.
func UseLostNow(f LostNow) { lostNow = f }

var guardReplyWhy = guard.Declare("reply_why",
	"a reply to an entry of the caller's says no more than that it is on a ticket, or that it mentions them")

// Corrects says what correction id of workspace ws corrects: the type of
// the entry at its root, and how that was for me: api.CheckReplied for a
// reply to its entry, an answer to its question or a question it answered,
// entry.AsAsked for an open question it has to answer, entry.AsPeople for
// one it answers for people, api.CheckMention for a mention, "" when it was
// not for me. It is internal/entry's, wired by internal/app.
type Corrects func(ctx context.Context, q store.Queryer, ws int64, id string, me *core.Actor) (typ, as string, err error)

var corrects Corrects

// UseCorrects sets the read that why names a correction by.
func UseCorrects(f Corrects) { corrects = f }

var guardCorrectedWhy = guard.Declare("corrected_why",
	"a correction of a reply or an answer to the caller says no more than that it is on a ticket")

// unnamedWhy is why a question that names no one wakes a coordinator it
// goes to (its event's goes_to).
const unnamedWhy = "a question that names no one, yours as a coordinator"

// correctionOf says what entry id corrects, when it is a correction of an
// entry that was for me; "" when it is not.
func correctionOf(ctx context.Context, db store.Queryer, ws int64, id string, me *core.Actor) (string, error) {
	if corrects == nil || guardCorrectedWhy.Off() {
		return "", nil
	}
	typ, as, err := corrects(ctx, db, ws, id, me)
	switch {
	case err != nil:
		return "", err
	case as == entry.AsAsked:
		return "a correction of a question to you", nil
	case as == entry.AsPeople:
		return "a correction of a question to any person, which you may answer", nil
	case as == api.CheckReplied && typ == api.EntryQuestion:
		return "a correction of a question you answered", nil
	case as == api.CheckReplied && typ == api.EntryAnswer:
		return "a correction of an answer to you", nil
	case as == api.CheckReplied:
		return "a correction of a reply to you", nil
	case as != "":
		return "a correction of " + core.Article(typ) + " that mentions you", nil
	}
	return "", nil
}

// why says why an event addressed to the caller (me, whose audience
// in the event's workspace is to) concerns it, in a word or
// a short phrase that baton wait prints: a question addressed to it or one
// of its parties, an answer to its question, a reply to its entry, a
// correction of one of these or of a mention of it, a mention of it, its
// assignment to a ticket, a ticket that enters review and waits on it, an
// item passed to it or not picked up in time; else what the event is
// about. It reads the recorded payload, an answer's question for its
// asker, and a moved ticket's assignees and claims.
func why(ctx context.Context, db store.Queryer, ws int64, me *core.Actor, to addressees, r row) (string, error) {
	if me == nil {
		return "", nil
	}
	switch r.typ {
	case "entry.appended":
		var p struct {
			Type     string          `json:"type"`
			Fields   api.EntryFields `json:"fields"`
			Mentions []string        `json:"mentions"`
			GoesTo   []string        `json:"goes_to"`
		}
		if err := json.Unmarshal([]byte(r.payload), &p); err != nil {
			return "", fmt.Errorf("event %d: payload: %w", r.seq, err)
		}
		if p.Type == api.EntryQuestion && p.Fields.Addressee != "" && (p.Fields.Addressee == me.Handle || slices.Contains(to.parties, p.Fields.Addressee)) {
			return "a question to you", nil
		}
		if p.Type == api.EntryQuestion && p.Fields.Addressee == core.AudienceAnyHuman && to.questions {
			return "a question to any person, which you may answer", nil
		}
		if p.Type == api.EntryAnswer && p.Fields.Target != "" {
			var asker string
			err := db.QueryRowContext(ctx, "SELECT author_id FROM entry WHERE workspace_id = ? AND id = ?", ws, p.Fields.Target).Scan(&asker)
			if err != nil && !store.IsNoRows(err) {
				return "", err
			}
			if asker == me.ID {
				return "an answer", nil
			}
		}
		if p.Type == api.EntryNote && p.Fields.Target != "" && !guardReplyWhy.Off() {
			var writer string
			err := db.QueryRowContext(ctx, "SELECT author_id FROM entry WHERE workspace_id = ? AND id = ?", ws, p.Fields.Target).Scan(&writer)
			if err != nil && !store.IsNoRows(err) {
				return "", err
			}
			if writer == me.ID {
				return "a reply to you", nil
			}
		}
		if p.Type == api.EntryCorrection {
			if of, err := correctionOf(ctx, db, ws, r.objectID, me); err != nil || of != "" {
				return of, err
			}
		}
		if slices.Contains(p.Mentions, me.Handle) {
			return "a mention", nil
		}
		if slices.Contains(p.GoesTo, me.Handle) {
			return unnamedWhy, nil
		}
	case "entry.state_set":
		// The caller's question, marked answered with an entry written
		// before; or one asked of it, open again; or a correction it was
		// told of, taken back.
		var p struct {
			To     string   `json:"to"`
			GoesTo []string `json:"goes_to"`
		}
		if err := json.Unmarshal([]byte(r.payload), &p); err != nil {
			return "", fmt.Errorf("event %d: payload: %w", r.seq, err)
		}
		if p.To == api.EntryAnswered {
			var asker string
			err := db.QueryRowContext(ctx, "SELECT author_id FROM entry WHERE workspace_id = ? AND id = ?", ws, r.objectID).Scan(&asker)
			if err != nil && !store.IsNoRows(err) {
				return "", err
			}
			if asker == me.ID {
				return "an answer", nil
			}
		}
		if p.To == api.EntryWithdrawn {
			if of, err := correctionOf(ctx, db, ws, r.objectID, me); err != nil || of != "" {
				return of + " was taken back", err
			}
		}
		if p.To == api.EntryOpen {
			var asked string
			err := db.QueryRowContext(ctx, "SELECT COALESCE(addressee, '') FROM entry WHERE workspace_id = ? AND id = ? AND type = 'question'", ws, r.objectID).Scan(&asked)
			if err != nil && !store.IsNoRows(err) {
				return "", err
			}
			if asked != "" && (asked == me.Handle || slices.Contains(to.parties, asked)) {
				return "a question to you", nil
			}
			if asked == core.AudienceAnyHuman && to.questions {
				return "a question to any person, which you may answer", nil
			}
			if slices.Contains(p.GoesTo, me.Handle) {
				return unnamedWhy, nil
			}
		}
	case "ticket.created", "ticket.updated":
		type assignee struct {
			ID string `json:"id"`
		}
		var p struct {
			Assignees []assignee `json:"assignees"`
			Set       struct {
				Assignees []assignee `json:"assignees"`
			} `json:"set"`
			Was struct {
				Assignees []assignee `json:"assignees"`
			} `json:"was"`
		}
		if err := json.Unmarshal([]byte(r.payload), &p); err != nil {
			return "", fmt.Errorf("event %d: payload: %w", r.seq, err)
		}
		mine := func(as []assignee) bool {
			return slices.ContainsFunc(as, func(a assignee) bool { return a.ID == me.ID })
		}
		if mine(p.Assignees) || mine(p.Set.Assignees) && !mine(p.Was.Assignees) {
			return "an assignment", nil
		}
	case "ticket.transitioned", "ticket.state_remapped":
		// A move names its ticket's assignees, its holder, and those the
		// review it asks for waits on (BAT-240): the caller is one of the
		// last when it is neither of the others.
		var own int
		err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM ticket_assignee WHERE workspace_id = ? AND ticket_id = ? AND actor_id = ?)
			+ (SELECT COUNT(*) FROM claim WHERE workspace_id = ? AND ticket_id = ? AND actor_id = ? AND taken_at <= ? AND (ended_at IS NULL OR ended_at >= ?))`,
			ws, r.objectID, me.ID, ws, r.objectID, me.ID, r.at, r.at).Scan(&own)
		if err != nil {
			return "", err
		}
		if own == 0 {
			return "a review for you", nil
		}
	case "claim.expired", "claim.revoked", "claim.returned":
		// The caller's own claim ran out or ended with its session, or its
		// ticket went back to ready after that (BAT-D121): what became of
		// the ticket since, as the caller reads it.
		var p struct {
			Ticket  string `json:"ticket"`
			Actor   string `json:"actor"`
			MovedTo string `json:"moved_to"`
		}
		if err := json.Unmarshal([]byte(r.payload), &p); err != nil {
			return "", fmt.Errorf("event %d: payload: %w", r.seq, err)
		}
		if p.Actor == me.ID {
			if lostNow != nil {
				l, err := lostNow(ctx, db, me.ID, p.Ticket)
				if err != nil {
					return "", err
				}
				if l != nil {
					return l.Line(), nil
				}
			}
			if r.typ == "claim.revoked" {
				return "your claim on " + p.Ticket + " ended with your session", nil
			}
			where := ""
			if p.MovedTo != "" {
				where = ", and it is back in " + p.MovedTo
			}
			return "your claim on " + p.Ticket + " lapsed" + where + ": claim it again if you are still on it, or leave it", nil
		}
	case "pickup.passed", "pickup.told":
		// An item an agent did not pick up in time: sent on to the caller,
		// its agent's person; else the caller's own item, or the item it
		// asked, or the person told of it.
		var p struct {
			Person string `json:"person"`
		}
		if err := json.Unmarshal([]byte(r.payload), &p); err != nil {
			return "", fmt.Errorf("event %d: payload: %w", r.seq, err)
		}
		if r.typ == "pickup.passed" && p.Person == me.Handle {
			return "passed to you", nil
		}
		return "not picked up", nil
	}
	return whyWords[r.objectType], nil
}
