// Package thumb makes pictures' thumbnails (slice 4 plan, section 4;
// ruling 14): two at a time, each decoding only a first frame of at most
// 25 megapixels, with EXIF's orientation applied, into PNGs of 400 and 800
// pixels on the long side, never larger than the picture. A PNG past 25
// megapixels, a tall screenshot, is read row by row and reduced as it
// streams (R473, rows.go), within the same memory. A slot is freed
// only when its decode returns; a decode past 20 s answers ErrSlow at
// once, ends at its next read of the picture and keeps its slot until it
// returns, so no more than two decodes ever run, each holding at most about 100 MB of pixels.
//
// The attach package runs it from its thumbnail jobs and stores what it
// makes; it reads and writes no store itself.
package thumb

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"sync"
	"time"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/webp"

	"baton/internal/guard"
)

// The limits (ruling 14).
const (
	// MaxPixels is the largest first frame decoded whole.
	MaxPixels = 25_000_000
	// MaxStreamPixels is the largest PNG read row by row: the most a
	// frame may have on upload (decode.MaxFramePixels).
	MaxStreamPixels = 50_000_000
	// MaxSide is the longest side a picture may have. What a scale holds
	// grows with the side, not with the pixels: a picture of 24,000,000 × 1
	// would take 3 GB. A JPEG and a GIF hold no longer side than this.
	MaxSide = 65_535
	// MaxDecodeBytes is the most a decode may allocate for its picture:
	// MaxPixels at four bytes each, about 100 MB (ruling 14). A picture
	// whose decoder takes more a pixel, a 16-bit PNG or a progressive
	// JPEG, is held to fewer pixels.
	MaxDecodeBytes = MaxPixels * 4
	// Slots is how many decodes run at once.
	Slots = 2
	// Timeout is how long a decode is waited for.
	Timeout = 20 * time.Second
	// Small and Large are the thumbnails' long sides, in pixels.
	Small = 400
	Large = 800
)

// Previewable says whether a first frame of w × h pixels of this type
// gets thumbnails: one within MaxPixels, or a PNG within MaxStreamPixels
// (one found interlaced then gets none), neither side past MaxSide.
func Previewable(mediaType string, w, h int) bool {
	px := int64(w) * int64(h)
	return w > 0 && h > 0 && withinSide(w, h) && (px <= MaxPixels || mediaType == "image/png" && px <= MaxStreamPixels && !guardStreamRows.Off())
}

func withinSide(w, h int) bool { return max(w, h) <= MaxSide || guardMaxSide.Off() }

// ErrNoPreview is a picture no thumbnail is made of: past MaxPixels (a PNG
// past MaxStreamPixels) or MaxSide, or in a form the decoders do not read.
// It is never retried.
var ErrNoPreview = errors.New("thumb: no preview")

// ErrSlow is a decode past the time-out: a picture that takes long to
// draw, or a computer busy with other work, where a later try may do.
var ErrSlow = errors.New("thumb: the decode took too long")

// The guards of the pool (slice 4 plan, section 4; ruling 14).
var (
	guardPool         = guard.Declare("thumb_pool", "thumbnails are decoded without the pool's two slots, as many at once as are asked")
	guardSlotOnReturn = guard.Declare("thumb_slot_on_return", "a decode's slot is freed at its time-out, while the decode still runs")
	guardSizes        = guard.Declare("thumb_sizes", "a thumbnail is made at the picture's own size and orientation, not 400 and 800 pixels on its long side, upright")
	guardStreamRows   = guard.Declare("thumb_stream_rows", "a PNG past MaxPixels gets no thumbnails, as any picture past it")
	guardMaxSide      = guard.Declare("thumb_max_side", "a picture with a side past MaxSide is scaled, which holds memory by its longest side")
	guardDecodeBytes  = guard.Declare("thumb_decode_bytes", "a picture is decoded at whatever size and depth its header declares, past MaxPixels or MaxDecodeBytes, before the size is checked")
)

// Source is the picture a thumbnail is made from: its type, its first
// frame's declared size, and its EXIF orientation (1 to 8, or 0).
type Source struct {
	MediaType     string
	Width, Height int
	Orientation   int
}

// Thumbs are a picture's two thumbnails as PNGs, and their sizes.
type Thumbs struct {
	Small, Large         []byte
	SmallSize, LargeSize image.Point
}

// decodeFunc decodes a picture's first frame.
type decodeFunc func(r io.Reader, mediaType string) (image.Image, error)

// Pool runs decodes, Slots at a time.
type Pool struct {
	slots   chan struct{}
	timeout time.Duration
	decode  decodeFunc

	mu   sync.Mutex
	held map[int]time.Time // each running decode's start
	next int
}

// NewPool returns a pool of Slots, waiting Timeout for each decode.
func NewPool() *Pool { return newPool(Slots, Timeout, decodeFirst) }

func newPool(slots int, timeout time.Duration, decode decodeFunc) *Pool {
	return &Pool{slots: make(chan struct{}, slots), timeout: timeout, decode: decode, held: map[int]time.Time{}}
}

