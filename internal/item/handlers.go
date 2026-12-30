package item

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/decision"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// The operations on items (slice 2c plan, section 2): item.add,
// item.update, item.get and item.list, each named under its ticket's key.

var (
	guardItemOwner = guard.Declare("item_owner",
		"anyone ticks or changes an item, not only its owner, a holder of its role or a human")
	guardItemIdentical = guard.Declare("item_identical",
		"an identical open item, after folding case and spaces, is added again rather than returned")
	guardItemSimilar = guard.Declare("item_similar",
		"an item much like an open one is added without naming it under similar")
	guardItemAssumed = guard.Declare("item_assumed",
		"an agent's done without evidence is stored as it was sent, not as assumed")
	guardTooManyItems = guard.Declare("too_many_items",
		"a ticket takes more than 50 open items")
)

// addTarget is what item.add's phases share.
type addTarget struct {
	ref              *ticket.Ref
	owner            string
	sourceDecisionID string
	sourceEntryID    string
	existing         *item
	similar          []string
	open             []*item
	probs            []*problem.Problem
}

func addHandler() core.Write[api.ItemAddIn, addTarget, api.ItemAddOut] {
	return core.Write[api.ItemAddIn, addTarget, api.ItemAddOut]{
		Load: func(c *core.Cmd, in *api.ItemAddIn) (*addTarget, error) {
			ref, err := ticket.LoadRef(c, in.Key)
			if err != nil {
				return nil, err
			}
			t := &addTarget{ref: ref}
			b := &in.Body
			t.owner = b.Owner
			if t.owner == "" {
				t.owner = c.Actor.Handle
			}
			if p, err := checkOwner(c, t.owner); err != nil {
				return nil, err
			} else if p != nil {
				t.probs = append(t.probs, p)
			}
			if b.SourceDecision != "" {
				if t.sourceDecisionID, err = decision.IDOf(c.Ctx, c.Q, c.WS, c.WSKey, b.SourceDecision); err != nil {
					return nil, err
				}
				if t.sourceDecisionID == "" {
					p := problem.InvalidReference(fmt.Sprintf("%s is no decision of %s.", b.SourceDecision, c.WSKey),
						"Name a decision of this workspace, as PA-D7, or leave source_decision out.")
					p.Field = "source_decision"
					t.probs = append(t.probs, p)
				} else if err := c.Q.QueryRowContext(c.Ctx, `SELECT COALESCE(MAX(id), '') FROM entry WHERE workspace_id = ? AND ticket_id = ?
					AND type = 'decision' AND fields LIKE ?`, c.WS, ref.ID, "%\"decision\":\""+b.SourceDecision+"\"%").Scan(&t.sourceEntryID); err != nil {
					return nil, err
				}
			}
			probs, err := ticket.CheckEvidence(c.Ctx, c.Q, c.WS, ref.ID, b.Confidence, b.Evidence, "evidence", "confidence")
			if err != nil {
				return nil, err
			}
			t.probs = append(t.probs, probs...)
			if t.open, err = ofTicket(c.Ctx, c.Q, c.WS, ref.ID, api.ItemOpen); err != nil {
				return nil, err
			}
			if !guardItemIdentical.Off() {
				for _, it := range t.open {
					if fold(it.Text) == fold(b.Text) {
						t.existing = it
						break
					}
				}
			}
			if t.existing == nil && !guardItemSimilar.Off() {
				words := tokens(b.Text)
				for _, it := range t.open {
					if len(t.similar) < 2 && overlap(words, tokens(it.Text)) >= SimilarOverlap {
						t.similar = append(t.similar, it.ID)
					}
				}
			}
			return t, nil
		},
		Rules: func(c *core.Cmd, in *api.ItemAddIn, t *addTarget, v *core.Violations) {
			for _, p := range t.probs {
				v.Add(p)
			}
			if t.existing != nil {
				return
			}
			if workflow.Blank(in.Body.Text) {
				v.Add(problem.Validation("text", "An item says what is to be done in text."))
			}
			if p := detailTooLarge("detail", in.Body.Detail); p != nil {
				v.Add(p)
			}
			if t.ref.Category == workflow.CategoryDone || t.ref.Category == workflow.CategoryClosed {
				v.Add(problem.TicketClosed(t.ref.Stands() + ": a closed ticket takes no item."))
			}
			if len(t.open) >= api.ItemsOpenMax && !guardTooManyItems.Off() {
				v.Add(problem.TooManyItems(fmt.Sprintf("%s already has %d open items, the most a ticket may have.", t.ref.Key, len(t.open))))
			}
		},
		Apply: func(c *core.Cmd, in *api.ItemAddIn, t *addTarget) (*api.ItemAddOut, error) {
			if t.existing != nil {
				return &api.ItemAddOut{Item: ack(t.existing), Existing: true, EventSeq: t.existing.CreatedSeq}, nil
			}
			b := &in.Body
			steps, err := stepWarnings(c, t.ref, "text", &b.Text, "done_when", &b.DoneWhen)
			if err != nil {
				return nil, err
			}
			it := &item{ID: clock.NewID(IDPrefix), TicketID: t.ref.ID, TicketKey: t.ref.Key, Text: b.Text, State: api.ItemOpen, Owner: t.owner,
				DoneWhen: b.DoneWhen, Detail: b.Detail, Confidence: b.Confidence, Evidence: nonNil(b.Evidence), SourceDecisionID: t.sourceDecisionID,
				SourceEntryID: t.sourceEntryID, Version: 1, CreatedAt: c.Now, CreatedBy: c.Actor.ID}
			it.Position = int64(b.Position)
			if it.Position == 0 {
				var max int64
				for _, o := range t.open {
					if o.Position > max {
						max = o.Position
					}
				}
				it.Position = max + 1
			}
			// The members its detail mentions are told (R390).
			ments, err := mentionsAdded(c, "", it.Detail)
			if err != nil {
				return nil, err
			}
			seq, err := insertItem(c, it, b.SourceDecision, ments.audience()...)
			if err != nil {
				return nil, err
			}
			if err := ments.record(c, it.ID, 1, seq); err != nil {
				return nil, err
			}
			out := &api.ItemAddOut{Item: ack(it), Similar: t.similar, EventSeq: seq}
			if vague(c, it) {
				out.Hint = HintVague
			}
			// A step written plainly (BAT-143): warned, never refused. Its
			// detail is the place for code words, so it is not warned, but
			// a handle in it naming no member is (R390).
			out.Warnings = append(plainWarnings("text", "The text", it.Text), plainWarnings("done_when", "Done when", it.DoneWhen)...)
			out.Warnings = append(out.Warnings, ments.warning(c.WSKey, "detail")...)
			out.Warnings = append(out.Warnings, steps...)
			if err := ticket.AgentWarned(c, steps, "item", it.ID, t.ref.ID); err != nil {
				return nil, err
			}
			return out, nil
		},
	}
}

