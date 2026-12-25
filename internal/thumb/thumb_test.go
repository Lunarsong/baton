package thumb

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"
)

// halves is a picture whose left half is red and right half blue.
func halves(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{220, 20, 20, 255}
			if x >= w/2 {
				c = color.RGBA{20, 20, 220, 255}
			}
			img.Set(x, y, c)
		}
	}
	return img
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func decodePNG(t *testing.T, b []byte) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func reddish(c color.Color) bool {
	r, _, b, _ := c.RGBA()
	return r > b*2
}

// TestThumbSizes (guard thumb_sizes): each picture gets thumbnails of 400
// and 800 pixels on its long side, never larger than itself, upright as
// its EXIF orientation says, from PNG, JPEG, GIF and WebP.
func TestThumbSizes(t *testing.T) {
	p := NewPool()
	cases := []struct {
		name         string
		w, h, o      int
		small, large image.Point
	}{
		{"wide", 1000, 500, 0, image.Pt(400, 200), image.Pt(800, 400)},
		{"tall", 300, 1200, 1, image.Pt(100, 400), image.Pt(200, 800)},
		{"small", 300, 100, 0, image.Pt(300, 100), image.Pt(300, 100)},
		{"between", 600, 300, 0, image.Pt(400, 200), image.Pt(600, 300)},
		{"turned a quarter", 1000, 500, 6, image.Pt(200, 400), image.Pt(400, 800)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			th, err := p.Make(context.Background(), bytes.NewReader(encodePNG(t, halves(c.w, c.h))),
				Source{MediaType: "image/png", Width: c.w, Height: c.h, Orientation: c.o})
			if err != nil {
				t.Fatal(err)
			}
			if th.SmallSize != c.small || th.LargeSize != c.large {
				t.Fatalf("sizes %v and %v, want %v and %v", th.SmallSize, th.LargeSize, c.small, c.large)
			}
			if got := decodePNG(t, th.Small).Bounds().Size(); got != c.small {
				t.Errorf("the small PNG is %v", got)
			}
		})
	}
	t.Run("orientation 6 turns the left half to the top", func(t *testing.T) {
		th, err := p.Make(context.Background(), bytes.NewReader(encodePNG(t, halves(40, 20))),
			Source{MediaType: "image/png", Width: 40, Height: 20, Orientation: 6})
		if err != nil {
			t.Fatal(err)
		}
		img := decodePNG(t, th.Small)
		if img.Bounds().Size() != image.Pt(20, 40) || !reddish(img.At(10, 2)) || reddish(img.At(10, 37)) {
			t.Errorf("size %v; top red %v, bottom red %v", img.Bounds().Size(), reddish(img.At(10, 2)), reddish(img.At(10, 37)))
		}
	})
	t.Run("orientation 3 turns it half round", func(t *testing.T) {
		th, err := p.Make(context.Background(), bytes.NewReader(encodePNG(t, halves(40, 20))),
			Source{MediaType: "image/png", Width: 40, Height: 20, Orientation: 3})
		if err != nil {
			t.Fatal(err)
		}
		img := decodePNG(t, th.Small)
		if reddish(img.At(2, 10)) || !reddish(img.At(37, 10)) {
			t.Error("not turned half round")
		}
	})
	t.Run("jpeg", func(t *testing.T) {
		var b bytes.Buffer
		jpeg.Encode(&b, halves(900, 600), nil)
		th, err := p.Make(context.Background(), &b, Source{MediaType: "image/jpeg", Width: 900, Height: 600})
		if err != nil || th.LargeSize != image.Pt(800, 533) {
			t.Errorf("%v %v", th, err)
		}
	})
	t.Run("webp", func(t *testing.T) {
		b, err := os.ReadFile("../decode/testdata/lossless.webp")
		if err != nil {
			t.Fatal(err)
		}
		th, err := p.Make(context.Background(), bytes.NewReader(b), Source{MediaType: "image/webp", Width: 6, Height: 4})
		if err != nil || th.SmallSize != image.Pt(6, 4) {
			t.Errorf("%v %v", th, err)
		}
	})
	t.Run("past 25 megapixels", func(t *testing.T) {
		_, err := p.Make(context.Background(), bytes.NewReader(nil), Source{MediaType: "image/png", Width: 6000, Height: 5000})
		if !errors.Is(err, ErrNoPreview) {
			t.Errorf("%v, want ErrNoPreview", err)
		}
	})
	t.Run("an animated webp", func(t *testing.T) {
		b, _ := os.ReadFile("../decode/testdata/animated.webp")
		_, err := p.Make(context.Background(), bytes.NewReader(b), Source{MediaType: "image/webp", Width: 6, Height: 4})
		if !errors.Is(err, ErrNoPreview) {
			t.Errorf("%v, want ErrNoPreview", err)
		}
	})
}

