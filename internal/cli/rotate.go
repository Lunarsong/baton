package cli

import (
	"context"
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
// ended. The held session's token is stored beside the new one
// (sessionState.Before), so a rotation that got no answer, or was stopped,
// is finished by the next --rotate. --replace, which ends the held session
// first, would leave its claims to be revoked, so it refuses while the held
// session holds any.

var guardReplaceClaims = guard.Declare("cli_replace_claims",
	"baton session start --replace and enroll --replace refuse to end a held session that holds claims, naming --rotate")

// sender sends one request, as client.Client's Do does.
type sender func(context.Context, client.Request) (*client.Response, error)

// claimedPages lists, in each workspace the session acts in, the tickets
// whose live claim the caller's actor holds (ticket.list claimed_by=me, sent
// with do), calling each with a page's rows, and whether that is the last
// page; rows say holder "me" when the caller's session holds it.
func claimedPages(ctx context.Context, do sender, s api.SessionView, each func(rows []api.TicketRow, last bool) error) error {
	spec, _ := operations().Spec("ticket.list")
	wss := make([]string, 0, len(s.ActingRoles))
	for ws := range s.ActingRoles {
		wss = append(wss, ws)
	}
	sort.Strings(wss)
	for i, ws := range wss {
		path, err := client.FillPath(spec.Path, map[string]string{"ws": ws})
		if err != nil {
			return err
		}
		q := url.Values{"claimed_by": {"me"}, "limit": {"200"}}
		for {
			res, err := do(ctx, client.Request{Method: spec.Method, Path: path, Query: q})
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
			if err := answers(res, &page, func() bool { return page.Tickets != nil }); err != nil {
				return fmt.Errorf("listing the tickets held in %s: %w", ws, err)
			}
			if err := each(page.Tickets, page.NextCursor == "" && i == len(wss)-1); err != nil {
				return err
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
// token, for --replace's refusal, with the last answer.
func heldKeys(ctx context.Context, c *client.Client, held *sessionState) (keys []string, last *client.Response, err error) {
	do := func(ctx context.Context, req client.Request) (*client.Response, error) {
		res, err := c.Do(ctx, req)
		last = res
		return res, err
	}
	err = claimedPages(ctx, do, held.Session, func(rows []api.TicketRow, _ bool) error {
		for _, row := range rows {
			if row.Holder == api.RowHolderMe {
				keys = append(keys, row.Key)
			}
		}
		return nil
	})
	return keys, last, err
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

// replaceRefusal is --replace's refusal while the held session holds the
// claims on keys, or nil.
func replaceRefusal(d *configDir, held *sessionState, keys []string, notDone string) error {
	if len(keys) == 0 || guardReplaceClaims.Off() {
		return nil
	}
	return Exit(ExitRefused, fmt.Errorf("%s holds session %s, which holds claims on %s: --replace would end it and leave them to be revoked; pass --rotate to baton session start to resume them in the new session, or release them first (baton call claim.release); %s",
		d.path, held.Session.ID, strings.Join(keys, ", "), notDone))
}