// insertItem records a new open item in command c: its item.added event,
// addressed to its owner, its ticket's assignees and mentioned (the
// members its detail mentions), its row and the ticket's touch. It sets
// the item's sequence numbers and returns its event's.
func insertItem(c *core.Cmd, it *item, sourceDecision string, mentioned ...string) (int64, error) {
	aud, err := audience(c, it.Owner, it.TicketID)
	if err != nil {
		return 0, err
	}
	aud = append(aud, mentioned...)
	pl := addedPayload{Ticket: it.TicketKey, Text: it.Text, Owner: it.Owner, DoneWhen: it.DoneWhen, Confidence: it.Confidence,
		Evidence: it.Evidence, SourceDecision: sourceDecision, SourceEntry: it.SourceEntryID, SourceItem: it.SourceItem, Position: it.Position,
		Detail: it.Detail}
	seq, err := c.Emit(core.EventIn{Type: EventAdded, ObjectType: ObjectType, ObjectID: it.ID, VersionAfter: 1,
		TicketIDs: []string{it.TicketID}, Payload: pl, Audience: aud})
	if err != nil {
		return 0, err
	}
	ev, err := canon.Marshal(evidenceValues(it.Evidence))
	if err != nil {
		return 0, fmt.Errorf("item evidence: %w", err)
	}
	if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO item (id, workspace_id, ticket_id, text, state, owner, done_when, detail, confidence,
		evidence, source_decision_id, source_entry_id, source_item, position, touched_seq, created_seq, version, created_at, created_by,
		updated_at, updated_by) VALUES (?, ?, ?, ?, 'open', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`,
		it.ID, c.WS, it.TicketID, it.Text, nullString(it.Owner), nullString(it.DoneWhen), nullString(it.Detail), nullString(it.Confidence), string(ev),
		nullString(it.SourceDecisionID), nullString(it.SourceEntryID), nullString(it.SourceItem), it.Position, seq, seq, c.Now, c.Actor.ID,
		c.Now, c.Actor.ID); err != nil {
		return 0, err
	}
	if err := ticket.CopyText(c, ticket.TextItem, it.TicketID, it.ID); err != nil {
		return 0, err
	}
	if err := ticket.Touch(c, it.TicketID, seq, false); err != nil {
		return 0, err
	}
	it.CreatedSeq, it.TouchedSeq = seq, seq
	if len(it.Evidence) > 0 {
		if err := ticket.ResolveRefs(c, core.RefPlace{Object: RefObject, ID: it.ID, Ticket: it.TicketKey}, "", nil, it.Evidence, true, 0); err != nil {
			return 0, err
		}
	}
	return seq, nil
}

// Seed adds a template checklist's items to a ticket its command creates,
// in order, each with what done means, owned by owner: the ticket's first
// assignee, or its creator (F7, BAT-65).
func (source) Seed(c *core.Cmd, t *ticket.Ref, owner string, items []api.TemplateItem) ([]string, error) {
	var ids []string
	for i, x := range items {
		it := &item{ID: clock.NewID(IDPrefix), TicketID: t.ID, TicketKey: t.Key, Text: x.Text, State: api.ItemOpen, Owner: owner,
			DoneWhen: x.DoneWhen, Evidence: []api.EvidenceRef{}, Position: int64(i + 1), Version: 1, CreatedAt: c.Now, CreatedBy: c.Actor.ID}
		if _, err := insertItem(c, it, ""); err != nil {
			return nil, err
		}
		ids = append(ids, it.ID)
	}
	return ids, nil
}

// HintVague is item.add's hint for an agent's item that does not say what
// done means and starts as work without an end does (F7).
const HintVague = "item_vague"

// vagueStarts are the openings of an item that names work without its end.
var vagueStarts = []string{"look into", "investigate", "clean up", "improve"}

var guardItemVague = guard.Declare("item_vague",
	"an agent's item with no done_when that starts \"investigate\" or the like gets no hint")

// vague reports whether an agent's item gets the item_vague hint: no
// done_when, and its text starts "look into", "investigate", "clean up" or
// "improve". It is a hint, never a refusal.
func vague(c *core.Cmd, it *item) bool {
	if guardItemVague.Off() || c.Actor.Kind != core.KindAgent || strings.TrimSpace(it.DoneWhen) != "" {
		return false
	}
	text := fold(it.Text)
	for _, s := range vagueStarts {
		if strings.HasPrefix(text, s) {
			return true
		}
	}
	return false
}

// SimilarOverlap is the token-set overlap at which item.add names an open
// item as similar (F1): the words both share over the words either has.
const SimilarOverlap = 0.8

// fold is an item's text compared for an identical item: case folded and
// runs of space made one.
func fold(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

var wordSplit = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// tokens is the set of an item's words, case folded.
func tokens(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range wordSplit.Split(strings.ToLower(s), -1) {
		if w != "" && strings.IndexFunc(w, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0 {
			out[w] = true
		}
	}
	return out
}

// overlap is two word sets' shared words over their union.
func overlap(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	shared := 0
	for w := range a {
		if b[w] {
			shared++
		}
	}
	return float64(shared) / float64(len(a)+len(b)-shared)
}

// checkOwner checks an item's owner: a member's handle (422 not_member
// otherwise), role:<label> that a member who can act holds (422
// invalid_reference otherwise), or ticket:holder, whoever holds the ticket
// (ruling 19), which needs no one to hold it now.
func checkOwner(c *core.Cmd, owner string) (*problem.Problem, error) {
	if owner == ticket.HolderOwner {
		return nil, nil
	}
	if label, ok := strings.CutPrefix(owner, "role:"); ok {
		rows, err := c.Q.QueryContext(c.Ctx, `SELECT m.role_labels FROM membership m JOIN actor p ON p.id = m.actor_id
			WHERE m.workspace_id = ? AND m.access <> 'viewer' AND p.disabled_at IS NULL`, c.WS)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var raw string
			if err := rows.Scan(&raw); err != nil {
				return nil, err
			}
			var held []string
			_ = json.Unmarshal([]byte(raw), &held)
			for _, h := range held {
				if h == label {
					return nil, rows.Err()
				}
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		p := problem.InvalidReference(fmt.Sprintf("No member of %s who can act holds the role %s, so no one could tick the item.", c.WSKey, label),
			"Name a member's handle, or a role a member holds, as the owner.")
		p.Field = "owner"
		return p, nil
	}
	var n int
	if err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM membership m JOIN actor p ON p.id = m.actor_id WHERE m.workspace_id = ? AND p.handle = ?`,
		c.WS, owner).Scan(&n); err != nil {
		return nil, err
	}
	if n == 0 {
		p := problem.New(problem.CodeNotMember, fmt.Sprintf("%s is not a member of %s, so it cannot own an item here.", owner, c.WSKey), "")
		p.Field = "owner"
		return p, nil
	}
	return nil, nil
}

