package blobstore

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"syscall"
	"time"

	"baton/internal/api"
	"baton/internal/outbound"
)

// s3Store is an S3-compatible store: five calls of the S3 API (PUT, GET,
// HEAD and DELETE of an object, and a listing), signed with AWS's
// Signature Version 4, through the outbound client's transport. It stages
// on the local disk and sends a file to the bucket when it is promoted.
type s3Store struct {
	spool
	endpoint  *url.URL
	bucket    string
	region    string
	pathStyle bool
	access    string
	secret    string
	client    *http.Client
	now       func() time.Time
}

// emptySHA256 is the SHA-256 of no bytes, the payload hash of a call
// without a body.
const emptySHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// endpointText is an endpoint as an error may print it: its scheme and
// host, without a user name, key, path or query, so a key written in it
// never reaches a log.
func endpointText(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "(an address that does not parse)"
	}
	if u.Scheme == "" && u.Host == "" {
		return "(no scheme and host)"
	}
	return u.Scheme + "://" + u.Host
}

func newS3(cfg api.S3Config, rt http.RoundTripper, opts ...Option) (*s3Store, error) {
	o := s3Options{env: os.Getenv, now: time.Now}
	for _, f := range opts {
		f(&o)
	}
	u, err := url.Parse(cfg.Endpoint)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, fmt.Errorf("storage.endpoint %q is not an http or https address", endpointText(cfg.Endpoint))
	}
	if u.User != nil {
		return nil, fmt.Errorf("storage.endpoint %q holds a user name or key; name the keys' environment variables in storage.access_key_env and storage.secret_key_env", endpointText(cfg.Endpoint))
	}
	if strings.Trim(u.Path, "/") != "" || u.RawQuery != "" {
		return nil, fmt.Errorf("storage.endpoint %q has a path or a query; name the bucket in storage.bucket", endpointText(cfg.Endpoint))
	}
	if cfg.Bucket == "" {
		return nil, errors.New("storage.bucket is required for an S3 store")
	}
	if o.spool == "" {
		return nil, errors.New("an S3 store needs a local directory to stage uploads in")
	}
	if cfg.AccessKeyEnv == "" || cfg.SecretKeyEnv == "" {
		return nil, errors.New("storage.access_key_env and storage.secret_key_env name the environment variables holding the keys")
	}
	access, secret := o.env(cfg.AccessKeyEnv), o.env(cfg.SecretKeyEnv)
	if access == "" || secret == "" {
		return nil, fmt.Errorf("the environment variables %s and %s must hold the S3 store's keys", cfg.AccessKeyEnv, cfg.SecretKeyEnv)
	}
	region := cfg.Region
	if region == "" {
		region = "us-east-1"
	}
	if guardS3Outbound.Off() {
		rt = http.DefaultTransport
	}
	if rt == nil {
		return nil, errors.New("an S3 store needs the outbound client's transport")
	}
	client := &http.Client{Transport: rt, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &s3Store{spool: spool{dir: o.spool}, endpoint: u, bucket: cfg.Bucket, region: region, pathStyle: cfg.PathStyle,
		access: access, secret: secret, client: client, now: o.now}, nil
}

func (s *s3Store) Kind() string { return "s3" }

func (s *s3Store) Stage(ctx context.Context, r io.Reader, max int64) (Staged, error) {
	return s.stage(r, max)
}

// Promote sends the staged file to the bucket at key, signed with the
// file's SHA-256, then removes the staged copy; when the bucket holds the
// file already it sends nothing, and an object of another size at key it
// replaces, as the disk store does. A staged file already promoted is
// found at key.
func (s *s3Store) Promote(ctx context.Context, st Staged, key string) error {
	if !ValidKey(st.Key) || !ValidKey(key) || strings.HasPrefix(key, PendingPrefix) {
		return fmt.Errorf("%w: %s to %s", ErrKey, st.Key, key)
	}
	f, err := os.Open(s.path(st.Key))
	if errors.Is(err, os.ErrNotExist) {
		if size, herr := s.head(ctx, key); herr == nil && holds(size, st) {
			return nil
		}
		return fmt.Errorf("%w: %s", ErrNotFound, st.Key)
	}
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer f.Close()
	if !guardPromote.Off() {
		if size, herr := s.head(ctx, key); herr == nil && holds(size, st) {
			f.Close()
			return s.remove(st.Key)
		}
	}
	if err := s.put(ctx, key, f, st.Size, st.SHA256); err != nil {
		return err
	}
	f.Close()
	return s.remove(st.Key)
}

