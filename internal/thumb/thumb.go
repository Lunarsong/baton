// Package thumb makes pictures' thumbnails (slice 4 plan, section 4;
// ruling 14): of a first frame of at most 50 megapixels, with EXIF's
// orientation applied, into PNGs of 400 and 800 pixels on the long side,
// never larger than the picture.
//
// The previews that run share one budget of memory (Budget). What a preview
// takes is counted from the picture's headers before anything is decoded
// (cost.go); it waits its turn until that much is free, and a picture that
// takes more than the whole budget has no preview. A PNG that is large
// decoded, a tall screenshot, is read row by row and reduced as it streams
// (R473, rows.go). A preview's memory is free only when its decode returns;
// a decode past 20 s answers ErrSlow at once, ends at its next read of the
// picture and keeps its memory until it returns.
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
	"image/png"
	"io"
	"runtime/debug"
	"sync"
	"time"

	"baton/internal/guard"
)

// The limits (ruling 14).
const (
	// MaxPixels is the largest first frame a thumbnail is made of: the most
	// a frame may have on upload (decode.MaxFramePixels).
	MaxPixels = 50_000_000
	// MaxSide is the longest side a picture may have: a scale holds a row
	// of the picture, and a weight for each of its pixels. A JPEG and a GIF
	// hold no longer side than this.
	MaxSide = 65_535
	// Budget is the most memory the running previews take together, and so
	// the most one takes alone. It holds a photo of 50 megapixels as phones
	// write them, a JPEG of 75 to 150 MB decoded, and a PNG of any size that
	// is not interlaced. A picture whose decoder takes more a pixel is held
	// to fewer: a progressive JPEG to about 33 megapixels, or 16 with its
	// colours at full size; an RGB JPEG to 35 to 45, a CMYK one and an
	// interlaced PNG to 31; a lossless WebP to 14, or 10 for a lossy one
	// with lossless transparency.
	Budget = 256 << 20
	// Slots is how many previews run at once, however small they are.
	Slots = 4
	// Timeout is how long a decode is waited for.
	Timeout = 20 * time.Second
	// Small and Large are the thumbnails' long sides, in pixels.
	Small = 400
	Large = 800
)

// Previewable says whether a first frame of w × h pixels may get
// thumbnails: one within MaxPixels, neither side past MaxSide. Its headers
// then say whether its preview is within Budget.
func Previewable(w, h int) bool {
	return w > 0 && h > 0 && int64(w)*int64(h) <= MaxPixels && (max(w, h) <= MaxSide || guardMaxSide.Off())
}

// ErrNoPreview is a picture no thumbnail is made of: past MaxPixels,
// MaxSide or Budget, or in a form the decoders do not read. It is never
// retried.
var ErrNoPreview = errors.New("thumb: no preview")

// ErrSlow is a decode past the time-out: a picture that takes long to
// draw, or a computer busy with other work, where a later try may do.
var ErrSlow = errors.New("thumb: the decode took too long")

// The guards of the pool (slice 4 plan, section 4; ruling 14).
var (
	guardPool         = guard.Declare("thumb_pool", "previews run without their shared budget of memory, as many at once as are asked")
	guardInTurn       = guard.Declare("thumb_in_turn", "a small preview runs before a large one that waits, which may then wait without end")
	guardCollected    = guard.Declare("thumb_collected", "a preview's memory counts as free before the collector has taken it back")
	guardSlotOnReturn = guard.Declare("thumb_slot_on_return", "a decode's memory counts as free at its time-out, while the decode still runs")
	guardSizes        = guard.Declare("thumb_sizes", "a thumbnail is made at the picture's own size and orientation, not 400 and 800 pixels on its long side, upright")
	guardStreamRows   = guard.Declare("thumb_stream_rows", "a PNG is decoded whole however large it is, not row by row")
	guardMaxSide      = guard.Declare("thumb_max_side", "a picture with a side past MaxSide is scaled, which holds memory by its longest side")
	guardDecodeBytes  = guard.Declare("thumb_decode_bytes", "a picture is decoded whatever its headers say it takes, past MaxPixels or Budget")
)

// Source is the picture a thumbnail is made from: its type, its first
// frame's declared size, and its EXIF orientation (1 to 8, or 0).
type Source struct {
	MediaType     string
	Width, Height int
	Orientation   int
	// Held is how many bytes of the picture its caller keeps in memory
	// until Make returns. They count in the budget.
	Held int64
}

// Thumbs are a picture's two thumbnails as PNGs, and their sizes.
type Thumbs struct {
	Small, Large         []byte
	SmallSize, LargeSize image.Point
}

// Pool runs previews within one budget of memory, in the order they are
// asked for: a large picture waits until it fits, and those asked after it
// wait behind it.
type Pool struct {
	budget  int64
	most    int
	timeout time.Duration
	plan    planFunc

	mu      sync.Mutex
	running int
	used    int64 // what the running previews take
	left    int64 // what ended ones took and the collector may still hold
	queue   []*waiter
	held    map[int]time.Time // each running decode's start
	nextID  int
}