// ack names an item in an acknowledgement.
func ack(it *item) api.ItemAck { return api.ItemAck{ID: it.ID, State: it.State, Version: it.Version} }

// updateTarget is what item.update's phases share.
type updateTarget struct {
	ref   *ticket.Ref
	it    *item
	f     fields
	state string
	probs []*problem.Problem
}

// newUpdate is item.update's target for in on item it of ticket ref: the
// state it moves to and the fields it sets.
func newUpdate(ref *ticket.Ref, it *item, in *api.ItemUpdateIn) *updateTarget {
	t := &updateTarget{ref: ref, it: it, state: in.Body.State}
	if t.state == "" {
		t.state = t.it.State
	}
	if f := in.Body.Fields; f != nil {
		t.f = fields{Text: f.Text, Owner: f.Owner, DoneWhen: f.DoneWhen, Detail: f.Detail, Position: int64(f.Position), Evidence: f.Evidence}
		if f.Confidence != "" {
			conf := f.Confidence
			t.f.Confidence = &conf
		}
	}
	return t
}

// checkRedacted refuses text_redacted an update that writes over a text of
// the item a redaction replaced, unless it says over_redacted. A drop's
// reason is never written over: only an item not dropped takes one.
func (t *updateTarget) checkRedacted(c *core.Cmd, over bool) error {
	var rs []core.Rewrite
	add := func(field, old string, to *string) {
		if to != nil {
			rs = append(rs, core.Rewrite{Field: "fields." + field, Old: old, New: *to})
		}
	}
	add("text", t.it.Text, t.f.Text)
	add("done_when", t.it.DoneWhen, t.f.DoneWhen)
	add("detail", t.it.Detail, t.f.Detail)
	if t.f.Evidence != nil {
		rs = append(rs, core.Rewrite{Field: "fields.evidence", Old: t.it.Evidence, New: *t.f.Evidence})
	}
	return c.CheckRedacted(core.Rewrites{What: "Item " + t.it.ID + " of " + t.ref.Key, Over: over, Event: EventUpdated, Record: c.RedactedEvent(t.it.ID), Texts: rs})
}