// TestThumbPool (guards thumb_pool, thumb_slot_on_return): two decodes run
// at once; a decode past the time-out answers no preview at once but keeps
// its slot until it returns, so a third waits while two hold their slots,
// and runs once one returns.
func TestThumbPool(t *testing.T) {
	gate := make(chan struct{})
	var mu sync.Mutex
	running, most := 0, 0
	slow := func(r io.Reader, mt string) (image.Image, error) {
		mu.Lock()
		running++
		most = max(most, running)
		mu.Unlock()
		<-gate
		mu.Lock()
		running--
		mu.Unlock()
		return halves(4, 4), nil
	}
	p := newPool(2, 50*time.Millisecond, slow)
	src := Source{MediaType: "image/png", Width: 4, Height: 4}
	for i := 0; i < 2; i++ {
		if _, err := p.Make(context.Background(), bytes.NewReader(nil), src); !errors.Is(err, ErrSlow) || errors.Is(err, ErrNoPreview) {
			t.Fatalf("a decode past the time-out: %v, want ErrSlow", err)
		}
	}
	if n, oldest := p.Running(); n != 2 || oldest < 50*time.Millisecond {
		t.Fatalf("%d decodes hold slots, the oldest %s; want 2 past the time-out", n, oldest)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	_, err := p.Make(ctx, bytes.NewReader(nil), src)
	cancel()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a third decode while two hold their slots: %v, want it to wait", err)
	}
	mu.Lock()
	if most > 2 {
		t.Errorf("%d decodes ran at once", most)
	}
	mu.Unlock()
	close(gate)
	deadline := time.Now().Add(2 * time.Second)
	for {
		if n, _ := p.Running(); n == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the slots were not freed once the decodes returned")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, err := p.Make(context.Background(), bytes.NewReader(nil), src); err != nil {
		t.Errorf("once the slots are freed: %v", err)
	}
}

// again reads b over and over.
type again struct {
	b []byte
	n int
}

func (a *again) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = a.b[a.n%len(a.b)]
		a.n++
	}
	return len(p), nil
}

// TestSlowDecodeEnds: a decode past its time ends at its next read and
// frees its slot, for a progressive JPEG whose scans never end.
func TestSlowDecodeEnds(t *testing.T) {
	head := []byte{0xff, 0xd8, 0xff, 0xc2, 0, 11, 8, 0x03, 0xe8, 0x03, 0xe8, 1, 1, 0x11, 0,
		0xff, 0xc4, 0, 20, 0x10, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xe0}
	scan := []byte{0xff, 0xda, 0, 8, 1, 1, 0, 1, 63, 0, 0, 0, 0} // one run of empty blocks over the whole picture
	p := newPool(1, 50*time.Millisecond, decodeFirst)
	_, err := p.Make(context.Background(), io.MultiReader(bytes.NewReader(head), &again{b: scan}), Source{MediaType: "image/jpeg", Width: 1000, Height: 1000})
	if !errors.Is(err, ErrSlow) {
		t.Fatalf("a decode that never ends: %v, want ErrSlow", err)
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if n, _ := p.Running(); n == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the decode still runs 10 s past its time")
		}
	}
}

// chunk is a PNG chunk with its CRC.
func chunk(typ string, data []byte) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.BigEndian, uint32(len(data)))
	b.WriteString(typ)
	b.Write(data)
	binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(append([]byte(typ), data...)))
	return b.Bytes()
}

