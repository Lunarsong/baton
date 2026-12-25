package thumb

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"io"
	"math"
	"math/rand/v2"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"testing"
	"time"

	xdraw "golang.org/x/image/draw"

	"baton/internal/testenv"
)

func sect(b []byte) *io.SectionReader {
	return io.NewSectionReader(bytes.NewReader(b), 0, int64(len(b)))
}

// The pictures below are black and small as files, however large they are
// decoded.

// blankPNG is a PNG of zeros, with these chunks before its pixels.
func blankPNG(w, h int, depth, ct byte, interlaced bool, chunks ...[]byte) []byte {
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr, uint32(w))
	binary.BigEndian.PutUint32(ihdr[4:], uint32(h))
	ihdr[8], ihdr[9] = depth, ct
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	rows := func(w, h int) {
		if w == 0 {
			return
		}
		row := make([]byte, (w*pngChannels[ct]*int(depth)+7)/8+1)
		for range h {
			zw.Write(row)
		}
	}
	if interlaced {
		ihdr[12] = 1
		for _, p := range [][4]int{{8, 8, 0, 0}, {8, 8, 4, 0}, {4, 8, 0, 4}, {4, 4, 2, 0}, {2, 4, 0, 2}, {2, 2, 1, 0}, {1, 2, 0, 1}} {
			rows((w-p[2]+p[0]-1)/p[0], (h-p[3]+p[1]-1)/p[1])
		}
	} else {
		rows(w, h)
	}
	zw.Close()
	b := append([]byte("\x89PNG\r\n\x1a\n"), chunk("IHDR", ihdr)...)
	for _, c := range chunks {
		b = append(b, c...)
	}
	return append(append(b, chunk("IDAT", z.Bytes())...), chunk("IEND", nil)...)
}

// adobe is an Adobe marker: 0 says RGB or CMYK, 2 YCCK.
func adobe(transform byte) []byte {
	return []byte{0xff, 0xee, 0, 14, 'A', 'd', 'o', 'b', 'e', 0, 100, 0, 0, 0, 0, transform}
}

// blankJPEG is a JPEG of this frame (0xc0 baseline, 0xc2 progressive),
// each component given as its id and its sampling, in a scan of its own,
// with these bytes before the frame.
func blankJPEG(w, h int, sof byte, before []byte, comps ...[2]byte) []byte {
	b := append([]byte{0xff, 0xd8}, before...)
	b = append(b, 0xff, sof, 0, byte(8+3*len(comps)), 8, byte(h>>8), byte(h), byte(w>>8), byte(w), byte(len(comps)))
	hm, vm := 1, 1
	for _, c := range comps {
		b = append(b, c[0], c[1], 0)
		hm, vm = max(hm, int(c[1]>>4)), max(vm, int(c[1]&15))
	}
	for _, class := range []byte{0x00, 0x10} { // one code, a bit of 0: no difference, and the block's end
		b = append(append(b, 0xff, 0xc4, 0, 20, class, 1), make([]byte, 16)...)
	}
	last := byte(63)
	if sof == 0xc2 {
		last = 0
	}
	blocks := ((w + 8*hm - 1) / (8 * hm)) * ((h + 8*vm - 1) / (8 * vm))
	for _, c := range comps {
		b = append(b, 0xff, 0xda, 0, 8, 1, c[0], 0, 0, last, 0)
		b = append(b, make([]byte, blocks*int(c[1]>>4)*int(c[1]&15)/4+16)...)
	}
	return append(b, 0xff, 0xd9)
}

// bitWriter writes a lossless WebP's bits, the lowest first.
type bitWriter struct {
	b []byte
	n uint
}

func (w *bitWriter) put(v uint32, n uint) {
	for ; n > 0; n-- {
		if w.n%8 == 0 {
			w.b = append(w.b, 0)
		}
		w.b[len(w.b)-1] |= byte(v&1) << (w.n % 8)
		v >>= 1
		w.n++
	}
}

// code puts a symbol of a flat tree of so many bits.
func (w *bitWriter) code(sym uint32, bits uint) {
	for i := int(bits) - 1; i >= 0; i-- {
		w.put(sym>>i&1, 1)
	}
}

// one puts trees of the one symbol 0, whose code takes no bits.
func (w *bitWriter) one(trees int) {
	for range trees {
		w.put(1, 4) // simple, one symbol, of a bit, 0
	}
}

