package ticket

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/workflow"
)

func updateHandler() core.Write[api.TicketUpdateIn, target, api.TicketUpdateOut] {
	return core.Write[api.TicketUpdateIn, target, api.TicketUpdateOut]{
		Load: func(c *core.Cmd, in *api.TicketUpdateIn) (*target, error) {
			t, err := loadTarget(c, in.Key)
			if err != nil {
				return nil, err
			}
			if in.Body.Assignees != nil {
				if err := lookupAssignees(c, t, *in.Body.Assignees); err != nil {
					return nil, err
				}
			}
			diffUpdate(t, &in.Body)
			if err := diffSignals(c, t, in.Body.Signals); err != nil {
				return nil, err
			}
			if t.refProbs, err = checkRefs(c, &t.sp.Config, t.tk.ID, in.Body.Fields); err != nil {
				return nil, err
			}
			own, err := picturesOwn(c, t.tk.ID, in.Body.Fields)
			if err != nil {
				return nil, err
			}
			t.refProbs = append(t.refProbs, own...)
			// A ticket moves onto another open step of its arc (BAT-183):
			// checked when the step changes.
			if fs, ok := t.set["fields"].(map[string]any); ok {
				if id, ok := fs[FieldFromItem].(string); ok {
					p, err := fromItemMove(c, &t.sp.Config, t.tk, id)
					if err != nil {
						return nil, err
					}
					if p != nil {
						t.refProbs = append(t.refProbs, p)
					}
				}
			}
			return t, nil
		},
		// Stage 7: a human-only attribute (priority after creation in
		// Basic) or field (writable_by: human) that the update changes
		// needs a web session (appendix E4).
		Authorize: func(c *core.Cmd, in *api.TicketUpdateIn, t *target) error {
			if err := picturesEdit(c, &t.sp.Config, t.tk, in.Body.Fields); err != nil {
				return err
			}
			if guardFloorField.Off() {
				return nil
			}
			key := t.tk.key(c.WSKey)
			for _, attr := range []string{"title", "type", "priority", "labels", "assignees"} {
				if _, changed := t.set[attr]; changed && humanOnlyAttr(&t.sp.Config, attr) {
					return c.RequireHuman(fmt.Sprintf("Changing the %s of %s", attr, key))
				}
			}
			if fs, ok := t.set["fields"].(map[string]any); ok {
				for _, name := range sortedKeys(fs) {
					if humanOnlyField(&t.sp.Config, name) {
						return c.RequireHuman(fmt.Sprintf("Changing fields.%s of %s", name, key))
					}
				}
			}
			return nil
		},
		Version: func(c *core.Cmd, in *api.TicketUpdateIn, t *target) error {
			if fs, ok := t.set["fields"].(map[string]any); ok {
				if err := lease(c, t.tk, t.sp, WriteFields); err != nil {
					// A move between its arc's steps is the arc's (R405).
					if err := stepLease(c, &t.sp.Config, t.tk, fs, err); err != nil {
						return err
					}
				}
			}
			if err := checkVersion(c, in.Body.ExpectedVersion, t.tk); err != nil {
				return err
			}
			return checkTicketRedacted(c, in.Body.OverRedacted, t)
		},
		Rules: func(c *core.Cmd, in *api.TicketUpdateIn, t *target, v *core.Violations) {
			r := rules{ws: c.WSKey}
			updateRules(c, in, t, &r)
			r.report(v)
		},
		Apply: func(c *core.Cmd, in *api.TicketUpdateIn, t *target) (*api.TicketUpdateOut, error) {
			r := t.tk
			key := r.key(c.WSKey)
			if len(t.set) == 0 {
				// Nothing changes: no event, and the version stays.
				return &api.TicketUpdateOut{Ticket: api.TicketRef{Key: key, Version: r.Version}, EventSeq: r.UpdatedSeq}, nil
			}
			next := r.Version + 1
			// Addressed to its assignees, those it assigns included (A9).
			var aud []string
			pl := updatedPayload{Key: key, Set: t.set, Was: t.was}
			if t.assigneesSet {
				aud = assigneeAudience(t.assignees)
				// A change of assignees clears assign auto's record
				// (BAT-225), naming the pick it replaced.
				var err error
				if pl.AutoReplaced, err = clearAuto(c, r.ID); err != nil {
					return nil, err
				}
			}
			seq, err := c.Emit(core.EventIn{Type: EventUpdated, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: next,
				TicketIDs: []string{r.ID}, Payload: pl, Audience: aud})
			if err != nil {
				return nil, err
			}
			title, typ, priority := r.Title, r.Type, r.Priority
			if s, ok := t.set["title"].(string); ok {
				title = s
			}
			if s, ok := t.set["type"].(string); ok {
				typ = s
			}
			if s, ok := t.set["priority"].(string); ok {
				priority = s
			}
			fields, err := canon.Marshal(t.fields)
			if err != nil {
				return nil, fmt.Errorf("ticket fields: %w", err)
			}
			res, err := c.Q.ExecContext(c.Ctx, `UPDATE ticket SET title = ?, type = ?, priority = ?, fields = ?, updated_seq = ?,
				version = ?, updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND version = ?`,
				title, typ, priority, string(fields), seq, next, c.Now, c.Actor.ID, c.WS, r.ID, r.Version)
			if err := oneRow(res, err, key); err != nil {
				return nil, err
			}
			if _, ok := t.set["signals"]; ok {
				col, err := signalsColumn(in.Body.Signals)
				if err != nil {
					return nil, err
				}
				if _, err := c.Q.ExecContext(c.Ctx, "UPDATE ticket SET signals = ? WHERE workspace_id = ? AND id = ?", col, c.WS, r.ID); err != nil {
					return nil, err
				}
			}
			if fs, ok := t.set["fields"].(map[string]any); ok {
				if _, ok := fs[FieldPictures]; ok {
					if err := resolvePictures(c, r.ID, r.Fields[FieldPictures], t.fields[FieldPictures]); err != nil {
						return nil, err
					}
				}
			}
			if t.labelsSet {
				if err := writeLabels(c, r.ID, r.Labels, t.labels); err != nil {
					return nil, err
				}
			}
			if t.assigneesSet {
				if err := writeAssignees(c, r.ID, r.Assignees, t.assignees); err != nil {
					return nil, err
				}
				// Someone assigned: assign auto's request is answered
				// (BAT-225).
				if err := closeRequest(c, &Ref{ID: r.ID, Key: key, WS: c.WS}, t.assignees); err != nil {
					return nil, err
				}
			}
			// A title that names an issue in another tracker (R408).
			named := TitleWarnings("title", in.Body.Title)
			if err := AgentRefused(c, named); err != nil {
				return nil, err
			}
			if err := AgentWarned(c, named, "ticket", r.ID, r.ID); err != nil {
				return nil, err
			}
			// Its derived rows, after the Emit and the writes they read
			// (R429).
			if err := CopyText(c, TextTicket, r.ID, ""); err != nil {
				return nil, err
			}
			if err := Index(c, r.ID); err != nil {
				return nil, err
			}
			return &api.TicketUpdateOut{Ticket: api.TicketRef{Key: key, Version: next}, Warnings: named, EventSeq: seq}, nil
		},
	}
}

