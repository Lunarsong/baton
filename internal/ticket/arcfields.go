package ticket

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The fields the server defines beside the config's (R238): an arc's
// no_gos, a list of lines, and a child's from_item, the plan item of its
// arc it is made from. Each rides the ticket's fields; the config may not
// define either name (R239).
const (
	FieldNoGos    = workflow.FieldNoGos
	FieldFromItem = workflow.FieldFromItem
	// NoGosMax is how many lines an arc's no_gos holds, and NoGoBytes
	// each line's limit in bytes.
	NoGosMax  = 10
	NoGoBytes = 120
)

var itemIDPattern = regexp.MustCompile(`^i_[0-9A-HJKMNP-TV-Z]{26}$`)

// builtinField reports whether name is one of the server's fields.
func builtinField(name string) bool {
	return name == FieldNoGos || name == FieldFromItem || name == FieldPictures
}

// checkBuiltin checks one of the server's fields on a ticket of type typ:
// no_gos on an arc alone, at most NoGosMax lines of at most NoGoBytes
// each; from_item at creation alone, an item's id. Whether the item is
// one of the child's arc's is fromItemCheck's, which reads. A nil value
// clears no_gos.
func checkBuiltin(cfg *workflow.Config, typ, name string, v any, creating bool) *problem.Problem {
	field := "fields." + name
	switch name {
	case FieldNoGos:
		if typ != cfg.ArcType() {
			p := problem.InvalidReference(fmt.Sprintf("fields.no_gos is an arc's: this ticket is a %s.", typ),
				"Write the no-gos on the arc the ticket sits in.")
			p.Field = field
			return p
		}
		if v == nil {
			return nil
		}
		lines, ok := v.([]any)
		if !ok {
			return problem.Validation(field, "fields.no_gos is a list of lines.")
		}
		if len(lines) > NoGosMax {
			return problem.Validation(field, fmt.Sprintf("fields.no_gos has %d lines; at most %d.", len(lines), NoGosMax))
		}
		for i, l := range lines {
			s, ok := l.(string)
			switch {
			case !ok:
				return problem.Validation(field, fmt.Sprintf("fields.no_gos line %d is not text.", i+1))
			case strings.TrimSpace(s) == "" || strings.ContainsAny(s, "\r\n"):
				return problem.Validation(field, fmt.Sprintf("fields.no_gos line %d is empty or holds a line break.", i+1))
			case len(s) > NoGoBytes:
				return problem.Validation(field, fmt.Sprintf("fields.no_gos line %d has %d bytes; at most %d.", i+1, len(s), NoGoBytes))
			}
		}
	case FieldPictures:
		if typ != cfg.ArcType() {
			p := problem.InvalidReference(fmt.Sprintf("fields.pictures is an arc's: this ticket is a %s.", typ),
				"Show the pictures on the arc the ticket sits in, or in the ticket's own text.")
			p.Field = field
			return p
		}
		if creating {
			return problem.Validation(field, "fields.pictures is set once the arc exists: attach the pictures to it, then name them.")
		}
		return checkPictures(v)
	case FieldFromItem:
		// ticket.update moves the ticket onto another step, or clears its
		// step with null (BAT-183); fromItemMove checks the step.
		if v == nil && !creating {
			return nil
		}
		if s, ok := v.(string); !ok || !itemIDPattern.MatchString(s) {
			return problem.Validation(field, "fields.from_item is an item's id, i_ and 26 characters.")
		}
	}
	return nil
}

// fromItemOnMove refuses fields.from_item carried by a move or a proposed
// move of key: ticket.update alone moves a ticket onto another step, where
// the step is checked (BAT-183).
func fromItemOnMove(key string, fields map[string]any) *problem.Problem {
	if _, ok := fields[FieldFromItem]; !ok {
		return nil
	}
	p := problem.Validation("fields."+FieldFromItem, "A ticket's step changes with ticket.update, not with a move.")
	p.Fix = fmt.Sprintf("Send the move without fields.from_item, and move the ticket onto another step with ticket.update (PATCH /v1/tickets/%s).", key)
	return p
}

