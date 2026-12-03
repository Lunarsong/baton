package ticket

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/mdref"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// An arc's pictures (BAT-148): fields.pictures is what the result will
// look like, a list of the arc's own pictures with captions and numbered
// callouts. ticket.update sets it, as a person at the arcs permission's
// edit or an agent with write on the arc (the planner); the arc's history
// keeps it with its other fields. ticket.pictures reads it with the steps'
// pictures and diagrams, from their details, and ticket.get counts them.
const (
	FieldPictures = workflow.FieldPictures
	// PicturesRefObject is the object attachment_ref names an arc's
	// pictures under, each at pictures[i].
	PicturesRefObject = "ticket"
	// mermaid is a diagram's fence, in any case (mdref.Fences).
	mermaid = "mermaid"
)

var (
	guardPicturesShape = guard.Declare("arc_pictures_shape",
		"an arc's pictures are kept past 12, with a caption or label past 60 characters, past 9 callouts, a point outside 0 to 100, or a field of no picture")
	guardPicturesOwn = guard.Declare("arc_pictures_own",
		"an arc's pictures name an attachment of another ticket, or one that is no image")
	guardPicturesEdit = guard.Declare("arc_pictures_edit",
		"a person below the arcs permission's edit sets an arc's pictures")
	guardPicturesByUpdate = guard.Declare("arc_pictures_by_update",
		"a move or a proposed move sets an arc's pictures, past ticket.update's own-arc, edit-level and reference checks")
	guardPicturesFound = guard.Declare("arc_pictures_found",
		"an arc's Pictures panel and pictures_count count a picture whose image is no attachment (redacted, or a cited id that is none), so the head and the tiles disagree")
	guardPicturesNoPage = guard.Declare("arc_pictures_no_page",
		"an arc's Pictures panel and pictures_count count a page cited in a step's detail as a picture, though its card shows on the Pages line")
)

// picturesOnMove refuses fields.pictures carried by a move or a proposed
// move of key: ticket.update alone sets them, where the arc's own
// attachments, the arcs permission's edit and each picture's reference
// are checked and recorded (R378).
func picturesOnMove(key string, fields map[string]any) *problem.Problem {
	if _, ok := fields[FieldPictures]; !ok || guardPicturesByUpdate.Off() {
		return nil
	}
	p := problem.Validation("fields."+FieldPictures, "An arc's pictures are set with ticket.update, not with a move.")
	p.Fix = fmt.Sprintf("Send the move without fields.pictures, and set them with ticket.update (PATCH /v1/tickets/%s).", key)
	return p
}

