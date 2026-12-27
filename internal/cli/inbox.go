package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/spf13/cobra"
)

// The inbox (BAT-D110 A): baton listen appends, baton inbox reads.
const (
	// inboxDir is the inbox's directory in the configuration directory.
	inboxDir = "inbox"
	// inboxCap is how many lines the inbox keeps; inboxKeep how long.
	inboxCap  = 10000
	inboxKeep = 7 * 24 * time.Hour
	// inboxReader is the reader baton inbox reads as with no --reader.
	inboxReader = "default"
)

// inboxLine is one line of the inbox.
type inboxLine struct {
	// N numbers the inbox's lines from 1; it never repeats, so a reader's
	// offset holds when old lines are dropped.
	N int64 `json:"n"`
	// Kind is event, revoked (the listener parked), gap (the listener's
	// place is not in the server's history, or a workspace is gone, new or
	// back, so events may be missing before it) or dropped.
	Kind   string          `json:"kind"`
	Seq    int64           `json:"seq,omitempty"`
	WS     string          `json:"ws,omitempty"`
	At     int64           `json:"at,omitempty"`
	Type   string          `json:"type,omitempty"`
	Object string          `json:"object,omitempty"`
	Why    string          `json:"why,omitempty"`
	Actor  string          `json:"actor,omitempty"`
	Line   string          `json:"line"`
	Data   json.RawMessage `json:"data,omitempty"`
	// Dropped is a dropped line's count of the lines dropped before it.
	Dropped int64 `json:"dropped,omitempty"`
	// Heard is when the listener wrote it, in UTC milliseconds.
	Heard int64 `json:"heard"`
}

// rawLine is a complete line read from the inbox, as written.
type rawLine struct {
	inboxLine
	raw []byte
}

// readInbox reads the inbox's complete lines; a last line still being
// written, with no newline yet, is left for the next read. A missing inbox
// is empty.
func readInbox(path string) ([]rawLine, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []rawLine
	for {
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			return out, nil
		}
		line := b[:i]
		b = b[i+1:]
		var l rawLine
		if json.Unmarshal(line, &l.inboxLine) != nil || l.N <= 0 {
			continue
		}
		l.raw = line
		out = append(out, l)
	}
}

// inboxWriter appends to the inbox; only the listener holding its lock
// writes.
type inboxWriter struct {
	path  string
	cap   int
	next  int64
	count int
	// first is when the oldest line was written.
	first int64
}

// openInbox opens the inbox for appending; its next line is numbered past
// its last line and past floor, the highest n it may have held (a deleted
// inbox's lines are never numbered again).
func openInbox(path string, cap int, floor int64) (*inboxWriter, error) {
	lines, err := readInbox(path)
	if err != nil {
		return nil, err
	}
	w := &inboxWriter{path: path, cap: max(cap, 1), next: max(floor, 0) + 1, count: len(lines)}
	if len(lines) > 0 {
		w.next = max(w.next, lines[len(lines)-1].N+1)
		// A leading dropped line was heard when the inbox was trimmed:
		// the oldest line kept is the one after it.
		if lines[0].Kind == "dropped" {
			lines = lines[1:]
		}
		if len(lines) > 0 {
			w.first = lines[0].Heard
		}
	}
	return w, nil
}

// add appends lines, numbering them, and syncs before it returns, so the
// cursor moves past an event only once it is on disk. Past the cap (and a
// tenth, so the file is not rewritten at every event) or the time kept, the
// oldest lines are dropped.
func (w *inboxWriter) add(lines ...inboxLine) error {
	if len(lines) == 0 {
		return nil
	}
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	// A last line left half-written (a stop mid-write, a full disk) is
	// ended first, so the next line is not joined to it and lost.
	last := []byte{'\n'}
	if fi, err := f.Stat(); err == nil && fi.Size() > 0 {
		_, _ = f.ReadAt(last, fi.Size()-1)
	}
	if last[0] != '\n' {
		buf.WriteByte('\n')
	}
	now := time.Now().UnixMilli()
	for _, l := range lines {
		l.N, l.Heard = w.next, now
		w.next++
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(l); err != nil {
			f.Close()
			return err
		}
	}
	if _, err := f.Write(buf.Bytes()); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if w.first == 0 {
		w.first = now
	}
	w.count += len(lines)
	if w.count > w.cap+w.cap/10 || w.first > 0 && now-w.first > inboxKeep.Milliseconds() {
		return w.trim(now)
	}
	return nil
}

