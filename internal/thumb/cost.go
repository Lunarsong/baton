package thumb

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"

	"golang.org/x/image/webp"
)

// What a preview takes is counted from the picture's headers before
// anything is decoded, as the decoders allocate it (Go's image packages and
// golang.org/x/image): every buffer a decode makes, also one it has let go
// by its end, since the collector may not have taken it back yet. Where a
// header leaves room for more than one answer, the largest counts.

// plan is how a picture is previewed: the most bytes it takes, its
// thumbnails among them, and its decode.
type plan struct {
	bytes  int64
	decode func(r io.Reader) (image.Image, error)
}

// planFunc plans a picture from its headers. An error says it has no
// preview.
type planFunc func(src *io.SectionReader, mediaType string) (plan, error)

// planPicture counts what the picture's preview takes: its decode, and its
// scale and thumbnails.
func planPicture(src *io.SectionReader, mediaType string) (plan, error) {
	var size image.Point
	var n int64
	var err error
	pl := plan{}
	switch mediaType {
	case "image/png":
		size, n, pl.decode, err = planPNG(src)
	case "image/jpeg":
		var scans int64
		size, n, scans, err = jpegBytes(src)
		pl.decode = func(r io.Reader) (image.Image, error) {
			return jpeg.Decode(io.MultiReader(io.LimitReader(r, scans), &noAdobe{r: r}))
		}
	case "image/gif":
		size, n, err = gifBytes(src)
		pl.decode = gif.Decode
	case "image/webp":
		size, n, err = webpBytes(src)
		pl.decode = webp.Decode
	default:
		err = fmt.Errorf("no decoder for %s", mediaType)
	}
	if err != nil {
		return plan{}, err
	}
	if size.X <= 0 || size.Y <= 0 {
		return plan{}, fmt.Errorf("a %d × %d picture", size.X, size.Y)
	}
	if !Previewable(size.X, size.Y) && !guardDecodeBytes.Off() {
		return plan{}, fmt.Errorf("a %d × %d picture, past %d pixels or a side of %d", size.X, size.Y, MaxPixels, MaxSide)
	}
	pl.bytes = n + drawBytes(size)
	return pl, nil
}

// fixedBytes is what a preview takes besides its pixels: the decoders'
// tables and buffers and the PNG encoder's.
const fixedBytes = 4 << 20

// drawBytes is what the scale and the thumbnails of a picture of this size
// take: a row and its weights, both thumbnails, each turned upright in a
// copy, and their PNGs with the room they grow by.
func drawBytes(size image.Point) int64 {
	l, s := fit(size, Large), fit(size, Small)
	out := 4 * (area(l) + area(s))
	return fixedBytes + 48*int64(size.X) + 2*out + 4*out
}

func area(p image.Point) int64 { return int64(p.X) * int64(p.Y) }

// wholePNG is the most a PNG's decode may take for it to be decoded whole;
// one past it is read row by row (rows.go), unless it is interlaced.
const wholePNG = 32 << 20

// planPNG plans a PNG from IHDR, its first chunk.
func planPNG(src io.ReaderAt) (image.Point, int64, func(io.Reader) (image.Image, error), error) {
	var b [33]byte
	if _, err := src.ReadAt(b[:], 0); err != nil && err != io.EOF {
		return image.Point{}, 0, nil, err
	}
	if string(b[:16]) != "\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR" {
		return image.Point{}, 0, nil, errors.New("not a PNG")
	}
	w, h := binary.BigEndian.Uint32(b[16:]), binary.BigEndian.Uint32(b[20:])
	if w > 1<<31-1 || h > 1<<31-1 {
		return image.Point{}, 0, nil, fmt.Errorf("a PNG of %d × %d", w, h)
	}
	hd := pngHeader{w: int(w), h: int(h), depth: b[24], colorType: b[25], interlaced: b[28] != 0}
	hd.channels = pngChannels[hd.colorType]
	hd.bitsPer = hd.channels * int(hd.depth)
	size := image.Pt(hd.w, hd.h)
	n := pngBytes(hd)
	if n <= wholePNG || hd.interlaced || guardStreamRows.Off() {
		return size, n + chunkBytes(src), png.Decode, nil
	}
	return size, rowsBytes(hd, reduceFactor(hd.w, hd.h)), func(r io.Reader) (image.Image, error) { return reducePNG(r, 0) }, nil
}

