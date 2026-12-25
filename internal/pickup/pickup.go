// Package pickup holds pick-up records (R481): one per item addressed to
// an agent: a question to its handle, a ticket assigned to it that it has
// not claimed, a decision to it with no deadline. Only the agent's own
// action picks an item up: its answer, its claim, or pickup.take, which
// holds a question up to the workspace's take_max_s. The sweep opens the
// records, closes the settled ones and, for each one due, either also
// sends it to the agent's person (the workspace's pickup block is set) or
// only tells the person (no block: off). A question never leaves the
// agent, and the first answer settles it; an assigned ticket is
// reassigned to the person, since only one can hold it; a decision is
// only ever told, and never moves (its deadline is the raiser's way to
// move it). The next in line is the agent's person only. Heard, a session
// of the agent listening after the item came, is recorded apart and never
// counts as picked up.
//
// It reads the entry, ticket, claim, wait, decision, session and
// connection tables and imports no other domain package; internal/app
// wires ticket's reassignment in (UseReassign); internal/entry reads the
// pickup table to let the person answer a question sent to them, and
// internal/needs to ring the bell.
package pickup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/workflow"
)

var (
	guardActionOnly = guard.Declare("pickup_by_action_only",
		"a session of the agent listening counts as picking the item up, so a listener alone stops the clock")
	guardOffTells = guard.Declare("pickup_off_tells",
		"with pick-up off, an item the agent has not picked up is sent to its person instead of the person being told")
	guardPassAudience = guard.Declare("pickup_pass_audience",
		"pickup.passed is written with no audience, so the person it was sent to is not woken")
	guardTakeDefers = guard.Declare("pickup_take_defers",
		"pickup.take does not hold the item, so it is sent on at its due time as if never taken")
	guardTakeCap = guard.Declare("pickup_take_cap",
		"pickup.take holds an item for any eta_s, past the workspace's take_max_s")
	guardOnce = guard.Declare("pickup_once",
		"the sweep acts on a record without re-checking under the lock that it is still waiting, so each tick sends it on again")
	guardNeverPeople = guard.Declare("pickup_never_people",
		"a question addressed to a person gets a pick-up record and is sent on")
	guardPersonAtDue = guard.Declare("pickup_person_at_due",
		"the agent's person is fixed when the record opens, so an item is sent to, or told to, a person no longer responsible for the agent or no longer a member")
)

// IDPrefix is a pick-up record's id prefix.
const IDPrefix = "pk"

// SweepTick is how often the sweep looks for work.
const SweepTick = 30 * time.Second

// JobName is the sweep's name, which a test world runs by name.
const JobName = "pickup.sweep"

// Event types.
const (
	EventPassed = "pickup.passed"
	EventTold   = "pickup.told"
	EventTaken  = "pickup.taken"
)

// Module returns the package's plug-in for internal/app.
func Module() deps.Module {
	return deps.Module{
		Name: "pickup",
		Bind: bind,
		Jobs: func(d deps.Deps) []deps.Job {
			return []deps.Job{{Name: JobName, Every: SweepTick, Run: func(ctx context.Context) error {
				return RunSweep(ctx, d.Core, d.Store, d.Clock)
			}}}
		},
	}
}

func bind(r *registry.Registry, _ deps.Deps) {
	core.BindWrite(r, "pickup.take", takeHandler())
	core.BindRead(r, "inbox.list", inboxList)
	if _, ok := r.Spec("pickup.sweep"); ok {
		core.BindWrite(r, "pickup.sweep", sweepHandler())
	}
}

// newQuestionsSQL selects the open questions addressed to an agent's
// handle that have no record yet: workspace, entry, ticket, asked at,
// asker and agent.
func newQuestionsSQL(where string) string {
	agent := " AND a.kind = 'agent'"
	if guardNeverPeople.Off() {
		agent = ""
	}
	// actor.handle is unique instance-wide (00001_instance.sql), so the join finds one actor.
	return `SELECT e.workspace_id, e.id, e.ticket_id, e.created_at, e.author_id, a.id FROM entry e
		JOIN actor a ON a.handle = e.addressee` + agent + `
		WHERE e.type = 'question' AND e.state = 'open' AND e.author_id <> a.id AND ` + since("e.created_at", "e.workspace_id") + where + `
		AND NOT EXISTS (SELECT 1 FROM pickup p WHERE p.workspace_id = e.workspace_id AND p.item_kind = 'question'
			AND p.object_id = e.id AND p.agent_id = a.id)`
}

