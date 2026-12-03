package needs

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/decision"
	"baton/internal/guard"
	"baton/internal/secevent"
	"baton/internal/store"
)

var (
	guardNotifyForced = guard.Declare("notify_forced",
		"a takeover's row says it was forced only in its text: forced is never set, so the bell reads the server's words")
	guardNotifySet = guard.Declare("notify_set",
		"notification.list lists what is not the person's own: another's claim taken over or broken, a break the person made, an answer not theirs overridden, an escalation not addressed to them, a pause of work they do not hold")
	guardSigninNotice = guard.Declare("signin_notice",
		"notification.list never tells a person of failed sign-ins to their account from addresses new to it")
	guardLapseNotice = guard.Declare("lapse_notice",
		"notification.list never tells a person that an agent session they are responsible for stopped listening")
	guardPickupNotice = guard.Declare("pickup_notice",
		"notification.list never tells a person that an agent they are responsible for did not pick up an item in time")
)

// The notifications' reach (C5's immediate set; slice 3 plan, section 6).
const (
	// NotifyRows is how many rows notification.list answers, newest first.
	NotifyRows = 50
	// notifyWindow is how far back the events it reads go.
	notifyWindow = 30 * 24 * 3600 * 1000
	// notifyScan is how many events of its kinds it reads a workspace.
	notifyScan = 200
	// notifyDueSoon is how near a request's deadline makes it due.
	notifyDueSoon = 24 * 3600 * 1000
	// NotifyText is a row's text at most, in characters.
	NotifyText = 160
)

// The events notification.list reads, by name, so needs imports no focus.
const (
	evTakenOver  = "claim.taken_over"
	evBroken     = "claim.broken"
	evOverridden = "decision.overridden"
	evEscalated  = "decision.escalated"
	evFocus      = "focus.changed"
	evSentBack   = "ticket.sent_back"
)

// notifyEvent holds the fields of the six events' payloads a row needs.
// ToldPeople is focus.changed's: the persons holding work under each arc
// it pauses (focus.ChangedPayload; R237); and ticket.sent_back's, in the
// same shape: the persons holding work under an arc whose plan was sent
// back to shaping (R245).
type notifyEvent struct {
	ToldPeople map[string][]string `json:"told_people"`
	Key        string              `json:"key"`
	Overridden []string            `json:"overridden"`
	By         string              `json:"by"`
	Ticket     string              `json:"ticket"`
	Reason     string              `json:"reason"`
	Forced     bool                `json:"forced"`
	// AsCoordinator marks an act a coordinator did for people.
	AsCoordinator bool `json:"as_coordinator"`
	From          struct {
		Actor string `json:"actor"`
		Human bool   `json:"human"`
	} `json:"from"`
	Holder struct {
		Actor string `json:"actor"`
	} `json:"holder"`
}

