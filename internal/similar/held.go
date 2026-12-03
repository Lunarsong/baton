package similar

import (
	"context"

	"baton/internal/store"
)

// HeldPostings says whether this process holds workspace ws of st's
// database's postings in memory. None are held until a ranking reads the
// workspace (plan section 3): the first start builds the derived rows
// alone.
func HeldPostings(st *store.Store, ws int64) bool {
	_, _, genesis, _, err := heads(context.Background(), st.R, ws, 0)
	return err == nil && postings.get(cacheKey(ws, genesis)) != nil
}
