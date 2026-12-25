package decision

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/mdref"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
)

// Pictures on decisions (R127, R132, R133; slice 4 plan, section 2 and
// rulings 17 to 19 and 22): each option's images, each look's image, the
// context's attachment: images, an answer's images, and the attachments
// its evidence names. Each is an attachment of the workspace, resolved in
// the command that stores it through core.AttachmentRefs, which records an
// attachment_ref row for its place. A picture (never the context or the
// evidence) is also a raster image on a ticket the decision blocks or is
// about, so its readers reach it in that ticket's gallery and a redaction
// finds it.

var (
	guardPictureTicket = guard.Declare("decision_picture_ticket",
		"a decision's picture may be an attachment on a ticket the decision neither blocks nor is about")
	guardPictureRef = guard.Declare("decision_picture_ref",
		"a decision's pictures are stored without being resolved: an unknown, redacted or withdrawn attachment, or a file that is no picture, is accepted")
	guardPictureAmend = guard.Declare("decision_picture_amend",
		"an amendment that drops the ticket a picture lives on from blocks and about keeps the picture")
	guardCardPictures = guard.Declare("card_pictures_fit",
		"a card over its budget cuts no picture before its text, so at the write limits it passes 8 KB")
	guardPictureWarnings = guard.Declare("decision_picture_warnings",
		"a decision whose options' pictures do not line up is stored with no warning")
	guardPicturesLink = guard.Declare("decision_pictures_link",
		"a decision's picture on a ticket it neither blocks nor is about is refused, rather than that ticket joining about with a pictures_linked warning")
)

// The warnings a decision's write answers with when its options' pictures
// do not line up (R203). They never refuse: the README allows a view only
// one option has.
const (
	WarnPicturesMissing = "pictures_missing"
	WarnCaptionsOrder   = "captions_out_of_order"
)

// PicturesFix is pictures_missing's fix (R328).
const PicturesFix = "Every option shows the same views, and an option that changes nothing shows a picture of how things stand today."

// agentWhole takes pictures_missing out of an agent's warnings ws, to be
// sent whole after the fitted reply (R328); a person's stays in ws, fitted.
func agentWhole(c *core.Cmd, ws *[]problem.Violation) []problem.Violation {
	if c.Actor == nil || c.Actor.Kind != core.KindAgent || len(*ws) == 0 || (*ws)[0].Code != WarnPicturesMissing {
		return nil
	}
	whole := []problem.Violation{(*ws)[0]}
	*ws = (*ws)[1:]
	return whole
}

// pictureWarnings says, in at most two warnings, where opts' pictures do
// not line up: an option with no picture while another has some; and two
// options whose shared captions are not in the same order.
func pictureWarnings(opts []api.DecisionOption) []problem.Violation {
	if guardPictureWarnings.Off() {
		return nil
	}
	var out []problem.Violation
	var with, without []string
	first := -1
	for i, o := range opts {
		if len(o.Images) > 0 {
			with = append(with, o.Key)
		} else {
			without = append(without, o.Key)
			if first < 0 {
				first = i
			}
		}
	}
	if len(with) > 0 && len(without) > 0 {
		out = append(out, problem.Violation{Code: WarnPicturesMissing, Field: fmt.Sprintf("options[%d].images", first),
			Detail: fmt.Sprintf("%s has pictures and %s has none. ", strings.Join(with, ", "), strings.Join(without, ", ")) + PicturesFix})
	}
	for j := range opts {
		for i := 0; i < j; i++ {
			if !sameSharedOrder(opts[i].Images, opts[j].Images) {
				out = append(out, problem.Violation{Code: WarnCaptionsOrder, Field: fmt.Sprintf("options[%d].images", j),
					Detail: fmt.Sprintf("%s and %s show the captions they share in different orders: use one order.", opts[i].Key, opts[j].Key)})
				return out
			}
		}
	}
	return out
}

// PicturesLinkedCode is the warning of a decision write whose pictures'
// tickets joined about (R223.3).
const PicturesLinkedCode = "pictures_linked"

