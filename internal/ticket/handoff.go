package ticket

import (
	"errors"
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
)

// handoff.write (slice 2d plan, section 2): an agent stops work in one
// command. It settles the writer's items, writes a hand-off that
// supersedes the current one, then edits the summary and moves, each with
// its own expected_version, in that order and all or nothing. The move
// runs after the writes before it, so its own hand-off satisfies
// requires_handoff and its summary edit requires_summary_edit; settle_items
// reads the settled-since mark as it stood before the command, so the
// items it settled count. The item and entry packages build the first two
// parts, through the hooks below, as they register their sources.

// ItemsSettler is the item source's part of handoff.write: item.settle's
// phases on the items of the ticket key names.
type ItemsSettler interface {
	SettlePart(c *core.Cmd, key string, entries []api.ItemSettleEntry) (*core.Part, error)
}

// HandoffWriter is the entry source's part of handoff.write: the hand-off
// entry, recorded by handoff.written.
type HandoffWriter interface {
	HandoffPart(c *core.Cmd, key string, b *api.HandoffWriteBody) (*core.Part, error)
}

var (
	guardHandoffAtomic = guard.Declare("handoff_atomic",
		"handoff.write keeps its hand-off, its settled items and its summary edit when its move is refused")
	guardHandoffOrder = guard.Declare("handoff_order",
		"handoff.write moves before it writes its hand-off, so its own hand-off never satisfies requires_handoff")
	guardHandoffSince = guard.Declare("handoff_settled_since",
		"handoff.write's move reads settle_items' mark after the command's own hand-off, so the items it settled stay unsettled")
	guardHandoffRelatedOnce = guard.Declare("handoff_related_once",
		"handoff.write's move lists related_open as well as its hand-off, so the command records two similar.related_shown")
)

// handoffTarget is what handoff.write's phases share: the ticket, the
// settled-since mark before the command, and the parts the body names.
type handoffTarget struct {
	ref                *Ref
	since              int64
	settle, entry, sum *core.Part
	// release ends the writer's claim after the move (release, park).
	release *core.Part
}

func handoffHandler() core.Write[api.HandoffWriteIn, handoffTarget, api.HandoffWriteOut] {
	return core.Write[api.HandoffWriteIn, handoffTarget, api.HandoffWriteOut]{
		// related_open's ranking, outside the lock, from the hand-off's
		// work (R448); its move's part reads the same.
		Prepare: func(p *core.Pre, in *api.HandoffWriteIn) (any, error) {
			return RelatedPrepare(p, in.Key, RelatedWork{Work: in.Body.Work})
		},
		Load: func(c *core.Cmd, in *api.HandoffWriteIn) (*handoffTarget, error) {
			ref, err := LoadRef(c, in.Key)
			if err != nil {
				return nil, err
			}
			t := &handoffTarget{ref: ref}
			if t.since, err = SettledSince(c.Ctx, c.Q, c.WS, ref.ID); err != nil {
				return nil, err
			}
			b := &in.Body
			if len(b.Settle) > 0 {
				s, ok := Items().(ItemsSettler)
				if !ok {
					return nil, errNoItemSource
				}
				if t.settle, err = s.SettlePart(c, ref.Key, b.Settle); err != nil {
					return nil, err
				}
			}
			w, ok := Entries().(HandoffWriter)
			if !ok {
				return nil, errNoEntrySource
			}
			if t.entry, err = w.HandoffPart(c, ref.Key, b); err != nil {
				return nil, err
			}
			if b.Summary != nil && b.Transition == nil {
				// Without a move, the summary edit is summary.update's; with
				// one, the move carries it, as ticket.transition's does.
				sin := &api.SummaryUpdateIn{Key: ref.Key, Body: api.SummaryUpdateBody{ExpectedVersion: b.Summary.ExpectedVersion, OverRedacted: b.Summary.OverRedacted,
					SummaryFields: b.Summary.SummaryFields}}
				if t.sum, err = core.LoadPart(c, summaryUpdateHandler("summary"), sin); err != nil {
					return nil, err
				}
				t.sum.Fields(summaryField)
			}
			if b.Release || b.Park {
				r, ok := Claims().(ClaimReleaser)
				if !ok {
					return nil, errNoClaimSource
				}
				if t.release, err = r.ReleasePart(c, ref, b.Park); err != nil {
					return nil, err
				}
			}
			c.SetTarget(ObjectType, ref.ID, ref.Key)
			return t, nil
		},
		Authorize: func(c *core.Cmd, in *api.HandoffWriteIn, t *handoffTarget) error {
			for _, p := range []*core.Part{t.settle, t.entry, t.sum, t.release} {
				if err := p.Authorize(); err != nil {
					return err
				}
			}
			return nil
		},
		Version: func(c *core.Cmd, in *api.HandoffWriteIn, t *handoffTarget) error {
			if err := requireRef(c, t.ref, WriteHandoff); err != nil {
				return err
			}
			err := t.sum.Version()
			c.SetTarget(ObjectType, t.ref.ID, t.ref.Key)
			return err
		},
		Rules: func(c *core.Cmd, in *api.HandoffWriteIn, t *handoffTarget, v *core.Violations) {
			t.settle.Rules(v)
			t.entry.Rules(v)
			t.sum.Rules(v)
			t.release.Rules(v)
		},
		Apply: func(c *core.Cmd, in *api.HandoffWriteIn, t *handoffTarget) (*api.HandoffWriteOut, error) {
			out := &api.HandoffWriteOut{}
			if o, err := t.settle.Apply(); err != nil {
				return nil, err
			} else if s, ok := o.(*api.ItemSettleOut); ok {
				out.Settled, out.EventSeq = s.Settled, s.EventSeq
				// The settle list's warnings name settle[i], as its refusals do.
				for _, w := range s.Warnings {
					if rest, ok := strings.CutPrefix(w.Field, "items["); ok {
						w.Field = "settle[" + rest
					}
					out.Warnings = append(out.Warnings, w)
				}
			}
			moved := false
			if guardHandoffOrder.Off() {
				if err := handoffMove(c, in, t, out); err != nil {
					return nil, err
				}
				moved = true
			}
			o, err := t.entry.Apply()
			if err != nil {
				return nil, err
			}
			e, ok := o.(*api.EntryAppendOut)
			if !ok {
				return nil, fmt.Errorf("handoff.write: the hand-off part answered %T", o)
			}
			out.Handoff, out.EventSeq = e.Entry.ID, e.EventSeq
			out.Warnings = append(out.Warnings, mentionWarnings(e.Warnings, nil)...)
			if o, err := t.sum.Apply(); err != nil {
				return nil, err
			} else if s, ok := o.(*api.SummaryUpdateOut); ok {
				out.Summary = &api.SummaryRef{Version: s.Summary.Version}
				out.Warnings = append(out.Warnings, mentionWarnings(s.Warnings, summaryField)...)
				if s.EventSeq > 0 {
					out.EventSeq = s.EventSeq
				}
			}
			if !moved {
				if err := handoffMove(c, in, t, out); err != nil {
					return nil, err
				}
			}
			// The release comes after the move, which the claim allows.
			if o, err := t.release.Apply(); err != nil {
				return nil, err
			} else if r, ok := o.(*api.ClaimOut); ok && r != nil {
				out.EventSeq = r.EventSeq
			}
			ref, err := LoadRef(c, t.ref.Key)
			if err != nil {
				return nil, err
			}
			out.Ticket = api.TicketRef{Key: ref.Key, Version: ref.Version}
			// The finder writes the signal rows the hand-off's work
			// carries and lists the open tickets it may also resolve
			// (find-step plan, section 2).
			rel, err := Evidence(c, ref, api.SignalSource{Kind: api.SignalFromEntry, ID: out.Handoff})
			if err != nil {
				return nil, err
			}
			out.RelatedOpen = rel
			c.SetTarget(ObjectType, ref.ID, ref.Key)
			return out, nil
		},
	}
}