// nearestArc is the id of the nearest arc at or above the ticket parent
// names by id, "" for none.
func nearestArc(c *core.Cmd, cfg *workflow.Config, parent string) (string, error) {
	next := parent
	for steps := 0; next != "" && steps < maxArcWalk; steps++ {
		var typ string
		var up *string
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT type, parent_id FROM ticket WHERE workspace_id = ? AND id = ?", c.WS, next).
			Scan(&typ, &up); err != nil {
			return "", err
		}
		if typ == cfg.ArcType() {
			return next, nil
		}
		next = ""
		if up != nil {
			next = *up
		}
	}
	return "", nil
}

// fromItemCheck refuses a from_item naming no item of the new ticket's
// arc (R238): the item's ticket must be the nearest arc above the ticket,
// its parent or one above it. The arc must be open (arcClosed), and the
// step open: a done or dropped step is reopened first (R408).
func fromItemCheck(c *core.Cmd, cfg *workflow.Config, parent *Ref, id string) (*problem.Problem, error) {
	if !itemIDPattern.MatchString(id) {
		return nil, nil
	}
	refuse := func(why string) *problem.Problem {
		p := problem.InvalidReference(why, "Name an item of the plan of the arc the ticket is made under, or leave from_item out.")
		p.Field = "fields." + FieldFromItem
		return p
	}
	arc := ""
	if parent != nil {
		var err error
		if arc, err = nearestArc(c, cfg, parent.ID); err != nil {
			return nil, err
		}
	}
	if arc == "" {
		return refuse("fields.from_item names a plan item, and the ticket has no arc above it."), nil
	}
	var owner, state string
	err := c.Q.QueryRowContext(c.Ctx, "SELECT ticket_id, state FROM item WHERE workspace_id = ? AND id = ?", c.WS, id).Scan(&owner, &state)
	if store.IsNoRows(err) || (err == nil && owner != arc && !guardFromItemArc.Off()) {
		return refuse(fmt.Sprintf("%s is no item of the arc %s.", id, keyOfID(c, arc))), nil
	}
	if err != nil {
		return nil, err
	}
	if p, err := arcClosed(c, cfg, arc); p != nil || err != nil {
		return p, err
	}
	if state != "open" && !guardFromItemOpen.Off() {
		arcKey := keyOfID(c, arc)
		p := problem.InvalidReference(fmt.Sprintf("%s, a step of %s, is %s: a ticket is made from an open step.", id, arcKey, state),
			fmt.Sprintf("Reopen the step first: item.update (PATCH /v1/tickets/%s/items/%s) with state open. Or name an open step of %s.", arcKey, id, arcKey))
		p.Field = "fields." + FieldFromItem
		return p, nil
	}
	return nil, nil
}

// closedCategory says a state's category, read from the ticket's own
// workflow, is done or closed: an arc there takes no new ticket on its
// steps, from ticket.create, ticket.update or item.make_tickets (R408).
func closedCategory(cat string) bool {
	return cat == workflow.CategoryDone || cat == workflow.CategoryClosed
}

// arcClosed refuses a ticket made from, or moved onto, a step of an arc
// in a done or closed state, 422 ticket_closed, as item.add refuses a
// step added to it (R408).
func arcClosed(c *core.Cmd, cfg *workflow.Config, arc string) (*problem.Problem, error) {
	if guardFromItemArcClosed.Off() {
		return nil, nil
	}
	var typ, state string
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT type, state FROM ticket WHERE workspace_id = ? AND id = ?", c.WS, arc).Scan(&typ, &state); err != nil {
		return nil, err
	}
	s, ok := cfg.ForType(typ).StateByName(state)
	if !ok || !closedCategory(s.Category) {
		return nil, nil
	}
	p := problem.TicketClosed(fmt.Sprintf("%s is %s, a %s state: a closed arc's steps take no new ticket.", keyOfID(c, arc), cmp.Or(s.Label, state), s.Category))
	p.Field = "fields." + FieldFromItem
	return p, nil
}

// openStepsNamed is how many of an arc's open steps a refusal names.
const openStepsNamed = 5

