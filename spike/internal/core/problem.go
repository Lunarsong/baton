package core

import (
	"errors"
	"fmt"
	"net/http"
	"time"
)

// Problem is a refusal with an RFC 9457 shape plus Baton's code, fix and
// retryable flag (appendix B). Any error that is not a *Problem is an
// internal error (500), which the spike counts as a failure.
type Problem struct {
	Status       int
	Code         string
	Detail       string
	Fix          string
	Retryable    bool
	RetryAfterMs int64
	Extra        map[string]any
	// waited is how long a busy refusal's command waited for the write lock,
	// so execute can tell a spent lock budget from a refusal given early.
	waited time.Duration
	// atWriteDeadline marks a lock wait cut short by the write time-out,
	// which came before the lock budget. PostgreSQL's statement_timeout,
	// whole milliseconds rounded down, can end it just before the Go
	// deadline passes.
	atWriteDeadline bool
}

func (p *Problem) Error() string { return fmt.Sprintf("%d %s: %s", p.Status, p.Code, p.Detail) }

// Body returns the problem document.
func (p *Problem) Body() map[string]any {
	m := map[string]any{
		"type":      "https://baton.invalid/problems/" + p.Code,
		"title":     http.StatusText(p.Status),
		"status":    p.Status,
		"code":      p.Code,
		"detail":    p.Detail,
		"fix":       p.Fix,
		"retryable": p.Retryable,
	}
	if p.RetryAfterMs > 0 {
		m["retry_after_ms"] = p.RetryAfterMs
	}
	for k, v := range p.Extra {
		m[k] = v
	}
	return m
}

// AsProblem returns err as a *Problem, or nil when it is an internal error.
func AsProblem(err error) *Problem {
	var p *Problem
	if errors.As(err, &p) {
		return p
	}
	return nil
}

func problem(status int, code, detail, fix string, extra map[string]any) *Problem {
	return &Problem{Status: status, Code: code, Detail: detail, Fix: fix, Extra: extra}
}

func errBusy(detail string) *Problem {
	return &Problem{Status: 503, Code: "busy", Detail: detail,
		Fix: "Retry the identical request.", Retryable: true, RetryAfterMs: 250}
}

// errBusyAfter is busy after a lock wait of waited.
func errBusyAfter(waited time.Duration, detail string) *Problem {
	p := errBusy(detail)
	p.waited = waited
	return p
}

func errValidation(field, detail string) *Problem {
	return problem(400, "validation_failed", detail, "Correct "+field+" and resend.", map[string]any{"field": field})
}

func errUnauthenticated() *Problem {
	return problem(401, "unauthenticated", "The credential is missing or unknown.", "Enrol again, or start a new session.", nil)
}

func errSessionEnded(sessionID string) *Problem {
	return problem(401, "session_ended", "Session "+sessionID+" has ended.", "Start a new session.", nil)
}

func errTokenRevoked() *Problem {
	return problem(401, "token_revoked", "The machine's token was revoked.", "Enrol again.", nil)
}

func errNotFound(what string) *Problem {
	return problem(404, "not_found", what+" was not found.", "Check the key.", nil)
}

func errRoleNotHeld(role, ws string, held string) *Problem {
	return problem(403, "role_not_held", "The principal holds no role '"+role+"' in "+ws+"; it holds "+held+".",
		"Start with a role it holds, or ask an admin of "+ws+" to add the label.",
		map[string]any{"who_can": map[string]any{"roles": []string{role}}})
}

func errTicketClosed(key string) *Problem {
	return problem(422, "ticket_closed", key+" is done or closed.", "A human can reopen the ticket.", nil)
}

func errVersionRequired() *Problem {
	return problem(428, "version_required", "The update carries no expected_version.", "Read the object and resend with its version.", nil)
}

func errIdemRequired() *Problem {
	return problem(422, "idempotency_key_required", "An agent's create needs an idempotency_key.", "Send a stable key naming the ticket and the intent.", nil)
}
