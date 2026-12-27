package link

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/wait"
)

// The operations on links (slice 2c plan, section 2; ruling R149):
// link.add, link.remove, link.get and link.list, each named under its
// ticket's key. A link may be read and removed from either of its ends.

var (
	guardTooManyLinks = guard.Declare("too_many_links",
		"a ticket takes more than 50 live links")
	guardLinkOnce = guard.Declare("link_once",
		"the same live link, or relates-to from its other end, is added again rather than returned")
)

// addedPayload is link.added: the ticket it was added on, its kind, the
// ticket at its other end by key, or its address. The object is the link;
// ticket_ids names both tickets.
type addedPayload struct {
	Ticket  string `json:"ticket"`
	Kind    string `json:"kind"`
	Target  string `json:"target,omitempty"`
	URL     string `json:"url,omitempty"`
	URLKind string `json:"url_kind,omitempty"`
	// Reason is a fixed-by link's: why the work fixed the ticket.
	Reason string `json:"reason,omitempty"`
}

// removedPayload is link.removed: the link as added, named again.
type removedPayload = addedPayload

// addTarget is what link.add's phases share.
type addTarget struct {
	ref, target *ticket.Ref
	existing    *link
	waitIn      wait.AddIn
	waiting     *ticket.Ref
	probs       []*problem.Problem
}

// isWait and isParent say whether a kind adds a ticket wait or sets a
// parent instead of a link.
func isWait(kind string) bool   { return kind == api.LinkBlocks || kind == api.LinkBlockedBy }
func isParent(kind string) bool { return kind == api.LinkChildOf || kind == api.LinkParentOf }

