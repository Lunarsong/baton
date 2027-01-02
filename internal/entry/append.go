package entry

import (
	"baton/internal/template"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/wait"
	"baton/internal/workflow"
)

var guardQuestionAddressee = guard.Declare("question_addressee",
	"a question may be addressed to someone who is not a member, or to a role no member holds")

var guardAnswerTouchLatest = guard.Declare("answer_touch_latest",
	"an answer that satisfies a wait of its own ticket leaves the ticket's updated_seq at the answer's event, before the wait's")

// WorkBytes is a hand-off's work pointer's limit: branch, head and paths
// together (appendix C1).
const WorkBytes = api.WorkBytes

// typeFields lists the fields of EntryFields each type takes, and which it
// requires (slice 2a plan, section 2's entry types).
var typeFields = map[string]struct{ takes, needs []string }{
	api.EntryNote:       {takes: []string{"target"}},
	api.EntryStatus:     {},
	api.EntryEvidence:   {takes: []string{"evidence_key"}, needs: []string{"evidence_key"}},
	api.EntryHandoff:    {takes: []string{"stopped_at", "next", "work"}, needs: []string{"stopped_at"}},
	api.EntryCorrection: {takes: []string{"target"}, needs: []string{"target"}},
	api.EntryQuestion:   {takes: []string{"addressee", "assign", "block", "sort_steps"}},
	api.EntryAnswer:     {takes: []string{"target", "as_read"}, needs: []string{"target"}},
	api.EntryFinding:    {takes: []string{"severity", "at"}, needs: []string{"severity"}},
}

// given lists the fields an entry's fields object sets; with filled, only
// those that show something (workflow.Blank), as a required field must: a
// hand-off whose stopped_at is a space, or U+200B, has none.
func given(f *api.EntryFields, filled bool) []string {
	var out []string
	text := func(s string) bool {
		if filled {
			return !workflow.Blank(s)
		}
		return s != ""
	}
	add := func(name string, set bool) {
		if set {
			out = append(out, name)
		}
	}
	add("evidence_key", text(f.EvidenceKey))
	add("stopped_at", text(f.StoppedAt))
	add("next", len(f.Next) > 0)
	add("work", f.Work != nil)
	add("target", text(f.Target))
	add("as_read", !guardAsReadField.Off() && text(f.AsRead))
	add("addressee", text(f.Addressee))
	add("assign", text(f.Assign))
	add("block", f.Block)
	// assign_reason is the server's: no type takes it from a client.
	add("assign_reason", text(f.AssignReason))
	add("assign_request", f.AssignRequest)
	add("sort_steps", f.SortSteps)
	add("severity", text(f.Severity))
	add("at", text(f.At))
	return out
}

// appendTarget is what entry.append's phases share.
type appendTarget struct {
	ref *ticket.Ref
	// assigned is a question's assign auto: whom it went to and why.
	assigned *api.AssignedView
	cfg      *workflow.Config
	fields   api.EntryFields
	// target is a correction's or answer's target, nil when unknown;
	// replaced the entry this one supersedes, nil when none.
	target, replaced *entry
	// evidenceProbs is what CheckEvidence found.
	evidenceProbs []*problem.Problem
	// addressee: whether it names a member, and who could answer.
	member, eligible bool
	who              problem.WhoCan
	// closes is whether an answer closes its question.
	closes bool
	next   int64 // a finding's number
	// sort is what a question marked sort_steps is judged by, nil for any
	// other entry (sortsteps.go).
	sort *sortAsk
	// tpl is the template version it is appended from, tplProbs what is
	// wrong with naming it (slice 4 plan, section 2).
	tpl      *template.Version
	tplProbs []*problem.Problem
	// event is the event that creates it: entry.appended, or
	// handoff.written for handoff.write's hand-off.
	event string
	// satisfies are the waits it closes, awaited those it leaves open on
	// its writer (satisfies.go).
	satisfies []satisfied
	awaited   []wait.Awaited
	// asks is a question that names no one, with whom it goes to (unnamed).
	asks *openQuestion
}

