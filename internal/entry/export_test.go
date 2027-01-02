package entry

import (
	"context"
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/store"
)

// ListThrough reads entry.list's first page through q at now.
func ListThrough(ctx context.Context, q store.Queryer, ws int64, in *api.EntryListIn, now int64) error {
	_, err := listPage(ctx, q, ws, now, in, DefaultLimit, "", nil)
	return err
}

// Page reads entry.list's first page of at most limit entries through q.
func Page(ctx context.Context, q store.Queryer, ws int64, in *api.EntryListIn, limit int, now int64) (*api.EntryListOut, error) {
	return listPage(ctx, q, ws, now, in, limit, queryPrint(in.Key, in), nil)
}

// KeepFrom is keepFrom.
const KeepFrom = keepFrom

// KeptAt is the event that a ticket's entries are kept as of, 0 for none.
func KeptAt(ws int64, ticketID string) int64 {
	if l := kept.get(keptKey{ws, ticketID}); l != nil {
		return l.seq
	}
	return 0
}

// KeptFirst is the newest outline kept of a ticket's entries, the same one
// while what is kept holds.
func KeptFirst(ws int64, ticketID string) any {
	if l := kept.get(keptKey{ws, ticketID}); l != nil {
		return l.list[0]
	}
	return nil
}

// KeptText is all that is kept of a ticket's entries, as text.
func KeptText(ws int64, ticketID string) string {
	var out strings.Builder
	if l := kept.get(keptKey{ws, ticketID}); l != nil {
		for _, e := range l.list {
			fmt.Fprintf(&out, "%+v\n", *e)
		}
	}
	return out.String()
}
