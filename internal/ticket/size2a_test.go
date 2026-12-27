package ticket_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/entry"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// sizes2a is a world at slice 2a's write limits (slice 2a plan, section 5;
// appendix C1, C2), in one script: PA's config names a 40-character
// severity; an agent and a reviewer whose handles, host labels and roles
// are 40 characters; and a ticket whose title, summary and every entry
// field are at their limits.
type sizes2a struct {
	*world
	s        script
	impl     *apitest.Client
	rev      *apitest.Client
	severity string
	key      string
}

func newSizes2a(t *testing.T, engine store.Engine, s script) *sizes2a {
	t.Helper()
	// A config takes no name with a character a reader does not see (BAT-300): U+20000's four bytes are the most one may take in the API's JSON.
	z := &sizes2a{world: newWorld(t, engine), s: s, severity: strings.ReplaceAll(s.text("blocker", 40), "\x01", "\U00020000")}
	z.setConfig(apitest.PA, func(cfg map[string]any) {
		cfg["severities"] = []any{"blocker", z.severity, "major", "minor", "nit"}
	})
	z.impl = z.Agent(handle("impl"), strings.Repeat("H", 40), strings.Repeat("r", 40))
	z.rev = z.Agent(handle("rev"), strings.Repeat("C", 40), strings.Repeat("v", 40))
	var evidence []any
	for i := 0; i < 10; i++ {
		evidence = append(evidence, body{"url": "https://ci.example.org/" + strings.Repeat(fmt.Sprint(i), 1000-len("https://ci.example.org/")), "url_kind": "ci_run"})
	}
	z.key = z.create(z.impl, apitest.PA, body{"title": s.text("T ", 200), "summary": body{"goal": s.text("G ", 300), "status": s.text("S ", 600),
		"status_confidence": "verified", "status_evidence": evidence, "next_step": s.text("N ", 300), "notes": s.text("O ", 2000)}})
	return z
}

// entryAt appends an entry at the write limits: a body of 16,384 bytes and
// each field at its limit.
func (z *sizes2a) entryAt(c *apitest.Client, typ string, extra body) api.EntryAppendOut {
	z.t.Helper()
	b := body{"type": typ, "body": z.bodyAt(), "confidence": "verified",
		"evidence": []any{body{"url": "https://ci.example.org/" + strings.Repeat("r", 1000-len("https://ci.example.org/"))}}}
	for k, v := range extra {
		b[k] = v
	}
	return z.appendEntry(c, z.key, b)
}

// bodyAt is a body of at most 16,384 bytes in the script, its characters
// cut to fit the byte limit.
func (z *sizes2a) bodyAt() string {
	out := z.s.text("B ", api.EntryBodyMax)
	for len(out) > api.EntryBodyMax {
		r := []rune(out)
		out = string(r[:len(r)-1])
	}
	return out
}

