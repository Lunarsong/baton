package apitest

import (
	"testing"

	"baton/internal/api"
)

// SecondSession starts another session on c's connection beside c's own,
// which stays live (R305), acting with role in workspace PA, and returns its
// client: an agent's second session, as a review lane runs one.
func (c *Client) SecondSession(t testing.TB, role string) *Client {
	t.Helper()
	var out api.SessionStartOut
	c.Connection().Call("session.start", nil, map[string]any{"acting_roles": map[string]string{PA: role},
		"install_id": c.InstallID, "host_label": c.HostLabel, "client_version": "1.0.0"}).WantSuccess(t).JSON(t, &out)
	cp := *c.WithToken(out.SessionToken)
	cp.SessionID, cp.ConnectionID, cp.InstallID, cp.HostLabel, cp.connection = out.Session.ID, c.ConnectionID, c.InstallID, c.HostLabel, c.connection
	return &cp
}
