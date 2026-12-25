package thumb

import (
	"bufio"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
)

// A PNG too big to decode whole within MaxDecodeBytes (a tall
// screenshot, R473) is read row by row as it streams: each row is
// unfiltered against the one before it and added into a box of factor ×
// factor pixels, so no more than two rows and the reduced picture are
// ever held. The reduced picture is then scaled as any other.

// reducedLong is the long side the reduced picture keeps at least, so the
// scale to Large still has twice its pixels to work from.
const reducedLong = 2 * Large

// reduceFactor is the box a picture of w × h pixels is reduced by: the
// largest that keeps its long side at least reducedLong, and at least 1.
func reduceFactor(w, h int) int {
	return max(1, max(w, h)/reducedLong)
}

// reduce reduces a decoded picture by its reduceFactor, each box of
// pixels to its mean, premultiplied. It holds a band of factor rows at a
// time: scaling a picture of 48 megapixels from its full size would hold
// 155 MB beside it, and takes longer.
func reduce(img image.Image) image.Image {
	b := img.Bounds()
	f := reduceFactor(b.Dx(), b.Dy())
	if f < 2 {
		return img
	}
	w, h := (b.Dx()+f-1)/f, (b.Dy()+f-1)/f
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	band := image.NewRGBA(image.Rect(0, 0, b.Dx(), f))
	sums := make([]uint32, 4*w)
	for y := 0; y < h; y++ {
		rows := min(f, b.Dy()-y*f)
		draw.Draw(band, image.Rect(0, 0, b.Dx(), rows), img, image.Pt(b.Min.X, b.Min.Y+y*f), draw.Src)
		clear(sums)
		for r := 0; r < rows; r++ {
			row := band.Pix[r*band.Stride : r*band.Stride+4*b.Dx()]
			for x := 0; x < w; x++ {
				s := sums[4*x : 4*x+4]
				for px := row[4*x*f : min(4*(x+1)*f, len(row))]; len(px) >= 4; px = px[4:] {
					s[0] += uint32(px[0])
					s[1] += uint32(px[1])
					s[2] += uint32(px[2])
					s[3] += uint32(px[3])
				}
			}
		}
		to := out.Pix[y*out.Stride:]
		for x := 0; x < w; x++ {
			n := uint32(rows * min(f, b.Dx()-x*f))
			for c := 0; c < 4; c++ {
				to[4*x+c] = uint8((sums[4*x+c] + n/2) / n)
			}
		}
	}
	return out
}

// pngHeader is what IHDR says of a PNG.
type pngHeader struct {
	w, h              int
	depth, colorType  byte
	interlaced        bool
	channels, bitsPer int // samples a pixel, and bits a pixel
}

func (hd pngHeader) rowBytes() int { return (hd.w*hd.bitsPer + 7) / 8 }

// reducePNG reads a PNG that is not interlaced as it streams, reducing it
// by factor (reduceFactor's when factor is 0), into a premultiplied RGBA
// picture. Its rows and the reduced picture together stay within
// MaxDecodeBytes.
func reducePNG(r io.Reader, factor int) (image.Image, error) {
	br := bufio.NewReader(r)
	var sig [8]byte
	if _, err := io.ReadFull(br, sig[:]); err != nil || string(sig[:]) != "\x89PNG\r\n\x1a\n" {
		return nil, errors.New("not a PNG")
	}
	var hd pngHeader
	var palette [256][4]uint16 // premultiplied, 16 bits a sample
	var trns []byte
	for seen := false; ; {
		typ, n, data, err := pngChunk(br, 1<<20)
		if err != nil {
			return nil, err
		}
		switch typ {
		case "IHDR":
			if len(data) != 13 {
				return nil, errors.New("a short IHDR")
			}
			hd = pngHeader{w: int(binary.BigEndian.Uint32(data[0:])), h: int(binary.BigEndian.Uint32(data[4:])), depth: data[8], colorType: data[9], interlaced: data[12] != 0}
			hd.channels = map[byte]int{0: 1, 2: 3, 3: 1, 4: 2, 6: 4}[hd.colorType]
			hd.bitsPer = hd.channels * int(hd.depth)
			if hd.channels == 0 || hd.bitsPer == 0 || !validDepth(hd.colorType, hd.depth) {
				return nil, fmt.Errorf("a PNG of colour type %d at %d bits", hd.colorType, hd.depth)
			}
			if hd.interlaced {
				return nil, errors.New("an interlaced PNG is read only whole")
			}
			if hd.w <= 0 || hd.h <= 0 || int64(hd.w)*int64(hd.h) > MaxPixels {
				return nil, fmt.Errorf("a PNG of %d × %d", hd.w, hd.h)
			}
			seen = true
		case "PLTE":
			for i := 0; i+2 < len(data) && i/3 < 256; i += 3 {
				palette[i/3] = [4]uint16{uint16(data[i]) * 0x101, uint16(data[i+1]) * 0x101, uint16(data[i+2]) * 0x101, 0xffff}
			}
		case "tRNS":
			trns = data
		case "IDAT":
			if !seen {
				return nil, errors.New("IDAT before IHDR")
			}
			if hd.colorType == 3 {
				for i, a := range trns {
					if i < 256 {
						p := &palette[i]
						a16 := uint32(a) * 0x101
						p[0], p[1], p[2], p[3] = uint16(uint32(p[0])*a16/0xffff), uint16(uint32(p[1])*a16/0xffff), uint16(uint32(p[2])*a16/0xffff), uint16(a16)
					}
				}
			}
			return reduceRows(&idatReader{r: br, left: n}, hd, &palette, trns, factor)
		case "IEND":
			return nil, errors.New("no IDAT")
		}
	}
}

