package entry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/check"
	"baton/internal/store"
)

// CheckGroup is the group of the entry rows-against-events checks.
const CheckGroup = "entry"

// Checks returns the entry rows-against-events checks (slice 2a plan,
// section 3): every entry has its entry.appended; every entry event names
// an entry of a ticket of its workspace; every decision entry names an
// answer of its decision (slice 2b), and no other entry names one; at most
// one current evidence per key; every
// superseded_by names a newer entry of the same ticket; and replaying each
// workspace's entry events rebuilds every entry row.
func Checks() []check.Check {
	return []check.Check{
		check.CountZero("an entry without exactly one entry.appended, handoff.written or review.submitted", CheckGroup,
			`SELECT COUNT(*) FROM entry en WHERE (SELECT COUNT(*) FROM event e WHERE e.workspace_id = en.workspace_id
			 AND e.object_id = en.id AND e.type || '' IN ('entry.appended', 'handoff.written', 'review.submitted')) <> 1`),
		check.CountZero("an entry event naming no entry of its workspace", CheckGroup,
			`SELECT COUNT(*) FROM event e WHERE e.object_type = 'entry' AND NOT EXISTS (SELECT 1 FROM entry en
			 WHERE en.workspace_id = e.workspace_id AND en.id = e.object_id)`),
		check.CountZero("a decision entry naming no answer of its decision", CheckGroup,
			`SELECT COUNT(*) FROM entry en WHERE en.type = 'decision' AND NOT EXISTS (SELECT 1 FROM decision_answer a
			 WHERE a.workspace_id = en.workspace_id AND a.id = en.decision_answer_id AND a.decision_id = en.decision_id)`),
		check.CountZero("an entry of another type naming a decision", CheckGroup,
			`SELECT COUNT(*) FROM entry WHERE type <> 'decision' AND (decision_id IS NOT NULL OR decision_answer_id IS NOT NULL)`),
		check.CountZero("more than one current evidence entry for a key", CheckGroup,
			`SELECT COUNT(*) FROM (SELECT workspace_id, ticket_id, evidence_key FROM entry WHERE type = 'evidence' AND state = 'current'
			 GROUP BY workspace_id, ticket_id, evidence_key HAVING COUNT(*) > 1) d`),
		check.CountZero("a superseded_by naming no newer entry of the same ticket", CheckGroup,
			`SELECT COUNT(*) FROM entry en WHERE en.superseded_by IS NOT NULL AND NOT EXISTS (SELECT 1 FROM entry s
			 WHERE s.workspace_id = en.workspace_id AND s.id = en.superseded_by AND s.ticket_id = en.ticket_id
			 AND s.created_seq > en.created_seq)`),
		{Name: "an entry row that its events do not rebuild", Group: CheckGroup, Run: Replay},
	}
}

// wantEntry is an entry as its events rebuild it.
type wantEntry struct {
	ticketID, typ, state, body, fields, confidence, evidence string
	evidenceKey, addressee, target                           string
	resolution, reason, supersededBy                         string
	findingNo, createdSeq, createdAt, version, closedAt      int64
	author, authorKind, closedBy                             string
}

