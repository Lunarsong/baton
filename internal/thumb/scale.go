package thumb

import (
	"image"
	"image/draw"
	"math"

	xdraw "golang.org/x/image/draw"
)

// fit is the size of a picture within long pixels on its long side, its
// shape kept: never larger than it is.
func fit(size image.Point, long int) image.Point {
	switch {
	case max(size.X, size.Y) <= long:
		return size
	case size.X >= size.Y:
		return image.Pt(long, max(1, size.Y*long/size.X))
	}
	return image.Pt(max(1, size.X*long/size.Y), long)
}

// scale scales a picture to within long pixels on its long side, by the
// Catmull-Rom kernel golang.org/x/image/draw has. It reads the picture a
// row at a time and adds each row to the few it shares in, so it holds
// those and no picture between: x/image/draw's own scaler holds 32 bytes
// for each of the picture's rows and the thumbnail's columns.
func scale(img image.Image, long int) *image.NRGBA {
	b := img.Bounds()
	to := fit(b.Size(), long)
	out := image.NewNRGBA(image.Rectangle{Max: to})
	if to == b.Size() {
		draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
		return out
	}
	across, down := newWeights(b.Dx(), to.X), kernelOf(b.Dy(), to.Y)
	row := image.NewRGBA(image.Rect(0, 0, b.Dx(), 1)) // premultiplied, whatever the picture is
	line := make([]float32, 4*to.X)
	// The rows of the thumbnail being added to, and the weight each has.
	sums, weight := make([][]float32, down.reach()), make([]float32, down.reach())
	for i := range sums {
		sums[i] = make([]float32, 4*to.X)
	}
	next := 0 // the first row of the thumbnail not yet written
	for y := 0; y < b.Dy(); y++ {
		draw.Draw(row, row.Rect, img, image.Pt(b.Min.X, b.Min.Y+y), draw.Src)
		across.scale(line, row.Pix)
		for ty := next; ty < to.Y; ty++ {
			from, end := down.span(ty)
			if y < from {
				break
			}
			i := ty % len(sums)
			if w := down.at(ty, y); y < end && w != 0 {
				weight[i] += w
				for k, v := range line {
					sums[i][k] += w * v
				}
			}
			if y >= end-1 {
				write(out.Pix[ty*out.Stride:], sums[i], weight[i])
				clear(sums[i])
				weight[i] = 0
				next = ty + 1
			}
		}
	}
	return out
}

// write writes a row of premultiplied sums as NRGBA.
func write(to []uint8, sums []float32, weight float32) {
	for x := 0; x < len(sums); x += 4 {
		s, d := sums[x:x+4], to[x:x+4]
		a := min(max(s[3]/weight, 0), 255)
		if a < 0.5 {
			clear(d)
			continue
		}
		for k := range 3 {
			d[k] = uint8(min(max(s[k]/weight/a, 0), 1)*255 + 0.5)
		}
		d[3] = uint8(a + 0.5)
	}
}

// kernel places the Catmull-Rom kernel of each of the thumbnail's rows or
// columns over the picture's, widened so that it covers all of them.
type kernel struct {
	from        int     // how many the picture has
	step, width float64 // the picture's to one of the thumbnail's, and the kernel's half-width in them
	shrink      float64
}

func kernelOf(from, to int) kernel {
	k := kernel{from: from, step: float64(from) / float64(to), shrink: 1}
	k.width = xdraw.CatmullRom.Support
	if k.step > 1 {
		k.width *= k.step
		k.shrink = 1 / k.step
	}
	return k
}

func (k kernel) centre(to int) float64 { return (float64(to)+0.5)*k.step - 0.5 }

// span is the first of the picture's rows or columns a thumbnail's takes
// from, and the one after its last.
func (k kernel) span(to int) (int, int) {
	c := k.centre(to)
	return max(0, int(math.Floor(c-k.width))), min(k.from, int(math.Ceil(c+k.width)))
}

func (k kernel) at(to, from int) float32 {
	t := math.Abs(k.centre(to)-float64(from)) * k.shrink
	if t >= xdraw.CatmullRom.Support {
		return 0
	}
	return float32(xdraw.CatmullRom.At(t))
}

// reach is how many of the thumbnail's rows one of the picture's is added
// to at most.
func (k kernel) reach() int { return int(math.Ceil(2*k.width/k.step)) + 2 }

// weights are a kernel's, kept for each column of the thumbnail.
type weights struct {
	first []int32
	of    [][]float32
}

func newWeights(from, to int) weights {
	k := kernelOf(from, to)
	w := weights{first: make([]int32, to), of: make([][]float32, to)}
	n := 0
	for x := range to {
		a, b := k.span(x)
		n += b - a
	}
	all := make([]float32, 0, n)
	for x := range to {
		a, b := k.span(x)
		start, total := len(all), float32(0)
		for i := a; i < b; i++ {
			all = append(all, k.at(x, i))
			total += all[len(all)-1]
		}
		w.first[x], w.of[x] = int32(a), all[start:len(all):len(all)]
		for i := range w.of[x] {
			w.of[x][i] /= total
		}
	}
	return w
}

// scale scales a row of premultiplied RGBA pixels.
func (w weights) scale(to []float32, row []uint8) {
	for x, of := range w.of {
		px := row[4*int(w.first[x]):]
		px = px[:4*len(of)]
		var r, g, b, a float32
		for i, f := range of {
			p := px[4*i : 4*i+4 : 4*i+4]
			r += f * float32(p[0])
			g += f * float32(p[1])
			b += f * float32(p[2])
			a += f * float32(p[3])
		}
		t := to[4*x : 4*x+4]
		t[0], t[1], t[2], t[3] = r, g, b, a
	}
}
