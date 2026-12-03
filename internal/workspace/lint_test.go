package workspace_test

import (
	"baton/internal/decode"
	"baton/internal/lint"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

type body = map[string]any

// lintMatches decodes a redaction_lint refusal's matches.
func lintMatches(t *testing.T, r *apitest.Response) []api.LintMatch {
	t.Helper()
	var p struct {
		Code    string          `json:"code"`
		Matches []api.LintMatch `json:"matches"`
	}
	r.WantStatus(t, 422).JSON(t, &p)
	if p.Code != "redaction_lint" {
		t.Fatalf("code %s, want redaction_lint", p.Code)
	}
	return p.Matches
}

// TestWorkspaceLintRules: a workspace admin's confidential rule refuses an
// agent's write in that workspace alone, naming only the rule id; its
// pattern reaches no token and no event; an allow entry lets a container
// path pass; each change makes the next ruleset version, which later
// events record (appendix D3; slice 4 plan, rulings 6 and 8).
func TestWorkspaceLintRules(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		pattern := "corp.example.org"

		var added api.LintRuleAddOut
		lead.Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": "internal-host", "kind": "literal", "pattern": pattern,
			"confidential": true, "reason": "Internal hosts stay out of tickets."}).WantStatus(t, http.StatusCreated).JSON(t, &added)
		if added.Rule.Ruleset != 3 || added.Rule.State != "active" || len(added.Rule.PatternHash) != 12 {
			t.Errorf("ack %+v", added.Rule)
		}
		// An agent's write in PA meets it, by rule id alone.
		ms := lintMatches(t, impl.Call("ticket.create", apitest.P{"ws": apitest.PA},
			body{"idempotency_key": "lint:1", "title": "Build-17.corp.example.org is down"}))
		if len(ms) != 1 || ms[0].Rule != "internal-host" || ms[0].Match != "" || strings.Contains(ms[0].Fix, "corp") {
			t.Errorf("matches %+v", ms)
		}
		// PB has no such rule.
		w.Agent("impl-2", "box-c", "implementer", apitest.OnWorkspaces(apitest.PB)).Call("ticket.create", apitest.P{"ws": apitest.PB},
			body{"idempotency_key": "lint:2", "title": "Build-17.corp.example.org is down"}).WantStatus(t, http.StatusCreated)

		// The pattern: to the admin's web session, never to a token.
		var listed api.LintRuleListOut
		impl.Call("lint_rule.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &listed)
		own := listed.Rules[len(listed.Rules)-1]
		if own.Rule != "internal-host" || own.Pattern != "" || !own.Confidential || listed.Ruleset != 3 {
			t.Errorf("an agent's list: %+v (ruleset %d)", own, listed.Ruleset)
		}
		if listed.Rules[0].Rule != "home-path" || !listed.Rules[0].Default {
			t.Errorf("the defaults come first: %+v", listed.Rules[0])
		}
		lead.Call("lint_rule.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &listed)
		if own := listed.Rules[len(listed.Rules)-1]; own.Pattern != pattern || own.Added == nil || own.Added.By.Handle != "lead" {
			t.Errorf("the admin's list: %+v", own)
		}
		// No event carries the pattern.
		var n int
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM event WHERE type LIKE 'lint%' AND payload LIKE ?", "%"+pattern+"%").Scan(&n); err != nil || n != 0 {
			t.Errorf("%d events carry the pattern (%v)", n, err)
		}

		// An allow entry lets the container's home pass both rules that
		// read it.
		for _, rule := range []string{"home-path", "user-name"} {
			lead.Call("lint_allow.add", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "allow:" + rule, "rule": rule, "kind": "literal",
				"pattern": "/home/app/", "reason": "The container's own home, the same on every host."}).WantStatus(t, http.StatusCreated)
		}
		var created api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "lint:3", "title": "Logs under /home/app/logs"}).
			WantStatus(t, http.StatusCreated).JSON(t, &created)
		var version int64
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT lint_ruleset_version FROM event WHERE workspace_id = ? AND seq = ?",
			w.WS(apitest.PA), created.EventSeq).Scan(&version); err != nil || version != 5 {
			t.Errorf("the ticket's event records ruleset %d, want 5 (%v)", version, err)
		}
		// token-baton is never allowed; nor is an unknown rule.
		lead.Call("lint_allow.add", apitest.P{"ws": apitest.PA}, body{"rule": "token-baton", "kind": "literal", "pattern": "bt_",
			"reason": "no"}).WantProblem(t, 400, "validation_failed")
		lead.Call("lint_allow.add", apitest.P{"ws": apitest.PA}, body{"rule": "no-such-rule", "kind": "literal", "pattern": "x",
			"reason": "no"}).WantProblem(t, 422, "invalid_reference")
		// A pattern that does not compile, or matches everything.
		for _, p := range []string{"(", ".*"} {
			lead.Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": "bad", "kind": "re2", "pattern": p, "reason": "no"}).
				WantProblem(t, 422, "lint_pattern_invalid")
		}
		// The rule removed, the title passes.
		v := int64(1)
		lead.Call("lint_rule.remove", apitest.P{"ws": apitest.PA, "id": added.Rule.ID}, body{"expected_version": v, "reason": "Moved to the defaults."}).
			WantStatus(t, http.StatusOK)
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "lint:4", "title": "Build-17.corp.example.org is down"}).
			WantStatus(t, http.StatusCreated)
		// A token cannot change the rules.
		impl.Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": "x", "kind": "literal", "pattern": "x", "reason": "x"}).
			WantStatus(t, http.StatusForbidden)
	})
}