func addHandler() core.Write[api.LinkAddIn, addTarget, api.LinkAddOut] {
	return core.Write[api.LinkAddIn, addTarget, api.LinkAddOut]{
		// A pull request's or commit's related_open, ranked outside the
		// lock (R448).
		Prepare: func(p *core.Pre, in *api.LinkAddIn) (any, error) {
			if b := &in.Body; b.URLKind == "pull_request" || b.URLKind == "commit" {
				return ticket.RelatedPrepare(p, in.Key, ticket.RelatedWork{URL: b.URL, URLKind: b.URLKind})
			}
			return nil, nil
		},
		Load: func(c *core.Cmd, in *api.LinkAddIn) (*addTarget, error) {
			ref, err := ticket.LoadRef(c, in.Key)
			if err != nil {
				return nil, err
			}
			t := &addTarget{ref: ref}
			b := &in.Body
			bad := func(p *problem.Problem, field string) {
				p.Field = field
				t.probs = append(t.probs, p)
			}
			if b.Kind == api.LinkExternal {
				switch {
				case b.URL == "":
					bad(problem.Validation("url", "An external link names its address in url."), "url")
				case b.Target != "":
					bad(problem.Validation("target", "An external link names an address, not a ticket."), "target")
				default:
					if u, err := url.Parse(b.URL); err != nil || u.User != nil {
						bad(problem.InvalidReference("The address carries user information, or does not parse; a link names a page, not who signs in to it.",
							"Send the address without user information."), "url")
					}
				}
				if len(t.probs) == 0 && !guardLinkOnce.Off() {
					got, err := list(c.Ctx, c.Q, "SELECT "+columns+from+` WHERE l.workspace_id = ? AND l.ticket_id = ? AND l.kind = ? AND l.url = ?
						AND l.removed_at IS NULL`, c.WS, ref.ID, b.Kind, b.URL)
					if err != nil {
						return nil, err
					}
					if len(got) > 0 {
						t.existing = got[0]
					}
				}
				return t, nil
			}
			switch {
			case b.Target == "":
				bad(problem.Validation("target", fmt.Sprintf("A %s link names the other ticket in target.", b.Kind)), "target")
			case b.URL != "" || b.URLKind != "":
				bad(problem.Validation("url", fmt.Sprintf("A %s link names a ticket, not an address.", b.Kind)), "url")
			}
			if b.Target == "" {
				return t, nil
			}
			ws, _, ok := core.SplitTicketKey(b.Target)
			if ok && ws == c.WSKey {
				t.target, err = ticket.LoadRef(c, b.Target)
				if p := problem.As(err); p != nil && p.Code == problem.CodeNotFound {
					t.target, err = nil, nil
				}
				if err != nil {
					return nil, err
				}
			}
			if t.target == nil {
				bad(problem.InvalidReference(fmt.Sprintf("%s is no ticket of %s: a link joins tickets of one workspace.", b.Target, c.WSKey),
					"Name a ticket of this workspace, as PA-9; link an address with kind external."), "target")
				return t, nil
			}
			if isWait(b.Kind) {
				waiting, on := t.ref, t.target
				if b.Kind == api.LinkBlocks {
					waiting, on = t.target, t.ref
				}
				asker, err := wait.Asker(c)
				if err != nil {
					return nil, err
				}
				aud, err := assignees(c, on.ID)
				if err != nil {
					return nil, err
				}
				t.waiting = waiting
				t.waitIn = wait.AddIn{Kind: wait.KindTicket, Target: on.ID, Name: on.Key, Reason: b.Reason, OwedBy: asker, OwedTo: c.Actor.ID,
					Audience: aud}
			}
			if b.Kind == api.LinkRelatesTo || b.Kind == api.LinkDuplicates || b.Kind == api.LinkSupersedes || b.Kind == api.LinkFixedBy {
				if guardLinkOnce.Off() {
					return t, nil
				}
				// relates-to is stored once: from its other end, the stored
				// one is returned.
				query := "SELECT " + columns + from + ` WHERE l.workspace_id = ? AND l.kind = ? AND l.removed_at IS NULL
					AND ((l.ticket_id = ? AND l.target_ticket_id = ?)`
				args := []any{c.WS, b.Kind, ref.ID, t.target.ID}
				if b.Kind == api.LinkRelatesTo {
					query += " OR (l.ticket_id = ? AND l.target_ticket_id = ?)"
					args = append(args, t.target.ID, ref.ID)
				}
				got, err := list(c.Ctx, c.Q, query+")", args...)
				if err != nil {
					return nil, err
				}
				if len(got) > 0 {
					t.existing = got[0]
				}
			}
			return t, nil
		},
		Rules: func(c *core.Cmd, in *api.LinkAddIn, t *addTarget, v *core.Violations) {
			for _, p := range t.probs {
				v.Add(p)
			}
			if len(t.probs) > 0 || t.existing != nil {
				return
			}
			b, ref := &in.Body, t.ref
			if t.target != nil && t.target.ID == ref.ID && b.Kind == api.LinkRelatesTo {
				p := problem.InvalidReference(fmt.Sprintf("%s cannot relate to itself.", ref.Key), "Name another ticket.")
				p.Field = "target"
				v.Add(p)
				return
			}
			switch {
			case isWait(b.Kind):
				if t.waiting.Category == "done" || t.waiting.Category == "closed" {
					v.Add(problem.TicketClosed(t.waiting.Stands() + ": a closed ticket waits on nothing."))
					return
				}
				if p, err := ticket.WaitAbove(c, t.waiting, t.waitIn.Target); err != nil {
					v.Add(problem.Internal(err.Error()))
					return
				} else if p != nil {
					v.Add(p)
					return
				}
				path, err := ticket.Path(c.Ctx, c.Q, c.WS, t.waitIn.Target, t.waiting.ID, wait.WaitEdges)
				if err != nil {
					v.Add(problem.Internal(err.Error()))
					return
				}
				if path != nil {
					p, err := ticket.CycleProblem(c.Ctx, c.Q, c.WS, fmt.Sprintf("%s waiting on %s", t.waiting.Key, t.waitIn.Name),
						append([]string{t.waiting.ID}, path...),
						"Nothing was changed. Withdraw or cancel one of the waits on the path first (wait.list names each), or leave this one out.", nil)
					if err != nil {
						v.Add(problem.Internal(err.Error()))
						return
					}
					p.Field = "target"
					v.Add(p)
					return
				}
				if p, err := ticket.WaitLoop(c, t.waiting, t.waitIn.Target); err != nil {
					v.Add(problem.Internal(err.Error()))
				} else if p != nil {
					v.Add(p)
				}
			case isParent(b.Kind):
				child, parent := ref, t.target
				if b.Kind == api.LinkParentOf {
					child, parent = t.target, ref
				}
				doc, p, err := ticket.DocParent(c, t.target, ref)
				if err != nil {
					v.Add(problem.Internal(err.Error()))
					return
				}
				if p != nil {
					if doc == t.target {
						p.Field = "target"
					}
					v.Add(p)
					return
				}
				p, err = ticket.ParentCycle(c, child, parent)
				if err == nil && p == nil {
					p, err = ticket.ParentAwaited(c, child, parent)
				}
				if err != nil {
					v.Add(problem.Internal(err.Error()))
					return
				}
				if p != nil {
					p.Field = "target"
					v.Add(p)
				}
			default:
				var n int
				if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM link WHERE workspace_id = ? AND ticket_id = ? AND removed_at IS NULL",
					c.WS, ref.ID).Scan(&n); err != nil {
					v.Add(problem.Internal(err.Error()))
					return
				}
				if n >= api.LinksLiveMax && !guardTooManyLinks.Off() {
					v.Add(problem.TooManyLinks(fmt.Sprintf("%s already has %d live links, the most a ticket may have.", ref.Key, n)))
				}
				if b.Kind == api.LinkDuplicates || b.Kind == api.LinkSupersedes {
					if p, err := linkCycle(c, ref, t.target, b.Kind); err != nil {
						v.Add(problem.Internal(err.Error()))
					} else if p != nil {
						v.Add(p)
					}
				}
				if b.Kind == api.LinkFixedBy {
					if err := fixedByRules(c, ref, t.target, b.Reason, v); err != nil {
						v.Add(problem.Internal(err.Error()))
					}
				}
			}
		},
		Apply: func(c *core.Cmd, in *api.LinkAddIn, t *addTarget) (*api.LinkAddOut, error) {
			b := &in.Body
			if t.existing != nil {
				return &api.LinkAddOut{Link: &api.LinkAck{ID: t.existing.ID, Version: t.existing.Version}, Existing: true,
					EventSeq: t.existing.CreatedSeq}, nil
			}
			switch {
			case isWait(b.Kind):
				w, existing, err := wait.AddWith(c, t.waiting, t.waitIn)
				if err != nil {
					return nil, err
				}
				return &api.LinkAddOut{Wait: &api.WaitAck{ID: w.ID, State: w.State, Version: w.Version}, Existing: existing,
					EventSeq: w.CreatedSeq}, nil
			case isParent(b.Kind):
				child, parent := t.ref, t.target
				if b.Kind == api.LinkParentOf {
					child, parent = t.target, t.ref
				}
				ref, seq, existing, err := ticket.SetParent(c, child, parent)
				if err != nil {
					return nil, err
				}
				out := &api.LinkAddOut{Child: &ref, Existing: existing, EventSeq: seq}
				if !existing {
					// An agent's child on no step of its new arc's plan is told
					// the open steps, as ticket.create tells one it makes.
					if out.Warnings, err = ticket.WithoutStep(c, child, ref.Version); err != nil {
						return nil, err
					}
					// Its new project may close a loop of tickets that wait on
					// each other for ever, through another ticket (BAT-287).
					loops, err := ticket.LoopWarnings(c, child)
					if err != nil {
						return nil, err
					}
					out.Warnings = append(out.Warnings, loops...)
				}
				return out, nil
			}
			l := &link{ID: clock.NewID(IDPrefix), TicketID: t.ref.ID, TicketKey: t.ref.Key, Kind: b.Kind, URL: b.URL, URLKind: b.URLKind, Version: 1}
			ids := []string{t.ref.ID}
			if t.target != nil {
				l.TargetID, l.TargetKey = t.target.ID, t.target.Key
				if t.target.ID != t.ref.ID {
					ids = append(ids, t.target.ID)
				}
			}
			aud, err := audience(c, ids)
			if err != nil {
				return nil, err
			}
			seq, err := c.Emit(core.EventIn{Type: EventAdded, ObjectType: ObjectType, ObjectID: l.ID, VersionAfter: 1, TicketIDs: ids,
				Payload: addedPayload{Ticket: l.TicketKey, Kind: l.Kind, Target: l.TargetKey, URL: l.URL, URLKind: l.URLKind, Reason: fixedByReason(b)}, Audience: aud})
			if err != nil {
				return nil, err
			}
			if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO link (id, workspace_id, ticket_id, kind, target_ticket_id, url, url_kind,
				created_seq, version, created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`,
				l.ID, c.WS, l.TicketID, l.Kind, nullString(l.TargetID), nullString(l.URL), nullString(l.URLKind), seq, c.Now, c.Actor.ID,
				c.Now, c.Actor.ID); err != nil {
				return nil, err
			}
			for _, id := range ids {
				if err := ticket.Touch(c, id, seq, false); err != nil {
					return nil, err
				}
			}
			// A commit link's commit becomes a signal row, and a pull
			// request or commit lists the open tickets the work may also
			// resolve (find-step plan, section 2).
			rel, err := ticket.Evidence(c, t.ref, api.SignalSource{Kind: api.SignalFromLink, ID: l.ID})
			if err != nil {
				return nil, err
			}
			return &api.LinkAddOut{Link: &api.LinkAck{ID: l.ID, Version: 1}, EventSeq: seq, RelatedOpen: rel}, nil
		},
	}
}

// fixedByReason is the reason link.added records: a fixed-by link's.
func fixedByReason(b *api.LinkAddBody) string {
	if b.Kind == api.LinkFixedBy {
		return b.Reason
	}
	return ""
}

// linkCycle is the 422 dependency_cycle of a supersedes or duplicates link
// from ref to target that would close a cycle of them, a link to itself
// included, nil when it would close none. The edge runs from the obsolete
// ticket to the canonical one.
func linkCycle(c *core.Cmd, ref, target *ticket.Ref, kind string) (*problem.Problem, error) {
	if guardCycleLinks.Off() {
		return nil, nil
	}
	obsolete, canonical := ref, target
	if kind == api.LinkSupersedes {
		obsolete, canonical = target, ref
	}
	path, err := ticket.Path(c.Ctx, c.Q, c.WS, canonical.ID, obsolete.ID, Edges)
	if err != nil || path == nil {
		return nil, err
	}
	p, err := ticket.CycleProblem(c.Ctx, c.Q, c.WS, fmt.Sprintf("%s %s %s", ref.Key, kind, target.Key), append([]string{obsolete.ID}, path...),
		"Nothing was changed. Supersedes and duplicates always lead to the canonical ticket: remove a link on the path first (link.remove), or leave this one out.", nil)
	if err != nil {
		return nil, err
	}
	p.Field = "target"
	return p, nil
}

// assignees addresses an event to a ticket's assignees (A9).
func assignees(c *core.Cmd, ticketID string) ([]string, error) {
	return audience(c, []string{ticketID})
}

// audience addresses an event to the assignees of the tickets named (A9).
func audience(c *core.Cmd, ticketIDs []string) ([]string, error) {
	if len(ticketIDs) == 0 {
		return nil, nil
	}
	args := []any{c.WS}
	for _, id := range ticketIDs {
		args = append(args, id)
	}
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT DISTINCT actor_id FROM ticket_assignee WHERE workspace_id = ? AND ticket_id IN ("+
		placeholders(len(ticketIDs))+") ORDER BY actor_id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, core.AudienceActor+id)
	}
	return out, rows.Err()
}

// removeTarget is what link.remove's phases share.
type removeTarget struct {
	ref     *ticket.Ref
	l       *link
	version int64
}

func removeHandler() core.Write[api.LinkRemoveIn, removeTarget, api.LinkRemoveOut] {
	return core.Write[api.LinkRemoveIn, removeTarget, api.LinkRemoveOut]{
		Load: func(c *core.Cmd, in *api.LinkRemoveIn) (*removeTarget, error) {
			ref, err := ticket.LoadRef(c, in.Key)
			if err != nil {
				return nil, err
			}
			t := &removeTarget{ref: ref}
			if in.ID == api.LinkParent {
				c.SetTarget("ticket", ref.ID, ref.Key)
				t.version, err = ticket.TicketVersion(c, ref)
				return t, err
			}
			got, err := list(c.Ctx, c.Q, "SELECT "+columns+from+" WHERE l.workspace_id = ? AND l.id = ? AND (l.ticket_id = ? OR l.target_ticket_id = ?)",
				c.WS, in.ID, ref.ID, ref.ID)
			if err != nil {
				return nil, err
			}
			if len(got) == 0 {
				return nil, problem.NotFound("Link " + in.ID)
			}
			c.SetTarget(ObjectType, in.ID, "Link "+in.ID)
			t.l, t.version = got[0], got[0].Version
			return t, nil
		},
		Version: func(c *core.Cmd, in *api.LinkRemoveIn, t *removeTarget) error {
			if t.l == nil {
				return c.CheckVersion(in.Body.ExpectedVersion, t.version, api.TicketRef{Key: t.ref.Key, Version: t.version})
			}
			return c.CheckVersion(in.Body.ExpectedVersion, t.version, api.LinkAck{ID: t.l.ID, Removed: t.l.RemovedAt > 0, Version: t.l.Version})
		},
		Rules: func(c *core.Cmd, in *api.LinkRemoveIn, t *removeTarget, v *core.Violations) {
			if t.l != nil && t.l.RemovedAt > 0 {
				p := problem.InvalidReference(fmt.Sprintf("Link %s is removed already.", t.l.ID), "Nothing to do: link.get names when it was removed.")
				p.Field = "id"
				v.Add(p)
			}
		},
		Apply: func(c *core.Cmd, in *api.LinkRemoveIn, t *removeTarget) (*api.LinkRemoveOut, error) {
			if t.l == nil {
				ref, seq, _, err := ticket.SetParent(c, t.ref, nil)
				if err != nil {
					return nil, err
				}
				return &api.LinkRemoveOut{Child: &ref, EventSeq: seq}, nil
			}
			l := t.l
			ids := []string{l.TicketID}
			if l.TargetID != "" && l.TargetID != l.TicketID {
				ids = append(ids, l.TargetID)
			}
			aud, err := audience(c, ids)
			if err != nil {
				return nil, err
			}
			seq, err := c.Emit(core.EventIn{Type: EventRemoved, ObjectType: ObjectType, ObjectID: l.ID, VersionAfter: l.Version + 1, TicketIDs: ids,
				Payload: removedPayload{Ticket: l.TicketKey, Kind: l.Kind, Target: l.TargetKey, URL: l.URL, URLKind: l.URLKind}, Audience: aud})
			if err != nil {
				return nil, err
			}
			res, err := c.Q.ExecContext(c.Ctx, `UPDATE link SET removed_at = ?, removed_by = ?, version = version + 1, updated_at = ?, updated_by = ?
				WHERE workspace_id = ? AND id = ? AND removed_at IS NULL AND version = ?`, c.Now, c.Actor.ID, c.Now, c.Actor.ID, c.WS, l.ID, l.Version)
			if err != nil {
				return nil, err
			}
			if n, err := res.RowsAffected(); err != nil {
				return nil, err
			} else if n != 1 {
				return nil, fmt.Errorf("link %s: the conditional update changed %d rows under the lock", l.ID, n)
			}
			for _, id := range ids {
				if err := ticket.Touch(c, id, seq, false); err != nil {
					return nil, err
				}
			}
			return &api.LinkRemoveOut{Link: &api.LinkAck{ID: l.ID, Removed: true, Version: l.Version + 1}, EventSeq: seq}, nil
		},
	}
}

// view is a link whole, as read from the ticket named.
func view(ctx context.Context, q store.Queryer, ws int64, l *link, ticketID string) (api.LinkView, error) {
	v := api.LinkView{ID: l.ID, Ticket: l.TicketKey, Kind: l.Kind, Target: l.TargetKey, URL: l.URL, URLKind: l.URLKind,
		LiveStatus: l.LiveStatus, Version: l.Version}
	_, v.Reverse = l.as(ticketID)
	var err error
	if v.Added, err = ticket.ChangedAt(ctx, q, ws, l.CreatedSeq, l.CreatedAt); err != nil {
		return v, err
	}
	if l.RemovedAt > 0 {
		var seq int64
		if err := q.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ? AND object_id = ? AND type || '' = ?`,
			ws, l.ID, EventRemoved).Scan(&seq); err != nil {
			return v, err
		}
		removed, err := ticket.ChangedAt(ctx, q, ws, seq, l.RemovedAt)
		if err != nil {
			return v, err
		}
		v.Removed = &removed
	}
	return v, nil
}

