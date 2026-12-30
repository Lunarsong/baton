package decision

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"baton/internal/api"
	"baton/internal/check"
	"baton/internal/store"
)

// CheckGroup is the group of the decision rows-against-events checks.
const CheckGroup = "decision"

// Checks returns the decision checks (slice 2b plan, section 3): every
// decision has exactly one decision.raised or decision.recorded; every
// decision event names a decision of its workspace; every answer was
// recorded by the event at its sequence, of its decision; an effective
// answer is one of its decision's own; no decision wait stays open on a
// decision that no longer waits (one marked reclassified included); and
// replaying each workspace's decision events rebuilds every decision row.
func Checks() []check.Check {
	return []check.Check{
		check.CountZero("a decision without exactly one decision.raised or decision.recorded", CheckGroup,
			`SELECT COUNT(*) FROM decision d WHERE (SELECT COUNT(*) FROM event e WHERE e.workspace_id = d.workspace_id
			 AND e.object_id = d.id AND e.type || '' IN ('decision.raised', 'decision.recorded')) <> 1`),
		check.CountZero("a decision event naming no decision of its workspace", CheckGroup,
			`SELECT COUNT(*) FROM event e WHERE e.object_type = 'decision' AND NOT EXISTS (SELECT 1 FROM decision d
			 WHERE d.workspace_id = e.workspace_id AND d.id = e.object_id)`),
		check.CountZero("an answer its event does not record", CheckGroup,
			`SELECT COUNT(*) FROM decision_answer a WHERE NOT EXISTS (SELECT 1 FROM event e WHERE e.workspace_id = a.workspace_id
			 AND e.seq = a.seq AND e.object_id = a.decision_id
			 AND e.type IN ('decision.answered', 'decision.recorded', 'decision.defaulted'))`),
		check.CountZero("an effective answer of another decision", CheckGroup,
			`SELECT COUNT(*) FROM decision d WHERE d.effective_answer_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM decision_answer a
			 WHERE a.workspace_id = d.workspace_id AND a.id = d.effective_answer_id AND a.decision_id = d.id)`),
		// A pending ratification keeps a decision's waits open only while
		// its answer is in force: one marked reclassified takes no
		// ratification, so its waits move to the successor.
		check.CountZero("an open decision wait on a decision no longer open", CheckGroup,
			`SELECT COUNT(*) FROM wait w JOIN decision d ON d.workspace_id = w.workspace_id AND d.id = w.target
			 WHERE w.kind = 'decision' AND w.state = 'open' AND d.state NOT IN ('open', 'delegated')
			 AND NOT (d.ratification = 'pending' AND d.state IN ('answered', 'defaulted') AND d.reclassified_to_id IS NULL)`),
		{Name: "a decision row that its events do not rebuild", Group: CheckGroup, Run: Replay},
	}
}

// joinedTo is everyone a decision asks, comma-joined: the list, or the
// addressee alone where there is none.
func joinedTo(addressee string, list []string) string {
	if len(list) == 0 {
		return addressee
	}
	return strings.Join(list, ",")
}

// wantDecision is a decision as its events rebuild it.
type wantDecision struct {
	Kind, State, Question, Addressee, DelegatedTo string
	// Addressees is everyone it asks, comma-joined (R406): an event from
	// before the list asks its addressee alone.
	Addressees                                    string
	EffectiveAnswer, SupersededBy, ReclassifiedTo string
	Ratification, OnDeadline                      string
	Deadline, Version                             int64
	Escalated                                     bool
	// Shares is whom it is shared with (R406 part 4), by party: the
	// level, who shared it, by_kind and confirm.
	Shares map[string]string
}

// share records a share as its event or row says it: a weigh-in shared
// again to decide takes the new level and sharer.
func (w *wantDecision) share(party, level, by string, byKind, confirm bool) {
	if w.Shares == nil {
		w.Shares = map[string]string{}
	}
	v := level + " by " + by
	if byKind {
		v += " by_kind"
	}
	if confirm {
		v += " confirm"
	}
	w.Shares[party] = v
}

// kindShares records the weigh-ins a kind's weighs_in asked, shared by
// the event's actor.
func (w *wantDecision) kindShares(parties []string, by string) {
	for _, e := range parties {
		w.share(e, levelWeighIn, by, true, false)
	}
}