func appendHandler() core.Write[api.EntryAppendIn, appendTarget, api.EntryAppendOut] {
	return core.Write[api.EntryAppendIn, appendTarget, api.EntryAppendOut]{
		// A hand-off's related_open, ranked outside the lock from its work
		// (R448); a question's assign auto, ranked there too (BAT-225).
		Prepare: func(p *core.Pre, in *api.EntryAppendIn) (any, error) {
			if f := in.Body.Fields; in.Body.Type == api.EntryQuestion && f != nil && f.Assign == api.AssignAuto && f.Addressee == "" {
				if h := ticket.AssignerHook(); h != nil {
					return h.QuestionPrepare(p, in.Key)
				}
			}
			if in.Body.Type != api.EntryHandoff {
				return nil, nil
			}
			var w ticket.RelatedWork
			if f := in.Body.Fields; f != nil {
				w.Work = f.Work
			}
			return ticket.RelatedPrepare(p, in.Key, w)
		},
		Load: func(c *core.Cmd, in *api.EntryAppendIn) (*appendTarget, error) {
			ref, err := ticket.LoadRef(c, in.Key)
			if err != nil {
				return nil, err
			}
			cfg, err := loadConfig(c.Ctx, c.Q, c.WS)
			if err != nil {
				return nil, err
			}
			t := &appendTarget{ref: ref, cfg: cfg}
			if in.Body.Fields != nil {
				t.fields = *in.Body.Fields
			}
			b := &in.Body
			if b.Type == api.EntryDecision {
				return t, nil
			}
			if b.Template != "" {
				v, p, err := template.ForCreate(c.Ctx, c.Q, c.WS, c.WSKey, b.Template, api.TemplateEntry, "template")
				if err != nil {
					return nil, err
				}
				if p == nil && v.Target != "" && v.Target != b.Type {
					p = problem.InvalidReference(fmt.Sprintf("Template %s makes %s entry, and this one is of type %s.", v.Key, core.Article(v.Target), b.Type),
						fmt.Sprintf("Send type %s, or name a template for %s entries.", v.Target, b.Type))
					p.Field = "template"
				}
				if p != nil {
					t.tplProbs = append(t.tplProbs, p)
				} else {
					t.tpl = v
				}
			}
			if t.evidenceProbs, err = ticket.CheckEvidence(c.Ctx, c.Q, c.WS, ref.ID, b.Confidence, b.Evidence, "evidence", "confidence"); err != nil {
				return nil, err
			}
			if t.fields.Target != "" && (b.Type == api.EntryCorrection || b.Type == api.EntryAnswer || b.Type == api.EntryNote) {
				if t.target, err = loadOne(c.Ctx, c.Q, c.WS, ref.ID, t.fields.Target); err != nil {
					return nil, err
				}
			}
			if err = t.loadSatisfies(c, b.Satisfies); err != nil {
				return nil, err
			}
			switch b.Type {
			case api.EntryStatus, api.EntryHandoff:
				t.replaced, err = currentOf(c.Ctx, c.Q, c.WS, ref.ID, b.Type, "")
			case api.EntryEvidence:
				if t.fields.EvidenceKey != "" {
					t.replaced, err = currentOf(c.Ctx, c.Q, c.WS, ref.ID, b.Type, t.fields.EvidenceKey)
				}
			case api.EntryCorrection:
				// A correction supersedes its target, except a hand-off: the
				// ticket's current hand-off stays current, for
				// requires_handoff and the view, with the correction listed
				// against it; a newer hand-off replaces it. A review entry
				// never moves, so it stays current beside its correction.
				if t.target != nil && t.target.Type != api.EntryDecision && t.target.Type != api.EntryReview &&
					t.target.State == api.EntryCurrent &&
					(t.target.Type != api.EntryHandoff || guardCorrectionKeepsHandoff.Off()) {
					t.replaced = t.target
				}
				if t.target != nil && t.target.State == api.EntryOpen && guardCorrectionKeepsOpen.Off() {
					t.replaced = t.target
				}
			case api.EntryQuestion:
				// assign auto resolves the addressee first, so that the
				// checks below read whom it reaches (BAT-225).
				if err = t.resolveAuto(c); err == nil {
					err = t.checkAddressee(c, t.fields.Addressee)
				}
				if err == nil && t.fields.SortSteps {
					err = t.loadSortSteps(c)
				}
			case api.EntryAnswer:
				if t.target != nil && t.target.Type == api.EntryQuestion && t.target.State == api.EntryOpen {
					t.closes, err = answerCloses(c, t.target, t.cfg)
				}
			case api.EntryFinding:
				err = c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(MAX(finding_no), 0) + 1 FROM entry WHERE workspace_id = ? AND ticket_id = ?",
					c.WS, ref.ID).Scan(&t.next)
			}
			if err != nil {
				return nil, err
			}
			return t, nil
		},
		// Stage 7: whoever may close the waits satisfies names (BAT-49).
		Authorize: func(c *core.Cmd, in *api.EntryAppendIn, t *appendTarget) error { return t.maySatisfy(c) },
		// Stage 8: a hand-off is the ticket's current hand-off, which
		// requires_handoff reads, so an agent writes it under its claim, as
		// with handoff.write (R211, B1-G42); other entries need none.
		Version: func(c *core.Cmd, in *api.EntryAppendIn, t *appendTarget) error {
			if in.Body.Type == api.EntryAnswer {
				return asRead(c, t.target, t.fields.AsRead, "fields.as_read")
			}
			if in.Body.Type != api.EntryHandoff {
				return nil
			}
			return ticket.RequireLease(c, t.ref, ticket.WriteHandoff)
		},
		Rules: func(c *core.Cmd, in *api.EntryAppendIn, t *appendTarget, v *core.Violations) {
			appendRules(c, in, t, v)
			t.satisfiesRules(v)
			t.sortStepsRules(v)
		},
		Apply: func(c *core.Cmd, in *api.EntryAppendIn, t *appendTarget) (*api.EntryAppendOut, error) {
			if err := t.loadAwaited(c); err != nil {
				return nil, err
			}
			out, err := appendApply(c, in, t)
			if err != nil {
				return nil, err
			}
			// The waits it satisfies close after its own event, or a
			// warning names those it leaves open on its writer (BAT-49).
			if err := t.closeSatisfied(c, out); err != nil {
				return nil, err
			}
			out.Warnings = append(t.waitOpen(out.Entry.ID), out.Warnings...)
			// The finder writes the signal rows a hand-off's work or a
			// finding's at carries, and a hand-off lists the open tickets
			// it may also resolve (find-step plan, section 2).
			rel, err := ticket.Evidence(c, t.ref, api.SignalSource{Kind: api.SignalFromEntry, ID: out.Entry.ID})
			if err != nil {
				return nil, err
			}
			out.RelatedOpen = rel
			return out, nil
		},
	}
}

