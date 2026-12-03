package cli

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"baton/internal/api"
	"baton/internal/client"
)

// edgeError is the error an answer from something in front of Baton makes
// (client.Response.Edge): Cloudflare Access's sign-in, a refusal, one of
// Cloudflare's error pages, a redirect, or any other answer that is not
// one of Baton's API. It names the request and the server, says what the
// answer means and what to do, and quotes nothing of the page. dir is the
// configuration directory, whose cf-access.json the fix for a sign-in or a
// refusal reads. Without a Cloudflare marker on the answer, it names "a
// proxy in front of Baton" instead.
func edgeError(res *client.Response, dir string) error {
	e := res.Edge
	cf, access := "a proxy in front of Baton", "a proxy in front of Baton"
	if e.Cloudflare {
		cf, access = "Cloudflare", "Cloudflare Access"
	}
	ray := ""
	if e.Ray != "" {
		ray = ", Cf-Ray " + e.Ray
	}
	req := res.Method + " " + res.Path
	var msg string
	switch e.Kind {
	case client.EdgeSignIn:
		msg = fmt.Sprintf("%s answered %s at %s with its sign-in (%d%s), not Baton: it did not accept this host's service token. %s",
			access, req, res.Server, res.Status, ray, accessFix(dir, res.Server))
	case client.EdgeRefused:
		if api.BlockedOnAPIHost(res.Path) {
			msg = fmt.Sprintf("%s refused %s at %s (%d%s) before Baton saw it: the API hostname blocks sign-in, setup, password links and enrolment requests, which are for people on the people's hostname. Fix: enrol with baton enroll --code",
				access, req, res.Server, res.Status, ray)
		} else {
			// Access's policy, or a Cloudflare firewall rule, which the
			// page does not tell apart: the Cf-Ray id does, in the
			// account's logs.
			look := ""
			if e.Ray != "" {
				look = "; whoever manages the Cloudflare account can look up its Cf-Ray id to see which"
			}
			msg = fmt.Sprintf("%s refused %s at %s (%d%s) before Baton saw it: Access's policy for the API hostname did not admit this host's service token, or a Cloudflare firewall rule blocked the request%s. %s",
				cf, req, res.Server, res.Status, ray, look, accessFix(dir, res.Server))
		}
	case client.EdgeRedirect:
		to := ""
		if e.Location != "" {
			to = " to " + e.Location
		}
		msg = fmt.Sprintf("%s answered %s with a redirect (%d)%s, which Baton's API never sends, so it was not followed and no token went there. Fix: check --server; it must be Baton's own origin",
			res.Server, req, res.Status, to)
	case client.EdgeErrorPage:
		msg = errorPageMessage(res, cf, req, ray)
	default:
		via := ""
		if e.Cloudflare {
			via = " through Cloudflare"
			if e.Ray != "" {
				via += " (Cf-Ray " + e.Ray + ")"
			}
		}
		if res.Status >= 200 && res.Status < 300 {
			// A success that is not JSON, which Baton's always is: a
			// proxy's page, such as one that inspects https on this
			// network, or whatever a misrouted route reaches.
			msg = fmt.Sprintf("%s answered %s with %d %s%s, but not in JSON, as Baton's API answers: a proxy in front of Baton answered instead, such as one on this network that inspects https, or the tunnel's route passes /v1/ elsewhere. Fix: check --server, which must be Baton's own origin, and that any proxy in front of Baton, and the tunnel's route, pass /v1/ to it",
				res.Server, req, res.Status, http.StatusText(res.Status), via)
			break
		}
		msg = fmt.Sprintf("%s answered %s with %d %s%s, not with a problem document, as Baton's API answers. Fix: check --server, which must be Baton's own origin, and that the tunnel's route, or any proxy in front of Baton, passes /v1/ to it",
			res.Server, req, res.Status, http.StatusText(res.Status), via)
	}
	return Exit(exitCode(res), errors.New(msg))
}

// errorPageMessage says what one of Cloudflare's error pages means for the
// request it answered: retried and spent, a long-poll cut at Cloudflare's
// time limit, or a write without an idempotency key whose outcome is
// unknown.
func errorPageMessage(res *client.Response, cf, req, ray string) string {
	read := res.Method == http.MethodGet || res.Method == http.MethodHead
	if res.Status == 524 && read && !res.EdgeRetryable {
		return fmt.Sprintf("%s cut the long-poll %s at %s at its time limit for an answer (524%s); it was not retried, since the same wait would be cut again. Fix: keep wait at 90 or less, and start the server with --max-poll-wait 90",
			cf, req, res.Server, ray)
	}
	why := errorPageWhy(res.Status, cf)
	if res.EdgeRetryable {
		attempts := "1 attempt"
		if res.Attempts != 1 {
			attempts = fmt.Sprintf("%d attempts", res.Attempts)
		}
		msg := fmt.Sprintf("%s answered %s at %s with its %d page%s, not Baton, after %s: %s", cf, req, res.Server, res.Status, ray, attempts, why)
		if res.NotRetried != "" {
			msg += " (" + res.NotRetried + ")"
		}
		if !read {
			msg += "; sending it again with the same idempotency_key is safe: Baton applies it once"
		}
		return msg
	}
	msg := fmt.Sprintf("%s answered %s at %s with its %d page%s, not Baton: %s. Whether it took effect is unknown, so it was not sent again. Fix: read what it changes before sending it again; a change sent with expected_version that took effect is refused 409 if sent again",
		cf, req, res.Server, res.Status, ray, why)
	switch {
	case res.Method == http.MethodPost && strings.HasPrefix(res.Path, "/v1/sessions/") && strings.HasSuffix(res.Path, "/end"):
		// Ending a session again is safe: if the first end took effect,
		// Baton's 401 then clears the record.
		return fmt.Sprintf("%s answered %s at %s with its %d page%s, not Baton: %s. Whether it took effect is unknown, so it was not sent again. Fix: run baton session end: if the session has already ended, Baton's 401 clears the record here",
			cf, req, res.Server, res.Status, ray, why)
	case res.Method == http.MethodPost && res.Path == "/v1/enroll":
		msg += "; the enrolment code may be spent: if enrolling again is refused 401, ask an admin to add the connection again for a new code"
	case res.Method == http.MethodPost && res.Path == "/v1/sessions":
		msg += sessionLeft
	}
	return msg
}

// errorPageWhy says what an error page's status means.
func errorPageWhy(status int, cf string) string {
	switch status {
	case 530:
		return "the tunnel to Baton is down: the server's host may be asleep or offline"
	case 502, 504, 520, 521, 522, 523:
		return "Baton did not answer through the tunnel: it may be stopped or restarting, or its host asleep"
	case 524:
		return "Baton took longer to answer than " + cf + " waits"
	case 503, 525, 526, 527:
		return cf + " could not pass the request to Baton"
	case 429:
		if cf == "Cloudflare" {
			return "Cloudflare's rate rule refused it: too many requests from this address"
		}
		return "its rate limit refused it: too many requests from this address"
	}
	return http.StatusText(status)
}
