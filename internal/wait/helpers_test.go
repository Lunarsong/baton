package wait_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/canon"
	"baton/internal/store"
)

type body = map[string]any

// world is an API world with an implementer and a reviewer agent and a
// member, and helpers for tickets and waits.
type world struct {
	*apitest.World
	t               *testing.T
	lead, impl, rev *apitest.Client
	pat             *apitest.Client
	keys            int
}

func newWorld(t *testing.T, engine store.Engine) *world {
	t.Helper()
	w := apitest.New(t, engine)
	return &world{World: w, t: t, lead: w.Lead(), impl: w.Agent("impl-1", "box-a", "implementer"),
		rev: w.Agent("rev-1", "box-b", "reviewer"), pat: w.Human("pat", apitest.Member, apitest.PA)}
}

func (w *world) key(what string) string {
	w.keys++
	return fmt.Sprintf("test:%s:%d", what, w.keys)
}

// ticket creates a ticket in PA as c, with a goal, and returns its key.
func (w *world) ticket(c *apitest.Client, extra body) string {
	w.t.Helper()
	b := body{"idempotency_key": w.key("create"), "title": apitest.NextTitle(w.t),
		"summary": body{"goal": "Order totals follow the decided rule."}}
	for k, v := range extra {
		b[k] = v
	}
	var out api.TicketCreateOut
	c.Call("ticket.create", apitest.P{"ws": apitest.PA}, b).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Ticket.Key
}

