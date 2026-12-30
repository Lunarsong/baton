package ticket

import (
	"baton/internal/guard"
	"baton/internal/template"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/workflow"
)

// target is what a ticket write's phases share: the workspace, the ticket
// (nil for a create), and what the rules stage worked out for apply.
type target struct {
	sp *space
	tk *row
	// byReview is the review an approval by review passes on (BAT-249):
	// the system makes the move, and the move names it.
	byReview *byReview
	// unassign is the assignee a release's move back drops (R483).
	unassign *assignee
	// opened says a coordinator makes this people-only move for people
	// (coordinatorMoves).
	opened bool
	// The values the command sets, normalised by the rules stage.
	title, typ, priority string
	labels               []string
	assignees            []assignee
	// set and was hold an update's changes (updatedPayload); fields is the
	// ticket's fields after the command.
	set, was map[string]any
	fields   map[string]any
	// auto is a create's assign auto (BAT-225).
	auto *autoState
	// labelsSet and assigneesSet mark a list the command replaces.
	labelsSet, assigneesSet bool
	// res is the evaluator's verdict on a transition; confirmed lists the
	// open waits a human's confirmation passes, which its event records.
	res       workflow.Result
	confirmed []workflow.Wait
	// found holds the members the command's assignee handles name, and
	// allMembers every member's handle when one names none.
	found      map[string]assignee
	allMembers []string
	// sum is the ticket's summary and sumCh what the command's summary edit
	// changes (slice 2a); sumProbs what is wrong with its evidence, read in
	// Load; ef what the ticket's entries tell the guards.
	sum      *summary
	sumCh    summaryChange
	sumProbs []*problem.Problem
	// refProbs names each reference field whose entry or attachment id is
	// not on the ticket, read in Load (R208).
	refProbs []*problem.Problem
	ef       EntryFacts
	// column lists the keys of the tickets in a full column a move would
	// enter, at most maxColumnKeys (ruling R34).
	column []string
	// writers holds which of the people a blocked refusal could name (the
	// open findings' and questions' authors and addressees) can still
	// write in the workspace: neither a viewer nor disabled.
	writers map[string]bool
	// openChildren lists, by key, an arc's open children that its move
	// needs closed (children_open).
	openChildren []string
	// restoreTo is where a move out of an arc's closed state may go
	// (restoreTo), empty on any other ticket.
	restoreTo string
	// place is where the move puts an arc in the focus, judged in Load:
	// its refusal is reported in Rules, its write made in Apply.
	place *Placement
	// asks are what the approver still wants of it, judged in Load: its
	// refusals are reported in Rules, its items made in Apply (BAT-187).
	asks *asksPlan
	// noSource marks a move judged without the entries' facts, for want of
	// an entry source: it is refused, never passed (ruling R33).
	noSource bool
	// items are the items a no_open guard found stopping the move, which
	// its blocked refusal names (slice 2c).
	items []BlockingItem
	// unsettled are the mover's own open items settle_items found
	// untouched, at most maxUnsettled, and unsettledN how many in all
	// (slice 2d, F3).
	unsettled  []BlockingItem
	unsettledN int
	// parent is a create's parent, by its id, and fromItem what is wrong
	// with the plan item its from_item names.
	parent   *Ref
	fromItem *problem.Problem
	// titleWarns are a create's title warnings (TitleWarnings), and
	// titleRefused their refusal of an agent where agent checks say
	// refuse (AgentRefused), both read in Load (R408).
	titleWarns   []problem.Violation
	titleRefused *problem.Problem
	// find is what a create's find check found under the lock (findRules).
	find *findState
	// tpl is the template version the ticket is created from, or was
	// (slice 4 plan, section 2); tplProbs what is wrong with naming it.
	tpl      *template.Version
	tplProbs []*problem.Problem
}

var guardTemplateItems = guard.Declare("template_items",
	"a ticket created from a template with a checklist gets none of its items")