// fromItemMove refuses ticket.update moving tk onto anything but an open
// step of its arc, the nearest above it (BAT-183): a step of another
// arc, one done or dropped, an id no plan has, or any step when no arc
// is above it. The refusal names the arc's open steps, so a plan
// rewritten moves its tickets onto its new steps.
func fromItemMove(c *core.Cmd, cfg *workflow.Config, tk *row, id string) (*problem.Problem, error) {
	if !itemIDPattern.MatchString(id) {
		return nil, nil
	}
	key := tk.key(c.WSKey)
	arc, err := nearestArc(c, cfg, tk.ParentID)
	if err != nil {
		return nil, err
	}
	if arc == "" {
		p := problem.InvalidReference(fmt.Sprintf("%s has no arc above it, so fields.from_item names no step for it.", key),
			"Leave from_item out, or send null to clear it.")
		p.Field = "fields." + FieldFromItem
		return p, nil
	}
	if p, err := arcClosed(c, cfg, arc); p != nil || err != nil {
		return p, err
	}
	arcKey := keyOfID(c, arc)
	var owner, state string
	err = c.Q.QueryRowContext(c.Ctx, "SELECT ticket_id, state FROM item WHERE workspace_id = ? AND id = ?", c.WS, id).Scan(&owner, &state)
	var why string
	switch {
	case store.IsNoRows(err):
		why = fmt.Sprintf("%s is no step of any plan here.", id)
	case err != nil:
		return nil, err
	case owner != arc && !guardFromItemArc.Off():
		why = fmt.Sprintf("%s is a step of %s, not of %s, the arc %s is in.", id, keyOfID(c, owner), arcKey, key)
	case state != "open":
		why = fmt.Sprintf("%s, a step of %s, is %s: a ticket moves onto an open step.", id, keyOfID(c, owner), state)
	default:
		return nil, nil
	}
	fix, err := openStepsFix(c, arc, arcKey)
	if err != nil {
		return nil, err
	}
	if owner == arc && state != "open" {
		fix += " Or reopen the step first: item.update with state open."
	}
	p := problem.InvalidReference(why, fix)
	p.Field = "fields." + FieldFromItem
	return p, nil
}

// openStepsFix is a refused move's fix: the arc's open steps by their
// order, openStepsNamed of them and a count, and how to list them.
func openStepsFix(c *core.Cmd, arc, arcKey string) (string, error) {
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT id FROM item WHERE workspace_id = ? AND ticket_id = ? AND state = 'open' ORDER BY "+stepOrder, c.WS, arc)
	if err != nil {
		return "", err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return "", err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return fmt.Sprintf("%s has no open step: add one with item.add, or send null to clear from_item.", arcKey), nil
	}
	more := ""
	if len(ids) > openStepsNamed {
		more = fmt.Sprintf(" and %d more", len(ids)-openStepsNamed)
		ids = ids[:openStepsNamed]
	}
	return fmt.Sprintf("Name an open step of %s: %s%s; item.list (GET /v1/tickets/%s/items) lists them with their text. Or send null to clear from_item.",
		arcKey, strings.Join(ids, ", "), more, arcKey), nil
}

// stepLease is ticket.update's lease on tk's fields when tk's own lease
// refused the write (R405). A write of fields.from_item alone moves tk
// between its arc's steps, which is planning, not the holder's work:
// whoever may edit the plan's steps may, agents included: the step it
// moves onto by item.update's own rule (OwnsItem: its owner, a holder of
// its role, or the arc's holder for ticket:holder), or the arc's lease,
// the arc being the nearest above tk. Clearing the step with null has
// only the arc's lease. Any other field keeps the refusal. When the arc
// refuses too, the refusal is the arc's, saying who moves a held ticket.
func stepLease(c *core.Cmd, cfg *workflow.Config, tk *row, fields map[string]any, refused error) error {
	if _, ok := fields[FieldFromItem]; !ok || len(fields) != 1 || guardStepLease.Off() {
		return refused
	}
	arc, err := nearestArc(c, cfg, tk.ParentID)
	if err != nil {
		return err
	}
	if arc == "" {
		return refused
	}
	if to, ok := fields[FieldFromItem].(string); ok && !guardStepOwner.Off() {
		if mine, err := ownsStep(c, arc, to); err != nil || mine {
			return err
		}
	}
	ref, err := LoadRef(c, keyOfID(c, arc))
	if err != nil {
		return err
	}
	err = requireRef(c, ref, WriteFields)
	p := problem.As(err)
	if p == nil {
		return err
	}
	key := tk.key(c.WSKey)
	p.Detail = fmt.Sprintf("Moving %s between the steps of %s needs %s's claim, a write of %s, or the step it moves onto as its owner, and this session has none of them. %s",
		key, ref.Key, key, ref.Key, p.Detail)
	p.Fix = fmt.Sprintf("A ticket's step is moved by whoever may edit the steps of %s: an agent with %s's claim (while it is held or in an active state), or onto a step whose owner it is or whose role it holds; by its holder; or by a person. Claim %s, or leave the move to one of them.",
		ref.Key, ref.Key, ref.Key)
	return p
}

