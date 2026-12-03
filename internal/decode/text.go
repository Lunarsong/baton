package decode

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

// readText reads a text: UTF-8 (a byte-order mark skipped), UTF-16 by its
// mark or by the shape of its first bytes, or a declared single-byte
// charset. It reads the whole text once, refusing one that cannot be
// decoded or holds a NUL, and HTML or SVG, and counts its lines; the lint
// reads it again through Text.Open. A UTF-16 text's bytes are also linted
// as Latin-1, since its decoded text can hide ASCII that the stored bytes
// hold. field and name are the lint's names for it.
func readText(head []byte, src func() io.Reader, field, name, charset string) (f *File, err error) {
	return readTextAs(head, src, field, name, charset, false)
}

// readTextAs is readText; markupOK keeps HTML and SVG, as a page's files
// are kept.
func readTextAs(head []byte, src func() io.Reader, field, name, charset string, markupOK bool) (f *File, err error) {
	defer func() {
		if r := AsRefusal(err); r != nil && r.Field == "file" {
			r.Field = field
		}
	}()
	how, err := textEncoding(head, charset)
	if err != nil {
		return nil, err
	}
	open := func() (io.ReadCloser, error) {
		return io.NopCloser(decoder(src(), how)), nil
	}
	rd, _ := open()
	lines, start, err := scanText(rd, how)
	if err != nil {
		return nil, err
	}
	if what := markup(start); what != "" && !markupOK {
		return nil, unsupported(field, "The text is "+what+", which Baton does not store, since a browser would run it.",
			"Attach it inside a zip, or as plain text with another extension, if a workspace admin turns on unlinted binaries.")
	}
	texts := []Text{{Field: field, Name: name, Lines: lines, open: open}}
	if how.utf16 && !guardRawView.Off() {
		texts = append(texts, Text{Field: field, Name: name, Lines: lines, open: func() (io.ReadCloser, error) {
			return io.NopCloser(transform.NewReader(src(), charmap.ISO8859_1.NewDecoder())), nil
		}})
	}
	return &File{MediaType: "text/plain", Kind: KindText, Lines: lines, Linted: true, Texts: texts}, nil
}

// reading is how a text's bytes are read: as UTF-8 (enc nil), as UTF-16
// in its byte order, or in a declared single-byte charset.
type reading struct {
	enc   encoding.Encoding
	utf16 bool
	big   bool
}

// singleByte are the declared charsets Baton reads, by their WHATWG names:
// the single-byte ones, each of which reads an ASCII byte as itself and
// any other byte as one character outside ASCII, so the decoded text holds
// every ASCII run of the stored bytes. A multi-byte charset can join an
// ASCII byte to the byte before it, and a stateful or replacing one can
// hide any bytes.
var singleByte = map[string]bool{
	"ibm866": true, "iso-8859-2": true, "iso-8859-3": true, "iso-8859-4": true, "iso-8859-5": true,
	"iso-8859-6": true, "iso-8859-7": true, "iso-8859-8": true, "iso-8859-8-i": true, "iso-8859-10": true,
	"iso-8859-13": true, "iso-8859-14": true, "iso-8859-15": true, "iso-8859-16": true, "koi8-r": true,
	"koi8-u": true, "macintosh": true, "windows-874": true, "windows-1250": true, "windows-1251": true,
	"windows-1252": true, "windows-1253": true, "windows-1254": true, "windows-1255": true,
	"windows-1256": true, "windows-1257": true, "windows-1258": true, "x-mac-cyrillic": true,
}

// textEncoding chooses how the bytes are read as text. A byte-order mark
// decides, whatever is declared, as a browser reads it; then a declared
// charset, UTF-16 only when the bytes' shape agrees; then UTF-16 by its
// shape. Bytes that look like no text are refused with 415.
func textEncoding(head []byte, charset string) (reading, error) {
	switch {
	case bytes.HasPrefix(head, []byte{0xEF, 0xBB, 0xBF}):
		return reading{}, nil
	case guardUTF16.Off():
	case bytes.HasPrefix(head, []byte{0xFF, 0xFE}):
		return reading{enc: unicode.UTF16(unicode.LittleEndian, unicode.ExpectBOM), utf16: true}, nil
	case bytes.HasPrefix(head, []byte{0xFE, 0xFF}):
		return reading{enc: unicode.UTF16(unicode.BigEndian, unicode.ExpectBOM), utf16: true, big: true}, nil
	}
	if charset != "" && !guardCharset.Off() {
		e, err := htmlindex.Get(charset)
		if err != nil {
			return reading{}, unsupported("meta.charset", "The declared charset "+charset+" is not one Baton reads.",
				"Declare a WHATWG charset name, such as iso-8859-1 or windows-1252, or send UTF-8.")
		}
		n, _ := htmlindex.Name(e)
		switch {
		case n == "utf-8":
			return reading{}, nil
		case guardCharsetList.Off():
			return reading{enc: e}, nil
		case n == "utf-16le" || n == "utf-16be":
			if shape, ok := utf16Shape(head); ok && shape.big == (n == "utf-16be") && !guardUTF16.Off() {
				return shape, nil
			}
			return reading{}, unsupported("meta.charset", "The declared charset "+charset+" does not match the text, whose bytes have no byte-order mark or shape of "+n+".",
				"Send it as UTF-8, or as UTF-16 with its byte-order mark.")
		case !singleByte[n]:
			return reading{}, unsupported("meta.charset", "The declared charset "+charset+" is not one Baton reads: it reads UTF-8, UTF-16 and single-byte charsets.",
				"Send it as UTF-8, or declare the single-byte charset it is written in, such as iso-8859-1 or windows-1252.")
		}
		return reading{enc: e}, nil
	}
	if shape, ok := utf16Shape(head); ok && !guardUTF16.Off() {
		return shape, nil
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return reading{}, notText()
	}
	return reading{}, nil
}

