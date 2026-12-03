package decode

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"testing"
)

// The fixtures are assembled at test time: a small picture encoded by the
// standard library, with metadata containers put in where each format
// keeps them.

// home is a home-directory path, as the lint's home-path rule finds it.
const home = "/home/alice/checkout/build.log"

func smallImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(40 * x), uint8(60 * y), 120, 255})
		}
	}
	return img
}

// pngChunk is one PNG chunk with its CRC.
func pngChunkBytes(typ string, data []byte) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.BigEndian, uint32(len(data)))
	b.WriteString(typ)
	b.Write(data)
	binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(append([]byte(typ), data...)))
	return b.Bytes()
}

// pngWith is a 4 × 3 PNG with chunks put in after IHDR.
func pngWith(t testing.TB, chunks ...[]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, smallImage(4, 3)); err != nil {
		t.Fatal(err)
	}
	enc := b.Bytes()
	out := append([]byte(nil), enc[:33]...) // the signature and IHDR
	for _, c := range chunks {
		out = append(out, c...)
	}
	return append(out, enc[33:]...)
}

func deflate(b []byte) []byte {
	var out bytes.Buffer
	w := zlib.NewWriter(&out)
	w.Write(b)
	w.Close()
	return out.Bytes()
}

// jpegWith is a 4 × 3 JPEG with segments put in after SOI.
func jpegWith(t testing.TB, segments ...[]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, smallImage(4, 3), nil); err != nil {
		t.Fatal(err)
	}
	enc := b.Bytes()
	out := append([]byte(nil), enc[:2]...)
	for _, s := range segments {
		out = append(out, s...)
	}
	return append(out, enc[2:]...)
}

// segment is one JPEG segment with its length.
func segment(marker byte, data []byte) []byte {
	out := []byte{0xFF, marker, 0, 0}
	binary.BigEndian.PutUint16(out[2:], uint16(len(data)+2))
	return append(out, data...)
}

// gifWith is a 4 × 3 GIF with blocks put in before its first image.
func gifWith(t testing.TB, blocks ...[]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	pal := image.NewPaletted(image.Rect(0, 0, 4, 3), color.Palette{color.Black, color.White})
	if err := gif.Encode(&b, pal, nil); err != nil {
		t.Fatal(err)
	}
	enc := b.Bytes()
	at := 13
	if enc[10]&0x80 != 0 {
		at += 3 << (int(enc[10]&7) + 1)
	}
	out := append([]byte(nil), enc[:at]...)
	for _, x := range blocks {
		out = append(out, x...)
	}
	return append(out, enc[at:]...)
}

// subBlocksOf splits data into GIF sub-blocks, with the terminator.
func subBlocksOf(data []byte) []byte {
	var out []byte
	for len(data) > 0 {
		n := min(len(data), 255)
		out = append(out, byte(n))
		out = append(out, data[:n]...)
		data = data[n:]
	}
	return append(out, 0)
}

func gifExt(label byte, data []byte) []byte {
	return append([]byte{0x21, label}, subBlocksOf(data)...)
}

func gifApp(id string, data []byte) []byte {
	return append(append([]byte{0x21, 0xFF, byte(len(id))}, id...), subBlocksOf(data)...)
}

// webpWith is a 6 × 4 lossless WebP in an extended container, with chunks
// after its image.
func webpWith(t testing.TB, chunks ...[]byte) []byte {
	t.Helper()
	return webpVP8X(t, nil, chunks...)
}

// webpVP8X is webpWith with bytes past VP8X's 10.
func webpVP8X(t testing.TB, extra []byte, chunks ...[]byte) []byte {
	t.Helper()
	ll, err := os.ReadFile("testdata/lossless.webp")
	if err != nil {
		t.Fatal(err)
	}
	vp8x := make([]byte, 10)
	vp8x[0] = 0x08 | 0x04 | 0x20
	vp8x[4], vp8x[7] = 5, 3 // 6 × 4, each less one
	body := append([]byte("WEBP"), riffChunk("VP8X", append(vp8x, extra...))...)
	body = append(body, ll[12:]...) // the VP8L chunk
	for _, c := range chunks {
		body = append(body, c...)
	}
	out := []byte("RIFF\x00\x00\x00\x00")
	binary.LittleEndian.PutUint32(out[4:], uint32(len(body)))
	return append(out, body...)
}

