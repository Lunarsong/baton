package main

import (
	"encoding/json"
	"testing"
)

// A column's count leaves out what the product's WIP limit leaves out
// (R245, R327): the work a pause holds, by its nearest arc walked up to
// the first arc the focus lists (a paused arc's own work too), and
// documents. Counting them made the soak predict wip_limit_reached for a
// move the product rightly applied.
func TestColumnCountsLeavePausedWorkAndDocuments(t *testing.T) {
	tickets := []wipRow{
		{id: "a1", key: "PA-13", typ: "arc", state: "building"},
		{id: "a2", key: "PA-14", typ: "arc", state: "building"},
		{id: "a4", key: "PA-16", typ: "arc", state: "building", parent: "a1"}, // a smaller arc inside PA-13
		{id: "t3", key: "PA-3", typ: "task", state: "in-progress", parent: "a1"},
		{id: "t4", key: "PA-4", typ: "task", state: "in-progress", parent: "a2"},
		{id: "t8", key: "PA-8", typ: "task", state: "in-progress", parent: "a4"},
		{id: "t9", key: "PA-9", typ: "task", state: "in-progress", parent: "t3"}, // under PA-3, so PA-13's work
		{id: "t11", key: "PA-11", typ: "task", state: "in-progress"},
		{id: "d1", key: "PA-20", typ: "design", state: "in-progress"}, // a document whose state shares the column's name
	}
	for _, c := range []struct {
		name, focus      string
		inProgress, arcs int // in in-progress, and arcs in building, each paused one left out
	}{
		{"no focus", ``, 5, 3},
		{"nothing paused", `{"now":[{"arc":"PA-13"}],"next":[{"arc":"PA-14"}]}`, 5, 3},
		{"PA-13 paused", `{"now":[{"arc":"PA-14"}],"paused":[{"arc":"PA-13","at":1}]}`, 2, 1},
		{"PA-13 paused, PA-16 excepted", `{"now":[{"arc":"PA-14"}],"paused":[{"arc":"PA-13","except":["PA-16"]}]}`, 3, 2},
		{"both paused", `{"paused":[{"arc":"PA-13"},{"arc":"PA-14"}]}`, 1, 0},
	} {
		var f focusBody
		if c.focus != "" {
			if err := json.Unmarshal([]byte(c.focus), &f); err != nil {
				t.Fatal(err)
			}
		}
		got := columnCounts(tickets, f, "arc", "design")
		if got["in-progress"] != c.inProgress || got["building"] != c.arcs {
			t.Errorf("%s: in-progress %d, building %d; want %d and %d", c.name, got["in-progress"], got["building"], c.inProgress, c.arcs)
		}
	}
}

// A move the reading called wip_limit_reached for applies when, in
// between, another writer took work out of the column: a move out of it,
// a focus change (a pause), or a parent link added or removed, which can
// put a ticket under a paused arc. Nothing else explains it.
func TestExplainsWIPByAPause(t *testing.T) {
	for _, c := range []struct {
		e    logged
		want bool
	}{
		{logged{typ: "ticket.transitioned", payload: map[string]any{"from": "in-progress"}}, true},
		{logged{typ: "ticket.transitioned", payload: map[string]any{"from": "ready"}}, false},
		{logged{typ: "focus.changed"}, true},
		{logged{typ: "link.added", payload: map[string]any{"kind": "child-of"}}, true},
		{logged{typ: "link.removed", payload: map[string]any{"kind": "child-of"}}, true},
		{logged{typ: "link.added", payload: map[string]any{"kind": "relates-to"}}, false},
		{logged{typ: "ticket.updated"}, false},
	} {
		if got := explains("wip_limit_reached", "t11", "in-progress", c.e); got != c.want {
			t.Errorf("explains(wip_limit_reached, %s %v) = %v, want %v", c.e.typ, c.e.payload, got, c.want)
		}
	}
}
