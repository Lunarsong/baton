package ticket

import (
	"context"
	"errors"
	"sync/atomic"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
)

// ClaimSource is the claim package's lease, as ticket reads it (slice 3
// plan, sections 4 and 10): Require refuses a write that needs the live
// claim (stage 8), Live reads a ticket's live claim's holder, nil when it
// has none, and EndOnClose ends the claim of a ticket entering done or
// closed (I17). All three run inside the caller's transaction.
type ClaimSource interface {
	Require(c *core.Cmd, t *Ref, write string) error
	Live(ctx context.Context, q store.Queryer, ws int64, ticketID string) (*api.Holder, error)
	EndOnClose(c *core.Cmd, t *Ref) error
}

// ClaimMoveEnder is the claim source's part of a person's move out of the
// active states (ticket-3.html's move on a held ticket): EndOnMove ends the
// live claim another actor holds, telling its holder through the event it
// records. It runs inside the move's transaction.
type ClaimMoveEnder interface {
	EndOnMove(c *core.Cmd, t *Ref, to string) error
}

// ClaimReleaser is the claim source's part of handoff.write's release and
// park (A4): ReleasePart reads the caller's claim when the command loads,
// its rules refuse as claim.release's do, the command's own hand-off being
// the one under the claim, and its Apply ends the claim after the move.
type ClaimReleaser interface {
	ReleasePart(c *core.Cmd, t *Ref, park bool) (*core.Part, error)
}

var claimSource atomic.Pointer[ClaimSource]

// UseClaims registers the claim source; internal/app wires it and refuses
// to start without it (claim_hooks). A nil source removes it.
func UseClaims(s ClaimSource) {
	if s == nil {
		claimSource.Store(nil)
		return
	}
	claimSource.Store(&s)
}

// The writes the lease guards (design 4.1), as Require's write names them.
// Notes, questions, evidence, findings and waits need no claim.
const (
	WriteSummary = "summary"
	WriteFields  = "fields"
	WriteMove    = "move"
	WriteHandoff = "handoff"
)

// errNoClaims answers a lease write when no claim source is registered:
// the write is refused, never passed (ruling R33).
var errNoClaims = errors.New("ticket: no claim source is registered, so a write the lease guards cannot be judged")

// lease is stage 8 for a write on tk, whose state sp's config holds: the
// claim source's Require, first in the write's Version phase, since core
// runs no phase between authority and the version.
func lease(c *core.Cmd, tk *row, sp *space, write string) error {
	return requireRef(c, &Ref{ID: tk.ID, Key: tk.key(c.WSKey), State: tk.State, Category: sp.category(tk.State), Label: sp.Config.StateLabel(tk.State),
		WS: c.WS, Version: tk.Version, StateEnteredSeq: tk.StateEnteredSeq}, write)
}

// RequireLease is stage 8 for a write another package makes on the ticket
// ref names, as handoff.write's is: entry.append's hand-off (R211,
// B1-G42). Without a claim source the write is refused.
func RequireLease(c *core.Cmd, ref *Ref, write string) error { return requireRef(c, ref, write) }

// requireRef is lease for a ticket read as a Ref.
func requireRef(c *core.Cmd, ref *Ref, write string) error {
	src := Claims()
	if src == nil {
		return errNoClaims
	}
	return src.Require(c, ref, write)
}

// Claims returns the registered claim source, or nil when there is none.
func Claims() ClaimSource {
	p := claimSource.Load()
	if p == nil {
		return nil
	}
	return *p
}
