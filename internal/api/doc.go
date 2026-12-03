// Package api is Baton's API contract: every operation's spec and its Go
// input and output types (plan section 2, appendix A2), slice 2a's and
// slice 2b's included (slice 2a plan, section 2; slice 2b plan, section 2).
//
// Register declares every operation in a registry. Feature packages bind a
// handler to each by name (core.BindWrite, core.BindRead); internal/httpapi
// mounts each on Huma, which generates the HTTP routes and the OpenAPI file
// (api/openapi.json), from which the UI's TypeScript types are generated.
// A change here is its own commit and regenerates both files
// (scripts/gen-api.sh); scripts/check-api-drift.sh fails until it does.
//
// # How the types are written
//
//   - An input type holds its path, query and header parameters as fields
//     tagged path:"…", query:"…" and header:"…", and its JSON body in a field
//     named Body. A write's body carries idempotency_key when the operation
//     takes a key, and expected_version (a *int64, so that a missing version
//     is told from 0) when it is versioned.
//   - Every string a write takes carries a lint class (appendix D2):
//     lint:"text" (free text: every rule applies), lint:"identifier" (keys,
//     ids and enum values: the token and email rules still apply),
//     lint:"json" (every string inside is linted as text) or lint:"secret"
//     (passwords: exempt by type). TestEveryWriteStringClassified fails on
//     a string without one.
//   - Limits follow appendix C1 and are published in the schema
//     (maxLength, pattern, enum, maxItems), so Huma refuses a request that
//     breaks them before any handler runs.
//   - An output field that carries a secret shown once is tagged
//     secret:"true" and kept at the top level of the body, so that a keyed
//     replay can say which fields it withheld by name (plan section 3).
//   - An output's Body field is the response body; other fields are
//     response headers (Set-Cookie). An output without a Body field is the
//     body itself.
//   - Times are UTC milliseconds from the server clock. Workspaces are named
//     by key ("PA"), tickets by key ("PA-7"); the API never shows a
//     workspace's integer id.
//
// Write replies are acknowledgements, at most 200 bytes unless they carry a
// secret, a command or a new session (appendix C2): the object's key or id
// and version, and the event's sequence number. A decision write's are at
// most 512 bytes, whose lists give 5 keys and a count (slice 2b plan,
// ruling R44). Reads return compact forms by default.
package api
