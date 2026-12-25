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

func encodePNG(t testing.TB, img image.Image) []byte {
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
			th, err := p.Make(context.Background(), sect(encodePNG(t, halves(c.w, c.h))),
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
		th, err := p.Make(context.Background(), sect(encodePNG(t, halves(40, 20))),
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
		th, err := p.Make(context.Background(), sect(encodePNG(t, halves(40, 20))),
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
		th, err := p.Make(context.Background(), sect(b.Bytes()), Source{MediaType: "image/jpeg", Width: 900, Height: 600})
		if err != nil || th.LargeSize != image.Pt(800, 533) {
			t.Errorf("%v %v", th, err)
		}
	})
	t.Run("webp", func(t *testing.T) {
		b, err := os.ReadFile("../decode/testdata/lossless.webp")
		if err != nil {
			t.Fatal(err)
		}
		th, err := p.Make(context.Background(), sect(b), Source{MediaType: "image/webp", Width: 6, Height: 4})
		if err != nil || th.SmallSize != image.Pt(6, 4) {
			t.Errorf("%v %v", th, err)
		}
	})
	t.Run("past 25 megapixels", func(t *testing.T) {
		_, err := p.Make(context.Background(), sect(nil), Source{MediaType: "image/png", Width: 6000, Height: 5000})
		if !errors.Is(err, ErrNoPreview) {
			t.Errorf("%v, want ErrNoPreview", err)
		}
	})
	t.Run("an animated webp", func(t *testing.T) {
		b, _ := os.ReadFile("../decode/testdata/animated.webp")
		_, err := p.Make(context.Background(), sect(b), Source{MediaType: "image/webp", Width: 6, Height: 4})
		if !errors.Is(err, ErrNoPreview) {
			t.Errorf("%v, want ErrNoPreview", err)
		}
	})
}

// fakes is a pool whose previews take what their source's Held says and
// hold it until told: each decode sends what it holds on begun, then waits
// for its own gate.
type fakes struct {
	*Pool
	begun chan int64
	mu    sync.Mutex
	gates map[int64]chan struct{}
}

func newFakes(budget int64, most int, timeout time.Duration) *fakes {
	f := &fakes{begun: make(chan int64, 16), gates: map[int64]chan struct{}{}}
	f.Pool = newPool(budget, most, timeout, func(src *io.SectionReader, _ string) (plan, error) {
		return plan{decode: func(io.Reader) (image.Image, error) {
			f.begun <- src.Size()
			<-f.gate(src.Size())
			return halves(4, 4), nil
		}}, nil
	})
	return f
}

func (f *fakes) gate(n int64) chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gates[n] == nil {
		f.gates[n] = make(chan struct{})
	}
	return f.gates[n]
}

// ask asks for a preview that takes n, and answers how it ended.
func (f *fakes) ask(ctx context.Context, n int64) chan error {
	out := make(chan error, 1)
	go func() {
		_, err := f.Make(ctx, io.NewSectionReader(bytes.NewReader(nil), 0, n), Source{MediaType: "image/png", Width: 4, Height: 4, Held: n})
		out <- err
	}()
	return out
}

// waiting waits until n previews wait for their bytes.
func (f *fakes) waiting(t *testing.T, n int) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		f.Pool.mu.Lock()
		got := len(f.queue)
		f.Pool.mu.Unlock()
		if got == n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d previews wait, want %d", got, n)
		}
	}
}