// TestGoldenSizes2a: at slice 2a's write limits, in Latin, a three-byte
// script and text JSON escapes (slice 2a plan, section 5): every entry.list
// row is at most 360 bytes and a page at most 8 KB (guard entry_row_fit);
// summary and entry acknowledgements at most 200 bytes; a refusal with 30
// open blocker findings, and a summary conflict, at most 1.5 KB without
// current; and ticket.get?view=current at most 16 KB with its never-cut
// parts at most 12 KB, at 2,000 entries in the three-byte script (guard
// view_fit). The measured sizes are logged (ruling R35).
func TestGoldenSizes2a(t *testing.T) {
	// Beside appendix C2's three scripts, text made only of a character
	// JSON escapes to six bytes, which takes the never-cut parts past 12 KB
	// so that C1's overflow rule must cut them.
	all := append(append([]script(nil), scripts...), script{"control", "\x01"})
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, s := range all {
			t.Run(s.name, func(t *testing.T) {
				z := newSizes2a(t, engine, s)
				fields := body{"stopped_at": s.text("A ", 400), "next": []any{s.text("1 ", 150), s.text("2 ", 150), s.text("3 ", 150), s.text("4 ", 150)},
					"work": body{"branch": strings.Repeat("b", 100), "head": strings.Repeat("a", 40), "paths": []any{strings.Repeat("p", 160)}}}
				z.entryAt(z.impl, "handoff", body{"fields": fields})
				acks := map[string]api.EntryAppendOut{}
				acks["handoff"] = z.entryAt(z.impl, "handoff", body{"fields": fields, "idempotency_key": strings.Repeat("h", 128)})
				status := z.entryAt(z.impl, "status", nil)
				acks["status"] = z.entryAt(z.impl, "status", nil)
				acks["correction"] = z.entryAt(z.rev, "correction", body{"fields": body{"target": status.Entry.ID}})
				for i := 0; i < 3; i++ {
					z.entryAt(z.impl, "evidence", body{"fields": body{"evidence_key": fmt.Sprintf("%s-%d", strings.Repeat("k", 120), i)}})
				}
				acks["evidence"] = z.entryAt(z.impl, "evidence", body{"fields": body{"evidence_key": strings.Repeat("k", 120) + "-0"}})
				q := z.entryAt(z.impl, "question", body{"fields": body{"addressee": handle("rev")}})
				acks["answer"] = z.entryAt(z.rev, "answer", body{"fields": body{"target": q.Entry.ID}})
				for i := 0; i < 4; i++ {
					z.entryAt(z.impl, "question", body{"fields": body{"addressee": "role:" + strings.Repeat("v", 40)}})
				}
				var findings []api.EntryAppendOut
				for i := 0; i < 31; i++ {
					findings = append(findings, z.entryAt(z.rev, "finding", body{"fields": body{"severity": "blocker", "at": s.text("at ", 200)}}))
				}
				acks["finding"] = z.entryAt(z.rev, "finding", body{"fields": body{"severity": z.severity, "at": s.text("at ", 200)}})
				z.entryAt(z.impl, "note", nil)
				for name, a := range acks {
					a.Warnings = withoutFlowWarnings(a.Warnings)
					if n := len(jsonOf(t, a)); n > entry.AckBudget {
						t.Errorf("the %s acknowledgement is %d bytes; the budget is %d: %s", name, n, entry.AckBudget, jsonOf(t, a))
					}
				}

				// A closed finding whose why names its superseder and a
				// 40-character closer: the longest fixed fields a row has.
				closer := z.Human(handle("closer"), apitest.Member, apitest.PA)
				z.supersede(closer, findings[0].Entry.ID, findings[1].Entry.ID)

				// entry.list rows and pages, under state=all.
				for _, q := range []string{"current", "all"} {
					r := z.impl.CallQuery("entry.list", apitest.P{"key": z.key}, query("state", q, "limit", "200"), nil).WantStatus(t, http.StatusOK)
					if len(r.Body) > ticket.PageBudget {
						t.Errorf("an entry.list page is %d bytes; the budget is %d", len(r.Body), ticket.PageBudget)
					}
					rows := rawList(t, rawMembers(t, r.Body)["entries"])
					for i, row := range rows {
						if len(row) > entry.RowBudget {
							t.Errorf("state=%s row %d is %d bytes; the budget is %d: %s", q, i, len(row), entry.RowBudget, row)
						}
						var er api.EntryRow
						if err := json.Unmarshal(row, &er); err != nil || !er.Truncated {
							t.Errorf("row %d is not marked truncated: %s", i, row)
						}
					}
				}

				// Acknowledgements of summary and entry moves.
				su := z.impl.Call("summary.update", apitest.P{"key": z.key}, z.sumBody(z.key, body{"idempotency_key": strings.Repeat("u", 128),
					"status": s.text("U ", 600)}))
				ss := z.impl.Call("entry.set_state", apitest.P{"key": z.key, "id": findings[29].Entry.ID}, body{"expected_version": 1,
					"idempotency_key": strings.Repeat("s", 128), "state": "resolved", "resolution": body{"revision": strings.Repeat("a", 40)}})
				for name, r := range map[string]*apitest.Response{"summary.update": su, "entry.set_state": ss} {
					if r.Status/100 != 2 || ackLenWithoutFlow(t, r.Body) > entry.AckBudget {
						t.Errorf("%s: %d, %d bytes: %s", name, r.Status, len(r.Body), r.Body)
					}
				}

				// A refusal naming 29 open blocker findings and 4 open
				// questions to a 40-character role, with 20 roles of 40
				// characters granted finding_decline (the review of slice
				// 2a: who_can named them all, past 1.5 KB), and summary
				// conflicts after 12 edits by a 40-character agent.
				z.setConfig(apitest.PA, func(cfg map[string]any) {
					cfg["grants"] = map[string]any{"finding_decline": roleLabels("g", 20)}
					edge(t, cfg, "in-review", "awaiting-approval")["guards"].(map[string]any)["no_open"] = map[string]any{
						"findings": []any{"blocker"}, "questions": true}
				})
				z.walk(z.impl, z.key, "in-review")
				p := wantRefusalFits(t, s.name+" blocked by findings", z.try(z.impl, z.key, "awaiting-approval", nil), http.StatusConflict, problem.CodeBlocked)
				om, _ := p.Extra["omitted"].(map[string]any)
				if om == nil || om["findings"] == nil || om["who_can"] == nil || p.WhoCan == nil || len(p.WhoCan.Roles)+len(p.WhoCan.Actors) == 0 {
					t.Errorf("the blocked refusal does not count the findings and who_can entries it left out: omitted %v, who_can %+v", p.Extra["omitted"], p.WhoCan)
				}
				// An agent declining another's finding with those grants:
				// not_author, its who_can naming the 20 roles, within budget.
				wantRefusalFits(t, s.name+" not_author", z.impl.Call("entry.set_state", apitest.P{"key": z.key, "id": findings[2].Entry.ID},
					body{"expected_version": 1, "state": "declined", "reason": s.text("R ", 200)}), http.StatusForbidden, problem.CodeNotAuthor)
				stale := z.summaryVersion(z.key)
				for i := 0; i < 12; i++ {
					z.impl.Call("summary.update", apitest.P{"key": z.key}, z.sumBody(z.key, body{"status": s.text(fmt.Sprintf("S%02d ", i), 600)})).
						WantStatus(t, http.StatusOK)
				}
				p = wantRefusalFits(t, s.name+" summary conflict", z.impl.Call("summary.update", apitest.P{"key": z.key},
					body{"expected_version": stale, "goal": s.text("X", 300)}), http.StatusConflict, problem.CodeVersionConflict)
				if cur, _ := p.Current.(map[string]any); cur == nil || len([]rune(cur["status"].(string))) > ticket.ConflictChars {
					t.Errorf("the summary conflict's current %v", p.Current)
				}
				// The current-state view, with the status tagged again and
				// its 10 addresses of 1,000 characters: at 2,000 entries in
				// the three-byte script.
				var evidence []any
				for i := 0; i < 10; i++ {
					evidence = append(evidence, body{"url": "https://ci.example.org/" + strings.Repeat(fmt.Sprint(i), 1000-len("https://ci.example.org/")),
						"url_kind": "ci_run"})
				}
				z.impl.Call("summary.update", apitest.P{"key": z.key}, z.sumBody(z.key, body{"status": s.text("V ", 600),
					"status_confidence": "verified", "status_evidence": evidence})).WantStatus(t, http.StatusOK)
				if s.name == "three-byte" {
					for i, n := 0, z.countEntries(); n+i < 2000; i++ {
						z.appendEntry(z.impl, z.key, body{"type": "note", "body": s.text(fmt.Sprintf("n%d ", i), 200)})
					}
				}
				start := time.Now()
				r := z.impl.CallQuery("ticket.get", apitest.P{"key": z.key}, query("view", "current"), nil).WantStatus(t, http.StatusOK)
				took := time.Since(start)
				// The view keeps its budget; the holder's notices ride beside
				// it, within their own (slice 3 plan, section 5).
				own, notices := r.OwnBytes()
				if notices > 200 {
					t.Errorf("the notices beside the view are %d bytes; their budget is 200", notices)
				}
				r.Body = own
				var out api.TicketGetOut
				r.JSON(t, &out)
				nc := neverCutSize(t, r.Body)
				t.Logf("%s: view=current %d bytes (never-cut %d) at %d entries in %v; omitted %v", s.name, len(r.Body), nc,
					out.Current.Activity.Total, took, out.Current.Omitted)
				if len(r.Body) > ticket.ViewBudget {
					t.Errorf("view=current is %d bytes; the budget is %d", len(r.Body), ticket.ViewBudget)
				}
				if nc > ticket.NeverCutBudget {
					t.Errorf("the never-cut parts are %d bytes; the bound is %d", nc, ticket.NeverCutBudget)
				}
				if out.Current.UsedBytes != len(r.Body) {
					t.Errorf("used_bytes %d; the response is %d bytes", out.Current.UsedBytes, len(r.Body))
				}
				if out.Current.LastHandoff == nil || strings.Contains(string(r.Body), "B B B") {
					t.Errorf("the view lacks the last hand-off, or carries an entry body")
				}
				if s.name == "control" && (!out.Current.Summary.Truncated || !out.Ticket.Truncated) {
					t.Errorf("the overflow cut left the summary or the header unmarked: %v, %v", out.Current.Summary.Truncated, out.Ticket.Truncated)
				}
			})
		}
	})
}