// utf16Shape reads UTF-16 without a mark from the shape of mostly ASCII
// text: NULs in most odd places (little-endian) or most even ones, and
// none in the others.
func utf16Shape(head []byte) (reading, bool) {
	n := len(head) &^ 1
	if n < 4 {
		return reading{}, false
	}
	var even, odd int
	for i := 0; i < n; i += 2 {
		if head[i] == 0 {
			even++
		}
		if head[i+1] == 0 {
			odd++
		}
	}
	pairs := n / 2
	switch {
	case odd*10 >= pairs*7 && even == 0:
		return reading{enc: unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM), utf16: true}, true
	case even*10 >= pairs*7 && odd == 0:
		return reading{enc: unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM), utf16: true, big: true}, true
	}
	return reading{}, false
}

func notText() *Refusal {
	return unsupported("file", "The file is no text, picture or archive Baton reads, so the lint cannot read it.",
		"Attach text, a PNG, JPEG, GIF or WebP picture, or a gzip or zip of them; a workspace admin may turn on unlinted binaries.")
}

// decoder reads src as UTF-8: as it is, without a leading byte-order
// mark; as UTF-16, past its mark, refusing half a surrogate pair or an odd
// byte at its end; or through a single-byte charset.
func decoder(src io.Reader, how reading) io.Reader {
	switch {
	case how.enc == nil:
		return transform.NewReader(src, unicode.BOMOverride(transform.Nop))
	case how.utf16:
		if !guardReplacement.Off() {
			src = &utf16Check{r: src, big: how.big}
		}
		return transform.NewReader(src, unicode.BOMOverride(how.enc.NewDecoder()))
	}
	return transform.NewReader(src, how.enc.NewDecoder())
}

// utf16Check passes UTF-16 bytes through as they are, refusing what the
// decoder would read as U+FFFD: half a surrogate pair, or an odd byte at
// the end. A U+FFFD written in the text passes.
type utf16Check struct {
	r     io.Reader
	big   bool
	half  bool // the last byte read is a code unit's first
	first byte
	high  bool // the last code unit is a high surrogate
}

func (c *utf16Check) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	for _, b := range p[:n] {
		if !c.half {
			c.first, c.half = b, true
			continue
		}
		c.half = false
		u := uint16(b)<<8 | uint16(c.first)
		if c.big {
			u = uint16(c.first)<<8 | uint16(b)
		}
		low := u >= 0xDC00 && u < 0xE000
		if c.high != low {
			return n, brokenUTF16()
		}
		c.high = u >= 0xD800 && u < 0xDC00
	}
	if errors.Is(err, io.EOF) && (c.half || c.high) {
		return n, brokenUTF16()
	}
	return n, err
}

func brokenUTF16() *Refusal {
	return unsupported("file", "The UTF-16 text holds half a surrogate pair, or an odd byte at its end, which cannot be decoded.",
		"Send it as UTF-8, or as whole UTF-16.")
}

// scanText reads a text through once: it must be valid UTF-8 (what was
// decoded from another charset is), hold no NUL, and, read in a
// single-byte charset, hold no U+FFFD, which stands for a byte the charset
// does not decode. It returns its lines and its first bytes, for the
// markup check.
func scanText(rd io.Reader, how reading) (lines int, start []byte, err error) {
	checkUTF8 := how.enc == nil
	noReplacement := how.enc != nil && !how.utf16 && !guardReplacement.Off()
	replacement := []byte("\uFFFD")
	buf := make([]byte, 64<<10)
	var carry []byte
	var edge [2 * utf8.UTFMax]byte
	kept := 0
	var last byte
	total := 0
	for {
		n, rerr := rd.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			if len(start) < 4096 {
				start = append(start, chunk[:min(len(chunk), 4096-len(start))]...)
			}
			if bytes.IndexByte(chunk, 0) >= 0 {
				return 0, nil, notText()
			}
			if noReplacement {
				// U+FFFD in the chunk, or across its start.
				across := append(edge[:kept:kept], chunk[:min(n, 2)]...)
				if bytes.Contains(chunk, replacement) || bytes.Contains(across, replacement) {
					return 0, nil, unsupported("file", "The text holds bytes its declared charset does not decode.",
						"Send it as UTF-8, or declare the charset it is written in.")
				}
				kept = copy(edge[:], chunk[max(0, n-2):])
			}
			lines += bytes.Count(chunk, []byte{'\n'})
			last = chunk[n-1]
			total += n
			if checkUTF8 {
				data := append(carry, chunk...)
				// Keep an incomplete sequence at the end for the next read.
				cut := len(data)
				for i := len(data) - 1; i >= 0 && i >= len(data)-utf8.UTFMax; i-- {
					if utf8.RuneStart(data[i]) {
						if !utf8.FullRune(data[i:]) {
							cut = i
						}
						break
					}
				}
				if !utf8.Valid(data[:cut]) {
					return 0, nil, undecodable()
				}
				carry = append(carry[:0], data[cut:]...)
			}
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			if errors.Is(rerr, transform.ErrShortSrc) || strings.Contains(rerr.Error(), "transform") {
				return 0, nil, undecodable()
			}
			return 0, nil, rerr
		}
	}
	if len(carry) > 0 {
		return 0, nil, undecodable()
	}
	if total > 0 && last != '\n' {
		lines++
	}
	return lines, start, nil
}

