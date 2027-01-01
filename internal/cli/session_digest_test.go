package cli_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/cli"
	"baton/internal/digest"
)

// baton session start --json prints the digest session.start answered: a
// digest raises its session's window, so a later digest.get starts where
// it ended, and this is the only read of the session's first window (slice
// 2d plan, sections 2 and 9).
func TestSessionStartPrintsDigest(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	r := mustRun(t, "--config-dir", cfg, "--json", "session", "start", "--role", "PA=implementer")
	var shown struct {
		Digest *api.Digest `json:"digest"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &shown); err != nil {
		t.Fatalf("session start --json: %v\n%s", err, r.stdout)
	}
	if shown.Digest == nil || len(shown.Digest.Header.Workspaces) != 1 || shown.Digest.Header.Workspaces[0].Workspace != "PA" {
		t.Fatalf("session start --json printed no digest: %s", r.stdout)
	}

	// Without --json, the digest follows the start's two lines, in words
	// (R179, B3I-G1).
	r = mustRun(t, "--config-dir", cfg, "--json=false", "session", "start", "--role", "PA=implementer", "--replace")
	lines := strings.Split(r.stdout, "\n")
	at := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "Since your last session (PA, events 0 to ") })
	if at < 3 || !strings.Contains(r.stdout, "\nYou owe: 0 waits, 0 items.\n") || !strings.Contains(r.stdout, "\nReady for you: nothing ready.\n") || !strings.Contains(r.stdout, "\nComments that mention you: none.\n") {
		t.Fatalf("session start printed no digest after its lines:\n%s", r.stdout)
	}
	if !strings.HasPrefix(lines[at-3], "Session ") || !strings.HasPrefix(lines[at-2], "Its token is stored") {
		t.Fatalf("the digest does not follow the start's two lines:\n%s", r.stdout)
	}
}

// TestSessionStartPrintsAgentRules: baton session start prints an agent's
// rules after the digest, each workspace's whole under its key and a cut
// workspace's fix line, and --json keeps them (R297, R298).
func TestSessionStartPrintsAgentRules(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	r := mustRun(t, "--config-dir", cfg, "--json=false", "session", "start", "--role", "PA=implementer")
	want := "\nReady for you: nothing ready.\n\nComments that mention you: none.\n\nStay reachable: keep baton wait --timeout 30m running in the background; each time it exits, exit 8 included, run baton needs and start it again. Run baton needs before you hand off too.\n" +
		"Agent rules for PA:\n- Ask with a question entry, never in a note.\n- Cite each picture in the decision.\n" +
		"Agent rules for PB did not fit: baton call config.get ws=PB gives its agent_rules whole.\n" +
		"How arcs work:\n- A plan is 3 to 8 outcome steps.\n"
	if !strings.HasSuffix(r.stdout, want) {
		t.Fatalf("session start printed no agent rules after its digest:\n%s", r.stdout)
	}
	r = mustRun(t, "--config-dir", cfg, "--json", "session", "start", "--role", "PA=implementer", "--replace")
	var shown struct {
		AgentRules []api.SessionAgentRules `json:"agent_rules"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &shown); err != nil || len(shown.AgentRules) != 2 || !shown.AgentRules[1].Cut {
		t.Fatalf("session start --json: agent_rules %+v (%v)\n%s", shown.AgentRules, err, r.stdout)
	}
}

