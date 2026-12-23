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
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"baton/internal/api"
	"baton/internal/client"
	"baton/internal/guard"
	"baton/internal/lint"
	"baton/internal/mdref"
)

// guardImportLint: baton doc import lints every version it would send and
// names each match by its commit and line, as the server's refusal of
// history[i].text names neither (design-docs plan, appendix A6).
var guardImportLint = guard.Declare("doc_import_lint",
	"baton doc import sends a file's versions without linting each, and shows the server's lint refusal without naming the commit and line")

const (
	// importMaxBody is the largest JSON body the server reads (httpapi's
	// MaxBody, 1 MB).
	importMaxBody = 1 << 20
	// importMaxCommits is the most commits an import brings (plan,
	// section 3).
	importMaxCommits = 200
)

// newDoc is baton doc, whose one command is baton doc import.
func newDoc(g *Globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "doc",
		Short: "Work with design documents from files",
	}
	cmd.AddCommand(newDocImport(g))
	return cmd
}

// importVersion is one version an import sends: the file, or a commit.
type importVersion struct {
	Commit string // "" for the file alone
	Text   string
}

// newDocImport is baton doc import (BAT-D53, R201).
func newDocImport(g *Globals) *cobra.Command {
	var workspace, title, key string
	var about []string
	var history, noPictures bool
	cmd := &cobra.Command{
		Use:   "import FILE --workspace KEY [--title TITLE] [--about KEY]... [--history] [--no-pictures]",
		Short: "Import a markdown file as a design document, version 1, or with --history each of its commits as a version",
		Long: `Import a markdown file as a design document of the workspace. In a git
repository, the document records the file's path and the commit it was read
at; a file with uncommitted changes records no commit. With --history, each
commit that changed the file becomes a version, oldest first, with its
author, date and message as the version's note, and a merge that changed it
last comes in as HEAD; the file must be as its last commit left it, and an
import brings 200 commits at most, in a body of 1 MB at most.

The pictures the text cites by a relative path are read inside the file's
repository, or its folder outside one, through no .., absolute path or
link that leads out of it, or with --history from each commit, and sent
with the import as the document's attachments: 100 at most, 25 MB each,
and 25 MB together. A picture not found, or cited outside the repository
(or the folder), is named and not sent, and its link stays as written; so
is one a commit does not hold yet. Sending a picture needs the attach
permission, as baton attach does; with --no-pictures the text goes alone,
which needs only write, and every picture's link stays as written.

The same command run again answers the first import, for 7 days, so one
whose answer was lost imports once; to import the same file again as
another document, pass a new --key.

Every version is linted with Baton's default rules before anything is sent;
a match is printed with its commit and line, and nothing is sent (exit 5).
The server lints each version again with the workspace's own rules.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			file := args[0]
			data, err := readCapped(file)
			if err != nil {
				return Exit(ExitRefused, err)
			}
			body := api.DocImportBody{Title: title, Text: string(data), About: about, IdempotencyKey: key}
			if body.Title == "" {
				body.Title = docTitle(body.Text, filepath.Base(file))
			}
			body.RepoPath, body.RepoCommit = repoOf(file)
			vers := []importVersion{{Text: body.Text}}
			if history {
				if body.RepoPath == "" {
					return Exit(ExitRefused, fmt.Errorf("%s is not in a git repository, so it has no history to bring. Fix: import it without --history", file))
				}
				if body.History, err = fileHistory(file); err != nil {
					return Exit(ExitRefused, err)
				}
				if last := body.History[len(body.History)-1]; last.Text != body.Text {
					return Exit(ExitRefused, fmt.Errorf("%s differs from its last commit, %s. Fix: commit it, or import it without --history", file, last.Commit))
				}
				vers = vers[:0]
				for _, h := range body.History {
					vers = append(vers, importVersion{Commit: h.Commit, Text: h.Text})
				}
			}
			var pics []client.DocPicture
			var missing []string
			if !noPictures {
				if pics, missing, err = importPictures(file, &body); err != nil {
					return Exit(ExitRefused, err)
				}
			}
			for _, m := range missing {
				fmt.Fprintf(cmd.ErrOrStderr(), "baton doc import: %s, so it is not sent.\n", m)
			}
			if !guardImportLint.Off() {
				if report := lintVersions(file, vers); report != "" {
					fmt.Fprint(cmd.ErrOrStderr(), report)
					return Exit(ExitLint, fmt.Errorf("%s was not imported: the lint matched it. Fix: remove each match, in the file or by importing without --history, and import it again", file))
				}
			}
			raw, err := json.Marshal(body)
			if err == nil && key == "" {
				body.IdempotencyKey = importKey(workspace, raw, pics)
				raw, err = json.Marshal(body)
			}
			if err != nil {
				return err
			}
			if len(raw) > importMaxBody {
				return Exit(ExitRefused, fmt.Errorf("the import is %d bytes, over the %d a request carries. Fix: import it without --history", len(raw), importMaxBody))
			}
			spec, _ := operations().Spec("doc.import")
			c, dir, err := heldClient(g, spec)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), uploadTimeout)
			defer cancel()
			out, res, err := c.ImportDoc(ctx, workspace, body, pics...)
			if res == nil && err != nil {
				return requestFailed("doc.import", uploadTimeout, err)
			}
			if !res.OK() {
				if report := serverLint(file, res, vers); report != "" && !guardImportLint.Off() {
					fmt.Fprint(cmd.ErrOrStderr(), report)
				}
				if g.JSON && res.Problem != nil {
					_ = printBody(cmd.OutOrStdout(), g, res.Body)
				}
				return refused(res, dir)
			}
			if err != nil {
				return unreadable(res, err, "")
			}
			if g.JSON {
				return printJSON(cmd.OutOrStdout(), out)
			}
			for _, w := range out.Warnings {
				fmt.Fprintf(cmd.ErrOrStderr(), "baton doc import: %s: %s\n", w.Code, w.Detail)
			}
			var again struct {
				Replayed bool `json:"replayed"`
			}
			if json.Unmarshal(res.Body, &again) == nil && again.Replayed {
				fmt.Fprintf(cmd.OutOrStdout(), "%s version %d, already imported with this key: nothing new was stored\n", out.Doc, out.Version)
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s version %d, %d %s sent\n", out.Doc, out.Version, len(pics), plural(len(pics), "picture"))
			return nil
		},
	}
	cmd.Flags().StringVar(&workspace, "workspace", "", "the workspace's key")
	cmd.Flags().StringVar(&title, "title", "", "the document's title; the file's first heading by default")
	cmd.Flags().StringArrayVar(&about, "about", nil, "an arc or ticket the document is about, by key; repeat for more")
	cmd.Flags().BoolVar(&history, "history", false, "bring each commit that changed the file as a version")
	cmd.Flags().BoolVar(&noPictures, "no-pictures", false, "send the text alone, which needs only the write permission; each picture's link stays as written")
	cmd.Flags().StringVar(&key, "key", "", "the idempotency key (default: made from the workspace and all the import sends)")
	_ = cmd.MarkFlagRequired("workspace")
	return cmd
}

// docTitle is the text's first heading, or name.
func docTitle(text, name string) string {
	for _, line := range strings.Split(text, "\n") {
		if h := strings.TrimSpace(strings.TrimLeft(line, "#")); strings.HasPrefix(line, "#") && h != "" {
			return h
		}
	}
	return name
}

// git runs git in dir and returns its output.
func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %v: %s", args[0], err, strings.TrimSpace(errOut.String()))
	}
	return out.String(), nil
}

// importKey is an import's default idempotency key: the start of a SHA-256
// over the workspace, the request's body and each picture's path and bytes,
// each length-prefixed. The same command run again sends the same key, and
// any other import a key of its own.
func importKey(ws string, raw []byte, pics []client.DocPicture) string {
	h := sha256.New()
	part := func(b []byte) {
		h.Write(binary.BigEndian.AppendUint64(nil, uint64(len(b))))
		h.Write(b)
	}
	part([]byte(ws))
	part(raw)
	for _, p := range pics {
		part([]byte(p.Path))
		part(p.Data)
	}
	return "import:" + hex.EncodeToString(h.Sum(nil)[:16])
}

// importPictures reads the pictures the import's texts cite (R340): as the
// disk holds them now, or with history as each commit held them, beside
// the file's path now, inside the file's repository, or its folder outside
// one (R352). Each path's content is sent once, 100 pictures at most, and
// each commit names the content it cites by its SHA-256, or "" for none it
// holds. A picture not found or outside the bound is left out, for the
// server to warn of, and missing says why.
func importPictures(file string, body *api.DocImportBody) (out []client.DocPicture, missing []string, err error) {
	// tooLarge refuses a picture past the limit before it is read whole.
	tooLarge := func(p string, size int64) error {
		if size > api.AttachmentMax {
			return fmt.Errorf("%s cites %s, which is over the %d MB a picture holds. Fix: make it smaller, or attach it to the document after", file, p, api.AttachmentMax>>20)
		}
		return nil
	}
	var total int64
	seen := map[string]bool{}
	add := func(p string, data []byte) (string, error) {
		sum := sha256.Sum256(data)
		sha := hex.EncodeToString(sum[:])
		if !seen[p+"\x00"+sha] {
			seen[p+"\x00"+sha] = true
			if len(out) == api.DocImportPicturesCount {
				return "", fmt.Errorf("%s cites more than the %d pictures an import sends, at %s. Fix: cite %d at most, and attach the rest to the document after", file, api.DocImportPicturesCount, p, api.DocImportPicturesCount)
			}
			if err := tooLarge(p, int64(len(data))); err != nil {
				return "", err
			}
			if total += int64(len(data)); total > api.DocImportPicturesMax {
				return "", fmt.Errorf("%s's pictures pass the %d MB an import's pictures hold together, at %s. Fix: make them smaller, or attach the rest to the document after", file, api.DocImportPicturesMax>>20, p)
			}
			out = append(out, client.DocPicture{Path: p, Data: data})
		}
		return sha, nil
	}
	named := map[string]bool{}
	skip := func(outside ...string) {
		for _, d := range outside {
			if !named[d] {
				named[d] = true
				missing = append(missing, fmt.Sprintf("%s cites %s, which is outside the repository (or the folder)", file, d))
			}
		}
	}
	if len(body.History) == 0 {
		// The reads stay inside the bound (os.Root): a path or a symbolic
		// link that leads out of it cannot be read.
		bound, prefix := pictureBound(file)
		root, err := os.OpenRoot(bound)
		if err != nil {
			return nil, nil, err
		}
		defer root.Close()
		cited, outside := citedPictures(body.Text)
		skip(outside...)
		for _, p := range cited {
			rel := path.Join(prefix, p)
			if leaves(rel) {
				skip(p)
				continue
			}
			local := filepath.Join(filepath.Dir(file), filepath.FromSlash(p))
			info, err := root.Stat(filepath.FromSlash(rel))
			if err == nil && !info.Mode().IsRegular() {
				err = errors.New("not a file")
			}
			if err != nil {
				switch {
				case escapes(err):
					skip(p)
				case errors.Is(err, fs.ErrNotExist):
					missing = append(missing, fmt.Sprintf("%s cites %s, which is not at %s", file, p, local))
				default:
					missing = append(missing, fmt.Sprintf("%s cites %s, which cannot be read at %s: %v", file, p, local, err))
				}
				continue
			}
			if err := tooLarge(p, info.Size()); err != nil {
				return nil, nil, err
			}
			data, err := root.ReadFile(filepath.FromSlash(rel))
			if err != nil {
				return nil, nil, err
			}
			if _, err := add(p, data); err != nil {
				return nil, nil, err
			}
		}
		return out, missing, nil
	}
	// With history the bound is the repository: git reads each commit's
	// tree, which follows no link.
	dir, repoDir := filepath.Dir(file), path.Dir(body.RepoPath)
	for i := range body.History {
		h := &body.History[i]
		cited, outside := citedPictures(h.Text)
		skip(outside...)
		for _, p := range cited {
			at := path.Join(repoDir, p)
			if leaves(at) {
				skip(p)
				continue
			}
			if h.Pictures == nil {
				h.Pictures = map[string]string{}
			}
			blob, err := git(dir, "cat-file", "blob", h.Commit+":"+at)
			if err != nil {
				// The commit names none of the path's pictures, and its
				// link stays as written (R352): it may come in a later one.
				h.Pictures[p] = ""
				missing = append(missing, fmt.Sprintf("commit %s of %s cites %s, which it does not hold", h.Commit, file, p))
				continue
			}
			sha, err := add(p, []byte(blob))
			if err != nil {
				return nil, nil, err
			}
			h.Pictures[p] = sha
		}
	}
	return out, missing, nil
}

// pictureBound is where baton doc import reads a file's pictures (R352,
// R363): the file's repository, as repoTop finds it, with the file's folder
// relative to it, or the file's folder alone outside one.
func pictureBound(file string) (root, prefix string) {
	dir := filepath.Dir(file)
	if top, prefix, ok := repoTop(dir); ok {
		return top, prefix
	}
	return dir, ""
}

// repoTop is the nearest folder, from dir (its links followed) upwards,
// that holds a .git entry: a folder, or the file a submodule or worktree
// leaves (R363). It is found on disk, so git's settings never move it: a
// repository's own config can name another work tree (core.worktree), and
// an extracted archive can carry that config. prefix is dir's folder
// relative to it, in slashes, and "" at it.
func repoTop(dir string) (top, prefix string, ok bool) {
	at, err := filepath.Abs(dir)
	if err != nil {
		return "", "", false
	}
	if at, err = filepath.EvalSymlinks(at); err != nil {
		return "", "", false
	}
	for top = at; ; top = filepath.Dir(top) {
		if _, err := os.Lstat(filepath.Join(top, ".git")); err == nil {
			break
		}
		if filepath.Dir(top) == top {
			return "", "", false
		}
	}
	rel, err := filepath.Rel(top, at)
	if err != nil {
		return "", "", false
	}
	if rel = filepath.ToSlash(rel); rel == "." {
		rel = ""
	}
	return top, rel, true
}

// leaves is whether a cleaned slash path relative to the bound leads out
// of it.
func leaves(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, "../")
}

// escapes is whether err is os.Root's refusal of a path or a link that
// leads out of it. os.Root does not export that error, so its words are
// matched; any other error still sends nothing.
func escapes(err error) bool {
	var pe *fs.PathError
	return errors.As(err, &pe) && pe.Err != nil && pe.Err.Error() == "path escapes from parent"
}

// citedPictures is each local path a text cites as a picture, once, read
// with the server's parser (mdref), and each other file it cites as one,
// which is not sent: an absolute path, or one with a backslash. A path
// above the text's folder is local, and the reader bounds it. An address
// or an attachment is neither.
func citedPictures(text string) (local, outside []string) {
	seen := map[string]bool{}
	for _, img := range mdref.Images(text) {
		d := img.Destination
		p, ok := mdref.LocalPath(d)
		switch {
		case ok && !seen[p]:
			seen[p] = true
			local = append(local, p)
		case !ok && d != "" && !strings.HasPrefix(d, "#") && !strings.Contains(d, ":") && !seen[d]:
			seen[d] = true
			outside = append(outside, d)
		}
	}
	return local, outside
}

// repoOf is the file's path in its repository, the bound repoTop finds
// (R363), and the commit it is read at, or "" for both outside one. It is
// named only when git tracks the file at that same path; otherwise, as when
// a repository's config moves its work tree, no commit holds the text at
// the name, and both are "". A file with uncommitted changes is at no
// commit, so its commit is "": the import never names a commit that does
// not hold its text.
func repoOf(file string) (string, string) {
	dir := filepath.Dir(file)
	_, prefix, ok := repoTop(dir)
	if !ok {
		return "", ""
	}
	name := path.Join(prefix, filepath.Base(file))
	tracked, err := git(dir, "ls-files", "--full-name", "--error-unmatch", filepath.Base(file))
	if err != nil || strings.TrimSpace(tracked) != name {
		return "", ""
	}
	head, err := git(dir, "rev-parse", "--short=7", "HEAD")
	if err != nil {
		return "", ""
	}
	if _, err := git(dir, "diff", "--quiet", "HEAD", "--", filepath.Base(file)); err != nil {
		return name, ""
	}
	return name, strings.TrimSpace(head)
}

// fileHistory is each commit that changed the file, oldest first, with
// the file's text at it, following renames. git log --follow lists no
// merge, so when HEAD holds other text than the newest commit listed, a
// merge changed the file last, and HEAD ends the history. The commits are
// counted before any text is read.
func fileHistory(file string) ([]api.DocImportCommit, error) {
	dir, base := filepath.Dir(file), filepath.Base(file)
	const format = "%H%x1f%h%x1f%at%x1f%an%x1f%s"
	log, err := git(dir, "log", "--follow", "--name-only", "--format=%x1e"+format, "--", base)
	if err != nil {
		return nil, err
	}
	type change struct {
		f    []string
		path string
	}
	var changes []change
	for _, rec := range strings.Split(log, "\x1e") {
		head, names, _ := strings.Cut(strings.TrimSpace(rec), "\n")
		if f, path := strings.Split(head, "\x1f"), strings.TrimSpace(names); len(f) == 5 && path != "" {
			changes = append(changes, change{f, path})
		}
	}
	revs := []string{"rev-parse", "HEAD:./" + base}
	if len(changes) > 0 {
		revs = append(revs, changes[0].f[0]+":"+changes[0].path)
	}
	if blobs, err := git(dir, revs...); err == nil {
		if b := strings.Fields(blobs); len(b) == 1 || b[0] != b[1] {
			head, err := git(dir, "log", "-1", "--format="+format, "HEAD")
			if err != nil {
				return nil, err
			}
			if f := strings.Split(strings.TrimSuffix(head, "\n"), "\x1f"); len(f) == 5 {
				changes = append([]change{{f, "./" + base}}, changes...)
			}
		}
	}
	if len(changes) == 0 {
		return nil, fmt.Errorf("%s has no commits. Fix: import it without --history", file)
	}
	if len(changes) > importMaxCommits {
		return nil, fmt.Errorf("%s has %d commits, over the %d an import brings. Fix: import it without --history", file, len(changes), importMaxCommits)
	}
	out := make([]api.DocImportCommit, 0, len(changes))
	for i := len(changes) - 1; i >= 0; i-- {
		f := changes[i].f
		text, err := git(dir, "show", f[0]+":"+changes[i].path)
		if err != nil {
			return nil, err
		}
		at, _ := strconv.ParseInt(f[2], 10, 64)
		out = append(out, api.DocImportCommit{Commit: f[1], At: at * 1000, Handle: cutRunes(f[3], 100), Message: cutRunes(f[4], 1000), Text: text})
	}
	return out, nil
}

// cutRunes is s cut to at most n characters.
func cutRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// where names a version: the file, or its commit.
func (v importVersion) where(file string) string {
	if v.Commit == "" {
		return file
	}
	return file + " at commit " + v.Commit
}

// lintVersions lints each version with Baton's default rules, as the
// server lints each, and reports every match with its commit and line.
func lintVersions(file string, vers []importVersion) string {
	rules := lint.Defaults()
	var b strings.Builder
	for _, v := range vers {
		ms, err := rules.CheckText("text", strings.NewReader(v.Text))
		if err != nil {
			fmt.Fprintf(&b, "%s: %v\n", v.where(file), err)
			continue
		}
		for _, m := range ms {
			writeMatch(&b, v.where(file), m.Line, m.Rule, m.Text, m.Rewrite)
		}
	}
	return b.String()
}

func writeMatch(b *strings.Builder, where string, line int, rule, text, fix string) {
	fmt.Fprintf(b, "%s, line %d: %s", where, line, rule)
	if text != "" {
		fmt.Fprintf(b, " %q", text)
	}
	if fix != "" {
		fmt.Fprintf(b, ". Fix: %s", fix)
	}
	b.WriteString("\n")
}

// historyField is a lint match's field on a commit's text.
var historyField = regexp.MustCompile(`(?:^|\.)history\[(\d+)\]\.text$`)

// serverLint names each match of the server's lint refusal, on the
// workspace's own rules, by its commit and line: the refusal names
// history[i].text and a character offset.
func serverLint(file string, res *client.Response, vers []importVersion) string {
	if res.Problem == nil || res.Problem.Code != "redaction_lint" {
		return ""
	}
	var p struct {
		Matches []lint.Match `json:"matches"`
	}
	if json.Unmarshal(res.Body, &p) != nil {
		return ""
	}
	var b strings.Builder
	for _, m := range p.Matches {
		v, ok := importVersion{}, false
		if g := historyField.FindStringSubmatch(m.Field); g != nil {
			if i, err := strconv.Atoi(g[1]); err == nil && i < len(vers) {
				v, ok = vers[i], true
			}
		} else if m.Field == "text" || m.Field == "body.text" {
			v, ok = importVersion{Text: vers[len(vers)-1].Text}, true
		}
		if !ok {
			continue
		}
		writeMatch(&b, v.where(file), lineAt(v.Text, m.Start), m.Rule, m.Text, m.Rewrite)
	}
	return b.String()
}

// lineAt is the line, from 1, of the character at offset start.
func lineAt(text string, start int) int {
	line, n := 1, 0
	for _, r := range text {
		if n == start {
			break
		}
		if r == '\n' {
			line++
		}
		n++
	}
	return line
}
