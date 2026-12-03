package feed

import (
	"time"

	"baton/internal/core"
	"baton/internal/guard"
)

var heldPollSeen = guard.Declare("held_poll_seen",
	"a long-poll held for a session does not mark it seen, so a wait held across the unseen limit ends its own session")

var heldPollListened = guard.Declare("held_poll_listened",
	"a long-poll does not record that its session listened, so Team reads every agent as not listening and its person is told so")

// listen records that the caller's session listened, held a long-poll, at
// the server's clock: when the poll starts, so a wait answered at once
// counts, and with each keepSeen mark while it is held. The touch tables
// coalesce it in memory and write it with their flush.
func (f *Feed) listen(c *core.ReadCmd) {
	if f.touches == nil || c.Actor == nil || c.Actor.SessionID == "" || heldPollListened.Off() {
		return
	}
	f.touches.Listened(c.Actor.SessionID, c.Engine().Clock().NowMs())
}

// SeenEvery is how often a long-poll held for a session marks it seen, at
// the least (R93, hardened; slice 2c plan, section 10).
const SeenEvery = 60 * time.Second

// keepSeen returns what a long-poll's recheck runs first: it marks the
// caller's session seen through the server's touch tables when the poll
// starts and again whenever SeenEvery has passed on the server's clock, so a
// session holding a long-poll counts as seen while it waits. A credential
// with no session, or a feed with no touch tables, has nothing to mark.
func (f *Feed) keepSeen(c *core.ReadCmd) func() {
	if f.touches == nil || c.Actor == nil || c.Actor.SessionID == "" || heldPollSeen.Off() {
		return func() {}
	}
	clk := c.Engine().Clock()
	var last int64
	every := f.seenEvery.Milliseconds()
	return func() {
		now := clk.NowMs()
		if last == 0 || now-last >= every {
			f.touches.Seen(c.Actor.SessionID, now)
			f.listen(c)
			last = now
		}
	}
}
