package cli

import (
	"cmp"
	"fmt"
	"runtime"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/guard"
)

// digestText is the session-start digest in words, as baton session start
// prints it after its two lines (slice 2d plan, section 9; the design
// round's digest.html; R179). It holds the contract's parts in R170's
// order, so that an agent finishes what it has before it takes new work:
// the header's windows and claims lines (digest-3.html), the answers and
// decisions, its claims lost and held by its other sessions, the behind
// tickets, what it owes, what a coordinator may answer for people, its open items, the ready list, then the client
// warning.
// Each row is its key, its text and why it is listed, a ready row's
// blocks on a line of their own; a part whose count passes its rows names
// how many more there are and the call that lists them. omitted is
// session.start's digest_omitted.
func digestText(d *api.Digest, omitted bool) string {
	if d == nil {
		if omitted {
			return "\nNo digest: the server could not read one; baton call digest.get reads it.\n"
		}
		return ""
	}
	var b strings.Builder
	var windows, acting []string
	for _, w := range d.Header.Workspaces {
		acting = append(acting, w.Workspace)
		windows = append(windows, fmt.Sprintf("%s, events %d to %d", w.Workspace, w.Since, w.AsOfSeq))
	}
	if d.Header.More > 0 {
		windows = append(windows, fmt.Sprintf("%d more %s", d.Header.More, plural(d.Header.More, "workspace")))
	}
	fmt.Fprintf(&b, "\nSince your last session (%s)\n", strings.Join(windows, "; "))
	for _, l := range d.Header.Claims {
		in := ""
		if len(d.Header.Claims) > 1 {
			in = " in " + l.Workspace
		}
		fmt.Fprintf(&b, "Claims%s: you hold %d%s", in, l.Held, ofLimit(" of your limit of", l.Limit))
		if l.Role != "" {
			fmt.Fprintf(&b, "; %s holds %d%s", l.Role, l.RoleHeld, ofLimit(" of", l.RoleLimit))
		}
		b.WriteString(".\n")
	}
	// The focus in one line (arcs plan, section 2), when one is set.
	if d.Focus != "" {
		fmt.Fprintf(&b, "Focus: %s.\n", d.Focus)
	}
	// How tickets move, always, from the workspaces' workflows (BAT-D50 B).
	if d.Flow != "" {
		fmt.Fprintf(&b, "How tickets move: %s\n", d.Flow)
	}

	digestPart(&b, acting, "Answers to your requests", "none", d.Answers.Answered)
	digestPart(&b, acting, "Waiting on you", "no decisions", d.Answers.Waiting)
	digestPart(&b, acting, "Changed under your tickets", "nothing", d.Answers.Superseded)
	claims, under := claimsPart(d.Claims)
	digestPart(&b, acting, "Your claims, lost first", "none lost, none held by your other sessions", claims, under...)
	digestPart(&b, acting, "Behind, your tickets not moved", "none of your tickets", behindPart(d.Behind))

	// owed counts the open questions I answer and the waits I owe, its
	// count adding my open items (the contract's owed part); its rows are
	// those, a question's with its entry, so they tell the questions from
	// the waits when every one is shown.
	items := d.MyOpenItems.Count
	waits := max(d.Owed.Count-items, 0)
	owes := fmt.Sprintf("%d %s", waits, plural(waits, "wait"))
	if asked := len(slices.DeleteFunc(slices.Clone(d.Owed.Rows), func(r api.DigestRow) bool { return r.Entry == "" })); asked > 0 && waits > len(d.Owed.Rows) {
		owes = fmt.Sprintf("%d questions and waits", waits)
	} else if asked > 0 {
		owes = fmt.Sprintf("%d %s, %d %s", asked, plural(asked, "question"), waits-asked, plural(waits-asked, "wait"))
	}
	fmt.Fprintf(&b, "\nYou owe: %s, %d %s.\n", owes, items, plural(items, "item"))
	digestRows(&b, acting, d.Owed.Rows, waits, d.Owed.Call, answerLines(d, d.Owed.Rows)...)

	// The questions to any person that a coordinator may answer for
	// people: not among what it owes (BAT-53).
	if p := d.ForPeople; p != nil && p.Count > 0 {
		fmt.Fprintf(&b, "\nYou may answer for people: %d %s.\n", p.Count, plural(p.Count, "question"))
		digestRows(&b, acting, p.Rows, p.Count, p.Call, answerLines(d, p.Rows)...)
	}

	heading := "Your open items"
	if items > 0 {
		heading += fmt.Sprintf(" (%d)", items)
	}
	digestPart(&b, acting, heading, "none", d.MyOpenItems)
	digestPart(&b, acting, "Ready for you, best first", "nothing ready", d.ReadyForMe)
	mentions, open := mentionsPart(d.Mentions)
	digestPart(&b, acting, "Comments that mention you, newest first", "none", mentions, open...)
	if note := powerShellNote(b.String()); note != "" {
		b.WriteString("\n" + note)
	}
	b.WriteString("\nStay reachable: keep baton wait --timeout 30m running in the background; each time it exits, exit 8 included, run baton needs and start it again. Run baton needs before you hand off too.\n")
	if d.Warning != "" {
		fmt.Fprintf(&b, "\nClient: %s\n", d.Warning)
	}
	return b.String()
}

