// Package fakes3 is an S3-compatible store in memory, for slice 4's tests,
// demo and soak (slice 4 plan, sections 7 and 8): the calls Baton's S3
// store makes (a bucket's HEAD and listing; an object's PUT, GET, HEAD and
// DELETE), each checked against AWS's Signature Version 4 with the keys
// it is given, path-style or by the bucket's host name. It checks the
// signature on its own, not with Baton's code, so the two agree only when
// both follow the specification.
//
// Its controls let a test stop it answering (Down) and count what it was
// asked (Calls).
package fakes3

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Server is the fake store.
type Server struct {
	access, secret, region string

	mu      sync.Mutex
	buckets map[string]map[string]object
	down    bool
	calls   map[string]int
}

type object struct {
	data     []byte
	modified time.Time
}

// New returns a store holding the buckets named, reached with the keys
// given, in region (us-east-1 when empty).
func New(access, secret, region string, buckets ...string) *Server {
	if region == "" {
		region = "us-east-1"
	}
	s := &Server{access: access, secret: secret, region: region, buckets: map[string]map[string]object{}, calls: map[string]int{}}
	for _, b := range buckets {
		s.buckets[b] = map[string]object{}
	}
	return s
}

// Down makes the store answer 503 to every call, or answer again.
func (s *Server) Down(down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.down = down
}

// Calls returns how many calls of each kind it answered: "PUT", "GET",
// "HEAD", "DELETE", "LIST".
func (s *Server) Calls() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]int{}
	for k, v := range s.calls {
		out[k] = v
	}
	return out
}

