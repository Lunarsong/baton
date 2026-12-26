package needs

import (
	"context"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/ticket"
)

// PartReads reads a's owed rows, Review, You asked, and Check and FYI
// through q at now, each as needs.get's part does, words and all.
func PartReads(ctx context.Context, q store.Queryer, a *core.Actor, now int64) (map[string]int, error) {
	spaces, err := scopeOf(ctx, q, a)
	if err != nil {
		return nil, err
	}
	c, p := &core.ReadCmd{Actor: a, Now: now}, partyOf(a, spaces)
	owed, err := owedRows(ctx, q, p, api.OwedDirBy, now)
	if err != nil {
		return nil, err
	}
	if owed, err = coordinatorRows(ctx, q, a, p, owed, now); err != nil {
		return nil, err
	}
	review, err := ticket.Review(ctx, q, a, p.Workspaces, now)
	if err != nil {
		return nil, err
	}
	asked, _, err := askedRows(ctx, q, c, p)
	if err != nil {
		return nil, err
	}
	answer, err := answering(ctx, q, c, p, owed, true)
	if err != nil {
		return nil, err
	}
	days := checkSince(now)
	checks, _, _, err := checkRows(ctx, q, c, spaces, true, true, answer, days, actsOnce(a, spaces, days))
	return map[string]int{partOwed: len(owed), partReview: len(review), partAsked: len(asked), partCheck: len(checks)}, err
}

// CoordScan is coordScan.
const CoordScan = coordScan

// ActSeqs is the events of the coordinators' acts in each of the workspaces
// ids since since, by workspace, as Finished and Check read them.
func ActSeqs(ctx context.Context, q store.Queryer, ids []int64, since int64) (map[int64][]int64, error) {
	var spaces []space
	for _, id := range ids {
		spaces = append(spaces, space{id: id})
	}
	of, err := coordinatorActsIn(ctx, q, spaces, store.NewSince(since))
	out := map[int64][]int64{}
	for ws, acts := range of {
		for _, a := range acts {
			out[ws] = append(out[ws], a.seq)
		}
	}
	return out, err
}
