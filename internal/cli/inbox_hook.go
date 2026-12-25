package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// What a harness reads from the inbox (BAT-D110 A): baton inbox wait blocks
// until a line comes, and baton inbox read --hook prints what a hook adds
// to the agent's context.
const (
	// hookMaxLines and hookMaxBytes cap what one hook shows; the rest
	// stays unread for the next.
	hookMaxLines = 20
	hookMaxBytes = 4000
	// hookInputMax and hookInputWait bound the hook's input read, so an
	// input never closed cannot hold the hook.
	hookInputMax  = 1 << 20
	hookInputWait = 2 * time.Second
)

// claudeEvents are the Claude Code hook events whose output is JSON.
var claudeEvents = map[string]bool{"SessionStart": true, "UserPromptSubmit": true, "PostToolUse": true, "Stop": true}

// unread are the reader's lines past its offset.
func unread(f inboxFiles) ([]rawLine, error) {
	n, err := f.readOffset()
	if err != nil {
		return nil, err
	}
	lines, err := readInbox(f.inbox)
	if err != nil {
		return nil, err
	}
	return newer(lines, n), nil
}

// printAndAck prints lines and then marks them read for the reader.
func printAndAck(out io.Writer, g *Globals, f inboxFiles, lines []rawLine) error {
	if len(lines) == 0 {
		return nil
	}
	if err := printInbox(out, g, lines); err != nil {
		return err
	}
	return f.writeOffset(lines[len(lines)-1].N)
}

// newInboxWait is `baton inbox wait`.
func newInboxWait(g *Globals, reader *string) *cobra.Command {
	var timeout, every time.Duration
	cmd := &cobra.Command{
		Use:   "wait [--timeout DURATION]",
		Short: "Wait for a line past this reader's place, print the unread lines and mark them read",
		Long: `Wait until the inbox holds a line past this reader's place, then print every
unread line, mark them read for the reader and exit 0. Lines already unread
print at once. At --timeout (0: none) it exits 8, having printed nothing. It
reads the local file only, looking every --every, so a harness that runs it
in the background is woken by its exit; start it again after each.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f, err := inboxFor(g, *reader)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			if timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, timeout)
				defer cancel()
			}
			if every <= 0 {
				every = 500 * time.Millisecond
			}
			seen := ""
			for {
				if mark := fileMark(f.inbox); mark != seen {
					seen = mark
					fresh, err := unread(f)
					if err != nil {
						return err
					}
					if len(fresh) > 0 {
						return printAndAck(cmd.OutOrStdout(), g, f, fresh)
					}
				}
				if !sleepCtx(ctx, every) {
					if errors.Is(ctx.Err(), context.DeadlineExceeded) {
						return Exit(ExitNothing, fmt.Errorf("waited %s; nothing new in the inbox", timeout))
					}
					return ctx.Err()
				}
			}
		},
	}
	cmd.Flags().DurationVar(&timeout, "timeout", 30*time.Minute, "how long to wait (0: no limit); exit 8 when it runs out")
	cmd.Flags().DurationVar(&every, "every", 500*time.Millisecond, "how often to look for new lines")
	return cmd
}

// newInboxRead is `baton inbox read`.
func newInboxRead(g *Globals, reader *string) *cobra.Command {
	var hook string
	var stopWithoutWaiter bool
	cmd := &cobra.Command{
		Use:   "read [--hook EVENT]",
		Short: "Print this reader's unread lines and mark them read; --hook for a harness's hook",
		Long: `Print this reader's unread lines and mark them read.

With --hook EVENT it prints what a harness's hook adds to the agent's
context, at most 20 lines (the rest stay unread for the next hook), and
nothing when there is nothing. It never fails: whatever goes wrong, it
exits 0 with nothing on standard output and says why on standard error.
After PostToolUse it first renews the claims of the session the agent's
baton calls use, at most once a minute: a claim then lasts while the agent
works and lapses once it stops. baton listen never renews one. What Baton
tells the session with those calls, such as a claim someone took over, is
printed first, by the main conversation's next hook: each notice once an
hour at most.
For Claude Code's SessionStart, UserPromptSubmit and PostToolUse it prints
the hook's JSON with the lines as additionalContext; a subagent's tool call
(input with agent_id), or an input it cannot read, leaves them for the main
conversation. For Stop it blocks the stop on a notice or unread lines, and
never when stop_hook_active is set; with --stop-without-waiter it also blocks when the
input's background_tasks show no baton inbox follow or wait running.
Any other EVENT prints the lines as text, for any other hook system.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if hook != "" {
				runHook(cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr(), g, *reader, hook, stopWithoutWaiter)
				return nil
			}
			f, err := inboxFor(g, *reader)
			if err != nil {
				return err
			}
			fresh, err := unread(f)
			if err != nil {
				return err
			}
			return printAndAck(cmd.OutOrStdout(), g, f, fresh)
		},
	}
	cmd.Flags().StringVar(&hook, "hook", "", "print for this hook event: SessionStart, UserPromptSubmit, PostToolUse, Stop, or any other name for text")
	cmd.Flags().BoolVar(&stopWithoutWaiter, "stop-without-waiter", false, "with --hook Stop, also block a stop while no baton inbox follow, inbox wait or baton wait runs")
	return cmd
}