// headerPNG is a PNG whose IHDR declares w × h at depth and colorType,
// with chunks after it and an IDAT holding a few rows' worth of nothing:
// a decoder that trusts IHDR allocates the whole image before its data
// runs out.
func headerPNG(w, h uint32, depth, colorType byte, chunks ...[]byte) []byte {
	b := make([]byte, 13)
	binary.BigEndian.PutUint32(b, w)
	binary.BigEndian.PutUint32(b[4:], h)
	b[8], b[9] = depth, colorType
	out := append([]byte("\x89PNG\r\n\x1a\n"), chunk("IHDR", b)...)
	for _, c := range chunks {
		out = append(out, c...)
	}
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	zw.Write(make([]byte, 64))
	zw.Close()
	return append(append(out, chunk("IDAT", z.Bytes())...), chunk("IEND", nil)...)
}

// TestDecodeWithinBudget (guard thumb_decode_bytes): a decode is held to
// what its decoder will allocate, read from the picture's header, not to
// the size an upload reported (review round 1, S4). An APNG whose IHDR is
// 7,000 × 7,000 at 16 bits, its first fcTL 1 × 1; a 16-bit PNG of 25
// megapixels, 200 MB decoded; and a progressive JPEG of 24 megapixels,
// its coefficients 360 MB, also where its frame header comes after what is
// no segment; and an interlaced grey PNG at 16 bits, decoded as NRGBA for
// its transparent colour, 400 MB: each answers no preview without
// allocating it. A 16-bit PNG of 12 megapixels, 96 MB, is within the budget.
func TestDecodeWithinBudget(t *testing.T) {
	frame := make([]byte, 26)
	binary.BigEndian.PutUint32(frame[4:], 1)
	binary.BigEndian.PutUint32(frame[8:], 1)
	sof2 := []byte{0xff, 0xd8, 0xff, 0xc2, 0, 17, 8, 0x0f, 0xa0, 0x17, 0x70, 3, 1, 0x11, 0, 2, 0x11, 0, 3, 0x11, 0, 0xff, 0xda, 0, 8, 1, 1, 0, 0, 63, 0}
	// The same frame at 5,000 × 5,000, after a restart marker, or after a
	// stuffed byte whose length would lead to a small grey frame's header.
	sof2at := func(before ...byte) []byte {
		b := append([]byte{0xff, 0xd8}, before...)
		b = append(append(b, 0xff, 0xc2, 0, 17, 8, 0x13, 0x88, 0x13, 0x88), sof2[11:21]...)
		return append(b, 0xff, 0xda, 0, 12, 3, 1, 0, 2, 0, 3, 0, 0, 0, 0)
	}
	hidden := append([]byte{0xff, 0, 0xff, 0xe1, 0xff, 0xff}, make([]byte, 0xfffd)...)
	copy(hidden[2+0xffe1:], []byte{0xff, 0xc0, 0, 11, 8, 0, 8, 0, 8, 1, 1, 0x11, 0})
	interlaced := headerPNG(5000, 5000, 16, 0, chunk("tRNS", []byte{0, 0}))
	interlaced[28] = 1
	binary.BigEndian.PutUint32(interlaced[29:], crc32.ChecksumIEEE(interlaced[12:29]))
	p := NewPool()
	for _, c := range []struct {
		name string
		mt   string
		b    []byte
		src  Source
	}{
		{"a progressive JPEG of 5,000 × 5,000 after a restart marker", "image/jpeg", sof2at(0xff, 0xd0), Source{Width: 5000, Height: 5000}},
		{"a progressive JPEG of 5,000 × 5,000, another frame's header in a segment before its own", "image/jpeg", sof2at(hidden...), Source{Width: 5000, Height: 5000}},
		{"an interlaced grey PNG of 5,000 × 5,000 at 16 bits with a transparent colour", "image/png", interlaced, Source{Width: 5000, Height: 5000}},
		{"an APNG of 7,000 × 7,000 at 16 bits, its first fcTL 1 × 1", "image/png",
			headerPNG(7000, 7000, 16, 6, chunk("acTL", []byte{0, 0, 0, 1, 0, 0, 0, 0}), chunk("fcTL", frame)), Source{Width: 1, Height: 1}},
		{"a 16-bit PNG of 5,000 × 5,000", "image/png", headerPNG(5000, 5000, 16, 6), Source{Width: 5000, Height: 5000}},
		{"a progressive JPEG of 6,000 × 4,000", "image/jpeg", sof2, Source{Width: 6000, Height: 4000}},
	} {
		c.src.MediaType = c.mt
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		_, err := p.Make(context.Background(), bytes.NewReader(c.b), c.src)
		runtime.ReadMemStats(&after)
		if !errors.Is(err, ErrNoPreview) {
			t.Errorf("%s: %v, want no preview", c.name, err)
		}
		if n := after.TotalAlloc - before.TotalAlloc; n > 32<<20 {
			t.Errorf("%s: the decode allocated %d MB before answering", c.name, n>>20)
		}
	}
	// Within the budget, the decode runs: the header says 96 MB, and the
	// decoder then finds the rows missing.
	if n := decodeBytes("image/png", image.Config{ColorModel: color.NRGBA64Model, Width: 4000, Height: 3000}, nil); n > MaxDecodeBytes {
		t.Errorf("a 16-bit PNG of 12 megapixels counts %d MB, past the budget", n>>20)
	}
}

