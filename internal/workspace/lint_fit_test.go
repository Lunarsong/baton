package workspace_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/lint"
	"baton/internal/store"
	"baton/internal/testenv"
)

// lintScripts are the golden tests' four scripts (R14): Latin, a
// three-byte script, quote-heavy text with a control character, and a
// six-byte escape throughout.
var lintScripts = []struct{ name, fill string }{{"latin", "x"}, {"three-byte", "漢"}, {"escaped", "\"\\<&\x01"}, {"control", "\x01"}}

// fill is n characters of the script after tag.
func fill(tag, script string, n int) string {
	r, f := []rune(tag), []rune(script)
	for i := 0; len(r) < n; i++ {
		r = append(r, f[i%len(f)])
	}
	return string(r[:n])
}

// homePaths is text of at most max bytes holding as many home paths as
// fit, each a home-path and a user-name match longer than the 48
// characters a match shows, the account name and folders in the script
// where the path rule takes them, the text between in the script.
func homePaths(script string, max int) (string, int) {
	var b strings.Builder
	n := 0
	for {
		path := fmt.Sprintf("/home/al%02d%s/%s/build.log", n, fill("", script, 6), fill("checkout-", script, 40))
		gap := fill(" ", script, 8) + "\n"
		if b.Len()+len(path)+len(gap) > max {
			return b.String(), n
		}
		b.WriteString(path)
		b.WriteString(gap)
		n++
	}
}

// TestGoldenSizesLint holds the lint's answers to their budgets at the
// write limits (slice 4 plan, section 5: lint_fit), in the four scripts: a
// write refused for an entry's 16,384-byte body full of home paths, and
// lint.check of 50 fields of 200-character names each holding them, are
// each at most 1.5 KB, listing what fits of their first 20 matches, one at
// least, counting every match by rule and the matches not listed under
// omitted. A page of lint.scan's hits is at most 8 KB and each hit at most
// 360 bytes. Guard lint_fit.
func TestGoldenSizesLint(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		var tk api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "t:1", "title": "Build logs"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		for _, s := range lintScripts {
			t.Run(s.name, func(t *testing.T) {
				text, paths := homePaths(s.fill, api.EntryBodyMax)
				// An entry's body takes host marks: a home path's account
				// name shares its home-path match (R209).
				want := len(lint.Defaults().Check([]lint.Field{{Name: "body", Value: text, Class: lint.Text, Marks: true}}))

				// A write's refusal.
				r := impl.Call("entry.append", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "e:" + s.name, "type": "note", "body": text})
				var p struct {
					Code    string          `json:"code"`
					Matches []api.LintMatch `json:"matches"`
					Counts  map[string]int  `json:"counts"`
					Omitted map[string]int  `json:"omitted"`
					Fix     string          `json:"fix"`
				}
				r.WantStatus(t, http.StatusUnprocessableEntity).JSON(t, &p)
				counted := 0
				for _, n := range p.Counts {
					counted += n
				}
				t.Logf("%s: entry.append's refusal %d bytes, %d of %d matches listed (%d paths), omitted %v", s.name, len(r.Body),
					len(p.Matches), want, paths, p.Omitted)
				if len(r.Body) > core.RefusalBudget || counted != want || len(p.Matches) == 0 || len(p.Matches) > lint.MaxMatches ||
					len(p.Matches)+p.Omitted["matches"] != want {
					t.Errorf("%s: the refusal is %d bytes with %d matches listed, %d omitted and %d counted of %d", s.name, len(r.Body),
						len(p.Matches), p.Omitted["matches"], counted, want)
				}

				// lint.check.
				var fields []any
				for i := 0; i < 50; i++ {
					fields = append(fields, body{"name": fill(fmt.Sprintf("f%02d", i), s.fill, 200), "value": text[:min(len(text), 4000)]})
				}
				r = impl.Call("lint.check", nil, body{"fields": fields})
				var c api.LintCheckOut
				r.WantStatus(t, http.StatusOK).JSON(t, &c)
				t.Logf("%s: lint.check %d bytes, %d matches listed, %d omitted", s.name, len(r.Body), len(c.Matches), c.Omitted)
				if len(r.Body) > api.LintCheckMax || c.Clean {
					t.Errorf("%s: lint.check is %d bytes", s.name, len(r.Body))
				}
			})
		}

		// lint.scan's pages, after a confidential rule finds the stored
		// text: each hit a row of at most 360 bytes, each page at most 8 KB.
		for i, s := range lintScripts {
			line := fill("zq-internal ", s.fill, 40) + "\n"
			impl.Call("entry.append", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": fmt.Sprintf("n:%d", i), "type": "note",
				"body": strings.Repeat(line, api.EntryBodyMax/len(line))}).WantStatus(t, http.StatusCreated)
		}
		lead.Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": "zq-internal", "kind": "literal", "pattern": "zq-internal",
			"confidential": true, "reason": "An internal name."}).WantStatus(t, http.StatusCreated)
		for _, scope := range []string{"rows", "events"} {
			r := impl.CallQuery("lint.scan", apitest.P{"ws": apitest.PA}, map[string][]string{"scope": {scope}, "limit": {"100"}}, nil).
				WantStatus(t, http.StatusOK)
			var out api.LintScanOut
			r.JSON(t, &out)
			t.Logf("scan %s: %d bytes, %d hits, next %q", scope, len(r.Body), len(out.Hits), out.Next)
			if len(r.Body) > core.PageBudget || len(out.Hits) == 0 {
				t.Errorf("scan %s: %d bytes with %d hits", scope, len(r.Body), len(out.Hits))
			}
			for _, h := range out.Hits {
				if b, _ := json.Marshal(h); len(b) > api.LintRowMax {
					t.Errorf("scan %s: a hit of %d bytes: %s", scope, len(b), b)
				}
			}
		}
	})
}