// TestLintCheck: lint.check is a dry run with a workspace's rules, by
// field or with line numbers for a text, storing nothing; a workspace the
// caller is no member of is unknown.
func TestLintCheck(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		lead.Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": "ticket-ref", "kind": "re2", "pattern": `INC-[0-9]{5}`,
			"reason": "Incident numbers stay in the incident tool."}).WantStatus(t, http.StatusCreated)
		var head int64
		w.Store().R.QueryRowContext(context.Background(), "SELECT event_seq FROM workspace WHERE id = ?", w.WS(apitest.PA)).Scan(&head)

		var out api.LintCheckOut
		impl.Call("lint.check", nil, body{"workspace": "PA", "fields": []body{{"name": "title", "value": "See INC-12345"}},
			"text": "line one\nsecond /home/alice/x.log\n"}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Clean || out.Ruleset != 3 || out.Counts["ticket-ref"] != 1 || out.Counts["home-path"] != 1 {
			t.Errorf("check %+v", out)
		}
		for _, m := range out.Matches {
			if m.Rule == "home-path" && (m.Field != "text" || m.Line != 2 || m.Start != 7) {
				t.Errorf("the text's match %+v", m)
			}
		}
		impl.Call("lint.check", nil, body{"fields": []body{{"name": "title", "value": "See INC-12345"}}}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if !out.Clean {
			t.Errorf("Baton's defaults alone: %+v", out)
		}
		w.Agent("impl-2", "box-c", "implementer", apitest.OnWorkspaces(apitest.PB)).Call("lint.check", nil, body{"workspace": "PA", "text": "x"}).
			WantProblem(t, 404, "not_found")
		var after int64
		w.Store().R.QueryRowContext(context.Background(), "SELECT event_seq FROM workspace WHERE id = ?", w.WS(apitest.PA)).Scan(&after)
		if after != head {
			t.Errorf("a dry run wrote events: %d to %d", head, after)
		}
	})
}

