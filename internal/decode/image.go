package decode

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// readImage reads a picture from the front: its header, its frames'
// declared sizes, and every metadata container, skipping the pixels. at
// prefixes each field's place: "" for the file, "members[3]: " in an
// archive.
func readImage(src io.Reader, at, mediaType string) (*File, error) {
	s := &stream{r: bufio.NewReaderSize(src, 32<<10)}
	m := &meta{at: at, budget: MaxMetadata}
	img := &picture{m: m}
	var err error
	switch mediaType {
	case "image/png":
		err = readPNG(s, img)
	case "image/jpeg":
		err = readJPEG(s, img)
	case "image/gif":
		err = readGIF(s, img)
	case "image/webp":
		err = readWebP(s, img)
	}
	if err != nil {
		if AsRefusal(err) != nil {
			return nil, err
		}
		return nil, unsupported(strings.TrimSuffix(at, ": ")+"file", fmt.Sprintf("The picture could not be read: %v.", err),
			"Attach a whole PNG, JPEG, GIF or WebP file.")
	}
	if err := img.finish(); err != nil {
		return nil, err
	}
	fields := m.fields
	if guardMetadata.Off() {
		fields = nil
	}
	first := img.first
	if first == [2]int{} {
		first = [2]int{img.width, img.height}
	}
	return &File{MediaType: mediaType, Kind: KindImage, Width: img.width, Height: img.height, Frames: max(img.frames, 1),
		FirstWidth: first[0], FirstHeight: first[1], Orientation: m.orientation, Linted: true, Fields: fields}, nil
}

// errTruncated is a picture that ends inside a structure.
var errTruncated = errors.New("it ends early")

// stream reads a picture in one pass.
type stream struct {
	r   *bufio.Reader
	off int64
}

// full reads n bytes. Past 64 KB it reads them in 64 KB pieces and joins
// them once all have come, so a length a structure declares takes no more
// memory than the bytes the file holds, and n bytes the file does hold
// take twice n while they are joined.
func (s *stream) full(n int) ([]byte, error) {
	const size = 64 << 10
	if n < 0 {
		return nil, errTruncated
	}
	if n <= size {
		return s.piece(n)
	}
	var pieces [][]byte
	for left := n; left > 0; left -= size {
		b, err := s.piece(min(left, size))
		if err != nil {
			return nil, err
		}
		pieces = append(pieces, b)
	}
	return bytes.Join(pieces, nil), nil
}

// piece reads n bytes into a slice of their own.
func (s *stream) piece(n int) ([]byte, error) {
	b := make([]byte, n)
	k, err := io.ReadFull(s.r, b)
	s.off += int64(k)
	if err != nil {
		return nil, errTruncated
	}
	return b, nil
}

func (s *stream) skip(n int64) error {
	k, err := s.r.Discard(int(min(n, 1<<30)))
	s.off += int64(k)
	if err != nil {
		return errTruncated
	}
	if n > 1<<30 {
		return s.skip(n - 1<<30)
	}
	return nil
}

func (s *stream) byte1() (byte, error) {
	b, err := s.r.ReadByte()
	if err != nil {
		return 0, errTruncated
	}
	s.off++
	return b, nil
}

// rest reads what is left, at most max bytes, and whether more remained.
func (s *stream) rest(max int) ([]byte, bool, error) {
	b, err := io.ReadAll(io.LimitReader(s.r, int64(max)+1))
	s.off += int64(len(b))
	if err != nil {
		return nil, false, err
	}
	if len(b) > max {
		return b[:max], true, nil
	}
	return b, false, nil
}

// picture is what a reading found: the canvas, the frames, and the
// metadata.
type picture struct {
	m             *meta
	width, height int
	frames        int
	area          int64
	// first is the first frame's declared size, which a thumbnail is made
	// from.
	first [2]int
}

// size records the canvas and checks a frame's area.
func (p *picture) size(w, h int) error {
	p.width, p.height = w, h
	return p.frameArea(w, h, false)
}

// frame counts a frame and checks its area, then the frames' summed area.
func (p *picture) frame(w, h int) error {
	if p.frames == 0 {
		p.first = [2]int{w, h}
	}
	p.frames++
	if p.frames > MaxFrames && !guardBounds.Off() {
		return tooLarge(LimitFrames, p.m.place("frames"), fmt.Sprintf("The picture has more than %d frames.", MaxFrames),
			"Attach a still picture, or fewer frames.")
	}
	return p.frameArea(w, h, true)
}

func (p *picture) frameArea(w, h int, counted bool) error {
	a := int64(w) * int64(h)
	if (w < 0 || h < 0 || a > MaxFramePixels) && !guardBounds.Off() {
		return tooLarge(LimitPixels, p.m.place("size"), fmt.Sprintf("A frame of %d × %d pixels is past %d megapixels.", w, h, MaxFramePixels/1_000_000),
			"Attach a smaller picture.")
	}
	if counted {
		p.area += a
		if p.area > MaxFramesArea && !guardFrameArea.Off() {
			return tooLarge(LimitFramesArea, p.m.place("frames"), fmt.Sprintf("The picture's frames together pass %d megapixels.", MaxFramesArea/1_000_000),
				"Attach fewer or smaller frames.")
		}
	}
	return nil
}

// finish checks a picture that declared no size.
func (p *picture) finish() error {
	if p.width <= 0 || p.height <= 0 {
		return unsupported(p.m.place("size"), "The picture declares no size.", "Attach a whole PNG, JPEG, GIF or WebP file.")
	}
	return nil
}

