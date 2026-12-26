package apitest

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"baton/internal/app"
	"baton/internal/store"
)

// reopen stops the world's server, does what is given while its data lies
// still, and starts it again at the same address.
func (w *World) reopen(t *testing.T, whileDown func() error) {
	t.Helper()
	addr := w.server.Listener.Addr().String()
	w.close()
	w.App = nil
	if err := whileDown(); err != nil {
		t.Fatal(err)
	}
	a, err := app.New(context.Background(), w.cfg, app.Options{Clock: w.Clock.Fake, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatalf("the server does not start again: %v", err)
	}
	w.App, w.store, w.registry = a, a.Deps.Store, a.Registry
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	w.server = &httptest.Server{Listener: ln, Config: &http.Server{Handler: a.Handler()}}
	w.server.Start()
}

// readerPlaces are the places three readers of one agent keep.
type readerPlaces struct {
	list       string // event.list's next_after
	seq        int64  // event.read's next_after in PA
	mark       string // and its next_mark
	since      string // needs.get's next_since
	sinceEpoch string // and its epoch
}

// TestPlacesAcrossARestore (BAT-285): a server's data is put back from an
// older backup by copying its files, and then goes on with other events
// under the numbers of those it lost. A reader whose place is among the lost
// ones is told so by every read, while its place is past the head and when
// the new events have passed it, and goes on from the head with nothing
// missed; a place older than the backup holds, and the epoch stays. Guard
// event_place_cut.
//
// It runs on SQLite, whose backup is a copy of the data directory.
// PostgreSQL's is made and put back by its own tools; what the reads compare
// is the same there, and TestPlaceInCutHistory and TestNewsPlaces run on both.
func TestPlacesAcrossARestore(t *testing.T) {
	w := New(t, store.SQLite)
	impl := w.Agent("impl-1", "box-a", "implementer")
	type page struct {
		Epoch     string `json:"epoch"`
		Restarted any    `json:"restarted"`
		NextAfter any    `json:"next_after"`
		NextMark  string `json:"next_mark"`
		NextSince string `json:"next_since"`
		Events    []struct {
			Seq       int64  `json:"seq"`
			Workspace string `json:"workspace"`
		} `json:"events"`
	}
	get := func(op string, p P) page {
		t.Helper()
		var out page
		impl.Call(op, p, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		return out
	}
	n := 0
	write := func(what string, times int) {
		t.Helper()
		for range times {
			n++
			w.Lead().Call("ticket.create", P{"ws": PA}, map[string]any{"idempotency_key": fmt.Sprintf("PA:%s:%d", what, n), "title": fmt.Sprintf("%s %d", what, n)}).WantStatus(t, http.StatusCreated)
		}
	}
	places := func() (at readerPlaces) {
		t.Helper()
		at.list = get("event.list", P{"wait": "0"}).NextAfter.(string)
		for _, place := range strings.Split(at.list, ",") {
			if in, ok := strings.CutPrefix(place, PA+":"); ok {
				seq, mark, _ := strings.Cut(in, "-")
				at.seq, _ = strconv.ParseInt(seq, 10, 64)
				at.mark = mark
			}
		}
		news := get("needs.get", P{"since": at.list})
		at.since, at.sinceEpoch = news.NextSince, news.Epoch
		if at.seq == 0 || at.mark == "" || at.since == "" || at.sinceEpoch == "" {
			t.Fatalf("no places: %+v", at)
		}
		return at
	}
	list := func(after string) page { return get("event.list", P{"after": after, "wait": "0"}) }
	read := func(seq int64, mark string) page {
		p := P{"ws": PA, "after": strconv.FormatInt(seq, 10)}
		if mark != "" {
			p["mark"] = mark
		}
		return get("event.read", p)
	}

	write("Kept", 2)
	older := places()
	write("Kept", 1)
	backup := filepath.Join(t.TempDir(), "backup")
	w.reopen(t, func() error { return os.CopyFS(backup, os.DirFS(w.dataDir)) })
	write("Lost", 4)
	lost := places()
	w.reopen(t, func() error {
		if err := os.RemoveAll(w.dataDir); err != nil {
			return err
		}
		return os.CopyFS(w.dataDir, os.DirFS(backup))
	})

	for _, passed := range []bool{false, true} {
		name := "past the head"
		if passed {
			name = "passed again"
			write("Other", 9)
		}
		now := places()
		if (lost.seq < now.seq) != passed || now.sinceEpoch != lost.sinceEpoch {
			t.Fatalf("%s: the place is at %d and the head at %d; the epoch was %s and is %s", name, lost.seq, now.seq, lost.sinceEpoch, now.sinceEpoch)
		}

		// Each read says so, and gives the head to go on from.
		l := list(lost.list)
		if fmt.Sprint(l.Restarted) != "[PA]" || len(l.Events) != 0 || l.NextAfter != now.list || l.Epoch == now.sinceEpoch {
			t.Errorf("%s: event.list: restarted %v, %d events, next_after %v, want %s, epoch %s", name, l.Restarted, len(l.Events), l.NextAfter, now.list, l.Epoch)
		}
		r := read(lost.seq, lost.mark)
		if r.Restarted != true || len(r.Events) != 0 || r.NextAfter != float64(now.seq) || r.NextMark != now.mark {
			t.Errorf("%s: event.read: restarted %v, %d events, next_after %v-%s, want %d-%s", name, r.Restarted, len(r.Events), r.NextAfter, r.NextMark, now.seq, now.mark)
		}
		if got := get("needs.get", P{"since": lost.since, "epoch": lost.sinceEpoch}); fmt.Sprint(got.Restarted) != "[PA]" || got.NextSince != now.since {
			t.Errorf("%s: needs.get: restarted %v, next_since %s, want %s", name, got.Restarted, got.NextSince, now.since)
		}
		if t.Failed() {
			return // A stream that is not refused stays open.
		}
		impl.Call("event.stream", P{"after": lost.list}, nil).WantProblem(t, http.StatusBadRequest, "validation_failed")

		// From there nothing is missed: the next event is the next read's.
		write("Next", 1)
		if on := list(l.NextAfter.(string)); on.Restarted != nil || len(on.Events) == 0 || on.Events[0].Seq != now.seq+1 || on.Epoch != now.sinceEpoch {
			t.Errorf("%s: read on from %v: %+v", name, l.NextAfter, on)
		}

		// A place older than the backup holds, and reads the events there are now.
		head := places().seq
		o := list(older.list)
		var seqs, want []int64
		for _, e := range o.Events {
			seqs = append(seqs, e.Seq)
		}
		for s := older.seq + 1; s <= head; s++ {
			want = append(want, s)
		}
		if o.Restarted != nil || !slices.Equal(seqs, want) {
			t.Errorf("%s: a place older than the backup: restarted %v, events %v, want %v", name, o.Restarted, seqs, want)
		}
		if got := get("needs.get", P{"since": older.since, "epoch": older.sinceEpoch}); got.Restarted != nil {
			t.Errorf("%s: needs.get from a place older than the backup: restarted %v", name, got.Restarted)
		}
		// A bare number says nothing of its event: it is known only past the head.
		if b := read(lost.seq, ""); (b.Restarted == true) == passed {
			t.Errorf("%s: event.read from a bare %d, the head at %d: restarted %v", name, lost.seq, head, b.Restarted)
		}
	}
}
