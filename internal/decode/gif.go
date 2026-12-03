package decode

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// readGIF reads a GIF's blocks: the logical screen's size, each frame's
// declared size, and every extension: comments, plain text, XMP and other
// applications' data; then whatever follows the trailer.
func readGIF(s *stream, p *picture) error {
	m := p.m
	hdr, err := s.full(13)
	if err != nil {
		return err
	}
	if err := p.size(int(binary.LittleEndian.Uint16(hdr[6:])), int(binary.LittleEndian.Uint16(hdr[8:]))); err != nil {
		return err
	}
	if hdr[10]&0x80 != 0 {
		if err := s.skip(3 << (int(hdr[10]&7) + 1)); err != nil {
			return err
		}
	}
	for {
		b, err := s.byte1()
		if err != nil {
			return err
		}
		switch b {
		case 0x3B: // trailer
			return trailing(s, m)
		case 0x2C: // an image
			d, err := s.full(9)
			if err != nil {
				return err
			}
			if err := p.frame(int(binary.LittleEndian.Uint16(d[4:])), int(binary.LittleEndian.Uint16(d[6:]))); err != nil {
				return err
			}
			if d[8]&0x80 != 0 {
				if err := s.skip(3 << (int(d[8]&7) + 1)); err != nil {
					return err
				}
			}
			if _, err := s.byte1(); err != nil { // LZW minimum code size
				return err
			}
			if err := skipSubBlocks(s); err != nil {
				return err
			}
		case 0x21: // an extension
			label, err := s.byte1()
			if err != nil {
				return err
			}
			if err := gifExtension(s, m, label); err != nil {
				return err
			}
		default:
			return fmt.Errorf("an unknown block 0x%02X", b)
		}
	}
}

// skipSubBlocks passes over data sub-blocks to their terminator.
func skipSubBlocks(s *stream) error {
	for {
		n, err := s.byte1()
		if err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		if err := s.skip(int64(n)); err != nil {
			return err
		}
	}
}

// subBlocks reads data sub-blocks to their terminator, within the
// metadata budget: their data, and the raw bytes with their lengths, which
// XMP's trick in a GIF needs.
func subBlocks(s *stream, m *meta, what string) (data, raw []byte, err error) {
	for {
		n, err := s.byte1()
		if err != nil {
			return nil, nil, err
		}
		raw = append(raw, n)
		if n == 0 {
			return data, raw, nil
		}
		if err := m.charge(int(n)+1, what); err != nil {
			return nil, nil, err
		}
		b, err := s.full(int(n))
		if err != nil {
			return nil, nil, err
		}
		data = append(data, b...)
		raw = append(raw, b...)
	}
}

// xmpGIF is an application extension holding XMP.
var xmpGIF = []byte("XMP DataXMP")

// gifExtension reads one extension: graphic control's bytes past its
// fields, comments and plain text; an application's identifier decides
// between XMP, the looping extensions (their bytes past the loop count)
// and bytes of no known format.
func gifExtension(s *stream, m *meta, label byte) error {
	switch label {
	case 0xF9:
		// Graphic control's fields take 4 bytes; what follows them is read
		// as bytes of no known format.
		data, _, err := subBlocks(s, m, "GIF graphic control")
		if err != nil || len(data) <= 4 {
			return err
		}
		return m.unknown("GIF graphic control", data[4:])
	case 0xFE:
		data, _, err := subBlocks(s, m, "GIF comment")
		if err != nil {
			return err
		}
		m.add("GIF comment", data)
		return nil
	case 0x01:
		data, _, err := subBlocks(s, m, "GIF plain text")
		if err != nil {
			return err
		}
		if len(data) > 12 {
			m.add("GIF plain text", data[12:])
		}
		return nil
	case 0xFF:
		n, err := s.byte1()
		if err != nil {
			return err
		}
		id, err := s.full(int(n))
		if err != nil {
			return err
		}
		what := "GIF application " + printableID(id)
		data, raw, err := subBlocks(s, m, what)
		if err != nil {
			return err
		}
		switch {
		case bytes.Equal(id, xmpGIF):
			// XMP is written raw, its own bytes read as sub-block lengths,
			// and ends in a "magic trailer" of 258 bytes.
			x := raw
			if i := bytes.Index(x, []byte{0x01, 0xFF, 0xFE}); i >= 0 {
				x = x[:i]
			}
			return m.xmp("GIF XMP", x)
		case bytes.Equal(id, []byte("NETSCAPE2.0")), bytes.Equal(id, []byte("ANIMEXTS1.0")):
			// The loop count's 3 bytes; what follows them is read as bytes.
			if len(data) <= 3 {
				return nil
			}
			return m.unknown(what, data[3:])
		}
		return m.unknown(what, data)
	}
	data, _, err := subBlocks(s, m, "GIF extension")
	if err != nil {
		return err
	}
	return m.unknown(fmt.Sprintf("GIF extension 0x%02X", label), data)
}

// printableID names an application by its identifier's printable bytes.
func printableID(b []byte) string {
	out := make([]byte, 0, len(b))
	for _, c := range b {
		if c >= 0x20 && c < 0x7F {
			out = append(out, c)
		}
	}
	return string(out)
}