// TestRelintUnderLock: a rule added after a write was linted outside the
// lock, and before it took the lock, refuses the write under the lock
// (slice 4 plan, ruling 5).
func TestRelintUnderLock(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var arm atomic.Bool
		var w *apitest.World
		hooks := &core.Hooks{BeforeLock: func(op string) {
			if op != "entry.append" || !arm.CompareAndSwap(true, false) {
				return
			}
			// The admin's rule lands between the lint and the lock.
			ctx := context.Background()
			ws := w.WS(apitest.PA)
			for _, q := range []string{
				`INSERT INTO lint_rule (id, workspace_id, rule, kind, pattern, pattern_hash, confidential, reason, state, version,
					created_at, created_by, updated_at, updated_by) VALUES ('lr_01JA6Z3E4M7Q8R2S5T6V7W8X9Y', ?, 'ticket-ref', 're2', 'INC-[0-9]{5}', 'h', 0, 'r', 'active', 1, 0, 'system', 0, 'system')`,
				`INSERT INTO lint_ruleset (workspace_id, version, defaults_version, rules_hash, created_seq, created_at) VALUES (?, 3, 2, 'h', 0, 0)`,
				`UPDATE workspace SET lint_version = 3 WHERE id = ?`,
			} {
				if _, err := w.Store().W.ExecContext(ctx, q, ws); err != nil {
					t.Error(err)
				}
			}
		}}
		w = apitest.New(t, engine, apitest.WithHooks(hooks))
		impl := w.Agent("impl-1", "box-a", "implementer")
		var created api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "relint:1", "title": "Checkout total"}).
			WantStatus(t, http.StatusCreated).JSON(t, &created)
		arm.Store(true)
		ms := lintMatches(t, impl.Call("entry.append", apitest.P{"key": created.Ticket.Key},
			body{"idempotency_key": "relint:2", "type": "note", "body": "Seen in INC-12345."}))
		if len(ms) != 1 || ms[0].Rule != "ticket-ref" {
			t.Errorf("matches %+v", ms)
		}
	})
}

// TestLintAllowProposal: an agent proposes an allow entry through the
// follow-up's proposals; the admin approves the identical body on the web,
// and the entry records the proposal.
func TestLintAllowProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		coord := w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "propose"))
		entry := body{"rule": "abs-path", "kind": "literal", "pattern": "/opt/tool/", "reason": "The tool's own directory, the same on every host."}
		var made api.ProposalCreateOut
		coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "PA:allow:tool", "operation": "lint_allow.add",
			"body": entry, "reason": "Logs name the tool's directory."}).WantStatus(t, http.StatusCreated).JSON(t, &made)
		coord.Call("lint_allow.add", apitest.P{"ws": apitest.PA}, entry).WantStatus(t, http.StatusForbidden)
		var pg api.ProposalGetOut
		lead.Call("proposal.get", apitest.P{"key": made.Proposal.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &pg)
		if !strings.Contains(pg.Proposal.What, "abs-path") {
			t.Errorf("what %q", pg.Proposal.What)
		}
		approve := body{"proposal": made.Proposal.Key}
		for k, v := range entry {
			approve[k] = v
		}
		lead.Call("lint_allow.add", apitest.P{"ws": apitest.PA}, approve).WantStatus(t, http.StatusCreated)
		var n int
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM lint_allow WHERE proposal_id = ?", made.Proposal.Key).Scan(&n); err != nil || n != 1 {
			t.Errorf("%d entries record the proposal (%v)", n, err)
		}
		// An entry lint_allow.add would refuse is refused when proposed,
		// as lint_allow.add refuses it (R158): token-baton, an unknown
		// rule, a pattern that does not compile.
		for i, c := range []struct {
			entry       body
			status      int
			code, field string
		}{
			{body{"rule": "token-baton", "kind": "literal", "pattern": "bt_", "reason": "no"}, 400, "validation_failed", "body.rule"},
			{body{"rule": "no-such-rule", "kind": "literal", "pattern": "x", "reason": "no"}, 422, "invalid_reference", "body.rule"},
			{body{"rule": "abs-path", "kind": "re2", "pattern": "(", "reason": "no"}, 422, "lint_pattern_invalid", "body.pattern"},
		} {
			lead.Call("lint_allow.add", apitest.P{"ws": apitest.PA}, c.entry).WantProblem(t, c.status, c.code)
			p := coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": fmt.Sprintf("PA:allow:bad:%d", i),
				"operation": "lint_allow.add", "body": c.entry, "reason": "no"}).WantProblem(t, c.status, c.code)
			named := p.Field
			for _, v := range p.Violations {
				named += v.Field
			}
			if !strings.Contains(named, c.field) {
				t.Errorf("the proposal of %v names %q, want %s", c.entry, named, c.field)
			}
		}
		// No allow entry covers a secret rule (BAT-55): each is refused,
		// added or proposed, and the refusal names it.
		for i, rule := range []string{"token-baton", "private-key", "jwt", "url-credentials", "auth-header", "known-key-prefix", "secret-entropy"} {
			entry := body{"rule": rule, "kind": "literal", "pattern": "abcd", "reason": "no"}
			p := lead.Call("lint_allow.add", apitest.P{"ws": apitest.PA}, entry).WantProblem(t, 400, "validation_failed")
			said := p.Detail
			for _, v := range p.Violations {
				said += " " + v.Field + " " + v.Detail
			}
			if !strings.Contains(said, "rule") || !strings.Contains(said, rule) {
				t.Errorf("the refusal of an allow entry for %s says %q, want the field and the rule named", rule, said)
			}
			coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": fmt.Sprintf("PA:allow:secret:%d", i),
				"operation": "lint_allow.add", "body": entry, "reason": "no"}).WantProblem(t, 400, "validation_failed")
		}
	})
}

