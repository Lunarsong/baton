package attach_test

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/attach"
	"baton/internal/config"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

const pageHTML = "<!doctype html><title>Checkout steps</title><link rel=stylesheet href=style.css><h1>Checkout</h1><script src=app.js></script>\n"

func pageZip(t testing.TB, files map[string][]byte) []byte {
	t.Helper()
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, name := range []string{"index.html", "style.css", "app.js", "preview.png"} {
		b, ok := files[name]
		if !ok {
			continue
		}
		f, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write(b)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// getPage reads a server path with no credential at all, as a page's frame
// does.
func getPage(t testing.TB, w *world, path string) (*http.Response, string) {
	t.Helper()
	return getPageAs(t, w, path, "")
}

// getPageAs is getPage as a browser that names the request's destination
// in Sec-Fetch-Dest (document for a tab, iframe for a frame), or none.
func getPageAs(t testing.TB, w *world, path, dest string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, w.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if dest != "" {
		req.Header.Set("Sec-Fetch-Dest", dest)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

// TestPages (R400; guards page_sandbox, page_link_expiry and page_live):
// a page is uploaded as the kind page and listed so with its title and
// file count; a viewer's page_link gives a 15-minute token whose files are
// served with no credential under the page's sandbox policy, every other
// response keeping the house headers; an unknown, ended or removed page
// answers in plain words; the same zip uploaded without the kind is
// refused, and a link to no page is refused.
func TestPages(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		z := pageZip(t, map[string][]byte{"index.html": []byte(pageHTML), "style.css": []byte("h1 { color: rgb(1, 2, 3); }\n"),
			"app.js":      []byte("document.querySelector('h1').textContent = 'ran';\n"),
			"preview.png": pngBytes(t, 8, 4)})
		w.upload(w.impl, pa7, "checkout.zip", z, nil).WantProblem(t, http.StatusUnsupportedMediaType, problem.CodeUnsupportedMediaType)
		var up api.AttachmentUploadOut
		w.impl.Upload(pa7, "checkout.zip", z, apitest.UploadForm{IdempotencyKey: w.key("page"), Kind: api.AttachmentPage}).
			WantStatus(t, http.StatusCreated).JSON(t, &up)
		if up.Attachment.State != api.AttachmentPending {
			t.Errorf("a page with a still: state %q", up.Attachment.State)
		}
		var list api.AttachmentListOut
		w.pat.CallQuery("attachment.list", apitest.P{"key": pa7}, map[string][]string{"kind": {"page"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if len(list.Attachments) != 1 || list.Attachments[0].Kind != api.AttachmentPage || list.Attachments[0].Title != "Checkout steps" ||
			list.Attachments[0].Files != 4 {
			t.Fatalf("list %+v", list.Attachments)
		}
		w.RunJob(t, attach.JobBlobs)
		w.pat.Call("attachment.thumbnail", apitest.P{"key": pa7, "id": up.Attachment.ID}, nil).WantStatus(t, http.StatusOK)

		var link api.AttachmentPageLinkOut
		w.pat.Call("attachment.page_link", apitest.P{"key": pa7, "id": up.Attachment.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &link)
		if !strings.HasPrefix(link.URL, "/pages/") || !strings.HasSuffix(link.URL, "/") || link.Title != "Checkout steps" ||
			link.ExpiresAt != w.Clock.NowMs()+api.AttachmentPageLinkMs {
			t.Fatalf("link %+v", link)
		}
		// A link is for a person's web session (R402): an agent reads a
		// page's files through attachment.content.
		w.impl.Call("attachment.page_link", apitest.P{"key": pa7, "id": up.Attachment.ID}, nil).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)

		res, text := getPage(t, w, link.URL)
		if res.StatusCode != http.StatusOK || text != pageHTML || res.Header.Get("Content-Type") != "text/html; charset=utf-8" {
			t.Fatalf("index: %d %s %q", res.StatusCode, res.Header.Get("Content-Type"), text)
		}
		origin := strings.TrimSuffix(w.URL, "/")
		p := origin + link.URL
		want := "sandbox allow-scripts; default-src 'none'; script-src " + p + " 'unsafe-inline'; style-src " + p + " 'unsafe-inline'; img-src " +
			p + " data: blob:; font-src " + p + " data:; media-src " + p + "; connect-src 'none'; form-action 'none'; frame-src 'none'; " +
			"worker-src 'none'; base-uri 'none'; frame-ancestors " + origin
		for _, path := range []string{link.URL, link.URL + "index.html", link.URL + "style.css", link.URL + "app.js"} {
			res, _ := getPage(t, w, path)
			h := res.Header
			if res.StatusCode != http.StatusOK || h.Get("Content-Security-Policy") != want || h.Get("X-Frame-Options") != "" ||
				h.Get("Cross-Origin-Resource-Policy") != "cross-origin" || h.Get("X-Content-Type-Options") != "nosniff" ||
				h.Get("Cache-Control") != "no-store" || h.Get("Set-Cookie") != "" {
				t.Errorf("%s: %d %v", path, res.StatusCode, h)
			}
		}
		if res, _ := getPage(t, w, link.URL+"style.css"); res.Header.Get("Content-Type") != "text/css; charset=utf-8" {
			t.Errorf("style.css as %q", res.Header.Get("Content-Type"))
		}
		// Every other response keeps the house headers.
		if res, _ := getPage(t, w, "/v1/tickets/"+pa7); res.Header.Get("X-Frame-Options") != "DENY" ||
			res.Header.Get("Cross-Origin-Resource-Policy") != "same-origin" || strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox") {
			t.Errorf("the API's headers: %v", res.Header)
		}
		// A plain answer shows in Baton's frame, not as the browser's
		// blocked-frame page, and still runs nothing.
		plain := func(what string, h http.Header) {
			if h.Get("X-Frame-Options") != "" || h.Get("Content-Security-Policy") != "sandbox; default-src 'none'; frame-ancestors "+origin {
				t.Errorf("%s: X-Frame-Options %q, policy %q", what, h.Get("X-Frame-Options"), h.Get("Content-Security-Policy"))
			}
		}
		for _, c := range []struct{ path, says string }{
			{link.URL + "missing.js", "holds no file"}, {link.URL + ".env", "holds no file"}, {link.URL + "img/", "holds no file"},
			{"/pages/unknown-token/", "unknown or has ended"}, {"/pages/", "unknown or has ended"},
		} {
			res, text := getPage(t, w, c.path)
			if res.StatusCode != http.StatusNotFound || !strings.Contains(text, c.says) || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain") {
				t.Errorf("%s: %d %q", c.path, res.StatusCode, text)
			}
			plain(c.path, res.Header)
		}
		// Alone in a tab a page can navigate itself out with what was
		// typed, so a load the browser marks top-level is refused (R402);
		// a frame's load is served, as is a request that names no
		// destination (older browsers, curl).
		for _, path := range []string{link.URL, link.URL + "index.html", link.URL + "app.js"} {
			res, text := getPageAs(t, w, path, "document")
			if res.StatusCode != http.StatusForbidden || text != "Open this page from its ticket in Baton.\n" ||
				!strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain") {
				t.Errorf("%s in a tab: %d %q", path, res.StatusCode, text)
			}
			plain(path+" in a tab", res.Header)
		}
		if res, text := getPageAs(t, w, link.URL, "iframe"); res.StatusCode != http.StatusOK || text != pageHTML ||
			res.Header.Get("Content-Security-Policy") != want {
			t.Errorf("in a frame: %d %q", res.StatusCode, text)
		}
		if res, err := http.Post(w.URL+link.URL, "text/plain", strings.NewReader("x")); err != nil || res.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("a post: %v %v", res, err)
		} else {
			plain("a post", res.Header)
		}

		// A link to no page is refused.
		txt := w.uploaded(w.impl, pa7, "notes.txt", []byte("plain notes\n"))
		w.pat.Call("attachment.page_link", apitest.P{"key": pa7, "id": txt.Attachment.ID}, nil).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)

		// The link ends after 15 minutes.
		w.Clock.Advance(15*time.Minute + time.Second)
		if res, text := getPage(t, w, link.URL); res.StatusCode != http.StatusNotFound || !strings.Contains(text, "has ended") {
			t.Errorf("an ended link: %d %q", res.StatusCode, text)
		}

		// A withdrawn page answers 410 at once.
		w.pat.Call("attachment.page_link", apitest.P{"key": pa7, "id": up.Attachment.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &link)
		w.impl.Call("attachment.withdraw", apitest.P{"key": pa7, "id": up.Attachment.ID}, body{"idempotency_key": w.key("w")}).WantStatus(t, http.StatusOK)
		if res, text := getPage(t, w, link.URL); res.StatusCode != http.StatusGone || !strings.Contains(text, "removed") {
			t.Errorf("a withdrawn page: %d %q", res.StatusCode, text)
		} else {
			plain("a withdrawn page", res.Header)
		}
		w.Check(t)
	})
}

// TestPageLinksPerPerson (R402; guard page_links_per_person): a person
// holds at most api.AttachmentPageLinksHeld live links; past that their
// own oldest ends, and another person's links, even older, stay.
func TestPageLinksPerPerson(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		var up api.AttachmentUploadOut
		w.impl.Upload(pa7, "checkout.zip", pageZip(t, map[string][]byte{"index.html": []byte(pageHTML)}),
			apitest.UploadForm{IdempotencyKey: w.key("page"), Kind: api.AttachmentPage}).WantStatus(t, http.StatusCreated).JSON(t, &up)
		w.RunJob(t, attach.JobBlobs)
		give := func(c *apitest.Client) string {
			t.Helper()
			var link api.AttachmentPageLinkOut
			c.Call("attachment.page_link", apitest.P{"key": pa7, "id": up.Attachment.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &link)
			return link.URL
		}
		live := func(url string) bool {
			res, _ := getPage(t, w, url)
			return res.StatusCode == http.StatusOK
		}
		lead := give(w.lead) // the oldest link of all
		var pat []string
		for i := 0; i <= api.AttachmentPageLinksHeld; i++ {
			pat = append(pat, give(w.pat))
		}
		if live(pat[0]) {
			t.Errorf("pat's first link outlived %d newer ones", api.AttachmentPageLinksHeld)
		}
		for what, url := range map[string]string{"pat's second": pat[1], "pat's newest": pat[len(pat)-1], "lead's": lead} {
			if !live(url) {
				t.Errorf("%s link ended", what)
			}
		}
		w.Check(t)
	})
}

