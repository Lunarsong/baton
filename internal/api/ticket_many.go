package api

import "baton/internal/registry"

// ticket.transition_many

// TicketTransitionManyIn moves up to 200 tickets to one state, each its
// own ticket.transition command, checked by the same rules and recorded
// with its own event, as the caller: an agent gets no move its workflow
// refuses it. A request refused as a whole (its credential, its shape, 1
// to 200 tickets, its key) gets its own status; otherwise it answers 200
// with a result per ticket, so a ticket that cannot move fails alone and
// the rest still move.
type TicketTransitionManyIn struct {
	Body TicketTransitionManyBody
}

// TicketTransitionManyBody is the call's key, the target state and the
// tickets.
type TicketTransitionManyBody struct {
	IdempotencyKey string                     `json:"idempotency_key" lint:"identifier" maxLength:"124" pattern:"^[A-Za-z0-9._:-]{1,124}$" doc:"Required: each ticket's own key is it, # and the ticket's index, so a retry moves no ticket twice and replays each move made" example:"ui-a1"`
	To             string                     `json:"to" lint:"text" minLength:"1" maxLength:"40" doc:"The target state, the same for every ticket" example:"approved"`
	Tickets        []TicketTransitionManyItem `json:"tickets" minItems:"1" maxItems:"200" doc:"1 to 200 tickets, moved in order"`
	Reason         string                     `json:"reason,omitempty" lint:"text" maxLength:"200" doc:"One reason for every move: required where the edge requires one, as a send back does" example:"The totals need another look."`
}

// TicketTransitionManyItem is one ticket and its version as read.
type TicketTransitionManyItem struct {
	Key             string `json:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The ticket's version as last read; required (that ticket's 428 without it)" example:"4"`
}

// BatchItems makes each ticket a ticket.transition input, in order
// (registry.BatchInput); core sets each one's idempotency key.
func (in *TicketTransitionManyIn) BatchItems() []registry.BatchItem {
	out := make([]registry.BatchItem, 0, len(in.Body.Tickets))
	for _, t := range in.Body.Tickets {
		out = append(out, registry.BatchItem{Key: t.Key, In: &TicketTransitionIn{Key: t.Key,
			Body: TicketTransitionBody{ExpectedVersion: t.ExpectedVersion, To: in.Body.To, Reason: in.Body.Reason}}})
	}
	return out
}

// TicketTransitionManyOut is the call's reply: a result per ticket, in
// request order (registry.BatchReply).
type TicketTransitionManyOut struct {
	Results []TicketTransitionManyResult `json:"results"`
}

// TicketTransitionManyResult is one ticket's result: its index, its key,
// the status the move alone would have answered, and its acknowledgement
// or its RFC 9457 problem, whose code, detail and fix say why it did not
// move and what to do.
type TicketTransitionManyResult struct {
	Index   int                  `json:"index"`
	Key     string               `json:"key" doc:"The ticket key the item named" example:"PA-7"`
	Status  int                  `json:"status" doc:"The status the move alone would have answered" example:"200"`
	Ack     *TicketTransitionOut `json:"ack,omitempty" doc:"A move's acknowledgement, as ticket.transition answers it"`
	Problem any                  `json:"problem,omitempty" doc:"A refusal's problem document (ProblemDocument), with its code, detail and fix"`
}
