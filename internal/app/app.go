// Package app wires Baton together: the config, the store, the operation
// registry, every feature package's Module, the engine, the HTTP server and
// the scheduler. Only cli, apitest and tools import it.
package app

import (
	"baton/internal/guard"
	"baton/internal/httpapi"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"baton/internal/api"
	"baton/internal/assign"
	"baton/internal/attach"
	"baton/internal/auth"
	"baton/internal/check"
	"baton/internal/claim"
	"baton/internal/clock"
	"baton/internal/config"
	"baton/internal/core"
	"baton/internal/decision"
	"baton/internal/deps"
	"baton/internal/digest"
	"baton/internal/doc"
	"baton/internal/entry"
	"baton/internal/feed"
	"baton/internal/focus"
	"baton/internal/identity"
	"baton/internal/item"
	"baton/internal/link"
	"baton/internal/merge"
	"baton/internal/needs"
	"baton/internal/notice"
	"baton/internal/pickup"
	"baton/internal/proposal"
	"baton/internal/ratelimit"
	"baton/internal/redact"
	"baton/internal/registry"
	"baton/internal/restart"
	"baton/internal/search"
	"baton/internal/secevent"
	"baton/internal/seed"
	"baton/internal/seen"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/template"
	"baton/internal/textstore"
	"baton/internal/ticket"
	"baton/internal/view"
	"baton/internal/wait"
	"baton/internal/watermark"
	"baton/internal/workflow"
	"baton/internal/workspace"
)

// Modules returns every feature package's Module in the fixed order the
// wiring calls them. entry, wait and decision come after ticket, whose
// entry, wait and decision sources their Provides register (slice 2a plan,
// section 10; slice 2b plan, section 10); proposal comes after identity,
// which it may import, and its Provide registers core's proposal hook
// (follow-up plan, section 10); item, link and needs come after decision,
// item's and needs' Provides registering the item and owed sources, then
// feed (slice 2c plan, section 10); then attach, whose Provide registers
// the blob store and core's attachment-reference resolver, template, and
// redact, whose Provide registers every place text is kept and the
// redactors that reach them (slice 4 plan, section 10); then app's own
// workflow-hooks, whose Provide wires config.change's remap and
// awaits-human hooks into workspace; digest, whose Provide
// registers session.start's digest with identity (slice 2d plan, sections
// 4 and 10); then view, which binds the saved views, app's own
// notice-hooks, and restart, whose Start extends the claims live before a
// stop and whose Stop records it (slice 3 plan, section 10; A4).
func Modules() []deps.Module {
	return []deps.Module{secevent.Module(), auth.Module(), identity.Module(), proposal.Module(), workspace.Module(), seed.Module(),
		ticket.Module(), entry.Module(), wait.Module(), decision.Module(), item.Module(), link.Module(), needs.Module(), feed.Module(),
		attach.Module(), template.Module(), redact.Module(), workflowHooks(), workspaceMaker(), workspaceJoiner(), claimHooks(), arcHooks(), digest.Module(), view.Module(),
		noticeHooks(), restart.Module(), focus.Module(), docHooks(), doc.Module(), similar.Module(), search.Module(), merge.Module(), findHooks(),
		assign.Module(), assignHooks(), proposalHooks(), pickup.Module()}
}

// findHooks is the module whose Provide wires the find step's fixed
// interfaces (find-step plan, section 10 and appendix H): ticket's finder
// and merger, and core's refusal recorder, ticket's. ticket imports
// neither similar nor merge, and core imports no feature, so app wires
// them. Redaction reaches similar's derived rows through its observer
// (R434), registered by name, so each app has it.
func findHooks() deps.Module {
	return deps.Module{Name: "find-hooks", Provide: func(d *deps.Deps) {
		ticket.UseFinder(similar.Finder{})
		ticket.UseMerger(merge.Merger{})
		core.UseRefusalRecorder(ticket.RefusalRecorder(d.Store))
		redact.Observe("similar", similarRedacted)
		ticket.UseTextCopier(search.Copy)
		redact.Observe("search", func(c *core.Cmd, r redact.Redacted) ([]string, error) { return nil, search.Redact(c, r.Tickets) })
		redact.UseSearchRebuild(decision.SearchAnew)
	}}
}

// assignHooks is the module whose Provide wires automatic assignment's
// pick into ticket (BAT-225): ticket imports no assign; and ticket's
// reassignment and its read of a ticket's own workers into pickup (R481),
// which imports no ticket.
func assignHooks() deps.Module {
	return deps.Module{Name: "assign-hooks", Provide: func(*deps.Deps) {
		ticket.UseAssigner(assign.Assigner{})
		pickup.UseReassign(ticket.Reassign)
		pickup.UseOwnWork(ticket.OwnWork)
		pickup.UseQuietEnds(ticket.QuietEnds)
		pickup.UseBeingBuilt(ticket.BeingBuilt)
	}}
}