// TestDigestText: the digest in words, as digest.html lays it out from the
// contract's shape: the windows, then each part in R170's order with its
// rows two spaces in, a ready row's blocks under its text, the waits and
// items owed apart, and for a part cut to its rows how many more there
// are and the call that lists them (guard cli_and_more).
func TestDigestText(t *testing.T) {
	d := &api.Digest{
		Header: api.DigestHeader{Workspaces: []api.DigestWindow{{Workspace: "PA", Since: 1088, AsOfSeq: 1131}, {Workspace: "PB", Since: 0, AsOfSeq: 9}}, More: 1,
			Claims: []api.DigestClaimsLine{{Workspace: "PA", Held: 2, Limit: 2, Role: "implementer", RoleHeld: 3, RoleLimit: 3}, {Workspace: "PB", Held: 1}}},
		// Slice 3's claims part (digest-3.html): lost rows say who and why,
		// a row another session holds names the call that resumes it.
		Claims: api.DigestPart{Rows: []api.DigestRow{
			{Ticket: "PA-12", Text: "you lost it: back in ready, quiet since 9 Oct 14:05 UTC", Why: "returned", MoveTo: "in-progress", TicketVersion: 9},
			{Ticket: "PA-13", Text: "quiet since 9 Oct 15:05 UTC, goes back to ready at 9 Oct 19:05", Why: "quiet"},
			{Ticket: "PA-14", Text: "you lost it, and impl-2 holds it since 9 Oct 15:20 UTC: nothing to take", Why: "held"},
			{Ticket: "PA-16", Text: `lost: lead took it over at 14:32, "No progress since 13:10."`, Why: "taken_over"},
			{Ticket: "PA-20", Text: `lost: lead broke your claim at 12:05, "Stalled."`, Why: "broken"},
			{Ticket: "PA-18", Text: "held by your session s_…7K2F, lease 11 min left", Why: "resume",
				Claim: "c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", ClaimVersion: 3},
			{Ticket: "PA-19", Text: "held by your session s_…8M3G, lease 9 min left", Why: "on another connection"},
		}, Count: 12, Call: "ticket.list claimed_by=me"},
		Answers: api.DigestAnswers{
			Answered:   api.DigestPart{Rows: []api.DigestRow{{Decision: "PA-D3", Ticket: "PA-12", Text: "B: Gift card first for now."}}, Count: 1, Call: "decision.list"},
			Waiting:    api.DigestPart{Rows: []api.DigestRow{}, Call: "needs.get"},
			Superseded: api.DigestPart{Rows: []api.DigestRow{{Decision: "PA-D11", Ticket: "PA-16", Text: "The last four digits only", Why: "about PA-16"}}, Count: 1},
		},
		// R170's words for each reason, working_unmoved's naming its agent and state (R381); a reason this client does not know keeps its code.
		Behind: api.DigestPart{Rows: []api.DigestRow{
			{Ticket: "PA-18", Text: "Refund path", Why: "handoff_unmoved", By: "impl-2"},
			{Ticket: "PA-20", Text: "Card wording", Why: "working_unmoved", By: "plan-1", State: "Backlog"},
			{Ticket: "PA-21", Text: "Export retry", Why: "items_settled_unmoved"},
			{Ticket: "PA-22", Text: "Receipt", Why: "later_reason"},
			{Ticket: "PA-7", Text: "Export", Why: "claimed_unmoved"},
			// BAT-D50 B's flow checks, each with the state it stands in.
			{Ticket: "PA-23", Text: "Totals", Why: "working_unheld", State: "Backlog"},
			{Ticket: "PA-24", Text: "Refunds", Why: "done_unmoved", State: "In progress"},
			// Approved and not closed (BAT-269).
			{Ticket: "PA-25", Text: "Split pay", Why: "approved_unmoved", Move: "move it to done"},
		}, Count: 8},
		Owed:        api.DigestPart{Rows: []api.DigestRow{{Ticket: "PA-9", Text: "Answer rev-1", Why: "unblock"}}, Count: 4, Call: "owed.list"},
		MyOpenItems: api.DigestPart{Rows: []api.DigestRow{{Ticket: "PA-16", Item: "i_31", Text: "Name the last four digits", Why: "role implementer"}}, Count: 3, Call: "owed.list section=unblock"},
		ReadyForMe: api.DigestPart{Rows: []api.DigestRow{
			{Ticket: "PA-16", Text: "Email a receipt", Why: "active, no open wait, assigned to me", Blocks: "to in-review: settle_items"},
			{Ticket: "PA-142", Text: "Save the card", Why: "ready, unassigned, role implementer"},
		}, Count: 7, Call: "ticket.list ready_for=me"},
		// R365: the document comments that mention me, each with the call
		// that opens its section.
		Mentions: api.DigestPart{Rows: []api.DigestRow{
			{Ticket: "PA-3", Comment: "dc_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", Section: "h3", Read: "doc.read", Text: "pat: @plan-1 the refund limit changed"},
		}, Count: 2, Call: "needs.get section=fyi"},
		Warning: "baton 1.0.3 is older than this server's 1.1.0",
		// The arcs step's focus line, after the claims lines.
		Focus: "Release 1.4: PA-20, PA-10 now; PA-30 paused",
		// How tickets move, after the focus line (BAT-D50 B).
		Flow: "Claim a ticket before you work on it.\nIn PB: Claim a ticket first.",
	}
	want := `
Since your last session (PA, events 1088 to 1131; PB, events 0 to 9; 1 more workspace)
Claims in PA: you hold 2 of your limit of 2; implementer holds 3 of 3.
Claims in PB: you hold 1.
Focus: Release 1.4: PA-20, PA-10 now; PA-30 paused.
How tickets move: Claim a ticket before you work on it.
In PB: Claim a ticket first.

Answers to your requests:
  PA-D3 on PA-12  B: Gift card first for now.

Waiting on you: no decisions.

Changed under your tickets:
  PA-D11  The last four digits only   about PA-16

Your claims, lost first:
  PA-12  you lost it: back in ready, quiet since 9 Oct 14:05 UTC
         Take it: baton call claim.take key=PA-12 --body '{"expected_version":9,"move_to":"in-progress"}'
  PA-13  quiet since 9 Oct 15:05 UTC, goes back to ready at 9 Oct 19:05
         Take it: baton call claim.take key=PA-13
  PA-14  you lost it, and impl-2 holds it since 9 Oct 15:20 UTC: nothing to take
  PA-16  lost: lead took it over at 14:32, "No progress since 13:10."
         Your notes and items stay. Do not write to it as holder.
  PA-20  lost: lead broke your claim at 12:05, "Stalled."
  PA-18  held by your session s_…7K2F, lease 11 min left
         Resume it: baton call claim.takeover key=PA-18 --body '{"expected_claim_id":"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y","expected_claim_version":3,"idempotency_key":"PA-18:resume:c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y:3","reason":"Resumed by my next session.","resume":true}'
  PA-19  held by your session s_…8M3G, lease 9 min left   on another connection
  5 more: baton call ticket.list ws=PA claimed_by=me
          baton call ticket.list ws=PB claimed_by=me

Behind, your tickets not moved:
  PA-18  Refund path   impl-2 handed it off a day ago and nobody picked it up
  PA-20  Card wording   plan-1 worked on this but hasn't moved it out of Backlog
  PA-21  Export retry   items settled but not moved
  PA-22  Receipt   later_reason
  PA-7   Export   claimed, unmoved: move it, or release it
  PA-23  Totals   you worked on it without claiming it; it's still in Backlog
  PA-24  Refunds   you said it's done, but it's still in In progress
  PA-25  Split pay   approved, not closed: move it to done

You owe: 1 wait, 3 items.
  PA-9  Answer rev-1   unblock

Your open items (3):
  PA-16  Name the last four digits   role implementer
  2 more: baton call owed.list section=unblock

Ready for you, best first:
  PA-16   Email a receipt   active, no open wait, assigned to me
          Blocks: to in-review: settle_items
  PA-142  Save the card   ready, unassigned, role implementer
  5 more: baton call ticket.list ws=PA ready_for=me
          baton call ticket.list ws=PB ready_for=me

Comments that mention you, newest first:
  PA-3 h3  pat: @plan-1 the refund limit changed
           Open it: baton call doc.read ws=PA doc=PA-3 section=h3
  1 more: baton call needs.get section=fyi

Stay reachable: keep baton wait --timeout 30m running in the background; each time it exits, exit 8 included, run baton needs and start it again. Run baton needs before you hand off too.

Client: baton 1.0.3 is older than this server's 1.1.0
`
	if got := cli.DigestText(d, false); got != want {
		t.Errorf("the digest in words:\n%s\nwant:\n%s", got, want)
	}
	if got := cli.DigestText(nil, true); !strings.Contains(got, "baton call digest.get") {
		t.Errorf("an omitted digest: %q", got)
	}
}

