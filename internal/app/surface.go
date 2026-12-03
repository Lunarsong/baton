package app

import (
	"net/http"

	"baton/internal/api"
	"baton/internal/httpapi"
	"baton/internal/registry"
	"baton/web"
)

// The two places where the wiring meets the API contract and the HTTP layer.

// declareOperations adds every operation's spec to the registry: the
// routed ones, and those only the server's own jobs run (slice 2b plan,
// ruling 3), which have no route.
func declareOperations(r *registry.Registry) {
	api.Register(r)
	api.RegisterSystem(r)
}

// apiHandler serves the API under /v1/ and the UI everywhere else: the
// files built into web/dist, which httpapi cannot import itself (plan
// section 12). A binary built without the UI serves httpapi's one-line
// "not built" page in its place.
func apiHandler(a *App) http.Handler {
	httpapi.SetUI(web.Dist())
	return httpapi.New(a.Deps, a.Registry)
}
