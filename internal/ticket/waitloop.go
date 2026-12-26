package ticket

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/workflow"
)

// Tickets that wait on each other for ever through a project (BAT-287): a
// project is finished only when the tickets in it are, so PA-3, part of the
// project PA-1, that waits on PA-7, which waits on PA-1, never ends, nor do
// the others. The cycle check (I21) follows waits alone and WaitAbove one
// wait alone; this relation is both: a ticket cannot end until what it
// waits on does, nor an open project until each open ticket in it does. A
// project's own ticket waits, an effort's as well, are no part of it: a
// project is finished with them open, which ends the waits on it. A
// new wait that would close such a loop is refused. A restore, a merge, an
// unmerge or a new parent that closes one is kept, and warns: what stood
// before, and comes back, is never an error.

// WarnWaitLoop is the code of the warning a command's answer carries when
// the tickets around the one it changed wait on each other for ever.
const WarnWaitLoop = "wait_loop"

// maxLoopsNamed bounds the loops one answer tells in full; the waits that
// close the others are named, maxLoopWaits of them, and counted.
// maxLoopSteps bounds the steps of a loop told in words.
const (
	maxLoopsNamed = 3
	maxLoopWaits  = 5
	maxLoopSteps  = 6
)

var (
	guardWaitLoopRefused = guard.Declare("wait_loop_refused",
		"a new ticket wait may close a loop through a project and another ticket's wait, whose tickets then wait on each other for ever (BAT-287)")
	guardWaitLoopWarned = guard.Declare("wait_loop_warned",
		"a restore, a merge, an unmerge or a new parent that has tickets wait on each other for ever through a project says nothing (BAT-287)")
)

// WaitLoop is the 422 dependency_cycle of a new ticket wait of t on target
// that would close a loop through a project and another wait; nil when it
// closes none, as a project's wait never does, and where t waits on target
// already, a wait the caller answers. A loop of waits alone is the cycle
// check's, and one of a single wait WaitAbove's, which the caller checks
// first.
func WaitLoop(c *core.Cmd, t *Ref, target string) (*problem.Problem, error) {
	if guardWaitLoopRefused.Off() || target == t.ID {
		return nil, nil
	}
	l := newLoops(c)
	steps, err := l.find(target, t.ID)
	if err != nil {
		return nil, err
	}
	in := lastWait(steps)
	// Any step has read the config, l.sp.
	if in == nil || !slices.ContainsFunc(steps, func(h hold) bool { return h.wait == nil }) || t.Type == l.sp.Config.ArcType() {
		return nil, nil
	}
	standing, err := waitsOn(c, []string{target})
	if err != nil || slices.ContainsFunc(standing, func(w ticketWait) bool { return w.ticket == t.ID }) {
		return nil, err
	}
	path := []string{t.Key}
	for _, h := range steps {
		path = append(path, l.keys[h.ticket])
	}
	path, more := cutPath(append(path, t.Key))
	p := problem.DependencyCycle(fmt.Sprintf("%s waiting on %s would never end: %s.", t.Key, l.keys[target], l.words(steps)), path, more, nil)
	p.Fix = fmt.Sprintf("Nothing was changed. Wait on the ticket whose work you need instead, or withdraw or cancel %s's wait on %s first.",
		l.keys[in.ticket], l.keys[in.on])
	p.Field = "target"
	return p, nil
}

