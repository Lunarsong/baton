package search

// The package's own functions, for the tests.
var (
	FieldTexts  = fieldTexts
	TicketTexts = ticketTexts
	FillSlice   = fillSlice
)

// SetSlice sets how many tickets a slice of the fill takes, and returns
// what puts it back.
func SetSlice(n int) (restore func()) {
	was := sliceTickets
	sliceTickets = n
	return func() { sliceTickets = was }
}
