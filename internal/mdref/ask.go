package mdref

import (
	"regexp"
	"strings"
)

// Asks (R297, R310, R311). An agent's note, hand-off or summary that asks
// a person something asks where nobody answers: a question entry or a
// decision is where a person answers. An ask is a sentence ending in "?"
// that names a person of the workspace by @handle, or, on a ticket a
// person filed or is assigned, speaks to the reader ("you", "your") or
// offers to act ("Should I…?", "Shall I…?", "Can I…?", "Could I…?", "Is
// it OK to…?", "Is that OK?", "Want me to…?"). A sentence that asks for
// word ("Let me know…", "please confirm") asks too, and one that goes
// ahead unless a person says otherwise ("unless you say otherwise", "if
// nobody objects", "if there are no objections", "unless you'd rather")
// asks with a default. Words in code spans, fences, quotes (straight or
// curly, single or double, or a blockquote) and web addresses don't
// count; a sentence that names only agents, or opens with an agent's
// @handle, asks an agent; and a question the next sentence answers ("Yes:
// …", "No, …", or one opening with Only, None, Not, Just, All, Both,
// Neither or Either) is the report's own. The ask carries its sentence as
// written: quotes and code are blanked only to find it.

// AskContext is what the detector knows of a text's workspace and ticket.
type AskContext struct {
	// People are the handles of the workspace's people.
	People map[string]bool
	// TicketPerson is the person "you" speaks to on the text's ticket: one
	// it is assigned to, else the one who filed it; empty when no person
	// did either.
	TicketPerson string
	// OpenBy maps a person to the id of their open question on the ticket.
	OpenBy map[string]string
	// Plain is a text that is not Markdown, as a document comment is
	// (R390, R393): a handle between backticks is a mention, so it names
	// whom a sentence asks.
	Plain bool
}

// The kinds of ask, each with its own fix.
const (
	AskQuestion = "question" // a question entry addressed to the person
	AskDecision = "decision" // a decision with the options it offers
	AskDefault  = "default"  // a decision with a default option and a deadline
	AskAnswer   = "answer"   // an answer to the person's open question
)

// Ask is one sentence that asks a person.
type Ask struct {
	// Sentence is the asking sentence as written, on one line.
	Sentence  string
	Addressee string
	Kind      string
	// Target is the open question an answer answers, and Corrected that it
	// has a correction, or had one: the caller's to say.
	Target    string
	Corrected bool
}

var (
	askQuote  = regexp.MustCompile(`(?m)^ {0,3}>.*$`)
	askBlock  = regexp.MustCompile(`^ {0,3}([-*+] |[0-9]{1,3}[.)] |#{1,6}( |$)|>|\|)`)
	askAlone  = regexp.MustCompile(`^ {0,3}(#{1,6}( |$)|\|)`)
	askQuoted = regexp.MustCompile("\"(?:[^\"\n]|\n[^\"\n])*\"|“(?:[^”\n]|\n[^”\n])*”|‘[^’\n]*’")
	// askSingle is a quotation in straight single quotes: the opening one
	// after a space or a bracket, so an apostrophe (I'll, you'd) opens none.
	askSingle = regexp.MustCompile(`(?m)(?:^|[\s(\[])'[^\s'][^'\n]*'`)
	// askSelf offers to act; askPlease asks for word; askGoAhead goes
	// ahead unless a person stops it (R310, R311).
	askSelf    = regexp.MustCompile(`(?i)\b((should|shall|can|could) I|is it (ok|okay|all right|alright) (to|if)|is (that|this) (ok|okay|all right|alright)|want me to)\b`)
	askPlease  = regexp.MustCompile(`(?i)\b(let me know|please confirm)\b`)
	askGoAhead = regexp.MustCompile(`(?i)\bif (nobody|no one|no-one|none of you) (objects?|minds?)\b|\bif there(['’]s| is| are) no objections?\b|\bunless you(['’]d| would) (rather|prefer)\b`)
	// askAnswered opens a sentence that answers the question before it:
	// Yes or No as a word of its own, or a short answer's first word (R311).
	askAnswered = regexp.MustCompile(`(?i)^[\s|>]*((yes|no)\b\s*([:,.;!|—–-]|$)|(only|none|not|just|all|both|neither|either)\b)`)
	// askBreak is a line break inside a sentence, with its indents.
	askBreak = regexp.MustCompile(`\s*\n\s*`)
	// askOpener is the @handle a sentence opens with, after a list marker,
	// whatever its capitals (R417).
	askOpener   = regexp.MustCompile(`^(?:[-*+>|#]+ *|[0-9]{1,3}[.)] +)*@([A-Za-z0-9](?:[A-Za-z0-9._-]{0,38}[A-Za-z0-9])?)`)
	askAddress  = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.\-]*://[^\s<>()]+|<[^>\s]+>`)
	askNumbered = regexp.MustCompile(`(?m)^ {0,3}[0-9]{1,3}[.)] +\S`)
	askYou      = regexp.MustCompile(`(?i)\b(you|your|yours)\b`)
	askOr       = regexp.MustCompile(`(?i)\bor\b`)
	// askChoose asks the reader to choose among the numbered items just
	// before it; steps done before a yes/no question offer no choice.
	askChoose = regexp.MustCompile(`(?i)\b(which|either|prefer|pick|choose)\b`)
	// askOrNot is "or not", which offers no choice (BAT-227); askYesAll
	// asks for a yes to every item listed; askPrefer asks which the reader
	// prefers.
	askOrNot = regexp.MustCompile(`(?i)\bor not\b`)
	// askCue asks the reader to choose: "A or B?" offers a choice only
	// with one ("Should it round per line or per cart?"), not when it asks
	// for information ("Did it fail on sqlite or on postgres?").
	askCue = regexp.MustCompile(`(?i)\b(should|shall|want|prefer|rather|which|pick|choose|go with|would you like|do you want)\b`)
	// askPickOne asks which of the numbered items before it to choose:
	// "either" only with an "or" after it, so "Can either of you check?"
	// after a list of steps chooses nothing. askTell asks which in an
	// imperative ("Tell me which layout you prefer.").
	askPickOne = regexp.MustCompile(`(?i)\b(which|prefer|pick|choose)\b|\beither\b[^.?!]*\bor\b`)
	askTell    = regexp.MustCompile(`(?i)\b(tell (me|us)|let (me|us) know),? which\b`)
	askYesAll  = regexp.MustCompile(`(?i)\b(yes|ok|okay) to (all|both|each|every)\b`)
	askPrefer  = regexp.MustCompile(`(?i)\bwhich\b[^.?!]*\byou\b[^.?!]*\b(prefer|rather|pick|choose)\b`)
	askUnless  = regexp.MustCompile(`(?i)\bunless\b[^.?!]*\b(you|anyone|anybody|someone|somebody|told|hear)\b[^.?!]*\b(otherwise|objects?|object|stops? me|says? so)\b`)
)

