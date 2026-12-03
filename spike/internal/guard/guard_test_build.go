//go:build guardtest

package guard

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// Known lists every guard a test build may switch off, with what removing it
// means. scripts/guard-check.sh switches each off in turn.
var Known = map[string]string{
	"lock":               "skip the workspace lock statement; read the head lazily at append",
	"single_writer":      "SQLite only: a pool of 8 writer connections with deferred transactions",
	"writer_fifo":        "no first-come-first-served gate in front of the writer: database/sql hands the connection to a random waiter",
	"claim_index":        "drop the unique partial index on active claims and insert without ON CONFLICT",
	"instance_lock":      "take no instance lock before migrating and serving",
	"expire_once":        "expire a dead claim by id alone and always record claim.expired",
	"revoke_once":        "revoke an ended session's claim whatever its state, and always record claim.revoked",
	"holder_session":     "renew and release by ticket, ignoring the holding session",
	"holder_expiry":      "renew and release a claim whose lease has run out",
	"claim_version":      "takeover ignores expected_claim_version",
	"claim_id":           "takeover takes the ticket's active claim whatever expected_claim_id names",
	"takeover_authority": "any session may take over another principal's claim",
	"retry_result":       "a takeover or release retried by its own session is refused instead of returning its result",
	"row_version":        "summary update ignores expected_version",
	"idem_lookup":        "skip both idempotency lookups and store keys with ON CONFLICT DO NOTHING",
	"idem_hash":          "replay a stored key without comparing the request hash",
	"idem_replay":        "a committed retry is refused as idempotency_key_reused instead of replaying (a mutation)",
	"idem_recheck":       "skip the second idempotency lookup under the lock",
	"wip":                "skip the WIP check",
	"session_recheck":    "skip the session recheck after the lock",
	"end_lock_order":     "session end reads claims before locking workspaces",
	"detach":             "run the write transaction on the caller's context",
	"panic_recover":      "the HTTP layer leaves a handler's panic to net/http, which only logs it",
	"commit_detach":      "the transaction begins on the deadline's context, so the time-out can cancel COMMIT",
	"timeout_busy":       "after the write time-out, only context.DeadlineExceeded maps to 503 busy",
	"monotonic_now":      "now is the wall clock alone",
	"busy_timeout":       "no limit on the lock wait",
	"whole_budget":       "PostgreSQL bounds each lock attempt (lock_timeout), not the lock statement's whole wait",
	"text_validation":    "skip the NUL, UTF-8 and identifier checks of step 2",
	"feed_wake":          "long-poll skips the watermark re-check after its read",
	"feed_head":          "a page's head_seq is the watermark, raised only to the page's own last event",
	"feed_auth":          "a long-poll checks its credential only when it starts",
	"read_detach":        "feed reads run on the caller's context",
	"read_pool":          "PostgreSQL reads share the writers' pool",
	"chain_links":        "the chain hash leaves out payload_hash and prev_hash",
}

var off = parse(os.Getenv("SPIKE_GUARD_OFF"))

func parse(s string) map[string]bool {
	m := map[string]bool{}
	for _, name := range strings.Split(s, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if _, ok := Known[name]; !ok {
			panic(fmt.Sprintf("SPIKE_GUARD_OFF: unknown guard %q", name))
		}
		m[name] = true
	}
	return m
}

// Off reports whether the named guard is switched off in this test build.
func Off(name string) bool {
	if _, ok := Known[name]; !ok {
		panic(fmt.Sprintf("guard.Off: unknown guard %q", name))
	}
	return off[name]
}

// Disabled lists the guards switched off in this build, sorted.
func Disabled() []string {
	var names []string
	for n := range off {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
