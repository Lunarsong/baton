package decode

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"
)

// The JPEG application segments' identifiers.
var (
	jpegExif        = []byte("Exif\x00\x00")
	jpegXMP         = []byte("http://ns.adobe.com/xap/1.0/\x00")
	jpegXMPExt      = []byte("http://ns.adobe.com/xmp/extension/\x00")
	jpegICC         = []byte("ICC_PROFILE\x00")
	jpegMPF         = []byte("MPF\x00")
	jpegJFIF        = []byte("JFIF\x00")
	jpegJFXX        = []byte("JFXX\x00")
	jpegPhotoshop   = []byte("Photoshop 3.0\x00")
	jpegAdobe       = []byte("Adobe")
	errNotJPEGStart = fmt.Errorf("no start of image")
)

// readJPEG reads a JPEG's segments: the frame's size from its SOF, every
// application segment (EXIF, XMP and extended XMP, the ICC profile, MPF,
// JFIF's and JFXX's thumbnails, Photoshop's resources and IPTC) and COM,
// any other segment and what follows a DQT's, DHT's or DRI's tables as
// bytes; the scans are passed over to their markers, and whatever follows
// the end of the image is read too.
func readJPEG(s *stream, p *picture) error {
	m := p.m
	b, err := s.full(2)
	if err != nil {
		return err
	}
	if b[0] != 0xFF || b[1] != 0xD8 {
		return errNotJPEGStart
	}
	marker, err := nextMarker(s)
	if err != nil {
		return err
	}
	sawFrame := false
	for {
		switch {
		case marker == 0xD9: // EOI
			if !sawFrame {
				return fmt.Errorf("the image ends before its frame")
			}
			if err := m.finishJPEG(); err != nil {
				return err
			}
			p.frames = 1
			return trailing(s, m)
		case marker >= 0xD0 && marker <= 0xD7, marker == 0x01, marker == 0xD8:
			marker, err = nextMarker(s)
			if err != nil {
				return err
			}
			continue
		}
		lb, err := s.full(2)
		if err != nil {
			return err
		}
		n := int(binary.BigEndian.Uint16(lb)) - 2
		if n < 0 {
			return fmt.Errorf("a segment claims a length below 2")
		}
		switch {
		case isSOF(marker):
			seg, err := s.full(n)
			if err != nil {
				return err
			}
			if len(seg) < 5 {
				return errTruncated
			}
			if !sawFrame {
				if err := p.size(int(binary.BigEndian.Uint16(seg[3:])), int(binary.BigEndian.Uint16(seg[1:]))); err != nil {
					return err
				}
			}
			sawFrame = true
		case marker == 0xDA: // SOS: the header, then the scan to the next marker
			if err := s.skip(int64(n)); err != nil {
				return err
			}
			marker, err = scanToMarker(s)
			if err != nil {
				return err
			}
			continue
		case marker >= 0xE0 && marker <= 0xEF, marker == 0xFE:
			if err := m.charge(n, "JPEG segment"); err != nil {
				return err
			}
			seg, err := s.full(n)
			if err != nil {
				return err
			}
			if err := m.jpegSegment(marker, seg); err != nil {
				return err
			}
		case marker == 0xDB, marker == 0xC4, marker == 0xDD: // DQT, DHT, DRI
			seg, err := s.full(n)
			if err != nil {
				return err
			}
			if rest := seg[jpegTables(marker, seg):]; len(rest) > 0 {
				what := map[byte]string{0xDB: "JPEG DQT", 0xC4: "JPEG DHT", 0xDD: "JPEG DRI"}[marker]
				if err := m.charge(len(rest), what); err != nil {
					return err
				}
				if err := m.unknown(what, rest); err != nil {
					return err
				}
			}
		default:
			what := fmt.Sprintf("JPEG segment FF%02X", marker)
			if err := m.charge(n, what); err != nil {
				return err
			}
			seg, err := s.full(n)
			if err != nil {
				return err
			}
			if err := m.unknown(what, seg); err != nil {
				return err
			}
		}
		marker, err = nextMarker(s)
		if err != nil {
			return err
		}
	}
}

