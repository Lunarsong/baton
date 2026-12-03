// Package mdref is the one reader of attachment: references in markdown
// (slice 4 plan, sections 2 and 10; ruling 34): only an image node whose
// destination is exactly attachment:at_…, inline (![alt](attachment:at_…))
// or by reference ([r]: attachment:at_…), is a reference. Code spans,
// fenced and indented code, autolinks, links, raw HTML and plain text never
// are. The resolver, the check's rescan and the lint's scan all read
// references through it, and a parity corpus (testdata/corpus.json) holds
// it to the web's markdown-it.
//
// It parses with goldmark, set as web/src/lib/markdown.ts sets markdown-it
// 15: CommonMark with GFM's tables and strikethrough, raw HTML read as
// text (markdown-it's html: false), and addresses written out with http,
// https or ftp found in prose (linkify, with www. alone left as text), so
// an image written inside such an address is part of the address in both.
package mdref

import (
	"bytes"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"baton/internal/guard"
)

// The guards of the reading (slice 4 plan, section 4; ruling 34).
var (
	guardParser = guard.Declare("ref_parser", "references are found by a regular expression over the text, so code, links and prose count")
	guardParity = guard.Declare("ref_parity", "raw HTML is read as HTML, as markdown-it with html: false never reads it, so an image inside it is missed")
)

// Scheme is the destination's prefix that names an attachment.
const Scheme = "attachment:"

// Ref is one reference: the attachment's id (at_…) and the byte offsets of
// its destination in the markdown: for an inline image, the destination in
// its parentheses; by reference, the one in the label's first definition.
// Both are -1 when the destination is not found as written, which the
// parser's own reading rules out but for a definition whose label is
// written with escapes.
type Ref struct {
	ID         string
	Start, End int
}

// idPattern is an attachment's id (api's at_ pattern).
var idPattern = regexp.MustCompile(`^at_[0-9A-HJKMNP-TV-Z]{26}$`)

// ID returns the attachment id a destination names, and whether it names
// one: exactly attachment:at_ followed by 26 characters of the id's
// alphabet.
func ID(destination string) (string, bool) {
	id, ok := strings.CutPrefix(destination, Scheme)
	if !ok || !idPattern.MatchString(id) {
		return "", false
	}
	return id, true
}

// htmlMD is goldmark as it comes, raw HTML read as HTML: what guard
// ref_parity off reads with.
var htmlMD = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough))

// naive is the regular expression guard ref_parser off reads with.
var naive = regexp.MustCompile(`attachment:(at_[0-9A-HJKMNP-TV-Z]{26})`)

// md is the parser: CommonMark's block and inline parsers but raw HTML's,
// so HTML in the text is text, with GFM's tables and strikethrough and the
// written-out addresses markdown-it's linkify finds.
var md = func() goldmark.Markdown {
	p := parser.NewParser(
		parser.WithBlockParsers(
			util.Prioritized(parser.NewSetextHeadingParser(), 100),
			util.Prioritized(parser.NewThematicBreakParser(), 200),
			util.Prioritized(parser.NewListParser(), 300),
			util.Prioritized(parser.NewListItemParser(), 400),
			util.Prioritized(parser.NewCodeBlockParser(), 500),
			util.Prioritized(parser.NewATXHeadingParser(), 600),
			util.Prioritized(parser.NewFencedCodeBlockParser(), 700),
			util.Prioritized(parser.NewBlockquoteParser(), 800),
			util.Prioritized(parser.NewParagraphParser(), 1000),
		),
		parser.WithInlineParsers(
			util.Prioritized(parser.NewCodeSpanParser(), 100),
			util.Prioritized(parser.NewLinkParser(), 200),
			util.Prioritized(parser.NewAutoLinkParser(), 300),
			util.Prioritized(parser.NewEmphasisParser(), 500),
		),
		parser.WithParagraphTransformers(parser.DefaultParagraphTransformers()...),
	)
	linkify := extension.NewLinkify(
		extension.WithLinkifyAllowedProtocols([][]byte{[]byte("http:"), []byte("https:"), []byte("ftp:")}),
		extension.WithLinkifyWWWRegexp(regexp.MustCompile(`$^`)))
	return goldmark.New(goldmark.WithParser(p), goldmark.WithExtensions(extension.Table, extension.Strikethrough, linkify))
}()

