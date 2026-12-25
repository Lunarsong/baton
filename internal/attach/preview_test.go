package attach_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/attach"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/thumb"
)

// TestTallScreenshotPreview (guard thumb_stream_rows): a tall PNG that takes
// more than the budget decoded whole (2,600 × 13,000 at 16 bits, 270 MB) is
// acknowledged pending, not "no preview", and the job makes its thumbnails,
// 800 and 400 pixels tall (R473).
func TestTallScreenshotPreview(t *testing.T) {
	img := image.NewGray16(image.Rect(0, 0, 2600, 13000))
	for i := range img.Pix {
		img.Pix[i] = byte(i/img.Stride%7*30 + i%4*10)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	pic := b.Bytes()
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		a := w.uploaded(w.impl, pa7, "admin-page.png", pic).Attachment
		if a.State != api.AttachmentPending {
			t.Fatalf("a 34-megapixel PNG is acknowledged %q", a.State)
		}
		w.drawn(t)
		for size, want := range map[string]image.Point{"400": {80, 400}, "800": {160, 800}} {
			th := w.lead.CallQuery("attachment.thumbnail", apitest.P{"key": pa7, "id": a.ID}, map[string][]string{"size": {size}}, nil).
				WantStatus(t, http.StatusOK)
			got, err := png.Decode(bytes.NewReader(th.Body))
			if err != nil {
				t.Fatal(err)
			}
			if got.Bounds().Size() != want {
				t.Errorf("thumbnail %s: %v, want %v", size, got.Bounds().Size(), want)
			}
		}
		var after api.AttachmentGetOut
		w.lead.Call("attachment.get", apitest.P{"key": pa7, "id": a.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &after)
		if after.Attachment.State != api.AttachmentReady {
			t.Errorf("after the job: %q", after.Attachment.State)
		}
	})
}

// blobJobs runs the attach module's blob jobs once.
func (w *world) blobJobs(t *testing.T) error {
	t.Helper()
	return w.blobJobsIn(context.Background(), t)
}

func (w *world) blobJobsIn(ctx context.Context, t *testing.T) error {
	t.Helper()
	for _, m := range w.App.Modules {
		if m.Jobs == nil {
			continue
		}
		for _, j := range m.Jobs(w.App.Deps) {
			if j.Name == attach.JobBlobs {
				return j.Run(ctx)
			}
		}
	}
	t.Fatal("no module has the blob jobs")
	return nil
}

// drawn runs the blob jobs until no picture's drawing ran past its time, as
// a large one's can on a computer busy with other work.
func (w *world) drawn(t *testing.T) {
	t.Helper()
	for range attach.SlowTries + 1 {
		err := w.blobJobs(t)
		if err == nil {
			return
		}
		if !errors.Is(err, thumb.ErrSlow) {
			t.Fatal(err)
		}
		w.Advance(20 * time.Minute)
	}
	t.Fatal("the picture is too slow to draw")
}