// TestPageLinkOrigins (R404; guard page_secure_origin): a page opens only
// on a server whose public_url is https or on a loopback address, where a
// browser says whether a page is loaded alone in a tab. On plain HTTP
// elsewhere page_link refuses in plain words, naming public_url in its fix;
// an agent still attaches the page and a person still downloads it.
func TestPageLinkOrigins(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		for _, c := range []struct {
			name, public string
			open         bool
		}{
			{"https", "https://baton.example.org", true},
			{"loopback", "", true},
			{"plain HTTP on a LAN", "http://192.168.1.20:8080", false},
		} {
			t.Run(c.name, func(t *testing.T) {
				var opts []apitest.Option
				if c.public != "" {
					opts = append(opts, apitest.WithConfig(func(cf *config.Config) { cf.PublicURL = c.public }))
				}
				w := newWorld(t, eng, opts...)
				pa7 := w.ticket()
				var up api.AttachmentUploadOut
				w.impl.Upload(pa7, "checkout.zip", pageZip(t, map[string][]byte{"index.html": []byte(pageHTML)}),
					apitest.UploadForm{IdempotencyKey: w.key("page"), Kind: api.AttachmentPage}).WantStatus(t, http.StatusCreated).JSON(t, &up)
				w.RunJob(t, attach.JobBlobs)
				r := w.pat.Call("attachment.page_link", apitest.P{"key": pa7, "id": up.Attachment.ID}, nil)
				if c.open {
					var link api.AttachmentPageLinkOut
					r.WantStatus(t, http.StatusOK).JSON(t, &link)
					if res, text := getPageAs(t, w, link.URL, "iframe"); res.StatusCode != http.StatusOK || text != pageHTML {
						t.Errorf("the page in a frame: %d %q", res.StatusCode, text)
					}
				} else {
					p := r.WantProblem(t, http.StatusForbidden, problem.CodePagesNeedHTTPS)
					if p.Detail != "Interactive pages open only on a server reached over https, or on the server's own computer." ||
						p.Fix != "Download the page instead. For pages to open here, the server's operator serves Baton over https, with an https public_url; it is "+c.public+"." {
						t.Errorf("refusal: %q / %q", p.Detail, p.Fix)
					}
				}
				w.pat.Call("attachment.content", apitest.P{"key": pa7, "id": up.Attachment.ID}, nil).WantStatus(t, http.StatusOK)
				w.Check(t)
			})
		}
	})
}

