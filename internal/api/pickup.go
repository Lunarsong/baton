package api

// Pick-up (R481): an item addressed to an agent (a question to its
// handle, a ticket assigned to it, a decision to it with no deadline) is
// picked up only by the agent's own action: its answer to a question,
// its claim or review of a ticket, or pickup.take on a question, which
// buys time up to the workspace's take_max_s. One not
// picked up in time is also sent to the agent's person when the
// workspace's pickup block is set (an assigned ticket is reassigned to
// the person); with none (off), the person is only told. A decision is
// only ever told: it never moves. Heard (a session of the agent listened
// after the item came) is kept apart from picked up.

// The pick-up states.
const (
	PickupWaiting  = "waiting"
	PickupTaken    = "taken"
	PickupPassed   = "passed"
	PickupTold     = "told"
	PickupClosed   = "closed"
	PickupQuestion = "question"
	PickupAssigned = "assigned"
	PickupDecision = "decision"
)

// PickupSweepIn names the workspace whose pick-up records the sweep
// brings up to date.
type PickupSweepIn struct {
	WS string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
}

// PickupSweepOut counts what the sweep did.
type PickupSweepOut struct {
	Opened int `json:"opened"`
	Passed int `json:"passed"`
	Told   int `json:"told"`
	Closed int `json:"closed"`
}

// PickupTakeIn takes a question: "I have it, the answer follows".
type PickupTakeIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body PickupTakeBody
}

// PickupTakeBody names the question and how long until its answer.
type PickupTakeBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Repeats with the same key replay the first reply"`
	Object         string `json:"object" lint:"identifier" pattern:"^e_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The question to the calling agent, by its entry id: pickup.take takes questions only" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	EtaS           int64  `json:"eta_s,omitempty" minimum:"60" maximum:"86400" doc:"How long until the answer, in seconds: the workspace's take_max_s when absent, and never more"`
}

// PickupTakeOut is the taken item.
type PickupTakeOut struct {
	Item     InboxItem `json:"item"`
	EventSeq int64     `json:"event_seq,omitempty"`
}

// InboxListIn reads the caller's pick-up items.
type InboxListIn struct{}

// InboxListOut lists the caller's items: those addressed to it, and those
// sent or told to it as an agent's person, newest first.
type InboxListOut struct {
	Items []InboxItem `json:"items"`
}

// InboxItem is one pick-up record as its agent or person reads it.
type InboxItem struct {
	Workspace   string `json:"workspace" example:"PA"`
	Kind        string `json:"kind" enum:"question,assigned,decision" doc:"What the item is: a question to the agent, a ticket assigned to it and not claimed, or a decision to it with no deadline"`
	Object      string `json:"object" doc:"The item by id: a question's entry id (e_), the assigned ticket's id (t_), or the decision's id (d_)" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Ticket      string `json:"ticket,omitempty" example:"PA-9"`
	Agent       string `json:"agent" doc:"The agent it is addressed to, by handle" example:"impl-1"`
	Person      string `json:"person,omitempty" doc:"The agent's person, by handle, who is told or sent it" example:"lead"`
	State       string `json:"state" enum:"waiting,taken,passed,told,closed" doc:"waiting for the agent; taken by it until take_until; passed: also sent to the person (an assigned ticket: reassigned to the person); told: the person was told it was not picked up; closed: settled (answered, withdrawn, claimed, unassigned or decided)"`
	ClockFrom   int64  `json:"clock_from" doc:"When the item came, in ms"`
	DueAt       int64  `json:"due_at" doc:"When it is sent or told to the person if the agent has not picked it up, in ms"`
	HeardAt     int64  `json:"heard_at,omitempty" doc:"When a session of the agent first listened after it came, in ms; never counts as picked up"`
	PickedUpAt  int64  `json:"picked_up_at,omitempty" doc:"When the agent picked it up, in ms"`
	PickedUpHow string `json:"picked_up_how,omitempty" enum:"claim,review,take" doc:"The agent's action that picked it up: claim or review, on an assigned ticket; take, on a question. An answer closes a question's record and leaves this absent"`
	TakeUntil   int64  `json:"take_until,omitempty" doc:"Until when pickup.take holds it, in ms"`
	PassedAt    int64  `json:"passed_at,omitempty" doc:"When it was also sent to the person, in ms"`
	ToldAt      int64  `json:"told_at,omitempty" doc:"When the person was told, in ms"`
	Note        string `json:"note,omitempty" doc:"What the sweep could not do, and why" example:"the agent has no person who may write here to send it to"`
}
