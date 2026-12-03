package cli_test

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/cli"
	"baton/internal/store"
	"baton/internal/testenv"
)

// madeLine is baton step ticket's line, naming the ticket it made.
var madeLine = regexp.MustCompile(`^made ([A-Z][A-Z0-9]*-[0-9]+) from `)

// TestStepTicket (R408): baton step ticket makes a ticket from an arc's
// step, named by its place among the live steps (a dropped one left out)
// or by its id, with the arc as its parent and fields.from_item the step;
// run again, it makes no second one. A place past the plan and a dropped
// step are refused here. Where the workspace's first state needs a goal
// and --goal is not given, the step's text is the goal, and the command
// says so; with --goal, that is the goal. A done step is refused by the
// server, whose fix says to reopen it first.
func TestStepTicket(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		lead := w.Lead()
		var created api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "step:arc", "type": "arc", "title": "Gift cards at checkout"}).
			WantStatus(t, http.StatusCreated).JSON(t, &created)
		arc := created.Ticket.Key
		var steps []api.ItemAck
		for _, text := range []string{"Shoppers pay with a gift card", "Balances show at checkout", "Finance sees every gift card charge"} {
			var out api.ItemAddOut
			lead.Call("item.add", apitest.P{"key": arc}, map[string]any{"text": text, "done_when": "A shopper can tell."}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			steps = append(steps, out.Item)
		}
		lead.Call("item.update", apitest.P{"key": arc, "id": steps[1].ID}, map[string]any{"expected_version": steps[1].Version,
			"state": "dropped", "reason": "Balances move to the wallet arc."}).WantStatus(t, http.StatusOK)
		n, _ := strconv.Atoi(strings.TrimPrefix(arc, apitest.PA+"-"))
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = ? WHERE workspace_id = ? AND number = ?",
			"shaping", w.WS(apitest.PA), n); err != nil {
			t.Fatal(err)
		}
		plan := w.Agent("plan-1", "box-p", "coordinator", apitest.WithBinding("off"), apitest.WithScopes("read", "write", "arcs"))
		plan.Call("claim.take", apitest.P{"key": arc}, map[string]any{}).WantSuccess(t)
		cfg := agentConfig(t, w, plan)
		fromItem := func(key string) (string, string) {
			t.Helper()
			var got api.TicketGetOut
			lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			from, _ := got.Ticket.Fields["from_item"].(string)
			return got.Ticket.Parent, from
		}
		goalOf := func(key string) string {
			t.Helper()
			var got api.SummaryGetOut
			lead.Call("summary.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			return got.Summary.Goal
		}

		// By place: the second live step is the third written.
		args := []string{"--config-dir", cfg, "--json=false", "step", "ticket", arc, "2", "--title", "Gift card charges in the finance export"}
		r := run(t, args...)
		m := madeLine.FindStringSubmatch(r.stdout)
		if r.code != 0 || m == nil || !strings.Contains(r.stdout, arc+"'s step 2 “Finance sees every gift card charge”, parent "+arc) {
			t.Fatalf("by place: exit %d: %q %s", r.code, r.stdout, r.stderr)
		}
		made := m[1]
		if parent, from := fromItem(made); parent != arc || from != steps[2].ID {
			t.Errorf("%s: parent %q, from_item %q; want %s, %s", made, parent, from, arc, steps[2].ID)
		}
		if again := run(t, args...); again.code != 0 || !strings.HasPrefix(again.stdout, "already made "+made+" from ") {
			t.Errorf("run again: exit %d: %q %s; want %s already made", again.code, again.stdout, again.stderr, made)
		}
		// Another type is a ticket of its own.
		bug := run(t, append(append([]string{}, args...), "--type", "bug")...)
		if b := madeLine.FindStringSubmatch(bug.stdout); bug.code != 0 || b == nil || b[1] == made {
			t.Errorf("run again as a bug: exit %d: %q %s; want a second ticket", bug.code, bug.stdout, bug.stderr)
		}

		// By id, as JSON: a warning is in the answer alone, not also on
		// standard error; as text it is on standard error.
		r = run(t, "--config-dir", cfg, "--json", "step", "ticket", arc, steps[0].ID, "--title", "Gift card at the till, as https://tracker.example.org/shop/issues/12 asks")
		var out api.TicketCreateOut
		if err := json.Unmarshal([]byte(r.stdout), &out); r.code != 0 || err != nil {
			t.Fatalf("by id: exit %d: %q %s", r.code, r.stdout, r.stderr)
		}
		if parent, from := fromItem(out.Ticket.Key); parent != arc || from != steps[0].ID {
			t.Errorf("by id: parent %q, from_item %q", parent, from)
		}
		if len(out.Warnings) != 1 || strings.Contains(r.stderr, "warning") {
			t.Errorf("by id, as JSON: warnings %v, stderr %q; want one in the answer and none on stderr", out.Warnings, r.stderr)
		}
		r = run(t, "--config-dir", cfg, "--json=false", "step", "ticket", arc, steps[0].ID, "--title", "Gift card at the till, as https://tracker.example.org/shop/issues/14 asks")
		if r.code != 0 || !strings.Contains(r.stderr, "warning outside_tracker (title): ") {
			t.Errorf("by id, as text: exit %d, stderr %q; want the warning", r.code, r.stderr)
		}

		// Refused here: a place past the plan, a dropped step.
		for which, want := range map[string]string{"3": "there is no step 3", steps[1].ID: "is dropped"} {
			r := run(t, "--config-dir", cfg, "--json=false", "step", "ticket", arc, which, "--title", "More gift cards")
			if r.code != cli.ExitRefused || !strings.Contains(r.stderr, want) {
				t.Errorf("step %s: exit %d: %s; want 2: %s", which, r.code, r.stderr, want)
			}
		}

		// A workspace whose first state needs a goal.
		var got struct {
			ConfigVersion int64          `json:"config_version"`
			Config        map[string]any `json:"config"`
		}
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		wf := got.Config["workflow"].(map[string]any)
		for _, s := range wf["states"].([]any) {
			if st := s.(map[string]any); st["name"] == wf["initial"] {
				st["required_fields"] = []any{"summary.goal"}
			}
		}
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": got.ConfigVersion, "config": got.Config}).
			WantStatus(t, http.StatusOK)
		args = []string{"--config-dir", cfg, "--json=false", "step", "ticket", arc, "1", "--title", "Gift card balance on the receipt"}
		r = run(t, args...)
		m = madeLine.FindStringSubmatch(r.stdout)
		if r.code != 0 || m == nil || !strings.Contains(r.stderr, "the step's text is "+m[1]+"'s goal") {
			t.Fatalf("a goal needed: exit %d: %q %s", r.code, r.stdout, r.stderr)
		}
		if g := goalOf(m[1]); g != "Shoppers pay with a gift card" {
			t.Errorf("%s's goal %q; want the step's text", m[1], g)
		}
		if again := run(t, args...); again.code != 0 || !strings.HasPrefix(again.stdout, "already made "+m[1]+" ") {
			t.Errorf("run again with the step's goal: exit %d: %q %s", again.code, again.stdout, again.stderr)
		}
		r = run(t, "--config-dir", cfg, "--json=false", "step", "ticket", arc, "1", "--title", "Gift card refunds", "--goal", "Refunds go back to the card.")
		m = madeLine.FindStringSubmatch(r.stdout)
		if r.code != 0 || m == nil || strings.Contains(r.stderr, "goal") {
			t.Fatalf("--goal: exit %d: %q %s", r.code, r.stdout, r.stderr)
		}
		if g := goalOf(m[1]); g != "Refunds go back to the card." {
			t.Errorf("%s's goal %q; want --goal's", m[1], g)
		}

		// A done step is refused by the server, its fix saying to reopen it.
		var it api.ItemGetOut
		lead.Call("item.get", apitest.P{"key": arc, "id": steps[2].ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &it)
		lead.Call("item.update", apitest.P{"key": arc, "id": steps[2].ID}, map[string]any{"expected_version": it.Item.Version, "state": "done"}).
			WantStatus(t, http.StatusOK)
		r = run(t, "--config-dir", cfg, "--json=false", "step", "ticket", arc, "2", "--title", "Gift card charges in the ledger", "--goal", "Finance sees it.")
		if r.code != cli.ExitRefused || !strings.Contains(r.stderr, "Reopen the step first") {
			t.Errorf("a done step: exit %d: %s; want 2: reopen the step first", r.code, r.stderr)
		}

		// A step at its longest, 200 characters of two bytes each, is a
		// goal the server keeps: a goal may be longer than any step.
		long := strings.Repeat("é", api.ItemTextMax)
		var add api.ItemAddOut
		lead.Call("item.add", apitest.P{"key": arc}, map[string]any{"text": long, "done_when": "A shopper can tell."}).
			WantStatus(t, http.StatusCreated).JSON(t, &add)
		r = run(t, "--config-dir", cfg, "--json=false", "step", "ticket", arc, add.Item.ID, "--title", "The longest step")
		if m = madeLine.FindStringSubmatch(r.stdout); r.code != 0 || m == nil {
			t.Fatalf("the longest step: exit %d: %q %s", r.code, r.stdout, r.stderr)
		}
		if g := goalOf(m[1]); g != long {
			t.Errorf("%s's goal has %d bytes; want the step's text, %d", m[1], len(g), len(long))
		}
	})
}
