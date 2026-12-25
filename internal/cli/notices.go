package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"baton/internal/client"
	"baton/internal/guard"
)

var (
	guardNoticesShown = guard.Declare("cli_notices_shown",
		"a command that reads a reply itself says none of its notices, and Baton gives most of them once")
	guardNoticesOnce = guard.Declare("cli_notices_once",
		"a notice in the reply a command printed is said on standard error too, and one a wait hears on every poll is said each time")
	guardHookNotices = guard.Declare("hook_notices",
		"the hook that renews an agent's claims uses up the notices of its calls and shows them to nobody")
	guardHookNoticesOnce = guard.Declare("hook_notices_once",
		"a notice every reply carries is added to the agent's context after each renewal, once a minute")
)

// hookNoticeAgain is how long the hooks leave out a notice they have shown:
// some stand on every reply until the agent acts on them.
const hookNoticeAgain = time.Hour

// noticeBox holds the notices that replies brought to one command and that
// it has not said yet. A session's notices ride on its next reply, most of
// them once, whichever command that reply answers.
type noticeBox struct {
	mu   sync.Mutex
	due  []string
	said map[string]bool
}

// heard keeps the notices of a success, each text once a command.
func (b *noticeBox) heard(res *client.Response) {
	if b == nil || guardNoticesShown.Off() {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, n := range noticesIn(res.Body) {
		if !b.said[n] || guardNoticesOnce.Off() {
			b.due = append(b.due, n)
			b.mark(n)
		}
	}
}

func (b *noticeBox) mark(n string) {
	if b.said == nil {
		b.said = map[string]bool{}
	}
	b.said[n] = true
}

// printed says that the command printed body, with the notices in it.
func (b *noticeBox) printed(body []byte) {
	if b == nil || guardNoticesOnce.Off() {
		return
	}
	in := noticesIn(body)
	b.drop(func(n string) bool { return slices.Contains(in, n) })
}

// drop takes out the notices that not says the command need not say.
func (b *noticeBox) drop(not func(n string) bool) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.due = slices.DeleteFunc(b.due, not)
}

// take empties the box.
func (b *noticeBox) take() []string {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	due := b.due
	b.due = nil
	return due
}

// say writes what the box holds to w, a line each.
func (b *noticeBox) say(w io.Writer) {
	for _, n := range b.take() {
		fmt.Fprintf(w, "baton: notice: %s\n", noticeWords(n))
	}
}

// noticesIn are the notices of a reply's body.
func noticesIn(body []byte) []string {
	if !bytes.Contains(body, []byte(`"notices"`)) {
		return nil
	}
	var reply struct {
		Notices []string `json:"notices"`
	}
	if json.Unmarshal(body, &reply) != nil {
		return nil
	}
	return reply.Notices
}

// moreNotices is the last notice of a reply that had room for no more.
var moreNotices = regexp.MustCompile(`^\+[0-9]+$`)

// noticeWords says "+2" in words.
func noticeWords(n string) string {
	if moreNotices.MatchString(n) {
		return n[1:] + " more had no room in the reply: read what waits on you with baton needs."
	}
	return n
}

// sayNotices makes each command under root say, once it has run, the
// notices its replies brought and it did not print.
func sayNotices(c *cobra.Command, b *noticeBox) {
	for _, sub := range c.Commands() {
		sayNotices(sub, b)
	}
	if run := c.RunE; run != nil {
		c.RunE = func(cmd *cobra.Command, args []string) error {
			err := run(cmd, args)
			b.say(cmd.ErrOrStderr())
			return err
		}
	}
}

// hookNotices are the files in which the hooks keep the notices of the
// session the configuration directory works as: due, those heard and not
// shown yet, a JSON string a line, which one hook at a time takes by
// renaming it; and shown, when each was shown last.
type hookNotices struct{ due, shown string }

func hookNoticesFor(d *configDir) hookNotices {
	p := strings.TrimSuffix(renewStampFile(d), ".renewed")
	return hookNotices{due: p + ".notices", shown: p + ".notices-shown.json"}
}

// keep adds the notices a renewal heard. They are kept in a file because
// the tool call may be a subagent's, whose hook shows nothing: the main
// conversation's next hook shows them.
func (f hookNotices) keep(texts []string) error {
	if len(texts) == 0 {
		return nil
	}
	var b bytes.Buffer
	for _, t := range texts {
		line, _ := json.Marshal(t)
		b.Write(append(line, '\n'))
	}
	w, err := os.OpenFile(f.due, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = w.Write(b.Bytes())
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	return err
}

// take returns the notices to show now, those shown within hookNoticeAgain
// left out, and records them as shown.
func (f hookNotices) take(now time.Time) ([]string, error) {
	mine := fmt.Sprintf("%s.%d", f.due, os.Getpid())
	if err := os.Rename(f.due, mine); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	b, err := os.ReadFile(mine)
	_ = os.Remove(mine)
	if err != nil {
		return nil, err
	}
	shown := map[string]int64{}
	if s, err := os.ReadFile(f.shown); err == nil {
		_ = json.Unmarshal(s, &shown)
	}
	for t, at := range shown {
		if since := now.Sub(time.UnixMilli(at)); since < 0 || since >= hookNoticeAgain {
			delete(shown, t)
		}
	}
	var out []string
	for sc := bufio.NewScanner(bytes.NewReader(b)); sc.Scan(); {
		var t string
		if json.Unmarshal(sc.Bytes(), &t) != nil {
			continue
		}
		if _, again := shown[t]; again && !guardHookNoticesOnce.Off() {
			continue
		}
		shown[t] = now.UnixMilli()
		out = append(out, noticeWords(t))
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, writeFileAtomic(f.shown, jsonBytes(shown))
}

// hookNoticesDue takes the notices the hook adds to the agent's context. A
// configuration directory it cannot name is the inbox's to report.
func hookNoticesDue(g *Globals) ([]string, error) {
	d, err := g.configDir()
	if err != nil {
		return nil, nil
	}
	return hookNoticesFor(d).take(time.Now())
}