// flat puts a tree of 1<<bits symbols, each of a code of so many bits.
func (w *bitWriter) flat(bits uint) {
	order := []uint{17, 18, 0, 1, 2, 3, 4, 5, 16, 6, 7, 8, 9, 10, 11}
	n := 0
	for order[n] != bits {
		n++
	}
	w.put(0, 1)
	w.put(uint32(n+1-4), 4)
	w.put(0, uint(3*n))
	w.put(1, 3) // the one length there is takes no bits
	w.put(1, 1)
	w.put(5, 3)
	w.put(1<<bits-2, 12)
}

// losslessBits is a lossless WebP's data. With more than one code group
// each has its trees as large as they go; of 16 colours, its pixels are
// held two in one.
func losslessBits(w, h, groups int, indexed bool) []byte {
	b := &bitWriter{}
	b.put(0x2f, 8)
	b.put(uint32(w-1), 14)
	b.put(uint32(h-1), 14)
	b.put(0, 4)
	if indexed {
		b.put(1, 1)
		b.put(3, 2)
		b.put(15, 8)
		b.put(0, 1)
		b.one(5)
		w = (w + 1) / 2
	}
	b.put(0, 1)
	if groups == 1 {
		b.put(0, 2)
		b.one(5)
		return append(b.b, make([]byte, 16)...)
	}
	b.put(1, 1)
	b.put(11, 4)
	b.put(1, 1)
	b.put(0, 3)
	b.put(0, 1)
	b.flat(8)
	b.flat(8)
	b.one(3)
	groups = min(groups, ((w+3)/4)*((h+3)/4))
	for i := range ((w + 3) / 4) * ((h + 3) / 4) {
		if i >= groups {
			i = 0
		}
		b.code(uint32(i&255), 8)
		b.code(uint32(i>>8), 8)
	}
	for range groups {
		b.flat(11)
		b.flat(8)
		b.flat(8)
		b.flat(8)
		b.flat(5)
	}
	b.put(0, 35) // a pixel
	for left := w*h - 1; left > 0; {
		if left <= 3072 {
			b.put(0, 35)
			left--
			continue
		}
		n := min(left, 4096)
		b.code(279, 11) // the last pixel, n times over
		b.put(uint32(n-3073), 10)
		b.code(1, 5)
		left -= n
	}
	return append(b.b, make([]byte, 16)...)
}

func riffChunk(id string, data []byte) []byte {
	b := binary.LittleEndian.AppendUint32([]byte(id), uint32(len(data)))
	b = append(b, data...)
	return append(b, make([]byte, len(data)&1)...)
}

func webpFile(chunks ...[]byte) []byte {
	all := bytes.Join(chunks, nil)
	return append(append(binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(4+len(all))), "WEBP"...), all...)
}

func vp8x(w, h int, flags byte) []byte {
	return riffChunk("VP8X", []byte{flags, 0, 0, 0, byte(w - 1), byte((w - 1) >> 8), byte((w - 1) >> 16), byte(h - 1), byte((h - 1) >> 8), byte((h - 1) >> 16)})
}

// lossyFrame is a lossy WebP's frame of zeros.
func lossyFrame(w, h int) []byte {
	const first = 1<<19 - 1
	b := []byte{1<<4 | first&7<<5, first >> 3 & 255, first >> 11, 0x9d, 1, 0x2a, byte(w), byte(w >> 8), byte(h), byte(h >> 8)}
	return append(b, make([]byte, first+(w+15)/16*((h+15)/16)*40)...)
}