// notificationList is notification.list: the person's own immediate set
// (C5; R194), newest first. Their claims taken over or broken by someone
// else; overrides of their answers; escalations of requests addressed or
// delegated to them; a focus change pausing an arc they hold work under
// (R237), or an arc they hold work under sent back to shaping (R245); and
// the open requests they owe
// that are overdue, urgent or due within 24 hours; and failed sign-ins to
// their account from addresses new to it (signins). A row is new while it is
// past its workspace's notify marker: an event by its sequence number, a
// request by the sequence number it was raised at; a sign-in row is past
// the notify marker with no workspace, by time and id.
func notificationList(ctx context.Context, c *core.ReadCmd, _ *api.NotificationListIn) (*api.NotificationListOut, error) {
	n := notifier{me: c.Actor, now: c.Now, handles: map[string]string{}}
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		n.q = q
		spaces, err := scopeOf(ctx, q, c.Actor)
		if err != nil {
			return err
		}
		for _, s := range spaces {
			if err := n.space(ctx, s); err != nil {
				return err
			}
		}
		if err := n.signins(ctx); err != nil {
			return err
		}
		if err := n.lapses(ctx); err != nil {
			return err
		}
		if err := n.pickups(ctx); err != nil {
			return err
		}
		return n.due(ctx, spaces)
	})
	if err != nil {
		return nil, err
	}
	// Newest first; at one time, the later sequence number first.
	rows := n.rows
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].At != rows[j].At {
			return rows[i].At > rows[j].At
		}
		if rows[i].seq != rows[j].seq {
			return rows[i].seq > rows[j].seq
		}
		return rows[i].ID > rows[j].ID
	})
	// New counts every new row, those past the list's cut too, so the
	// bell's label says how many are new (R194).
	out := &api.NotificationListOut{Notifications: []api.Notification{}}
	for i := range rows {
		if rows[i].New {
			out.New++
		}
	}
	for i := 0; i < len(rows) && i < NotifyRows; i++ {
		out.Notifications = append(out.Notifications, rows[i].Notification)
		if ws := rows[i].ws; ws != "" && rows[i].seq > out.AsOf[ws] {
			if out.AsOf == nil {
				out.AsOf = map[string]int64{}
			}
			out.AsOf[ws] = rows[i].seq
		}
	}
	return out, nil
}

// notifier gathers one read's rows.
type notifier struct {
	q       store.Queryer
	me      *core.Actor
	now     int64
	handles map[string]string
	marks   map[int64]int64
	rows    []notifyRow
}

// notifyRow is a row with the sequence number it is new by and its
// workspace's key, none for a sign-in row.
type notifyRow struct {
	api.Notification
	seq int64
	ws  string
}

