// Package feed holds event.read: paging, filters and the long-poll with its
// credential recheck (appendix A9; plan section 2, decision 13). A compact
// event of a decision's answer, recorded decision or applied default carries
// the answer as data, verbatim (slice 2b plan, section 2), and a decision's
// events name it by its key.
//
// A page is one short read transaction on the reader pool, detached from
// the caller (core.ReadCmd.Read): the workspace's committed head and the
// instance epoch, then the events after the cursor up to that head. A
// long-poll whose page is empty waits on the watermark between reads, never
// inside one (watermark.Hub.Wait), so a commit between the read and the wait
// is never missed. While it waits it rechecks the caller's credential and
// workspace scope before every read, after every commit to the instance
// stream (where session ends and revocations commit), after every commit to
// its workspace, and at least once a second, so a poll whose credential has
// ended or whose scope is gone closes within 1 s (appendix A3). A page read
// after a wait is rechecked once more after the read, so a long-poll never
// returns an event committed after its credential ended. A long-poll is
// held at most the server's --max-poll-wait (600 s by default; 90 behind
// Cloudflare), then answers the empty page, as a wait that ran out does.
// At most four long-polls are open per credential, and sixteen per actor
// (appendix A13: 429 rate_limited).
package feed

import (
	"context"
	"time"

	"baton/internal/auth"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/registry"
	"baton/internal/watermark"
)

var (
	feedAuth = guard.Declare("feed_auth",
		"a long-poll checks its credential only when it starts, so a session that ends or a connection that is revoked keeps reading")
	feedAuthAfter = guard.Declare("feed_auth_after_read",
		"a long-poll's page is not rechecked after it is read, so a credential that ends between the wake-up and the read gets the events committed after its end")
	feedHead = guard.Declare("feed_head",
		"a page's head_seq is the in-memory watermark alone, which can lag a commit the page already shows")
	feedScope = guard.Declare("feed_scope",
		"the feed does not check the caller's membership and the token's workspace list itself, so a token limited to other workspaces reads this one, and a removed member or a narrowed token keeps a long-poll open")
	pollLimit = guard.Declare("poll_limit",
		"a credential, or an actor, may hold any number of long-polls open")
	feedDrain = guard.Declare("feed_drain",
		"a long-poll outlives the server's shutdown, which then waits on it")
	feedVerbatim = guard.Declare("verbatim_feed",
		"a compact decision.answered, decision.recorded or decision.defaulted event carries no data, so an agent reads the answer's words only with full=true")
	feedDecisionKey = guard.Declare("feed_decision_key",
		"a decision's events name it by its id, not its key (PA-D7)")
	feedProposalBody = guard.Declare("feed_proposal_body",
		"a proposal's events carry what it proposes and why (its body, params and reason) to every reader of the feed, not only its key, operation, state and proposer")
	pollWaitCap = guard.Declare("poll_wait_cap",
		"a long-poll waits the wait it asked for, past the server's --max-poll-wait")
	seenSeq = guard.Declare("seen_seq",
		"a page filtered by ticket, type, decision, actor kind or audience raises the session's digest window, which then skips the events it left out")
)

// Feed serves event.read. It keeps the open long-polls of each credential
// and actor, so one Feed serves one server.
type Feed struct {
	polls polls

	// maxWait is the longest a long-poll is held: the server's
	// --max-poll-wait, which Bind reads. A wait asked for past it is
	// lowered to it, and answers the empty page when it runs out.
	maxWait time.Duration

	// touches are the server's touch tables, which Bind takes from auth:
	// a long-poll held for a session marks it seen through them at least
	// every 60 s (R93, hardened; slice 2c plan, section 10).
	touches *auth.Touches
	// seenEvery is how often a held long-poll marks its session seen:
	// SeenEvery, shorter in tests.
	seenEvery time.Duration
	// keepAlive is how long a read of event.stream waits:
	// StreamKeepAlive, shorter in tests.
	keepAlive time.Duration
	// recheckEvery is how often a held long-poll rechecks its credential
	// when nothing woke it: watermark.RecheckEvery, longer in tests, so a
	// test can see a revocation close a poll through the instance stream's
	// wake alone.
	recheckEvery time.Duration

	// stopped ends every long-poll, open or to come, with its empty page.
	// stop cancels it: when the context the app was started with ends
	// (serve cancels it on SIGINT and SIGTERM, before the HTTP server's
	// shutdown waits on open requests), and at the module's Stop, before
	// the store closes. So neither a shutdown nor the store's close waits
	// on a long-poll.
	stopped context.Context
	stop    context.CancelFunc

	// afterRead, when set, runs in a long-poll between an empty read and
	// its wait; beforeRead runs after a wait, before the next read (tests
	// only).
	afterRead  func(ws int64)
	beforeRead func(ws int64)
}

// New returns a feed with no open long-polls.
func New() *Feed {
	f := &Feed{polls: polls{creds: map[string]*open{}, actors: map[string]int{}}, seenEvery: SeenEvery, keepAlive: StreamKeepAlive, recheckEvery: watermark.RecheckEvery}
	f.stopped, f.stop = context.WithCancel(context.Background())
	return f
}

// Module returns a new feed's plug-in for internal/app.
func Module() deps.Module { return New().Module() }

// Module returns the plug-in that binds f's operations. Its Start keeps the
// context the app was started with, and its Stop ends the feed: after
// either, every open long-poll returns its empty page at once, and so does
// every later one.
func (f *Feed) Module() deps.Module {
	return deps.Module{
		Name: "feed",
		Bind: func(r *registry.Registry, d deps.Deps) {
			f.maxWait = d.Config.PollWaitCap()
			f.touches = auth.From(d).Touches
			core.BindRead(r, "event.read", f.read)
			core.BindRead(r, "event.list", f.list)
			core.BindRead(r, "event.stream", f.stream)
		},
		Start: func(ctx context.Context, _ deps.Deps) error {
			f.StopWhen(ctx)
			return nil
		},
		Stop: func(context.Context, deps.Deps) error {
			f.stop()
			return nil
		},
	}
}

// StopWhen makes every long-poll, open or to come, return its empty page once
// ctx ends. The app's start context is passed here by Module's Start.
func (f *Feed) StopWhen(ctx context.Context) {
	context.AfterFunc(ctx, f.stop)
}
