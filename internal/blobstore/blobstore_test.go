package blobstore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/outbound"
	"baton/tools/fakes3"
)

var ctx = context.Background()

const (
	testAccess = "AKIDEXAMPLE0000000001"
	testSecret = "example-secret-key-for-the-fake-store-0001"
)

func testEnv(name string) string {
	switch name {
	case "TEST_S3_ACCESS":
		return testAccess
	case "TEST_S3_SECRET":
		return testSecret
	}
	return ""
}

// fakeS3 starts the fake store on a loopback port and returns an S3 store
// reaching it through the outbound client, its loopback range listed.
func fakeS3(t *testing.T, pathStyle bool) (Store, *fakes3.Server) {
	t.Helper()
	fake := fakes3.New(testAccess, testSecret, "", "baton")
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	host := "127.0.0.1"
	endpoint := srv.URL
	hosts := []string{host}
	if !pathStyle {
		// The bucket's host name under localhost, which the system's
		// resolver answers on most systems.
		if _, err := net.LookupHost("baton.s3.localhost"); err != nil {
			t.Skipf("this system does not resolve names under localhost: %v", err)
		}
		endpoint = "http://s3.localhost:" + u.Port()
		hosts = []string{"baton.s3.localhost"}
	}
	rt := outbound.Transport(outbound.Policy{Hosts: hosts, Allow: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}})
	st, err := S3(api.S3Config{Endpoint: endpoint, Bucket: "baton", PathStyle: pathStyle, AccessKeyEnv: "TEST_S3_ACCESS", SecretKeyEnv: "TEST_S3_SECRET"},
		rt, WithSpool(t.TempDir()), WithEnv(testEnv))
	if err != nil {
		t.Fatal(err)
	}
	return st, fake
}

