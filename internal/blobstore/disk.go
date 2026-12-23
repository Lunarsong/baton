package blobstore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Disk returns the store in dir, the data directory's blobs/: pending/
// while an upload is checked, then <workspace id>/<sha256> and its
// thumbnails beside it.
func Disk(dir string) Store { return &disk{spool{dir: dir}} }

type disk struct{ spool }

func (d *disk) Kind() string { return "disk" }

func (d *disk) Stage(ctx context.Context, r io.Reader, max int64) (Staged, error) {
	return d.stage(r, max)
}

// Promote renames the staged file to key, or, when key holds the file
// already, removes the staged copy. A file at key of another size is not
// it, such as one a restore cut short: the rename replaces it at once, so
// two promotes leave one whole file, and a reader that has the old one
// open reads it to its end. Promoting a staged file already promoted
// succeeds while key holds it whole.
func (d *disk) Promote(ctx context.Context, s Staged, key string) error {
	if !ValidKey(s.Key) || !ValidKey(key) {
		return fmt.Errorf("%w: %s to %s", ErrKey, s.Key, key)
	}
	dst := d.path(key)
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if st, err := os.Stat(dst); err == nil && holds(st.Size(), s) && !guardPromote.Off() {
		return d.remove(s.Key)
	}
	if err := os.Rename(d.path(s.Key), dst); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if st, serr := os.Stat(dst); serr == nil && holds(st.Size(), s) {
				return nil
			}
			return fmt.Errorf("%w: %s", ErrNotFound, s.Key)
		}
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return syncDir(filepath.Dir(dst))
}

// Put writes a file the server made itself, such as a thumbnail, to key.
func (d *disk) Put(ctx context.Context, key string, r io.Reader, size int64) error {
	st, err := d.stage(r, size)
	if err != nil {
		return err
	}
	return d.Promote(ctx, st, key)
}

func (d *disk) Open(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	if !ValidKey(key) {
		return nil, 0, fmt.Errorf("%w: %s", ErrKey, key)
	}
	return d.open(key)
}

func (d *disk) Delete(ctx context.Context, key string) error {
	if !ValidKey(key) {
		return fmt.Errorf("%w: %s", ErrKey, key)
	}
	return d.remove(key)
}

func (d *disk) Free(ctx context.Context) (int64, bool, error) {
	if err := os.MkdirAll(d.dir, 0o700); err != nil {
		return 0, false, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	n, err := freeBytes(d.dir)
	if err != nil {
		return 0, false, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return n, true, nil
}

func (d *disk) List(ctx context.Context, prefix string, fn func(Object) error) error {
	return d.list(prefix, fn)
}

// Ping writes and removes a file in the pending area: the store can be
// written.
func (d *disk) Ping(ctx context.Context) error {
	if err := os.MkdirAll(filepath.Join(d.dir, "pending"), 0o700); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	f, err := os.CreateTemp(filepath.Join(d.dir, "pending"), "ping-")
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}

// syncDir syncs a directory so a rename into it survives a crash.
func syncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return nil
	}
	defer f.Close()
	_ = f.Sync() // not every system syncs a directory
	return nil
}
