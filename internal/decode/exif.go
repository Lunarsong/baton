package decode

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"regexp"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/unicode"
)

// The EXIF tags read for their meaning rather than as text.
const (
	tagExifIFD      = 0x8769
	tagGPSIFD       = 0x8825
	tagInteropIFD   = 0xA005
	tagSubIFDs      = 0x014A
	tagOrientation  = 0x0112
	tagStripOffsets = 0x0111
	tagJPEGFormat   = 0x0201
	tagJPEGLength   = 0x0202
	tagMakerNote    = 0x927C
	tagUserComment  = 0x9286
	tagXMP          = 0x02BC
	tagIPTC         = 0x83BB
	tagICC          = 0x8773
	tagPhotoshop    = 0x8649
)

// exifNames name the text tags a person is likeliest to meet in a refusal.
var exifNames = map[uint16]string{
	0x010D: "DocumentName", 0x010E: "ImageDescription", 0x010F: "Make", 0x0110: "Model", 0x0131: "Software",
	0x0132: "DateTime", 0x013B: "Artist", 0x013C: "HostComputer", 0x8298: "Copyright", 0x9003: "DateTimeOriginal",
	0x9004: "DateTimeDigitized", 0xA420: "ImageUniqueID", 0xA430: "CameraOwnerName", 0xA431: "BodySerialNumber",
	0xA433: "LensMake", 0xA434: "LensModel", 0xA435: "LensSerialNumber", 0x9C9B: "XPTitle", 0x9C9C: "XPComment",
	0x9C9D: "XPAuthor", 0x9C9E: "XPKeywords", 0x9C9F: "XPSubject", tagUserComment: "UserComment", tagMakerNote: "MakerNote",
}

// exifSizes are the bytes of one value of each TIFF type.
var exifSizes = map[uint16]int{1: 1, 2: 1, 3: 2, 4: 4, 5: 8, 6: 1, 7: 1, 8: 2, 9: 4, 10: 8, 11: 4, 12: 8, 13: 4, 16: 8, 17: 8, 18: 8, 129: 1}

// tiff is a TIFF structure being read: EXIF's, or MPF's.
type tiff struct {
	b       []byte
	order   binary.ByteOrder
	visited map[uint32]bool
	entries int
}

// newTIFF reads a TIFF header: the byte order and the first IFD's offset.
func newTIFF(b []byte) (*tiff, uint32, bool) {
	if len(b) < 8 {
		return nil, 0, false
	}
	t := &tiff{b: b, visited: map[uint32]bool{}}
	switch {
	case bytes.HasPrefix(b, []byte("II*\x00")):
		t.order = binary.LittleEndian
	case bytes.HasPrefix(b, []byte("MM\x00*")):
		t.order = binary.BigEndian
	default:
		return nil, 0, false
	}
	return t, t.order.Uint32(b[4:]), true
}

// entry is one IFD entry and its value's bytes.
type entry struct {
	tag, typ uint16
	count    uint32
	value    []byte
}

// ifd reads the IFD at off: its entries and the next IFD's offset. An IFD
// read before (a loop), outside the bytes, or past 10,000 entries in all
// ends the reading.
func (t *tiff) ifd(off uint32) ([]entry, uint32) {
	if off == 0 || t.visited[off] || int64(off)+2 > int64(len(t.b)) {
		return nil, 0
	}
	t.visited[off] = true
	n := int(t.order.Uint16(t.b[off:]))
	var out []entry
	p := int(off) + 2
	for i := 0; i < n && p+12 <= len(t.b); i, p = i+1, p+12 {
		t.entries++
		if t.entries > 10_000 {
			return out, 0
		}
		e := entry{tag: t.order.Uint16(t.b[p:]), typ: t.order.Uint16(t.b[p+2:]), count: t.order.Uint32(t.b[p+4:])}
		size, ok := exifSizes[e.typ]
		if !ok {
			continue
		}
		total := int64(size) * int64(e.count)
		if total <= 4 {
			e.value = t.b[p+8 : p+8+int(total)]
		} else {
			vo := int64(t.order.Uint32(t.b[p+8:]))
			if vo+total > int64(len(t.b)) {
				continue
			}
			e.value = t.b[vo : vo+total]
		}
		out = append(out, e)
	}
	next := uint32(0)
	if p+4 <= len(t.b) {
		next = t.order.Uint32(t.b[p:])
	}
	return out, next
}

