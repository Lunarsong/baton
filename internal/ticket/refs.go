package ticket

import (
	"context"
	"fmt"
	"sort"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/mdref"
	"baton/internal/problem"
	"baton/internal/store"
)

var guardAttachmentRefs = guard.Declare("text_refs_resolved",
	"a write stores markdown or evidence naming attachments without resolving them, so an unknown attachment, or one of another workspace, is kept")

// ResolveRefs resolves the attachments a stored object's text and evidence
// cite, in the command that stores them, after its event (slice 4 plan,
// section 2; ruling 34), through core.AttachmentRefs: each markdown text
// by its place, each evidence reference naming an attachment as
// evidence[i]. Only what the command changed is resolved, so an unchanged
// text citing a file redacted since stays as it is. A place the command
// emptied is cleared; evidence places past the new list's end, up to
// before, are cleared too. An unknown, redacted or withdrawn attachment,
// or one of another workspace, refuses the command with 422
// invalid_reference naming its field (prefix + place).
func ResolveRefs(c *core.Cmd, place core.RefPlace, prefix string, texts map[string]string, evidence []api.EvidenceRef, evidenceChanged bool,
	before int) error {
	if guardAttachmentRefs.Off() {
		return nil
	}
	r := core.AttachmentResolver()
	if r == nil {
		return errNoResolver
	}
	resolve := func(where string, ids []string) error {
		refs := make([]string, len(ids))
		for i, id := range ids {
			refs[i] = mdref.Scheme + id
		}
		p := place
		p.Place = where
		_, err := r.Resolve(c, p, refs)
		if pr := problem.As(err); pr != nil {
			pr.Field = prefix + where
			return pr
		}
		return err
	}
	keys := make([]string, 0, len(texts))
	for k := range texts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := resolve(k, mdref.IDs(texts[k])); err != nil {
			return err
		}
	}
	if !evidenceChanged {
		return nil
	}
	n := len(evidence)
	if before > n {
		n = before
	}
	for i := 0; i < n; i++ {
		var ids []string
		if i < len(evidence) && evidence[i].Attachment != "" {
			ids = []string{evidence[i].Attachment}
		}
		if err := resolve(fmt.Sprintf("evidence[%d]", i), ids); err != nil {
			return err
		}
	}
	return nil
}

// errNoResolver is a reference met with no resolver: internal/app refuses
// to start without one.
var errNoResolver = fmt.Errorf("no attachment-reference resolver is registered")

// RefIDsOf lists the attachments the shown texts and evidence cite, each
// once, in order: what a read's refs may list.
func RefIDsOf(texts []string, evidence []api.EvidenceRef) []string {
	var out []string
	for _, t := range texts {
		out = append(out, mdref.IDs(t)...)
	}
	for _, e := range evidence {
		if e.Attachment != "" {
			out = append(out, e.Attachment)
		}
	}
	return out
}

// Refs is a read's refs (ruling 34; R156): of the attachments the shown
// ids name, those attachment_ref records for the objects, in the shown
// order, full on a whole read and compact on a row or the view. Nothing a
// read cut is listed, and text written before attachment_ref began holds
// no reference, so it lists nothing.
func Refs(ctx context.Context, q store.Queryer, ws int64, object string, ids []string, shown []string, full bool) ([]api.AttachmentInfo, error) {
	if len(shown) == 0 || len(ids) == 0 {
		return nil, nil
	}
	listed, err := core.RefIDs(ctx, q, ws, object, ids...)
	if err != nil {
		return nil, err
	}
	in := map[string]bool{}
	for _, x := range listed {
		in[x] = true
	}
	var keep []string
	for _, x := range shown {
		if in[x] {
			keep = append(keep, x)
		}
	}
	return core.AttachmentInfos(ctx, q, ws, keep, full)
}

// viewRefs lists, on the current-state view, the attachments its summary
// cites as the view shows it, compact (R156): never those of text it cut.
// It is outside the never-cut set: past the view's budget its last entries
// go, counted under omitted's refs.
func viewRefs(ctx context.Context, q store.Queryer, ws int64, ticketID string, out *api.TicketGetOut) error {
	c := out.Current
	if c == nil {
		return nil
	}
	return fitRefs(ctx, q, ws, ticketID, out, ViewBudget, func() int {
		n := core.EncodedLen(out)
		for i := 0; i < 3 && c.UsedBytes != n; i++ {
			c.UsedBytes = n
			n = core.EncodedLen(out)
		}
		return n
	})
}

// fitRefs lists the refs of out's summary and cuts them, last first, until
// size, the size of the response in the shape it is sent, is within
// budget: the view's and the snapshot's one cut of refs.
func fitRefs(ctx context.Context, q store.Queryer, ws int64, ticketID string, out *api.TicketGetOut, budget int, size func() int) error {
	c := out.Current
	sv := c.Summary
	refs, err := Refs(ctx, q, ws, SummaryRefObject, []string{ticketID},
		RefIDsOf([]string{sv.Goal, sv.Status, sv.NextStep, sv.Notes}, sv.StatusEvidence), core.RefsCompact)
	if err != nil || len(refs) == 0 {
		return err
	}
	c.Refs = refs
	cutRefs(out, budget, size)
	return nil
}

// cutRefs cuts out's refs, last first, until size is within budget, after
// an arc's parts (R240): a view keeps the refs that draw its pictures
// before it keeps an arc's parts.
func cutRefs(out *api.TicketGetOut, budget int, size func() int) {
	cutArcParts(out, budget, size)
	c := out.Current
	for size() > budget && len(c.Refs) > 0 {
		c.Refs = c.Refs[:len(c.Refs)-1]
		if c.Omitted == nil {
			c.Omitted = map[string]int{}
		}
		c.Omitted["refs"]++
	}
}