func blankGIF(t testing.TB, w, h, frames int) []byte {
	g := &gif.GIF{}
	for i := range frames {
		r := image.Rect(0, 0, w, h)
		if i > 0 {
			r = image.Rect(0, 0, 8, 8)
		}
		g.Image, g.Delay = append(g.Image, image.NewPaletted(r, color.Palette{color.Black, color.White})), append(g.Delay, 1)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	out := b.Bytes()
	i := bytes.Index(out, []byte{0x2c, 0, 0, 0, 0, byte(w), byte(w >> 8), byte(h), byte(h >> 8)})
	out[i+9] |= 0x40 // interlaced
	return out
}

func noisePNG(t testing.TB, w, h int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	rand.NewChaCha8([32]byte{}).Read(img.Pix)
	return encodePNG(t, img)
}

type harm struct {
	name, mt string
	b        func() []byte
	huffman  int64 // what a lossless WebP's code groups take besides, which its trees let go at once
}

// harmful are pictures of each kind, made to take the most their headers
// allow.
func harmful(t testing.TB, w, h int) []harm {
	const y, cb, cr, k = 1, 2, 3, 4
	alph := func(groups int) []byte {
		return riffChunk("ALPH", append([]byte{1}, losslessBits(w, h, groups, true)[5:]...))
	}
	trees := int64(vp8lGroups * 26 << 10)
	return []harm{
		{"PNG, grey with a transparent colour", "image/png", func() []byte { return blankPNG(w, h, 8, 0, false, chunk("tRNS", []byte{0, 0})) }, 0},
		{"PNG, RGBA at 16 bits, after 20 MB of text", "image/png", func() []byte { return blankPNG(w, h, 16, 6, false, chunk("tEXt", make([]byte, 20<<20))) }, 0},
		{"PNG, grey at 16 bits with a transparent colour, interlaced", "image/png", func() []byte { return blankPNG(w, h, 16, 0, true, chunk("tRNS", []byte{0, 0})) }, 0},
		{"PNG, RGBA interlaced", "image/png", func() []byte { return blankPNG(w, h, 8, 6, true) }, 0},
		{"JPEG 4:2:0", "image/jpeg", func() []byte {
			return blankJPEG(w, h, 0xc0, nil, [2]byte{y, 0x22}, [2]byte{cb, 0x11}, [2]byte{cr, 0x11})
		}, 0},
		{"JPEG 4:4:4", "image/jpeg", func() []byte {
			return blankJPEG(w, h, 0xc0, nil, [2]byte{y, 0x11}, [2]byte{cb, 0x11}, [2]byte{cr, 0x11})
		}, 0},
		{"JPEG, each component of another sampling", "image/jpeg", func() []byte {
			return blankJPEG(w, h, 0xc0, nil, [2]byte{y, 0x11}, [2]byte{cb, 0x22}, [2]byte{cr, 0x42})
		}, 0},
		{"JPEG, a quarter of its colours' rows, held at full size", "image/jpeg", func() []byte {
			return blankJPEG(w, h, 0xc0, nil, [2]byte{y, 0x24}, [2]byte{cb, 0x21}, [2]byte{cr, 0x21})
		}, 0},
		{"JPEG, progressive 4:2:0 after a restart marker", "image/jpeg", func() []byte {
			return blankJPEG(w, h, 0xc2, []byte{0xff, 0xd0}, [2]byte{y, 0x22}, [2]byte{cb, 0x11}, [2]byte{cr, 0x11})
		}, 0},
		{"JPEG, progressive 4:4:4", "image/jpeg", func() []byte {
			return blankJPEG(w, h, 0xc2, nil, [2]byte{y, 0x11}, [2]byte{cb, 0x11}, [2]byte{cr, 0x11})
		}, 0},
		{"JPEG, RGB by its ids", "image/jpeg", func() []byte {
			return blankJPEG(w, h, 0xc0, nil, [2]byte{'R', 0x22}, [2]byte{'G', 0x11}, [2]byte{'B', 0x11})
		}, 0},
		{"JPEG, RGB by Adobe's marker, JFIF before it", "image/jpeg", func() []byte {
			return blankJPEG(w, h, 0xc0, append([]byte{0xff, 0xe0, 0, 7, 'J', 'F', 'I', 'F', 0, 0xff, 0xe0, 0, 7, 0, 0, 0, 0, 0}, adobe(0)...), [2]byte{y, 0x11}, [2]byte{cb, 0x11}, [2]byte{cr, 0x11})
		}, 0},
		{"JPEG, CMYK", "image/jpeg", func() []byte {
			return blankJPEG(w, h, 0xc0, adobe(0), [2]byte{y, 0x11}, [2]byte{cb, 0x11}, [2]byte{cr, 0x11}, [2]byte{k, 0x11})
		}, 0},
		{"JPEG, YCCK progressive", "image/jpeg", func() []byte {
			return blankJPEG(w, h, 0xc2, adobe(2), [2]byte{y, 0x22}, [2]byte{cb, 0x11}, [2]byte{cr, 0x11}, [2]byte{k, 0x22})
		}, 0},
		{"JPEG, grey, progressive", "image/jpeg", func() []byte { return blankJPEG(w, h, 0xc2, nil, [2]byte{y, 0x11}) }, 0},
		{"PNG of noise, whose thumbnails do not compress", "image/png", func() []byte { return noisePNG(t, w, h) }, 0},
		{"GIF, interlaced", "image/gif", func() []byte { return blankGIF(t, w, h, 1) }, 0},
		{"GIF of 20 frames", "image/gif", func() []byte { return blankGIF(t, w, h, 20) }, 0},
		{"WebP, lossy", "image/webp", func() []byte { return webpFile(riffChunk("VP8 ", lossyFrame(w, h))) }, 0},
		{"WebP, lossy with its alpha as it is", "image/webp", func() []byte {
			return webpFile(vp8x(w, h, 1<<4), riffChunk("ALPH", make([]byte, 1+w*h)), riffChunk("VP8 ", lossyFrame(w, h)))
		}, 0},
		{"WebP, lossy with a lossless alpha of 2,600 code groups", "image/webp", func() []byte { return webpFile(vp8x(w, h, 1<<4), alph(2600), riffChunk("VP8 ", lossyFrame(w, h))) }, trees},
		{"WebP, lossless", "image/webp", func() []byte { return webpFile(riffChunk("VP8L", losslessBits(w, h, 1, false))) }, 0},
		{"WebP, lossless of 16 colours", "image/webp", func() []byte { return webpFile(vp8x(w, h, 0), riffChunk("VP8L", losslessBits(w, h, 1, true))) }, 0},
		{"WebP, lossless of 2,600 code groups", "image/webp", func() []byte { return webpFile(riffChunk("VP8L", losslessBits(w, h, 2600, false))) }, trees},
		{"WebP, lossless of 16 colours and 2,600 code groups", "image/webp", func() []byte { return webpFile(vp8x(w, h, 0), riffChunk("VP8L", losslessBits(w, h, 2600, true))) }, trees},
	}
}

func allocated(f func()) int64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return int64(after.TotalAlloc - before.TotalAlloc)
}