// currentOf is the ticket's current entry of a type (and evidence key), or
// nil.
func currentOf(ctx context.Context, q store.Queryer, ws int64, ticketID, typ, key string) (*entry, error) {
	query := "SELECT " + metaColumns + " FROM entry en WHERE en.workspace_id = ? AND en.ticket_id = ? AND en.type = ? AND en.state = 'current'"
	args := []any{ws, ticketID, typ}
	if key != "" {
		query += " AND en.evidence_key = ?"
		args = append(args, key)
	}
	e, err := scanMeta(q.QueryRowContext(ctx, query+" ORDER BY en.created_seq DESC LIMIT 1", args...))
	if store.IsNoRows(err) {
		return nil, nil
	}
	return e, err
}

// resolveAuto resolves a question's assign auto sent with no addressee
// (BAT-225): the ticket's own people, then the board's pick on what
// Prepare ranked. With no fit the question stays unaddressed, as one sent
// with none does, unless its asker waits on the answer (fields.block):
// then it goes to any_human, whom a question wait can name. The addressee
// and why are kept in its fields.
func (t *appendTarget) resolveAuto(c *core.Cmd) error {
	h := ticket.AssignerHook()
	if t.fields.Assign != api.AssignAuto || t.fields.Addressee != "" || h == nil {
		return nil
	}
	v, err := h.Question(c, t.ref, c.Prepared)
	if err != nil || v == nil {
		return err
	}
	if v.To == "" && t.fields.Block && !guardAssignWait.Off() {
		v.To = "any_human"
	}
	t.assigned = v
	t.fields.Addressee, t.fields.AssignReason = v.To, v.Reason
	return nil
}

// checkAddressee works out whether a question's addressee can answer it: a
// handle must name a member (422 not_member) who can write, neither a
// viewer nor disabled; a role must be held by such a member, and any_human
// needs a human one (422 no_eligible_answerer, with who_can).
func (t *appendTarget) checkAddressee(c *core.Cmd, addr string) error {
	t.member, t.eligible = true, true
	switch {
	case addr == "":
		return nil
	case addr == "any_human":
		var n int
		if err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM membership m JOIN actor p ON p.id = m.actor_id
			WHERE m.workspace_id = ? AND p.kind = 'human' AND p.disabled_at IS NULL AND m.access <> 'viewer'`, c.WS).Scan(&n); err != nil {
			return err
		}
		t.eligible = n > 0
		t.who = c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Access: []string{"admin"}})
	case strings.HasPrefix(addr, "role:"):
		label := strings.TrimPrefix(addr, "role:")
		rows, err := c.Q.QueryContext(c.Ctx, `SELECT m.role_labels FROM membership m JOIN actor p ON p.id = m.actor_id
			WHERE m.workspace_id = ? AND p.disabled_at IS NULL AND m.access <> 'viewer'`, c.WS)
		if err != nil {
			return err
		}
		found := false
		for rows.Next() {
			var labels string
			if err := rows.Scan(&labels); err != nil {
				rows.Close()
				return err
			}
			var held []string
			_ = json.Unmarshal([]byte(labels), &held)
			found = found || contains(held, label)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		t.eligible = found
		t.who = c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Access: []string{"admin"}})
	default:
		var n, writers int
		if err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*), COALESCE(SUM(CASE WHEN m.access <> 'viewer' AND p.disabled_at IS NULL THEN 1 ELSE 0 END), 0)
			FROM membership m JOIN actor p ON p.id = m.actor_id WHERE m.workspace_id = ? AND p.handle = ?`, c.WS, addr).Scan(&n, &writers); err != nil {
			return err
		}
		t.member = n > 0
		if !guardAddresseeWrites.Off() {
			t.eligible = writers > 0
			t.who = c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Access: []string{"admin"}})
		}
	}
	return nil
}

