package main

import "testing"

// An applied move the reading refused for items_unsettled is explained by
// an item of the ticket's changed by another writer in between: any
// change raises its touched_seq, and a closed or re-owned item is no
// longer the mover's open one. Nothing on another ticket explains it, nor
// a summary edit, which only makes more items unsettled.
func TestExplainsItemsUnsettled(t *testing.T) {
	for _, c := range []struct {
		name string
		e    logged
		want bool
	}{
		{"an item of the ticket's updated", logged{typ: "item.updated", tickets: []string{"t1"}}, true},
		{"an item of another ticket's updated", logged{typ: "item.updated", tickets: []string{"t2"}}, false},
		{"a summary edit of the ticket", logged{typ: "summary.updated", tickets: []string{"t1"}}, false},
	} {
		if got := explains("items_unsettled", "t1", "in-review", c.e); got != c.want {
			t.Errorf("%s: explains = %v, want %v", c.name, got, c.want)
		}
	}
}