// updateRules reports what stage 10 finds broken in an update: nothing to
// change; a type, priority or label the config does not declare; an
// assignee who is not a member; a field the config does not define or whose
// value does not fit; and a field the ticket's state requires that the
// update would empty.
func updateRules(c *core.Cmd, in *api.TicketUpdateIn, t *target, r *rules) {
	b, cfg := &in.Body, &t.sp.Config
	if b.Title == "" && b.Type == "" && b.Priority == "" && b.Labels == nil && b.Assignees == nil && len(b.Fields) == 0 && b.Signals == nil {
		r.add(problem.Validation("body", "The update names nothing to change: send title, type, priority, labels, assignees, fields or signals."))
		return
	}
	if _, ok := t.set["type"]; ok {
		r.add(checkType(cfg, t.tk.Type, b.Type), checkArcType(cfg, t.tk.Type, b.Type))
	} else if b.Type != "" && b.Type == cfg.DesignType() {
		// A document sent its own type, which diffUpdate dropped as
		// unchanged, is refused too: the check keys on the type sent (R331).
		r.add(checkType(cfg, t.tk.Type, b.Type))
	}
	if _, ok := t.set["priority"]; ok {
		r.add(checkPriority(cfg, b.Priority))
	}
	if t.labelsSet {
		r.add(checkLabels(t.sp, t.labels)...)
	}
	if t.assigneesSet {
		var probs []*problem.Problem
		t.assignees, probs = checkAssignees(t, *b.Assignees)
		r.add(probs...)
		if len(probs) == 0 {
			t.set["assignees"] = nonNilAssignees(t.assignees)
		}
	}
	r.add(checkFields(cfg, t.tk.Type, false, b.Fields)...)
	r.add(t.refProbs...)
	r.add(checkImmutable(t.tpl, t.tk.Fields, b.Fields)...)
	// Required fields stay filled: the update may not empty a field the
	// ticket's current state requires.
	if guardFieldsStayFilled.Off() {
		return
	}
	state, ok := cfg.StateByName(t.tk.State)
	if !ok {
		return
	}
	var emptied []missing
	for _, m := range missingFields(cfg, state.RequiredFields, t.fields) {
		if _, named := b.Fields[m.name]; named {
			emptied = append(emptied, m)
		}
	}
	plain := missingViolations(emptied)
	// A state's sets stay met as well (R208): the update may not empty the
	// field that leaves the ticket filling none of them.
	var oneOf []problem.Violation
	if !guardStayFilledOneOf.Off() {
		oneOf = setViolations(cfg, state, t.fields, func(name string) bool {
			_, named := b.Fields[name]
			return !named || contains(state.RequiredFields, name)
		})
	}
	for _, v := range oneOf {
		emptied = append(emptied, missingFields(cfg, []string{strings.TrimPrefix(v.Field, "fields.")}, nil)...)
	}
	if len(emptied) == 0 {
		return
	}
	rule := "requires " + countFields(len(plain))
	switch {
	case len(plain) == 0:
		rule = "needs " + workflow.OneOfText(state.RequiredOneOf)
	case len(oneOf) > 0:
		rule += " and needs " + workflow.OneOfText(state.RequiredOneOf)
	}
	key := t.tk.key(c.WSKey)
	full := bodyMap(b)
	full["expected_version"] = t.tk.Version
	fields, _ := full["fields"].(map[string]any)
	if fields == nil {
		fields = map[string]any{}
	}
	small := map[string]any{"expected_version": t.tk.Version}
	if b.IdempotencyKey != "" {
		small["idempotency_key"] = b.IdempotencyKey
	}
	smallFields := map[string]any{}
	for _, m := range emptied {
		fields[m.name] = placeholder(m.field)
		smallFields[m.name] = fields[m.name]
	}
	full["fields"], small["fields"] = fields, smallFields
	p := problem.RequiredFieldsMissing(
		fmt.Sprintf("%s is in %s, which %s; the update would empty %s.", key, cfg.StateLabel(t.tk.State), rule, them(len(emptied))),
		append(plain, oneOf...),
		&problem.FixCall{Method: http.MethodPatch, Path: "/v1/tickets/" + key, Body: full})
	p.Fix = "Keep each field listed filled while " + key + " is in " + cfg.StateLabel(t.tk.State) + ": send a value, or move the ticket first."
	r.add(p)
	r.small = small
	r.rest = fmt.Sprintf("config.get (GET /v1/workspaces/%s/config) names them all, as the %s of %s.", c.WSKey, ruleNames(oneOf), t.tk.State)
}

