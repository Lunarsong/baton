package decode

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"baton/internal/lint"
)

func read(t testing.TB, b []byte, opt Options) (*File, error) {
	t.Helper()
	return Read(bytes.NewReader(b), int64(len(b)), opt)
}

func mustRead(t testing.TB, b []byte, opt Options) *File {
	t.Helper()
	f, err := read(t, b, opt)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return f
}

func wantRefusal(t testing.TB, err error, status int, limitOrRule string) *Refusal {
	t.Helper()
	r := AsRefusal(err)
	if r == nil {
		t.Fatalf("got %v, want a %d refusal (%s)", err, status, limitOrRule)
	}
	if r.Status != status || (limitOrRule != "" && r.Limit != limitOrRule && r.Rule != limitOrRule) {
		t.Fatalf("got %d %s%s at %q: %s; want %d %s", r.Status, r.Limit, r.Rule, r.Field, r.Detail, status, limitOrRule)
	}
	if r.Fix == "" || r.Field == "" {
		t.Errorf("a refusal without its field or fix: %+v", r)
	}
	return r
}

// textOf reads a Text whole.
func textOf(t testing.TB, x Text) string {
	t.Helper()
	rc, err := x.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// homeFields lints a file's fields with the default rules and returns the
// fields the home-path rule matched.
func homeFields(f *File) []string {
	var fields []lint.Field
	for _, x := range f.Fields {
		fields = append(fields, lint.Field{Name: x.Field, Value: x.Value, Class: lint.Text})
	}
	var out []string
	for _, m := range lint.Check(fields) {
		if m.Rule == "home-path" && !slices.Contains(out, m.Field) {
			out = append(out, m.Field)
		}
	}
	return out
}

const logText = "build started\nchecking out\n" + home + ": permission denied\n"

func utf16Bytes(s string, bigEndian, bom bool) []byte {
	var out []byte
	if bom {
		if bigEndian {
			out = append(out, 0xFE, 0xFF)
		} else {
			out = append(out, 0xFF, 0xFE)
		}
	}
	for _, u := range utf16.Encode([]rune(s)) {
		if bigEndian {
			out = binary.BigEndian.AppendUint16(out, u)
		} else {
			out = binary.LittleEndian.AppendUint16(out, u)
		}
	}
	return out
}

// TestReadText (guards decode_utf16, decode_charset): UTF-8, UTF-16 with
// and without its mark, and a declared charset are each read as the same
// UTF-8 text with its lines; a text that cannot be decoded, a NUL, HTML
// and SVG are refused with 415; a binary is kept unlinted only when
// unlinted binaries are on.
func TestReadText(t *testing.T) {
	cases := map[string]struct {
		b   []byte
		opt Options
	}{
		"utf-8":                  {[]byte(logText), Options{}},
		"utf-8 with its mark":    {append([]byte{0xEF, 0xBB, 0xBF}, logText...), Options{}},
		"utf-16le with its mark": {utf16Bytes(logText, false, true), Options{}},
		"utf-16be with its mark": {utf16Bytes(logText, true, true), Options{}},
		"utf-16le by its shape":  {utf16Bytes(logText, false, false), Options{}},
		"utf-16be by its shape":  {utf16Bytes(logText, true, false), Options{}},
		"declared latin-1":       {[]byte(strings.Replace(logText, "started", "d\xe9marr\xe9", 1)), Options{Charset: "iso-8859-1"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := mustRead(t, c.b, c.opt)
			// UTF-16's bytes are also linted as Latin-1.
			texts := 1
			if strings.HasPrefix(name, "utf-16") {
				texts = 2
			}
			if f.Kind != KindText || f.MediaType != "text/plain" || f.Lines != 3 || !f.Linted || len(f.Texts) != texts {
				t.Fatalf("%+v", f)
			}
			got := textOf(t, f.Texts[0])
			want := logText
			if c.opt.Charset != "" {
				want = strings.Replace(logText, "started", "démarré", 1)
			}
			if got != want {
				t.Errorf("read %q, want %q", got, want)
			}
		})
	}
	t.Run("lines without a final line break", func(t *testing.T) {
		if f := mustRead(t, []byte("one\ntwo"), Options{}); f.Lines != 2 {
			t.Errorf("lines %d", f.Lines)
		}
	})
	refused := map[string][]byte{
		"latin-1 undeclared": []byte("caf\xe9 au lait\n"),
		"a NUL":              []byte("text\x00more text\n"),
		"html":               []byte("<!DOCTYPE html><html><body><script>alert(1)</script></body></html>"),
		"svg":                []byte(`<?xml version="1.0"?><!-- drawn --><svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"binary":             {0x00, 0x01, 0x02, 0x03, 0xFF, 0xFE, 0x00, 0x00, 0x10},
		"pdf":                []byte("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n1 0 obj\x00"),
		// Review round 1, N2: markup a browser would run, behind what
		// once hid it.
		"svg with an internal subset": []byte(`<?xml version="1.0"?><!DOCTYPE svg [ <!ENTITY e "<x>"> ]><svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"xhtml behind a prolog":       []byte(`<?xml version="1.0" encoding="utf-8"?>` + "\n" + `<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Strict//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-strict.dtd"><html xmlns="http://www.w3.org/1999/xhtml"><body><script>alert(1)</script></body></html>`),
		"an ascii pdf":                []byte("%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\ntrailer << /Root 1 0 R >>\n%%EOF\n"),
	}
	for name, b := range refused {
		t.Run(name, func(t *testing.T) {
			_, err := read(t, b, Options{})
			wantRefusal(t, err, 415, "")
		})
	}
	t.Run("xml stays text", func(t *testing.T) {
		for _, b := range []string{`<?xml version="1.0"?><report><case/></report>`,
			`<?xml version="1.0"?><!DOCTYPE report [ <!ENTITY v "1.2"> ]><!-- run 7 --><report><svg-count>3</svg-count></report>`} {
			if f := mustRead(t, []byte(b), Options{}); f.Kind != KindText {
				t.Errorf("%s: %+v", b, f)
			}
		}
	})
	t.Run("an unknown charset", func(t *testing.T) {
		_, err := read(t, []byte("x"), Options{Charset: "no-such-set"})
		wantRefusal(t, err, 415, "")
	})
	t.Run("unlinted binaries", func(t *testing.T) {
		f := mustRead(t, refused["binary"], Options{UnlintedBinaries: true})
		if f.Kind != KindOther || f.Linted || f.MediaType != "application/octet-stream" {
			t.Errorf("%+v", f)
		}
		// HTML is still no text the lint reads.
		f = mustRead(t, refused["html"], Options{UnlintedBinaries: true})
		if f.Kind != KindOther || f.Linted {
			t.Errorf("html with unlinted binaries on: %+v", f)
		}
	})
}

func gzipOf(b []byte, name string) []byte {
	var out bytes.Buffer
	w := gzip.NewWriter(&out)
	w.Name = name
	w.Write(b)
	w.Close()
	return out.Bytes()
}

type zipMember struct {
	name string
	data []byte
}

func zipOf(t testing.TB, members ...zipMember) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, m := range members {
		f, err := w.Create(m.name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write(m.data)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// TestArchives (guard archive_members): a gzip's one member and a zip's
// members are read as text or as a picture's metadata, their names and
// comments too, within the caps of members, expanded size and ratio; an
// archive inside an archive, and a binary member, are refused naming the
// member.
func TestArchives(t *testing.T) {
	t.Run("gzip of a log", func(t *testing.T) {
		f := mustRead(t, gzipOf([]byte(logText), home), Options{})
		if f.Kind != KindArchive || f.MediaType != "application/gzip" || f.Inside != "1 text member" || len(f.Texts) != 1 {
			t.Fatalf("%+v", f)
		}
		if got := textOf(t, f.Texts[0]); got != logText {
			t.Errorf("member %q", got)
		}
		if h := homeFields(f); !slices.Equal(h, []string{"gzip name"}) {
			t.Errorf("home path found in %v, want the gzip's name", h)
		}
	})
	t.Run("gzip of utf-16", func(t *testing.T) {
		f := mustRead(t, gzipOf(utf16Bytes(logText, false, true), ""), Options{})
		if got := textOf(t, f.Texts[0]); got != logText {
			t.Errorf("member %q", got)
		}
	})
	t.Run("zip of a log and a picture", func(t *testing.T) {
		pic := pngWith(t, pngChunkBytes("tEXt", []byte("Comment\x00"+home)))
		f := mustRead(t, zipOf(t, zipMember{"logs/", nil}, zipMember{"logs/build.log", []byte(logText)}, zipMember{"shots/a.png", pic}), Options{})
		if f.Kind != KindArchive || f.Inside != "1 text member, 1 picture's metadata" || !f.Linted {
			t.Fatalf("%+v", f)
		}
		if len(f.Texts) != 1 || f.Texts[0].Field != "members[1]" || f.Texts[0].Name != "logs/build.log" || textOf(t, f.Texts[0]) != logText {
			t.Errorf("texts %+v", f.Texts)
		}
		if h := homeFields(f); !slices.Equal(h, []string{"members[2]: metadata: PNG tEXt Comment"}) {
			t.Errorf("home path found in %v", h)
		}
		names := 0
		for _, x := range f.Fields {
			if strings.HasSuffix(x.Field, ".name") {
				names++
			}
		}
		if names != 3 {
			t.Errorf("%d member names to lint, want 3", names)
		}
	})
	t.Run("a member's name", func(t *testing.T) {
		f := mustRead(t, zipOf(t, zipMember{"home/alice/checkout/x.log", []byte("ok\n")}, zipMember{home, []byte("ok\n")}), Options{})
		if h := homeFields(f); !slices.Equal(h, []string{"members[1].name"}) {
			t.Errorf("home path found in %v", h)
		}
	})
	t.Run("nesting", func(t *testing.T) {
		_, err := read(t, gzipOf(gzipOf([]byte(logText), ""), ""), Options{})
		wantRefusal(t, err, 415, "")
		_, err = read(t, zipOf(t, zipMember{"inner.zip", zipOf(t, zipMember{"a.txt", []byte("a\n")})}), Options{})
		r := wantRefusal(t, err, 415, "")
		if r.Field != "members[0]" {
			t.Errorf("field %q", r.Field)
		}
	})
	t.Run("a binary member", func(t *testing.T) {
		z := zipOf(t, zipMember{"a.txt", []byte("a\n")}, zipMember{"tool.bin", []byte{0, 1, 2, 3, 0, 0, 0xFF}})
		_, err := read(t, z, Options{})
		r := wantRefusal(t, err, 415, "")
		if r.Field != "members[1]" || !strings.Contains(r.Detail, "tool.bin") {
			t.Errorf("%+v", r)
		}
		f := mustRead(t, z, Options{UnlintedBinaries: true})
		if f.Linted || f.Inside != "1 text member, 1 member not linted" {
			t.Errorf("%+v", f)
		}
	})
	t.Run("ratio", func(t *testing.T) {
		_, err := read(t, gzipOf(bytes.Repeat([]byte("0\n"), 1<<19), ""), Options{})
		wantRefusal(t, err, 413, LimitArchive)
		_, err = read(t, zipOf(t, zipMember{"zeros.txt", bytes.Repeat([]byte("0\n"), 1<<19)}), Options{})
		wantRefusal(t, err, 413, LimitArchive)
	})
	t.Run("members", func(t *testing.T) {
		var ms []zipMember
		for i := 0; i <= MaxMembers; i++ {
			ms = append(ms, zipMember{fmt.Sprintf("m%d.txt", i), []byte("x\n")})
		}
		_, err := read(t, zipOf(t, ms...), Options{})
		wantRefusal(t, err, 413, LimitArchive)
	})
}

// TestImageMetadata (guards image_metadata, image_containers,
// image_location, image_embedded): every metadata container of each
// format is read for its text, so the lint finds a home path wherever it
// is written; a location refuses the picture under image-location, and a
// picture inside it under image-embedded.
func TestImageMetadata(t *testing.T) {
	xmp := xmpPacket(`xmlns:dc="http://purl.org/dc/elements/1.1/" dc:source="` + home + `"`)
	exifText := exifTIFF([]tEntry{ascii(0x010E, home), short(tagOrientation, 6)}, nil, nil, nil)
	contain := map[string]struct {
		file  []byte
		field string
	}{
		"png tEXt":              {pngWith(t, pngChunkBytes("tEXt", []byte("Comment\x00"+home))), "metadata: PNG tEXt Comment"},
		"png zTXt":              {pngWith(t, pngChunkBytes("zTXt", append([]byte("Comment\x00\x00"), deflate([]byte(home))...))), "metadata: PNG zTXt Comment"},
		"png compressed iTXt":   {pngWith(t, pngChunkBytes("iTXt", append([]byte("Source\x00\x01\x00en\x00\x00"), deflate([]byte(home))...))), "metadata: PNG iTXt Source"},
		"png iTXt XMP":          {pngWith(t, pngChunkBytes("iTXt", append([]byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00"), xmp...))), "metadata: PNG XMP"},
		"png eXIf":              {pngWith(t, pngChunkBytes("eXIf", exifText)), "metadata: PNG eXIf ImageDescription"},
		"png iCCP name":         {pngWith(t, pngChunkBytes("iCCP", append([]byte(home+"\x00\x00"), deflate(iccWithDesc("sRGB"))...))), "metadata: PNG iCCP name"},
		"png iCCP description":  {pngWith(t, pngChunkBytes("iCCP", append([]byte("icc\x00\x00"), deflate(iccWithDesc(home))...))), "metadata: PNG iCCP description"},
		"png unknown chunk":     {pngWith(t, pngChunkBytes("iDOT", append([]byte{0, 0, 0, 2, 0, 0}, home...))), "metadata: PNG iDOT"},
		"jpeg EXIF":             {jpegWith(t, segment(0xE1, append([]byte("Exif\x00\x00"), exifText...))), "metadata: EXIF ImageDescription"},
		"jpeg EXIF in Exif IFD": {jpegWith(t, segment(0xE1, append([]byte("Exif\x00\x00"), exifTIFF(nil, []tEntry{ascii(0xA430, home)}, nil, nil)...))), "metadata: EXIF CameraOwnerName"},
		"jpeg UserComment":      {jpegWith(t, segment(0xE1, append([]byte("Exif\x00\x00"), exifTIFF(nil, []tEntry{undefined(tagUserComment, append([]byte("ASCII\x00\x00\x00"), home...))}, nil, nil)...))), "metadata: EXIF UserComment"},
		"jpeg XPComment":        {jpegWith(t, segment(0xE1, append([]byte("Exif\x00\x00"), exifTIFF([]tEntry{{tag: 0x9C9C, typ: 1, count: uint32(2 * len(home)), data: utf16Bytes(home, false, false)}}, nil, nil, nil)...))), "metadata: EXIF XPComment"},
		"jpeg MakerNote":        {jpegWith(t, segment(0xE1, append([]byte("Exif\x00\x00"), exifTIFF(nil, []tEntry{undefined(tagMakerNote, append([]byte{1, 2, 3, 0}, home...))}, nil, nil)...))), "metadata: EXIF MakerNote"},
		"jpeg XMP":              {jpegWith(t, segment(0xE1, append([]byte("http://ns.adobe.com/xap/1.0/\x00"), xmp...))), "metadata: XMP"},
		"jpeg extended XMP":     {jpegWith(t, segment(0xE1, extendedXMP(xmp))), "metadata: extended XMP"},
		"jpeg ICC description":  {jpegWith(t, segment(0xE2, append([]byte("ICC_PROFILE\x00\x01\x01"), iccWithDesc(home)...))), "metadata: ICC profile description"},
		"jpeg IPTC":             {jpegWith(t, segment(0xED, iptcCaption(home))), "metadata: IPTC 2:120"},
		"jpeg comment":          {jpegWith(t, segment(0xFE, []byte(home))), "metadata: JPEG comment"},
		"jpeg unknown segment":  {jpegWith(t, segment(0xEB, append([]byte{0x4A, 0x50, 0, 0}, home...))), "metadata: JPEG APP11"},
		"gif comment":           {gifWith(t, gifExt(0xFE, []byte(home))), "metadata: GIF comment"},
		"gif plain text":        {gifWith(t, gifExt(0x01, append(make([]byte, 12), home...))), "metadata: GIF plain text"},
		"gif XMP":               {gifWith(t, append(append([]byte{0x21, 0xFF, 11}, "XMP DataXMP"...), gifMagic(xmp)...)), "metadata: GIF XMP"},
		"gif application":       {gifWith(t, gifApp("EXAMPLE01.0", []byte(home))), "metadata: GIF application EXAMPLE01.0"},
		"webp EXIF":             {webpWith(t, riffChunk("EXIF", exifText)), "metadata: WebP EXIF ImageDescription"},
		"webp XMP":              {webpWith(t, riffChunk("XMP ", xmp)), "metadata: WebP XMP"},
		"webp ICCP":             {webpWith(t, riffChunk("ICCP", iccWithDesc(home))), "metadata: WebP ICCP description"},
		"webp unknown chunk":    {webpWith(t, riffChunk("ZZZZ", []byte(home))), "metadata: WebP ZZZZ"},
		// Review round 3, S1: a segment of no known kind, and the bytes past
		// a chunk's, segment's or extension's fields.
		"jpeg reserved segment":         {jpegWith(t, segment(0xF0, []byte(home))), "metadata: JPEG segment FFF0"},
		"jpeg DQT past its tables":      {jpegWith(t, segment(0xDB, append(append([]byte{0}, bytes.Repeat([]byte{1}, 64)...), home...))), "metadata: JPEG DQT"},
		"jpeg DHT past its tables":      {jpegWith(t, segment(0xC4, append(append([]byte{0, 1}, make([]byte, 16)...), home...))), "metadata: JPEG DHT"},
		"jpeg DRI past its 2 bytes":     {jpegWith(t, segment(0xDD, append([]byte{0, 0}, home...))), "metadata: JPEG DRI"},
		"png pHYs past its 9 bytes":     {pngWith(t, pngChunkBytes("pHYs", append(make([]byte, 9), home...))), "metadata: PNG pHYs"},
		"png tIME past its 7 bytes":     {pngWith(t, pngChunkBytes("tIME", append(make([]byte, 7), home...))), "metadata: PNG tIME"},
		"png acTL past its 8 bytes":     {pngWith(t, pngChunkBytes("acTL", append([]byte{0, 0, 0, 1, 0, 0, 0, 0}, home...))), "metadata: PNG acTL"},
		"png fcTL past its 26 bytes":    {pngWith(t, pngChunkBytes("fcTL", append(make([]byte, 26), home...))), "metadata: PNG fcTL"},
		"gif graphic control past 4":    {gifWith(t, gifExt(0xF9, append(make([]byte, 4), home...))), "metadata: GIF graphic control"},
		"gif NETSCAPE2.0 past its loop": {gifWith(t, gifApp("NETSCAPE2.0", append([]byte{1, 0, 0}, home...))), "metadata: GIF application NETSCAPE2.0"},
		"webp VP8X past its 10 bytes":   {webpVP8X(t, []byte(home)), "metadata: WebP VP8X"},
		"webp ANIM past its 6 bytes":    {webpWith(t, riffChunk("ANIM", append(make([]byte, 6), home...))), "metadata: WebP ANIM"},
	}
	for name, c := range contain {
		t.Run(name, func(t *testing.T) {
			f := mustRead(t, c.file, Options{})
			if f.Kind != KindImage || f.Width == 0 || f.Height == 0 || f.Frames != 1 {
				t.Fatalf("%+v", f)
			}
			if h := homeFields(f); !slices.Equal(h, []string{c.field}) {
				t.Errorf("home path found in %v, want %q; fields %+v", h, c.field, f.Fields)
			}
		})
	}
	t.Run("orientation", func(t *testing.T) {
		if f := mustRead(t, contain["jpeg EXIF"].file, Options{}); f.Orientation != 6 || f.Width != 4 || f.Height != 3 {
			t.Errorf("%+v", f)
		}
	})
	t.Run("a macOS screenshot's chunk passes", func(t *testing.T) {
		f := mustRead(t, pngWith(t, pngChunkBytes("iDOT", []byte{0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 40, 0, 0, 0, 40})), Options{})
		if len(homeFields(f)) != 0 {
			t.Errorf("%+v", f.Fields)
		}
	})
	exif := func(ifd0, exifIFD, gps, ifd1 []tEntry) []byte {
		return segment(0xE1, append([]byte("Exif\x00\x00"), exifTIFF(ifd0, exifIFD, gps, ifd1)...))
	}
	located := map[string][]byte{
		"jpeg EXIF GPS":    jpegWith(t, exif(nil, nil, gpsPlace(), nil)),
		"png eXIf GPS":     pngWith(t, pngChunkBytes("eXIf", exifTIFF(nil, nil, gpsPlace(), nil))),
		"webp EXIF GPS":    webpWith(t, riffChunk("EXIF", exifTIFF(nil, nil, gpsPlace(), nil))),
		"jpeg XMP GPS":     jpegWith(t, segment(0xE1, append([]byte("http://ns.adobe.com/xap/1.0/\x00"), xmpPacket(`xmlns:exif="http://ns.adobe.com/exif/1.0/" exif:GPSLatitude="51,30.0N"`)...))),
		"gif XMP GPS":      gifWith(t, append(append([]byte{0x21, 0xFF, 11}, "XMP DataXMP"...), gifMagic(xmpPacket(`exif:GPSLongitude="0,7.5W"`))...)),
		"zip member's GPS": zipOf(t, zipMember{"a.jpg", jpegWith(t, exif(nil, nil, gpsPlace(), nil))}),
		// Review round 2, S2: the forms a PNG's location also takes.
		"png raw profile exif GPS": pngWith(t, pngChunkBytes("zTXt", append([]byte("Raw profile type exif\x00\x00"),
			deflate(rawProfileText("exif", append([]byte("Exif\x00\x00"), exifTIFF(nil, nil, gpsPlace(), nil)...)))...))),
		"png raw profile APP1 GPS": pngWith(t, pngChunkBytes("tEXt", append([]byte("Raw profile type APP1\x00"),
			rawProfileText("APP1", append([]byte("Exif\x00\x00"), exifTIFF(nil, nil, gpsPlace(), nil)...))...))),
		"png raw profile xmp GPS": pngWith(t, pngChunkBytes("zTXt", append([]byte("Raw profile type xmp\x00\x00"),
			deflate(rawProfileText("xmp", xmpPacket(`xmlns:exif="http://ns.adobe.com/exif/1.0/" exif:GPSLatitude="51,30.0N"`)))...))),
		"png exIf GPS":  pngWith(t, pngChunkBytes("exIf", exifTIFF(nil, nil, gpsPlace(), nil))),
		"png XMP drone": pngWith(t, pngChunkBytes("iTXt", append([]byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00"), xmpPacket(`xmlns:drone-dji="http://www.dji.com/drone-dji/1.0/" drone-dji:GpsLatitude="51.5"`)...))),
		"png tEXt XMP in UTF-16": pngWith(t, pngChunkBytes("tEXt", append([]byte("XML:com.adobe.xmp\x00"),
			utf16Bytes(string(xmpPacket(`xmlns:exif="http://ns.adobe.com/exif/1.0/" exif:GPSLongitude="0,7.5W"`)), true, false)...))),
	}
	for name, b := range located {
		t.Run(name, func(t *testing.T) {
			_, err := read(t, b, Options{})
			wantRefusal(t, err, 422, RuleLocation)
		})
	}
	t.Run("a GPS IFD with its version alone", func(t *testing.T) {
		mustRead(t, jpegWith(t, exif(nil, nil, []tEntry{{tag: 0, typ: 1, count: 4, data: []byte{2, 3, 0, 0}}}, nil)), Options{})
	})
	mpf := exifTIFF([]tEntry{long(0xB001, 2)}, nil, nil, nil)
	embedded := map[string][]byte{
		"EXIF thumbnail":         jpegWith(t, exif([]tEntry{ascii(0x010F, "Example")}, nil, nil, []tEntry{long(tagJPEGFormat, 300), long(tagJPEGLength, 1200)})),
		"MPF's further images":   jpegWith(t, segment(0xE2, append([]byte("MPF\x00"), mpf...))),
		"XMP thumbnail":          jpegWith(t, segment(0xE1, append([]byte("http://ns.adobe.com/xap/1.0/\x00"), xmpPacket(`xmlns:xmp="http://ns.adobe.com/xap/1.0/"><xmp:Thumbnails/`)...))),
		"JPEG inside MakerNote":  jpegWith(t, exif(nil, []tEntry{undefined(tagMakerNote, append([]byte("Maker\x00"), 0xFF, 0xD8, 0xFF, 0xE0, 1, 2))}, nil, nil)),
		"JPEG inside a segment":  jpegWith(t, segment(0xE5, []byte{'x', 'y', 0xFF, 0xD8, 0xFF, 0xDB, 0, 0})),
		"Photoshop thumbnail":    jpegWith(t, segment(0xED, append([]byte("Photoshop 3.0\x008BIM\x04\x0C\x00\x00\x00\x00\x00\x02"), 1, 2))),
		"JFIF thumbnail":         jpegWith(t, segment(0xE0, append([]byte("JFIF\x00\x01\x02\x00\x00\x01\x00\x01\x02\x02"), make([]byte, 12)...))),
		"PNG after the PNG":      append(pngWith(t), pngWith(t)...),
		"JPEG after the JPEG":    append(jpegWith(t), jpegWith(t)...),
		"png unknown chunk JPEG": pngWith(t, pngChunkBytes("prVW", []byte{0xFF, 0xD8, 0xFF, 0xE0})),
		// Review round 2, S1: what follows a picture's end, which a crop
		// that rewrote a file in place leaves behind.
		"the rest of a cropped PNG after IEND": append(append(pngWith(t), 0x9C, 0x13, 0x55, 0x01),
			append(pngChunkBytes("IDAT", deflate(bytes.Repeat([]byte{1, 2, 3}, 300))), pngChunkBytes("IEND", nil)...)...),
		"a JPEG's scan after EOI": append(jpegWith(t), 0xFF, 0xDA, 0x00, 0x08, 1, 2, 3, 4, 5, 6, 0x12, 0x34, 0xFF, 0xD9),
		"data after a GIF":        append(gifWith(t), "trailer data"...),
		// Review round 3, S1: a JPEG inside a segment of no known kind, and
		// data inside PNG's IEND, which holds nothing.
		"JPEG inside a reserved segment": jpegWith(t, segment(0xF0, jpegWith(t))),
		"JPEG inside IEND":               append(pngWith(t)[:len(pngWith(t))-12], pngChunkBytes("IEND", jpegWith(t))...),
		"text inside IEND":               append(pngWith(t)[:len(pngWith(t))-12], pngChunkBytes("IEND", []byte("x"))...),
		"NULs inside IEND":               append(pngWith(t)[:len(pngWith(t))-12], pngChunkBytes("IEND", make([]byte, 4))...),
	}
	for name, b := range embedded {
		t.Run(name, func(t *testing.T) {
			_, err := read(t, b, Options{})
			wantRefusal(t, err, 422, RuleEmbedded)
		})
	}
	t.Run("NULs after the picture pass", func(t *testing.T) {
		mustRead(t, append(pngWith(t), make([]byte, 600)...), Options{})
	})
	t.Run("a raw profile's text", func(t *testing.T) {
		f := mustRead(t, pngWith(t, pngChunkBytes("zTXt", append([]byte("Raw profile type exif\x00\x00"),
			deflate(rawProfileText("exif", append([]byte("Exif\x00\x00"), exifTIFF([]tEntry{ascii(0x010E, home)}, nil, nil, nil)...)))...))), Options{})
		if h := homeFields(f); !slices.Equal(h, []string{"metadata: PNG zTXt Raw profile type exif ImageDescription"}) {
			t.Errorf("home path found in %v; fields %+v", h, f.Fields)
		}
	})
}

// rawProfileText is a profile as ImageMagick writes it in a PNG text
// chunk: a line break, its name, its length, then its bytes in hex, 72
// digits a line.
func rawProfileText(kind string, data []byte) []byte {
	h := hex.EncodeToString(data)
	var b strings.Builder
	fmt.Fprintf(&b, "\n%s\n%8d\n", kind, len(data))
	for len(h) > 72 {
		b.WriteString(h[:72] + "\n")
		h = h[72:]
	}
	b.WriteString(h + "\n")
	return []byte(b.String())
}

// extendedXMP is one extended-XMP segment holding the whole packet.
func extendedXMP(x []byte) []byte {
	out := append([]byte("http://ns.adobe.com/xmp/extension/\x00"), bytes.Repeat([]byte("A"), 32)...)
	out = binary.BigEndian.AppendUint32(out, uint32(len(x)))
	out = binary.BigEndian.AppendUint32(out, 0)
	return append(out, x...)
}

// gifMagic is XMP written as a GIF's XMP application data: raw, then the
// magic trailer and the terminator.
func gifMagic(x []byte) []byte {
	out := append([]byte(nil), x...)
	out = append(out, 0x01)
	for i := 0xFF; i >= 0; i-- {
		out = append(out, byte(i))
	}
	return append(out, 0x00)
}

// TestImageBounds (guards image_bounds, image_meta_caps,
// image_frame_area): the header is read first, so a frame past 50
// megapixels, more than 100 frames, or frames summing past 100 megapixels
// are refused without reading the pixels; a zTXt that inflates past 1 MB
// is refused without inflating past the cap, and chunks together past 4
// MB are refused.
func TestImageBounds(t *testing.T) {
	// Review round 3, B1: a length a structure declares takes no more
	// memory than the file holds, here 2 GB and 4 MB declared in files of
	// under 200 bytes. No test in the package runs in parallel, so the
	// process's allocations are this read's.
	t.Run("a declared length allocates no more than the file holds", func(t *testing.T) {
		ihdr := pngWith(t)
		binary.BigEndian.PutUint32(ihdr[8:], 0x7FFFFFF0)
		text := pngWith(t, pngChunkBytes("tEXt", []byte("Comment\x00x")))
		binary.BigEndian.PutUint32(text[33:], 4_000_000)
		for name, b := range map[string][]byte{"IHDR": ihdr, "tEXt": text} {
			var before, after runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			_, err := read(t, b, Options{})
			runtime.ReadMemStats(&after)
			wantRefusal(t, err, 415, "")
			if n := after.TotalAlloc - before.TotalAlloc; n > 1<<20 {
				t.Errorf("%s: reading %d bytes allocated %d", name, len(b), n)
			}
		}
	})
	t.Run("a chunk the file holds at the metadata budget's edge takes twice its bytes", func(t *testing.T) {
		size := MaxMetadata - 200
		b := pngWith(t, pngChunkBytes("prVt", make([]byte, size)))
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		mustRead(t, b, Options{})
		runtime.ReadMemStats(&after)
		if n := after.TotalAlloc - before.TotalAlloc; n > uint64(2*size+1<<20) {
			t.Errorf("reading a chunk of %d bytes allocated %d", size, n)
		}
	})
	t.Run("a 51-megapixel frame", func(t *testing.T) {
		ihdr := make([]byte, 13)
		binary.BigEndian.PutUint32(ihdr, 10_000)
		binary.BigEndian.PutUint32(ihdr[4:], 5_100)
		ihdr[8], ihdr[9] = 8, 2
		b := append(append([]byte(nil), sigPNG...), pngChunkBytes("IHDR", ihdr)...)
		b = append(b, pngChunkBytes("IDAT", []byte{1, 2, 3})...)
		_, err := read(t, b, Options{})
		wantRefusal(t, err, 413, LimitPixels)
	})
	t.Run("101 frames", func(t *testing.T) {
		_, err := read(t, gifFrames(101, 1, 1), Options{})
		wantRefusal(t, err, 413, LimitFrames)
	})
	t.Run("frames summing past 100 megapixels", func(t *testing.T) {
		_, err := read(t, gifFrames(60, 2000, 1000), Options{})
		wantRefusal(t, err, 413, LimitFramesArea)
		f := mustRead(t, gifFrames(40, 2000, 1000), Options{})
		if f.Frames != 40 {
			t.Errorf("frames %d", f.Frames)
		}
	})
	t.Run("an animated WebP's frames", func(t *testing.T) {
		b, err := os.ReadFile("testdata/animated.webp")
		if err != nil {
			t.Fatal(err)
		}
		f := mustRead(t, b, Options{})
		if f.Frames != 2 || f.Width != 6 || f.Height != 4 {
			t.Errorf("%+v", f)
		}
	})
	t.Run("a zTXt bomb", func(t *testing.T) {
		bomb := deflate(make([]byte, 8<<20))
		_, err := read(t, pngWith(t, pngChunkBytes("zTXt", append([]byte("Comment\x00\x00"), bomb...))), Options{})
		wantRefusal(t, err, 413, LimitMetadata)
	})
	t.Run("chunks past 4 MB together", func(t *testing.T) {
		var chunks [][]byte
		for i := 0; i < 5; i++ {
			chunks = append(chunks, pngChunkBytes("tEXt", append([]byte("Comment\x00"), bytes.Repeat([]byte("words "), 150_000)...)))
		}
		_, err := read(t, pngWith(t, chunks...), Options{})
		wantRefusal(t, err, 413, LimitMetadata)
	})
	t.Run("an EXIF IFD chain that loops", func(t *testing.T) {
		tiffLoop := exifTIFF([]tEntry{ascii(0x010F, "Example")}, nil, nil, nil)
		// IFD0's next offset points back at IFD0.
		binary.LittleEndian.PutUint32(tiffLoop[8+2+12:], 8)
		f := mustRead(t, jpegWith(t, segment(0xE1, append([]byte("Exif\x00\x00"), tiffLoop...))), Options{})
		if len(f.Fields) == 0 {
			t.Error("the loop's IFD was not read once")
		}
	})
	t.Run("a segment claiming more than the file", func(t *testing.T) {
		b := jpegWith(t)
		b = append(b[:2], 0xFF, 0xE1, 0xFF, 0xF0, 'E', 'x')
		_, err := read(t, b, Options{})
		wantRefusal(t, err, 415, "")
	})
}

// gifFrames is a GIF whose logical screen is 1 × 1 and whose n frames each
// declare w × h, with a minimal image each.
func gifFrames(n, w, h int) []byte {
	b := []byte("GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xFF\xFF\xFF")
	for i := 0; i < n; i++ {
		d := []byte{0x2C, 0, 0, 0, 0, 0, 0, 0, 0, 0}
		binary.LittleEndian.PutUint16(d[5:], uint16(w))
		binary.LittleEndian.PutUint16(d[7:], uint16(h))
		b = append(b, d...)
		b = append(b, 0x02, 0x02, 0x44, 0x01, 0x00)
	}
	return append(b, 0x3B)
}

// FuzzRead: any bytes are read or refused without a panic, within the
// caps. Its seeds include the zTXt bomb, frames summing past the cap, an
// EXIF chain that loops, and a segment claiming more than the file holds.
func FuzzRead(f *testing.F) {
	t := &testing.T{}
	f.Add(pngWith(t, pngChunkBytes("zTXt", append([]byte("Comment\x00\x00"), deflate(make([]byte, 2<<20))...))))
	f.Add(gifFrames(60, 2000, 1000))
	loop := exifTIFF([]tEntry{ascii(0x010F, "Example")}, nil, nil, nil)
	binary.LittleEndian.PutUint32(loop[8+2+12:], 8)
	f.Add(jpegWith(t, segment(0xE1, append([]byte("Exif\x00\x00"), loop...))))
	f.Add(append(jpegWith(t)[:2], 0xFF, 0xE1, 0xFF, 0xF0, 'E', 'x'))
	f.Add(webpWith(t, riffChunk("XMP ", xmpPacket(`a="b"`))))
	f.Add(gzipOf([]byte(logText), "x.log"))
	f.Add(zipOf(t, zipMember{"a.txt", []byte("a\n")}))
	f.Add([]byte(logText))
	f.Fuzz(func(t *testing.T, b []byte) {
		got, err := Read(bytes.NewReader(b), int64(len(b)), Options{})
		if err == nil && got == nil {
			t.Fatal("no file and no error")
		}
		if got != nil {
			for _, x := range got.Texts {
				if rc, err := x.Open(); err == nil {
					io.Copy(io.Discard, io.LimitReader(rc, MaxExpanded+1))
					rc.Close()
				}
			}
		}
	})
}

// TestPNGFirstFrameIsIHDR: a thumbnail is made from the image IHDR
// declares, which png.Decode decodes, so a PNG's first frame is IHDR's
// size whatever its first fcTL says, and an fcTL without acTL is no frame
// (review round 1, S4).
func TestPNGFirstFrameIsIHDR(t *testing.T) {
	ihdr := func(w, h uint32, depth, colorType byte) []byte {
		b := make([]byte, 13)
		binary.BigEndian.PutUint32(b, w)
		binary.BigEndian.PutUint32(b[4:], h)
		b[8], b[9] = depth, colorType
		return pngChunkBytes("IHDR", b)
	}
	fctl := func(w, h uint32) []byte {
		b := make([]byte, 26)
		binary.BigEndian.PutUint32(b[4:], w)
		binary.BigEndian.PutUint32(b[8:], h)
		return pngChunkBytes("fcTL", b)
	}
	actl := pngChunkBytes("acTL", []byte{0, 0, 0, 1, 0, 0, 0, 0})
	whole := func(chunks ...[]byte) []byte {
		out := []byte("\x89PNG\r\n\x1a\n")
		for _, c := range chunks {
			out = append(out, c...)
		}
		return append(append(out, pngChunkBytes("IDAT", deflate(make([]byte, 16)))...), pngChunkBytes("IEND", nil)...)
	}
	for _, c := range []struct {
		name          string
		b             []byte
		first, frames int
	}{
		{"an APNG whose first fcTL is 1 × 1", whole(ihdr(7000, 7000, 16, 6), actl, fctl(1, 1)), 7000, 1},
		{"an fcTL without acTL", whole(ihdr(6000, 5000, 8, 6), fctl(1, 1)), 6000, 1},
	} {
		f, err := read(t, c.b, Options{})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if f.FirstWidth != c.first || f.Frames != c.frames {
			t.Errorf("%s: first frame %d × %d, %d frames; want %d wide, %d frame", c.name, f.FirstWidth, f.FirstHeight, f.Frames, c.first, c.frames)
		}
	}
}

// lintedHome lints every text Read returned with the default rules and
// says whether the home-path rule matched in one of them.
func lintedHome(t testing.TB, f *File) bool {
	t.Helper()
	for _, x := range f.Texts {
		rc, err := x.Open()
		if err != nil {
			t.Fatal(err)
		}
		ms, err := lint.Defaults().CheckText(x.Field, rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range ms {
			if m.Rule == "home-path" {
				return true
			}
		}
	}
	return false
}

// asciiAfterUTF16 is more than the sniffed head of UTF-16 text, its shape
// or its mark saying UTF-16, then a line of plain ASCII holding a home
// path, of an even length so that it decodes as UTF-16 without an error.
func asciiAfterUTF16(bigEndian, bom bool) []byte {
	b := utf16Bytes(strings.Repeat("ordinary log line\n", 300), bigEndian, bom)
	tail := "\n" + home + ": permission denied\n"
	if len(tail)%2 == 1 {
		tail = " " + tail
	}
	return append(b, tail...)
}

// TestTextIsTheStoredBytes (guards decode_charset_list,
// decode_replacement, decode_raw_view): what the lint reads holds what the
// stored bytes hold. A declared charset is read only when it is a
// single-byte one that keeps ASCII as it is; UTF-16 is declared only when
// its mark or shape agrees, and a byte-order mark wins over a declaration;
// bytes that decode only to U+FFFD are refused; and a UTF-16 text's bytes
// are also linted as Latin-1, so ASCII text inside it is read as written.
func TestTextIsTheStoredBytes(t *testing.T) {
	ascii := []byte(logText)
	for _, cs := range []string{"replacement", "iso-2022-kr", "hz-gb-2312", "iso-2022-jp", "shift_jis", "gbk", "gb18030", "big5", "euc-jp", "euc-kr", "x-user-defined"} {
		t.Run("declared "+cs+" refused", func(t *testing.T) {
			_, err := read(t, ascii, Options{Charset: cs})
			if r := wantRefusal(t, err, 415, ""); r != nil && r.Field != "meta.charset" {
				t.Errorf("field %q", r.Field)
			}
		})
	}
	for _, cs := range []string{"iso-8859-2", "iso-8859-15", "windows-1251", "koi8-r", "koi8-u", "macintosh", "ibm866", "windows-874", "x-mac-cyrillic"} {
		t.Run("declared "+cs+" read", func(t *testing.T) {
			if f := mustRead(t, ascii, Options{Charset: cs}); !lintedHome(t, f) {
				t.Errorf("home path not linted in %+v", f)
			}
		})
	}
	t.Run("declared utf-16 its bytes do not show", func(t *testing.T) {
		for _, cs := range []string{"utf-16le", "utf-16be", "utf-16"} {
			_, err := read(t, ascii, Options{Charset: cs})
			wantRefusal(t, err, 415, "")
		}
		_, err := read(t, utf16Bytes(logText, false, false), Options{Charset: "utf-16be"})
		wantRefusal(t, err, 415, "")
	})
	t.Run("declared utf-16 its bytes show", func(t *testing.T) {
		f := mustRead(t, utf16Bytes(logText, false, false), Options{Charset: "utf-16le"})
		if got := textOf(t, f.Texts[0]); got != logText {
			t.Errorf("read %q", got)
		}
	})
	t.Run("a byte-order mark wins over a declared charset", func(t *testing.T) {
		f := mustRead(t, utf16Bytes(logText, false, true), Options{Charset: "iso-8859-1"})
		if got := textOf(t, f.Texts[0]); got != logText {
			t.Errorf("read %q", got)
		}
	})
	refused := map[string]struct {
		b   []byte
		opt Options
	}{
		"a byte windows-874 cannot decode":   {[]byte("build \xFF started\n"), Options{Charset: "windows-874"}},
		"a byte iso-8859-8 cannot decode":    {[]byte("build \xBF started\n"), Options{Charset: "iso-8859-8"}},
		"utf-16 with an unpaired surrogate":  {append(utf16Bytes("build ", false, true), 0x00, 0xD8, 'x', 0x00), Options{}},
		"utf-16 with a low surrogate alone":  {append(utf16Bytes("build ", true, true), 0xDC, 0x00, 0x00, 'x'), Options{}},
		"utf-16 with an odd byte at its end": {append(utf16Bytes("build started\n", false, true), 'x'), Options{}},
	}
	for name, c := range refused {
		t.Run(name, func(t *testing.T) {
			_, err := read(t, c.b, c.opt)
			wantRefusal(t, err, 415, "")
		})
	}
	t.Run("utf-16 holding U+FFFD as written", func(t *testing.T) {
		f := mustRead(t, utf16Bytes("build � started\n", false, true), Options{})
		if got := textOf(t, f.Texts[0]); got != "build � started\n" {
			t.Errorf("read %q", got)
		}
	})
	views := map[string][]byte{
		"ascii after utf-16 by its shape":  asciiAfterUTF16(false, false),
		"ascii after utf-16 with its mark": asciiAfterUTF16(false, true),
		"ascii after utf-16be":             asciiAfterUTF16(true, true),
	}
	for name, b := range views {
		t.Run(name, func(t *testing.T) {
			f := mustRead(t, b, Options{})
			if !lintedHome(t, f) {
				t.Errorf("the home path after the UTF-16 text was not linted: %d texts", len(f.Texts))
			}
		})
	}
	t.Run("a utf-16 text's lines", func(t *testing.T) {
		f := mustRead(t, utf16Bytes(logText, false, true), Options{})
		if len(f.Texts) != 2 || f.Texts[1].Field != "file" {
			t.Fatalf("texts %+v", f.Texts)
		}
		ms, err := lint.Defaults().CheckText("file", strings.NewReader(textOf(t, f.Texts[1])))
		if err != nil || len(ms) != 0 {
			t.Errorf("the Latin-1 reading of ASCII in UTF-16 matched %v, %v", ms, err)
		}
		if n := strings.Count(textOf(t, f.Texts[1]), "\n"); n != 3 {
			t.Errorf("the Latin-1 reading has %d line breaks", n)
		}
	})
}
