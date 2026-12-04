package identity

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/store"
)

// The session-start digest (slice 2d plan, sections 2 and 10): session.start
// reads it once its command commits, through the hook the digest package's
// Provide registers with UseDigest, so this package never imports digest.

// DigestBudget is the session-start digest's cap in bytes (appendix C3).
const DigestBudget = 6144

// SessionRef names the session a digest is read for: the session that
// session.start started and the person or agent it acts for. The digest
// reads the session's workspaces and acting roles from its record.
type SessionRef struct {
	SessionID string
	ActorID   string
}

// DigestFunc reads the digest of session s.
type DigestFunc func(ctx context.Context, q store.Queryer, s SessionRef) (*api.Digest, error)

var digestHook atomic.Pointer[DigestFunc]

// UseDigest registers f; the digest package's Provide calls it. A nil f
// removes it.
func UseDigest(f func(ctx context.Context, q store.Queryer, s SessionRef) (*api.Digest, error)) {
	if f == nil {
		digestHook.Store(nil)
		return
	}
	d := DigestFunc(f)
	digestHook.Store(&d)
}

// DigestHook returns the registered function, or nil when there is none.
func DigestHook() DigestFunc {
	p := digestHook.Load()
	if p == nil {
		return nil
	}
	return *p
}

// SessionActor reads what a digest reads of session s from its record: the
// person or agent it acts for, with the session's acting role in each
// workspace, those workspaces, by id, and the session token's scopes, as
// the identifier reads them for a request (R234): none for a web session.
// A session that is not s's actor's is an error.
func SessionActor(ctx context.Context, q store.Queryer, s SessionRef) (*core.Actor, error) {
	sess, err := sessionByID(ctx, q, s.SessionID)
	if err != nil {
		return nil, err
	}
	if sess == nil || sess.ActorID != s.ActorID {
		return nil, fmt.Errorf("session %s is not %s's", s.SessionID, s.ActorID)
	}
	a := &core.Actor{ID: sess.ActorID, SessionID: sess.ID, ConnectionID: sess.ConnectionID, Roles: sess.ActingRoles}
	if err := q.QueryRowContext(ctx, "SELECT handle, kind FROM actor WHERE id = ?", sess.ActorID).Scan(&a.Handle, &a.Kind); err != nil {
		return nil, err
	}
	if sess.CredentialID != "" {
		var kind, scopes string
		if err := q.QueryRowContext(ctx, "SELECT kind, COALESCE(scopes, '') FROM credential WHERE id = ?", sess.CredentialID).
			Scan(&kind, &scopes); err != nil {
			return nil, fmt.Errorf("session %s credential: %w", s.SessionID, err)
		}
		if kind != "web_session" {
			a.Scopes = []string{}
			if err := unmarshal(scopes, &a.Scopes); err != nil {
				return nil, fmt.Errorf("credential %s scopes: %w", sess.CredentialID, err)
			}
			if a.Scopes == nil {
				// A stored null holds no scope, as the identifier reads it.
				a.Scopes = []string{}
			}
		}
	}
	for id := range sess.ActingRoles {
		a.Workspaces = append(a.Workspaces, id)
	}
	sortIDs(a.Workspaces)
	return a, nil
}

var errNoDigest = errors.New("no digest is registered")

// startDigest is session.start's After: once the session is committed it
// reads the session's digest. With no hook, a failed read or a digest over
// DigestBudget, the reply carries no digest and says digest_omitted, and
// the session stands; digest.get reads it again.
func startDigest(ctx context.Context, c *core.ReadCmd, _ *api.SessionStartIn, out *api.SessionStartOut) {
	f := DigestHook()
	ref := SessionRef{SessionID: out.Session.ID, ActorID: c.Actor.ID}
	var d *api.Digest
	err := errNoDigest
	if f != nil {
		err = c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			var err error
			d, err = f(ctx, q, ref)
			return err
		})
	}
	if err == nil && d != nil {
		if b, merr := canon.Marshal(d); merr == nil && len(b) <= DigestBudget {
			out.Digest, out.DigestOmitted = d, false
			return
		}
	}
	out.Digest, out.DigestOmitted = nil, true
}
