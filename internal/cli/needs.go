package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"baton/internal/api"
	"baton/internal/client"
	"baton/internal/guard"
)

var (
	guardNeedsSave = guard.Declare("cli_needs_save",
		"baton needs saves its place before it prints, so news a failed write loses is never shown again")
	guardNeedsUnread = guard.Declare("cli_needs_unread",
		"baton needs exits 8, nothing new or waiting, though a busy server left a part of the answer unread")
	guardNeedsOwnPlace = guard.Declare("cli_needs_own_place",
		"baton needs keeps one place for every session and agent of a configuration directory, so what one was shown is never shown to another")
	guardNeedsResult = guard.Declare("cli_needs_result",
		"baton needs gives a wait on the reader the command that reads it, not the one that sends its result and closes it")
)

const (
	// needsCursorsFile holds baton needs' places, one per session name,
	// beside baton wait's.
	needsCursorsFile = "needs-cursors.json"
	// newsShown is how many news rows one run prints before a count, and
	// newsPage the most one call asks for.
	newsShown = 100
	newsPage  = 50
	// besideWidth is the longest text a row's command stands beside; past
	// it the command goes on a line of its own.
	besideWidth = 39
)

// newNeeds is `baton needs`.
func newNeeds(g *Globals) *cobra.Command {
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "needs [--timeout DURATION]",
		Short: "Show what is new for this agent and what waits on it, and exit",
		Long: `Show what happened to this agent's own things since the last run, and what
waits on it now, in every workspace its session acts in. It never waits: run
it once you start baton wait, each time that exits, and before you hand off.

  News            your decision was answered, your question got an answer,
                  your wait closed, you lost a claim. Each is shown once.
  Waiting on you  decisions, approvals, questions, waits and reviews, your
                  claims about to lapse and your tickets left unmoved. Each
                  is shown until it is handled; "new" marks one that began
                  since the last run.
  Your open questions
                  a reply that did not answer yours: a note, a status, a
                  finding. Shown once, and only when there is one.
  FYI             what mentions you, until you mark it read.

Under or beside each row is the command that acts on it or reads it. It
prints this text off a terminal too.

It keeps its place in the configuration directory, one for each session name
(--session), and saves it only after the rows are printed: news a failed
write loses is shown again. The first run starts where this session's digest
last read. It prints up to ` + strconv.Itoa(newsShown) + ` news rows, then says how many are left; running
it again goes on from there.

With --json given it prints the server's answer to one needs.get as it came
instead, with at most ` + strconv.Itoa(api.NewsRows) + ` news rows; more, in the news section, counts those left, which the
next run gives. The answer lists your first few open questions: a reply to
one past those is new until a run without --json.

It sends the session token held here (--session NAME for a named one), or
with none the connection token, whose news starts at the first run. While the
server is busy or does not answer, it tries again after 5 s, doubling, until
--timeout, saying so on standard error. It exits with:

  0  something is new or waiting, printed
  8  nothing is new and nothing waits: nothing on standard output
  6  the server was too busy: it stayed so until --timeout, or part of the
     answer could not be read and the rest is empty. Run it again
  4  authentication (401), and Cloudflare Access's sign-in
  2  any other refusal, with a fix: a server older than this command's
     news among them
  1  any other failure, a server that does not answer included`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			spec, ok := operations().Spec("needs.get")
			if !ok {
				return errors.New("no operation needs.get in this build")
			}
			cred, err := chooseCredential(g, spec)
			if err != nil {
				return err
			}
			noteConnectionRead(cmd.ErrOrStderr(), "baton needs", cred, spec)
			if cred.server == "" || cred.token == "" {
				return Exit(ExitAuth, errors.New("no session or connection token held here: enrol this host and start a session first (baton enroll, then baton session start)"))
			}
			c, err := newClient(g, cred.dir, client.Options{Server: cred.server, CAFile: cred.caFile, Name: clientName(), Token: cred.token})
			if err != nil {
				return err
			}
			n := &needsRun{waiter: waiter{g: g, c: c, dir: &configDir{path: cred.dir, name: g.Session, stderr: g.stderr}, server: cred.server,
				stdout: cmd.OutOrStdout(), stderr: cmd.ErrOrStderr(), timeout: timeout},
				answer: g.JSON && cmd.Flags().Changed("json")}
			n.self = n.dir.selfHandle(cred.kind)
			return n.run(cmd.Context())
		},
	}
	cmd.Flags().DurationVar(&timeout, "timeout", requestTimeout, "how long to go on asking a busy server")
	return cmd
}

