package ticket_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"unicode"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// script is the text a golden-size world fills its names and titles with
// (appendix C2): Latin, a three-byte script, and characters JSON escapes.
type script struct{ name, fill string }

var scripts = []script{
	{"latin", "x"},
	{"three-byte", "漢"},
	{"escaped", "\"\\<&\x01"},
}

// text returns n characters: tag, then the script's fill.
func (s script) text(tag string, n int) string {
	r, f := []rune(tag), []rune(s.fill)
	for i := 0; len(r) < n; i++ {
		r = append(r, f[i%len(f)])
	}
	return string(r[:n])
}

// own returns text like s.text(tag, n), of the same length in bytes, each
// letter the next code point (x gives y, 漢 gives 潣): words of its own,
// so the find check sees another ticket, not a duplicate of the world's.
func (s script) own(tag string, n int) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			return r + 1
		}
		return r
	}, s.text(tag, n))
}

// handle is a 40-character handle (handles are Latin by their pattern).
func handle(tag string) string { return tag + strings.Repeat("x", 40-len(tag)) }

// roleLabels returns n 40-character role labels (Latin by their pattern).
func roleLabels(tag string, n int) []any {
	var out []any
	for i := 0; i < n; i++ {
		out = append(out, handle(fmt.Sprintf("%s%02d", tag, i)))
	}
	return out
}

// sizes is a world at the write limits: PA's config has 40-character names
// in the script, an initial state with 13 targets each needing 3 fields,
// and an edge with every guard slice 2a's ledger still passes as pending
// (the claim, the review, the approval wait and the claim WIP limits of an
// active state); ten members with 40-character handles; an agent whose
// handle, host label and role are 40 characters; and 20 tickets with
// 200-character titles, 20 labels and 10 assignees.
type sizes struct {
	*world
	s     script
	agent *apitest.Client
	// proposer is an agent like agent whose connection holds propose.
	proposer *apitest.Client
	initial  string
	pending  string   // the state whose edge has every pending guard
	targets  []string // the initial state's other targets
	needs    map[string][]string
	fields   []string // every field the config defines
	labels   []any
	members  []any
	keys     []string
}

