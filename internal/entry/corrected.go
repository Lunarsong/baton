package entry

import (
	"context"
	"database/sql"
	"slices"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
)

// A correction reaches whoever the entry it corrects was for (BAT-316): the
// one that entry replies to or answers, and those it mentions, so that who
// was told of it hears what holds now. A correction of a correction is for
// those of every entry down to the one at its root. Its event is addressed
// to them, but not to its own writer; baton wait says what it corrects; and
// FYI shows it in the place of what it corrects (MentionRows). A correction
// of an entry that was for nobody is for nobody. The ticket's assigned get
// its event as they get every entry's.
//
// A question was for whoever has it to answer (BAT-325): while it is open,
// the one it asks, the person it was sent on to, or whom one that names no
// one goes to now, and once it is answered whoever answered it. An open
// one's row in Answer has the newest correction's words, in its place, and
// FYI has no row beside it. A correction whose words held and that its
// writer withdraws is told of to whoever it was for, the same way: the
// event of the withdrawal is addressed to them, and FYI shows it with the
// words that hold again.

var (
	guardCorrectedAudience = guard.Declare("corrected_audience",
		"a correction is not addressed to whoever the entry it corrects was for, so their wait does not wake")
	guardCorrectedFyi = guard.Declare("corrected_fyi",
		"FYI goes on showing a reply's words after they were corrected, and shows no correction of an answer")
	guardCorrectedOnce = guard.Declare("corrected_once",
		"FYI shows a corrected entry beside its correction, and each of two corrections of it")
	guardCorrectedForMe = guard.Declare("corrected_for_me",
		"FYI shows everyone assigned to a ticket each correction on it, whoever the entry it corrects was for")
	guardCorrectedAsked = guard.Declare("corrected_asked",
		"a question's row and its news give an answer's words after they were corrected")
	guardCorrectedQuestion = guard.Declare("corrected_question",
		"a question's row goes on showing its words after they were corrected")
	guardCorrectedQuestionAudience = guard.Declare("corrected_question_audience",
		"a corrected question is told to nobody: neither whoever has it to answer nor whoever answered it")
	guardCorrectedQuestionOnce = guard.Declare("corrected_question_once",
		"FYI shows a corrected question that stands in Answer")
	guardListCorrection = guard.Declare("list_correction",
		"a ticket's entries give an open question's words without saying that they were corrected")
	guardTakenBackCurrent = guard.Declare("taken_back_current",
		"an entry stays marked as corrected once its correction is withdrawn")
	guardTakenBackAudience = guard.Declare("taken_back_audience",
		"a correction withdrawn after it was told is told to nobody")
	guardTakenBackFyi = guard.Declare("taken_back_fyi",
		"FYI gives a corrected entry's old words back without saying that the correction was taken back")
	guardTakenBackNewest = guard.Declare("taken_back_newest",
		"a withdrawn correction is told of though a newer one's words hold")
)

// Root is the entry at the root of a correction: the one it corrects, or
// that the correction it corrects does.
type Root struct {
	ID, Type, State string
	// To is whoever the root replies to or answers, by actor id: "" when it
	// does neither, or for its own writer or the server.
	To string
	// Answered is whoever answered the root, a question that is answered,
	// by actor id: the writer of the entry it was answered with, else
	// whoever marked it; "" when that is its asker.
	Answered string
	// Mentions says that the root, or a correction between, mentions the
	// actor asked about.
	Mentions bool
	// chain is the entries from the one corrected to the root.
	chain []string
}

// ToldAs says how the root was for actor: as a reply or an answer to it,
// or a question it answered, or else as a mention of it; "" when it was not.
func (r *Root) ToldAs(actor string) string {
	switch {
	case r == nil:
		return ""
	case r.To == actor, r.Answered == actor:
		return api.CheckReplied
	case r.Mentions:
		return api.CheckMention
	}
	return ""
}