// pngBytes is what png.Decode allocates: the picture, twice over when it is
// interlaced, as each pass is decoded into one of its own, and two rows a
// pass. A colour marked transparent makes grey and RGB four samples a
// pixel; IHDR does not tell, so it counts.
func pngBytes(hd pngHeader) int64 {
	per := int64(4)
	switch {
	case hd.colorType == 3:
		per = 1
	case hd.depth == 16:
		per = 8
	}
	n := int64(hd.w) * int64(hd.h) * per
	rows := 2 * (int64(hd.w)*int64(hd.bitsPer)/8 + 16)
	if hd.interlaced {
		return 2*n + 3*rows
	}
	return n + rows
}

// chunkBytes is what png.Decode allocates for a PNG's chunks: 4 KB for each
// it passes over, an empty one too. It stops counting past Budget.
func chunkBytes(src io.ReaderAt) (n int64) {
	var b [8]byte
	for at := int64(8); n <= Budget && string(b[4:]) != "IEND"; at += 12 + int64(binary.BigEndian.Uint32(b[:])) {
		if _, err := src.ReadAt(b[:], at); err != nil {
			break
		}
		n += 4 << 10
	}
	return n
}

// rowsBytes is what reducePNG allocates: two rows, the sums of a row of
// boxes and the reduced picture.
func rowsBytes(hd pngHeader, factor int) int64 {
	ow, oh := int64((hd.w+factor-1)/factor), int64((hd.h+factor-1)/factor)
	return 2*int64(hd.rowBytes()+1) + ow*oh*4 + ow*36
}

// gifBytes is what gif.Decode allocates for the first frame, which no
// frame's bounds let pass the screen's: its pixels, twice over, as an
// interlaced one is put in order in a copy.
func gifBytes(src io.ReaderAt) (image.Point, int64, error) {
	var b [10]byte
	if _, err := src.ReadAt(b[:], 0); err != nil {
		return image.Point{}, 0, err
	}
	size := image.Pt(int(binary.LittleEndian.Uint16(b[6:])), int(binary.LittleEndian.Uint16(b[8:])))
	return size, 2 * area(size), nil
}

// walk reads a file from its start and knows how far it is.
type walk struct {
	r  *bufio.Reader
	at int64
}

func (w *walk) byte() (byte, error) {
	b, err := w.r.ReadByte()
	if err == nil {
		w.at++
	}
	return b, err
}

func (w *walk) full(b []byte) error {
	n, err := io.ReadFull(w.r, b)
	w.at += int64(n)
	return err
}

func (w *walk) skip(n int64) error {
	m, err := io.CopyN(io.Discard, w.r, n)
	w.at += m
	return err
}