func newSizes(t *testing.T, engine store.Engine, s script) *sizes {
	t.Helper()
	z := &sizes{world: newWorld(t, engine), s: s, needs: map[string][]string{}}
	z.initial, z.pending = s.text("a", 40), s.text("b", 40)
	states := []any{
		map[string]any{"name": z.initial, "category": "backlog"},
	}
	states = append(states, map[string]any{"name": z.pending, "category": "active", "awaits_human": true})
	fields := map[string]any{}
	transitions := []any{
		map[string]any{"from": []any{z.initial}, "to": z.pending, "guards": map[string]any{"requires_claim": true,
			"review_by_other": true}},
		map[string]any{"from": []any{z.pending}, "to": z.initial, "guards": map[string]any{"no_open_waits": []any{"decision"}}},
	}
	for i := 0; i < 12; i++ {
		to := s.text(fmt.Sprintf("c%02d", i), 40)
		z.targets = append(z.targets, to)
		var req []any
		for j := 0; j < 3; j++ {
			f := s.text(fmt.Sprintf("f%02d%d", i, j), 40)
			fields[f] = map[string]any{"type": "text"}
			req = append(req, f)
			z.needs[to] = append(z.needs[to], f)
		}
		states = append(states, map[string]any{"name": to, "category": "review", "required_fields": req})
		guards := map[string]any{}
		if i == 10 {
			// As many roles as an edge allows (finding budgets-02).
			guards["allowed_roles"] = roleLabels("allowed", workflow.MaxAllowedRoles)
		}
		if i == 11 {
			guards["human_only"] = true
			guards["allowed_roles"] = roleLabels("allowed", workflow.MaxAllowedRoles)
		}
		transitions = append(transitions, map[string]any{"from": []any{z.initial}, "to": to, "guards": guards})
	}
	// A person approves out of the state that awaits one (approval_no_exit).
	transitions = append(transitions, map[string]any{"from": []any{z.pending}, "to": z.targets[0], "guards": map[string]any{"human_only": true}})
	for i := 0; i < 14; i++ {
		fields[s.text(fmt.Sprintf("e%02d", i), 40)] = map[string]any{"type": "text"}
	}
	for f := range fields {
		z.fields = append(z.fields, f)
	}
	for i := 0; i < 20; i++ {
		z.labels = append(z.labels, s.text(fmt.Sprintf("l%02d", i), 40))
	}
	// Stored past config.change, which takes no new name with a control
	// character: a config that has one keeps it, and the budgets hold for it.
	z.StoreConfig(apitest.PA, func(cfg map[string]any) {
		for k := range cfg {
			delete(cfg, k)
		}
		cfg["workflow"] = map[string]any{"initial": z.initial, "states": states, "transitions": transitions}
		cfg["fields"] = fields
		cfg["types"] = []any{s.text("t", 40)}
		cfg["priorities"] = []any{s.text("p", 40)}
		cfg["labels"] = z.labels
		cfg["human_only_fields"] = []any{}
		cfg["columns"] = map[string]any{z.pending: map[string]any{"wip": 6}}
		cfg["severities"] = []any{"blocker", "major", "minor", "nit"}
		var c workflow.Config
		if raw, err := json.Marshal(cfg); err != nil || json.Unmarshal(raw, &c) != nil || len(workflow.Validate(c)) > 0 {
			t.Fatalf("the stored config is not valid: %v, %+v", err, workflow.Validate(c))
		}
	})
	for i := 0; i < 10; i++ {
		h := handle(fmt.Sprintf("h%02d", i))
		z.Human(h, apitest.Member, apitest.PA)
		z.members = append(z.members, h)
	}
	z.agent = z.Agent(handle("agent"), strings.Repeat("H", 40), strings.Repeat("r", 40))
	z.proposer = z.Agent(handle("proposer"), strings.Repeat("H", 40), strings.Repeat("r", 40), apitest.WithScopes("read", "write", "propose"))
	for i := 0; i < 20; i++ {
		z.keys = append(z.keys, z.create(z.agent, apitest.PA, body{"title": s.text(fmt.Sprintf("T%02d ", i), 200), "type": s.text("t", 40),
			"priority": s.text("p", 40), "labels": z.labels, "assignees": z.members}))
	}
	return z
}

