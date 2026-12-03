package mdref

import (
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// ReadLength is how many characters of markdown a person reads (R466): the
// text of its paragraphs, headings, lists, quotes, tables and code, as
// the web draws it. Markdown's marks are not read (emphasis, a heading's,
// list's or quote's marks, a link's destination), nor are its pictures:
// an image counts nothing, its alt text and reference included. A line
// break inside a paragraph reads as one space; a code block's lines are
// read whole, each break as one character.
func ReadLength(markdown string) int {
	src := []byte(markdown)
	doc := md.Parser().Parse(text.NewReader(src))
	n := 0
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := node.(type) {
		case *ast.Image:
			return ast.WalkSkipChildren, nil
		case *ast.Text:
			n += utf8.RuneCount(t.Segment.Value(src))
			if t.SoftLineBreak() || t.HardLineBreak() {
				n++
			}
		case *ast.String:
			n += utf8.RuneCount(t.Value)
		case *ast.AutoLink:
			n += utf8.RuneCount(t.Label(src))
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			lines := node.Lines()
			for i := 0; i < lines.Len(); i++ {
				seg := lines.At(i)
				n += utf8.RuneCount(seg.Value(src))
			}
		}
		return ast.WalkContinue, nil
	})
	return n
}