// needsRun is one baton needs. It backs off as the waiter it is made of.
type needsRun struct {
	waiter
	// answer prints the server's answer, as --json asks. Its reader is an
	// agent, off a terminal, and the text carries the commands, so being
	// off a terminal does not ask for it.
	answer bool
}

// run reads what is new and what waits, prints it, and only then saves the
// place the next run goes on from.
func (n *needsRun) run(ctx context.Context) error {
	cur, err := n.place()
	if err != nil {
		return err
	}
	q := url.Values{"since": {cur.After}}
	if cur.Epoch != "" {
		q.Set("epoch", cur.Epoch)
	}
	res, err := n.ask(ctx, q)
	if err != nil {
		return err
	}
	out, err := client.Decode[api.NeedsGetOut](res)
	if err != nil {
		return unreadable(res, err, "")
	}
	if out.NextSince == "" {
		return errOldServer
	}
	news := newsOf(out)
	rows, left, last := news.Checks, news.More, out
	if !n.answer {
		rows, left, last = n.moreNews(ctx, rows, left, out)
	}
	replies, seen := n.replies(ctx, cur, out, rows)
	save := func() error {
		return n.dir.keepCursor(needsCursorsFile, n.key(), savedCursor{Server: n.server, Agent: n.self, Epoch: last.Epoch, After: last.NextSince, Replies: seen})
	}
	notes := n.notes(cur, out)
	if len(rows) == 0 && len(replies) == 0 && !waits(out) {
		if len(out.Unread) > 0 && !guardNeedsUnread.Off() {
			if err := save(); err != nil {
				return err
			}
			return Exit(ExitRetryable, errors.New(strings.Join(notes, " ")))
		}
		for _, l := range notes {
			fmt.Fprintf(n.stderr, "baton needs: %s\n", l)
		}
		if err := save(); err != nil {
			return err
		}
		return Exit(ExitNothing, errors.New("nothing is new and nothing waits on you"))
	}
	if guardNeedsSave.Off() {
		if err := save(); err != nil {
			return err
		}
	}
	if n.answer {
		// The answer holds every note but that the epoch is another.
		if restored(cur, out) {
			fmt.Fprintf(n.stderr, "baton needs: %s\n", notes[0])
		}
		err = printBody(n.stdout, n.g, res.Body)
	} else {
		_, err = io.WriteString(people(n.stdout), needsText(out, rows, left, replies, notes, n.person()))
	}
	if err != nil {
		return err
	}
	return save()
}

var guardNeedsReplies = guard.Declare("cli_needs_replies",
	"baton needs leaves out a reply to the agent's own open question that did not answer it, which no news row tells")