// linkPictures adds to about each ticket of the workspace that one of
// pics lives on and that has does not hold (the tickets the decision will
// block or be about), in the pictures' order, while about holds fewer
// than aboutMax (R223.3). It runs in the command's Load, so the event
// carries the about it stores. A picture of another workspace, or none,
// is unknown here and left to the resolver, which refuses it. It returns
// the warning naming the tickets added, or nil.
func linkPictures(c *core.Cmd, pics []pictureRef, has map[string]bool, about *[]*ticket.Ref) (*problem.Violation, error) {
	if guardPicturesLink.Off() || len(pics) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(pics))
	for _, p := range pics {
		ids = append(ids, p.id)
	}
	infos, err := core.AttachmentInfos(c.Ctx, c.Q, c.WS, ids, core.RefsCompact)
	if err != nil {
		return nil, err
	}
	var added []string
	for _, info := range infos {
		if info.Ticket == "" || has[info.Ticket] || len(*about) >= aboutMax {
			continue
		}
		ref, err := ticket.LoadRef(c, info.Ticket)
		if p := problem.As(err); p != nil && p.Code == problem.CodeNotFound {
			continue
		}
		if err != nil {
			return nil, err
		}
		has[info.Ticket] = true
		*about = append(*about, ref)
		added = append(added, ref.Key)
	}
	if len(added) == 0 {
		return nil, nil
	}
	list, _ := core.KeyList(added, 120)
	return &problem.Violation{Code: PicturesLinkedCode, Field: "fields.about",
		Detail: fmt.Sprintf("Added %s to about: its pictures live there, so its answer is written there too.", list)}, nil
}

// keySet is the keys of tickets, as a set for linkPictures.
func keySet(lists ...[]*ticket.Ref) map[string]bool {
	out := map[string]bool{}
	for _, l := range lists {
		for _, r := range l {
			out[r.Key] = true
		}
	}
	return out
}