// proposalHooks is the module whose Provide wires ticket's own work test
// into proposal.deny (the L2 review rulings): proposal imports no ticket.
func proposalHooks() deps.Module {
	return deps.Module{Name: "proposal-hooks", Provide: func(*deps.Deps) {
		proposal.UseCoordinatorRules(ticket.WorkedOn, ticket.CoordinatorArcLevel, ticket.RestoreRefused, ticket.CoordinatorMoveCheck, item.Changers)
	}}
}

// similarRedacted hands similar what a redaction redacted: its targets'
// objects and the tickets whose text changed, since similar imports no
// redact.
func similarRedacted(c *core.Cmd, r redact.Redacted) ([]string, error) {
	sources := make([]api.SignalSource, len(r.Targets))
	for i, t := range r.Targets {
		sources[i] = api.SignalSource{Kind: t.Object, ID: t.ID}
	}
	return similar.Redact(c, sources, r.Tickets)
}

// findHooksMissing names the find hooks not registered.
func findHooksMissing() []string {
	var missing []string
	if ticket.FinderHook() == nil {
		missing = append(missing, "ticket's finder")
	}
	if ticket.MergerHook() == nil {
		missing = append(missing, "ticket's merger")
	}
	if !ticket.TextCopierSet() {
		missing = append(missing, "ticket's text copier")
	}
	if !core.RefusalRecorderSet() {
		missing = append(missing, "core's refusal recorder")
	}
	return missing
}

// arcHooks is the module whose Provide wires the focus's claim check into
// the claim package, its placer, ready filter, arc place and paused work
// into the ticket package, and its line into the digest (arcs plan,
// sections 0, 2, 4, 5 and 10; R221 G12; R227's B1-G18): claim, ticket and
// digest reach the focus only through it.
func arcHooks() deps.Module {
	return deps.Module{Name: "arc-hooks", Provide: func(*deps.Deps) {
		claim.UseArcLimits(focus.ClaimCheck)
		ticket.UsePlacer(focus.PlaceArc)
		ticket.UseReadyFilter(focus.ReadyFilter)
		ticket.UseArcPlace(focus.ArcPlace)
		ticket.UseHeldBy(focus.HeldBy)
		digest.UseFocusLine(focus.DigestLine)
		// The arc type's upgrade writes its config.changed through
		// config.change's one writer (R262).
		focus.UseConfigWriter(func(c *core.Cmd, key string, from int64, cfg workflow.Config) (int64, error) {
			return workspace.WriteConfig(c, key, from, workspace.ConfigChanged{Config: cfg})
		})
		// The design type's upgrade writes its config.changed the same way.
		doc.UseConfigWriter(func(c *core.Cmd, key string, from int64, cfg workflow.Config) (int64, error) {
			return workspace.WriteConfig(c, key, from, workspace.ConfigChanged{Config: cfg})
		})
	}}
}

// noticeHooks is the module whose Provide wires the notices (slice 3 plan,
// section 10): notice keeps its marks in seen, which it may not import, and
// httpapi reads a session token's notices through notice.For, which it may
// not import either.
func noticeHooks() deps.Module {
	return deps.Module{Name: "notice-hooks", Provide: func(d *deps.Deps) {
		notice.UseMarks(&notice.Marks{Since: seen.NoticeSince, Saw: seen.SawNotice})
		// notice reads a held ticket's behind flag and its items' changes
		// through app, since it may import neither ticket nor item (R217,
		// B3-G20).
		notice.UseTickets(&notice.Tickets{
			Behind: func(ctx context.Context, q store.Queryer, ws int64, ids []string) (map[string]notice.BehindMark, int64, error) {
				now := d.Clock.NowMs()
				flags, err := ticket.BehindIn(ctx, q, ws, ids, now)
				if err != nil {
					return nil, 0, err
				}
				out := make(map[string]notice.BehindMark, len(flags))
				for id, f := range flags {
					// An approved ticket's holder is told that it still
					// holds it (InReview); its agent's own list says to
					// close it (BAT-269).
					if f.Newest == api.BehindApproved {
						continue
					}
					var newest ticket.BehindMark
					for _, m := range f.Marks {
						if m.Seq > newest.Seq {
							newest = m
						}
					}
					out[id] = notice.BehindMark{At: newest.At, Seq: newest.Seq}
				}
				return out, now, nil
			},
			InReview: func(ctx context.Context, q store.Queryer, ws int64, ids []string) (map[string]bool, int64, int64, error) {
				in, again, err := ticket.InReview(ctx, q, ws, ids)
				return in, again, d.Clock.NowMs(), err
			},
			Lost: func(ctx context.Context, q store.Queryer, actorID string) ([]api.LostTicket, error) {
				return ticket.Lost(ctx, q, actorID, nil, "", d.Clock.NowMs())
			},
			LostNow:    lostNow(d),
			ItemEvents: []string{item.EventAdded, item.EventUpdated, ticket.EventSummaryUpdated},
			Related: func(ctx context.Context, q store.Queryer, actorID string) (string, error) {
				return similar.RelatedNoticeFor(ctx, q, actorID, d.Clock.NowMs())
			},
		})
		feed.UseLostNow(lostNow(d))
		feed.UseCorrects(entry.Corrects)
		httpapi.UseNotices(func(ctx context.Context, d deps.Deps, sessionID, actorID string, waited bool, budget int) ([]string, error) {
			if waited {
				ctx = notice.Waiting(ctx)
			}
			// The notices judge time as reads do, at the engine's clock (R339).
			return notice.For(core.WithClock(ctx, d.Clock), d.Store.R, identity.SessionRef{SessionID: sessionID, ActorID: actorID}, budget)
		})
	}}
}

