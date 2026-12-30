package entry

import (
	"context"

	"baton/internal/api"
	"baton/internal/store"
)

// ListThrough reads entry.list's first page through q at now.
func ListThrough(ctx context.Context, q store.Queryer, ws int64, in *api.EntryListIn, now int64) error {
	_, err := listPage(ctx, q, ws, now, in, DefaultLimit, "", nil)
	return err
}