// Refs returns the references in markdown, in the order they appear.
func Refs(markdown string) []Ref {
	src := []byte(markdown)
	if guardParser.Off() {
		var out []Ref
		for _, m := range naive.FindAllStringSubmatchIndex(markdown, -1) {
			out = append(out, Ref{ID: markdown[m[2]:m[3]], Start: m[0], End: m[1]})
		}
		return out
	}
	// An image is written with "![" as typed: a character reference is
	// never syntax.
	if !strings.Contains(markdown, "![") {
		return nil
	}
	p := md
	if guardParity.Off() {
		p = htmlMD
	}
	doc := p.Parser().Parse(text.NewReader(src))
	var out []Ref
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		img, ok := n.(*ast.Image)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		id, ok := ID(string(destination(img.Destination)))
		if !ok {
			return ast.WalkContinue, nil
		}
		var start, end int
		if img.Reference == nil {
			start, end = inlineDestination(src, img)
		} else {
			start, end = definedDestination(src, img.Reference.Value)
		}
		out = append(out, Ref{ID: id, Start: start, End: end})
		return ast.WalkContinue, nil
	})
	return out
}

// Image is one image of any destination: the destination as CommonMark
// reads it, its byte offsets as a Ref's, and its alt text.
type Image struct {
	Destination string
	Start, End  int
	Alt         string
}

// Images returns every image in markdown, in the order they appear,
// whatever its destination: an attachment, an address or a local file
// (doc.import's pictures, R340). Code, links and raw HTML hold none, as
// for Refs.
func Images(markdown string) []Image {
	if !strings.Contains(markdown, "![") {
		return nil
	}
	src := []byte(markdown)
	doc := md.Parser().Parse(text.NewReader(src))
	var out []Image
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		img, ok := n.(*ast.Image)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		var start, end int
		if img.Reference == nil {
			start, end = inlineDestination(src, img)
		} else {
			start, end = definedDestination(src, img.Reference.Value)
		}
		out = append(out, Image{Destination: string(destination(img.Destination)), Start: start, End: end, Alt: altText(img, src)})
		return ast.WalkContinue, nil
	})
	return out
}

// altText is an image's alt text: the text of its children, as CommonMark
// reads them.
func altText(n ast.Node, src []byte) string {
	var b strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch t := c.(type) {
		case *ast.Text:
			b.Write(t.Segment.Value(src))
			if t.SoftLineBreak() || t.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(t.Value)
		default:
			b.WriteString(altText(c, src))
		}
	}
	return b.String()
}

// Fences returns the text of each fenced code block whose info string's
// first word is lang in any case (a mermaid diagram's, Mermaid included, as
// the web's isDiagramInfo draws it), in order, without its fences.
func Fences(markdown, lang string) []string {
	if !strings.Contains(strings.ToLower(markdown), strings.ToLower(lang)) {
		return nil
	}
	src := []byte(markdown)
	doc := md.Parser().Parse(text.NewReader(src))
	var out []string
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		f, ok := n.(*ast.FencedCodeBlock)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		if strings.EqualFold(string(f.Language(src)), lang) {
			var b strings.Builder
			for i := 0; i < f.Lines().Len(); i++ {
				seg := f.Lines().At(i)
				b.Write(seg.Value(src))
			}
			out = append(out, b.String())
		}
		return ast.WalkSkipChildren, nil
	})
	return out
}

