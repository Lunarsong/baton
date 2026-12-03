// Command demofiles writes the files slice 4's demo and soak upload
// (slice 4 plan, section 8), so the demo needs no image tools:
//
//	go run ./tools/demofiles --out DIR
//
// It writes, in DIR: checkout/build.log, a clean log; home.log, a log with
// a home-directory path on line 3, and home.log.gz and home-utf16.log, the
// same gzipped and in UTF-16; receipt-before.png and receipt-after.png,
// two receipts, and receipt-copy.png, the after receipt's bytes under
// another name; chunk.png, a picture whose text chunk holds the path;
// located.jpg, a photo whose EXIF records where it was taken; wrong.log, a
// log attached by mistake; and the screenshots a decision shows:
// a-desktop.png, a-phone.png, b-desktop.png, b-phone.png, look.png and
// elsewhere.png. Each picture differs from every other in its pixels.
package main

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"flag"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"unicode/utf16"
)

// home is a home-directory path, as the lint's home-path rule finds it.
const home = "/home/alice/checkout/build.log"

func main() {
	out := flag.String("out", "", "the directory to write the files in")
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "demofiles: --out is required")
		os.Exit(2)
	}
	if err := write(*out); err != nil {
		fmt.Fprintln(os.Stderr, "demofiles:", err)
		os.Exit(1)
	}
}

func write(dir string) error {
	homeLog := "build started 09:14\nchecking out 9c41e7a\n" + home + ": permission denied\nbuild failed\n"
	files := map[string][]byte{
		"checkout/build.log": []byte("build started 09:14\nchecking out 9c41e7a\ncompiling 212 packages\nbuild passed in 41 s\n"),
		"home.log":           []byte(homeLog),
		"home.log.gz":        gzipped([]byte(homeLog)),
		"home-utf16.log":     utf16LE(homeLog),
		"wrong.log":          []byte("the wrong run's log\nnothing to see\n"),
	}
	after := picture(640, 400, color.RGBA{40, 120, 70, 255}, 3)
	files["receipt-before.png"] = picture(640, 400, color.RGBA{180, 60, 40, 255}, 1)
	files["receipt-after.png"] = after
	files["receipt-copy.png"] = after
	files["chunk.png"] = withChunk(picture(320, 200, color.RGBA{90, 90, 160, 255}, 5), "tEXt", []byte("Comment\x00saved from "+home))
	located, err := photoAt(320, 200)
	if err != nil {
		return err
	}
	files["located.jpg"] = located
	for i, name := range []string{"a-desktop.png", "a-phone.png", "b-desktop.png", "b-phone.png", "look.png", "elsewhere.png"} {
		w, h := 1280, 800
		if i%2 == 1 && i < 4 {
			w, h = 390, 844
		}
		files[name] = picture(w, h, color.RGBA{uint8(30 + 35*i), uint8(200 - 25*i), uint8(90 + 20*i), 255}, 7+i)
	}
	for name, b := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(p, b, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// picture is a PNG of w × h with a band pattern seeded by n.
func picture(w, h int, c color.RGBA, n int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := c
			if (x/(16+n)+y/(24+n))%2 == 0 {
				v = color.RGBA{c.R / 2, c.G / 2, c.B / 2, 255}
			}
			img.Set(x, y, v)
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

// withChunk puts a chunk in a PNG after its header.
func withChunk(p []byte, typ string, data []byte) []byte {
	var c bytes.Buffer
	_ = binary.Write(&c, binary.BigEndian, uint32(len(data)))
	c.WriteString(typ)
	c.Write(data)
	_ = binary.Write(&c, binary.BigEndian, crc32.ChecksumIEEE(append([]byte(typ), data...)))
	out := append([]byte(nil), p[:33]...)
	out = append(out, c.Bytes()...)
	return append(out, p[33:]...)
}

// photoAt is a JPEG whose EXIF holds a GPS IFD with a latitude.
func photoAt(w, h int) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 120, 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	t := []byte("II*\x00\x08\x00\x00\x00")
	t = le.AppendUint16(t, 1)
	t = append(t, 0x25, 0x88, 4, 0, 1, 0, 0, 0)
	t = le.AppendUint32(t, 26)
	t = le.AppendUint32(t, 0)
	t = le.AppendUint16(t, 1)
	t = append(t, 1, 0, 2, 0, 2, 0, 0, 0, 'N', 0, 0, 0)
	t = le.AppendUint32(t, 0)
	seg := append([]byte("Exif\x00\x00"), t...)
	app1 := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(app1[2:], uint16(len(seg)+2))
	enc := b.Bytes()
	out := append([]byte(nil), enc[:2]...)
	out = append(out, app1...)
	out = append(out, seg...)
	return append(out, enc[2:]...), nil
}

func gzipped(b []byte) []byte {
	var out bytes.Buffer
	w := gzip.NewWriter(&out)
	_, _ = w.Write(b)
	_ = w.Close()
	return out.Bytes()
}

func utf16LE(s string) []byte {
	out := []byte{0xFF, 0xFE}
	for _, u := range utf16.Encode([]rune(s)) {
		out = binary.LittleEndian.AppendUint16(out, u)
	}
	return out
}