// Put writes a file the server made itself, such as a thumbnail, to key.
func (s *s3Store) Put(ctx context.Context, key string, r io.Reader, size int64) error {
	st, err := s.stage(r, size)
	if err != nil {
		return err
	}
	return s.Promote(ctx, st, key)
}

func (s *s3Store) Open(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	if !ValidKey(key) {
		return nil, 0, fmt.Errorf("%w: %s", ErrKey, key)
	}
	if strings.HasPrefix(key, PendingPrefix) {
		return s.open(key)
	}
	res, err := s.do(ctx, http.MethodGet, key, nil, nil, 0, emptySHA256)
	if err != nil {
		return nil, 0, err
	}
	if res.StatusCode != http.StatusOK {
		defer res.Body.Close()
		return nil, 0, s.failure(res, key)
	}
	return res.Body, res.ContentLength, nil
}

// Delete deletes an object; S3 answers 204 whether or not it was there.
func (s *s3Store) Delete(ctx context.Context, key string) error {
	if !ValidKey(key) {
		return fmt.Errorf("%w: %s", ErrKey, key)
	}
	if strings.HasPrefix(key, PendingPrefix) {
		return s.remove(key)
	}
	res, err := s.do(ctx, http.MethodDelete, key, nil, nil, 0, emptySHA256)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNoContent, res.StatusCode == http.StatusOK:
		return nil
	case res.StatusCode == http.StatusNotFound && !guardDelete.Off():
		return nil
	}
	return s.failure(res, key)
}

// Free is not known for S3, where only the workspace quota applies.
func (s *s3Store) Free(ctx context.Context) (int64, bool, error) { return 0, false, nil }

// Ping checks that the bucket answers.
func (s *s3Store) Ping(ctx context.Context) error {
	res, err := s.do(ctx, http.MethodHead, "", nil, nil, 0, emptySHA256)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return s.failure(res, "the bucket")
	}
	return nil
}

// List lists the bucket's objects under prefix, and the local pending
// area's files for pending/.
func (s *s3Store) List(ctx context.Context, prefix string, fn func(Object) error) error {
	if strings.HasPrefix(prefix, PendingPrefix) || PendingPrefix == prefix || prefix == "" {
		if err := s.list(PendingPrefix, fn); err != nil {
			return err
		}
		if strings.HasPrefix(prefix, PendingPrefix) {
			return nil
		}
	}
	token := ""
	for {
		q := url.Values{"list-type": {"2"}}
		if prefix != "" {
			q.Set("prefix", prefix)
		}
		if token != "" {
			q.Set("continuation-token", token)
		}
		res, err := s.do(ctx, http.MethodGet, "", q, nil, 0, emptySHA256)
		if err != nil {
			return err
		}
		if res.StatusCode != http.StatusOK {
			defer res.Body.Close()
			return s.failure(res, "the listing")
		}
		var page struct {
			XMLName  xml.Name `xml:"ListBucketResult"`
			Contents []struct {
				Key          string
				Size         int64
				LastModified time.Time
			}
			IsTruncated           bool
			NextContinuationToken string
		}
		err = xml.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&page)
		res.Body.Close()
		if err != nil {
			return fmt.Errorf("%w: the listing could not be read: %v", ErrUnavailable, err)
		}
		for _, c := range page.Contents {
			if !ValidKey(c.Key) {
				continue
			}
			if err := fn(Object{Key: c.Key, Size: c.Size, Modified: c.LastModified}); err != nil {
				return err
			}
		}
		if !page.IsTruncated {
			return nil
		}
		if page.NextContinuationToken == "" {
			return fmt.Errorf("%w: the listing was cut short", ErrUnavailable)
		}
		token = page.NextContinuationToken
	}
}

// head returns an object's size, or ErrNotFound.
func (s *s3Store) head(ctx context.Context, key string) (int64, error) {
	res, err := s.do(ctx, http.MethodHead, key, nil, nil, 0, emptySHA256)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 0, s.failure(res, key)
	}
	return res.ContentLength, nil
}

// put sends size bytes from body to key, signed with their SHA-256.
func (s *s3Store) put(ctx context.Context, key string, body io.Reader, size int64, sha string) error {
	res, err := s.do(ctx, http.MethodPut, key, nil, body, size, sha)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return s.failure(res, key)
	}
	return nil
}