// stores are the stores the conformance test runs on: disk, the fake S3
// path-style, and a real server when BATON_TEST_S3_ENDPOINT names one
// (with BATON_TEST_S3_BUCKET, and the keys in BATON_TEST_S3_ACCESS and
// BATON_TEST_S3_SECRET).
func stores(t *testing.T) map[string]Store {
	t.Helper()
	out := map[string]Store{"disk": Disk(t.TempDir())}
	s3, _ := fakeS3(t, true)
	out["fake-s3"] = s3
	if ep := os.Getenv("BATON_TEST_S3_ENDPOINT"); ep != "" {
		u, err := url.Parse(ep)
		if err != nil {
			t.Fatal(err)
		}
		p := outbound.Policy{Hosts: []string{u.Hostname()}}
		if r := os.Getenv("BATON_TEST_S3_ALLOW"); r != "" {
			p.Allow, _ = outbound.ParseRanges(strings.Split(r, ","))
		}
		real, err := S3(api.S3Config{Endpoint: ep, Bucket: os.Getenv("BATON_TEST_S3_BUCKET"), Region: os.Getenv("BATON_TEST_S3_REGION"),
			PathStyle: os.Getenv("BATON_TEST_S3_PATH_STYLE") != "", AccessKeyEnv: "BATON_TEST_S3_ACCESS", SecretKeyEnv: "BATON_TEST_S3_SECRET"},
			outbound.Transport(p), WithSpool(t.TempDir()))
		if err != nil {
			t.Fatal(err)
		}
		out["real-s3"] = real
	}
	return out
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func readAll(t *testing.T, s Store, key string) []byte {
	t.Helper()
	rc, n, err := s.Open(ctx, key)
	if err != nil {
		t.Fatalf("Open %s: %v", key, err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(b)) != n && n >= 0 {
		t.Errorf("Open %s said %d bytes, read %d", key, n, len(b))
	}
	return b
}

// TestBlobStoreConformance (guards store_promote, store_delete): each store
// stages under its cap with the file's hash, promotes idempotently,
// removing the staged copy, opens, lists and deletes, and deleting a file
// already gone succeeds.
func TestBlobStoreConformance(t *testing.T) {
	for name, s := range stores(t) {
		t.Run(name, func(t *testing.T) {
			data := bytes.Repeat([]byte("a build log line\n"), 2000)
			st, err := s.Stage(ctx, bytes.NewReader(data), int64(len(data)))
			if err != nil {
				t.Fatal(err)
			}
			if st.SHA256 != sum(data) || st.Size != int64(len(data)) || !strings.HasPrefix(st.Key, PendingPrefix) {
				t.Fatalf("staged %+v", st)
			}
			if got := readAll(t, s, st.Key); !bytes.Equal(got, data) {
				t.Fatal("the staged file reads back otherwise")
			}
			key := Key(7, st.SHA256)
			if err := s.Promote(ctx, st, key); err != nil {
				t.Fatal(err)
			}
			if _, _, err := s.Open(ctx, st.Key); !errors.Is(err, ErrNotFound) {
				t.Errorf("the staged copy after promoting: %v, want ErrNotFound", err)
			}
			if got := readAll(t, s, key); !bytes.Equal(got, data) {
				t.Fatal("the promoted file reads back otherwise")
			}
			// The same bytes again: staged, promoted to the key that holds
			// them, which keeps its file, the staged copy gone.
			var before os.FileInfo
			if d, ok := s.(*disk); ok {
				before, _ = os.Stat(d.path(key))
			}
			again, err := s.Stage(ctx, bytes.NewReader(data), int64(len(data)))
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Promote(ctx, again, key); err != nil {
				t.Fatalf("promoting to a key that holds the file: %v", err)
			}
			if _, _, err := s.Open(ctx, again.Key); !errors.Is(err, ErrNotFound) {
				t.Errorf("the second staged copy: %v, want ErrNotFound", err)
			}
			if d, ok := s.(*disk); ok {
				if after, err := os.Stat(d.path(key)); err != nil || !os.SameFile(before, after) {
					t.Errorf("promoting the same bytes again replaced the file (%v)", err)
				}
			}
			// Promoting a staged file already promoted succeeds.
			if err := s.Promote(ctx, st, key); err != nil {
				t.Errorf("promoting again: %v", err)
			}
			var listed []string
			if err := s.(Lister).List(ctx, "7/", func(o Object) error {
				listed = append(listed, o.Key)
				if o.Size != int64(len(data)) || o.Modified.IsZero() {
					t.Errorf("listed %+v", o)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(listed, key) {
				t.Errorf("listed %v, want %s", listed, key)
			}
			if err := s.(Pinger).Ping(ctx); err != nil {
				t.Errorf("Ping: %v", err)
			}
			if err := s.Delete(ctx, key); err != nil {
				t.Fatal(err)
			}
			if _, _, err := s.Open(ctx, key); !errors.Is(err, ErrNotFound) {
				t.Errorf("a deleted file: %v, want ErrNotFound", err)
			}
			if err := s.Delete(ctx, key); err != nil {
				t.Errorf("deleting a file already gone: %v", err)
			}
			// Past the cap, nothing is staged.
			if _, err := s.Stage(ctx, bytes.NewReader(data), int64(len(data))-1); !errors.Is(err, ErrTooLarge) {
				t.Errorf("past the cap: %v, want ErrTooLarge", err)
			}
			n := 0
			s.(Lister).List(ctx, PendingPrefix, func(Object) error { n++; return nil })
			if n != 0 {
				t.Errorf("%d staged files left behind", n)
			}
			// Keys outside the store's shapes.
			for _, bad := range []string{"../etc/passwd", "7/" + st.SHA256 + "/x", "pending/../7", "7/abc"} {
				if _, _, err := s.Open(ctx, bad); !errors.Is(err, ErrKey) {
					t.Errorf("Open(%q): %v, want ErrKey", bad, err)
				}
			}
			free, known, err := s.Free(ctx)
			if err != nil || (name == "disk") != known || (known && free <= 0) {
				t.Errorf("Free = %d, %v, %v", free, known, err)
			}
		})
	}
}

// TestS3ThroughOutbound (guard s3_outbound): the S3 store reaches its
// endpoint only through the outbound client: path-style and by the
// bucket's host name with its loopback range listed, refused without it,
// and every call it makes signed so the fake store, checking on its own,
// accepts it.
func TestS3ThroughOutbound(t *testing.T) {
	for _, pathStyle := range []bool{true, false} {
		if !pathStyle {
			if _, err := net.LookupHost("baton.s3.localhost"); err != nil {
				t.Logf("by the bucket's host name: skipped, since this system does not resolve names under localhost")
				continue
			}
		}
		s, fake := fakeS3(t, pathStyle)
		data := []byte("a picture's bytes")
		for range 2 {
			st, err := s.Stage(ctx, bytes.NewReader(data), 100)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Promote(ctx, st, Key(3, st.SHA256)); err != nil {
				t.Fatalf("path style %v: %v", pathStyle, err)
			}
		}
		st := Staged{SHA256: sum(data)}
		if got, ok := fake.Object("baton", Key(3, st.SHA256)); !ok || !bytes.Equal(got, data) {
			t.Errorf("path style %v: the fake holds %q", pathStyle, got)
		}
		if c := fake.Calls(); c["PUT"] != 1 {
			t.Errorf("calls %v", c)
		}
	}
	// Without its range listed, the loopback endpoint is refused.
	fake := fakes3.New(testAccess, testSecret, "", "baton")
	srv := httptest.NewServer(fake)
	defer srv.Close()
	s, err := S3(api.S3Config{Endpoint: srv.URL, Bucket: "baton", PathStyle: true, AccessKeyEnv: "TEST_S3_ACCESS", SecretKeyEnv: "TEST_S3_SECRET"},
		outbound.Transport(outbound.Policy{Hosts: []string{"127.0.0.1"}}), WithSpool(t.TempDir()), WithEnv(testEnv))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.(Pinger).Ping(ctx); !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "refused") {
		t.Errorf("a loopback endpoint without its range: %v", err)
	}
	if len(fake.Calls()) != 0 {
		t.Errorf("the fake was reached: %v", fake.Calls())
	}
	// A store built without the outbound client's transport is refused.
	if _, err := S3(api.S3Config{Endpoint: srv.URL, Bucket: "baton", AccessKeyEnv: "TEST_S3_ACCESS", SecretKeyEnv: "TEST_S3_SECRET"},
		nil, WithSpool(t.TempDir()), WithEnv(testEnv)); err == nil {
		t.Error("an S3 store without a transport")
	}
}

// TestS3Down: a store that does not answer is ErrUnavailable, and one that
// answers again is used again.
func TestS3Down(t *testing.T) {
	s, fake := fakeS3(t, true)
	fake.Down(true)
	if err := s.(Pinger).Ping(ctx); !errors.Is(err, ErrUnavailable) {
		t.Errorf("Ping with the store down: %v", err)
	}
	st, err := s.Stage(ctx, strings.NewReader("x"), 10)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Promote(ctx, st, Key(1, st.SHA256)); !errors.Is(err, ErrUnavailable) {
		t.Errorf("Promote with the store down: %v", err)
	}
	fake.Down(false)
	if err := s.Promote(ctx, st, Key(1, st.SHA256)); err != nil {
		t.Errorf("Promote once the store answers: %v", err)
	}
}

// TestS3FailureNamesNoAddress: a store that cannot be reached is
// ErrUnavailable, named by the kind of failure alone; the error, which a
// job's log line carries, names no endpoint, bucket or key (review round
// 1, N1).
func TestS3FailureNamesNoAddress(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	rt := outbound.Transport(outbound.Policy{Hosts: []string{"127.0.0.1"}, Allow: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}})
	s, err := S3(api.S3Config{Endpoint: fmt.Sprintf("http://127.0.0.1:%d", port), Bucket: "baton-bucket", PathStyle: true,
		AccessKeyEnv: "TEST_S3_ACCESS", SecretKeyEnv: "TEST_S3_SECRET"}, rt, WithSpool(t.TempDir()), WithEnv(testEnv))
	if err != nil {
		t.Fatal(err)
	}
	st, err := s.Stage(ctx, strings.NewReader("x"), 10)
	if err != nil {
		t.Fatal(err)
	}
	for what, err := range map[string]error{"Ping": s.(Pinger).Ping(ctx), "Promote": s.Promote(ctx, st, Key(1, st.SHA256))} {
		if !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "refused") {
			t.Errorf("%s with nothing listening: %v", what, err)
		}
		for _, leak := range []string{"127.0.0.1", fmt.Sprint(port), "baton-bucket", st.SHA256[:12], "http"} {
			if err != nil && strings.Contains(err.Error(), leak) {
				t.Errorf("%s's error names %q: %v", what, leak, err)
			}
		}
	}
}

// TestS3Config: the endpoint, bucket and keys a store needs.
func TestS3Config(t *testing.T) {
	ok := api.S3Config{Endpoint: "https://s3.example.org", Bucket: "baton", AccessKeyEnv: "TEST_S3_ACCESS", SecretKeyEnv: "TEST_S3_SECRET"}
	rt := http.DefaultTransport
	if _, err := S3(ok, rt, WithSpool(t.TempDir()), WithEnv(testEnv)); err != nil {
		t.Fatal(err)
	}
	for name, cfg := range map[string]func(c *api.S3Config){
		"no bucket":         func(c *api.S3Config) { c.Bucket = "" },
		"a path":            func(c *api.S3Config) { c.Endpoint = "https://s3.example.org/baton" },
		"another scheme":    func(c *api.S3Config) { c.Endpoint = "ftp://s3.example.org" },
		"user information":  func(c *api.S3Config) { c.Endpoint = "https://AKEXAMPLE:SKEXAMPLE@s3.example.org" },
		"a key and a path":  func(c *api.S3Config) { c.Endpoint = "https://AKEXAMPLE:SKEXAMPLE@s3.example.org/baton" },
		"no key variables":  func(c *api.S3Config) { c.AccessKeyEnv = "" },
		"an empty variable": func(c *api.S3Config) { c.SecretKeyEnv = "NOT_SET_ANYWHERE" },
	} {
		c := ok
		cfg(&c)
		_, err := S3(c, rt, WithSpool(t.TempDir()), WithEnv(testEnv))
		if err == nil {
			t.Errorf("%s: accepted", name)
		} else if strings.Contains(err.Error(), "KEXAMPLE") {
			// Review round 2, N1: a key in the endpoint never reaches a log.
			t.Errorf("%s: the error prints the key: %v", name, err)
		}
	}
	if _, err := S3(ok, rt, WithEnv(testEnv)); err == nil {
		t.Error("no spool: accepted")
	}
	c := ok
	c.Endpoint = "https://:9000/?X-Amz-Signature=KEXAMPLE"
	if _, err := ForInstance(t.TempDir(), "s3", c, nil); err == nil || strings.Contains(err.Error(), "KEXAMPLE") {
		t.Errorf("an endpoint with no host and a signed query: %v", err)
	}
}

// TestListingIsWhole: a listing is every file or an error, never part of
// them: a bucket's is read page by page, and one that says it goes on and
// not from where, or that is no listing, is ErrUnavailable. So is a folder
// whose files cannot be read.
func TestListingIsWhole(t *testing.T) {
	keys := []string{Key(1, strings.Repeat("a", 64)), Key(1, strings.Repeat("b", 64))}
	page := func(key, more string) string {
		return `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/">` + more +
			"<Contents><Key>" + key + "</Key><Size>3</Size><LastModified>2026-12-01T10:00:00.000Z</LastModified></Contents></ListBucketResult>"
	}
	list := func(s Store) (got []string, err error) {
		err = s.(Lister).List(ctx, "", func(o Object) error {
			got = append(got, o.Key)
			return nil
		})
		return got, err
	}
	for _, c := range []struct {
		name        string
		first, next string // the answers without a token, and with it
		whole       bool
	}{
		{"two pages", page(keys[0], "<IsTruncated>true</IsTruncated><NextContinuationToken>t1</NextContinuationToken>"),
			page(keys[1], "<IsTruncated>false</IsTruncated>"), true},
		{"a page that names no next", page(keys[0], "<IsTruncated>true</IsTruncated>"), "", false},
		{"another page's answer", "<html><body>Sign in</body></html>", "", false},
		{"a page cut short", page(keys[0], "")[:200], "", false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("continuation-token") == "t1" {
				io.WriteString(w, c.next)
				return
			}
			io.WriteString(w, c.first)
		}))
		s, err := S3(api.S3Config{Endpoint: srv.URL, Bucket: "baton", PathStyle: true, AccessKeyEnv: "TEST_S3_ACCESS", SecretKeyEnv: "TEST_S3_SECRET"},
			http.DefaultTransport, WithSpool(t.TempDir()), WithEnv(testEnv))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := list(s); c.whole && (err != nil || !slices.Equal(got, keys)) || !c.whole && !errors.Is(err, ErrUnavailable) {
			t.Errorf("%s: listed %d files, %v", c.name, len(got), err)
		}
		srv.Close()
	}

	if os.Geteuid() <= 0 {
		return // root, or Windows, reads a folder whatever its mode
	}
	dir := t.TempDir()
	folder := filepath.Join(dir, "1")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(keys[0])), []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(folder, 0o700) })
	for _, mode := range []os.FileMode{0o000, 0o400} {
		if err := os.Chmod(folder, mode); err != nil {
			t.Fatal(err)
		}
		if got, err := list(Disk(dir)); err == nil {
			t.Errorf("a folder of mode %o: listed %d files and no error", mode, len(got))
		}
	}
}

// TestSignatureV4 checks the signing against AWS's published example of a
// GET of an object with a range (the S3 API reference's "Signature
// Calculations in AWS Signature Version 4", its first example).
func TestSignatureV4(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, "https://examplebucket.s3.amazonaws.com/test.txt", nil)
	req.Header.Set("Range", "bytes=0-9")
	sign(req, "AKIAIOSFODNN7EXAMPLE", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY", "us-east-1", emptySHA256,
		time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC))
	want := "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request, " +
		"SignedHeaders=host;range;x-amz-content-sha256;x-amz-date, Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"
	if got := req.Header.Get("Authorization"); got != want {
		t.Errorf("Authorization\n got %s\nwant %s", got, want)
	}
}