// lostNow is ticket.LostNow at the engine's time, which feed and notice
// name a lost ticket by: neither imports ticket.
func lostNow(d *deps.Deps) func(context.Context, store.Queryer, string, string) (*api.LostTicket, error) {
	return func(ctx context.Context, q store.Queryer, actorID, key string) (*api.LostTicket, error) {
		return ticket.LostNow(ctx, q, actorID, key, d.Clock.NowMs())
	}
}

// claimHooks is the module whose Provide wires the claim package's fixed
// interfaces (slice 3 plan, section 10): ticket's lease and the server's
// uptime, which a quiet ticket's hours read (BAT-282), identity's claim
// ender, the holder's audience beside ticket's assignees, and wait's
// holder resolver and last-close hook. None of those packages imports
// claim, so app wires them.
func claimHooks() deps.Module {
	return deps.Module{Name: "claim-hooks", Provide: func(d *deps.Deps) {
		ticket.UseClaims(claim.Source{})
		ticket.UseUptime(d.Uptime)
		identity.UseClaimEnder(claim.EndForSessions)
		identity.UseUnhanded(claim.Unhanded)
		core.UseAudience("claim", claim.Audience)
		wait.UseHolder(claim.HolderOf)
		wait.OnLastClosed(claim.Unblocked)
		restart.UseExtender(claim.ExtendAll)
	}, Bind: claim.Bind, Jobs: claim.Jobs}
}

// claimHooksMissing names the claim hooks not registered.
func claimHooksMissing() []string {
	var missing []string
	if ticket.Claims() == nil {
		missing = append(missing, "ticket's claim source")
	}
	if identity.ClaimEnder() == nil {
		missing = append(missing, "identity's claim ender")
	}
	if identity.Unhanded() == nil {
		missing = append(missing, "identity's reader of unhanded claims")
	}
	if !core.AudienceRegistered("claim") {
		missing = append(missing, "the holder's audience")
	}
	if wait.Holder() == nil {
		missing = append(missing, "wait's holder resolver")
	}
	if wait.LastClosed() == nil {
		missing = append(missing, "wait's last-close hook")
	}
	if !restart.ExtenderSet() {
		missing = append(missing, "restart's claim extender")
	}
	return missing
}

// workflowHooks is the module whose Provide registers config.change's three
// hooks with workspace (slice 2d plan, sections 4 and 10; R407): turning
// awaits_human on or off for an occupied state adds or cancels its
// approval waits through the wait package, a state map moves the tickets
// of a removed state through the ticket package, and the decision package
// checks each decision kind's goes_to. workspace imports none of them, and
// decision may not import workspace, so app wires them.
func workflowHooks() deps.Module {
	return deps.Module{Name: "workflow-hooks", Provide: func(*deps.Deps) {
		workspace.UseAwaitsHuman(wait.AwaitsHuman)
		workspace.UseRemapper(ticket.Remap)
		workspace.UseGoesToCheck(decision.GoesToProblems)
	}}
}

// workspaceMaker is the module whose Provide registers workspace's maker
// with core: setup.complete makes the first workspace with it, in setup's
// own command (R364), and identity may not import workspace, so app wires
// it.
func workspaceMaker() deps.Module {
	return deps.Module{Name: "workspace-maker", Provide: func(*deps.Deps) {
		core.UseWorkspaceMaker(workspace.Maker{})
	}}
}

// workspaceJoiner is the module whose Provide registers identity's joiner
// with core: approving a proposed workspace lets its proposer in with it
// (BAT-4), and workspace may not import identity, so app wires it.
func workspaceJoiner() deps.Module {
	return deps.Module{Name: "workspace-joiner", Provide: func(*deps.Deps) {
		core.UseWorkspaceJoiner(identity.Joiner{})
	}}
}

// Options are what tests and tools change about the wiring.
type Options struct {
	// Clock defaults to the wall clock; tests pass a fake one.
	Clock clock.Clock
	// Hooks are core's test-only pause points.
	Hooks *core.Hooks
	// Modules default to Modules().
	Modules []deps.Module
	// Logger defaults to text on standard error.
	Logger *slog.Logger
	// AcceptClockBehind serves with the wall clock more than 60 s behind
	// the newest event (restart.AcceptClockBehindFlag); else the start is
	// refused (G1).
	AcceptClockBehind bool
}