// LoopWarnings are the wait_loop warnings of a command that left t open and
// changed its waits, its parent or what it holds open: one for each loop
// through t, its steps in words, the wait whose end breaks it and the call
// by which the caller ends it, or who can when the caller may not. Each
// loop is one the waits named before do not break, so with every wait named
// ended, no loop goes through t.
func LoopWarnings(c *core.Cmd, t *Ref) ([]problem.Violation, error) {
	if guardWaitLoopWarned.Off() {
		return nil, nil
	}
	l := newLoops(c)
	var out []problem.Violation
	var also []string
	for {
		steps, err := l.find(t.ID, t.ID)
		if err != nil {
			return nil, err
		}
		in := lastWait(steps)
		if in == nil {
			break
		}
		// Whom wait.cancel admits; asked, not opened as an act for people.
		mayCancel := c.Actor.Kind == core.KindHuman && c.Actor.Cred == core.CredWebSession || c.MayActForPeople(l.sp.Config, workflow.PowerCancelWait)
		l.ended[in.wait.id] = true
		of, on := l.keys[in.ticket], l.keys[in.on]
		if len(out) == maxLoopsNamed {
			also = append(also, fmt.Sprintf("%s's wait on %s", of, on))
			continue
		}
		var end string
		switch {
		case in.wait.by == c.Actor.ID:
			end = fmt.Sprintf("Withdraw %s's wait on %s to end this: %s.", of, on, api.WithdrawWaitCommand(of, in.wait.id))
		case mayCancel:
			end = fmt.Sprintf("Cancel %s's wait on %s to end this: %s.", of, on, api.CancelWaitCommand(of, in.wait.id, in.wait.version))
		default:
			end = fmt.Sprintf("To end this, ask %s, who added %s's wait on %s, to withdraw it, or a person on the web to cancel it.", in.wait.byHandle, of, on)
		}
		out = append(out, problem.Violation{Code: WarnWaitLoop, Field: "waits",
			Detail: l.words(steps) + ": they wait on each other for ever. " + end})
	}
	if n := len(also); n > 0 {
		// Their number comes first: the web, which tells one loop and how
		// many more there are, reads it there (lib/waitLoops.ts).
		more := fmt.Sprintf("%d more loops like these go through %s, until these end", n, t.Key)
		if n == 1 {
			more = fmt.Sprintf("1 more loop like these goes through %s, until this ends", t.Key)
		}
		if n > maxLoopWaits {
			also = append(also[:maxLoopWaits], fmt.Sprintf("%d more", n-maxLoopWaits))
		}
		out = append(out, problem.Violation{Code: WarnWaitLoop, Field: "waits", Detail: more + ": " + andList(also) + "."})
	}
	return out, nil
}

// hold is a step of a loop: ticket cannot end until on does, for its open
// wait on it, being no project, or, with none, for being an open project on
// is directly in.
type hold struct {
	ticket, on string
	wait       *loopWait
}

// loopWait is an open ticket wait, and who added it.
type loopWait struct {
	id, by, byHandle string
	version          int64
}

// loops reads the relation from its far end, whom each ticket holds open,
// never what holds each: a ticket has one parent and few waits on it, a
// project may hold every ticket of the workspace.
type loops struct {
	c *core.Cmd
	// sp is read once a ticket on the way has a parent or is waited on.
	sp *space
	// held is, by ticket, the steps that end with it; read once each.
	held map[string][]hold
	keys map[string]string
	// ended are the waits find takes as ended, by id.
	ended map[string]bool
}

func newLoops(c *core.Cmd) *loops {
	return &loops{c: c, held: map[string][]hold{}, keys: map[string]string{}, ended: map[string]bool{}}
}

// find is the shortest way by which from cannot end until to does, step by
// step; for one ticket, the shortest loop through it. It is nil when there
// is none.
func (l *loops) find(from, to string) ([]hold, error) {
	next := map[string]hold{}
	for level := []string{to}; len(level) > 0; {
		if err := l.read(level); err != nil {
			return nil, err
		}
		var more []string
		for _, on := range level {
			for _, h := range l.held[on] {
				if _, seen := next[h.ticket]; seen || h.wait != nil && l.ended[h.wait.id] {
					continue
				}
				next[h.ticket] = h
				if h.ticket == from {
					steps := []hold{h}
					for at := h.on; at != to; at = next[at].on {
						steps = append(steps, next[at])
					}
					return steps, nil
				}
				more = append(more, h.ticket)
			}
		}
		level = more
	}
	return nil, nil
}

// read reads the steps that end with each of ids, but those read already,
// in two statements: the open project each is directly in, and the open
// ticket waits on each, but a project's. A closed ticket waits on nothing
// and holds nothing, so no loop goes on through one.
func (l *loops) read(ids []string) error {
	ids = slices.DeleteFunc(slices.Clone(ids), func(id string) bool { _, ok := l.held[id]; return ok })
	if len(ids) == 0 {
		return nil
	}
	args := []any{l.c.WS}
	for _, id := range ids {
		args = append(args, id)
		l.held[id] = nil
	}
	in, err := l.parents(args)
	if err != nil {
		return err
	}
	waits, err := l.waits(args)
	if err != nil || len(in)+len(waits) == 0 {
		return err
	}
	if l.sp == nil {
		if l.sp, err = loadSpace(l.c.Ctx, l.c.Q, l.c.WS); err != nil {
			return err
		}
	}
	for _, t := range in {
		if openProject(l.sp, t.parent) {
			l.held[t.id] = append(l.held[t.id], hold{ticket: t.parentID, on: t.id})
		}
	}
	for _, w := range waits {
		if w.typ != l.sp.Config.ArcType() {
			l.held[w.on] = append(l.held[w.on], w.hold)
		}
	}
	return nil
}