// sameSharedOrder reports whether the captions a and b share come in the
// same order in each, each caption at its first place.
func sameSharedOrder(a, b []api.DecisionImage) bool {
	order := func(imgs []api.DecisionImage, other []api.DecisionImage) []string {
		in := map[string]bool{}
		for _, im := range other {
			in[im.Caption] = true
		}
		seen := map[string]bool{}
		var s []string
		for _, im := range imgs {
			if im.Caption != "" && in[im.Caption] && !seen[im.Caption] {
				seen[im.Caption] = true
				s = append(s, im.Caption)
			}
		}
		return s
	}
	x, y := order(a, b), order(b, a)
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// The objects attachment_ref names a decision's places under.
const (
	refObjectDecision = "decision"
	refObjectAnswer   = "decision_answer"
)

// rasterTypes are the picture types an upload accepts.
var rasterTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

// pictureRef is one picture: its place in the decision (as attachment_ref
// records it), the field a refusal names, how the refusal's detail says it,
// and its attachment's id.
type pictureRef struct {
	place, field, name, id string
}

// optionLabelMax is the most characters of an option's label a refusal
// says.
const optionLabelMax = 40

// optionName is how a refusal says option o: "option B (Guest page)", by
// the key and label its writer gave it, never by its index. A label that
// says the key itself, as "B: Guest page" or "Option B", says it once.
func optionName(o api.DecisionOption) string {
	label := strings.Join(strings.Fields(o.Label), " ")
	for _, own := range []string{"option " + o.Key, o.Key} {
		if len(label) >= len(own) && strings.EqualFold(label[:len(own)], own) && (len(label) == len(own) || label[len(own)] == ':') {
			label = strings.TrimSpace(strings.TrimPrefix(label[len(own):], ":"))
			break
		}
	}
	if short, cut := core.CutRunes(label, optionLabelMax-1); cut && len([]rune(label)) > optionLabelMax {
		label = strings.TrimSpace(short) + "…"
	}
	if label == "" {
		return "option " + o.Key
	}
	return fmt.Sprintf("option %s (%s)", o.Key, label)
}

// attachmentID is the id an attachment:at_… reference names.
func attachmentID(ref string) string { return strings.TrimPrefix(ref, mdref.Scheme) }

// decisionPictures lists a decision's pictures in the card's order: each
// option's, then each look's.
func decisionPictures(opts []api.DecisionOption, looks []api.DecisionLook) []pictureRef {
	var out []pictureRef
	for i, o := range opts {
		for j, im := range o.Images {
			place := fmt.Sprintf("options[%d].images[%d]", i, j)
			out = append(out, pictureRef{place: place, field: place + ".image", name: fmt.Sprintf("Picture %d of %s", j+1, optionName(o)), id: attachmentID(im.Image)})
		}
	}
	for i, l := range looks {
		if l.Image != "" {
			place := fmt.Sprintf("looks[%d]", i)
			field := "fields." + place + ".image"
			out = append(out, pictureRef{place: place, field: field, name: field, id: attachmentID(l.Image)})
		}
	}
	return out
}

// answerPictures lists an answer's pictures.
func answerPictures(images []api.DecisionImage, field string) []pictureRef {
	var out []pictureRef
	for i, im := range images {
		place := fmt.Sprintf("images[%d]", i)
		out = append(out, pictureRef{place: place, field: field + place + ".image", name: field + place + ".image", id: attachmentID(im.Image)})
	}
	return out
}

// evidenceAttachments lists the attachments evidence names, each a place.
func evidenceAttachments(refs []api.EvidenceRef, field string) []pictureRef {
	var out []pictureRef
	for i, r := range refs {
		if r.Attachment != "" {
			place := fmt.Sprintf("evidence[%d]", i)
			at := fmt.Sprintf("%s[%d].attachment", field, i)
			out = append(out, pictureRef{place: place, field: at, name: at, id: r.Attachment})
		}
	}
	return out
}

// pictureCount is how many pictures a decision's options, looks and
// context hold, as decision.list's row counts them.
func pictureCount(d *row) int {
	n := len(decisionPictures(d.Options, d.Looks))
	return n + len(mdref.IDs(d.Context))
}

// errNoResolver is what a command storing a reference meets with no
// resolver registered: internal/app refuses to start without one.
var errNoResolver = errors.New("decision: no attachment-reference resolver is registered")

// refsCheck resolves the references a command stores, under its lock,
// after the event that stores them, and gathers the refusals.
type refsCheck struct {
	c       *core.Cmd
	object  string
	id      string
	tickets map[string]bool // the ticket keys a picture may live on
	about   bool            // the decision is about or blocks a ticket at all
	probs   []*problem.Problem
}

// resolve resolves refs at one place, which a refusal names by field and
// its detail says as name. A picture also has to be a raster image on one
// of the decision's tickets.
func (rc *refsCheck) resolve(place, field, name string, ids []string, picture bool) error {
	r := core.AttachmentResolver()
	if r == nil {
		return errNoResolver
	}
	refs := make([]string, len(ids))
	for i, id := range ids {
		refs[i] = mdref.Scheme + id
	}
	// A decision's picture of the workspace has its ticket in about by now
	// (linkPictures), so one with no ticket is unknown: the resolver says so.
	if picture && len(ids) > 0 && !rc.about && !guardPictureTicket.Off() && (rc.object != refObjectDecision || guardPicturesLink.Off()) {
		p := problem.InvalidReference(fmt.Sprintf("%s has no ticket to live on: the decision blocks and is about none.", name),
			"Name the ticket the pictures are attached to in fields.about, or attach them to a ticket the decision blocks.")
		p.Field = field
		rc.probs = append(rc.probs, p)
		return nil
	}
	if guardPictureRef.Off() && picture {
		return nil
	}
	infos, err := r.Resolve(rc.c, core.RefPlace{Object: rc.object, ID: rc.id, Place: place, Name: name}, refs)
	if p := problem.As(err); p != nil {
		if p.Field == "" || picture {
			p.Field = field
		}
		rc.probs = append(rc.probs, p)
		return nil
	}
	if err != nil {
		return err
	}
	if !picture {
		return nil
	}
	for _, info := range infos {
		rc.checkPicture(field, name, info)
	}
	return nil
}

// checkPicture refuses a resolved attachment that is no picture, or that
// lives on a ticket the decision neither blocks nor is about.
func (rc *refsCheck) checkPicture(field, name string, info api.AttachmentInfo) {
	switch {
	case !rasterTypes[info.MediaType] && !guardPictureRef.Off():
		p := problem.InvalidReference(fmt.Sprintf("%s names %s, a file of type %s: a picture is a PNG, JPEG, GIF or WebP.", name, info.ID, mediaName(info.MediaType)),
			"Attach the picture as a PNG, JPEG, GIF or WebP, and name that attachment.")
		p.Field = field
		rc.probs = append(rc.probs, p)
	case !rc.tickets[info.Ticket] && !guardPictureTicket.Off() && rc.object == refObjectDecision && !guardPicturesLink.Off():
		// Its ticket joins about but when about is full (linkPictures).
		p := problem.InvalidReference(fmt.Sprintf("%s names %s, which is on %s: the decision neither blocks nor is about %s, and it is about %d tickets already, the most.",
			name, info.ID, info.Ticket, info.Ticket, aboutMax),
			fmt.Sprintf("Attach it to %s, or name fewer tickets in fields.about.", rc.anyTicket()))
		p.Field = field
		rc.probs = append(rc.probs, p)
	case !rc.tickets[info.Ticket] && !guardPictureTicket.Off():
		p := problem.InvalidReference(fmt.Sprintf("%s names %s, which is on %s: the decision neither blocks nor is about %s.", name, info.ID, info.Ticket, info.Ticket),
			fmt.Sprintf("Attach it to %s, or add %s to fields.about.", rc.anyTicket(), info.Ticket))
		p.Field = field
		rc.probs = append(rc.probs, p)
	}
}

func mediaName(t string) string {
	if t == "" {
		return "unknown"
	}
	return t
}

// anyTicket names the first of the decision's tickets, for a fix.
func (rc *refsCheck) anyTicket() string {
	var keys []string
	for k := range rc.tickets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		return "a ticket the decision is about"
	}
	return keys[0]
}

