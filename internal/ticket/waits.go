package ticket

import (
	"context"
	"errors"
	"sync/atomic"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The way between tickets, their waits and the decisions that block them
// (slice 2b plan, section 10's fixed interfaces), and their items and what
// a viewer owes on them (slice 2c plan, section 10's). The wait package
// imports this one, and the decision package this one, entry and wait; the
// item package this one and decision; needs this one and the sources it
// reads; never the reverse. This package reads a ticket's open waits, and
// asks for them to be cancelled when a move closes the ticket (I17) and
// told of every move (Moved), through the WaitSource that wait's
// Module().Provide registers with UseWaits; it reads the decisions block of
// the current-state view through the DecisionSource that decision's
// Provide registers with UseDecisions; its open items, and their drop and
// restore on a close and a reopen (F1), through the ItemSource that item's
// Provide registers with UseItems; and what the viewer owes on each board
// card and ticket row through the OwedSource that needs' Provide registers
// with UseOwed. internal/app refuses to start without any of them (as
// ruling R33 for entries), so no_open_waits and no_open items never pass
// for want of a source.

// WaitSource is how this package reads and closes a ticket's waits.
type WaitSource interface {
	// Open lists the ticket's open waits, with who owes each, for the
	// no_open_waits guard and the current-state view.
	Open(ctx context.Context, q store.Queryer, ws int64, ticketID string) ([]workflow.Wait, error)
	// Counts gives each ticket named its count of open waits and its first
	// open wait in words (api.CardWait), for board cards and the
	// too_many_waits check; a ticket without one is absent.
	Counts(ctx context.Context, q store.Queryer, ws int64, ticketIDs []string) (map[string]api.CardWait, error)
	// CloseTicket cancels the ticket's open waits in the command of a move
	// into a done or closed state, each recorded as wait.cancelled ("ticket
	// closed"), so a done or closed ticket has no open wait (I17); a
	// decision losing its last wait so becomes moot.
	CloseTicket(c *core.Cmd, t *Ref) error
	// Moved is told of every move, in its command, after the ticket's row
	// changed (slice 2c plan, section 2): into a state that awaits a human
	// it opens the approval wait; out of one it closes it, satisfied when
	// the edge is human-only and the mover a human in a web session,
	// otherwise cancelled; into a done or closed state it satisfies the
	// waits on the ticket; and a reopen reopens them.
	Moved(c *core.Cmd, t *Ref, from, to workflow.State, humanOnlyEdge bool) error
	// Remapped is told of a ticket config.change moved out of a removed
	// state (slice 2d plan, section 4), in its command: it returns the
	// approval waits it added and the waits it cancelled.
	Remapped(c *core.Cmd, t *Ref, from, to workflow.State) (added, cancelled []string, err error)
}

// WaitsView is what the wait source gives the current-state view beside
// WaitSource: the waits block, never cut (appendix C1; slice 2c plan,
// section 5), its rows of the kinds first names first (the next forward
// edge's no_open_waits, P-31), then the oldest.
type WaitsView interface {
	Current(ctx context.Context, q store.Queryer, ws int64, ticketID string, first []string) (api.CurrentWaits, error)
}

// WaitsApproval is what the wait source gives ticket.get's current-state
// view beside WaitsView (R406 part 4): the ticket's oldest open approval
// wait, who owes it whole, its shares and its leanings; nil when it has
// none. The snapshot does not read it.
type WaitsApproval interface {
	Approval(ctx context.Context, q store.Queryer, ws int64, ticketID string) (*api.CurrentApproval, error)
	// ApprovalParties is, by ticket id, the party that wait is owed by, for
	// many tickets at once: a ticket with none is absent.
	ApprovalParties(ctx context.Context, q store.Queryer, ws int64, ticketIDs []string) (map[string]string, error)
}

// WaitFilters is what the wait source gives ticket.list beside WaitSource
// (slice 2c plan, ruling 22): the tickets with an open wait owed by a
// party (me, actor:<handle> or role:<label>), and those with an open wait
// only a person can close (blocked_on=human; P-23).
type WaitFilters interface {
	TicketsOwed(ctx context.Context, q store.Queryer, ws int64, party string, viewer *core.Actor) ([]string, error)
	TicketsBlockedOnHuman(ctx context.Context, q store.Queryer, ws int64) ([]string, error)
}

// ApprovalWeighIn is what the wait source gives ticket.transition beside
// WaitSource (R406 part 4): 403 weigh_in_only for a move along an
// approving edge out of state to to by someone whose only link to the
// ticket's open approval is a weigh-in share; nil when the mover has
// another.
type ApprovalWeighIn interface {
	WeighInOnly(c *core.Cmd, ticketID, state, to string) (*problem.Problem, error)
	// WeighInOnlyActors are the actors WeighInOnly refuses that move,
	// read without a command (CoordinatorApproveCheck).
	WeighInOnlyActors(ctx context.Context, q store.Queryer, ws int64, ticketID, state, to string) ([]string, error)
}

// DecisionSource is how this package reads a ticket's decisions.
type DecisionSource interface {
	// Current is the current-state view's decisions block, as of now (UTC
	// milliseconds): open requests blocking the ticket, then those in
	// force (appendix C1).
	Current(ctx context.Context, q store.Queryer, ws int64, ticketID string, now int64) (api.CurrentDecisions, error)
}

// ItemSource is how this package reads and closes a ticket's items (slice
// 2c plan, section 10).
type ItemSource interface {
	// OpenCount counts the ticket's open items, for no_open items; with
	// unverified, a done item without evidence, or assumed, counts as open
	// (F2).
	OpenCount(ctx context.Context, q store.Queryer, ws int64, ticketID string, unverified bool) (int, error)
	// Current is the current-state view's items block.
	Current(ctx context.Context, q store.Queryer, ws int64, ticketID string) (api.CurrentItems, error)
	// CloseItems drops the ticket's open items in the command of a move
	// into a done or closed state, and with reopen restores those that
	// close dropped (F1).
	CloseItems(c *core.Cmd, t *Ref, reopen bool) error
}

// ItemsMine is what the item source gives besides ItemSource: the items
// block with the reader's open items first, those mine reports, each group
// by position (F4; slice 2d plan, section 2).
type ItemsMine interface {
	CurrentMine(ctx context.Context, q store.Queryer, ws int64, ticketID string, mine func(owner string) bool) (api.CurrentItems, error)
}

// BlockingItem is an item that stops a move, as a blocked refusal names
// it: its id, its text cut to 60 characters, its owner, and whether it is
// done without evidence (F2).
type BlockingItem struct {
	ID         string `json:"id"`
	Text       string `json:"text"`
	Owner      string `json:"owner,omitempty"`
	Unverified bool   `json:"unverified,omitempty"`
}

// ItemsBlocking is what the item source gives besides ItemSource: the
// items a no_open guard counts, open ones first, by position, at most
// limit, so a blocked refusal names them (slice 2c plan, section 8, step
// 8), or, with approval, those that event asked for alone; and how many
// open ones it asked for.
type ItemsBlocking interface {
	Blocking(ctx context.Context, q store.Queryer, ws int64, ticketID string, approval int64, unverified bool, limit int) ([]BlockingItem, error)
	OpenAsked(ctx context.Context, q store.Queryer, ws int64, ticketID string, approval int64) (int, error)
}

// OwedSource is how this package learns what a viewer owes on each ticket,
// for board.get's cards and ticket.list's rows: the source owed.list reads
// too, so the three never disagree (slice 2c plan, ruling 18).
type OwedSource interface {
	// OwedByMe gives each ticket named that the viewer owes the first
	// section it would act on it in (decide, ratify, approve, answer,
	// unblock, or lean); a ticket the viewer owes nothing on is absent.
	OwedByMe(ctx context.Context, q store.Queryer, ws int64, viewer core.Actor, ticketIDs []string) (map[string]OwedMark, error)
	// Owes gives, by wait id, how each open wait named is viewer a's, by
	// the rules needs.get lists its sections by, a kind at a time: the
	// statements it makes do not grow with the waits. An agent's are those
	// of the role it acts in. A wait a owes nothing on is absent; cfg is
	// the workspace's config.
	Owes(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, a *core.Actor, waits []OpenWait) (map[string]Owing, error)
	// Parties gives, by wait id, the party each open wait named is owed
	// by, as wait.list shows it.
	Parties(ctx context.Context, q store.Queryer, ws int64, waits []OpenWait) (map[string]string, error)
}

// OpenWait is one open wait as Owes reads it: its id, its kind, its target
// and the owed_by its row stores.
type OpenWait struct {
	ID, Kind, Target, OwedBy string
}

// Owing is how an open wait is a reader's, the most theirs last.
type Owing int

const (
	// OwesNothing: it waits on someone else, or on their view alone.
	OwesNothing Owing = iota
	// OwesWait: any other wait they owe: a question, an approval, a
	// ticket, actor, role or external wait, or an answer they ratify.
	OwesWait
	// OwesAsAnyone: a decision theirs to answer as anyone's who may.
	OwesAsAnyone
	// OwesByName: a decision theirs to answer, asked of them, of a role
	// they hold, or delegated to them.
	OwesByName
)

// OwedMark is what a viewer owes on a ticket: the first section they
// would act on it in, and, when that is lean, the decision the lean is on
// (LeanOn, its key), empty when it is on the ticket's approval.
type OwedMark struct {
	Section, LeanOn string
}

// LinkSource is how this package reads a ticket's links line for the
// current-state view (appendix C4; slice 2c plan, section 5): its parent,
// its children, what it blocks and its live links, from the link package,
// whose Provide registers it with UseLinks.
type LinkSource interface {
	Current(ctx context.Context, q store.Queryer, ws int64, ticketID string) (api.CurrentLinks, error)
}

var (
	waitSource     atomic.Pointer[WaitSource]
	decisionSource atomic.Pointer[DecisionSource]
	itemSource     atomic.Pointer[ItemSource]
	owedSource     atomic.Pointer[OwedSource]
	linkSource     atomic.Pointer[LinkSource]
)

// UseLinks registers the link source: link's Module().Provide calls it. A
// nil source removes it.
func UseLinks(s LinkSource) {
	if s == nil {
		linkSource.Store(nil)
		return
	}
	linkSource.Store(&s)
}

// Links returns the registered link source, or nil when there is none.
func Links() LinkSource {
	p := linkSource.Load()
	if p == nil {
		return nil
	}
	return *p
}

// UseWaits registers the wait source: wait's Module().Provide calls it. A
// nil source removes it.
func UseWaits(s WaitSource) {
	if s == nil {
		waitSource.Store(nil)
		return
	}
	waitSource.Store(&s)
}

// Waits returns the registered wait source, or nil when there is none.
func Waits() WaitSource {
	p := waitSource.Load()
	if p == nil {
		return nil
	}
	return *p
}

// UseDecisions registers the decision source: decision's Module().Provide
// calls it. A nil source removes it.
func UseDecisions(s DecisionSource) {
	if s == nil {
		decisionSource.Store(nil)
		return
	}
	decisionSource.Store(&s)
}

// Decisions returns the registered decision source, or nil when there is
// none.
func Decisions() DecisionSource {
	p := decisionSource.Load()
	if p == nil {
		return nil
	}
	return *p
}

// UseItems registers the item source: item's Module().Provide calls it. A
// nil source removes it.
func UseItems(s ItemSource) {
	if s == nil {
		itemSource.Store(nil)
		return
	}
	itemSource.Store(&s)
}

// Items returns the registered item source, or nil when there is none.
func Items() ItemSource {
	p := itemSource.Load()
	if p == nil {
		return nil
	}
	return *p
}

// UseOwed registers the owed source: needs' Module().Provide calls it. A
// nil source removes it.
func UseOwed(s OwedSource) {
	if s == nil {
		owedSource.Store(nil)
		return
	}
	owedSource.Store(&s)
}

// Owed returns the registered owed source, or nil when there is none.
func Owed() OwedSource {
	p := owedSource.Load()
	if p == nil {
		return nil
	}
	return *p
}

// ItemSeeder adds a template checklist's items to a ticket in the command
// that creates it, each with what done means (F7): the item package's
// Provide registers it. A ticket from a template with a checklist is
// refused while none is registered.
type ItemSeeder interface {
	Seed(c *core.Cmd, t *Ref, owner string, items []api.TemplateItem) ([]string, error)
}

var itemSeeder atomic.Pointer[ItemSeeder]

// UseItemSeeder registers the item seeder; nil removes it.
func UseItemSeeder(s ItemSeeder) {
	if s == nil {
		itemSeeder.Store(nil)
		return
	}
	itemSeeder.Store(&s)
}

// errNoItemSeeder is a template checklist met with no item seeder.
var errNoItemSeeder = errors.New("ticket: a template's checklist needs the item seeder, and none is registered")

// seedItems adds a checklist's items through the registered seeder, owned
// by owner.
func seedItems(c *core.Cmd, t *Ref, owner string, items []api.TemplateItem) ([]string, error) {
	p := itemSeeder.Load()
	if p == nil {
		return nil, errNoItemSeeder
	}
	return (*p).Seed(c, t, owner, items)
}

// firstIDs is at most the first five ids, as an acknowledgement's effects
// list them.
func firstIDs(ids []string) []string {
	if len(ids) > 5 {
		return ids[:5]
	}
	return ids
}
