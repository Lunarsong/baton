package redact_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/redact"
	"baton/internal/store"
	"baton/internal/testenv"
)

// addRule adds a confidential rule to PA and answers what its edits send.
func addRule(t testing.TB, w *apitest.World, rule, kind, pattern string) *api.LintRuleAck {
	t.Helper()
	var out api.LintRuleAddOut
	w.Lead().Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": rule, "kind": kind, "pattern": pattern, "confidential": true,
		"reason": "A name", "idempotency_key": "add-" + rule}).WantStatus(t, http.StatusCreated).JSON(t, &out)
	return &out.Rule
}

// editRule gives the rule another pattern.
func editRule(t testing.TB, w *apitest.World, r *api.LintRuleAck, pattern string) {
	t.Helper()
	var out api.LintRuleUpdateOut
	w.Lead().Call("lint_rule.update", apitest.P{"ws": apitest.PA, "id": r.ID}, body{"pattern": pattern, "reason": "Another name",
		"expected_version": r.Version, "idempotency_key": fmt.Sprint("edit-", r.ID, r.Version)}).WantStatus(t, http.StatusOK).JSON(t, &out)
	*r = out.Rule
}

// The rules that a redaction names are edited after it was cleared, as it
// asks for: soon after, no byte of the database's file or its log holds the
// old patterns, and the redaction counts as not cleared until then
// (BAT-324). Nothing else that Baton keeps holds them: not the rules'
// events, a stored answer or a search copy. Guard rule_edit_owed.
func TestEditedRulesOldPatternLeavesTheFiles(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		w := apitest.New(t, store.SQLite)
		w.Store().SetClearLimits(store.ClearLimits{Hold: 5 * time.Minute})
		dsn := w.Store().DSN()
		targets := busyTicket(t, w, "Receipts")
		var rules []*api.LintRuleAck
		for i := range 8 {
			rules = append(rules, addRule(t, w, fmt.Sprint("name-", i), "literal", strings.ToLower(secret)+strings.Repeat(" of the ledger", i*3)))
		}
		clear := func() {
			t.Helper()
			w.Clock.Advance(time.Hour)
			w.RunJob(t, redact.JobClear)
			if n := one[int](t, w.Store().R, stillOwed); n != 0 {
				t.Fatalf("%d redactions are not cleared", n)
			}
		}
		redacts(t, w, "x", targets...)
		clear()
		for i, r := range rules {
			editRule(t, w, r, fmt.Sprint("quarterly", i))
		}
		for _, f := range []string{"fjörd", "fjord"} {
			if in := tablesHolding(t, w, store.SQLite, f); len(in) > 0 {
				t.Fatalf("after the edits, %s is in %v", f, in)
			}
		}
		if in := onDisk(t, dsn); len(in) == 0 {
			t.Fatal("before the clear, the files hold no old pattern: this shows nothing")
		}
		if n := one[int](t, w.Store().R, stillOwed); n != 1 {
			t.Errorf("%d redactions are said to be not cleared, want the one whose words the rules held", n)
		}
		clear()
		if in := onDisk(t, dsn); len(in) > 0 {
			t.Errorf("after the clear, %v", in)
		}
		w.Check(t)
		w.Audit(t)
	})
}

// A removed rule keeps its pattern in its row, so no clear would take it
// out: its pattern is redacted like any text, and then leaves the files.
func TestRemovedRulesPatternIsRedacted(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		w := apitest.New(t, store.SQLite)
		w.Store().SetClearLimits(store.ClearLimits{Hold: 5 * time.Minute})
		targets := busyTicket(t, w, "Receipts")
		r := addRule(t, w, "name", "literal", strings.ToLower(secret))
		redacts(t, w, "x", targets...)
		w.Clock.Advance(time.Hour)
		w.RunJob(t, redact.JobClear)
		was := clears(t, w)
		w.Lead().Call("lint_rule.remove", apitest.P{"ws": apitest.PA, "id": r.ID}, body{"reason": "Not needed", "expected_version": r.Version, "idempotency_key": "r"}).WantStatus(t, http.StatusOK)
		w.Clock.Advance(time.Hour)
		w.RunJob(t, redact.JobClear)
		if n := clears(t, w) - was; n != 0 || len(tablesHolding(t, w, store.SQLite, "fjörd")) == 0 {
			t.Errorf("%d clears after a rule was removed, want none: its row keeps the pattern", n)
		}
		redacts(t, w, "y", body{"object": "lint_rule", "id": r.ID, "field": "pattern"})
		w.Clock.Advance(time.Hour)
		w.RunJob(t, redact.JobClear)
		if in := onDisk(t, w.Store().DSN()); len(in) > 0 || one[int](t, w.Store().R, stillOwed) != 0 {
			t.Errorf("after the removed rule's pattern was redacted, %v", in)
		}
	})
}