// LocalPath returns the file a destination names relative to the
// markdown's own, cleaned (images/flow.png for ./images/flow.png;
// ../images/flow.png stays above it), and whether it names one: not an
// attachment, an address with a scheme, an absolute path, a fragment, a
// folder (. or ..) or one with a backslash (Windows' separator) or a
// colon, as written or once unescaped. A path may climb above the
// markdown's folder; whoever reads it bounds it (R352: baton doc import
// reads inside the repository, or the folder outside one).
func LocalPath(destination string) (string, bool) {
	d := destination
	if i := strings.IndexAny(d, "?#"); i >= 0 {
		d = d[:i]
	}
	if u, err := url.PathUnescape(d); err == nil {
		d = u
	}
	if d == "" || strings.HasPrefix(d, "/") || strings.ContainsAny(d, `\:`) {
		return "", false
	}
	p := path.Clean(d)
	if p == "." || path.Base(p) == ".." || strings.HasPrefix(p, "/") {
		return "", false
	}
	return p, true
}

// destination is a destination as CommonMark reads it: backslash escapes
// and character references resolved, as markdown-it resolves them.
func destination(raw []byte) []byte {
	return util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations(raw)))
}

// IDs returns the distinct attachment ids markdown references, in the
// order each first appears.
func IDs(markdown string) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range Refs(markdown) {
		if !seen[r.ID] {
			seen[r.ID] = true
			out = append(out, r.ID)
		}
	}
	return out
}

// bareID is an attachment id as text writes it: at_ and 26 characters of
// its alphabet, with no letter, digit or underscore on either side.
var bareID = regexp.MustCompile(`at_[0-9A-HJKMNP-TV-Z]{26}`)

// wordByte reports whether b is a letter, a digit or an underscore: what
// may not touch a bare id.
func wordByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z'
}

