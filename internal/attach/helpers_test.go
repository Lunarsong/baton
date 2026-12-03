package attach_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
)

type body = map[string]any

// world is an API world with an implementer that holds the attach scope,
// another agent that holds read and write alone, and a member.
type world struct {
	*apitest.World
	t                 *testing.T
	lead, impl, plain *apitest.Client
	pat               *apitest.Client
	keys              int
}

func newWorld(t *testing.T, engine store.Engine, opts ...apitest.Option) *world {
	t.Helper()
	if os.Getenv("ATTACH_TEST_LOG") != "" {
		opts = append(opts, apitest.WithLog(os.Stderr))
	}
	w := apitest.New(t, engine, opts...)
	return &world{World: w, t: t, lead: w.Lead(),
		impl:  w.Agent("impl-1", "box-a", "implementer", apitest.WithScopes("read", "write", "attach")),
		plain: w.Agent("impl-2", "box-b", "implementer"),
		pat:   w.Human("pat", apitest.Member, apitest.PA)}
}

func (w *world) key(what string) string {
	w.keys++
	return fmt.Sprintf("test:%s:%d", what, w.keys)
}

// ticket creates a ticket in PA as lead and returns its key.
func (w *world) ticket() string {
	w.t.Helper()
	var out api.TicketCreateOut
	w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("create"), "title": "Checkout flow: wrong total",
		"summary": body{"goal": "Order totals follow the decided rule."}}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Ticket.Key
}

// upload uploads data as c, an agent's upload carrying a key.
func (w *world) upload(c *apitest.Client, ticket, name string, data []byte, meta map[string]string) *apitest.Response {
	w.t.Helper()
	form := apitest.UploadForm{Meta: meta}
	if c.Kind == "agent" {
		form.IdempotencyKey = w.key("attach")
	}
	return c.Upload(ticket, name, data, form)
}

// uploaded uploads data and returns its acknowledgement.
func (w *world) uploaded(c *apitest.Client, ticket, name string, data []byte) api.AttachmentUploadOut {
	w.t.Helper()
	var out api.AttachmentUploadOut
	w.upload(c, ticket, name, data, nil).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out
}

// count counts rows.
func (w *world) count(query string, args ...any) int {
	w.t.Helper()
	var n int
	if err := w.Store().R.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		w.t.Fatalf("%s: %v", query, err)
	}
	return n
}

// files lists the files under the data directory's blobs/, by their path
// there.
func (w *world) files() []string {
	w.t.Helper()
	root := filepath.Join(w.DataDir(), "blobs")
	var out []string
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	return out
}

// head is a workspace's event head.
func (w *world) head(ws string) int64 {
	w.t.Helper()
	var n int64
	w.Store().R.QueryRowContext(context.Background(), "SELECT event_seq FROM workspace WHERE key = ?", ws).Scan(&n)
	return n
}

// The fixtures are assembled at test time.

const home = "/home/alice/checkout/build.log"

const logText = "build started\nchecking out\n" + home + ": permission denied\n"

func picture(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{c.R, c.G + uint8(x%50), c.B + uint8(y%50), 255})
		}
	}
	return img
}

func pngBytes(t testing.TB, w, h int, chunks ...[]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, picture(w, h, color.RGBA{40, 90, 160, 255})); err != nil {
		t.Fatal(err)
	}
	enc := b.Bytes()
	out := append([]byte(nil), enc[:33]...)
	for _, c := range chunks {
		out = append(out, c...)
	}
	return append(out, enc[33:]...)
}

func pngChunk(typ string, data []byte) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.BigEndian, uint32(len(data)))
	b.WriteString(typ)
	b.Write(data)
	binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(append([]byte(typ), data...)))
	return b.Bytes()
}

func jpegBytes(t testing.TB, w, h int, segments ...[]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, picture(w, h, color.RGBA{200, 60, 30, 255}), nil); err != nil {
		t.Fatal(err)
	}
	enc := b.Bytes()
	out := append([]byte(nil), enc[:2]...)
	for _, s := range segments {
		out = append(out, s...)
	}
	return append(out, enc[2:]...)
}

func segment(marker byte, data []byte) []byte {
	out := []byte{0xFF, marker, 0, 0}
	binary.BigEndian.PutUint16(out[2:], uint16(len(data)+2))
	return append(out, data...)
}

// exifGPS is an EXIF segment holding a GPS IFD with a latitude.
func exifGPS() []byte {
	le := binary.LittleEndian
	t := []byte("II*\x00\x08\x00\x00\x00")
	// IFD0: one entry, the GPS IFD's pointer, at 26.
	t = le.AppendUint16(t, 1)
	t = append(t, 0x25, 0x88, 4, 0, 1, 0, 0, 0)
	t = le.AppendUint32(t, 26)
	t = le.AppendUint32(t, 0)
	// The GPS IFD: GPSLatitudeRef "N".
	t = le.AppendUint16(t, 1)
	t = append(t, 1, 0, 2, 0, 2, 0, 0, 0, 'N', 0, 0, 0)
	t = le.AppendUint32(t, 0)
	return segment(0xE1, append([]byte("Exif\x00\x00"), t...))
}

// exifThumbnail is an EXIF segment whose IFD1 holds a thumbnail.
func exifThumbnail() []byte {
	le := binary.LittleEndian
	t := []byte("II*\x00\x08\x00\x00\x00")
	t = le.AppendUint16(t, 0)
	t = le.AppendUint32(t, 14) // IFD1
	t = le.AppendUint16(t, 2)
	t = append(t, 0x01, 0x02, 4, 0, 1, 0, 0, 0)
	t = le.AppendUint32(t, 100)
	t = append(t, 0x02, 0x02, 4, 0, 1, 0, 0, 0)
	t = le.AppendUint32(t, 2000)
	t = le.AppendUint32(t, 0)
	return segment(0xE1, append([]byte("Exif\x00\x00"), t...))
}

func gzipped(b []byte) []byte {
	var out bytes.Buffer
	w := gzip.NewWriter(&out)
	w.Write(b)
	w.Close()
	return out.Bytes()
}