// waiting is a ticket's open wait on another, and the type of the one that
// waits.
type waiting struct {
	hold
	typ string
}

// waits reads the open ticket waits on the tickets args name, the workspace
// first, the oldest first, and the key of every one that waits.
func (l *loops) waits(args []any) ([]waiting, error) {
	rows, err := l.c.Q.QueryContext(l.c.Ctx, `SELECT w.target, w.id, w.version, w.created_by, a.handle, t.id, t.number, t.type FROM wait w
		JOIN ticket t ON t.workspace_id = w.workspace_id AND t.id = w.ticket_id JOIN actor a ON a.id = w.created_by
		WHERE w.workspace_id = ? AND w.kind = 'ticket' AND w.state = 'open' AND w.target IN (`+placeholders(len(args)-1)+") ORDER BY w.created_seq, w.id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []waiting
	for rows.Next() {
		w := waiting{hold: hold{wait: &loopWait{}}}
		var number int64
		if err := rows.Scan(&w.on, &w.wait.id, &w.wait.version, &w.wait.by, &w.wait.byHandle, &w.ticket, &number, &w.typ); err != nil {
			return nil, err
		}
		l.key(w.ticket, number)
		out = append(out, w)
	}
	return out, rows.Err()
}

// child is a ticket with a parent, and the parent.
type child struct {
	id, parentID string
	parent       climbed
}

// parents reads the tickets args name, the workspace first, that have a
// parent, and the key of every one.
func (l *loops) parents(args []any) ([]child, error) {
	rows, err := l.c.Q.QueryContext(l.c.Ctx, `SELECT t.id, t.number, COALESCE(p.id, ''), COALESCE(p.number, 0), COALESCE(p.type, ''), COALESCE(p.state, '')
		FROM ticket t LEFT JOIN ticket p ON p.workspace_id = t.workspace_id AND p.id = t.parent_id WHERE t.workspace_id = ? AND t.id IN (`+placeholders(len(args)-1)+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []child
	for rows.Next() {
		var t child
		var number, parent int64
		if err := rows.Scan(&t.id, &number, &t.parentID, &parent, &t.parent.typ, &t.parent.state); err != nil {
			return nil, err
		}
		l.key(t.id, number)
		if t.parentID != "" {
			l.key(t.parentID, parent)
			out = append(out, t)
		}
	}
	return out, rows.Err()
}

func (l *loops) key(id string, number int64) {
	l.keys[id] = l.c.WSKey + "-" + strconv.FormatInt(number, 10)
}

// words says steps, which wait each is or which project, in their order:
// "PA-7 waits on PA-1, and PA-1 is a project, finished only when PA-3 is".
func (l *loops) words(steps []hold) string {
	var out []string
	for i, h := range steps {
		if i == maxLoopSteps-1 && len(steps) > maxLoopSteps {
			out = append(out, fmt.Sprintf("so on in %d more steps to %s", len(steps)-i, l.keys[steps[len(steps)-1].on]))
			break
		}
		if h.wait != nil {
			out = append(out, fmt.Sprintf("%s waits on %s", l.keys[h.ticket], l.keys[h.on]))
		} else {
			out = append(out, fmt.Sprintf("%s is a project, finished only when %s is", l.keys[h.ticket], l.keys[h.on]))
		}
	}
	if len(out) == 1 {
		return out[0]
	}
	return strings.Join(out[:len(out)-1], ", ") + ", and " + out[len(out)-1]
}

// andList joins names in words: "a", "a and b", "a, b and c".
func andList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// lastWait is the last step of steps that is a wait, nil for none: the
// steps after it are projects, so it is a wait on the ticket they lead to
// or on a project that holds it, the one to end first.
func lastWait(steps []hold) *hold {
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].wait != nil {
			return &steps[i]
		}
	}
	return nil
}