// BarePlain returns the attachment ids plain text names bare (R223.2),
// each once, in the order each first appears: each at_… with no letter,
// digit or underscore on either side. A decision's option is plain text.
func BarePlain(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range bareID.FindAllStringIndex(s, -1) {
		if (m[0] > 0 && wordByte(s[m[0]-1])) || (m[1] < len(s) && wordByte(s[m[1]])) {
			continue
		}
		if id := s[m[0]:m[1]]; !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// Bare returns the attachment ids markdown names bare (R223.2), each once,
// in the order each first appears: an id in the text, outside an image, a
// link, an address found in prose, and code. It is no reference: nothing
// records it, a write warns of it, and a read lists its attachment in refs
// so the web shows it as the attachment's chip. Adjacent text is read as
// one run, so an id the parser splits at its underscore is still found.
func Bare(markdown string) []string {
	if !strings.Contains(markdown, "at_") {
		return nil
	}
	src := []byte(markdown)
	var out []string
	seen := map[string]bool{}
	add := func(run []byte) {
		for _, id := range BarePlain(string(run)) {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	bareWalk(md.Parser().Parse(text.NewReader(src)), src, add)
	return out
}

// bareWalk reads n's children: each run of adjacent text as one string,
// and each child but an image, a link, an address and code in turn.
func bareWalk(n ast.Node, src []byte, add func([]byte)) {
	var run []byte
	flush := func() {
		if len(run) > 0 {
			add(run)
			run = run[:0]
		}
	}
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch x := c.(type) {
		case *ast.Text:
			run = append(run, x.Segment.Value(src)...)
			if x.SoftLineBreak() || x.HardLineBreak() {
				run = append(run, '\n')
			}
			continue
		case *ast.String:
			run = append(run, x.Value...)
			continue
		}
		flush()
		switch c.(type) {
		case *ast.Image, *ast.Link, *ast.AutoLink, *ast.CodeSpan, *ast.CodeBlock, *ast.FencedCodeBlock, *ast.HTMLBlock, *ast.RawHTML:
			continue
		}
		bareWalk(c, src, add)
	}
	flush()
}

// inlineDestination finds an inline image's destination in src: after the
// alt text's last character, the "](" that closes it, spaces, and an
// optional "<".
func inlineDestination(src []byte, img *ast.Image) (int, int) {
	from := img.Pos() + 2 // past "!["
	if from < 2 || from > len(src) {
		return -1, -1
	}
	_ = ast.Walk(img, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if t, ok := n.(*ast.Text); ok && entering && t.Segment.Stop > from {
			from = t.Segment.Stop
		}
		return ast.WalkContinue, nil
	})
	i := bytes.Index(src[from:], []byte("]("))
	if i < 0 {
		return -1, -1
	}
	return destinationAt(src, from+i+2)
}

// definedDestination finds the destination of the first definition of a
// reference label in src: a "[label]:" whose label reads as the same
// reference, then spaces and at most one line break, and an optional "<".
func definedDestination(src []byte, label []byte) (int, int) {
	want := util.ToLinkReference(label)
	for i := 0; i < len(src); {
		j := bytes.Index(src[i:], []byte("]:"))
		if j < 0 {
			break
		}
		end := i + j
		i = end + 2
		open := bytes.LastIndexByte(src[:end], '[')
		if open < 0 || util.ToLinkReference(src[open+1:end]) != want {
			continue
		}
		if s, e := destinationAt(src, end+2); s >= 0 {
			return s, e
		}
	}
	return -1, -1
}

// destinationAt reads a link destination starting at i, after spaces and
// at most one line break: <…> (the offsets inside the brackets), or a run
// without spaces or control characters whose parentheses balance.
func destinationAt(src []byte, i int) (int, int) {
	newline := false
	for i < len(src) {
		c := src[i]
		if c == ' ' || c == '\t' {
			i++
			continue
		}
		if (c == '\n' || c == '\r') && !newline {
			newline = true
			i++
			if c == '\r' && i < len(src) && src[i] == '\n' {
				i++
			}
			continue
		}
		break
	}
	if i >= len(src) {
		return -1, -1
	}
	if src[i] == '<' {
		for j := i + 1; j < len(src); j++ {
			switch src[j] {
			case '\\':
				j++
			case '>':
				return i + 1, j
			case '\n', '\r', '<':
				return -1, -1
			}
		}
		return -1, -1
	}
	opened := 0
	j := i
loop:
	for ; j < len(src); j++ {
		c := src[j]
		switch {
		case c == '\\' && j+1 < len(src) && util.IsPunct(src[j+1]):
			j++
		case c == '(':
			opened++
		case c == ')':
			opened--
			if opened < 0 {
				break loop
			}
		case c <= ' ':
			break loop
		}
	}
	if j == i {
		return -1, -1
	}
	return i, j
}

// Code returns the byte ranges of markdown's code as the web's markdown-it
// reads it, in order: each code span's text, and each fenced or indented
// code block from its first line to its last (a fence's info string too).
// A host mark there is code text to a reader, not a mark (R209, BAT-29).
func Code(markdown string) [][2]int {
	doc := md.Parser().Parse(text.NewReader([]byte(markdown)))
	var out [][2]int
	lines := func(ls *text.Segments) {
		if ls.Len() > 0 {
			out = append(out, [2]int{ls.At(0).Start, ls.At(ls.Len() - 1).Stop})
		}
	}
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch x := n.(type) {
		case *ast.CodeSpan:
			start, stop := -1, -1
			for c := x.FirstChild(); c != nil; c = c.NextSibling() {
				if t, ok := c.(*ast.Text); ok {
					if start < 0 {
						start = t.Segment.Start
					}
					stop = t.Segment.Stop
				}
			}
			if start >= 0 {
				out = append(out, [2]int{start, stop})
			}
			return ast.WalkSkipChildren, nil
		case *ast.FencedCodeBlock:
			if x.Info != nil {
				out = append(out, [2]int{x.Info.Segment.Start, x.Info.Segment.Stop})
			}
			lines(x.Lines())
		case *ast.CodeBlock:
			lines(x.Lines())
		}
		return ast.WalkContinue, nil
	})
	return out
}
