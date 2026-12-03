package apitest_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// hostile is markdown a renderer must not trust (appendix G10; ruling
// R38): raw HTML with a script, a javascript: link, a remote image, a data:
// image, an event handler and a link that hides its scheme.
const hostile = "<script>alert(1)</script>\n\n[open](javascript:alert(1)) " +
	"![chart](https://images.example.net/chart.png) ![dot](data:image/png;base64,iVBORw0KGgo=) " +
	"<img src=x onerror=alert(1)> [x](JAVASCRIPT:alert(1)) <a href=\"vbscript:msgbox(1)\">y</a>"

// TestMarkdownStaysData is ruling R38's server side: the server never
// renders markdown, so hostile text in a summary or an entry is stored and
// returned byte for byte, as JSON a browser will not sniff into a page;
// evidence and resolution addresses refuse every scheme but http and
// https; and the content security policy on the UI page and every API
// response allows no inline script, no remote script and no remote image,
// so even a renderer's fault cannot run script or load an image from
// another origin. The UI's own renderer and its tests through the real
// page (web/e2e) are builder B2's.
func TestMarkdownStaysData(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		var created api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:markdown", "title": "Markdown",
			"summary": map[string]any{"goal": "Render safely.", "notes": hostile}}).WantStatus(t, http.StatusCreated).JSON(t, &created)
		key := created.Ticket.Key
		r := lead.Call("summary.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK)
		var s api.SummaryGetOut
		r.JSON(t, &s)
		if s.Summary.Notes != hostile {
			t.Errorf("the notes came back changed: %q", s.Summary.Notes)
		}
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") || r.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("summary.get answers %q, nosniff %q", ct, r.Header.Get("X-Content-Type-Options"))
		}
		var app api.EntryAppendOut
		lead.Call("entry.append", apitest.P{"key": key}, map[string]any{"idempotency_key": "PA:markdown:note", "type": "note", "body": hostile}).
			WantStatus(t, http.StatusCreated).JSON(t, &app)
		var got api.EntryGetOut
		lead.Call("entry.get", apitest.P{"key": key, "id": app.Entry.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Entry.Body != hostile {
			t.Errorf("the entry body came back changed: %q", got.Entry.Body)
		}

		// Addresses Baton stores as links are http or https only.
		for i, u := range []string{"javascript:alert(1)", "data:text/html,<b>x</b>", "vbscript:msgbox(1)", "file:///etc/hosts", "ftp://files.example.org/x"} {
			lead.Call("entry.append", apitest.P{"key": key}, map[string]any{"idempotency_key": "PA:markdown:ev:" + string(rune('a'+i)),
				"type": "note", "body": "Evidence.", "evidence": []any{map[string]any{"url": u}}}).
				WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		}

		// The policy, on the UI page and on an API response.
		for _, path := range []string{"/", "/v1/tickets/" + key + "/summary"} {
			res, err := http.Get(w.URL + path)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			wantClosedPolicy(t, path, res.Header.Get("Content-Security-Policy"))
		}
		w.Check(t)
	})
}

// wantClosedPolicy fails the test unless the policy loads script only from
// the origin, with no inline script, and images from no other origin.
func wantClosedPolicy(t *testing.T, path, csp string) {
	t.Helper()
	dirs := map[string][]string{}
	for _, d := range strings.Split(csp, ";") {
		f := strings.Fields(d)
		if len(f) > 0 {
			dirs[f[0]] = f[1:]
		}
	}
	script, ok := dirs["script-src"]
	if !ok {
		script = dirs["default-src"]
	}
	if len(script) != 1 || script[0] != "'self'" {
		t.Errorf("%s: scripts load from %v; want only 'self': %s", path, script, csp)
	}
	img, ok := dirs["img-src"]
	if !ok {
		img = dirs["default-src"]
	}
	for _, src := range img {
		if src == "*" || strings.Contains(src, "http") || strings.HasPrefix(src, "https:") || strings.Contains(src, ".") {
			t.Errorf("%s: images may load from %q, another origin: %s", path, src, csp)
		}
	}
	if !strings.Contains(csp, "object-src 'none'") || !strings.Contains(csp, "base-uri 'none'") {
		t.Errorf("%s: the policy allows plugins or a base element: %s", path, csp)
	}
}
