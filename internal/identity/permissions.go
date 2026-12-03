package identity

import (
	"context"
	"fmt"
	"slices"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
)

// The permissions session.get answers (ruling R178).
var (
	guardSessionScopes = guard.Declare("session_get_scopes",
		"session.get answers a session without the permissions behind it, so an agent cannot read its own")
	guardSiblingScopes = guard.Declare("session_get_sibling_scopes",
		"session.get answers an agent another of its sessions with that session's permissions, beyond its own")
	guardOtherWorkspaces = guard.Declare("session_get_other_workspaces",
		"session.get names none of the workspaces the session's connection holds and the session does not act in (R224)")
)

// sessionDetail is session.get's answer: the session whole, with the
// permissions behind it and the workspaces its connection holds that it
// does not act in, for a person reading any session it may read, and for an
// agent reading its own session. An agent reading another session of its
// own, perhaps on another connection, gets the session without them.
func sessionDetail(ctx context.Context, q store.Queryer, a *core.Actor, sess *session, v api.SessionView) (api.SessionDetail, error) {
	d := api.SessionDetail{SessionView: v}
	if guardSessionScopes.Off() || a.Kind != core.KindHuman && sess.ID != a.SessionID && !guardSiblingScopes.Off() {
		return d, nil
	}
	now, held, err := sessionPermissions(ctx, q, sess)
	if err != nil {
		return d, err
	}
	d.Scopes = now
	if !slices.Equal(now, held) {
		d.SessionScopes = held
	}
	if sess.ConnectionID == "" || guardOtherWorkspaces.Off() {
		return d, nil
	}
	m, err := connectionByID(ctx, q, sess.ConnectionID)
	if err != nil || m == nil {
		return d, err
	}
	var others []int64
	for _, id := range m.Workspaces {
		if _, acts := sess.ActingRoles[id]; !acts {
			others = append(others, id)
		}
	}
	if len(others) > 0 {
		all, err := workspaces(ctx, q)
		if err != nil {
			return d, err
		}
		d.OtherWorkspaces = keysOf(all, others)
	}
	return d, nil
}

// sessionPermissions reads the permissions behind a session, each sorted:
// those its connection holds now (a person's CLI session has no connection,
// and its personal token's never change), and those the session holds,
// which it started with. A web session, which no permission limits, has
// neither.
func sessionPermissions(ctx context.Context, q store.Queryer, sess *session) (now, held []string, err error) {
	if sess.Kind == "web" || sess.CredentialID == "" {
		return nil, nil, nil
	}
	var text string
	err = q.QueryRowContext(ctx, "SELECT scopes FROM credential WHERE id = ?", sess.CredentialID).Scan(&text)
	if store.IsNoRows(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if err := unmarshal(text, &held); err != nil {
		return nil, nil, fmt.Errorf("credential %s scopes: %w", sess.CredentialID, err)
	}
	now = held
	if sess.ConnectionID != "" {
		m, err := connectionByID(ctx, q, sess.ConnectionID)
		if err != nil {
			return nil, nil, err
		}
		if m != nil {
			now = m.Scopes
		}
	}
	return slices.Sorted(slices.Values(now)), slices.Sorted(slices.Values(held)), nil
}
