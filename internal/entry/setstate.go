package entry

import (
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

var guardMarkedAudience = guard.Declare("marked_answered_audience",
	"marking a question answered with an entry already written tells its asker nothing: no wake, and no news")

// movesOf lists the moves an entry's type has, from its current or open
// state (slice 2a plan, section 2): every type but decision may be
// withdrawn or superseded; a question may be answered; a finding resolved
// or declined. A decision entry has none: only a later decision or an
// override touches it (I13).
func movesOf(typ string) []string {
	switch typ {
	case api.EntryDecision:
		return nil
	case api.EntryQuestion:
		return []string{api.EntryAnswered, api.EntryWithdrawn, api.EntrySuperseded}
	case api.EntryFinding:
		return []string{api.EntryResolved, api.EntryDeclined, api.EntryWithdrawn, api.EntrySuperseded}
	}
	return []string{api.EntryWithdrawn, api.EntrySuperseded}
}

// needsOf is what a move must send.
func needsOf(to string) []string {
	switch to {
	case api.EntryResolved:
		return []string{"resolution"}
	case api.EntryDeclined:
		return []string{"reason"}
	case api.EntrySuperseded:
		return []string{"superseded_by"}
	case api.EntryAnswered:
		return []string{"answer"}
	}
	return []string{}
}

// whoCanMove names who may make a move (slice 2a plan, section 2): resolve,
// any writer; decline, the finding's author, a human, or a role
// grants.finding_decline names; withdraw, the author; supersede, the author
// or a human; answered, the asker or the one asked (D60 B): the addressee,
// the person it was also sent on to (sentTo), a holder of its role, or a
// human for any_human, and any writer for a question that names no one, as
// any writer's answer closes it.
func whoCanMove(to, author, addressee, person string, cfg *workflow.Config) problem.WhoCan {
	switch to {
	case api.EntryAnswered:
		w := problem.WhoCan{Actors: []string{author}}
		switch {
		case guardAnsweredByAsked.Off() || addressee == "" && guardUnnamedMarked.Off():
		case addressee == "":
			return problem.WhoCan{Access: []string{"admin", "member", "agent"}, Actors: []string{}}
		case addressee == "any_human":
			w.Kind = core.KindHuman
		case strings.HasPrefix(addressee, "role:"):
			w.Roles = []string{strings.TrimPrefix(addressee, "role:")}
		case addressee != author:
			w.Actors = append(w.Actors, addressee)
			if person != "" && person != author {
				w.Actors = append(w.Actors, person)
			}
		}
		return w
	case api.EntryResolved:
		return problem.WhoCan{Access: []string{"admin", "member", "agent"}, Actors: []string{}}
	case api.EntryDeclined:
		w := problem.WhoCan{Kind: core.KindHuman, Actors: []string{author}}
		if cfg.Grants != nil && len(cfg.Grants.FindingDecline) > 0 {
			w.Roles = append([]string(nil), cfg.Grants.FindingDecline...)
		}
		return w
	case api.EntrySuperseded:
		return problem.WhoCan{Kind: core.KindHuman, Actors: []string{author}}
	}
	return problem.WhoCan{Actors: []string{author}}
}

// askedOf says whether a is the one a question asks (D60 B): its addressee
// by handle, or its person once it was sent on to them (sentToPerson), a
// holder of its role, or any human for any_human, which a
// coordinator answers for people while the questions power is on; one that
// names no one asks whoever may answer it (mayAnswerUnnamed), whoever it
// goes to.
func askedOf(c *core.Cmd, a *core.Actor, q *entry, cfg *workflow.Config) (bool, error) {
	id, addressee := q.ID, q.Addressee
	switch {
	case addressee == "":
		return mayAnswerUnnamed(a, q) && !guardUnnamedMarked.Off(), nil
	case addressee == "any_human":
		return a.Kind == core.KindHuman || cfg != nil && !guardCoordQuestions.Off() && c.ActsForPeople(cfg, workflow.PowerQuestions), nil
	case strings.HasPrefix(addressee, "role:"):
		held, err := heldRoles(c.Ctx, c.Q, a, c.WS)
		if err != nil {
			return false, err
		}
		return contains(held, strings.TrimPrefix(addressee, "role:")), nil
	}
	if a.Handle == addressee {
		return true, nil
	}
	return sentToPerson(c.Ctx, c.Q, c.WS, id, a.ID)
}

// askedName is a question's addressee as a refusal names it.
func askedName(addressee string) string {
	switch addressee {
	case "":
		return "no one named"
	case "any_human":
		return "any human"
	}
	return addressee
}

// reopenWindow is how long whoever marked a question answered may take it
// back to open (Undo, replies-needs.html B), in milliseconds; its asker
// may at any time.
const reopenWindow = int64(10 * 60 * 1000)

// reopens reports whether e is an answered question, whose one move is
// back to open.
func reopens(e *entry) bool { return e.Type == api.EntryQuestion && e.State == api.EntryAnswered }

// whoCanReopen names who may take an answered question back to open: its
// asker, and whoever marked it answered (marker, by handle) until 10
// minutes after markedAt.
func whoCanReopen(asker, marker string, markedAt, now int64) problem.WhoCan {
	w := problem.WhoCan{Actors: []string{asker}}
	if marker != "" && marker != asker && now-markedAt <= reopenWindow {
		w.Actors = append(w.Actors, marker)
	}
	return w
}

// setTarget is what entry.set_state's phases share.
type setTarget struct {
	ref    *ticket.Ref
	cfg    *workflow.Config
	e      *entry
	author string
	// marker is who closed the entry, by handle: for an answered
	// question, who marked it answered.
	marker string
	// other is the entry the move names: a resolution's, the superseder,
	// or the accepted answer; nil when it names none or none is found.
	other *entry
	// asked is the project's open question marked sort_steps, and askedTo
	// whom it goes, read when another so marked goes back to open.
	asked, askedTo string
}

func setStateHandler() core.Write[api.EntrySetStateIn, setTarget, api.EntrySetStateOut] {
	return core.Write[api.EntrySetStateIn, setTarget, api.EntrySetStateOut]{
		Load: func(c *core.Cmd, in *api.EntrySetStateIn) (*setTarget, error) {
			ref, err := ticket.LoadRef(c, in.Key)
			if err != nil {
				return nil, err
			}
			e, err := loadOne(c.Ctx, c.Q, c.WS, ref.ID, in.ID)
			if err != nil {
				return nil, err
			}
			if e == nil {
				return nil, problem.NotFound("Entry " + in.ID + " of " + in.Key)
			}
			c.SetTarget(ObjectType, e.ID, "Entry "+e.ID)
			cfg, err := loadConfig(c.Ctx, c.Q, c.WS)
			if err != nil {
				return nil, err
			}
			t := &setTarget{ref: ref, cfg: cfg, e: e}
			d, err := loadDetails(c.Ctx, c.Q, c.WS, []string{e.ID}, false)
			if err != nil {
				return nil, err
			}
			if x := d[e.ID]; x != nil {
				t.author, t.marker = handleOf(x.actor), x.closedBy
			}
			b := &in.Body
			other := ""
			if b.State == api.EntryOpen && e.Fields.SortSteps {
				if t.asked, t.askedTo, err = openSortAsk(c, ref.ID); err != nil {
					return nil, err
				}
			}
			switch b.State {
			case api.EntryResolved:
				if b.Resolution != nil {
					other = b.Resolution.Entry
				}
			case api.EntrySuperseded:
				other = b.SupersededBy
			case api.EntryAnswered:
				other = b.Answer
			}
			if other != "" {
				if t.other, err = loadOne(c.Ctx, c.Q, c.WS, ref.ID, other); err != nil {
					return nil, err
				}
			}
			return t, nil
		},
		// Stage 7: a decision entry never moves; a move its type has is
		// made only by whom it names (403 not_author, with who_can).
		Authorize: func(c *core.Cmd, in *api.EntrySetStateIn, t *setTarget) error {
			if t.e.Type == api.EntryDecision && !guardReservedDecision.Off() {
				p := problem.New(problem.CodeReservedEntryType,
					fmt.Sprintf("%s is a decision entry; only a later decision or an override changes it (I13).", t.e.ID), "")
				p.Field = "state"
				return p
			}
			if t.e.Type == api.EntryReview {
				p := problem.New(problem.CodeReservedEntryType,
					fmt.Sprintf("%s is a review entry, which never moves; its findings move one by one.", t.e.ID),
					"Submit a new review with review.submit, or move one of its findings.")
				p.Field = "state"
				return p
			}
			to := in.Body.State
			if to == api.EntryOpen {
				// Only an answered question moves back to open; stage 10
				// refuses any other.
				if !reopens(t.e) || guardAnsweredReopen.Off() {
					return nil
				}
				a := c.Actor
				if a.ID == t.e.AuthorID || (a.ID == t.e.ClosedBy && c.Now-t.e.ClosedAt <= reopenWindow) {
					return nil
				}
				marker := t.marker
				if marker == "" {
					marker = "unknown"
				}
				return problem.NotAuthor(fmt.Sprintf("Taking an answered question back to open is for its asker (%s), or for whoever marked it answered (%s) within 10 minutes of marking it; %s is not one.",
					t.author, marker, a.Handle), whoCanReopen(t.author, t.marker, t.e.ClosedAt, c.Now))
			}
			if !contains(movesOf(t.e.Type), to) || guardEntryAuthority.Off() {
				return nil
			}
			// An entry already closed moves for no one: stage 10 says so
			// (transition_not_allowed), rather than naming its author as
			// able to.
			if !t.e.open() && !guardClosedBeforeAuthor.Off() {
				return nil
			}
			a := c.Actor
			mine := a.ID == t.e.AuthorID
			ok := true
			switch to {
			case api.EntryDeclined:
				ok = mine || a.Kind == core.KindHuman
				if !ok && t.cfg.Grants != nil && len(t.cfg.Grants.FindingDecline) > 0 {
					held, err := heldRoles(c.Ctx, c.Q, a, c.WS)
					if err != nil {
						return err
					}
					for _, r := range t.cfg.Grants.FindingDecline {
						ok = ok || contains(held, r)
					}
				}
			case api.EntryWithdrawn:
				ok = mine
			case api.EntryAnswered:
				ok = mine
				if !ok && !guardAnsweredByAsked.Off() {
					var err error
					if ok, err = askedOf(c, a, t.e, t.cfg); err != nil {
						return err
					}
				}
			case api.EntrySuperseded:
				ok = mine || a.Kind == core.KindHuman
			}
			if ok {
				return nil
			}
			author := t.author
			if author == "" {
				author = "unknown"
			}
			rule := map[string]string{
				api.EntryDeclined:   "Declining a finding is for its author (%s), a human, or a role the config grants finding_decline",
				api.EntryWithdrawn:  "Withdrawing an entry is for its author (%s)",
				api.EntrySuperseded: "Superseding an entry is for its author (%s) or a human",
			}[to]
			detail := fmt.Sprintf(rule+"; %s is not one.", author, a.Handle)
			if to == api.EntryAnswered {
				detail = fmt.Sprintf("Marking a question answered is for its asker (%s) or the one asked (%s); %s is not one.", author, askedName(t.e.Addressee), a.Handle)
			}
			_, person, err := sentTo(c.Ctx, c.Q, c.WS, t.e.ID)
			if err != nil {
				return err
			}
			return problem.NotAuthor(detail, whoCanMove(to, t.author, t.e.Addressee, person, t.cfg))
		},
		Version: func(c *core.Cmd, in *api.EntrySetStateIn, t *setTarget) error {
			if err := c.CheckVersion(in.Body.ExpectedVersion, t.e.Version,
				api.EntryRef{ID: t.e.ID, Type: t.e.Type, State: t.e.State, Version: t.e.Version, Number: t.e.number()}); err != nil {
				return err
			}
			if in.Body.State != api.EntryAnswered {
				return nil
			}
			return asRead(c, t.e, in.Body.AsRead, "as_read")
		},
		Rules: func(c *core.Cmd, in *api.EntrySetStateIn, t *setTarget, v *core.Violations) {
			setRules(in, t, v)
		},
		Apply: func(c *core.Cmd, in *api.EntrySetStateIn, t *setTarget) (*api.EntrySetStateOut, error) {
			b, e := &in.Body, t.e
			next := e.Version + 1
			pl := stateSetPayload{Ticket: t.ref.Key, From: e.State, To: b.State, AsCoordinator: c.ActedForPeople()}
			var res *api.Resolution
			switch b.State {
			case api.EntryResolved:
				res = b.Resolution
			case api.EntryAnswered:
				res = &api.Resolution{Entry: b.Answer}
				pl.Answer = b.Answer
			case api.EntrySuperseded:
				pl.SupersededBy = b.SupersededBy
			}
			if b.State == api.EntryResolved {
				pl.Resolution = b.Resolution
			}
			if b.State == api.EntryDeclined || b.State == api.EntryWithdrawn {
				pl.Reason = b.Reason
			}
			// A question marked answered with an entry already written tells
			// its asker, as an answer does (appendAudience): the session of an
			// agent that asked it too, when another of the agent marks it.
			var audience []string
			if b.State == api.EntryAnswered && e.Type == api.EntryQuestion && e.AuthorID != "" && (e.AuthorID != c.Actor.ID || otherSession(e, c.Actor.SessionID)) && !guardMarkedAudience.Off() {
				audience = []string{core.AudienceActor + e.AuthorID}
			}
			if b.State == api.EntryOpen {
				var err error
				if audience, err = reopenedAudience(c, e, &pl); err != nil {
					return nil, err
				}
			}
			if b.State == api.EntryWithdrawn && e.Type == api.EntryCorrection {
				var err error
				if audience, err = takenBackAudience(c, e); err != nil {
					return nil, err
				}
			}
			seq, err := c.Emit(core.EventIn{Type: EventStateSet, ObjectType: ObjectType, ObjectID: e.ID, VersionAfter: next,
				TicketIDs: []string{t.ref.ID}, Payload: pl, Audience: audience})
			if err != nil {
				return nil, err
			}
			var resJSON any
			if res != nil {
				resJSON = string(canon.MustMarshal(res))
			}
			by := c.Actor.ID
			// Back to open, the question lets its answer go and is no
			// longer closed.
			var closedAt, closedBy any = c.Now, by
			if b.State == api.EntryOpen {
				closedAt, closedBy = nil, nil
			}
			r, err := c.Q.ExecContext(c.Ctx, `UPDATE entry SET state = ?, resolution = ?, reason = ?, superseded_by = ?, closed_at = ?,
				closed_by = ?, version = ?, updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND version = ?`,
				b.State, resJSON, nullable(pl.Reason), nullable(pl.SupersededBy), closedAt, closedBy, next, c.Now, by, c.WS, e.ID, e.Version)
			if err := oneRow(r, err, e.ID); err != nil {
				return nil, err
			}
			if pl.Reason != "" {
				if err := ticket.CopyText(c, ticket.TextEntry, t.ref.ID, e.ID); err != nil {
					return nil, err
				}
			}
			if b.State == api.EntryOpen && reopens(e) && by == e.AuthorID && !guardReopenAside.Off() {
				if err := setAnswerAside(c, e); err != nil {
					return nil, err
				}
			}
			if err := ticket.Touch(c, t.ref.ID, seq, false); err != nil {
				return nil, err
			}
			if b.State == api.EntryWithdrawn && e.Type == api.EntryCorrection {
				if err := currentAgain(c, t.ref.Key, e); err != nil {
					return nil, err
				}
			}
			// A current entry that leaves current, or one that returns to
			// it, changes its ticket's profile.
			if err := ticket.Index(c, t.ref.ID); err != nil {
				return nil, err
			}
			if e.Type == api.EntryQuestion {
				if err := questionMoved(c, e.ID, b.State, seq); err != nil {
					return nil, err
				}
			}
			// A blocker leaving open may let a READY review approve the
			// ticket (BAT-249).
			if e.Type == api.EntryFinding && b.State != api.EntryOpen {
				if err := ticket.ApproveByReviewOnFinding(c, t.ref.Key); err != nil {
					return nil, err
				}
			}
			var untold []problem.Violation
			if b.State == api.EntryAnswered {
				if untold, err = asReadUntold(c, e, b.AsRead); err != nil {
					return nil, err
				}
			}
			return &api.EntrySetStateOut{Warnings: untold, Entry: api.EntryRef{ID: e.ID, Type: e.Type, State: b.State, Version: next, Number: e.number()},
				EventSeq: seq}, nil
		},
	}
}

// setAnswerAside is answered question e's asker taking it back to open
// (R306): in the move's transaction, the asker's question read marker
// moves to the time the answer it lets go was written, as You asked's
// Reopen of a reply moves it, so the answer is set aside and only a newer
// reply shows (internal/needs, asked_reply_aside). Forward only, as
// read_marker.set moves a marker; by web, API or CLI alike.
func setAnswerAside(c *core.Cmd, e *entry) error {
	if e.Resolution == nil || e.Resolution.Entry == "" {
		return nil
	}
	_, err := c.Q.ExecContext(c.Ctx, `INSERT INTO read_marker (actor_id, workspace_id, scope, object, check_at, check_id, updated_at)
		SELECT ?, ?, ?, ?, created_at, ?, ? FROM entry WHERE workspace_id = ? AND id = ?
		ON CONFLICT (actor_id, workspace_id, scope, object) DO UPDATE SET check_at = excluded.check_at, check_id = excluded.check_id,
		updated_at = excluded.updated_at WHERE COALESCE(read_marker.check_at, 0) < excluded.check_at`,
		e.AuthorID, c.WS, "question", e.ID, e.ID, c.Now, c.WS, e.Resolution.Entry)
	return err
}

// setRules reports what stage 10 finds broken in a move, at once: a move
// the type lacks, or one from a state already left (422
// transition_not_allowed, listing the type's moves); what the move needs
// (422 required_fields_missing); and an entry it names that is not this
// ticket's, or not what the move takes (422 invalid_reference).
func setRules(in *api.EntrySetStateIn, t *setTarget, v *core.Violations) {
	b, e, key := &in.Body, t.e, t.ref.Key
	moves, from := movesOf(e.Type), e.open()
	if reopens(e) {
		// An answered question's one move is back to open (Undo,
		// replies-needs.html B).
		moves, from = []string{api.EntryOpen}, true
	}
	if !contains(moves, b.State) || !from {
		detail := fmt.Sprintf("%s entry moves from %s to %s.", core.CapitalArticle(e.Type), firstState(e.Type), strings.Join(moves, ", "))
		switch {
		case !from:
			detail = fmt.Sprintf("%s is %s already; %s entry moves only from %s.", e.ID, e.State, core.Article(e.Type), firstState(e.Type))
		case reopens(e):
			detail = fmt.Sprintf("%s is answered already; an answered question moves only back to open.", e.ID)
		case b.State == e.State:
			detail = fmt.Sprintf("%s is %s already.", e.ID, e.State)
		case !contains(moves, b.State):
			detail = fmt.Sprintf("%s entry cannot move to %s; it moves to %s.", core.CapitalArticle(e.Type), b.State, strings.Join(moves, ", "))
		}
		p := problem.TransitionNotAllowed(detail, e.State, b.State, moves)
		p.Fix = "Make one of the moves listed in allowed; entry.get names who may make each."
		v.Add(p)
		return
	}
	if b.State == api.EntryOpen && !t.cfg.ForType(t.ref.Type).IsOpen(t.ref.State) {
		// Its ticket's close left it answered; an open question on a
		// closed ticket is what closing the ticket ends (R209).
		p := problem.TransitionNotAllowed(fmt.Sprintf("%s is %s; its answered questions go back to open once the ticket is open again.", key, t.ref.State),
			e.State, b.State, moves)
		p.Fix = "Move the ticket back to an open state first; then take the question back to open."
		v.Add(p)
		return
	}
	if b.State == api.EntryOpen && t.asked != "" && !guardSortStepsOnce.Off() {
		v.Add(alreadyAsked(key, t.asked, t.askedTo, "state"))
		return
	}
	missing := func(field, detail string) {
		p := problem.New(problem.CodeRequiredFieldsMissing, detail, "Resend with "+field+".")
		p.Field, p.Violations = field, []problem.Violation{{Code: problem.CodeRequiredFieldsMissing, Field: field, Detail: detail}}
		v.Add(p)
	}
	invalid := func(field, detail, fix string) {
		p := problem.InvalidReference(detail, fix)
		p.Field = field
		v.Add(p)
	}
	switch b.State {
	case api.EntryResolved:
		r := b.Resolution
		n := 0
		if r != nil {
			for _, s := range []string{r.URL, r.Revision, r.Entry} {
				if s != "" {
					n++
				}
			}
		}
		switch {
		case guardResolveLink.Off():
		case n != 1:
			missing("resolution", "Resolving a finding names what resolved it: exactly one of a web address (url), a revision or an entry of the ticket.")
		case r.Entry != "" && t.other == nil:
			invalid("resolution.entry", fmt.Sprintf("resolution.entry names %s, which is no entry of %s.", r.Entry, key),
				"Name an entry of this ticket, a revision or a web address.")
		case r.Entry == "" || guardResolveNewer.Off():
		case r.Entry == e.ID || t.other.CreatedSeq <= e.CreatedSeq:
			invalid("resolution.entry", fmt.Sprintf("resolution.entry names %s, which is not newer than %s; what resolved a finding came after it.", r.Entry, e.ID),
				"Name an entry appended after the finding (the fix's evidence, say), a revision or a web address.")
		case t.other.State == api.EntryWithdrawn:
			invalid("resolution.entry", fmt.Sprintf("resolution.entry names %s, which its author withdrew.", r.Entry),
				"Name an entry that stands, a revision or a web address.")
		}
	case api.EntryDeclined:
		if workflow.Blank(b.Reason) && !guardDeclineReason.Off() {
			missing("reason", "Declining a finding says why: send a reason.")
		}
	case api.EntrySuperseded:
		switch {
		case b.SupersededBy == "":
			missing("superseded_by", "Superseding an entry names the newer entry of the ticket that supersedes it.")
		case t.other == nil:
			invalid("superseded_by", fmt.Sprintf("superseded_by names %s, which is no entry of %s.", b.SupersededBy, key),
				"Name a newer entry of this ticket.")
		case t.other.CreatedSeq <= e.CreatedSeq:
			invalid("superseded_by", fmt.Sprintf("%s is not newer than %s; only a newer entry supersedes it.", b.SupersededBy, e.ID),
				"Name an entry appended after this one.")
		case e.State != api.EntryOpen || guardSupersedeSameType.Off():
		case t.other.Type != e.Type || t.other.State == api.EntryWithdrawn:
			// An open finding or question is superseded only by a newer one
			// that restates it, so no_open is never cleared without a
			// record of why (the review of slice 2a).
			invalid("superseded_by", fmt.Sprintf("%s is %s %s; an open %s is superseded only by a newer %s that stands.", b.SupersededBy, core.Article(t.other.State), t.other.Type, e.Type, e.Type),
				fmt.Sprintf("Name a newer %s that restates it; otherwise %s.", e.Type, closeOtherwise(e.Type)))
		}
	case api.EntryAnswered:
		switch {
		case b.Answer == "":
			missing("answer", "Marking a question answered names what answered it: send answer, the id of an entry written since the question.")
		case !guardAnsweredAnyEntry.Off() && (t.other == nil || t.other.CreatedSeq <= e.CreatedSeq || t.other.State == api.EntryWithdrawn):
			// Any entry written since, of any type (D60): what was said
			// already closes the question; nothing is retyped.
			invalid("answer", fmt.Sprintf("answer names %s, which is no entry of %s written since %s.", b.Answer, key, e.ID),
				"Name an entry of this ticket written since the question, by anyone but its asker and not withdrawn: an answer, a note, a status or any other. For an agent's question that names no one, another session of the agent counts too.")
		case guardAnsweredAnyEntry.Off() && (t.other == nil || t.other.Type != api.EntryAnswer || t.other.Target != e.ID):
			invalid("answer", fmt.Sprintf("answer names %s, which is no answer to %s.", b.Answer, e.ID),
				"Name an answer to this question: entry.get lists them under answers.")
		case t.other.AuthorID == e.AuthorID && !otherSession(e, t.other.AuthorSession) && !guardAskerSelfAnswer.Off():
			invalid("answer", fmt.Sprintf("answer names %s, the asker's own reply; a question is answered by someone else.", b.Answer),
				"Accept another member's answer, or, for an agent's question that names no one, that of another session of the agent; or withdraw the question (state withdrawn) if it no longer needs one.")
		}
	}
}

// closeOtherwise says how an open finding or question closes other than by
// a restatement.
func closeOtherwise(typ string) string {
	if typ == api.EntryQuestion {
		return "have it answered, or withdraw it if you asked it"
	}
	return "resolve it, naming what resolved it, or decline it with a reason"
}

// firstState is the state a type's entries start in.
func firstState(typ string) string {
	if typ == api.EntryQuestion || typ == api.EntryFinding {
		return api.EntryOpen
	}
	return api.EntryCurrent
}