// checkPictures checks fields.pictures' shape (checkBuiltin): a list of at
// most api.ArcPicturesMax pictures, each an attachment: image with a
// caption and up to api.ArcCalloutsMax callouts, a point in percent and a
// label; captions and labels are at most api.ArcPictureTextMax characters
// on one line. A nil value clears it.
func checkPictures(v any) *problem.Problem {
	const field = "fields." + FieldPictures
	if v == nil || guardPicturesShape.Off() {
		return nil
	}
	bad := func(format string, a ...any) *problem.Problem {
		return problem.Validation(field, "fields.pictures "+fmt.Sprintf(format, a...)+".")
	}
	line := func(s any, what string, i, j int) *problem.Problem {
		text, ok := s.(string)
		where := fmt.Sprintf("picture %d's %s", i+1, what)
		if j >= 0 {
			where = fmt.Sprintf("picture %d's callout %d's %s", i+1, j+1, what)
		}
		switch {
		case !ok:
			return bad("%s is not text", where)
		case strings.ContainsAny(text, "\r\n"):
			return bad("%s holds a line break", where)
		case utf8.RuneCountInString(text) > api.ArcPictureTextMax:
			return bad("%s has %d characters; at most %d", where, utf8.RuneCountInString(text), api.ArcPictureTextMax)
		}
		return nil
	}
	list, ok := v.([]any)
	if !ok {
		return bad("is a list of pictures")
	}
	if len(list) > api.ArcPicturesMax {
		return bad("has %d pictures; at most %d", len(list), api.ArcPicturesMax)
	}
	for i, raw := range list {
		p, ok := raw.(map[string]any)
		if !ok {
			return bad("picture %d is not an object of image, caption and callouts", i+1)
		}
		for k := range p {
			if k != "image" && k != "caption" && k != "callouts" {
				return bad("picture %d has %q; a picture has image, caption and callouts", i+1, k)
			}
		}
		if s, _ := p["image"].(string); !attachmentIDForm.MatchString(strings.TrimPrefix(s, mdref.Scheme)) || !strings.HasPrefix(s, mdref.Scheme) {
			return bad("picture %d's image is attachment: and the id of an image attached to the arc", i+1)
		}
		if c, ok := p["caption"]; ok {
			if pr := line(c, "caption", i, -1); pr != nil {
				return pr
			}
		}
		calls, ok := p["callouts"].([]any)
		if !ok && p["callouts"] != nil {
			return bad("picture %d's callouts are a list", i+1)
		}
		if len(calls) > api.ArcCalloutsMax {
			return bad("picture %d has %d callouts; at most %d", i+1, len(calls), api.ArcCalloutsMax)
		}
		for j, rc := range calls {
			c, ok := rc.(map[string]any)
			if !ok || len(c) != 3 {
				return bad("picture %d's callout %d is an object of x, y and label", i+1, j+1)
			}
			for _, axis := range []string{"x", "y"} {
				n, ok := c[axis].(float64)
				if !ok || n < 0 || n > 100 || n != math.Trunc(n) {
					return bad("picture %d's callout %d's %s is a whole percent from 0 to 100", i+1, j+1, axis)
				}
			}
			if pr := line(c["label"], "label", i, j); pr != nil {
				return pr
			}
			if s, _ := c["label"].(string); strings.TrimSpace(s) == "" {
				return bad("picture %d's callout %d's label is empty", i+1, j+1)
			}
		}
	}
	return nil
}

// picturesOwn refuses pictures naming an attachment that is not an image
// attached to the ticket itself (422 invalid_reference); checkPictures
// has the shape. It reads, so update's Load runs it.
func picturesOwn(c *core.Cmd, ticketID string, set map[string]any) ([]*problem.Problem, error) {
	list, ok := set[FieldPictures].([]any)
	if !ok || guardPicturesOwn.Off() {
		return nil, nil
	}
	for i, raw := range list {
		p, _ := raw.(map[string]any)
		s, _ := p["image"].(string)
		id := strings.TrimPrefix(s, mdref.Scheme)
		if !attachmentIDForm.MatchString(id) {
			continue
		}
		var kind string
		err := c.Q.QueryRowContext(c.Ctx, "SELECT kind FROM attachment WHERE workspace_id = ? AND ticket_id = ? AND id = ?", c.WS, ticketID, id).Scan(&kind)
		if err != nil && !store.IsNoRows(err) {
			return nil, err
		}
		if kind != "image" {
			why := fmt.Sprintf("fields.pictures picture %d names %s, which is no image attached to this arc.", i+1, id)
			pr := problem.InvalidReference(why, "Attach the picture to the arc, then name it; an arc's pictures are its own.")
			pr.Field = "fields." + FieldPictures
			return []*problem.Problem{pr}, nil
		}
	}
	return nil, nil
}