// tag is the evidence and confidence the item holds once t applies.
func (t *updateTarget) tag() ([]api.EvidenceRef, string) {
	evidence, conf := t.it.Evidence, t.it.Confidence
	if t.f.Evidence != nil {
		evidence = *t.f.Evidence
	}
	if t.f.Confidence != nil {
		conf = *t.f.Confidence
	}
	return evidence, conf
}

// updateChecks are item.update's checks of its input that need neither
// who sends it nor when (R364): the owner is a member or a role one
// holds, the evidence names this ticket's entries and a verified tag
// carries some, the ticket is open, a drop says why, and the text is not
// blank. item.update runs them (Load, then Rules); proposal.create of
// item.update runs them when it is filed (checkProposed).
func updateChecks(c *core.Cmd, in *api.ItemUpdateIn, t *updateTarget) ([]*problem.Problem, error) {
	var out []*problem.Problem
	f := in.Body.Fields
	if f != nil && f.Owner != nil {
		p, err := checkOwner(c, *f.Owner)
		if err != nil {
			return nil, err
		}
		if p != nil {
			p.Field = "fields.owner"
			out = append(out, p)
		}
	}
	evidence, conf := t.tag()
	probs, err := ticket.CheckEvidence(c.Ctx, c.Q, c.WS, t.ref.ID, conf, evidence, "fields.evidence", "fields.confidence")
	if err != nil {
		return nil, err
	}
	out = append(out, probs...)
	if t.ref.Category == workflow.CategoryDone || t.ref.Category == workflow.CategoryClosed {
		out = append(out, problem.TicketClosed(t.ref.Stands()+": its items change only once it is reopened."))
	}
	if t.state == api.ItemDropped && t.it.State != api.ItemDropped && workflow.Blank(in.Body.Reason) {
		p := problem.New(problem.CodeRequiredFieldsMissing, "Dropping an item says why, in reason.", "Resend with a reason.")
		p.Field = "reason"
		p.Violations = []problem.Violation{{Code: problem.CodeRequiredFieldsMissing, Field: "reason", Detail: "Dropping an item says why."}}
		out = append(out, p)
	}
	if f != nil && f.Text != nil && workflow.Blank(*f.Text) {
		out = append(out, problem.Validation("fields.text", "An item says what is to be done in text."))
	}
	if f != nil && f.Detail != nil {
		if p := detailTooLarge("fields.detail", *f.Detail); p != nil {
			out = append(out, p)
		}
	}
	return out, nil
}

var guardItemDetailCap = guard.Declare("item_detail_cap",
	"an item's detail is kept whatever its size in bytes")

// detailTooLarge refuses a step's detail over 4,096 bytes of UTF-8 (413
// too_large): the schema counts characters, the cap is in bytes, as a
// decision's context.
func detailTooLarge(field, detail string) *problem.Problem {
	if len(detail) <= api.ItemDetailMax || guardItemDetailCap.Off() {
		return nil
	}
	p := problem.TooLarge(fmt.Sprintf("The detail is %d bytes; it is at most %d bytes of UTF-8.", len(detail), api.ItemDetailMax))
	p.Field = field
	p.Fix = "Shorten it, or put the rest in the ticket made from the step."
	return p
}