// Roots finds the root of each of the corrections ids of workspace ws, by
// the correction's id, for actor: a statement for each step down, which few
// corrections have more than one of.
func Roots(ctx context.Context, q store.Queryer, ws int64, actor string, ids []string) (map[string]*Root, error) {
	out := map[string]*Root{}
	at := map[string][]string{} // the corrections whose root lies under this entry
	for _, id := range ids {
		if out[id] == nil {
			out[id], at[id] = &Root{}, []string{id}
		}
	}
	for next := slices.Clone(ids); len(next) > 0; {
		var down []string
		under := map[string][]string{}
		if err := store.EachIn(ctx, q, `SELECT c.id, y.id, y.type, y.state, y.author_id, COALESCE(z.author_id, ''), COALESCE(z.author_kind, ''),
			CASE WHEN y.type = ? AND y.state = ? THEN COALESCE((SELECT n.author_id FROM entry n WHERE n.workspace_id = y.workspace_id
				AND n.id = REPLACE(REPLACE(y.resolution, '{"entry":"', ''), '"}', '')), y.closed_by, '') ELSE '' END,
			CASE WHEN EXISTS (SELECT 1 FROM entry_mention m WHERE m.workspace_id = y.workspace_id AND m.entry_id = y.id AND m.actor_id = ?) THEN 1 ELSE 0 END
			FROM entry c JOIN entry y ON y.workspace_id = c.workspace_id AND y.id = c.target_entry_id
			LEFT JOIN entry z ON z.workspace_id = y.workspace_id AND z.id = y.target_entry_id AND y.type IN (?, ?)
			WHERE c.workspace_id = ? AND c.id IN (?...)`, []any{api.EntryQuestion, api.EntryAnswered, actor, api.EntryNote, api.EntryAnswer, ws}, next, func(rows *sql.Rows) error {
			var from, id, typ, state, author, to, kind, answered string
			var mentions bool
			if err := rows.Scan(&from, &id, &typ, &state, &author, &to, &kind, &answered, &mentions); err != nil {
				return err
			}
			if answered == author {
				answered = ""
			}
			if to == author || kind == core.KindSystem {
				to = ""
			}
			for _, c := range at[from] {
				r := out[c]
				r.ID, r.Type, r.State, r.To, r.Answered = id, typ, state, to, answered
				r.Mentions, r.chain = r.Mentions || mentions, append(r.chain, id)
			}
			if typ == api.EntryCorrection {
				if under[id] == nil {
					down = append(down, id)
				}
				under[id] = append(under[id], at[from]...)
			}
			return nil
		}); err != nil {
			return nil, err
		}
		next, at = down, under
	}
	return out, nil
}

// Corrects is what a correction corrects, for why (feed.Corrects): for an
// open question that me has to answer as is AsAsked, and AsPeople when me
// answers it for people.
func Corrects(ctx context.Context, q store.Queryer, ws int64, id string, me *core.Actor) (typ, as string, err error) {
	roots, err := Roots(ctx, q, ws, me.ID, []string{id})
	if err != nil {
		return "", "", err
	}
	r := roots[id]
	if r.Type == api.EntryQuestion && r.State == api.EntryOpen {
		mine, err := AnswersOf(ctx, q, ws, me, []string{r.ID})
		if err != nil {
			return "", "", err
		}
		if mine[r.ID] {
			return r.Type, AsAsked, nil
		}
		var addressee string
		if err := q.QueryRowContext(ctx, "SELECT COALESCE(addressee, '') FROM entry WHERE workspace_id = ? AND id = ?", ws, r.ID).Scan(&addressee); err != nil {
			return "", "", err
		}
		if addressee == core.AudienceAnyHuman {
			if people, err := AnswersForPeople(ctx, q, me, ws); err != nil || people {
				return r.Type, AsPeople, err
			}
		}
	}
	return r.Type, r.ToldAs(me.ID), nil
}

// How a corrected question that is open is its reader's, beside ToldAs's.
const (
	AsAsked  = "asked"
	AsPeople = "people"
)

// correctedAudience is the parties a correction of target is for, its own
// writer left out: also those of target's withdrawal, when target is itself
// a correction (takenBackAudience).
func correctedAudience(c *core.Cmd, target *entry) ([]string, error) {
	if target == nil || guardCorrectedAudience.Off() {
		return nil, nil
	}
	root, of := &Root{chain: []string{target.ID}}, target
	if target.Type == api.EntryCorrection {
		roots, err := Roots(c.Ctx, c.Q, c.WS, "", []string{target.ID})
		if err != nil {
			return nil, err
		}
		root = roots[target.ID]
		root.chain = append(root.chain, target.ID)
		if root.Type == api.EntryQuestion {
			if of, err = loadOne(c.Ctx, c.Q, c.WS, target.TicketID, root.ID); err != nil {
				return nil, err
			}
		}
	} else if target.answersTo() {
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT author_id FROM entry WHERE workspace_id = ? AND id = ? AND author_kind <> ?",
			c.WS, target.Target, core.KindSystem).Scan(&root.To); err != nil && !store.IsNoRows(err) {
			return nil, err
		}
		if root.To == target.AuthorID {
			root.To = ""
		}
	}
	var out []string
	add := func(party string) {
		if party != "" && party != core.AudienceActor && party != core.AudienceActor+c.Actor.ID && !slices.Contains(out, party) {
			out = append(out, party)
		}
	}
	add(core.AudienceActor + root.To)
	if of != nil && of.Type == api.EntryQuestion && !guardCorrectedQuestionAudience.Off() {
		has, err := questionHas(c, of)
		if err != nil {
			return nil, err
		}
		for _, p := range has {
			add(p)
		}
	}
	err := store.EachIn(c.Ctx, c.Q, "SELECT DISTINCT actor_id FROM entry_mention WHERE workspace_id = ? AND entry_id IN (?...) ORDER BY actor_id",
		[]any{c.WS}, root.chain, func(rows *sql.Rows) error {
			var id string
			if err := rows.Scan(&id); err != nil {
				return err
			}
			add(core.AudienceActor + id)
			return nil
		})
	return out, err
}

