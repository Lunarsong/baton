package attach

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"baton/internal/api"
	"baton/internal/blobstore"
	"baton/internal/core"
	"baton/internal/decode"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
)

// Interactive pages (R400): attachment.page_link gives a viewer a token
// for one page attachment, lasting 15 minutes, and /pages/{token}/{path}
// serves that page's files by the token alone, reading no cookie or bearer
// token, each under a sandbox policy: the page runs its scripts with an
// opaque origin and loads only its own files. Its script can still reach
// the internet through WebRTC, which no page policy closes, so the viewer
// warns against typing secrets into it (R404). A link is given only where
// public_url is https or on a loopback address, where a browser says
// whether a page is loaded alone in a tab. Tokens live in this server's
// memory; a restart ends them, and the viewer asks again.

var (
	guardPageSandbox = guard.Declare("page_sandbox", "a page's files are served under the house headers, not the page's sandbox policy, so its scripts run with Baton's origin")
	guardPageExpiry  = guard.Declare("page_link_expiry", "a page's link is honoured past its 15 minutes")
	guardPageLive    = guard.Declare("page_live", "a page's link serves the page after it is redacted or withdrawn")
	guardPageFrame   = guard.Declare("page_frame_only", "a page's files are served to a load the browser marks top-level, a page alone in a tab, where it can navigate itself out with what was typed")
	guardPageHeld    = guard.Declare("page_links_per_person", "a person's page links are not capped, so one viewer's links end everyone else's")
	guardPageSecure  = guard.Declare("page_secure_origin", "a page's link is given on a server reached over plain HTTP other than loopback, where a browser does not say whether a page is loaded alone in a tab")
)

// pagesOpen reports whether pages open on a server of this public_url:
// https, or plain HTTP on a loopback host (the rule a web session's
// cookie name follows), where a browser sends Sec-Fetch-Dest (R404).
func pagesOpen(public string) bool {
	u, err := url.Parse(public)
	if err != nil {
		return false
	}
	return u.Scheme == "https" || (u.Scheme == "http" && loopbackHost(u.Hostname()))
}

// loopbackHost reports whether a host name or address is loopback:
// localhost, 127.0.0.0/8 or ::1, as config's IsLoopbackHost has it, which
// the import graph keeps this package from importing.
func loopbackHost(host string) bool {
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	a, err := netip.ParseAddr(host)
	return err == nil && a.IsLoopback()
}

// maxPageLinks bounds the links held at once; past it the soonest to end
// goes first. A person holds api.AttachmentPageLinksHeld of them, so one
// viewer can't end everyone else's.
const maxPageLinks = 10000

type pageGrant struct {
	ws      int64
	id, sha string
	expires int64
	// actor is who was given the link, and seq its order among them all.
	actor string
	seq   uint64
}

type pageLinks struct {
	mu  sync.Mutex
	m   map[string]pageGrant
	seq uint64
}

var links = &pageLinks{m: map[string]pageGrant{}}

// give records g under a new random token, dropping ended links first,
// then g.actor's oldest while they hold api.AttachmentPageLinksHeld.
func (l *pageLinks) give(g pageGrant, now int64) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(b)
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, v := range l.m {
		if v.expires <= now {
			delete(l.m, k)
		}
	}
	for !guardPageHeld.Off() {
		held, oldest := 0, ""
		for k, v := range l.m {
			if v.actor != g.actor {
				continue
			}
			held++
			if oldest == "" || v.seq < l.m[oldest].seq {
				oldest = k
			}
		}
		if held < api.AttachmentPageLinksHeld {
			break
		}
		delete(l.m, oldest)
	}
	for len(l.m) >= maxPageLinks {
		first := ""
		for k, v := range l.m {
			if first == "" || v.expires < l.m[first].expires {
				first = k
			}
		}
		delete(l.m, first)
	}
	l.seq++
	g.seq = l.seq
	l.m[tok] = g
	return tok, nil
}

// find is the grant a token names while it lasts.
func (l *pageLinks) find(tok string, now int64) (pageGrant, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	g, ok := l.m[tok]
	if ok && g.expires <= now && !guardPageExpiry.Off() {
		delete(l.m, tok)
		return pageGrant{}, false
	}
	return g, ok
}