// checkProposed checks a proposal of item.update when it is filed
// (R364): updateChecks on the item as it stands, judged as its approval,
// a person's, judges them, so an agent's done without evidence is not
// stored assumed (F2). A ticket or item the workspace does not hold is the
// proposal's own invalid_reference.
func checkProposed(c *core.Cmd, in any) ([]*problem.Problem, error) {
	m, ok := in.(*api.ItemUpdateIn)
	if !ok {
		return nil, fmt.Errorf("an item.update proposal's input is %T", in)
	}
	ref, err := ticket.LoadRef(c, m.Key)
	var nf *problem.Problem
	if errors.As(err, &nf) && nf.Code == problem.CodeNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	it, err := itemOf(c, ref, m.ID)
	if err != nil || it == nil {
		return nil, err
	}
	ps, err := updateChecks(c, m, newUpdate(ref, it, m))
	if err != nil {
		return nil, err
	}
	for i, p := range ps {
		ps[i] = core.OnApproval(p)
	}
	return ps, nil
}

// itemOf reads item id of ticket ref; nil when the ticket holds none.
func itemOf(c *core.Cmd, ref *ticket.Ref, id string) (*item, error) {
	got, err := list(c.Ctx, c.Q, "SELECT "+columns+from+" WHERE i.workspace_id = ? AND i.ticket_id = ? AND i.id = ?", c.WS, ref.ID, id)
	if err != nil || len(got) == 0 {
		return nil, err
	}
	return got[0], nil
}

func updateHandler() core.Write[api.ItemUpdateIn, updateTarget, api.ItemUpdateOut] {
	return core.Write[api.ItemUpdateIn, updateTarget, api.ItemUpdateOut]{
		Load: func(c *core.Cmd, in *api.ItemUpdateIn) (*updateTarget, error) {
			ref, err := ticket.LoadRef(c, in.Key)
			if err != nil {
				return nil, err
			}
			it, err := itemOf(c, ref, in.ID)
			if err != nil {
				return nil, err
			}
			if it == nil {
				return nil, problem.NotFound("Item " + in.ID)
			}
			c.SetTarget(ObjectType, in.ID, "Item "+in.ID)
			t := newUpdate(ref, it, in)
			// An agent's done without evidence is stored assumed (F2).
			if evidence, conf := t.tag(); t.state == api.ItemDone && c.Actor.Kind != core.KindHuman && len(evidence) == 0 && conf != api.ConfidenceAssumed && !guardItemAssumed.Off() {
				assumed := api.ConfidenceAssumed
				t.f.Confidence = &assumed
			}
			if t.probs, err = updateChecks(c, in, t); err != nil {
				return nil, err
			}
			return t, nil
		},
		// Stage 7: the owner, a holder of its role, or a human (P-25).
		Authorize: func(c *core.Cmd, in *api.ItemUpdateIn, t *updateTarget) error {
			if guardItemOwner.Off() || c.Actor.Kind == core.KindHuman {
				return nil
			}
			if mine, err := owns(c, t.it.Owner, t.ref.ID); err != nil || mine {
				return err
			}
			who := problem.WhoCan{Kind: "", Actors: []string{}}
			if label, ok := strings.CutPrefix(t.it.Owner, "role:"); ok {
				who.Roles = []string{label}
			} else if t.it.Owner != "" && t.it.Owner != ticket.HolderOwner {
				who.Actors = append(who.Actors, t.it.Owner)
			}
			humans := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Access: []string{"admin", "member"}})
			for _, h := range humans.Actors {
				if len(who.Actors) < core.MaxWhoCan && h != t.it.Owner {
					who.Actors = append(who.Actors, h)
				}
			}
			p := problem.NotItemOwner(fmt.Sprintf("Item %s is %s's; %s may not change it. Its owner, a holder of its role, or a person may.",
				t.it.ID, ownerText(t.it.Owner), c.Actor.Handle), who)
			// An agent proposes the change, for a person to approve
			// (BAT-65).
			if c.Actor.Kind == core.KindAgent {
				p.Fix = fmt.Sprintf("Leave it to its owner, or propose the change: proposal.create of item.update (POST /v1/workspaces/%s/proposals, "+
					`with "params": {"key": %q, "id": %q} and this body), which needs the propose scope; a person approves it under Approve.`, c.WSKey, t.ref.Key, t.it.ID)
			}
			return c.Refuse(p)
		},
		Version: func(c *core.Cmd, in *api.ItemUpdateIn, t *updateTarget) error {
			if err := c.CheckVersion(in.Body.ExpectedVersion, t.it.Version, ack(t.it)); err != nil {
				return err
			}
			return t.checkRedacted(c, in.Body.OverRedacted)
		},
		// updateChecks, which Load ran.
		Rules: func(c *core.Cmd, in *api.ItemUpdateIn, t *updateTarget, v *core.Violations) {
			for _, p := range t.probs {
				v.Add(p)
			}
		},
		Apply: func(c *core.Cmd, in *api.ItemUpdateIn, t *updateTarget) (*api.ItemUpdateOut, error) {
			// The members the new detail mentions that it did not are told
			// (R390).
			ments := &detailMentions{}
			if t.f.Detail != nil {
				var err error
				if ments, err = mentionsAdded(c, t.it.Detail, *t.f.Detail); err != nil {
					return nil, err
				}
				t.f.Mentioned = ments.audience()
			}
			steps, err := stepWarnings(c, t.ref, "fields.text", t.f.Text, "fields.done_when", t.f.DoneWhen)
			if err != nil {
				return nil, err
			}
			was := t.it.State
			seq, err := change(c, t.it, t.state, in.Body.Reason, &t.f, 0)
			if err != nil {
				return nil, err
			}
			if seq == 0 {
				seq = t.it.TouchedSeq
			} else if err := ments.record(c, t.it.ID, t.it.Version, seq); err != nil {
				return nil, err
			}
			out := &api.ItemUpdateOut{Item: ack(t.it), EventSeq: seq}
			out.Warnings = ments.warning(c.WSKey, "fields.detail")
			// The text and done_when the change sets, as written (BAT-143).
			if f := t.f.Text; f != nil {
				out.Warnings = append(out.Warnings, plainWarnings("fields.text", "The text", *f)...)
			}
			if f := t.f.DoneWhen; f != nil {
				out.Warnings = append(out.Warnings, plainWarnings("fields.done_when", "Done when", *f)...)
			}
			out.Warnings = append(out.Warnings, steps...)
			if err := ticket.AgentWarned(c, steps, "item", t.it.ID, t.ref.ID); err != nil {
				return nil, err
			}
			if t.state != was && (t.state == api.ItemDropped || t.state == api.ItemDone) {
				w, err := madeFromWarning(c, t.ref, t.it.ID, t.state, "state")
				if err != nil {
					return nil, err
				}
				out.Warnings = append(out.Warnings, w...)
			}
			return out, nil
		},
	}
}

