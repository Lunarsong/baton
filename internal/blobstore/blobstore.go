// Package blobstore keeps attachments' bytes (appendix G9; slice 4 plan,
// sections 3 and 4): on disk in the data directory's blobs/, or in an
// S3-compatible store through internal/outbound. One store serves the
// whole instance. An upload streams to pending/ under its cap and is
// hashed there; it is promoted to <workspace id>/<sha256> before its
// command commits (ruling 4); the sweep deletes what no row needs.
//
// Both stores stage on the local disk, in the data directory's
// blobs/pending/, so an upload is checked from a local file; the S3 store
// sends it to the bucket when it is promoted, outside any command.
package blobstore

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/guard"
	"baton/internal/outbound"
)

// Staged is a file streamed to the pending area: its key there, its
// SHA-256 in hexadecimal and its size in bytes.
type Staged struct {
	Key    string
	SHA256 string
	Size   int64
}

// Store is where attachments' bytes live.
type Store interface {
	// Stage streams r to the pending area, at most max bytes, hashing it.
	Stage(ctx context.Context, r io.Reader, max int64) (Staged, error)
	// Promote moves a staged file to key; promoting a key that holds the
	// same bytes already succeeds, and a file of another size there, which
	// is not them, is replaced.
	Promote(ctx context.Context, s Staged, key string) error // idempotent
	// Open returns a file's bytes and their length.
	Open(ctx context.Context, key string) (io.ReadCloser, int64, error)
	// Delete removes a file; deleting one already gone succeeds.
	Delete(ctx context.Context, key string) error
	// Free reports the bytes free where the store writes (added for
	// S4R-08); known is false for S3, where only the quota applies.
	Free(ctx context.Context) (bytes int64, known bool, err error)
}

// holds reports whether a file of size bytes at a staged file's key is that
// file: a key names its bytes' hash, so one of the same size is it.
func holds(size int64, s Staged) bool { return size == s.Size || guardSize.Off() }

// Object is one stored file as a listing names it.
type Object struct {
	Key      string
	Size     int64
	Modified time.Time
}

// Lister lists a store's files under a prefix, for the sweep and for the
// check of the stored files. Both stores implement it.
type Lister interface {
	List(ctx context.Context, prefix string, fn func(Object) error) error
}

// Pinger checks that a store answers and can be written, for /readyz.
// Both stores implement it.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Kinder names a store's kind: disk or s3.
type Kinder interface {
	Kind() string
}

// The errors a store answers, each wrapped with what failed.
var (
	// ErrNotFound is a key that holds no file.
	ErrNotFound = errors.New("blobstore: no such file")
	// ErrTooLarge is a staged file past its max.
	ErrTooLarge = errors.New("blobstore: the file is past its limit")
	// ErrUnavailable is a store that does not answer, or answers with a
	// failure of its own.
	ErrUnavailable = errors.New("blobstore: the store is unavailable")
	// ErrKey is a key outside the store's shapes.
	ErrKey = errors.New("blobstore: the key is not one the store keeps")
)

// The guards of the stores (slice 4 plan, section 7).
var (
	guardPromote    = guard.Declare("store_promote", "a promote copies over a key that holds the file already, or leaves the staged file behind")
	guardSize       = guard.Declare("store_promote_size", "a promote takes a file at its key for the one it brings whatever its size, so a truncated file stays there for good")
	guardDelete     = guard.Declare("store_delete", "a delete of a file already gone fails, so its job never finishes")
	guardS3Outbound = guard.Declare("s3_outbound", "the S3 store calls through Go's default transport, not the outbound client")
)

// PendingPrefix is the pending area's prefix.
const PendingPrefix = "pending/"

// keyPattern is the shapes of a key: pending/<hex>, or
// <workspace id>/<sha256> with an optional thumbnail suffix.
var keyPattern = regexp.MustCompile(`^(?:pending/[0-9a-f]{32}|[1-9][0-9]{0,18}/[0-9a-f]{64}(?:\.(?:400|800)\.png)?)$`)

// ValidKey reports whether key has one of the store's shapes.
func ValidKey(key string) bool { return keyPattern.MatchString(key) }

// Key is a blob's key: <workspace id>/<sha256>.
func Key(ws int64, sha string) string { return fmt.Sprintf("%d/%s", ws, sha) }

