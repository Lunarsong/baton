package feed_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// The feed's part of slice 2b (plan section 2; appendix A9): a compact
// decision.answered, decision.recorded or decision.defaulted event carries
// the answer as data, verbatim, without full=true, and a decision's events
// name it by its key. The decision package records these events; here a
// test handler records them, in the shape and stream it does, so that the
// feed's own code is what the tests exercise.

// answered are the events whose payload is an answer.
var answered = []string{"decision.answered", "decision.recorded", "decision.defaulted"}

// bindDecisionWrites binds decision.raise to a test handler that records a
// decision (a row numbered as the decision package numbers it, and its
// decision.raised event) and then the three answer events, each with the
// answer {kind, option, text, comment, reasoning} as its payload: text and
// reasoning are the request's fields.context, the comment its question.
func bindDecisionWrites(r *registry.Registry) {
	core.BindWrite(r, "decision.raise", core.Write[api.DecisionRaiseIn, struct{}, api.DecisionRaiseOut]{
		Apply: func(c *core.Cmd, in *api.DecisionRaiseIn, _ *struct{}) (*api.DecisionRaiseOut, error) {
			var n int64
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT next_decision_no FROM workspace WHERE id = ?", c.WS).Scan(&n); err != nil {
				return nil, err
			}
			id, key := clock.NewID("d"), c.WSKey+"-D"+strconv.FormatInt(n, 10)
			seq, err := c.Emit(core.EventIn{Type: "decision.raised", ObjectType: "decision", ObjectID: id, VersionAfter: 1,
				Payload: map[string]any{"question": in.Body.Question}})
			if err != nil {
				return nil, err
			}
			if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO decision (id, workspace_id, number, kind, question, addressee, state,
				raised_by, raised_by_kind, created_seq, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, ?, 'technical', ?, 'role:reviewer', 'open', ?, ?, ?, ?, ?, ?, ?)`,
				id, c.WS, n, in.Body.Question, c.Actor.ID, c.Actor.Kind, seq, c.Now, c.Actor.ID, c.Now,
				c.Actor.ID); err != nil {
				return nil, err
			}
			if _, err := c.Q.ExecContext(c.Ctx, "UPDATE workspace SET next_decision_no = ? WHERE id = ?", n+1, c.WS); err != nil {
				return nil, err
			}
			text := ""
			if in.Body.Fields != nil {
				text = in.Body.Fields.Context
			}
			for _, typ := range answered {
				if _, err := c.Emit(core.EventIn{Type: typ, ObjectType: "decision", ObjectID: id, VersionAfter: 2,
					Payload: map[string]any{"kind": "change", "option": "A", "text": text, "comment": in.Body.Question,
						"reasoning": text}}); err != nil {
					return nil, err
				}
			}
			return &api.DecisionRaiseOut{Decision: api.DecisionRef{Key: key, State: api.DecisionOpen, Version: 1},
				WaitsCreated: []api.WaitRef{}, EventSeq: seq}, nil
		},
	})
}

// raise records a decision whose answer's text is text and whose comment
// is comment, as w, and returns its key.
func (w *who) raise(text, comment string) string {
	w.f.t.Helper()
	r, err := w.execute(ctx, "decision.raise", &api.DecisionRaiseIn{WS: "PA", Body: api.DecisionRaiseBody{
		IdempotencyKey: fmt.Sprintf("PA:decision:%d", w.f.keys.Add(1)), Question: comment, Addressee: "role:reviewer",
		Options: []api.DecisionOption{{Key: "A", Label: "One"}, {Key: "B", Label: "Two"}}, Recommendation: api.DecisionRecommendation{Option: "A"},
		Fields: &api.DecisionRaiseFields{Context: text}}})
	if err != nil {
		w.f.t.Fatalf("decision.raise as %s: %v", w.handle, err)
	}
	return r.Value.(*api.DecisionRaiseOut).Decision.Key
}

// answerData is an answer event's data.
type answerData struct {
	Kind      string `json:"kind"`
	Option    string `json:"option"`
	Text      string `json:"text"`
	Comment   string `json:"comment"`
	Reasoning string `json:"reasoning"`
}

// wireEvent is an event as the HTTP reply carries it, its data kept raw.
type wireEvent struct {
	Seq    int64           `json:"seq"`
	Type   string          `json:"type"`
	Object string          `json:"object"`
	Actor  map[string]any  `json:"actor"`
	Data   json.RawMessage `json:"data"`
}

type wirePage struct {
	Events    []wireEvent `json:"events"`
	NextAfter int64       `json:"next_after"`
	HasMore   bool        `json:"has_more"`
}

// TestCompactAnswerEventsVerbatim: an agent long-polling types=decision.*
// reads each answer's words in the compact event's data, byte for byte:
// combining marks, CRLF, U+200B, emoji with a skin tone, quotes, markup and
// U+2028 come back as sent, through core and over HTTP. Other events stay
// compact, without data; full=true still gives every payload. Guard
// verbatim_feed.
func TestCompactAnswerEventsVerbatim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a := f.agent("impl-1", "box-a", "implementer")
		rev := f.agent("rev-1", "box-c", "reviewer")
		ticket := a.create("PA", "Checkout flow")
		text := "A, but list the discount above the gift card.\r\nKeep e\u0301 and \u00e9 apart,\u200bjoined \U0001F44D\U0001F3FD, \"quoted\" <b>&amp;</b> \\ end\u2028."
		comment := "Check the e\u0301mail receipt\r\ntoo \u200b\U0001F9FE."
		after := f.head("PA")
		a.update(ticket, "Checkout flow, retitled")
		key := rev.raise(text, comment)
		if key != "PA-D1" {
			t.Fatalf("the first decision's key is %s", key)
		}

		// Through core: compact by default.
		p := a.mustRead(api.EventReadIn{WS: "PA", After: after})
		got := map[string]api.Event{}
		for _, e := range p.Events {
			got[e.Type] = e
		}
		if e := got["ticket.updated"]; e.Seq == 0 || e.Data != nil {
			t.Fatalf("a compact ticket.updated event carries data: %+v", e)
		}
		if e := got["decision.raised"]; e.Seq == 0 || e.Data != nil {
			t.Fatalf("a compact decision.raised event carries data: %+v", e)
		}
		for _, typ := range answered {
			e, ok := got[typ]
			if !ok {
				t.Fatalf("no %s event in %s", typ, types(p))
			}
			raw, isRaw := e.Data.(json.RawMessage)
			var d answerData
			if !isRaw || json.Unmarshal(raw, &d) != nil {
				t.Fatalf("a compact %s event's data is %T %v: the answer is not in it", typ, e.Data, e.Data)
			}
			if d.Text != text || d.Comment != comment || d.Reasoning != text || d.Kind != "change" || d.Option != "A" {
				t.Fatalf("a compact %s event's answer is not byte for byte what was sent:\n text %q\n want %q\n comment %q\n want %q",
					typ, d.Text, text, d.Comment, comment)
			}
			if e.Actor.ID != "" || e.Actor.Handle != "rev-1" {
				t.Fatalf("a compact %s event's actor is not the compact one: %+v", typ, e.Actor)
			}
		}

		// Over HTTP, filtered to decision.*: the same words once decoded.
		status, _, body := a.get(fmt.Sprintf("/v1/workspaces/PA/events?after=%d&types=decision.*", after))
		var wp wirePage
		if status != http.StatusOK || json.Unmarshal(body, &wp) != nil || len(wp.Events) != 4 {
			t.Fatalf("event.read types=decision.*: %d: %.400s", status, body)
		}
		for _, e := range wp.Events {
			if e.Type == "decision.raised" {
				if e.Data != nil {
					t.Fatalf("a compact decision.raised event carries data over HTTP: %s", e.Data)
				}
				continue
			}
			var d answerData
			if err := json.Unmarshal(e.Data, &d); err != nil {
				t.Fatalf("a compact %s event over HTTP has no answer: %s", e.Type, body)
			}
			if d.Text != text || d.Comment != comment {
				t.Fatalf("a compact %s event over HTTP: text %q, comment %q; want %q, %q", e.Type, d.Text, d.Comment, text, comment)
			}
		}

		// full=true gives every payload, as before.
		p = a.mustRead(api.EventReadIn{WS: "PA", After: after, Full: true})
		for _, e := range p.Events {
			if e.Data == nil {
				t.Fatalf("a full %s event carries no data", e.Type)
			}
		}
	})
}

// TestDecisionEventsNamedByKey: a decision's events name it as an agent
// and the UI do, by its key (PA-D1), as a ticket's name it by its key.
// Guard feed_decision_key.
func TestDecisionEventsNamedByKey(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		rev := f.agent("rev-1", "box-c", "reviewer")
		after := f.head("PA")
		first := rev.raise("Snap to whole pixels.", "Which rendering?")
		second := rev.raise("Vectors per zoom.", "Which icons?")
		p := rev.mustRead(api.EventReadIn{WS: "PA", After: after, Types: []string{"decision.*"}})
		if len(p.Events) != 8 {
			t.Fatalf("%d decision events: %s", len(p.Events), types(p))
		}
		for i, e := range p.Events {
			want := first
			if i >= 4 {
				want = second
			}
			if e.ObjectType != "decision" || e.Object != want {
				t.Fatalf("event %d (%s) names %s %q, want %s", e.Seq, e.Type, e.ObjectType, e.Object, want)
			}
		}
	})
}

// TestAnswerAtLimitsFillsPageAlone: an answer at its limits (text and
// reasoning of 4,096 quotes, which JSON doubles, and a 300-character
// comment) makes an event over 16 KB, which a page holds alone (appendix
// C2: at least one event); a page of more than one event stays within
// 16 KB; paging reads every event once, in order, each answer whole.
// Guards verbatim_feed (the answers would not be there) and page_bytes
// (the first page would hold them all).
func TestAnswerAtLimitsFillsPageAlone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		rev := f.agent("rev-1", "box-c", "reviewer")
		text := strings.Repeat(`"`, api.DecisionTextMax)
		comment := strings.Repeat("q", 300)
		after := f.head("PA")
		rev.raise(text, comment)
		head := f.head("PA")
		var seqs []int64
		answers, pages := 0, 0
		for cursor := after; ; pages++ {
			status, _, body := rev.get(fmt.Sprintf("/v1/workspaces/PA/events?after=%d&limit=50", cursor))
			var wp wirePage
			if status != http.StatusOK || json.Unmarshal(body, &wp) != nil || len(wp.Events) == 0 {
				t.Fatalf("page %d after %d: %d: %.300s", pages, cursor, status, body)
			}
			if len(wp.Events) > 1 && len(body) > pageBudget {
				t.Fatalf("page %d holds %d events in %d bytes, over %d", pages, len(wp.Events), len(body), pageBudget)
			}
			for _, e := range wp.Events {
				seqs = append(seqs, e.Seq)
				if e.Type == "decision.raised" {
					continue
				}
				var d answerData
				if json.Unmarshal(e.Data, &d) != nil || d.Text != text || d.Reasoning != text || d.Comment != comment {
					t.Fatalf("%s at the limits did not come whole (%d bytes of data)", e.Type, len(e.Data))
				}
				if len(wp.Events) != 1 || len(body) <= pageBudget {
					t.Fatalf("%s at the limits came in a page of %d events, %d bytes: it should fill a page alone", e.Type, len(wp.Events), len(body))
				}
				answers++
			}
			if wp.HasMore && wp.NextAfter != wp.Events[len(wp.Events)-1].Seq {
				t.Fatalf("page %d says has_more with next_after %d, not its last event", pages, wp.NextAfter)
			}
			cursor = wp.NextAfter
			if !wp.HasMore {
				break
			}
		}
		if answers != 3 || len(seqs) != 4 || seqs[0] != after+1 || seqs[3] != head {
			t.Fatalf("paging read %v (%d answers), want the 4 events from %d to %d", seqs, answers, after+1, head)
		}
		for i := 1; i < len(seqs); i++ {
			if seqs[i] != seqs[i-1]+1 {
				t.Fatalf("paging skipped or repeated an event: %v", seqs)
			}
		}
		t.Logf("3 answers at the limits came in %d pages, each alone", pages+1)
	})
}