// Replay rebuilds every decision from its workspace's decision events, in
// sequence order, and compares each with its row.
func Replay(ctx context.Context, q store.Queryer) error {
	want := map[string]*wantDecision{}
	idOf := map[string]string{} // "ws:key" -> id
	// redactedRaise names each decision whose decision.raised or
	// decision.recorded carries the marker alone: its later events cannot
	// be replayed onto it, and the redaction's record answers for it.
	redactedRaise := map[string]bool{}
	var errs []error
	bad := func(id, format string, args ...any) {
		if len(errs) < 20 {
			errs = append(errs, fmt.Errorf("decision %s: %s", id, fmt.Sprintf(format, args...)))
		}
	}
	rows, err := q.QueryContext(ctx, `SELECT workspace_id, seq, type, object_id, version_after, payload, redacted, actor_id
		FROM event WHERE object_type = 'decision' ORDER BY workspace_id, seq`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var ws, seq, version, redacted int64
		var typ, id, payload, actor string
		if err := rows.Scan(&ws, &seq, &typ, &id, &version, &payload, &redacted, &actor); err != nil {
			rows.Close()
			return err
		}
		if redacted == 1 {
			if typ == EventRaised || typ == EventRecorded {
				redactedRaise[id] = true
			}
			// A redaction rewrites the payload alone: the event keeps
			// its place in the decision's versions, so a later event,
			// an answer given again among them, follows it.
			if w := want[id]; w != nil && typ != EventTaken && typ != EventLeaned {
				if version != w.Version+1 && !(typ == EventOverridden && version == w.Version) {
					bad(id, "%s at seq %d has version_after %d after version %d", typ, seq, version, w.Version)
				}
				w.Version = version
			}
			continue
		}
		key := func(k string) string { return fmt.Sprintf("%d:%s", ws, k) }
		w := want[id]
		if w == nil && typ != EventRaised && typ != EventRecorded {
			if !redactedRaise[id] {
				bad(id, "%s at seq %d before it was raised", typ, seq)
			}
			continue
		}
		if w != nil && typ != EventTaken && typ != EventLeaned && version != w.Version+1 && !(typ == EventOverridden && version == w.Version) {
			bad(id, "%s at seq %d has version_after %d after version %d", typ, seq, version, w.Version)
		}
		switch typ {
		case EventRaised:
			var p raisedPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				bad(id, "decision.raised at seq %d: %v", seq, err)
				continue
			}
			w = &wantDecision{Kind: p.Kind, State: api.DecisionOpen, Question: p.Question, Addressee: p.Addressee,
				Addressees: joinedTo(p.Addressee, p.Addressees)}
			w.kindShares(p.WeighsIn, actor)
			if p.Default != nil {
				w.Deadline, w.OnDeadline = p.Default.Deadline, p.Default.OnDeadline
			}
			want[id] = w
			idOf[key(p.Key)] = id
		case EventRecorded:
			var p recordedPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				bad(id, "decision.recorded at seq %d: %v", seq, err)
				continue
			}
			w = &wantDecision{Kind: p.Kind, State: api.DecisionAnswered, Question: p.Question, Addressee: p.Addressee,
				Addressees: joinedTo(p.Addressee, p.Addressees), EffectiveAnswer: p.Answer.Answer, Ratification: p.Answer.Ratification}
			want[id] = w
			idOf[key(p.Key)] = id
		case EventAmended:
			var p amendedPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				bad(id, "decision.amended at seq %d: %v", seq, err)
				continue
			}
			if p.Kind != "" {
				w.Kind = p.Kind
			}
			if p.Question != nil {
				w.Question = *p.Question
			}
			if p.Addressee != "" {
				w.Addressee, w.Addressees = p.Addressee, joinedTo(p.Addressee, p.Addressees)
			}
			if p.Default != nil {
				w.Deadline, w.OnDeadline = p.Default.Deadline, p.Default.OnDeadline
			}
			if p.Unescalated {
				w.Escalated = false
			}
			w.kindShares(p.WeighsIn, actor)
		case EventWithdrawn:
			var p withdrawnPayload
			_ = json.Unmarshal([]byte(payload), &p)
			w.State = api.DecisionWithdrawn
			if p.Restored != "" {
				if o := want[idOf[key(p.Restored)]]; o != nil {
					o.ReclassifiedTo = ""
					o.Version++
				} else {
					bad(id, "decision.withdrawn at seq %d restores %s, which no event raised", seq, p.Restored)
				}
			}
		case EventReopened:
			var p reopenedPayload
			_ = json.Unmarshal([]byte(payload), &p)
			w.State, w.Escalated = api.DecisionOpen, false
			if p.Deadline > 0 {
				w.Deadline = p.Deadline
			}
		case EventAnswered, EventDefaulted:
			var p answerPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				bad(id, "%s at seq %d: %v", typ, seq, err)
				continue
			}
			switch p.Kind {
			case api.AnswerDelegate:
				w.State, w.DelegatedTo = api.DecisionDelegated, p.DelegateTo
			case api.AnswerRatify:
				w.Ratification = api.RatificationRatified
			default:
				w.State, w.EffectiveAnswer, w.Ratification = p.State, p.Answer, p.Ratification
			}
		case EventSuperseded:
			var p supersededPayload
			_ = json.Unmarshal([]byte(payload), &p)
			w.SupersededBy = idOf[key(p.By)]
		case EventReclassified:
			var p reclassifiedPayload
			_ = json.Unmarshal([]byte(payload), &p)
			if p.ReclassifiedTo != "" {
				w.ReclassifiedTo = idOf[key(p.ReclassifiedTo)]
				if w.ReclassifiedTo == "" {
					// The successor is raised in the same command, after
					// the marker's event: resolved at the end.
					w.ReclassifiedTo = "key:" + key(p.ReclassifiedTo)
				}
			} else {
				if len(p.Addressees) > 0 {
					w.Addressees = joinedTo(w.Addressee, p.Addressees)
				}
				w.Kind, w.OnDeadline = p.To, p.OnDeadline
				w.kindShares(p.WeighsIn, actor)
			}
		case EventEscalated:
			w.Escalated = true
		case EventMoot:
			w.State = api.DecisionMoot
		case EventStood:
			w.Ratification = api.RatificationStood
		case EventShared:
			var p sharedPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				return err
			}
			if len(p.Addressees) > 0 {
				w.Addressee, w.Addressees = p.Addressees[0], joinedTo(p.Addressees[0], p.Addressees)
			}
			for _, e := range p.To {
				w.share(e, p.Level, actor, false, p.Confirm)
			}
		case EventOverridden, EventTaken, EventLeaned:
		}
		if typ != EventTaken && typ != EventLeaned && w != nil {
			if typ != EventRaised && typ != EventRecorded {
				w.Version = version
			} else {
				w.Version = version
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, w := range want {
		if len(w.ReclassifiedTo) > 4 && w.ReclassifiedTo[:4] == "key:" {
			w.ReclassifiedTo = idOf[w.ReclassifiedTo[4:]]
		}
	}
	got, err := q.QueryContext(ctx, `SELECT id, kind, state, question, addressee, COALESCE(delegated_to, ''), COALESCE(effective_answer_id, ''),
		COALESCE(superseded_by_id, ''), COALESCE(reclassified_to_id, ''), COALESCE(ratification, ''), COALESCE(on_deadline, ''),
		COALESCE(deadline, 0), version, CASE WHEN escalated_at IS NULL THEN 0 ELSE 1 END, addressees FROM decision`)
	if err != nil {
		return err
	}
	defer got.Close()
	byID := map[string]*wantDecision{}
	var ids []string
	for got.Next() {
		var id, addrs string
		var esc int64
		r := &wantDecision{}
		if err := got.Scan(&id, &r.Kind, &r.State, &r.Question, &r.Addressee, &r.DelegatedTo, &r.EffectiveAnswer, &r.SupersededBy,
			&r.ReclassifiedTo, &r.Ratification, &r.OnDeadline, &r.Deadline, &r.Version, &esc, &addrs); err != nil {
			return err
		}
		var list []string
		if err := json.Unmarshal([]byte(addrs), &list); err != nil {
			return fmt.Errorf("decision %s: addressees: %w", id, err)
		}
		r.Addressees = joinedTo(r.Addressee, list)
		r.Escalated = esc == 1
		byID[id] = r
		ids = append(ids, id)
	}
	if err := got.Err(); err != nil {
		return err
	}
	if !guardReplayShares.Off() {
		sh, err := q.QueryContext(ctx, `SELECT subject_id, party, level, shared_by, by_kind, confirm FROM shared_with WHERE subject = ?`, subjectDecision)
		if err != nil {
			return err
		}
		defer sh.Close()
		for sh.Next() {
			var id, party, level, by string
			var byKind, confirm int64
			if err := sh.Scan(&id, &party, &level, &by, &byKind, &confirm); err != nil {
				return err
			}
			if r := byID[id]; r != nil {
				r.share(party, level, by, byKind == 1, confirm == 1)
			}
		}
		if err := sh.Err(); err != nil {
			return err
		}
	}
	sort.Strings(ids)
	redactedObjs, err := check.RedactedObjects(ctx, q)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if redactedObjs[id] {
			continue
		}
		r, w := byID[id], want[id]
		if w == nil {
			bad(id, "no events rebuild it")
			continue
		}
		if !reflect.DeepEqual(*r, *w) {
			bad(id, "the row is %+v; its events say %+v", *r, *w)
		}
	}
	if err := replayLeanings(ctx, q, bad); err != nil {
		return err
	}
	return errors.Join(errs...)
}

