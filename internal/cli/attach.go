package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"baton/internal/api"
	"baton/internal/client"
	"baton/internal/guard"
	"baton/internal/registry"
)

// The guards of baton attach (appendix A11's uploads; slice 4 plan,
// section 10).
var (
	guardAttachTree = guard.Declare("attach_path_tree",
		"baton attach reads a path outside the directory tree it was started in, a dot-directory, or Baton's own configuration directory")
	guardAttachLocalLint = guard.Declare("attach_local_lint",
		"baton attach sends a file the lint refuses, rather than refusing it locally with its lines and sending nothing")
)

// newAttach is baton attach: upload a file to a ticket, and its
// subcommands to withdraw, list and read attachments.
func newAttach(g *Globals) *cobra.Command {
	var metaPairs []string
	var entry, key, charset, caption, still string
	var allowOutside bool
	cmd := &cobra.Command{
		Use:   "attach TICKET FILE|FOLDER [--caption WORDS] [--meta name=value]... [--entry ID] [--charset NAME] [--key KEY] [--still PICTURE]",
		Short: "Upload a file to a ticket: a log, a screenshot, an archive of them, or an interactive page",
		Long: `Upload a file to a ticket (attachment.upload), at most 25 MB: text in UTF-8,
UTF-16 or a declared single-byte charset (--charset), a PNG, JPEG, GIF or WebP picture, or
a gzip or zip of them.

An interactive page is a folder with index.html at its root (its CSS,
scripts, pictures and data beside it), a lone HTML file, or a zip with
index.html at its root: baton attach zips the folder (dot-files left out,
no links) and uploads it as a page, at most 200 files and 50 MB of HTML,
CSS, JavaScript, JSON, SVG, text, PNG, JPEG, GIF and WebP. People open it
in Baton, on a server reached over https or on the server's own computer,
where it runs in a sandbox apart from their session and loads only its own
files: each outside address (http:// or https://) its files name is listed
as a warning, since it will not load; copy such files into the folder. Its
script can still reach the internet through WebRTC, which no page policy
closes, so Baton tells people not to type passwords or secrets into it.
--still PICTURE puts a PNG at the page's root as preview.png, the picture
its card shows; without one the card shows its title.

The file must be inside the directory tree baton attach was started in, after
links are resolved, and in no dot-directory and not in Baton's configuration
directory; a person at a terminal may pass --allow-outside. Only its base name
is sent. Its text, an archive's members and a picture's metadata are linted
here first, with Baton's default rules: a match is reported with its line and
nothing is sent (exit 5). The server lints it again with the workspace's own
rules. A picture's location or a picture inside its metadata is refused: remove
the location and metadata (for example with exiftool -all= FILE), then attach it
again.

An agent's upload carries an idempotency key; by default it is made from the
ticket, the file's SHA-256, its base name, --entry and the --meta pairs, so
running the same command again answers the first upload, while the same bytes
under another name or with other metadata are a new upload, stored once. To
upload a file again after withdrawing it, pass a new --key.

It prints the acknowledgement: the attachment's id, its hash's start, its size,
whether the bytes were stored already, and its thumbnail's state. Under it is
the line that cites the file in a note or a decision's context, which the web
shows in place:

  ![a-desktop.png](attachment:at_…)

An option's text is plain: its picture goes in its images instead, as
{"image":"attachment:at_…","caption":"On a desktop"}.

--caption sets its words, the file's name by default. With --json, the
default off a terminal, the line is cite, beside the server's reply.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			ticket, file := args[0], args[1]
			meta, err := parseMeta(metaPairs)
			if err != nil {
				return err
			}
			if charset != "" {
				meta["charset"] = charset
			}
			path, err := attachPath(g, file, allowOutside)
			if err != nil {
				return Exit(ExitRefused, err)
			}
			if still != "" {
				if still, err = attachPath(g, still, allowOutside); err != nil {
					return Exit(ExitRefused, err)
				}
			}
			pg, isPage, err := asPage(path, still)
			if err != nil {
				return Exit(ExitRefused, err)
			}
			name, kind := filepath.Base(path), ""
			var data []byte
			if isPage {
				data, name, kind = pg.data, pg.name, api.AttachmentPage
				for _, w := range pg.warnings {
					fmt.Fprintf(cmd.ErrOrStderr(), "baton attach: %s\n", w)
				}
			} else if data, err = readCapped(path); err != nil {
				return Exit(ExitRefused, err)
			}
			if !guardAttachLocalLint.Off() {
				if report, ok := lintLocally(data, name, meta["charset"], isPage); !ok {
					fmt.Fprint(cmd.ErrOrStderr(), report)
					return Exit(ExitLint, fmt.Errorf("%s was not sent: the lint matched it. Fix: remove each match and attach it again", name))
				}
			}
			if key == "" {
				key = uploadKey(ticket, name, entry, meta, data)
			}
			spec, _ := operations().Spec("attachment.upload")
			c, dir, err := heldClient(g, spec)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), uploadTimeout)
			defer cancel()
			out, res, err := c.Upload(ctx, ticket, name, strings.NewReader(string(data)),
				client.UploadForm{IdempotencyKey: key, Entry: entry, Meta: meta, Kind: kind})
			if res == nil && err != nil {
				return requestFailed("attachment.upload", uploadTimeout, err)
			}
			if !res.OK() {
				if g.JSON && res.Problem != nil {
					_ = printBody(cmd.OutOrStdout(), g, res.Body)
				}
				return refused(res, dir)
			}
			if err != nil {
				return unreadable(res, err, "")
			}
			a := out.Attachment
			words := caption
			if strings.TrimSpace(words) == "" {
				words = name
			}
			cite := api.AttachmentCite(words, a.ID)
			if g.JSON {
				return printBody(cmd.OutOrStdout(), g, withCite(res.Body, cite))
			}
			stored := ""
			if a.Deduplicated {
				stored = ", the same bytes stored already"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s on %s: %s, %d bytes, sha256 %s…, %s%s\n%s\n", a.ID, ticket, name, a.Size, a.SHA256,
				a.State, stored, cite)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&caption, "caption", "", "the words of the line that cites it (default: the file's name)")
	f.StringVar(&still, "still", "", "a PNG picture to put at a page's root as preview.png, which its card shows")
	f.StringArrayVar(&metaPairs, "meta", nil, "a name=value pair kept with the file, such as revision=9c41e7a (repeatable, at most 20)")
	f.StringVar(&entry, "entry", "", "attach it to this entry of the ticket")
	f.StringVar(&charset, "charset", "", "a text's single-byte charset when it is neither UTF-8 nor UTF-16, such as iso-8859-1 or windows-1252")
	f.StringVar(&key, "key", "", "the idempotency key (default: made from the ticket, the file's SHA-256, its name, --entry and --meta)")
	f.BoolVar(&allowOutside, "allow-outside", false, "read a file outside this directory tree (a person at a terminal only)")
	cmd.AddCommand(newAttachWithdraw(g), newAttachList(g), newAttachGet(g))
	return cmd
}

// withCite is the server's reply to an upload, a JSON object, with cite,
// the line that cites the file, added last (R223.1). A reply that is not an
// object is printed as it came.
func withCite(body []byte, cite string) []byte {
	b := bytes.TrimRight(body, " \t\r\n")
	v, err := json.Marshal(cite)
	if err != nil || len(b) < 2 || b[0] != '{' || b[len(b)-1] != '}' || !json.Valid(b) {
		return body
	}
	out := append([]byte{}, b[:len(b)-1]...)
	if len(bytes.TrimSpace(out)) > 1 {
		out = append(out, ',')
	}
	out = append(append(append(out, `"cite":`...), v...), '}')
	return out
}

// uploadKey is an upload's default idempotency key: the ticket, then the
// start of a SHA-256 over everything the upload sends, the file's own hash,
// its base name, the entry and the metadata pairs in name order, each
// length-prefixed. The same command run again sends the same key, and any
// other request a key of its own.
func uploadKey(ticket, name, entry string, meta map[string]string, data []byte) string {
	file := sha256.Sum256(data)
	h := sha256.New()
	part := func(s string) {
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(s)))
		h.Write(n[:])
		h.Write([]byte(s))
	}
	part(string(file[:]))
	part(name)
	part(entry)
	names := make([]string, 0, len(meta))
	for k := range meta {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		part(k)
		part(meta[k])
	}
	return "attach:" + ticket + ":" + hex.EncodeToString(h.Sum(nil)[:8])
}

// metaKey is what a metadata name is made of.
var metaKey = regexp.MustCompile(api.AttachmentMetaKeyPattern)

// parseMeta reads --meta name=value pairs, refusing what the server would.
func parseMeta(pairs []string) (map[string]string, error) {
	meta := map[string]string{}
	for _, p := range pairs {
		k, v, ok := strings.Cut(p, "=")
		if !ok || k == "" {
			return nil, fmt.Errorf("--meta %q is not name=value", p)
		}
		meta[k] = v
	}
	if len(meta) > api.AttachmentMetaMax {
		return nil, fmt.Errorf("--meta: at most %d pairs", api.AttachmentMetaMax)
	}
	for k, v := range meta {
		if !metaKey.MatchString(k) {
			return nil, fmt.Errorf("--meta %s: a name is 1 to %d of a-z, 0-9, '.', '-' and '_'", k, api.AttachmentMetaKeyMax)
		}
		if n := utf8.RuneCountInString(v); n > api.AttachmentMetaValueMax {
			return nil, fmt.Errorf("--meta %s: the value is %d characters, past %d", k, n, api.AttachmentMetaValueMax)
		}
	}
	return meta, nil
}

// attachPath resolves the file to read, as A11 has it: inside the
// directory tree the command was started in, after links are resolved; in
// no dot-directory, and not in Baton's configuration directory; outside the
// tree only with --allow-outside from a person at a terminal. A refused
// path is reported here and never sent.
func attachPath(g *Globals, file string, allowOutside bool) (string, error) {
	abs, err := filepath.Abs(file)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("%s: %w", file, err)
	}
	info, err := os.Stat(real)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() && !info.IsDir() {
		return "", fmt.Errorf("%s is not a file", file)
	}
	if guardAttachTree.Off() {
		return real, nil
	}
	if dir := g.dirPath(); dir != "" {
		if d, err := filepath.EvalSymlinks(dir); err == nil && within(real, d) {
			return "", fmt.Errorf("%s is in Baton's configuration directory, which baton attach never reads", file)
		} else if err == nil && info.IsDir() && within(d, real) {
			// A page's folder is read whole: it must not hold Baton's
			// credentials.
			return "", fmt.Errorf("%s holds Baton's configuration directory, which baton attach never reads; attach a folder beside it", file)
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	root, err := filepath.EvalSymlinks(wd)
	if err != nil {
		return "", err
	}
	inside := within(real, root)
	if !inside {
		if !allowOutside {
			return "", fmt.Errorf("%s is outside the directory tree baton attach was started in (%s); run it from a directory that holds the file, or pass --allow-outside at a terminal", file, root)
		}
		if !isTerminal(os.Stdin) {
			return "", fmt.Errorf("--allow-outside is for a person at a terminal; %s is outside the directory tree baton attach was started in", file)
		}
	}
	rel := real
	if inside {
		rel, _ = filepath.Rel(root, real)
	}
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if strings.HasPrefix(part, ".") && part != "." && part != ".." {
			return "", fmt.Errorf("%s is in a dot-directory or is a dotfile (%s), which baton attach never reads", file, part)
		}
	}
	return real, nil
}

// within reports whether path is dir or below it.
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// readCapped reads a file after checking its size against the upload's
// limit.
func readCapped(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > api.AttachmentMax {
		return nil, fmt.Errorf("%s is %d bytes, over the %d MB upload limit; split it, or attach a gzip of it", filepath.Base(path), info.Size(),
			api.AttachmentMax>>20)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, api.AttachmentMax+1))
	if err != nil {
		return nil, err
	}
	if len(data) > api.AttachmentMax {
		return nil, client.ErrUploadTooLarge
	}
	return data, nil
}

// heldClient is a client with the credential this configuration directory
// holds for spec, and the directory.
func heldClient(g *Globals, spec *registry.Spec) (*client.Client, string, error) {
	cred, err := chooseCredential(g, spec)
	if err != nil {
		return nil, "", err
	}
	if cred.server == "" {
		return nil, cred.dir, errors.New("no server: enrol this host first (baton enroll), then start a session")
	}
	c, err := newClient(g, cred.dir, client.Options{Server: cred.server, CAFile: cred.caFile, Name: clientName(), Token: cred.token})
	return c, cred.dir, err
}

// callJSON sends an operation with the held credential and prints its
// answer.
func callJSON(cmd *cobra.Command, g *Globals, op string, params map[string]string, query map[string]string, body any) error {
	spec, ok := operations().Spec(op)
	if !ok {
		return fmt.Errorf("no operation %q", op)
	}
	c, dir, err := heldClient(g, spec)
	if err != nil {
		return err
	}
	p, err := client.FillPath(spec.Path, params)
	if err != nil {
		return err
	}
	req := client.Request{Method: spec.Method, Path: p}
	for k, v := range query {
		if req.Query == nil {
			req.Query = map[string][]string{}
		}
		req.Query.Set(k, v)
	}
	if body != nil {
		res, err := c.Call(cmd.Context(), op, params, body)
		if err != nil {
			return requestFailed(op, requestTimeout, err)
		}
		return finish(cmd, g, res, dir)
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), requestTimeout)
	defer cancel()
	res, err := c.Do(ctx, req)
	if err != nil {
		return requestFailed(op, requestTimeout, err)
	}
	return finish(cmd, g, res, dir)
}

func finish(cmd *cobra.Command, g *Globals, res *client.Response, dir string) error {
	if res.Edge == nil {
		if err := printBody(cmd.OutOrStdout(), g, res.Body); err != nil {
			return err
		}
	}
	if !res.OK() {
		return refused(res, dir)
	}
	return nil
}

// newAttachWithdraw is baton attach withdraw: take back your own upload
// that nothing cites, within 24 hours (ruling 32).
func newAttachWithdraw(g *Globals) *cobra.Command {
	var key string
	cmd := &cobra.Command{
		Use:   "withdraw TICKET ATTACHMENT",
		Short: "Take back your own upload that nothing cites, within 24 hours",
		Long: `Withdraw an attachment you uploaded (attachment.withdraw): within 24 hours of the
upload, while no note, decision or answer cites it. Its bytes go unless another
attachment of the workspace holds the same bytes, and the same file may be
attached again. After that, or once something cites it, only an admin's
redaction removes it.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if key == "" {
				key = "withdraw:" + args[1]
			}
			return callJSON(cmd, g, "attachment.withdraw", map[string]string{"key": args[0], "id": args[1]}, nil,
				api.AttachmentWithdrawBody{IdempotencyKey: key})
		},
	}
	cmd.Flags().StringVar(&key, "key", "", "the idempotency key (default: made from the attachment's id)")
	return cmd
}

