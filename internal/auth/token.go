package auth

import (
	"maps"
	"net/url"
	"strings"

	"baton/internal/clock"
	"baton/internal/core"
)

// The kinds of secret Baton issues, each written "bt_<kind>_<secret>" with
// 256 random bits in Crockford's base32 (clock.NewToken), so that the lint's
// token-baton rule catches a pasted copy (appendix E5). An enrolment code is
// shorter to copy: "bt_e_<credential id>_<26 characters>", 128 random bits
// after the id it names (plan section 4).
const (
	KindSession    = "s" // a session token (agent run or human CLI session)
	KindConnection = "c" // a connection token
	// KindConnectionM is a connection token with the letter m, which
	// Baton accepts as it does KindConnection and never issues (R115a,
	// ruling 21).
	KindConnectionM = "m"
	KindPersonal    = "p"  // a personal token
	KindWeb         = "w"  // a web session's cookie value
	KindCode        = "e"  // an enrolment code
	KindRequest     = "r"  // an enrolment request's code (follow-up plan, section 2)
	KindSetup       = "su" // a setup link's token
	KindInvitation  = "in" // an invitation link's token
	KindReset       = "rs" // a password-reset link's token
)

// credKinds maps a credential row's kind to the actor's credential kind.
var credKinds = map[string]string{
	"web_session":      core.CredWebSession,
	"session_token":    core.CredSessionToken,
	"connection_token": core.CredConnectionToken,
	"personal_token":   core.CredPersonalToken,
	"setup_link":       core.CredSetupLink,
	"invitation":       core.CredInvitation,
	"password_reset":   core.CredPasswordReset,
	"enrolment_code":   core.CredEnrolmentCode,
	// An enrolment request's code (bt_r_): it polls its own request and,
	// once approved, is exchanged for a connection token (follow-up plan,
	// section 2).
	"enrolment_request": core.CredEnrolmentRequest,
}

// rowKinds is the credential row kind each token kind must have.
var rowKinds = map[string]string{
	KindSession:     "session_token",
	KindConnection:  "connection_token",
	KindConnectionM: "connection_token",
	KindPersonal:    "personal_token",
	KindWeb:         "web_session",
	KindCode:        "enrolment_code",
	KindRequest:     "enrolment_request",
	KindSetup:       "setup_link",
	KindInvitation:  "invitation",
	KindReset:       "password_reset",
}

// RowKinds returns a copy of the credential row kind each token kind must
// have: with CredKinds and core.CredKindOf, what decides the credential a
// secret is admitted as.
func RowKinds() map[string]string { return maps.Clone(rowKinds) }

// CredKinds returns a copy of the actor's credential kind each credential
// row kind identifies as.
func CredKinds() map[string]string { return maps.Clone(credKinds) }

// NewToken returns a new secret of a kind and the hash it is stored as.
func NewToken(kind string) (token, hash string) {
	token = clock.NewToken(kind)
	return token, clock.TokenHash(token)
}

// NewCode returns a new enrolment code for the credential id and the hash
// it is stored as: "bt_e_<id>_<secret>", 128 random bits of secret.
func NewCode(credentialID string) (code, hash string) {
	code = "bt_" + KindCode + "_" + credentialID + "_" + clock.Secret(16)
	return code, clock.TokenHash(code)
}

// TokenKind returns the kind of a "bt_<kind>_…" secret, or "".
func TokenKind(token string) string {
	rest, ok := strings.CutPrefix(token, "bt_")
	if !ok {
		return ""
	}
	kind, _, ok := strings.Cut(rest, "_")
	if !ok {
		return ""
	}
	if _, known := rowKinds[kind]; !known {
		return ""
	}
	return kind
}

// NewRequestCode returns a new enrolment request's code for the
// credential id and the hash it is stored as: "bt_r_<id>_<secret>", 128
// random bits of secret, as an enrolment code (follow-up plan, section 2).
func NewRequestCode(credentialID string) (code, hash string) {
	code = "bt_" + KindRequest + "_" + credentialID + "_" + clock.Secret(16)
	return code, clock.TokenHash(code)
}

// CodeCredentialID returns the credential id an enrolment code names: the
// part between "bt_e_" and its last "_". The secret never holds "_", so the
// split is unambiguous.
func CodeCredentialID(code string) (string, bool) {
	return credentialIDOf(code, KindCode)
}

// RequestCredentialID returns the credential id an enrolment request's
// code names, as CodeCredentialID does for an enrolment code.
func RequestCredentialID(code string) (string, bool) {
	return credentialIDOf(code, KindRequest)
}

func credentialIDOf(code, kind string) (string, bool) {
	rest, ok := strings.CutPrefix(code, "bt_"+kind+"_")
	if !ok {
		return "", false
	}
	i := strings.LastIndexByte(rest, '_')
	if i <= 0 {
		return "", false
	}
	id := rest[:i]
	if !clock.ValidID(clock.CredentialPrefix, id) {
		return "", false
	}
	return id, true
}

// The paths of the UI's pages a link opens. The token follows "#", so it
// never reaches a proxy's or the server's logs: the page posts it.
const (
	SetupPath      = "/setup"
	InvitationPath = "/invite"
	ResetPath      = "/reset"
)

// Link returns a link to a page of the UI carrying token after "#".
func Link(publicURL, path, token string) string {
	return strings.TrimSuffix(publicURL, "/") + path + "#" + token
}

// LinkFor is Link for a person's invitation or reset link: after the
// token, "&handle=" names the handle the link signs in as, so the page can
// say it and a password manager can save it with the password. Like the
// token, it sits after "#" and never reaches a server's log. LinkToken
// takes the token back out.
func LinkFor(publicURL, path, token, handle string) string {
	return Link(publicURL, path, token) + "&handle=" + url.QueryEscape(handle)
}

// LinkToken returns the token a link carries: what follows "#", up to any
// "&".
func LinkToken(link string) string {
	_, frag, _ := strings.Cut(link, "#")
	tok, _, _ := strings.Cut(frag, "&")
	return tok
}