// An edit of a rule's pattern owes a clear in a workspace that has redacted,
// whatever the redaction found in the rule, and so does an allow entry's. None
// follows an edit in a workspace that redacted nothing, and one that leaves
// the pattern as it is. On PostgreSQL nothing is owed or counted. Guards
// rule_edit_owed and rule_edit_pattern.
func TestWhichRuleEditsOweAClear(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		target := busyTicket(t, w, "Receipts")[0]
		owes := func(what string, want int) {
			t.Helper()
			var out api.WorkspaceStorageOut
			lead.Call("workspace.storage", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			if engine == store.Postgres {
				if out.OldText.State != api.OldTextServer || out.OldText.NotCleared != nil {
					t.Errorf("%s: %+v, want PostgreSQL's own state and no count", what, out.OldText)
				}
				if n := one[int](t, w.Store().R, "SELECT COUNT(*) FROM redaction WHERE again_seq IS NOT NULL OR again_first IS NOT NULL"); n != 0 {
					t.Errorf("%s: %d redactions are owed a clear", what, n)
				}
				return
			}
			edits := want
			if strings.HasPrefix(what, "the redaction") {
				edits = 0
			}
			if got := *out.OldText.NotCleared; got != want || out.OldText.RuleEdits != edits {
				t.Errorf("%s: %d redactions are not cleared, want %d; %d of them for an edit, want %d", what, got, want, out.OldText.RuleEdits, edits)
			}
			var all api.AdminStorageOut
			if lead.Call("admin.storage", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &all); *all.Database.NotCleared != want || all.Database.RuleEdits != edits {
				t.Errorf("%s: admin.storage says %+v", what, all.Database)
			}
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE redaction SET cleared_at = 1, again_first = NULL, again_seq = NULL"); err != nil {
				t.Fatal(err)
			}
		}
		name, more := addRule(t, w, "a-name", "literal", "fjörd"), addRule(t, w, "more", "literal", "never fjörd again")
		other := addRule(t, w, "other", "literal", "quillfeather")
		editRule(t, w, other, "featherquill")
		owes("with nothing redacted", 0)
		redacts(t, w, "x", target)
		owes("the redaction", 1)
		same := func(r *api.LintRuleAck, in body) {
			t.Helper()
			in["reason"], in["expected_version"] = "Said better", r.Version
			var out api.LintRuleUpdateOut
			lead.Call("lint_rule.update", apitest.P{"ws": apitest.PA, "id": r.ID}, in).WantStatus(t, http.StatusOK).JSON(t, &out)
			*r = out.Rule
		}
		same(name, body{})
		same(name, body{"pattern": "fjörd", "confidential": false})
		owes("why a rule is, and the same pattern", 0)
		editRule(t, w, name, "larkspur")
		owes("the rule that the redaction names", 1)
		editRule(t, w, more, "foxglove")
		owes("a rule that holds its words among others, which it can't name", 1)
		editRule(t, w, addRule(t, w, "later", "literal", "fjörd"), "marigold")
		owes("a rule added after the redaction", 1)

		var al api.LintAllowAddOut
		lead.Call("lint_allow.add", apitest.P{"ws": apitest.PA}, body{"rule": "other", "kind": "literal", "pattern": "larkspur lane", "reason": "A street", "idempotency_key": "al"}).
			WantStatus(t, http.StatusCreated).JSON(t, &al)
		allow := func(pattern string) {
			t.Helper()
			var out api.LintAllowUpdateOut
			lead.Call("lint_allow.update", apitest.P{"ws": apitest.PA, "id": al.Allow.ID}, body{"pattern": pattern, "reason": "A street", "expected_version": al.Allow.Version}).
				WantStatus(t, http.StatusOK).JSON(t, &out)
			al.Allow = out.Allow
		}
		allow("larkspur lane")
		owes("an allowed text left as it is", 0)
		allow("larkspur road")
		owes("an allowed text", 1)

		redacts(t, w, "y", busyTicket(t, w, "Ledger")[0])
		editRule(t, w, more, "campion")
		owes("the redaction itself, not cleared when a rule is edited", 1)
		var pb api.LintRuleAddOut
		lead.Call("lint_rule.add", apitest.P{"ws": apitest.PB}, body{"rule": "name", "kind": "literal", "pattern": "fjörd", "reason": "A name", "idempotency_key": "pb"}).
			WantStatus(t, http.StatusCreated).JSON(t, &pb)
		lead.Call("lint_rule.update", apitest.P{"ws": apitest.PB, "id": pb.Rule.ID}, body{"pattern": "larkspur", "reason": "Another", "expected_version": 1}).WantStatus(t, http.StatusOK)
		owes("a rule of another workspace, which has redacted nothing", 0)
		w.Check(t)
		w.Audit(t)
	})
}

