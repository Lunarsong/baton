package similar

import "time"

// SetRelatedCap sets how many candidates related_open scores L for, and
// returns the function that restores it.
func SetRelatedCap(n int) func() {
	old := relatedCap
	relatedCap = n
	return func() { relatedCap = old }
}

// SetRelatedTook has related_open tell took each part's time, the
// ranking's and the in-lock rescore's, and returns the undo.
func SetRelatedTook(took func(part string, d time.Duration)) func() {
	old := relatedTook
	relatedTook = took
	return func() { relatedTook = old }
}

// SetRelatedRanked has ranked run as each related_open ranking ends,
// before its command's lock, and returns the undo.
func SetRelatedRanked(ranked func()) func() {
	old := relatedRanked
	relatedRanked = ranked
	return func() { relatedRanked = old }
}
