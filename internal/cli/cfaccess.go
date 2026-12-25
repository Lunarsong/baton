package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"baton/internal/client"
	"baton/internal/guard"
)

var (
	guardAccessHeaders = guard.Declare("cli_access_headers",
		"baton's client commands send no Cloudflare Access headers, so a host off the server's cannot pass Access")
	guardAccessPrivate = guard.Declare("cli_access_private",
		"a Cloudflare Access file that other users can read is used")
)

// accessFile is what cf-access.json holds: one Cloudflare Access service
// token, for one https server. Formatting one, with any verb, names its
// server and Client ID (client.ShownClientID) and never its secret.
type accessFile struct {
	Server       string `json:"server"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

func (a accessFile) String() string {
	id, _ := client.ShownClientID(a.ClientID)
	return fmt.Sprintf("Cloudflare Access service token for %s (Client ID %s)", a.Server, id)
}

func (a accessFile) GoString() string {
	id, _ := client.ShownClientID(a.ClientID)
	return fmt.Sprintf("cli.accessFile{Server: %q, ClientID: %q}", a.Server, id)
}

// Format makes every verb print String, or GoString for %#v.
func (a accessFile) Format(f fmt.State, verb rune) {
	if verb == 'v' && f.Flag('#') {
		_, _ = io.WriteString(f, a.GoString())
		return
	}
	_, _ = io.WriteString(f, a.String())
}

// The limits on what cf-access set reads.
const (
	// accessValueMax bounds the Client ID and the Client Secret, each.
	accessValueMax = 1024
	// accessInputMax bounds standard input when it is not a terminal.
	accessInputMax = 4096
)

// validAccessValue reports whether s is 1 to 1,024 visible ASCII
// characters, so that it fits a header and holds no space or line break.
func validAccessValue(s string) bool {
	if len(s) == 0 || len(s) > accessValueMax {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x21 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

// readAccess reads dir's cf-access.json: found is false when there is
// none. A file other users may read is refused, exit 2, as credentials.json
// is. A file that is not valid JSON, or fails a check, is reported as
// damaged without the decoder's own message, which may quote a character
// of the secret.
func readAccess(dir string) (a *accessFile, found bool, err error) {
	p := filepath.Join(dir, cfAccessFile)
	st, err := os.Stat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !guardAccessPrivate.Off() {
		if err := checkPrivate(p, st.Mode(), "chmod 600"); err != nil {
			return nil, false, err
		}
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, false, err
	}
	damaged := fmt.Errorf("%s is damaged: store the token again with baton cf-access set", p)
	var f accessFile
	if json.Unmarshal(b, &f) != nil {
		return nil, false, damaged
	}
	srv, err := client.ParseServer(f.Server)
	if err != nil || !strings.HasPrefix(srv, "https://") || !validAccessValue(f.ClientID) || !validAccessValue(f.ClientSecret) {
		return nil, false, damaged
	}
	f.Server = srv
	return &f, true, nil
}

// accessServer reads only the server a cf-access.json names, whatever the
// file's mode, for messages and for cf-access remove; "" when there is
// none it can read.
func accessServer(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, cfAccessFile))
	if err != nil {
		return ""
	}
	var f struct {
		Server string `json:"server"`
	}
	if json.Unmarshal(b, &f) != nil {
		return ""
	}
	srv, err := client.ParseServer(f.Server)
	if err != nil {
		return ""
	}
	return srv
}

// edgeDelay is the first wait before the client retries a proxy's error
// page; the tests shorten it.
var edgeDelay = time.Second

// newClient returns a client for o. Every client command makes its client
// here, so that each sends the Cloudflare Access token that dir, the
// configuration directory, holds: client.New keeps it only for its own
// https origin. dir is "" when there is none. A damaged or open
// cf-access.json fails the command before anything is sent. The notices of
// its replies are kept in g's box, for the command to say.
func newClient(g *Globals, dir string, o client.Options) (*client.Client, error) {
	o.EdgeDelay = edgeDelay
	o.Answered = g.notices.heard
	if dir != "" && !guardAccessHeaders.Off() {
		a, found, err := readAccess(dir)
		if err != nil {
			return nil, err
		}
		if found {
			o.Access = &client.Access{Server: a.Server, ClientID: a.ClientID, ClientSecret: a.ClientSecret}
		}
	}
	return client.New(o)
}

// accessShown is what cf-access set and show print with --json: never the
// secret, and the Client ID as client.ShownClientID shows it.
type accessShown struct {
	Server         string `json:"server"`
	ClientID       string `json:"client_id"`
	File           string `json:"file"`
	ReplacedServer string `json:"replaced_server,omitempty"`
}

// newCFAccess is `baton cf-access set|show|remove`.
func newCFAccess(g *Globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cf-access",
		Short: "Store, show or remove this host's Cloudflare Access service token",
		Long: `Behind a Cloudflare tunnel, agents on other hosts reach Baton at its API
hostname, where Cloudflare Access admits only the service tokens its policy
names. baton cf-access set keeps this host's token owner-only in
<config>/cf-access.json, read from standard input so that the secret is never
on a command line. baton enroll, session and call then send its two headers
to that one server, over https only, and to no other.

Agents on the server's own host use http://127.0.0.1:8080 and need no token.`,
	}
	cmd.AddCommand(newCFAccessSet(g), newCFAccessShow(g), newCFAccessRemove(g))
	return cmd
}

