package similar

import (
	"context"

	"baton/internal/store"
)

// SetPostingsCap sets the postings' cap for a test and returns the undo.
func SetPostingsCap(n int64) func() {
	old := postingsCap
	postingsCap = n
	return func() { postingsCap = old }
}

// heldFor is workspace ws of st's database's held postings, or nil.
func heldFor(st *store.Store, ws int64) *wsIndex {
	_, _, genesis, _, err := heads(context.Background(), st.R, ws, 0)
	if err != nil {
		return nil
	}
	return postings.get(cacheKey(ws, genesis))
}

// Held says whether workspace ws of st's database has postings held in
// memory.
func Held(st *store.Store, ws int64) bool { return heldFor(st, ws) != nil }

// HeldRef is workspace ws of st's database's held postings, for HeldIs,
// or nil when none are held.
func HeldRef(st *store.Store, ws int64) any {
	if ix := heldFor(st, ws); ix != nil {
		return ix
	}
	return nil
}

// FitRow, FitStats and WeekOf are the fitters and the week a count falls
// in, and Dismiss is similar.dismiss, for the tests.
var (
	FitRow   = fitRow
	FitStats = fitStats
	WeekOf   = weekOf
	Dismiss  = dismiss
)

// HeldBytes is the size of workspace ws's postings held in memory, 0 when
// none are held.
func HeldBytes(st *store.Store, ws int64) int64 {
	if ix := heldFor(st, ws); ix != nil {
		return ix.bytes()
	}
	return 0
}

// SetAfterIndex sets the step a ranking runs between its catch-up and its
// scoring, and returns the undo.
func SetAfterIndex(f func()) func() {
	old := afterIndex
	afterIndex = f
	return func() { afterIndex = old }
}

// MoveHeld moves workspace ws's held postings of from's database to the
// key of to's: as if to were from's database restored, the same first
// event with another chain after it. It returns them, for HeldIs, or nil
// when none were held.
func MoveHeld(from, to *store.Store, ws int64) any {
	ix := heldFor(from, ws)
	_, _, genesis, _, err := heads(context.Background(), to.R, ws, 0)
	if ix == nil || err != nil {
		return nil
	}
	postings.mu.Lock()
	defer postings.mu.Unlock()
	for k, o := range postings.byKey {
		if o == ix {
			delete(postings.byKey, k)
		}
	}
	postings.byKey[cacheKey(ws, genesis)] = ix
	return ix
}

// HeldIs says whether ix, from MoveHeld, are the postings held for
// workspace ws of st's database.
func HeldIs(st *store.Store, ws int64, ix any) bool {
	held := heldFor(st, ws)
	return held != nil && any(held) == ix
}