// owns reports whether the command's actor owns an item of ticket
// ticketID: its handle, a role it acts with (an agent's acting role), or
// ticket:holder while it holds the ticket. ticket.update's move of a held
// ticket onto a step judges the step by the same rule (R405).
func owns(c *core.Cmd, owner, ticketID string) (bool, error) {
	return ticket.OwnsItem(c, owner, ticketID)
}

// Changers says which agents may change item id of ticket number in
// workspace ws, as item.update's Authorize judges them (owns), read once
// for them all. No one may change an item that is not there.
func Changers(ctx context.Context, q store.Queryer, ws, number int64, id string) (func(*core.Actor) bool, error) {
	var owner, tk string
	err := q.QueryRowContext(ctx, `SELECT i.owner, i.ticket_id FROM item i JOIN ticket t ON t.workspace_id = i.workspace_id AND t.id = i.ticket_id
		WHERE i.workspace_id = ? AND i.id = ? AND t.number = ?`, ws, id, number).Scan(&owner, &tk)
	if store.IsNoRows(err) {
		return func(*core.Actor) bool { return false }, nil
	}
	if err != nil {
		return nil, err
	}
	if guardItemOwner.Off() {
		return func(*core.Actor) bool { return true }, nil
	}
	return ticket.ItemOwners(ctx, q, ws, owner, tk)
}

func ownerText(owner string) string {
	if owner == "" {
		return "no one"
	}
	if owner == ticket.HolderOwner {
		return "the ticket's holder"
	}
	return owner
}

