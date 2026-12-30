package decision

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
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/wait"
	"baton/internal/workflow"
)

var (
	guardWaitingOn = guard.Declare("waiting_on",
		"waiting_on=me lists every open decision of the caller's workspaces, not what the caller may answer, finalise or ratify")
	guardDecisionSearch = guard.Declare("decision_search",
		"q matches only the question, not the options, the answers' words or the reasons")
	guardDecisionTicket = guard.Declare("decision_ticket",
		"ticket= is ignored: the list holds every ticket's decisions")
	guardListLean = guard.Declare("list_lean",
		"waiting_on=me leaves out what the caller is asked to weigh in on, so the Decide tab counts a leaning it never lists")
)

// The paging of decision.list (appendix A7, C2).
const (
	DefaultLimit = 20
	MaxLimit     = 200
	// RowBudget and SearchRowBudget bound a row without and with q.
	RowBudget       = api.DecisionRowMax
	SearchRowBudget = api.DecisionSearchRowMax
	// CardBudget bounds view=card.
	CardBudget = api.DecisionCardMax
)

// The card's cuts (slice 2b plan, section 5), in order.
const (
	cardContext     = 600
	cardEvidence    = 3
	cardBlocks      = 5
	cardExplanation = 150
	cardAnswer      = 280
	cardName        = 45
	cardLean        = 200 // a leaning's line, as decision.lean takes it
	searchAnswer    = 280
	searchComment   = 140
	searchReason    = 140
	searchTickets   = 5
)

// viewOf is a decision whole, as decision.get answers it.
func viewOf(ctx context.Context, c *core.ReadCmd, q store.Queryer, sp *space, d *row) (api.DecisionView, error) {
	v := api.DecisionView{Key: d.Key(), Kind: d.Kind, State: d.State, Version: d.Version, Question: d.Question, Context: d.Context,
		Options: optionViews(d.Options), Recommendation: d.Rec, OnDeadlineSent: d.OnDeadlineSent, EscalatedAt: d.EscalatedAt, Addressee: d.Addressee, Addressees: d.to(),
		DelegatedTo: d.DelegatedTo, Urgency: d.Urgency, Evidence: d.Evidence, RequiresRatification: d.RequiresRatification,
		Ratification: d.Ratification, RatifiedBy: d.RatifiedBy, RatificationDue: d.RatificationDue, Blocks: []string{},
		Answers: []api.DecisionAnswerView{}, UnrelatedTo: d.UnrelatedTo, Source: d.Source, SupersedesVersion: d.SupersedesVersion}
	if err := withShares(ctx, q, sp.ID, d); err != nil {
		return v, err
	}
	v.Shared, v.Leanings = sharedView(d), leaningsView(d)
	if d.OnDeadline != "" {
		v.Default = &api.DecisionDefault{Option: d.DefaultOption, Deadline: d.Deadline, OnDeadline: d.OnDeadline}
	}
	v.Overdue = d.pending() && d.Deadline > 0 && d.Deadline <= c.Now
	if d.TakenUntil > c.Now {
		v.TakenBy, v.TakenUntil = d.TakenBy, d.TakenUntil
	}
	mems, err := members(ctx, q, d.WS)
	if err != nil {
		return v, err
	}
	v.RatifiedBy = d.ratifier(mems) // who confirms it now
	if d.own() && d.Ratification == api.RatificationPending {
		v.OwnRecord = d.ownRecordOf(&sp.Config, c.Actor, mems)
	}
	auth := effective(&sp.Config, d.Kind, d.to(), mems)
	// Only humans may answer it where its authority says so, or where no
	// agent could answer it as addressed (A6). An agent's own record asked
	// nobody: its kind alone says it (BAT-185).
	v.HumanOnly = auth.HumanOnly || (!d.own() || guardOwnHumanOnly.Off()) && !agentsCan(auth, d.to(), d.RaisedBy, mems)
	v.WhoCan = readWhoCan(ctx, c, q, auth, d, mems)
	opens, err := wait.OpenOn(ctx, q, d.WS, wait.KindDecision, d.ID)
	if err != nil {
		return v, err
	}
	for _, w := range opens {
		v.Blocks = append(v.Blocks, w.TicketKey)
	}
	v.BlocksCount = len(v.Blocks)
	if v.BlocksLeaving, err = blocksLeaving(ctx, q, &sp.Config, d.WS, opens); err != nil {
		return v, err
	}
	if v.About, err = aboutKeys(ctx, q, d.WS, d.ID); err != nil {
		return v, err
	}
	if len(d.Looks) > 0 {
		v.Looks = d.Looks
	}
	keys, err := keysOf(ctx, q, d.WS, d.WSKey, []string{d.SupersedesID, d.SupersededByID, d.ReclassifiedToID})
	if err != nil {
		return v, err
	}
	v.Supersedes, v.SupersededBy, v.ReclassifiedTo = keys[d.SupersedesID], keys[d.SupersededByID], keys[d.ReclassifiedToID]
	answers, err := answersOf(ctx, q, d.WS, d.ID)
	if err != nil {
		return v, err
	}
	var ids []string
	for _, a := range answers {
		ids = append(ids, a.By)
	}
	names, err := handles(ctx, q, ids)
	if err != nil {
		return v, err
	}
	marked, err := coordinatorAnswers(ctx, q, d.WS, answers)
	if err != nil {
		return v, err
	}
	var eff *answer
	for _, a := range answers {
		av := answerView(a, names[a.By])
		av.Coordinator = marked[a.Seq]
		v.Answers = append(v.Answers, av)
		if a.ID == d.EffectiveAnswerID {
			x := av
			v.EffectiveAnswer, eff = &x, a
		}
	}
	v.InForce = inForce(d)
	v.HumanBacked = humanBacked(d, eff)
	if v.Raised.By, err = eventActor(ctx, q, d.WS, d.CreatedSeq); err != nil {
		return v, err
	}
	v.Raised.At, v.Raised.Seq = d.CreatedAt, d.CreatedSeq
	var last int64
	if err := q.QueryRowContext(ctx, "SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ? AND object_id = ?", d.WS, d.ID).
		Scan(&last); err != nil {
		return v, err
	}
	if last > 0 {
		var at int64
		var actor string
		if err := q.QueryRowContext(ctx, "SELECT at, actor FROM event WHERE workspace_id = ? AND seq = ?", d.WS, last).Scan(&at, &actor); err != nil {
			return v, err
		}
		v.Changed = api.Changed{At: at, Seq: last, By: actorJSON(actor)}
	}
	if v.UnrelatedTo == nil {
		v.UnrelatedTo = []string{}
	}
	if v.Refs, err = viewRefs(ctx, q, d.WS, d.ID, answers, &v, core.RefsFull); err != nil {
		return v, err
	}
	return v, nil
}