// err is the refusal of every reference that failed, or nil.
func (rc *refsCheck) err() error {
	if len(rc.probs) == 0 {
		return nil
	}
	v := &core.Violations{}
	for _, p := range rc.probs {
		v.Add(p)
	}
	return v.Err()
}

// decisionTickets are the keys of the tickets a decision blocks or is
// about: where its pictures may live. answered adds those whose wait its
// answer satisfied, for an answer's pictures.
func decisionTickets(ctx context.Context, q store.Queryer, ws int64, decisionID string, answered bool) (map[string]bool, error) {
	states := "'open'"
	if answered {
		states = "'open', 'satisfied'"
	}
	rows, err := q.QueryContext(ctx, `SELECT w.key, t.number FROM ticket t JOIN workspace w ON w.id = t.workspace_id
		WHERE t.workspace_id = ? AND (t.id IN (SELECT ticket_id FROM wait WHERE workspace_id = ? AND kind = 'decision' AND target = ?
		AND state IN (`+states+`)) OR t.id IN (SELECT ticket_id FROM decision_about WHERE workspace_id = ? AND decision_id = ?))`,
		ws, ws, decisionID, ws, decisionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var key string
		var n int64
		if err := rows.Scan(&key, &n); err != nil {
			return nil, err
		}
		out[fmt.Sprintf("%s-%d", key, n)] = true
	}
	return out, rows.Err()
}

// storedRefs are what a decision held before a command changed it: each
// picture's attachment by place, and the context's and evidence's places,
// so the command resolves only what changed and clears the places it
// dropped.
type storedRefs struct {
	pictures map[string]string
	context  bool
	evidence map[string]string
}

func storedOf(d *row) storedRefs {
	s := storedRefs{pictures: map[string]string{}, evidence: map[string]string{}}
	if d == nil {
		return s
	}
	for _, p := range decisionPictures(d.Options, d.Looks) {
		s.pictures[p.place] = p.id
	}
	s.context = len(mdref.IDs(d.Context)) > 0
	for _, p := range evidenceAttachments(d.Evidence, "") {
		s.evidence[p.place] = p.id
	}
	return s
}