func (t *tiff) long(e entry) uint32 {
	switch {
	case e.typ == 4 && len(e.value) >= 4, e.typ == 13 && len(e.value) >= 4:
		return t.order.Uint32(e.value)
	case e.typ == 3 && len(e.value) >= 2:
		return uint32(t.order.Uint16(e.value))
	}
	return 0
}

// exif reads an EXIF structure: every IFD's text, UserComment, the XP
// tags, a MakerNote and any other bytes as printable runs; the GPS IFD
// refuses the picture as a location, and IFD1's thumbnail as an embedded
// picture; IFD0's orientation is kept.
func (m *meta) exif(what string, b []byte) error {
	t, first, ok := newTIFF(b)
	if !ok {
		return m.unknown(what, b)
	}
	type todo struct {
		off  uint32
		name string
	}
	queue := []todo{{first, "IFD0"}}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		entries, next := t.ifd(cur.off)
		for _, e := range entries {
			switch e.tag {
			case tagExifIFD:
				queue = append(queue, todo{t.long(e), "Exif"})
				continue
			case tagInteropIFD:
				queue = append(queue, todo{t.long(e), "Interop"})
				continue
			case tagSubIFDs:
				for i := 0; i+4 <= len(e.value) && e.typ == 4; i += 4 {
					queue = append(queue, todo{t.order.Uint32(e.value[i:]), "SubIFD"})
				}
				continue
			case tagGPSIFD:
				gps, _ := t.ifd(t.long(e))
				for _, g := range gps {
					if g.tag != 0x0000 { // GPSVersionID alone records no place
						return m.location(what + " GPS")
					}
				}
				continue
			}
			if err := m.exifEntry(t, what, cur.name, e); err != nil {
				return err
			}
		}
		if cur.name == "IFD0" && next != 0 {
			queue = append(queue, todo{next, "IFD1"})
		}
	}
	return nil
}

// exifEntry reads one entry for its text.
func (m *meta) exifEntry(t *tiff, what, ifd string, e entry) error {
	name := exifNames[e.tag]
	if name == "" {
		name = fmt.Sprintf("0x%04X", e.tag)
	}
	place := what + " " + name
	switch {
	case e.tag == tagOrientation && ifd == "IFD0":
		if o := t.long(e); o >= 1 && o <= 8 {
			m.orientation = int(o)
		}
	case ifd == "IFD1" && (e.tag == tagJPEGFormat || e.tag == tagJPEGLength || e.tag == tagStripOffsets) && t.long(e) > 0:
		return m.embedded(what + " thumbnail")
	case e.tag == tagMakerNote:
		return m.unknown(place, e.value)
	case e.tag == tagUserComment:
		m.add(place, userComment(e.value))
	case e.tag >= 0x9C9B && e.tag <= 0x9C9F:
		m.add(place, []byte(utf16Text(e.value, binary.LittleEndian)))
	case e.tag == tagXMP:
		return m.xmp(what+" XMP", e.value)
	case e.tag == tagIPTC:
		return m.iptc(what+" IPTC", e.value)
	case e.tag == tagICC:
		return m.iccProfile(what+" ICC", e.value)
	case e.tag == tagPhotoshop:
		return m.photoshop(e.value)
	case e.typ == 2 || e.typ == 129:
		m.add(place, e.value)
	case (e.typ == 7 || e.typ == 1) && len(e.value) >= MinRun:
		return m.unknown(place, e.value)
	}
	return nil
}

// userComment reads EXIF's UserComment: an 8-byte character code, then
// the text.
func userComment(b []byte) []byte {
	if len(b) < 8 {
		return b
	}
	code, text := b[:8], b[8:]
	if bytes.HasPrefix(code, []byte("UNICODE")) {
		// Its byte order is the EXIF structure's; read either, as one
		// holds NULs where the other holds text.
		le, be := utf16Text(text, binary.LittleEndian), utf16Text(text, binary.BigEndian)
		if bytes.Count([]byte(le), []byte{0}) <= bytes.Count([]byte(be), []byte{0}) && asciiShare(le) >= asciiShare(be) {
			return []byte(le)
		}
		return []byte(be)
	}
	return text
}

