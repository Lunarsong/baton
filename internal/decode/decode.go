// Package decode reads an upload's bytes for the lint before anything is
// stored (slice 4 plan, section 4; appendix D5): it sniffs the type from
// the bytes; reads text in UTF-8, UTF-16 or a declared single-byte
// charset, counting its lines; opens gzip and zip under their caps of
// members, size, ratio and nesting; and reads every metadata container of
// a PNG, JPEG, GIF or WebP under its caps, refusing a location or an
// embedded image (ruling 33). It stores nothing and strips nothing: what it returns is what the
// lint reads, and the caller lints it.
//
// Pictures are read in one pass from the front, so a picture inside an
// archive is read as its own file is: the header first (its size and
// frames), then each metadata container, skipping the pixels.
package decode

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"baton/internal/guard"
)

// The guards of the reading (slice 4 plan, sections 4 and 7).
var (
	guardUTF16       = guard.Declare("decode_utf16", "a UTF-16 text, marked or by its shape, is read as UTF-8 and refused as no text")
	guardCharset     = guard.Declare("decode_charset", "a text's declared charset is ignored, so a Latin-1 text is refused as no text")
	guardCharsetList = guard.Declare("decode_charset_list", "a declared charset is read whatever it is, a multi-byte, stateful or replacing one among them, so the lint reads other text than the stored bytes hold")
	guardReplacement = guard.Declare("decode_replacement", "a text read in UTF-16 or a declared charset is stored when bytes in it cannot be decoded, each read as U+FFFD")
	guardRawView     = guard.Declare("decode_raw_view", "a UTF-16 text's bytes are not also linted as Latin-1, so ASCII inside it that decodes as other characters passes unlinted")
	guardMembers     = guard.Declare("archive_members", "an archive's members are not read, so their text and names pass unlinted")
	guardMetadata    = guard.Declare("image_metadata", "a picture's metadata is not read, so its text passes unlinted")
	guardContainers  = guard.Declare("image_containers", "a MakerNote, any chunk, segment or extension of no known format, and the bytes past a known one's fields are not read for their printable runs or a picture inside them")
	guardMetaCaps    = guard.Declare("image_meta_caps", "a picture's metadata is read past 1 MB a container and 4 MB a file when inflated")
	guardLocation    = guard.Declare("image_location", "a picture recording where it was taken (EXIF GPS, XMP GPS) is stored")
	guardEmbedded    = guard.Declare("image_embedded", "a picture holding another (an EXIF thumbnail, MPF's images, XMP's thumbnails, a JPEG inside a segment, data after its end) is stored")
	guardFrameArea   = guard.Declare("image_frame_area", "a picture's frames are not summed against 100 megapixels")
	guardBounds      = guard.Declare("image_bounds", "a frame past 50 megapixels, or a picture past 100 frames, is read")
)

// The kinds of file, as the gallery filters them.
const (
	KindImage   = "image"
	KindText    = "text"
	KindArchive = "archive"
	KindOther   = "other"
	// KindPage is an interactive page: a zip with index.html at its root,
	// read only when an upload asks for a page (Options.Page).
	KindPage = "page"
)

// The limits (slice 4 plan, section 4; appendix D5).
const (
	// MaxFramePixels is a frame's largest area, and MaxFrames and
	// MaxFramesArea a picture's most frames and their summed declared area.
	MaxFramePixels = 50_000_000
	MaxFrames      = 100
	MaxFramesArea  = 100_000_000
	// MaxContainer is one compressed metadata container inflated, and
	// MaxMetadata all of a file's metadata together, inflated.
	MaxContainer = 1 << 20
	MaxMetadata  = 4 << 20
	// MaxRatio is the most a compressed container or an archive expands,
	// as a multiple of its compressed size.
	MaxRatio = 100
	// MaxMembers is an archive's most members, and MaxExpanded its most
	// expanded bytes.
	MaxMembers  = 1000
	MaxExpanded = 100 << 20
	// MinRun is the shortest run of printable characters read from bytes
	// whose format is unknown, as strings would show it.
	MinRun = 8
)

// The 413 limits a refusal names (appendix B).
const (
	LimitPixels     = "pixels"
	LimitFrames     = "frames"
	LimitFramesArea = "frames_area"
	LimitMetadata   = "metadata"
	LimitArchive    = "archive"
)

// The rules a picture's metadata refuses under (ruling 33).
const (
	RuleLocation = "image-location"
	RuleEmbedded = "image-embedded"
)

// FixMetadata is the fix for a picture refused for its metadata.
const FixMetadata = "Remove the location and metadata, then upload again."

// Refusal is why an upload is refused: a 413 naming its limit, a 415, or
// a 422 under a picture rule, with the field it was found in.
type Refusal struct {
	Status int
	// Limit names a 413's limit; Rule a 422's rule.
	Limit, Rule string
	// Field names the place: "metadata: EXIF GPS", "members[3]".
	Field  string
	Detail string
	Fix    string
}

func (r *Refusal) Error() string { return r.Detail }

// AsRefusal returns err's refusal, or nil.
func AsRefusal(err error) *Refusal {
	var r *Refusal
	if errors.As(err, &r) {
		return r
	}
	return nil
}