// newCFAccessSet is `baton cf-access set --server URL`.
func newCFAccessSet(g *Globals) *cobra.Command {
	var server string
	cmd := &cobra.Command{
		Use:   "set --server URL",
		Short: "Store this host's Cloudflare Access service token, read from standard input",
		Long: `Store the Cloudflare Access service token for the API hostname named by
--server, replacing any token stored before. It reads the Client ID and the
Client Secret from standard input: at a terminal it asks for each and shows
neither; otherwise it reads two lines, the Client ID then the Client Secret,
or the dashboard's CF-Access-Client-Id: and CF-Access-Client-Secret: lines.

Never type the secret into a command line, a pipeline included: the shell's
history keeps it. Pipe only from a secret store, or from variables the
environment already holds:

  printf '%s\n%s\n' "$CF_ID" "$CF_SECRET" | baton cf-access set --server https://baton-api.example.org

In PowerShell, two strings piped reach it as two lines:

  $env:CF_ID, $env:CF_SECRET | baton.exe cf-access set --server https://baton-api.example.org

Give a file or a pipe as UTF-8 or ASCII, not UTF-16. Replacing or removing
the file does not revoke a token in Access.`,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return errors.New("baton cf-access set takes no argument: it reads the Client ID and Client Secret from standard input, so that the secret is never on a command line")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if server == "" {
				return errors.New("--server is required: the https URL of the API hostname, such as https://baton-api.example.org")
			}
			srv, err := client.ParseServer(server)
			if err != nil {
				return fmt.Errorf("--server: %w", err)
			}
			if !strings.HasPrefix(srv, "https://") {
				return fmt.Errorf("--server %s is not https: Cloudflare Access headers are sent only over https, so a token is stored only for an https server", srv)
			}
			id, secret, err := readAccessValues(cmd.InOrStdin(), cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			d, err := g.configDir()
			if err != nil {
				return err
			}
			if err := d.open(true); err != nil {
				return err
			}
			old := accessServer(d.path)
			if err := d.writeJSON(cfAccessFile, accessFile{Server: srv, ClientID: id, ClientSecret: secret}); err != nil {
				return fmt.Errorf("storing the token: %w", err)
			}
			idShown, full := client.ShownClientID(id)
			shown := accessShown{Server: srv, ClientID: idShown, File: d.file(cfAccessFile)}
			if old != "" && !client.SameOrigin(old, srv) {
				shown.ReplacedServer = old
			}
			if g.JSON {
				return printJSON(cmd.OutOrStdout(), shown)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintf(w, "Stored the Cloudflare Access service token for %s (Client ID %s) owner-only in %s.\n", srv, idShown, shown.File)
			if !full {
				fmt.Fprintf(w, "Its Client ID does not end in .access, as Cloudflare's do, so it is not shown: if the Client Secret came first, store the two again, the Client ID first.\n")
			}
			fmt.Fprintf(w, "baton enroll, session and call send it to that server only, over https.\n")
			if shown.ReplacedServer != "" {
				fmt.Fprintf(w, "It replaces the token stored for %s; replacing the file does not revoke that token in Access.\n", shown.ReplacedServer)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&server, "server", "", "the https URL of the API hostname, as baton enroll --server names it (required)")
	return cmd
}

// errAccessInput is the refusal of standard input that holds neither form.
var errAccessInput = errors.New("standard input must hold the service token's Client ID and Client Secret: two lines, or the dashboard's CF-Access-Client-Id: and CF-Access-Client-Secret: lines; nothing was stored")

// accessWaitHint is how long cf-access set reads standard input that is
// not a terminal before it says what it waits for; the tests shorten it.
var accessWaitHint = time.Second

// readAccessValues reads the Client ID and the Client Secret from in: at a
// terminal, with a prompt for each on stderr and echo off; otherwise as a
// stream of at most 4 KiB, whatever in is (a pipe, a file, /dev/null or
// NUL). When such a stream has not ended within accessWaitHint, it says on
// stderr what it waits for, and what to do in either case: a pipe from a
// secret store waiting to be unlocked is waited for, and a person typing
// where nothing hides it, as in Git Bash's mintty running baton.exe
// without winpty, stops. No error quotes what it read.
func readAccessValues(in io.Reader, stderr io.Writer) (id, secret string, err error) {
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		lines, err := promptAccess(f, stderr)
		if err != nil {
			return "", "", err
		}
		return parseAccess(lines)
	}
	type read struct {
		b   []byte
		err error
	}
	done := make(chan read, 1)
	go func() {
		b, err := io.ReadAll(io.LimitReader(in, accessInputMax+1))
		done <- read{b, err}
	}()
	var r read
	select {
	case r = <-done:
	case <-time.After(accessWaitHint):
		fmt.Fprintln(stderr, "baton: reading the Client ID and the Client Secret from standard input until it ends. If a pipe is still producing them, as a secret store waiting to be unlocked may, wait. If you are typing them here, they are shown, since this is not a terminal: press Ctrl-C, then run it at a terminal (in Git Bash, winpty baton.exe cf-access set) or pipe the two values in")
		r = <-done
	}
	if r.err != nil {
		return "", "", errors.New("reading standard input failed; nothing was stored")
	}
	b := r.b
	if len(b) > accessInputMax {
		return "", "", errors.New("standard input is over 4,096 bytes: it must hold only the Client ID and the Client Secret; nothing was stored")
	}
	if bytes.HasPrefix(b, []byte{0xff, 0xfe}) || bytes.HasPrefix(b, []byte{0xfe, 0xff}) || bytes.IndexByte(b, 0) >= 0 {
		return "", "", errors.New(`standard input is UTF-16, as Notepad's "Unicode" and Windows PowerShell's > write a file: give the two lines as UTF-8 or ASCII; nothing was stored`)
	}
	return parseAccess(strings.Split(string(b), "\n"))
}

// promptAccess asks for the two values at the terminal f, reading each with
// term.ReadPassword. Either prompt takes a bare value or one of the
// dashboard's header lines. Echo is off from before the first prompt until
// both values are read: ReadPassword turns echo off as it starts and, as it
// returns, restores the settings it found, which echoOff has already made
// silent. So the dashboard's two lines pasted at the first prompt, even in
// more than one write, reach the terminal while echo is off: the second
// waits in the terminal's input, unshown, and the second read takes it at
// once. Ctrl-C at a prompt restores the terminal and stores nothing: Go's
// exit on an interrupt runs no deferred function, so the interrupt is
// caught while it prompts.
func promptAccess(f *os.File, stderr io.Writer) ([]string, error) {
	fd := int(f.Fd())
	state, err := term.GetState(fd)
	if err != nil {
		return nil, fmt.Errorf("reading the terminal's state: %w", err)
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	done := make(chan struct{})
	defer func() {
		signal.Stop(sig)
		close(done)
	}()
	go func() {
		select {
		case <-sig:
			_ = term.Restore(fd, state)
			fmt.Fprintln(stderr, "\nbaton: interrupted; nothing was stored")
			os.Exit(130)
		case <-done:
		}
	}()
	if err := echoOff(fd); err != nil {
		return nil, fmt.Errorf("turning the terminal's echo off: %w", err)
	}
	defer func() { _ = term.Restore(fd, state) }()
	var lines []string
	for i, prompt := range []string{"Client ID (not shown): ", "Client Secret (not shown): "} {
		if i > 0 && betweenPrompts != nil {
			betweenPrompts()
		}
		fmt.Fprint(stderr, prompt)
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(stderr)
		if err != nil {
			return nil, errAccessInput
		}
		lines = append(lines, string(b))
	}
	return lines, nil
}

// betweenPrompts, when set, runs after the Client ID is read and before the
// Client Secret is asked for; tests read the terminal's settings there.
var betweenPrompts func()

// headerLine is one of the dashboard's two lines: the header's name, in
// any case, a colon, and the value.
var headerLine = regexp.MustCompile(`^(?i:cf-access-client-(id|secret))[ \t]*:[ \t]*(.*)$`)

// parseAccess reads the Client ID and the Client Secret from lines: the
// dashboard's two header lines in either order, or two bare lines, the
// Client ID first. A byte-order mark and each \r are dropped, since
// PowerShell and Notepad add them, and empty lines are skipped.
func parseAccess(lines []string) (id, secret string, err error) {
	var kept []string
	for i, l := range lines {
		if i == 0 {
			l = strings.TrimPrefix(l, "\ufeff")
		}
		l = strings.Trim(strings.ReplaceAll(l, "\r", ""), " \t")
		if l != "" {
			kept = append(kept, l)
		}
	}
	if len(kept) != 2 {
		return "", "", errAccessInput
	}
	h0, h1 := headerLine.FindStringSubmatch(kept[0]), headerLine.FindStringSubmatch(kept[1])
	switch {
	case h0 != nil && h1 != nil:
		k0, k1 := strings.ToLower(h0[1]), strings.ToLower(h1[1])
		switch {
		case k0 == "id" && k1 == "secret":
			id, secret = h0[2], h1[2]
		case k0 == "secret" && k1 == "id":
			id, secret = h1[2], h0[2]
		default:
			return "", "", errAccessInput
		}
	case h0 != nil || h1 != nil:
		return "", "", errAccessInput
	default:
		id, secret = kept[0], kept[1]
		// Cloudflare's Client IDs end in .access; no other format check is
		// made, so a change in Cloudflare's format locks no one out.
		if strings.HasSuffix(secret, ".access") && !strings.HasSuffix(id, ".access") {
			return "", "", errors.New("the second line ends in .access, as a Client ID does, and the first does not: give the Client ID first; nothing was stored")
		}
	}
	if !validAccessValue(id) || !validAccessValue(secret) {
		return "", "", errors.New("the Client ID and the Client Secret must each be 1 to 1,024 visible ASCII characters, with no space; nothing was stored")
	}
	return id, secret, nil
}

// newCFAccessShow is `baton cf-access show`.
func newCFAccessShow(g *Globals) *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Show the Cloudflare Access service token's server and Client ID, never its secret",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			d, err := g.configDir()
			if err != nil {
				return err
			}
			none := fmt.Errorf("no Cloudflare Access service token is stored in %s: baton cf-access set --server URL stores one from standard input", d.path)
			if err := d.open(false); err != nil {
				if errors.Is(err, errNoConfig) {
					return none
				}
				return err
			}
			a, found, err := readAccess(d.path)
			if err != nil {
				return err
			}
			if !found {
				return none
			}
			idShown, _ := client.ShownClientID(a.ClientID)
			shown := accessShown{Server: a.Server, ClientID: idShown, File: d.file(cfAccessFile)}
			if g.JSON {
				return printJSON(cmd.OutOrStdout(), shown)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Cloudflare Access service token for %s (Client ID %s), stored in %s. Its secret is not shown.\n",
				a.Server, idShown, shown.File)
			return nil
		},
	}
}