func asciiShare(s string) int {
	n := 0
	for _, r := range s {
		if r < 0x80 {
			n++
		}
	}
	return n
}

// mpf reads a Multi-Picture Format index: more than one image refuses the
// picture as holding another.
func (m *meta) mpf(b []byte) error {
	t, first, ok := newTIFF(b)
	if !ok {
		return m.unknown("MPF", b)
	}
	entries, _ := t.ifd(first)
	for _, e := range entries {
		if e.tag == 0xB001 && t.long(e) > 1 {
			return m.embedded("MPF's further images")
		}
	}
	return nil
}

// The XMP properties that record a place, other than GPSVersionID, and
// that hold a picture.
var (
	xmpGPS       = regexp.MustCompile(`[A-Za-z_][\w.-]*:(?i:gps(?:[a-uw-z][a-z]*|v[a-df-z][a-z]*))\b`)
	xmpThumbnail = regexp.MustCompile(`[A-Za-z_][\w.-]*:(?:Thumbnails|PreviewImage)\b|(?:xmpGImg|xapGImg):image\b`)
)

// xmp reads an XMP packet, in UTF-8 or UTF-16: the whole packet is linted
// as text; a property of any namespace whose name starts with GPS or Gps
// refuses the picture as a location, and a thumbnail as an embedded
// picture.
func (m *meta) xmp(what string, b []byte) error {
	b = xmpUTF8(b)
	if xmpGPS.Match(b) {
		return m.location(what + " GPS")
	}
	if xmpThumbnail.Match(b) {
		return m.embedded(what + " thumbnail")
	}
	m.add(what, b)
	return nil
}

// xmpUTF8 reads an XMP packet written in UTF-16, by its byte-order mark
// or its shape, as UTF-8; any other packet is returned as it is.
func xmpUTF8(b []byte) []byte {
	var enc encoding.Encoding
	switch {
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		enc = unicode.UTF16(unicode.LittleEndian, unicode.ExpectBOM)
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		enc = unicode.UTF16(unicode.BigEndian, unicode.ExpectBOM)
	default:
		how, ok := utf16Shape(b[:min(len(b), sniffLen)])
		if !ok {
			return b
		}
		enc = how.enc
	}
	if u, err := enc.NewDecoder().Bytes(b); err == nil {
		return u
	}
	return b
}

// xmpExtended gathers a JPEG's extended XMP by its GUID: 32 bytes of
// GUID, the full length, the offset, then the chunk.
func (m *meta) xmpExtended(b []byte) error {
	if len(b) < 40 {
		return m.unknown("extended XMP", b)
	}
	guid := string(b[:32])
	full := int(binary.BigEndian.Uint32(b[32:]))
	off := int(binary.BigEndian.Uint32(b[36:]))
	chunk := b[40:]
	if full > MaxMetadata || off+len(chunk) > full || off < 0 {
		return tooLarge(LimitMetadata, m.place("extended XMP"), "The picture's extended XMP claims more than the metadata may hold.",
			"Remove the picture's metadata, then upload again.")
	}
	if m.xmpExt == nil {
		m.xmpExt = map[string][]byte{}
	}
	buf, ok := m.xmpExt[guid]
	if !ok {
		if err := m.charge(full, "extended XMP"); err != nil {
			return err
		}
		buf = make([]byte, full)
		m.xmpExt[guid] = buf
	}
	copy(buf[off:], chunk)
	return nil
}

// finishXMP reads each extended XMP packet gathered.
func (m *meta) finishXMP() error {
	for _, b := range m.xmpExt {
		if err := m.xmp("extended XMP", b); err != nil {
			return err
		}
	}
	return nil
}

// iccProfile reads an ICC profile's description and copyright, as text
// or as multilocalised Unicode.
func (m *meta) iccProfile(what string, b []byte) error {
	if len(b) < 132 {
		return nil
	}
	n := int(binary.BigEndian.Uint32(b[128:]))
	for i := 0; i < n && i < 100 && 132+12*(i+1) <= len(b); i++ {
		p := 132 + 12*i
		sig := string(b[p : p+4])
		off, size := int(binary.BigEndian.Uint32(b[p+4:])), int(binary.BigEndian.Uint32(b[p+8:]))
		if sig != "desc" && sig != "cprt" || off < 0 || size < 8 || off+size > len(b) || off+size < off {
			continue
		}
		name := what + " description"
		if sig == "cprt" {
			name = what + " copyright"
		}
		m.add(name, []byte(iccText(b[off:off+size])))
	}
	return nil
}