// questionHas is the parties question e is with: while it is open whoever
// has it to answer, and once it is answered whoever answered it.
func questionHas(c *core.Cmd, e *entry) ([]string, error) {
	switch {
	case e.State == api.EntryAnswered:
		by := e.ClosedBy
		if e.Resolution != nil && e.Resolution.Entry != "" {
			err := c.Q.QueryRowContext(c.Ctx, "SELECT author_id FROM entry WHERE workspace_id = ? AND id = ?", c.WS, e.Resolution.Entry).Scan(&by)
			if err != nil && !store.IsNoRows(err) {
				return nil, err
			}
		}
		if by == "" || by == e.AuthorID {
			return nil, nil
		}
		return []string{core.AudienceActor + by}, nil
	case e.State != api.EntryOpen:
		return nil, nil
	case e.Addressee != "":
		to, err := partyOf(c, e.Addressee)
		if err != nil {
			return nil, err
		}
		person, _, err := sentTo(c.Ctx, c.Q, c.WS, e.ID)
		if person != "" {
			to = append(to, core.AudienceActor+person)
		}
		return to, err
	}
	x := &openQuestion{ws: c.WS, id: e.ID, ticketID: e.TicketID, author: e.AuthorID, authorKind: e.AuthorKind, createdAt: e.CreatedAt}
	if err := x.responsibleFor(c, "(SELECT author_connection_id FROM entry WHERE id = ?)", e.ID); err != nil {
		return nil, err
	}
	if err := unnamed(c.Ctx, c.Q, []*openQuestion{x}); err != nil {
		return nil, err
	}
	if x.why == api.AskedAnyHuman {
		return []string{core.AudienceAnyHuman}, nil
	}
	var to []string
	for _, r := range x.to {
		to = append(to, core.AudienceActor+r.id)
	}
	return to, nil
}

// takenBackAudience is whom the withdrawal of e, a correction, is told to:
// whoever e was for, when its words held until now. It is read before e is
// withdrawn.
func takenBackAudience(c *core.Cmd, e *entry) ([]string, error) {
	if guardTakenBackAudience.Off() {
		return nil, nil
	}
	roots, err := Roots(c.Ctx, c.Q, c.WS, "", []string{e.ID})
	if err != nil {
		return nil, err
	}
	r := roots[e.ID]
	if r.ID == "" || r.State == api.EntryWithdrawn {
		return nil, nil
	}
	on, err := corrections(c.Ctx, c.Q, []string{r.ID})
	if err != nil || on[r.ID].ID != e.ID && !guardTakenBackNewest.Off() {
		return nil, err
	}
	return correctedAudience(c, e)
}

// currentAgain gives the entry that e, a correction just withdrawn, took the
// place of its place back: it is current again, with an event of its own,
// which nobody is told of beside the withdrawal's.
// It stays superseded where another correction of it holds, or where a
// status, or evidence of its key, was written meanwhile, and names that.
func currentAgain(c *core.Cmd, key string, e *entry) error {
	if guardTakenBackCurrent.Off() || e.Target == "" {
		return nil
	}
	was, err := loadOne(c.Ctx, c.Q, c.WS, e.TicketID, e.Target)
	if err != nil || was == nil || was.State != api.EntrySuperseded || was.SupersededBy != e.ID {
		return err
	}
	var by string
	err = c.Q.QueryRowContext(c.Ctx, `SELECT id FROM entry WHERE workspace_id = ? AND target_entry_id = ? AND type = ? AND state <> ?
		ORDER BY created_seq DESC LIMIT 1`, c.WS, was.ID, api.EntryCorrection, api.EntryWithdrawn).Scan(&by)
	if err != nil && !store.IsNoRows(err) {
		return err
	}
	if by == "" && (was.Type == api.EntryStatus || was.Type == api.EntryEvidence && was.EvidenceKey != "") {
		newer, err := currentOf(c.Ctx, c.Q, c.WS, e.TicketID, was.Type, was.EvidenceKey)
		if err != nil {
			return err
		}
		if newer != nil {
			by = newer.ID
		}
	}
	to := api.EntryCurrent
	if by != "" {
		to = api.EntrySuperseded
	}
	return restate(c, key, was, to, by, true)
}