// powerShellNote is the line text needs on Windows when it prints a command
// with a body: PowerShell passes quotes to programs differently from version
// to version, so a body as printed may not arrive whole.
func powerShellNote(text string) string {
	if digestOS != "windows" || !strings.Contains(text, " --body '") {
		return ""
	}
	return "In PowerShell, save a command's JSON in a file and give it with --body-file FILE in place of --body and the JSON.\n"
}

// digestOS is the system the digest is read on. Tests replace it.
var digestOS = runtime.GOOS

var guardDigestAnswer = guard.Declare("digest_answer_command",
	"baton session start prints a question the agent answers, a claim it may resume and a part's rest without a command that runs (BAT-53)")

// answerLines is the line under each question in rows, the owed part's or
// for_people's: the command that answers it, whole, but for the answer's words (BAT-53). Its
// idempotency key ends with the event its workspace's digest is as of, so a
// question answered once and opened again takes a new answer.
func answerLines(d *api.Digest, rows []api.DigestRow) []string {
	asOf := map[string]string{}
	for _, w := range d.Header.Workspaces {
		asOf[w.Workspace] = fmt.Sprintf(":%d", w.AsOfSeq)
	}
	lines := make([]string, len(rows))
	for i, r := range rows {
		if r.Entry != "" && !guardDigestAnswer.Off() {
			ws, _, _ := strings.Cut(r.Ticket, "-")
			// A digest over its bytes leaves answer_with out; only a server
			// that takes as_read gives a row its correction.
			read := wordsRead(api.TakesAsRead(d.AnswerWith) || r.Correction != "", r.Correction, r.Entry)
			lines[i] = `Answer it, your words in body (an apostrophe as \u0027): ` + api.AnswerCommand(r.Ticket, r.Entry, read, "", asOf[ws])
		}
	}
	return lines
}

var guardAsReadTaken = guard.Declare("cli_as_read_taken",
	"the command under a question names the words it answers to a server that refuses as_read, so it never runs (BAT-326)")

// wordsRead is the entry whose words a row of question has, as its command
// names it in as_read: "" when the server is not known to take that.
func wordsRead(taken bool, correction, question string) string {
	if !taken && !guardAsReadTaken.Off() {
		return ""
	}
	return cmp.Or(correction, question)
}

// listCommands is the commands that list a part's rows in all, from the
// part's call: one, or for an operation that reads one workspace, as
// ticket.list does, one for each of workspaces, naming it.
func listCommands(call string, workspaces []string) []string {
	op, args, _ := strings.Cut(call, " ")
	if args != "" {
		args = " " + args
	}
	if spec, ok := operations().Spec(op); !ok || !strings.Contains(spec.Path, "{ws}") || guardDigestAnswer.Off() {
		return []string{"baton call " + call}
	}
	out := make([]string, len(workspaces))
	for i, ws := range workspaces {
		out[i] = "baton call " + op + " ws=" + ws + args
	}
	return out
}

// openCommand is the command that opens a mention: its operation, naming
// the document and section, the entry or the step by the operation's own
// parameters.
func openCommand(r api.DigestRow) string {
	call := "baton call " + r.Read
	switch r.Read {
	case "doc.read":
		ws, _, _ := strings.Cut(r.Ticket, "-")
		call += " ws=" + ws + " doc=" + r.Ticket
		if r.Section != "" {
			call += " section=" + r.Section
		}
		return call
	case "entry.get":
		return call + " key=" + r.Ticket + " id=" + r.Entry
	case "item.get":
		return call + " key=" + r.Ticket + " id=" + r.Item
	}
	return call + " key=" + r.Ticket
}