// line is a grey PNG of w × h black pixels, a few KB however long it is.
func line(w, h int) []byte {
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr, uint32(w))
	binary.BigEndian.PutUint32(ihdr[4:], uint32(h))
	ihdr[8] = 8
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	for row := make([]byte, w+1); h > 0; h-- {
		zw.Write(row)
	}
	zw.Close()
	return append(append(append([]byte("\x89PNG\r\n\x1a\n"), chunk("IHDR", ihdr)...), chunk("IDAT", z.Bytes())...), chunk("IEND", nil)...)
}

// TestPreviewWithinMaxSide (guard thumb_max_side): a PNG with a side past
// MaxSide answers no preview, though it holds few pixels, before anything
// is allocated for it, also where the upload reported another size. One of
// MaxSide gets its thumbnails, either way round, within MaxDecodeBytes.
func TestPreviewWithinMaxSide(t *testing.T) {
	p := NewPool()
	run := func(b []byte, w, h int) (*Thumbs, uint64, error) {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		th, err := p.Make(context.Background(), bytes.NewReader(b), Source{MediaType: "image/png", Width: w, Height: h})
		runtime.ReadMemStats(&after)
		return th, after.TotalAlloc - before.TotalAlloc, err
	}
	for _, c := range [][2]int{{MaxSide + 1, 1}, {1, MaxSide + 1}, {1_000_000, 1}} {
		if Previewable("image/png", c[0], c[1]) {
			t.Errorf("Previewable of %d × %d, want no", c[0], c[1])
		}
		for _, said := range [][2]int{c, {10, 10}} {
			if _, n, err := run(line(c[0], c[1]), said[0], said[1]); !errors.Is(err, ErrNoPreview) || n > 4<<20 {
				t.Errorf("%d × %d, said to be %v: %v after %d MB; want no preview, and nothing allocated", c[0], c[1], said, err, n>>20)
			}
		}
	}
	for _, c := range [][2]int{{MaxSide, 1}, {1, MaxSide}, {MaxSide, MaxPixels / MaxSide}, {MaxPixels / MaxSide, MaxSide}} {
		th, n, err := run(line(c[0], c[1]), c[0], c[1])
		if err != nil || n > MaxDecodeBytes {
			t.Fatalf("%d × %d: %v after %d MB; want both thumbnails within %d MB", c[0], c[1], err, n>>20, MaxDecodeBytes>>20)
		}
		if long := max(th.LargeSize.X, th.LargeSize.Y); long != Large {
			t.Errorf("%d × %d: a thumbnail of %v, want %d on its long side", c[0], c[1], th.LargeSize, Large)
		}
	}
}