// replies are the agent's own open questions with a reply it was not shown
// yet, a note say, which no event is addressed to it for: cur.Replies holds,
// by question, the reply shown last. news is what this run prints; a reply
// among it is not shown twice. It returns too what to save. A person's
// questions are on the web.
func (n *needsRun) replies(ctx context.Context, cur savedCursor, out *api.NeedsGetOut, news []api.CheckRow) ([]api.OwedRow, map[string]string) {
	if n.person() || slices.Contains(out.Unread, api.SectionAsked) || guardNeedsReplies.Off() {
		return nil, cur.Replies
	}
	var asked []api.OwedRow
	shown := 0
	for _, s := range out.Sections {
		asked, shown = append(asked, s.Asked...), shown+len(s.Asked)
	}
	whole := out.Counts.Asked <= shown
	// The answer lists the first few alone; printed as it is, with --json,
	// it tells of no other, which stays unseen.
	if !whole && !n.answer {
		if res, err := n.get(ctx, url.Values{"section": {api.SectionAsked}, "limit": {"50"}}, requestTimeout); err == nil && res.OK() {
			if page, err := client.Decode[api.NeedsGetOut](res); err == nil && len(page.Sections) == 1 {
				asked, whole = page.Sections[0].Rows, page.Sections[0].More == 0
			}
		}
	}
	seen := map[string]string{}
	if !whole {
		maps.Copy(seen, cur.Replies)
	}
	var fresh []api.OwedRow
	for _, r := range asked {
		if r.Kind != "question" || r.State != api.EntryOpen || r.Answer == nil || r.Answer.Entry == "" {
			continue
		}
		seen[r.Object] = r.Answer.Entry
		if cur.Replies[r.Object] != r.Answer.Entry && !slices.ContainsFunc(news, func(c api.CheckRow) bool { return c.Object == r.Answer.Entry }) {
			fresh = append(fresh, r)
		}
	}
	return fresh, seen
}

// replyWords says who replied to the agent's question r, with what, and
// what it asked.
func replyWords(r api.OwedRow) string {
	text := r.Answer.By + " replied"
	if r.Answer.Text != "" {
		text += ": " + r.Answer.Text
	}
	return oneLine(text + givenWords(r.Answer.GivenTo) + " (you asked: " + r.What + ")")
}

// givenWords says to which words of its question an answer was given, once
// others hold (BAT-326).
func givenWords(g *api.AnswerGivenTo) string {
	switch {
	case g == nil:
		return ""
	case g.TakenBack:
		return " (written to a correction of your question that was taken back since)"
	}
	return fmt.Sprintf(" (written when your question still said: %q)", g.Text)
}

// errOldServer is baton needs' end at a server whose needs.get has no since.
var errOldServer = Exit(ExitRefused, errors.New("this server gives no news yet: it is older than this baton. Fix: read what waits on you with baton call needs.get, and what happened with baton call event.list addressed_to=me"))

// takesNoSince reports whether res refuses since itself, as a server does
// whose needs.get has no such parameter.
func takesNoSince(res *client.Response) bool {
	return res.Edge == nil && res.Status >= 400 && res.Status < 500 && strings.Contains(string(res.Body), "since: unknown query parameter")
}

// person reports whether the session held is a person's.
func (n *needsRun) person() bool {
	s, _, err := n.dir.session()
	return err == nil && s != nil && s.Credential == credPersonal
}

// key names this session's place in the file.
func (n *needsRun) key() string {
	if n.dir.name == "" || guardNeedsOwnPlace.Off() {
		return "needs"
	}
	return "needs " + n.dir.name
}

// place is the saved place of this session name, server and agent; with
// none, where the session's digest last read.
func (n *needsRun) place() (savedCursor, error) {
	all := map[string]savedCursor{}
	if _, err := n.dir.readJSON(needsCursorsFile, &all); err != nil {
		return savedCursor{}, err
	}
	c, ok := all[n.key()]
	if !ok || c.Server != n.server || c.Agent != n.self && !guardNeedsOwnPlace.Off() || c.After == "" {
		return savedCursor{After: api.SinceSession}, nil
	}
	return c, nil
}

