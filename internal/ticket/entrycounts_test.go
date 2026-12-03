package ticket_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestCurrentViewEntryCounts: ticket.get's current view counts the
// ticket's entries by type, in every state, and its questions answered,
// each as entry.list's total for the same filter, so the activity's chips
// and At a glance need no read of their own (BAT-154, R375). The snapshot
// leaves them out.
func TestCurrentViewEntryCounts(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, body{"summary": body{"goal": "Totals are right."}})
		w.appendEntry(agent, key, body{"type": "note", "body": "First."})
		w.appendEntry(agent, key, body{"type": "note", "body": "Second."})
		w.appendEntry(agent, key, body{"type": "finding", "body": "A typo.", "fields": body{"severity": "minor"}})
		q := w.appendEntry(agent, key, body{"type": "question", "body": "Which first?", "fields": body{"addressee": "lead"}})
		w.appendEntry(agent, key, body{"type": "question", "body": "And then?", "fields": body{"addressee": "lead"}})
		w.appendEntry(w.lead, key, body{"type": "answer", "body": "Discount first.", "fields": body{"target": q.Entry.ID}})
		w.appendEntry(agent, key, body{"type": "evidence", "body": "Runs pass.", "fields": body{"evidence_key": "runs"}})
		w.appendEntry(agent, key, body{"type": "evidence", "body": "Runs pass again.", "fields": body{"evidence_key": "runs"}})

		ec := w.get(agent, key, query("view", "current")).Current.EntryCounts
		total := func(typ, state string) int {
			var out api.EntryListOut
			agent.CallQuery("entry.list", apitest.P{"key": key}, query("type", typ, "state", state, "limit", "1"), nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out.Total
		}
		want := map[string]int{"note": 2, "finding": 1, "question": 2, "answer": 1, "evidence": 2}
		for _, typ := range []string{"note", "status", "evidence", "handoff", "correction", "question", "answer", "finding"} {
			if got, list := ec.ByType[typ], total(typ, "all"); got != want[typ] || got != list {
				t.Errorf("%s: the view counts %d, entry.list %d, want %d", typ, got, list, want[typ])
			}
		}
		if got, list := ec.Answered, total("question", "answered"); got != 1 || got != list {
			t.Errorf("questions answered: the view counts %d, entry.list %d, want 1", got, list)
		}
		var snap map[string]any
		agent.Call("snapshot.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &snap)
		if _, ok := snap["entry_counts"]; ok {
			t.Errorf("the snapshot carries entry_counts")
		}
	})
}

// TestEntryCountsSize: the counts at their largest, every type at the
// most a count can say, fit the 250 bytes the view allows them.
func TestEntryCountsSize(t *testing.T) {
	ec := api.EntryCounts{ByType: map[string]int{}, Answered: 999999}
	for _, typ := range []string{"note", "status", "evidence", "handoff", "correction", "question", "answer", "finding", "decision", "review"} {
		ec.ByType[typ] = 999999
	}
	n := core.EncodedLen(map[string]any{"entry_counts": ec}) - len(`{}`)
	t.Logf(`"entry_counts" at its largest: %d bytes`, n)
	if n > 250 {
		t.Errorf(`"entry_counts" at its largest is %d bytes; the view allows 250`, n)
	}
}
