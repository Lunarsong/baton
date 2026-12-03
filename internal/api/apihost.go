package api

import "strings"

// Behind a Cloudflare tunnel, agents on other hosts reach Baton at the API
// hostname, where Cloudflare Access admits only the service tokens its
// policy names. A second Access application there blocks the paths below
// for everyone, so that a service token alone never reaches an operation
// that takes no Baton credential: sign-in, setup, password links and
// enrolment requests, which are for people on the people's hostname.
// TestAPIHostBlockList keeps the list complete against the registry, and
// keeps the README's Cloudflare section quoting it; the CLI's message for
// Access's 403 and the fake Access proxy read it too.

// APIHostBlocked are the paths the API hostname blocks. A pattern ending
// in "/*" covers every path below it; one without covers that path only,
// as Access matches them.
var APIHostBlocked = []string{
	"/v1/auth/*",
	"/v1/setup",
	"/v1/password-links/*",
	"/v1/enrolment-requests",
	"/v1/enrolment-requests/*",
}

// Route is one operation's route: its method and its path pattern, as the
// registry declares it.
type Route struct {
	Method, Path string
}

func (r Route) String() string { return r.Method + " " + r.Path }

// APIHostOpen are the routes of the operations that take no Baton
// credential and stay open on the API hostname, each by its exact method
// and route: connection.enroll, which Baton's per-address back-off on wrong
// enrolment codes and the zone's rate rule guard.
var APIHostOpen = []Route{
	{Method: "POST", Path: "/v1/enroll"},
}

// BlockedOnAPIHost reports whether a pattern of APIHostBlocked covers
// path.
func BlockedOnAPIHost(path string) bool {
	for _, p := range APIHostBlocked {
		if dir, ok := strings.CutSuffix(p, "*"); ok {
			if strings.HasPrefix(path, dir) {
				return true
			}
			continue
		}
		if path == p {
			return true
		}
	}
	return false
}