// space reads workspace s's events of the six kinds, newest first, and
// keeps the person's own.
func (n *notifier) space(ctx context.Context, s space) error {
	mark, err := n.mark(ctx, s.id)
	if err != nil {
		return err
	}
	// +seq keeps SQLite, which has no statistics, on event_type: ORDER BY seq would walk the workspace's every
	// event by seq to skip a sort, as the six kinds are a few of them.
	rows, err := n.q.QueryContext(ctx, `SELECT seq, at, type, actor_id, ticket_ids, payload FROM event
		WHERE workspace_id = ? AND type IN (?, ?, ?, ?, ?, ?) AND at >= ? ORDER BY +seq DESC LIMIT ?`,
		s.id, evTakenOver, evBroken, evOverridden, evEscalated, evFocus, evSentBack, n.now-notifyWindow, notifyScan)
	if err != nil {
		return errorf("notifications", err)
	}
	type ev struct {
		seq, at                 int64
		typ, actor, tickets, pl string
	}
	var evs []ev
	for rows.Next() {
		var e ev
		if err := rows.Scan(&e.seq, &e.at, &e.typ, &e.actor, &e.tickets, &e.pl); err != nil {
			rows.Close()
			return errorf("notifications", err)
		}
		evs = append(evs, e)
	}
	if err := rows.Close(); err != nil {
		return errorf("notifications", err)
	}
	var parties []string
	for _, e := range evs {
		var p notifyEvent
		if err := json.Unmarshal([]byte(e.pl), &p); err != nil {
			return errorf("notifications: "+e.typ, err)
		}
		all := guardNotifySet.Off()
		row := api.Notification{ID: s.key + ":" + strconv.FormatInt(e.seq, 10), At: e.at, New: e.seq > mark, Seq: e.seq}
		if e.typ != evEscalated {
			row.Actor = n.handle(ctx, e.actor)
		}
		switch e.typ {
		case evTakenOver:
			if !all && (p.From.Actor != n.me.ID || !p.From.Human || e.actor == n.me.ID) {
				continue
			}
			row.Kind, row.Ticket = "claim_taken_over", p.Ticket
			how := "taken over"
			if p.Forced {
				how = "taken over by force"
				row.Forced = !guardNotifyForced.Off()
			}
			row.Text = fmt.Sprintf("Your claim on %s was %s by %s: %s", p.Ticket, how, n.handle(ctx, e.actor), p.Reason)
		case evBroken:
			if !all && (p.Holder.Actor != n.me.ID || e.actor == n.me.ID) {
				continue
			}
			row.Kind, row.Ticket = "claim_broken", p.Ticket
			by := n.handle(ctx, e.actor)
			if p.AsCoordinator {
				// A coordinator's break is this one row, with the chip.
				row.Coordinator, by = true, by+" (coordinator)"
			}
			row.Text = fmt.Sprintf("Your claim on %s was broken by %s: %s", p.Ticket, by, p.Reason)
		case evOverridden:
			mine, err := n.answeredByMe(ctx, s.id, p.Overridden)
			if err != nil {
				return err
			}
			if !all && (!mine || e.actor == n.me.ID) {
				continue
			}
			row.Kind = "answer_overridden"
			row.Text = fmt.Sprintf("Your answer to %s was overridden by %s", p.Key, n.handle(ctx, e.actor))
		case evEscalated:
			if parties == nil {
				if parties, err = partiesOf(ctx, n.q, n.me, s.id); err != nil {
					return err
				}
			}
			to, err := addressed(ctx, n.q, s.id, p.Key, parties)
			if err != nil {
				return err
			}
			if !all && !to {
				continue
			}
			row.Kind = "escalated"
			row.Text = fmt.Sprintf("%s escalated to you: its deadline passed", p.Key)
		case evFocus, evSentBack:
			// A person holding work under an arc the change pauses, or under
			// an arc sent back to shaping, is told once, as an agent's
			// session is in its notices (R237, R245).
			var arcs []string
			for _, arc := range slices.Sorted(maps.Keys(p.ToldPeople)) {
				if all || slices.Contains(p.ToldPeople[arc], n.me.ID) {
					arcs = append(arcs, arc)
				}
			}
			if len(arcs) == 0 || (!all && e.actor == n.me.ID) {
				continue
			}
			kind, what := "arc_paused", " paused"
			if e.typ == evSentBack {
				kind, what = "arc_sent_back", " went back to shaping"
			}
			row.Kind, row.Ticket = kind, arcs[0]
			row.Text = strings.Join(arcs, ", ") + what + ": finish this step, then hand off."
		}
		if row.Ticket == "" {
			if row.Ticket, err = firstTicket(ctx, n.q, s, e.tickets); err != nil {
				return err
			}
		}
		row.Text = cutText(row.Text)
		n.rows = append(n.rows, notifyRow{row, e.seq, s.key})
	}
	return n.coordinated(ctx, s, mark)
}

// coordinated adds a row, with the coordinator chip, for each act a
// coordinator did for people in workspace s that was owed by the person
// (design section 3), as they are told of a person's answer: those owedTo
// names, not the workspace's admins. A claim it broke is its claim_broken
// row, which carries the chip.
func (n *notifier) coordinated(ctx context.Context, s space, mark int64) error {
	acts, err := coordinatorActs(ctx, n.q, s, n.now-notifyWindow)
	if err != nil || len(acts) == 0 {
		return err
	}
	parties, err := partiesOf(ctx, n.q, n.me, s.id)
	if err != nil {
		return err
	}
	for _, a := range acts {
		if a.typ == evBroken {
			continue
		}
		owed, err := owedTo(ctx, n.q, a, s, n.me, parties)
		if err != nil {
			return err
		}
		if !owed && !guardNotifySet.Off() {
			continue
		}
		row := api.Notification{ID: s.key + ":" + strconv.FormatInt(a.seq, 10), At: a.at, New: a.seq > mark, Seq: a.seq,
			Kind: "coordinator_acted", Ticket: a.ticket, Actor: a.actor, Coordinator: true,
			Text: cutText(a.actor + " (coordinator)" + strings.TrimPrefix(a.what, a.actor))}
		n.rows = append(n.rows, notifyRow{row, a.seq, s.key})
	}
	return nil
}

