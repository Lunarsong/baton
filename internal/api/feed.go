package api

// event.read and event.list (plan section 2, decision 13; appendix A9;
// slice 2c plan, section 2).

// EventReadIn reads a workspace's events after a sequence number. With wait,
// a page that would be empty is held open until an event arrives, the wait
// runs out or the credential ends (a long-poll); at most 4 are open per
// credential (429 rate_limited).
type EventReadIn struct {
	WS     string   `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	After  int64    `query:"after" minimum:"0" doc:"Return events after this sequence number: the previous page's next_after"`
	Wait   int      `query:"wait" minimum:"0" maximum:"600" doc:"Seconds to hold an empty page open"`
	Limit  int      `query:"limit" minimum:"1" maximum:"500" default:"50" doc:"At most this many events; a page also stops at 16 KB (appendix C2), keeping at least one event, and then says has_more"`
	Types  []string `query:"types" maxItems:"20" maxLength:"80" doc:"Only these event types or prefixes (ticket.*), comma-separated"`
	Ticket string   `query:"ticket" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"Only events on this ticket" example:"PA-7"`
	Full   bool     `query:"full" doc:"Each event's payload, as data"`
	// The filters narrow the read to what concerns the caller (slice 2c
	// plan, section 2), so a filtered long-poll holds until a matching
	// event.
	// AddressedTo=me keeps the events addressed to the caller: tickets
	// assigned to it, questions and decisions addressed to it or its role,
	// entries that mention it, tickets whose review waits on it, waits it owes
	// or that are owed to it, and
	// items it or its role owns.
	// An event's audience only narrows what the caller may read; it never
	// grants a read.
	AddressedTo string `query:"addressed_to" enum:"me" doc:"me: only events addressed to the caller"`
	Decision    string `query:"decision" pattern:"^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}$" doc:"Only events on this decision" example:"PA-D7"`
	ActorKind   string `query:"actor_kind" enum:"human,agent,system" doc:"Only events by actors of this kind"`
	ExcludeSelf bool   `query:"exclude_self" doc:"Leave out the caller's own events"`
}

// EventReadOut is one page: up to limit events or 16 KB, whichever comes
// first, keeping at least one event (appendix C2; slice 1 ruling R14). A
// page cut short says has_more, and its next_after is the last event it
// holds. An empty long-poll's reply is at most 100 bytes.
type EventReadOut struct {
	Epoch     string  `json:"epoch" doc:"Changes on every restore; a cursor from another epoch is void"`
	Events    []Event `json:"events"`
	NextAfter int64   `json:"next_after" doc:"Send it as after for the next page: the last event's sequence number when has_more, otherwise the head read"`
	HasMore   bool    `json:"has_more" doc:"More events follow: the page reached its limit or its 16 KB"`
	HeadSeq   int64   `json:"head_seq" doc:"The workspace's latest committed sequence number"`
}

// Event is one recorded change: compact by default (about 300 bytes), with
// its payload as data when full=true.
type Event struct {
	// Workspace is the event's workspace key, which event.list gives.
	Workspace  string   `json:"workspace,omitempty" doc:"The event's workspace, in event.list" example:"PA"`
	Seq        int64    `json:"seq" example:"1201"`
	At         int64    `json:"at"`
	Type       string   `json:"type" example:"ticket.updated"`
	ObjectType string   `json:"object_type" example:"ticket"`
	Object     string   `json:"object" doc:"The object's key, or its id when it has no key" example:"PA-7"`
	Version    int64    `json:"version,omitempty" doc:"The object's version after the change"`
	Tickets    []string `json:"tickets,omitempty" doc:"Keys of the tickets it concerns" example:"[\"PA-7\"]"`
	Actor      Actor    `json:"actor"`
	// Data is the payload with full=true; a decision.answered,
	// decision.recorded or decision.defaulted event carries its answer as
	// data always, verbatim (appendix A9; slice 2b plan, section 2). A
	// proposal's event carries its key, operation, state and proposer
	// only; proposal.get reads the rest (R253).
	Data any `json:"data,omitempty" doc:"The event's payload (full=true); a decision answer's, record's or default's always, verbatim; a proposal's: its key, operation, state and proposer only (proposal.get reads the rest)"`
	// Why says, with addressed_to=me, why the event concerns the caller.
	Why string `json:"why,omitempty" doc:"With addressed_to=me, why the event concerns the caller: a question to you, a question to any person, which you may answer (a coordinator that answers for people), an answer (to your question), a mention, an assignment, a review for you (a ticket that entered review and waits on you), passed to you (an item an agent did not pick up in time, sent on to you, its person), not picked up (your item, or one you asked, that its agent did not pick up in time), your claim on a ticket lapsed (with where the ticket is and what to do); else your ticket, a decision, a wait, an item or a proposal" example:"a mention"`
}

// event.list

// EventListIn reads the events of several of the caller's workspaces in one
// long-poll (appendix A9; slice 2c plan, ruling 19): an empty page is held
// open until an event arrives in any of them, the wait runs out or the
// credential ends. It counts as one of a credential's four long-polls, and
// is held at most the server's --max-poll-wait, as event.read is. With
// wait=0 it answers at once and counts as none.
type EventListIn struct {
	// After names each workspace and the sequence number to read after; a
	// workspace of the caller's left out is read from its head.
	After string   `query:"after" maxLength:"1500" pattern:"^[A-Z][A-Z0-9]{1,9}:[0-9]{1,18}(,[A-Z][A-Z0-9]{1,9}:[0-9]{1,18}){0,49}$" doc:"Each workspace key and the sequence number to read after, comma-separated: the previous page's next_after" example:"PA:1131,PB:77"`
	Wait  int      `query:"wait" minimum:"0" maximum:"600" default:"60" doc:"Seconds event.list holds an empty page open; 0 answers at once, and is not one of a credential's 4 open reads. event.stream takes no notice of it"`
	Limit int      `query:"limit" minimum:"1" maximum:"500" default:"50" doc:"At most this many events; a page also stops at 16 KB, keeping at least one event, and then says has_more"`
	Types []string `query:"types" maxItems:"20" maxLength:"80" doc:"Only these event types or prefixes (ticket.*), comma-separated"`
	Full  bool     `query:"full" doc:"Each event's payload, as data"`
	// The filters narrow the read to what concerns the caller (slice 2c
	// plan, section 2), so a filtered long-poll holds until a matching
	// event.
	// AddressedTo=me keeps the events addressed to the caller: tickets
	// assigned to it, questions and decisions addressed to it or its role,
	// entries that mention it, tickets whose review waits on it, waits it owes
	// or that are owed to it, and
	// items it or its role owns.
	// An event's audience only narrows what the caller may read; it never
	// grants a read.
	AddressedTo string `query:"addressed_to" enum:"me" doc:"me: only events addressed to the caller"`
	Decision    string `query:"decision" pattern:"^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}$" doc:"Only events on this decision" example:"PA-D7"`
	ActorKind   string `query:"actor_kind" enum:"human,agent,system" doc:"Only events by actors of this kind"`
	ExcludeSelf bool   `query:"exclude_self" doc:"Leave out the caller's own events"`
}

// EventListOut is one page of several workspaces' events, by time, each
// naming its workspace. next_after carries every workspace's cursor.
type EventListOut struct {
	Epoch  string  `json:"epoch" doc:"Changes on every restore; a cursor from another epoch is void"`
	Events []Event `json:"events"`
	// NextAfter is every workspace's cursor: its last event's sequence
	// number in the page when has_more, otherwise its head read.
	NextAfter string `json:"next_after" doc:"Send it as after for the next page" example:"PA:1132,PB:77"`
	HasMore   bool   `json:"has_more" doc:"More events follow: the page reached its limit or its 16 KB"`
}
