package feed

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/entry"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
)

var (
	feedAddressed = guard.Declare("addressed_to",
		"addressed_to=me keeps every event of the workspace, not only those stamped for the caller, its roles or any human")
	feedArcsApprovers = guard.Declare("audience_arcs_approvers",
		"addressed_to=me leaves out the events addressed to the arcs approvers, so an approver misses an arc's approval wait")
	feedCoordQuestions = guard.Declare("audience_coord_questions",
		"addressed_to=me leaves out, for a coordinator that answers for people, the questions asked of any person, so its baton wait sleeps on while needs.get lists them")
	feedFound = guard.Declare("feed_found_by_index",
		"on SQLite, a page of a decision's events, or of some types, walks the workspace's every event for them")
	feedTicketFrom = guard.Declare("feed_ticket_from",
		"a page of a ticket's events looks for them among the events before the ticket was made")
	feedOwnCorrection = guard.Declare("corrected_own_class",
		"whoever corrects a question to any person, or to a role they hold, is told of their own correction, and of taking it back")
	feedFocusByTicket = guard.Declare("feed_focus_by_ticket",
		"event.read by ticket leaves out the versions of the focus that move the project, so its page never says that it was paused")
	feedNewest = guard.Declare("feed_newest",
		"event.read with order=newest begins at the oldest event as without it, so a long project's page tells its first moves and not its last")
	feedFilters = guard.Declare("feed_filters",
		"event.read and event.list ignore decision=, actor_kind= and exclude_self=, so a filtered long-poll wakes on any event")
)

// decisionPattern is a decision's key (PA-D7).
var decisionPattern = regexp.MustCompile(api.PatternDecision)

// filter is what narrows a read, shared by event.read and event.list: the
// event types and prefixes, the decision, the actor's kind, the caller's own
// events left out, and the audience (addressed_to=me). An event's audience
// only narrows what the caller may read: every read is of a workspace in the
// caller's scope, checked before and while it waits.
type filter struct {
	// types are exact event types; prefixes end in "." (from "ticket.*").
	types, prefixes []string
	// decisionKey names the decision filter (PA-D7); decisionWS is its
	// workspace's key and decisionNo its number. decisionID is its row's
	// id, found once the scope is checked.
	decisionKey, decisionWS string
	decisionNo              int64
	decisionID              string
	decisionWSID            int64
	actorKind               string
	// self is the caller's actor id, when its own events are left out.
	self string
	// addressed keeps only the events whose audience names the caller,
	// one of its roles, or any human when it is a person.
	addressed bool
}

// parseTypes reads the types parameter: event types or prefixes, at most
// MaxTypes in all.
func (fl *filter) parseTypes(lists []string) error {
	n := 0
	for _, list := range lists {
		for _, t := range strings.Split(list, ",") {
			if t = strings.TrimSpace(t); t == "" {
				continue
			}
			n++
			switch {
			case n > MaxTypes:
				return problem.Validation("types", fmt.Sprintf("types names at most %d event types or prefixes.", MaxTypes))
			case len(t) > MaxTypeLen || !typePattern.MatchString(t):
				return problem.Validation("types", fmt.Sprintf("types entry %q is neither an event type (ticket.updated) nor a prefix (ticket.*).", clip(t)))
			}
			if p, ok := strings.CutSuffix(t, "*"); ok {
				fl.prefixes = append(fl.prefixes, p)
			} else {
				fl.types = append(fl.types, t)
			}
		}
	}
	return nil
}

// parseNarrowing reads the filters slice 2c adds to both reads.
func (fl *filter) parseNarrowing(a *core.Actor, addressedTo, decision, actorKind string, excludeSelf bool) error {
	switch addressedTo {
	case "":
	case "me":
		fl.addressed = true
	default:
		return problem.Validation("addressed_to", fmt.Sprintf("addressed_to is me, not %q.", clip(addressedTo)))
	}
	if decision != "" {
		ws, rest, ok := strings.Cut(decision, "-D")
		n, err := strconv.ParseInt(rest, 10, 64)
		if !ok || err != nil || !decisionPattern.MatchString(decision) {
			return problem.Validation("decision", fmt.Sprintf("decision %q is not a decision key such as PA-D7.", clip(decision)))
		}
		fl.decisionKey, fl.decisionWS, fl.decisionNo = decision, ws, n
	}
	switch actorKind {
	case "", core.KindHuman, core.KindAgent, core.KindSystem:
		fl.actorKind = actorKind
	default:
		return problem.Validation("actor_kind", fmt.Sprintf("actor_kind is human, agent or system, not %q.", clip(actorKind)))
	}
	if excludeSelf && a != nil {
		fl.self = a.ID
	}
	return nil
}

