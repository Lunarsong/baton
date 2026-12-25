package entry

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/wait"
)

// Waits an entry is the result of (BAT-49). satisfies names them, and they
// close in the entry's command under wait.close's rules. Baton never closes
// one by itself, for an entry may say "not yet": an agent's entry sent
// without satisfies on a ticket that waits on it is kept with wait_open.

var (
	guardSatisfies = guard.Declare("entry_satisfies",
		"entry.append keeps an entry whose satisfies names open waits and leaves them open")
	guardSatisfiesUnknown = guard.Declare("entry_satisfies_unknown",
		"entry.append keeps an entry whose satisfies names no wait of its ticket, saying nothing")
	guardSatisfiesFit = guard.Declare("entry_satisfies_fit",
		"entry.append's reply lists five waits it closed whatever its budget")
	guardWaitOpenWarning = guard.Declare("wait_open_warning",
		"an agent's entry on a ticket that waits on it, sent without satisfies, is kept with no warning")
	guardAwaitedReplies = guard.Declare("awaited_replies",
		"an entry of the agent a ticket waits on, or one that satisfies a wait, warns working_unheld as if it were work on the ticket")
)

// WaitOpenCode is the warning's code.
const WaitOpenCode = "wait_open"

// What the warning shows: this many waits before a count, and this much of
// a wait's reason, in bytes.
const (
	waitOpenShown  = 3
	waitOpenReason = 80
)

// satisfied is a wait satisfies names: nil when its ticket has none by id.
type satisfied struct {
	id   string
	wait *wait.Closing
}

// forPeople is 1 for a wait a coordinator closes for people, else 0.
func (s satisfied) forPeople() int {
	if s.wait != nil && s.wait.AsCoordinator() {
		return 1
	}
	return 0
}

// loadSatisfies reads the waits ids names, each once.
func (t *appendTarget) loadSatisfies(c *core.Cmd, ids []string) error {
	for _, id := range ids {
		if slices.ContainsFunc(t.satisfies, func(s satisfied) bool { return s.id == id }) {
			continue
		}
		w, err := wait.LoadClosing(c, t.ref, id)
		if err != nil {
			return err
		}
		t.satisfies = append(t.satisfies, satisfied{id: id, wait: w})
	}
	return nil
}

// maySatisfy refuses an actor who may not close one of them.
func (t *appendTarget) maySatisfy(c *core.Cmd) error {
	for _, s := range t.satisfies {
		if s.wait == nil {
			continue
		}
		if err := s.wait.Authorize(c); err != nil {
			return err
		}
	}
	return nil
}

// satisfiesRules reports each that is unknown, closes itself or is closed.
func (t *appendTarget) satisfiesRules(v *core.Violations) {
	for _, s := range t.satisfies {
		if s.wait != nil {
			if p := s.wait.Problem(); p != nil {
				v.Add(p)
			}
			continue
		}
		if guardSatisfiesUnknown.Off() {
			continue
		}
		p := problem.InvalidReference(fmt.Sprintf("satisfies names %s, which is no wait of %s.", s.id, t.ref.Key),
			"Nothing was stored: name an open wait of this ticket, which wait.list (GET /v1/tickets/"+t.ref.Key+"/waits) lists.")
		p.Field = "satisfies"
		v.Add(p)
	}
}

// closeSatisfied closes them with the entry out acknowledges, and lists
// them there: as many ids as AckBudget leaves room for, and their count.
func (t *appendTarget) closeSatisfied(c *core.Cmd, out *api.EntryAppendOut) error {
	if len(t.satisfies) == 0 || guardSatisfies.Off() {
		return nil
	}
	closed := &api.Effects{IDs: []string{}}
	// Those closed for people go last: what follows one is marked as one.
	slices.SortStableFunc(t.satisfies, func(a, b satisfied) int { return cmp.Compare(a.forPeople(), b.forPeople()) })
	for _, s := range t.satisfies {
		if s.wait == nil {
			continue
		}
		if err := s.wait.Close(c, out.Entry.ID); err != nil {
			return err
		}
		if closed.Count++; len(closed.IDs) < api.AckListMax {
			closed.IDs = append(closed.IDs, s.id)
		}
	}
	out.Waits = closed
	ack := api.EntryAppendOut{Entry: out.Entry, EventSeq: out.EventSeq, Waits: closed}
	for !guardSatisfiesFit.Off() && len(closed.IDs) > 0 && core.EncodedLen(&ack) > AckBudget {
		closed.IDs = closed.IDs[:len(closed.IDs)-1]
	}
	return nil
}

// loadAwaited reads the waits an agent's entry leaves open on its writer:
// none for a person, whose page shows them, or when satisfies names any.
func (t *appendTarget) loadAwaited(c *core.Cmd) (err error) {
	if c.Actor == nil || c.Actor.Kind != core.KindAgent || len(t.satisfies) > 0 {
		return nil
	}
	t.awaited, err = wait.AwaitedOf(c, t.ref.ID)
	return err
}

// repliesToWait says the entry is written for whoever waits on its writer,
// not as work on the ticket.
func (t *appendTarget) repliesToWait() bool {
	return (len(t.satisfies) > 0 || len(t.awaited) > 0) && !guardAwaitedReplies.Off()
}

// waitOpen is the warning for the waits the entry id leaves open on its
// writer: which and why, the wait.close that closes each now, and the
// satisfies to send with a result.
func (t *appendTarget) waitOpen(id string) []problem.Violation {
	n := len(t.awaited)
	if n == 0 || guardWaitOpenWarning.Off() {
		return nil
	}
	shown := t.awaited[:min(n, waitOpenShown)]
	var names, closes, ids []string
	for _, w := range shown {
		name := w.ID
		if w.Role != "" {
			name += ", on role " + w.Role + ", which you act as"
		}
		if w.Owner != "" {
			name += ", for " + w.Owner
		}
		if w.Reason != "" {
			words, _ := core.CutText(strings.Join(strings.Fields(w.Reason), " "), waitOpenReason)
			name += fmt.Sprintf(": \"%s\"", words)
		}
		names, ids = append(names, name), append(ids, w.ID)
		closes = append(closes, api.CloseWaitCommand(t.ref.Key, w.ID, w.Version, id))
	}
	open, with, it := "a wait", "with the result, which closes it in the same command", "it"
	if n > 1 {
		open, with, it = fmt.Sprintf("%d waits", n), "with the result, less those it does not settle, which closes them in the same command", "each it settles"
	}
	detail := fmt.Sprintf("%s still has %s open on you, which this entry does not close: %s.", t.ref.Key, open, strings.Join(names, "; "))
	if n > len(shown) {
		detail += fmt.Sprintf(" wait.list lists the other %d.", n-len(shown))
	}
	detail += fmt.Sprintf(" If the result is not here yet, change nothing. Next time send \"satisfies\":%s %s. If this entry is the result, close %s now: %s",
		api.QuotedJSON(ids), with, it, strings.Join(closes, "; "))
	return []problem.Violation{{Code: WaitOpenCode, Field: "satisfies", Detail: detail}}
}