// tall is a screenshot of w × h pixels: red over its top half, blue under
// it, with a grey stripe every 50 rows, opaque.
func tall(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		c := [4]byte{220, 30, 30, 255}
		if y >= h/2 {
			c = [4]byte{30, 30, 220, 255}
		}
		if y%50 == 0 {
			c = [4]byte{128, 128, 128, 255}
		}
		row := img.Pix[y*img.Stride : y*img.Stride+w*4]
		for x := 0; x < len(row); x += 4 {
			copy(row[x:], c[:])
		}
	}
	return img
}

// TestPreviewPastMaxPixels: a PNG screenshot past 25 megapixels gets both
// thumbnails (R473), red over blue as the picture is, read row by row
// within a quarter of MaxDecodeBytes; a JPEG past it, or a PNG past
// MaxStreamPixels, still gets none.
func TestPreviewPastMaxPixels(t *testing.T) {
	const w, h = 2600, 10000 // 26 megapixels
	var b bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, tall(w, h)); err != nil {
		t.Fatal(err)
	}
	p := NewPool()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	start := time.Now()
	th, err := p.Make(context.Background(), bytes.NewReader(b.Bytes()), Source{MediaType: "image/png", Width: w, Height: h})
	took := time.Since(start)
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatalf("a %d × %d PNG: %v", w, h, err)
	}
	if n := after.TotalAlloc - before.TotalAlloc; n > MaxDecodeBytes/4 {
		t.Errorf("the preview allocated %d MB, past a quarter of %d MB", n>>20, MaxDecodeBytes>>20)
	}
	// Slow is slow beside a plain decode of the same picture: on a computer
	// busy with other work, both take long.
	start = time.Now()
	if _, err := png.Decode(bytes.NewReader(b.Bytes())); err != nil {
		t.Fatal(err)
	}
	if plain := time.Since(start); took > Timeout/4 && took > 4*plain {
		t.Errorf("the preview took %s, a plain decode %s", took, plain)
	}
	if th.LargeSize != image.Pt(208, 800) || th.SmallSize != image.Pt(104, 400) {
		t.Errorf("sizes %v and %v, want 208 × 800 and 104 × 400", th.LargeSize, th.SmallSize)
	}
	img := decodePNG(t, th.Large)
	if top, bottom := img.At(100, 200), img.At(100, 600); !reddish(top) || reddish(bottom) {
		t.Errorf("the top is %v and the bottom %v, want red over blue", top, bottom)
	}
	for _, c := range []struct {
		mt   string
		w, h int
		want bool
	}{{"image/png", w, h, true}, {"image/jpeg", w, h, false}, {"image/png", 5000, 10001, false}, {"image/png", 5000, 10000, true}, {"image/png", 5000, 5000, true}, {"image/webp", 5000, 5001, false}} {
		if got := Previewable(c.mt, c.w, c.h); got != c.want {
			t.Errorf("Previewable(%s, %d, %d) = %v", c.mt, c.w, c.h, got)
		}
	}
	if _, err := p.Make(context.Background(), bytes.NewReader(nil), Source{MediaType: "image/jpeg", Width: w, Height: h}); !errors.Is(err, ErrNoPreview) {
		t.Errorf("a JPEG past MaxPixels: %v", err)
	}
}