// answerCloses reports whether an answer from the command's actor closes
// an open question (slice 2a plan, ruling 5): its addressee, a holder of
// its role, a human for any_human, or, with no addressee, anyone but the
// asker (mayAnswerUnnamed).
func answerCloses(c *core.Cmd, q *entry, cfg *workflow.Config) (bool, error) {
	a := c.Actor
	if guardQuestionClose.Off() {
		return true, nil
	}
	switch {
	case q.Addressee == "":
		return mayAnswerUnnamed(a, q), nil
	case q.Addressee == "any_human":
		return a.Kind == core.KindHuman || cfg != nil && !guardCoordQuestions.Off() && c.ActsForPeople(cfg, workflow.PowerQuestions), nil
	case strings.HasPrefix(q.Addressee, "role:"):
		held, err := heldRoles(c.Ctx, c.Q, a, c.WS)
		return contains(held, strings.TrimPrefix(q.Addressee, "role:")), err
	}
	if a.Handle == q.Addressee {
		return true, nil
	}
	return sentToPerson(c.Ctx, c.Q, c.WS, q.ID, a.ID)
}

// sentToPerson reports whether a question to an agent was also sent to
// actor, the agent's person, because the agent did not pick it up in
// time (R481): that person may answer it, by an answer or by marking it
// answered, and the first answer settles it.
func sentToPerson(ctx context.Context, q store.Queryer, ws int64, entry, actor string) (bool, error) {
	id, _, err := sentTo(ctx, q, ws, entry)
	return id != "" && id == actor, err
}

// sentTo is the person, by id and handle, a question to an agent was also
// sent to (sentToPerson), "" when it was not.
func sentTo(ctx context.Context, q store.Queryer, ws int64, entry string) (id, handle string, err error) {
	if guardPickupPersonAnswers.Off() {
		return "", "", nil
	}
	err = q.QueryRowContext(ctx, `SELECT p.id, p.handle FROM pickup k JOIN actor p ON p.id = k.person_id
		WHERE k.workspace_id = ? AND k.item_kind = 'question' AND k.object_id = ? AND k.state = 'passed'`, ws, entry).Scan(&id, &handle)
	if store.IsNoRows(err) {
		err = nil
	}
	return id, handle, err
}

