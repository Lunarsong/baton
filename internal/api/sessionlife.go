package api

import "time"

// A session token's limits (plan section 4, appendix A3): the server
// enforces them (internal/auth) and the CLI states them, so they live here,
// where both may read them.
const (
	// SessionLife is a session token's longest life.
	SessionLife = 24 * time.Hour
	// SessionUnseen ends a session token's session, while it holds no live
	// claim, after this long without a request sent with its session token
	// or a long-poll held with it; a connection token's requests keep no
	// session seen.
	SessionUnseen = 30 * time.Minute
)