// TestDigestTextQuestions (BAT-228): You owe counts the open questions the
// agent answers as questions and the waits as waits, and, while its rows
// are cut, the two together.
func TestDigestTextQuestions(t *testing.T) {
	q := api.DigestRow{Ticket: "PA-1", Entry: "e_1", Read: "entry.get", Text: "lead: Who takes this?", Why: "answer, role coordinator"}
	w := api.DigestRow{Ticket: "PA-9", Text: "Answer rev-1", Why: "unblock"}
	for _, c := range []struct {
		rows  []api.DigestRow
		count int
		want  string
	}{
		{[]api.DigestRow{q, q, w}, 3, "\nYou owe: 2 questions, 1 wait, 0 items.\n"},
		{[]api.DigestRow{q, w, w, w, w}, 7, "\nYou owe: 7 questions and waits, 0 items.\n"},
		{[]api.DigestRow{w}, 1, "\nYou owe: 1 wait, 0 items.\n"},
	} {
		d := &api.Digest{Owed: api.DigestPart{Rows: c.rows, Count: c.count, Call: "owed.list"}}
		if got := cli.DigestText(d, false); !strings.Contains(got, c.want) {
			t.Errorf("%d owed rows of %d: %s\nwant %q", len(c.rows), c.count, got, c.want)
		}
	}
}