// heldRoles returns the role labels an actor acts with in a workspace: an
// agent session's acting role, or every label of a human's membership.
func heldRoles(ctx context.Context, q store.Queryer, a *core.Actor, ws int64) ([]string, error) {
	if a == nil || a.IsSystem() {
		return nil, nil
	}
	if a.Kind != core.KindHuman {
		if r := a.Roles[ws]; r != "" {
			return []string{r}, nil
		}
		return nil, nil
	}
	var labels string
	err := q.QueryRowContext(ctx, "SELECT role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, a.ID).Scan(&labels)
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var held []string
	if err := json.Unmarshal([]byte(labels), &held); err != nil {
		return nil, fmt.Errorf("membership role_labels: %w", err)
	}
	return held, nil
}

// appendRules reports what stage 10 finds broken in an append, at once: a
// decision (reserved, alone); a body over its limit or missing; the type's
// fields; a correction's or answer's target; a question's addressee; a
// finding's severity; and the confidence tag and evidence.
func appendRules(c *core.Cmd, in *api.EntryAppendIn, t *appendTarget, v *core.Violations) {
	b, key := &in.Body, t.ref.Key
	for _, p := range t.tplProbs {
		v.Add(p)
	}
	if t.tpl != nil {
		if p := t.tpl.CheckCreate(nil, b.Body, "body"); p != nil {
			v.Add(p)
		}
	}
	if b.Type == api.EntryDecision && !guardReservedDecision.Off() {
		p := problem.New(problem.CodeReservedEntryType,
			"Entries of type decision are written only by Baton, from decision answers (I13); no caller appends one.", "")
		p.Field = "type"
		v.Add(p)
		return
	}
	if b.Type == api.EntryReview {
		p := problem.New(problem.CodeReservedEntryType,
			"Entries of type review are written only by review.submit, with their verdict and findings in one command.",
			"Send the review with review.submit; a finding alone is an entry of type finding.")
		p.Field = "type"
		v.Add(p)
		return
	}
	if len(b.Body) > api.EntryBodyMax && !guardBodyLimit.Off() {
		p := problem.TooLarge(fmt.Sprintf("The body is %d bytes; an entry body is at most %d bytes of UTF-8.", len(b.Body), api.EntryBodyMax))
		p.Fix = "Split the text over several entries, or link to it as evidence."
		p.Field = "body"
		v.Add(p)
	}
	if p := markHostProblem(c, b.Body); p != nil {
		v.Add(p)
	}
	missing := func(field, detail string) {
		p := problem.New(problem.CodeRequiredFieldsMissing, detail, "Resend with the field named; see entry.append's fields for each type.")
		p.Field, p.Violations = field, []problem.Violation{{Code: problem.CodeRequiredFieldsMissing, Field: field, Detail: detail}}
		v.Add(p)
	}
	if b.Type != api.EntryHandoff && workflow.Blank(b.Body) {
		missing("body", fmt.Sprintf("%s entry needs a body.", core.CapitalArticle(b.Type)))
	}
	tf := typeFields[b.Type]
	// assign_reason is the server's: only a client's own counts here.
	sent := t.fields
	sent.AssignReason = ""
	if b.Fields != nil {
		sent.AssignReason = b.Fields.AssignReason
	}
	set, filled := given(&sent, false), given(&sent, true)
	for _, name := range set {
		if !contains(tf.takes, name) {
			missing("fields."+name, fmt.Sprintf("fields.%s is not a field of %s entry.", name, core.Article(b.Type)))
		}
	}
	for _, name := range tf.needs {
		switch {
		case !contains(set, name):
			missing("fields."+name, fmt.Sprintf("%s entry needs fields.%s.", core.CapitalArticle(b.Type), name))
		case !contains(filled, name):
			missing("fields."+name, fmt.Sprintf("%s entry needs fields.%s with something in it; white space and invisible characters are not enough.", core.CapitalArticle(b.Type), name))
		}
	}
	if w := t.fields.Work; w != nil && b.Type == api.EntryHandoff {
		n := len(w.Branch) + len(w.Head)
		for _, p := range w.Paths {
			n += len(p)
		}
		if n > WorkBytes {
			p := problem.TooLarge(fmt.Sprintf("fields.work is %d bytes; a work pointer (branch, head and paths) is at most %d.", n, WorkBytes))
			p.Field = "fields.work"
			v.Add(p)
		}
	}
	unknown := func(field, id string) {
		p := problem.InvalidReference(fmt.Sprintf("%s names %s, which is no entry of %s.", field, id, key),
			"Name an entry of this ticket: entry.list (GET /v1/tickets/"+key+"/entries?state=all) lists them.")
		p.Field = field
		v.Add(p)
	}
	switch b.Type {
	case api.EntryNote:
		if t.fields.Target != "" && t.target == nil && !guardReplyTarget.Off() {
			unknown("fields.target", t.fields.Target)
		}
	case api.EntryCorrection:
		switch {
		case t.fields.Target == "" || guardCorrectionTarget.Off():
		case t.target == nil:
			unknown("fields.target", t.fields.Target)
		case t.target.Type == api.EntryDecision && !guardReservedDecision.Off():
			p := problem.New(problem.CodeReservedEntryType,
				fmt.Sprintf("%s is a decision entry; only a later decision or an override supersedes a decision (I13).", t.target.ID), "")
			p.Field = "fields.target"
			v.Add(p)
		}
	case api.EntryAnswer:
		switch {
		case t.fields.Target == "":
		case t.target == nil:
			unknown("fields.target", t.fields.Target)
		case t.target.Type != api.EntryQuestion:
			p := problem.InvalidReference(fmt.Sprintf("fields.target names %s, %s entry; an answer answers a question.", t.target.ID, core.Article(t.target.Type)),
				"Name a question of this ticket: entry.list (GET /v1/tickets/"+key+"/entries?type=question&state=all) lists them.")
			p.Field = "fields.target"
			v.Add(p)
		}
	case api.EntryQuestion:
		addr := t.fields.Addressee
		if b.Fields != nil && b.Fields.Assign == api.AssignAuto && b.Fields.Addressee != "" && !guardAssignAddressee.Off() {
			v.Add(problem.Validation("fields.assign", "assign auto picks the addressee; name none."))
		}
		switch {
		case guardQuestionAddressee.Off():
		case !t.member:
			p := problem.New(problem.CodeNotMember, fmt.Sprintf("%s is not a member of %s, so it cannot be asked here.", addr, c.WSKey), "")
			p.Field = "fields.addressee"
			v.Add(p)
		case !t.eligible:
			who := t.who
			detail := fmt.Sprintf("No member of %s could answer a question to %s.", c.WSKey, addr)
			if addr != "any_human" && !strings.HasPrefix(addr, "role:") {
				detail = fmt.Sprintf("%s cannot answer in %s: a viewer, or a disabled actor, cannot write.", addr, c.WSKey)
			}
			p := problem.New(problem.CodeNoEligibleAnswerer, detail, "")
			p.Field, p.WhoCan = "fields.addressee", &who
			v.Add(p)
		}
	case api.EntryFinding:
		if sev := t.fields.Severity; sev != "" {
			list := t.cfg.SeverityList()
			if !contains(list, sev) {
				p := problem.InvalidReference(fmt.Sprintf("The config has no severity %q; it has %s.", sev, strings.Join(list, ", ")),
					"Use one of the config's severities, most severe first: "+strings.Join(list, ", ")+".")
				p.Field = "fields.severity"
				v.Add(p)
			}
		}
	}
	for _, p := range t.evidenceProbs {
		v.Add(p)
	}
}

// appendApply records the entry: the event, its row, and what it changes
// besides: the entry it supersedes, or the question an answer closes; then
// the ticket's updated_seq, and for a status, evidence or hand-off entry
// its unsummarised mark.
func appendApply(c *core.Cmd, in *api.EntryAppendIn, t *appendTarget) (*api.EntryAppendOut, error) {
	b := &in.Body
	id := clock.NewID(IDPrefix)
	state := api.EntryCurrent
	if b.Type == api.EntryQuestion || b.Type == api.EntryFinding {
		state = api.EntryOpen
	}
	supersede := t.replaced
	switch {
	case supersede == nil:
	case b.Type == api.EntryStatus && guardStatusSupersede.Off(),
		b.Type == api.EntryHandoff && guardHandoffSupersede.Off(),
		b.Type == api.EntryEvidence && guardEvidenceKey.Off():
		supersede = nil
	}
	body, marks := storedMarks(c, b.Body)
	pl := appendedPayload{Ticket: t.ref.Key, Type: b.Type, Body: body, Fields: t.fields, Confidence: b.Confidence,
		Evidence: nonNilRefs(b.Evidence), State: state, Ref: template.RefOf(t.tpl), Marks: marks, AsCoordinator: c.ActedForPeople()}
	ment, err := mentionsOf(c, body)
	if err != nil {
		return nil, err
	}
	pl.Mentions = ment.handles
	if b.Type == api.EntryQuestion && t.fields.Addressee == "" {
		if t.asks, err = asking(c, id, t.ref.ID, ment.able); err != nil {
			return nil, err
		}
		pl.GoesTo = t.asks.coordinators()
	}
	var no int64
	if b.Type == api.EntryFinding {
		no = t.next
		pl.Number = fmt.Sprintf("F%d", no)
	}
	if supersede != nil {
		pl.Supersedes = supersede.ID
	}
	qstate := ""
	if b.Type == api.EntryAnswer && t.target != nil && t.target.Type == api.EntryQuestion {
		qstate = t.target.State
		if t.closes {
			qstate = api.EntryAnswered
		}
		pl.QuestionState = qstate
	}
	aud, err := appendAudience(c, b.Type, t)
	if err != nil {
		return nil, err
	}
	aud = append(aud, ment.audience()...)
	event := EventAppended
	if t.event != "" {
		event = t.event
	}
	seq, err := c.Emit(core.EventIn{Type: event, ObjectType: ObjectType, ObjectID: id, VersionAfter: 1,
		TicketIDs: []string{t.ref.ID}, Payload: pl, Audience: aud})
	if err != nil {
		return nil, err
	}
	fields, err := canon.Marshal(t.fields)
	if err != nil {
		return nil, fmt.Errorf("entry fields: %w", err)
	}
	evidence, err := canon.Marshal(evidenceValues(b.Evidence))
	if err != nil {
		return nil, fmt.Errorf("entry evidence: %w", err)
	}
	by := c.Actor.ID
	// The entry it supersedes leaves current first, so the new one never
	// meets it in the unique index of current evidence per key (E6); its
	// superseded_by is set once the new row exists.
	if supersede != nil {
		res, err := c.Q.ExecContext(c.Ctx, `UPDATE entry SET state = 'superseded', closed_at = ?, closed_by = ?, version = version + 1,
			updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND state = ?`,
			c.Now, by, c.Now, by, c.WS, supersede.ID, supersede.State)
		if err := oneRow(res, err, supersede.ID); err != nil {
			return nil, err
		}
	}
	if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO entry (id, workspace_id, ticket_id, type, body, fields, confidence, evidence,
		evidence_key, addressee, target_entry_id, state, finding_no, created_seq, author_id, author_kind, author_session_id,
		author_connection_id, version, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`,
		id, c.WS, t.ref.ID, b.Type, body, string(fields), nullable(b.Confidence), string(evidence), nullable(t.fields.EvidenceKey),
		nullable(t.fields.Addressee), nullable(t.fields.Target), state, nullableInt(no), seq, by, c.Actor.Kind, c.Actor.SessionID,
		c.Actor.ConnectionID, c.Now, by, c.Now, by); err != nil {
		return nil, err
	}
	if err := ticket.CopyText(c, ticket.TextEntry, t.ref.ID, id); err != nil {
		return nil, err
	}
	if supersede != nil {
		if _, err := c.Q.ExecContext(c.Ctx, "UPDATE entry SET superseded_by = ? WHERE workspace_id = ? AND id = ?", id, c.WS, supersede.ID); err != nil {
			return nil, err
		}
	}
	if err := ment.record(c, id); err != nil {
		return nil, err
	}
	// The entry touches its ticket at its own event before the waits it
	// closes touch theirs at their later events, so the ticket's
	// updated_seq ends at the command's latest event.
	signal := b.Type == api.EntryStatus || b.Type == api.EntryEvidence || b.Type == api.EntryHandoff
	latest := !guardAnswerTouchLatest.Off()
	if latest {
		if err := ticket.Touch(c, t.ref.ID, seq, signal); err != nil {
			return nil, err
		}
	}
	// Only an answer that closes its question closes it (ruling 5): an
	// answer to a question already answered, withdrawn or superseded is a
	// reply, recorded with the question's state as it stands.
	if t.closes || (qstate == api.EntryAnswered && guardReplyAfterClose.Off()) {
		res, err := c.Q.ExecContext(c.Ctx, `UPDATE entry SET state = 'answered', resolution = ?, closed_at = ?, closed_by = ?,
			version = version + 1, updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND state = 'open'`,
			string(canon.MustMarshal(map[string]any{"entry": id})), c.Now, by, c.Now, by, c.WS, t.target.ID)
		if err := oneRow(res, err, t.target.ID); err != nil {
			return nil, err
		}
		// The answer that closes the question satisfies its waits, in the
		// same command (appendix A5).
		if err := questionMoved(c, t.target.ID, api.EntryAnswered, seq); err != nil {
			return nil, err
		}
	}
	// An open question a newer one supersedes ends its waits.
	if supersede != nil && supersede.Type == api.EntryQuestion && supersede.State == api.EntryOpen {
		if err := questionMoved(c, supersede.ID, api.EntrySuperseded, seq); err != nil {
			return nil, err
		}
	}
	if !latest {
		if err := ticket.Touch(c, t.ref.ID, seq, signal); err != nil {
			return nil, err
		}
	}
	// The attachments its body and evidence cite (ruling 34).
	if err := ticket.ResolveRefs(c, core.RefPlace{Object: RefObject, ID: id, Ticket: t.ref.Key}, "", map[string]string{"body": body},
		b.Evidence, len(b.Evidence) > 0, 0); err != nil {
		return nil, err
	}
	out := &api.EntryAppendOut{Entry: api.EntryRef{ID: id, Type: b.Type, State: state, Version: 1, QuestionState: qstate}, EventSeq: seq,
		Marks: marks, Assigned: t.assigned}
	if t.asks != nil && c.Actor.Kind == core.KindAgent {
		out.WentTo = wentTo(t.asks)
	}
	if no > 0 {
		out.Entry.Number = pl.Number
	}
	if supersede != nil {
		out.Entry.Supersedes = supersede.ID
	}
	// An agent's note where a question to it is open is kept, with a
	// warning naming the question and how to answer it (R209). Any agent's
	// note where a person's question is open warns answer_as_note, an agent
	// check, with the command that sends it as the answer (R306); it
	// replaces question_open when both name the same question. A note that
	// replies to any other entry than an open question answers none.
	var answer []problem.Violation
	var target string
	if b.Type == api.EntryNote && (t.target == nil || t.target.Type == api.EntryQuestion && t.target.open() || guardReplyQuiet.Off()) {
		open, asked, err := questionOpen(c, t.ref.ID)
		if err != nil {
			return nil, err
		}
		if answer, target, err = ticket.AnswerAsNote(c, t.ref.ID, t.ref.Key, body, wordsOf); err != nil {
			return nil, err
		}
		if asked == "" || asked != target {
			out.Warnings = append(out.Warnings, open...)
		}
	}
	// An attachment id its body names bare is kept, with a warning and the
	// line that cites it (R223.2).
	bare, err := ticket.BareWarning(c, []ticket.BareText{{Field: "body", Text: body}})
	if err != nil {
		return nil, err
	}
	out.Warnings = append(out.Warnings, bare...)
	// An agent's note or hand-off that asks a person is kept with a
	// warning giving the command that asks where people answer, or refused
	// where the workspace refuses it (R297).
	if b.Type == api.EntryNote || b.Type == api.EntryHandoff {
		texts := []ticket.BareText{{Field: "body", Text: body}}
		if b.Fields != nil {
			texts = append(texts, ticket.BareText{Field: "fields.stopped_at", Text: b.Fields.StoppedAt})
			for i, n := range b.Fields.Next {
				texts = append(texts, ticket.BareText{Field: fmt.Sprintf("fields.next[%d]", i), Text: n})
			}
		}
		asks, err := ticket.AskWarning(c, t.ref.ID, t.ref.Key, texts, target)
		if err != nil {
			return nil, err
		}
		// BAT-D50 B's working_unheld stays quiet for a reply to others: an
		// answer as a note, a mention, a note that replies to another's
		// entry, asks someone or sits under another's open question, and
		// what is written for whoever waits on the agent (BAT-49).
		reply := t.repliesToWait() || len(t.repliesTo(c)) > 0 && !guardReplyQuiet.Off() || len(answer) > 0 || len(ment.ids) > 0 || (b.Type == api.EntryNote && len(asks) > 0)
		if !reply && b.Type == api.EntryNote {
			var n int
			if err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM entry WHERE workspace_id = ? AND ticket_id = ?
				AND type = 'question' AND state = 'open' AND author_id <> ?`, c.WS, t.ref.ID, c.Actor.ID).Scan(&n); err != nil {
				return nil, err
			}
			reply = n > 0
		}
		// answer_as_note comes first, in the reply's agent-check slots and
		// as a refusal's code.
		asks = append(answer, asks...)
		if asks, err = ticket.AgentChecked(c, asks, RefObject, id, t.ref.ID); err != nil {
			return nil, err
		}
		out.Warnings = append(out.Warnings, asks...)
		// BAT-D50 B: work on a ticket the agent has not claimed, and a
		// note saying the work is done on a ticket not yet in review,
		// are kept with a warning; a reply to others is not work.
		w := ticket.FlowWrite{Kind: ticket.FlowNote, Text: body, Reply: reply}
		if b.Type == api.EntryHandoff {
			w.Kind = ticket.FlowHandoff
			for _, tx := range texts[1:] {
				w.Text += "\n" + tx.Text
			}
		}
		flow, err := ticket.FlowChecked(c, t.ref, w, RefObject, id)
		if err != nil {
			return nil, err
		}
		out.Warnings = append(out.Warnings, flow...)
	}
	// A handle that names no member is kept as text, with a warning.
	// An agent's question that offers a person choices is kept with a
	// warning giving the decision.raise that asks it where people choose,
	// or refused where the workspace refuses it (BAT-227). One that names
	// no one and went to agents offers a person none.
	if b.Type == api.EntryQuestion && (t.asks == nil || t.asks.toPerson()) {
		addr := t.fields.Addressee
		if t.assigned != nil && guardAssignBeforeChoices.Off() {
			addr = ""
		}
		choices, err := ticket.ChoicesAsQuestion(c, t.ref.ID, t.ref.Key, id, body, addr)
		if err != nil {
			return nil, err
		}
		if choices, err = ticket.AgentChecked(c, choices, RefObject, id, t.ref.ID); err != nil {
			return nil, err
		}
		out.Warnings = append(out.Warnings, choices...)
	}
	out.Warnings = append(out.Warnings, ment.warning(c.WSKey, "body")...)
	unheard, err := t.unheard(c, b.Type, ment.unknown)
	if err != nil {
		return nil, err
	}
	out.Warnings = append(out.Warnings, unheard...)
	if b.Type == api.EntryAnswer {
		untold, err := asReadUntold(c, t.target, t.fields.AsRead)
		if err != nil {
			return nil, err
		}
		out.Warnings = append(out.Warnings, untold...)
	}
	return out, nil
}

func nonNilRefs(r []api.EvidenceRef) []api.EvidenceRef {
	if r == nil {
		return []api.EvidenceRef{}
	}
	return r
}

// evidenceValues is evidence as plain JSON values, for the stored column.
func evidenceValues(refs []api.EvidenceRef) []any {
	out := []any{}
	for _, r := range refs {
		m := map[string]any{}
		if r.URL != "" {
			m["url"] = r.URL
		}
		if r.URLKind != "" {
			m["url_kind"] = r.URLKind
		}
		if r.Entry != "" {
			m["entry"] = r.Entry
		}
		if r.Attachment != "" {
			m["attachment"] = r.Attachment
		}
		out = append(out, m)
	}
	return out
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullableInt(n int64) any {
	if n == 0 {
		return nil
	}
	return n
}

// oneRow checks that a conditional update changed exactly one row. Under
// the workspace lock, after the version check, anything else is a bug.
func oneRow(res interface{ RowsAffected() (int64, error) }, err error, id string) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("entry %s: the conditional update changed %d rows", id, n)
	}
	return nil
}

// RefObject is the object attachment_ref names an entry's places under:
// body and evidence[i].
const RefObject = "entry"