// maxColumnKeys is how many of a full column's tickets a wip_limit_reached
// refusal names.
const maxColumnKeys = 10

// defaultPriority is the middle of the config's priorities ("normal" in
// Basic's urgent, high, normal, low), or "" when it lists none.
func defaultPriority(cfg *workflow.Config) string {
	if len(cfg.Priorities) == 0 {
		return ""
	}
	return cfg.Priorities[len(cfg.Priorities)/2]
}

func createHandler() core.Write[api.TicketCreateIn, target, api.TicketCreateOut] {
	return core.Write[api.TicketCreateIn, target, api.TicketCreateOut]{
		// The find check's ranking, outside the lock (plan section 4).
		// assign auto's ranking too.
		Prepare: createPrepare,
		Load: func(c *core.Cmd, in *api.TicketCreateIn) (*target, error) {
			sp, err := loadSpace(c.Ctx, c.Q, c.WS)
			if err != nil {
				return nil, err
			}
			t := &target{sp: sp}
			var set map[string]any
			t.sumCh, set = summaryPayload(in.Body.Summary)
			if set != nil {
				t.sumProbs, err = CheckEvidence(c.Ctx, c.Q, c.WS, "", t.sumCh.next.StatusConfidence, t.sumCh.next.StatusEvidence,
					"summary.status_evidence", "summary.status_confidence")
				if err != nil {
					return nil, err
				}
			}
			if in.Body.Parent != "" {
				if t.parent, err = parentRef(c, in.Body.Parent); err != nil {
					return nil, err
				}
			}
			if id, ok := in.Body.Fields[FieldFromItem].(string); ok {
				if t.fromItem, err = fromItemCheck(c, &sp.Config, t.parent, id); err != nil {
					return nil, err
				}
			}
			if in.Body.Template != "" {
				v, p, err := template.ForCreate(c.Ctx, c.Q, c.WS, c.WSKey, in.Body.Template, api.TemplateTicket, "template")
				if err != nil {
					return nil, err
				}
				if p != nil {
					t.tplProbs = append(t.tplProbs, p)
				}
				t.tpl = v
				sp.withTemplate(v)
			}
			// After the template's fields join the config, so that its
			// reference fields are looked up too.
			if t.refProbs, err = checkRefs(c, &sp.Config, "", in.Body.Fields); err != nil {
				return nil, err
			}
			// A title that names an issue in another tracker (R408): Apply
			// refuses an agent's before it writes, and item.make_tickets
			// judges it with each step's rules, in its one refusal.
			t.titleWarns = TitleWarnings("title", in.Body.Title)
			if err := AgentRefused(c, t.titleWarns); err != nil && !errors.As(err, &t.titleRefused) {
				return nil, err
			}
			return t, lookupAssignees(c, t, in.Body.Assignees)
		},
		// Stage 7: a field only a human writes (writable_by: human) needs
		// a web session at creation too. Priority is free at creation
		// (appendix E4).
		Authorize: func(c *core.Cmd, in *api.TicketCreateIn, t *target) error {
			// t.sp.Config holds the template's fields beside the config's.
			for _, name := range sortedKeys(in.Body.Fields) {
				if in.Body.Fields[name] != nil && humanOnlyField(&t.sp.Config, name) && !guardFloorField.Off() {
					return c.RequireHuman("Setting fields." + name)
				}
			}
			return nil
		},
		Rules: func(c *core.Cmd, in *api.TicketCreateIn, t *target, v *core.Violations) {
			r := rules{ws: c.WSKey}
			createRules(c, in, t, &r)
			cp := findOf(c)
			// Stage 10's re-score and the find check; its refusal is
			// Apply's, sent only when nothing else is found.
			findRules(c, in, t, &r)
			// assign auto: its state and its pick, judged again under the
			// lock (BAT-225).
			autoRules(c, in, t, cp, &r)
			if in.Body.Parent != "" && t.parent == nil {
				r.add(noParent(c, in.Body.Parent))
			}
			if t.parent != nil {
				_, p, err := DocParent(c, t.parent)
				if err != nil {
					p = problem.Internal(err.Error())
				} else if p != nil {
					p.Field = "parent"
				}
				r.add(p)
			}
			r.report(v)
		},
		Apply: func(c *core.Cmd, in *api.TicketCreateIn, t *target) (*api.TicketCreateOut, error) {
			if t.titleRefused != nil {
				return nil, t.titleRefused
			}
			if t.find != nil && t.find.refused != nil {
				return nil, t.find.refused
			}
			// duplicate_of adds the report to the open ticket it names and
			// files none (find-step plan, section 4).
			if t.find != nil && t.find.addTo != nil {
				out, err := addReport(c, t.find.addTo, &in.Body)
				if err != nil || !guardDupAddReport.Off() {
					return out, err
				}
			}
			var next int64
			if err := c.Q.QueryRowContext(c.Ctx, "UPDATE workspace SET next_ticket_no = next_ticket_no + 1 WHERE id = ? RETURNING next_ticket_no",
				c.WS).Scan(&next); err != nil {
				return nil, err
			}
			state := t.sp.Config.Workflow.Initial
			if t.auto != nil {
				state = t.auto.state
			}
			r := &row{ID: clock.NewID(clock.TicketPrefix), WS: c.WS, Number: next - 1, Type: t.typ, Title: t.title,
				State: state, Priority: t.priority, Fields: t.fields, StateEnteredAt: c.Now, Version: 1,
				CreatedAt: c.Now, UpdatedAt: c.Now, Labels: t.labels, Assignees: t.assignees}
			sortRow(r)
			key := r.key(c.WSKey)
			pl := createdPayload{Key: key, Number: r.Number, Title: r.Title, Type: r.Type,
				Priority: r.Priority, State: r.State, Labels: nonNil(r.Labels), Assignees: nonNilAssignees(r.Assignees), Fields: r.Fields,
				Ref: template.RefOf(t.tpl)}
			if !signalsEmpty(in.Body.Signals) {
				pl.Signals = in.Body.Signals
			}
			if t.find != nil {
				pl.Similar = t.find.member
			}
			if t.auto != nil {
				pl.Auto = t.auto.view
			}
			signals, err := signalsColumn(in.Body.Signals)
			if err != nil {
				return nil, err
			}
			var tplID any
			if t.tpl != nil {
				tplID = t.tpl.RecordedID()
			}
			if t.sumCh.changed() {
				pl.Summary = t.sumCh.set
			}
			var parentID any
			if t.parent != nil {
				pl.Parent, parentID, r.ParentID = t.parent.Key, t.parent.ID, t.parent.ID
			}
			// A new ticket's summary tells the members its text mentions
			// (R376), as a later change does, and a handle naming no member
			// warns (BAT-168).
			ments, unknown, err := newMentions(c, emptySummary(), &t.sumCh.next)
			if err != nil {
				return nil, err
			}
			seq, err := c.Emit(core.EventIn{Type: EventCreated, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: 1,
				TicketIDs: []string{r.ID}, Payload: pl, Audience: append(assigneeAudience(r.Assignees), mentionAudience(ments)...)})
			if err != nil {
				return nil, err
			}
			r.UpdatedSeq = seq
			fields, err := canon.Marshal(r.Fields)
			if err != nil {
				return nil, fmt.Errorf("ticket fields: %w", err)
			}
			by := c.Actor.ID
			if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO ticket (id, workspace_id, number, type, title, state, priority, fields,
				state_entered_at, updated_seq, state_entered_seq, parent_id, template_version_id, version, created_at, created_by, updated_at, updated_by, signals)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?, ?)`,
				r.ID, r.WS, r.Number, r.Type, r.Title, r.State, r.Priority, string(fields), c.Now, seq, seq, parentID, tplID, c.Now, by, c.Now, by, signals); err != nil {
				return nil, err
			}
			// The summary starts at version 1, holding what the create
			// sent (slice 2a plan, section 2).
			n := t.sumCh.next
			n.Version = 1
			if err := insertSummary(c, r.ID, &n, t.sumCh.changed(), seq); err != nil {
				return nil, err
			}
			if err := recordMentions(c, r.ID, 1, seq, ments); err != nil {
				return nil, err
			}
			if err := writeLabels(c, r.ID, nil, r.Labels); err != nil {
				return nil, err
			}
			if err := writeAssignees(c, r.ID, nil, r.Assignees); err != nil {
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
			out := &api.TicketCreateOut{Ticket: api.TicketRef{Key: key, Version: 1}, Warnings: underSummary(unknown), EventSeq: seq}
			out.Warnings = append(out.Warnings, t.titleWarns...)
			if err := AgentWarned(c, t.titleWarns, "ticket", r.ID, r.ID); err != nil {
				return nil, err
			}
			if err := findApply(c, t, r.ID, key, out); err != nil {
				return nil, err
			}
			if err := autoApply(c, t, r.ID, out); err != nil {
				return nil, err
			}
			// A template's checklist seeds the ticket's items, each with
			// what done means, in the same command (F7), owned by the
			// first assignee, or the creator when it has none (BAT-65).
			if t.tpl != nil && len(t.tpl.Checklist()) > 0 && !guardTemplateItems.Off() {
				ref := &Ref{ID: r.ID, Key: key, State: r.State, Category: t.sp.category(r.State), WS: c.WS, Version: 1, StateEnteredSeq: seq}
				owner := c.Actor.Handle
				if len(r.Assignees) > 0 {
					owner = r.Assignees[0].Handle
				}
				ids, err := seedItems(c, ref, owner, t.tpl.Checklist())
				if err != nil {
					return nil, err
				}
				out.Items = &api.Effects{IDs: firstIDs(ids), Count: len(ids)}
			}
			// Created into a state that awaits a human: its approval wait
			// (P-06).
			if t.sp.Config.AwaitsHuman(r.State) {
				ref := &Ref{ID: r.ID, Key: key, State: r.State, Category: t.sp.category(r.State), WS: c.WS, Version: 1, StateEnteredSeq: seq}
				if err := moved(c, &t.sp.Config, ref, "", r.State, false); err != nil {
					return nil, err
				}
				var tr api.TicketTransitionOut
				if err := effects(c, &tr, r.ID, seq); err != nil {
					return nil, err
				}
				out.Waits = tr.Waits
			}
			// Created into a review state: whom its review waits on hears of it.
			if err := addressReview(c, t.sp, r.Type, r.ID, r.State, seq); err != nil {
				return nil, err
			}
			// An agent's ticket under an arc, made from no step of its plan,
			// is told the open steps; a person's page has its own controls.
			if t.parent != nil && r.Fields[FieldFromItem] == nil {
				ws, err := withoutStep(c, &t.sp.Config, &Ref{ID: r.ID, Key: key, Type: r.Type}, out.Ticket.Version, false)
				if err != nil {
					return nil, err
				}
				out.Warnings = append(out.Warnings, ws...)
			}
			return out, nil
		},
	}
}

// createRules reports what stage 10 finds broken in a create: a type,
// priority or label the config does not declare, an assignee who is not a
// member, a field the config does not define or whose value does not fit,
// and the initial state's required fields. It also settles the values the
// create sets.
func createRules(c *core.Cmd, in *api.TicketCreateIn, t *target, r *rules) {
	b, cfg := &in.Body, &t.sp.Config
	t.title, t.typ, t.priority = b.Title, b.Type, b.Priority
	r.add(t.tplProbs...)
	if t.tpl != nil && t.tpl.Target != "" {
		if t.typ == "" {
			t.typ = t.tpl.Target
		} else if t.typ != t.tpl.Target {
			p := problem.InvalidReference(fmt.Sprintf("Template %s makes a %s, and the create names the type %s.", t.tpl.Key, t.tpl.Target, t.typ),
				"Leave type out, or name the template's.")
			p.Field = "type"
			r.add(p)
		}
	}
	if t.typ == "" && len(cfg.Types) > 0 {
		t.typ = cfg.Types[0]
	}
	// An arc starts in the arc workflow's first state (arcs plan, section 2).
	t.sp.withArc(t.typ)
	if t.priority == "" {
		t.priority = defaultPriority(cfg)
	}
	r.add(checkType(cfg, "", b.Type), checkPriority(cfg, b.Priority))
	t.labels = normLabels(b.Labels)
	r.add(checkLabels(t.sp, t.labels)...)
	var probs []*problem.Problem
	t.assignees, probs = checkAssignees(t, b.Assignees)
	r.add(probs...)
	r.add(checkFields(cfg, t.typ, true, b.Fields)...)
	r.add(t.refProbs...)
	r.add(t.fromItem)
	r.add(t.sumProbs...)
	if t.tpl != nil {
		notes := ""
		if b.Summary != nil && b.Summary.Notes != nil {
			notes = *b.Summary.Notes
		}
		r.add(t.tpl.CheckCreate(b.Fields, notes, "summary.notes"))
	}
	t.fields = map[string]any{}
	for k, x := range b.Fields {
		if x != nil {
			t.fields[k] = x
		}
	}
	if guardInitialRequired.Off() {
		return
	}
	initial, ok := cfg.StateByName(cfg.Workflow.Initial)
	if !ok {
		return
	}
	createSummaryRules(c, cfg, initial, t, r)
	missing := missingFields(cfg, initial.RequiredFields, t.fields)
	plain := missingViolations(missing)
	// The initial state's sets apply as a move's do (R208): the fix_call
	// fills the set missing fewest.
	var oneOf []problem.Violation
	if !guardInitialOneOf.Off() {
		oneOf = setViolations(cfg, initial, t.fields, func(name string) bool { return contains(initial.RequiredFields, name) })
	}
	if len(missing)+len(oneOf) == 0 {
		return
	}
	all := append(append([]problem.Violation(nil), plain...), oneOf...)
	for _, v := range workflow.NearestOneOf(initial.RequiredOneOf, all, oneOf) {
		missing = append(missing, missingFields(cfg, []string{strings.TrimPrefix(v.Field, "fields.")}, nil)...)
	}
	full := bodyMap(b)
	fields, _ := full["fields"].(map[string]any)
	if fields == nil {
		fields = map[string]any{}
	}
	small := map[string]any{"title": b.Title}
	if b.IdempotencyKey != "" {
		small["idempotency_key"] = b.IdempotencyKey
	}
	smallFields := map[string]any{}
	for _, m := range missing {
		fields[m.name] = placeholder(m.field)
		smallFields[m.name] = fields[m.name]
	}
	full["fields"], small["fields"] = fields, smallFields
	p := problem.RequiredFieldsMissing(
		fmt.Sprintf("Creating a ticket in %s needs %s.", cfg.StateLabel(cfg.Workflow.Initial), needsWords(plain, oneOf, initial.RequiredOneOf)),
		all,
		&problem.FixCall{Method: http.MethodPost, Path: "/v1/workspaces/" + c.WSKey + "/tickets", Body: full})
	p.Fix = "Resend once with " + resendWords(cfg, plain, all, oneOf, initial.RequiredOneOf) + "."
	r.add(p)
	r.small = small
	r.rest = fmt.Sprintf("config.get (GET /v1/workspaces/%s/config) names them all, as the %s of %s, the initial state.",
		c.WSKey, ruleNames(oneOf), cfg.Workflow.Initial)
}

// guardDocTypeCreate: ticket.create and ticket.update refuse the design
// type, a document's.
var guardDocTypeCreate = guard.Declare("doc_type_create",
	"ticket.create makes a ticket of the design type, a document, where doc.create alone should, or ticket.update changes a type to or from it")

// checkType refuses a type the config does not list (422
// invalid_reference). A config that lists none takes any. The arc type is
// a type of its own, apart from the config's list (ruling 9). from is the
// ticket's type before an update, "" on create. The design type is refused
// first, even from a config that lists no types: a document is made by
// doc.create or doc.import (design-docs plan, section 3), never by
// ticket.create, and ticket.update changes no type to or from it (R323)
// and sends a document no type at all, its own included (R331).
func checkType(cfg *workflow.Config, from, typ string) *problem.Problem {
	if d := cfg.DesignType(); typ != "" && d != cfg.ArcType() && !guardDocTypeCreate.Off() {
		detail := fmt.Sprintf("%q is the design type, a document's: ticket.create and ticket.update make no document.", d)
		if from == d {
			detail = fmt.Sprintf("A document's type stays %q, the design type: ticket.update sets no type on a document.", d)
		}
		if from == d || typ == d {
			p := problem.InvalidReference(detail, "Make the document with doc.create, or bring a repository's markdown file in with doc.import.")
			p.Field = "type"
			return p
		}
	}
	if typ == "" || len(cfg.Types) == 0 || contains(cfg.Types, typ) || typ == cfg.ArcType() {
		return nil
	}
	p := problem.InvalidReference(fmt.Sprintf("The config has no type %q%s.", typ, didYouMean(typ, cfg.Types)),
		"Use one of the config's types: "+joinQuoted(cfg.Types)+".")
	p.Field = "type"
	return p
}

// checkPriority refuses a priority the config does not list.
func checkPriority(cfg *workflow.Config, pr string) *problem.Problem {
	if pr == "" || len(cfg.Priorities) == 0 || contains(cfg.Priorities, pr) {
		return nil
	}
	p := problem.InvalidReference(fmt.Sprintf("The config has no priority %q%s.", pr, didYouMean(pr, cfg.Priorities)),
		"Use one of the config's priorities: "+joinQuoted(cfg.Priorities)+".")
	p.Field = "priority"
	return p
}

// checkLabels refuses every label the workspace config does not declare
// (decision 15): 422 invalid_reference with a "did you mean". The
// built-in label question, which Ask's question ticket carries, is
// accepted in every workspace (R243).
func checkLabels(sp *space, labels []string) []*problem.Problem {
	if guardLabelDeclared.Off() {
		return nil
	}
	var out []*problem.Problem
	for _, l := range labels {
		if contains(sp.Config.Labels, l) || (l == api.LabelQuestion && !guardLabelQuestion.Off()) {
			continue
		}
		p := problem.InvalidReference(fmt.Sprintf("Label %q is not declared in %s's config%s.", l, sp.Key, didYouMean(l, sp.Config.Labels)),
			"Use a declared label, or ask an admin of "+sp.Key+" to declare it in the workspace config.")
		p.Field = "labels"
		out = append(out, p)
	}
	return out
}

// lookupAssignees resolves the handles a command names to members of the
// workspace, in Load, where a database error can be returned; for a
// handle that names no member it also reads every member's handle, for a
// "did you mean".
func lookupAssignees(c *core.Cmd, t *target, handles []string) error {
	handles = normLabels(handles)
	found, err := members(c.Ctx, c.Q, t.sp.ID, handles)
	if err != nil {
		return err
	}
	t.found = found
	if len(found) < len(handles) {
		if t.allMembers, err = memberHandles(c.Ctx, c.Q, t.sp.ID); err != nil {
			return err
		}
	}
	return nil
}

// checkAssignees returns the members handles name; a handle that names no
// member of the workspace is 422 invalid_reference.
func checkAssignees(t *target, handles []string) ([]assignee, []*problem.Problem) {
	var out []assignee
	var probs []*problem.Problem
	for _, h := range normLabels(handles) {
		if a, ok := t.found[h]; ok {
			out = append(out, a)
			continue
		}
		p := problem.InvalidReference(fmt.Sprintf("No member of %s has the handle %q%s.", t.sp.Key, h, didYouMean(h, t.allMembers)),
			"Assign members of "+t.sp.Key+" only; an admin adds members.")
		p.Field = "assignees"
		probs = append(probs, p)
	}
	return out, probs
}

// normLabels returns a sorted copy without repeats.
func normLabels(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := append([]string(nil), in...)
	sort.Strings(out)
	j := 0
	for i, s := range out {
		if i == 0 || s != out[j-1] {
			out[j] = s
			j++
		}
	}
	return out[:j]
}

// missing is one required field a command leaves unset.
type missing struct {
	name  string
	field workflow.Field
}

// missingFields lists the ticket fields among required (summary fields
// are pending in slice 1) that fields leaves unfilled.
func missingFields(cfg *workflow.Config, required []string, fields map[string]any) []missing {
	var out []missing
	for _, name := range required {
		if len(name) > len("summary.") && name[:len("summary.")] == "summary." {
			continue
		}
		if workflow.Filled(fields[name]) {
			continue
		}
		out = append(out, missing{name: name, field: cfg.Fields[name]})
	}
	return out
}

func missingViolations(ms []missing) []problem.Violation {
	out := make([]problem.Violation, 0, len(ms))
	for _, m := range ms {
		out = append(out, problem.Violation{Code: problem.CodeRequiredFieldsMissing, Field: "fields." + m.name, Type: typeText(m.field)})
	}
	return out
}

func countFields(n int) string {
	if n == 1 {
		return "1 field"
	}
	return fmt.Sprintf("%d fields", n)
}

// bodyMap returns a request body as a JSON object, for a fix_call.
func bodyMap(body any) map[string]any {
	b, err := json.Marshal(body)
	if err != nil {
		return map[string]any{}
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil || m == nil {
		return map[string]any{}
	}
	return m
}

func joinQuoted(list []string) string {
	out := ""
	for i, s := range list {
		if i > 0 {
			out += ", "
		}
		out += fmt.Sprintf("%q", s)
	}
	return out
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func nonNilAssignees(s []assignee) []assignee {
	if s == nil {
		return []assignee{}
	}
	return s
}

// writeLabels replaces a ticket's labels: it deletes those in old that are
// not in labels and inserts the rest.
func writeLabels(c *core.Cmd, id string, old, labels []string) error {
	for _, l := range old {
		if !contains(labels, l) {
			if _, err := c.Q.ExecContext(c.Ctx, "DELETE FROM ticket_label WHERE workspace_id = ? AND ticket_id = ? AND label = ?", c.WS, id, l); err != nil {
				return err
			}
		}
	}
	for _, l := range labels {
		if contains(old, l) {
			continue
		}
		if _, err := c.Q.ExecContext(c.Ctx, "INSERT INTO ticket_label (workspace_id, ticket_id, label) VALUES (?, ?, ?)", c.WS, id, l); err != nil {
			return err
		}
	}
	return nil
}

// writeAssignees replaces a ticket's assignees the same way. A kept
// assignee keeps its assigned_at; a new one's is the command's time.
func writeAssignees(c *core.Cmd, id string, old, as []assignee) error {
	has := func(list []assignee, pid string) bool {
		for _, a := range list {
			if a.ID == pid {
				return true
			}
		}
		return false
	}
	for _, a := range old {
		if !has(as, a.ID) {
			if _, err := c.Q.ExecContext(c.Ctx, "DELETE FROM ticket_assignee WHERE workspace_id = ? AND ticket_id = ? AND actor_id = ?",
				c.WS, id, a.ID); err != nil {
				return err
			}
		}
	}
	for _, a := range as {
		if has(old, a.ID) {
			continue
		}
		if _, err := c.Q.ExecContext(c.Ctx, "INSERT INTO ticket_assignee (workspace_id, ticket_id, actor_id, assigned_at) VALUES (?, ?, ?, ?)",
			c.WS, id, a.ID, c.Now); err != nil {
			return err
		}
	}
	return nil
}

// createSummaryRules refuses a create that leaves a summary field the
// initial state requires unfilled (slice 2a plan, section 4), naming the
// summary field and a fix_call that sends it.
func createSummaryRules(c *core.Cmd, cfg *workflow.Config, initial workflow.State, t *target, r *rules) {
	var vs []problem.Violation
	texts := t.sumCh.next.texts()
	sum := map[string]any{}
	for _, name := range initial.RequiredFields {
		if !workflow.IsSummaryField(name) || !workflow.SummaryRequired() {
			continue
		}
		field := strings.TrimPrefix(name, workflow.SummaryPrefix)
		if !workflow.Blank(texts[field]) {
			continue
		}
		vs = append(vs, problem.Violation{Code: problem.CodeRequiredFieldsMissing, Field: name, Type: summaryType(name)})
		sum[field] = summaryPlaceholder(name)
	}
	if len(vs) == 0 {
		return
	}
	p := problem.RequiredFieldsMissing(fmt.Sprintf("Creating a ticket in %s needs %s.", cfg.StateLabel(cfg.Workflow.Initial), countFields(len(vs))), vs,
		&problem.FixCall{Method: http.MethodPost, Path: "/v1/workspaces/" + c.WSKey + "/tickets", Body: map[string]any{"summary": sum}})
	p.Fix = "Resend once with " + resendText(vs) + "."
	p.WhoCan = &problem.WhoCan{Access: []string{"admin", "member", "agent"}}
	r.add(p)
}

// insertSummary stores a new ticket's summary at version 1; edited names
// the create's event as its first edit.
func insertSummary(c *core.Cmd, ticketID string, n *summary, edited bool, seq int64) error {
	ev, err := canon.Marshal(evidenceList(n.StatusEvidence))
	if err != nil {
		return fmt.Errorf("summary evidence: %w", err)
	}
	var conf, at, editor, eseq any
	if n.StatusConfidence != "" {
		conf = n.StatusConfidence
	}
	by := c.Actor.ID
	if edited {
		at, editor, eseq = c.Now, by, seq
	}
	_, err = c.Q.ExecContext(c.Ctx, `INSERT INTO summary (workspace_id, ticket_id, goal, status, status_confidence, status_evidence,
		next_step, notes, edited_at, edited_by, edited_seq, version, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`,
		c.WS, ticketID, n.Goal, n.Status, conf, string(ev), n.NextStep, n.Notes, at, editor, eseq, c.Now, by, c.Now, by)
	if err != nil || !edited {
		return err
	}
	return resolveSummary(c, ticketID, emptySummary(), n)
}

// parentRef reads the ticket a key names as a parent, in the command's
// workspace, nil when it names none.
func parentRef(c *core.Cmd, key string) (*Ref, error) {
	ws, _, ok := core.SplitTicketKey(key)
	if !ok || ws != c.WSKey {
		return nil, nil
	}
	p, err := LoadRef(c, key)
	if pr := problem.As(err); pr != nil && pr.Code == problem.CodeNotFound {
		return nil, nil
	}
	return p, err
}

// noParent is the refusal of a parent that names no ticket of the
// workspace.
func noParent(c *core.Cmd, key string) *problem.Problem {
	p := problem.InvalidReference(fmt.Sprintf("%s is no ticket of %s: a parent is a ticket of the same workspace.", key, c.WSKey),
		"Name a ticket of this workspace as the parent, or leave it out.")
	p.Field = "parent"
	return p
}

// assigneeAudience addresses an event to the assignees named (A9).
func assigneeAudience(as []assignee) []string {
	var out []string
	for _, a := range as {
		out = append(out, core.AudienceActor+a.ID)
	}
	return out
}
