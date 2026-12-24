package ticket

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/workflow"
)

// verdictReady is the review verdict review_by_other passes on.
const verdictReady = "READY"

// reviewedByOther finds the reviews that review_by_other passes on (the
// design's independent review; slice 3 plan, ruling 5; R305): READY review
// entries written since the ticket entered its state, the newest first,
// one for each kind. The actor kind's is by an actor that held no claim on
// the ticket at or after its work began, so none of the working agent's
// sessions counts; the session kind's is by a session that held none then,
// so the working agent's other session counts. Its work began when it last
// moved into an active state from outside one, or straight into review
// (workBegan); a claim counts while it is live or when it ended at or after
// then, so a claim a command ends as it moves the ticket in counts. A move
// straight into review needs no claim, so its actor and session count as
// having held the ticket (BAT-D102). A review that names no session is
// judged by its actor under both. It reads nothing unless an edge out of
// the ticket's state requires a review, and answers "" for a kind no
// review qualifies for.
func reviewedByOther(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, tk *row) (reviewsFound, error) {
	var found reviewsFound
	if cfg == nil || !reviewGated(cfg, tk.State) {
		return found, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT id, author_id, author_session_id, fields FROM entry
		WHERE workspace_id = ? AND ticket_id = ? AND type = ? AND created_seq > ? ORDER BY created_seq DESC`,
		ws, tk.ID, api.EntryReview, tk.StateEnteredSeq)
	if err != nil {
		return found, err
	}
	type review struct{ id, author, session string }
	var ready []review
	for rows.Next() {
		var r review
		var fields string
		if err := rows.Scan(&r.id, &r.author, &r.session, &fields); err != nil {
			rows.Close()
			return found, err
		}
		var f reviewVerdict
		if json.Unmarshal([]byte(fields), &f) == nil && f.Verdict == verdictReady {
			ready = append(ready, r)
		}
	}
	if err := rows.Close(); err != nil {
		return found, err
	}
	if err := rows.Err(); err != nil || len(ready) == 0 {
		return found, err
	}
	began, err := workBegan(ctx, q, ws, cfg, tk.ID)
	if err != nil {
		return found, err
	}
	held := func(column, id, skipper string) (bool, error) {
		if skipper != "" && id == skipper && !guardReviewSkipper.Off() {
			return true, nil
		}
		var n int
		err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM claim WHERE workspace_id = ? AND ticket_id = ? AND `+column+` = ?
			AND (ended_at IS NULL OR ended_at >= ?)`, ws, tk.ID, id, began.at).Scan(&n)
		return n > 0, err
	}
	for _, r := range ready {
		byActor, err := held("actor_id", r.author, began.actor)
		if err != nil {
			return found, err
		}
		bySession := byActor
		if r.session != "" {
			if bySession, err = held("session_id", r.session, began.session); err != nil {
				return found, err
			}
		}
		if found.actor == "" && !byActor {
			found.actor = r.id
		}
		if found.session == "" && !bySession {
			found.session = r.id
		}
		if found.actor != "" {
			break
		}
	}
	return found, nil
}

// reviewsFound are the reviews review_by_other passes on, by kind: actor
// for true, session for "session" (R305); "" when none qualifies.
type reviewsFound struct{ actor, session string }

// edgeReviewKind is the kind of review edge requires, "" for none or no edge.
func edgeReviewKind(edge *workflow.Transition) string {
	if edge == nil {
		return ""
	}
	return edge.Guards.ReviewKind()
}

// reviewFix is review_required's fix on edge for a, saying which kind of
// review counts (R305); then follows the review.submit. When a's own
// connection lacks write, review.submit's scope, it says the reviewer's
// connection needs it and where an admin adds it (BAT-122), and leaves
// out a's own second session, which could not submit one.
func reviewFix(a *core.Actor, edge *workflow.Transition, then string) string {
	lacks := a != nil && a.ConnectionID != "" && a.Scopes != nil && !slices.Contains(a.Scopes, registry.Write.String()) &&
		!guardReviewFixScope.Off()
	scope := ""
	if lacks {
		scope = "; the reviewer's connection needs the write scope, which review.submit needs and yours lacks (an admin adds it on the web: Team, then the agent, then its connections)"
	}
	if edgeReviewKind(edge) == workflow.ReviewBySession {
		from := "another agent's, a person's, or your own second session's (baton session start --name review)"
		if lacks {
			from = "another agent's or a person's"
		}
		return "Submit a READY review (review.submit) from a session that has not held the ticket since its work began: " + from + then + scope + "; a person in a web session may move past it, on the record, with confirm_review."
	}
	return "Ask someone who has not held the ticket since its work began to submit a READY review (review.submit)" + then + scope + "; a person in a web session may move past it, on the record, with confirm_review."
}

