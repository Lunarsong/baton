package search

import (
	"context"

	"baton/internal/api"
	"baton/internal/store"
)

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

// Statement is the statement search.query finds tickets by, and Sentence
// the sentence it shows of a text for the words typed.
var Statement = walk

func Sentence(text, typed string) string { return sentence(text, wordsOf(typed), api.SearchTextMax) }

// SetReading sets what runs in a search that has its turn, and returns what
// takes it out again.
func SetReading(f func(ctx context.Context, q store.Queryer) error) (restore func()) {
	reading = f
	return func() { reading = nil }
}