// accessRemoved is what cf-access remove prints with --json.
type accessRemoved struct {
	Removed bool   `json:"removed"`
	Server  string `json:"server,omitempty"`
	File    string `json:"file"`
}

// newCFAccessRemove is `baton cf-access remove`: it removes the file
// whatever its state, owner-only, open to other users or damaged, since
// removing it is the safe action.
func newCFAccessRemove(g *Globals) *cobra.Command {
	return &cobra.Command{
		Use:   "remove",
		Short: "Remove the Cloudflare Access service token; this does not revoke it in Access",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			d, err := g.configDir()
			if err != nil {
				return err
			}
			p := d.file(cfAccessFile)
			if _, err := os.Lstat(p); errors.Is(err, fs.ErrNotExist) {
				if g.JSON {
					return printJSON(cmd.OutOrStdout(), accessRemoved{File: p})
				}
				fmt.Fprintf(cmd.OutOrStdout(), "No Cloudflare Access service token is stored in %s.\n", d.path)
				return nil
			}
			srv := accessServer(d.path)
			if err := os.Remove(p); err != nil {
				return err
			}
			if g.JSON {
				return printJSON(cmd.OutOrStdout(), accessRemoved{Removed: true, Server: srv, File: p})
			}
			const notRevoked = "Removing it does not revoke it: if it may have leaked, revoke it in Access."
			if srv != "" {
				fmt.Fprintf(cmd.OutOrStdout(), "Removed the Cloudflare Access service token for %s from %s. %s\n", srv, d.path, notRevoked)
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "Removed %s. %s\n", p, notRevoked)
			}
			return nil
		},
	}
}

// accessFix says what to do about an Access sign-in or refusal at server,
// by what dir's cf-access.json holds.
func accessFix(dir, server string) string {
	p := filepath.Join(dir, cfAccessFile)
	if _, err := os.Stat(p); errors.Is(err, fs.ErrNotExist) || dir == "" {
		where := "this host's configuration directory"
		if dir != "" {
			where = dir
		}
		return fmt.Sprintf("Fix: no Cloudflare Access service token is stored in %s; store this host's with baton cf-access set --server %s (it reads standard input)", where, server)
	}
	if other := accessServer(dir); other != "" && !client.SameOrigin(other, server) {
		return fmt.Sprintf("Fix: %s holds the token for %s, not %s; use --server %s, or store this server's token with baton cf-access set --server %s",
			p, other, server, other, server)
	}
	return fmt.Sprintf("Fix: the token in %s may be wrong, expired or revoked, or not named in the API hostname's policy; ask whoever manages the Cloudflare account for a new one and store it with baton cf-access set --server %s",
		p, server)
}