// since is the SQL condition that at, an item's time in the workspace
// whose id is ws, is at or after pick-up began there (pickup_start): an
// item from before it never gets a record, and with no start, none does.
func since(at, ws string) string {
	return at + " >= (SELECT s.started_at FROM pickup_start s WHERE s.workspace_id = " + ws + ")"
}

// RunSweep runs one tick: it reads, without the lock, the workspaces with
// work, and runs one pickup.sweep command for each, which does it under
// the lock. A tick with nothing to do takes no lock and writes nothing.
// The assigned tickets and decisions with no record are read a live
// workspace where pick-up has begun at a time, each through its indexes.
func RunSweep(ctx context.Context, e *core.Engine, st *store.Store, clk clock.Clock) error {
	now := clk.NowMs()
	rows, err := st.R.QueryContext(ctx, workSQL(), now)
	if err != nil {
		return err
	}
	ids := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids[id] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	started, err := st.R.QueryContext(ctx, `SELECT s.workspace_id FROM pickup_start s JOIN workspace w ON w.id = s.workspace_id
		WHERE `+core.LiveWorkspace("w"))
	if err != nil {
		return err
	}
	var live []int64
	for started.Next() {
		var id int64
		if err := started.Scan(&id); err != nil {
			started.Close()
			return err
		}
		live = append(live, id)
	}
	started.Close()
	if err := started.Err(); err != nil {
		return err
	}
	for _, ws := range live {
		if ids[ws] {
			continue
		}
		cfg, err := config(ctx, st.R, ws)
		if err != nil {
			return err
		}
		assigned, err := newAssigned(ctx, st.R, ws, cfg, now)
		if err != nil {
			return err
		}
		decisions, err := newDecisions(ctx, st.R, ws)
		if err != nil {
			return err
		}
		ids[ws] = len(assigned)+len(decisions) > 0
	}
	var keys []string
	for id, work := range ids {
		if !work {
			continue
		}
		var k string
		if err := st.R.QueryRowContext(ctx, "SELECT key FROM workspace WHERE id = ?", id).Scan(&k); err != nil {
			return err
		}
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var errs []error
	for _, k := range keys {
		if _, err := e.ExecuteAs(ctx, "pickup.sweep", core.System(""), &api.PickupSweepIn{WS: k}); err != nil {
			errs = append(errs, fmt.Errorf("sweeping %s's pick-ups: %w", k, err))
		}
	}
	return errors.Join(errs...)
}

// workSQL selects, without the lock, the workspaces whose records need the
// sweep as at its one argument, the time: a live workspace where pick-up
// has not begun, a question to an agent with no
// record, a record due, a question record whose question closed, a record
// heard since it came, and an assigned or decision record to bring up to
// date (otherWorkSQL).
func workSQL() string {
	return `SELECT w.id FROM workspace w WHERE w.id NOT IN (SELECT s.workspace_id FROM pickup_start s) AND ` + core.LiveWorkspace("w") + `
		OR w.id IN (SELECT x.workspace_id FROM (` + newQuestionsSQL("") + `) x)
		OR w.id IN (SELECT p.workspace_id FROM pickup p WHERE p.state IN ` + dueStates() + ` AND p.due_at <= ?)
		OR w.id IN (SELECT p.workspace_id FROM pickup p JOIN entry e ON e.workspace_id = p.workspace_id AND e.id = p.object_id
			WHERE p.state IN ('waiting', 'taken', 'passed', 'told') AND p.item_kind = 'question' AND e.state <> 'open')
		OR w.id IN (` + otherWorkSQL + `)
		OR w.id IN (SELECT p.workspace_id FROM pickup p WHERE p.heard_at = 0 AND p.state IN ('waiting', 'taken') AND EXISTS (
			SELECT 1 FROM session s JOIN session_seen ss ON ss.session_id = s.id WHERE s.actor_id = p.agent_id AND ss.listened_at >= p.clock_from))`
}

// record is a pick-up row.
type record struct {
	id, kind, object, ticket, agent, person, state, how, note string
	clockFrom, due, heard, pickedUp, takeUntil, passed, told  int64
	version                                                   int64
}

const recordCols = `id, item_kind, object_id, ticket_id, agent_id, person_id, state, picked_up_how, note,
	clock_from, due_at, heard_at, picked_up_at, take_until, passed_at, told_at, version`

func scanRecord(s interface{ Scan(...any) error }) (*record, error) {
	r := &record{}
	return r, s.Scan(&r.id, &r.kind, &r.object, &r.ticket, &r.agent, &r.person, &r.state, &r.how, &r.note,
		&r.clockFrom, &r.due, &r.heard, &r.pickedUp, &r.takeUntil, &r.passed, &r.told, &r.version)
}

// config reads workspace ws's config.
func config(ctx context.Context, q store.Queryer, ws int64) (*workflow.Config, error) {
	var raw string
	if err := q.QueryRowContext(ctx, "SELECT config FROM workspace WHERE id = ?", ws).Scan(&raw); err != nil {
		return nil, err
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, fmt.Errorf("workspace config: %w", err)
	}
	return &cfg, nil
}

// settings reads workspace ws's pick-up settings and whether it is on.
func settings(ctx context.Context, q store.Queryer, ws int64) (workflow.Pickup, bool, error) {
	cfg, err := config(ctx, q, ws)
	if err != nil {
		return workflow.Pickup{}, false, err
	}
	s, on := cfg.PickupSettings()
	return s, on, nil
}

// member is the SQL condition that the actor whose id is actor is a
// member of the workspace whose id is ws: a pick-up item shows to its
// agent and its person only while they are.
func member(ws, actor string) string {
	return "EXISTS (SELECT 1 FROM membership mm WHERE mm.workspace_id = " + ws + " AND mm.actor_id = " + actor + ")"
}

// personOf is agent's person in ws at now: the responsible human of the
// agent's newest live connection to ws among those whose human is an
// enabled member who may write there; none when no live connection has
// such a human. Live is confirmed by its human, enrolled, not revoked,
// not expired, and listing ws.
func personOf(ctx context.Context, q store.Queryer, ws, now int64, agent string) (string, error) {
	rows, err := q.QueryContext(ctx, `SELECT c.responsible_human, c.workspaces FROM connection c
		JOIN actor p ON p.id = c.responsible_human AND p.disabled_at IS NULL
		JOIN membership m ON m.workspace_id = ? AND m.actor_id = p.id AND m.access <> 'viewer'
		WHERE c.agent_id = ? AND c.revoked_at IS NULL AND c.responsible_confirmed_at IS NOT NULL AND c.enrolled_at IS NOT NULL
		AND (c.expires_at IS NULL OR c.expires_at > ?) ORDER BY c.created_at DESC, c.id DESC`, ws, agent, now)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var id, spaces string
		var ids []int64
		if err := rows.Scan(&id, &spaces); err != nil {
			return "", err
		}
		if json.Unmarshal([]byte(spaces), &ids) == nil && slices.Contains(ids, ws) {
			return id, nil
		}
	}
	return "", rows.Err()
}

