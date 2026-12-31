package redact

import (
	"context"
	"strings"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/guard"
	"baton/internal/lint"
	"baton/internal/store"
)

var guardKeptByRule = guard.Declare("redact_kept_by_rule",
	"redaction.apply says nothing of an active lint rule whose own pattern holds the words it took out, so the database keeps them there and nobody is told")

// keptByRules names the workspace's active lint rules whose pattern holds
// words of the redacted texts, by rule: a rule made of a secret, to refuse it,
// keeps that secret in the database. A pattern holds what it matches in a text
// when that is written out in it, as a literal's is and an expression for any
// key's is not; and it holds a text of RedactionOccurrenceMin characters or
// more that is a part of it. It reads the workspace's few rules and no other
// row. A removed rule is a target of its own (R167).
func keptByRules(ctx context.Context, q store.Queryer, ws int64, texts []string) ([]string, error) {
	if len(texts) == 0 || guardKeptByRule.Off() {
		return nil, nil
	}
	low := make([]string, len(texts))
	for i, t := range texts {
		low[i] = strings.ToLower(t)
	}
	rows, err := q.QueryContext(ctx, `SELECT rule, kind, pattern FROM lint_rule WHERE workspace_id = ? AND state = 'active' ORDER BY rule`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var rule, kind, pattern string
		if err := rows.Scan(&rule, &kind, &pattern); err != nil {
			return nil, err
		}
		if holdsWords(kind, pattern, texts, low) {
			out = append(out, rule)
		}
	}
	return out, rows.Err()
}

// holdsWords says whether a rule's pattern holds words of texts, whose lower
// case is low.
func holdsWords(kind, pattern string, texts, low []string) bool {
	own := strings.ToLower(pattern)
	for _, t := range low {
		if kind == lint.KindLiteral && strings.Contains(t, own) || utf8.RuneCountInString(t) >= api.RedactionOccurrenceMin && strings.Contains(own, t) {
			return true
		}
	}
	if kind == lint.KindLiteral {
		return false
	}
	re, err := lint.CompilePattern(kind, pattern)
	if err != nil {
		return false // an expression that never compiled matched nothing
	}
	// What an expression matches is written out in it with its marks escaped.
	own = strings.ReplaceAll(own, `\`, "")
	for _, t := range texts {
		for _, m := range re.FindAllString(t, -1) {
			if m != "" && strings.Contains(own, strings.ToLower(m)) {
				return true
			}
		}
	}
	return false
}