// trim drops the oldest lines past the cap and the time kept, and puts a
// dropped line first, numbered as the last line it stands for.
func (w *inboxWriter) trim(now int64) error {
	lines, err := readInbox(w.path)
	if err != nil {
		return err
	}
	var dropped, lastN int64
	if len(lines) > 0 && lines[0].Kind == "dropped" {
		dropped, lastN = lines[0].Dropped, lines[0].N
		lines = lines[1:]
	}
	cut := max(len(lines)-w.cap, 0)
	for cut < len(lines) && now-lines[cut].Heard > inboxKeep.Milliseconds() {
		cut++
	}
	if cut > 0 {
		dropped += int64(cut)
		lastN = lines[cut-1].N
		lines = lines[cut:]
	}
	var buf bytes.Buffer
	if dropped > 0 {
		b, err := json.Marshal(inboxLine{N: lastN, Kind: "dropped", Dropped: dropped, Heard: now,
			Line: fmt.Sprintf("%d older lines were dropped: the inbox keeps %d lines and %d days", dropped, w.cap, int(inboxKeep.Hours()/24))})
		if err != nil {
			return err
		}
		buf.Write(append(b, '\n'))
	}
	for _, l := range lines {
		buf.Write(append(l.raw, '\n'))
	}
	if err := writeFileAtomic(w.path, buf.Bytes()); err != nil {
		return err
	}
	w.count = len(lines)
	if dropped > 0 {
		w.count++
	}
	w.first = now
	if len(lines) > 0 {
		w.first = lines[0].Heard
	}
	return nil
}