// Replay rebuilds every entry from its workspace's entry events, in
// sequence order: entry.appended creates it, and closes what it supersedes
// or the question an answer closes; entry.state_set moves it. Each is
// compared with its row.
func Replay(ctx context.Context, q store.Queryer) error {
	want := map[string]*wantEntry{}
	var errs []error
	bad := func(id string, format string, args ...any) {
		if len(errs) < 20 {
			errs = append(errs, fmt.Errorf("entry %s: %s", id, fmt.Sprintf(format, args...)))
		}
	}
	// redactedAppend names each entry whose entry.appended carries the
	// marker alone: its later events cannot be replayed onto it, nor can
	// an entry that supersedes or answers it later close it, and the
	// redaction's record answers for it.
	redactedAppend := map[string]bool{}
	// unsure names each entry whose state a redacted event may have moved
	// (BAT-149), whose payload is the marker alone: its own redacted
	// entry.state_set, whose version is taken, or another entry's redacted
	// entry.appended or handoff.written on its ticket, which may have
	// answered or superseded it (true: its version is unknown too). Its
	// next entry.state_set's from, and an answer's question_state, are
	// taken as its state.
	unsure := map[string]bool{}
	rows, err := q.QueryContext(ctx, `SELECT seq, at, type, object_id, version_after, ticket_ids, actor_id, actor_kind, payload, redacted
		FROM event WHERE object_type = 'entry' ORDER BY workspace_id, seq`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var seq, at, version, redacted int64
		var typ, id, ids, by, kind, payload string
		if err := rows.Scan(&seq, &at, &typ, &id, &version, &ids, &by, &kind, &payload, &redacted); err != nil {
			rows.Close()
			return err
		}
		if redacted == 1 {
			switch w := want[id]; {
			case typ == EventAppended || typ == EventHandoffWritten || typ == EventReviewSubmitted:
				redactedAppend[id] = true
				if typ != EventReviewSubmitted {
					var tickets []string
					_ = json.Unmarshal([]byte(ids), &tickets)
					for other, o := range want {
						if slices.Contains(tickets, o.ticketID) {
							unsure[other] = true
						}
					}
				}
			case w != nil:
				if !unsure[id] && version != w.version+1 {
					bad(id, "%s at seq %d has version_after %d after version %d", typ, seq, version, w.version)
				}
				w.version, unsure[id] = version, false
			}
			continue
		}
		var tickets []string
		_ = json.Unmarshal([]byte(ids), &tickets)
		close := func(w *wantEntry, state string) {
			w.state, w.closedAt, w.closedBy = state, at, by
			w.version++
		}
		switch typ {
		case EventReviewSubmitted:
			// review.submit's review entry (slice 3): its verdict is its
			// fields; its findings follow as entry.appended.
			var p reviewSubmittedPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				bad(id, "review.submitted at seq %d: %v", seq, err)
				continue
			}
			if len(tickets) != 1 {
				bad(id, "review.submitted at seq %d names %d tickets", seq, len(tickets))
				continue
			}
			fields, _ := canon.Marshal(reviewFields{Verdict: p.Verdict, ReviewedRevision: p.ReviewedRevision})
			want[id] = &wantEntry{ticketID: tickets[0], typ: p.Type, state: p.State, body: p.Body, fields: string(fields),
				evidence: "[]", createdSeq: seq, createdAt: at, version: version, author: by, authorKind: kind}
		case EventAppended, EventHandoffWritten:
			// handoff.written creates handoff.write's hand-off with
			// entry.appended's payload (CT2D-G8).
			var p appendedPayload
			var raw struct {
				Type   string          `json:"type"`
				Fields json.RawMessage `json:"fields"`
			}
			if err := json.Unmarshal([]byte(payload), &raw); err != nil {
				bad(id, "entry.appended at seq %d: %v", seq, err)
				continue
			}
			var fields []byte
			if raw.Type == api.EntryDecision {
				// A decision entry's fields are its own (slice 2b plan,
				// section 3): stored as their canonical JSON.
				var dp decisionAppendedPayload
				if err := json.Unmarshal([]byte(payload), &dp); err != nil {
					bad(id, "entry.appended at seq %d: %v", seq, err)
					continue
				}
				fields, _ = canon.Marshal(dp.Fields)
				p = appendedPayload{Ticket: dp.Ticket, Type: dp.Type, Body: dp.Body, Evidence: dp.Evidence, State: dp.State}
			} else {
				if err := json.Unmarshal([]byte(payload), &p); err != nil {
					bad(id, "entry.appended at seq %d: %v", seq, err)
					continue
				}
				fields, _ = canon.Marshal(p.Fields)
			}
			if len(tickets) != 1 {
				bad(id, "entry.appended at seq %d names %d tickets", seq, len(tickets))
				continue
			}
			evidence, _ := canon.Marshal(evidenceValues(p.Evidence))
			w := &wantEntry{ticketID: tickets[0], typ: p.Type, state: p.State, body: p.Body, fields: string(fields),
				confidence: p.Confidence, evidence: string(evidence), evidenceKey: p.Fields.EvidenceKey, addressee: p.Fields.Addressee,
				target: p.Fields.Target, createdSeq: seq, createdAt: at, version: version, author: by, authorKind: kind}
			if strings.HasPrefix(p.Number, "F") {
				fmt.Sscanf(p.Number, "F%d", &w.findingNo)
			}
			want[id] = w
			if p.Supersedes != "" {
				if s := want[p.Supersedes]; s != nil {
					close(s, api.EntrySuperseded)
					s.supersededBy = id
				} else if !redactedAppend[p.Supersedes] {
					bad(id, "entry.appended at seq %d supersedes %s, which no event created", seq, p.Supersedes)
				}
			}
			// question_state is the question's state after the answer: an
			// answer to an open question that leaves it answered closed it;
			// any other answer is a reply, which leaves the state as it was.
			if p.QuestionState != "" {
				s := want[p.Fields.Target]
				switch {
				case s == nil:
					if !redactedAppend[p.Fields.Target] {
						bad(id, "entry.appended at seq %d answers %s, which no event created", seq, p.Fields.Target)
					}
				case p.QuestionState == api.EntryAnswered && s.state == api.EntryOpen:
					close(s, api.EntryAnswered)
					s.resolution = string(canon.MustMarshal(map[string]any{"entry": id}))
					if _, ok := unsure[p.Fields.Target]; ok {
						// Answered before, by a redacted event, it took no
						// version from this answer.
						unsure[p.Fields.Target] = true
					}
				case p.QuestionState != s.state:
					if _, ok := unsure[p.Fields.Target]; ok {
						s.state = p.QuestionState
						break
					}
					bad(id, "entry.appended at seq %d says its question %s is %s after it, but the question was %s", seq, p.Fields.Target,
						p.QuestionState, s.state)
				}
			}
		case EventStateSet:
			w := want[id]
			if w == nil {
				if !redactedAppend[id] {
					bad(id, "entry.state_set at seq %d before entry.appended", seq)
				}
				continue
			}
			var p stateSetPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				bad(id, "entry.state_set at seq %d: %v", seq, err)
				continue
			}
			if unknown, ok := unsure[id]; ok {
				// Across a redaction, its state is taken from this move,
				// and its version when unknown.
				w.state = p.From
				if unknown {
					w.version = version - 1
				}
				delete(unsure, id)
			}
			if p.From != w.state {
				bad(id, "entry.state_set at seq %d moves from %s, but the entry was %s", seq, p.From, w.state)
			}
			if version != w.version+1 {
				bad(id, "entry.state_set at seq %d has version_after %d after version %d", seq, version, w.version)
			}
			close(w, p.To)
			w.reason, w.supersededBy = p.Reason, p.SupersededBy
			if p.To == api.EntryCurrent || p.To == api.EntryOpen {
				// A decision entry restored when a reclassification's
				// successor is withdrawn (slice 2b plan, section 3); a
				// question closed with its ticket, opened again by the
				// ticket's reopen (R209); an answered question taken back
				// to open, its answer let go.
				w.closedAt, w.closedBy = 0, ""
				if p.To == api.EntryOpen {
					w.resolution = ""
				}
			}
			switch {
			case p.Resolution != nil:
				w.resolution = string(canon.MustMarshal(p.Resolution))
			case p.Answer != "":
				w.resolution = string(canon.MustMarshal(api.Resolution{Entry: p.Answer}))
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	got, err := q.QueryContext(ctx, `SELECT id, ticket_id, type, state, body, fields, COALESCE(confidence, ''), evidence,
		COALESCE(evidence_key, ''), COALESCE(addressee, ''), COALESCE(target_entry_id, ''), COALESCE(resolution, ''),
		COALESCE(reason, ''), COALESCE(superseded_by, ''), COALESCE(finding_no, 0), created_seq, created_at, version,
		COALESCE(closed_at, 0), author_id, author_kind, COALESCE(closed_by, '') FROM entry`)
	if err != nil {
		return err
	}
	defer got.Close()
	var ids []string
	rowsByID := map[string]*wantEntry{}
	for got.Next() {
		var id string
		r := &wantEntry{}
		if err := got.Scan(&id, &r.ticketID, &r.typ, &r.state, &r.body, &r.fields, &r.confidence, &r.evidence, &r.evidenceKey,
			&r.addressee, &r.target, &r.resolution, &r.reason, &r.supersededBy, &r.findingNo, &r.createdSeq, &r.createdAt,
			&r.version, &r.closedAt, &r.author, &r.authorKind, &r.closedBy); err != nil {
			return err
		}
		ids = append(ids, id)
		rowsByID[id] = r
	}
	if err := got.Err(); err != nil {
		return err
	}
	sort.Strings(ids)
	redactedObjs, err := check.RedactedObjects(ctx, q)
	if err != nil {
		return err
	}
	for _, id := range ids {
		r, w := rowsByID[id], want[id]
		// A redacted entry, and one a redacted entry.appended closed (an
		// answer to it, or its successor), are the redaction's record's.
		if redactedObjs[id] || redactedObjs[r.supersededBy] || redactedObjs[resolutionEntry(r.resolution)] {
			continue
		}
		if w == nil {
			bad(id, "no events rebuild it")
			continue
		}
		if !reflect.DeepEqual(*r, *w) {
			bad(id, "the row is %+v; its events say %+v", *r, *w)
		}
	}
	return errors.Join(errs...)
}

// resolutionEntry is the entry a stored resolution names, or "".
func resolutionEntry(resolution string) string {
	var r struct {
		Entry string `json:"entry"`
	}
	if resolution == "" || json.Unmarshal([]byte(resolution), &r) != nil {
		return ""
	}
	return r.Entry
}
