package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"baton/internal/httpapi"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// Plan section 2's status table: every status Huma or the router produces
// becomes a Baton problem document with a fix, one row each. Every refusal
// carries application/problem+json and the security headers.
func TestHumaStatusesMapToCodes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		post := func(body []byte, ct string) resp {
			return w.do(req{method: http.MethodPost, path: "/v1/workspaces/PA/tickets", raw: body, cookie: webLead,
				header: map[string]string{"Content-Type": ct}})
		}
		rows := []struct {
			name, code, field string
			status            int
			r                 resp
		}{
			{"400: a body that is not JSON", problem.CodeValidationFailed, "body", 400, post([]byte(`{"title":`), "application/json")},
			{"422: a member of the wrong type", problem.CodeValidationFailed, "title", 400, post([]byte(`{"title":5}`), "application/json")},
			{"422: a member too long", problem.CodeValidationFailed, "title", 400,
				post([]byte(`{"title":"`+strings.Repeat("a", 201)+`"}`), "application/json")},
			{"422: an unknown member", problem.CodeValidationFailed, "bogus", 400, post([]byte(`{"title":"t","bogus":true}`), "application/json")},
			{"422: a path parameter off its pattern", problem.CodeValidationFailed, "ws", 400,
				w.do(req{method: http.MethodPost, path: "/v1/workspaces/pa/tickets", body: map[string]any{"title": "t"}, cookie: webLead})},
			{"422: a query parameter out of range", problem.CodeValidationFailed, "limit", 400,
				w.do(req{method: http.MethodGet, path: "/v1/workspaces/PA/tickets?limit=100000", cookie: webLead})},
			{"404: no route", problem.CodeNotFound, "", 404, w.do(req{method: http.MethodGet, path: "/v1/nothing", cookie: webLead})},
			{"405: no such method on the path", problem.CodeNotFound, "", 404,
				w.do(req{method: http.MethodDelete, path: "/v1/workspaces/PA/tickets", cookie: webLead})},
			{"413: a body over 1 MB", problem.CodeTooLarge, "", 413,
				post([]byte(`{"title":"`+strings.Repeat("a", httpapi.MaxBody)+`"}`), "application/json")},
			{"415: a body that is not JSON by its type", problem.CodeUnsupportedMediaType, "", 415, post([]byte(`title=t`), "text/plain")},
		}
		for _, row := range rows {
			if row.r.err != nil {
				t.Fatalf("%s: %v", row.name, row.r.err)
			}
			if row.r.status != row.status || row.r.code() != row.code {
				t.Errorf("%s: %d %s, want %d %s", row.name, row.r.status, row.r.body, row.status, row.code)
				continue
			}
			p := row.r.problem(t)
			if p.Fix == "" || p.Detail == "" || p.Retryable {
				t.Errorf("%s: fix %q, detail %q, retryable %v", row.name, p.Fix, p.Detail, p.Retryable)
			}
			if row.field != "" && p.Field != row.field {
				t.Errorf("%s: field %q, want %q (%s)", row.name, p.Field, row.field, row.r.body)
			}
			if row.code == problem.CodeNotFound && !strings.Contains(p.Fix, "GET /v1/openapi.json") {
				t.Errorf("%s: the fix does not point at the description: %q", row.name, p.Fix)
			}
			if ct := row.r.header.Get("Content-Type"); ct != "application/problem+json" {
				t.Errorf("%s: Content-Type %q", row.name, ct)
			}
			if row.r.header.Get("Content-Security-Policy") != httpapi.ContentSecurityPolicy || row.r.header.Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("%s: the security headers are missing: %v", row.name, row.r.header)
			}
			if bytes.Contains(row.r.body, []byte("$schema")) || bytes.Contains(row.r.body, []byte(`"errors"`)) {
				t.Errorf("%s: Huma's own error model leaked: %s", row.name, row.r.body)
			}
		}
		if n := w.count("SELECT COUNT(*) FROM ticket"); n != 0 {
			t.Errorf("%d tickets stored after the refusals", n)
		}

		// 500: Huma's own (a body it cannot read, for one) is 500
		// internal, and counted while the client is there to answer.
		var before int64
		before, _, _ = w.core.Stats.Failures()
		hr := httptest.NewRequest(http.MethodPost, "/v1/workspaces/PA/tickets", nil)
		hr = hr.WithContext(httpapi.WithEngine(hr.Context(), w.core))
		hc := humago.NewContext(&huma.Operation{Method: http.MethodPost, Path: "/v1/workspaces/{ws}/tickets"}, hr, httptest.NewRecorder())
		se := huma.NewErrorWithContext(hc, http.StatusInternalServerError, "cannot read request body", errors.New("unexpected EOF"))
		if se.GetStatus() != 500 {
			t.Errorf("500: status %d", se.GetStatus())
		}
		b, err := se.(interface{ MarshalJSON() ([]byte, error) }).MarshalJSON()
		if err != nil || !bytes.Contains(b, []byte(`"code":"internal"`)) {
			t.Errorf("500: %s %v", b, err)
		}
		after, _, _ := w.core.Stats.Failures()
		if after != before+1 {
			t.Errorf("500: %d internal errors counted, want %d", after, before+1)
		}
		w.allowInternal = true
		// A client that already left is not the server's fault.
		gone, cancel := context.WithCancel(hr.Context())
		cancel()
		huma.NewErrorWithContext(humago.NewContext(&huma.Operation{}, hr.WithContext(gone), httptest.NewRecorder()), 500, "cannot read request body")
		if again, _, _ := w.core.Stats.Failures(); again != after {
			t.Errorf("a 500 for a client that left was counted")
		}
		// Huma's example error, which it describes every operation's
		// errors with, maps too.
		if se := huma.NewError(0, ""); se.GetStatus() != 500 {
			t.Errorf("huma.NewError(0): status %d", se.GetStatus())
		}
	})
}

