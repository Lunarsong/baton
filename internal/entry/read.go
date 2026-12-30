package entry

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/mdref"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
)

// The paging of entry.list (appendix C2).
const (
	DefaultLimit = 20
	MaxLimit     = 200
)

// cursor is an entry.list page's position, opaque to the caller: the scan's
// as_of_seq, the last row's created_seq, and a fingerprint of the query, so
// a cursor sent with other filters is refused.
type cursor struct {
	AsOf  int64  `json:"a"`
	Seq   int64  `json:"s"`
	Query string `json:"q"`
}

func (cu cursor) encode() string {
	b, _ := json.Marshal(cu)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(s string) (*cursor, error) {
	bad := problem.Validation("cursor", "The cursor is not one this server issued; start again without it.")
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, bad
	}
	var cu cursor
	if json.Unmarshal(b, &cu) != nil || cu.Seq <= 0 {
		return nil, bad
	}
	return &cu, nil
}

func queryPrint(key string, in *api.EntryListIn) string {
	types := append([]string(nil), in.Type...)
	sort.Strings(types)
	q := map[string]any{"key": key, "type": types, "state": in.State, "author_kind": in.AuthorKind,
		"confidence": in.Confidence, "evidence_key": in.EvidenceKey}
	if in.Since != "" {
		q["since"] = in.Since
	}
	if in.SortSteps {
		q["sort_steps"] = true
	}
	h := sha256.Sum256(canon.MustMarshal(q))
	return hex.EncodeToString(h[:6])
}

// matches reports whether an entry passes entry.list's filters: its type,
// its state (current, the default, for what has not collapsed; collapsed;
// all; or one stored state), its author's kind, its confidence and its
// evidence key.
func matches(in *api.EntryListIn, e *entry, why *api.CollapseWhy) bool {
	if len(in.Type) > 0 && !contains(in.Type, e.Type) {
		return false
	}
	switch in.State {
	case "", "current":
		if why != nil {
			return false
		}
	case "collapsed":
		if why == nil {
			return false
		}
	case "all":
	default:
		if e.State != in.State {
			return false
		}
	}
	if !guardEntryFilters.Off() {
		if in.AuthorKind != "" && e.AuthorKind != in.AuthorKind {
			return false
		}
		if in.Confidence != "" && e.Confidence != in.Confidence {
			return false
		}
	}
	if in.EvidenceKey != "" && e.EvidenceKey != in.EvidenceKey {
		return false
	}
	return !in.SortSteps || e.Fields.SortSteps
}