// App is one wired server over one database.
type App struct {
	Deps     deps.Deps
	Registry *registry.Registry
	Modules  []deps.Module
	Logger   *slog.Logger

	handler http.Handler
	ready   atomic.Bool
	closed  sync.Once
}

// warnEventOwner warns at start when the server's PostgreSQL role owns the
// event table (appendix G6): that role could drop the triggers that keep
// events as written, so the server should connect as the runtime role
// scripts/pg-grant-runtime.sql grants, which reads and appends to event and
// redacts only through the owner's function. Neither the warning nor a
// failed check stops the start.
func warnEventOwner(ctx context.Context, st *store.Store, log *slog.Logger) {
	var owns bool
	err := st.R.QueryRowContext(ctx, `SELECT COUNT(*) > 0 FROM pg_tables WHERE schemaname = current_schema() AND tablename = 'event'
		AND tableowner = current_user`).Scan(&owns)
	switch {
	case err != nil:
		log.Warn("could not read which role owns the event table", "err", err)
	case owns:
		log.Warn("the server connects to PostgreSQL as the role that owns the event table, which could drop the triggers that keep " +
			"events as written; connect as a runtime role that scripts/pg-grant-runtime.sql grants (appendix G6)")
	}
}

// New opens the store (instance lock first, then migrations), runs every
// module's Provide, refuses to start unless config.change's awaits-human
// and remap hooks (slice 2d plan, section 4), an entry source (ruling R33), a
// wait source and a decision source (slice 2b plan, section 4), a proposal
// hook (follow-up plan, section 11), an item source and an owed source
// (slice 2c plan, section 4), a redactor for every registered text column,
// the blob store and the attachment-reference resolver (slice 4 plan,
// section 4) are registered, builds the engine, runs every Bind, refuses
// to start unless the registry validates, and runs every Start.
func New(ctx context.Context, cfg config.Config, opts Options) (*App, error) {
	if opts.Clock == nil {
		opts.Clock = clock.Wall{}
	}
	if opts.Modules == nil {
		opts.Modules = Modules()
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	if cfg.Data == "" {
		return nil, errors.New("the data directory is required")
	}
	if err := os.MkdirAll(cfg.Data, 0o700); err != nil {
		return nil, fmt.Errorf("data directory: %w", err)
	}
	st, err := store.Open(ctx, store.Options{Engine: store.Engine(cfg.Engine()), DSN: cfg.DSN(), LockTimeout: cfg.LockTimeout, NonDurable: cfg.NonDurable, MapSize: int64(cfg.SQLiteMap) << 20, Logger: opts.Logger})
	if err != nil {
		return nil, err
	}
	a := &App{Registry: registry.New(), Modules: opts.Modules, Logger: opts.Logger}
	fail := func(err error) (*App, error) {
		st.Close()
		return nil, err
	}
	if st.Engine == store.Postgres {
		warnEventOwner(ctx, st, opts.Logger)
	}
	start := opts.Clock.NowMs()
	last, err := restart.CheckClock(ctx, st.R, start, opts.AcceptClockBehind)
	if err != nil {
		return fail(err)
	}
	up, err := StoredUptime(ctx, st.R, last, start)
	if err != nil {
		return fail(err)
	}
	if err := copiesAnew(ctx, st); err != nil {
		return fail(fmt.Errorf("having the folded copies made anew that an older build left behind: %w", err))
	}
	declareOperations(a.Registry)
	d := &deps.Deps{Store: st, Clock: opts.Clock, Uptime: up, Config: cfg, Watermark: watermark.New(), Logger: opts.Logger,
		CLIDownload: CLIDownloads(cfg.CLIDownloadRate)}
	for _, m := range a.Modules {
		if m.Provide != nil {
			m.Provide(d)
		}
	}
	if workspace.AwaitsHumanHook() == nil && !guardWorkflowHooks.Off() {
		return fail(errors.New("no awaits-human hook is registered (the workflow-hooks module's Provide registers it), so config.change " +
			"could turn awaits_human on or off for an occupied state with no approval wait added or cancelled; the server will not start without it"))
	}
	if workspace.RemapperHook() == nil && !guardWorkflowHooks.Off() {
		return fail(errors.New("no remap hook is registered (the workflow-hooks module's Provide registers it), so config.change could " +
			"remove an occupied state with no ticket moved out of it; the server will not start without it"))
	}
	if core.Workspaces() == nil && !guardWorkspaceMaker.Off() {
		return fail(errors.New("no workspace maker is registered (the workspace-maker module's Provide registers it), so setup.complete " +
			"could not make the first workspace; the server will not start without it"))
	}
	if core.Joiner() == nil && !guardWorkspaceJoiner.Off() {
		return fail(errors.New("no workspace joiner is registered (the workspace-joiner module's Provide registers it), so approving a " +
			"proposed workspace could not let its proposer in as its card says; the server will not start without it"))
	}
	if missing := claimHooksMissing(); len(missing) > 0 && !guardClaimHooks.Off() {
		return fail(fmt.Errorf("no claim hooks are registered for %s (the claim-hooks module's Provide registers them), so a write "+
			"the lease should refuse could pass and an ended session could keep its claims; the server will not start without them",
			strings.Join(missing, ", ")))
	}
	if missing := findHooksMissing(); len(missing) > 0 && !guardFindHooks.Off() {
		return fail(fmt.Errorf("no find hooks are registered for %s (the find-hooks module's Provide registers them), so an agent's "+
			"near-duplicate could be filed unchecked, a merge could not move what it carries, and a refusal could go unrecorded; "+
			"the server will not start without them", strings.Join(missing, ", ")))
	}
	if ticket.ArcPlacer() == nil && !guardArcHook.Off() {
		return fail(errors.New("no focus placer is registered with the ticket package (the arc-hooks module's Provide registers it), " +
			"so every plan's approval with a place and every reopen of an arc would be refused; the server will not start without it"))
	}
	if ticket.ArcReadyFilter() == nil && !guardArcHook.Off() {
		return fail(errors.New("no focus ready filter is registered with the ticket package (the arc-hooks module's Provide registers it), " +
			"so every ready list would be refused; the server will not start without it"))
	}
	if ticket.ArcPlaceHook() == nil && !guardArcHook.Off() {
		return fail(errors.New("no focus arc place is registered with the ticket package (the arc-hooks module's Provide registers it), " +
			"so every read of a ticket under an arc would be refused; the server will not start without it"))
	}
	if ticket.HeldByHook() == nil && !guardArcHook.Off() {
		return fail(errors.New("no focus paused work is registered with the ticket package (the arc-hooks module's Provide registers it), " +
			"so every board, flag list and WIP check in a workspace with an arc would be refused; the server will not start without it"))
	}
	if claim.ArcLimits() == nil && !guardArcHook.Off() {
		return fail(errors.New("no arc limits are registered with the claim package (the arc-hooks module's Provide registers them), " +
			"so an agent's claim under a paused or full arc could pass; the server will not start without them"))
	}
	if digest.FocusLineHook() == nil && !guardArcHook.Off() {
		return fail(errors.New("no focus line is registered with the digest package (the arc-hooks module's Provide registers it), " +
			"so every digest would be refused; the server will not start without it"))
	}
	if (doc.RefChanges() == nil || digest.DocsLineHook() == nil || !notice.DocsSet()) && !guardDocRefHook.Off() {
		return fail(errors.New("no reference hook is registered with the doc package, or no docs line with the digest and the notices " +
			"(the doc-hooks module's Provide registers them), so a document's sections could never read as needing an update, " +
			"or its agent never hear it; the server will not start without them"))
	}
	if identity.DigestHook() == nil && !guardDigestHook.Off() {
		return fail(errors.New("no digest is registered (the digest module's Provide registers it), so every session.start would " +
			"answer digest_omitted; the server will not start without it"))
	}
	if (httpapi.Notices() == nil || !notice.MarksSet() || !notice.TicketsSet()) && !guardNoticeHooks.Off() {
		return fail(errors.New("no notice hooks are registered (the notice-hooks module's Provide registers them), so no reply " +
			"to a session token would tell its agent of a lost claim or an answer; the server will not start without them"))
	}
	if ticket.Entries() == nil && !guardEntrySource.Off() {
		return fail(errors.New("no entry source is registered (the entry module's Provide registers it), so the guards that read " +
			"a ticket's entries could pass for want of one; the server will not start without it"))
	}
	if ticket.Waits() == nil && !guardWaitSource.Off() {
		return fail(errors.New("no wait source is registered (the wait module's Provide registers it), so no_open_waits could pass " +
			"for want of one and a closed ticket could keep its waits; the server will not start without it"))
	}
	if ticket.Decisions() == nil && !guardDecisionSource.Off() {
		return fail(errors.New("no decision source is registered (the decision module's Provide registers it), so a ticket's " +
			"current-state view could leave out the decisions blocking it; the server will not start without it"))
	}
	if core.Proposals() == nil && !guardProposalHook.Off() {
		return fail(errors.New("no proposal hook is registered (the proposal module's Provide registers it), so an approval naming a " +
			"proposal could be applied without its proposal being checked and consumed; the server will not start without it"))
	}
	if ticket.Items() == nil && !guardItemSource.Off() {
		return fail(errors.New("no item source is registered (the item module's Provide registers it), so no_open items could pass " +
			"for want of one and a closed ticket could keep its open items; the server will not start without it"))
	}
	if ticket.Owed() == nil && !guardOwedSource.Off() {
		return fail(errors.New("no owed source is registered (the needs module's Provide registers it), so the board and the ticket " +
			"list could say nothing of what the viewer owes; the server will not start without it"))
	}
	if missing := wait.Resolvable(); len(missing) > 0 && !guardWaitKinds.Off() {
		return fail(fmt.Errorf("a wait kind lacks what reads it: %s (the wait and entry modules' Provides register them), so a wait could "+
			"be added unchecked or owed by no one; the server will not start without them", strings.Join(missing, ", ")))
	}
	if ticket.Links() == nil && !guardLinkSource.Off() {
		return fail(errors.New("no link source is registered (the link module's Provide registers it), so a ticket's current-state " +
			"view could leave out its parent, children and links; the server will not start without it"))
	}
	// lint.scan reads files through the attachment package's scanner
	// (slice 4 plan, ruling 37), which the textstore holds, since attach
	// imports neither textstore nor redact.
	if textstore.Scanner() == nil {
		textstore.UseScanner(attach.NewScanner())
	}
	if missing := textstore.Unredacted(); len(missing) > 0 && !guardRedactorRequired.Off() {
		return fail(fmt.Errorf("no redactor covers %s (each package's Provide registers its text columns and their redactor), so a "+
			"redaction could leave that text in place; the server will not start without one", strings.Join(missing, ", ")))
	}
	if attach.Store() == nil && !guardRedactorRequired.Off() {
		return fail(errors.New("no blob store is registered (the attach module's Provide registers it), so an attachment's bytes " +
			"would have nowhere to be kept or redacted; the server will not start without it"))
	}
	if core.AttachmentResolver() == nil && !guardRedactorRequired.Off() {
		return fail(errors.New("no attachment-reference resolver is registered (the attach module's Provide registers it), so text " +
			"naming an attachment could be stored unchecked and unrecorded; the server will not start without it"))
	}
	var limit func(*core.Actor, int, int64) error
	if cfg.RateRequests > 0 || cfg.RateWrites > 0 {
		limit = ratelimit.New(ratelimit.Limits{Requests: cfg.RateRequests, Writes: cfg.RateWrites}).Allow
	}
	d.Core, err = core.New(ctx, st, a.Registry, d.Watermark, d.Identifier, d.SecEvents, core.Config{
		LockTimeout: cfg.LockTimeout, WriteTimeout: cfg.WriteTimeout, ReadTimeout: cfg.ReadTimeout, Clock: opts.Clock, Hooks: opts.Hooks,
		Limit: limit, Logger: opts.Logger,
	})
	if err != nil {
		return fail(err)
	}
	for _, m := range a.Modules {
		if m.Bind != nil {
			m.Bind(a.Registry, *d)
		}
	}
	// An operation no module has bound yet answers through its stub, so the
	// server starts while feature packages are still being built.
	if err := httpapi.BindStubs(a.Registry, nil); err != nil {
		return fail(err)
	}
	if err := a.Registry.Validate(); err != nil {
		return fail(fmt.Errorf("the operation registry is incomplete, so the server will not start:\n%w", err))
	}
	for _, m := range a.Modules {
		if m.Start != nil {
			if err := m.Start(ctx, *d); err != nil {
				return fail(fmt.Errorf("%s: start: %w", m.Name, err))
			}
		}
	}
	a.Deps = *d
	a.handler = a.routes()
	a.ready.Store(true)
	return a, nil
}

// Checks returns every invariant check: the foundation's and every
// module's.
func (a *App) Checks() []check.Check {
	out := check.Foundation()
	for _, m := range a.Modules {
		out = append(out, m.Checks...)
	}
	return out
}

// Handler returns the HTTP handler: /healthz, /readyz and the API.
func (a *App) Handler() http.Handler { return a.handler }

// Close runs every module's Stop in reverse module order, then closes the
// store, which releases the instance lock. Call it after Serve has
// returned, so no request or job is still writing.
func (a *App) Close() error {
	var err error
	a.closed.Do(func() {
		a.ready.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var errs []error
		for i := len(a.Modules) - 1; i >= 0; i-- {
			m := a.Modules[i]
			if m.Stop == nil {
				continue
			}
			if serr := m.Stop(ctx, a.Deps); serr != nil {
				a.Logger.Error("module stop failed", "module", m.Name, "err", serr)
				errs = append(errs, fmt.Errorf("%s: stop: %w", m.Name, serr))
			}
		}
		errs = append(errs, a.Deps.Store.Close())
		err = errors.Join(errs...)
	})
	return err
}

var guardHealthHeaders = guard.Declare("health_headers", "/healthz and /readyz are served without the security headers")

// guardEntrySource is ruling R33's fail-closed start: the 2a guards that
// read a ticket's entries (a goal before ready, requires_handoff, no open
// findings or questions) can never pass vacuously for want of a source.
var guardEntrySource = guard.Declare("entry_source_required",
	"app.New starts with no entry source registered, so the guards that read a ticket's entries have none to read")

// guardWaitSource and guardDecisionSource are the same fail-closed start
// for slice 2b (slice 2b plan, section 4): no_open_waits and the closing of
// a ticket's waits (I17) can never pass vacuously for want of a wait
// source, nor the decisions block for want of a decision source.
var (
	guardWaitSource = guard.Declare("wait_source",
		"app.New starts with no wait source registered, so no_open_waits and a closing ticket's waits have none to read")
	guardDecisionSource = guard.Declare("decision_source",
		"app.New starts with no decision source registered, so the current-state view has no decisions to read")
)

// guardItemSource and guardOwedSource are the same fail-closed start for
// slice 2c (slice 2c plan, section 4): no_open items and a closing
// ticket's items (F1) never pass for want of an item source, nor the
// board's and the ticket list's owed_by_me for want of an owed source.
var (
	guardItemSource = guard.Declare("item_source",
		"app.New starts with no item source registered, so no_open items and a closing ticket's items have none to read")
	guardOwedSource = guard.Declare("owed_source",
		"app.New starts with no owed source registered, so the board and the ticket list read nothing of what the viewer owes")
	guardWaitKinds = guard.Declare("wait_kinds_resolvable",
		"app.New starts with a wait kind that has no reader of who owes it or of its target")
	guardLinkSource = guard.Declare("link_source",
		"app.New starts with no link source registered, so the current-state view has no links line to read")
)

// guardRedactorRequired is the same fail-closed start for slice 4 (slice 4
// plan, section 4): no text column is registered without a redactor, and
// the server never runs without the blob store or the resolver of
// references to attachments.
var guardRedactorRequired = guard.Declare("redactor_required",
	"app.New starts with a text column no redactor covers, with no blob store, or with no attachment-reference resolver")

// guardProposalHook is the same fail-closed start for proposals (follow-up
// plan, section 11: "a missing hook passes proposals"): core refuses an
// approval when no hook is registered, and the server never starts so.
var guardProposalHook = guard.Declare("proposal_hook",
	"app.New starts with no proposal hook registered, so approvals naming a proposal meet no check of it")

// guardWorkflowHooks is the same fail-closed start for slice 2d (slice 2d
// plan, section 4): config.change refuses a state map or an occupied
// awaits_human edit with no hook, and the server never starts so.
var guardWorkflowHooks = guard.Declare("workflow_hooks",
	"app.New starts with no remap or awaits-human hook registered, so config.change meets a state map or an occupied awaits_human edit with nothing to carry it out")

// guardWorkspaceMaker is the same fail-closed start for setup (R364):
// setup.complete makes the first workspace through core's workspace maker,
// and the server never starts without one.
var guardWorkspaceMaker = guard.Declare("workspace_maker",
	"app.New starts with no workspace maker registered, so setup.complete cannot make the first workspace")

// guardWorkspaceJoiner is the same for a proposed workspace whose proposer
// joins it (BAT-4).
var guardWorkspaceJoiner = guard.Declare("workspace_joiner",
	"app.New starts with no workspace joiner registered, so an approval that lets a workspace's proposer in cannot")

// guardClaimHooks is the same fail-closed start for slice 3 (slice 3 plan,
// section 4): the claim package's lease, claim ender, holder audience,
// holder resolver and last-close hook are wired, and the server never
// starts without them.
var guardClaimHooks = guard.Declare("claim_hooks",
	"app.New starts with a claim hook unregistered, so a write the lease should refuse could pass and an ended session could keep its claims")

// guardArcHook is the same fail-closed start for arcs (arcs plan, section
// 4; R33; R221 G12): claim, ticket and digest ask the focus through the
// hooks app wires, and the server never starts without them.
var guardArcHook = guard.Declare("arc_hook",
	"app.New starts with no arc limits registered with the claim package, no focus placer, ready filter, arc place or paused work with the ticket package, or no focus line with the digest package, so an agent's claim under a paused or full arc could pass, an arc's place go unwritten, or every ready list, ticket under an arc or digest be refused")

var guardDigestHook = guard.Declare("digest_hook",
	"app.New starts with no digest registered, so every session.start answers digest_omitted")

// guardNoticeHooks is the same fail-closed start for the notices (slice 3
// plan, section 10): httpapi's notice reader and notice's marks are wired.
var guardNoticeHooks = guard.Declare("notice_hooks",
	"app.New starts with the notice hooks unregistered, so no session-token reply carries its notices")

// routes serves /healthz and /readyz with the security headers but outside
// the host check: a container runtime's or load balancer's probe names the
// server by an address that is not public_url, and the two answer only
// "ok" and "ready", which tell a rebinding page nothing. Every other path
// passes the HTTP layer's whole stack.
func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	headers := func(h http.Handler) http.Handler {
		if guardHealthHeaders.Off() {
			return h
		}
		return httpapi.SecurityHeaders(a.Deps, h)
	}
	mux.Handle("GET /healthz", headers(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})))
	mux.Handle("GET /readyz", headers(http.HandlerFunc(a.readyz)))
	mux.Handle("/", apiHandler(a))
	return mux
}