func (f *fakes) begins(t *testing.T, want int64) {
	t.Helper()
	select {
	case got := <-f.begun:
		if got != want {
			t.Fatalf("the preview of %d runs, want that of %d", got, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("the preview of %d does not run", want)
	}
}

func (f *fakes) none(t *testing.T, why string) {
	t.Helper()
	select {
	case got := <-f.begun:
		t.Fatalf("the preview of %d runs %s", got, why)
	case <-time.After(50 * time.Millisecond):
	}
}

// TestThumbPool (guards thumb_pool, thumb_slot_on_return, thumb_in_turn):
// previews run together while their bytes are within the budget and no more
// than its count. One that does not fit waits, and those asked after it
// wait behind it; one of the whole budget runs alone, and one past it has
// no preview. A decode past its time answers ErrSlow and keeps its bytes
// until it returns; one whose asker went away gives its place up.
func TestThumbPool(t *testing.T) {
	ctx := context.Background()
	f := newFakes(100, 3, time.Minute)
	a, b := f.ask(ctx, 60), f.ask(ctx, 30)
	if x, y := <-f.begun, <-f.begun; x+y != 90 {
		t.Fatalf("two within the budget: %d and %d run", x, y)
	}
	c := f.ask(ctx, 80)
	f.waiting(t, 1)
	d := f.ask(ctx, 5)
	f.waiting(t, 2)
	f.none(t, "while a larger one waits before it, or past the budget")
	gone, leave := context.WithCancel(ctx)
	e := f.ask(gone, 7)
	f.waiting(t, 3)
	leave()
	if err := <-e; !errors.Is(err, context.Canceled) {
		t.Fatalf("one whose asker left while it waited: %v", err)
	}
	close(f.gate(60))
	f.none(t, "past the budget: 30 of 100 are taken, and 80 wait")
	close(f.gate(30))
	if x, y := <-f.begun, <-f.begun; x+y != 85 {
		t.Fatalf("once 30 are free: %d and %d run, want 80 and 5", x, y)
	}
	close(f.gate(80))
	close(f.gate(5))
	for i, ch := range []chan error{a, b, c, d} {
		if err := <-ch; err != nil {
			t.Errorf("preview %d: %v", i, err)
		}
	}
	if err := <-f.ask(ctx, 101); !errors.Is(err, ErrNoPreview) {
		t.Errorf("one past the whole budget: %v, want no preview", err)
	}
	whole := f.ask(ctx, 100)
	f.begins(t, 100)
	one := []chan error{f.ask(ctx, 1)}
	f.waiting(t, 1)
	f.none(t, "beside one that takes the whole budget")
	close(f.gate(100))
	if err := <-whole; err != nil {
		t.Errorf("one that takes the whole budget: %v", err)
	}
	f.begins(t, 1)
	one = append(one, f.ask(ctx, 1), f.ask(ctx, 1), f.ask(ctx, 1))
	f.begins(t, 1)
	f.begins(t, 1)
	f.waiting(t, 1)
	f.none(t, "past the count of three")
	close(f.gate(1))
	for _, ch := range one {
		if err := <-ch; err != nil {
			t.Errorf("a small one: %v", err)
		}
	}

	f = newFakes(100, 3, 50*time.Millisecond)
	if err := <-f.ask(ctx, 90); !errors.Is(err, ErrSlow) || errors.Is(err, ErrNoPreview) {
		t.Fatalf("a decode past the time-out: %v, want ErrSlow", err)
	}
	f.begins(t, 90)
	if n, oldest := f.Running(); n != 1 || oldest < 50*time.Millisecond {
		t.Fatalf("%d decodes run, the oldest %s; want 1 past the time-out", n, oldest)
	}
	short, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	if err := <-f.ask(short, 20); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("one asked while a slow decode holds its bytes: %v, want it to wait", err)
	}
	close(f.gate(90))
	last := f.ask(ctx, 20)
	f.begins(t, 20)
	close(f.gate(20))
	if err := <-last; err != nil {
		t.Errorf("once the slow decode returned: %v", err)
	}

	// One let in as it gives up gives its bytes back.
	given, up := context.WithCancel(ctx)
	up()
	for range 100 {
		if release, err := f.take(given, 1); err == nil {
			release()
		}
	}
	f.Pool.mu.Lock()
	defer f.Pool.mu.Unlock()
	if f.used != 0 || f.running != 0 {
		t.Errorf("after 100 that gave up as they were let in, %d bytes of %d previews are held", f.used, f.running)
	}
}

// again is head and then b over and over.
type again struct{ head, b []byte }

// ReadAt makes again a file without end.
func (a *again) ReadAt(p []byte, at int64) (int, error) {
	for i := range p {
		if at < int64(len(a.head)) {
			p[i] = a.head[at]
		} else {
			p[i] = a.b[(at-int64(len(a.head)))%int64(len(a.b))]
		}
		at++
	}
	return len(p), nil
}

// TestSlowDecodeEnds: a decode past its time ends at its next read and
// frees its memory, for a progressive JPEG whose scans never end; so does
// one whose asker went away.
func TestSlowDecodeEnds(t *testing.T) {
	head := []byte{0xff, 0xd8, 0xff, 0xc2, 0, 11, 8, 0x03, 0xe8, 0x03, 0xe8, 1, 1, 0x11, 0,
		0xff, 0xc4, 0, 20, 0x10, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xe0}
	scan := []byte{0xff, 0xda, 0, 8, 1, 1, 0, 1, 63, 0, 0, 0, 0} // one run of empty blocks over the whole picture
	for _, c := range []struct {
		name          string
		timeout, stop time.Duration
		want          error
	}{{"past its time", 50 * time.Millisecond, time.Hour, ErrSlow}, {"stopped", time.Hour, 50 * time.Millisecond, context.DeadlineExceeded}} {
		p := newPool(Budget, 1, c.timeout, planPicture)
		ctx, cancel := context.WithTimeout(context.Background(), c.stop)
		_, err := p.Make(ctx, io.NewSectionReader(&again{head: head, b: scan}, 0, 1<<40), Source{MediaType: "image/jpeg", Width: 1000, Height: 1000})
		cancel()
		if !errors.Is(err, c.want) {
			t.Fatalf("a decode that never ends, %s: %v, want %v", c.name, err, c.want)
		}
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			if n, _ := p.Running(); n == 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("the decode still runs 10 s later, %s", c.name)
			}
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
// MaxSide gets its thumbnails, either way round, within a
// quarter of the budget.
func TestPreviewWithinMaxSide(t *testing.T) {
	p := NewPool()
	run := func(b []byte, w, h int) (*Thumbs, uint64, error) {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		th, err := p.Make(context.Background(), sect(b), Source{MediaType: "image/png", Width: w, Height: h})
		runtime.ReadMemStats(&after)
		return th, after.TotalAlloc - before.TotalAlloc, err
	}
	for _, c := range [][2]int{{MaxSide + 1, 1}, {1, MaxSide + 1}, {1_000_000, 1}} {
		if Previewable(c[0], c[1]) {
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
		if err != nil || n > Budget/4 {
			t.Fatalf("%d × %d: %v after %d MB; want both thumbnails within %d MB", c[0], c[1], err, n>>20, Budget>>22)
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
// within a tenth of the budget. Previewable goes to MaxPixels and MaxSide.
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
	th, err := p.Make(context.Background(), sect(b.Bytes()), Source{MediaType: "image/png", Width: w, Height: h})
	took := time.Since(start)
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatalf("a %d × %d PNG: %v", w, h, err)
	}
	if n := after.TotalAlloc - before.TotalAlloc; n > Budget/10 {
		t.Errorf("the preview allocated %d MB, past a tenth of %d MB", n>>20, Budget>>20)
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
		w, h int
		want bool
	}{{w, h, true}, {5000, 10001, false}, {5000, 10000, true}, {MaxSide, 700, true}, {MaxSide + 1, 1, false}, {0, 5, false}} {
		if got := Previewable(c.w, c.h); got != c.want {
			t.Errorf("Previewable(%d, %d) = %v", c.w, c.h, got)
		}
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
