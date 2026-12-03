package decode

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// pngPixels are the chunks that hold pixels or how to draw them, which no
// text lives in: their fields are skipped, not read.
var pngPixels = map[string]bool{
	"IHDR": true, "PLTE": true, "IDAT": true, "IEND": true, "tRNS": true, "gAMA": true, "cHRM": true, "sRGB": true,
	"sBIT": true, "bKGD": true, "hIST": true, "pHYs": true, "tIME": true, "acTL": true, "fcTL": true, "fdAT": true,
	"cICP": true, "mDCV": true, "cLLI": true,
}

// pngFields is the most bytes each pixel chunk's fields take. Bytes past
// them belong to no field and are read as bytes of no known format. IDAT
// and fdAT, the pixels themselves, take any length.
var pngFields = map[string]int64{
	"PLTE": 768, "tRNS": 256, "gAMA": 4, "cHRM": 32, "sRGB": 1, "sBIT": 4, "bKGD": 6, "hIST": 512,
	"pHYs": 9, "tIME": 7, "acTL": 8, "fcTL": 26, "cICP": 4, "mDCV": 24, "cLLI": 8,
}

// pngRest passes over the rest of a pixel chunk's fields, read bytes of
// its n already taken, and reads any bytes past them as bytes of no known
// format.
func pngRest(s *stream, m *meta, typ string, n, read int64) error {
	size, ok := pngFields[typ]
	if !ok || n <= size {
		return s.skip(n - read)
	}
	if err := s.skip(size - read); err != nil {
		return err
	}
	what := "PNG " + typ
	if err := m.charge(int(n-size), what); err != nil {
		return err
	}
	b, err := s.full(int(n - size))
	if err != nil {
		return err
	}
	return m.unknown(what, b)
}

// readPNG reads a PNG's chunks: IHDR's size, acTL's and fcTL's frames, and
// every metadata chunk (tEXt, zTXt, iTXt with XMP, eXIf, iCCP's name and
// profile), any other chunk and the bytes past a pixel chunk's fields as
// bytes; then whatever IEND holds or follows it.
func readPNG(s *stream, p *picture) error {
	if _, err := s.full(8); err != nil {
		return err
	}
	m := p.m
	sawIHDR, animated := false, false
	for {
		hdr, err := s.full(8)
		if err != nil {
			return err
		}
		n := int64(binary.BigEndian.Uint32(hdr[:4]))
		typ := string(hdr[4:8])
		if n > 1<<31-1 {
			return fmt.Errorf("a chunk claims %d bytes", n)
		}
		if !sawIHDR && typ != "IHDR" {
			return fmt.Errorf("the first chunk is %q, not IHDR", typ)
		}
		switch {
		case typ == "IHDR":
			if n != 13 {
				return fmt.Errorf("IHDR claims %d bytes, where it holds 13", n)
			}
			b, err := s.full(13)
			if err != nil {
				return err
			}
			sawIHDR = true
			if err := p.size(int(binary.BigEndian.Uint32(b[0:])), int(binary.BigEndian.Uint32(b[4:]))); err != nil {
				return err
			}
		case typ == "acTL":
			b, err := s.full(int(min(n, 8)))
			if err != nil {
				return err
			}
			if err := pngRest(s, m, typ, n, int64(len(b))); err != nil {
				return err
			}
			if len(b) == 8 {
				animated = true
				if frames := binary.BigEndian.Uint32(b); frames > MaxFrames {
					return tooLarge(LimitFrames, m.place("acTL"), fmt.Sprintf("The picture declares %d frames, past %d.", frames, MaxFrames),
						"Attach a still picture, or fewer frames.")
				}
			}
		case typ == "fcTL":
			b, err := s.full(int(min(n, 12)))
			if err != nil {
				return err
			}
			if err := pngRest(s, m, typ, n, int64(len(b))); err != nil {
				return err
			}
			// A frame of an animation; an fcTL without acTL is no frame.
			if len(b) == 12 && animated {
				if err := p.frame(int(binary.BigEndian.Uint32(b[4:])), int(binary.BigEndian.Uint32(b[8:]))); err != nil {
					return err
				}
			}
		case typ == "IEND" && n > 0:
			// IEND holds nothing, so any byte in it, a NUL too, is data
			// after the picture's end.
			if !guardEmbedded.Off() {
				return pictureRule(RuleEmbedded, m.place("PNG IEND"),
					"The picture holds data in its end chunk, which can hold what a crop removed or another picture.")
			}
			if err := m.charge(int(n), "PNG IEND"); err != nil {
				return err
			}
			b, err := s.full(int(n))
			if err != nil {
				return err
			}
			if err := m.unknown("PNG IEND", b); err != nil {
				return err
			}
		case pngPixels[typ]:
			if err := pngRest(s, m, typ, n, 0); err != nil {
				return err
			}
		default:
			if err := m.charge(int(n), typ); err != nil {
				return err
			}
			b, err := s.full(int(n))
			if err != nil {
				return err
			}
			if err := pngChunk(m, typ, b); err != nil {
				return err
			}
		}
		if err := s.skip(4); err != nil { // the CRC
			return err
		}
		if typ == "IEND" {
			break
		}
	}
	if !animated {
		p.frames = 1
	}
	// The first frame a thumbnail is made from is the image IHDR declares,
	// which png.Decode decodes whatever the first fcTL says.
	p.first = [2]int{p.width, p.height}
	return trailing(s, m)
}