// due adds the open requests the person owes that are overdue, urgent or
// due within 24 hours (C5), each new while it was raised past its
// workspace's notify marker.
func (n *notifier) due(ctx context.Context, spaces []space) error {
	if len(spaces) == 0 {
		return nil
	}
	owed, err := decision.Owed(ctx, n.q, partyOf(n.me, spaces), api.OwedDirBy, api.OwedCursor{}, notifyScan)
	if err != nil {
		return errorf("notifications: requests", err)
	}
	ids := map[string]int64{}
	for _, s := range spaces {
		ids[s.key] = s.id
	}
	for _, r := range owed {
		if r.Kind != "decision" {
			continue
		}
		overdue := r.DueAt > 0 && r.DueAt <= n.now
		var how string
		switch {
		case overdue:
			how = "is overdue"
		case r.Urgency == "urgent":
			how = "is urgent"
		case r.DueAt > 0 && r.DueAt <= n.now+notifyDueSoon:
			how = "is due within a day"
		default:
			continue
		}
		ws := ids[r.Workspace]
		mark, err := n.mark(ctx, ws)
		if err != nil {
			return err
		}
		_, num, _ := core.SplitDecisionKey(r.Object)
		var raised int64
		if err := n.q.QueryRowContext(ctx, "SELECT created_seq FROM decision WHERE workspace_id = ? AND number = ?", ws, num).Scan(&raised); err != nil {
			return errorf("notifications: "+r.Object, err)
		}
		at := r.Since
		if overdue {
			at = r.DueAt
		}
		n.rows = append(n.rows, notifyRow{seq: raised, ws: r.Workspace, Notification: api.Notification{ID: r.Object, Kind: "item_due", Ticket: r.Ticket, At: at, New: raised > mark,
			Text: cutText(fmt.Sprintf("%s %s: %s", r.Object, how, r.What))}})
	}
	return nil
}

// mark is the person's notify marker in workspace ws, 0 when unset.
func (n *notifier) mark(ctx context.Context, ws int64) (int64, error) {
	if seq, ok := n.marks[ws]; ok {
		return seq, nil
	}
	var seq int64
	err := n.q.QueryRowContext(ctx, `SELECT COALESCE(seq, 0) FROM read_marker WHERE actor_id = ? AND workspace_id = ? AND scope = ? AND object = ''`,
		n.me.ID, ws, scopeNotify).Scan(&seq)
	if err != nil && !store.IsNoRows(err) {
		return 0, errorf("notify marker", err)
	}
	if n.marks == nil {
		n.marks = map[int64]int64{}
	}
	n.marks[ws] = seq
	return seq, nil
}

// The failed sign-ins that make a sign_in_failed row: five in an hour from
// addresses new to the account (3.md; R21, ruling 9).
const (
	signinBurst = 5
	signinHour  = 3600 * 1000
)