// loadTarget reads the ticket a write names, under the lock, with its
// workspace, and names it as the command's target for a version conflict's
// events_since.
func loadTarget(c *core.Cmd, key string) (*target, error) {
	sp, err := loadSpace(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	tk, err := loadByKey(c.Ctx, c.Q, c.WS, key)
	if err != nil {
		return nil, err
	}
	c.SetTarget(ObjectType, tk.ID, tk.key(c.WSKey))
	sp.withArc(tk.Type)
	tpl, err := ticketTemplate(c, tk.ID)
	if err != nil {
		return nil, err
	}
	sp.withTemplate(tpl)
	return &target{sp: sp, tk: tk, fields: copyFields(tk.Fields), tpl: tpl}, nil
}

// diffUpdate works out what an update changes: set holds each changed
// attribute's new value and was its old one; fields the ticket's fields
// after it. Values equal to the current ones change nothing.
func diffUpdate(t *target, b *api.TicketUpdateBody) {
	r := t.tk
	t.set, t.was = map[string]any{}, map[string]any{}
	change := func(attr string, from, to any) {
		t.set[attr], t.was[attr] = to, from
	}
	if b.Title != "" && b.Title != r.Title {
		change("title", r.Title, b.Title)
	}
	if b.Type != "" && b.Type != r.Type {
		change("type", r.Type, b.Type)
	}
	if b.Priority != "" && b.Priority != r.Priority {
		change("priority", r.Priority, b.Priority)
	}
	if b.Labels != nil {
		t.labels = normLabels(*b.Labels)
		if !reflect.DeepEqual(nonNil(t.labels), nonNil(r.Labels)) {
			t.labelsSet = true
			change("labels", nonNil(r.Labels), nonNil(t.labels))
		}
	}
	if b.Assignees != nil {
		handles := normLabels(*b.Assignees)
		if !reflect.DeepEqual(nonNil(handles), nonNil(r.assigneeHandles())) {
			t.assigneesSet = true
			// The rules stage resolves the handles and sets the new value.
			change("assignees", nonNilAssignees(r.Assignees), nil)
		}
	}
	setFields, wasFields := map[string]any{}, map[string]any{}
	for _, name := range sortedKeys(b.Fields) {
		to, from := b.Fields[name], r.Fields[name]
		if sameValue(from, to) {
			continue
		}
		setFields[name], wasFields[name] = to, from
		if to == nil {
			delete(t.fields, name)
		} else {
			t.fields[name] = to
		}
	}
	if len(setFields) > 0 {
		change("fields", wasFields, setFields)
	}
}

// sameValue compares two field values as canonical JSON.
func sameValue(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	ab, err1 := canon.Marshal(a)
	bb, err2 := canon.Marshal(b)
	return err1 == nil && err2 == nil && string(ab) == string(bb)
}

func them(n int) string {
	if n == 1 {
		return "it"
	}
	return "them"
}

// oneRow checks that a conditional update changed exactly one row. Under
// the workspace lock, after the version check, anything else is a bug.
func oneRow(res interface{ RowsAffected() (int64, error) }, err error, key string) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("ticket %s: the conditional update changed %d rows", key, n)
	}
	return nil
}

