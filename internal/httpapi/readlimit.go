package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"baton/internal/registry"
)

// ReadLimitHeader is the header a GET asks for a longer read with, in whole
// seconds: the web's quiet retry of a read the server stopped at its read
// limit asks for 30. The engine grants it to a signed-in caller, one at a
// time, up to 30 s and never less than the read limit (core's longread.go).
const ReadLimitHeader = "Baton-Read-Limit"

// askedReadLimit reads ReadLimitHeader: 0, which asks for nothing, for any
// method but GET, for a read held by design (a wait above 0), and for a
// value that is no whole number of seconds above 0. It refuses nothing: a
// header the server cannot use leaves the read as it is without one.
func askedReadLimit(hc huma.Context, spec *registry.Spec) time.Duration {
	h := hc.Header(ReadLimitHeader)
	if h == "" || hc.Method() != http.MethodGet || holds(hc.Query("wait"), declaredWait(spec.In)) {
		return 0
	}
	n, err := strconv.ParseUint(h, 10, 16)
	if err != nil {
		return 0
	}
	return time.Duration(n) * time.Second
}