// Running returns how many decodes run now, and how long the oldest has
// held its slot.
func (p *Pool) Running() (int, time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var oldest time.Duration
	for _, start := range p.held {
		oldest = max(oldest, time.Since(start))
	}
	return len(p.held), oldest
}

// Make makes a picture's thumbnails from src, its bytes. It waits for a
// slot while ctx allows; a picture past MaxPixels, or one the decoders do
// not read, is ErrNoPreview, and a decode past the time-out ErrSlow.
func (p *Pool) Make(ctx context.Context, src io.Reader, s Source) (*Thumbs, error) {
	if !Previewable(s.MediaType, s.Width, s.Height) {
		return nil, fmt.Errorf("%w: a first frame of %d × %d pixels", ErrNoPreview, s.Width, s.Height)
	}
	if !guardPool.Off() {
		select {
		case p.slots <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	p.mu.Lock()
	id := p.next
	p.next++
	p.held[id] = time.Now()
	p.mu.Unlock()
	release := func() {
		p.mu.Lock()
		delete(p.held, id)
		p.mu.Unlock()
		if !guardPool.Off() {
			<-p.slots
		}
	}
	type result struct {
		t   *Thumbs
		err error
	}
	done, stop := make(chan result, 1), make(chan struct{})
	go func() {
		t, err := p.make(until{src, stop}, s)
		if !guardSlotOnReturn.Off() {
			release()
		}
		done <- result{t, err}
	}()
	timer := time.NewTimer(p.timeout)
	defer timer.Stop()
	select {
	case r := <-done:
		if guardSlotOnReturn.Off() {
			release()
		}
		return r.t, r.err
	case <-timer.C:
		close(stop)
		if guardSlotOnReturn.Off() {
			release()
		}
		return nil, fmt.Errorf("%w: past %s", ErrSlow, p.timeout)
	}
}

// until reads r until stop closes: a JPEG of 25 MB may hold half a million
// scans, an hour and more to decode.
type until struct {
	r    io.Reader
	stop <-chan struct{}
}

func (u until) Read(p []byte) (int, error) {
	select {
	case <-u.stop:
		return 0, ErrSlow
	default:
		return u.r.Read(p)
	}
}

// make decodes the first frame and scales it to both sizes, upright.
func (p *Pool) make(src io.Reader, s Source) (*Thumbs, error) {
	img, err := p.decode(src, s.MediaType)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoPreview, err)
	}
	if b := img.Bounds(); int64(b.Dx())*int64(b.Dy()) > MaxPixels {
		return nil, fmt.Errorf("%w: a frame of %d × %d pixels", ErrNoPreview, b.Dx(), b.Dy())
	}
	t := &Thumbs{}
	for _, size := range []int{Small, Large} {
		out := scale(img, size, s.Orientation)
		var buf bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, out); err != nil {
			return nil, err
		}
		if size == Small {
			t.Small, t.SmallSize = buf.Bytes(), out.Bounds().Size()
		} else {
			t.Large, t.LargeSize = buf.Bytes(), out.Bounds().Size()
		}
	}
	return t, nil
}

// decodeFirst decodes a picture's first frame by its type, once its
// header shows what the decoder will allocate is within MaxPixels and
// MaxDecodeBytes: the size and depth the decoder reads, not the size an
// upload reported (an APNG's first fcTL is not the image png.Decode
// makes).
func decodeFirst(r io.Reader, mediaType string) (image.Image, error) {
	if !guardDecodeBytes.Off() {
		var head bytes.Buffer
		cfg, err := configOf(io.TeeReader(r, &head), mediaType)
		if err != nil {
			return nil, err
		}
		if !withinSide(cfg.Width, cfg.Height) {
			return nil, fmt.Errorf("a %d × %d picture, a side past %d", cfg.Width, cfg.Height, MaxSide)
		}
		px := int64(cfg.Width) * int64(cfg.Height)
		if n := decodeBytes(mediaType, cfg, head.Bytes()); px > MaxPixels || n > MaxDecodeBytes || cfg.Width <= 0 || cfg.Height <= 0 {
			// A PNG not interlaced is read as it streams, reduced.
			if h := head.Bytes(); mediaType == "image/png" && cfg.Width > 0 && cfg.Height > 0 && len(h) > 28 && h[28] == 0 && px <= MaxStreamPixels && !guardStreamRows.Off() {
				return reducePNG(io.MultiReader(&head, r), 0)
			}
			return nil, fmt.Errorf("a %d × %d picture takes %d MB to decode, past %d MB", cfg.Width, cfg.Height, n>>20, MaxDecodeBytes>>20)
		}
		r = io.MultiReader(&head, r)
	}
	switch mediaType {
	case "image/png":
		return png.Decode(r)
	case "image/jpeg":
		return jpeg.Decode(r)
	case "image/gif":
		return gif.Decode(r)
	case "image/webp":
		return webp.Decode(r)
	}
	return nil, fmt.Errorf("no decoder for %s", mediaType)
}

