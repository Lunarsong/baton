package decode

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
)

// expansion counts what an archive expands to across its members and
// refuses past MaxExpanded or MaxRatio times the archive's size.
type expansion struct {
	size     int64 // the archive's bytes
	expanded int64
}

func (e *expansion) add(n int) error {
	e.expanded += int64(n)
	if e.expanded > MaxExpanded {
		return tooLarge(LimitArchive, "file", fmt.Sprintf("The archive expands past %d MB.", MaxExpanded>>20),
			"Attach fewer or smaller files, or split the archive.")
	}
	if e.expanded > max(e.size, 1)*MaxRatio {
		return tooLarge(LimitArchive, "file", fmt.Sprintf("The archive expands past %d times its size.", MaxRatio),
			"Attach the files without compressing them so far, or split the archive.")
	}
	return nil
}

// counted reads r, adding what it reads to e.
type counted struct {
	r io.Reader
	e *expansion
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		if cerr := c.e.add(n); cerr != nil {
			return n, cerr
		}
	}
	return n, err
}

// member is what a member's reading found.
type member struct {
	kind   string // text, image, or other for a binary stored unlinted
	texts  []Text
	fields []Field
	title  string // a page's index.html: its <title>
}

// readMember reads one member of an archive whose first bytes are head:
// another archive is refused (no nesting); a picture's metadata is read
// as its own file's; text is read as text; anything else is refused, or
// kept unlinted when unlinted binaries are on. open reads the member
// again, counted against the archive's caps.
func readMember(head []byte, open func() io.Reader, field, name, charset string, opt Options) (*member, error) {
	if isArchive(head) {
		return nil, unsupported(field, fmt.Sprintf("The archive holds another archive, %s, which Baton does not open.", name),
			"Attach the inner archive on its own.")
	}
	if mt := isImage(head); mt != "" {
		f, err := readImage(open(), field+": ", mt)
		if err != nil {
			return nil, err
		}
		return &member{kind: KindImage, fields: f.Fields}, nil
	}
	f, err := readText(head, open, field, name, charset)
	if err != nil {
		if rf := AsRefusal(err); rf != nil && rf.Status == 415 && rf.Field == field {
			if opt.UnlintedBinaries {
				return &member{kind: KindOther}, nil
			}
			rf.Detail = fmt.Sprintf("The archive's member %s is no text or picture, so the lint cannot read it.", name)
			rf.Fix = "Remove it from the archive and attach it on its own; a workspace admin may turn on unlinted binaries."
		}
		return nil, err
	}
	return &member{kind: KindText, texts: f.Texts}, nil
}

// readHead reads up to sniffLen bytes from r.
func readHead(r io.Reader) ([]byte, error) {
	head := make([]byte, sniffLen)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	return head[:n], nil
}

// readGzip reads a gzip file: its header's name and comment, and its one
// member, which the declared charset applies to.
func readGzip(src io.Reader, size int64, opt Options) (*File, error) {
	e := &expansion{size: size}
	open := func() (*gzip.Reader, error) {
		zr, err := gzip.NewReader(src)
		if err != nil {
			return nil, unsupported("file", "The gzip file could not be read: "+err.Error()+".", "Attach a whole gzip file.")
		}
		return zr, nil
	}
	zr, err := open()
	if err != nil {
		return nil, err
	}
	f := &File{MediaType: "application/gzip", Kind: KindArchive, Linted: true}
	if zr.Name != "" {
		f.Fields = append(f.Fields, Field{Field: "gzip name", Value: latin1(zr.Name)})
	}
	if zr.Comment != "" {
		f.Fields = append(f.Fields, Field{Field: "gzip comment", Value: latin1(zr.Comment)})
	}
	name := zr.Name
	if name == "" {
		name = "the gzip's content"
	}
	// The member is read from a fresh stream each time, counted while
	// the archive is checked.
	reopen := func(counting bool) io.Reader {
		s, ok := src.(*io.SectionReader)
		if !ok {
			return errReader{errors.New("decode: a gzip is read from a section")}
		}
		z, err := gzip.NewReader(io.NewSectionReader(s, 0, s.Size()))
		if err != nil {
			return errReader{err}
		}
		if counting {
			return &counted{r: z, e: e}
		}
		return io.LimitReader(z, MaxExpanded)
	}
	head, err := readHead(zr)
	if err != nil {
		return nil, err
	}
	first := true
	if guardMembers.Off() {
		return f, nil
	}
	m, err := readMember(head, func() io.Reader {
		r := reopen(first)
		first = false
		return r
	}, "members[0]", name, opt.Charset, opt)
	if err != nil {
		return nil, err
	}
	return finishArchive(f, []*member{m}), nil
}

// errReader answers every read with its error.
type errReader struct{ err error }

func (r errReader) Read([]byte) (int, error) { return 0, r.err }