// jpegTables is how many of a DQT's, DHT's or DRI's bytes its tables
// take: whole tables from the start, each with a valid class and number.
// What follows them belongs to no table.
func jpegTables(marker byte, seg []byte) int {
	if marker == 0xDD {
		return min(len(seg), 2)
	}
	i := 0
	for i < len(seg) && seg[i]>>4 <= 1 && seg[i]&0x0F <= 3 {
		size := 1 + 64 // DQT: precision and number, then 64 values of 1 or 2 bytes
		if marker == 0xDB && seg[i]>>4 == 1 {
			size = 1 + 128
		}
		if marker == 0xC4 { // DHT: class and number, 16 counts, then the values
			if i+17 > len(seg) {
				break
			}
			size = 17
			for _, c := range seg[i+1 : i+17] {
				size += int(c)
			}
		}
		if i+size > len(seg) {
			break
		}
		i += size
	}
	return i
}

// isSOF reports a start-of-frame marker: C0 to CF but DHT, JPG and DAC.
func isSOF(m byte) bool { return m >= 0xC0 && m <= 0xCF && m != 0xC4 && m != 0xC8 && m != 0xCC }

// nextMarker reads the next marker, past fill bytes.
func nextMarker(s *stream) (byte, error) {
	b, err := s.byte1()
	if err != nil {
		return 0, err
	}
	if b != 0xFF {
		return 0, fmt.Errorf("no marker where one belongs")
	}
	for {
		b, err = s.byte1()
		if err != nil {
			return 0, err
		}
		if b != 0xFF {
			return b, nil
		}
	}
}

// scanToMarker passes over entropy-coded data to the next marker that is
// not a stuffed byte or a restart.
func scanToMarker(s *stream) (byte, error) {
	for {
		b, err := s.byte1()
		if err != nil {
			return 0, err
		}
		if b != 0xFF {
			continue
		}
		for b == 0xFF {
			if b, err = s.byte1(); err != nil {
				return 0, err
			}
		}
		if b == 0x00 || (b >= 0xD0 && b <= 0xD7) {
			continue
		}
		return b, nil
	}
}

// jpegSegment reads one application segment or a comment.
func (m *meta) jpegSegment(marker byte, seg []byte) error {
	what := fmt.Sprintf("JPEG APP%d", marker-0xE0)
	switch {
	case marker == 0xFE:
		m.add("JPEG comment", seg)
		return nil
	case marker == 0xE0 && bytes.HasPrefix(seg, jpegJFIF):
		if len(seg) >= 14 && int(seg[12])*int(seg[13]) > 0 {
			return m.embedded("JFIF thumbnail")
		}
		return nil
	case marker == 0xE0 && bytes.HasPrefix(seg, jpegJFXX):
		return m.embedded("JFXX thumbnail")
	case marker == 0xE1 && bytes.HasPrefix(seg, jpegExif):
		return m.exif("EXIF", seg[len(jpegExif):])
	case marker == 0xE1 && bytes.HasPrefix(seg, jpegXMP):
		return m.xmp("XMP", seg[len(jpegXMP):])
	case marker == 0xE1 && bytes.HasPrefix(seg, jpegXMPExt):
		return m.xmpExtended(seg[len(jpegXMPExt):])
	case marker == 0xE2 && bytes.HasPrefix(seg, jpegICC):
		rest := seg[len(jpegICC):]
		if len(rest) < 2 {
			return m.unknown(what, seg)
		}
		if m.icc == nil {
			m.icc = map[int][]byte{}
		}
		m.icc[int(rest[0])] = append([]byte(nil), rest[2:]...)
		return nil
	case marker == 0xE2 && bytes.HasPrefix(seg, jpegMPF):
		return m.mpf(seg[len(jpegMPF):])
	case marker == 0xED && bytes.HasPrefix(seg, jpegPhotoshop):
		return m.photoshop(seg[len(jpegPhotoshop):])
	case marker == 0xEE && bytes.HasPrefix(seg, jpegAdobe) && len(seg) <= 12:
		return nil
	}
	return m.unknown(what, seg)
}

// finishJPEG reads what a JPEG spreads over several segments: its ICC
// profile and its extended XMP.
func (m *meta) finishJPEG() error {
	if len(m.icc) > 0 {
		keys := make([]int, 0, len(m.icc))
		for k := range m.icc {
			keys = append(keys, k)
		}
		sort.Ints(keys)
		var prof []byte
		for _, k := range keys {
			prof = append(prof, m.icc[k]...)
		}
		if err := m.iccProfile("ICC profile", prof); err != nil {
			return err
		}
	}
	return m.finishXMP()
}
