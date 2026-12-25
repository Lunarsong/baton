package api

import (
	"fmt"
	"time"
)

// LostTicket is a ticket an agent held until its claim ran out or ended
// with its session (BAT-D121): quiet in its state, back in its ready
// state, or held by another agent. internal/ticket reads it; each place
// that tells the agent takes its words from here.
type LostTicket struct {
	Ticket, State string
	Workspace     string
	WorkspaceID   int64
	// Claim is the agent's claim that ended, and Since when the ticket went
	// quiet.
	Claim string
	Since int64
	// Until is when a quiet ticket's hours end, BackTo the ready state it
	// goes back to then: "" when it stays, and a person is asked to look at
	// it. Asked says that they are over, and the ticket stayed; Old that
	// nobody is asked to look at it any more.
	Until      int64
	BackTo     string
	Asked, Old bool
	// ReturnedAt is when it went back to State, its ready state; MoveTo the
	// state claim.take's move_to takes it on to, "" when its agent has no
	// such move; Version the ticket's.
	ReturnedAt int64
	MoveTo     string
	Version    int64
	// Holder is who holds it now, HeldSince since when, and HeldSeq the
	// event of that claim.
	Holder             string
	HeldSince, HeldSeq int64
}

// The codes of a lost ticket's row: LostQuiet while it stays in its state,
// LostReturned once it went back to ready, LostHeld while another holds it.
const (
	LostQuiet    = "quiet"
	LostReturned = "returned"
	LostHeld     = "held"
)

// Code is which of the three l is.
func (l *LostTicket) Code() string {
	switch {
	case l.Holder != "":
		return LostHeld
	case l.ReturnedAt > 0:
		return LostReturned
	}
	return LostQuiet
}

// Words say what became of the ticket, after its key, with no running
// time: they stay the same until the ticket changes or its hours end.
func (l *LostTicket) Words() string {
	switch l.Code() {
	case LostHeld:
		return "you lost it, and " + l.Holder + " holds it since " + day(l.HeldSince) + " UTC: nothing to take"
	case LostReturned:
		return "you lost it: back in " + l.State + ", quiet since " + day(l.Since) + " UTC"
	}
	w := "quiet since " + day(l.Since) + " UTC, "
	switch {
	case l.BackTo != "":
		return w + "goes back to " + l.BackTo + " at " + day(l.Until)
	case l.Old:
		return w + "stays in " + l.State
	case l.Asked:
		return w + "stays in " + l.State + ", a person is asked to look at it"
	}
	return w + "stays in " + l.State + ", and a person is asked to look at it at " + day(l.Until)
}

// Take is the one command that takes the ticket again, and moves it on
// when it went back to ready; "" when another holds it.
func (l *LostTicket) Take() string {
	if l.Holder != "" {
		return ""
	}
	return TakeCommand(l.Ticket, l.MoveTo, l.Version)
}

// Line is the ticket's key, Words and Take, on one line.
func (l *LostTicket) Line() string {
	s := l.Ticket + ": " + l.Words()
	if t := l.Take(); t != "" {
		s += ". Take it: " + t
	}
	return s
}

// TakeCommand is the command that claims the ticket key, and moves it to
// moveTo from version when moveTo is not "".
func TakeCommand(key, moveTo string, version int64) string {
	c := "baton call claim.take key=" + key
	if moveTo == "" {
		return c
	}
	return fmt.Sprintf("%s --body '%s'", c, QuotedJSON(map[string]any{"move_to": moveTo, "expected_version": version}))
}

// GiveUp is how an agent says that it does not go on with a ticket that
// went back to ready: its hand-off, which needs no claim there.
const GiveUp = "or give it up with handoff.write"

// day is a moment as a lost ticket's words say it: day and time, in UTC,
// since a ticket may be quiet for a week.
func day(ms int64) string { return time.UnixMilli(ms).UTC().Format("2 Jan 15:04") }