// A picture whose drawing runs past its time, as on a computer busy with
// other work, stays on its way and is tried again later: its preview is
// late, not lost. One that is slow every time has none in the end, and is
// not tried again.
func TestSlowPreviewIsTriedAgain(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		draws, slowUntil := 0, 3
		t.Cleanup(attach.SetSlowDraws(func() bool { draws++; return draws <= slowUntil }))
		state := func(id string) string {
			var got api.AttachmentGetOut
			w.lead.Call("attachment.get", apitest.P{"key": pa7, "id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			return got.Attachment.State
		}
		a := w.uploaded(w.impl, pa7, "busy.png", pngBytes(t, 40, 30)).Attachment
		for try := 1; try <= slowUntil; try++ {
			if err := w.blobJobs(t); !errors.Is(err, thumb.ErrSlow) || draws != try {
				t.Fatalf("draw %d ran past its time: %d draws, %v", try, draws, err)
			}
			if got := state(a.ID); got != api.AttachmentPending {
				t.Fatalf("after %d slow draws: %q, want it still pending", try, got)
			}
			// Not at once: its wait doubles from a second.
			if err := w.blobJobs(t); err != nil || draws != try {
				t.Fatalf("tried again at once: %d draws after %d, %v", draws, try, err)
			}
			w.Advance(time.Duration(1<<(try-1)) * time.Second)
		}
		if err := w.blobJobs(t); err != nil || state(a.ID) != api.AttachmentReady {
			t.Fatalf("a quick draw after %d slow ones: %q, %v; want ready", slowUntil, state(a.ID), err)
		}

		draws, slowUntil = 0, 1<<30
		b := w.uploaded(w.impl, pa7, "slow.png", pngBytes(t, 41, 30)).Attachment
		for draws <= attach.SlowTries {
			if got := state(b.ID); got != api.AttachmentPending {
				t.Fatalf("after %d slow draws: %q, want it still pending", draws, got)
			}
			before := draws
			if err := w.blobJobs(t); draws != before+1 || !errors.Is(err, thumb.ErrSlow) && draws <= attach.SlowTries {
				t.Fatalf("%d draws, %v", draws, err)
			}
			w.Advance(time.Hour)
		}
		if got := state(b.ID); got != api.AttachmentNoPreview {
			t.Errorf("after %d slow draws: %q, want no preview", draws, got)
		}
		if n := draws; w.blobJobs(t) != nil || draws != n {
			t.Errorf("a picture given up on was drawn again")
		}
	})
}

// TestPreviewTurns (BAT-274; guards thumb_turns and thumb_round): many slow
// pictures of one account hold nobody else's preview, nor that account's own
// new one, though they came first and a round takes 32; and a round that has
// run its time leaves the rest as they were for the next.
func TestPreviewTurns(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		var mu sync.Mutex
		var widths []int // as drawn
		wait := time.Duration(0)
		t.Cleanup(attach.SetDrawsOf(func(width int) error {
			mu.Lock()
			widths = append(widths, width)
			mu.Unlock()
			time.Sleep(wait)
			return thumb.ErrSlow
		}))
		round := func() []int {
			t.Helper()
			widths = nil
			if err := w.blobJobs(t); !errors.Is(err, thumb.ErrSlow) {
				t.Fatalf("a round of slow pictures: %v", err)
			}
			return widths
		}
		for i := range 40 {
			w.uploaded(w.impl, pa7, "slow.png", pngBytes(t, 100+i, 30))
		}
		w.Advance(time.Second)
		w.uploaded(w.lead, pa7, "theirs.png", pngBytes(t, 300, 30))
		if got := round(); len(got) != 32 || !slices.Contains(got, 300) {
			t.Errorf("40 pictures of impl's, then one of lead's: the first round draws %v; want 32 with lead's 300", got)
		}

		w.Advance(time.Hour)
		w.uploaded(w.impl, pa7, "new.png", pngBytes(t, 400, 30))
		if got := round(); len(got) != 32 || !slices.Contains(got, 400) {
			t.Errorf("32 retries due, then a new picture of the same account: the round draws %v; want 32 with the new 400", got)
		}

		w.Advance(2 * time.Hour)
		t.Cleanup(attach.SetRoundTime(50 * time.Millisecond))
		wait = 40 * time.Millisecond
		before := w.count("SELECT SUM(attempts) FROM blob_job")
		if got := round(); len(got) == 0 || len(got) == 32 {
			t.Errorf("a round of 50 ms with pictures of 40 ms each draws %d; want some of the 32 and not all", len(got))
		} else if n := w.count("SELECT SUM(attempts) FROM blob_job") - before; n != len(got) || w.count("SELECT COUNT(*) FROM blob_job WHERE state <> 'pending'") != 0 {
			t.Errorf("a round that drew %d counts %d tries; want the rest waiting as they were", len(got), n)
		}
	})
}