func validDepth(ct, d byte) bool {
	switch ct {
	case 0:
		return d == 1 || d == 2 || d == 4 || d == 8 || d == 16
	case 3:
		return d == 1 || d == 2 || d == 4 || d == 8
	default:
		return d == 8 || d == 16
	}
}

// pngChunk reads one chunk's type and length, and its data but for an
// IDAT's, which stays in the stream for idatReader.
func pngChunk(br *bufio.Reader, most int) (string, int, []byte, error) {
	var head [8]byte
	if _, err := io.ReadFull(br, head[:]); err != nil {
		return "", 0, nil, err
	}
	n, typ := int(binary.BigEndian.Uint32(head[:4])), string(head[4:])
	if typ == "IDAT" {
		return typ, n, nil, nil
	}
	if n > most {
		return "", 0, nil, fmt.Errorf("a %s chunk of %d bytes", typ, n)
	}
	data := make([]byte, n+4) // and its CRC
	if _, err := io.ReadFull(br, data); err != nil {
		return "", 0, nil, err
	}
	return typ, n, data[:n], nil
}

// idatReader reads the data of consecutive IDAT chunks as one stream.
type idatReader struct {
	r    *bufio.Reader
	left int
}

func (d *idatReader) Read(p []byte) (int, error) {
	for d.left == 0 {
		var crcAndHead [12]byte
		if _, err := io.ReadFull(d.r, crcAndHead[:]); err != nil {
			return 0, err
		}
		if string(crcAndHead[8:]) != "IDAT" {
			return 0, io.EOF
		}
		d.left = int(binary.BigEndian.Uint32(crcAndHead[4:8]))
	}
	if len(p) > d.left {
		p = p[:d.left]
	}
	n, err := d.r.Read(p)
	d.left -= n
	return n, err
}

