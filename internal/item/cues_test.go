package item_test

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/item"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestExtract pins design 14's line rules (F6): unticked boxes after any
// list marker, TODO, FIXME and "next:", never a ticked box, a bare word
// that only starts with TODO, or a marker with nothing after it.
func TestExtract(t *testing.T) {
	text := strings.Join([]string{
		"- [ ] Check the rounding",
		"* [x] Done already",
		"1. TODO: add a test for refunds",
		"TODOS are not cues",
		"FIXME - flaky CI on the totals job",
		"Next: ask the reviewer",
		"  + [ ]   ",
		"plain prose with TODO inside",
		"[ ] " + strings.Repeat("é", item.CueTextMax+10),
	}, "\n")
	got := item.Extract(text)
	want := []string{"Check the rounding", "add a test for refunds", "flaky CI on the totals job", "ask the reviewer",
		strings.Repeat("é", item.CueTextMax)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Extract = %q\nwant %q", got, want)
	}
}

// TestCuesDeterministic: item.cues reads the summary's notes, the current
// hand-off (its body, and its next steps that name no item) and the notes
// after it, in that order, each cue with its line; a cue an open item
// already says names the item; a note before the hand-off and a next step
// naming an item are left out; two reads agree (cues_extract, cues_match).
func TestCuesDeterministic(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, body{"summary": body{"goal": "Order totals follow the decided rule.",
			"notes": "- [ ] Check the rounding\nTODO: add a test\n- [x] Read the rule\nnext: ship it"}})
		it := w.item(w.impl, tk, body{"text": "Add a test"})
		w.impl.Call("entry.append", apitest.P{"key": tk}, body{"idempotency_key": w.key("note"), "type": "note",
			"body": "TODO: an older thought"}).WantStatus(t, http.StatusCreated)
		w.walk(tk, "in-progress")
		var ho api.HandoffWriteOut
		w.handoff(w.impl, tk, body{"stopped_at": "Totals drafted.", "body": "FIXME flaky CI",
			"next": []string{"Reviewer re-checks F3", "Finish " + it.Item.ID}}).WantStatus(t, http.StatusCreated).JSON(t, &ho)
		var note api.EntryAppendOut
		w.impl.Call("entry.append", apitest.P{"key": tk}, body{"idempotency_key": w.key("note"), "type": "note",
			"body": "Found more:\n[ ] tell the reviewer"}).WantStatus(t, http.StatusCreated).JSON(t, &note)
		read := func() []api.ItemCue {
			var out api.ItemCuesOut
			w.rev.Call("item.cues", apitest.P{"key": tk}, nil).WantSuccess(t).JSON(t, &out)
			return out.Cues
		}
		got := read()
		hoID := ho.Handoff
		want := []api.ItemCue{
			{Text: "Check the rounding", Source: "summary", Line: 1},
			{Text: "add a test", Source: "summary", Line: 2, Item: it.Item.ID},
			{Text: "ship it", Source: "summary", Line: 4},
			{Text: "flaky CI", Source: "handoff", Ref: hoID, Line: 1},
			{Text: "Reviewer re-checks F3", Source: "handoff", Ref: hoID, Line: 2},
			{Text: "tell the reviewer", Source: "note", Ref: note.Entry.ID, Line: 2},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("item.cues = %+v\nwant %+v", got, want)
		}
		if again := read(); !reflect.DeepEqual(again, got) {
			t.Fatalf("a second read answered %+v; want the first's", again)
		}
	})
}
