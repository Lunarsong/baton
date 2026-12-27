package ticket

import (
	"context"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// Finder is the find step's ranker and signal writer (find-step plan,
// section 10 and appendix H), implemented by the similar package and
// wired by app: Rank ranks outside the lock at as_of_seq, Rescore re-scores
// at stage 10 the profiles written since, Index writes a ticket's derived
// rows in the command, RankRelated ranks outside the lock the open tickets
// a hand-off, link or move may also resolve, Evidence writes the signal
// rows a hand-off, finding or link carries and rescores that ranking under
// the lock (R448), and AddReport adds a create's report to an open ticket,
// returning the note's entry id.
type Finder interface {
	Rank(ctx context.Context, q store.Queryer, ws int64, in api.SimilarQuery) (rows []api.SimilarRow, asOf int64, err error)
	Rescore(c *core.Cmd, in api.SimilarQuery, rows []api.SimilarRow, asOf int64) ([]api.SimilarRow, error)
	Index(c *core.Cmd, ticketID string) error
	RankRelated(ctx context.Context, q store.Queryer, ws int64, key string, work RelatedWork) (*RelatedRanked, error)
	Evidence(c *core.Cmd, ref *Ref, source api.SignalSource, ranked *RelatedRanked) (related []api.RelatedRow, err error)
	AddReport(c *core.Cmd, to *Ref, in *api.TicketCreateBody) (entryID string, err error)
	// Distinct records not_duplicate_of's judgement: ticket a, the one
	// filed, is distinct from b, the one named, because (R429, R434).
	Distinct(c *core.Cmd, a, b, because string) error
}

// Merger merges a ticket into another and reverses it (find-step plan,
// section 5), implemented by the merge package and wired by app. Unmerge
// runs on the move from duplicate to ready.
type Merger interface {
	Merge(c *core.Cmd, dup *Ref, in *api.TicketMarkDuplicateBody) (*api.TicketMarkDuplicateOut, error)
	Unmerge(c *core.Cmd, dup *Ref, reason string) error
}

// EventMerged and EventUnmerged record a merge and its unmerge on the
// duplicate: its key, the key of the ticket it went into, and the reason.
const (
	EventMerged   = "ticket.merged"
	EventUnmerged = "ticket.unmerged"
)

// MarkLive reports whether a merge's mark on a wait or item, from (the
// ticket it was moved or retargeted from) and seq (the merge's sequence),
// is live: that ticket has not been unmerged since. A later merge carries
// a row with a live mark on and leaves the mark (R438), each of a wait's
// two marks on its own axis (R443); a row whose merge was unmerged is its
// holder's own, and the next merge marks it afresh.
func MarkLive(c *core.Cmd, from string, seq int64) (bool, error) {
	if from == "" || seq == 0 {
		return false, nil
	}
	var n int
	err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM event WHERE workspace_id = ? AND object_type = ? AND object_id = ? AND type || '' = ? AND seq > ?",
		c.WS, ObjectType, from, EventUnmerged, seq).Scan(&n)
	return n == 0, err
}

var (
	finder Finder
	merger Merger
)

// UseFinder registers the finder; app.New refuses to start without one
// (R33).
func UseFinder(f Finder) { finder = f }

// FinderHook is the registered finder, nil until app wires it.
func FinderHook() Finder { return finder }

// UseMerger registers the merger; app.New refuses to start without one.
func UseMerger(m Merger) { merger = m }

// MergerHook is the registered merger, nil until app wires it.
func MergerHook() Merger { return merger }

// RelatedWork is what a request that lists related_open carries for its
// ranking before the lock: a hand-off's work (its paths and head), or a
// link's url and url_kind; nothing for a move, which ranks on the ticket's
// own signals.
type RelatedWork struct {
	Work         *api.WorkPointer
	URL, URLKind string
}