// ask sends needs.get with q and returns its success. A server that is busy
// or does not answer is asked again as baton wait does, until --timeout;
// any other refusal ends it.
func (n *needsRun) ask(ctx context.Context, q url.Values) (*client.Response, error) {
	deadline := time.Now().Add(n.timeout)
	backoff := time.Duration(0)
	var busy *client.Response // the last answer that said to ask again
	for {
		res, err := n.get(ctx, q, min(requestTimeout, time.Until(deadline)))
		var why string
		switch {
		case ctx.Err() != nil:
			return nil, requestFailed("baton needs", n.timeout, ctx.Err())
		case res != nil && res.OK():
			return res, nil
		case res != nil && takesNoSince(res):
			return nil, errOldServer
		case res != nil && withoutMarks(q.Get("since"), res) != "":
			q.Set("since", withoutMarks(q.Get("since"), res))
			continue
		case res != nil && !n.retryable(res):
			return nil, reportRefusal(n.stdout, n.g, res)
		case res != nil:
			why, busy = describe(res), res
		default:
			why = "the server did not answer: " + err.Error()
		}
		backoff = n.nextBackoff(backoff, res)
		if time.Until(deadline) <= backoff {
			// --timeout may cut the last call to a busy server short.
			if busy != nil && (res != nil || errors.Is(err, context.DeadlineExceeded)) {
				return nil, reportRefusal(n.stdout, n.g, busy)
			}
			return nil, requestFailed("baton needs", n.timeout, err)
		}
		fmt.Fprintf(n.stderr, "baton needs: %s; trying again in %s\n", why, backoff.Round(time.Millisecond))
		select {
		case <-time.After(backoff):
		case <-ctx.Done():
			return nil, requestFailed("baton needs", n.timeout, ctx.Err())
		}
	}
}

func (n *needsRun) get(ctx context.Context, q url.Values, limit time.Duration) (*client.Response, error) {
	cctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	return n.c.Do(cctx, client.Request{Method: http.MethodGet, Path: "/v1/needs", Query: q})
}

// moreNews reads on from first, whose news is rows with left more, until
// the news is whole or newsShown rows are read. next_since passes every row
// an answer gives, so a page asks for no more rows than are printed. It
// returns the rows, how many are left, and the answer whose place holds
// after them; a page that cannot be read ends it, for the next run to go on.
func (n *needsRun) moreNews(ctx context.Context, rows []api.CheckRow, left int, first *api.NeedsGetOut) ([]api.CheckRow, int, *api.NeedsGetOut) {
	last := first
	for left > 0 && len(rows) < newsShown {
		res, err := n.get(ctx, url.Values{"section": {api.SectionNews}, "since": {last.NextSince}, "epoch": {last.Epoch},
			"limit": {strconv.Itoa(min(newsPage, newsShown-len(rows)))}}, requestTimeout)
		if err != nil || !res.OK() {
			break
		}
		page, err := client.Decode[api.NeedsGetOut](res)
		if err != nil || page.Epoch != last.Epoch {
			break
		}
		news := newsOf(page)
		if len(news.Checks) == 0 {
			break
		}
		rows, left, last = append(rows, news.Checks...), news.More, page
	}
	return rows, left, last
}

// newsOf is out's news section, empty when it has none.
func newsOf(out *api.NeedsGetOut) api.NeedsSection {
	for _, s := range out.Sections {
		if s.Section == api.SectionNews {
			return s
		}
	}
	return api.NeedsSection{}
}

// waits reports whether out lists anything beside news.
func waits(out *api.NeedsGetOut) bool {
	return slices.ContainsFunc(out.Sections, func(s api.NeedsSection) bool { return s.Section != api.SectionNews && s.Count > 0 })
}

// restored reports whether the server was restored since cur was saved.
func restored(cur savedCursor, out *api.NeedsGetOut) bool {
	return cur.Epoch != "" && out.Epoch != cur.Epoch
}

// notes is a line for each thing the rows do not say: a restored server
// first, then the workspaces whose news starts elsewhere or is left out,
// and the parts not read.
func (n *needsRun) notes(cur savedCursor, out *api.NeedsGetOut) []string {
	var lines []string
	if restored(cur, out) {
		lines = append(lines, "The server was restored from a backup since the last run, so news starts again where this session's digest last read.")
	} else if len(out.Restarted) > 0 {
		lines = append(lines, fmt.Sprintf("News of %s starts again where this session's digest last read: the saved place no longer holds.", and(out.Restarted)))
	}
	if len(out.FromHead) > 0 {
		lines = append(lines, fmt.Sprintf("News of %s starts now: with no session there is no earlier place to start from.", and(out.FromHead)))
	}
	if len(out.LeftOut) > 0 {
		lines = append(lines, fmt.Sprintf("%s %s left out: this session does not act there.", and(out.LeftOut), isAre(out.LeftOut)))
	}
	if len(out.Unread) > 0 {
		lines = append(lines, fmt.Sprintf("The server was too busy to read %s. Run baton needs again to see what is there.", and(out.Unread)))
	}
	return lines
}