// TestPreviewCounts (guard thumb_decode_bytes): what a preview allocates in
// all, and so the most it can hold, is within what its headers were counted
// at, for each kind of picture the decoders read and each made to take the
// most; and the count is no wild guess, so a picture is not refused for it.
func TestPreviewCounts(t *testing.T) {
	p := newPool(1<<40, 1, time.Hour, planPicture)
	for _, size := range []image.Point{{2400, 1800}, {331, 77}} {
		for _, c := range harmful(t, size.X, size.Y) {
			b := c.b()
			pl, err := planPicture(sect(b), c.mt)
			if err != nil {
				t.Errorf("%s: %v", c.name, err)
				continue
			}
			// The decode alone, which the thumbnails' share would hide a
			// part of.
			counted := pl.bytes - drawBytes(size)
			if n := allocated(func() { _, err = pl.decode(sect(b)) }); err != nil || n > counted+c.huffman+1<<20 || size.X > 1000 && n < counted*2/5 {
				t.Errorf("%s, %v: its decode allocated %.1f MB, %.1f counted: %v", c.name, size, mb(n), mb(counted), err)
			}
			src := Source{MediaType: c.mt, Width: size.X, Height: size.Y, Orientation: 6}
			n := allocated(func() {
				var th *Thumbs
				if th, err = p.Make(context.Background(), sect(b), src); err == nil && th.SmallSize == (image.Point{}) {
					err = errors.New("no small thumbnail")
				}
			})
			if err != nil {
				t.Errorf("%s, %v: %v", c.name, size, err)
			}
			if n > pl.bytes+c.huffman {
				t.Errorf("%s, %v: %.1f MB allocated, %.1f counted", c.name, size, mb(n), mb(pl.bytes))
			}
			if size.X > 1000 && n < pl.bytes*2/5 {
				t.Errorf("%s, %v: %.1f MB allocated, %.1f counted: far too many", c.name, size, mb(n), mb(pl.bytes))
			}
			t.Logf("%-62s %9v %6.1f MB allocated %6.1f counted, a file of %d KB", c.name, size, mb(n), mb(pl.bytes), len(b)>>10)
		}
	}
}