// picturesEdit refuses a person below the arcs permission's edit who sets
// an arc's pictures (403 arcs_permission_required). An agent reaches them
// with write on the arc, and the arc's lease, as its other fields.
func picturesEdit(c *core.Cmd, cfg *workflow.Config, tk *row, fields map[string]any) error {
	if _, ok := fields[FieldPictures]; !ok || tk.Type != cfg.ArcType() || c.Actor.Kind != core.KindHuman || guardPicturesEdit.Off() {
		return nil
	}
	var access, arcs string
	err := c.Q.QueryRowContext(c.Ctx, "SELECT access, arcs FROM membership WHERE workspace_id = ? AND actor_id = ?", c.WS, c.Actor.ID).
		Scan(&access, &arcs)
	if err != nil && !store.IsNoRows(err) {
		return err
	}
	if access == "admin" || arcs == core.ArcsEdit {
		return nil
	}
	return arcsRefusal(c, "Setting the pictures of "+tk.key(c.WSKey), core.ArcsEdit)
}

// resolvePictures records each picture of the list after the command at
// pictures[i] in attachment_ref, in the command that sets it, after its
// event, and clears the places past its end up to the list before.
func resolvePictures(c *core.Cmd, ticketID string, before, after any) error {
	if guardAttachmentRefs.Off() {
		return nil
	}
	r := core.AttachmentResolver()
	if r == nil {
		return errNoResolver
	}
	was, now := pictureList(before), pictureList(after)
	for i := 0; i < max(len(was), len(now)); i++ {
		var refs []string
		if i < len(now) {
			refs = []string{now[i].Image}
		}
		place := core.RefPlace{Object: PicturesRefObject, ID: ticketID, Place: fmt.Sprintf("pictures[%d]", i)}
		if _, err := r.Resolve(c, place, refs); err != nil {
			if pr := problem.As(err); pr != nil {
				pr.Field = "fields." + FieldPictures
				return pr
			}
			return err
		}
	}
	return nil
}

// pictureList reads a stored fields.pictures; anything else is none.
func pictureList(v any) []api.ArcPicture {
	if v == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out []api.ArcPicture
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}