// Correction is an entry's newest correction that is not withdrawn: its id,
// its words, who wrote it and when.
type Correction struct {
	ID, Body, author string
	At, seq          int64
	// TakenBack is when a newer one was withdrawn, back its id and backBy
	// its writer; 0 when none was.
	TakenBack, backSeq int64
	back, backBy       string
}

// Corrections finds the newest correction, not withdrawn, of each of the
// entries ids that has one, a correction of its correction among them. One
// that was redacted holds too, so that the words before it do not come back.
func Corrections(ctx context.Context, q store.Queryer, ids []string) (map[string]Correction, error) {
	if guardCorrectedAsked.Off() {
		return map[string]Correction{}, nil
	}
	out, err := corrections(ctx, q, ids)
	for id, c := range out {
		if c.ID == "" {
			delete(out, id)
		}
	}
	return out, err
}

// corrections is Corrections, also with each entry whose every correction
// was withdrawn: its ID is "".
func corrections(ctx context.Context, q store.Queryer, ids []string) (map[string]Correction, error) {
	out := map[string]Correction{}
	err := eachCorrection(ctx, q, ids, func(on string, c Correction, state string, closed int64) {
		x := out[on]
		switch {
		case state != api.EntryWithdrawn && c.seq > x.seq:
			x.ID, x.Body, x.author, x.At, x.seq = c.ID, c.Body, c.author, c.At, c.seq
		case state == api.EntryWithdrawn && c.seq > x.backSeq:
			x.TakenBack, x.backSeq, x.back, x.backBy = closed, c.seq, c.ID, c.author
		}
		out[on] = x
	})
	for id, x := range out {
		if x.backSeq < x.seq {
			x.TakenBack, x.backSeq, x.back, x.backBy = 0, 0, "", ""
			out[id] = x
		}
	}
	return out, err
}

// eachCorrection gives each correction of the entries ids, with which it
// corrects, its state and when it was closed, and each correction of those:
// a statement for each step up.
func eachCorrection(ctx context.Context, q store.Queryer, ids []string, each func(on string, c Correction, state string, closed int64)) error {
	of := map[string][]string{} // the entries of ids an entry is or corrects
	for _, id := range ids {
		of[id] = []string{id}
	}
	for next := slices.Clone(ids); len(next) > 0; {
		var up []string
		over := map[string][]string{}
		if err := store.EachIn(ctx, q, `SELECT x.id, c.id, c.body, c.author_id, c.created_at, c.created_seq, c.state, COALESCE(c.closed_at, 0) FROM entry x
			JOIN entry c ON c.workspace_id = x.workspace_id AND c.target_entry_id = x.id AND c.type = ?
			WHERE x.id IN (?...)`, []any{api.EntryCorrection}, next, func(rows *sql.Rows) error {
			var on, state string
			var closed int64
			var c Correction
			if err := rows.Scan(&on, &c.ID, &c.Body, &c.author, &c.At, &c.seq, &state, &closed); err != nil {
				return err
			}
			for _, x := range of[on] {
				each(x, c, state, closed)
			}
			up, over[c.ID] = append(up, c.ID), of[on]
			return nil
		}); err != nil {
			return err
		}
		next, of = up, over
	}
	return nil
}

// wordsOf is the words that hold of open question id, asked as own, and the
// entry they are from: the question, or its correction.
func wordsOf(c *core.Cmd, id, own string) (read, words string, err error) {
	list := []openQuestion{{id: id, body: own}}
	err = correctedQuestions(c.Ctx, c.Q, list)
	return list[0].read(), list[0].body, err
}

// read is the entry whose words x's body has, as an answer names it
// (as_read), once correctedQuestions has given it those that hold.
func (x openQuestion) read() string {
	if x.fixed != nil && x.fixed.ID != "" {
		return x.fixed.ID
	}
	return x.id
}

// correctedQuestions gives each of list that was corrected the words that
// hold now, with when they were corrected, or when that was taken back.
func correctedQuestions(ctx context.Context, q store.Queryer, list []openQuestion) error {
	if len(list) == 0 || guardCorrectedQuestion.Off() {
		return nil
	}
	ids := make([]string, len(list))
	for i, x := range list {
		ids[i] = x.id
	}
	newer, err := corrections(ctx, q, ids)
	for i := range list {
		if c, ok := newer[list[i].id]; ok {
			if list[i].fixed = &c; c.ID != "" {
				list[i].body = c.Body
			}
		}
	}
	return err
}