// meta gathers a picture's metadata within its caps: the fields the lint
// reads, the EXIF orientation, and a budget of MaxMetadata bytes.
type meta struct {
	at          string
	budget      int
	fields      []Field
	orientation int
	// xmpExt holds extended XMP by its GUID until the picture is read.
	xmpExt map[string][]byte
	// icc holds an ICC profile's chunks by their number.
	icc map[int][]byte
}

// place names a field: "metadata: EXIF Artist", or within an archive
// "members[3]: metadata: EXIF Artist".
func (m *meta) place(what string) string { return m.at + "metadata: " + what }

// charge takes n bytes from the budget, refusing past it.
func (m *meta) charge(n int, what string) error {
	m.budget -= n
	if (m.budget < 0 || n < 0) && !guardMetaCaps.Off() {
		return tooLarge(LimitMetadata, m.place(what), fmt.Sprintf("The picture's metadata passes %d MB.", MaxMetadata>>20),
			"Remove the picture's metadata, then upload again.")
	}
	return nil
}

// add adds a field, its value read as UTF-8 (other bytes as Latin-1),
// without NULs, when anything is left.
func (m *meta) add(what string, value []byte) {
	v := strings.TrimSpace(strings.ReplaceAll(toUTF8(value), "\x00", " "))
	if v != "" {
		m.fields = append(m.fields, Field{Field: m.place(what), Value: v})
	}
}

// unknown reads bytes of no known format: a JPEG or PNG start inside them
// is an embedded picture, and their runs of MinRun or more printable
// characters are linted, as strings would show them.
func (m *meta) unknown(what string, b []byte) error {
	if guardContainers.Off() {
		return nil
	}
	if embeddedPicture(b) && !guardEmbedded.Off() {
		return pictureRule(RuleEmbedded, m.place(what), "The picture holds another picture in its "+what+
			", which can show what a crop removed.")
	}
	if runs := printableRuns(b); len(runs) > 0 {
		m.fields = append(m.fields, Field{Field: m.place(what), Value: strings.Join(runs, "\n")})
	}
	return nil
}

// location refuses a picture that records where it was taken.
func (m *meta) location(what string) error {
	if guardLocation.Off() {
		return nil
	}
	return pictureRule(RuleLocation, m.place(what), "The picture's metadata records where it was taken ("+what+").")
}

// embedded refuses a picture that holds another.
func (m *meta) embedded(what string) error {
	if guardEmbedded.Off() {
		return nil
	}
	return pictureRule(RuleEmbedded, m.place(what), "The picture holds another picture ("+what+
		"), which can show what a crop removed.")
}

// inflate inflates a zlib container within MaxContainer and MaxRatio,
// charging what it inflates to the budget.
func (m *meta) inflate(what string, compressed []byte) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, unsupported(m.place(what), "A compressed metadata container could not be read.", "Remove the picture's metadata, then upload again.")
	}
	defer zr.Close()
	limit := min(MaxContainer, max(len(compressed), 1)*MaxRatio)
	if guardMetaCaps.Off() {
		limit = 1 << 30
	}
	out, err := io.ReadAll(io.LimitReader(zr, int64(limit)+1))
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, unsupported(m.place(what), "A compressed metadata container could not be read.", "Remove the picture's metadata, then upload again.")
	}
	if len(out) > limit {
		return nil, tooLarge(LimitMetadata, m.place(what), fmt.Sprintf("A metadata container inflates past %d KB or %d times its size.",
			MaxContainer>>10, MaxRatio), "Remove the picture's metadata, then upload again.")
	}
	if err := m.charge(len(out), what); err != nil {
		return nil, err
	}
	return out, nil
}

// embeddedPicture reports a JPEG or PNG start inside b.
func embeddedPicture(b []byte) bool {
	return bytes.Contains(b, sigJPEG) || bytes.Contains(b, sigPNG)
}

// printableRuns returns b's runs of MinRun or more printable ASCII
// characters or tabs.
func printableRuns(b []byte) []string {
	var out []string
	start := -1
	for i := 0; i <= len(b); i++ {
		if i < len(b) && (b[i] >= 0x20 && b[i] < 0x7F || b[i] == '\t') {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 && i-start >= MinRun {
			out = append(out, string(b[start:i]))
		}
		start = -1
	}
	return out
}

// toUTF8 reads bytes as UTF-8, or as Latin-1 when they are not.
func toUTF8(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	return latin1(string(b))
}

// latin1 reads each byte as its Latin-1 character.
func latin1(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	r := make([]rune, len(s))
	for i := 0; i < len(s); i++ {
		r[i] = rune(s[i])
	}
	return string(r)
}

// utf16Text reads UTF-16 code units in the byte order given.
func utf16Text(b []byte, order binary.ByteOrder) string {
	var sb strings.Builder
	for i := 0; i+1 < len(b); i += 2 {
		u := order.Uint16(b[i:])
		if u == 0 {
			continue
		}
		if u >= 0xD800 && u < 0xDC00 && i+3 < len(b) {
			lo := order.Uint16(b[i+2:])
			if lo >= 0xDC00 && lo < 0xE000 {
				sb.WriteRune(rune(u-0xD800)<<10 | rune(lo-0xDC00) + 0x10000)
				i += 2
				continue
			}
		}
		sb.WriteRune(rune(u))
	}
	return sb.String()
}
