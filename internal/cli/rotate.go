package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"baton/internal/api"
	"baton/internal/client"
	"baton/internal/guard"
)

// A session that holds claims is rotated in A3's order (docs/phase-1,
// appendix A3; slice 1 plan, "Left out on purpose", slice 3): start the new
// session, resume the held session's own claims with resume: true
// takeovers, then end the held session, holding both tokens until it has
// ended. --replace, which ends the held session first, would leave its
// claims to be revoked, so it refuses while the held session holds any.

var guardReplaceClaims = guard.Declare("cli_replace_claims",
	"baton session start --replace and enroll --replace refuse to end a held session that holds claims, naming --rotate")

// rotateReason is the reason each takeover and the held session's end record.
const rotateReason = "rotated by baton session start --rotate"

// heldClaim is a live claim of the held session, as its ticket's snapshot
// reads it: the claim read that the takeover names.
type heldClaim struct {
	Key     string
	ID      string
	Version int64
}

// claimedPages lists, in each workspace the session acts in, the tickets
// whose live claim c's actor holds (ticket.list claimed_by=me), calling
// each with the row; rows say holder "me" when c's session holds it.
func claimedPages(ctx context.Context, c *client.Client, s api.SessionView, each func(ws string, row api.TicketRow) error) error {
	spec, _ := operations().Spec("ticket.list")
	wss := make([]string, 0, len(s.ActingRoles))
	for ws := range s.ActingRoles {
		wss = append(wss, ws)
	}
	sort.Strings(wss)
	for _, ws := range wss {
		path, err := client.FillPath(spec.Path, map[string]string{"ws": ws})
		if err != nil {
			return err
		}
		q := url.Values{"claimed_by": {"me"}, "limit": {"200"}}
		for {
			res, err := c.Do(ctx, client.Request{Method: spec.Method, Path: path, Query: q})
			if err == nil && isGone(res, ws) {
				break // a claim left there is out of its reach, and lapses
			}
			if err == nil {
				err = res.Err()
			}
			if err != nil {
				return fmt.Errorf("listing the tickets held in %s: %w", ws, err)
			}
			var page api.TicketListOut
			if err := json.Unmarshal(res.Body, &page); err != nil {
				return fmt.Errorf("listing the tickets held in %s: %w", ws, err)
			}
			for _, row := range page.Tickets {
				if err := each(ws, row); err != nil {
					return err
				}
			}
			if page.NextCursor == "" {
				break
			}
			q.Set("cursor", page.NextCursor)
		}
	}
	return nil
}

// isGone reports whether res refuses workspace ws as archived, or no longer
// the caller's.
func isGone(res *client.Response, ws string) bool {
	p := res.Problem
	return p != nil && goneKey(p.Code, p.Detail, p.Extra["workspace"]) == ws
}

// heldKeys lists the tickets held's own session holds, read under its own
// token, for --replace's refusal.
func heldKeys(ctx context.Context, c *client.Client, held *sessionState) ([]string, error) {
	var keys []string
	err := claimedPages(ctx, c, held.Session, func(_ string, row api.TicketRow) error {
		if row.Holder == api.RowHolderMe {
			keys = append(keys, row.Key)
		}
		return nil
	})
	return keys, err
}

// claimsOf lists the live claims of session old, read with c, a session of
// the same actor: its actor's tickets in each workspace old acts in, each
// kept where its snapshot's live claim is old's.
func claimsOf(ctx context.Context, c *client.Client, old api.SessionView) ([]heldClaim, error) {
	var out []heldClaim
	err := claimedPages(ctx, c, old, func(_ string, row api.TicketRow) error {
		res, err := c.Call(ctx, "snapshot.get", map[string]string{"key": row.Key}, nil)
		if err == nil {
			err = res.Err()
		}
		if err != nil {
			return fmt.Errorf("reading %s's claim: %w", row.Key, err)
		}
		var snap struct {
			Claim api.SnapshotClaim `json:"claim"`
		}
		if err := json.Unmarshal(res.Body, &snap); err != nil {
			return fmt.Errorf("reading %s's claim: %w", row.Key, err)
		}
		if a := snap.Claim.Active; a != nil && a.Session == old.ID {
			out = append(out, heldClaim{Key: row.Key, ID: a.ID, Version: a.Version})
		}
		return nil
	})
	return out, err
}

// resumeClaims takes over each claim of the held session in the session c
// acts for, with resume: true; it returns the keys resumed, and each key
// not resumed with why.
func resumeClaims(ctx context.Context, c *client.Client, newID string, claims []heldClaim) (resumed, failed []string) {
	for _, h := range claims {
		res, err := c.Call(ctx, "claim.takeover", map[string]string{"key": h.Key}, api.ClaimTakeoverBody{
			IdempotencyKey: "rotate:" + newID + ":" + h.Key, ExpectedClaimID: h.ID, ExpectedClaimVersion: h.Version,
			Reason: rotateReason, Resume: true})
		if err == nil {
			err = res.Err()
		}
		if err != nil {
			failed = append(failed, fmt.Sprintf("%s (%v)", h.Key, err))
			continue
		}
		resumed = append(resumed, h.Key)
	}
	return resumed, failed
}