// readyz answers 200 when the database is reachable, every migration is
// applied (the store migrated before New returned) and every module's
// Ready check passes: the attachment store answers and can be written,
// and no thumbnail decode has held its slot past five minutes.
func (a *App) readyz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Second)
	defer cancel()
	if !a.ready.Load() {
		http.Error(w, "not ready: starting or stopping", http.StatusServiceUnavailable)
		return
	}
	if err := a.Deps.Store.R.PingContext(ctx); err != nil {
		http.Error(w, "not ready: the database does not answer", http.StatusServiceUnavailable)
		return
	}
	for _, m := range a.Modules {
		if m.Ready == nil {
			continue
		}
		if err := m.Ready(ctx); err != nil {
			http.Error(w, "not ready: "+m.Name+": "+err.Error(), http.StatusServiceUnavailable)
			return
		}
	}
	_, _ = w.Write([]byte("ready\n"))
}

// Serve serves on ln and runs every module's jobs until ctx ends, then
// stops accepting requests, waits up to 5 s for those in flight, and
// returns. It does not close the store.
func (a *App) Serve(ctx context.Context, ln net.Listener) error {
	srv := &http.Server{
		Handler: a.handler,
		// The headers within 10 s, and a body within httpapi.BodyTimeout,
		// set per request so that a long-poll's connection is not cut;
		// an idle keep-alive connection closes after 2 minutes.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          slog.NewLogLogger(a.Logger.Handler(), slog.LevelWarn),
		BaseContext:       func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}
	a.saveUptime(ctx, false)
	jobsCtx, stopJobs := context.WithCancel(ctx)
	var jobs sync.WaitGroup
	for _, m := range a.Modules {
		if m.Jobs == nil {
			continue
		}
		for _, j := range m.Jobs(a.Deps) {
			jobs.Add(1)
			go func() {
				defer jobs.Done()
				a.runJob(jobsCtx, m.Name, j)
			}()
		}
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	jobs.Add(1)
	go func() {
		defer jobs.Done()
		a.warm(jobsCtx)
	}()
	var err error
	select {
	case err = <-errc:
	case <-ctx.Done():
		a.ready.Store(false)
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err = srv.Shutdown(sctx)
		cancel()
		if serr := <-errc; !errors.Is(serr, http.ErrServerClosed) && err == nil {
			err = serr
		}
	}
	stopJobs()
	jobs.Wait()
	a.saveUptime(ctx, true)
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	return err
}

// warm reads the SQLite database file into the system's memory once, beside
// the first requests, and logs what it read. A server that cannot goes on:
// its first pages then wait for the disk.
func (a *App) warm(ctx context.Context) {
	start := time.Now()
	read, size, err := a.Deps.Store.Warm(ctx, store.WarmLimit)
	if ctx.Err() != nil || err == nil && size == 0 {
		return
	}
	took := time.Since(start).Milliseconds()
	if err != nil {
		a.Logger.Warn("the database file could not be read into memory, so the first pages wait for the disk", "read_bytes", read, "of_bytes", size, "ms", took, "err", err)
		return
	}
	a.Logger.Info("database file read into memory", "read_bytes", read, "of_bytes", size, "ms", took)
}

// saveUptime stores when the server was away and that it runs now, or stops,
// for its next start: at its own start and stop, and after a sleep. A server
// that cannot goes on; its next start then goes by what was stored before.
func (a *App) saveUptime(ctx context.Context, stopped bool) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := SaveUptime(ctx, a.Deps.Store, a.Deps.Uptime, a.Deps.Clock.NowMs(), stopped); err != nil {
		a.Logger.Error("when the server was away could not be stored", "err", err)
	}
}