// checkTicketRedacted refuses text_redacted an update that writes over the
// ticket's title, a field of it or its signals once a redaction replaced
// them, unless it says over_redacted.
func checkTicketRedacted(c *core.Cmd, over bool, t *target) error {
	r := t.tk
	rs := []core.Rewrite{{Field: "title", Old: r.Title, New: r.Title}}
	if s, ok := t.set["title"].(string); ok {
		rs[0].New = s
	}
	if fs, ok := t.set["fields"].(map[string]any); ok {
		rs = append(rs, fieldRewrites(r, fs)...)
	}
	if to, ok := t.set["signals"]; ok {
		rs = append(rs, core.Rewrite{Field: "signals", Old: t.was["signals"], New: to})
	}
	return c.CheckRedacted(core.Rewrites{What: r.key(c.WSKey), Over: over, Record: c.RedactedEvent(r.ID), Texts: rs})
}

// fieldRewrites are the fields fs sets on a ticket, as texts it replaces.
func fieldRewrites(r *row, fs map[string]any) []core.Rewrite {
	var rs []core.Rewrite
	for _, name := range sortedKeys(fs) {
		rs = append(rs, core.Rewrite{Field: "fields." + name, Old: r.Fields[name], New: fs[name]})
	}
	return rs
}

// checkMoveRedacted refuses text_redacted a move that writes over a field a
// redaction replaced. A move takes no over_redacted for its fields:
// ticket.update sets them, and says it.
func checkMoveRedacted(c *core.Cmd, fields map[string]any, r *row, key string) error {
	fix := fmt.Sprintf("Set the field with ticket.update, which takes \"over_redacted\": true once your text holds none of the redacted words, then move %s without it.", key)
	if p := c.Proposal(); p != nil {
		fix = fmt.Sprintf("Deny %s and ask %s to propose the move anew without the field, setting it with ticket.update first.", p.Key, p.Proposer)
	}
	return c.CheckRedacted(core.Rewrites{What: key, Record: c.RedactedEvent(r.ID), Texts: fieldRewrites(r, fields), Fix: fix})
}