// guardReviewFixScope is review_required's scope words (BAT-122).
var guardReviewFixScope = guard.Declare("review_fix_scope",
	"review_required's fix never says that the reviewer's connection needs the write scope, even when the caller's own connection lacks it")

// reviewVerdict is the part of a review entry's fields review_by_other
// reads: its verdict, which only review.submit writes.
type reviewVerdict struct {
	Verdict string `json:"verdict"`
}

// reviewGated reports whether an edge out of state requires
// review_by_other.
func reviewGated(cfg *workflow.Config, state string) bool {
	for _, e := range cfg.Workflow.Transitions {
		if e.Guards.ReviewKind() != "" && slices.Contains(e.From, state) {
			return true
		}
	}
	return false
}

// began is when a ticket's work began, and, when that was a move straight
// into review, the move's actor and session: they did the work with no
// claim (BAT-D102).
type began struct {
	at, seq        int64
	actor, session string
}

// workBegan is when the ticket's work began: its newest ticket.transitioned
// event that moved it into an active state from a state that is not one, or
// into a review state from a state that is neither active nor review (a
// finished ticket going straight to review), by the config's categories,
// computed on read (slice 3 plan, ruling 17). It is at 0 when no event did,
// so every claim on the ticket counts.
func workBegan(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, ticketID string) (began, error) {
	of, err := worksBegan(ctx, q, ws, map[string]*workflow.Config{ticketID: cfg}, []string{ticketID})
	return of[ticketID], err
}

// worksBegan is workBegan of each of workspace ws's tickets ids, by id,
// each under its own type's workflow in cfgs.
func worksBegan(ctx context.Context, q store.Queryer, ws int64, cfgs map[string]*workflow.Config, ids []string) (map[string]began, error) {
	out := make(map[string]began, len(ids))
	err := store.EachIn(ctx, q, `SELECT object_id, seq, at, actor_id, actor_session_id, payload FROM event
		WHERE workspace_id = ? AND type || '' = ? AND object_id IN (?...)`, []any{ws, EventTransitioned}, ids, func(rows *sql.Rows) error {
		var id, payload string
		var b began
		if err := rows.Scan(&id, &b.seq, &b.at, &b.actor, &b.session, &payload); err != nil {
			return err
		}
		if b.seq <= out[id].seq {
			return nil // a newer move began it
		}
		var p struct {
			From string `json:"from"`
			To   string `json:"to"`
		}
		if json.Unmarshal([]byte(payload), &p) != nil {
			return nil
		}
		is := func(state, category string) bool {
			s, ok := cfgs[id].StateByName(state)
			return ok && s.Category == category
		}
		fromWork := is(p.From, workflow.CategoryActive) || is(p.From, workflow.CategoryReview)
		switch {
		case is(p.To, workflow.CategoryActive) && !is(p.From, workflow.CategoryActive):
			out[id] = began{at: b.at, seq: b.seq}
		case is(p.To, workflow.CategoryReview) && !fromWork && !guardReviewSkipper.Off():
			out[id] = b
		}
		return nil
	})
	return out, err
}

// guardReviewSkipper is review_by_other's rule for a move straight into
// review (BAT-D102).
var guardReviewSkipper = guard.Declare("review_skipper",
	"review_by_other passes on a READY review by the actor or session that moved the ticket straight into review with no claim")

// selfReviewedSeq is the ticket's self-reviewed mark after a move whose
// event p records at seq, from its mark before, was: a person's
// confirmation past review_by_other sets it to the move; a move that
// passed on a READY review ends it; any other move keeps it. The replay
// check derives it the same way.
func selfReviewedSeq(p *transitionedPayload, was, seq int64) int64 {
	switch {
	case p.SelfReviewed:
		return seq
	case p.Review != "":
		return 0
	}
	return was
}
