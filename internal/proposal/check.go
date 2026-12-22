package proposal

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"baton/internal/check"
	"baton/internal/core"
	"baton/internal/store"
)

// CheckGroup is the group of the proposal rows-against-events checks.
const CheckGroup = "proposal"

// Checks returns the proposal checks (follow-up plan, section 3), which
// baton audit verify runs: every proposal has exactly one
// proposal.created; every proposal event names a proposal of its
// workspace; every approved proposal's approval is recorded by a
// proposal.approved naming its proposer; and replaying each workspace's
// proposal events rebuilds every proposal row.
func Checks() []check.Check {
	return []check.Check{
		check.CountZero("a proposal without exactly one proposal.created", CheckGroup,
			`SELECT COUNT(*) FROM proposal p WHERE (SELECT COUNT(*) FROM event e WHERE e.workspace_id = p.workspace_id
			 AND e.object_id = p.id AND e.type || '' = 'proposal.created') <> 1`),
		check.CountZero("a proposal event naming no proposal of its workspace", CheckGroup,
			`SELECT COUNT(*) FROM event e WHERE e.object_type = 'proposal' AND NOT EXISTS (SELECT 1 FROM proposal p
			 WHERE p.workspace_id = e.workspace_id AND p.id = e.object_id)`),
		{Name: "an approved proposal whose proposal.approved does not name its proposer and the approval's event", Group: CheckGroup, Run: approvals},
		{Name: "an event naming a proposal that is not approved, or another proposer than the proposal's", Group: CheckGroup, Run: stamps},
		{Name: "a proposal row that its events do not rebuild", Group: CheckGroup, Run: Replay},
	}
}