// do sends one signed call: key "" names the bucket itself.
func (s *s3Store) do(ctx context.Context, method, key string, q url.Values, body io.Reader, size int64, payload string) (*http.Response, error) {
	u := *s.endpoint
	u.RawQuery = ""
	bucketPath := "/" + s.bucket
	if !s.pathStyle {
		u.Host = s.bucket + "." + u.Host
		bucketPath = ""
	}
	u.Path = bucketPath + "/" + key
	if key == "" && bucketPath != "" {
		u.Path = bucketPath
	}
	u.RawPath = uriEncode(u.Path, false)
	if q != nil {
		u.RawQuery = canonicalQuery(q)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.ContentLength = size
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	sign(req, s.access, s.secret, s.region, payload, s.now().UTC())
	res, err := s.client.Do(req)
	if err != nil {
		return nil, transportFailure(err)
	}
	return res, nil
}

// transportFailure is a request that got no answer, named by its kind
// alone: never the address, which the client's error carries (its URL,
// the bucket's host and the key), so a log line holds no endpoint. The
// outbound client's own refusals keep their words, which name no host.
func transportFailure(err error) error {
	for _, refusal := range []error{outbound.ErrInCommand, outbound.ErrHost, outbound.ErrAddress, outbound.ErrRedirect} {
		if errors.Is(err, refusal) {
			return fmt.Errorf("%w: %w", ErrUnavailable, refusal)
		}
	}
	var dns *net.DNSError
	var ne net.Error
	kind := "the request failed"
	switch {
	case errors.Is(err, context.Canceled):
		kind = "the request was cancelled"
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout():
		kind = "the request timed out"
	case errors.As(err, &dns):
		kind = "the store's name did not resolve"
	case errors.Is(err, syscall.ECONNREFUSED):
		kind = "the store refused the connection"
	case errors.Is(err, syscall.ECONNRESET) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF):
		kind = "the connection was cut"
	}
	return fmt.Errorf("%w: %s", ErrUnavailable, kind)
}

// failure turns an S3 answer into an error that names its status and S3's
// code, never its body or address.
func (s *s3Store) failure(res *http.Response, what string) error {
	var e struct{ Code string }
	if res.Body != nil {
		_ = xml.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&e)
	}
	if res.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%w: %s (S3 %d %s)", ErrNotFound, what, res.StatusCode, e.Code)
	}
	return fmt.Errorf("%w: %s (S3 %d %s)", ErrUnavailable, what, res.StatusCode, e.Code)
}

// sign signs req with AWS Signature Version 4 for S3: the host, the
// payload's hash and the time are signed, with a range when it is sent.
func sign(req *http.Request, access, secret, region, payload string, now time.Time) {
	amzDate := now.Format("20060102T150405Z")
	day := amzDate[:8]
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payload)
	host := req.URL.Host
	headers := map[string]string{"host": host, "x-amz-content-sha256": payload, "x-amz-date": amzDate}
	if r := req.Header.Get("Range"); r != "" {
		headers["range"] = r
	}
	names := make([]string, 0, len(headers))
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)
	var canon strings.Builder
	for _, k := range names {
		canon.WriteString(k + ":" + strings.TrimSpace(headers[k]) + "\n")
	}
	signed := strings.Join(names, ";")
	path := req.URL.EscapedPath()
	if path == "" {
		path = "/"
	}
	creq := strings.Join([]string{req.Method, path, req.URL.RawQuery, canon.String(), signed, payload}, "\n")
	scope := day + "/" + region + "/s3/aws4_request"
	sts := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + hexSHA256([]byte(creq))
	key := hmacSHA256([]byte("AWS4"+secret), day)
	key = hmacSHA256(key, region)
	key = hmacSHA256(key, "s3")
	key = hmacSHA256(key, "aws4_request")
	sig := hex.EncodeToString(hmacSHA256(key, sts))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+access+"/"+scope+", SignedHeaders="+signed+", Signature="+sig)
}

func hmacSHA256(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}

func hexSHA256(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// uriEncode encodes as SigV4 asks: every byte but the unreserved ones,
// and the slash unless encodeSlash.
func uriEncode(s string, encodeSlash bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case 'A' <= c && c <= 'Z', 'a' <= c && c <= 'z', '0' <= c && c <= '9', c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		case c == '/' && !encodeSlash:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// canonicalQuery is a query sorted by name, names and values encoded.
func canonicalQuery(q url.Values) string {
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		vs := append([]string(nil), q[k]...)
		sort.Strings(vs)
		for _, v := range vs {
			parts = append(parts, uriEncode(k, true)+"="+uriEncode(v, true))
		}
	}
	return strings.Join(parts, "&")
}