func mb(n int64) float64 { return float64(n) / (1 << 20) }

// TestDecodeWithinBudget (guard thumb_decode_bytes): a picture that takes
// more than the whole budget, or whose header lies, answers no preview
// before anything is allocated for it, whatever size the upload reported.
func TestDecodeWithinBudget(t *testing.T) {
	frame := make([]byte, 26)
	binary.BigEndian.PutUint32(frame[4:], 1)
	binary.BigEndian.PutUint32(frame[8:], 1)
	jpegOf := func(sof byte, before []byte) []byte {
		return blankJPEG(7000, 7000, sof, before, [2]byte{1, 0x11}, [2]byte{2, 0x11}, [2]byte{3, 0x11})[:1<<10]
	}
	// A stuffed byte whose length would lead to a small grey frame's header.
	hidden := append([]byte{0xff, 0, 0xff, 0xe1, 0xff, 0xff}, make([]byte, 0xfffd)...)
	copy(hidden[2+0xffe1:], []byte{0xff, 0xc0, 0, 11, 8, 0, 8, 0, 8, 1, 1, 0x11, 0, 0xff, 0xda, 0, 8, 1, 1, 0, 0, 63, 0})
	interlaced := headerPNG(5000, 5000, 16, 0, chunk("tRNS", []byte{0, 0}))
	interlaced[28] = 1
	binary.BigEndian.PutUint32(interlaced[29:], crc32.ChecksumIEEE(interlaced[12:29]))
	// Its first partition is there, of 16 bytes, and the rest is not.
	long := webpFile(riffChunk("VP8 ", append([]byte{0x10, 2, 0, 0x9d, 1, 0x2a, 16, 0, 16, 0}, make([]byte, 40)...)))
	binary.LittleEndian.PutUint32(long[4:], 1<<31)
	binary.LittleEndian.PutUint32(long[16:], 15<<20)
	late := blankJPEG(4000, 3000, 0xc0, nil, [2]byte{1, 0x22}, [2]byte{2, 0x11}, [2]byte{3, 0x11})
	late = append(append(late[:len(late)-2:len(late)-2], adobe(0)...), 0xff, 0xd9)
	p := NewPool()
	for _, c := range []struct {
		name, mt string
		b        []byte
		w, h     int
		most     int64
	}{
		{"a progressive JPEG of 49 megapixels", "image/jpeg", jpegOf(0xc2, nil), 7000, 7000, 1},
		{"a progressive JPEG after a restart marker", "image/jpeg", jpegOf(0xc2, []byte{0xff, 0xd0}), 7000, 7000, 1},
		{"a progressive JPEG, another frame's header in a segment before its own", "image/jpeg", append(append([]byte{0xff, 0xd8}, hidden...), jpegOf(0xc2, nil)[2:]...), 7000, 7000, 1},
		{"a CMYK JPEG of 49 megapixels", "image/jpeg", blankJPEG(7000, 7000, 0xc0, adobe(0), [2]byte{1, 0x11}, [2]byte{2, 0x11}, [2]byte{3, 0x11}, [2]byte{4, 0x11})[:1<<10], 7000, 7000, 1},
		{"an interlaced grey PNG at 16 bits with a transparent colour", "image/png", interlaced, 5000, 5000, 1},
		{"an APNG of 10,000 × 7,000 at 16 bits, its first fcTL 1 × 1", "image/png",
			headerPNG(10000, 7000, 16, 6, chunk("acTL", []byte{0, 0, 0, 1, 0, 0, 0, 0}), chunk("fcTL", frame)), 1, 1, 1},
		{"a PNG of 2,147,483,647 pixels a side", "image/png", headerPNG(1<<31-1, 1<<31-1, 16, 6), 10, 10, 1},
		{"a PNG whose second IHDR says 50,000,000 × 1 at 16 bits", "image/png", headerPNG(8000, 6000, 8, 6, headerPNG(50_000_000, 1, 16, 6)[8:33]), 8000, 6000, 1},
		{"a small PNG of 70,000 empty chunks", "image/png", headerPNG(64, 48, 8, 6, bytes.Repeat(chunk("gAMA", nil), 70_000)), 64, 48, 1},
		{"a GIF whose screen is 65,535 a side", "image/gif", []byte("GIF89a\xff\xff\xff\xff\x00\x00\x00,"), 10, 10, 1},
		{"a WebP whose header says 16,777,216 a side", "image/webp", webpFile(vp8x(1<<24, 1<<24, 1<<4), riffChunk("ALPH", []byte{0, 0})), 10, 10, 1},
		{"a WebP whose chunk says it is of 15 MB", "image/webp", long, 16, 16, 1},
		{"a lossless WebP of 40 megapixels, its groups unknown", "image/webp", webpFile(riffChunk("VP8L", append(losslessBits(8000, 5000, 1, false), make([]byte, 100<<10)...))), 8000, 5000, 1},
		{"a JPEG called RGB only after its scans", "image/jpeg", late, 4000, 3000, 24},
	} {
		var err error
		n := allocated(func() {
			_, err = p.Make(context.Background(), sect(c.b), Source{MediaType: c.mt, Width: c.w, Height: c.h})
		})
		if !errors.Is(err, ErrNoPreview) {
			t.Errorf("%s: %v, want no preview", c.name, err)
		}
		if n > c.most<<20 {
			t.Errorf("%s: %d MB allocated before the answer", c.name, n>>20)
		}
	}
}

