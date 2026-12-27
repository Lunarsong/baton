package search

// FieldTexts and FillSlice are fieldTexts and fillSlice, for the tests.
var (
	FieldTexts = fieldTexts
	FillSlice  = fillSlice
)

// SetSlice sets how many tickets a slice of the fill takes, and returns
// what puts it back.
func SetSlice(n int) (restore func()) {
	was := sliceTickets
	sliceTickets = n
	return func() { sliceTickets = was }
}
