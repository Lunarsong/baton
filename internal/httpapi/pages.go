package httpapi

import (
	"net/http"
	"strings"

	"baton/internal/api"
	"baton/internal/deps"
)

func init() {
	addLayer(Layer{Name: "pages", Order: orderPages, Wrap: pagesLayer})
}

// pagesLayer serves /pages/{token}/{path} (R400) before the UI and the
// credential, through deps' Pages, which attach fills: a page's files are
// read by a short-lived token alone, and no cookie or bearer token is
// read, so a page never runs with a person's session. The handler sets
// the page's own sandbox headers over the ones every response carries;
// every other path passes on unchanged.
func pagesLayer(d deps.Deps, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, api.PagesPrefix) {
			next.ServeHTTP(w, r)
			return
		}
		if d.Pages == nil {
			http.Error(w, "No page is served here.", http.StatusNotFound)
			return
		}
		d.Pages.ServeHTTP(w, r)
	})
}