// signins adds a sign_in_failed row for each burst of failed sign-ins to
// the person's account from addresses new to it in the last 30 days, read
// from the security-event rows me.signins lists (R207, B3-G7). Oldest
// first, a failure joins a window of the failures within the hour before
// it; a burst opens at the window's first failure once the window counts
// five, holds every failure while the windows do, and is one row at its
// last failure. The next burst counts only failures after it.
func (n *notifier) signins(ctx context.Context) error {
	if n.me.Kind != core.KindHuman || guardSigninNotice.Off() {
		return nil
	}
	all, err := secevent.RefusedSignins(ctx, n.q, n.me.ID, n.now-notifyWindow)
	if err != nil {
		return errorf("failed sign-ins", err)
	}
	var fails []secevent.Refused
	for _, f := range all {
		if f.New {
			fails = append(fails, f)
		}
	}
	var markAt int64
	var markID string
	err = n.q.QueryRowContext(ctx, `SELECT COALESCE(check_at, 0), COALESCE(check_id, '') FROM read_marker
		WHERE actor_id = ? AND workspace_id = 0 AND scope = ? AND object = ''`, n.me.ID, scopeNotify).Scan(&markAt, &markID)
	if err != nil && !store.IsNoRows(err) {
		return errorf("notify marker", err)
	}
	burst := func(first, last int) {
		count, addrs := 0, map[string]bool{}
		for _, f := range fails[first : last+1] {
			count += f.Count
			addrs[f.Address] = true
		}
		from, to := fails[first], fails[last]
		where := "an address"
		if len(addrs) > 1 {
			where = "addresses"
		}
		span := clockTime(from.Minute)
		if end := clockTime(to.At); end != span {
			span += " to " + end
		} else {
			span = "at " + span
		}
		id := "signin:" + from.ID
		n.rows = append(n.rows, notifyRow{Notification: api.Notification{ID: id, Kind: "sign_in_failed", At: to.At,
			New:  to.At > markAt || to.At == markAt && id > markID,
			Text: cutText(fmt.Sprintf("%d failed sign-ins to your account, from %s new to you, %s", count, where, span))}})
	}
	lo, open, last, total := 0, -1, -1, 0
	for i, f := range fails {
		total += f.Count
		for f.Minute-fails[lo].Minute >= signinHour {
			total -= fails[lo].Count
			lo++
		}
		if total >= signinBurst {
			if open < 0 {
				open = lo
			}
			last = i
			continue
		}
		if open >= 0 {
			burst(open, last)
			open = -1
			for ; lo <= last; lo++ {
				total -= fails[lo].Count
			}
		}
	}
	if open >= 0 {
		burst(open, last)
	}
	return nil
}

// lapses adds a row for each live agent session the person is responsible
// for that the session sweep found had stopped listening (identity's
// ListenLapse), one for its latest lapse, within the window: its time is
// when the person was told, and it is new past the notify marker with no
// workspace, as a sign-in row is.
func (n *notifier) lapses(ctx context.Context) error {
	if n.me.Kind != core.KindHuman || guardLapseNotice.Off() {
		return nil
	}
	rows, err := n.q.QueryContext(ctx, `SELECT s.id, a.handle, COALESCE(c.host_label, ''), ss.listened_at, ss.lapse_told_at
		FROM session s JOIN session_seen ss ON ss.session_id = s.id JOIN actor a ON a.id = s.actor_id
		LEFT JOIN connection c ON c.id = s.connection_id
		WHERE s.responsible_human = ? AND s.ended_at IS NULL AND ss.lapse_told_at > ss.listened_at AND ss.lapse_told_at > ?`, n.me.ID, n.now-notifyWindow)
	if err != nil {
		return errorf("listening lapses", err)
	}
	defer rows.Close()
	var found []notifyRow
	for rows.Next() {
		var id, handle, host string
		var listened, told int64
		if err := rows.Scan(&id, &handle, &host, &listened, &told); err != nil {
			return errorf("listening lapses", err)
		}
		on := ""
		if host != "" {
			on = " on " + host
		}
		found = append(found, notifyRow{Notification: api.Notification{ID: "lapse:" + id, Kind: "agent_not_listening", At: told, Actor: handle,
			Text: cutText(fmt.Sprintf("%s's session%s has not listened for Baton's events since %s: start baton wait again", handle, on, clockTime(listened)))}})
	}
	if err := rows.Err(); err != nil {
		return errorf("listening lapses", err)
	}
	return n.global(ctx, found)
}