// viewOf is an item whole, as item.get gives it.
func viewOf(ctx context.Context, q store.Queryer, ws int64, it *item) (api.ItemView, error) {
	v := api.ItemView{ID: it.ID, Ticket: it.TicketKey, Text: it.Text, State: it.State, Owner: it.Owner, DoneWhen: it.DoneWhen, Detail: it.Detail,
		Unverified: it.unverified(), Confidence: it.Confidence, Evidence: it.Evidence, Position: int(it.Position), DropReason: it.DropReason,
		TouchedSeq: it.TouchedSeq, Version: it.Version, SourceItem: it.SourceItem}
	var err error
	if it.SourceDecisionID != "" {
		if v.SourceDecision, err = decisionKey(ctx, q, ws, it.SourceDecisionID); err != nil {
			return v, err
		}
	}
	if v.Added, err = ticket.ChangedAt(ctx, q, ws, it.CreatedSeq, it.CreatedAt); err != nil {
		return v, err
	}
	if it.State != api.ItemOpen {
		var seq int64
		if err := q.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ? AND object_id = ? AND type || '' = ?`,
			ws, it.ID, EventUpdated).Scan(&seq); err != nil {
			return v, err
		}
		closed, err := ticket.ChangedAt(ctx, q, ws, seq, it.ClosedAt)
		if err != nil {
			return v, err
		}
		v.Closed = &closed
	}
	return v, nil
}

// getItem is item.get: one item whole.
func getItem(ctx context.Context, c *core.ReadCmd, in *api.ItemGetIn) (*api.ItemGetOut, error) {
	var out *api.ItemGetOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		ref, err := ticket.ReadRef(ctx, q, c.WS, in.Key)
		if err != nil {
			return err
		}
		got, err := list(ctx, q, "SELECT "+columns+from+" WHERE i.workspace_id = ? AND i.ticket_id = ? AND i.id = ?", c.WS, ref.ID, in.ID)
		if err != nil {
			return err
		}
		if len(got) == 0 {
			return problem.NotFound("Item " + in.ID)
		}
		v, err := viewOf(ctx, q, c.WS, got[0])
		if err != nil {
			return err
		}
		made, err := ticket.StepTickets(ctx, q, c.WS, c.WSKey, ref, []string{got[0].ID})
		if err != nil {
			return err
		}
		v.MadeTickets, v.MadeCount = firstOf(made[got[0].ID], madeFromNamed), len(made[got[0].ID])
		var head int64
		if err := q.QueryRowContext(ctx, "SELECT event_seq FROM workspace WHERE id = ?", c.WS).Scan(&head); err != nil {
			return err
		}
		out = &api.ItemGetOut{Item: v, AsOfSeq: head}
		if out.Refs, err = ticket.Refs(ctx, q, c.WS, RefObject, []string{got[0].ID}, ticket.RefIDsOf(nil, got[0].Evidence), core.RefsFull); err != nil {
			return err
		}
		return nil
	})
	return out, err
}

// RowBudget bounds an item.list row (appendix C2; slice 2c plan, section
// 5).
const RowBudget = api.ItemRowMax

var guardItemFit = guard.Declare("item_fit",
	"item rows and the view's items block are sent whole, whatever their size")

// madeRowNamed is how many tickets made from a step an item.list row
// names, within RowBudget.
const madeRowNamed = 3

// firstOf is keys' first n, nil for none.
func firstOf(keys []string, n int) []string {
	if len(keys) > n {
		return keys[:n:n]
	}
	return keys
}

// Row is one item as a row of item.list shows it, within RowBudget, with
// the tickets made from it, madeRowNamed and a count: the owner cut to
// core.NameBytes, then done_when, then the text, to fit.
func Row(it *item, made []string) api.ItemRow {
	r := api.ItemRow{ID: it.ID, Text: it.Text, State: it.State, Owner: it.Owner, DoneWhen: it.DoneWhen, Unverified: it.unverified(),
		Position: int(it.Position), Version: it.Version, HasDetail: it.Detail != "", MadeTickets: firstOf(made, madeRowNamed), MadeCount: len(made)}
	if guardItemFit.Off() || core.EncodedLen(r) <= RowBudget {
		return r
	}
	r.Truncated = true
	r.Owner, _ = core.CutText(r.Owner, core.NameBytes)
	for _, s := range []*string{&r.DoneWhen, &r.Text} {
		for over := core.EncodedLen(r) - RowBudget; over > 0 && *s != ""; over = core.EncodedLen(r) - RowBudget {
			keep := core.EncodedLen(*s) - 2 - over
			if keep < 0 {
				keep = 0
			}
			cut, _ := core.CutText(*s, keep)
			if cut == *s || keep == 0 {
				*s = ""
				break
			}
			*s = cut
		}
	}
	return r
}

// listItems is item.list: a ticket's items by position, open ones by
// default, filtered by owner, in pages of up to limit rows or 8 KB.
func listItems(ctx context.Context, c *core.ReadCmd, in *api.ItemListIn) (*api.ItemListOut, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	after := ""
	if in.Cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(in.Cursor)
		parts := strings.SplitN(string(raw), "|", 4)
		if err != nil || len(parts) != 4 || parts[0] != in.Key || parts[1] != in.State || parts[2] != in.Owner {
			return nil, problem.Validation("cursor", "The cursor is not one this server issued for this ticket and filters; start again without it.")
		}
		after = parts[3]
	}
	var out *api.ItemListOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		ref, err := ticket.ReadRef(ctx, q, c.WS, in.Key)
		if err != nil {
			return err
		}
		var head int64
		if err := q.QueryRowContext(ctx, "SELECT event_seq FROM workspace WHERE id = ?", c.WS).Scan(&head); err != nil {
			return err
		}
		state := in.State
		if state == "" {
			state = api.ItemOpen
		}
		if state == "all" {
			state = ""
		}
		all, err := ofTicket(ctx, q, c.WS, ref.ID, state)
		if err != nil {
			return err
		}
		owner, err := ownerFilter(ctx, q, c, in.Owner, ref.ID)
		if err != nil {
			return err
		}
		var hits []*item
		for _, it := range all {
			if owner == nil || owner(it.Owner) {
				hits = append(hits, it)
			}
		}
		out = &api.ItemListOut{Items: []api.ItemRow{}, Total: len(hits), AsOfSeq: head}
		start := 0
		if after != "" {
			for start < len(hits) && hits[start].ID != after {
				start++
			}
			start++
		}
		if start > len(hits) {
			start = len(hits)
		}
		page := hits[start:]
		more := len(page) > limit
		if more {
			page = page[:limit]
		}
		ids := make([]string, 0, len(page))
		for _, it := range page {
			ids = append(ids, it.ID)
		}
		made, err := ticket.StepTickets(ctx, q, c.WS, c.WSKey, ref, ids)
		if err != nil {
			return err
		}
		rows := make([]api.ItemRow, 0, len(page))
		for _, it := range page {
			rows = append(rows, Row(it, made[it.ID]))
		}
		fill := func(p *api.ItemListOut, k int) {
			p.Items, p.NextCursor = rows[:k], ""
			if k < len(rows) || more {
				p.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(strings.Join([]string{in.Key, in.State, in.Owner, page[k-1].ID}, "|")))
			}
		}
		n := core.FitPage(len(rows), core.PageBudget, func(k int) int {
			p := *out
			fill(&p, k)
			return core.EncodedLen(&p)
		})
		if n > 0 {
			fill(out, n)
		}
		return nil
	})
	return out, err
}

// ownerFilter is item.list's owner on ticket ticketID: me (the caller's
// handle, a role it acts with, or ticket:holder while it holds the
// ticket), actor:<handle>, role:<label> or ticket:holder; nil for none.
func ownerFilter(ctx context.Context, q store.Queryer, c *core.ReadCmd, f, ticketID string) (func(string) bool, error) {
	switch {
	case f == "":
		return nil, nil
	case f == "me":
		// One definition of mine for item.list, the snapshot's items
		// first and settle_items (R176).
		return ticket.MineOn(ctx, q, c.WS, c.Actor, ticketID)
	case strings.HasPrefix(f, "actor:"):
		h := strings.TrimPrefix(f, "actor:")
		return func(owner string) bool { return owner == h }, nil
	}
	return func(owner string) bool { return owner == f }, nil
}

// HintHasTickets is item.update's and item.settle's warning on an arc's
// step dropped or done that tickets still name in fields.from_item
// (BAT-183, R405).
const HintHasTickets = "item_has_tickets"

// madeFromNamed is how many tickets the warning names before a count.
const madeFromNamed = 5

// madeFromWarning warns on field when ref's step id, now state, is still
// named in fields.from_item (BAT-183): by every ticket when it is
// dropped, as the arc page then lists them on a dropped step, and by
// those still open when it is done. It names them, madeFromNamed and a
// count, how to move them and who may move a held one (R405); the change
// stands all the same.
func madeFromWarning(c *core.Cmd, ref *ticket.Ref, id, state, field string) ([]problem.Violation, error) {
	all, err := ticket.MadeFrom(c, ref, id)
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, m := range all {
		if state == api.ItemDropped || m.Open {
			keys = append(keys, m.Key)
		}
	}
	if len(keys) == 0 {
		return nil, nil
	}
	named := keys
	if len(keys) > madeFromNamed {
		named = append(keys[:madeFromNamed:madeFromNamed], fmt.Sprintf("%d more", len(keys)-madeFromNamed))
	}
	who, verb := core.AndList(named), "names"
	if len(keys) > 1 {
		verb = "name"
	}
	move := fmt.Sprintf("an open step of %s with ticket.update fields.from_item (PATCH /v1/tickets/<key>)", ref.Key)
	held := fmt.Sprintf("A held ticket is moved without its claim by whoever may edit the steps of %s (with its claim, or onto a step it owns), by its holder or by a person.", ref.Key)
	them := "them"
	if len(keys) == 1 {
		them = "it"
	}
	detail := fmt.Sprintf("%s still %s this step in fields.from_item, so the arc page lists %s under On a dropped step. Move each onto %s, or clear it with null. %s", who, verb, them, move, held)
	if state == api.ItemDone {
		detail = fmt.Sprintf("%s, still open, %s this step in fields.from_item. If the work belongs to another step, move it onto %s. %s", who, verb, move, held)
	}
	return []problem.Violation{{Code: HintHasTickets, Field: field, Detail: detail}}, nil
}
