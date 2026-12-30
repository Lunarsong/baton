package feed_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/feed"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestReadNewestFirst (BAT-82): event.read with order=newest answers the
// last events first and goes back a page at a time by next_before, until it
// has given exactly the events a read from the start gives, under a ticket
// filter as without; a page keeps to its limit and to 16 KB. Its next_after
// is the head whatever the page, so newer events follow from there.
func TestReadNewestFirst(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a := f.agent("impl-1", "box-a", "implementer")
		one, two := a.create("PA", "Checkout flow"), a.create("PA", "Search")
		long := strings.Repeat("a long title ", 12)
		for range 60 {
			a.update(one, long)
			a.update(two, long)
		}
		forward := func(in api.EventReadIn) []int64 {
			t.Helper()
			var all []int64
			for {
				p := a.mustRead(in)
				all = append(all, seqs(p)...)
				if !p.HasMore {
					return all
				}
				in.After = p.NextAfter
			}
		}
		head := f.head("PA")
		for _, c := range []struct {
			name string
			in   api.EventReadIn
		}{
			{"all", api.EventReadIn{WS: "PA", Limit: 50}},
			{"a ticket", api.EventReadIn{WS: "PA", Limit: 25, Ticket: one}},
			{"a type", api.EventReadIn{WS: "PA", Limit: 500, Full: true, Types: []string{"ticket.updated"}}},
			{"exactly its limit", api.EventReadIn{WS: "PA", Limit: 1, Types: []string{"ticket.created"}, Ticket: two}},
		} {
			want := forward(c.in)
			slices.Reverse(want)
			back := c.in
			back.Order = feed.OrderNewest
			var got []int64
			pages := 0
			for {
				p := a.mustRead(back)
				pages++
				if len(p.Events) > c.in.Limit || len(encode(t, p)) > pageBudget {
					t.Fatalf("%s: a page of %d events, %d bytes", c.name, len(p.Events), len(encode(t, p)))
				}
				if p.NextAfter != head || p.HeadSeq != head || p.NextMark == "" {
					t.Fatalf("%s: a page back from the head goes on from %d (mark %q) with the head %d; want %d", c.name, p.NextAfter, p.NextMark, p.HeadSeq, head)
				}
				got = append(got, seqs(p)...)
				if !p.HasMore {
					if p.NextBefore != 0 {
						t.Errorf("%s: the last page names next_before %d", c.name, p.NextBefore)
					}
					break
				}
				back.Before = p.NextBefore
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s, newest first: %v; want %v", c.name, got, want)
			}
			if c.name != "exactly its limit" && pages < 2 {
				t.Errorf("%s: one page, which tells nothing of the next", c.name)
			}
		}
		// A place before every event, and one past the head, are pages too.
		if p := a.mustRead(api.EventReadIn{WS: "PA", Order: feed.OrderNewest, Before: 1}); len(p.Events) != 0 || p.HasMore {
			t.Errorf("before=1 answers %v", seqs(p))
		}
		if p := a.mustRead(api.EventReadIn{WS: "PA", Order: feed.OrderNewest, Before: head + 100, Limit: 1}); !slices.Equal(seqs(p), []int64{head}) {
			t.Errorf("a place past the head answers %v; want the last event, %d", seqs(p), head)
		}
		for _, in := range []api.EventReadIn{
			{Before: 5}, {Before: 5, Order: "oldest"}, {Order: "down"}, {Order: feed.OrderNewest, Before: -1},
			{Order: feed.OrderNewest, After: 3}, {Order: feed.OrderNewest, Mark: "1a2b3c4d"}, {Order: feed.OrderNewest, Wait: 1},
		} {
			in.WS = "PA"
			if _, err := a.read(ctx, in); code(err) != "validation_failed" {
				t.Errorf("%+v: %v; want validation_failed", in, err)
			}
		}
		if status, _, body := a.get("/v1/workspaces/PA/events?order=newest&limit=1"); status != http.StatusOK {
			t.Errorf("over HTTP: %d %s", status, body)
		}
	})
}