// pageLink is attachment.page_link: a viewer's 15-minute link to a live
// page attachment's files.
func (s *service) pageLink(ctx context.Context, c *core.ReadCmd, in *api.AttachmentPageLinkIn) (*api.AttachmentPageLinkOut, error) {
	var r *row
	// public is public_url where pages do not open (R404), and who the
	// server's operators, who set it.
	var public string
	var who problem.WhoCan
	if fl := bound.Load(); fl != nil && !pagesOpen(fl.d.Config.PublicURL) && !guardPageSecure.Off() {
		public = fl.d.Config.PublicURL
	}
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		if _, err := ticket.ReadRef(ctx, q, c.WS, in.Key); err != nil {
			return err
		}
		var err error
		if r, err = loadRow(ctx, q, c.WS, in.Key, in.ID); err != nil {
			return err
		}
		if !r.live() {
			return gone(ctx, q, c.WS, r)
		}
		if public != "" {
			who = c.Engine().WhoCan(ctx, q, c.Actor, core.WhoCanQuery{Operators: true, Credential: core.CredWebSession})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if r.Kind != api.AttachmentPage {
		p := problem.Validation("id", "Attachment "+in.ID+" is no page: it is of the kind "+r.Kind+".")
		p.Fix = "Ask for the link of an attachment of the kind page; attachment.content reads any other."
		return nil, p
	}
	if public != "" {
		p := problem.New(problem.CodePagesNeedHTTPS, "Interactive pages open only on a server reached over https, or on the server's own computer.",
			"Download the page instead. For pages to open here, the server's operator serves Baton over https, with an https public_url; it is "+public+".")
		p.WhoCan = &who
		return nil, p
	}
	exp := c.Now + api.AttachmentPageLinkMs
	tok, err := links.give(pageGrant{ws: c.WS, id: r.ID, sha: r.SHA256, expires: exp, actor: c.Actor.ID}, c.Now)
	if err != nil {
		return nil, err
	}
	return &api.AttachmentPageLinkOut{URL: api.PagesPrefix + tok + "/", ExpiresAt: exp, Title: r.Title}, nil
}

// pagePolicy is the policy every file of a page is served under: a
// sandbox that keeps its scripts and drops everything else, its own files
// only, named in full (P) since 'self' is unreliable in an opaque
// document, no fetch, form or frame of its own, and framed only by Baton
// itself (O). No policy closes WebRTC, which a page's script can still
// open (R404).
func pagePolicy(public, tok string) string {
	o := pageOrigin(public)
	p := o + api.PagesPrefix + tok + "/"
	return "sandbox allow-scripts; default-src 'none'; script-src " + p + " 'unsafe-inline'; style-src " + p + " 'unsafe-inline'; img-src " +
		p + " data: blob:; font-src " + p + " data:; media-src " + p + "; connect-src 'none'; form-action 'none'; frame-src 'none'; " +
		"worker-src 'none'; base-uri 'none'; frame-ancestors " + o
}

// pageOrigin is public_url's origin: its scheme and host.
func pageOrigin(public string) string {
	if u, err := url.Parse(public); err == nil && u.Scheme != "" && u.Host != "" {
		return u.Scheme + "://" + u.Host
	}
	return public
}

// pageText answers a page's request in plain words, under a sandbox that
// runs nothing and framed only by Baton itself, so the viewer's frame
// shows the words rather than the browser's blocked-frame page.
func pageText(w http.ResponseWriter, status int, text string) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	if fl := bound.Load(); fl != nil && !guardPageSandbox.Off() {
		h.Set("Content-Security-Policy", "sandbox; default-src 'none'; frame-ancestors "+pageOrigin(fl.d.Config.PublicURL))
		h.Del("X-Frame-Options")
	}
	http.Error(w, text, status)
}

// servePage serves GET /pages/{token}/{path}: the page's file of that
// exact name (index.html for none), while the token lasts and the page is
// live, to Baton's viewer frame alone (R402): a load the browser marks
// top-level (Sec-Fetch-Dest: document), a page alone in a tab, could
// navigate itself out with what was typed, so it gets plain words. A
// request that names no destination is served: an older browser or curl.
// A browser on plain HTTP other than loopback sends no Sec-Fetch-* header,
// so page_link gives no link there (R404). It reads no cookie and no
// bearer token.
func servePage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		pageText(w, http.StatusMethodNotAllowed, "A page's files are only read.")
		return
	}
	if r.Header.Get("Sec-Fetch-Dest") == "document" && !guardPageFrame.Off() {
		pageText(w, http.StatusForbidden, "Open this page from its ticket in Baton.")
		return
	}
	fl := bound.Load()
	if fl == nil {
		pageText(w, http.StatusNotFound, "No page is served here.")
		return
	}
	d := fl.d
	tok, name, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, api.PagesPrefix), "/")
	if name == "" {
		name = decode.PageIndex
	}
	g, ok := links.find(tok, d.Clock.NowMs())
	if !ok {
		pageText(w, http.StatusNotFound, "This page's link is unknown or has ended. Open the page again in Baton.")
		return
	}
	ctx := r.Context()
	var sha string
	var redacted, withdrawn int64
	err := d.Store.R.QueryRowContext(ctx, `SELECT a.blob_sha256, COALESCE(a.redacted_seq, b.redacted_seq, 0), COALESCE(a.withdrawn_seq, 0)
		FROM attachment a JOIN blob b ON b.workspace_id = a.workspace_id AND b.sha256 = a.blob_sha256
		WHERE a.workspace_id = ? AND a.id = ?`, g.ws, g.id).Scan(&sha, &redacted, &withdrawn)
	if store.IsNoRows(err) || (err == nil && sha != g.sha) {
		pageText(w, http.StatusNotFound, "This page's link is unknown or has ended. Open the page again in Baton.")
		return
	}
	if err != nil {
		pageText(w, http.StatusServiceUnavailable, "The page could not be read just now. Try again.")
		return
	}
	if (redacted > 0 || withdrawn > 0) && !guardPageLive.Off() {
		pageText(w, http.StatusGone, "This page was removed from Baton.")
		return
	}
	st := Store()
	if st == nil {
		pageText(w, http.StatusServiceUnavailable, "No attachment store is open.")
		return
	}
	f, err := local(ctx, st, blobstore.Key(g.ws, sha))
	if err != nil {
		pageText(w, http.StatusServiceUnavailable, "The page could not be read just now. Try again.")
		return
	}
	defer f.Close()
	rc, n, mediaType, err := decode.OpenPageFile(f.ra, f.size, name)
	if errors.Is(err, decode.ErrNoPageFile) {
		pageText(w, http.StatusNotFound, "The page holds no file named "+strconv.Quote(name)+".")
		return
	}
	if err != nil {
		pageText(w, http.StatusServiceUnavailable, "The page could not be read just now. Try again.")
		return
	}
	defer rc.Close()
	h := w.Header()
	if !guardPageSandbox.Off() {
		h.Set("Content-Security-Policy", pagePolicy(d.Config.PublicURL, tok))
		h.Del("X-Frame-Options")
		h.Set("Cross-Origin-Resource-Policy", "cross-origin")
	}
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Type", mediaType)
	h.Set("Content-Length", strconv.FormatInt(n, 10))
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.Copy(w, rc)
}
