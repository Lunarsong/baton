package ticket

import (
	"context"
	"fmt"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/workflow"
)

// LoadByKey is loadByKey, the loader the ticket operations share, for a
// test: the id of the ticket key names in workspace ws.
func LoadByKey(ctx context.Context, q store.Queryer, ws int64, key string) (string, error) {
	r, err := loadByKey(ctx, q, ws, key)
	if err != nil {
		return "", err
	}
	return r.ID, nil
}

// NumbersOf is numbersOf: each ticket's key number and state, by id.
func NumbersOf(ctx context.Context, q store.Queryer, ws int64, ids []string) (map[string]string, error) {
	got, err := numbersOf(ctx, q, ws, ids)
	out := map[string]string{}
	for id, t := range got {
		out[id] = fmt.Sprintf("%d %s", t.number, t.state)
	}
	return out, err
}

// SinceSeen is ticket.get's since_seen and read_seq for a on the ticket
// key names, its own reads made through cq: the space and the ticket are
// loaded through q, as ticket.get loads them before it.
func SinceSeen(ctx context.Context, q, cq store.Queryer, ws int64, a *core.Actor, key string) (*api.ArcSinceSeen, int64, error) {
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return nil, 0, err
	}
	r, err := loadByKey(ctx, q, ws, key)
	if err != nil {
		return nil, 0, err
	}
	sp.withArc(r.Type)
	return sinceSeen(ctx, cq, ws, a, sp, r)
}

// SnapshotAt is snapshot.get's builder at a given time.
var SnapshotAt = snapshotAt

// SetFacts makes the operations evaluate moves with f's facts until the
// test ends: the made-up facts of later slices' tables (open waits,
// findings), so that their refusals are tested from slice 1 on.
func SetFacts(t testing.TB, f FactsFunc) {
	old := factsFor.Load()
	factsFor.Store(&f)
	t.Cleanup(func() { factsFor.Store(old) })
}

// PersonMayUndo is Undoer.May for person a's undo of ticket key of
// workspace ws, read as Finished reads it.
func PersonMayUndo(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, key, undo, to string) (bool, error) {
	id, err := LoadByKey(ctx, q, ws, key)
	if err != nil {
		return false, err
	}
	t, err := ActTicketOf(ctx, q, ws, id)
	if err != nil {
		return false, err
	}
	return NewUndoer(a).May(ctx, q, ws, t, undo, to)
}

// ArcRollup is an arc's rollup as ticket.get gives it at now, its own
// reads made through cq: the space and the arc are loaded through q, as
// ticket.get loads them before it.
func ArcRollup(ctx context.Context, q, cq store.Queryer, ws, now int64, a *core.Actor, key string) (*api.ArcRollup, error) {
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	r, err := loadByKey(ctx, q, ws, key)
	if err != nil {
		return nil, err
	}
	sp.withArc(r.Type)
	return arcRollup(ctx, cq, ws, now, a, sp, r)
}

// ListThrough is ticket.list with its read made through q, which may count
// the statements.
func ListThrough(ctx context.Context, c *core.ReadCmd, in *api.TicketListIn, q store.Queryer) (*api.TicketListOut, error) {
	return listThrough(ctx, c, in, func(ctx context.Context, fn func(context.Context, store.Queryer) error) error { return fn(ctx, q) })
}

// WholeTree is the statement that reads a workspace's whole arc tree, as
// q sees it.
func WholeTree(ctx context.Context, q store.Queryer, ws int64) error {
	_, err := ReadArcTree(ctx, q, ws, workflow.ArcTypeDefault)
	return err
}

// ArcsAbove is the keys of the tickets a list page reads for rows with
// these parents, by id.
func ArcsAbove(ctx context.Context, q store.Queryer, ws int64, wsKey string, parents ...string) (map[string]bool, error) {
	t, err := readArcsAbove(ctx, q, ws, wsKey, workflow.ArcTypeDefault, parents)
	if err != nil {
		return nil, err
	}
	keys := map[string]bool{}
	for k := range t.byKey {
		keys[k] = true
	}
	return keys, nil
}

// ResultPictureSQL is the reminder's one statement, for its plan (R216).
const ResultPictureSQL = resultPictureSQL

// ProgressThrough is progress.get with its read made through q, which may
// count the statements.
func ProgressThrough(ctx context.Context, c *core.ReadCmd, in *api.ProgressGetIn, q store.Queryer) (*api.ProgressGetOut, error) {
	return progressThrough(ctx, c, in, func(ctx context.Context, fn func(context.Context, store.Queryer) error) error { return fn(ctx, q) })
}

// FirstSentence is firstSentence.
func FirstSentence(text string) string { return firstSentence(text) }

// StandsOn is the state a ticket that went through states, oldest first,
// was approved out of, by the approval it stands on; "" on none.
func StandsOn(wc *workflow.Config, states ...string) string {
	j := approvalJudge{wc: wc}
	for i := len(states) - 1; i > 0; i-- {
		if approves, ends := j.read(states[i-1], states[i]); approves {
			return states[i-1]
		} else if ends {
			return ""
		}
	}
	return ""
}

// SetProjectPageBudget has a page of projects hold n bytes, for a test of
// one that is full; the func it returns puts ProjectPageBudget back.
func SetProjectPageBudget(n int) (restore func()) {
	was := projectPageBudget
	projectPageBudget = n
	return func() { projectPageBudget = was }
}