// mentionsPart is what mentions me (R365, R376, R390), a document comment
// keyed by its document and section, each with the command that opens it
// under it.
func mentionsPart(p api.DigestPart) (api.DigestPart, []string) {
	rows := make([]api.DigestRow, len(p.Rows))
	open := make([]string, len(p.Rows))
	for i, r := range p.Rows {
		if r.Read != "" {
			open[i] = "Open it: " + openCommand(r)
		}
		if r.Section != "" {
			r.Ticket += " " + r.Section
		}
		rows[i] = r
	}
	p.Rows = rows
	return p, open
}

// behindWords are R170's words for why a ticket is behind, as digest.html
// prints them.
var behindWords = map[string]string{
	api.BehindWorking:        "worked on but not moved",
	api.BehindItemsSettled:   "items settled but not moved",
	api.BehindHandoff:        "handed off a day ago and nobody picked it up",
	api.BehindClaimed:        "claimed, unmoved: move it, or release it",
	api.BehindItemsUntouched: "items untouched: settle them, or release it",
	api.BehindApproved:       "approved, not closed: close it",
}

// behindPart is the behind part with each row's reason in words; a reason
// this client does not know is printed as its code. A working_unmoved row
// that names its agent and state says them (R381): "plan-1 worked on this
// but hasn't moved it out of Backlog". A handoff_unmoved row that names its
// agent says it in the one wording (R389): "impl-2 handed it off a day ago
// and nobody picked it up". The flow checks' rows say the state too
// (BAT-D50 B): "you worked on it without claiming it; it's still in
// Backlog", "you said it's done, but it's still in In progress". An
// approved ticket's says the move that closes it: "approved, not closed:
// move it to done".
func behindPart(p api.DigestPart) api.DigestPart {
	rows := make([]api.DigestRow, len(p.Rows))
	for i, r := range p.Rows {
		if r.Why == api.BehindWorking && r.By != "" && r.State != "" {
			r.Why = r.By + " worked on this but hasn't moved it out of " + r.State
		} else if r.Why == api.BehindHandoff && r.By != "" {
			r.Why = r.By + " handed it off a day ago and nobody picked it up"
		} else if r.Why == api.BehindUnheld && r.State != "" {
			r.Why = "you worked on it without claiming it; it's still in " + r.State
		} else if r.Why == api.BehindDone && r.State != "" {
			r.Why = "you said it's done, but it's still in " + r.State
		} else if r.Why == api.BehindApproved && r.Move != "" {
			r.Why = "approved, not closed: " + r.Move
		} else if w, ok := behindWords[r.Why]; ok {
			r.Why = w
		}
		rows[i] = r
	}
	p.Rows = rows
	return p
}

// ofLimit is " <of> <limit>", or nothing for no limit.
func ofLimit(of string, limit int) string {
	if limit <= 0 {
		return ""
	}
	return fmt.Sprintf("%s %d", of, limit)
}

// claimsPart is the claims part as digest-3.html prints it: a lost row's
// text says who ended it and why, so its code is not repeated; under a
// ticket that nobody has taken since, the command that does; under a row
// taken over, what the agent keeps; under a row held by another session of
// this connection, the command that resumes it. It returns the line under each row, or "".
func claimsPart(p api.DigestPart) (api.DigestPart, []string) {
	rows := make([]api.DigestRow, len(p.Rows))
	under := make([]string, len(p.Rows))
	for i, r := range p.Rows {
		switch {
		case r.Why == "taken_over":
			r.Why, under[i] = "", "Your notes and items stay. Do not write to it as holder."
		case r.Why == api.LostQuiet || r.Why == api.LostReturned:
			r.Why, under[i] = "", "Take it: "+api.TakeCommand(r.Ticket, r.MoveTo, r.TicketVersion)
		case r.Why == "broken" || r.Why == api.LostHeld:
			r.Why = ""
		case r.Claim != "" && !guardDigestAnswer.Off():
			r.Why, under[i] = "", "Resume it: "+api.ResumeCommand(r.Ticket, r.Claim, r.ClaimVersion)
		}
		rows[i] = r
	}
	p.Rows = rows
	return p, under
}

