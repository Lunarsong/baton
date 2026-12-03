package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"baton/internal/api"
	"baton/internal/client"
	"baton/internal/decode"
	"baton/internal/lint"
)

// newLint is baton lint, whose one command is baton lint file.
func newLint(g *Globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "lint",
		Short: "Check text for what the redaction lint refuses, before sending it",
	}
	cmd.AddCommand(newLintFile(g))
	return cmd
}

// newLintFile is baton lint file: the lint over a file, as an upload of
// it would be linted, with each match's line.
func newLintFile(g *Globals) *cobra.Command {
	var charset, workspace string
	cmd := &cobra.Command{
		Use:   "file FILE [--charset NAME] [--workspace KEY]",
		Short: "Lint a file as an upload of it would be linted, printing each match with its line",
		Long: `Read a file as baton attach and the server read an upload: text in UTF-8, UTF-16
or a declared single-byte charset, a gzip or zip of texts, or a picture's
metadata. Lint it with Baton's default rules here, and with --workspace also
with that workspace's own rules on the server (lint.check, which stores
nothing). Print
each match with its line, rule and fix, and never a secret's text.

It exits 0 when nothing matched and 5 when something did; 2 when the file is
one the lint cannot read.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := args[0]
			data, err := readCapped(path)
			if err != nil {
				return Exit(ExitRefused, err)
			}
			report, ok := lintLocally(data, filepath.Base(path), charset, false)
			if report != "" {
				fmt.Fprint(cmd.OutOrStdout(), report)
			}
			if workspace != "" {
				more, wsOK, err := lintOnServer(cmd, g, data, charset, workspace)
				if err != nil {
					return err
				}
				fmt.Fprint(cmd.OutOrStdout(), more)
				ok = ok && wsOK
			}
			if !ok {
				return Exit(ExitLint, fmt.Errorf("%s: the lint matched it", filepath.Base(path)))
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s: clean\n", filepath.Base(path))
			return nil
		},
	}

	cmd.Flags().StringVar(&charset, "charset", "", "a text's single-byte charset when it is neither UTF-8 nor UTF-16, such as iso-8859-1 or windows-1252")
	cmd.Flags().StringVar(&workspace, "workspace", "", "also apply this workspace's own rules, on the server")
	return cmd
}

// lintLocally reads data as an upload is read and lints it with Baton's
// default rules: a report of each match, and whether it is clean. A file
// the lint cannot read is reported as such, and is not clean.
func lintLocally(data []byte, name, charset string, page bool) (string, bool) {
	f, err := decode.Read(bytes.NewReader(data), int64(len(data)), decode.Options{Charset: charset, Page: page, UnlintedBinaries: page})
	if err != nil {
		var b strings.Builder
		if r := decode.AsRefusal(err); r != nil {
			fmt.Fprintf(&b, "%s: %s", name, r.Detail)
			if r.Rule != "" {
				fmt.Fprintf(&b, " (%s, %s)", r.Rule, r.Field)
			}
			if r.Fix != "" {
				fmt.Fprintf(&b, " Fix: %s", r.Fix)
			}
			b.WriteString("\n")
			return b.String(), false
		}
		return fmt.Sprintf("%s: %v\n", name, err), false
	}
	rules := lint.Defaults()
	var fields []lint.Field
	for _, x := range f.Fields {
		fields = append(fields, lint.Field{Name: x.Field, Value: x.Value, Class: lint.Text})
	}
	matches := rules.Check(fields)
	names := map[string]string{}
	for _, t := range f.Texts {
		names[t.Field] = t.Name
		rc, err := t.Open()
		if err != nil {
			return fmt.Sprintf("%s: %v\n", name, err), false
		}
		ms, err := rules.CheckText(t.Field, rc)
		rc.Close()
		if err != nil {
			return fmt.Sprintf("%s: %v\n", name, err), false
		}
		matches = append(matches, ms...)
	}
	if len(matches) == 0 {
		return "", true
	}
	var b strings.Builder
	for _, m := range matches {
		where := name
		if n := names[m.Field]; n != "" {
			where += " " + n
		} else if m.Field != "file" {
			where += " (" + m.Field + ")"
		}
		if m.Line > 0 {
			where += fmt.Sprintf(":%d:%d", m.Line, m.Start+1)
		}
		fmt.Fprintf(&b, "%s: %s", where, m.Rule)
		if m.Text != "" {
			fmt.Fprintf(&b, " %q", m.Text)
		}
		if m.Rewrite != "" {
			fmt.Fprintf(&b, ". Fix: %s", m.Rewrite)
		}
		b.WriteString("\n")
	}
	return b.String(), false
}

// lintOnServer sends the file's texts to lint.check with the workspace's
// rules, in pieces of whole lines within its limit, numbering lines across
// them.
func lintOnServer(cmd *cobra.Command, g *Globals, data []byte, charset, workspace string) (string, bool, error) {
	f, err := decode.Read(bytes.NewReader(data), int64(len(data)), decode.Options{Charset: charset})
	if err != nil {
		return "", false, nil
	}
	spec, _ := operations().Spec("lint.check")
	c, dir, err := heldClient(g, spec)
	if err != nil {
		return "", false, err
	}
	var b strings.Builder
	clean := true
	for _, t := range f.Texts {
		rc, err := t.Open()
		if err != nil {
			return "", false, err
		}
		text, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return "", false, err
		}
		lineBase := 0
		for _, piece := range pieces(string(text), 200_000) {
			ctx, cancel := context.WithTimeout(cmd.Context(), requestTimeout)
			out, res, err := lintCheck(ctx, c, api.LintCheckBody{Workspace: workspace, Text: piece})
			cancel()
			if err != nil && res == nil {
				return "", false, requestFailed("lint.check", requestTimeout, err)
			}
			if !res.OK() {
				return "", false, refused(res, dir)
			}
			for _, m := range out.Matches {
				clean = false
				where := t.Name
				if where == "" {
					where = "file"
				}
				fmt.Fprintf(&b, "%s:%d: %s (the workspace's rules)", where, lineBase+m.Line, m.Rule)
				if m.Fix != "" {
					fmt.Fprintf(&b, ". Fix: %s", m.Fix)
				}
				b.WriteString("\n")
			}
			lineBase += strings.Count(piece, "\n")
		}
	}
	return b.String(), clean, nil
}

func lintCheck(ctx context.Context, c *client.Client, body api.LintCheckBody) (*api.LintCheckOut, *client.Response, error) {
	res, err := c.Call(ctx, "lint.check", nil, body)
	if err != nil {
		return nil, res, err
	}
	out, err := client.Decode[api.LintCheckOut](res)
	return out, res, err
}

// pieces cuts text into pieces of at most n characters, each ending at a
// line's end where one falls within it.
func pieces(text string, n int) []string {
	var out []string
	for len(text) > 0 {
		if len([]rune(text)) <= n {
			out = append(out, text)
			break
		}
		cut := len(string([]rune(text)[:n]))
		if i := strings.LastIndexByte(text[:cut], '\n'); i > 0 {
			cut = i + 1
		}
		out = append(out, text[:cut])
		text = text[cut:]
	}
	return out
}