// pickups adds a row for each item an agent the person is responsible for
// did not pick up in time (R481), within the window: sent to the person
// (pickup_passed) or only told (pickup_told). It is new past the notify
// marker with no workspace, as a lapse row is.
func (n *notifier) pickups(ctx context.Context) error {
	if n.me.Kind != core.KindHuman || guardPickupNotice.Off() {
		return nil
	}
	rows, err := n.q.QueryContext(ctx, `SELECT p.id, p.item_kind, a.handle, COALESCE(w.key || '-' || CAST(t.number AS TEXT), ''),
		COALESCE(w.key || '-D' || CAST(d.number AS TEXT), ''), p.clock_from, p.passed_at, p.told_at
		FROM pickup p JOIN actor a ON a.id = p.agent_id JOIN workspace w ON w.id = p.workspace_id
		LEFT JOIN ticket t ON t.workspace_id = p.workspace_id AND t.id = p.ticket_id
		LEFT JOIN decision d ON p.item_kind = 'decision' AND d.workspace_id = p.workspace_id AND d.id = p.object_id
		WHERE p.person_id = ? AND (p.passed_at > ? OR p.told_at > ?)
		AND EXISTS (SELECT 1 FROM membership m WHERE m.workspace_id = p.workspace_id AND m.actor_id = p.person_id)`, n.me.ID, n.now-notifyWindow, n.now-notifyWindow)
	if err != nil {
		return errorf("pick-ups", err)
	}
	defer rows.Close()
	var found []notifyRow
	for rows.Next() {
		var id, kind, handle, ticket, decision string
		var from, passed, told int64
		if err := rows.Scan(&id, &kind, &handle, &ticket, &decision, &from, &passed, &told); err != nil {
			return errorf("pick-ups", err)
		}
		r := notifyRow{Notification: api.Notification{ID: "pickup:" + id, Kind: "pickup_told", At: told, Actor: handle, Ticket: ticket}}
		if passed > 0 {
			r.Kind, r.At = "pickup_passed", passed
		}
		r.Text = cutText(pickupText(kind, handle, ticket, decision, (r.At-from)/60000, passed > 0))
		found = append(found, r)
	}
	if err := rows.Err(); err != nil {
		return errorf("pick-ups", err)
	}
	return n.global(ctx, found)
}

// pickupText is a pick-up row's words for an item of kind addressed to
// agent, on ticket or the decision with key decision, not picked up in
// mins minutes: sent to the person too (passed) or only told.
func pickupText(kind, agent, ticket, decision string, mins int64, passed bool) string {
	switch kind {
	case api.PickupAssigned:
		if passed {
			return fmt.Sprintf("%s has not picked up %s, assigned to it, in %d minutes: it is reassigned to you", agent, ticket, mins)
		}
		return fmt.Sprintf("%s has not picked up %s, assigned to it, in %d minutes; it is still assigned to %s", agent, ticket, mins, agent)
	case api.PickupDecision:
		return fmt.Sprintf("%s has not picked up the decision %s in %d minutes; it still waits on %s", agent, decision, mins, agent)
	}
	if passed {
		return fmt.Sprintf("%s has not picked up the question on %s in %d minutes: it is in your Answer list too, and the first answer settles it", agent, ticket, mins)
	}
	return fmt.Sprintf("%s has not picked up the question on %s in %d minutes; it still waits on %s", agent, ticket, mins, agent)
}

// global adds rows with no workspace, each new past the notify marker
// with no workspace.
func (n *notifier) global(ctx context.Context, found []notifyRow) error {
	if len(found) == 0 {
		return nil
	}
	var markAt int64
	var markID string
	err := n.q.QueryRowContext(ctx, `SELECT COALESCE(check_at, 0), COALESCE(check_id, '') FROM read_marker
		WHERE actor_id = ? AND workspace_id = 0 AND scope = ? AND object = ''`, n.me.ID, scopeNotify).Scan(&markAt, &markID)
	if err != nil && !store.IsNoRows(err) {
		return errorf("notify marker", err)
	}
	for _, r := range found {
		r.New = r.At > markAt || r.At == markAt && r.ID > markID
		n.rows = append(n.rows, r)
	}
	return nil
}

// clockTime is a time in milliseconds as hours and minutes, UTC.
func clockTime(ms int64) string { return time.UnixMilli(ms).UTC().Format("15:04") }