// MayAsk says markdown may hold an ask: a "?", or words that ask for
// word or go ahead unless a person says otherwise. Asks finds none in a
// text it rules out, so a caller need look up nothing for that text.
func MayAsk(markdown string) bool {
	return strings.Contains(markdown, "?") || askUnless.MatchString(markdown) || askGoAhead.MatchString(markdown) || askPlease.MatchString(markdown)
}

// Asks returns the asks of markdown an agent wrote, in order.
func Asks(markdown string, x AskContext) []Ask {
	if !MayAsk(markdown) {
		return nil
	}
	mentioned := Mentions
	if x.Plain {
		// Plain text has no code: a handle between backticks names whom
		// it asks, as the comment shows it linked.
		mentioned = PlainMentions
	}
	all := sentences(string(blanked(markdown, x.Plain)))
	var out []Ask
	for i, sn := range all {
		s := sn.text
		asks := strings.HasSuffix(strings.TrimRight(s, "*_)'’ "), "?") && (i+1 == len(all) || !askAnswered.MatchString(all[i+1].text))
		unless := askUnless.MatchString(s) || askGoAhead.MatchString(s)
		please := askPlease.MatchString(s)
		if !asks && !unless && !please {
			continue
		}
		if m := askOpener.FindStringSubmatch(s); m != nil && !x.People[strings.ToLower(m[1])] {
			continue
		}
		to := ""
		named := mentioned(s)
		for _, h := range named {
			if x.People[h] {
				to = h
				break
			}
		}
		if to == "" {
			if len(named) > 0 || x.TicketPerson == "" || (!unless && !please && !askYou.MatchString(s) && !askSelf.MatchString(s)) {
				continue
			}
			to = x.TicketPerson
		}
		// The sentence's bytes in markdown: blanking kept every offset.
		raw := strings.TrimSpace(askBreak.ReplaceAllString(markdown[sn.start:sn.end], " "))
		a := Ask{Sentence: raw, Addressee: to, Kind: AskQuestion}
		switch {
		case x.OpenBy[to] != "":
			a.Kind, a.Target = AskAnswer, x.OpenBy[to]
		case unless:
			a.Kind = AskDefault
		case offersChoice(sn, s):
			a.Kind = AskDecision
		}
		out = append(out, a)
	}
	return out
}

// offersChoice says sentence sn, s its text, offers a choice: two or more
// numbered options follow it, or it follows two or more and asks which to
// choose, or it asks "A or B".
func offersChoice(sn sentence, s string) bool {
	return sn.options >= 2 || (sn.before >= 2 && askChoose.MatchString(s)) || askOr.MatchString(s)
}

