package entry

import (
	"context"
	"database/sql"
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/seen"
	"baton/internal/store"
)

// An answer may name the words it is given to (BAT-326): as_read is the
// question, or the correction of it, whose words its writer read. When
// others hold, the answer is refused with those, and nothing is stored: a
// yes to Tuesday is never read as one to Thursday. An answer that names none
// is taken, with a warning where its session was told of the question but
// not yet of its correction. Every answer shows the words it was given to
// once others hold. A correction that was taken back holds no more, as if it
// was never made.

var (
	guardAsRead = guard.Declare("answer_as_read",
		"an answer that names words that hold no more is taken without a word")
	guardAsReadOther = guard.Declare("answer_as_read_other",
		"an answer that names an entry which is neither its question nor a correction of it is told that the question was corrected")
	guardAsReadUntold = guard.Declare("answer_as_read_untold",
		"an answer that names no words is taken without saying that its session was not yet told of a correction")
	guardGivenTo = guard.Declare("answer_given_to",
		"an answer given to words that hold no more does not say so")
	guardGivenToBack = guard.Declare("answer_given_to_back",
		"an answer given to a correction that was taken back repeats its words")
	guardAsReadField = guard.Declare("answer_as_read_field",
		"a note, a finding or any other entry that is no answer keeps fields.as_read, unchecked, as if it had one to name")
)

// asRead refuses an answer to question q that names read, in field, when
// those words hold no more. It reads under the write's lock, as a
// correction writes, so that no correction comes between it and the answer.
func asRead(c *core.Cmd, q *entry, read, field string) error {
	if q == nil || q.Type != api.EntryQuestion || read == "" || guardAsRead.Off() {
		return nil
	}
	known, holds, newest := read == q.ID, q.ID, int64(0)
	if err := eachCorrection(c.Ctx, c.Q, []string{q.ID}, func(_ string, x Correction, state string, _ int64) {
		known = known || x.ID == read
		if state != api.EntryWithdrawn && x.seq > newest {
			holds, newest = x.ID, x.seq
		}
	}); err != nil || holds == read {
		return err
	}
	if !known && !guardAsReadOther.Off() {
		p := problem.InvalidReference(fmt.Sprintf("%s names %s, which is neither question %s nor a correction of it.", field, read, q.ID),
			"Name the entry whose words you read: the question's id, or its correction's.")
		p.Field = field
		return p
	}
	words, err := wordsThatHold(c, q.TicketID, holds)
	if err != nil {
		return err
	}
	detail := fmt.Sprintf("Question %s was corrected after the words you answer: those in 'current' hold now. Nothing was stored.", q.ID)
	if holds == q.ID {
		detail = fmt.Sprintf("The correction of question %s that you answer was taken back: its own words, in 'current', hold again. Nothing was stored.", q.ID)
	}
	p := problem.New(problem.CodeQuestionCorrected, detail,
		fmt.Sprintf("Read the words in 'current', and send the answer that fits them with %s %s.", field, holds))
	p.Field, p.Current = field, words
	return p
}

// wordsThatHold is what a reply says of entry id of ticket, whose words
// hold: redacted ones are the marker that the redaction left.
func wordsThatHold(c *core.Cmd, ticket, id string) (*api.CorrectionLine, error) {
	x, err := loadOne(c.Ctx, c.Q, c.WS, ticket, id)
	if err != nil || x == nil {
		return nil, err
	}
	ds, err := loadDetails(c.Ctx, c.Q, c.WS, []string{id}, false)
	if err != nil {
		return nil, err
	}
	return correctionOf(&x.outline, ds[id]), nil
}

// asReadUntold warns of an answer to question q that names no words, when
// its session was told of the question and not yet of the correction whose
// words hold. What else the session read is not known, so the warning says
// no more than that.
func asReadUntold(c *core.Cmd, q *entry, read string) ([]problem.Violation, error) {
	if q == nil || q.Type != api.EntryQuestion || read != "" || c.Actor.SessionID == "" || guardAsReadUntold.Off() {
		return nil, nil
	}
	on, err := corrections(c.Ctx, c.Q, []string{q.ID})
	x := on[q.ID]
	if err != nil || x.ID == "" || x.author == c.Actor.ID {
		return nil, err
	}
	told, err := seen.Told(c.Ctx, c.Q, c.Actor.SessionID, c.WS)
	if err != nil || told < q.CreatedSeq || told >= x.seq {
		return nil, err
	}
	words, err := wordsThatHold(c, q.TicketID, x.ID)
	if err != nil || words == nil {
		return nil, err
	}
	return []problem.Violation{{Code: problem.CodeQuestionCorrected, Field: "fields.as_read",
		Detail: fmt.Sprintf("Question %s was corrected after the last event this session was sent: %s holds now: %q. If your answer does not fit it, correct your answer; an answer that names the words it is given to in as_read is checked before it is stored.",
			q.ID, x.ID, words.Excerpt)}}, nil
}

