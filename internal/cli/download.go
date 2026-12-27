package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"baton/internal/client"
)

// newDownload is `baton download TICKET ATTACHMENT`: an attachment's bytes
// (attachment.content), or a picture's thumbnail (attachment.thumbnail),
// written to a file.
func newDownload(g *Globals) *cobra.Command {
	var out string
	var force bool
	var thumb int
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "download TICKET ATTACHMENT [--out FILE | --out -] [--force] [--thumbnail 400|800]",
		Short: "Write an attachment's bytes to a file, checked against its SHA-256",
		Long: `Write an attachment's bytes to a file (attachment.content), or a picture's
thumbnail, 400 or 800 pixels on its long side, as a PNG (--thumbnail).

The file is the attachment's own base name in the current directory, its
directories and leading dots dropped, or the attachment's id when that
leaves no name; a thumbnail's name takes its size, as shot-400.png. --out
names another file, and --out - writes the bytes to standard output, where
a picture or any other binary file is never written to a terminal. An
existing file is kept unless --force is given. The bytes are written to a
temporary file in the same directory, then renamed into place.

The answer must carry Baton's ETag, and the bytes' SHA-256 must be the one it
names, the attachment's own; otherwise, as for a proxy's page, nothing is
written and it exits 1. A thumbnail's ETag names the picture's SHA-256 and its
size, so a thumbnail's bytes are not checked against it.

On success it prints one JSON object: the file, its bytes, their SHA-256 and
their media type (on standard error with --out -). It sends the credential,
the Cloudflare Access token and the retries baton call does, and exits with
its codes: a refusal (403, 404, or 410 once the file is withdrawn or redacted)
prints its problem document.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			op := "attachment.content"
			if cmd.Flags().Changed("thumbnail") {
				if thumb != 400 && thumb != 800 {
					return fmt.Errorf("--thumbnail is 400 or 800, the long side in pixels")
				}
				op = "attachment.thumbnail"
			} else {
				thumb = 0
			}
			if out != "" && out != "-" {
				if err := checkTarget(out, force, "pass --force to replace it, or --out with another name"); err != nil {
					return err
				}
			}
			spec, _ := operations().Spec(op)
			c, dir, err := heldClient(g, spec)
			if err != nil {
				return err
			}
			p, err := client.FillPath(spec.Path, map[string]string{"key": args[0], "id": args[1]})
			if err != nil {
				return fmt.Errorf("%s: %w", op, err)
			}
			req := client.Request{Method: spec.Method, Path: p, File: true}
			if thumb > 0 {
				req.Query = url.Values{"size": {strconv.Itoa(thumb)}}
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
			defer cancel()
			res, err := c.Do(ctx, req)
			if err != nil {
				return requestFailed(op, timeout, err)
			}
			report := cmd.OutOrStdout()
			if out == "-" {
				if report = cmd.ErrOrStderr(); g.JSON {
					report = bare(report)
				}
			}
			if !res.OK() {
				if res.Problem != nil {
					_ = printBody(report, g, res.Body)
				}
				return refused(res, dir)
			}
			f, err := readFileAnswer(res, thumb)
			if err != nil {
				return err
			}
			switch out {
			case "-":
				if isTTY(cmd.OutOrStdout()) && !printable(f.mediaType, f.data) {
					return Exit(ExitRefused, fmt.Errorf("%s is %s, which is not written to a terminal. Fix: pass --out FILE, or send standard output to a file", args[1], f.mediaType))
				}
				if _, err := bare(cmd.OutOrStdout()).Write(f.data); err != nil {
					return err
				}
			case "":
				out = localName(res.Header, args[1], thumb)
				fallthrough
			default:
				if err := writeNew(out, f.data, force, "pass --force to replace it, or --out with another name"); err != nil {
					return err
				}
			}
			return printSaved(report, out, f)
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&out, "out", "", "the file to write, or - for standard output (default: the attachment's base name here)")
	fl.BoolVar(&force, "force", false, "replace an existing file")
	fl.IntVar(&thumb, "thumbnail", 0, "a picture's thumbnail instead of its bytes: 400 or 800 pixels on its long side")
	fl.DurationVar(&timeout, "timeout", requestTimeout, "how long to wait for the answer")
	return cmd
}

// fileAnswer is a file answer's bytes, checked against its ETag.
type fileAnswer struct {
	data      []byte
	sha256    string
	mediaType string
}

// readFileAnswer reads a file answer the client took as Baton's (res.OK()):
// its ETag is in Baton's form, and the file itself has the bytes whose
// SHA-256 it names (client.Request.File). thumb is the size asked for: 0
// for the file itself, 400 or 800 for a thumbnail, or -1 for a thumbnail
// of any size, as baton call asks; an ETag of another size is refused.
func readFileAnswer(res *client.Response, thumb int) (*fileAnswer, error) {
	sum := sha256.Sum256(res.Body)
	f := &fileAnswer{data: res.Body, sha256: hex.EncodeToString(sum[:]), mediaType: "application/octet-stream"}
	if mt, _, err := mime.ParseMediaType(res.Header.Get("Content-Type")); err == nil {
		f.mediaType = mt
	}
	if _, size, _ := client.FileETag(res.Header); thumb >= 0 && size != thumb {
		return nil, Exit(ExitFailure, fmt.Errorf("%s answered %s %s with an ETag that is not the one asked for (%q), so nothing was written. Fix: use a baton build of the server's version",
			res.Server, res.Method, res.Path, res.Header.Get("ETag")))
	}
	return f, nil
}

// printSaved prints what was written, as one line of JSON.
func printSaved(w io.Writer, file string, f *fileAnswer) error {
	b, err := json.Marshal(struct {
		File      string `json:"file"`
		Bytes     int    `json:"bytes"`
		SHA256    string `json:"sha256"`
		MediaType string `json:"media_type"`
	}{file, len(f.data), f.sha256, f.mediaType})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "%s\n", b)
	return err
}

// windowsNames says localName keeps to Windows's rules for names, as a test
// has it do on any system.
var windowsNames = runtime.GOOS == "windows"

// windowsDevice is a name Windows opens as a device, whatever follows a dot.
var windowsDevice = regexp.MustCompile(`(?i)^(CON|PRN|AUX|NUL|CONIN\$|CONOUT\$|COM[0-9¹²³]|LPT[0-9¹²³]) *(\.|$)`)

// localName is the name a downloaded file takes in the current directory:
// the base name Content-Disposition gives, its directories dropped (either
// separator) and its leading dots and spaces trimmed, as browsers do, so it
// is never a hidden file such as .npmrc; or the attachment's id when that
// leaves nothing, a name holding a control or an invisible format character
// (such as U+202E, which shows the name's end reversed), or on Windows a
// device's name. A thumbnail's takes its size, as shot-400.png.
func localName(h http.Header, id string, thumb int) string {
	name := ""
	if _, params, err := mime.ParseMediaType(h.Get("Content-Disposition")); err == nil {
		name = params["filename"]
	}
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.TrimLeftFunc(strings.TrimSpace(name), func(r rune) bool { return r == '.' || unicode.IsSpace(r) })
	if windowsNames {
		// A colon would name a drive or another file's stream there, a
		// device's name opens the device whatever its extension, and a
		// trailing dot or space is dropped.
		name = strings.TrimRight(strings.Map(func(r rune) rune {
			if strings.ContainsRune(`<>:"|?*`, r) {
				return '_'
			}
			return r
		}, name), ". ")
		if windowsDevice.MatchString(name) {
			name = ""
		}
	}
	if name == "" || strings.ContainsFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) {
		name = id
	}
	if thumb > 0 {
		name = strings.TrimSuffix(name, filepath.Ext(name)) + "-" + strconv.Itoa(thumb) + ".png"
	}
	return name
}

