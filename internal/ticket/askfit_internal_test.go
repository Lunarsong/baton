package ticket

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"baton/internal/core"
	"baton/internal/mdref"
	"baton/internal/problem"
)

// TestAskFixQuotes (R297): a fix whose sentence holds an apostrophe
// still sends its JSON whole inside the shell's single quotes.
func TestAskFixQuotes(t *testing.T) {
	a := mdref.Ask{Sentence: "I'll merge it on Friday unless you say otherwise.", Addressee: "alice", Kind: mdref.AskDefault}
	_, body, _ := strings.Cut(askDetail(&core.Cmd{Now: 1}, "PA-7", "body", a.Sentence, a, 0, ""), "--body '")
	var v struct{ Question string }
	if body = strings.TrimSuffix(body, "'"); strings.Contains(body, "'") || json.Unmarshal([]byte(body), &v) != nil || v.Question != a.Sentence {
		t.Fatalf("the fix sends %q; want its JSON with no single quote, the question %q", body, a.Sentence)
	}
}

// TestAskFixSendsTheSentenceAsWritten (R311): a question's fix sends the
// asking sentence as the agent wrote it, its quotation marks and code
// spans whole, though the detector reads past them.
func TestAskFixSendsTheSentenceAsWritten(t *testing.T) {
	x := mdref.AskContext{People: map[string]bool{"alice": true}, TicketPerson: "alice"}
	for text, want := range map[string]string{
		`Should I rename "totals" to "sum" in the API?`:                            `Should I rename "totals" to "sum" in the API?`,
		"The suite is green. Should I run `go test -race ./...` before the merge?": "Should I run `go test -race ./...` before the merge?",
	} {
		asks := mdref.Asks(text, x)
		if len(asks) != 1 {
			t.Fatalf("Asks(%q) = %+v; want one ask", text, asks)
		}
		_, body, _ := strings.Cut(askDetail(&core.Cmd{Now: 1}, "PA-7", "body", text, asks[0], 0, ""), "--body '")
		var v struct{ Body string }
		if body = strings.TrimSuffix(body, "'"); json.Unmarshal([]byte(body), &v) != nil || v.Body != want {
			t.Errorf("the fix for %q sends %q; want the question's body %q", text, body, want)
		}
	}
}

// TestAskFixKeys (R310): each fix's idempotency key ends in six hex
// characters of the asking sentence's hash, so two asks on one ticket
// send two keys and one ask sends one; the reply to a person's question
// sends the agent's note as the answer, not the asking sentence.
func TestAskFixKeys(t *testing.T) {
	c := &core.Cmd{Now: 1}
	note := "The totals are right now. Is that what you meant?"
	key := func(a mdref.Ask) string {
		_, k, _ := strings.Cut(askDetail(c, "PA-7", "body", note, a, 0, ""), `"idempotency_key":"`)
		k, _, _ = strings.Cut(k, `"`)
		return k
	}
	for _, kind := range []string{mdref.AskQuestion, mdref.AskAnswer, mdref.AskDecision, mdref.AskDefault} {
		one := mdref.Ask{Sentence: "Is that what you meant?", Addressee: "alice", Kind: kind, Target: "e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"}
		two := one
		two.Sentence = "Should the invoice round too?"
		k1, again, k2 := key(one), key(one), key(two)
		if n := len(k1); k1 == k2 || k1 != again || n < 8 || k1[n-7] != ':' || strings.Trim(k1[n-6:], "0123456789abcdef") != "" {
			t.Errorf("%s fix keys %q and %q for two asks, %q for the first again; want each ending in six hex characters of its sentence's hash", kind, k1, k2, again)
		}
	}
	a := mdref.Ask{Sentence: "Is that what you meant?", Addressee: "alice", Kind: mdref.AskAnswer, Target: "e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"}
	_, body, _ := strings.Cut(askDetail(c, "PA-7", "body", note, a, 0, ""), "--body '")
	body, _, _ = strings.Cut(body, "'")
	var v struct{ Body string }
	if json.Unmarshal([]byte(body), &v) != nil || v.Body != note {
		t.Errorf("the reply's fix sends %q; want the note %q as the answer", body, note)
	}
}