func undecodable() *Refusal {
	return unsupported("file", "The text is not UTF-8 or UTF-16, and declares no charset it could be read in.",
		"Send it as UTF-8, or declare its charset in the upload's meta, as charset=iso-8859-1.")
}

// markup names a text a browser would run, from its start: a PDF, a
// document whose root element is svg or html (past an XML declaration,
// comments and a DOCTYPE with its internal subset), or what a browser
// sniffs as HTML; "" for any other text, XML whose root is another
// element among them.
func markup(start []byte) string {
	s := bytes.TrimPrefix(start, []byte{0xEF, 0xBB, 0xBF})
	if bytes.HasPrefix(bytes.TrimLeft(s, " \t\r\n"), []byte("%PDF-")) {
		return "PDF"
	}
	switch rootName(s) {
	case "svg":
		return "SVG"
	case "html":
		return "HTML"
	}
	if strings.HasPrefix(http.DetectContentType(s), "text/html") {
		return "HTML"
	}
	return ""
}

// rootName is the local name, in lower case, of the element a markup text
// starts with, past white space, processing instructions (an XML
// declaration among them), comments and a DOCTYPE, its internal subset
// and quoted strings included; "" when it starts with no element.
func rootName(s []byte) string {
	i := 0
	for {
		for i < len(s) && strings.IndexByte(" \t\r\n", s[i]) >= 0 {
			i++
		}
		rest := s[i:]
		switch {
		case bytes.HasPrefix(rest, []byte("<?")):
			j := bytes.Index(rest, []byte("?>"))
			if j < 0 {
				return ""
			}
			i += j + 2
		case bytes.HasPrefix(rest, []byte("<!--")):
			j := bytes.Index(rest[4:], []byte("-->"))
			if j < 0 {
				return ""
			}
			i += 4 + j + 3
		case len(rest) >= 9 && strings.EqualFold(string(rest[:9]), "<!DOCTYPE"):
			j, depth, quote := 9, 0, byte(0)
			for ; j < len(rest); j++ {
				c := rest[j]
				switch {
				case quote != 0:
					if c == quote {
						quote = 0
					}
				case c == '"' || c == '\'':
					quote = c
				case c == '[':
					depth++
				case c == ']':
					depth--
				case c == '>' && depth <= 0:
					goto closed
				}
			}
			return ""
		closed:
			i += j + 1
		case bytes.HasPrefix(rest, []byte("<")):
			j := 1
			for j < len(rest) && (rest[j] == ':' || rest[j] == '-' || rest[j] == '_' || rest[j] == '.' ||
				rest[j] >= 'a' && rest[j] <= 'z' || rest[j] >= 'A' && rest[j] <= 'Z' || rest[j] >= '0' && rest[j] <= '9') {
				j++
			}
			name := string(rest[1:j])
			if k := strings.LastIndexByte(name, ':'); k >= 0 {
				name = name[k+1:]
			}
			return strings.ToLower(name)
		default:
			return ""
		}
	}
}

// TextStart reads a text's first n characters as UTF-8, as Read reads it:
// past a byte-order mark, as UTF-16 by its mark or shape, or in its
// declared charset. more says the text holds more.
func TextStart(r io.Reader, size int64, charset string, n int) (text string, more bool, err error) {
	br := bufio.NewReaderSize(r, sniffLen)
	head, _ := br.Peek(int(min(size, sniffLen)))
	how, err := textEncoding(head, charset)
	if err != nil {
		return "", false, err
	}
	rd := bufio.NewReader(decoder(br, how))
	var sb strings.Builder
	for i := 0; i < n; i++ {
		c, _, err := rd.ReadRune()
		if errors.Is(err, io.EOF) {
			return sb.String(), false, nil
		}
		if err != nil {
			return "", false, err
		}
		sb.WriteRune(c)
	}
	_, _, err = rd.ReadRune()
	return sb.String(), err == nil, nil
}