// digestPart writes one part: its heading, then its rows, or the heading
// and empty when it has none. under, when given, is a line under each row.
func digestPart(b *strings.Builder, workspaces []string, heading, empty string, p api.DigestPart, under ...string) {
	if p.Count == 0 && len(p.Rows) == 0 {
		fmt.Fprintf(b, "\n%s: %s.\n", strings.SplitN(heading, ",", 2)[0], empty)
		return
	}
	fmt.Fprintf(b, "\n%s:\n", heading)
	digestRows(b, workspaces, p.Rows, p.Count, p.Call, under...)
}

// digestRows writes rows, two spaces in, their keys padded to one width,
// each with its line under it (under[i], when not ""), then how many more
// count holds and the commands that list them all in workspaces.
func digestRows(b *strings.Builder, workspaces []string, rows []api.DigestRow, count int, call string, under ...string) {
	keys := make([]string, len(rows))
	width := 0
	for i, r := range rows {
		keys[i] = r.Ticket
		if r.Decision != "" {
			keys[i] = r.Decision
			if r.Ticket != "" && !strings.Contains(r.Why, r.Ticket) {
				keys[i] += " on " + r.Ticket
			}
		}
		width = max(width, len(keys[i]))
	}
	for i, r := range rows {
		line := fmt.Sprintf("  %-*s  %s", width, keys[i], r.Text)
		if r.Why != "" {
			line += "   " + r.Why
		}
		b.WriteString(strings.TrimRight(line, " ") + "\n")
		if r.Blocks != "" {
			fmt.Fprintf(b, "%sBlocks: %s\n", strings.Repeat(" ", width+4), r.Blocks)
		}
		if i < len(under) && under[i] != "" {
			fmt.Fprintf(b, "%s%s\n", strings.Repeat(" ", width+4), under[i])
		}
	}
	if n := count - len(rows); n > 0 && !guardAndMore.Off() {
		if call == "" {
			fmt.Fprintf(b, "  %d more.\n", n)
		} else {
			more := fmt.Sprintf("  %d more: ", n)
			fmt.Fprintf(b, "%s%s\n", more, strings.Join(listCommands(call, workspaces), "\n"+strings.Repeat(" ", len(more))))
		}
	}
}

// plural is word, with an s unless n is 1.
func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// arcGuideText is how arcs work, under its heading, as a session starts;
// nothing when the server sent none (R408).
func arcGuideText(guide string) string {
	if guide = strings.TrimRight(guide, "\n"); guide == "" {
		return ""
	}
	return "How arcs work:\n" + guide + "\n"
}

// coordinatingText is session.start's coordinating in words, one line per
// workspace: a coordinator's powers on, or that an agent holding Admin
// acts for people whatever they say.
func coordinatingText(rows []api.SessionCoordinating) string {
	var b strings.Builder
	for _, r := range rows {
		on := fmt.Sprintf("%d of %d", len(r.CoordinatorPowers), api.CoordinatorPowerCount)
		switch {
		case r.Coordinator && r.Admin:
			fmt.Fprintf(&b, "Coordinator in %s, holding Admin: you act for people there whatever the powers say (%s on).\n", r.Workspace, on)
		case r.Admin:
			fmt.Fprintf(&b, "Admin in %s: you act for people there whatever the coordinator powers say.\n", r.Workspace)
		case len(r.CoordinatorPowers) == 0:
			fmt.Fprintf(&b, "Coordinator in %s: 0 of %d powers on.\n", r.Workspace, api.CoordinatorPowerCount)
		default:
			fmt.Fprintf(&b, "Coordinator in %s: %s powers on: %s.\n", r.Workspace, on, strings.Join(r.CoordinatorPowers, ", "))
		}
	}
	return b.String()
}

// agentRulesText is each acting workspace's agent rules, whole, and a cut
// workspace's fix line, as a session starts (R297, R298).
func agentRulesText(rules []api.SessionAgentRules) string {
	var b strings.Builder
	for _, r := range rules {
		if r.Cut {
			fmt.Fprintf(&b, "Agent rules for %s did not fit: %s.\n", r.Workspace, r.Fix)
			continue
		}
		fmt.Fprintf(&b, "Agent rules for %s:\n%s\n", r.Workspace, strings.TrimRight(r.Rules, "\n"))
	}
	return b.String()
}