// TestSchemaRefusalFits: a body with more fields at fault than the 1.5 KB
// refusal envelope holds (here fifty workspace keys off their pattern) is
// refused with the violations that fit, the rest counted under omitted, and
// a fix that says how many it lists and where every field's rules are
// (appendix C2: the envelope wins; slice 1 ruling R14). Guard schema_fit.
func TestSchemaRefusalFits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var keys []string
		for i := 0; i < 50; i++ {
			keys = append(keys, fmt.Sprintf("bad-key-%02d-", i)+strings.Repeat("x", 30))
		}
		r := w.do(req{method: http.MethodPost, path: "/v1/agents/impl-1/connections", cookie: webLead, body: map[string]any{
			"host_label": "box-a", "workspaces": keys, "scopes": []string{"read"}, "responsible": "lead"}})
		r.want(t, http.StatusBadRequest, problem.CodeValidationFailed)
		if len(r.body) > 1536 {
			t.Errorf("a %d-byte schema refusal, over 1536", len(r.body))
		}
		p := r.problem(t)
		var omitted struct {
			Omitted map[string]int `json:"omitted"`
		}
		r.json(t, &omitted)
		// The 50 bad keys, each over 10 characters and off the pattern,
		// are one violation per rule, each counting 50 entries, with
		// nothing left out (finding budgets-05).
		if len(omitted.Omitted) != 0 || len(p.Violations) == 0 || len(p.Violations) > 2 {
			t.Fatalf("the refusal lists %d violations and omits %v, want one per rule broken and nothing left out", len(p.Violations), omitted.Omitted)
		}
		for _, v := range p.Violations {
			if v.Field != "workspaces" || !strings.HasPrefix(v.Detail, "50 entries (0, 1, ") || !strings.HasSuffix(v.Detail, " more): must be a workspace key") {
				t.Errorf("violation %+v: want the workspaces field, counting its 50 entries and naming the rule", v)
			}
		}
		// The refusal's own field and detail say the same.
		if p.Field != "workspaces" || !strings.Contains(p.Detail, "workspaces: 50 entries") {
			t.Errorf("field %q, detail %q: want the grouped workspaces violation", p.Field, p.Detail)
		}
	})
}