// version reads a ticket's version and summary version.
func (w *world) version(key string) (int64, int64) {
	w.t.Helper()
	var out api.TicketGetOut
	w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	var s api.SummaryGetOut
	w.lead.Call("summary.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &s)
	return out.Ticket.Version, s.Summary.Version
}

// try sends a move as c at the ticket's current version, with what entering
// the Basic state needs.
func (w *world) try(c *apitest.Client, key, to string, extra body) *apitest.Response {
	w.t.Helper()
	c.ClaimFirst(w.t, key, to)
	c.ReviewFirst(w.t, w.lead, key, to)
	v, sv := w.version(key)
	b := body{"expected_version": v, "to": to}
	switch to {
	case "in-review":
		b["fields"] = body{"head_revision": "a1b2c3d", "verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "run 12"}}}
		if c.Kind == "agent" {
			w.keys++
			b["summary"] = body{"expected_version": sv, "status": fmt.Sprintf("Ready for review (%d).", w.keys)}
		}
	case "done":
		b["fields"] = body{"merged_revision": "d4e5f6a7"}
	case "wont-fix":
		b["fields"] = body{"wont_fix_reason": "Duplicate of an earlier ticket"}
	case "ready":
		if extra == nil || extra["reason"] == nil {
			b["reason"] = "Reopened for more work"
		}
	}
	for k, v := range extra {
		b[k] = v
	}
	return c.Call("ticket.transition", apitest.P{"key": key}, b)
}

// move makes a move as c, which must succeed.
func (w *world) move(c *apitest.Client, key, to string, extra body) api.TicketTransitionOut {
	w.t.Helper()
	var out api.TicketTransitionOut
	w.try(c, key, to, extra).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out
}

var basicPath = []string{"backlog", "ready", "in-progress", "in-review", "awaiting-approval", "approved", "done"}

// walk moves a ticket along the Basic forward path to state, impl-1 making
// the moves and lead the human-only ones.
func (w *world) walk(key, state string) {
	w.t.Helper()
	var out api.TicketGetOut
	w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	i, j := -1, -1
	for n, s := range basicPath {
		if s == out.Ticket.State {
			i = n
		}
		if s == state {
			j = n
		}
	}
	if i < 0 || j < i {
		w.t.Fatalf("walk %s from %s to %s", key, out.Ticket.State, state)
	}
	for _, to := range basicPath[i+1 : j+1] {
		mover := w.impl
		if to == "approved" {
			mover = w.lead
		}
		w.move(mover, key, to, nil)
	}
}

// addWait adds a wait to a ticket as c.
func (w *world) addWait(c *apitest.Client, key string, b body) *apitest.Response {
	w.t.Helper()
	if _, ok := b["idempotency_key"]; !ok {
		b["idempotency_key"] = w.key("wait")
	}
	return c.Call("wait.add", apitest.P{"key": key}, b)
}

// added adds a wait, which must succeed, and returns its acknowledgement.
func (w *world) added(c *apitest.Client, key string, b body) api.WaitAddOut {
	w.t.Helper()
	var out api.WaitAddOut
	w.addWait(c, key, b).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out
}

// waits lists a ticket's waits in state as lead.
func (w *world) waits(key, state string) []api.WaitRow {
	w.t.Helper()
	var out api.WaitListOut
	w.lead.CallQuery("wait.list", apitest.P{"key": key}, url.Values{"state": {state}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.Waits
}

// getWait reads one wait whole as lead.
func (w *world) getWait(key, id string) api.WaitView {
	w.t.Helper()
	var out api.WaitGetOut
	w.lead.Call("wait.get", apitest.P{"key": key, "id": id}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.Wait
}

// setConfig edits a workspace's config in place, as an admin's change
// would leave it.
func (w *world) setConfig(ws string, edit func(cfg map[string]any)) {
	w.t.Helper()
	ctx := context.Background()
	var raw string
	if err := w.Store().R.QueryRowContext(ctx, "SELECT config FROM workspace WHERE key = ?", ws).Scan(&raw); err != nil {
		w.t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		w.t.Fatal(err)
	}
	edit(cfg)
	b, err := canon.Marshal(cfg)
	if err != nil {
		w.t.Fatal(err)
	}
	if _, err := w.Store().W.ExecContext(ctx, "UPDATE workspace SET config = ?, config_version = config_version + 1 WHERE key = ?", string(b), ws); err != nil {
		w.t.Fatal(err)
	}
}

// edgeOf returns the config's transition into to from from.
func edgeOf(t testing.TB, cfg map[string]any, from, to string) map[string]any {
	t.Helper()
	for _, x := range cfg["workflow"].(map[string]any)["transitions"].([]any) {
		e := x.(map[string]any)
		if e["to"] != to {
			continue
		}
		for _, f := range e["from"].([]any) {
			if f == from {
				return e
			}
		}
	}
	t.Fatalf("no edge %s → %s", from, to)
	return nil
}

// count runs a counting query against the world's store.
func (w *world) count(query string, args ...any) int64 {
	w.t.Helper()
	var n int64
	if err := w.Store().R.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

// head is a workspace's last event's sequence number.
func (w *world) head(ws string) int64 {
	return w.count("SELECT event_seq FROM workspace WHERE key = ?", ws)
}

// question appends a question to a ticket as c, addressed to addressee
// ("" for none), and returns its entry id.
func (w *world) question(c *apitest.Client, key, addressee string) string {
	w.t.Helper()
	b := body{"idempotency_key": w.key("question"), "type": "question", "body": "Which total is right?"}
	if addressee != "" {
		b["fields"] = body{"addressee": addressee}
	}
	var out api.EntryAppendOut
	c.Call("entry.append", apitest.P{"key": key}, b).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Entry.ID
}

// owedWaits reads owed.list for party, by it, as c, all pages, and returns
// each wait a row stands for with the row's section.
func (w *world) owedWaits(c *apitest.Client, party string) map[string]string {
	w.t.Helper()
	out := map[string]string{}
	q := url.Values{"dir": {"by"}, "party": {party}, "limit": {"200"}}
	for {
		var page api.OwedListOut
		c.CallQuery("owed.list", nil, q, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &page)
		for _, r := range page.Rows {
			for _, id := range r.Waits {
				out[id] = r.Section
			}
		}
		if page.NextCursor == "" {
			return out
		}
		q.Set("cursor", page.NextCursor)
	}
}

// boardOwed reads PA's board as c: what c owes on each card, with " on "
// and lean_on's decision when the card names one, and each column's
// for_you.
func (w *world) boardOwed(c *apitest.Client) (cards map[string]string, forYou map[string]int) {
	w.t.Helper()
	var out api.BoardGetOut
	c.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	cards, forYou = map[string]string{}, map[string]int{}
	for _, col := range out.Columns {
		n := 0
		for _, k := range col.Cards {
			if k.OwedByMe != "" {
				cards[k.Key] = k.OwedByMe
				if k.LeanOn != "" {
					cards[k.Key] += " on " + k.LeanOn
				}
				n++
			}
		}
		if n != col.ForYou {
			w.t.Errorf("board.get as %s: %s has %d cards owed and for_you %d", c.Handle, col.State, n, col.ForYou)
		}
		forYou[col.State] = col.ForYou
	}
	return cards, forYou
}