// checkTarget refuses a file to write that exists, unless force, and a
// directory always; fix says what to do instead.
func checkTarget(path string, force bool, fix string) error {
	fi, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case fi.IsDir():
		return Exit(ExitRefused, fmt.Errorf("%s is a directory. Fix: name a file with --out", path))
	case !force:
		return kept(path, fix)
	}
	return nil
}

// kept is the refusal of a file to write that exists.
func kept(path, fix string) error {
	return Exit(ExitRefused, fmt.Errorf("%s exists, and was kept. Fix: %s", path, fix))
}

// linkFile puts a new file in place without replacing one: os.Link, which
// a test replaces to take the way of a file system without hard links.
var linkFile = os.Link

// writeNew writes data to path through a temporary file in its directory,
// then moves it into place. With force, a rename replaces any file there.
// Without, a hard link puts it in place, failing on an existing file; where
// hard links fail, as on some file systems and network shares, the path is
// created exclusively first, which fails on an existing file too, and the
// rename then replaces that empty file of its own.
func writeNew(path string, data []byte, force bool, fix string) error {
	if err := checkTarget(path, force, fix); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".baton-download-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if force {
		return os.Rename(name, path)
	}
	err = linkFile(name, path)
	if err == nil {
		return nil
	}
	if errors.Is(err, fs.ErrExist) {
		return kept(path, fix)
	}
	held, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return kept(path, fix)
	}
	if err != nil {
		return err
	}
	held.Close()
	if err := os.Rename(name, path); err != nil {
		os.Remove(path)
		return err
	}
	return nil
}

// isTTY reports whether w is a terminal, where a file's bytes are not
// written. /dev/null, a character device too, is not one.
func isTTY(w io.Writer) bool {
	f, ok := bare(w).(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// printable reports whether a file's bytes may be written to a terminal:
// text/plain in UTF-8 with no control character but tab, newline and
// carriage return, so that no escape sequence reaches the terminal.
func printable(mediaType string, data []byte) bool {
	if mediaType != "text/plain" || !utf8.Valid(data) {
		return false
	}
	for _, r := range string(data) {
		if unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' {
			return false
		}
	}
	return true
}
