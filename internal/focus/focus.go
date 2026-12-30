// Package focus is the arcs step's focus: each workspace's ranked list of
// arcs, Now, Next, Paused and Later, which decides what every agent is
// offered next (arcs plan, sections 2 to 4). Its types and pure functions
// are fixed at the contract (section 10); internal/app wires its claim
// check into the claim package, which never imports it.
//
// Validate and Where are pure (validate.go), as are the change wording
// and its replay (change.go). ClaimCheck (claimcheck.go) judges an
// agent's claim against the focus.
package focus

import (
	"encoding/json"
)

// Focus is a workspace's focus as stored, one version of it. Capacity is
// read beside it from the workspace's limits.workspace, never stored here
// (R186). LooseAt is the loose-work row's place among Now's rows.
type Focus struct {
	Version          int64
	Release          *Release
	Capacity, NowMax int
	Now, Next        []Place
	Paused           []Pause
	LooseAt          int
}

// Release is the release the focus is for.
type Release struct{ Name, Date string }

// Place is an arc's place in Now or Next, with its at least and at most.
type Place struct {
	Arc             string
	AtLeast, AtMost int
}

// Pause is a paused arc and the smaller arcs inside it kept running. At
// is the arc's rank in Now when it was paused, where its exceptions run
// (R218, BAT-D35); 0 when it was paused from outside Now, or stored
// before At, runs them after Now's arcs.
type Pause struct {
	Arc    string
	Except []string
	At     int
}

// EventChanged is the event a focus version writes: focus.change's, and
// an approval's or a reopen's place in the ticket's own command (arcs
// plan, section 2). Its object is the workspace's focus: object_type
// ObjectFocus, object_id the workspace's key, as config.changed's is.
const (
	EventChanged = "focus.changed"
	ObjectFocus  = "focus"
)

// ChangedPayload is focus.changed's payload (arcs plan, sections 2 and 5;
// R204, R206): the version written, the proposal the change approved, and
// one of two forms, never both. A change of up to MaxListedChanges lists
// every change in Changes, keyed by arc as focus.validate words them
// ("PA-30: now #2 to paused"), within 2 KB. A change of more lists none
// and carries Body instead: the whole resulting focus, as the focus row's
// body stores it, within focus.get's 8 KB. Replay rebuilds each version
// from the one before it: it applies Changes in order, or takes Body
// whole when the event carries it. The names scan's allowlist covers
// each of its strings in both forms.
//
// Left names, beside Body, the projects the change takes out of the focus,
// which Body no longer names: a read of one's events finds it by them.
//
// Told and ToldPeople are the holders the change tells to finish their
// step and hand off (arcs plan, section 1's Hold row; R237): by each arc it
// pauses, the sessions whose agents' claims count under it, and the
// persons (actor ids) whose claims do, each once. focus.validate's
// holders_told counts them. An agent's notices derive from Told on read
// (notice.For), a person's bell row from ToldPeople (notification.list).
// Told is bounded by the agents' claims, so by Capacity; ToldPeople by the
// workspace's persons.
//
// Arc and Place are an approval's or a reopen's (R255, B1-G32): the arc
// ticket.transition placed and the place it got, as Changes words it
// ("now #2 (at least 1)", "next #1", "later"). focus.change's own events
// leave both out. focus_after_approval holds that an event with a place
// follows its arc's approval or reopen at the seq before.
//
// Holds is, by each arc the change pauses, the smaller arcs the pause
// holds when it is written (holding), so focus.get's history says "PA-30
// paused, with Hold, holding PA-38." as arcs.html's Focus versions do,
// true to what the pause held then. A version written before Holds carries
// none, and its line leaves "holding" out.
type ChangedPayload struct {
	Version    int64               `json:"version"`
	Changes    []string            `json:"changes,omitempty"`
	Body       json.RawMessage     `json:"body,omitempty"`
	Left       []string            `json:"left,omitempty"`
	Proposal   string              `json:"proposal,omitempty"`
	Told       map[string][]string `json:"told,omitempty"`
	ToldPeople map[string][]string `json:"told_people,omitempty"`
	Holds      map[string][]string `json:"holds,omitempty"`
	Arc        string              `json:"arc,omitempty"`
	Place      string              `json:"place,omitempty"`
	NotPlaced  string              `json:"not_placed,omitempty"`
}

// MaxHolds is the most smaller arcs Holds lists for one pause, the first
// by ticket number. A pause's words with MaxHolds keys pass
// ChangeLineBytes whatever the keys, so a pause holding more is always
// cut with "…", never said whole.
const MaxHolds = 20

// MaxListedChanges is the most changes focus.changed lists; a change of
// more carries the whole body instead.
const MaxListedChanges = 20

// ArcRef is what Validate needs of a ticket a focus names: whether it is
// an arc, whether it is closed, and its parent, through which an
// exception is found inside its paused arc.
type ArcRef struct {
	Key, Parent string
	Arc, Closed bool
}

// The sections Where answers.
const (
	SectionNow    = "now"
	SectionNext   = "next"
	SectionPaused = "paused"
	SectionLater  = "later"
	SectionLoose  = "loose"
)
