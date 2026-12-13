package ticket_test

import (
	"context"

	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/ticket"
)

// mayApprove is ticket.CoordinatorMayApprove for agent handle acting as
// role in PA: what needs.get's may_take says of key's approval.
func (w *world) mayApprove(handle, role, key string) bool {
	w.t.Helper()
	ws := w.WS(apitest.PA)
	a := &core.Actor{ID: w.ActorID(handle), Handle: handle, Kind: core.KindAgent, Roles: map[int64]string{ws: role}}
	ok, err := ticket.CoordinatorMayApprove(context.Background(), w.Store().R, a, ws, key)
	if err != nil {
		w.t.Fatal(err)
	}
	return ok
}