// TestPreviewTurnsInAShortRound (guard thumb_first_turns): four accounts with
// slow pictures waiting take every slot past the round's time, and a fifth
// that came after them has its turn in that round all the same.
func TestPreviewTurnsInAShortRound(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		var mu sync.Mutex
		var widths []int // as drawn
		t.Cleanup(attach.SetDrawsOf(func(width int) error {
			mu.Lock()
			widths = append(widths, width)
			mu.Unlock()
			time.Sleep(60 * time.Millisecond)
			return thumb.ErrSlow
		}))
		t.Cleanup(attach.SetRoundTime(20 * time.Millisecond))
		busy := []*apitest.Client{w.lead, w.impl, w.Agent("impl-3", "box-c", "implementer", apitest.WithScopes("read", "write", "attach")),
			w.Agent("impl-4", "box-d", "implementer", apitest.WithScopes("read", "write", "attach"))}
		for i, c := range busy {
			for n := range 3 {
				w.uploaded(c, pa7, "slow.png", pngBytes(t, 100+10*i+n, 30))
			}
		}
		w.Advance(time.Second)
		w.uploaded(w.pat, pa7, "theirs.png", pngBytes(t, 300, 30))
		if err := w.blobJobs(t); !errors.Is(err, thumb.ErrSlow) {
			t.Fatalf("a round of slow pictures: %v", err)
		}
		if len(widths) != 5 || !slices.Contains(widths, 300) {
			t.Errorf("three slow pictures each of four accounts, then one of pat's: the round draws %v; want one of each, with pat's 300", widths)
		}
	})
}

// TestPreviewTheServerEndsIn (guard thumb_draw_ends): a try to draw a
// picture is on record before it begins, so one the server ends in is
// counted. After one the picture is drawn again, beside no other; after a
// second it has no preview and is not drawn at the next start. A picture
// too slow in between keeps its count, and a server stopped while it draws
// counts nothing.
func TestPreviewTheServerEndsIn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		type row struct {
			state    string
			attempts int
		}
		var mu sync.Mutex
		var seen []row // the only job's row as each draw finds it
		running, beside, draws := 0, 0, 0
		var draw func(ctx context.Context, real func() (*thumb.Thumbs, error)) (*thumb.Thumbs, error)
		t.Cleanup(attach.SetDraws(func(ctx context.Context, real func() (*thumb.Thumbs, error)) (*thumb.Thumbs, error) {
			var r row
			_ = w.Store().R.QueryRowContext(context.Background(), "SELECT state, attempts FROM blob_job ORDER BY key").Scan(&r.state, &r.attempts)
			mu.Lock()
			seen, draws, running = append(seen, r), draws+1, running+1
			beside = max(beside, running)
			mu.Unlock()
			defer func() { mu.Lock(); running--; mu.Unlock() }()
			return draw(ctx, real)
		}))
		slow := func(context.Context, func() (*thumb.Thumbs, error)) (*thumb.Thumbs, error) { return nil, thumb.ErrSlow }
		quick := func(_ context.Context, real func() (*thumb.Thumbs, error)) (*thumb.Thumbs, error) { return real() }
		state := func(id string) string {
			var got api.AttachmentGetOut
			w.lead.Call("attachment.get", apitest.P{"key": pa7, "id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			return got.Attachment.State
		}
		// ends leaves the row as the last draw found it, as a server that
		// ended in that draw does.
		ends := func() {
			t.Helper()
			r := seen[len(seen)-1]
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE blob_job SET state = ?, attempts = ?, next_at = 0", r.state, r.attempts); err != nil {
				t.Fatal(err)
			}
		}

		// Two ends, and a slow try between them.
		a := w.uploaded(w.impl, pa7, "ends.png", pngBytes(t, 40, 30)).Attachment
		draw = slow
		for i, end := range []bool{true, false, true} {
			if err := w.blobJobs(t); !errors.Is(err, thumb.ErrSlow) || draws != i+1 {
				t.Fatalf("try %d: %d draws, %v", i+1, draws, err)
			}
			if seen[i].state == "pending" {
				t.Fatalf("try %d is not on record while it draws: %+v", i+1, seen[i])
			}
			if end {
				ends()
				// Withdrawn and sent again, the same bytes keep the count.
				w.impl.Call("attachment.withdraw", apitest.P{"key": pa7, "id": a.ID}, body{"idempotency_key": w.key("withdraw")}).WantStatus(t, http.StatusOK)
				a = w.uploaded(w.impl, pa7, "again.png", pngBytes(t, 40, 30)).Attachment
			}
			w.Advance(time.Hour)
		}
		if err := w.blobJobs(t); err != nil || draws != 3 || state(a.ID) != api.AttachmentNoPreview || w.count("SELECT COUNT(*) FROM blob_job") != 0 {
			t.Fatalf("after the server ended in two tries: %d draws, %q, %v; want no preview, and no fourth draw", draws, state(a.ID), err)
		}

		// One end among others: it is drawn again, alone, and is ready.
		b := w.uploaded(w.impl, pa7, "once.png", pngBytes(t, 42, 30)).Attachment
		if err := w.blobJobs(t); !errors.Is(err, thumb.ErrSlow) {
			t.Fatal(err)
		}
		ends()
		others := []string{b.ID}
		for i := range 3 {
			others = append(others, w.uploaded(w.impl, pa7, "beside.png", pngBytes(t, 50+i, 30)).Attachment.ID)
		}
		alone := true
		draw = func(_ context.Context, real func() (*thumb.Thumbs, error)) (*thumb.Thumbs, error) {
			for range 20 {
				time.Sleep(5 * time.Millisecond)
				mu.Lock()
				again := w.count("SELECT COUNT(*) FROM blob_job WHERE state = 'ended_redraw'") > 0
				alone = alone && (!again || running == 1)
				mu.Unlock()
			}
			return real()
		}
		if err := w.blobJobs(t); err != nil || !alone {
			t.Fatalf("a picture the server ended in is drawn beside another: %v, %v", !alone, err)
		}
		for _, id := range others {
			if got := state(id); got != api.AttachmentReady {
				t.Errorf("a picture drawn after the server ended in one try: %q, want ready", got)
			}
		}

		// A server stopped while it draws, three times over.
		c := w.uploaded(w.impl, pa7, "stopped.png", pngBytes(t, 43, 30)).Attachment
		for range 3 {
			ctx, stop := context.WithCancel(context.Background())
			draw = func(ctx context.Context, _ func() (*thumb.Thumbs, error)) (*thumb.Thumbs, error) {
				stop()
				return nil, ctx.Err()
			}
			if err := w.blobJobsIn(ctx, t); !errors.Is(err, context.Canceled) {
				t.Fatalf("a stopped server: %v", err)
			}
			if n := w.count("SELECT COUNT(*) FROM blob_job WHERE state = 'pending' AND attempts = 0"); n != 1 {
				t.Fatal("a server stopped while it draws counts as one that ended")
			}
		}
		draw = quick
		if err := w.blobJobs(t); err != nil || state(c.ID) != api.AttachmentReady {
			t.Errorf("after three stops: %q, %v; want ready", state(c.ID), err)
		}
	})
}