// TestDigestTextForPeople (BAT-53): the
// questions a coordinator may answer for people come after what it owes,
// outside its count, under words of their own, each with the command that
// answers it. An agent that may answer none reads nothing of them.
func TestDigestTextForPeople(t *testing.T) {
	row := func(entry string) api.DigestRow {
		return api.DigestRow{Ticket: "PA-1", Entry: entry, Read: "entry.get", Text: "pat, 09:00: Who signs off?", Why: "answer"}
	}
	d := &api.Digest{Header: api.DigestHeader{Workspaces: []api.DigestWindow{{Workspace: "PA", AsOfSeq: 7}}},
		Owed:      api.DigestPart{Rows: []api.DigestRow{row("e_1")}, Count: 1, Call: "owed.list"},
		ForPeople: &api.DigestPart{Rows: []api.DigestRow{row("e_2")}, Count: 2, Call: "needs.get section=answer"}}
	got := cli.DigestText(d, false)
	owes, people := strings.Index(got, "\nYou owe: 1 question, 0 waits, 0 items.\n"), strings.Index(got, "\nYou may answer for people: 2 questions.\n  PA-1  pat, 09:00: Who signs off?   answer\n")
	if owes < 0 || people < owes || !strings.Contains(got[max(people, 0):], `"target":"e_2"`) || strings.Contains(got[:max(people, 0)], "e_2") ||
		!strings.Contains(got, "  1 more: baton call needs.get section=answer\n") {
		t.Errorf("the digest of a coordinator:\n%s\nwant what it owes, then the 2 questions it may answer for people", got)
	}
	// Each names the words its row has (BAT-326): the question's own, or its
	// correction's. A server whose digest does not say fields.as_read refuses
	// it, so the commands name none there (guard cli_as_read_taken).
	d.AnswerWith = "entry.append type=answer fields.target=<entry>"
	if got := cli.DigestText(d, false); !strings.Contains(got, `"fields":{"target":"e_1"}`) || strings.Contains(got, "as_read") {
		t.Errorf("the commands for a server that does not take as_read:\n%s", got)
	}
	d.AnswerWith, d.ForPeople.Rows[0].Correction = api.AnswerWith("entry"), "e_3"
	if got := cli.DigestText(d, false); !strings.Contains(got, `{"as_read":"e_1","target":"e_1"}`) || !strings.Contains(got, `{"as_read":"e_3","target":"e_2"}`) {
		t.Errorf("the digest's commands do not name the words that its rows have:\n%s", got)
	}
	d.ForPeople = nil
	if got := cli.DigestText(d, false); strings.Contains(got, "people") {
		t.Errorf("the digest of an agent that answers none for people speaks of them:\n%s", got)
	}
}

