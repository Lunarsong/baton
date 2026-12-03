package decision

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/guard"
	"baton/internal/problem"
)

// A question cut short (BAT-119). decision.raise, and decision.amend when
// it changes the question, answer with a question_cut warning on question
// when the question does not end with a question mark (closing quotes or
// brackets may follow it), and say it looks cut when it is at its
// 300-character limit and ends mid-word, as a question some tool trimmed
// to fit does. Its detail ends with api.QuestionFix: the background
// belongs in fields.context. It never refuses, agent_checks refuse
// included, and it warns people and agents alike.

var guardQuestionCut = guard.Declare("decision_question_cut",
	"a decision raised or amended with a question that does not end with a question mark, or that is cut mid-word at its limit, carries no question_cut warning")

// WarnQuestionCut is the warning of a question that looks cut short.
const WarnQuestionCut = "question_cut"

// questionMax is the question's limit in characters, as the schema counts
// them (api.DecisionRaiseBody.Question).
const questionMax = 300

// questionMarks end a question: "?", the full-width and Arabic marks, the
// interrobang and the question mark emoji; questionClosers, Markdown's
// emphasis among them, and spaces may follow the mark.
const (
	questionMarks   = "?？؟‽❓"
	questionClosers = `"')]}»”’*」）`
)

// questionCut is q's question_cut warning, or nil.
func questionCut(q string) []problem.Violation {
	if guardQuestionCut.Off() {
		return nil
	}
	last, _ := utf8.DecodeLastRuneInString(q)
	if utf8.RuneCountInString(q) >= questionMax && (unicode.IsLetter(last) || unicode.IsDigit(last)) {
		return []problem.Violation{{Code: WarnQuestionCut, Field: "question",
			Detail: fmt.Sprintf("The question is %d characters, the limit, and ends mid-word, so it looks cut. ", questionMax) + api.QuestionFix}}
	}
	end, _ := utf8.DecodeLastRuneInString(strings.TrimRightFunc(q, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(questionClosers, r)
	}))
	if !strings.ContainsRune(questionMarks, end) {
		return []problem.Violation{{Code: WarnQuestionCut, Field: "question",
			Detail: `The question does not end with "?", so it may be cut. ` + api.QuestionFix}}
	}
	return nil
}