// TestPassedOverTakesNothing: the pieces of a file that are not the picture
// are passed over at no cost, however many there are.
func TestPassedOverTakesNothing(t *testing.T) {
	const pieces = 500_000
	segments := blankJPEG(8, 8, 0xc0, bytes.Repeat([]byte{0xff, 0xe5, 0, 2}, pieces), [2]byte{1, 0x11})
	chunks := blankPNG(8, 8, 8, 6, false, bytes.Repeat(chunk("gAMA", nil), pieces))
	var err1, err2 error
	n := allocated(func() { _, err1 = planPicture(sect(segments), "image/jpeg") })
	m := allocated(func() { _, err2 = reducePNG(sect(chunks), 0) })
	// A PNG's chunk costs 16 bytes, let go at once; built for the race detector, 32.
	most := int64(8 << 20)
	if testenv.Race {
		most *= 2
	}
	if err1 != nil || err2 != nil || n > 1<<20 || m > most {
		t.Errorf("%d empty pieces: a JPEG's took %.1f MB, a PNG's %.1f; %v, %v", pieces, mb(n), mb(m), err1, err2)
	}
}

// TestPreviewsShareTheBudget (guard thumb_collected): ten previews asked at
// once, two of which fit beside each other, never hold more than the budget
// together, what ended ones left uncollected with them. The collector runs
// only when the pool asks it to, so nothing else keeps it so.
func TestPreviewsShareTheBudget(t *testing.T) {
	b := blankJPEG(3000, 2000, 0xc0, nil, [2]byte{1, 0x11}, [2]byte{2, 0x11}, [2]byte{3, 0x11})
	pl, err := planPicture(sect(b), "image/jpeg")
	if err != nil {
		t.Fatal(err)
	}
	budget := 2*pl.bytes + pl.bytes/2
	p := newPool(budget, 10, time.Hour, planPicture)
	runtime.GC()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	held := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}, {Name: "/memory/classes/heap/unused:bytes"}}
	read := func() int64 { metrics.Read(held); return int64(held[0].Value.Uint64() + held[1].Value.Uint64()) }
	base, most, together := read(), int64(0), 0
	done := make(chan error, 10)
	for range cap(done) {
		go func() {
			_, err := p.Make(context.Background(), sect(b), Source{MediaType: "image/jpeg", Width: 3000, Height: 2000})
			done <- err
		}()
	}
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for left := cap(done); left > 0; {
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
			left--
		case <-tick.C:
			n, _ := p.Running()
			most, together = max(most, read()-base), max(together, n)
		}
	}
	if most > budget+1<<20 || together != 2 {
		t.Errorf("ten previews held %.1f MB together, past their %.1f, %d at once", mb(most), mb(budget), together)
	}
	t.Logf("ten previews of %.1f MB held %.1f MB of %.1f, %d at once", mb(pl.bytes), mb(most), mb(budget), together)
}

