package decision_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/decision"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// script is a text the golden-size tests fill fields with (appendix C2):
// Latin, a three-byte script, text JSON escapes, and a character JSON
// escapes to six bytes.
type script struct{ name, fill string }

var scripts = []script{{"latin", "x"}, {"three-byte", "漢"}, {"escaped", "\"\\<&\x01"}, {"control", "\x01"}}

// text returns n characters: tag, then the script's fill.
func (s script) text(tag string, n int) string {
	r, f := []rune(tag), []rune(s.fill)
	for i := 0; len(r) < n; i++ {
		r = append(r, f[i%len(f)])
	}
	return string(r[:n])
}

// called is text for a workspace's name, which holds no control character: a
// quote stands in for each.
func (s script) called(tag string, n int) string {
	return strings.ReplaceAll(s.text(tag, n), "\x01", "\"")
}

// bytes returns as many characters of text as fit in n bytes of UTF-8.
func (s script) bytes(tag string, n int) string {
	out := []rune(s.text(tag, n))
	for len(string(out)) > n {
		out = out[:len(out)-1]
	}
	return string(out)
}

// long is a 40-character name, Latin by its pattern.
func long(tag string) string { return tag + strings.Repeat("x", 40-len(tag)) }

// rawSize is a JSON value's size as sent.
func rawSize(t *testing.T, v any) int {
	t.Helper()
	return core.EncodedLen(v)
}

// sizes2b is a world at slice 2b's write limits in one script: a workspace
// with a 10-character key whose config names a 40-character human-only
// kind (a 40-character role) and a 40-character kind agents answer; lead
// holding the role; two agents whose handles, host labels and roles are 40
// characters; and 20 tickets.
type sizes2b struct {
	*world
	s       script
	ws      string
	impl    *apitest.Client
	rev     *apitest.Client
	kindH   string
	kindA   string
	role    string
	tickets []string
}