// rotateHeld is --rotate's half before the new session starts: the held
// session, or nil when the directory holds none (a plain start), refused
// unless it is an agent run on this host's connection to srv, since only
// its own connection resumes its claims.
func rotateHeld(ctx context.Context, g *Globals, d *configDir, srv string, acting map[string]string) (*sessionState, error) {
	held, _, err := d.session()
	if err != nil {
		return nil, fmt.Errorf("%w (an admin or its human can revoke a session it held that may still be live); no session was started", err)
	}
	if held == nil {
		return nil, nil
	}
	if held.Credential != credConnection || held.Server != srv {
		return nil, Exit(ExitRefused, fmt.Errorf("%s holds session %s, which is not an agent run on this host's connection to %s, so its claims cannot be resumed: end it with baton session end, or pass --replace; no session was started",
			d.path, held.Session.ID, srv))
	}
	// A takeover acts in the new session's role there, so every workspace
	// the held session acts in needs one, checked before anything starts; one
	// that is gone since has no claim it could resume, as no session of its
	// can act there.
	old, err := newClient(g, d.path, client.Options{Server: held.Server, CAFile: held.CAFile, Name: clientName(), Token: held.SessionToken})
	if err != nil {
		return nil, err
	}
	rctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	var missing []string
	for ws := range held.Session.ActingRoles {
		if acting[ws] != "" {
			continue
		}
		if res, err := old.Call(rctx, "ticket.list", map[string]string{"ws": ws}, nil); err != nil || !isGone(res, ws) {
			missing = append(missing, ws)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, fmt.Errorf("--rotate resumes the claims session %s may hold in %s: pass a --role for each; no session was started",
			held.Session.ID, strings.Join(missing, ", "))
	}
	return held, nil
}

// rotateTo is --rotate's half after the new session started with c and was
// stored: it resumes the held session's claims, then ends the held session
// with its own token whatever the takeovers answered, so that no token is
// left live unrecorded; a claim not resumed is then revoked with it. ended
// is the held session's id once it ended; endErr says why it did not.
func rotateTo(ctx context.Context, g *Globals, d *configDir, c *client.Client, newID string, held *sessionState) (resumed, failed []string, ended string, endErr error) {
	rctx, cancel := context.WithTimeout(ctx, 2*requestTimeout)
	defer cancel()
	claims, err := claimsOf(rctx, c, held.Session)
	if err != nil {
		failed = append(failed, "reading the held session's claims: "+err.Error())
	} else {
		resumed, failed = resumeClaims(rctx, c, newID, claims)
	}
	old, err := newClient(g, d.path, client.Options{Server: held.Server, CAFile: held.CAFile, Name: clientName(), Token: held.SessionToken})
	if err != nil {
		return resumed, failed, "", err
	}
	ectx, ecancel := context.WithTimeout(ctx, requestTimeout)
	defer ecancel()
	_, res, err := old.EndSession(ectx, held.Session.ID, api.SessionEndBody{Reason: rotateReason})
	switch {
	case res == nil:
		return resumed, failed, "", err
	case res.OK() && err == nil, sessionEnded(res):
		return resumed, failed, held.Session.ID, nil
	case err == nil:
		err = res.Err()
	}
	return resumed, failed, "", err
}

// rotation is what --rotate did, as session start prints it: the claims
// resumed, those not resumed with why, and the held session if it could
// not be ended.
type rotation struct {
	Resumed    []string `json:"resumed,omitempty"`
	NotResumed []string `json:"not_resumed,omitempty"`
	NotEnded   string   `json:"not_ended,omitempty"`
}

// rotationErr fails a rotation that left a claim not resumed or the held
// session not ended, after the new session is stored and printed.
func rotationErr(r *rotation, endErr error) error {
	if r == nil {
		return nil
	}
	var parts []string
	if len(r.NotResumed) > 0 {
		parts = append(parts, "these claims were not resumed: "+strings.Join(r.NotResumed, "; "))
	}
	if r.NotEnded != "" {
		parts = append(parts, fmt.Sprintf("session %s, held before, was not ended (%v): have its human or an admin revoke it", r.NotEnded, endErr))
	}
	if len(parts) == 0 {
		return nil
	}
	return Exit(ExitFailure, fmt.Errorf("the new session is started and stored, but %s", strings.Join(parts, "; ")))
}

// replaceRefusal is --replace's refusal while the held session holds the
// claims on keys, or nil.
func replaceRefusal(d *configDir, held *sessionState, keys []string, notDone string) error {
	if len(keys) == 0 || guardReplaceClaims.Off() {
		return nil
	}
	return Exit(ExitRefused, fmt.Errorf("%s holds session %s, which holds claims on %s: --replace would end it and leave them to be revoked; pass --rotate to baton session start to resume them in the new session, or release them first (baton call claim.release); %s",
		d.path, held.Session.ID, strings.Join(keys, ", "), notDone))
}