// iccText reads an ICC text tag: desc (ASCII), mluc (UTF-16 records) or
// text.
func iccText(b []byte) string {
	switch string(b[:4]) {
	case "desc":
		if len(b) < 12 {
			return ""
		}
		n := int(binary.BigEndian.Uint32(b[8:]))
		if n < 0 || 12+n > len(b) {
			n = len(b) - 12
		}
		return toUTF8(b[12 : 12+n])
	case "mluc":
		if len(b) < 16 {
			return ""
		}
		count, rec := int(binary.BigEndian.Uint32(b[8:])), int(binary.BigEndian.Uint32(b[12:]))
		var out []string
		for i := 0; i < count && i < 50 && rec >= 12 && 16+rec*(i+1) <= len(b); i++ {
			r := 16 + rec*i
			l, o := int(binary.BigEndian.Uint32(b[r+4:])), int(binary.BigEndian.Uint32(b[r+8:]))
			if o < 0 || l < 0 || o+l > len(b) || o+l < o {
				continue
			}
			out = append(out, utf16Text(b[o:o+l], binary.BigEndian))
		}
		return joinLines(out)
	case "text":
		return toUTF8(b[8:])
	}
	return ""
}

func joinLines(s []string) string {
	var b bytes.Buffer
	for i, x := range s {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(x)
	}
	return b.String()
}

// photoshop reads Photoshop's image resources: IPTC is read as IPTC, the
// thumbnails refuse the picture as holding another, EXIF, XMP and the ICC
// profile are read as theirs, and any other resource as bytes.
func (m *meta) photoshop(b []byte) error {
	for p := 0; p+12 <= len(b); {
		if !bytes.Equal(b[p:p+4], []byte("8BIM")) {
			return m.unknown("Photoshop resources", b[p:])
		}
		id := binary.BigEndian.Uint16(b[p+4:])
		nameLen := int(b[p+6])
		q := p + 7 + nameLen
		if (nameLen+1)%2 != 0 {
			q++
		}
		if q+4 > len(b) {
			return nil
		}
		size := int(binary.BigEndian.Uint32(b[q:]))
		q += 4
		if size < 0 || q+size > len(b) {
			return nil
		}
		data := b[q : q+size]
		var err error
		switch id {
		case 0x0404:
			err = m.iptc("IPTC", data)
		case 0x0409, 0x040C:
			err = m.embedded("Photoshop thumbnail")
		case 0x0422, 0x0423:
			err = m.exif("Photoshop EXIF", data)
		case 0x0424:
			err = m.xmp("Photoshop XMP", data)
		case 0x040F:
			err = m.iccProfile("Photoshop ICC", data)
		default:
			err = m.unknown(fmt.Sprintf("Photoshop resource 0x%04X", id), data)
		}
		if err != nil {
			return err
		}
		p = q + size
		if size%2 != 0 {
			p++
		}
	}
	return nil
}

// iptc reads IPTC IIM datasets: each record's text, by record and
// dataset number.
func (m *meta) iptc(what string, b []byte) error {
	for p := 0; p+5 <= len(b); {
		if b[p] != 0x1C {
			return m.unknown(what, b[p:])
		}
		rec, ds := b[p+1], b[p+2]
		size := int(binary.BigEndian.Uint16(b[p+3:]))
		p += 5
		if size&0x8000 != 0 {
			k := size & 0x7FFF
			if k > 4 || p+k > len(b) {
				return nil
			}
			size = 0
			for _, c := range b[p : p+k] {
				size = size<<8 | int(c)
			}
			p += k
		}
		if size < 0 || p+size > len(b) {
			return nil
		}
		if rec != 1 || ds != 90 { // 1:90 is the coded character set
			m.add(fmt.Sprintf("%s %d:%d", what, rec, ds), b[p:p+size])
		}
		p += size
	}
	return nil
}
