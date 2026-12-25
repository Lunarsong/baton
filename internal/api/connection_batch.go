package api

import "baton/internal/registry"

// connection.update_batch

// ConnectionUpdateBatchIn changes the permissions of up to 50 connections
// (rulings R45, R46), each item its own connection.update command,
// authorized as itself, with its own idempotency key: the batch's key
// plus "#" and the item's index. A request refused as a whole (its
// credential, its CSRF token, its shape, 1 to 50 items, its key) gets its
// own status; otherwise it answers 200 with a result per item, so a
// connection changed meanwhile or out of the caller's reach fails alone
// and the rest still change.
type ConnectionUpdateBatchIn struct {
	Body ConnectionUpdateBatchBody
}

// ConnectionUpdateBatchBody is the batch's key and its items.
type ConnectionUpdateBatchBody struct {
	IdempotencyKey string                 `json:"idempotency_key" lint:"identifier" maxLength:"125" pattern:"^[A-Za-z0-9._:-]{1,125}$" doc:"Required: each item's own key is it, # and the item's index, so a retry never changes a connection twice" example:"ui-p1"`
	Updates        []ConnectionUpdateItem `json:"updates" minItems:"1" maxItems:"50" doc:"1 to 50 connections, changed in order"`
}

// ConnectionUpdateItem is one connection's change: the agent, the
// connection, its version as read, its permissions whole, and the powers
// they add, as connection.update takes them.
type ConnectionUpdateItem struct {
	Handle          string   `json:"handle" lint:"text" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"The agent the connection is for" example:"impl-1"`
	ID              string   `json:"id" lint:"identifier" pattern:"^(c|m)_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The connection's id" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	ExpectedVersion *int64   `json:"expected_version,omitempty" minimum:"1" doc:"The connection's version as last read; required (that item's 428 without it)" example:"3"`
	Scopes          []string `json:"scopes" lint:"identifier" minItems:"1" uniqueItems:"true" enum:"read,write,claim,decide,propose,provision,attach,arcs_propose,arcs,arcs_approve" doc:"The connection's permissions, replacing its own. Removing any ends its live sessions at once; an added one holds in them at once, when none is removed" example:"[\"read\",\"write\",\"attach\"]"`
	Confirm         []string `json:"confirm,omitempty" lint:"identifier" uniqueItems:"true" enum:"decide,propose,provision,arcs_propose,arcs,arcs_approve" doc:"Every power scopes adds to the connection's own, each listed to confirm it; one missing is that item's 422 confirmation_required" example:"[\"decide\"]"`
}

// BatchItems makes each item a connection.update input, in order
// (registry.BatchInput); core sets each one's idempotency key.
func (in *ConnectionUpdateBatchIn) BatchItems() []registry.BatchItem {
	out := make([]registry.BatchItem, 0, len(in.Body.Updates))
	for _, u := range in.Body.Updates {
		out = append(out, registry.BatchItem{Key: u.ID, In: &ConnectionUpdateIn{Handle: u.Handle, ID: u.ID,
			Body: ConnectionUpdateBody{ExpectedVersion: u.ExpectedVersion, Scopes: u.Scopes, Confirm: u.Confirm}}})
	}
	return out
}

// ConnectionUpdateBatchOut is the batch's reply: a result per item, in
// request order (registry.BatchReply).
type ConnectionUpdateBatchOut struct {
	Results []ConnectionUpdateBatchResult `json:"results"`
}

// ConnectionUpdateBatchResult is one item's result: its index, the
// connection's id, the status it would have answered alone, and its
// acknowledgement (with the sessions a removal ended) or its RFC 9457
// problem (within 1.5 KB).
type ConnectionUpdateBatchResult struct {
	Index   int                  `json:"index"`
	Key     string               `json:"key" doc:"The connection id the item named" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Status  int                  `json:"status" doc:"The status the change alone would have answered" example:"200"`
	Ack     *ConnectionUpdateOut `json:"ack,omitempty" doc:"A success's acknowledgement, with the live sessions a removal ended"`
	Problem any                  `json:"problem,omitempty" doc:"A refusal's problem document (ProblemDocument), within 1.5 KB"`
}
