package wait

import (
	"context"
	"slices"

	"baton/internal/store"
)

// ClosedOwedBy reports whether a wait an act closed, in workspace ws, was
// owed by any of parties: a handle first, then role:<label> (design
// section 3). A wait owed by any_human is owed by none of them. The waits are the one with id, which
// the act cancelled or closed, and those its event at seq satisfied, as an
// approve satisfies its approval wait. Who owes a wait is who owes it now,
// as resolve names it for an open one.
func ClosedOwedBy(ctx context.Context, q store.Queryer, ws, seq int64, id string, parties []string) (bool, error) {
	if len(parties) == 0 {
		return false, nil
	}
	list, err := list(ctx, q, "SELECT "+columns+from+" WHERE w.workspace_id = ? AND (w.id = ? OR w.satisfied_by_seq = ?)", ws, id, seq)
	if err != nil || len(list) == 0 {
		return false, err
	}
	named, err := resolve(ctx, q, ws, list)
	if err != nil {
		return false, err
	}
	// A wait owed by any person is no one person's: only the workspace's
	// admins, who see every act, are shown it (the 02 Dec ruling).
	owes := func(p string) bool { return p != partyAnyHuman && slices.Contains(parties, p) }
	for _, n := range named {
		if n.By.Party == partyAnyHuman {
			continue
		}
		if slices.Contains(n.By.Actors, parties[0]) || owes(n.By.Party) || slices.ContainsFunc(n.Parties, owes) {
			return true, nil
		}
	}
	return false, nil
}