// hookInput is what of a Claude Code hook's input the hook reads.
type hookInput struct {
	AgentID        string `json:"agent_id"`
	StopHookActive bool   `json:"stop_hook_active"`
	// BackgroundTasks is nil when the input has no task list.
	BackgroundTasks *[]struct {
		Type    string `json:"type"`
		Command string `json:"command"`
	} `json:"background_tasks"`
}

// readHookInput reads a Claude Code hook's input, giving up on a terminal,
// past hookInputMax, or after hookInputWait.
func readHookInput(in io.Reader) (hookInput, error) {
	var h hookInput
	if f, ok := in.(*os.File); ok && isTerminal(f) {
		return h, nil
	}
	got := make(chan []byte, 1)
	go func() {
		b, _ := io.ReadAll(io.LimitReader(in, hookInputMax))
		got <- b
	}()
	select {
	case b := <-got:
		if len(strings.TrimSpace(string(b))) == 0 {
			return h, nil
		}
		return h, json.Unmarshal(b, &h)
	case <-time.After(hookInputWait):
		return h, errors.New("the hook's input did not end")
	}
}

// waiterArmed says whether a background task runs a baton waiter.
func waiterArmed(h hookInput) bool {
	for _, t := range *h.BackgroundTasks {
		for _, w := range []string{"inbox follow", "inbox wait", "baton wait"} {
			if strings.Contains(t.Command, w) {
				return true
			}
		}
	}
	return false
}

// runHook prints what the hook adds and marks it read; it reports any
// failure on errw and never fails the hook.
func runHook(in io.Reader, out, errw io.Writer, g *Globals, reader, event string, stopWithoutWaiter bool) {
	report := func(err error) { fmt.Fprintf(errw, "baton inbox read --hook %s: %v\n", event, err) }
	var input hookInput
	if claudeEvents[event] {
		var err error
		if input, err = readHookInput(in); err != nil {
			// It may be a subagent's or a continuing stop's: show nothing.
			report(fmt.Errorf("reading the hook's input: %w", err))
			return
		}
	}
	if event == "PostToolUse" && !guardHookRenews.Off() {
		// Any tool call, a subagent's too, is the agent at work.
		renewHeld(g)
	}
	if input.AgentID != "" || (event == "Stop" && input.StopHookActive) {
		return
	}
	told, saidNotices, err := hookNoticesDue(g)
	if err != nil {
		report(err)
	}
	var fresh []rawLine
	f, err := inboxFor(g, reader)
	if err == nil {
		fresh, err = unread(f)
	}
	if err != nil {
		report(err)
		if len(told) == 0 {
			return
		}
	}
	shown, size := fresh, 0
	for i, l := range fresh {
		size += len(l.Line) + 1
		if i == hookMaxLines || (i > 0 && size > hookMaxBytes) {
			shown = fresh[:i]
			break
		}
	}
	var text string
	switch {
	case len(told)+len(shown) > 0:
		var b strings.Builder
		if len(told) > 0 {
			b.WriteString("Baton tells you:\n")
		}
		for _, n := range told {
			b.WriteString(n + "\n")
		}
		if len(shown) == 0 {
			text = b.String()
			break
		}
		fmt.Fprintf(&b, "Baton: %d new in your inbox, heard by baton listen. What is new and what waits on you: baton needs.\n", len(shown))
		for _, l := range shown {
			b.WriteString(l.Line + "\n")
		}
		if more := len(fresh) - len(shown); more > 0 {
			fmt.Fprintf(&b, "%d more unread: baton inbox read --reader %s prints them.\n", more, reader)
		}
		text = b.String()
	case event == "Stop" && stopWithoutWaiter && input.BackgroundTasks != nil && !waiterArmed(input):
		text = "No Baton waiter is armed in this session, so nothing would wake you. Start one before you stop: Monitor on `baton inbox follow`, or `baton inbox wait` as a background task, started again after each exit.\n"
	default:
		return
	}
	var outb []byte
	switch {
	case event == "Stop":
		outb, _ = json.Marshal(map[string]string{"decision": "block", "reason": text})
		outb = append(outb, '\n')
	case claudeEvents[event]:
		outb, _ = json.Marshal(map[string]any{"hookSpecificOutput": map[string]string{"hookEventName": event, "additionalContext": text}})
		outb = append(outb, '\n')
	default:
		outb = []byte(text)
	}
	if _, err := out.Write(outb); err != nil {
		report(err)
		return
	}
	if len(told) > 0 {
		if err := saidNotices(); err != nil {
			report(err)
		}
	}
	if len(shown) > 0 {
		if err := f.writeOffset(shown[len(shown)-1].N); err != nil {
			report(err)
		}
	}
}