// TestReduceRowsMatchesDecode: each kind of PNG the encoder writes (grey,
// RGB and RGBA at 8 and 16 bits, a palette at 1, 2, 4 and 8 bits with
// transparency), its rows filtered every way, reads row by row as the
// whole decode reads it, and its 3 × 3 boxes average it.
func TestReduceRowsMatchesDecode(t *testing.T) {
	const w, h = 37, 23
	noise := func(x, y, k int) uint8 { return uint8((x*73 + y*151 + k*29 + x*y*7) % 251) }
	pal := func(n int) *image.Paletted {
		var cp color.Palette
		for i := range n {
			cp = append(cp, color.NRGBA{uint8(i * 255 / max(1, n-1)), uint8(200 - i*3), uint8(i * 7), uint8(255 - i*40%256)})
		}
		img := image.NewPaletted(image.Rect(0, 0, w, h), cp)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				img.SetColorIndex(x, y, noise(x, y, 0)%uint8(n))
			}
		}
		return img
	}
	gray, gray16 := image.NewGray(image.Rect(0, 0, w, h)), image.NewGray16(image.Rect(0, 0, w, h))
	rgb, rgba := image.NewRGBA(image.Rect(0, 0, w, h)), image.NewNRGBA(image.Rect(0, 0, w, h))
	rgb16, rgba16 := image.NewRGBA64(image.Rect(0, 0, w, h)), image.NewNRGBA64(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			gray.SetGray(x, y, color.Gray{noise(x, y, 1)})
			gray16.SetGray16(x, y, color.Gray16{uint16(noise(x, y, 2))*257 + 3})
			rgb.SetRGBA(x, y, color.RGBA{noise(x, y, 3), noise(x, y, 4), noise(x, y, 5), 255})
			rgba.SetNRGBA(x, y, color.NRGBA{noise(x, y, 6), noise(x, y, 7), noise(x, y, 8), noise(x, y, 9)})
			rgb16.SetRGBA64(x, y, color.RGBA64{uint16(noise(x, y, 10)) * 257, uint16(noise(x, y, 11)) * 250, uint16(noise(x, y, 12)) * 255, 0xffff})
			rgba16.SetNRGBA64(x, y, color.NRGBA64{uint16(noise(x, y, 13)) * 257, uint16(noise(x, y, 14)) * 251, uint16(noise(x, y, 15)) * 256, uint16(noise(x, y, 16)) * 257})
		}
	}
	for _, c := range []struct {
		name string
		img  image.Image
	}{{"grey 8", gray}, {"grey 16", gray16}, {"RGB 8", rgb}, {"RGBA 8", rgba}, {"RGB 16", rgb16}, {"RGBA 16", rgba16},
		{"palette 1", pal(2)}, {"palette 2", pal(4)}, {"palette 4", pal(16)}, {"palette 8", pal(200)}} {
		sameBoxes(t, c.name, encodePNG(t, c.img), w, h)
	}
	// A PNG with no rows: refused.
	if _, err := reducePNG(bytes.NewReader(headerPNG(10, 10, 8, 6)[:33]), 1); err == nil {
		t.Error("a PNG with no rows read")
	}
}

// sameBoxes: the PNG b, w × h, reads row by row as image/png's whole decode
// reads it, and its 3 × 3 boxes average that decode.
func sameBoxes(t *testing.T, name string, b []byte, w, h int) {
	t.Helper()
	whole := decodePNG(t, b)
	for _, f := range []int{1, 3} {
		got, err := reducePNG(bytes.NewReader(b), f)
		if err != nil {
			t.Fatalf("%s by %d: %v", name, f, err)
		}
		for oy := 0; oy < (h+f-1)/f; oy++ {
			for ox := 0; ox < (w+f-1)/f; ox++ {
				var s [4]uint64
				var n uint64
				for y := oy * f; y < min(h, oy*f+f); y++ {
					for x := ox * f; x < min(w, ox*f+f); x++ {
						r, g, bl, a := whole.At(x, y).RGBA()
						s[0], s[1], s[2], s[3], n = s[0]+uint64(r), s[1]+uint64(g), s[2]+uint64(bl), s[3]+uint64(a), n+1
					}
				}
				r, g, bl, a := got.At(ox, oy).RGBA()
				for k, v := range []uint32{r, g, bl, a} {
					if want := int(s[k]/n) >> 8; abs(int(v>>8)-want) > 1 {
						t.Fatalf("%s by %d at %d,%d: sample %d is %d, want %d", name, f, ox, oy, k, v>>8, want)
					}
				}
			}
		}
	}
}