// TestScaleMatchesXDraw: the scale that reads a picture row by row makes
// the picture golang.org/x/image/draw makes with the whole of it in memory,
// for each kind of picture the decoders return and at every shape; and the
// small thumbnail made from the large one is as the one made from the
// picture.
func TestScaleMatchesXDraw(t *testing.T) {
	at := func(x, y, k int) uint8 {
		return uint8(128 + 60*math.Sin(float64(x*(k+1))/23) + 60*math.Cos(float64(y)/(17+float64(5*k))) + float64((x/40+y/40)%2*7))
	}
	fill := func(pix []uint8, stride, per int) {
		for i := range pix {
			pix[i] = at(i%stride/per, i/stride, i%stride%per)
		}
	}
	for _, size := range []image.Point{{1700, 1300}, {1300, 2111}, {801, 640}, {5000, 3}, {1, 4001}, {900, 900}} {
		r := image.Rectangle{Max: size}
		rgba, nrgba, grey, cmyk := image.NewRGBA(r), image.NewNRGBA(r), image.NewGray(r), image.NewCMYK(r)
		fill(rgba.Pix, rgba.Stride, 4)
		for i := 3; i < len(rgba.Pix); i += 4 {
			rgba.Pix[i] = 255
		}
		fill(nrgba.Pix, nrgba.Stride, 4)
		fill(grey.Pix, grey.Stride, 1)
		fill(cmyk.Pix, cmyk.Stride, 4)
		deep, grey16 := image.NewNRGBA64(r), image.NewGray16(r)
		fill(deep.Pix, deep.Stride, 8)
		fill(grey16.Pix, grey16.Stride, 2)
		pal := image.NewPaletted(r, color.Palette{color.Black, color.NRGBA{200, 30, 90, 255}, color.NRGBA{20, 230, 90, 128}, color.Transparent})
		for i := range pal.Pix {
			pal.Pix[i] = uint8(i%pal.Stride/50+i/pal.Stride/50) % 4
		}
		imgs := map[string]image.Image{"RGBA": rgba, "NRGBA": nrgba, "Gray": grey, "CMYK": cmyk, "NRGBA64": deep, "Gray16": grey16, "Paletted": pal}
		for ratio, name := range map[image.YCbCrSubsampleRatio]string{image.YCbCrSubsampleRatio420: "4:2:0", image.YCbCrSubsampleRatio444: "4:4:4", image.YCbCrSubsampleRatio411: "4:1:1"} {
			y := image.NewNYCbCrA(r, ratio)
			fill(y.Y, y.YStride, 1)
			fill(y.Cb, y.CStride, 3)
			fill(y.Cr, y.CStride, 5)
			fill(y.A, y.AStride, 1)
			imgs["YCbCr "+name], imgs["NYCbCrA "+name] = &y.YCbCr, y
		}
		for name, img := range imgs {
			if size.X != 1700 && name != "NRGBA" && name != "YCbCr 4:2:0" {
				continue // each kind once, and each shape with two of them
			}
			large := scale(img, Large)
			for long, got := range map[int]*image.NRGBA{Large: large, Small: scale(large, Small)} {
				want := image.NewNRGBA(image.Rectangle{Max: fit(size, long)})
				if want.Rect.Size() == size {
					xdraw.Draw(want, want.Rect, img, image.Point{}, xdraw.Src)
				} else {
					xdraw.CatmullRom.Scale(want, want.Rect, img, r, xdraw.Src, nil)
				}
				most, mean := apart(got, want)
				if long == Large && most > 3 || long == Small && (mean > 1.5 || most > 24) || got.Rect != want.Rect {
					t.Errorf("%s of %v at %d: %v, at most %.0f and %.2f on average from %v", name, size, long, got.Rect, most, mean, want.Rect)
				}
				if size.X == 1700 {
					t.Logf("%s of %v at %d: at most %.0f, %.3f on average", name, size, long, most, mean)
				}
			}
		}
	}
}

// apart is how far two pictures' samples are from each other, premultiplied
// as they are seen: at most, and on average.
func apart(a, b *image.NRGBA) (most, mean float64) {
	if a.Rect != b.Rect {
		return 255, 255
	}
	for i := 0; i < len(a.Pix); i += 4 {
		aa, ba := float64(a.Pix[i+3])/255, float64(b.Pix[i+3])/255
		for k := range 4 {
			d := math.Abs(float64(a.Pix[i+k])*aa - float64(b.Pix[i+k])*ba)
			if k == 3 {
				d = math.Abs(aa-ba) * 255
			}
			most, mean = max(most, d), mean+d
		}
	}
	return most, mean / float64(len(a.Pix))
}