// trailing reads whatever follows a picture's end. NULs pass; any other
// byte is refused as an embedded image, since a picture's tail can hold
// the rest of an image a crop cut short, or another picture or a video
// that no reader of the picture sees.
func trailing(s *stream, m *meta) error {
	b, more, err := s.rest(m.budget)
	if err != nil {
		return err
	}
	data := len(bytes.Trim(b, "\x00")) > 0
	if !data && !more {
		return nil
	}
	if data && !guardEmbedded.Off() {
		return pictureRule(RuleEmbedded, m.place("data after the picture"),
			"The picture holds data after its end, which can hold what a crop removed or another picture.")
	}
	if more {
		return m.charge(m.budget+1, "data after the picture")
	}
	if err := m.charge(len(b), "data after the picture"); err != nil {
		return err
	}
	return m.unknown("data after the picture", b)
}

// pngChunk reads one metadata chunk.
func pngChunk(m *meta, typ string, b []byte) error {
	switch typ {
	case "tEXt":
		k, v, _ := bytes.Cut(b, []byte{0})
		return pngText(m, "PNG tEXt", latin1(string(k)), v, true)
	case "zTXt":
		k, rest, ok := bytes.Cut(b, []byte{0})
		if !ok || len(rest) < 1 {
			return m.unknown("PNG zTXt", b)
		}
		v, err := m.inflate("PNG zTXt "+latin1(string(k)), rest[1:])
		if err != nil {
			return err
		}
		return pngText(m, "PNG zTXt", latin1(string(k)), v, true)
	case "iTXt":
		return pngITXt(m, b)
	case "eXIf", "exIf": // exIf is a spelling some writers use
		return m.exif("PNG "+typ, b)
	case "iCCP":
		name, rest, ok := bytes.Cut(b, []byte{0})
		m.add("PNG iCCP name", []byte(latin1(string(name))))
		if !ok || len(rest) < 1 {
			return nil
		}
		prof, err := m.inflate("PNG iCCP", rest[1:])
		if err != nil {
			return err
		}
		return m.iccProfile("PNG iCCP", prof)
	}
	return m.unknown("PNG "+typ, b)
}

// pngITXt reads an iTXt chunk: keyword, compression flag and method,
// language, translated keyword and text, XMP by its keyword.
func pngITXt(m *meta, b []byte) error {
	k, rest, ok := bytes.Cut(b, []byte{0})
	if !ok || len(rest) < 2 {
		return m.unknown("PNG iTXt", b)
	}
	compressed := rest[0] == 1
	rest = rest[2:]
	lang, rest, _ := bytes.Cut(rest, []byte{0})
	tk, text, _ := bytes.Cut(rest, []byte{0})
	key := latin1(string(k))
	what := "PNG iTXt " + key
	if compressed {
		v, err := m.inflate(what, text)
		if err != nil {
			return err
		}
		text = v
	}
	m.add(what+" language", lang)
	m.add(what+" keyword", tk)
	return pngText(m, "PNG iTXt", key, text, false)
}

// pngText reads a text chunk's value under its keyword: XMP, ImageMagick's
// raw profiles, or text, in Latin-1 for tEXt and zTXt.
func pngText(m *meta, chunk, key string, v []byte, latin bool) error {
	what := chunk + " " + key
	if key == "XML:com.adobe.xmp" {
		return m.xmp("PNG XMP", v)
	}
	if ok, err := rawProfile(m, what, key, v); ok {
		return err
	}
	if latin {
		v = []byte(latin1(string(v)))
	}
	m.add(what, v)
	return nil
}

// rawProfile reads ImageMagick's "Raw profile type NAME" text, which it
// writes when it converts a picture to PNG: a line break, NAME, the
// profile's length, then the profile in hex. An exif or APP1 profile is
// read as EXIF or XMP, an xmp one as XMP, and any other as bytes of no
// known format. ok is false for a text that is no such profile.
func rawProfile(m *meta, what, key string, v []byte) (ok bool, err error) {
	kind, found := strings.CutPrefix(key, "Raw profile type ")
	if !found {
		return false, nil
	}
	parts := bytes.SplitN(bytes.TrimLeft(v, "\r\n"), []byte("\n"), 3)
	if len(parts) < 3 {
		return false, nil
	}
	h := bytes.Join(bytes.Fields(parts[2]), nil)
	data := make([]byte, hex.DecodedLen(len(h)))
	if _, err := hex.Decode(data, h); err != nil {
		return false, nil
	}
	if n, err := strconv.Atoi(string(bytes.TrimSpace(parts[1]))); err == nil && n >= 0 && n < len(data) {
		data = data[:n]
	}
	switch strings.ToLower(kind) {
	case "exif", "app1":
		if x, ok := bytes.CutPrefix(data, []byte("Exif\x00\x00")); ok {
			return true, m.exif(what, x)
		}
		if x, ok := bytes.CutPrefix(data, []byte("http://ns.adobe.com/xap/1.0/\x00")); ok {
			return true, m.xmp(what, x)
		}
		if strings.EqualFold(kind, "exif") {
			return true, m.exif(what, data)
		}
	case "xmp":
		return true, m.xmp(what, data)
	}
	return true, m.unknown(what, data)
}