// listEntries is entry.list: a ticket's entries, newest first, current ones
// by default, filtered, in pages of up to limit rows or 8 KB.
func listEntries(ctx context.Context, c *core.ReadCmd, in *api.EntryListIn) (*api.EntryListOut, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	print := queryPrint(in.Key, in)
	var cu *cursor
	if in.Cursor != "" {
		var err error
		if cu, err = decodeCursor(in.Cursor); err != nil {
			return nil, err
		}
		if cu.Query != print {
			return nil, problem.Validation("cursor", "The cursor belongs to a query with other filters; send the same filters, or start again without it.")
		}
	}
	var out *api.EntryListOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		ref, err := ticket.ReadRef(ctx, q, c.WS, in.Key)
		if err != nil {
			return err
		}
		var head int64
		if err := q.QueryRowContext(ctx, "SELECT event_seq FROM workspace WHERE id = ?", c.WS).Scan(&head); err != nil {
			return err
		}
		asOf := head
		if cu != nil {
			asOf = cu.AsOf
		}
		all, err := loadTicketEntries(ctx, q, c.WS, ref.ID, asOf)
		if err != nil {
			return err
		}
		// since bounds the list below at an entry of the ticket: only what
		// was written after it, such as what may mark a question answered.
		var floor int64 = -1
		if in.Since != "" {
			for _, e := range all {
				if e.ID == in.Since {
					floor = e.CreatedSeq
				}
			}
			if floor < 0 {
				return problem.Validation("since", "since names "+in.Since+", which is no entry of "+ref.Key+"; name one of its entries, or send no since.")
			}
		}
		v := newView(all, c.Now)
		var hits []*entry
		whys := map[string]*api.CollapseWhy{}
		for _, e := range all {
			if e.CreatedSeq <= floor {
				continue
			}
			w := v.why(e)
			if matches(in, e, w) {
				hits = append(hits, e)
				whys[e.ID] = w
			}
		}
		out = &api.EntryListOut{Ticket: ref.Key, Entries: []api.EntryRow{}, Total: len(hits), AsOfSeq: asOf}
		start := 0
		if cu != nil {
			for start < len(hits) && hits[start].CreatedSeq >= cu.Seq {
				start++
			}
		}
		page := hits[start:]
		more := len(page) > limit
		if more {
			page = page[:limit]
		}
		ids := make([]string, 0, len(page))
		for _, e := range page {
			ids = append(ids, e.ID)
		}
		ds, err := loadDetails(ctx, q, c.WS, ids, false)
		if err != nil {
			return err
		}
		rows := make([]api.EntryRow, 0, len(page))
		for _, e := range page {
			rows = append(rows, makeRow(e, ds[e.ID], whys[e.ID]))
		}
		// The compact refs of what each row's excerpt and evidence cite
		// (R156), listed for the rows the page keeps.
		// An id an excerpt names bare is listed too, so the web shows it as
		// the attachment's chip (R223.2).
		var shown [][]string
		var cited, bare []string
		for i := range page {
			got := ticket.RefIDsOf([]string{rows[i].Excerpt}, nil)
			named := mdref.Bare(rows[i].Excerpt)
			shown = append(shown, append(got, named...))
			cited = append(cited, got...)
			bare = append(bare, named...)
		}
		infos, err := ticket.Refs(ctx, q, c.WS, RefObject, ids, cited, core.RefsCompact)
		if err != nil {
			return err
		}
		named, err := ticket.BareRefs(ctx, q, c.WS, bare, infos, core.RefsCompact)
		if err != nil {
			return err
		}
		byID := map[string]api.AttachmentInfo{}
		for _, info := range append(infos, named...) {
			byID[info.ID] = info
		}
		fill := func(p *api.EntryListOut, k int) {
			p.Refs = nil
			seen := map[string]bool{}
			for _, ids := range shown[:k] {
				for _, id := range ids {
					if info, ok := byID[id]; ok && !seen[id] {
						seen[id] = true
						p.Refs = append(p.Refs, info)
					}
				}
			}
			p.Entries, p.NextCursor = rows[:k], ""
			if k < len(rows) || more {
				p.NextCursor = cursor{AsOf: asOf, Seq: page[k-1].CreatedSeq, Query: print}.encode()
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

// getEntry is entry.get: one entry whole, with why it collapsed, the
// corrections and answers pointing at it, and who may move it.
func getEntry(ctx context.Context, c *core.ReadCmd, in *api.EntryGetIn) (*api.EntryGetOut, error) {
	var out *api.EntryGetOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		ref, err := ticket.ReadRef(ctx, q, c.WS, in.Key)
		if err != nil {
			return err
		}
		var head int64
		if err := q.QueryRowContext(ctx, "SELECT event_seq FROM workspace WHERE id = ?", c.WS).Scan(&head); err != nil {
			return err
		}
		all, err := loadTicketEntries(ctx, q, c.WS, ref.ID, 0)
		if err != nil {
			return err
		}
		v := newView(all, c.Now)
		e := v.byID[in.ID]
		if e == nil {
			return problem.NotFound("Entry " + in.ID + " of " + in.Key)
		}
		cfg, err := loadConfig(ctx, q, c.WS)
		if err != nil {
			return err
		}
		ds, err := loadDetails(ctx, q, c.WS, []string{e.ID}, true)
		if err != nil {
			return err
		}
		d := ds[e.ID]
		if d == nil {
			d = &details{actor: "{}"}
		}
		ev := api.EntryView{ID: e.ID, Ticket: ref.Key, Type: e.Type, State: e.State, Version: e.Version, Body: d.body,
			Confidence: e.Confidence, Evidence: e.Evidence, Fields: e.Fields, Number: e.number(), Resolution: e.Resolution,
			Reason: e.Reason, SupersededBy: e.SupersededBy, Corrections: []string{}, Answers: []string{}, Moves: []api.EntryMove{},
			Decision: e.Decision, Verdict: e.Verdict}
		if e.State == api.EntryClosed {
			// A question closed with its ticket keeps the state the move
			// entered as its reason, which why.state names (R209).
			ev.Reason = ""
		}
		var at int64
		var actor string
		err = q.QueryRowContext(ctx, "SELECT at, actor FROM event WHERE workspace_id = ? AND seq = ?", c.WS, e.CreatedSeq).Scan(&at, &actor)
		if err != nil && !store.IsNoRows(err) {
			return err
		}
		ev.Created = api.Changed{At: e.CreatedAt, Seq: e.CreatedSeq, By: actorOf(actor)}
		if !e.open() {
			ev.Closed = &api.Changed{At: e.ClosedAt, By: api.Actor{Handle: d.closedBy}}
		}
		if w := v.why(e); w != nil {
			if !e.open() {
				w.Actor = d.closedBy
			}
			ev.Why = w
		}
		// Oldest first: the list is newest first.
		for i := len(all) - 1; i >= 0; i-- {
			x := all[i]
			if x.Target != e.ID {
				continue
			}
			switch x.Type {
			case api.EntryCorrection:
				ev.Corrections = append(ev.Corrections, x.ID)
			case api.EntryAnswer:
				ev.Answers = append(ev.Answers, x.ID)
			}
		}
		if e.open() {
			author, person := handleOf(d.actor), ""
			if e.Type == api.EntryQuestion {
				if _, person, err = sentTo(ctx, q, c.WS, e.ID); err != nil {
					return err
				}
			}
			for _, to := range movesOf(e.Type) {
				ev.Moves = append(ev.Moves, api.EntryMove{To: to, Needs: needsOf(to), WhoCan: whoCanMove(to, author, e.Addressee, person, cfg)})
			}
		} else if reopens(e) {
			ev.Moves = append(ev.Moves, api.EntryMove{To: api.EntryOpen, Needs: []string{},
				WhoCan: whoCanReopen(handleOf(d.actor), d.closedBy, e.ClosedAt, c.Now)})
		}
		out = &api.EntryGetOut{Entry: ev, AsOfSeq: head}
		if ev.Refs, err = ticket.Refs(ctx, q, c.WS, RefObject, []string{e.ID}, ticket.RefIDsOf([]string{d.body}, e.Evidence),
			core.RefsFull); err != nil {
			return err
		}
		// A decision entry shows its answer's pictures, copied byte for
		// byte (I13): their references are the answer's.
		if f := e.Decision; f != nil && len(f.Images) > 0 {
			var shown []string
			for _, im := range f.Images {
				shown = append(shown, strings.TrimPrefix(im.Image, mdref.Scheme))
			}
			more, err := ticket.Refs(ctx, q, c.WS, answerRefObject, []string{f.Answer}, shown, core.RefsFull)
			if err != nil {
				return err
			}
			ev.Refs = appendRefs(ev.Refs, more)
		}
		// The ids its body names bare (R223.2).
		bare, err := ticket.BareRefs(ctx, q, c.WS, mdref.Bare(d.body), ev.Refs, core.RefsFull)
		if err != nil {
			return err
		}
		ev.Refs = appendRefs(ev.Refs, bare)
		out.Entry = ev
		return nil
	})
	return out, err
}

// answerRefObject is the object attachment_ref names an answer's pictures
// by (slice 4 plan, section 3).
const answerRefObject = "decision_answer"

// appendRefs adds to refs those of more it does not list yet.
func appendRefs(refs, more []api.AttachmentInfo) []api.AttachmentInfo {
	seen := map[string]bool{}
	for _, r := range refs {
		seen[r.ID] = true
	}
	for _, r := range more {
		if !seen[r.ID] {
			seen[r.ID] = true
			refs = append(refs, r)
		}
	}
	return refs
}