// findDecision finds the decision filter's row in workspace ws: the 404 of
// an unknown key when there is none.
func (fl *filter) findDecision(ctx context.Context, db store.Queryer, ws int64) error {
	if fl.decisionKey == "" || fl.decisionID != "" {
		return nil
	}
	err := db.QueryRowContext(ctx, "SELECT id FROM decision WHERE workspace_id = ? AND number = ?", ws, fl.decisionNo).Scan(&fl.decisionID)
	if store.IsNoRows(err) {
		return problem.NotFound("Decision " + fl.decisionKey)
	}
	fl.decisionWSID = ws
	return err
}

// addressees is whom an addressed read in one workspace keeps events for:
// the stored audience parties that name the caller, and whether it hears
// the questions asked of any person, as a coordinator that answers them
// for people (entry.AnswersForPeople) and so finds them in its needs.get.
// The rest of what any_human is told, a decision or an approval wait, is
// not a coordinator's by that power, so any_human is not one of its parties.
type addressees struct {
	parties   []string
	questions bool
}

// audience returns the addressees that name actor a in workspace ws
// (slice 2c plan, ruling 20): the parties actor:<id>, role:<label> for
// each role it holds there, any_human for a person whose access is above
// viewer, and arcs_approvers for one of them above viewer: an admin or a
// person at edit, or an agent whose connection holds arcs_approve (arcs
// plan, section 3; guard audience_arcs_approvers). They are read in the
// page's own transaction, so a role added or removed while a long-poll
// waits counts from its next read.
func audience(ctx context.Context, db store.Queryer, a *core.Actor, ws int64) (addressees, error) {
	if a == nil || a.ID == "" {
		return addressees{}, nil
	}
	parties := []string{core.AudienceActor + a.ID}
	var access, labels, arcs string
	err := db.QueryRowContext(ctx, "SELECT access, role_labels, arcs FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, a.ID).
		Scan(&access, &labels, &arcs)
	switch {
	case store.IsNoRows(err):
		return addressees{parties: parties}, nil
	case err != nil:
		return addressees{}, err
	}
	var roles []string
	if labels != "" {
		if err := json.Unmarshal([]byte(labels), &roles); err != nil {
			return addressees{}, fmt.Errorf("membership role_labels: %w", err)
		}
	}
	for _, r := range roles {
		parties = append(parties, core.AudienceRole+r)
	}
	if a.Kind == core.KindHuman && access != "viewer" {
		parties = append(parties, core.AudienceAnyHuman)
	}
	if access != "viewer" && !feedArcsApprovers.Off() {
		approves := slices.Contains(a.Scopes, registry.ArcsApprove.String())
		if a.Kind == core.KindHuman {
			approves = access == "admin" || arcs == core.ArcsEdit
		}
		if approves {
			parties = append(parties, core.AudienceArcsApprovers)
		}
	}
	questions := false
	if !feedCoordQuestions.Off() {
		if questions, err = entry.AnswersForPeople(ctx, db, a, ws); err != nil {
			return addressees{}, err
		}
	}
	return addressees{parties: parties, questions: questions}, nil
}

// actorID is a's id, "" for no actor.
func actorID(a *core.Actor) string {
	if a == nil {
		return ""
	}
	return a.ID
}

// evFocus is a version of the workspace's focus (focus.EventChanged).
const evFocus = "focus.changed"

// where returns the filter's conditions on the event table for workspace
// ws, and their arguments, for a read of the events after seq after and no
// later than head; to is the caller's audience there when addressed is
// set, and self its id. ticketID and ticketKey, when set, keep the events on
// that ticket. The audience is read within the same two bounds, by event_audience's key, so a page
// costs what is new to the caller and not its whole history.
func (fl *filter) where(ws, after, head int64, ticketID, ticketKey, self string, to addressees) (string, []any) {
	var b strings.Builder
	var args []any
	if len(fl.types)+len(fl.prefixes) > 0 {
		var or []string
		for _, t := range fl.types {
			or = append(or, "type = ?")
			args = append(args, t)
		}
		for _, p := range fl.prefixes {
			or = append(or, "substr(type, 1, ?) = ?")
			args = append(args, int64(len(p)), p)
		}
		b.WriteString(" AND (" + strings.Join(or, " OR ") + ")")
	}
	if ticketID != "" {
		// Events name tickets by id: as their object, or among the
		// tickets they concern.
		b.WriteString(` AND (object_id = ? OR ticket_ids LIKE ? ESCAPE '\'`)
		args = append(args, ticketID, likeQuoted(ticketID))
		if !feedFocusByTicket.Off() {
			// A version of the focus names the projects it moves in its
			// payload alone: a change's line opens with the key, and a
			// version stored whole names the arcs in it, and in left those
			// it takes out. ticket_ids leaves
			// them out, since a ticket's updated_seq is the last event
			// naming it there, and a place in the focus is no change of
			// the ticket. A key holds none of LIKE's own characters.
			b.WriteString(` OR (type = ? AND (payload LIKE ? OR payload LIKE ? OR payload LIKE ?))`)
			args = append(args, evFocus, `%"`+ticketKey+`: %`, `%"arc":"`+ticketKey+`"%`, `%"left":[%"`+ticketKey+`"%`)
		}
		b.WriteString(")")
	}
	if !feedFilters.Off() {
		if fl.decisionKey != "" {
			// A decision's events name it as their object; an event of
			// another workspace never does.
			b.WriteString(" AND object_type = 'decision' AND object_id = ?")
			args = append(args, fl.decisionIDIn(ws))
		}
		if fl.actorKind != "" {
			b.WriteString(" AND actor_kind = ?")
			args = append(args, fl.actorKind)
		}
		if fl.self != "" {
			b.WriteString(" AND actor_id <> ?")
			args = append(args, fl.self)
		}
	}
	if fl.addressed && !feedAddressed.Off() {
		if len(to.parties) == 0 {
			b.WriteString(" AND 1 = 0")
		} else {
			b.WriteString(" AND seq IN (SELECT seq FROM event_audience WHERE workspace_id = ? AND party IN (?" +
				strings.Repeat(", ?", len(to.parties)-1) + ") AND seq > ? AND seq <= ?")
			args = append(args, ws)
			for _, p := range to.parties {
				args = append(args, p)
			}
			args = append(args, after, head)
			if to.questions {
				// Of what is addressed to any person, an entry is a
				// question, asked or open again; one the caller asked is
				// not its to answer. The event is read in a subselect, not
				// a join: SQLite, which has no statistics, joins the two by
				// walking the events.
				b.WriteString(` UNION ALL SELECT q.seq FROM event_audience q WHERE q.workspace_id = ? AND q.party = ? AND q.seq > ? AND q.seq <= ?
					AND (SELECT CASE x.type WHEN 'entry.appended' THEN 1 WHEN 'entry.state_set' THEN (SELECT COUNT(*) FROM entry n
							WHERE n.workspace_id = x.workspace_id AND n.id = x.object_id AND n.author_id <> ?) END
						FROM event x WHERE x.workspace_id = q.workspace_id AND x.seq = q.seq AND x.actor_id <> ?) = 1`)
				args = append(args, ws, core.AudienceAnyHuman, after, head, self, self)
			}
			b.WriteString(")")
			if !feedOwnCorrection.Off() {
				// A correction, and its withdrawal, addressed to any person
				// or to a role is no news to its own writer (BAT-325). Only
				// the caller's own entry events are looked up.
				b.WriteString(` AND (actor_id <> ? OR type NOT IN ('entry.appended', 'entry.state_set')
					OR NOT EXISTS (SELECT 1 FROM entry n WHERE n.workspace_id = event.workspace_id AND n.id = event.object_id AND n.type = 'correction')
					OR EXISTS (SELECT 1 FROM event_audience a WHERE a.workspace_id = event.workspace_id AND a.seq = event.seq AND a.party = ?))`)
				args = append(args, self, core.AudienceActor+self)
			}
		}
	}
	return b.String(), args
}

// decisionIDIn is the decision filter's id when workspace ws holds it, and
// otherwise an id no event names.
func (fl *filter) decisionIDIn(ws int64) string {
	if fl.decisionID == "" || fl.decisionWSID != ws {
		return "-"
	}
	return fl.decisionID
}