// TestEverySchemaRefusalFits: for every operation with a body, a request
// breaking every rule of every field at once, each string 300 characters
// off its pattern with a NUL, each number out of range, each list 50 such
// entries and each object 60 properties its schema does not define, is
// refused with one violation per field, naming every rule broken, within
// the 1.5 KB envelope with at least 10% to spare and with nothing left out
// (slice 1 ruling R14; finding budgets-05; R295); ticket.create's alone
// may use the backstop, listing title, type and summary (R421), and
// ticket.transition's and ticket.update's alone the 10%, still with nothing
// left out. The bodies follow the
// description at GET /v1/openapi.json, which a refusal that still cannot
// hold every field names. Engine-agnostic: schema refusals come before the
// database. Guard schema_group.
func TestEverySchemaRefusalFits(t *testing.T) {
	w := newWorld(t, store.SQLite)
	r := w.do(req{method: http.MethodGet, path: "/v1/openapi.json"})
	r.want(t, http.StatusOK, "")
	var doc struct {
		Paths      map[string]map[string]json.RawMessage `json:"paths"`
		Components struct {
			Schemas map[string]map[string]any `json:"schemas"`
		} `json:"components"`
	}
	r.json(t, &doc)
	var resolve func(s map[string]any) map[string]any
	resolve = func(s map[string]any) map[string]any {
		if ref, ok := s["$ref"].(string); ok {
			return resolve(doc.Components.Schemas[strings.TrimPrefix(ref, "#/components/schemas/")])
		}
		return s
	}
	long := strings.Repeat("!", 300) + "\x00"
	var wrong func(s map[string]any, top bool) any
	wrong = func(s map[string]any, top bool) any {
		s = resolve(s)
		typ, _ := s["type"].(string)
		switch typ {
		case "object":
			props, _ := s["properties"].(map[string]any)
			if top && props != nil {
				out := map[string]any{}
				for k, p := range props {
					out[k] = wrong(p.(map[string]any), false)
				}
				return out
			}
			out := map[string]any{}
			for i := 0; i < 60; i++ {
				out[fmt.Sprintf("k%02d", i)+strings.Repeat("!", 100)] = long
			}
			return out
		case "array":
			var out []any
			for i := 0; i < 50; i++ {
				out = append(out, fmt.Sprint(i)+long)
			}
			return out
		case "string":
			return long
		case "integer", "number":
			return -999999
		}
		return "not a " + typ
	}
	param := regexp.MustCompile(`\{[a-z_]+\}`)
	twice := regexp.MustCompile(`max length (\d+); must match \S*,(\d+)\}\$`)
	// The formats a refusal names (R300): a violation of one says the
	// name, never its pattern. Each is broken by some operation's body.
	known := map[string]string{
		`^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$`:  "must be a ticket key, like PA-7",
		`^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$`: "must be a proposal key",
		`^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}$`: "must be a decision key",
		`^[A-Z][A-Z0-9]{1,9}$`:                   "must be a workspace key",
		`^[a-z0-9][a-z0-9._-]{0,39}$`:            "must be a handle",
		`^at_[0-9A-HJKMNP-TV-Z]{26}$`:            "must be an attachment id",
		`^e_[0-9A-HJKMNP-TV-Z]{26}$`:             "must be an entry id",
		`^[A-Za-z0-9._:-]{1,128}$`:               "must be an idempotency key",
	}
	named := map[string]bool{}
	n := 0
	for path, ops := range doc.Paths {
		for method, raw := range ops {
			var op struct {
				OperationID string `json:"operationId"`
				RequestBody struct {
					Content map[string]struct {
						Schema map[string]any `json:"schema"`
					} `json:"content"`
				} `json:"requestBody"`
			}
			if json.Unmarshal(raw, &op) != nil || op.RequestBody.Content["application/json"].Schema == nil {
				continue
			}
			n++
			body := wrong(op.RequestBody.Content["application/json"].Schema, true)
			target := param.ReplaceAllStringFunc(path, func(p string) string {
				return map[string]string{"{ws}": "PA", "{key}": "PA-1", "{handle}": "lead"}[p] + "x"
			})
			r := w.do(req{method: strings.ToUpper(method), path: target, body: body, cookie: webLead})
			p := r.problem(t)
			var omitted struct {
				Omitted map[string]int `json:"omitted"`
			}
			r.json(t, &omitted)
			fields := map[string]bool{}
			for _, v := range p.Violations {
				if fields[v.Field] {
					t.Errorf("%s: %s is listed twice; one violation per field", op.OperationID, v.Field)
				}
				fields[v.Field] = true
				// Each limit once (R295): idempotency_key's pattern says its
				// 128, so its maximum length is not said again.
				if m := twice.FindStringSubmatch(v.Detail); m != nil && m[1] == m[2] || strings.Contains(v.Detail, "max length 128; must be an idempotency key") {
					t.Errorf("%s: %s says its limit twice: %s", op.OperationID, v.Field, v.Detail)
				}
				for pattern, name := range known {
					// The 128 pattern is also an evidence key's and an id's.
					if strings.Contains(v.Detail, "must match "+pattern) && (name != "must be an idempotency key" || v.Field == "idempotency_key") {
						t.Errorf("%s: %s says the pattern of a known format: %s; want %q", op.OperationID, v.Field, v.Detail, name)
					}
					if strings.HasSuffix(v.Detail, name) {
						named[name] = true
					}
				}
			}
			// The envelope, less the 10% the next field may need (R295).
			// ticket.create alone may need the backstop with every field
			// wrong (R421): it still fits the envelope, names the
			// description, and lists title, type and summary.
			// ticket.transition, with its asks, and ticket.update, with
			// over_redacted (BAT-318), alone may use the 10%, and leave
			// nothing out: the next field of the one has about 90 bytes, of
			// the other about 140.
			const spare = 1536 * 9 / 10
			limit := spare
			if op.OperationID == "ticket.transition" || op.OperationID == "ticket.update" {
				limit = 1536
			}
			if op.OperationID == "ticket.create" && len(omitted.Omitted) != 0 {
				if r.status != http.StatusBadRequest || len(r.body) > 1536 || !fields["title"] || !fields["type"] || !fields["summary"] ||
					!strings.Contains(p.Fix, "GET /v1/openapi.json") {
					t.Errorf("ticket.create: %d, a %d-byte refusal listing %d violations, %v omitted; want 400 within 1536 bytes "+
						"listing title, type and summary, its fix naming the description: %s", r.status, len(r.body), len(p.Violations), omitted.Omitted, r.body)
				}
			} else if r.status != http.StatusBadRequest || len(r.body) > limit || len(omitted.Omitted) != 0 {
				t.Errorf("%s: %d, a %d-byte refusal with %d violations and %v omitted; want 400 within %d bytes, nothing left out: %s",
					op.OperationID, r.status, len(r.body), len(p.Violations), omitted.Omitted, limit, r.body)
			}
		}
	}
	if n < 20 {
		t.Fatalf("only %d operations with a body found in the description", n)
	}
	for _, name := range known {
		if !named[name] {
			t.Errorf("no refusal says %q", name)
		}
	}
}