// ThumbKey is a picture's thumbnail's key, by its long side: 400 or 800.
func ThumbKey(ws int64, sha string, size int) string {
	return fmt.Sprintf("%d/%s.%d.png", ws, sha, size)
}

// spool is the local pending area both stores stage in.
type spool struct{ dir string }

// stage streams r into pending/<random> under dir, at most max bytes,
// hashing it and syncing it to disk.
func (s spool) stage(r io.Reader, max int64) (Staged, error) {
	if err := os.MkdirAll(filepath.Join(s.dir, "pending"), 0o700); err != nil {
		return Staged{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	var rnd [16]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return Staged{}, err
	}
	key := PendingPrefix + hex.EncodeToString(rnd[:])
	path := filepath.Join(s.dir, filepath.FromSlash(key))
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return Staged{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(r, max+1))
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	switch {
	case err != nil:
		os.Remove(path)
		return Staged{}, err
	case n > max:
		os.Remove(path)
		return Staged{}, fmt.Errorf("%w: more than %d bytes", ErrTooLarge, max)
	}
	return Staged{Key: key, SHA256: hex.EncodeToString(h.Sum(nil)), Size: n}, nil
}

// path is a key's file under dir.
func (s spool) path(key string) string { return filepath.Join(s.dir, filepath.FromSlash(key)) }

// open opens a local file by its key.
func (s spool) open(key string) (io.ReadCloser, int64, error) {
	f, err := os.Open(s.path(key))
	if errors.Is(err, os.ErrNotExist) {
		return nil, 0, fmt.Errorf("%w: %s", ErrNotFound, key)
	}
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return f, st.Size(), nil
}

// remove removes a local file; one already gone is removed.
func (s spool) remove(key string) error {
	err := os.Remove(s.path(key))
	if err == nil || errors.Is(err, os.ErrNotExist) && !guardDelete.Off() {
		return nil
	}
	return fmt.Errorf("%w: %v", ErrUnavailable, err)
}

// list lists the local files under prefix. A walk does not enter a folder
// that is a symbolic link, so the sweep deletes nothing behind one: what it
// names may be another server's.
func (s spool) list(prefix string, fn func(Object) error) error {
	root := s.dir
	return filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		key := filepath.ToSlash(rel)
		if !strings.HasPrefix(key, prefix) || !ValidKey(key) {
			return nil
		}
		info, err := d.Info()
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		return fn(Object{Key: key, Size: info.Size(), Modified: info.ModTime()})
	})
}

// S3 returns the S3-compatible store cfg names, reached through rt, the
// outbound client's transport, staging in the local directory WithSpool
// names (the data directory's blobs/).
func S3(cfg api.S3Config, rt http.RoundTripper, opts ...Option) (Store, error) {
	return newS3(cfg, rt, opts...)
}

// Option sets an S3 store's local parts.
type Option func(*s3Options)

type s3Options struct {
	spool string
	env   func(string) string
	now   func() time.Time
}

// WithSpool names the local directory an S3 store stages uploads in.
func WithSpool(dir string) Option { return func(o *s3Options) { o.spool = dir } }

// WithEnv reads the keys' environment variables through env (tests).
func WithEnv(env func(string) string) Option { return func(o *s3Options) { o.env = env } }

// ForInstance opens the instance's one store (slice 4 plan, ruling 13):
// "disk" (or empty) is the disk store in dir, the data directory's blobs/;
// "s3" is cfg's S3-compatible store, reached only through the outbound
// client, whose host allow-list the endpoint joins and whose ranges are
// the operator's (outbound.allow_ranges), staging in dir's pending/.
func ForInstance(dir, kind string, cfg api.S3Config, allow []netip.Prefix) (Store, error) {
	switch kind {
	case "", "disk":
		return Disk(dir), nil
	case "s3":
		u, err := url.Parse(cfg.Endpoint)
		if err != nil || u.Hostname() == "" {
			return nil, fmt.Errorf("storage endpoint %q is not an address", endpointText(cfg.Endpoint))
		}
		hosts := []string{u.Hostname()}
		if !cfg.PathStyle {
			hosts = append(hosts, cfg.Bucket+"."+u.Hostname())
		}
		return S3(cfg, outbound.Transport(outbound.Policy{Hosts: hosts, Allow: allow}), WithSpool(dir))
	}
	return nil, fmt.Errorf("storage kind %q is neither disk nor s3", kind)
}