func riffChunk(typ string, data []byte) []byte {
	out := append([]byte(typ), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(out[4:], uint32(len(data)))
	out = append(out, data...)
	if len(data)%2 != 0 {
		out = append(out, 0)
	}
	return out
}

// tEntry is one TIFF entry to write.
type tEntry struct {
	tag, typ uint16
	count    uint32
	data     []byte
}

func ascii(tag uint16, s string) tEntry {
	return tEntry{tag: tag, typ: 2, count: uint32(len(s) + 1), data: append([]byte(s), 0)}
}

func short(tag uint16, v uint16) tEntry {
	d := make([]byte, 2)
	binary.LittleEndian.PutUint16(d, v)
	return tEntry{tag: tag, typ: 3, count: 1, data: d}
}

func long(tag uint16, v uint32) tEntry {
	d := make([]byte, 4)
	binary.LittleEndian.PutUint32(d, v)
	return tEntry{tag: tag, typ: 4, count: 1, data: d}
}

func undefined(tag uint16, b []byte) tEntry {
	return tEntry{tag: tag, typ: 7, count: uint32(len(b)), data: b}
}

// exifTIFF writes a little-endian TIFF: IFD0, then the Exif and GPS IFDs
// IFD0 points to when given, and IFD1 as IFD0's next.
func exifTIFF(ifd0, exifIFD, gps, ifd1 []tEntry) []byte {
	type laid struct {
		entries []tEntry
		off     int
	}
	ifds := []*laid{{entries: ifd0}}
	var exifL, gpsL, ifd1L *laid
	if exifIFD != nil {
		exifL = &laid{entries: exifIFD}
		ifds = append(ifds, exifL)
		ifds[0].entries = append(ifds[0].entries, long(tagExifIFD, 0))
	}
	if gps != nil {
		gpsL = &laid{entries: gps}
		ifds = append(ifds, gpsL)
		ifds[0].entries = append(ifds[0].entries, long(tagGPSIFD, 0))
	}
	if ifd1 != nil {
		ifd1L = &laid{entries: ifd1}
		ifds = append(ifds, ifd1L)
	}
	off := 8
	for _, l := range ifds {
		l.off = off
		off += 2 + 12*len(l.entries) + 4
	}
	data := off
	out := make([]byte, off)
	copy(out, "II*\x00")
	binary.LittleEndian.PutUint32(out[4:], 8)
	var tail []byte
	for i, l := range ifds {
		p := l.off
		binary.LittleEndian.PutUint16(out[p:], uint16(len(l.entries)))
		p += 2
		for _, e := range l.entries {
			d := e.data
			switch {
			case e.tag == tagExifIFD && exifL != nil:
				d = binary.LittleEndian.AppendUint32(nil, uint32(exifL.off))
			case e.tag == tagGPSIFD && gpsL != nil:
				d = binary.LittleEndian.AppendUint32(nil, uint32(gpsL.off))
			}
			binary.LittleEndian.PutUint16(out[p:], e.tag)
			binary.LittleEndian.PutUint16(out[p+2:], e.typ)
			binary.LittleEndian.PutUint32(out[p+4:], e.count)
			if len(d) <= 4 {
				copy(out[p+8:], d)
			} else {
				binary.LittleEndian.PutUint32(out[p+8:], uint32(data+len(tail)))
				tail = append(tail, d...)
				if len(tail)%2 != 0 {
					tail = append(tail, 0)
				}
			}
			p += 12
		}
		next := 0
		if i == 0 && ifd1L != nil {
			next = ifd1L.off
		}
		binary.LittleEndian.PutUint32(out[p:], uint32(next))
	}
	return append(out, tail...)
}

// gpsPlace is a GPS IFD holding a latitude.
func gpsPlace() []tEntry {
	return []tEntry{{tag: 0x0000, typ: 1, count: 4, data: []byte{2, 3, 0, 0}}, ascii(0x0001, "N"),
		{tag: 0x0002, typ: 5, count: 3, data: make([]byte, 24)}}
}

// iccWithDesc is an ICC profile holding a description tag.
func iccWithDesc(desc string) []byte {
	tag := append([]byte("desc\x00\x00\x00\x00"), binary.BigEndian.AppendUint32(nil, uint32(len(desc)+1))...)
	tag = append(tag, desc...)
	tag = append(tag, 0)
	prof := make([]byte, 132+12)
	binary.BigEndian.PutUint32(prof[128:], 1)
	copy(prof[132:], "desc")
	binary.BigEndian.PutUint32(prof[136:], uint32(len(prof)))
	binary.BigEndian.PutUint32(prof[140:], uint32(len(tag)))
	prof = append(prof, tag...)
	binary.BigEndian.PutUint32(prof[0:], uint32(len(prof)))
	return prof
}

// iptcCaption is a Photoshop resource block holding an IPTC caption.
func iptcCaption(caption string) []byte {
	iptc := []byte{0x1C, 2, 120, 0, 0}
	binary.BigEndian.PutUint16(iptc[3:], uint16(len(caption)))
	iptc = append(iptc, caption...)
	res := append([]byte("8BIM\x04\x04\x00\x00"), binary.BigEndian.AppendUint32(nil, uint32(len(iptc)))...)
	res = append(res, iptc...)
	if len(iptc)%2 != 0 {
		res = append(res, 0)
	}
	return append([]byte("Photoshop 3.0\x00"), res...)
}

func xmpPacket(body string) []byte {
	return []byte(`<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?><x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF ` +
		`xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description ` + body +
		`/></rdf:RDF></x:xmpmeta><?xpacket end="w"?>`)
}
