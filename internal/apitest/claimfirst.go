package apitest

import (
	"bytes"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// categoryActive is the workflow's active category as the API speaks it;
// apitest reads the config as config.get answers it, without importing
// workflow (the fixed import graph, TestImportGraph).
const categoryActive = "active"

// moveConfig is the part of config.get's answer moveNeedsClaim reads.
type moveConfig struct {
	Config struct {
		Workflow struct {
			States []struct {
				Name     string `json:"name"`
				Category string `json:"category"`
			} `json:"states"`
			Transitions []struct {
				From   []string `json:"from"`
				To     string   `json:"to"`
				Guards struct {
					RequiresClaim bool `json:"requires_claim"`
				} `json:"guards"`
			} `json:"transitions"`
		} `json:"workflow"`
	} `json:"config"`
}

// ClaimFirst takes the claim on ticket key for an agent's session before a
// write that needs it, as a real agent does (design 4.1): a summary,
// field or hand-off write on an active ticket (to empty), or a move (to
// the target state) leaving or entering an active state or along an edge
// that requires the claim, as the lease and requires_claim judge them. It
// reads the ticket's category with ticket.get and, for a move from a state
// that is not active, the target's category and the edge's requires_claim
// with config.get. Taking a claim the session already holds records
// nothing. A ticket in a done or closed state cannot be claimed, so its
// ticket_closed answer takes nothing. A person's client, or an agent's
// connection client, claims nothing, since the lease never binds a person
// and a connection holds no claims; a client made by WithToken from a
// session's token claims. A test of the lease itself never calls it.
func (c *Client) ClaimFirst(t testing.TB, key, to string) {
	t.Helper()
	if c.Kind != "agent" || (c.SessionID == "" && c.ConnectionID != "") {
		return
	}
	var got struct {
		Ticket struct {
			State    string `json:"state"`
			Category string `json:"category"`
		} `json:"ticket"`
	}
	c.Call("ticket.get", P{"key": key}, nil).WantSuccess(t).JSON(t, &got)
	if got.Ticket.Category != categoryActive && (to == "" || !c.moveNeedsClaim(t, key, got.Ticket.State, to)) {
		return
	}
	r := c.Call("claim.take", P{"key": key}, map[string]any{})
	if r.Status == http.StatusUnprocessableEntity && bytes.Contains(r.Body, []byte(`"code":"ticket_closed"`)) {
		return
	}
	r.WantSuccess(t)
}

// moveNeedsClaim reports whether an agent's move of ticket key from state
// to target needs the claim: the target is an active state, or the edge
// the move follows requires it.
func (c *Client) moveNeedsClaim(t testing.TB, key, state, target string) bool {
	t.Helper()
	ws := key
	if i := strings.LastIndex(key, "-"); i > 0 {
		ws = key[:i]
	}
	var got moveConfig
	c.Call("config.get", P{"ws": ws}, nil).WantSuccess(t).JSON(t, &got)
	for _, s := range got.Config.Workflow.States {
		if s.Name == target && s.Category == categoryActive {
			return true
		}
	}
	for _, e := range got.Config.Workflow.Transitions {
		if e.To == target && slices.Contains(e.From, state) {
			return e.Guards.RequiresClaim
		}
	}
	return false
}