// RelatedRanked is related_open as ranked before the lock (R448): for the
// ticket of id For, the open tickets the work may also resolve, most
// related first, each one's id and row. The command rescores it under the
// lock.
type RelatedRanked struct {
	For  string
	IDs  []string
	Rows []api.RelatedRow
}

// RelatedPrepare is the Prepare phase of a command that lists related_open
// (R448): outside the lock, on the reader pool, the finder ranks the open
// tickets work on the ticket key may also resolve, from the request's own
// work and the ticket's signals. A refusal, such as an unknown key's, is
// left to the command's Load, which makes it under the lock.
func RelatedPrepare(p *core.Pre, key string, work RelatedWork) (any, error) {
	if finder == nil || p.WS == 0 {
		return nil, nil
	}
	ranked, err := finder.RankRelated(p.Ctx, p.Q, p.WS, key, work)
	if problem.As(err) != nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return ranked, nil
}

// relatedMovePrepare is ticket.transition's Prepare: a move into review,
// done or closed, as the ticket stands before the lock, ranks related_open
// (R448).
func relatedMovePrepare(p *core.Pre, in *api.TicketTransitionIn) (any, error) {
	if finder == nil || p.WS == 0 {
		return nil, nil
	}
	ref, err := ReadRef(p.Ctx, p.Q, p.WS, in.Key)
	if problem.As(err) != nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sp, err := loadSpace(p.Ctx, p.Q, p.WS)
	if err != nil {
		return nil, err
	}
	cfg := sp.forType(ref.Type)
	if !relatedMove(categoryOf(cfg, ref.State), categoryOf(cfg, in.Body.To)) {
		return nil, nil
	}
	return RelatedPrepare(p, in.Key, RelatedWork{})
}

// Evidence is what a hand-off, a link or a move into review, done or
// closed hands the finder: the signal rows its source carries are written,
// and the open tickets the command's Prepare ranked that the work may also
// resolve, rescored under the lock, come back as the reply's related_open.
// With no finder registered, as in this package's own tests, it writes and
// lists nothing; with no ranking prepared, it lists nothing.
func Evidence(c *core.Cmd, ref *Ref, source api.SignalSource) (*api.RelatedOpen, error) {
	if finder == nil {
		return nil, nil
	}
	ranked, _ := c.Prepared.(*RelatedRanked)
	rows, err := finder.Evidence(c, ref, source, ranked)
	if err != nil {
		return nil, err
	}
	return api.RelatedOpenOf(ref.Key, rows), nil
}

// relatedMove says a move from one category into another lists related
// open tickets: a move into review, done or closed.
func relatedMove(from, to string) bool {
	switch to {
	case workflow.CategoryReview, workflow.CategoryDone, workflow.CategoryClosed:
		return from != to
	}
	return false
}

// The objects whose texts have a folded copy that a search reads (BAT-296):
// a ticket's title, summary and own fields, an entry and a step.
const (
	TextTicket = "ticket"
	TextEntry  = "entry"
	TextItem   = "item"
)

// copier writes the folded copy of an object's texts, registered by app.
var copier func(c *core.Cmd, object, ticketID, id string) error

// UseTextCopier registers what writes the folded copy (search.Copy);
// app.New refuses to start without one.
func UseTextCopier(f func(c *core.Cmd, object, ticketID, id string) error) { copier = f }

// TextCopierSet reports whether app has wired the copier.
func TextCopierSet() bool { return copier != nil }

// CopyText has the folded copy of an object's texts written, in the command
// that wrote them and after it did: every write of a title, a summary, a
// ticket's fields, an entry, the reason a person or an agent closes one for,
// or a step calls it, with the entry's or the step's id, so a search
// finds what the ticket says (search_consistent). A step that changes
// ticket calls it for both. With no copier, as in this package's own tests,
// it does nothing.
func CopyText(c *core.Cmd, object, ticketID, id string) error {
	if copier == nil {
		return nil
	}
	return copier(c, object, ticketID, id)
}