// keyedPNG is a w × h PNG at depth, of colour type 0 (grey) or 2 (RGB),
// its samples px(x, y, channel), every row unfiltered, with a tRNS chunk
// holding key, its colour key. Go's encoder writes no tRNS for these.
func keyedPNG(w, h int, depth, ct byte, px func(x, y, k int) uint16, key []uint16) []byte {
	ch := 1
	if ct == 2 {
		ch = 3
	}
	var raw bytes.Buffer
	for y := range h {
		raw.WriteByte(0)
		var acc, n uint
		for x := range w {
			for k := range ch {
				if v := px(x, y, k); depth == 16 {
					raw.Write([]byte{byte(v >> 8), byte(v)})
				} else if acc, n = acc<<depth|uint(v), n+uint(depth); n == 8 {
					raw.WriteByte(byte(acc))
					acc, n = 0, 0
				}
			}
		}
		if n > 0 {
			raw.WriteByte(byte(acc << (8 - n)))
		}
	}
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	zw.Write(raw.Bytes())
	zw.Close()
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr, uint32(w))
	binary.BigEndian.PutUint32(ihdr[4:], uint32(h))
	ihdr[8], ihdr[9] = depth, ct
	trns := make([]byte, 2*len(key))
	for i, k := range key {
		binary.BigEndian.PutUint16(trns[2*i:], k)
	}
	out := append([]byte("\x89PNG\r\n\x1a\n"), chunk("IHDR", ihdr)...)
	out = append(out, chunk("tRNS", trns)...)
	out = append(out, chunk("IDAT", z.Bytes())...)
	return append(out, chunk("IEND", nil)...)
}

// TestReduceRowsColourKey: a grey PNG at 1, 2, 4, 8 and 16 bits and an RGB
// one at 8 and 16, each with a tRNS colour key, read row by row as
// image/png reads them whole. A pixel is clear exactly where every sample
// equals the key's; one that matches it in two channels of three, or in a
// 16-bit sample's high byte only, stays opaque.
func TestReduceRowsColourKey(t *testing.T) {
	const w, h = 37, 23
	check := func(name string, depth, ct byte, px func(x, y, k int) uint16, key ...uint16) {
		t.Helper()
		b := keyedPNG(w, h, depth, ct, px, key)
		whole := decodePNG(t, b)
		clear, twoOfThree, highOnly := 0, 0, 0
		for y := range h {
			for x := range w {
				full, high := 0, 0
				for k := range key {
					v := px(x, y, k)
					if v == key[k] {
						full++
					}
					if v>>8 == key[k]>>8 {
						high++
					}
				}
				switch {
				case full == len(key):
					clear++
				case depth == 16 && high == len(key):
					highOnly++
				case len(key) == 3 && full == 2:
					twoOfThree++
				}
				if _, _, _, a := whole.At(x, y).RGBA(); (a == 0) != (full == len(key)) {
					t.Fatalf("%s: image/png reads %d,%d with alpha %d", name, x, y, a)
				}
			}
		}
		if clear == 0 || clear == w*h || (len(key) == 3 && twoOfThree == 0) || (depth == 16 && highOnly == 0) {
			t.Fatalf("%s: %d clear, %d matching two channels, %d matching the high byte only", name, clear, twoOfThree, highOnly)
		}
		sameBoxes(t, name, b, w, h)
	}
	for _, d := range []byte{1, 2, 4, 8, 16} {
		px := func(x, y, _ int) uint16 {
			if d == 16 {
				return uint16((x*7+y*3)%256)<<8 | uint16(x/8%2)
			}
			return uint16((x*7 + y*3) % (1 << d))
		}
		check(fmt.Sprintf("grey %d", d), d, 0, px, 1<<(d-1))
	}
	// Red, green and blue each follow its own pattern, so some pixels match
	// the key in two channels of three; at 16 bits red's low byte follows a
	// fourth, so some match it in their high bytes only.
	rgb := func(d byte) func(x, y, k int) uint16 {
		return func(x, y, k int) uint16 {
			v := [3]uint16{uint16(x%4) * 60, uint16(y%3) * 80, uint16((x/4+y/3)%2) * 100}[k]
			if d == 8 {
				return v
			}
			if k == 0 {
				return v<<8 | uint16(x/8%2)
			}
			return v * 257
		}
	}
	check("RGB 8", 8, 2, rgb(8), 60, 80, 0)
	check("RGB 16", 16, 2, rgb(16), 60<<8, 80*257, 0)
}