// and is words as a list in a sentence.
func and(words []string) string {
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

func isAre(words []string) string {
	if len(words) == 1 {
		return "is"
	}
	return "are"
}

// needsRow is one printed row: its key, its text on one line, the command
// that acts on it or reads it, and whether it began since the last run.
type needsRow struct {
	key, text, command string
	isNew              bool
	// more, on a row of its own, says how many a section has past those
	// shown.
	more string
}

// needsText is the answer as a person or an agent reads it: news, of which
// left more rows are for the next run, then what waits, then the replies to
// the caller's open questions, then what mentions it, and the notes. A person marks a mention read on the web, so
// person leaves out the command that does.
func needsText(out *api.NeedsGetOut, news []api.CheckRow, left int, replies []api.OwedRow, notes []string, person bool) string {
	var b strings.Builder
	if len(news) > 0 {
		rows := make([]needsRow, len(news))
		for i, r := range news {
			rows[i] = needsRow{key: rowKey(r), text: newsWords(r), command: readCommand(r)}
		}
		fmt.Fprintf(&b, "News (%d)\n", len(news)+left)
		writeRows(&b, rows, false)
		if left > 0 {
			fmt.Fprintf(&b, "  %d more: run baton needs again, which goes on from here.\n", left)
		}
	}
	var waiting, fyi []needsRow
	count, fyis, unmarked := 0, 0, []string(nil)
	for _, s := range out.Sections {
		var rows []needsRow
		for _, r := range s.Rows {
			rows = append(rows, needsRow{key: owedKey(r), text: owedWords(r), command: owedCommand(r, out), isNew: r.New})
		}
		if s.Section != api.SectionNews {
			for _, r := range s.Checks {
				rows = append(rows, needsRow{key: rowKey(r), text: checkWords(r), command: readCommand(r), isNew: r.New})
			}
		}
		if s.More > 0 && s.Section != api.SectionNews {
			rows = append(rows, needsRow{more: fmt.Sprintf("%d more: baton call needs.get section=%s", s.More, s.Section)})
		}
		switch s.Section {
		case api.SectionNews:
		case api.SectionFYI:
			fyi, fyis = rows, s.Count
			if s.More == 0 && !person {
				unmarked = markRead(s.Checks, out.Heads)
			}
		default:
			waiting, count = append(waiting, rows...), count+s.Count
		}
	}
	if count > 0 {
		fmt.Fprintf(&b, "Waiting on you (%d%s)\n", count, newCount(waiting))
		writeRows(&b, waiting, true)
	}
	if len(replies) > 0 {
		rows := make([]needsRow, len(replies))
		for i, r := range replies {
			rows[i] = needsRow{key: owedKey(r), text: replyWords(r), command: command("entry.get", r.Ticket, r.Answer.Entry, "")}
		}
		fmt.Fprintf(&b, "Your open questions (%d new)\n", len(replies))
		writeRows(&b, rows, false)
	}
	if fyis > 0 {
		fmt.Fprintf(&b, "FYI (%d%s)\n", fyis, newCount(fyi))
		writeRows(&b, fyi, true)
		for _, c := range unmarked {
			fmt.Fprintf(&b, "  Mark read: %s\n", c)
		}
	}
	for _, l := range notes {
		b.WriteString(l + "\n")
	}
	b.WriteString(powerShellNote(b.String()))
	return b.String()
}

// writeRows writes rows, two spaces in, their keys padded to one width; with
// marks each has a column that says new. A command stands beside a short
// text and under a longer one, or under a body's row at its key.
func writeRows(b *strings.Builder, rows []needsRow, marks bool) {
	width := 0
	for _, r := range rows {
		width = max(width, len(r.key))
	}
	for _, r := range rows {
		mark, under := "  ", strings.Repeat(" ", width+4)
		if marks {
			mark, under = "          ", strings.Repeat(" ", 10)
			if r.isNew {
				mark = "  new     "
			}
		}
		if r.more != "" {
			fmt.Fprintf(b, "%s%s\n", mark, r.more)
			continue
		}
		line := fmt.Sprintf("%s%-*s  %s", mark, width, r.key, r.text)
		pad := besideWidth + 2 - utf8.RuneCountInString(r.text)
		switch {
		case r.command == "":
			fmt.Fprintln(b, line)
		case pad > 1 && !strings.Contains(r.command, " --body "):
			fmt.Fprintf(b, "%s%s%s\n", line, strings.Repeat(" ", pad), r.command)
		default:
			fmt.Fprintf(b, "%s\n%s%s\n", line, under, r.command)
		}
	}
}

// newCount is "; N new" for a heading, or nothing when none is.
func newCount(rows []needsRow) string {
	n := 0
	for _, r := range rows {
		if r.isNew {
			n++
		}
	}
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("; %d new", n)
}

// rowKey is what a news, Check or FYI row is about: its ticket, else its
// decision, else its workspace.
func rowKey(r api.CheckRow) string {
	switch {
	case r.Ticket != "":
		return r.Ticket
	case r.Read == "decision.get":
		return r.Object
	}
	return r.Workspace
}

// owedKey is what a waiting row is about: a decision or a proposal by its
// own key, else its ticket.
func owedKey(r api.OwedRow) string {
	switch {
	case (r.Read == "decision.get" || r.Read == "proposal.get") && r.Object != "":
		return r.Object
	case r.Ticket != "":
		return r.Ticket
	}
	return r.Workspace
}

// newsWords says what happened, on one line. A redacted event has no words
// of its own, and a source this client does not know is printed as it came.
func newsWords(r api.CheckRow) string {
	// No actor is the server, by itself.
	who := r.Actor
	if who == "" {
		who = "the server"
	}
	chose := r.Option
	if chose != "" && r.Answer != "" {
		chose += ", "
	}
	chose += r.Answer
	text, about := "", r.What
	switch r.Source {
	case api.NewsAnswered:
		if text, about = who+" answered", ""; r.Option != "" {
			text += " " + chose
		} else if chose != "" {
			text += ": " + chose
		}
	case "default_applied":
		if text, about = "its default was applied", ""; chose != "" {
			text += ": " + chose
		}
	case api.NewsDelegated:
		text = who + " passed it on"
		if r.Answer != "" {
			text += " to " + r.Answer
		}
	case api.NewsRatified:
		text = who + " ratified it"
	case "overridden":
		if text = who + " overrode its answer"; chose != "" {
			text, about = text+": "+chose, ""
		}
	case api.NewsWithdrawn:
		if text = who + " withdrew it"; r.Reason != "" {
			if text += ": " + r.Reason; about != "" {
				text, about = text+" ("+about+")", ""
			}
		}
	case api.NewsReclassified:
		if text = who + " changed its kind"; r.Answer != "" {
			text += " to " + r.Answer
		}
		if r.Target != "" {
			text += ", and " + r.Target + " takes its place"
		}
	case "superseded":
		text = "superseded"
		if r.Target != "" {
			text += " by " + r.Target
		}
	case "moot":
		text = "no longer needed"
	case "stood":
		text = "its answer stands"
	case api.NewsQuestionAnswered:
		text = who + " answered you"
	case "wait_satisfied", api.NewsWaitClosed, api.NewsWaitCancelled:
		if text, about = r.What, ""; text == "" {
			text = map[string]string{"wait_satisfied": "your wait was met", api.NewsWaitClosed: "your wait was closed by hand"}[r.Source]
			if text == "" {
				text = "your wait was cancelled"
			}
		}
	case api.NewsClaimLost:
		text, about = r.What, ""
		if text == "" {
			text = "you lost your claim"
		} else if r.Code != "expired" {
			for _, end := range [][2]string{
				{"your claim was taken over", "your claim was taken over by " + who},
				{"your claim was broken", "your claim was broken by " + who},
				{"your claim ended: the ticket was moved to ", "your claim ended: " + who + " moved the ticket to "},
				{"your claim ended: the ticket was closed", "your claim ended: " + who + " closed the ticket"},
			} {
				if rest, ok := strings.CutPrefix(text, end[0]); ok {
					text = end[1] + rest
					break
				}
			}
		}
	default:
		text = strings.ReplaceAll(r.Source, "_", " ")
	}
	if about != "" {
		text += ": " + about
	}
	return oneLine(text)
}

// sendOnWords says how a coordinator sends a question that names no one on
// to a person.
const sendOnWords = "(For a person to answer? Ask them with a question of your own that names them in fields.addressee, then answer this with what they say.)"

// owedWords says what waits, on one line.
func owedWords(r api.OwedRow) string {
	by := r.By
	if by == "" {
		by = "someone"
	}
	switch {
	case r.Lean && r.SharedBy != "":
		return oneLine(r.SharedBy + " asks your view: " + r.What)
	case r.Lean:
		return oneLine(by + " asks your view: " + r.What)
	case r.Kind == "question" && r.Why == api.AskedCoordinator:
		return oneLine(by + " asks, naming no one, so it is yours as a coordinator" + fixedWords(r) + ": " + r.What + " " + sendOnWords)
	case r.Kind == "question":
		return oneLine(by + " asks" + fixedWords(r) + ": " + r.What)
	case r.Kind == "decision":
		return oneLine(by + " asks you to decide: " + r.What)
	case r.Kind == "ratification":
		return oneLine("ratify or override: " + r.What)
	case r.Kind == "proposal":
		return oneLine(by + " proposes " + r.What)
	case r.Kind == "approval" && r.AskedBy != "":
		return oneLine("approve what " + r.AskedBy + " asked for or send it back: " + r.What)
	case r.Kind == "approval":
		return oneLine("approve it or send it back: " + r.What)
	case r.Kind == "actor" || r.Kind == "role":
		return oneLine(by + " waits on you: " + r.What)
	case r.Kind == "review":
		return oneLine("review it with review.submit: " + r.What)
	}
	return oneLine(r.What)
}

// fixedWords says that question r was corrected, and when, or that its
// correction was taken back; "" when neither.
func fixedWords(r api.OwedRow) string {
	at := func(ms int64) string { return time.UnixMilli(ms).UTC().Format("2 Jan 15:04 UTC") }
	switch {
	case r.TakenBack > 0:
		return " (a correction was taken back " + at(r.TakenBack) + ", so this holds again)"
	case r.Corrected > 0:
		return " (corrected " + at(r.Corrected) + ")"
	}
	return ""
}

// checkWords says what a Check or FYI row is, on one line, with the move its
// ticket needs.
func checkWords(r api.CheckRow) string {
	switch {
	case r.Source == api.CheckClaimLapsing:
		return oneLine(r.What + ": renew it")
	case r.Source == api.CheckMention, r.Source == api.CheckReplied:
		who, in := r.Actor, strings.ReplaceAll(r.EntryType, "_", " ")
		if who == "" {
			who = "someone"
		}
		if in != "" {
			in = " in a " + in
		}
		did := " mentioned you"
		if r.Source == api.CheckReplied {
			did, in = " replied to you", ""
		}
		if r.Corrects != "" {
			did, in = " corrected "+corrected(r), ""
		}
		if r.TakenBack {
			did = " took back a correction of " + corrected(r) + ", so this holds again"
		}
		return oneLine(who + did + in + ": " + r.What)
	case r.Move != "":
		// The row's key stands before its words, so words that open with
		// it (an approved ticket's) leave it out.
		return oneLine(strings.TrimPrefix(r.What, r.Ticket+" ") + ": " + r.Move)
	}
	return oneLine(r.What)
}

// corrected names what a correction's row corrects, as it was for the reader.
func corrected(r api.CheckRow) string {
	switch {
	case r.Source == api.CheckMention:
		a := "a "
		if strings.ContainsAny(r.Corrects[:1], "aeiou") {
			a = "an "
		}
		return a + r.Corrects + " that mentions you"
	case r.Corrects == api.EntryAnswer:
		return "an answer to you"
	case r.Corrects == api.EntryQuestion:
		return "a question you answered"
	}
	return "a reply to you"
}

// oneLine is s with each run of white space as one space.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// owedCommand is the command that answers a question, that sends the result
// a wait on the reader or its role waits for and closes it (BAT-49), or that
// reads any other waiting row; "" for a read this client does not know.
func owedCommand(r api.OwedRow, out *api.NeedsGetOut) string {
	if r.Kind == "question" && r.Ticket != "" && r.Object != "" {
		return api.AnswerCommand(r.Ticket, r.Object, wordsRead(api.TakesAsRead(out.AnswerWith), r.Correction, r.Object), "", asOf(out, r.Workspace))
	}
	if (r.Kind == "actor" || r.Kind == "role") && r.Ticket != "" && len(r.Waits) > 0 && !guardNeedsResult.Off() {
		return api.ResultCommand(r.Ticket, r.Waits)
	}
	id := r.Object
	if r.Read == "wait.get" && len(r.Waits) > 0 {
		id = r.Waits[0]
	}
	return command(r.Read, r.Ticket, id, "")
}

// readCommand is the command that renews a claim about to lapse, or that
// reads any other news, Check or FYI row.
func readCommand(r api.CheckRow) string {
	if r.Source == api.CheckClaimLapsing && r.Ticket != "" {
		return "baton call claim.renew --body '" + api.QuotedJSON(map[string]any{"tickets": []string{r.Ticket}}) + "'"
	}
	return command(r.Read, r.Ticket, r.Object, r.Section)
}

// command is baton call of the read op, naming the ticket key and the object
// id by the operation's own parameters; "" when the row lacks one it needs,
// or the read is one this client does not know.
func command(op, key, id, section string) string {
	call := "baton call " + op
	switch op {
	case "ticket.get", "summary.get", "item.list":
		id = ""
	case "decision.get", "proposal.get":
		key, id = id, ""
	case "entry.get", "item.get", "wait.get":
		if id == "" {
			return ""
		}
	case "enrolment.get":
		if id == "" {
			return ""
		}
		return call + " id=" + id
	case "doc.read":
		ws, _, ok := strings.Cut(key, "-")
		if !ok {
			return ""
		}
		if section != "" {
			section = " section=" + section
		}
		return call + " ws=" + ws + " doc=" + key + section
	default:
		return ""
	}
	if key == "" {
		return ""
	}
	if id != "" {
		id = " id=" + id
	}
	return call + " key=" + key + id
}

// asOf ends the idempotency key of an answer: the event of its workspace the
// read saw, so a question answered once and opened again takes a new answer.
func asOf(out *api.NeedsGetOut, ws string) string {
	if head, ok := out.Heads[ws]; ok {
		return fmt.Sprintf(":%d", head)
	}
	for _, part := range strings.Split(out.NextSince, ",") {
		if key, at, _ := api.ParsePlace(part); key == ws {
			return fmt.Sprintf(":%d", at.Seq)
		}
	}
	return ""
}

// markRead is the command that marks each workspace's mentions and replies among rows
// read, up to the event the read saw.
func markRead(rows []api.CheckRow, heads map[string]int64) []string {
	var out []string
	for _, r := range rows {
		head, ok := heads[r.Workspace]
		if r.Source != api.CheckMention && r.Source != api.CheckReplied || !ok {
			continue
		}
		body, _ := json.Marshal(map[string]int64{"seq": head})
		if c := fmt.Sprintf("baton call fyi.read ws=%s --body '%s'", r.Workspace, body); !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}
