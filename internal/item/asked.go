package item

import (
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/mdref"
	"baton/internal/problem"
	"baton/internal/ticket"
)

// Ask makes an approver's asks items of ticket t (BAT-187;
// ticket.ItemsAsked): last among its open items, in the order asked, each
// with the entry it was written in. One whose text an open item has
// already, whoever asked for it, is not made again, as item.add makes none:
// that item is kept, on the record, so it is among what is asked for since
// the approval.
// Past the most open items a ticket may have all are refused. A handle one
// names tells no one again: its entry did.
func (source) Ask(c *core.Cmd, t *ticket.Ref, owner string, asks []ticket.Asked) (func(*core.Cmd) error, *problem.Problem, error) {
	open, err := ofTicket(c.Ctx, c.Q, c.WS, t.ID, api.ItemOpen)
	if err != nil {
		return nil, nil, err
	}
	has, last := map[string]*item{}, int64(0)
	for _, it := range open {
		has[fold(it.Text)] = it
		last = max(last, it.Position)
	}
	var add, again []*item
	for _, a := range asks {
		text, detail := askedText(a.Words)
		if it := has[fold(text)]; it != nil && !guardItemIdentical.Off() {
			if slices.Contains(open, it) && !slices.Contains(again, it) {
				again = append(again, it)
			}
			continue
		}
		last++
		it := &item{ID: clock.NewID(IDPrefix), TicketID: t.ID, TicketKey: t.Key, Text: text, Detail: detail, State: api.ItemOpen,
			Owner: owner, Evidence: []api.EvidenceRef{}, SourceEntryID: a.Entry, SourceDecisionID: a.Decision, Position: last, Version: 1,
			CreatedAt: c.Now, CreatedBy: c.Actor.ID}
		has[fold(text)] = it
		add = append(add, it)
	}
	if n := len(open) + len(add); n > api.ItemsOpenMax && !guardTooManyItems.Off() {
		return nil, problem.TooManyItems(fmt.Sprintf("%s has %d open items and these would make it %d; a ticket may have %d.", t.Key, len(open), n, api.ItemsOpenMax)), nil
	}
	return func(c *core.Cmd) error {
		for _, it := range again {
			if _, err := changeAs(c, it, it.State, "asked for with the approval", nil, 0, "keep"); err != nil {
				return err
			}
		}
		for _, it := range add {
			decision, err := decisionKey(c.Ctx, c.Q, c.WS, it.SourceDecisionID)
			if err != nil {
				return err
			}
			if _, err := insertItem(c, it, decision); err != nil {
				return err
			}
		}
		return nil
	}, nil, nil
}

// askedText is an ask's words as an item's: its text one line of at most
// api.ItemTextMax characters, the writer's own words before any they quote;
// its detail the words whole when that line cuts them, at most
// api.ItemDetailMax bytes.
func askedText(words string) (text, detail string) {
	text = strings.Join(strings.Fields(mdref.OwnWordsFirst(words)), " ")
	r := []rune(text)
	if len(r) <= api.ItemTextMax {
		return text, ""
	}
	text = strings.TrimSpace(string(r[:api.ItemTextMax-1])) + "…"
	detail = strings.TrimSpace(words)
	if len(detail) > api.ItemDetailMax {
		cut := detail[:api.ItemDetailMax-len("…")]
		detail = strings.ToValidUTF8(cut, "") + "…"
	}
	return text, detail
}