func (a *App) runJob(ctx context.Context, module string, j deps.Job) {
	if j.Every <= 0 {
		a.Logger.Error("job has no interval", "module", module, "job", j.Name)
		return
	}
	t := time.NewTicker(j.Every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			// A job meets a sleep before the clock watcher's tick does, as the
			// reaper, which would judge the quiet tickets by the night's end.
			if a.Deps.Uptime.Look(a.Deps.Clock.NowMs(), time.Now()) {
				a.saveUptime(ctx, false)
			}
			if err := j.Run(ctx); err != nil && ctx.Err() == nil {
				a.Logger.Error("job failed", "module", module, "job", j.Name, "err", err)
			}
		}
	}
}

// cliClientsMax is the most client addresses the CLI download allowance
// holds.
const cliClientsMax = 10_000

// CLIDownloads is the allowance deps' CLIDownload reads: rate CLI build
// downloads an hour for each client address, counted as the sign-in
// throttles count one, an IPv6 address by its /64.
func CLIDownloads(rate int) func(addr netip.Addr, nowMs int64) (waitMs int64) {
	allowance := ratelimit.NewPerKey(rate, time.Hour, cliClientsMax)
	return func(addr netip.Addr, nowMs int64) int64 {
		return allowance.Take(auth.ThrottleKey(addr), nowMs)
	}
}