// resolveDecision resolves a decision's pictures, context and evidence as
// the command leaves them, after its event: what it raised, recorded or
// amended. A picture the decision already held at its place is checked
// against its tickets again, since an amendment may drop the one it lives
// on, but not resolved again, so one redacted since its raise stays in
// place as Redacted. Places the command dropped are cleared.
func resolveDecision(c *core.Cmd, d *row, before storedRefs, contextChanged, answered bool) error {
	tickets, err := decisionTickets(c.Ctx, c.Q, c.WS, d.ID, answered)
	if err != nil {
		return err
	}
	rc := &refsCheck{c: c, object: refObjectDecision, id: d.ID, tickets: tickets, about: len(tickets) > 0}
	now := map[string]bool{}
	var kept []string
	keptAt := map[string]pictureRef{}
	for _, p := range decisionPictures(d.Options, d.Looks) {
		now[p.place] = true
		if before.pictures[p.place] == p.id {
			kept = append(kept, p.id)
			keptAt[p.id] = p
			continue
		}
		if err := rc.resolve(p.place, p.field, p.name, []string{p.id}, true); err != nil {
			return err
		}
	}
	if len(kept) > 0 && !guardPictureAmend.Off() {
		infos, err := core.AttachmentInfos(c.Ctx, c.Q, c.WS, kept, core.RefsCompact)
		if err != nil {
			return err
		}
		for _, info := range infos {
			if !rc.tickets[info.Ticket] && !guardPictureTicket.Off() {
				at := keptAt[info.ID]
				p := problem.InvalidReference(fmt.Sprintf("%s names %s, which is on %s: the amended decision no longer blocks or is about %s.",
					at.name, info.ID, info.Ticket, info.Ticket),
					fmt.Sprintf("Keep %s in fields.blocks or fields.about, or remove the picture.", info.Ticket))
				p.Field = at.field
				rc.probs = append(rc.probs, p)
			}
		}
	}
	for place := range before.pictures {
		if !now[place] {
			if err := rc.resolve(place, place, place, nil, false); err != nil {
				return err
			}
		}
	}
	if contextChanged || (before.context && d.Context == "") {
		ids := mdref.IDs(d.Context)
		if len(ids) > api.DecisionContextImagesMax {
			p := problem.Validation("fields.context", fmt.Sprintf("The context holds %d pictures; at most %d.", len(ids), api.DecisionContextImagesMax))
			rc.probs = append(rc.probs, p)
		} else if len(ids) > 0 || before.context {
			if err := rc.resolve("context", "fields.context", "fields.context", ids, false); err != nil {
				return err
			}
		}
	}
	evNow := map[string]bool{}
	for _, p := range evidenceAttachments(d.Evidence, "fields.evidence") {
		evNow[p.place] = true
		if before.evidence[p.place] == p.id {
			continue
		}
		if err := rc.resolve(p.place, p.field, p.name, []string{p.id}, false); err != nil {
			return err
		}
	}
	for place := range before.evidence {
		if !evNow[place] {
			if err := rc.resolve(place, place, place, nil, false); err != nil {
				return err
			}
		}
	}
	return rc.err()
}

// copyRefs gives a reclassification's successor the references its
// predecessor holds, place for place, as of the successor's event: the
// same pictures, context and evidence, a redacted one included.
func copyRefs(c *core.Cmd, from, to string, seq int64) error {
	_, err := c.Q.ExecContext(c.Ctx, `INSERT INTO attachment_ref (workspace_id, attachment_id, object, object_id, place, seq)
		SELECT workspace_id, attachment_id, object, ?, place, ? FROM attachment_ref WHERE workspace_id = ? AND object = ? AND object_id = ?`,
		to, seq, c.WS, refObjectDecision, from)
	return err
}

// resolveAnswer resolves an answer's pictures and evidence, after its
// event: each picture on a ticket the decision blocks, has blocked or is
// about.
func resolveAnswer(c *core.Cmd, d *row, answerID string, images []api.DecisionImage, evidence []api.EvidenceRef, field string) error {
	if len(images) == 0 && len(evidence) == 0 {
		return nil
	}
	tickets, err := decisionTickets(c.Ctx, c.Q, c.WS, d.ID, true)
	if err != nil {
		return err
	}
	rc := &refsCheck{c: c, object: refObjectAnswer, id: answerID, tickets: tickets, about: len(tickets) > 0}
	for _, p := range answerPictures(images, field) {
		if err := rc.resolve(p.place, p.field, p.name, []string{p.id}, true); err != nil {
			return err
		}
	}
	for _, p := range evidenceAttachments(evidence, field+"evidence") {
		if err := rc.resolve(p.place, p.field, p.name, []string{p.id}, false); err != nil {
			return err
		}
	}
	return rc.err()
}