// waiter is a preview waiting for its bytes; ready is closed once it has
// them.
type waiter struct {
	bytes int64
	ready chan struct{}
}

// NewPool returns a pool of Budget and Slots, waiting Timeout for each
// decode.
func NewPool() *Pool { return newPool(Budget, Slots, Timeout, planPicture) }

func newPool(budget int64, most int, timeout time.Duration, plan planFunc) *Pool {
	return &Pool{budget: budget, most: most, timeout: timeout, plan: plan, held: map[int]time.Time{}}
}

// Running returns how many decodes run now, and how long the oldest has
// held its memory.
func (p *Pool) Running() (int, time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var oldest time.Duration
	for _, start := range p.held {
		oldest = max(oldest, time.Since(start))
	}
	return len(p.held), oldest
}

// take waits until n bytes of the budget are free, behind those already
// waiting, and returns what gives them back.
func (p *Pool) take(ctx context.Context, n int64) (func(), error) {
	w := &waiter{bytes: n, ready: make(chan struct{})}
	p.mu.Lock()
	p.queue = append(p.queue, w)
	p.admit()
	p.mu.Unlock()
	select {
	case <-w.ready:
	case <-ctx.Done():
		p.mu.Lock()
		defer p.mu.Unlock()
		for i, q := range p.queue {
			if q == w {
				p.queue = append(p.queue[:i:i], p.queue[i+1:]...)
				p.admit()
				return nil, ctx.Err()
			}
		}
		p.free(n) // it was let in as it gave up
		return nil, ctx.Err()
	}
	p.mu.Lock()
	id := p.nextID
	p.nextID++
	p.held[id] = time.Now()
	p.mu.Unlock()
	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		delete(p.held, id)
		p.free(n)
	}, nil
}

// free gives n bytes back and lets in who waits. What the preview took is
// collected before another takes its place, so the two are never held
// together; and when nothing runs or waits, a large part of the budget goes
// back to the computer at once. The caller holds mu.
func (p *Pool) free(n int64) {
	p.used -= n
	p.running--
	p.left += n
	p.admit()
	if p.running == 0 && p.left > p.budget/8 {
		p.collect()
	}
}

func (p *Pool) collect() {
	if !guardCollected.Off() {
		debug.FreeOSMemory()
	}
	p.left = 0
}

// admit lets in the previews that fit, first come first served. The caller
// holds mu.
func (p *Pool) admit() {
	for i := 0; i < len(p.queue); {
		w := p.queue[i]
		if (p.running >= p.most || p.used+w.bytes > p.budget) && !guardPool.Off() {
			if !guardInTurn.Off() {
				return
			}
			i++
			continue
		}
		if p.used+p.left+w.bytes > p.budget {
			p.collect()
		}
		p.used += w.bytes
		p.running++
		p.queue = append(p.queue[:i:i], p.queue[i+1:]...)
		close(w.ready)
	}
}

// Make makes a picture's thumbnails from src, its bytes. It waits for its
// share of the budget while ctx allows. A picture past the limits, or one
// the decoders do not read, is ErrNoPreview, and a decode past the time-out
// ErrSlow; once ctx ends, so does the decode.
func (p *Pool) Make(ctx context.Context, src *io.SectionReader, s Source) (*Thumbs, error) {
	if !Previewable(s.Width, s.Height) {
		return nil, fmt.Errorf("%w: a first frame of %d × %d pixels", ErrNoPreview, s.Width, s.Height)
	}
	pl, err := p.plan(src, s.MediaType)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoPreview, err)
	}
	pl.bytes += s.Held
	if pl.bytes > p.budget {
		if !guardDecodeBytes.Off() {
			return nil, fmt.Errorf("%w: a preview that takes %d MB, past %d MB", ErrNoPreview, pl.bytes>>20, p.budget>>20)
		}
		pl.bytes = p.budget
	}
	release, err := p.take(ctx, pl.bytes)
	if err != nil {
		return nil, err
	}
	type result struct {
		t   *Thumbs
		err error
	}
	done, stop := make(chan result, 1), make(chan struct{})
	go func() {
		t, err := drawBoth(pl, until{io.NewSectionReader(src, 0, src.Size()), stop}, s.Orientation)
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
		err = fmt.Errorf("%w: past %s", ErrSlow, p.timeout)
	case <-ctx.Done():
		err = ctx.Err()
	}
	close(stop)
	if guardSlotOnReturn.Off() {
		release()
	}
	return nil, err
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

// drawBoth decodes the first frame and scales it to both sizes, upright: the
// large one from the picture, and the small one from the large, so the
// picture is read once.
func drawBoth(pl plan, src io.Reader, orientation int) (*Thumbs, error) {
	img, err := pl.decode(src)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoPreview, err)
	}
	t := &Thumbs{}
	for _, size := range []int{Large, Small} {
		if !guardSizes.Off() {
			img = scale(img, size)
		}
		out := img
		if n, ok := img.(*image.NRGBA); ok && !guardSizes.Off() {
			out = orient(n, orientation)
		}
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