// TestLintRowsFit holds lint_rule.list's and lint_allow.list's rows to 360
// bytes and their pages to 8 KB at the write limits, in the four scripts
// (R157; slice 4 plan, section 5): an admin with a 40-character handle adds
// confidential rules with 40-character ids, 500-character patterns and
// 200-character reasons, and allow entries as long. Each row names its
// adder by handle, cuts its pattern and reason to fit, marked truncated,
// and the get of its id returns both whole; an agent's token sees no
// confidential pattern in either. A page cut short carries a cursor, and
// following the cursors lists every row once, a removed row's cursor
// included. Guards lint_row_fit and page_bytes.
func TestLintRowsFit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		admin := w.Human(fill("ad", "x", 40), apitest.Admin, apitest.PA)
		impl := w.Agent("impl-1", "box-a", "implementer")
		type sent struct{ pattern, reason string }
		rules, allows := map[string]sent{}, map[string]sent{}
		for i := 0; i < 6; i++ {
			for _, s := range lintScripts {
				rule := fill(fmt.Sprintf("r%d-%s-", i, s.name), "x", 40)
				pattern := fill(fmt.Sprintf("p%d-", i), s.fill, 500)
				reason := fill(fmt.Sprintf("r%d-", i), s.fill, 200)
				var out api.LintRuleAddOut
				admin.Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": rule, "kind": "literal", "pattern": pattern,
					"confidential": true, "reason": reason}).WantStatus(t, http.StatusCreated).JSON(t, &out)
				rules[out.Rule.ID] = sent{pattern, reason}
				if i == 0 {
					var a api.LintAllowAddOut
					admin.Call("lint_allow.add", apitest.P{"ws": apitest.PA}, body{"rule": rule, "kind": "literal", "pattern": pattern,
						"reason": reason}).WantStatus(t, http.StatusCreated).JSON(t, &a)
					allows[a.Allow.ID] = sent{pattern, reason}
				}
			}
		}

		// Every page of rules, at the largest limit: rows within 360
		// bytes, pages within 8 KB, every row once.
		type page struct {
			body []byte
			rows []json.RawMessage
			next string
		}
		list := func(c *apitest.Client, op, member, cursor string, limit int) page {
			t.Helper()
			q := map[string][]string{"limit": {fmt.Sprint(limit)}}
			if cursor != "" {
				q["cursor"] = []string{cursor}
			}
			r := c.CallQuery(op, apitest.P{"ws": apitest.PA}, q, nil).WantStatus(t, http.StatusOK)
			var out map[string]json.RawMessage
			r.JSON(t, &out)
			var p page
			p.body = r.Body
			if err := json.Unmarshal(out[member], &p.rows); err != nil {
				t.Fatal(err)
			}
			if n, ok := out["next_cursor"]; ok {
				_ = json.Unmarshal(n, &p.next)
			}
			return p
		}
		walk := func(c *apitest.Client, op, member string, limit int) map[string]int {
			t.Helper()
			seen, largest, pages := map[string]int{}, map[string]int{}, []int{}
			for cursor := ""; ; {
				p := list(c, op, member, cursor, limit)
				pages = append(pages, len(p.body))
				if len(p.body) > core.PageBudget || len(p.rows) == 0 {
					t.Fatalf("%s: a page of %d bytes with %d rows", op, len(p.body), len(p.rows))
				}
				for _, raw := range p.rows {
					var row struct {
						ID   string `json:"id"`
						Rule string `json:"rule"`
					}
					_ = json.Unmarshal(raw, &row)
					seen[row.ID]++
					script := "default"
					if parts := strings.SplitN(row.Rule, "-", 3); len(parts) == 3 && strings.HasPrefix(row.Rule, "r") {
						script = parts[1]
					}
					largest[script] = max(largest[script], len(raw))
					if len(raw) > api.LintRowMax {
						t.Errorf("%s: a row of %d bytes: %.160s", op, len(raw), raw)
					}
				}
				if p.next == "" || len(pages) > 50 {
					break
				}
				cursor = p.next
			}
			t.Logf("%s at limit %d: %d rows in pages of %v bytes; the largest row by script %v", op, limit, len(seen), pages, largest)
			return seen
		}
		seen := walk(admin, "lint_rule.list", "rules", 200)
		if len(seen) != len(rules)+len(lint.BuiltinRules(lint.DefaultsVersion)) {
			t.Errorf("lint_rule.list listed %d rows, want %d", len(seen), len(rules)+len(lint.BuiltinRules(lint.DefaultsVersion)))
		}
		for id, n := range seen {
			if n != 1 {
				t.Errorf("rule %s listed %d times", id, n)
			}
		}
		if seen = walk(admin, "lint_allow.list", "allow", 200); len(seen) != len(allows) {
			t.Errorf("lint_allow.list listed %d rows, want %d", len(seen), len(allows))
		}
		walk(impl, "lint_rule.list", "rules", 20)

		// A row cut short says so, and names its adder by handle; the get
		// returns it whole, and to a token without the confidential
		// pattern.
		p := list(admin, "lint_rule.list", "rules", "", 200)
		cut := 0
		for _, raw := range p.rows {
			var v api.LintRuleView
			_ = json.Unmarshal(raw, &v)
			if v.Builtin {
				continue
			}
			want, ok := rules[v.ID]
			if !ok {
				t.Fatalf("an unknown rule %s", v.ID)
			}
			if v.Pattern != want.pattern || v.Reason != want.reason {
				cut++
				if !v.Truncated {
					t.Errorf("rule %s was cut without truncated: %s", v.ID, raw)
				}
			}
			if v.Added == nil || v.Added.By.Handle != fill("ad", "x", 40) || v.Added.By.Session != "" {
				t.Errorf("rule %s's adder in its row: %+v", v.ID, v.Added)
			}
			var got api.LintRuleGetOut
			admin.Call("lint_rule.get", apitest.P{"ws": apitest.PA, "id": v.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			if got.Rule.Pattern != want.pattern || got.Rule.Reason != want.reason || got.Rule.Truncated || got.Rule.Added.By.Session == "" {
				t.Errorf("lint_rule.get %s is not whole (truncated %v)", v.ID, got.Rule.Truncated)
			}
			var tok api.LintRuleGetOut
			impl.Call("lint_rule.get", apitest.P{"ws": apitest.PA, "id": v.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &tok)
			if tok.Rule.Pattern != "" || tok.Rule.Reason != want.reason {
				t.Errorf("a token's lint_rule.get %s shows its pattern, or cuts its reason", v.ID)
			}
		}
		if cut == 0 {
			t.Error("no row was cut at the write limits")
		}
		for _, raw := range list(impl, "lint_rule.list", "rules", "", 200).rows {
			var v api.LintRuleView
			_ = json.Unmarshal(raw, &v)
			if v.Pattern != "" {
				t.Errorf("a token's row shows a confidential pattern: %s", raw)
			}
		}
		for id, want := range allows {
			var got api.LintAllowGetOut
			impl.Call("lint_allow.get", apitest.P{"ws": apitest.PA, "id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			if got.Allow.Pattern != want.pattern || got.Allow.Reason != want.reason || got.Allow.Truncated {
				t.Errorf("lint_allow.get %s is not whole (truncated %v)", id, got.Allow.Truncated)
			}
		}
		var def api.LintRuleGetOut
		impl.Call("lint_rule.get", apitest.P{"ws": apitest.PA, "id": "home-path"}, nil).WantStatus(t, http.StatusOK).JSON(t, &def)
		if !def.Rule.Default || def.Rule.Rule != "home-path" {
			t.Errorf("a default rule's get: %+v", def.Rule)
		}
		impl.Call("lint_rule.get", apitest.P{"ws": apitest.PA, "id": "no-such-rule"}, nil).WantProblem(t, http.StatusNotFound, "not_found")
		impl.Call("lint_allow.get", apitest.P{"ws": apitest.PA, "id": "la_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"}, nil).
			WantProblem(t, http.StatusNotFound, "not_found")

		// A page of 20 ends in the workspace's own rules; the rule its
		// cursor names is removed, and the next page carries on after it.
		first := list(admin, "lint_rule.list", "rules", "", 20)
		var last api.LintRuleView
		_ = json.Unmarshal(first.rows[len(first.rows)-1], &last)
		if first.next == "" || last.Builtin {
			t.Fatalf("the first page of 20 ends at %+v with cursor %q", last, first.next)
		}
		admin.Call("lint_rule.remove", apitest.P{"ws": apitest.PA, "id": last.ID}, body{"expected_version": last.Version, "reason": "Gone."}).
			WantStatus(t, http.StatusOK)
		rest := list(admin, "lint_rule.list", "rules", first.next, 200)
		ids := map[string]bool{}
		for _, raw := range append(first.rows, rest.rows...) {
			var v api.LintRuleView
			_ = json.Unmarshal(raw, &v)
			ids[v.ID] = true
		}
		if len(ids) != len(first.rows)+len(rest.rows) || len(ids) != len(rules)+len(lint.BuiltinRules(lint.DefaultsVersion)) {
			t.Errorf("after a removal, the two pages list %d distinct rows of %d", len(ids), len(first.rows)+len(rest.rows))
		}
		admin.CallQuery("lint_rule.list", apitest.P{"ws": apitest.PA}, map[string][]string{"cursor": {"no-slash"}}, nil).
			WantProblem(t, http.StatusBadRequest, "validation_failed")
	})
}