// stepPictures are the pictures and diagrams of each step of an arc whose
// detail shows any, in plan order; dropped steps are left out.
func stepPictures(ctx context.Context, q store.Queryer, ws int64, arcID string) ([]api.PictureStep, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, text, detail FROM item WHERE workspace_id = ? AND ticket_id = ? AND state <> 'dropped'
		AND detail IS NOT NULL AND (detail LIKE '%![%' OR LOWER(detail) LIKE '%`+mermaid+`%') ORDER BY position, touched_seq DESC, id`, ws, arcID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []api.PictureStep
	for rows.Next() {
		var s api.PictureStep
		var detail string
		if err := rows.Scan(&s.Item, &s.Text, &detail); err != nil {
			return nil, err
		}
		s.Pictures, s.Diagrams = []api.ArcPicture{}, mdref.Fences(detail, mermaid)
		for _, im := range mdref.Images(detail) {
			if id, ok := mdref.ID(im.Destination); ok {
				s.Pictures = append(s.Pictures, api.ArcPicture{Image: mdref.Scheme + id, Caption: im.Alt})
			}
		}
		if s.Diagrams == nil {
			s.Diagrams = []string{}
		}
		if len(s.Pictures)+len(s.Diagrams) > 0 {
			out = append(out, s)
		}
	}
	return out, rows.Err()
}

// arcPictures reads arc r's pictures as its Pictures panel shows them: the
// result, each step's group in plan order, and refs, each attachment they
// show (full or compact, core.AttachmentInfos). A picture whose image is no
// attachment of the workspace (a redacted image, or a step's detail citing
// an id that is none) shows nothing, so it is left out and counts for
// nothing, and a step left with no picture or diagram is no group.
func arcPictures(ctx context.Context, q store.Queryer, ws int64, r *row, full bool) ([]api.ArcPicture, []api.PictureStep, []api.AttachmentInfo, error) {
	result := pictureList(r.Fields[FieldPictures])
	steps, err := stepPictures(ctx, q, ws, r.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	var ids []string
	add := func(ps []api.ArcPicture) {
		for _, p := range ps {
			ids = append(ids, strings.TrimPrefix(p.Image, mdref.Scheme))
		}
	}
	add(result)
	for _, s := range steps {
		add(s.Pictures)
	}
	refs, err := core.AttachmentInfos(ctx, q, ws, ids, full)
	if err != nil {
		return nil, nil, nil, err
	}
	found := map[string]bool{}
	pictures := refs[:0]
	for _, a := range refs {
		// A page is no picture: its card shows on the arc's Pages line.
		if a.Kind == api.AttachmentPage && !guardPicturesNoPage.Off() {
			continue
		}
		found[a.ID] = true
		pictures = append(pictures, a)
	}
	refs = pictures
	shown := func(ps []api.ArcPicture) []api.ArcPicture {
		out := []api.ArcPicture{}
		for _, p := range ps {
			if id, ok := strings.CutPrefix(p.Image, mdref.Scheme); ok && (found[id] || guardPicturesFound.Off()) {
				out = append(out, p)
			}
		}
		return out
	}
	result = shown(result)
	var kept []api.PictureStep
	for _, s := range steps {
		if s.Pictures = shown(s.Pictures); len(s.Pictures)+len(s.Diagrams) > 0 {
			kept = append(kept, s)
		}
	}
	return result, kept, refs, nil
}

// picturesCount is what arc r's Pictures panel shows (arcPictures), what
// its head counts; 0 for any other ticket.
func picturesCount(ctx context.Context, q store.Queryer, ws int64, sp *space, r *row) (int, error) {
	if r.Type != sp.Config.ArcType() {
		return 0, nil
	}
	result, steps, _, err := arcPictures(ctx, q, ws, r, core.RefsCompact)
	n := len(result)
	for _, s := range steps {
		n += len(s.Pictures) + len(s.Diagrams)
	}
	return n, err
}

// getPictures is ticket.pictures: an arc's pictures, grouped, within
// api.TicketPicturesBudget, with each attachment they show, whole.
func getPictures(ctx context.Context, c *core.ReadCmd, in *api.TicketPicturesIn) (*api.TicketPicturesOut, error) {
	var out *api.TicketPicturesOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		sp, err := loadSpace(ctx, q, c.WS)
		if err != nil {
			return err
		}
		r, err := loadByKey(ctx, q, c.WS, in.Key)
		if err != nil {
			return err
		}
		out = &api.TicketPicturesOut{Key: r.key(sp.Key), Result: []api.ArcPicture{}, Steps: []api.PictureStep{}, Refs: []api.AttachmentInfo{}, AsOfSeq: sp.EventSeq}
		if r.Type != sp.Config.ArcType() {
			return nil
		}
		result, steps, refs, err := arcPictures(ctx, q, c.WS, r, core.RefsFull)
		if err != nil {
			return err
		}
		out.Result = result
		out.Count = len(result)
		for _, s := range steps {
			out.Count += len(s.Pictures) + len(s.Diagrams)
		}
		if steps != nil {
			out.Steps = steps
		}
		if refs != nil {
			out.Refs = refs
		}
		fitPictures(out)
		return nil
	})
	return out, err
}

// fitPictures cuts steps whole, from the end, while the read is over its
// budget, counting them in omitted_steps, and then the refs only the cut
// steps showed.
func fitPictures(out *api.TicketPicturesOut) {
	size := func() int { return core.EncodedLen(out) }
	if size() <= api.TicketPicturesBudget {
		return
	}
	for len(out.Steps) > 0 && size() > api.TicketPicturesBudget {
		out.Steps = out.Steps[:len(out.Steps)-1]
		out.OmittedSteps++
	}
	shown := map[string]bool{}
	for _, p := range out.Result {
		shown[strings.TrimPrefix(p.Image, mdref.Scheme)] = true
	}
	for _, s := range out.Steps {
		for _, p := range s.Pictures {
			shown[strings.TrimPrefix(p.Image, mdref.Scheme)] = true
		}
	}
	kept := out.Refs[:0]
	for _, info := range out.Refs {
		if shown[info.ID] {
			kept = append(kept, info)
		}
	}
	out.Refs = kept
}