// getLink is link.get: one link whole, as read from the ticket named.
func getLink(ctx context.Context, c *core.ReadCmd, in *api.LinkGetIn) (*api.LinkGetOut, error) {
	var out *api.LinkGetOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		ref, err := ticket.ReadRef(ctx, q, c.WS, in.Key)
		if err != nil {
			return err
		}
		got, err := list(ctx, q, "SELECT "+columns+from+" WHERE l.workspace_id = ? AND l.id = ? AND (l.ticket_id = ? OR l.target_ticket_id = ?)",
			c.WS, in.ID, ref.ID, ref.ID)
		if err != nil {
			return err
		}
		if len(got) == 0 {
			return problem.NotFound("Link " + in.ID)
		}
		v, err := view(ctx, q, c.WS, got[0], ref.ID)
		if err != nil {
			return err
		}
		var head int64
		if err := q.QueryRowContext(ctx, "SELECT event_seq FROM workspace WHERE id = ?", c.WS).Scan(&head); err != nil {
			return err
		}
		out = &api.LinkGetOut{Link: v, AsOfSeq: head}
		return nil
	})
	return out, err
}

// RowBudget bounds a link.list row (appendix C2; slice 2c plan, section
// 5).
const RowBudget = api.LinkRowMax

var guardLinkFit = guard.Declare("link_fit", "link rows and the view's links line are sent whole, whatever their size")