func tooLarge(limit, field, detail, fix string) *Refusal {
	return &Refusal{Status: 413, Limit: limit, Field: field, Detail: detail, Fix: fix}
}

func unsupported(field, detail, fix string) *Refusal {
	return &Refusal{Status: 415, Field: field, Detail: detail, Fix: fix}
}

func pictureRule(rule, field, detail string) *Refusal {
	return &Refusal{Status: 422, Rule: rule, Field: field, Detail: detail, Fix: FixMetadata}
}

// Options are what a read needs beyond the bytes.
type Options struct {
	// Charset is a text's declared charset (the upload's meta charset),
	// by its WHATWG name: a single-byte one, as "iso-8859-1" or
	// "windows-1252", or UTF-8 or UTF-16.
	Charset string
	// UnlintedBinaries stores a file, or an archive member, that is no
	// text and no picture, marked not linted (attachments.unlinted_binaries).
	UnlintedBinaries bool
	// Page reads the file as an interactive page (R400): a zip under the
	// page's rules, its markup kept.
	Page bool
}

// Text is a text to lint: the field the lint names, the member's name in
// an archive, its lines, and its bytes as UTF-8, opened again for each
// reading.
type Text struct {
	Field string
	Name  string
	Lines int
	open  func() (io.ReadCloser, error)
}

// Open reads the text again, as UTF-8.
func (t Text) Open() (io.ReadCloser, error) { return t.open() }

// Field is one value of a picture's metadata, or an archive member's name,
// to lint: the place it was read from and its text.
type Field struct {
	Field string
	Value string
}

// File is what Read found.
type File struct {
	MediaType string
	Kind      string
	// Width, Height and Frames are a picture's; Orientation its EXIF
	// orientation, 1 to 8, or 0 when it has none.
	Width, Height, Frames int
	Orientation           int
	// FirstWidth and FirstHeight are the declared size of the image a
	// thumbnail is made from: a PNG's IHDR, which png.Decode decodes
	// whatever its first fcTL says, or a GIF's or WebP's first frame.
	FirstWidth, FirstHeight int
	// Lines are a text's lines.
	Lines int
	// Linted is false for a binary stored unlinted, or an archive holding
	// one.
	Linted bool
	// Texts and Fields are what the lint reads.
	Texts  []Text
	Fields []Field
	// Inside says what the lint read inside an archive.
	Inside string
	// A page's file count, its title from index.html's <title>, and Still,
	// preview.png when its root holds one.
	Files int
	Title string
	Still string
}

// sniffLen is how much of a file's start the type is sniffed from.
const sniffLen = 8 << 10

// Read reads the size bytes at r: it sniffs the type, checks a picture's
// header and reads its metadata, reads and checks a text, or opens an
// archive and reads its members. A refusal is a *Refusal; any other error
// is a failure to read.
func Read(r io.ReaderAt, size int64, opt Options) (*File, error) {
	head := make([]byte, min(size, sniffLen))
	if _, err := r.ReadAt(head, 0); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	whole := func() io.Reader { return io.NewSectionReader(r, 0, size) }
	if opt.Page {
		if !isZip(head) {
			return nil, unsupported("file", "A page is a zip with index.html at its root, and this file is not a zip.",
				"Attach the page's folder with baton attach, which zips it, or zip it with index.html at its root.")
		}
		return readPage(r, size, opt)
	}
	var f *File
	var err error
	switch mt := isImage(head); {
	case mt != "":
		f, err = readImage(whole(), "", mt)
	case isGzip(head):
		f, err = readGzip(whole(), size, opt)
	case isZip(head):
		f, err = readZip(r, size, opt)
	default:
		f, err = readText(head, whole, "file", "", opt.Charset)
		if rf := AsRefusal(err); rf != nil && rf.Status == 415 && rf.Field == "file" && opt.UnlintedBinaries {
			return &File{MediaType: "application/octet-stream", Kind: KindOther}, nil
		}
	}
	return f, err
}

// The pictures' signatures.
var (
	sigPNG  = []byte("\x89PNG\r\n\x1a\n")
	sigJPEG = []byte{0xFF, 0xD8, 0xFF}
)

// isImage returns a picture's media type from its first bytes, or "".
func isImage(b []byte) string {
	switch {
	case bytes.HasPrefix(b, sigPNG):
		return "image/png"
	case bytes.HasPrefix(b, sigJPEG):
		return "image/jpeg"
	case bytes.HasPrefix(b, []byte("GIF87a")), bytes.HasPrefix(b, []byte("GIF89a")):
		return "image/gif"
	case len(b) >= 12 && bytes.Equal(b[:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")):
		return "image/webp"
	}
	return ""
}

func isGzip(b []byte) bool { return len(b) >= 2 && b[0] == 0x1F && b[1] == 0x8B }

func isZip(b []byte) bool {
	return bytes.HasPrefix(b, []byte("PK\x03\x04")) || bytes.HasPrefix(b, []byte("PK\x05\x06"))
}

// isArchive reports a gzip or zip signature, for the nesting rule.
func isArchive(b []byte) bool { return isGzip(b) || isZip(b) }

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