// TestPageStillsOneAtATime: a page's preview.png is read into memory whole,
// so however many pages wait, one is read and drawn at a time.
func TestPageStillsOneAtATime(t *testing.T) {
	w := newWorld(t, store.SQLite)
	pa7 := w.ticket()
	var mu sync.Mutex
	running, most, draws := 0, 0, 0
	t.Cleanup(attach.SetDraws(func(_ context.Context, real func() (*thumb.Thumbs, error)) (*thumb.Thumbs, error) {
		mu.Lock()
		running, draws = running+1, draws+1
		most = max(most, running)
		mu.Unlock()
		time.Sleep(100 * time.Millisecond)
		mu.Lock()
		running--
		mu.Unlock()
		return real()
	}))
	for i := range 3 {
		z := pageZip(t, map[string][]byte{"index.html": []byte(pageHTML), "preview.png": pngBytes(t, 8+i, 4)})
		w.impl.Upload(pa7, "steps.zip", z, apitest.UploadForm{IdempotencyKey: w.key("page"), Kind: api.AttachmentPage}).WantStatus(t, http.StatusCreated)
	}
	w.drawn(t)
	if draws != 3 || most != 1 {
		t.Errorf("%d pages' stills drawn, %d at once; want 3, one at a time", draws, most)
	}
}
