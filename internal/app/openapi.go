package app

import (
	"baton/internal/httpapi"
	"baton/internal/registry"
)

// OpenAPI returns the OpenAPI 3.1 description of the operations in r, built
// without a database, byte for byte as the server serves it at GET
// /v1/openapi.json (httpapi.OpenAPI). baton ops NAME reads an operation's
// fields from it, so the command line and the published description never
// disagree; the fixed import graph lets the command line reach the HTTP
// layer only through app.
func OpenAPI(r *registry.Registry) ([]byte, error) { return httpapi.OpenAPI(r) }