func actorJSON(raw string) api.Actor {
	var a api.Actor
	_ = json.Unmarshal([]byte(raw), &a)
	return a
}

// coordinatorAnswers are the answers a coordinator gave for people, by the
// seq of the event that recorded each: the events whose payload carries
// as_coordinator (BAT-D55 A), read in one query.
func coordinatorAnswers(ctx context.Context, q store.Queryer, ws int64, answers []*answer) (map[int64]bool, error) {
	out := map[int64]bool{}
	args := []any{ws, `%"as_coordinator":true%`}
	for _, a := range answers {
		if a.Seq != 0 {
			args = append(args, a.Seq)
		}
	}
	if len(args) == 2 {
		return out, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT seq, payload FROM event WHERE workspace_id = ? AND payload LIKE ? AND seq IN (?`+
		strings.Repeat(", ?", len(args)-3)+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var seq int64
		var raw string
		if err := rows.Scan(&seq, &raw); err != nil {
			return nil, err
		}
		var p answerPayload
		if json.Unmarshal([]byte(raw), &p) == nil && p.AsCoordinator {
			out[seq] = true
		}
	}
	return out, rows.Err()
}

// answerView is one answer whole: its words byte for byte, its answerer's
// identity as at the answer, and the addressee it answered for.
func answerView(a *answer, handle string) api.DecisionAnswerView {
	return api.DecisionAnswerView{ID: a.ID, Kind: a.Kind, Option: a.Option, Text: a.Text, Comment: a.Comment, Reasoning: a.Reasoning, Images: a.Images,
		Evidence: a.Evidence, DelegateTo: a.DelegateTo, RequestsRatification: a.RequestsRatification, Overrides: a.Overrides,
		HumanBacked: a.HumanBacked, ViaToken: a.viaToken(), Addressee: a.Addressee, Source: a.Source, ConfigVersion: a.ConfigVersion,
		At: a.At, Seq: a.Seq, By: actorOfAnswer(a, handle), Client: a.Client, ClientHint: a.ClientHint, Batch: a.Batch}
}

// blocksLeaving names the move each blocked ticket waits on, by its key:
// the state it is in, when an edge out of that state names decision waits
// in no_open_waits. A ticket none of whose moves out wait on the decision
// is left out; nil when none waits so.
func blocksLeaving(ctx context.Context, q store.Queryer, cfg *workflow.Config, ws int64, opens []wait.Wait) (map[string]string, error) {
	if len(opens) == 0 {
		return nil, nil
	}
	args := []any{ws}
	for _, w := range opens {
		args = append(args, w.TicketID)
	}
	rows, err := q.QueryContext(ctx, "SELECT id, state FROM ticket WHERE workspace_id = ? AND id IN ("+placeholders(len(opens))+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	states := map[string]string{}
	for rows.Next() {
		var id, state string
		if err := rows.Scan(&id, &state); err != nil {
			return nil, err
		}
		states[id] = state
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out map[string]string
	for _, w := range opens {
		state := states[w.TicketID]
		for _, e := range cfg.Workflow.Transitions {
			if e.To != state && contains(e.From, state) && contains(e.Guards.NoOpenWaits, wait.KindDecision) {
				if out == nil {
					out = map[string]string{}
				}
				out[w.TicketKey] = state
				break
			}
		}
	}
	return out, nil
}

// readWhoCan is whoCanAnswer for a read.
func readWhoCan(ctx context.Context, c *core.ReadCmd, q store.Queryer, a authority, d *row, mems []*member) problem.WhoCan {
	e := c.Engine()
	who := e.WhoCan(ctx, q, c.Actor, core.WhoCanQuery{Workspace: d.WS, Kind: core.KindHuman, Credential: core.CredWebSession,
		Access: []string{"admin", "member"}, Roles: a.Kind.Roles})
	if d.EscalatedAt > 0 && len(a.Kind.Roles) > 0 {
		admins := e.WhoCan(ctx, q, c.Actor, core.WhoCanQuery{Workspace: d.WS, Kind: core.KindHuman, Access: []string{"admin"}})
		for _, p := range admins.Actors {
			if !contains(who.Actors, p) && len(who.Actors) < core.MaxWhoCan {
				who.Actors = append(who.Actors, p)
			}
		}
		who.Access = []string{"admin", "member"}
	}
	addAgents(&who, a, d, mems)
	if who.Actors == nil {
		who.Actors = []string{}
	}
	return who
}

// getDecision is decision.get: whole, or view=card within 8 KB.
func getDecision(ctx context.Context, c *core.ReadCmd, in *api.DecisionGetIn) (*api.DecisionGetOut, error) {
	var out *api.DecisionGetOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		sp, err := loadSpace(ctx, q, c.WS)
		if err != nil {
			return err
		}
		d, err := byKey(ctx, q, c.WS, in.Key)
		if err != nil {
			return err
		}
		v, err := viewOf(ctx, c, q, sp, d)
		if err != nil {
			return err
		}
		out = &api.DecisionGetOut{Decision: v, AsOfSeq: sp.EventSeq}
		if in.View == "card" {
			infos, err := compactInfos(ctx, q, d.WS, v.Refs)
			if err != nil {
				return err
			}
			fitCard(out, infos)
		}
		return nil
	})
	return out, err
}

// fitCard cuts a decision to its card (slice 2b plan, section 5). Never
// cut: the question; each option's key, label and trade-off; the
// recommendation, default, addressee, kind, state and version. Cut, in
// order and counted under omitted: the context to 600 characters (ending
// on a whole word when it can, then "…"), the evidence to 3, the blocks to 5
// (with the moves they wait on), the
// explanations to 150, the answer and comment to 280, every answer but the
// one in force; then the pictures, before any text; then C1's overflow
// rule; then the moves the blocked tickets wait on, the evidence and the
// looks; then whom it was shared with and the leanings (R406 part 4),
// each from the last; and last the others it asks past the addressee
// (R406), which a card asking one leaves out.
func fitCard(out *api.DecisionGetOut, infos map[string]api.AttachmentInfo) {
	v := &out.Decision
	if len(v.Addressees) < 2 {
		v.Addressees = nil // a card asking one says it by addressee alone (R406)
	}
	om := map[string]int{}
	cut := false
	mark := func(part string, did bool, n int) {
		if did {
			om[part] += n
			cut = true
		}
	}
	var c bool
	v.Context, c = core.CutWords(v.Context, cardContext)
	mark("context", c, 1)
	if n := len(v.Evidence); n > cardEvidence {
		v.Evidence = v.Evidence[:cardEvidence]
		mark("evidence", true, n-cardEvidence)
	}
	if n := len(v.Blocks); n > cardBlocks {
		v.Blocks = v.Blocks[:cardBlocks]
		mark("blocks", true, n-cardBlocks)
		leaving := map[string]string{}
		for _, k := range v.Blocks {
			if st, ok := v.BlocksLeaving[k]; ok {
				leaving[k] = st
			}
		}
		v.BlocksLeaving = nil
		if len(leaving) > 0 {
			v.BlocksLeaving = leaving
		}
	}
	opts := make([]api.DecisionOptionView, len(v.Options))
	for i, o := range v.Options {
		var c bool
		o.Explanation, c = core.CutRunes(o.Explanation, cardExplanation)
		o.Truncated = c
		mark("explanations", c, 1)
		// Its first five pictures, without alt text (section 5).
		if n := len(o.Images); n > api.DecisionCardImages {
			o.ImagesOmitted = n - api.DecisionCardImages
			o.Images = o.Images[:api.DecisionCardImages]
		}
		o.Images = cardImages(o.Images)
		opts[i] = o
	}
	v.Options = opts
	if v.EffectiveAnswer != nil {
		e := *v.EffectiveAnswer
		var c1, c2, c3, c4 bool
		e.Text, c1 = core.CutRunes(e.Text, cardAnswer)
		e.Comment, c2 = core.CutRunes(e.Comment, cardAnswer)
		e.Reasoning, c3 = core.CutRunes(e.Reasoning, cardAnswer)
		e.ClientHint, c4 = core.CutRunes(e.ClientHint, cardName)
		if n := len(e.Evidence); n > cardEvidence {
			e.Evidence = e.Evidence[:cardEvidence]
			c4 = true
		}
		e.Images = cardImages(e.Images)
		e.Truncated = c1 || c2 || c3 || c4
		mark("answer", e.Truncated, 1)
		v.EffectiveAnswer = &e
	}
	if n := len(v.Answers); n > 0 {
		v.Answers = []api.DecisionAnswerView{}
		mark("answers", true, n)
	}
	v.Truncated = cut
	if len(om) > 0 {
		out.Omitted = om
	}
	v.Refs = shownRefs(v, infos)
	sz := func() int {
		v.Refs = shownRefs(v, infos)
		n := size(out)
		for i := 0; i < 3 && out.UsedBytes != n; i++ {
			out.UsedBytes = n
			n = size(out)
		}
		return n
	}
	if guardDecisionFit.Off() || sz() <= CardBudget {
		return
	}
	// The refs' file names go first (R223).
	if infos = unnamed(infos); sz() <= CardBudget {
		return
	}
	// Pictures are cut before any text (section 5; R156).
	if !guardCardPictures.Off() && cutPictures(out, sz) {
		return
	}
	// C1's overflow rule: every text cut so its encoded length in bytes is
	// at most the characters it may have here.
	v.Truncated = true
	bytesCut := func(s *string, n int) { *s, _ = cutEncoded(*s, n) }
	bytesCut(&v.Question, 300)
	for _, s := range []*string{&v.Kind, &v.Addressee, &v.DelegatedTo, &v.RatifiedBy, &v.TakenBy} {
		bytesCut(s, cardName)
	}
	bytesCut(&v.Context, cardContext)
	for i := range v.Options {
		o := &v.Options[i]
		bytesCut(&o.Label, 80)
		bytesCut(&o.TradeOff, 200)
		bytesCut(&o.Explanation, cardExplanation)
	}
	if v.Recommendation != nil {
		r := *v.Recommendation
		bytesCut(&r.Reason, 300)
		v.Recommendation = &r
	}
	for i := range v.Evidence {
		bytesCut(&v.Evidence[i].URL, 300)
	}
	if v.EffectiveAnswer != nil {
		e := v.EffectiveAnswer
		bytesCut(&e.Text, cardAnswer)
		bytesCut(&e.Comment, cardAnswer)
		bytesCut(&e.Reasoning, cardAnswer)
		bytesCut(&e.Source, 300)
		bytesCut(&e.ClientHint, cardName)
		bytesCut(&e.DelegateTo, cardName)
		bytesCut(&e.Addressee, cardName)
		e.Evidence = nil
		cutActorNames(&e.By)
		e.Truncated = true
	}
	bytesCut(&v.Source, 300)
	cutActorNames(&v.Raised.By)
	cutActorNames(&v.Changed.By)
	if !guardCardShares.Off() {
		for i := range v.Shared {
			bytesCut(&v.Shared[i].To, cardName)
			bytesCut(&v.Shared[i].By, cardName)
		}
		for i := range v.Leanings {
			bytesCut(&v.Leanings[i].By, cardName)
			bytesCut(&v.Leanings[i].Line, cardLean)
			bytesCut(&v.Leanings[i].Other, cardAnswer) // Other's words (R422), as an answer's
		}
	}
	v.Raised.By = compact(v.Raised.By)
	v.Changed.By = compact(v.Changed.By)
	looks := make([]api.DecisionLook, len(v.Looks))
	for i, l := range v.Looks {
		bytesCut(&l.Label, 80)
		bytesCut(&l.Why, api.DecisionLookWhyMax)
		looks[i] = l
	}
	if v.Looks != nil {
		v.Looks = looks
	}
	// Still over: the moves the blocked tickets wait on go first, counted
	// under omitted; then the evidence, from the last, then why to look at
	// each look, from the last, counted under omitted; then the looks, from
	// the last, counted in looks_omitted, so the card says "1 more to
	// look at" and decision.get without view gives them (ruling 33).
	if n := len(v.BlocksLeaving); n > 0 && sz() > CardBudget {
		v.BlocksLeaving = nil
		if out.Omitted == nil {
			out.Omitted = map[string]int{}
		}
		out.Omitted["blocks_leaving"] += n
	}
	for sz() > CardBudget && len(v.Evidence) > 0 {
		v.Evidence = v.Evidence[:len(v.Evidence)-1]
		if out.Omitted == nil {
			out.Omitted = map[string]int{}
		}
		out.Omitted["evidence"]++
	}
	noWhy := make([]bool, len(v.Looks))
	for i := len(v.Looks) - 1; i >= 0 && sz() > CardBudget; i-- {
		if v.Looks[i].Why == "" {
			continue
		}
		v.Looks[i].Why, noWhy[i] = "", true
		if out.Omitted == nil {
			out.Omitted = map[string]int{}
		}
		out.Omitted["look_whys"]++
	}
	for sz() > CardBudget && len(v.Looks) > 0 && !guardDecisionLooks.Off() {
		// A look that is gone counts once: look_whys is of those still here.
		if i := len(v.Looks) - 1; noWhy[i] {
			if out.Omitted["look_whys"]--; out.Omitted["look_whys"] == 0 {
				delete(out.Omitted, "look_whys")
			}
		}
		v.Looks = v.Looks[:len(v.Looks)-1]
		v.LooksOmitted++
	}
	// Then whom it was shared with, and the leanings, each from the last
	// and counted (R406 part 4): decision.get without view gives them.
	omit := func(part string) {
		if out.Omitted == nil {
			out.Omitted = map[string]int{}
		}
		out.Omitted[part]++
	}
	for len(v.Shared) > 0 && !guardCardShares.Off() && sz() > CardBudget {
		v.Shared = v.Shared[:len(v.Shared)-1]
		omit("shared")
	}
	for len(v.Leanings) > 0 && !guardCardShares.Off() && sz() > CardBudget {
		v.Leanings = v.Leanings[:len(v.Leanings)-1]
		omit("leanings")
	}
	// Last, past the addressee, the others it asks (R406), counted.
	if n := len(v.Addressees); n > 1 && sz() > CardBudget {
		v.Addressees = nil
		if out.Omitted == nil {
			out.Omitted = map[string]int{}
		}
		out.Omitted["addressees"] += n - 1
	}
	if len(v.Looks) == 0 {
		v.Looks = nil
	}
	sz()
}

func cutActorNames(a *api.Actor) {
	for _, s := range []*string{&a.Handle, &a.HostLabel, &a.Role, &a.Responsible, &a.Model, &a.Harness, &a.HarnessVersion} {
		*s, _ = cutEncoded(*s, NameBytes)
	}
	a.Roles = nil
}

// cutEncoded cuts s on a character boundary so that its encoded size,
// less the quotes, is at most n bytes; it reports whether it cut.
func cutEncoded(s string, n int) (string, bool) {
	if size(s)-2 <= n {
		return s, false
	}
	used := 0
	for i, r := range s {
		w := size(string(r)) - 2
		if used+w > n {
			return s[:i], true
		}
		used += w
	}
	return s, false
}

// listCursor is a decision.list page's position, opaque to the caller:
// how many rows earlier pages held, and the query's fingerprint.
type listCursor struct {
	Offset int    `json:"o"`
	Query  string `json:"q"`
}

func (cu listCursor) encode() string {
	b, _ := json.Marshal(cu)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeListCursor(s string) (*listCursor, error) {
	bad := problem.Validation("cursor", "The cursor is not one this server issued; start again without it.")
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, bad
	}
	var cu listCursor
	if json.Unmarshal(b, &cu) != nil || cu.Offset <= 0 {
		return nil, bad
	}
	return &cu, nil
}

func listPrint(a *core.Actor, in *api.DecisionListIn) string {
	m := map[string]any{"who": a.ID, "waiting_on": in.WaitingOn, "workspace": in.Workspace,
		"urgency": in.Urgency, "kind": in.Kind, "state": in.State, "q": in.Q}
	if in.Ticket != "" {
		m["ticket"] = in.Ticket
	}
	if in.OwnRecords {
		m["own_records"] = true
	}
	h := sha256.Sum256(canon.MustMarshal(m))
	return hex.EncodeToString(h[:6])
}

// party is whom a waiting_on filter asks about: an actor (by its
// membership in each workspace, and an agent session's acting roles) or a
// role.
type party struct {
	actor  string // id
	handle string
	kind   string
	role   string // a role:<label> filter
	// acting is an agent session's acting role per workspace.
	acting map[int64]string
}

// listDecisions is decision.list.
func listDecisions(ctx context.Context, c *core.ReadCmd, in *api.DecisionListIn) (*api.DecisionListOut, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	print := listPrint(c.Actor, in)
	offset := 0
	if in.Cursor != "" {
		cu, err := decodeListCursor(in.Cursor)
		if err != nil {
			return nil, err
		}
		if cu.Query != print {
			return nil, problem.Validation("cursor", "The cursor belongs to a query with other filters; send the same filters, or start again without it.")
		}
		offset = cu.Offset
	}
	out := &api.DecisionListOut{Decisions: []api.DecisionRow{}}
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		spaces, err := callerSpaces(ctx, q, c.Actor)
		if err != nil {
			return err
		}
		// A ticket's decisions are its own workspace's (a ticket key names it).
		tws, _, _ := core.SplitTicketKey(in.Ticket)
		if guardDecisionTicket.Off() {
			tws = ""
		}
		if in.Workspace != "" || tws != "" {
			var keep []*space
			for _, sp := range spaces {
				if (in.Workspace == "" || sp.Key == in.Workspace) && (tws == "" || sp.Key == tws) {
					keep = append(keep, sp)
				}
			}
			spaces = keep
		}
		var who *party
		if in.WaitingOn != "" {
			if who, err = partyOf(ctx, q, c.Actor, in.WaitingOn); err != nil {
				return err
			}
		}
		type hit struct {
			d        *row
			sp       *space
			wait     string
			part     string // the one it asks that names the caller (R406)
			sharedBy string // who asks the caller's view, on a lean (R406 part 4)
		}
		var hits []hit
		memsOf := map[int64][]*member{}
		terms := strings.Fields(fold(in.Q))
		for _, sp := range spaces {
			list, err := candidates(ctx, q, sp, in, terms)
			if err != nil {
				return err
			}
			if len(list) == 0 {
				continue
			}
			if err := withShares(ctx, q, sp.ID, list...); err != nil {
				return err
			}
			var mems []*member
			if who != nil {
				if mems, err = members(ctx, q, sp.ID); err != nil {
					return err
				}
				memsOf[sp.ID] = mems
			}
			for _, d := range list {
				h := hit{d: d, sp: sp}
				if who != nil {
					h.wait = waitingFor(&sp.Config, d, who, mems)
					_, h.part = forOf(d, who, mems)
					// What they may answer, asked of another, is listed with
					// others alone (R406's quiet line).
					switch {
					case h.wait == "lean" && (in.Others || guardListLean.Off()):
						h.wait = "" // a leaning is never the quiet line's
					case h.wait == "lean":
						// Asked their view (R406 part 4): listed as needs.get
						// counts it, marked lean, with who asks (review 38d, F2).
						if s := shareFor(d, levelWeighIn, who, mems); s != nil {
							h.sharedBy = s.ByHandle
						}
					case in.Others && h.wait == "may":
						h.wait = "answer"
					case in.Others, h.wait == "may":
						h.wait = ""
					}
					if h.wait == "" && (in.Others || !guardWaitingOn.Off()) {
						continue
					}
					if h.wait == "" {
						h.wait = "answer"
					}
					// An agent's own record stands by itself (BAT-185): asked
					// for by name, it takes no place among what waits on them.
					if (d.own() && h.wait == "ratify") != in.OwnRecords && !guardOwnListed.Off() {
						continue
					}
				}
				hits = append(hits, h)
			}
		}
		now := c.Now
		overdue := func(d *row) bool { return d.pending() && d.Deadline > 0 && d.Deadline <= now }
		rank := map[string]int{api.UrgencyUrgent: 0, api.UrgencyHigh: 1, api.UrgencyNormal: 2, api.UrgencyLow: 3}
		if who != nil {
			// A queue: overdue first, then by deadline, then urgency.
			sort.SliceStable(hits, func(i, j int) bool {
				a, b := hits[i].d, hits[j].d
				if oa, ob := overdue(a), overdue(b); oa != ob {
					return oa
				}
				if (a.Deadline == 0) != (b.Deadline == 0) {
					return a.Deadline != 0
				}
				if a.Deadline != b.Deadline {
					return a.Deadline < b.Deadline
				}
				if rank[a.Urgency] != rank[b.Urgency] {
					return rank[a.Urgency] < rank[b.Urgency]
				}
				if a.WS != b.WS {
					return a.WS < b.WS
				}
				return a.Number < b.Number
			})
		} else {
			// Newest first.
			sort.SliceStable(hits, func(i, j int) bool {
				a, b := hits[i].d, hits[j].d
				if a.CreatedAt != b.CreatedAt {
					return a.CreatedAt > b.CreatedAt
				}
				if a.WS != b.WS {
					return a.WS < b.WS
				}
				return a.Number > b.Number
			})
		}
		out.Total = len(hits)
		if offset > len(hits) {
			offset = len(hits)
		}
		page := hits[offset:]
		more := len(page) > limit
		if more {
			page = page[:limit]
		}
		rows := make([]api.DecisionRow, 0, len(page))
		me, err := partyOf(ctx, q, c.Actor, "me")
		if err != nil {
			return err
		}
		// What the rows are about (R469): each names its ticket before its
		// fit, and the page lists those tickets and their arcs once.
		ds := make([]*row, len(page))
		for i, h := range page {
			ds[i] = h.d
		}
		about, err := readAbout(ctx, q, ds)
		if err != nil {
			return err
		}
		for _, h := range page {
			r, err := rowOf(ctx, q, h.d, now, in.Q != "")
			if err != nil {
				return err
			}
			about.name(&r, h.d)
			r.WaitingFor, r.SharedBy = h.wait, h.sharedBy
			r.Asked = asked(h.d, me)
			many := who == nil && len(h.d.to()) > 1
			if many || h.d.own() {
				if _, ok := memsOf[h.sp.ID]; !ok {
					if memsOf[h.sp.ID], err = members(ctx, q, h.sp.ID); err != nil {
						return err
					}
				}
			}
			if h.d.own() {
				r.OwnRecord = h.d.ownRecordOf(&h.sp.Config, c.Actor, memsOf[h.sp.ID])
			}
			if many {
				// With no waiting_on the row's fit keeps the caller's part (R406).
				_, h.part = forOf(h.d, me, memsOf[h.sp.ID])
			}
			fitRow(&r, in.Q != "", h.part)
			rows = append(rows, r)
		}
		if err := about.read(ctx, q, ds, rows); err != nil {
			return err
		}
		fill := func(p *api.DecisionListOut, k int) {
			p.Decisions, p.NextCursor = rows[:k], ""
			p.Tickets, p.Arcs = about.lists(rows[:k])
			if k < len(rows) || more {
				p.NextCursor = listCursor{Offset: offset + k, Query: print}.encode()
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

// callerSpaces lists the workspaces the caller belongs to and its
// credential reaches.
func callerSpaces(ctx context.Context, q store.Queryer, a *core.Actor) ([]*space, error) {
	rows, err := q.QueryContext(ctx, `SELECT w.id FROM membership m JOIN workspace w ON w.id = m.workspace_id
		WHERE m.actor_id = ? AND `+core.LiveWorkspace("w")+` ORDER BY w.id`, a.ID)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		if a.Workspaces == nil || containsInt(a.Workspaces, id) {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []*space
	for _, id := range ids {
		sp, err := loadSpace(ctx, q, id)
		if err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, nil
}

func containsInt(list []int64, n int64) bool {
	for _, x := range list {
		if x == n {
			return true
		}
	}
	return false
}

// candidates reads a workspace's decisions matching the filters: urgency,
// kind, state, and each search term a substring of the case-folded text
// (slice 2b plan, ruling 10), archived ones included.
func candidates(ctx context.Context, q store.Queryer, sp *space, in *api.DecisionListIn, terms []string) ([]*row, error) {
	where := []string{"d.workspace_id = ?"}
	args := []any{sp.ID}
	if in.Urgency != "" {
		where, args = append(where, "d.urgency = ?"), append(args, in.Urgency)
	}
	if in.Kind != "" {
		where, args = append(where, "d.kind = ?"), append(args, in.Kind)
	}
	if in.State != "" {
		where, args = append(where, "d.state = ?"), append(args, in.State)
	}
	// A ticket's, the one set its composer reads and links to: those with
	// an open decision wait on it, those about it, and those with a
	// decision entry on it.
	if _, n, ok := core.SplitTicketKey(in.Ticket); ok && !guardDecisionTicket.Off() {
		where = append(where, `(d.id IN (SELECT w.target FROM wait w JOIN ticket t ON t.id = w.ticket_id
			WHERE w.workspace_id = ? AND w.kind = 'decision' AND w.state = 'open' AND t.workspace_id = ? AND t.number = ?)
			OR d.id IN (SELECT a.decision_id FROM decision_about a JOIN ticket t ON t.id = a.ticket_id
			WHERE a.workspace_id = ? AND t.workspace_id = ? AND t.number = ?)
			OR d.id IN (SELECT en.decision_id FROM entry en JOIN ticket t ON t.id = en.ticket_id
			WHERE en.workspace_id = ? AND en.type = 'decision' AND en.decision_id IS NOT NULL AND t.workspace_id = ? AND t.number = ?))`)
		args = append(args, sp.ID, sp.ID, n, sp.ID, sp.ID, n, sp.ID, sp.ID, n)
	}
	col := "d.search_text"
	if guardDecisionSearch.Off() {
		col = "LOWER(d.question)"
	}
	for _, t := range terms {
		where = append(where, col+` LIKE ? ESCAPE '\'`)
		args = append(args, "%"+likeEscape(t)+"%")
	}
	rows, err := q.QueryContext(ctx, "SELECT "+rowColumns+rowFrom+" WHERE "+strings.Join(where, " AND ")+" ORDER BY d.number", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*row
	for rows.Next() {
		d, err := scanRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func likeEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// partyOf resolves a waiting_on filter: me, actor:<handle> or
// role:<label>.
func partyOf(ctx context.Context, q store.Queryer, a *core.Actor, on string) (*party, error) {
	switch {
	case on == "me":
		return &party{actor: a.ID, handle: a.Handle, kind: a.Kind, acting: a.Roles}, nil
	case strings.HasPrefix(on, "role:"):
		return &party{role: strings.TrimPrefix(on, "role:")}, nil
	}
	h := strings.TrimPrefix(on, "actor:")
	p := &party{handle: h}
	err := q.QueryRowContext(ctx, "SELECT id, kind FROM actor WHERE handle = ?", h).Scan(&p.actor, &p.kind)
	if store.IsNoRows(err) {
		return &party{actor: "-", handle: h}, nil
	}
	return p, err
}