// replayLeanings rebuilds every decision's leanings (R406 part 4) from
// decision.leaned, in sequence order, and compares them with leaning's
// rows of subject decision: each leaner's last option and line, or
// Other's words (R422), at that
// event's sequence number. A redacted decision.leaned carries the marker
// alone, so the leaning it wrote is compared by that event only (its line
// is the redaction's). It reads every decision, one with other events
// redacted too, as the approval check reads every approval wait.
func replayLeanings(ctx context.Context, q store.Queryer, bad func(id, format string, args ...any)) error {
	if guardReplayLeanings.Off() {
		return nil
	}
	want := map[string]map[string]string{}
	got := map[string]map[string]string{}
	of := func(m map[string]map[string]string, ws int64, id string) map[string]string {
		k := fmt.Sprintf("%d:%s", ws, id)
		if m[k] == nil {
			m[k] = map[string]string{}
		}
		return m[k]
	}
	redacted := func(seq int64) string { return fmt.Sprintf("at seq %d, redacted", seq) }
	rows, err := q.QueryContext(ctx, `SELECT workspace_id, seq, object_id, actor_id, payload, redacted FROM event
		WHERE object_type = 'decision' AND type = ? ORDER BY workspace_id, seq`, EventLeaned)
	if err != nil {
		return err
	}
	for rows.Next() {
		var ws, seq, red int64
		var id, actor, payload string
		if err := rows.Scan(&ws, &seq, &id, &actor, &payload, &red); err != nil {
			rows.Close()
			return err
		}
		if red == 1 {
			of(want, ws, id)[actor] = redacted(seq)
			continue
		}
		var p leanedPayload
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			bad(id, "decision.leaned at seq %d: %v", seq, err)
			continue
		}
		of(want, ws, id)[actor] = fmt.Sprintf("%s %q %q at seq %d", p.Option, p.Line, p.Other, seq)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	le, err := q.QueryContext(ctx, `SELECT workspace_id, subject_id, actor_id, COALESCE(option_key, ''), line, other, seq FROM leaning WHERE subject = ?`, subjectDecision)
	if err != nil {
		return err
	}
	for le.Next() {
		var ws, seq int64
		var id, actor, option, line, other string
		if err := le.Scan(&ws, &id, &actor, &option, &line, &other, &seq); err != nil {
			le.Close()
			return err
		}
		v := fmt.Sprintf("%s %q %q at seq %d", option, line, other, seq)
		if w := want[fmt.Sprintf("%d:%s", ws, id)]; w != nil && w[actor] == redacted(seq) {
			v = redacted(seq)
		}
		of(got, ws, id)[actor] = v
	}
	if err := le.Close(); err != nil {
		return err
	}
	keys := make([]string, 0, len(want)+len(got))
	for k := range want {
		keys = append(keys, k)
	}
	for k := range got {
		if want[k] == nil {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		if w, g := want[k], got[k]; !reflect.DeepEqual(w, g) {
			_, id, _ := strings.Cut(k, ":")
			bad(id, "leaning holds %v; its events say %v", g, w)
		}
	}
	return nil
}