// ownsStep reports whether the command's actor owns step id of arc as
// item.update judges it (OwnsItem); false when arc has no such step.
func ownsStep(c *core.Cmd, arc, id string) (bool, error) {
	var owner string
	err := c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(owner, '') FROM item WHERE workspace_id = ? AND ticket_id = ? AND id = ?", c.WS, arc, id).Scan(&owner)
	if store.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return OwnsItem(c, owner, arc)
}

// keyOfID is a ticket's key by its id, for a refusal's words; the id
// itself when the read fails.
func keyOfID(c *core.Cmd, id string) string {
	keys, err := Keys(c.Ctx, c.Q, c.WS, []string{id})
	if err != nil || keys[id] == "" {
		return id
	}
	return keys[id]
}

// MadeFromTicket is a ticket whose fields.from_item names a step: its key
// and whether its state is open, neither done nor closed.
type MadeFromTicket struct {
	Key  string
	Open bool
}

// MadeFrom lists the tickets whose fields.from_item names the step id of
// ref, an arc, by number; none when ref is no arc (BAT-183). The text
// match only narrows the read: each ticket's from_item is compared whole.
func MadeFrom(c *core.Cmd, ref *Ref, id string) ([]MadeFromTicket, error) {
	sp, err := loadSpace(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	if ref.Type != sp.forType("").ArcType() {
		return nil, nil
	}
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT number, type, state, fields FROM ticket WHERE workspace_id = ? AND fields LIKE ? ORDER BY number",
		c.WS, "%"+id+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MadeFromTicket
	for rows.Next() {
		var number int64
		var typ, state, fields string
		if err := rows.Scan(&number, &typ, &state, &fields); err != nil {
			return nil, err
		}
		var f map[string]any
		if json.Unmarshal([]byte(fields), &f) != nil || f[FieldFromItem] != id {
			continue
		}
		st, ok := sp.forType(typ).StateByName(state)
		out = append(out, MadeFromTicket{Key: c.WSKey + "-" + strconv.FormatInt(number, 10),
			Open: !ok || (st.Category != workflow.CategoryDone && st.Category != workflow.CategoryClosed)})
	}
	return out, rows.Err()
}

// StepTickets is, for each step id of ref, an arc, the keys of the
// tickets whose fields.from_item names it, in number order, read in one
// query; none when ref is no arc (R405). As in MadeFrom, the text match
// only narrows the read.
func StepTickets(ctx context.Context, q store.Queryer, ws int64, wsKey string, ref *Ref, ids []string) (map[string][]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	if ref.Type != sp.forType("").ArcType() {
		return nil, nil
	}
	want := map[string]bool{}
	var likes []string
	args := []any{ws}
	for _, id := range ids {
		if !want[id] {
			want[id] = true
			likes = append(likes, "fields LIKE ?")
			args = append(args, "%"+id+"%")
		}
	}
	rows, err := q.QueryContext(ctx, "SELECT number, fields FROM ticket WHERE workspace_id = ? AND ("+strings.Join(likes, " OR ")+") ORDER BY number", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var number int64
		var fields string
		if err := rows.Scan(&number, &fields); err != nil {
			return nil, err
		}
		var f map[string]any
		if json.Unmarshal([]byte(fields), &f) != nil {
			continue
		}
		if id, _ := f[FieldFromItem].(string); want[id] {
			out[id] = append(out[id], wsKey+"-"+strconv.FormatInt(number, 10))
		}
	}
	return out, rows.Err()
}