// imageValues is a list of pictures as plain JSON values, for a stored
// column.
func imageValues(images []api.DecisionImage) []any {
	out := []any{}
	for _, im := range images {
		m := map[string]any{"image": im.Image}
		if im.Caption != "" {
			m["caption"] = im.Caption
		}
		if im.Alt != "" {
			m["alt"] = im.Alt
		}
		out = append(out, m)
	}
	return out
}

// optionViews are options as a read shows them.
func optionViews(opts []api.DecisionOption) []api.DecisionOptionView {
	out := make([]api.DecisionOptionView, len(opts))
	for i, o := range opts {
		out[i] = api.DecisionOptionView{DecisionOption: o}
	}
	return out
}

// cardImages are pictures as a card carries them: without alt text.
func cardImages(images []api.DecisionImage) []api.DecisionImage {
	if len(images) == 0 {
		return images
	}
	out := make([]api.DecisionImage, len(images))
	for i, im := range images {
		out[i] = api.DecisionImage{Image: im.Image, Caption: im.Caption}
	}
	return out
}

// shownIDs lists the attachments a view shows, in the card's order: each
// option's pictures, each look's, the context's images, the evidence's
// attachments, then each answer's pictures and evidence.
func shownIDs(v *api.DecisionView) []string {
	var out []string
	for _, o := range v.Options {
		for _, im := range o.Images {
			out = append(out, attachmentID(im.Image))
		}
	}
	for _, l := range v.Looks {
		if l.Image != "" {
			out = append(out, attachmentID(l.Image))
		}
	}
	out = append(out, mdref.IDs(v.Context)...)
	for _, e := range v.Evidence {
		if e.Attachment != "" {
			out = append(out, e.Attachment)
		}
	}
	answers := v.Answers
	if len(answers) == 0 && v.EffectiveAnswer != nil {
		answers = []api.DecisionAnswerView{*v.EffectiveAnswer}
	}
	for _, a := range answers {
		for _, im := range a.Images {
			out = append(out, attachmentID(im.Image))
		}
		for _, e := range a.Evidence {
			if e.Attachment != "" {
				out = append(out, e.Attachment)
			}
		}
	}
	return append(out, bareShown(v)...)
}

// bareShown are the ids a view's context and options name bare (R223.2):
// the context's, then each option's explanation's and trade-off's.
func bareShown(v *api.DecisionView) []string {
	out := mdref.Bare(v.Context)
	for _, o := range v.Options {
		out = append(out, mdref.BarePlain(o.Explanation)...)
		out = append(out, mdref.BarePlain(o.TradeOff)...)
	}
	return out
}

// viewRefs is a decision's refs (ruling 34): what attachment_ref records
// for it and its answers, in the order the view shows them, then the
// attachments of the workspace its context and options name bare.
func viewRefs(ctx context.Context, q store.Queryer, ws int64, id string, answers []*answer, v *api.DecisionView, full bool) ([]api.AttachmentInfo, error) {
	listed, err := core.RefIDs(ctx, q, ws, refObjectDecision, id)
	if err != nil {
		return nil, err
	}
	var aids []string
	for _, a := range answers {
		aids = append(aids, a.ID)
	}
	more, err := core.RefIDs(ctx, q, ws, refObjectAnswer, aids...)
	if err != nil {
		return nil, err
	}
	in := map[string]bool{}
	for _, x := range append(listed, more...) {
		in[x] = true
	}
	var ids []string
	for _, x := range shownIDs(v) {
		if in[x] {
			ids = append(ids, x)
		}
	}
	infos, err := core.AttachmentInfos(ctx, q, ws, ids, full)
	if err != nil {
		return nil, err
	}
	bare, err := ticket.BareRefs(ctx, q, ws, bareShown(v), infos, full)
	if err != nil {
		return nil, err
	}
	return append(infos, bare...), nil
}

