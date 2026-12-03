package httpapi

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
	"unicode/utf8"

	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
)

var (
	guardRawUTF8     = guard.Declare("raw_utf8", "a body's raw bytes are not checked before decoding, so invalid UTF-8 and unpaired surrogate escapes become U+FFFD")
	guardBodyTimeout = guard.Declare("body_timeout", "a request body may arrive as slowly as its sender likes, holding a connection and a goroutine")
)

// BodyTimeout bounds how long a request's body may take to arrive, from the
// moment its headers were read; the server's ReadHeaderTimeout bounds the
// headers. It is set per request, not as the server's ReadTimeout, which
// would also cancel an event.read long-poll after that long (net/http's
// background read hits the connection's deadline).
var BodyTimeout = 30 * time.Second

func init() {
	addLayer(Layer{Name: "raw-utf8", Order: orderRawUTF8, Wrap: rawUTF8Layer})
}

// rawUTF8Layer refuses an API request whose body is not valid UTF-8, or
// holds an unpaired surrogate escape such as \ud800, with 400
// validation_failed, before Huma decodes it (plan section 1). Go's
// encoding/json turns each invalid byte and each unpaired surrogate into
// U+FFFD without an error, so a check on the decoded strings would silently
// rewrite stored text. Stage 2 still refuses NUL after decoding: a raw NUL
// is not valid JSON, and the escape \u0000 decodes to one.
//
// A body over the 1 MB limit is passed on unread past the limit, for Huma to
// refuse with 413 too_large.
//
// A multipart upload (registry.RawMultipart) is passed on unread: its file
// part is bytes of any kind, streamed, and core checks the UTF-8 and NUL of
// its small parts' values once read (raw.go).
func rawUTF8Layer(d deps.Deps, next http.Handler) http.Handler {
	rt := newRoutes(registryOf(d))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isAPI(r.URL.Path) || r.Body == nil || r.Body == http.NoBody || guardRawUTF8.Off() {
			next.ServeHTTP(w, r)
			return
		}
		if s := rt.spec(r); s != nil && (s.Raw == registry.RawMultipart || s.Raw == registry.RawJSONOrMultipart && isForm(r)) {
			next.ServeHTTP(w, r)
			return
		}
		rc := http.NewResponseController(w)
		if !guardBodyTimeout.Off() {
			_ = rc.SetReadDeadline(time.Now().Add(BodyTimeout))
		}
		buf, err := io.ReadAll(io.LimitReader(r.Body, MaxBody+1))
		// The rest of the request has no read deadline: a long-poll
		// reads nothing more, and net/http's background read must not
		// end it.
		_ = rc.SetReadDeadline(time.Time{})
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			p := problem.Validation("body", fmt.Sprintf("The body did not arrive within %s.", BodyTimeout))
			p.Fix = "Send the whole body at once, and resend."
			w.Header().Set("Connection", "close")
			writeHTTPProblem(w, p)
			return
		}
		if err != nil {
			// The client went away mid-body, or the body is malformed:
			// Huma reads what is left and answers as it would.
			r.Body = struct {
				io.Reader
				io.Closer
			}{io.MultiReader(bytes.NewReader(buf), r.Body), r.Body}
			next.ServeHTTP(w, r)
			return
		}
		if len(buf) > MaxBody {
			r.Body = struct {
				io.Reader
				io.Closer
			}{io.MultiReader(bytes.NewReader(buf), r.Body), r.Body}
			next.ServeHTTP(w, r)
			return
		}
		if p := checkRawText(buf); p != nil {
			writeHTTPProblem(w, p)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(buf))
		r.ContentLength = int64(len(buf))
		next.ServeHTTP(w, r)
	})
}

// checkRawText refuses bytes that are not valid UTF-8, or a JSON string
// escape that encodes half a surrogate pair: a high surrogate (\ud800 to
// \udbff) not followed at once by a low one (\udc00 to \udfff), or a low
// one alone.
func checkRawText(b []byte) *problem.Problem {
	if !utf8.Valid(b) {
		off := 0
		for off < len(b) {
			r, n := utf8.DecodeRune(b[off:])
			if r == utf8.RuneError && n <= 1 {
				break
			}
			off += n
		}
		p := problem.Validation("body", "The body is not valid UTF-8: it has an invalid byte at offset "+itoa(off)+". Baton refuses it rather than store a replacement character.")
		p.Fix = "Send the body as UTF-8 and resend."
		return p
	}
	if off, ok := unpairedSurrogate(b); ok {
		p := problem.Validation("body", "The body has an unpaired UTF-16 surrogate escape at offset "+itoa(off)+", which is no character. Baton refuses it rather than store a replacement character.")
		p.Fix = "Escape characters outside the Basic Multilingual Plane as a surrogate pair, or send them as UTF-8, and resend."
		return p
	}
	return nil
}

// unpairedSurrogate scans the JSON strings in b for a \u escape of an
// unpaired surrogate and returns its offset. It reads strings only, so an
// escaped backslash (\\ud800, which is the text "\ud800") is no escape.
func unpairedSurrogate(b []byte) (int, bool) {
	inString := false
	for i := 0; i < len(b); i++ {
		c := b[i]
		if !inString {
			if c == '"' {
				inString = true
			}
			continue
		}
		switch c {
		case '"':
			inString = false
		case '\\':
			if i+1 >= len(b) {
				return 0, false
			}
			if b[i+1] != 'u' {
				i++ // a one-character escape
				continue
			}
			u, ok := hex4(b, i+2)
			if !ok {
				i++ // malformed: the decoder refuses it
				continue
			}
			switch {
			case u >= 0xD800 && u <= 0xDBFF:
				if i+12 <= len(b) && b[i+6] == '\\' && b[i+7] == 'u' {
					if lo, ok := hex4(b, i+8); ok && lo >= 0xDC00 && lo <= 0xDFFF {
						i += 11
						continue
					}
				}
				return i, true
			case u >= 0xDC00 && u <= 0xDFFF:
				return i, true
			}
			i += 5
		}
	}
	return 0, false
}

// hex4 reads four hexadecimal digits at b[i:].
func hex4(b []byte, i int) (rune, bool) {
	if i+4 > len(b) {
		return 0, false
	}
	var r rune
	for _, c := range b[i : i+4] {
		r <<= 4
		switch {
		case c >= '0' && c <= '9':
			r |= rune(c - '0')
		case c >= 'a' && c <= 'f':
			r |= rune(c-'a') + 10
		case c >= 'A' && c <= 'F':
			r |= rune(c-'A') + 10
		default:
			return 0, false
		}
	}
	return r, true
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d [20]byte
	i := len(d)
	for n > 0 {
		i--
		d[i] = byte('0' + n%10)
		n /= 10
	}
	return string(d[i:])
}
