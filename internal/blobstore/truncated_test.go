package blobstore

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
)

// TestPromoteReplacesTruncated: a store that holds a truncated file at a
// key replaces it when the whole file is promoted there, where it would
// otherwise answer every read with the cut bytes for good. A reader that
// has the truncated file open reads it to its end, promotes made at once
// all succeed and leave one whole file with nothing pending, and a staged
// file already gone is not taken for promoted while the key holds a file
// of another size. Guard store_promote_size.
func TestPromoteReplacesTruncated(t *testing.T) {
	for name, s := range stores(t) {
		t.Run(name, func(t *testing.T) {
			data := bytes.Repeat([]byte("a build log line\n"), 4000)
			cut := data[:len(data)/3]
			key := Key(9, sum(data))
			plant := func() {
				t.Helper()
				if err := s.Delete(ctx, key); err != nil {
					t.Fatal(err)
				}
				if err := s.(interface {
					Put(ctx context.Context, key string, r io.Reader, size int64) error
				}).Put(ctx, key, bytes.NewReader(cut), int64(len(cut))); err != nil {
					t.Fatal(err)
				}
			}
			stage := func() Staged {
				t.Helper()
				st, err := s.Stage(ctx, bytes.NewReader(data), int64(len(data)))
				if err != nil {
					t.Fatal(err)
				}
				return st
			}
			plant()
			old, _, err := s.Open(ctx, key)
			if err != nil {
				t.Fatal(err)
			}
			st := stage()
			if err := s.Promote(ctx, st, key); err != nil {
				t.Fatalf("promoting over a truncated file: %v", err)
			}
			if got := readAll(t, s, key); !bytes.Equal(got, data) {
				t.Fatalf("the key still holds %d bytes of %d", len(got), len(data))
			}
			if b, err := io.ReadAll(old); err != nil || !bytes.Equal(b, cut) {
				t.Errorf("a reader that had the truncated file open read %d bytes, %v; want its %d", len(b), err, len(cut))
			}
			old.Close()

			// The staged file is gone and the key holds a truncated one.
			plant()
			if err := s.Promote(ctx, st, key); !errors.Is(err, ErrNotFound) {
				t.Errorf("promoting a staged file that is gone over a truncated one: %v, want ErrNotFound", err)
			}

			var staged []Staged
			for range 8 {
				staged = append(staged, stage())
			}
			var wg sync.WaitGroup
			for _, st := range staged {
				wg.Add(2)
				go func() {
					defer wg.Done()
					if err := s.Promote(ctx, st, key); err != nil {
						t.Errorf("one of eight promotes at once: %v", err)
					}
				}()
				go func() {
					defer wg.Done()
					rc, _, err := s.Open(ctx, key)
					if err != nil {
						t.Errorf("a read beside the promotes: %v", err)
						return
					}
					defer rc.Close()
					if b, err := io.ReadAll(rc); err != nil || !bytes.Equal(b, data) && !bytes.Equal(b, cut) {
						t.Errorf("a read beside the promotes gave %d bytes, %v", len(b), err)
					}
				}()
			}
			wg.Wait()
			if got := readAll(t, s, key); !bytes.Equal(got, data) {
				t.Errorf("after eight promotes at once the key holds %d bytes of %d", len(got), len(data))
			}
			for _, st := range staged {
				if _, _, err := s.Open(ctx, st.Key); !errors.Is(err, ErrNotFound) {
					t.Errorf("a staged copy is left pending: %v", err)
				}
			}
		})
	}
}