// TestBuiltinRulesListed: lint_rule.list gives Baton's own rules first,
// read-only and built in, each with its words: the twelve default text
// rules, then the picture rules image-location and image-embedded (R159;
// B2-G3), each row within 360 bytes; lint_rule.get reads one by its rule
// id, and a workspace's rule may not take one's id. Guard
// lint_builtin_rules.
func TestBuiltinRulesListed(t *testing.T) {
	if lint.RuleImageLocation != decode.RuleLocation || lint.RuleImageEmbedded != decode.RuleEmbedded {
		t.Fatalf("lint's picture rules %s and %s are not decode's %s and %s", lint.RuleImageLocation, lint.RuleImageEmbedded,
			decode.RuleLocation, decode.RuleEmbedded)
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		r := impl.Call("lint_rule.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		var listed api.LintRuleListOut
		r.JSON(t, &listed)
		var raw struct {
			Rules []json.RawMessage `json:"rules"`
		}
		_ = json.Unmarshal(r.Body, &raw)
		var ids []string
		for i, v := range listed.Rules {
			if !v.Builtin {
				continue
			}
			ids = append(ids, v.Rule)
			if v.Reason == "" || v.Pattern != "" || len(raw.Rules[i]) > api.LintRowMax {
				t.Errorf("built-in %s: words %q, pattern %q, %d bytes", v.Rule, v.Reason, v.Pattern, len(raw.Rules[i]))
			}
			if picture := v.Rule == lint.RuleImageLocation || v.Rule == lint.RuleImageEmbedded; v.Default == picture {
				t.Errorf("built-in %s: default %v", v.Rule, v.Default)
			}
		}
		if len(ids) != 14 || ids[0] != "home-path" || ids[12] != lint.RuleImageLocation || ids[13] != lint.RuleImageEmbedded {
			t.Errorf("built-in rules %v, want the twelve text rules then the two picture rules", ids)
		}
		var got api.LintRuleGetOut
		impl.Call("lint_rule.get", apitest.P{"ws": apitest.PA, "id": lint.RuleImageEmbedded}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if !got.Rule.Builtin || got.Rule.Reason == "" {
			t.Errorf("lint_rule.get %s: %+v", lint.RuleImageEmbedded, got.Rule)
		}
		lead.Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": lint.RuleImageLocation, "kind": "literal", "pattern": "gps",
			"reason": "no"}).WantProblem(t, http.StatusBadRequest, "validation_failed")
	})
}