// readZip reads a zip file: its comment, each member's name and comment,
// and each member, within the caps of members, expanded size and ratio,
// declared and as read.
func readZip(r io.ReaderAt, size int64, opt Options) (*File, error) {
	if n, ok := zipEntries(r, size); ok && n > MaxMembers {
		return nil, tooLarge(LimitArchive, "file", fmt.Sprintf("The zip holds %d members, past %d.", n, MaxMembers),
			"Split the archive.")
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, unsupported("file", "The zip file could not be read: "+err.Error()+".", "Attach a whole zip file.")
	}
	if len(zr.File) > MaxMembers {
		return nil, tooLarge(LimitArchive, "file", fmt.Sprintf("The zip holds %d members, past %d.", len(zr.File), MaxMembers),
			"Split the archive.")
	}
	e := &expansion{size: size}
	var declared uint64
	for _, zf := range zr.File {
		declared += zf.UncompressedSize64
		if declared > MaxExpanded || declared > uint64(max(size, 1))*MaxRatio {
			return nil, tooLarge(LimitArchive, "file", fmt.Sprintf("The zip declares more than %d MB expanded, or %d times its size.",
				MaxExpanded>>20, MaxRatio), "Split the archive, or attach its files on their own.")
		}
	}
	f := &File{MediaType: "application/zip", Kind: KindArchive, Linted: true}
	if zr.Comment != "" {
		f.Fields = append(f.Fields, Field{Field: "zip comment", Value: toUTF8([]byte(zr.Comment))})
	}
	var members []*member
	for i, zf := range zr.File {
		if guardMembers.Off() {
			break
		}
		field := fmt.Sprintf("members[%d]", i)
		f.Fields = append(f.Fields, Field{Field: field + ".name", Value: toUTF8([]byte(zf.Name))})
		if zf.Comment != "" {
			f.Fields = append(f.Fields, Field{Field: field + ".comment", Value: toUTF8([]byte(zf.Comment))})
		}
		if zf.FileInfo().IsDir() || strings.HasSuffix(zf.Name, "/") {
			continue
		}
		if zf.Flags&0x1 != 0 {
			return nil, unsupported(field, fmt.Sprintf("The archive's member %s is encrypted, so the lint cannot read it.", zf.Name),
				"Attach it unencrypted.")
		}
		zf := zf
		rc, err := zf.Open()
		if err != nil {
			return nil, unsupported(field, fmt.Sprintf("The archive's member %s could not be read: %v.", zf.Name, err),
				"Attach a zip whose members are stored or deflated.")
		}
		head, err := readHead(rc)
		rc.Close()
		if err != nil {
			return nil, archiveErr(err)
		}
		first := true
		m, err := readMember(head, func() io.Reader {
			rc, err := zf.Open()
			if err != nil {
				return errReader{err}
			}
			if first {
				first = false
				return &counted{r: rc, e: e}
			}
			return io.LimitReader(rc, MaxExpanded)
		}, field, zf.Name, "", opt)
		if err != nil {
			return nil, archiveErr(err)
		}
		members = append(members, m)
	}
	return finishArchive(f, members), nil
}

// archiveErr passes a refusal on, and names a member that could not be
// read as such.
func archiveErr(err error) error {
	if AsRefusal(err) != nil {
		return err
	}
	if errors.Is(err, zip.ErrChecksum) || errors.Is(err, zip.ErrFormat) || errors.Is(err, io.ErrUnexpectedEOF) {
		return unsupported("file", "A member of the zip could not be read: "+err.Error()+".", "Attach a whole zip file.")
	}
	return err
}

// finishArchive gathers the members' texts and fields and says what the
// lint read inside.
func finishArchive(f *File, members []*member) *File {
	var texts, pictures, unlinted int
	for _, m := range members {
		switch m.kind {
		case KindText:
			texts++
		case KindImage:
			pictures++
		default:
			unlinted++
			f.Linted = false
		}
		f.Texts = append(f.Texts, m.texts...)
		f.Fields = append(f.Fields, m.fields...)
	}
	var parts []string
	if texts > 0 || pictures == 0 {
		parts = append(parts, plural(texts, "text member", "text members"))
	}
	if pictures > 0 {
		parts = append(parts, plural(pictures, "picture's metadata", "pictures' metadata"))
	}
	if unlinted > 0 {
		parts = append(parts, plural(unlinted, "member not linted", "members not linted"))
	}
	f.Inside = strings.Join(parts, ", ")
	return f
}

// zipEntries reads the member count from a zip's end-of-directory record,
// before the directory itself is read; ok is false when it finds none.
func zipEntries(r io.ReaderAt, size int64) (uint64, bool) {
	n := min(size, 22+65535+20)
	tail := make([]byte, n)
	if _, err := r.ReadAt(tail, size-n); err != nil && !errors.Is(err, io.EOF) {
		return 0, false
	}
	i := bytes.LastIndex(tail, []byte("PK\x05\x06"))
	if i < 0 || i+22 > len(tail) {
		return 0, false
	}
	count := uint64(binary.LittleEndian.Uint16(tail[i+10:]))
	if count != 0xFFFF {
		return count, true
	}
	// Zip64: the locator before the record names the zip64 record.
	if i < 20 || !bytes.Equal(tail[i-20:i-16], []byte("PK\x06\x07")) {
		return 0, false
	}
	off := int64(binary.LittleEndian.Uint64(tail[i-20+8:]))
	rec := make([]byte, 56)
	if off < 0 || off+56 > size {
		return 0, false
	}
	if _, err := r.ReadAt(rec, off); err != nil || !bytes.Equal(rec[:4], []byte("PK\x06\x06")) {
		return 0, false
	}
	return binary.LittleEndian.Uint64(rec[32:]), true
}