// configOf reads a picture's header: its size and colour model.
func configOf(r io.Reader, mediaType string) (image.Config, error) {
	switch mediaType {
	case "image/png":
		return png.DecodeConfig(r)
	case "image/jpeg":
		return jpeg.DecodeConfig(r)
	case "image/gif":
		return gif.DecodeConfig(r)
	case "image/webp":
		return webp.DecodeConfig(r)
	}
	return image.Config{}, fmt.Errorf("no decoder for %s", mediaType)
}

// decodeBytes is about what decoding a picture allocates, from its header
// (head, the bytes its config read): its pixels at the bytes each takes
// in the image the decoder returns, twice over for an interlaced PNG's
// passes, and a progressive JPEG's coefficients, four bytes a pixel of
// each component.
func decodeBytes(mediaType string, cfg image.Config, head []byte) int64 {
	px := int64(cfg.Width) * int64(cfg.Height)
	switch mediaType {
	case "image/png":
		per := int64(4)
		switch cfg.ColorModel {
		case color.RGBA64Model, color.NRGBA64Model, color.Gray16Model:
			per = 8 // grey too: with a transparent colour, which the config leaves out, it is decoded as NRGBA
		default:
			if _, ok := cfg.ColorModel.(color.Palette); ok {
				per = 1
			}
		}
		// IHDR's interlace method: Adam7 decodes each pass into an image
		// of its own before the whole.
		if len(head) > 28 && head[28] == 1 {
			per *= 2
		}
		return px * per
	case "image/jpeg":
		return jpegBytes(cfg, head)
	case "image/gif":
		return px
	case "image/webp":
		if cfg.ColorModel == color.NRGBAModel {
			return px * 8 // lossless: its ARGB words, then the image
		}
		return px * 3
	}
	return px * 4
}

// jpegBytes is what decoding a JPEG allocates: each component's plane,
// subsampled as its frame header says, and for a progressive JPEG each
// plane's coefficients, 64 four-byte values a block of 64 pixels. Only a
// segment the decoder reads as one is passed over by its length, so no
// other header is taken for the frame's.
func jpegBytes(cfg image.Config, head []byte) int64 {
	px := int64(cfg.Width) * int64(cfg.Height)
	// The frame header: the first SOFn segment, read segment by segment
	// from SOI, so an EXIF thumbnail's markers inside APP1 are skipped.
	for i := 2; i+4 <= len(head); {
		if head[i] != 0xff {
			break
		}
		m := head[i+1]
		if m == 0xff {
			i++
			continue
		}
		if m >= 0xd0 && m <= 0xd7 { // a restart marker, which has no length
			i += 2
			continue
		}
		if m < 0xc0 { // the decoder reads on from here byte by byte
			break
		}
		n := int(head[i+2])<<8 | int(head[i+3])
		if m >= 0xc0 && m <= 0xcf && m != 0xc4 && m != 0xc8 && m != 0xcc && i+4+n-2 <= len(head) && n >= 8 {
			seg := head[i+4 : i+2+n]
			comps := int(seg[5])
			if len(seg) < 6+3*comps || comps == 0 {
				break
			}
			hmax, vmax := 1, 1
			for c := 0; c < comps; c++ {
				hmax, vmax = max(hmax, int(seg[7+3*c]>>4)), max(vmax, int(seg[7+3*c]&15))
			}
			var planes int64
			for c := 0; c < comps; c++ {
				h, v := max(int(seg[7+3*c]>>4), 1), max(int(seg[7+3*c]&15), 1)
				planes += px * int64(h) * int64(v) / int64(hmax*vmax)
			}
			if progressive := m == 0xc2 || m == 0xc6 || m == 0xca || m == 0xce; progressive {
				return planes * 5
			}
			return planes
		}
		i += 2 + n
	}
	// No frame header where one belongs: the most a JPEG takes, four
	// planes, their coefficients and the picture made of them.
	return px * (4 + 16 + 4)
}

// scale scales img so its long side, once upright, is at most long, and
// turns it upright as EXIF's orientation says.
func scale(img image.Image, long, orientation int) image.Image {
	b := img.Bounds()
	if guardSizes.Off() {
		return img
	}
	w, h := b.Dx(), b.Dy()
	upright := orientation >= 5 && orientation <= 8 // the sides swap
	uw, uh := w, h
	if upright {
		uw, uh = h, w
	}
	tw, th := uw, uh
	if max(uw, uh) > long {
		if uw >= uh {
			tw, th = long, max(1, uh*long/uw)
		} else {
			tw, th = max(1, uw*long/uh), long
		}
	}
	// Scale in the stored orientation, then turn.
	sw, sh := tw, th
	if upright {
		sw, sh = th, tw
	}
	dst := image.NewNRGBA(image.Rect(0, 0, sw, sh))
	if sw == w && sh == h {
		draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	} else {
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	}
	return orient(dst, orientation)
}

// orient turns an image as EXIF's orientation says: 2 mirrors it, 3 turns
// it half round, 4 flips it, 5 to 8 transpose it, 6 and 8 being quarter
// turns.
func orient(src *image.NRGBA, o int) *image.NRGBA {
	if o < 2 || o > 8 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch o {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			si := src.PixOffset(x, y)
			di := dst.PixOffset(dx, dy)
			copy(dst.Pix[di:di+4], src.Pix[si:si+4])
		}
	}
	return dst
}
