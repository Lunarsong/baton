package httpapi_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// Plan sections 1 and 9: over HTTP, a body with a raw invalid UTF-8 byte, an
// unpaired surrogate escape (high or low), or a NUL is refused with 400
// validation_failed, and nothing is stored. Go's encoding/json would turn
// the first two into U+FFFD without an error, so the HTTP layer checks the
// raw bytes before Huma decodes them; stage 2 refuses the NUL after
// decoding. A surrogate pair, and an escaped backslash before "ud800", are
// text like any other.
func TestNULAndInvalidUTF8Refused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		create := func(body string) resp {
			return w.do(req{method: http.MethodPost, path: "/v1/workspaces/PA/tickets", raw: []byte(body), cookie: webLead})
		}
		for _, c := range []struct{ name, body, field string }{
			{"a raw invalid byte", "{\"title\":\"ab\xffcd\"}", "body"},
			{"a raw overlong encoding", "{\"title\":\"ab\xc0\xafcd\"}", "body"},
			{"an unpaired high surrogate escape", `{"title":"ab\ud800cd"}`, "body"},
			{"a high surrogate escape at the end", `{"title":"ab\ud800"}`, "body"},
			{"an unpaired low surrogate escape", `{"title":"ab\udc00cd"}`, "body"},
			{"two high surrogate escapes", `{"title":"\ud800\ud800"}`, "body"},
			{"a NUL escape", `{"title":"ab\u0000cd"}`, "title"},
		} {
			p := create(c.body).want(t, 400, problem.CodeValidationFailed).problem(t)
			if p.Field != c.field {
				t.Errorf("%s: field %q, want %q", c.name, p.Field, c.field)
			}
		}
		if n := w.count("SELECT COUNT(*) FROM ticket"); n != 0 {
			t.Fatalf("%d tickets stored after the refusals", n)
		}
		if n := w.count("SELECT COUNT(*) FROM event"); n != 0 {
			t.Fatalf("%d events after the refusals", n)
		}
		// A raw NUL byte is not JSON: Huma refuses it, before any handler.
		create("{\"title\":\"ab\x00cd\"}").want(t, 400, problem.CodeValidationFailed)

		key := ticketKey(t, create(`{"title":"Checkout flow \ud83d\ude00"}`).want(t, 201, ""))
		key2 := ticketKey(t, create(`{"title":"the text \\ud800 is an escape"}`).want(t, 201, ""))
		for k, want := range map[string]string{key: "Checkout flow \U0001F600", key2: `the text \ud800 is an escape`} {
			var title string
			if err := w.st.R.QueryRowContext(bg, "SELECT title FROM ticket WHERE number = ?", number(t, k)).Scan(&title); err != nil {
				t.Fatal(err)
			}
			if title != want {
				t.Errorf("%s: stored %q, want %q", k, title, want)
			}
		}
	})
}

// number is a ticket key's number.
func number(t *testing.T, key string) int64 {
	t.Helper()
	n, err := strconv.ParseInt(key[strings.LastIndexByte(key, '-')+1:], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return n
}