// TestAskFixBounds (R299, R307): each ask_as_question fix's command, the
// question, the answer, the decision and the decision with a default,
// holds the asking sentence as the warning gives it, the ticket and the
// addressee, at ordinary lengths and at the schema's longest values (a
// 40-character handle, a 10-character workspace key with an 18-digit
// ticket number, a 160-character sentence): a fix has no length limit of
// its own. The decision with a default's idempotency key is the ticket
// number and a short suffix, apart from the decision's. Five asks give at
// most 3 warnings, the last saying how many more were found, in at most
// 1 KB, the first's command whole; five short ones give exactly 3. The
// bounds are R299's numbers, never the constants they pin.
func TestAskFixBounds(t *testing.T) {
	c := &core.Cmd{Now: 1791715443733}
	asks := strings.Repeat(" should the receipt round per line or per total, and which one do you want?", 3)
	command := func(detail string) string {
		i, j := strings.Index(detail, "baton call "), strings.LastIndex(detail, "'")
		if i < 0 || j < i {
			t.Fatalf("no command in %q", detail)
		}
		return detail[i : j+1]
	}
	target := "e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"
	for _, x := range []struct{ what, who, key, number string }{
		{"ordinary", "dev-1", "PA-12", "12"},
		{"longest", strings.Repeat("h", 40), "WS00000000-" + strings.Repeat("9", 18), strings.Repeat("9", 18)},
	} {
		var long []problem.Violation
		sentence, _ := core.CutText("@"+x.who+asks, askSentenceMax)
		for _, kind := range []string{mdref.AskQuestion, mdref.AskAnswer, mdref.AskDecision, mdref.AskDefault} {
			a := mdref.Ask{Sentence: "@" + x.who + asks, Addressee: x.who, Kind: kind}
			if kind == mdref.AskAnswer {
				a.Target = target
			}
			d := askDetail(c, x.key, "fields.stopped_because", a.Sentence, a, 2, "")
			f := command(d)
			t.Logf("%s %s: a %d-character fix, a %d-byte warning", x.what, kind, utf8.RuneCountInString(f), core.EncodedLen(d))
			if !strings.Contains(f, x.key) || (kind != mdref.AskAnswer && !strings.Contains(f, x.who)) || !strings.Contains(f, sentence) {
				t.Errorf("%s %s fix %q; want it naming %s and %s, with the asking sentence %q", x.what, kind, f, x.key, x.who, sentence)
			}
			switch key := `"idempotency_key":"` + x.number + `:def:`; {
			case kind == mdref.AskDefault && !strings.Contains(f, key):
				t.Errorf("%s default fix %q; want %s and the sentence's hash", x.what, f, key)
			case kind == mdref.AskDecision && !strings.Contains(f, `"idempotency_key":"`+x.key+`:decision:`):
				t.Errorf("%s decision fix %q; want the idempotency key %s:decision and the sentence's hash", x.what, f, x.key)
			}
			long = append(long, problem.Violation{Code: problem.CodeAskAsQuestion, Field: "fields.stopped_because", Detail: d})
		}
		long = append(long, long[0])
		got := FitAgentWarnings(long, AskWarningsMax)
		if n := core.EncodedLen(got); len(got) > 3 || n > 1024 || !strings.Contains(got[len(got)-1].Detail, "more found there") ||
			command(got[0].Detail) != command(long[0].Detail) {
			t.Errorf("%s: five asks gave %d warnings in %d bytes; want at most 3 in at most 1,024, the first's command whole, the last saying how many more",
				x.what, len(got), n)
		}
	}
	short := make([]problem.Violation, 5)
	for i := range short {
		short[i] = problem.Violation{Code: problem.CodeAskAsQuestion, Field: "body", Detail: "body asks dev-1 \"which one?\""}
	}
	if got := FitAgentWarnings(short, AskWarningsMax); len(got) != 3 || !strings.Contains(got[2].Detail, " 2 more found there") {
		t.Errorf("five short asks gave %+v; want 3, the last saying 2 more", got)
	}
}