// wordsAt is the newest of question q's corrections that held at event seq,
// at time at, by id, and the one that holds now: "" for the question's own.
func wordsAt(ctx context.Context, q store.Queryer, questions []string) (func(question string, seq, at int64) (then, now Correction), error) {
	type made struct {
		Correction
		closed int64 // when it was withdrawn, else 0
	}
	all := map[string][]made{}
	err := eachCorrection(ctx, q, questions, func(on string, x Correction, state string, closed int64) {
		if state != api.EntryWithdrawn {
			closed = 0
		}
		all[on] = append(all[on], made{x, closed})
	})
	return func(question string, seq, at int64) (then, now Correction) {
		for _, x := range all[question] {
			if x.closed == 0 && x.seq > now.seq {
				now = x.Correction
			}
			if x.seq < seq && x.seq > then.seq && (x.closed == 0 || x.closed > at) {
				then = x.Correction
				then.TakenBack = x.closed
			}
		}
		return then, now
	}, err
}

// givenTo is the entry whose words e was given to, an answer or an entry
// that a question was marked answered with, when others hold now; nil when
// those hold, and for any other entry. They are what held when it was
// written, which an answer that names them was checked against (asRead). Of
// several questions that e answers, it is the oldest's that has others now.
func (v *view) givenTo(e *outline) *outline {
	if guardGivenTo.Off() {
		return nil
	}
	if e.Type == api.EntryAnswer {
		if q := v.byID[e.Target]; q != nil && q.Type == api.EntryQuestion {
			return v.wordsThen(q, e)
		}
		return nil
	}
	if v.marked == nil {
		v.marked = map[string][]*outline{}
		for _, x := range v.list {
			if id := x.ClosedWith; id != "" && x.Type == api.EntryQuestion {
				v.marked[id] = append(v.marked[id], x)
			}
		}
	}
	var given, of *outline
	for _, q := range v.marked[e.ID] {
		if x := v.wordsThen(q, e); x != nil && (of == nil || q.CreatedSeq < of.CreatedSeq) {
			given, of = x, q
		}
	}
	return given
}

// wordsThen is the entry whose words question q had when e was written, nil
// when those hold now.
func (v *view) wordsThen(q, e *outline) *outline {
	then, now := q, q
	v.eachCorrection(q, func(x *outline) {
		if x.State != api.EntryWithdrawn && (now == q || x.CreatedSeq > now.CreatedSeq) {
			now = x
		}
		if x.CreatedSeq < e.CreatedSeq && (then == q || x.CreatedSeq > then.CreatedSeq) && (x.State != api.EntryWithdrawn || x.ClosedAt > e.CreatedAt) {
			then = x
		}
	})
	if then == now {
		return nil
	}
	return then
}

// givenLine is what a row says of the words x that an answer was given to:
// not what a correction that was taken back said.
func givenLine(x *outline, d *details) *api.CorrectionLine {
	l := correctionOf(x, d)
	if x.State == api.EntryWithdrawn && x.Type == api.EntryCorrection {
		if l.TakenBack = true; !guardGivenToBack.Off() {
			l.Excerpt, l.Truncated = "", false
		}
	}
	return l
}

// answersGiven gives each of list that is answered with an entry the words
// that entry was given to, when others hold now (You asked).
func answersGiven(ctx context.Context, q store.Queryer, list []askedQuestion, out []api.OwedRow) error {
	at := map[string][]int{} // an entry may answer several questions
	var ids, entries []string
	for i, x := range list {
		if a := out[i].Answer; x.state == api.EntryAnswered && a != nil && a.Entry != "" {
			at[a.Entry], ids, entries = append(at[a.Entry], i), append(ids, x.id), append(entries, a.Entry)
		}
	}
	if len(ids) == 0 || guardGivenTo.Off() {
		return nil
	}
	held, err := wordsAt(ctx, q, ids)
	if err != nil {
		return err
	}
	newer, err := corrections(ctx, q, entries)
	if err != nil {
		return err
	}
	return store.EachIn(ctx, q, "SELECT id, created_seq, created_at FROM entry WHERE id IN (?...)", nil, entries, func(rows *sql.Rows) error {
		var id string
		var seq, written int64
		if err := rows.Scan(&id, &seq, &written); err != nil {
			return err
		}
		// A corrected answer is as new as the correction whose words it has.
		own := newer[id]
		if own.ID != "" {
			seq, written = own.seq, own.At
		}
		for _, i := range at[id] {
			out[i].Answer.GivenTo = givenAnswer(held, list[i], seq, written)
		}
		return nil
	})
}

// givenAnswer is the words of question x that its answer, or an open one's
// newest reply, written at event seq, at time written, was given to, when
// others hold now; held is wordsAt's.
func givenAnswer(held func(question string, seq, at int64) (then, now Correction), x askedQuestion, seq, written int64) *api.AnswerGivenTo {
	then, now := held(x.id, seq, written)
	if then.ID == now.ID || guardGivenTo.Off() {
		return nil
	}
	g := &api.AnswerGivenTo{ID: x.id, TakenBack: then.TakenBack != 0}
	words := x.body
	if then.ID != "" {
		g.ID, words = then.ID, then.Body
	}
	if !g.TakenBack || guardGivenToBack.Off() {
		g.Text, _ = core.CutText(oneLine(words), api.AnswerGivenMax)
	}
	return g
}
