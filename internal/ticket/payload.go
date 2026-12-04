package ticket

import (
	"baton/internal/api"
	"baton/internal/template"
	"baton/internal/workflow"
)

// The payloads of the ticket events (appendix A10). Each event's object is
// the ticket by its id (object_type "ticket", object_id "t_…", ticket_ids
// ["t_…"]); the payload carries the key too, so that a reader of the feed
// need not look it up. Together the payloads rebuild every ticket row, which
// the rows-against-events check does (check.go).

// createdPayload is ticket.created: the whole ticket as created.
type createdPayload struct {
	Key       string         `json:"key"`
	Number    int64          `json:"number"`
	Title     string         `json:"title"`
	Type      string         `json:"type"`
	Priority  string         `json:"priority"`
	State     string         `json:"state"`
	Labels    []string       `json:"labels"`
	Assignees []assignee     `json:"assignees"`
	Fields    map[string]any `json:"fields"`
	// Summary holds the summary fields the create sent, as summary.updated's
	// set does; absent when it sent none (slice 2a plan, section 2).
	Summary map[string]any `json:"summary,omitempty"`
	// Parent is the ticket's parent, by key (slice 2c); a ticket.updated's
	// set.parent changes it, null clearing it.
	Parent string `json:"parent,omitempty"`
	// Ref names the template version it was created from (slice 4 plan,
	// section 2).
	template.Ref
	// Signals are the signals the create stored (find-step plan, section
	// 2); a ticket.updated's set.signals replaces them.
	Signals *api.Signals `json:"signals,omitempty"`
	// Similar is the find check's record (R429): the candidates shown,
	// the keys named and how, and because; absent when there is none.
	Similar *similarMember `json:"similar,omitempty"`
	// Auto is assign auto's pick, or why there is none (BAT-225).
	Auto *api.AssignedView `json:"auto,omitempty"`
}

// updatedPayload is ticket.updated: the new value of each attribute that
// changed under set, and its old value under was. Fields are listed one by
// one under "fields": a null value clears one.
type updatedPayload struct {
	Key string         `json:"key"`
	Set map[string]any `json:"set"`
	Was map[string]any `json:"was"`
	// Claim names the claim whose claimer it assigned (R367, BAT-135).
	Claim string `json:"claim,omitempty"`
	// AutoReplaced names the agent assign auto had picked, when this
	// change of assignees replaced the pick (BAT-225).
	AutoReplaced string `json:"auto_replaced,omitempty"`
}

// transitionedPayload is ticket.transitioned: the move, the fields it set
// (with their old values), the reason, the guards that passed as pending
// (plan section 5), any open waits a human confirmed past, a column's
// WIP limit a human confirmed past (design 4.2), and, on an edge that
// requires review_by_other, the READY review it passed on or a person's
// confirmation past it (slice 3 plan, ruling 5).
type transitionedPayload struct {
	Key            string          `json:"key"`
	From           string          `json:"from"`
	To             string          `json:"to"`
	Fields         map[string]any  `json:"fields,omitempty"`
	Was            map[string]any  `json:"was,omitempty"`
	Reason         string          `json:"reason,omitempty"`
	PendingGuards  []string        `json:"pending_guards"`
	ConfirmedWaits []workflow.Wait `json:"confirmed_waits,omitempty"`
	// ConfirmedWIP is the column's limit, and its count before the move.
	ConfirmedWIP *workflow.ColumnWIP `json:"confirmed_wip,omitempty"`
	// Review is the review entry review_by_other passed on, which ends
	// the ticket's self-reviewed mark; SelfReviewed is a person in a web
	// session confirming past it, which sets the mark.
	Review       string `json:"review,omitempty"`
	SelfReviewed bool   `json:"self_reviewed,omitempty"`
	// AsCoordinator marks a move a coordinator made for people: along a
	// people-only move, past a guard, or past a role the move names.
	AsCoordinator bool `json:"as_coordinator,omitempty"`
	// Via, Reviewer and SettingVersion mark a move approved by review
	// (BAT-249): via approve_by_review, Review the READY review it passed
	// on, its author, and the config version whose setting allowed it.
	Via            string    `json:"via,omitempty"`
	Reviewer       *Reviewer `json:"reviewer,omitempty"`
	SettingVersion int64     `json:"setting_version,omitempty"`
	// SendsBack is the review a send back undoes the approval of: that
	// review never approves the ticket again (BAT-249).
	SendsBack string `json:"sends_back,omitempty"`
	// Unassigned is the agent a release's move back dropped from the
	// assignees, its own claim having assigned it (R483, BAT-251).
	Unassigned []assignee `json:"unassigned,omitempty"`
}

// The event types the ticket operations record.
const (
	EventCreated      = "ticket.created"
	EventUpdated      = "ticket.updated"
	EventTransitioned = "ticket.transitioned"
	// ObjectType is the events' object_type.
	ObjectType = "ticket"
)
