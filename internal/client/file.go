package client

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"baton/internal/guard"
)

var guardFileETag = guard.Declare("client_file_etag",
	"the client takes any 2xx answer to a file request as Baton's file, without an ETag in Baton's form, or with bytes whose SHA-256 is not the one it names: a proxy's page is saved as the file")

// fileETag is the ETag of Baton's file answers (internal/attach): the
// attachment's SHA-256 in lower-case hex, and a thumbnail's size after it.
// A proxy that compresses the answer may weaken it (W/); the bytes the
// client reads are the file's either way.
var fileETag = regexp.MustCompile(`^(?:W/)?"([0-9a-f]{64})(?:-([1-9][0-9]{0,5}))?"$`)

// FileETag reads a file answer's ETag: the SHA-256 it names and, for a
// thumbnail, its size (0 for the file itself). ok is false when the
// header is not in Baton's form.
func FileETag(h http.Header) (sha string, size int, ok bool) {
	m := fileETag.FindStringSubmatch(strings.TrimSpace(h.Get("ETag")))
	if m == nil {
		return "", 0, false
	}
	if m[2] != "" {
		size, _ = strconv.Atoi(m[2])
	}
	return m[1], size, true
}

// isBatonFile reports whether a 2xx answer to a file request is Baton's: it
// carries an ETag in Baton's form, and the file itself, not a thumbnail,
// has bytes whose SHA-256 is the one the ETag names. A proxy's page, such
// as one that inspects https, carries no such ETag, so it is never saved
// as the file. Baton's other headers are not asked for, since a proxy in
// front of Baton may strip one.
func isBatonFile(h http.Header, body []byte) bool {
	if guardFileETag.Off() {
		return true
	}
	sha, size, ok := FileETag(h)
	if !ok {
		return false
	}
	if size > 0 {
		return true
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:]) == sha
}