// jpegBytes is what jpeg.Decode allocates, from the frame header, and
// where the scans begin. It reads marker by marker as the decoder does.
func jpegBytes(src *io.SectionReader) (size image.Point, n, scans int64, err error) {
	w := &walk{r: bufio.NewReader(io.NewSectionReader(src, 0, src.Size()))}
	var b [18]byte
	if err := w.full(b[:2]); err != nil || b[0] != 0xff || b[1] != 0xd8 {
		return size, 0, 0, errors.New("not a JPEG")
	}
	var frame []byte
	progressive, adobeRGB := false, false
	for {
		if err := w.full(b[:2]); err != nil {
			return size, 0, 0, err
		}
		for b[0] != 0xff { // bytes between segments are passed over
			b[0] = b[1]
			if b[1], err = w.byte(); err != nil {
				return size, 0, 0, err
			}
		}
		m := b[1]
		if m == 0 {
			continue
		}
		for m == 0xff {
			if m, err = w.byte(); err != nil {
				return size, 0, 0, err
			}
		}
		if m == 0xd9 {
			return size, 0, 0, errors.New("a JPEG with no picture")
		}
		if m >= 0xd0 && m <= 0xd7 { // a restart marker, which has no length
			continue
		}
		if err := w.full(b[:2]); err != nil {
			return size, 0, 0, err
		}
		left := int64(binary.BigEndian.Uint16(b[:])) - 2
		if left < 0 {
			return size, 0, 0, errors.New("a short JPEG segment")
		}
		switch m {
		case 0xc0, 0xc1, 0xc2:
			if frame != nil || left != 9 && left != 15 && left != 18 {
				return size, 0, 0, errors.New("a JPEG frame header the decoder does not read")
			}
			frame = make([]byte, left)
			if err := w.full(frame); err != nil {
				return size, 0, 0, err
			}
			progressive, left = m == 0xc2, 0
		case 0xda:
			if frame == nil {
				return size, 0, 0, errors.New("a JPEG scan before its frame")
			}
			size, n, err = jpegFrameBytes(frame, progressive, adobeRGB)
			return size, n, w.at, err
		case 0xee:
			if left >= 12 {
				if err := w.full(b[:12]); err != nil {
					return size, 0, 0, err
				}
				adobeRGB = adobeRGB || string(b[:5]) == "Adobe" && b[11] == 0
				left -= 12
			}
		}
		if err := w.skip(left); err != nil {
			return size, 0, 0, err
		}
	}
}

// jpegFrameBytes is what a JPEG of this frame header takes: each
// component's plane in whole blocks, at the subsampling the decoder holds
// it in; a progressive one's coefficients, 64 of four bytes a block; and
// four bytes a pixel for RGB and CMYK, which are copied into a picture.
func jpegFrameBytes(f []byte, progressive, adobeRGB bool) (image.Point, int64, error) {
	size := image.Pt(int(binary.BigEndian.Uint16(f[3:])), int(binary.BigEndian.Uint16(f[1:])))
	type comp struct{ h, v int64 }
	comps := make([]comp, 0, 4)
	var most comp
	for c := f[6:]; len(c) >= 3; c = c[3:] {
		k := comp{int64(c[1] >> 4), int64(c[1] & 15)}
		for _, s := range []int64{k.h, k.v} {
			if s != 1 && s != 2 && s != 4 {
				return size, 0, errors.New("a JPEG subsampling the decoder does not read")
			}
		}
		if len(f) == 9 { // grey: one block at a time, whatever it says
			k = comp{1, 1}
		}
		comps = append(comps, k)
		most = comp{max(most.h, k.h), max(most.v, k.v)}
	}
	mx, my := (int64(size.X)+8*most.h-1)/(8*most.h), (int64(size.Y)+8*most.v-1)/(8*most.v)
	whole := mx * my * 64 * most.h * most.v
	n := whole // the first component's plane is never smaller
	if len(comps) > 1 {
		chroma := whole / (most.h / comps[1].h) / (most.v / comps[1].v)
		if comps[1] != comps[2] || comps[0] != most || most.v/comps[1].v == 4 {
			chroma = whole // held at full size
		}
		n += 2 * chroma
	}
	if len(comps) == 4 {
		n += mx * my * 64 * comps[3].h * comps[3].v
	}
	if progressive {
		for _, k := range comps {
			n += mx * my * k.h * k.v * 64 * 4
		}
	}
	if len(comps) == 4 || len(comps) == 3 && (adobeRGB || f[6] == 'R' && f[9] == 'G' && f[12] == 'B') {
		n += 4 * area(size)
	}
	return size, n, nil
}

// noAdobe reads a JPEG's scans and ends at an Adobe marker among them: it
// would make the decoder copy the picture into RGB, which jpegBytes read
// too early to count. Coded data never holds the marker's two bytes.
type noAdobe struct {
	r    io.Reader
	last byte
	done bool
}

func (a *noAdobe) Read(p []byte) (int, error) {
	if a.done && !guardDecodeBytes.Off() {
		return 0, errors.New("an Adobe marker after a JPEG's scans begin")
	}
	n, err := a.r.Read(p)
	for i, b := range p[:n] {
		if a.last == 0xff && b == 0xee && !guardDecodeBytes.Off() {
			a.done = true
			if i == 0 {
				return a.Read(p)
			}
			return i, nil
		}
		a.last = b
	}
	return n, err
}

