package decode

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// readWebP reads a WebP's RIFF chunks: VP8X's canvas or VP8's or VP8L's
// size, each ANMF frame's size, and its EXIF, XMP and ICC profile; any
// other chunk, and the bytes past VP8X's and ANIM's fields, are read as
// bytes; then whatever follows the RIFF.
func readWebP(s *stream, p *picture) error {
	m := p.m
	hdr, err := s.full(12)
	if err != nil {
		return err
	}
	riff := int64(binary.LittleEndian.Uint32(hdr[4:]))
	end := 8 + riff
	sized, animated := false, false
	for s.off < end {
		ch, err := s.full(8)
		if err != nil {
			return err
		}
		typ := string(ch[:4])
		n := int64(binary.LittleEndian.Uint32(ch[4:]))
		pad := n & 1
		switch typ {
		case "VP8X":
			b, err := s.full(int(min(n, 10)))
			if err != nil {
				return err
			}
			if len(b) < 10 {
				return errTruncated
			}
			if err := webpRest(s, m, typ, n-10, pad); err != nil {
				return err
			}
			animated = b[0]&0x02 != 0
			if err := p.size(int(le24(b[4:]))+1, int(le24(b[7:]))+1); err != nil {
				return err
			}
			sized = true
		case "VP8 ":
			b, err := s.full(int(min(n, 10)))
			if err != nil {
				return err
			}
			if err := s.skip(n - int64(len(b)) + pad); err != nil {
				return err
			}
			if !sized && len(b) == 10 && b[3] == 0x9D && b[4] == 0x01 && b[5] == 0x2A {
				if err := p.size(int(binary.LittleEndian.Uint16(b[6:])&0x3FFF), int(binary.LittleEndian.Uint16(b[8:])&0x3FFF)); err != nil {
					return err
				}
				sized = true
			}
		case "VP8L":
			b, err := s.full(int(min(n, 5)))
			if err != nil {
				return err
			}
			if err := s.skip(n - int64(len(b)) + pad); err != nil {
				return err
			}
			if !sized && len(b) == 5 && b[0] == 0x2F {
				v := binary.LittleEndian.Uint32(b[1:])
				if err := p.size(int(v&0x3FFF)+1, int(v>>14&0x3FFF)+1); err != nil {
					return err
				}
				sized = true
			}
		case "ANMF":
			b, err := s.full(int(min(n, 16)))
			if err != nil {
				return err
			}
			if err := s.skip(n - int64(len(b)) + pad); err != nil {
				return err
			}
			if len(b) == 16 {
				if err := p.frame(int(le24(b[6:]))+1, int(le24(b[9:]))+1); err != nil {
					return err
				}
			}
		case "ALPH":
			if err := s.skip(n + pad); err != nil {
				return err
			}
		case "ANIM": // the background colour and loop count, 6 bytes
			if err := s.skip(min(n, 6)); err != nil {
				return err
			}
			if err := webpRest(s, m, typ, n-min(n, 6), pad); err != nil {
				return err
			}
		default:
			if n > int64(MaxMetadata) {
				return m.charge(MaxMetadata+1, "WebP "+typ)
			}
			if err := m.charge(int(n), "WebP "+typ); err != nil {
				return err
			}
			b, err := s.full(int(n))
			if err != nil {
				return err
			}
			if err := s.skip(pad); err != nil {
				return err
			}
			if err := webpChunk(m, typ, b); err != nil {
				return err
			}
		}
	}
	if s.off != end {
		return fmt.Errorf("a chunk runs past the RIFF's end")
	}
	if !animated {
		p.frames = 1
	}
	return trailing(s, m)
}

func le24(b []byte) uint32 { return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 }

// webpRest reads the extra bytes a chunk holds past its fields as bytes of
// no known format, then passes over its pad byte.
func webpRest(s *stream, m *meta, typ string, extra, pad int64) error {
	if extra > 0 {
		what := "WebP " + typ
		if extra > int64(MaxMetadata) {
			return m.charge(MaxMetadata+1, what)
		}
		if err := m.charge(int(extra), what); err != nil {
			return err
		}
		b, err := s.full(int(extra))
		if err != nil {
			return err
		}
		if err := m.unknown(what, b); err != nil {
			return err
		}
	}
	return s.skip(pad)
}

// webpChunk reads one metadata chunk.
func webpChunk(m *meta, typ string, b []byte) error {
	switch typ {
	case "EXIF":
		return m.exif("WebP EXIF", bytes.TrimPrefix(b, jpegExif))
	case "XMP ":
		return m.xmp("WebP XMP", b)
	case "ICCP":
		return m.iccProfile("WebP ICCP", b)
	}
	return m.unknown("WebP "+typ, b)
}