// TestSchemaRefusalBackstop: a schema refusal that one violation per field
// still leaves past the 1.5 KB envelope (ticket.create's with every field
// wrong, R421: see TestEverySchemaRefusalFits) lists the fields that fit in
// the order the operation's input declares them, a nested field's at its
// field's place and an undeclared one last, so that what it leaves out are
// the last-declared fields (R424); its field and detail name the first it
// lists; it counts the rest under omitted, and names the description, which
// states every field's rules. A refusal that fits keeps its order and
// words. Engine-agnostic. Guard schema_fit.
func TestSchemaRefusalBackstop(t *testing.T) {
	// The input declares f29 first and f00 last, the reverse of the order
	// the violations come in.
	var order []string
	for i := 29; i >= 0; i-- {
		order = append(order, fmt.Sprintf("f%02d", i))
	}
	refusal := func(fields []string) *problem.Problem {
		p := problem.Validation(fields[0], fmt.Sprintf("The request does not match the operation's schema: %s and %d more fields, each in violations.", fields[0], len(fields)-1))
		p.Fix = "Correct every field listed in violations and resend."
		for _, f := range fields {
			p.Violations = append(p.Violations, problem.Violation{Code: problem.CodeValidationFailed, Field: f, Detail: "must match " + strings.Repeat("x", 80)})
		}
		return p
	}
	fields := []string{"body"}
	for i := 0; i < 30; i++ {
		fields = append(fields, fmt.Sprintf("f%02d", i))
	}
	p := refusal(append(fields, "f29.sub"))
	got := httpapi.FitSchemaRefusal(p, order)
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	omitted, _ := got.Extra["omitted"].(map[string]int)
	if len(b) > 1536 || omitted["violations"] == 0 || len(got.Violations)+omitted["violations"] != 32 ||
		!strings.Contains(got.Fix, fmt.Sprintf("violations lists %d of the 32;", len(got.Violations))) || !strings.Contains(got.Fix, "GET /v1/openapi.json") {
		t.Errorf("a %d-byte refusal listing %d violations, omitting %v, fix %q", len(b), len(got.Violations), got.Extra["omitted"], got.Fix)
	}
	var listed []string
	for i, v := range got.Violations {
		listed = append(listed, v.Field)
		want := fmt.Sprintf("f%02d", 30-i)
		switch i {
		case 0:
			want = "f29"
		case 1:
			want = "f29.sub"
		}
		if v.Field != want {
			t.Errorf("violation %d is %s, want %s: %v", i, v.Field, want, listed)
			break
		}
	}
	if got.Field != "f29" || got.Detail != "The request does not match the operation's schema: f29 and 31 more fields, each in violations." {
		t.Errorf("field %q, detail %q; want them to name f29, the first listed", got.Field, got.Detail)
	}
	if p.Field != "body" || p.Violations[0].Field != "body" {
		t.Errorf("the refusal passed in changed: field %q, first violation %q", p.Field, p.Violations[0].Field)
	}
	small := refusal(fields[:4])
	if fit := httpapi.FitSchemaRefusal(small, order); fit != small || fit.Field != "body" || fit.Violations[0].Field != "body" || fit.Violations[3].Field != "f02" {
		t.Errorf("a refusal that fits changed: %+v", fit)
	}
}