func newSizes2b(t *testing.T, engine store.Engine, s script) *sizes2b {
	t.Helper()
	z := &sizes2b{world: newWorld(t, engine), s: s, ws: "WKEY000010", role: long("legal-"), kindH: s.text("h", 40), kindA: s.text("a", 40)}
	z.lead.Call("workspace.create", nil, body{"key": z.ws, "name": s.called("W ", 80), "admin": apitest.LeadHandle}).WantStatus(t, http.StatusCreated)
	var m api.MemberGetOut
	z.lead.Call("member.get", apitest.P{"ws": z.ws, "handle": apitest.LeadHandle}, nil).WantStatus(t, http.StatusOK).JSON(t, &m)
	z.lead.Call("member.update", apitest.P{"ws": z.ws, "handle": apitest.LeadHandle}, body{"expected_version": m.Member.Version,
		"roles": []string{"owner", z.role}}).WantStatus(t, http.StatusOK)
	var cfg api.ConfigGetOut
	z.lead.Call("config.get", apitest.P{"ws": z.ws}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
	c := cfg.Config
	c.DecisionKinds = append(c.DecisionKinds,
		workflow.DecisionKind{Name: z.kindH, AnswerableBy: []string{"human"}, Roles: []string{z.role}, Delegable: true},
		workflow.DecisionKind{Name: z.kindA, AnswerableBy: []string{"any"}, AutoDefault: true, Ratification: "on_request",
			RatifiedBy: "role:" + z.role, Delegable: true})
	c.RaiseRules = &workflow.RaiseRules{AgentDefaultKind: "scope", AgentKinds: []string{"technical", "process", z.kindA}}
	// Ready, whose moves out wait on decisions, by a name of 40
	// characters: the state a card's blocked tickets wait to leave.
	for i := range c.Workflow.States {
		if c.Workflow.States[i].Name == "ready" {
			c.Workflow.States[i].Name = longReady
		}
	}
	for i := range c.Workflow.Transitions {
		e := &c.Workflow.Transitions[i]
		if e.To == "ready" {
			e.To = longReady
		}
		for j, f := range e.From {
			if f == "ready" {
				e.From[j] = longReady
			}
		}
	}
	// Stored past config.change, which takes no new name with a control
	// character: a config that has one keeps it, and the budgets hold for it.
	if vs := workflow.Validate(c); len(vs) > 0 {
		t.Fatalf("the stored config is not valid: %+v", vs)
	}
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	z.StoreConfig(z.ws, func(m map[string]any) {
		clear(m)
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
	})
	decide := apitest.WithScopes("read", "write", "decide")
	z.impl = z.Agent(long("impl"), strings.Repeat("H", 40), long("r"), decide, apitest.OnWorkspaces(z.ws))
	z.rev = z.Agent(long("rev"), strings.Repeat("C", 40), long("v"), decide, apitest.OnWorkspaces(z.ws))
	for i := 0; i < api.DecisionBlocksMax; i++ {
		var out api.TicketCreateOut
		z.lead.Call("ticket.create", apitest.P{"ws": z.ws}, body{"title": s.text("T ", 200), "summary": body{"goal": s.text("G ", 300)}}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		z.tickets = append(z.tickets, out.Ticket.Key)
	}
	// The first five, those a card keeps, wait in it.
	for _, k := range z.tickets[:5] {
		z.move(z.lead, k, longReady, nil).WantStatus(t, http.StatusOK)
	}
	return z
}

// longReady is the sizes world's ready state, by a name of 40 characters.
var longReady = "ready-" + strings.Repeat("r", 34)

// key128 is a fresh idempotency key of 128 characters.
func (z *sizes2b) key128(tag string) string {
	k := z.key(tag)
	return k + strings.Repeat("k", 128-len(k))
}

// options are six options at their limits.
func (z *sizes2b) options() []any {
	var out []any
	for i := 0; i < 6; i++ {
		out = append(out, body{"key": fmt.Sprintf("OPTION%02d", i), "label": z.s.text(fmt.Sprintf("L%d ", i), 80),
			"explanation": z.s.text(fmt.Sprintf("E%d ", i), 300), "trade_off": z.s.text(fmt.Sprintf("T%d ", i), 200)})
	}
	return out
}

// evidence is ten web addresses of 1,000 characters.
func evidence() []any {
	var out []any
	for i := 0; i < 10; i++ {
		out = append(out, body{"url": "https://ci.example.org/" + strings.Repeat(fmt.Sprint(i), 1000-len("https://ci.example.org/")), "url_kind": "ci_run"})
	}
	return out
}

// raiseAt raises a request at its limits as c, blocking the tickets named,
// with more fields.
func (z *sizes2b) raiseAt(c *apitest.Client, kind, addressee string, blocks []string, more body) *apitest.Response {
	z.t.Helper()
	return c.Call("decision.raise", apitest.P{"ws": z.ws}, z.raiseAtBody(kind, addressee, blocks, more))
}

// raiseAtBody is raiseAt's body.
func (z *sizes2b) raiseAtBody(kind, addressee string, blocks []string, more body) body {
	f := body{"context": z.s.bytes("C ", api.DecisionTextMax), "urgency": "urgent", "evidence": evidence(),
		"default":               body{"option": "OPTION05", "deadline": z.Clock.NowMs() + (48 * time.Hour).Milliseconds(), "on_deadline": "apply_default"},
		"requires_ratification": true}
	if len(blocks) > 0 {
		f["blocks"] = blocks
	}
	for k, v := range more {
		if v == nil {
			delete(f, k)
		} else {
			f[k] = v
		}
	}
	return body{"idempotency_key": z.key128("r"),
		"kind": kind, "question": z.s.text("Q ", 300), "options": z.options(),
		"recommendation": body{"option": "OPTION05", "reason": z.s.text("R ", 300)}, "addressee": addressee, "fields": f}
}

// answerAt answers a decision at its limits as c.
func (z *sizes2b) answerAt(c *apitest.Client, key string, b body) *apitest.Response {
	z.t.Helper()
	var v api.DecisionGetOut
	z.lead.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(z.t, http.StatusOK).JSON(z.t, &v)
	full := body{"expected_version": v.Decision.Version, "idempotency_key": z.key128("a"), "option": "OPTION05",
		"text": z.s.bytes("A ", api.DecisionTextMax), "comment": z.s.bytes("M ", api.DecisionTextMax),
		"client_hint": z.s.text("phone ", 200)}
	for k, v := range b {
		if v == nil {
			delete(full, k)
		} else {
			full[k] = v
		}
	}
	return c.Call("decision.answer", apitest.P{"key": key}, full)
}

// wantAck checks a write acknowledgement, less the warnings sent whole
// after the budget, against the 512-byte budget.
func wantAck(t *testing.T, what string, r *apitest.Response) {
	t.Helper()
	size, _ := lessWhole(t, r)
	t.Logf("%s acknowledgement: %d bytes", what, size)
	if size > api.DecisionAckMax {
		t.Errorf("%s: the acknowledgement is %d bytes; the budget is %d: %s", what, size, api.DecisionAckMax, r.Body)
	}
}

// lessWhole is r's size less the warnings sent whole after the budget,
// question_cut's, context_long's and pictures_not_in_options's (BAT-119,
// R466, BAT-309), each with its comma, and the codes of those it left out.
func lessWhole(t *testing.T, r *apitest.Response) (int, map[string]bool) {
	t.Helper()
	r.WantSuccess(t)
	var got struct {
		Warnings []json.RawMessage `json:"warnings"`
	}
	r.JSON(t, &got)
	size, whole := len(r.Body), map[string]bool{}
	for _, raw := range got.Warnings {
		var v problem.Violation
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
		if v.Code == decision.WarnQuestionCut || v.Code == decision.WarnContextLong || v.Code == decision.WarnPicturesNotInOptions {
			size -= len(raw) + 1
			whole[v.Code] = true
		}
	}
	return size, whole
}

// wantAckCut checks a raise's acknowledgement whose question is filler at
// its 300-character limit, the worst case for every read that shows it. It
// ends mid-word or with no question mark, so it rightly draws question_cut,
// which is sent whole after the budget, as lessWhole's others are; the
// acknowledgement less them fits (BAT-119).
func wantAckCut(t *testing.T, what string, r *apitest.Response) {
	t.Helper()
	size, whole := lessWhole(t, r)
	if !whole[decision.WarnQuestionCut] {
		t.Errorf("%s: no %s among the warnings: %s", what, decision.WarnQuestionCut, r.Body)
		return
	}
	t.Logf("%s acknowledgement less the warnings sent whole: %d bytes", what, size)
	if size > api.DecisionAckMax {
		t.Errorf("%s: the acknowledgement less the warnings sent whole is %d bytes; the budget is %d: %s", what, size, api.DecisionAckMax, r.Body)
	}
}

// wantRefusal checks a refusal, less its current member, against 1.5 KB.
func wantRefusal(t *testing.T, what string, r *apitest.Response, status int, code string) *problem.Problem {
	t.Helper()
	p := r.WantProblem(t, status, code)
	var m map[string]json.RawMessage
	if err := json.Unmarshal(r.Body, &m); err != nil {
		t.Fatal(err)
	}
	n := len(r.Body)
	if cur, ok := m["current"]; ok {
		n -= len(cur)
	}
	t.Logf("%s: a %s refusal of %d bytes without current", what, code, n)
	if n > core.RefusalBudget {
		t.Errorf("%s: a %s refusal of %d bytes; the budget is %d", what, code, n, core.RefusalBudget)
	}
	return p
}

// TestGoldenSizes2b: at slice 2b's write limits, in Latin, a three-byte
// script, quote-heavy text and a six-byte escape (slice 2b plan, section
// 5): decision acknowledgements at most 512 bytes (ruling R44); list rows
// at most 360 bytes, search rows 1 KB, pages 8 KB; a card at most 8 KB;
// refusals at most 1.5 KB without current; a batch of 50 refusals at
// most 80 KB, each problem within 1.5 KB; board cards within 360 bytes;
// and the current-state view within 16 KB with its never-cut parts,
// the decisions block among them, within 12 KB, at 2,000 entries and three
// decisions in force in the three-byte script (ruling R35). Guard
// decision_fit.
func TestGoldenSizes2b(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, s := range scripts {
			t.Run(s.name, func(t *testing.T) {
				z := newSizes2b(t, engine, s)
				owner := "role:" + z.role

				// Acknowledgements.
				r := z.raiseAt(z.impl, z.kindA, "role:"+long("v"), z.tickets, nil)
				wantAckCut(t, "raise", r)
				var raised api.DecisionRaiseOut
				r.JSON(t, &raised)
				d1 := raised.Decision.Key
				// One that stays open, blocking all twenty, for the card's
				// blocked tickets and the moves they wait on.
				open := raiseKey(t, z.raiseAt(z.impl, z.kindA, "role:"+long("v"), z.tickets, nil), z)
				var v api.DecisionGetOut
				z.lead.Call("decision.get", apitest.P{"key": d1}, nil).WantStatus(t, http.StatusOK).JSON(t, &v)
				wantAck(t, "amend", z.impl.Call("decision.amend", apitest.P{"key": d1}, body{"expected_version": v.Decision.Version,
					"idempotency_key": strings.Repeat("m", 128), "fields": body{"blocks": z.tickets[10:]}}))
				z.lead.Call("decision.amend", apitest.P{"key": d1}, body{"expected_version": v.Decision.Version + 1,
					"question": s.text("Q2 ", 300)}).WantProblem(t, http.StatusForbidden, problem.CodeNotRaiser)
				z.impl.Call("decision.amend", apitest.P{"key": d1}, body{"expected_version": v.Decision.Version + 1,
					"fields": body{"blocks": z.tickets}}).WantStatus(t, http.StatusOK)
				ans := z.answerAt(z.rev, d1, body{"kind": "change", "requests_ratification": true})
				wantAck(t, "answer", ans)
				// The losing racer: decision_closed quoting the answer.
				p := wantRefusal(t, "decision_closed", z.answerAt(z.rev, d1, body{"kind": "option", "expected_version": 1}),
					http.StatusConflict, problem.CodeDecisionClosed)
				var quoted api.DecisionAnswerBrief
				extra(t, p, "answer", &quoted)
				if !quoted.Truncated && s.name != "latin" {
					t.Errorf("the quoted answer is not marked cut")
				}
				wantAck(t, "ratify", z.answerAt(z.lead, d1, body{"kind": "ratify", "text": nil, "option": nil}))

				// A human-only request, refused to an agent with who_can.
				r = z.raiseAt(z.lead, z.kindH, owner, z.tickets[:5], body{"default": nil, "unrelated_to": []string{d1}})
				wantAckCut(t, "raise of a human-only kind", r)
				var hr api.DecisionRaiseOut
				r.JSON(t, &hr)
				d2 := hr.Decision.Key
				wantRefusal(t, "human_only_decision", z.answerAt(z.rev, d2, body{"kind": "option"}), http.StatusForbidden, problem.CodeHumanOnlyDecision)
				wantRefusal(t, "not_addressee", z.answerAt(z.impl, raiseKey(t, z.raiseAt(z.lead, z.kindA, "role:"+long("v"), nil, body{"default": nil}), z),
					body{"kind": "option"}), http.StatusForbidden, problem.CodeNotAddressee)
				// The delegation, the final and an override.
				wantAck(t, "delegate", z.answerAt(z.lead, d2, body{"kind": "delegate", "delegate_to": "role:" + long("v"), "text": nil, "option": nil}))
				wantRefusal(t, "reasoning_required", z.answerAt(z.rev, d2, body{"kind": "final"}), http.StatusUnprocessableEntity,
					problem.CodeReasoningRequired)
				wantAck(t, "final", z.answerAt(z.rev, d2, body{"kind": "final", "reasoning": s.bytes("W ", api.DecisionTextMax), "evidence": evidence()}))
				wantAck(t, "override", z.answerAt(z.lead, d2, body{"kind": "override"}))
				// A version conflict after an amendment.
				r = z.raiseAt(z.impl, z.kindA, "role:"+long("v"), nil, body{"default": nil})
				d3 := raiseKey(t, r, z)
				z.impl.Call("decision.amend", apitest.P{"key": d3}, body{"expected_version": 1, "question": s.text("Q3 ", 300)}).WantStatus(t, http.StatusOK)
				wantRefusal(t, "version_conflict", z.answerAt(z.rev, d3, body{"kind": "option", "expected_version": 1}),
					http.StatusConflict, problem.CodeVersionConflict)
				// Supersedes or unrelated, naming what is in force.
				wantRefusal(t, "supersedes_or_unrelated_required", z.raiseAt(z.impl, z.kindA, "role:"+long("v"), z.tickets, body{"default": nil}),
					http.StatusUnprocessableEntity, problem.CodeSupersedesOrUnrelatedRequired)
				// Withdraw, reopen, record and reclassify acknowledgements.
				wantAck(t, "withdraw", z.impl.Call("decision.withdraw", apitest.P{"key": d3}, body{"expected_version": 2,
					"idempotency_key": strings.Repeat("w", 128), "reason": s.text("X ", 300)}))
				wantAck(t, "record", z.lead.Call("decision.record", apitest.P{"ws": z.ws}, body{"idempotency_key": strings.Repeat("c", 128),
					"kind": z.kindH, "question": s.text("Q ", 300), "options": z.options(),
					"answer": body{"option": "OPTION01", "text": s.bytes("A ", api.DecisionTextMax), "comment": s.bytes("M ", api.DecisionTextMax)},
					"source": s.text("S ", 300), "fields": body{"context": s.bytes("C ", api.DecisionTextMax), "tickets": z.tickets,
						"evidence": evidence(), "supersedes": d2, "unrelated_to": []string{d1}}}))
				r = z.raiseAt(z.impl, z.kindA, "role:"+long("v"), nil, body{"default": nil})
				d4 := raiseKey(t, r, z)
				z.answerAt(z.rev, d4, body{"kind": "option"}).WantStatus(t, http.StatusCreated)
				var d4v api.DecisionGetOut
				z.lead.Call("decision.get", apitest.P{"key": d4}, nil).WantStatus(t, http.StatusOK).JSON(t, &d4v)
				wantAck(t, "reclassify", z.lead.Call("decision.reclassify", apitest.P{"key": d4}, body{"expected_version": d4v.Decision.Version,
					"idempotency_key": strings.Repeat("x", 128), "kind": z.kindH}))

				// The card, whole and cut. An open decision's five blocked
				// tickets keep the moves they wait on, or the card counts
				// them cut.
				for _, k := range []string{d1, d2, open} {
					r := z.lead.CallQuery("decision.get", apitest.P{"key": k}, url.Values{"view": {"card"}}, nil).WantStatus(t, http.StatusOK)
					var c api.DecisionGetOut
					r.JSON(t, &c)
					t.Logf("%s card: %d bytes; %d blocks, leaving %d kept and %d cut", k, len(r.Body), len(c.Decision.Blocks),
						len(c.Decision.BlocksLeaving), c.Omitted["blocks_leaving"])
					if n := len(c.Decision.BlocksLeaving) + c.Omitted["blocks_leaving"]; k == open && (len(c.Decision.Blocks) != 5 || n != 5) {
						t.Errorf("%s's card: %d blocks, %d of their moves kept and %d counted cut; want 5 and 5", k, len(c.Decision.Blocks),
							len(c.Decision.BlocksLeaving), c.Omitted["blocks_leaving"])
					}
					for _, st := range c.Decision.BlocksLeaving {
						if st != longReady {
							t.Errorf("%s's card: a blocked ticket leaving %q; want %q", k, st, longReady)
						}
					}

					if len(r.Body) > api.DecisionCardMax {
						t.Errorf("%s's card is %d bytes; the budget is %d", k, len(r.Body), api.DecisionCardMax)
					}
					var card api.DecisionGetOut
					r.JSON(t, &card)
					if card.UsedBytes != len(r.Body) || len(card.Decision.Options) != 6 || card.Decision.Question == "" {
						t.Errorf("%s's card: used_bytes %d of %d, %d options", k, card.UsedBytes, len(r.Body), len(card.Decision.Options))
					}
				}

				// Rows and pages, plain and searched.
				for _, q := range []url.Values{{"limit": {"200"}}, {"limit": {"200"}, "q": {"q"}}, {"waiting_on": {"me"}, "limit": {"200"}}} {
					budget := api.DecisionRowMax
					if q.Get("q") != "" {
						budget = api.DecisionSearchRowMax
					}
					for _, c := range []*apitest.Client{z.lead, z.rev} {
						r := c.CallQuery("decision.list", nil, q, nil).WantStatus(t, http.StatusOK)
						if len(r.Body) > core.PageBudget {
							t.Errorf("a decision.list page is %d bytes", len(r.Body))
						}
						var page struct {
							Decisions []json.RawMessage `json:"decisions"`
							Tickets   []api.DecisionTicket
						}
						if err := json.Unmarshal(r.Body, &page); err != nil {
							t.Fatal(err)
						}
						largest, about := 0, 0
						for i, row := range page.Decisions {
							if len(row) > budget {
								t.Errorf("%v row %d is %d bytes; the budget is %d: %s", q, i, len(row), budget, row)
							}
							largest = max(largest, len(row))
							if bytes.Contains(row, []byte(`"ticket":`)) {
								about++
							}
						}
						t.Logf("%v: %d rows in %d bytes, the largest %d; %d name a ticket, the page lists %d", q, len(page.Decisions),
							len(r.Body), largest, about, len(page.Tickets))
						// The open decisions block tickets, so the rows are
						// measured with the ticket they are about (R469).
						if c == z.lead && q.Get("q") == "" && q.Get("waiting_on") == "" && (about == 0 || len(page.Tickets) == 0) {
							t.Errorf("%v: no row names a ticket, or the page lists none", q)
						}
					}
				}

				// A batch of 50 refusals: decision_closed, quoting the answer.
				wantBatch50(t, z, "b", d1, 1, problem.CodeDecisionClosed)
				// And of 50 version conflicts, each carrying current, the
				// question and option labels at their limits (review r-4).
				d5 := raiseKey(t, z.raiseAt(z.impl, z.kindA, "role:"+long("v"), nil, body{"default": nil}), z)
				z.impl.Call("decision.amend", apitest.P{"key": d5}, body{"expected_version": 1, "question": s.text("Q5 ", 300)}).WantStatus(t, http.StatusOK)
				for i, p := range wantBatch50(t, z, "v", d5, 1, problem.CodeVersionConflict) {
					cur, _ := p.Current.(map[string]any)
					if cur["key"] != d5 || cur["version"] != float64(2) || (s.name != "latin" && cur["truncated"] != true) {
						t.Errorf("item %d's current: %v; want %s at version 2, marked cut where cut", i, cur, d5)
						break
					}
				}

				// Board cards, each waiting on a decision.
				r = z.lead.Call("board.get", apitest.P{"ws": z.ws}, nil).WantStatus(t, http.StatusOK)
				var board api.BoardGetOut
				r.JSON(t, &board)
				for _, col := range board.Columns {
					for _, c := range col.Cards {
						if n := rawSize(t, c); n > ticket.CardBudget {
							t.Errorf("card %s is %d bytes; the budget is %d", c.Key, n, ticket.CardBudget)
						}
					}
				}

				// The open one goes, so the view below lists only what is in
				// force.
				z.impl.Call("decision.withdraw", apitest.P{"key": open}, body{"expected_version": 1, "reason": "Measured."}).WantStatus(t, http.StatusOK)

				// The current-state view of a ticket with three decisions
				// in force and a dozen more, at 2,000 entries in the
				// three-byte script.
				tk := z.tickets[0]
				if s.name == "three-byte" {
					for i := 0; i < 2000; i++ {
						z.lead.Call("entry.append", apitest.P{"key": tk}, body{"type": "note", "body": s.text(fmt.Sprintf("n%d ", i), 200)}).
							WantStatus(t, http.StatusCreated)
					}
				}
				// Enough in force that the block lists 3 with text and the 10
				// more keys it allows, and counts the rest (review r-19).
				for i := 0; i < 12; i++ {
					k := raiseKey(t, z.raiseAt(z.impl, z.kindA, "role:"+long("v"), []string{tk}, body{"default": nil,
						"unrelated_to": inForce(t, z, tk), "requires_ratification": nil}), z)
					z.answerAt(z.rev, k, body{"kind": "change"}).WantStatus(t, http.StatusCreated)
				}
				r = z.lead.CallQuery("ticket.get", apitest.P{"key": tk}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK)
				var out api.TicketGetOut
				r.JSON(t, &out)
				nc := ticket.NeverCutSize(&out)
				d := out.Current.Decisions
				t.Logf("view=current %d bytes, never-cut %d, decisions block %d bytes (%d with text, %d more, %d superseded)",
					len(r.Body), nc, rawSize(t, d), len(d.Decisions), len(d.More)+d.MoreCount, d.Superseded)
				if len(r.Body) > ticket.ViewBudget || nc > ticket.NeverCutBudget {
					t.Errorf("view=current is %d bytes (budget %d), never-cut %d (bound %d)", len(r.Body), ticket.ViewBudget, nc, ticket.NeverCutBudget)
				}
				if len(d.Decisions) != 3 {
					t.Errorf("the decisions block lists %d with text", len(d.Decisions))
				}
				if len(d.More) != 10 || d.MoreCount == 0 {
					t.Errorf("the decisions block lists %d more keys and counts %d; want the 10 it allows and a count", len(d.More), d.MoreCount)
				}
				if s.name == "latin" && rawSize(t, d) > 3950 {
					t.Errorf("the decisions block is %d bytes; C1 bounds it at 3,950", rawSize(t, d))
				}
			})
		}
	})
}