// reduceRows inflates and unfilters the rows, adding each pixel,
// premultiplied at 16 bits, into its box.
func reduceRows(idat io.Reader, hd pngHeader, palette *[256][4]uint16, trns []byte, factor int) (image.Image, error) {
	if factor <= 0 {
		factor = reduceFactor(hd.w, hd.h)
	}
	ow, oh := (hd.w+factor-1)/factor, (hd.h+factor-1)/factor
	stride := hd.rowBytes()
	if int64(stride)*2+int64(ow)*int64(oh)*4+int64(ow)*32 > MaxDecodeBytes {
		return nil, fmt.Errorf("a PNG of %d × %d reduced by %d takes more than %d MB", hd.w, hd.h, factor, MaxDecodeBytes>>20)
	}
	zr, err := zlib.NewReader(idat)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	zb := bufio.NewReaderSize(zr, 1<<16)
	bpp := max(1, hd.bitsPer/8)
	cur, prev := make([]byte, stride+1), make([]byte, stride+1)
	sums := make([]uint64, ow*4)
	counts := make([]uint32, ow)
	out := image.NewRGBA(image.Rect(0, 0, ow, oh))
	var key [3]uint16 // tRNS's colour, for gray and RGB
	hasKey := len(trns) >= 2 && (hd.colorType == 0 || (hd.colorType == 2 && len(trns) >= 6))
	if hasKey {
		for i := range 3 {
			if 2*i+1 < len(trns) {
				key[i] = binary.BigEndian.Uint16(trns[2*i:])
			}
		}
	}
	flush := func(oy int) {
		o := out.Pix[oy*out.Stride:]
		for x := range ow {
			if c := uint64(counts[x]); c > 0 {
				for k := range 4 {
					o[x*4+k] = uint8(sums[x*4+k] / c >> 8)
				}
			}
		}
		clear(sums)
		clear(counts)
	}
	for y := 0; y < hd.h; y++ {
		if _, err := io.ReadFull(zb, cur); err != nil {
			return nil, fmt.Errorf("row %d: %w", y, err)
		}
		if err := unfilter(cur[0], cur[1:], prev[1:], bpp); err != nil {
			return nil, err
		}
		row := cur[1:]
		for x := 0; x < hd.w; x++ {
			var r, g, b, a uint32
			switch hd.colorType {
			case 0:
				v := sample(row, x, hd.depth)
				r, g, b, a = v, v, v, 0xffff
				if hasKey && uint16(rawSample(row, x, hd.depth)) == key[0] {
					a = 0
				}
			case 2:
				r, g, b, a = sample(row, 3*x, hd.depth), sample(row, 3*x+1, hd.depth), sample(row, 3*x+2, hd.depth), 0xffff
				if hasKey && uint16(rawSample(row, 3*x, hd.depth)) == key[0] && uint16(rawSample(row, 3*x+1, hd.depth)) == key[1] && uint16(rawSample(row, 3*x+2, hd.depth)) == key[2] {
					a = 0
				}
			case 3:
				p := palette[rawSample(row, x, hd.depth)&0xff]
				r, g, b, a = uint32(p[0]), uint32(p[1]), uint32(p[2]), uint32(p[3])
			case 4:
				v, al := sample(row, 2*x, hd.depth), sample(row, 2*x+1, hd.depth)
				r, g, b, a = v, v, v, al
			case 6:
				r, g, b, a = sample(row, 4*x, hd.depth), sample(row, 4*x+1, hd.depth), sample(row, 4*x+2, hd.depth), sample(row, 4*x+3, hd.depth)
			}
			if hd.colorType != 3 && a != 0xffff {
				r, g, b = r*a/0xffff, g*a/0xffff, b*a/0xffff
			}
			ox := x / factor
			s := sums[ox*4 : ox*4+4]
			s[0] += uint64(r)
			s[1] += uint64(g)
			s[2] += uint64(b)
			s[3] += uint64(a)
			counts[ox]++
		}
		if (y+1)%factor == 0 || y == hd.h-1 {
			flush(y / factor)
		}
		cur, prev = prev, cur
	}
	return out, nil
}

// rawSample is the i-th sample of a row at depth bits.
func rawSample(row []byte, i int, depth byte) uint32 {
	switch depth {
	case 16:
		return uint32(row[2*i])<<8 | uint32(row[2*i+1])
	case 8:
		return uint32(row[i])
	}
	per := 8 / int(depth)
	shift := uint(8 - int(depth)*(i%per+1))
	return uint32(row[i/per]>>shift) & (1<<depth - 1)
}

// sample is the i-th sample scaled to 16 bits.
func sample(row []byte, i int, depth byte) uint32 {
	v := rawSample(row, i, depth)
	switch depth {
	case 16:
		return v
	case 8:
		return v * 0x101
	}
	return v * 0xffff / (1<<depth - 1)
}

// unfilter undoes a row's PNG filter, against the row before it.
func unfilter(f byte, cur, prev []byte, bpp int) error {
	switch f {
	case 0:
	case 1:
		for i := bpp; i < len(cur); i++ {
			cur[i] += cur[i-bpp]
		}
	case 2:
		for i := range cur {
			cur[i] += prev[i]
		}
	case 3:
		for i := range cur {
			var left byte
			if i >= bpp {
				left = cur[i-bpp]
			}
			cur[i] += byte((int(left) + int(prev[i])) / 2)
		}
	case 4:
		for i := range cur {
			var a, c int
			if i >= bpp {
				a, c = int(cur[i-bpp]), int(prev[i-bpp])
			}
			b := int(prev[i])
			p := a + b - c
			pa, pb, pc := abs(p-a), abs(p-b), abs(p-c)
			switch {
			case pa <= pb && pa <= pc:
				cur[i] += byte(a)
			case pb <= pc:
				cur[i] += byte(b)
			default:
				cur[i] += byte(c)
			}
		}
	default:
		return fmt.Errorf("a row filter of %d", f)
	}
	return nil
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
