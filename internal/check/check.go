// Package check states Baton's invariants as queries over the database, so
// that the tests, the soak and P11's integration run assert the same things
// after their writes have finished.
//
// It holds the runner and the checks on the tables the foundation owns:
// every event stream's hash chain, verified head first (E7), with no event
// outside it, one effect per
// idempotency key in its life (I11, R449, R451), every event's four actor
// columns agreeing with its actor JSON, and E7's insert-only checks: entry
// bodies and fields match the events that created them (slice 2a);
// decision answers match the events that recorded them, and decision
// entries their answers (slice 2b, I13). Feature packages register their
// rows-against-events checks through their deps.Module (tickets, members
// and config, identity).
package check

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"baton/internal/store"
)

// Check is one invariant.
type Check struct {
	// Name says what a violation is ("a ticket without its ticket.created").
	Name string
	// Group lets a caller skip a family of checks: a world built by
	// inserting rows directly skips the identity and member
	// rows-against-events checks, whose rows have no events.
	Group string
	// Files says the check reads the stored files as well as rows. baton
	// audit verify runs it after its snapshot, on the rows as they stand:
	// files have no snapshot, so rows from before a write beside it would
	// disagree with them.
	Files bool
	// Run returns nil when the invariant holds, reading through q.
	Run func(ctx context.Context, q store.Queryer) error
}

// The groups of the foundation's checks.
const (
	GroupChain       = "chain"
	GroupIdempotency = "idempotency"
	GroupEvents      = "events"
)

// Run runs every check whose group is not skipped and returns every
// violation, joined, or nil.
func Run(ctx context.Context, q store.Queryer, checks []Check, skipGroups ...string) error {
	skip := map[string]bool{}
	for _, g := range skipGroups {
		skip[g] = true
	}
	var errs []error
	for _, c := range checks {
		if skip[c.Group] {
			continue
		}
		if err := c.Run(ctx, q); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", c.Name, err))
		}
	}
	return errors.Join(errs...)
}

// CountZero is a check whose query counts violations.
//
// A query that looks up a row's own events by object_id compares their type
// with an empty string appended, which no index serves. SQLite, which has no
// statistics (store.Migrate), would otherwise choose the index on
// (workspace_id, type) for a subquery that names both, and read every event
// of the type for each row; by object_id it reads the row's own few events.
// TestAuditReadsNoListForEachRow (internal/apitest) holds every check to it.
func CountZero(name, group, query string, args ...any) Check {
	return Check{Name: name, Group: group, Run: func(ctx context.Context, q store.Queryer) error {
		var n int64
		if err := q.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
			return fmt.Errorf("query: %w", err)
		}
		if n != 0 {
			return fmt.Errorf("%d found", n)
		}
		return nil
	}}
}

// IdemTTL is how long an idempotency key lasts (API reference §A8).
const IdemTTL = 7 * 24 * time.Hour

// Foundation returns the checks on the tables the foundation owns: every
// chain, the events no chain holds, the idempotency records, and the events'
// actor columns, types and objects.
func Foundation() []Check {
	// A key lasts IdemTTL (appendix A8; R449, R451). A use at least
	// that long after an earlier one is a new request, whose record
	// replaces the expired one whether or not it records an event: the
	// earlier keyed event keeps every rule without a record, as its key's
	// record was made at least a life after it (expires_at less the life
	// is at least the event's at plus the life). Two keyed events of a key
	// less than a life apart are one effect too many. Each key's events
	// are compared in seq order with the one before only: any pair less
	// than a life apart has such a neighbouring pair between it, since the
	// gaps add up, so no event is compared with every other.
	life := IdemTTL.Milliseconds()
	return []Check{
		{Name: "every stream's hash chain verifies, head first", Group: GroupChain, Run: func(ctx context.Context, q store.Queryer) error {
			return NewVerifier().VerifyAll(ctx, q)
		}},
		CountZero("more than one effect for an idempotency key", GroupIdempotency,
			`SELECT COUNT(*) FROM (SELECT DISTINCT workspace_id, actor_id, idempotency_key FROM (SELECT workspace_id, actor_id,
			 idempotency_key, at - LAG(at) OVER (PARTITION BY workspace_id, actor_id, idempotency_key ORDER BY seq) AS gap
			 FROM event WHERE idempotency_key <> '') g WHERE gap < ?) d`, life),
		CountZero("an idempotency record naming an event that is not its key's", GroupIdempotency,
			`SELECT COUNT(*) FROM idempotency i WHERE i.event_seq <> 0 AND NOT EXISTS (SELECT 1 FROM event e
			 WHERE e.workspace_id = i.workspace_id AND e.seq = i.event_seq AND e.idempotency_key = i.key AND e.actor_id = i.actor_id)`),
		CountZero("a keyed event without its idempotency record", GroupIdempotency,
			`SELECT COUNT(*) FROM event e WHERE e.idempotency_key <> '' AND NOT EXISTS (SELECT 1 FROM idempotency i
			 WHERE i.workspace_id = e.workspace_id AND i.actor_id = e.actor_id AND i.key = e.idempotency_key
			 AND (i.event_seq = e.seq OR i.expires_at - ? >= e.at + ?))`, life, life),
		{Name: "an event whose actor columns disagree with its actor JSON", Group: GroupEvents, Run: actorCopies},
		// SQLite keeps bytes in a column of text as bytes, which equal no
		// text, so no query finds the row. A comparison with an empty string
		// appended (CountZero), or one in Go, reads them as text, so the
		// columns the checks compare so are checked here. PostgreSQL's hold
		// only text.
		CountZero("an event's type or object, or a workspace's key, stored as bytes", GroupEvents,
			`SELECT (SELECT COUNT(*) FROM event WHERE type <> type || '' OR object_id <> object_id || '')
			 + (SELECT COUNT(*) FROM workspace WHERE key <> key || '')`),
		{Name: "an event its stream's chain does not hold: past its head, before the first, or of no stream", Group: GroupEvents, Run: OutsideChains},
		CountZero("an event_audience row naming no event of its workspace (P-12)", GroupEvents,
			`SELECT COUNT(*) FROM event_audience a WHERE NOT EXISTS (SELECT 1 FROM event e
			 WHERE e.workspace_id = a.workspace_id AND e.seq = a.seq)`),
		{Name: "an entry whose body or fields differ from its entry.appended payload (E7)", Group: GroupInsertOnly, Run: VerifyEntries},
		{Name: "a decision answer whose words differ from the event that recorded it (E7)", Group: GroupInsertOnly, Run: VerifyDecisionAnswers},
		{Name: "a decision entry that no answer wrote, or whose words differ from its answer (I13)", Group: GroupInsertOnly,
			Run: VerifyDecisionEntries},
		{Name: "attachment_ref other than a rescan of the text it derives from (ruling 34)", Group: GroupAttachmentRefs, Run: AttachmentRefs},
	}
}

// RedactedObjects lists the objects with a redacted event (appendix D6):
// their rows are what the redaction left, which their events no longer
// rebuild, so a rows-against-events check leaves them to the redaction's
// own record. A summary's redacted events name its ticket's id too.
func RedactedObjects(ctx context.Context, q store.Queryer) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, "SELECT DISTINCT object_type, object_id FROM event WHERE redacted = 1")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var typ, id string
		if err := rows.Scan(&typ, &id); err != nil {
			return nil, err
		}
		out[id] = true
		if typ == "summary" {
			out["t_"+strings.TrimPrefix(id, "sm_")] = true
		}
	}
	return out, rows.Err()
}