// Ten edits in a row are one clear, some seconds after the last; edits that
// go on are cleared ten seconds after the first. Guard clear_together.
func TestRuleEditsClearedTogether(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		w := apitest.New(t, store.SQLite)
		w.Store().SetClearLimits(store.ClearLimits{Hold: 5 * time.Minute})
		target := busyTicket(t, w, "Receipts")[0]
		rules := []*api.LintRuleAck{addRule(t, w, "a", "literal", "fjörd"), addRule(t, w, "b", "literal", "fjörd of the ledger")}
		next := func(d time.Duration) {
			w.Clock.Advance(d)
			w.RunJob(t, redact.JobClear)
		}
		edits := func(n int, every time.Duration) {
			t.Helper()
			for i := range n {
				editRule(t, w, rules[i%2], fmt.Sprint("larkspur ", n, i))
				next(every)
			}
		}
		redacts(t, w, "x", target)
		next(time.Hour)
		next(time.Hour) // after the rest, however slow that clear was
		was := clears(t, w)
		edits(10, 900*time.Millisecond)
		if n := clears(t, w) - was; n != 0 {
			t.Fatalf("%d clears within nine seconds of the first edit, while they went on", n)
		}
		next(2 * time.Second)
		if n := clears(t, w) - was; n != 1 || one[int](t, w.Store().R, stillOwed) != 0 {
			t.Errorf("%d clears for ten edits, want 1; %d not cleared", n, one[int](t, w.Store().R, stillOwed))
		}
		next(time.Hour)
		edits(11, time.Second)
		if n := clears(t, w) - was; n != 2 {
			t.Errorf("%d clears once edits went on for eleven seconds, want 2", n)
		}
	})
}

// A rule edited while a reader keeps the log of a clear is not among what
// that clear reached, though it held the words of the same redaction: they
// count as in the files until the next. Guard clear_meanwhile.
func TestRuleEditedDuringAKeptLog(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		w := apitest.New(t, store.SQLite)
		w.Store().SetClearLimits(store.ClearLimits{Hold: 5 * time.Minute})
		targets := busyTicket(t, w, "Receipts")
		first := addRule(t, w, "first", "literal", strings.ToLower(secret))
		var later []*api.LintRuleAck
		for i := range 8 {
			later = append(later, addRule(t, w, fmt.Sprint("later-", i), "literal", strings.ToLower(secret)+strings.Repeat(" of the ledger", i*3)))
		}
		redacts(t, w, "x", targets...)
		w.Clock.Advance(time.Hour)
		w.RunJob(t, redact.JobClear)
		reader, err := w.OpenReadOnly(t).R.BeginTx(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Rollback()
		one[int](t, reader, "SELECT COUNT(*) FROM summary")
		editRule(t, w, first, "larkspur")
		w.Clock.Advance(time.Hour)
		w.RunJob(t, redact.JobClear)
		for i, r := range later {
			editRule(t, w, r, fmt.Sprint("foxglove", i))
		}
		reader.Rollback()
		w.RunJob(t, redact.JobClear)
		if n := one[int](t, w.Store().R, stillOwed); n != 1 || len(onDisk(t, w.Store().DSN())) == 0 {
			t.Errorf("%d redactions are not cleared, want the one whose words the later edits left; the files hold %v", n, onDisk(t, w.Store().DSN()))
		}
		w.Clock.Advance(time.Hour)
		w.RunJob(t, redact.JobClear)
		if n := one[int](t, w.Store().R, stillOwed); n != 0 || len(onDisk(t, w.Store().DSN())) > 0 {
			t.Errorf("after the next clear %d are not cleared; the files hold %v", n, onDisk(t, w.Store().DSN()))
		}
	})
}

// What a clear reached is read before the file is written anew, not after: a
// rule edited, or another text redacted, just after the writer is given back
// left its old text in the new file, so it is owed the next clear.
func TestWrittenRightAfterAClear(t *testing.T) {
	for name, write := range map[string]func(w *apitest.World, r *api.LintRuleAck, targets []any){
		"a rule is edited":         func(w *apitest.World, r *api.LintRuleAck, _ []any) { editRule(t, w, r, "larkspur") },
		"another text is redacted": func(w *apitest.World, _ *api.LintRuleAck, targets []any) { redacts(t, w, "y", targets...) },
	} {
		t.Run(name, func(t *testing.T) {
			w := apitest.New(t, store.SQLite)
			w.Store().SetClearLimits(store.ClearLimits{Hold: 5 * time.Minute})
			first, second := busyTicket(t, w, "Receipts"), busyTicket(t, w, "Ledger")
			r := addRule(t, w, "first", "literal", strings.ToLower(secret))
			redacts(t, w, "x", first...)
			w.Clock.Advance(time.Hour)
			wrote := false
			redact.AfterClear(t, func() { wrote = true; write(w, r, second) })
			w.RunJob(t, redact.JobClear)
			if n := one[int](t, w.Store().R, stillOwed); !wrote || n != 1 || len(onDisk(t, w.Store().DSN())) == 0 {
				t.Errorf("written during the clear: %v; %d redactions are not cleared, want the one written after it; the files hold %v", wrote, n, onDisk(t, w.Store().DSN()))
			}
			w.Clock.Advance(time.Hour)
			w.RunJob(t, redact.JobClear)
			if n := one[int](t, w.Store().R, stillOwed); n != 0 {
				t.Errorf("after the next clear %d are not cleared", n)
			}
			w.Check(t)
		})
	}
}