// wantBatch50 sends 50 answers to key at version as z's reviewer, each
// refused with code, and checks the reply within 80 KB and each item's
// problem, whole, within 1.5 KB (slice 2b plan, section 5); it returns the
// items' problems.
func wantBatch50(t *testing.T, z *sizes2b, tag, key string, version int64, code string) []*problem.Problem {
	t.Helper()
	var items []any
	for i := 0; i < 50; i++ {
		items = append(items, body{"decision": key, "expected_version": version, "kind": "option", "option": "OPTION05"})
	}
	r := z.rev.Call("decision.answer_batch", nil, body{"idempotency_key": strings.Repeat(tag, 125), "answers": items}).WantStatus(t, http.StatusOK)
	t.Logf("a batch of 50 %s refusals: %d bytes", code, len(r.Body))
	if len(r.Body) > api.DecisionBatchReplyMax {
		t.Errorf("the batch reply of 50 %s refusals is %d bytes; the budget is %d", code, len(r.Body), api.DecisionBatchReplyMax)
	}
	var batch struct {
		Results []struct {
			Status  int             `json:"status"`
			Problem json.RawMessage `json:"problem"`
		} `json:"results"`
	}
	if err := json.Unmarshal(r.Body, &batch); err != nil {
		t.Fatal(err)
	}
	if len(batch.Results) != 50 {
		t.Fatalf("%d results", len(batch.Results))
	}
	var out []*problem.Problem
	for i, res := range batch.Results {
		var p problem.Problem
		if err := json.Unmarshal(res.Problem, &p); err != nil {
			t.Fatalf("item %d: %v", i, err)
		}
		if res.Status != http.StatusConflict || p.Code != code || len(res.Problem) > core.RefusalBudget {
			t.Errorf("item %d: %d %s, a problem of %d bytes; want 409 %s within %d", i, res.Status, p.Code, len(res.Problem), code, core.RefusalBudget)
		}
		out = append(out, &p)
	}
	return out
}

// raiseKey reads a raise's key from its reply, which must be a success.
func raiseKey(t *testing.T, r *apitest.Response, z *sizes2b) string {
	t.Helper()
	var out api.DecisionRaiseOut
	r.WantStatus(t, http.StatusCreated).JSON(t, &out)
	return out.Decision.Key
}

// inForce lists the human-backed decisions in force on a ticket, for a
// request's unrelated_to.
func inForce(t *testing.T, z *sizes2b, tk string) []string {
	t.Helper()
	var out api.TicketGetOut
	z.lead.CallQuery("ticket.get", apitest.P{"key": tk}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	keys := []string{}
	for _, d := range out.Current.Decisions.Decisions {
		if d.Answer != nil {
			keys = append(keys, d.Key)
		}
	}
	keys = append(keys, out.Current.Decisions.More...)
	if len(keys) == 0 {
		return nil
	}
	return keys
}