// supersede supersedes an entry of the world's ticket as c.
func (z *sizes2a) supersede(c *apitest.Client, id, by string) {
	z.t.Helper()
	c.Call("entry.set_state", apitest.P{"key": z.key, "id": id}, body{"expected_version": 1, "state": "superseded", "superseded_by": by}).
		WantStatus(z.t, http.StatusOK)
}

// countEntries counts the world's ticket's entries.
func (z *sizes2a) countEntries() int {
	z.t.Helper()
	var out api.EntryListOut
	z.impl.CallQuery("entry.list", apitest.P{"key": z.key}, query("state", "all", "limit", "1"), nil).WantStatus(z.t, http.StatusOK).JSON(z.t, &out)
	return out.Total
}

// neverCutSize measures a view's never-cut parts as sent: the ticket's
// header, the summary, the last hand-off, the flags and the activity
// counts.
func neverCutSize(t *testing.T, b []byte) int {
	t.Helper()
	m := rawMembers(t, b)
	tk := rawMembers(t, m["ticket"])
	cur := rawMembers(t, m["current"])
	n := 0
	for _, k := range []string{"key", "title", "state", "type", "priority", "version"} {
		n += len(tk[k]) + len(k) + 4
	}
	parts := []string{}
	for _, k := range []string{"summary", "last_handoff", "flags", "activity"} {
		n += len(cur[k]) + len(k) + 4
		parts = append(parts, fmt.Sprintf("%s %d", k, len(cur[k])))
	}
	t.Logf("never-cut parts: header %d; %s", n-len(cur["summary"])-len(cur["last_handoff"])-len(cur["flags"])-len(cur["activity"])-4*(7+12+5+8)-2,
		strings.Join(parts, ", "))
	return n + 2
}

// withoutFlowWarnings drops the flow checks' warnings (working_unheld,
// done_unmoved), which ride outside the reply budget as claim.take's
// warnings do (BAT-251 rulings).
func withoutFlowWarnings(ws []problem.Violation) []problem.Violation {
	var kept []problem.Violation
	for _, w := range ws {
		if w.Code != api.BehindUnheld && w.Code != api.BehindDone {
			kept = append(kept, w)
		}
	}
	return kept
}

// ackLenWithoutFlow is an acknowledgement's length with the flow checks'
// warnings taken out: the body as sent when it carries none.
func ackLenWithoutFlow(t testing.TB, body []byte) int {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatal(err)
	}
	raw, ok := m["warnings"]
	if !ok {
		return len(body)
	}
	var ws []problem.Violation
	if err := json.Unmarshal(raw, &ws); err != nil {
		t.Fatal(err)
	}
	kept := withoutFlowWarnings(ws)
	if len(kept) == len(ws) {
		return len(body)
	}
	if len(kept) == 0 {
		return len(body) - len(raw) - len(`,"warnings":`)
	}
	return len(body) - len(raw) + len(jsonOf(t, kept))
}