// newAttachList is baton attach list: a ticket's attachments.
func newAttachList(g *Globals) *cobra.Command {
	var kind, state string
	cmd := &cobra.Command{
		Use:   "list TICKET [--kind image|text|archive|other] [--state live|withdrawn|redacted|all]",
		Short: "List a ticket's attachments, newest first, each saying where it is cited",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			q := map[string]string{}
			if kind != "" {
				q["kind"] = kind
			}
			if state != "" {
				q["state"] = state
			}
			return callJSON(cmd, g, "attachment.list", map[string]string{"key": args[0]}, q, nil)
		},
	}
	cmd.Flags().StringVar(&kind, "kind", "", "only this kind")
	cmd.Flags().StringVar(&state, "state", "", "live (the default), withdrawn, redacted or all")
	return cmd
}

// newAttachGet is baton attach get: one attachment whole.
func newAttachGet(g *Globals) *cobra.Command {
	var maxChars int
	cmd := &cobra.Command{
		Use:   "get TICKET ATTACHMENT [--max-chars N]",
		Short: "Read one attachment whole: what it is, how it was linted, where it is cited, and a text's start",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			q := map[string]string{}
			if maxChars > 0 {
				q["max_chars"] = fmt.Sprint(maxChars)
			}
			return callJSON(cmd, g, "attachment.get", map[string]string{"key": args[0], "id": args[1]}, q, nil)
		},
	}
	cmd.Flags().IntVar(&maxChars, "max-chars", 0, "a text file's first characters, at most 65,536")
	return cmd
}