// TestDigestTextPowerShell: on Windows, a digest that prints a command with
// a JSON body says once how to give it in PowerShell, which passes quotes
// on differently from version to version; one that prints none, and one on
// another system, says nothing of it.
func TestDigestTextPowerShell(t *testing.T) {
	const says = "\nIn PowerShell, save a command's JSON in a file and give it with --body-file FILE in place of --body and the JSON.\n"
	q := api.DigestRow{Ticket: "PA-1", Entry: "e_1", Read: "entry.get", Text: "lead: Who takes this?", Why: "answer"}
	c := api.DigestRow{Ticket: "PA-8", Text: "held by your session s_1", Why: digest.WhyResume, Claim: "c_1", ClaimVersion: 3}
	w := api.DigestRow{Ticket: "PA-9", Text: "Answer rev-1", Why: "unblock"}
	for _, x := range []struct {
		name, system string
		owed, claims []api.DigestRow
		want         int
	}{
		{"two questions and a claim, on Windows", "windows", []api.DigestRow{q, q}, []api.DigestRow{c}, 1},
		{"a claim, on Windows", "windows", nil, []api.DigestRow{c}, 1},
		{"a wait, on Windows", "windows", []api.DigestRow{w}, nil, 0},
		{"a question, on Linux", "linux", []api.DigestRow{q}, nil, 0},
	} {
		cli.SetDigestOS(t, x.system)
		d := &api.Digest{Owed: api.DigestPart{Rows: x.owed, Count: len(x.owed), Call: "owed.list"},
			Claims: api.DigestPart{Rows: x.claims, Count: len(x.claims), Call: "claim.list"}}
		if got := cli.DigestText(d, false); strings.Count(got, says) != x.want || strings.Count(got, "PowerShell") != x.want {
			t.Errorf("%s: the digest speaks of PowerShell %d times, want %d:\n%s", x.name, strings.Count(got, "PowerShell"), x.want, got)
		}
	}
}

// shellWords is line as a shell splits it: at spaces outside single quotes.
func shellWords(line string) (words []string) {
	in, word := false, ""
	for _, r := range line + " " {
		switch {
		case r == '\'':
			in = !in
		case r == ' ' && !in:
			if word != "" {
				words = append(words, word)
			}
			word = ""
		default:
			word += string(r)
		}
	}
	return words
}

