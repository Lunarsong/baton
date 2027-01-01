package redact

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/guard"
	"baton/internal/lint"
	"baton/internal/store"
)

var (
	guardKeptByRule = guard.Declare("redact_kept_by_rule",
		"redaction.apply says nothing of an active lint rule whose own pattern holds the words it took out, so the database keeps them there and nobody is told")
	guardKeptByAllow = guard.Declare("redact_kept_by_allow",
		"a redaction says nothing of an active allow entry made of the words it took out, so every member still reads them in the lint's allowed texts and nobody is told")
	guardAllowByID = guard.Declare("redact_allow_by_id",
		"a redaction names an allow entry by its text, so its answer, and the copy kept for a retry, hold the words it took out")
	guardKeptRemoved = guard.Declare("redact_kept_removed",
		"redaction.plan doesn't offer a removed lint rule or allow entry made of the words, which keeps them in its row, unless it holds the target's whole text")
)

// ruleLook is how long a redaction looks for what expressions match, while
// saves wait: one takes up to 20 ms for a document of 256 KB, a workspace may
// have any number, and a redaction takes 250 such texts. It is one time for
// all its rules and allow entries. Past it only literals are looked for, which
// takes less than a hundredth of that.
var ruleLook = time.Second

// lintKeeps are the rules and allow entries of a workspace whose pattern holds
// words of redacted texts: the active ones, which an admin edits, and the
// removed ones, whose pattern no operation changes, so each is a target of its
// own (R167).
type lintKeeps struct {
	rules   []string
	allow   []api.RedactionAllow
	removed []api.RedactionOccurrence
}

// keptByLint finds them, the removed ones only when asked: a rule made of a
// secret, to refuse it, keeps that secret in the database, and so does an allow
// entry made of an address, to let it pass. A pattern holds what it matches in
// a text when that is written out in it, as a literal's is and an expression
// for any key's is not; and it holds a text of RedactionOccurrenceMin
// characters or more that is a part of it. It reads the workspace's few rules
// and entries and no other row.
func keptByLint(ctx context.Context, q store.Queryer, ws int64, texts []string, removed bool) (lintKeeps, error) {
	var out lintKeeps
	if len(texts) == 0 {
		return out, nil
	}
	low := make([]string, len(texts))
	for i, t := range texts {
		low[i] = strings.ToLower(t)
	}
	until := time.Now().Add(ruleLook)
	look := func(table, state string, found func(id, rule, pattern string)) error {
		rows, err := q.QueryContext(ctx, `SELECT id, rule, kind, pattern FROM `+table+` WHERE workspace_id = ? AND state = ? ORDER BY rule, id`, ws, state)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, rule, kind, pattern string
			if err := rows.Scan(&id, &rule, &kind, &pattern); err != nil {
				return err
			}
			if holdsWords(kind, pattern, texts, low, until) {
				found(id, rule, pattern)
			}
		}
		return rows.Err()
	}
	if !guardKeptByRule.Off() {
		if err := look("lint_rule", "active", func(_, rule, _ string) { out.rules = append(out.rules, rule) }); err != nil {
			return out, err
		}
	}
	if !guardKeptByAllow.Off() {
		if err := look("lint_allow", "active", func(id, rule, pattern string) {
			if guardAllowByID.Off() {
				id = pattern
			}
			out.allow = append(out.allow, api.RedactionAllow{ID: id, Rule: rule})
		}); err != nil {
			return out, err
		}
	}
	if !removed || guardKeptRemoved.Off() {
		return out, nil
	}
	for _, table := range []string{"lint_rule", "lint_allow"} {
		if err := look(table, heldState[table], func(id, _, pattern string) {
			out.removed = append(out.removed, api.RedactionOccurrence{Object: table, ID: id, Field: "pattern", Span: []int{0, utf8.RuneCountInString(pattern)}})
		}); err != nil {
			return out, err
		}
	}
	return out, nil
}

// holdsWords says whether a rule's pattern holds words of texts, whose lower
// case is low; it looks for what an expression matches until until.
func holdsWords(kind, pattern string, texts, low []string, until time.Time) bool {
	own := strings.ToLower(pattern)
	for _, t := range low {
		if kind == lint.KindLiteral && strings.Contains(t, own) || strings.Contains(own, t) && utf8.RuneCountInString(t) >= api.RedactionOccurrenceMin {
			return true
		}
	}
	if kind == lint.KindLiteral || !time.Now().Before(until) {
		return false
	}
	re, err := lint.CompilePattern(kind, pattern)
	if err != nil {
		return false // an expression that never compiled matched nothing
	}
	// What an expression matches is written out in it with its marks escaped.
	own = strings.ReplaceAll(own, `\`, "")
	for _, t := range texts {
		if !time.Now().Before(until) {
			return false
		}
		for _, m := range re.FindAllString(t, -1) {
			if m != "" && strings.Contains(own, strings.ToLower(m)) {
				return true
			}
		}
	}
	return false
}