// webpBytes is what webp.Decode allocates, chunk by chunk. A chunk that
// says it is longer than the file is refused: some are allocated whole
// before they are read.
func webpBytes(src *io.SectionReader) (size image.Point, n int64, err error) {
	var b [18]byte
	if _, err := src.ReadAt(b[:12], 0); err != nil || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return size, 0, errors.New("not a WebP")
	}
	alpha := false
	for at := int64(12); ; {
		if _, err := src.ReadAt(b[:8], at); err != nil {
			return size, 0, err
		}
		id, long := string(b[:4]), int64(binary.LittleEndian.Uint32(b[4:]))
		at += 8
		if long > src.Size()-at {
			return size, 0, errors.New("a WebP chunk longer than its file")
		}
		head := b[:min(long, 10)]
		if _, err := src.ReadAt(head, at); err != nil && err != io.EOF {
			return size, 0, err
		}
		switch id {
		case "VP8X":
			if size != (image.Point{}) || len(head) < 10 {
				return size, 0, errors.New("a WebP header the decoder does not read")
			}
			alpha = head[0]&(1<<4) != 0
			size = image.Pt(1+int(head[4])+int(head[5])<<8+int(head[6])<<16, 1+int(head[7])+int(head[8])<<8+int(head[9])<<16)
		case "ALPH":
			if !alpha || len(head) == 0 {
				return size, 0, errors.New("a WebP alpha the decoder does not read")
			}
			alpha = false
			n += area(size)
			if head[0]&3 != 0 {
				n += vp8lBytes(size, long)
			}
		case "VP8 ":
			if len(head) < 10 || head[0]&1 != 0 || !bytes.Equal(head[3:6], []byte{0x9d, 1, 0x2a}) {
				return size, 0, errors.New("a WebP frame the decoder does not read")
			}
			frame := image.Pt(int(binary.LittleEndian.Uint16(head[6:])&0x3fff), int(binary.LittleEndian.Uint16(head[8:])&0x3fff))
			if size != (image.Point{}) && size != frame {
				return size, 0, errors.New("a WebP frame of another size than its header's")
			}
			first := int64(head[0]>>5) | int64(head[1])<<3 | int64(head[2])<<11
			blocks := int64((frame.X+15)/16) * int64((frame.Y+15)/16)
			return frame, n + blocks*(384+4) + 8*int64(frame.X) + first + long, nil
		case "VP8L":
			if len(head) < 5 || head[0] != 0x2f {
				return size, 0, errors.New("a WebP frame the decoder does not read")
			}
			bits := binary.LittleEndian.Uint32(head[1:])
			frame := image.Pt(1+int(bits&0x3fff), 1+int(bits>>14&0x3fff))
			if size != (image.Point{}) && size != frame {
				return size, 0, errors.New("a WebP frame of another size than its header's")
			}
			return frame, n + vp8lBytes(frame, long), nil
		}
		at += long + long&1
	}
}

// The code groups of a lossless WebP: how many the decoder reads at most,
// what one's five trees and their tables take at most, and the most a byte
// of the file can make of them.
const (
	vp8lGroups     = 2600
	vp8lGroupBytes = 57 << 10
	vp8lPerByte    = 5 << 10
)

// vp8lBytes is what a lossless WebP of this size takes, in a chunk of so
// many bytes: its pixels in ARGB, or, of 16 colours or fewer, two in one
// and then all of them in a second picture; its transforms and the map of
// its code groups, of a sixteenth of its pixels each; and its code groups,
// whose number no header tells.
func vp8lBytes(size image.Point, chunk int64) int64 {
	tiles := int64((size.X+3)/4) * int64((size.Y+3)/4) * 4
	half := int64((size.X+1)/2) * int64(size.Y) * 4
	return max(4*area(size), half+4*area(size)) + 3*tiles + min(vp8lGroups*vp8lGroupBytes, vp8lPerByte*chunk)
}