// writeFileAtomic writes path owner-only through a file beside it, renamed
// into place.
func writeFileAtomic(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// jsonBytes is v as JSON, for the small files the listener writes.
func jsonBytes(v any) []byte {
	b, _ := json.MarshalIndent(v, "", "  ")
	return append(b, '\n')
}

// inboxFiles are the paths of a session's inbox and of a reader's offset.
type inboxFiles struct{ inbox, offset string }

func inboxFor(g *Globals, reader string) (inboxFiles, error) {
	d, _, err := listenDir(g)
	if err != nil {
		return inboxFiles{}, err
	}
	if !sessionName.MatchString(reader) {
		return inboxFiles{}, Exit(ExitRefused, fmt.Errorf("--reader %q is not a reader name: use lower-case letters, digits and '-', at most 32", reader))
	}
	dir := filepath.Join(d.path, inboxDir)
	return inboxFiles{inbox: filepath.Join(dir, d.name+".jsonl"), offset: filepath.Join(dir, d.name+"."+reader+".offset")}, nil
}

// readOffset is the last line n the reader has read; 0 when none.
func (f inboxFiles) readOffset() (int64, error) {
	b, err := os.ReadFile(f.offset)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(string(bytes.TrimSpace(b)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s does not hold a line number: %w", f.offset, err)
	}
	return n, nil
}

func (f inboxFiles) writeOffset(n int64) error {
	if err := os.MkdirAll(filepath.Dir(f.offset), 0o700); err != nil {
		return err
	}
	return writeFileAtomic(f.offset, []byte(strconv.FormatInt(n, 10)+"\n"))
}

// newer are the lines past n.
func newer(lines []rawLine, n int64) []rawLine {
	for i, l := range lines {
		if l.N > n {
			return lines[i:]
		}
	}
	return nil
}

// printInbox writes lines: as written, in JSON, or their text.
func printInbox(out io.Writer, g *Globals, lines []rawLine) error {
	for _, l := range lines {
		var err error
		if g.JSON {
			_, err = fmt.Fprintf(out, "%s\n", l.raw)
		} else {
			_, err = fmt.Fprintln(out, l.Line)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// newInbox is `baton inbox`.
func newInbox(g *Globals) *cobra.Command {
	var reader string
	cmd := &cobra.Command{
		Use:   "inbox list|read|wait|follow|ack",
		Short: "Read the inbox baton listen keeps on this host",
		Long: `Read the inbox that baton listen keeps, <config>/inbox/<session>.jsonl, with
no call to the server. --session names the listener's session ("listen"
unless given).

Each reader (--reader, "default" unless given) keeps its own place, the last
line it read, in <config>/inbox/<session>.<reader>.offset, so a Monitor, a
hook and a person reading the same inbox never take lines from each other.
The inbox says what was heard; baton needs says what is new and what waits
on the agent.

Off a terminal each line is printed as the inbox holds it, in JSON; on one,
its text.`,
		Args: cobra.NoArgs,
	}
	cmd.PersistentFlags().StringVar(&reader, "reader", inboxReader, "the reader whose place is kept")

	var onlyNew bool
	list := &cobra.Command{
		Use:   "list [--new]",
		Short: "Print the inbox's lines, or with --new those past this reader's place",
		Long:  "Print the inbox's lines, or with --new only those past this reader's place. It does not move the place: baton inbox ack does.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f, err := inboxFor(g, reader)
			if err != nil {
				return err
			}
			lines, err := readInbox(f.inbox)
			if err != nil {
				return err
			}
			if onlyNew {
				n, err := f.readOffset()
				if err != nil {
					return err
				}
				lines = newer(lines, n)
			}
			return printInbox(cmd.OutOrStdout(), g, lines)
		},
	}
	list.Flags().BoolVar(&onlyNew, "new", false, "only the lines past this reader's place")

	var through int64
	ack := &cobra.Command{
		Use:   "ack [--through N]",
		Short: "Mark the inbox read, for this reader, to its last line or to line N",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f, err := inboxFor(g, reader)
			if err != nil {
				return err
			}
			n := through
			if n <= 0 {
				lines, err := readInbox(f.inbox)
				if err != nil {
					return err
				}
				if len(lines) == 0 {
					fmt.Fprintln(cmd.OutOrStdout(), "The inbox is empty.")
					return nil
				}
				n = lines[len(lines)-1].N
			}
			if err := f.writeOffset(n); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Read through line %d, for reader %s.\n", n, reader)
			return nil
		},
	}
	ack.Flags().Int64Var(&through, "through", 0, "mark read through line N (default: the last line)")

	var every time.Duration
	follow := &cobra.Command{
		Use:   "follow [--every DURATION]",
		Short: "Print this reader's unread lines, then each new line as it comes, until stopped",
		Long: `Print this reader's unread lines, then each new line as baton listen appends
it, until stopped. Each line printed is marked read for the reader, so a
follow started again prints nothing twice. It reads the local file only,
looking every --every, so running it again loses nothing. Run it under a
harness's monitor (Claude Code's Monitor) to wake an idle agent on each line.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f, err := inboxFor(g, reader)
			if err != nil {
				return err
			}
			return followInbox(cmd.Context(), cmd.OutOrStdout(), g, f, every)
		},
	}
	follow.Flags().DurationVar(&every, "every", 500*time.Millisecond, "how often to look for new lines")

	cmd.AddCommand(list, follow, ack, newInboxWait(g, &reader), newInboxRead(g, &reader))
	return cmd
}

// followInbox prints the reader's new lines as they come, until ctx ends.
func followInbox(ctx context.Context, out io.Writer, g *Globals, f inboxFiles, every time.Duration) error {
	if every <= 0 {
		every = 500 * time.Millisecond
	}
	seen := ""
	for {
		if mark := fileMark(f.inbox); mark != seen {
			seen = mark
			n, err := f.readOffset()
			if err != nil {
				return err
			}
			lines, err := readInbox(f.inbox)
			if err != nil {
				return err
			}
			if fresh := newer(lines, n); len(fresh) > 0 {
				if err := printInbox(out, g, fresh); err != nil {
					return err
				}
				if err := f.writeOffset(fresh[len(fresh)-1].N); err != nil {
					return err
				}
			}
		}
		if !sleepCtx(ctx, every) {
			return nil
		}
	}
}