// TestPageRefAndTitle (R400; guard redact_file_name for the content's
// redaction): a text that cites a page lists it in its refs with the kind
// page and its title, so the web shows its card in place; redacting the
// title marks it alone; redacting the content clears it, and a link to the
// redacted page is refused.
func TestPageRefAndTitle(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		pa7 := w.ticket()
		var up api.AttachmentUploadOut
		w.impl.Upload(pa7, "checkout.zip", pageZip(t, map[string][]byte{"index.html": []byte(pageHTML)}),
			apitest.UploadForm{IdempotencyKey: w.key("page"), Kind: api.AttachmentPage}).WantStatus(t, http.StatusCreated).JSON(t, &up)
		id := up.Attachment.ID
		if up.Attachment.State != api.AttachmentNoPreview {
			t.Errorf("a page with no still: state %q", up.Attachment.State)
		}
		var s api.SummaryGetOut
		w.lead.Call("summary.get", apitest.P{"key": pa7}, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
		w.lead.Call("summary.update", apitest.P{"key": pa7}, body{"idempotency_key": w.key("s"), "expected_version": s.Summary.Version,
			"notes": "Try it: ![Checkout steps](attachment:" + id + ")"}).WantStatus(t, http.StatusOK)
		refOf := func() api.AttachmentInfo {
			var s api.SummaryGetOut
			w.lead.Call("summary.get", apitest.P{"key": pa7}, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
			for _, r := range s.Refs {
				if r.ID == id {
					return r
				}
			}
			t.Fatalf("no ref to %s in %+v", id, s.Refs)
			return api.AttachmentInfo{}
		}
		if r := refOf(); r.Kind != api.AttachmentPage || r.Title != "Checkout steps" {
			t.Errorf("the page's ref %+v", r)
		}
		redact := func(field string) api.RedactionApplyOut {
			target := []any{body{"object": "attachment", "id": id, "field": field}}
			var plan api.RedactionPlanOut
			w.lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
			var out api.RedactionApplyOut
			w.lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a name", "as_of_seq": plan.AsOfSeq,
				"idempotency_key": w.key("r")}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out
		}
		marked := redact("title")
		var got api.AttachmentGetOut
		w.lead.Call("attachment.get", apitest.P{"key": pa7, "id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Attachment.Title != marked.Redaction.Marker || got.Attachment.Filename != "checkout.zip" {
			t.Errorf("after the title's redaction: title %q, filename %q", got.Attachment.Title, got.Attachment.Filename)
		}
		if r := refOf(); r.Title != marked.Redaction.Marker {
			t.Errorf("the ref's title after its redaction: %q", r.Title)
		}
		// A link given before the content's redaction dies with it.
		var link api.AttachmentPageLinkOut
		w.pat.Call("attachment.page_link", apitest.P{"key": pa7, "id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &link)
		redact("content")
		if res, text := getPage(t, w, link.URL); res.StatusCode != http.StatusGone || !strings.Contains(text, "removed") {
			t.Errorf("a redacted page's live link: %d %q", res.StatusCode, text)
		}
		if n := w.count("SELECT COUNT(*) FROM attachment WHERE id = ? AND title IS NULL", id); n != 1 {
			t.Errorf("the redacted page keeps its title")
		}
		if r := refOf(); r.State != "redacted" || r.Title != "" || r.Kind != "" {
			t.Errorf("the redacted page's ref %+v", r)
		}
		w.pat.Call("attachment.page_link", apitest.P{"key": pa7, "id": id}, nil).WantStatus(t, http.StatusGone)
		w.Check(t)
	})
}