// approvals checks each approved proposal against its proposal.approved:
// exactly one, naming the proposer's actor, and the proposal's
// result_seq the event it names.
func approvals(ctx context.Context, q store.Queryer) error {
	rows, err := q.QueryContext(ctx, `SELECT p.id, p.proposed_by, COALESCE(p.result_seq, 0),
		(SELECT COUNT(*) FROM event e WHERE e.workspace_id = p.workspace_id AND e.object_id = p.id AND e.type || '' = 'proposal.approved'),
		COALESCE((SELECT e.payload FROM event e WHERE e.workspace_id = p.workspace_id AND e.object_id = p.id AND e.type || '' = 'proposal.approved'
		 ORDER BY e.seq LIMIT 1), '')
		FROM proposal p WHERE p.state = 'approved' ORDER BY p.id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var bad []string
	var stamped []approvedEvent
	for rows.Next() {
		var id, by, payload string
		var resultSeq, n int64
		if err := rows.Scan(&id, &by, &resultSeq, &n, &payload); err != nil {
			return err
		}
		if n != 1 {
			bad = append(bad, fmt.Sprintf("%s has %d proposal.approved", id, n))
			continue
		}
		var p approvedPayload
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			bad = append(bad, fmt.Sprintf("%s: proposal.approved: %v", id, err))
			continue
		}
		if p.ProposedBy != by || p.ResultSeq != resultSeq {
			bad = append(bad, fmt.Sprintf("%s: proposal.approved names proposer %q and event %d; the row has %q and %d", id, p.ProposedBy, p.ResultSeq, by, resultSeq))
			continue
		}
		// An approval since the fix round names its proposal and proposer
		// on its own events (ruling R82g), the first of them included.
		if p.Stamped && p.ResultSeq > 0 {
			stamped = append(stamped, approvedEvent{id: id, key: p.Key, by: by, stream: p.ResultStream, seq: p.ResultSeq})
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	streams, err := streamIDs(ctx, q)
	if err != nil {
		return err
	}
	payloads, err := stampedPayloads(ctx, q, stamped, streams)
	if err != nil {
		return err
	}
	for _, a := range stamped {
		stream, ok := streams[a.stream]
		if !ok {
			bad = append(bad, fmt.Sprintf("%s: its approval's stream %s: %v", a.id, a.stream, sql.ErrNoRows))
			continue
		}
		payload, ok := payloads[eventPlace{stream, a.seq}]
		if !ok {
			bad = append(bad, fmt.Sprintf("%s: its approval's event %s/%d: %v", a.id, a.stream, a.seq, sql.ErrNoRows))
			continue
		}
		var st struct {
			Proposal   string `json:"proposal"`
			ProposedBy string `json:"proposed_by"`
		}
		if err := json.Unmarshal([]byte(payload), &st); err != nil || st.Proposal != a.key || st.ProposedBy != a.by {
			bad = append(bad, fmt.Sprintf("%s: its approval's event %s/%d names proposal %q and proposer %q, not %s and %q", a.id, a.stream, a.seq,
				st.Proposal, st.ProposedBy, a.key, a.by))
		}
	}
	if len(bad) > 0 {
		if len(bad) > 20 {
			bad = append(bad[:20], fmt.Sprintf("and %d more", len(bad)-20))
		}
		return fmt.Errorf("%v", bad)
	}
	return nil
}

// approvedEvent is an approval's first event, which names its proposal.
type approvedEvent struct {
	id, key, by, stream string
	seq                 int64
}

// eventPlace is an event's stream and sequence number.
type eventPlace struct{ stream, seq int64 }

// streamIDs is each stream's id by the name an approval gives it:
// "instance", or the workspace's key.
func streamIDs(ctx context.Context, q store.Queryer) (map[string]int64, error) {
	rows, err := q.QueryContext(ctx, "SELECT id, key FROM workspace")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var id int64
		var key string
		if err := rows.Scan(&id, &key); err != nil {
			return nil, err
		}
		out[key] = id
	}
	out["instance"] = store.InstanceStream
	return out, rows.Err()
}

// payloadsPerRead is how many events one statement of stampedPayloads
// names, well under both engines' limits on arguments.
const payloadsPerRead = 500

// stampedPayloads reads the payloads of the approvals' events, those that
// exist, payloadsPerRead of them a statement.
func stampedPayloads(ctx context.Context, q store.Queryer, stamped []approvedEvent, streams map[string]int64) (map[eventPlace]string, error) {
	out := map[eventPlace]string{}
	for part := range slices.Chunk(stamped, payloadsPerRead) {
		var where []string
		var args []any
		for _, a := range part {
			if id, ok := streams[a.stream]; ok {
				where = append(where, "(CAST(? AS BIGINT), CAST(? AS BIGINT))")
				args = append(args, id, a.seq)
			}
		}
		if len(where) == 0 {
			continue
		}
		rows, err := q.QueryContext(ctx, "SELECT workspace_id, seq, payload FROM event WHERE (workspace_id, seq) IN (VALUES "+strings.Join(where, ", ")+")", args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var at eventPlace
			var payload string
			if err := rows.Scan(&at.stream, &at.seq, &payload); err != nil {
				rows.Close()
				return nil, err
			}
			out[at] = payload
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// stamps checks every event naming a proposal (ruling R82g): the proposal
// exists, is approved, and the event names its proposer.
func stamps(ctx context.Context, q store.Queryer) error {
	rows, err := q.QueryContext(ctx, `SELECT workspace_id, seq, payload FROM event WHERE payload LIKE '%"proposed_by":%' AND payload LIKE '%"proposal":"%'
		ORDER BY workspace_id, seq`)
	if err != nil {
		return err
	}
	type hit struct {
		ws, seq        int64
		key, by        string
		proposalWS     string
		proposalNumber int64
	}
	var hits []hit
	var bad []string
	for rows.Next() {
		var h hit
		var payload string
		if err := rows.Scan(&h.ws, &h.seq, &payload); err != nil {
			rows.Close()
			return err
		}
		var st struct {
			Proposal   string `json:"proposal"`
			ProposedBy string `json:"proposed_by"`
		}
		if err := json.Unmarshal([]byte(payload), &st); err != nil {
			rows.Close()
			return fmt.Errorf("event %d/%d: %w", h.ws, h.seq, err)
		}
		if st.Proposal == "" {
			continue // "proposal" names something else here
		}
		h.key, h.by = st.Proposal, st.ProposedBy
		var ok bool
		if h.proposalWS, h.proposalNumber, ok = core.SplitProposalKey(h.key); !ok {
			bad = append(bad, fmt.Sprintf("event %d/%d names %q, which is no proposal key", h.ws, h.seq, h.key))
			continue
		}
		hits = append(hits, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	type named struct {
		ws     string
		number int64
	}
	type standing struct{ state, by string }
	proposals := map[named]standing{}
	prows, err := q.QueryContext(ctx, "SELECT w.key, p.number, p.state, p.proposed_by FROM proposal p JOIN workspace w ON w.id = p.workspace_id")
	if err != nil {
		return err
	}
	defer prows.Close()
	for prows.Next() {
		var n named
		var s standing
		if err := prows.Scan(&n.ws, &n.number, &s.state, &s.by); err != nil {
			return err
		}
		proposals[n] = s
	}
	if err := prows.Err(); err != nil {
		return err
	}
	for _, h := range hits {
		p, ok := proposals[named{h.proposalWS, h.proposalNumber}]
		switch {
		case !ok:
			bad = append(bad, fmt.Sprintf("event %d/%d names %s, which does not exist", h.ws, h.seq, h.key))
		case p.state != StateApproved || p.by != h.by:
			bad = append(bad, fmt.Sprintf("event %d/%d names %s by %q; it is %s, proposed by %q", h.ws, h.seq, h.key, h.by, p.state, p.by))
		}
	}
	if len(bad) > 0 {
		if len(bad) > 20 {
			bad = append(bad[:20], fmt.Sprintf("and %d more", len(bad)-20))
		}
		return fmt.Errorf("%v", bad)
	}
	return nil
}

// wantProposal is a proposal as its events rebuild it.
type wantProposal struct {
	Number                                int64
	Operation, Params, Body, Hash, Reason string
	State, DecideReason                   string
	ExpiresAt, Version                    int64
	Collected                             bool
}

// Replay rebuilds every proposal from its workspace's proposal events, in
// sequence order, and compares each with its row, params and body
// included.
func Replay(ctx context.Context, q store.Queryer) error {
	want := map[string]*wantProposal{}
	var errs []error
	bad := func(id, format string, args ...any) {
		if len(errs) < 20 {
			errs = append(errs, fmt.Errorf("proposal %s: %s", id, fmt.Sprintf(format, args...)))
		}
	}
	// redactedCreate names each proposal whose proposal.created carries the
	// marker alone (an occurrence a redaction took): its later events
	// cannot be replayed onto it, and the redaction's record answers for
	// it.
	redactedCreate := map[string]bool{}
	// redactedLater names each proposal with a later event that carries
	// the marker (why it was denied or withdrawn, redacted): its state and
	// reason are the row's, and the redaction's record answers for them.
	redactedLater := map[string]bool{}
	rows, err := q.QueryContext(ctx, `SELECT seq, type, object_id, version_after, payload, redacted
		FROM event WHERE object_type = 'proposal' ORDER BY workspace_id, seq`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var seq, version, redacted int64
		var typ, id, payload string
		if err := rows.Scan(&seq, &typ, &id, &version, &payload, &redacted); err != nil {
			rows.Close()
			return err
		}
		if redacted == 1 {
			if typ == EventCreated {
				redactedCreate[id] = true
			} else if w := want[id]; w != nil {
				if version != w.Version+1 {
					bad(id, "%s at seq %d has version_after %d after version %d", typ, seq, version, w.Version)
				}
				w.Version = version
				redactedLater[id] = true
			}
			continue
		}
		w := want[id]
		if w == nil && typ != EventCreated {
			if !redactedCreate[id] {
				bad(id, "%s at seq %d before it was created", typ, seq)
			}
			continue
		}
		switch typ {
		case EventCreated:
			var p createdPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				bad(id, "proposal.created at seq %d: %v", seq, err)
				continue
			}
			body, err := json.Marshal(p.Body)
			if err != nil {
				bad(id, "proposal.created at seq %d body: %v", seq, err)
				continue
			}
			params, err := json.Marshal(p.Params)
			if err != nil {
				bad(id, "proposal.created at seq %d params: %v", seq, err)
				continue
			}
			w = &wantProposal{Number: p.Number, Operation: p.Operation, Params: string(params), Body: string(body), Hash: p.BodyHash,
				Reason: p.Reason, State: p.State, ExpiresAt: p.ExpiresAt, Version: 1}
			if p.State == "" {
				w.State = StatePending
			}
			want[id] = w
			continue
		case EventApproved:
			w.State = StateApproved
		case EventDenied, EventWithdrawn:
			var p reasonPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				bad(id, "%s at seq %d: %v", typ, seq, err)
				continue
			}
			w.State, w.DecideReason = StateDenied, p.Reason
			if typ == EventWithdrawn {
				w.State = StateWithdrawn
			}
		case EventCollected:
			w.Collected = true
		default:
			bad(id, "unknown event %s at seq %d", typ, seq)
			continue
		}
		if version != w.Version+1 {
			bad(id, "%s at seq %d has version_after %d after version %d", typ, seq, version, w.Version)
		}
		w.Version = version
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	got, err := q.QueryContext(ctx, `SELECT id, number, operation, params, body, body_hash, reason, state, COALESCE(decide_reason, ''),
		expires_at, version, COALESCE(collected_at, 0) FROM proposal ORDER BY id`)
	if err != nil {
		return err
	}
	defer got.Close()
	seen := 0
	for got.Next() {
		var id string
		var g wantProposal
		var collected int64
		if err := got.Scan(&id, &g.Number, &g.Operation, &g.Params, &g.Body, &g.Hash, &g.Reason, &g.State, &g.DecideReason, &g.ExpiresAt,
			&g.Version, &collected); err != nil {
			return err
		}
		if redactedCreate[id] {
			continue
		}
		g.Collected = collected != 0
		seen++
		w := want[id]
		if w == nil {
			bad(id, "no proposal.created")
			continue
		}
		// The params and body as events hold them are the same JSON
		// values; compare them decoded.
		same := func(x, y string) bool {
			var a, b any
			return json.Unmarshal([]byte(x), &a) == nil && json.Unmarshal([]byte(y), &b) == nil && fmt.Sprint(a) == fmt.Sprint(b)
		}
		if !same(g.Params, w.Params) {
			bad(id, "params %s, events %s", g.Params, w.Params)
		}
		if !same(g.Body, w.Body) {
			bad(id, "body %s, events %s", g.Body, w.Body)
		}
		g.Params, w.Params, g.Body, w.Body = "", "", "", ""
		if redactedLater[id] && g.State != StatePending {
			w.State, w.DecideReason, w.Collected = g.State, g.DecideReason, g.Collected
		}
		if g != *w {
			bad(id, "row %+v, events %+v", g, *w)
		}
	}
	if err := got.Err(); err != nil {
		return err
	}
	if seen != len(want) {
		errs = append(errs, fmt.Errorf("%d proposals created by events, %d rows", len(want), seen))
	}
	if len(errs) > 0 {
		return fmt.Errorf("%v", errs)
	}
	return nil
}
