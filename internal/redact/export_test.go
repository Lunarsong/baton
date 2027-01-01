package redact

import (
	"context"
	"testing"
	"time"

	"baton/internal/store"
)

// Holding is the condition every search for a text puts in its query.
var Holding = holding

// NameTickets has redaction.applied name n tickets at most, until the test
// ends.
func NameTickets(t *testing.T, n int) {
	was := ticketsNamedMax
	ticketsNamedMax = n
	t.Cleanup(func() { ticketsNamedMax = was })
}

// RuleLook has a redaction look for what expressions match for d, until the
// test ends.
func RuleLook(t *testing.T, d time.Duration) {
	was := ruleLook
	ruleLook = d
	t.Cleanup(func() { ruleLook = was })
}

// AfterClear has the next clear run f once it has given back the writer,
// before it marks what it reached.
func AfterClear(t *testing.T, f func()) {
	t.Cleanup(func() { afterClear = func() {} })
	afterClear = func() {
		afterClear = func() {}
		f()
	}
}

// FitAck keeps a redaction's answer within its size.
var FitAck = fitAck

// PlanSearches runs redaction.plan's searches for the targets' words
// elsewhere, in rows and in event payloads, through q, and returns how
// many places each found: a test counts their queries (FC-G2).
func PlanSearches(ctx context.Context, q store.Queryer, ws int64, wsKey string, targets []Target) (rows, events int, err error) {
	spots := make([]*spot, len(targets))
	for i, t := range targets {
		s, p, err := locate(ctx, q, ws, wsKey, t)
		if err != nil {
			return 0, 0, err
		}
		if p != nil {
			return 0, 0, p
		}
		spots[i] = s
	}
	occ, err := occurrences(ctx, q, ws, wsKey, spots)
	if err != nil {
		return 0, 0, err
	}
	_, evs, err := tickable(ctx, q, ws, wsKey, spots)
	return len(occ), len(evs), err
}