// open inserts a waiting record for a question, due its question time
// after it was asked.
func open(c *core.Cmd, s workflow.Pickup, entry, ticket, agent string, askedAt int64) error {
	return insert(c, api.PickupQuestion, entry, ticket, agent, askedAt, askedAt+s.QuestionS*1000)
}

// reopen starts the record of kind for object and agent again, waiting
// with its clock from from and due at due, as a new record would be; with
// no record it inserts one.
func reopen(c *core.Cmd, kind, object, ticket, agent string, from, due int64) error {
	person, err := personOf(c.Ctx, c.Q, c.WS, c.Now, agent)
	if err != nil {
		return err
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE pickup SET person_id = ?, clock_from = ?, due_at = ?, heard_at = 0, picked_up_at = 0,
		picked_up_how = '', take_until = 0, passed_at = 0, told_at = 0, note = '', state = 'waiting', version = version + 1,
		updated_at = ?, updated_by = ? WHERE workspace_id = ? AND item_kind = ? AND object_id = ? AND agent_id = ?`,
		person, from, due, c.Now, c.Actor.ID, c.WS, kind, object, agent)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	return insert(c, kind, object, ticket, agent, from, due)
}

// insert inserts a waiting record of kind for object, addressed to agent,
// its clock from from, due at due.
func insert(c *core.Cmd, kind, object, ticket, agent string, from, due int64) error {
	person, err := personOf(c.Ctx, c.Q, c.WS, c.Now, agent)
	if err != nil {
		return err
	}
	_, err = c.Q.ExecContext(c.Ctx, `INSERT INTO pickup (workspace_id, id, item_kind, object_id, ticket_id, agent_id, person_id,
		clock_from, due_at, state, version, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'waiting', 1, ?, ?, ?, ?)`,
		c.WS, clock.NewID(IDPrefix), kind, object, ticket, agent, person, from, due, c.Now, c.Actor.ID, c.Now, c.Actor.ID)
	return err
}

func sweepHandler() core.Write[api.PickupSweepIn, struct{}, api.PickupSweepOut] {
	return core.Write[api.PickupSweepIn, struct{}, api.PickupSweepOut]{
		Load: func(*core.Cmd, *api.PickupSweepIn) (*struct{}, error) { return &struct{}{}, nil },
		Apply: func(c *core.Cmd, _ *api.PickupSweepIn, _ *struct{}) (*api.PickupSweepOut, error) {
			return sweep(c)
		},
	}
}

// sweep brings workspace c.WS's records up to date at the command's time.
func sweep(c *core.Cmd) (*api.PickupSweepOut, error) {
	out := &api.PickupSweepOut{}
	cfg, err := config(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	s, on := cfg.PickupSettings()
	// The first sweep in a workspace begins pick-up there.
	if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO pickup_start (workspace_id, started_at, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (workspace_id) DO NOTHING`, c.WS, c.Now, c.Now, c.Actor.ID, c.Now, c.Actor.ID); err != nil {
		return nil, err
	}
	// Open a record for each question to an agent that has none.
	rows, err := c.Q.QueryContext(c.Ctx, newQuestionsSQL(" AND e.workspace_id = ?"), c.WS)
	if err != nil {
		return nil, err
	}
	type asked struct {
		entry, ticket, asker, agent string
		at                          int64
	}
	var news []asked
	for rows.Next() {
		var x asked
		var ws int64
		if err := rows.Scan(&ws, &x.entry, &x.ticket, &x.at, &x.asker, &x.agent); err != nil {
			rows.Close()
			return nil, err
		}
		news = append(news, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, x := range news {
		if err := open(c, s, x.entry, x.ticket, x.agent, x.at); err != nil {
			return nil, err
		}
		out.Opened++
	}
	// Open a record for each assigned ticket its agent has not claimed,
	// and each decision to an agent with no deadline.
	assigned, err := newAssigned(c.Ctx, c.Q, c.WS, cfg, c.Now)
	if err != nil {
		return nil, err
	}
	for _, x := range assigned {
		wait := s.AssignedS
		if x.review {
			wait = s.ReviewS
		}
		if err := reopen(c, api.PickupAssigned, x.object, x.ticket, x.agent, x.at, x.at+wait*1000); err != nil {
			return nil, err
		}
		out.Opened++
	}
	decisions, err := newDecisions(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	for _, x := range decisions {
		if err := insert(c, api.PickupDecision, x.object, "", x.agent, x.at, x.at+s.QuestionS*1000); err != nil {
			return nil, err
		}
		out.Opened++
	}
	for _, f := range []func() (int, error){func() (int, error) { return closeAssigned(c, cfg) }, func() (int, error) { return closeDecisions(c) }} {
		n, err := f()
		if err != nil {
			return nil, err
		}
		out.Closed += n
	}
	// Close the records whose question is answered or withdrawn: the
	// first answer settles it, whoever gives it.
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE pickup SET state = 'closed', version = version + 1, updated_at = ?, updated_by = ?
		WHERE workspace_id = ? AND item_kind = 'question' AND state <> 'closed'
		AND object_id IN (SELECT e.id FROM entry e WHERE e.workspace_id = ? AND e.state <> 'open')`, c.Now, c.Actor.ID, c.WS, c.WS)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	out.Closed += int(n)
	// Heard: the first listen of a session of the agent after the item
	// came. It is bookkeeping, never a pick-up.
	how := ""
	if guardActionOnly.Off() {
		how = ", state = 'taken', picked_up_at = heard_at, picked_up_how = 'take', due_at = due_at + 86400000"
	}
	if _, err := c.Q.ExecContext(c.Ctx, `UPDATE pickup SET heard_at = COALESCE((SELECT MIN(ss.listened_at) FROM session s
			JOIN session_seen ss ON ss.session_id = s.id WHERE s.actor_id = pickup.agent_id AND ss.listened_at >= pickup.clock_from), 0)
		WHERE workspace_id = ? AND heard_at = 0 AND state IN ('waiting', 'taken')`, c.WS); err != nil {
		return nil, err
	}
	if how != "" {
		if _, err := c.Q.ExecContext(c.Ctx, `UPDATE pickup SET picked_up_at = 0`+how+` WHERE workspace_id = ? AND heard_at > 0 AND state = 'waiting'`, c.WS); err != nil {
			return nil, err
		}
	}
	// Each record due: also send it to the person (on), or tell them (off).
	due, err := c.Q.QueryContext(c.Ctx, `SELECT `+recordCols+` FROM pickup WHERE workspace_id = ? AND state IN `+dueStates()+` AND due_at <= ?
		ORDER BY due_at, id`, c.WS, c.Now)
	if err != nil {
		return nil, err
	}
	var list []*record
	for due.Next() {
		r, err := scanRecord(due)
		if err != nil {
			due.Close()
			return nil, err
		}
		list = append(list, r)
	}
	due.Close()
	if err := due.Err(); err != nil {
		return nil, err
	}
	for _, r := range list {
		// The agent's person is the one responsible for it now, not when
		// the record opened.
		if !guardPersonAtDue.Off() {
			person, err := personOf(c.Ctx, c.Q, c.WS, c.Now, r.agent)
			if err != nil {
				return nil, err
			}
			if person != r.person {
				if _, err := c.Q.ExecContext(c.Ctx, "UPDATE pickup SET person_id = ? WHERE workspace_id = ? AND id = ?", person, c.WS, r.id); err != nil {
					return nil, err
				}
				r.person = person
			}
		}
		if r.person == "" {
			if err := setState(c, r, api.PickupClosed, "the agent has no person who may write here to send it to"); err != nil {
				return nil, err
			}
			out.Closed++
			continue
		}
		// Off, the person is only told; a decision is only ever told.
		pass := on || guardOffTells.Off()
		if r.kind == api.PickupDecision && !guardNeverDecisions.Off() {
			pass = false
		}
		// An assigned ticket passes by being reassigned to the person; one
		// that cannot be is told, with the reason.
		if pass && r.kind == api.PickupAssigned {
			why := "the server has no reassignment"
			if reassign != nil {
				if why, err = reassign(c, r.object, r.agent, r.person); err != nil {
					return nil, err
				}
			}
			if why != "" {
				pass = false
				if _, err := c.Q.ExecContext(c.Ctx, "UPDATE pickup SET note = ? WHERE workspace_id = ? AND id = ?",
					"the ticket could not be reassigned to the agent's person ("+why+"), who is told instead", c.WS, r.id); err != nil {
					return nil, err
				}
			}
		}
		state, typ := api.PickupTold, EventTold
		if pass {
			state, typ = api.PickupPassed, EventPassed
		}
		if err := emit(c, r, typ, s); err != nil {
			return nil, err
		}
		col := "told_at"
		if pass {
			col = "passed_at"
		}
		if _, err := c.Q.ExecContext(c.Ctx, `UPDATE pickup SET state = ?, `+col+` = ?, version = version + 1, updated_at = ?, updated_by = ?
			WHERE workspace_id = ? AND id = ?`, state, c.Now, c.Now, c.Actor.ID, c.WS, r.id); err != nil {
			return nil, err
		}
		if pass {
			out.Passed++
		} else {
			out.Told++
		}
	}
	return out, nil
}

// dueStates are the states a record may be due in: waiting or taken, so
// one sent on or told is never acted on again.
func dueStates() string {
	if guardOnce.Off() {
		return "('waiting', 'taken', 'passed', 'told')"
	}
	return "('waiting', 'taken')"
}

// setState sets a record's state and note.
func setState(c *core.Cmd, r *record, state, note string) error {
	_, err := c.Q.ExecContext(c.Ctx, `UPDATE pickup SET state = ?, note = ?, version = version + 1, updated_at = ?, updated_by = ?
		WHERE workspace_id = ? AND id = ?`, state, note, c.Now, c.Actor.ID, c.WS, r.id)
	return err
}

// payload is a pick-up event's payload.
type payload struct {
	Kind    string `json:"kind"`
	Object  string `json:"object"`
	Ticket  string `json:"ticket,omitempty"`
	Agent   string `json:"agent"`
	Person  string `json:"person,omitempty"`
	WaitedS int64  `json:"waited_s,omitempty"`
	Until   int64  `json:"until,omitempty"`
}

// emit writes a pick-up event about r. pickup.passed's audience is the
// agent, the person it was sent to and the asker, so each one's wait
// wakes; pickup.told's is the person and the agent; pickup.taken's the
// asker.
func emit(c *core.Cmd, r *record, typ string, s workflow.Pickup) error {
	p := payload{Kind: r.kind, Object: r.object, WaitedS: (c.Now - r.clockFrom) / 1000}
	if err := c.Q.QueryRowContext(c.Ctx, `SELECT a.handle, COALESCE(p.handle, '') FROM actor a LEFT JOIN actor p ON p.id = ? WHERE a.id = ?`,
		r.person, r.agent).Scan(&p.Agent, &p.Person); err != nil {
		return err
	}
	if r.ticket != "" {
		if err := c.Q.QueryRowContext(c.Ctx, `SELECT w.key || '-' || CAST(t.number AS TEXT) FROM ticket t JOIN workspace w ON w.id = t.workspace_id
			WHERE t.workspace_id = ? AND t.id = ?`, c.WS, r.ticket).Scan(&p.Ticket); err != nil {
			return err
		}
	}
	// The asker: a question's author, a decision's raiser; an assigned
	// ticket has none.
	var asker string
	ask := map[string]string{api.PickupQuestion: "SELECT author_id FROM entry WHERE workspace_id = ? AND id = ?",
		api.PickupDecision: "SELECT raised_by FROM decision WHERE workspace_id = ? AND id = ?"}[r.kind]
	if ask != "" {
		if err := c.Q.QueryRowContext(c.Ctx, ask, c.WS, r.object).Scan(&asker); err != nil {
			return err
		}
	}
	var audience []string
	switch typ {
	case EventPassed:
		if !guardPassAudience.Off() {
			audience = []string{core.AudienceActor + r.agent, core.AudienceActor + r.person}
			if asker != "" {
				audience = append(audience, core.AudienceActor+asker)
			}
		}
	case EventTold:
		audience = []string{core.AudienceActor + r.person, core.AudienceActor + r.agent}
	case EventTaken:
		p.WaitedS, p.Until = 0, r.takeUntil
		if asker != "" {
			audience = []string{core.AudienceActor + asker}
		}
	}
	var tickets []string
	if r.ticket != "" {
		tickets = []string{r.ticket}
	}
	_, err := c.Emit(core.EventIn{Type: typ, ObjectType: "pickup", ObjectID: r.id, VersionAfter: r.version + 1, TicketIDs: tickets,
		Payload: p, Audience: audience})
	return err
}

func takeHandler() core.Write[api.PickupTakeIn, struct{}, api.PickupTakeOut] {
	return core.Write[api.PickupTakeIn, struct{}, api.PickupTakeOut]{
		Load: func(*core.Cmd, *api.PickupTakeIn) (*struct{}, error) { return &struct{}{}, nil },
		Apply: func(c *core.Cmd, in *api.PickupTakeIn, _ *struct{}) (*api.PickupTakeOut, error) {
			return take(c, in)
		},
	}
}

// take holds an open question addressed to the calling agent until eta_s
// from now, at most take_max_s: it is not sent on before then, nor before
// it would have been had it not been taken.
func take(c *core.Cmd, in *api.PickupTakeIn) (*api.PickupTakeOut, error) {
	var ticket, addressee, state string
	var askedAt int64
	err := c.Q.QueryRowContext(c.Ctx, `SELECT ticket_id, COALESCE(addressee, ''), state, created_at FROM entry
		WHERE workspace_id = ? AND id = ? AND type = 'question'`, c.WS, in.Body.Object).Scan(&ticket, &addressee, &state, &askedAt)
	if store.IsNoRows(err) {
		return nil, problem.NotFound("question " + in.Body.Object)
	}
	if err != nil {
		return nil, err
	}
	if c.Actor.Kind != core.KindAgent || addressee != c.Actor.Handle || state != "open" {
		return nil, problem.InvalidReference("Question "+in.Body.Object+" is not an open question addressed to you; only the agent it asks takes it.",
			"Take only a question addressed to your handle that is still open.")
	}
	// Pick-up covers only a question asked since it began here.
	var covered int
	if err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM entry e WHERE e.workspace_id = ? AND e.id = ? AND `+since("e.created_at", "e.workspace_id"),
		c.WS, in.Body.Object).Scan(&covered); err != nil {
		return nil, err
	}
	if covered == 0 {
		return nil, problem.InvalidReference("Question "+in.Body.Object+" was asked before pick-up began in this workspace, so it is never sent on and there is nothing to take.",
			"Answer it; pickup.take holds only a question asked since pick-up began.")
	}
	s, _, err := settings(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	r, err := recordOf(c, in.Body.Object)
	if err != nil {
		return nil, err
	}
	if r == nil {
		if err := open(c, s, in.Body.Object, ticket, c.Actor.ID, askedAt); err != nil {
			return nil, err
		}
		if r, err = recordOf(c, in.Body.Object); err != nil {
			return nil, err
		}
	}
	eta := in.Body.EtaS
	if eta <= 0 || eta > s.TakeMaxS && !guardTakeCap.Off() {
		eta = s.TakeMaxS
	}
	r.takeUntil = c.Now + eta*1000
	due, st := r.due, r.state
	if !guardTakeDefers.Off() {
		due = max(r.due, r.takeUntil)
		if st == api.PickupWaiting {
			st = api.PickupTaken
		}
	}
	if err := emit(c, r, EventTaken, s); err != nil {
		return nil, err
	}
	if _, err := c.Q.ExecContext(c.Ctx, `UPDATE pickup SET state = ?, take_until = ?, due_at = ?, picked_up_at = ?, picked_up_how = 'take',
		version = version + 1, updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ?`,
		st, r.takeUntil, due, c.Now, c.Now, c.Actor.ID, c.WS, r.id); err != nil {
		return nil, err
	}
	items, err := items(c.Ctx, c.Q, " AND p.workspace_id = ? AND p.id = ?", c.WS, r.id)
	if err != nil || len(items) == 0 {
		return nil, errors.Join(err, errors.New("pickup.take: the record is gone"))
	}
	return &api.PickupTakeOut{Item: items[0]}, nil
}

// recordOf reads the calling agent's record for a question; nil when none.
func recordOf(c *core.Cmd, entry string) (*record, error) {
	r, err := scanRecord(c.Q.QueryRowContext(c.Ctx, `SELECT `+recordCols+` FROM pickup
		WHERE workspace_id = ? AND item_kind = 'question' AND object_id = ? AND agent_id = ?`, c.WS, entry, c.Actor.ID))
	if store.IsNoRows(err) {
		return nil, nil
	}
	return r, err
}

// inboxList lists the caller's items: as the agent, every record not
// closed and each question to it not yet recorded; as the person, those
// sent or told to it. An item whose question has closed is left out, and
// so is one in a workspace the caller is no longer a member of.
func inboxList(ctx context.Context, c *core.ReadCmd, _ *api.InboxListIn) (*api.InboxListOut, error) {
	out := &api.InboxListOut{Items: []api.InboxItem{}}
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		list, err := items(ctx, q, ` AND p.state <> 'closed' AND (p.item_kind <> 'question' OR e.state = 'open') AND (p.agent_id = ? OR p.person_id = ? AND p.state IN ('passed', 'told'))
			AND `+member("p.workspace_id", "?"), c.Actor.ID, c.Actor.ID, c.Actor.ID)
		if err != nil {
			return err
		}
		out.Items = append(out.Items, list...)
		if c.Actor.Kind != core.KindAgent {
			return nil
		}
		rows, err := q.QueryContext(ctx, newQuestionsSQL(" AND a.id = ? AND "+member("e.workspace_id", "a.id")), c.Actor.ID)
		if err != nil {
			return err
		}
		defer rows.Close()
		type unopened struct {
			ws          int64
			entry       string
			at          int64
			ticketShown string
		}
		var news []unopened
		for rows.Next() {
			var x unopened
			var ticket, asker, agent string
			if err := rows.Scan(&x.ws, &x.entry, &ticket, &x.at, &asker, &agent); err != nil {
				return err
			}
			news = append(news, x)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, x := range news {
			s, _, err := settings(ctx, q, x.ws)
			if err != nil {
				return err
			}
			it := api.InboxItem{Kind: api.PickupQuestion, Object: x.entry, Agent: c.Actor.Handle, State: api.PickupWaiting,
				ClockFrom: x.at, DueAt: x.at + s.QuestionS*1000}
			if err := q.QueryRowContext(ctx, `SELECT w.key, w.key || '-' || CAST(t.number AS TEXT) FROM entry e
				JOIN ticket t ON t.workspace_id = e.workspace_id AND t.id = e.ticket_id JOIN workspace w ON w.id = e.workspace_id
				WHERE e.workspace_id = ? AND e.id = ?`, x.ws, x.entry).Scan(&it.Workspace, &it.Ticket); err != nil {
				return err
			}
			out.Items = append(out.Items, it)
		}
		return nil
	})
	return out, err
}

// items reads records as inbox items, newest first, at most 200.
func items(ctx context.Context, q store.Queryer, where string, args ...any) ([]api.InboxItem, error) {
	rows, err := q.QueryContext(ctx, `SELECT w.key, p.item_kind, p.object_id, COALESCE(w.key || '-' || CAST(t.number AS TEXT), ''),
		a.handle, COALESCE(h.handle, ''), p.state, p.clock_from, p.due_at, p.heard_at, p.picked_up_at, p.picked_up_how,
		p.take_until, p.passed_at, p.told_at, p.note
		FROM pickup p JOIN workspace w ON w.id = p.workspace_id JOIN actor a ON a.id = p.agent_id
		LEFT JOIN actor h ON h.id = p.person_id
		LEFT JOIN ticket t ON t.workspace_id = p.workspace_id AND t.id = p.ticket_id
		LEFT JOIN entry e ON e.workspace_id = p.workspace_id AND e.id = p.object_id
		WHERE 1 = 1`+where+` ORDER BY p.clock_from DESC, p.id DESC LIMIT 200`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []api.InboxItem
	for rows.Next() {
		var it api.InboxItem
		if err := rows.Scan(&it.Workspace, &it.Kind, &it.Object, &it.Ticket, &it.Agent, &it.Person, &it.State, &it.ClockFrom, &it.DueAt,
			&it.HeardAt, &it.PickedUpAt, &it.PickedUpHow, &it.TakeUntil, &it.PassedAt, &it.ToldAt, &it.Note); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