// Keys returns the keys a bucket holds, sorted.
func (s *Server) Keys(bucket string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for k := range s.buckets[bucket] {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Object returns an object's bytes, and whether it is there.
func (s *Server) Object(bucket, key string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.buckets[bucket][key]
	return o.data, ok
}

// ServeHTTP answers one call.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	down := s.down
	s.mu.Unlock()
	if down {
		fail(w, http.StatusServiceUnavailable, "SlowDown")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		fail(w, http.StatusBadRequest, "IncompleteBody")
		return
	}
	if code := s.verify(r, body); code != "" {
		fail(w, http.StatusForbidden, code)
		return
	}
	bucket, key := s.route(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	objs, ok := s.buckets[bucket]
	if !ok {
		fail(w, http.StatusNotFound, "NoSuchBucket")
		return
	}
	if key == "" {
		switch r.Method {
		case http.MethodHead:
			s.calls["HEAD"]++
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			s.calls["LIST"]++
			s.listing(w, r, objs)
		default:
			fail(w, http.StatusMethodNotAllowed, "MethodNotAllowed")
		}
		return
	}
	s.calls[r.Method]++
	switch r.Method {
	case http.MethodPut:
		objs[key] = object{data: body, modified: time.Now().UTC()}
		w.Header().Set("ETag", `"`+hexSHA256(body)[:32]+`"`)
		w.WriteHeader(http.StatusOK)
	case http.MethodGet, http.MethodHead:
		o, ok := objs[key]
		if !ok {
			fail(w, http.StatusNotFound, "NoSuchKey")
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(o.data)))
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			w.Write(o.data)
		}
	case http.MethodDelete:
		delete(objs, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		fail(w, http.StatusMethodNotAllowed, "MethodNotAllowed")
	}
}

// route reads the bucket and key: by the host's first label when it names
// a bucket, else from the path's first segment.
func (s *Server) route(r *http.Request) (bucket, key string) {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	path := strings.TrimPrefix(r.URL.Path, "/")
	if first, _, ok := strings.Cut(host, "."); ok {
		s.mu.Lock()
		_, named := s.buckets[first]
		s.mu.Unlock()
		if named {
			return first, path
		}
	}
	bucket, key, _ = strings.Cut(path, "/")
	return bucket, key
}

// listing answers ListObjectsV2: the keys under prefix, 1,000 a page, or
// max-keys, continued with the last key as the token.
func (s *Server) listing(w http.ResponseWriter, r *http.Request, objs map[string]object) {
	q := r.URL.Query()
	if q.Get("list-type") != "2" {
		fail(w, http.StatusBadRequest, "InvalidArgument")
		return
	}
	max := 1000
	if m, err := strconv.Atoi(q.Get("max-keys")); err == nil && m > 0 && m < max {
		max = m
	}
	var keys []string
	for k := range objs {
		if strings.HasPrefix(k, q.Get("prefix")) && k > q.Get("continuation-token") {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	type content struct {
		Key          string
		Size         int
		LastModified string
	}
	out := struct {
		XMLName               xml.Name `xml:"ListBucketResult"`
		Contents              []content
		IsTruncated           bool
		NextContinuationToken string `xml:",omitempty"`
	}{}
	for i, k := range keys {
		if i == max {
			out.IsTruncated = true
			out.NextContinuationToken = keys[i-1]
			break
		}
		o := objs[k]
		out.Contents = append(out.Contents, content{Key: k, Size: len(o.data), LastModified: o.modified.Format(time.RFC3339Nano)})
	}
	w.Header().Set("Content-Type", "application/xml")
	xml.NewEncoder(w).Encode(out)
}

// verify checks the call's signature and its payload's hash, returning
// S3's error code, or "".
func (s *Server) verify(r *http.Request, body []byte) string {
	auth := r.Header.Get("Authorization")
	const alg = "AWS4-HMAC-SHA256 "
	if !strings.HasPrefix(auth, alg) {
		return "AccessDenied"
	}
	parts := map[string]string{}
	for _, p := range strings.Split(strings.TrimPrefix(auth, alg), ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(p), "=")
		parts[k] = v
	}
	cred := strings.Split(parts["Credential"], "/")
	if len(cred) != 5 || cred[0] != s.access || cred[2] != s.region || cred[3] != "s3" || cred[4] != "aws4_request" {
		return "InvalidAccessKeyId"
	}
	amzDate := r.Header.Get("X-Amz-Date")
	if len(amzDate) != 16 || amzDate[:8] != cred[1] {
		return "AccessDenied"
	}
	if t, err := time.Parse("20060102T150405Z", amzDate); err != nil || time.Since(t).Abs() > 15*time.Minute {
		return "RequestTimeTooSkewed"
	}
	payload := r.Header.Get("X-Amz-Content-Sha256")
	if payload != hexSHA256(body) {
		return "XAmzContentSHA256Mismatch"
	}
	signed := strings.Split(parts["SignedHeaders"], ";")
	var canon strings.Builder
	for _, h := range signed {
		v := r.Header.Get(h)
		if h == "host" {
			v = r.Host
		}
		canon.WriteString(h + ":" + strings.TrimSpace(v) + "\n")
	}
	creq := strings.Join([]string{r.Method, encodePath(r.URL.EscapedPath()), canonicalQuery(r.URL.Query()), canon.String(),
		parts["SignedHeaders"], payload}, "\n")
	scope := strings.Join(cred[1:], "/")
	sts := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + hexSHA256([]byte(creq))
	key := mac([]byte("AWS4"+s.secret), cred[1])
	key = mac(key, s.region)
	key = mac(key, "s3")
	key = mac(key, "aws4_request")
	want := hex.EncodeToString(mac(key, sts))
	if !hmac.Equal([]byte(want), []byte(parts["Signature"])) {
		return "SignatureDoesNotMatch"
	}
	return ""
}

// encodePath encodes an escaped path again as SigV4 asks, every byte but
// the unreserved ones and the slash.
func encodePath(escaped string) string {
	p, err := url.PathUnescape(escaped)
	if err != nil {
		p = escaped
	}
	if p == "" {
		return "/"
	}
	return encode(p, false)
}

func encode(s string, slash bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '-' || c == '_' || c == '.' || c == '~' ||
			c == '/' && !slash {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}

// canonicalQuery sorts the query by name, then value, each encoded.
func canonicalQuery(q url.Values) string {
	type pair struct{ k, v string }
	var pairs []pair
	for k, vs := range q {
		for _, v := range vs {
			pairs = append(pairs, pair{encode(k, true), encode(v, true)})
		}
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].k != pairs[j].k {
			return pairs[i].k < pairs[j].k
		}
		return pairs[i].v < pairs[j].v
	})
	parts := make([]string, len(pairs))
	for i, p := range pairs {
		parts[i] = p.k + "=" + p.v
	}
	return strings.Join(parts, "&")
}

func mac(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}

func hexSHA256(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func fail(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	var b bytes.Buffer
	xml.NewEncoder(&b).Encode(struct {
		XMLName xml.Name `xml:"Error"`
		Code    string
	}{Code: code})
	w.Write(b.Bytes())
}