// TestDigestTextCommands (BAT-53; guard digest_answer_command): baton call
// takes every command the digest prints, as printed, up to where it needs a
// server: with every part past its rows, in one workspace and in two, each
// of an operation it knows, with every parameter it must have and, for one
// that takes a body, a body of the operation's own fields. An answer's body
// names its question, leaves the words to the agent and has a key of this
// digest's own, by the event it is as of.
func TestDigestTextCommands(t *testing.T) {
	const q, e, i, c = "e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", "e_01JA6Z2C3D4E5F6G7H8J9K0M1N", "i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", "c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"
	more := func(call string, rows ...api.DigestRow) api.DigestPart {
		return api.DigestPart{Rows: rows, Count: 9, Call: call}
	}
	row := api.DigestRow{Ticket: "PA-7", Text: "Export"}
	d := &api.Digest{
		AnswerWith: digest.AnswerWith,
		Header:     api.DigestHeader{Workspaces: []api.DigestWindow{{Workspace: "PA", AsOfSeq: 1131}}},
		Answers: api.DigestAnswers{Answered: more(digest.CallAnswered, row), Waiting: more(digest.CallWaiting, row),
			Superseded: more(digest.CallSuperseded, row)},
		PassedOn: more(digest.CallPassedOn, row), Behind: more(digest.CallBehind, row), MyOpenItems: more(digest.CallItems, row), ReadyForMe: more(digest.CallReady, row),
		Claims: more(digest.CallClaims, api.DigestRow{Ticket: "PA-8", Text: "held by your session s_…7K2F", Why: digest.WhyResume, Claim: c, ClaimVersion: 3}),
		Owed: more(digest.CallOwed, api.DigestRow{Ticket: "PA-1", Entry: q, Read: "entry.get", Text: "lead, 14:20: Who takes this?", Why: "answer, role coordinator"},
			api.DigestRow{Ticket: "PA-9", Text: "Answer rev-1", Why: "unblock"}),
		ForPeople: &api.DigestPart{Rows: []api.DigestRow{{Ticket: "PA-2", Entry: e, Read: "entry.get", Text: "pat, 14:21: Who signs off?", Why: "answer"}}, Count: 9, Call: digest.CallForPeople},
		Mentions: more(digest.CallMentions,
			api.DigestRow{Ticket: "PA-3", Comment: "dc_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", Section: "h3", Read: "doc.read", Text: "pat: @impl-1 the limit changed"},
			api.DigestRow{Ticket: "PA-4", Entry: e, Read: "entry.get", Text: "pat: @impl-1 a new column"},
			api.DigestRow{Ticket: "PA-5", Section: "notes", Read: "summary.get", Text: "pat: @impl-1 owns this"},
			api.DigestRow{Ticket: "PA-6", Item: i, Read: "item.get", Text: "pat in “Export”: @impl-1 checks it"}),
	}
	d.Owed.Count += d.MyOpenItems.Count // owed counts the open items too
	got := cli.DigestText(d, false)
	for _, want := range []string{
		"  PA-1  lead, 14:20: Who takes this?   answer, role coordinator\n" +
			"        Answer it, your words in body (an apostrophe as \\u0027): baton call entry.append key=PA-1 --body '{\"body\":\"\",\"fields\":{\"as_read\":\"" + q + "\",\"target\":\"" + q +
			"\"},\"idempotency_key\":\"PA-1:answer:" + q + ":1131\",\"type\":\"answer\"}'\n" +
			"  PA-9  Answer rev-1   unblock\n",
		"Open it: baton call doc.read ws=PA doc=PA-3 section=h3\n",
		"Open it: baton call entry.get key=PA-4 id=" + e + "\n",
		"Open it: baton call summary.get key=PA-5\n",
		"Open it: baton call item.get key=PA-6 id=" + i + "\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the digest lacks %q:\n%s", want, got)
		}
	}
	nowhere := newConfigDir(t)
	for _, c := range []struct {
		workspaces []api.DigestWindow
		commands   int
	}{{d.Header.Workspaces, 18}, {append(d.Header.Workspaces, api.DigestWindow{Workspace: "PB", AsOfSeq: 9}), 21}} {
		d.Header.Workspaces = c.workspaces
		n := 0
		for _, text := range []string{cli.DigestText(d, false), cli.DigestText(nil, true)} {
			for _, line := range strings.Split(text, "\n") {
				_, call, ok := strings.Cut(line, "baton call ")
				if !ok {
					continue
				}
				n++
				call, _, _ = strings.Cut(call, " reads it.")
				words := shellWords(call)
				if r := run(t, append([]string{"--config-dir", nowhere, "call"}, words...)...); r.code == 0 || !strings.Contains(r.stderr, "no server") {
					t.Errorf("%d workspaces: baton call refuses the digest's %q: exit %d, %s", len(c.workspaces), line, r.code, r.stderr)
				}
				if err := cli.CheckBody(words); err != nil {
					t.Errorf("%q: %v", line, err)
				}
			}
		}
		if n != c.commands {
			t.Errorf("%d workspaces: %d commands, want %d:\n%s", len(c.workspaces), n, c.commands, cli.DigestText(d, false))
		}
	}
}