// rawList splits a JSON array member of a response into its entries.
func rawList(t *testing.T, raw json.RawMessage) []json.RawMessage {
	t.Helper()
	var out []json.RawMessage
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func rawMembers(t *testing.T, b []byte) map[string]json.RawMessage {
	t.Helper()
	var out map[string]json.RawMessage
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	return out
}

// wantRefusalFits fails the test unless the refusal, less its current
// member, is within the budget.
func wantRefusalFits(t *testing.T, what string, r *apitest.Response, status int, code string) *problem.Problem {
	t.Helper()
	p := r.WantProblem(t, status, code)
	m := rawMembers(t, r.Body)
	n := len(r.Body)
	if cur, ok := m["current"]; ok {
		n -= len(cur)
	}
	t.Logf("%s: a %s refusal of %d bytes without current", what, code, n)
	if n > ticket.RefusalBudget {
		t.Errorf("%s: a %s refusal of %d bytes; the budget is %d", what, code, n, ticket.RefusalBudget)
	}
	return p
}

// TestGoldenSizes: at every write limit, in Latin, a three-byte script and
// text JSON escapes, a list row is at most 360 bytes and a page of 20 at
// most 8 KB (guard row_fit); a board card is within its budget (row_fit); a
// write acknowledgement is at most 200 bytes (ack_fit); and a refusal is at
// most 1.5 KB without its current member (refusal_fit).
func TestGoldenSizes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		t.Run("rows", func(t *testing.T) {
			for _, s := range scripts {
				z := newSizes(t, engine, s)
				r := z.agent.Call("ticket.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
				if len(r.Body) > ticket.PageBudget {
					t.Errorf("%s: a page of 20 rows is %d bytes; the budget is %d", s.name, len(r.Body), ticket.PageBudget)
				}
				rows := rawList(t, rawMembers(t, r.Body)["tickets"])
				if len(rows) != 20 {
					t.Fatalf("%s: %d rows; want 20", s.name, len(rows))
				}
				for i, row := range rows {
					if len(row) > ticket.RowBudget {
						t.Errorf("%s: row %d is %d bytes; the budget is %d: %s", s.name, i, len(row), ticket.RowBudget, row)
					}
					m := rawMembers(t, row)
					if string(m["truncated"]) != "true" || string(m["key"]) != fmt.Sprintf("%q", z.keys[i]) {
						t.Errorf("%s: row %d is not marked truncated, or its key was cut: %s", s.name, i, row)
					}
				}
			}
		})
		t.Run("pages", func(t *testing.T) {
			// Thirty rows of about 360 bytes pass a page's 8 KB: a page of up
			// to 200 rows stops at the budget, and its cursor carries on, so
			// paging lists every ticket once, in key order (guard page_bytes;
			// slice 1 ruling R14).
			s := scripts[1]
			z := newSizes(t, engine, s)
			for i := 20; i < 30; i++ {
				z.keys = append(z.keys, z.create(z.agent, apitest.PA, body{"title": s.text(fmt.Sprintf("T%02d ", i), 200), "type": s.text("t", 40),
					"priority": s.text("p", 40), "labels": z.labels, "assignees": z.members}))
			}
			var got []string
			cursor := ""
			for page := 0; ; page++ {
				params := apitest.P{"ws": apitest.PA, "limit": "200"}
				if cursor != "" {
					params["cursor"] = cursor
				}
				r := z.agent.Call("ticket.list", params, nil).WantStatus(t, http.StatusOK)
				if len(r.Body) > ticket.PageBudget {
					t.Fatalf("page %d is %d bytes; the budget is %d", page, len(r.Body), ticket.PageBudget)
				}
				var out api.TicketListOut
				r.JSON(t, &out)
				if page == 0 && (out.NextCursor == "" || len(out.Tickets) >= 30 || out.Total != 30) {
					t.Fatalf("the first page holds %d of %d rows with cursor %q: it should stop at the byte budget", len(out.Tickets), out.Total, out.NextCursor)
				}
				for _, row := range out.Tickets {
					got = append(got, row.Key)
				}
				if cursor = out.NextCursor; cursor == "" {
					break
				}
			}
			if strings.Join(got, " ") != strings.Join(z.keys, " ") {
				t.Fatalf("paging listed %v; want %v", got, z.keys)
			}
		})
		t.Run("cards", func(t *testing.T) {
			for _, s := range scripts {
				z := newSizes(t, engine, s)
				r := z.agent.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
				cols := rawList(t, rawMembers(t, r.Body)["columns"])
				cards := rawList(t, rawMembers(t, cols[0])["cards"])
				if len(cards) != 20 {
					t.Fatalf("%s: %d cards; want 20", s.name, len(cards))
				}
				for i, c := range cards {
					if len(c) > ticket.CardBudget {
						t.Errorf("%s: card %d is %d bytes; the budget is %d: %s", s.name, i, len(c), ticket.CardBudget, c)
					}
				}
			}
		})
		t.Run("acks", func(t *testing.T) {
			for _, s := range scripts {
				z := newSizes(t, engine, s)
				key := z.keys[19]
				// The new ticket's title has words of its own, at the bytes
				// of the world's titles, so the find check passes it.
				title := s.own("N", 200)
				if len(title) != len(s.text("N", 200)) {
					t.Fatalf("%s: the new title is %d bytes; want %d", s.name, len(title), len(s.text("N", 200)))
				}
				acks := map[string]*apitest.Response{
					"ticket.create": z.agent.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": strings.Repeat("k", 128),
						"title": title, "labels": z.labels, "assignees": z.members}),
					"ticket.update": z.update(z.agent, key, body{"idempotency_key": strings.Repeat("u", 128), "title": s.text("U", 200)}),
					"ticket.transition": z.try(z.agent, key, z.pending, body{"idempotency_key": strings.Repeat("m", 128),
						"reason": s.text("R", 200)}),
				}
				for op, r := range acks {
					if r.Status/100 != 2 {
						t.Fatalf("%s: %s: %d %s", s.name, op, r.Status, r.Body)
					}
					if len(r.Body) > ticket.AckBudget {
						t.Errorf("%s: the %s acknowledgement is %d bytes; the budget is %d: %s", s.name, op, len(r.Body), ticket.AckBudget, r.Body)
					}
				}
				// The ledger is empty, so the event records no pending
				// guard; it names the review review_by_other passed on.
				e := z.lastEvent(key)
				if n := len(e.Payload["pending_guards"].([]any)); n != 0 || e.Payload["review"] == nil {
					t.Errorf("%s: the event records %d pending guards and review %v; want none, and the review", s.name, n, e.Payload["review"])
				}
			}
		})
		t.Run("refusals", func(t *testing.T) {
			for _, s := range scripts {
				z := newSizes(t, engine, s)
				big := map[string]any{}
				for _, f := range z.fields {
					big[f] = s.text("V", workflow.DefaultTextMax)
				}

				// Every reference wrong at once.
				var labels, assignees []any
				for i := 0; i < 20; i++ {
					labels = append(labels, s.text(fmt.Sprintf("z%02d", i), 40))
				}
				for i := 0; i < 10; i++ {
					assignees = append(assignees, handle(fmt.Sprintf("n%02d", i)))
				}
				undefined := map[string]any{}
				for i := 0; i < 50; i++ {
					undefined[s.text(fmt.Sprintf("u%02d", i), 40)] = "x"
				}
				p := wantRefusalFits(t, s.name+" create", z.agent.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{
					"idempotency_key": "PA:size:refused", "title": s.text("N", 200), "type": s.text("q", 40), "priority": s.text("o", 40),
					"labels": labels, "assignees": assignees, "fields": undefined}), http.StatusUnprocessableEntity, problem.CodeInvalidReference)
				if p.Extra["omitted"] == nil {
					t.Errorf("%s: the create's refusal does not count the violations it left out", s.name)
				}

				key := z.keys[0]
				// A missing edge, with 13 targets to list.
				wantRefusalFits(t, s.name+" transition_not_allowed", z.try(z.agent, key, s.text("nowhere", 40), nil),
					http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)

				// Missing fields, beside 47 others sent at their limit.
				target := z.targets[0]
				sent := map[string]any{}
				for f, v := range big {
					if !contains(z.needs[target], f) {
						sent[f] = v
					}
				}
				p = wantRefusalFits(t, s.name+" missing fields", z.try(z.agent, key, target, body{"fields": sent, "reason": s.text("R", 200)}),
					http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
				if p.FixCall == nil || p.FixCall.Body == nil || len(p.FixCall.Body.(map[string]any)["fields"].(map[string]any)) != 3 {
					t.Errorf("%s: the fix_call does not carry the 3 missing fields: %s", s.name, jsonOf(t, p.FixCall))
				}

				// A human-only edge.
				wantRefusalFits(t, s.name+" human_only", z.try(z.agent, key, z.targets[11], nil), http.StatusForbidden, problem.CodeHumanOnly)

				// An edge allowed to 20 roles, which neither the agent nor a
				// human holding 20 other labels holds, while five humans
				// hold one of them for who_can; all are 40 characters
				// (finding budgets-02).
				var held []string
				for _, r := range roleLabels("held", 20) {
					held = append(held, r.(string))
				}
				allowed := roleLabels("allowed", workflow.MaxAllowedRoles)
				for i := 0; i < 5; i++ {
					z.HumanWithRoles(handle(fmt.Sprintf("holder%d", i)), apitest.Member, []string{allowed[i].(string)}, apitest.PA)
				}
				human := z.HumanWithRoles(handle("roles"), apitest.Member, held, apitest.PA)
				for _, c := range []*apitest.Client{z.agent, human} {
					p := wantRefusalFits(t, s.name+" role_not_held by "+c.Kind, z.try(c, key, z.targets[10], nil), http.StatusForbidden, problem.CodeRoleNotHeld)
					if p.WhoCan == nil || len(p.WhoCan.Actors) != 5 {
						t.Errorf("%s: role_not_held by %s names who_can %+v; want the five holders", s.name, c.Kind, p.WhoCan)
					}
					if c == human && (!strings.Contains(p.Detail, " more") || !strings.Contains(p.Fix, "config.get (GET /v1/workspaces/PA/config)") ||
						!strings.Contains(p.Fix, "member.get (GET /v1/workspaces/PA/members/"+human.Handle+")")) {
						t.Errorf("%s: role_not_held by a human cuts its lists without counting them or naming where they are whole: %q; %q", s.name, p.Detail, p.Fix)
					}
				}
				// The human-only edge allowed to the same 20 roles, which the
				// agents try. Its fix says how the agent without propose gets
				// it, and hands the one with it the move's proposal (R244,
				// BAT-155); each fits.
				p = wantRefusalFits(t, s.name+" human_only with roles", z.try(z.agent, key, z.targets[11], nil), http.StatusForbidden, problem.CodeHumanOnly)
				if !strings.Contains(p.Fix, "proposal.create, which needs the propose scope") || p.FixCall != nil {
					t.Errorf("%s: human_only for an agent without propose says nothing of the scope: %q, %+v", s.name, p.Fix, p.FixCall)
				}
				p = wantRefusalFits(t, s.name+" human_only with roles, proposed", z.try(z.proposer, key, z.targets[11], nil), http.StatusForbidden, problem.CodeHumanOnly)
				if !strings.Contains(p.Fix, "fix_call (proposal.create)") || p.FixCall == nil || p.FixCall.Path != "/v1/workspaces/PA/proposals" {
					t.Errorf("%s: human_only for an agent with propose hands it no proposal of the move: %q, %+v", s.name, p.Fix, p.FixCall)
				}

				// An update that would empty required fields, beside 47
				// others at their limit.
				filled := map[string]any{}
				for _, f := range z.needs[target] {
					filled[f] = s.text("F", 100)
				}
				z.move(z.agent, key, target, body{"fields": filled})
				empty := map[string]any{}
				for f, v := range sent {
					empty[f] = v
				}
				for _, f := range z.needs[target] {
					empty[f] = nil
				}
				wantRefusalFits(t, s.name+" update", z.update(z.agent, key, body{"fields": empty}),
					http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)

				// A stale version after 12 changes by the agent, whose
				// handle, host label and role are 40 characters: up to
				// 10 events since, each naming its actor.
				stale := z.version(key)
				for i := 0; i < 12; i++ {
					z.update(z.agent, key, body{"title": s.text(fmt.Sprintf("S%02d ", i), 200)}).WantStatus(t, http.StatusOK)
				}
				p = wantRefusalFits(t, s.name+" version_conflict", z.update(z.agent, key, body{"expected_version": stale, "title": s.text("X", 200)}),
					http.StatusConflict, problem.CodeVersionConflict)
				if p.Current == nil {
					t.Errorf("%s: the version conflict carries no current", s.name)
				}
				if omitted, _ := p.Extra["omitted"].(map[string]any); len(p.EventsSince) == 0 || omitted["events_since"] == nil ||
					len(p.EventsSince)+int(omitted["events_since"].(float64)) != 10 || p.EventsSince[0].Type != "ticket.updated" {
					t.Errorf("%s: the version conflict lists %d events since and omits %v; want 10 in all, the oldest first",
						s.name, len(p.EventsSince), p.Extra["omitted"])
				}

				// Twenty open waits.
				var waits []workflow.Wait
				for i := 0; i < 20; i++ {
					waits = append(waits, workflow.Wait{ID: fmt.Sprintf("w_%026d", i), Kind: "decision", Target: s.text("PA-D", 40),
						OwedBy: map[string]any{"role": strings.Repeat("r", 40), "actors": []any{handle("lead")}}, Since: 1791536400000})
				}
				ticket.SetFacts(t, func(context.Context, store.Queryer, int64, string) (workflow.Facts, error) {
					return workflow.Facts{OpenWaits: waits, ReviewedByOther: true}, nil
				})
				blocked := z.keys[1]
				z.move(z.agent, blocked, z.pending, nil)
				p = wantRefusalFits(t, s.name+" blocked", z.try(z.agent, blocked, z.initial, nil), http.StatusConflict, problem.CodeBlocked)
				if p.Extra["omitted"] == nil {
					t.Errorf("%s: the blocked refusal does not count the waits it left out", s.name)
				}
			}
		})
	})
}