// handle is an actor's handle, or its id when it has none.
func (n *notifier) handle(ctx context.Context, id string) string {
	if h, ok := n.handles[id]; ok {
		return h
	}
	h := id
	if err := n.q.QueryRowContext(ctx, "SELECT handle FROM actor WHERE id = ?", id).Scan(&h); err != nil {
		h = id
	}
	n.handles[id] = h
	return h
}

// answeredByMe says whether any of the answers ids was the person's.
func (n *notifier) answeredByMe(ctx context.Context, ws int64, ids []string) (bool, error) {
	for _, id := range ids {
		var by string
		err := n.q.QueryRowContext(ctx, "SELECT answered_by FROM decision_answer WHERE workspace_id = ? AND id = ?", ws, id).Scan(&by)
		switch {
		case store.IsNoRows(err):
		case err != nil:
			return false, errorf("notifications: answer", err)
		case by == n.me.ID:
			return true, nil
		}
	}
	return false, nil
}

// partiesOf is the person as a request's addressee in workspace ws: their
// handle, role:<label> for each role held there, and any_human above
// viewer.
func partiesOf(ctx context.Context, q store.Queryer, a *core.Actor, ws int64) ([]string, error) {
	parties := []string{a.Handle}
	var access, labels string
	err := q.QueryRowContext(ctx, "SELECT access, role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, a.ID).Scan(&access, &labels)
	switch {
	case store.IsNoRows(err):
		return parties, nil
	case err != nil:
		return nil, errorf("notifications: membership", err)
	}
	var roles []string
	if labels != "" {
		if err := json.Unmarshal([]byte(labels), &roles); err != nil {
			return nil, errorf("notifications: role_labels", err)
		}
	}
	for _, r := range roles {
		parties = append(parties, core.AudienceRole+r)
	}
	if a.Kind == core.KindHuman && access != "viewer" {
		parties = append(parties, core.AudienceAnyHuman)
	}
	return parties, nil
}

// addressed says whether request key of workspace ws is addressed or
// delegated to any of parties now. Its raiser hears of the escalation in the
// feed, not here.
func addressed(ctx context.Context, q store.Queryer, ws int64, key string, parties []string) (bool, error) {
	_, num, _ := core.SplitDecisionKey(key)
	var to, list string
	var del sql.NullString
	err := q.QueryRowContext(ctx, "SELECT addressee, addressees, delegated_to FROM decision WHERE workspace_id = ? AND number = ?", ws, num).
		Scan(&to, &list, &del)
	if store.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, errorf("notifications: "+key, err)
	}
	// Everyone it asks (R406), or its addressee alone.
	var all []string
	if err := json.Unmarshal([]byte(list), &all); err != nil {
		return false, errorf("notifications: "+key+": addressees", err)
	}
	all = append(all, to)
	for _, p := range parties {
		if slices.Contains(all, p) || del.Valid && p == del.String {
			return true, nil
		}
	}
	return false, nil
}

// firstTicket is the key of the first ticket an event names, or "".
func firstTicket(ctx context.Context, q store.Queryer, s space, ticketIDs string) (string, error) {
	var ids []string
	if err := json.Unmarshal([]byte(ticketIDs), &ids); err != nil || len(ids) == 0 {
		return "", nil
	}
	var num int64
	err := q.QueryRowContext(ctx, "SELECT number FROM ticket WHERE workspace_id = ? AND id = ?", s.id, ids[0]).Scan(&num)
	if store.IsNoRows(err) {
		return "", nil
	}
	if err != nil {
		return "", errorf("notifications: ticket", err)
	}
	return s.key + "-" + strconv.FormatInt(num, 10), nil
}

// cutText cuts a row's text to NotifyText characters, marking the cut.
func cutText(s string) string {
	if utf8.RuneCountInString(s) <= NotifyText {
		return s
	}
	r := []rune(s)
	return string(r[:NotifyText-1]) + "…"
}