// blanked is markdown with what never asks turned to spaces, every offset
// kept: code (none in plain text, which is not Markdown), quotes and web
// addresses.
func blanked(markdown string, plain bool) []byte {
	b := []byte(markdown)
	if !plain {
		for _, r := range Code(markdown) {
			blank(b[r[0]:r[1]])
		}
	}
	for _, re := range []*regexp.Regexp{askQuote, askQuoted, askSingle, askAddress} {
		for _, r := range re.FindAllIndex(b, -1) {
			blank(b[r[0]:r[1]])
		}
	}
	return b
}

// Choices (BAT-227) are the sentences of a question entry's body, as
// written, that offer the one asked a choice, which a decision asks where
// a person chooses: a question followed by two or more numbered options,
// or one after them that asks which to choose ("either" only with an
// "or" after it); one that asks "A or B?" with a word that asks to choose
// (askCue), not "or not?"; one that asks "yes to all?"; or one that asks
// which they prefer, a question or after "tell me" or "let me know". Code, quotes and web addresses don't count, as in Asks, and a
// question the next sentence answers is the asker's own.
func Choices(markdown string) []string {
	if !strings.Contains(markdown, "?") && !askPrefer.MatchString(markdown) {
		return nil
	}
	all := sentences(string(blanked(markdown, false)))
	var out []string
	for i, sn := range all {
		s := sn.text
		question := strings.HasSuffix(strings.TrimRight(s, "*_)'’ "), "?")
		if question && i+1 < len(all) && askAnswered.MatchString(all[i+1].text) {
			continue
		}
		either := askOrNot.ReplaceAllString(s, " ")
		offers := sn.options >= 2 || (sn.before >= 2 && askPickOne.MatchString(either)) || askOr.MatchString(either) && askCue.MatchString(either)
		prefer := askPrefer.MatchString(s) && (question || askTell.MatchString(s))
		if question && (offers || askYesAll.MatchString(s)) || prefer {
			out = append(out, strings.TrimSpace(askBreak.ReplaceAllString(markdown[sn.start:sn.end], " ")))
		}
	}
	return out
}

// blank turns b's bytes to spaces, keeping its line breaks.
func blank(b []byte) {
	for i, c := range b {
		if c != '\n' {
			b[i] = ' '
		}
	}
}

// sentence is one sentence of a text, where it lies in the text, how many
// numbered items follow it as its options, and how many the numbered list
// just before it holds.
type sentence struct {
	text       string
	start, end int
	options    int
	before     int
}

// sentences splits text into its sentences: each ends at ".", "!" or
// "?" before a space, at "?)", or at its paragraph's end. A paragraph's
// lines join, as Markdown reads a soft line break; a blank line, a list
// item, a heading, a quote or a table row starts another, and a heading
// or a table row stands alone. The numbered items that follow a
// paragraph, blank lines apart, are its last sentence's options, and
// those a paragraph follows, blank lines apart, are counted as before its
// first sentence.
func sentences(text string) []sentence {
	var out []sentence
	// at is where the paragraph starts in text; its lines join with one
	// space for their one line break, so a place in it is at plus its own.
	at := 0
	add := func(s string, from int) {
		if t := strings.Join(strings.Fields(s), " "); t != "" {
			out = append(out, sentence{text: t, start: at + from, end: at + from + len(s)})
		}
	}
	var para []string
	// run counts the numbered items of the list in progress; prior is
	// that count for the paragraph that follows the list.
	item, last, run, prior := false, -1, 0, 0
	flush := func() {
		line := strings.Join(para, " ")
		para = nil
		n, start := len(out), 0
		for i := 0; i < len(line); i++ {
			c, end := line[i], i+1
			switch {
			case c == '?' && end < len(line) && line[end] == ')':
				end++
			case (c == '.' || c == '!' || c == '?') && (end == len(line) || line[end] == ' ' || line[end] == '\t'):
			default:
				continue
			}
			add(line[start:end], start)
			start, i = end, end-1
		}
		add(line[start:], start)
		if !item && len(out) > n {
			out[n].before = prior
			last = len(out) - 1
		}
		prior = 0
	}
	next := 0
	for _, line := range strings.Split(text, "\n") {
		here := next
		next += len(line) + 1
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		if askBlock.MatchString(line) {
			flush()
			if item = askNumbered.MatchString(line); !item {
				last, run = -1, 0
			} else if run++; last >= 0 {
				out[last].options++
			}
		} else if len(para) == 0 {
			if item {
				prior = run
			}
			item, last, run = false, -1, 0
		}
		if len(para) == 0 {
			at = here
		}
		para = append(para, line)
		if askAlone.MatchString(line) {
			flush()
		}
	}
	flush()
	return out
}