// Row is one link as a row of link.list shows it, read from the ticket
// named, within RowBudget: its address cut to fit.
func Row(l *link, ticketID string) api.LinkRow {
	r := api.LinkRow{ID: l.ID, Kind: l.Kind, URL: l.URL, URLKind: l.URLKind, LiveStatus: l.LiveStatus, Removed: l.RemovedAt > 0, Version: l.Version}
	r.Ticket, r.Reverse = l.as(ticketID)
	if guardLinkFit.Off() || core.EncodedLen(r) <= RowBudget {
		return r
	}
	r.Truncated = true
	for over := core.EncodedLen(r) - RowBudget; over > 0 && r.URL != ""; over = core.EncodedLen(r) - RowBudget {
		keep := core.EncodedLen(r.URL) - 2 - over
		if keep < 0 {
			keep = 0
		}
		cut, _ := core.CutText(r.URL, keep)
		if cut == r.URL || keep == 0 {
			r.URL = ""
			break
		}
		r.URL = cut
	}
	return r
}

// listLinks is link.list: a ticket's links from both ends, by kind, live
// ones by default, with its parent and children, in pages of up to limit
// rows or 8 KB.
func listLinks(ctx context.Context, c *core.ReadCmd, in *api.LinkListIn) (*api.LinkListOut, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	after := ""
	if in.Cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(in.Cursor)
		parts := strings.SplitN(string(raw), "|", 3)
		if err != nil || len(parts) != 3 || parts[0] != in.Key || parts[1] != in.State {
			return nil, problem.Validation("cursor", "The cursor is not one this server issued for this ticket and state; start again without it.")
		}
		after = parts[2]
	}
	var out *api.LinkListOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		ref, err := ticket.ReadRef(ctx, q, c.WS, in.Key)
		if err != nil {
			return err
		}
		var head int64
		if err := q.QueryRowContext(ctx, "SELECT event_seq FROM workspace WHERE id = ?", c.WS).Scan(&head); err != nil {
			return err
		}
		live, removed := true, false
		switch in.State {
		case "removed":
			live, removed = false, true
		case "all":
			removed = true
		}
		all, err := ofTicket(ctx, q, c.WS, ref.ID, live, removed)
		if err != nil {
			return err
		}
		cur, err := source{}.Current(ctx, q, c.WS, ref.ID)
		if err != nil {
			return err
		}
		out = &api.LinkListOut{Links: []api.LinkRow{}, Parent: cur.Parent, Children: cur.Children, Total: len(all), AsOfSeq: head}
		start := 0
		if after != "" {
			for start < len(all) && all[start].ID != after {
				start++
			}
			start++
		}
		if start > len(all) {
			start = len(all)
		}
		page := all[start:]
		more := len(page) > limit
		if more {
			page = page[:limit]
		}
		rows := make([]api.LinkRow, 0, len(page))
		for _, l := range page {
			rows = append(rows, Row(l, ref.ID))
		}
		fill := func(p *api.LinkListOut, k int) {
			p.Links, p.NextCursor = rows[:k], ""
			if k < len(rows) || more {
				p.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(strings.Join([]string{in.Key, in.State, page[k-1].ID}, "|")))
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