// handoffMove makes the hand-off's move, with its summary edit, as
// ticket.transition makes it, its refusals naming the body's transition
// and summary fields.
func handoffMove(c *core.Cmd, in *api.HandoffWriteIn, t *handoffTarget, out *api.HandoffWriteOut) error {
	m := in.Body.Transition
	if m == nil {
		return nil
	}
	tin := &api.TicketTransitionIn{Key: t.ref.Key, Body: api.TicketTransitionBody{ExpectedVersion: m.ExpectedVersion, To: m.To,
		Fields: m.Fields, Reason: m.Reason, Summary: in.Body.Summary}}
	since := &t.since
	if guardHandoffSince.Off() {
		since = nil
	}
	// The move leaves related_open to the hand-off, which lists it once
	// for the command (R450).
	p, err := core.LoadPart(c, transitionWith(since, guardHandoffRelatedOnce.Off()), tin)
	if err == nil {
		p.Fields(moveField)
		var o any
		if o, err = p.Run(); err == nil {
			if r, ok := o.(*api.TicketTransitionOut); ok {
				out.Summary, out.EventSeq = r.Summary, r.EventSeq
				out.Warnings = append(out.Warnings, mentionWarnings(r.Warnings, nil)...)
				for _, w := range r.Warnings {
					if w.Code == WarnResultPicture || w.Code == WarnWaitLoop {
						out.Warnings = append(out.Warnings, w)
					}
				}
			}
			return nil
		}
	}
	var x *problem.Problem
	if errors.As(err, &x) && guardHandoffAtomic.Off() {
		return nil
	}
	return err
}

// mentionWarnings keeps a part's unknown_mention warnings (R399), each
// field named as handoff.write's body names it when field renames it: the
// hand-off's body is body, and the move's summary edit names its fields
// under summary already. Of a move's others the hand-off passes on
// result_picture_missing and wait_loop alone (handoffMove).
func mentionWarnings(ws []problem.Violation, field func(string) string) []problem.Violation {
	var out []problem.Violation
	for _, w := range ws {
		if w.Code != UnknownMentionCode {
			continue
		}
		if field != nil {
			w.Field = field(w.Field)
		}
		out = append(out, w)
	}
	return out
}

// summaryField names a summary.update field as handoff.write's body does:
// under summary.
func summaryField(f string) string {
	if f == "summary" || strings.HasPrefix(f, "summary.") {
		return f
	}
	return "summary." + f
}

// moveField names a ticket.transition field as handoff.write's body does:
// the move's under transition, the summary edit's under summary.
func moveField(f string) string {
	switch {
	case f == "summary", strings.HasPrefix(f, "summary."), f == "handoff", f == "items", f == "waits", f == "no_open", f == "wip":
		return f
	}
	return "transition." + f
}
