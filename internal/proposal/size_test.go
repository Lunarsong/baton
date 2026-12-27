package proposal_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/proposal"
	"baton/internal/store"
	"baton/internal/testenv"
)

// script is a text the golden-size tests fill free text with (appendix
// C2): Latin, a three-byte script, and quote-heavy text that JSON escapes.
type script struct{ name, fill string }

var scripts = []script{{"latin", "x"}, {"three-byte", "漢"}, {"quotes", "\"\\<&\x01"}}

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

// long is a 40-character name; names are Latin by their patterns.
func long(tag string) string { return tag + strings.Repeat("x", 40-len(tag)) }

// The acknowledgement budget of the follow-up's writes (plan, section 5).
const ackBudget = 200

// TestProposalGoldenSizes (follow-up plan, section 5) holds proposals to
// their budgets at the write limits, in Latin, a three-byte script and
// quote-heavy text: proposal.create's, .withdraw's and .deny's
// acknowledgements within 200 bytes with a 128-character key; rows within
// 360 bytes and pages within 8 KB; the card within 8 KB, never cutting the
// operation, the proposer, what it does or the state, and counting what it
// leaves out, while full=true returns the body whole; and the refusals
// (proposal_mismatch, request_closed, not_proposable, a schema refusal and
// config_invalid with many violations) within 1.5 KB. Guard proposal_fit.
func TestProposalGoldenSizes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, s := range scripts {
			t.Run(s.name, func(t *testing.T) {
				w := newWorld(t, engine)
				ws := "WKEY000010"
				w.lead.Call("workspace.create", nil, body{"key": ws, "name": s.called("W ", 80), "admin": apitest.LeadHandle}).
					WantStatus(t, http.StatusCreated)
				agent := w.Agent(long("coord"), strings.Repeat("K", 40), long("r"), apitest.WithScopes("read", "write", "propose"),
					apitest.OnWorkspaces(ws))
				target := long("impl")
				w.Agent(target, strings.Repeat("A", 40), long("i"), apitest.OnWorkspaces(ws))
				reason := s.text("R ", 1000)
				n := 0
				key128 := func() string {
					n++
					k := fmt.Sprintf("size:%s:%d:", s.name, n)
					return k + strings.Repeat("k", 128-len(k))
				}
				create := func(op string, params map[string]string, b body) *apitest.Response {
					req := body{"idempotency_key": key128(), "operation": op, "body": b, "reason": reason}
					if params != nil {
						req["params"] = params
					}
					return agent.Call("proposal.create", apitest.P{"ws": ws}, req)
				}
				ack := func(what string, r *apitest.Response, status int) *apitest.Response {
					t.Helper()
					r.WantStatus(t, status)
					if len(r.Body) > ackBudget {
						t.Errorf("%s's acknowledgement is %d bytes; the budget is %d: %s", what, len(r.Body), ackBudget, r.Body)
					}
					return r
				}
				refusal := func(what string, r *apitest.Response, status int, code string) *problem.Problem {
					t.Helper()
					p := r.WantProblem(t, status, code)
					if len(r.Body) > core.RefusalBudget {
						t.Errorf("%s's refusal is %d bytes; the budget is %d", what, len(r.Body), core.RefusalBudget)
					}
					return p
				}
				keyOf := func(r *apitest.Response) string {
					var out api.ProposalCreateOut
					r.JSON(t, &out)
					return out.Proposal.Key
				}

				// A config at its limits: 100 more labels of 40 characters,
				// and a decision kind whose fields are each at their limit.
				cfg, v := w.config(ws)
				labels, _ := cfg["labels"].([]any)
				for i := 0; i < 100; i++ {
					labels = append(labels, fmt.Sprintf("label-%03d-%s", i, strings.Repeat("l", 30)))
				}
				cfg["labels"] = labels
				kinds, _ := cfg["decision_kinds"].([]any)
				cfg["decision_kinds"] = append(kinds, body{"name": long("kind"), "answerable_by": []string{"human"},
					"roles": []string{"owner"}, "delegable": true})
				cfgKey := keyOf(ack("proposal.create", create("config.change", nil, body{"expected_version": v, "config": cfg}), http.StatusCreated))

				// Connections on 50 workspaces, and a member's 20 roles.
				var keys []string
				for i := 0; i < 49; i++ {
					keys = append(keys, fmt.Sprintf("W%09d", i))
				}
				keys = append(keys, ws)
				var connectionKeys []string
				for i := 0; i < 3; i++ {
					// For the proposer itself, and without propose or
					// provision (rulings R82a, 9).
					connectionKeys = append(connectionKeys, keyOf(ack("proposal.create", create("connection.add", map[string]string{"handle": long("coord")}, body{
						"host_label": fmt.Sprintf("H%d%s", i, strings.Repeat("h", 38)), "workspaces": keys,
						"scopes": []string{"read", "write", "decide"}, "address_binding": "subnet",
						"responsible": apitest.LeadHandle, "expires_in_days": 3650}), http.StatusCreated)))
				}
				var roles []string
				for i := 0; i < 20; i++ {
					roles = append(roles, fmt.Sprintf("role-%02d-%s", i, strings.Repeat("o", 32)))
				}
				memberKey := keyOf(ack("proposal.create", create("member.update", map[string]string{"handle": target},
					body{"expected_version": 1, "access": "agent", "roles": roles}), http.StatusCreated))

				// Rows and pages.
				for _, c := range []*apitest.Client{w.lead, agent} {
					r := c.CallQuery("proposal.list", nil, url.Values{"limit": {"200"}}, nil).WantStatus(t, http.StatusOK)
					if len(r.Body) > core.PageBudget {
						t.Errorf("a proposal.list page is %d bytes; the budget is %d", len(r.Body), core.PageBudget)
					}
					var page struct {
						Proposals []json.RawMessage `json:"proposals"`
						Total     int               `json:"total"`
					}
					if err := json.Unmarshal(r.Body, &page); err != nil {
						t.Fatal(err)
					}
					if page.Total != 5 || len(page.Proposals) == 0 {
						t.Errorf("%s's list: %d of %d rows", c.Handle, len(page.Proposals), page.Total)
					}
					for i, row := range page.Proposals {
						if len(row) > core.RowBudget {
							t.Errorf("%s's row %d is %d bytes; the budget is %d: %s", c.Handle, i, len(row), core.RowBudget, row)
						}
					}
				}

				// The cards, and the config's whole.
				for _, k := range append([]string{cfgKey, memberKey}, connectionKeys...) {
					for _, c := range []*apitest.Client{w.lead, agent} {
						r := c.Call("proposal.get", apitest.P{"key": k}, nil).WantStatus(t, http.StatusOK)
						if len(r.Body) > proposal.CardBudget {
							t.Errorf("%s's card is %d bytes; the budget is %d", k, len(r.Body), proposal.CardBudget)
						}
						var card struct {
							Proposal struct {
								Key, Operation, What, State string
								Proposed                    api.Changed
								Diff                        []api.ConfigDiff
								Omitted                     *api.ProposalOmitted
								Truncated                   bool
							} `json:"proposal"`
						}
						r.JSON(t, &card)
						p := card.Proposal
						if p.Key != k || p.Operation == "" || p.What == "" || p.State != "pending" || p.Proposed.By.Handle != long("coord") {
							t.Errorf("%s's card cut what is never cut: %s", k, r.Body)
						}
						if k == cfgKey && (!p.Truncated || p.Omitted == nil || p.Omitted.DiffChanges == 0 || len(p.Diff) > proposal.CardDiffChanges) {
							t.Errorf("%s's card: truncated %v, omitted %v, %d changes", k, p.Truncated, p.Omitted, len(p.Diff))
						}
					}
				}
				var whole struct {
					Proposal struct {
						Params    map[string]string `json:"params"`
						Body      json.RawMessage   `json:"body"`
						BodyHash  string            `json:"body_hash"`
						Diff      []api.ConfigDiff  `json:"diff"`
						Truncated bool              `json:"truncated"`
					} `json:"proposal"`
				}
				w.lead.CallQuery("proposal.get", apitest.P{"key": cfgKey}, url.Values{"full": {"true"}}, nil).WantStatus(t, http.StatusOK).
					JSON(t, &whole)
				var b any
				if err := json.Unmarshal(whole.Proposal.Body, &b); err != nil {
					t.Fatal(err)
				}
				sum := sha256.Sum256(canon.MustMarshal(map[string]any{"params": whole.Proposal.Params, "body": b}))
				if whole.Proposal.Truncated || hex.EncodeToString(sum[:]) != whole.Proposal.BodyHash || len(whole.Proposal.Diff) < 101 {
					t.Errorf("full=true: truncated %v, %d changes, hash %s of the body shown, %s stored", whole.Proposal.Truncated,
						len(whole.Proposal.Diff), hex.EncodeToString(sum[:]), whole.Proposal.BodyHash)
				}

				// Refusals.
				refusal("not_proposable", create("member.update", map[string]string{"handle": target},
					body{"expected_version": 1, "access": "admin", "roles": roles}), http.StatusUnprocessableEntity, problem.CodeNotProposable)
				unknown := body{"expected_version": 1}
				for i := 0; i < 50; i++ {
					unknown[fmt.Sprintf("unknown_member_%02d_%s", i, strings.Repeat("u", 20))] = s.text("U ", 300)
				}
				refusal("a schema refusal", create("member.update", map[string]string{"handle": target}, unknown),
					http.StatusBadRequest, problem.CodeValidationFailed)
				dup, _ := w.config(ws)
				var twice []any
				for i := 0; i < 60; i++ {
					twice = append(twice, fmt.Sprintf("dup-%02d-%s", i%30, strings.Repeat("d", 34)))
				}
				dup["labels"] = twice
				refusal("config_invalid", create("config.change", nil, body{"expected_version": v, "config": dup}),
					http.StatusUnprocessableEntity, problem.CodeConfigInvalid)
				changed := w.approval(memberKey)
				changed["roles"] = roles[:19]
				refusal("proposal_mismatch", w.lead.Call("member.update", apitest.P{"ws": ws, "handle": target}, changed),
					http.StatusUnprocessableEntity, problem.CodeProposalMismatch)
				ack("proposal.deny", w.lead.Call("proposal.deny", apitest.P{"key": memberKey},
					body{"idempotency_key": key128(), "reason": s.text("D ", 300)}), http.StatusOK)
				refusal("request_closed", w.lead.Call("member.update", apitest.P{"ws": ws, "handle": target}, w.approval(memberKey)),
					http.StatusConflict, problem.CodeRequestClosed)
				ack("proposal.withdraw", agent.Call("proposal.withdraw", apitest.P{"key": connectionKeys[0]},
					body{"idempotency_key": key128(), "expected_version": 1, "reason": s.text("X ", 300)}), http.StatusOK)
				w.Check(t)
			})
		}
	})
}