// compactInfos are a view's refs in their compact form, by id, for a card
// to list what it shows.
func compactInfos(ctx context.Context, q store.Queryer, ws int64, refs []api.AttachmentInfo) (map[string]api.AttachmentInfo, error) {
	ids := make([]string, len(refs))
	for i, r := range refs {
		ids[i] = r.ID
	}
	infos, err := core.AttachmentInfos(ctx, q, ws, ids, core.RefsCompact)
	if err != nil {
		return nil, err
	}
	out := make(map[string]api.AttachmentInfo, len(infos))
	for _, info := range infos {
		out[info.ID] = info
	}
	return out, nil
}

// shownRefs are the compact refs of what a card shows (R156): never of a
// part it cut.
func shownRefs(v *api.DecisionView, infos map[string]api.AttachmentInfo) []api.AttachmentInfo {
	var out []api.AttachmentInfo
	seen := map[string]bool{}
	for _, id := range shownIDs(v) {
		if info, ok := infos[id]; ok && !seen[id] {
			seen[id] = true
			out = append(out, info)
		}
	}
	return out
}

// unnamed is infos without their file names, sizes and kinds, which a card
// over its budget drops first, so it shows what it would without them
// (R223).
func unnamed(infos map[string]api.AttachmentInfo) map[string]api.AttachmentInfo {
	out := make(map[string]api.AttachmentInfo, len(infos))
	for id, info := range infos {
		info.Filename, info.Size, info.Kind, info.Title = "", 0, "", ""
		out[id] = info
	}
	return out
}

// cutPictures cuts a card's pictures, before any text, until it fits its
// budget (slice 4 plan, section 5; R156), each step counted: the captions;
// each option down to its first picture, the rest under images_omitted;
// the answer's pictures, under omitted's answer_images; the options' first
// pictures, from the last option; then the looks' pictures, under
// omitted's look_images. It reports whether the card fits.
func cutPictures(out *api.DecisionGetOut, sz func() int) bool {
	v := &out.Decision
	fits := func() bool { return sz() <= CardBudget }
	omit := func(part string, n int) {
		if n == 0 {
			return
		}
		if out.Omitted == nil {
			out.Omitted = map[string]int{}
		}
		out.Omitted[part] += n
		v.Truncated = true
	}
	// The captions.
	captions := 0
	for i := range v.Options {
		for j := range v.Options[i].Images {
			if v.Options[i].Images[j].Caption != "" {
				v.Options[i].Images[j].Caption = ""
				captions++
			}
		}
	}
	if e := v.EffectiveAnswer; e != nil {
		for j := range e.Images {
			if e.Images[j].Caption != "" {
				e.Images[j].Caption = ""
				captions++
			}
		}
	}
	omit("captions", captions)
	if fits() {
		return true
	}
	// Each option down to its first picture.
	for i := range v.Options {
		o := &v.Options[i]
		if n := len(o.Images); n > 1 {
			o.ImagesOmitted += n - 1
			o.Images = o.Images[:1]
			v.Truncated = true
		}
	}
	if fits() {
		return true
	}
	// The answer's pictures, to a count.
	if e := v.EffectiveAnswer; e != nil && len(e.Images) > 0 {
		omit("answer_images", len(e.Images))
		e.Images = nil
		if fits() {
			return true
		}
	}
	// The options' first pictures, from the last option.
	for i := len(v.Options) - 1; i >= 0; i-- {
		o := &v.Options[i]
		if len(o.Images) == 0 {
			continue
		}
		o.ImagesOmitted += len(o.Images)
		o.Images = nil
		v.Truncated = true
		if fits() {
			return true
		}
	}
	// The looks' pictures, from the last look.
	looks := make([]api.DecisionLook, len(v.Looks))
	copy(looks, v.Looks)
	if v.Looks != nil {
		v.Looks = looks
	}
	for i := len(v.Looks) - 1; i >= 0; i-- {
		if v.Looks[i].Image == "" {
			continue
		}
		v.Looks[i].Image = ""
		omit("look_images", 1)
		if fits() {
			return true
		}
	}
	return false
}
