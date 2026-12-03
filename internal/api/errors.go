package api

import (
	"reflect"
	"sort"

	"baton/internal/problem"
	"baton/internal/registry"
)

// commonErrors returns the codes every operation of s's shape may return, so
// that each spec lists only what is particular to it. The rules follow plan
// section 4 and section 9's wrong-credential mapping:
//
//   - any credential presented may be unknown, expired, revoked or ended
//     (401 unauthenticated, token_revoked or session_ended), and a live one
//     of a kind the operation does not accept gets 403 access_required;
//   - a live token on an operation that needs a web session gets 403
//     human_only;
//   - a cookie-authenticated request other than GET (a write, or a
//     read-only dry run sent with a body), and auth.login, may fail the
//     CSRF token or same-origin check (403 csrf_failed, ruling R12);
//   - a session or connection token may be used from another address (403
//     connection_mismatch) or lack the scope (403 scope_missing);
//   - an agent session's acting role is rechecked under the lock on every
//     write (403 role_not_held);
//   - a path parameter may name nothing the caller can see (404 not_found);
//     a workspace an agent's connection holds and its session does not act
//     in is 403 workspace_not_in_session (ruling R224);
//   - any input may fail its schema (400 validation_failed), and a body may
//     be over 1 MB (413 too_large) or not JSON (415 unsupported_media_type);
//   - a write's strings pass the redaction lint (422 redaction_lint);
//   - a key may be reused with another request (422 idempotency_key_reused),
//     and a create without one from an agent is refused (422
//     idempotency_key_required);
//   - a versioned write needs expected_version (428 version_required) and
//     may find it stale (409 version_conflict);
//   - a batch's items each answer for themselves (ruling R45), so the
//     batch declares neither the role recheck nor the lint;
//   - an approval of a proposal may send another body, a closed proposal
//     or none (proposal_mismatch, request_closed, invalid_reference), or
//     one that rulings R82a and R82b make not proposable since it was
//     made (not_proposable).
//
// busy, outcome_unknown and internal may answer any operation and are not
// listed (core.implicitCodes).
func commonErrors(s *registry.Spec) []string {
	codes := []string{problem.CodeUnauthenticated, problem.CodeTokenRevoked, problem.CodeSessionEnded, problem.CodeAccessRequired}
	add := func(c ...string) { codes = append(codes, c...) }
	tokens := registry.Session | registry.Connection | registry.Personal
	if s.IsFloor() || s.Creds.Has(registry.Web) && s.Creds&tokens == 0 {
		add(problem.CodeHumanOnly)
	}
	if s.HasBody() && (s.Creds.Has(registry.Web) || s.Creds.Has(registry.None)) {
		add(problem.CodeCSRFFailed)
	}
	// A13's rate limits refuse any caller with a credential past its
	// allowance (ratelimit).
	if s.Creds&^registry.None != 0 && !s.SystemOnly {
		add(problem.CodeRateLimited)
	}
	if s.Creds&(registry.Session|registry.Connection) != 0 {
		add(problem.CodeConnectionMismatch)
		if s.Scope.Token() {
			add(problem.CodeScopeMissing)
		}
	} else if s.IsWrite() && s.AdminAgentOpens() {
		// An agent holding Admin sends it by a token, which needs write.
		add(problem.CodeScopeMissing)
	}
	// A batch's items each run as their own command, which rechecks the
	// role and lints the item's strings; the batch itself does neither,
	// so their refusals are the items' (ruling R45).
	if s.IsWrite() && !s.IsBatch() && s.Access == registry.Writer && s.Creds.Has(registry.AgentSession) {
		add(problem.CodeRoleNotHeld)
	}
	in := reflect.TypeOf(s.In)
	shape, err := registry.InputShape(in)
	if err == nil {
		for _, p := range shape.Params {
			if p.In == "path" {
				add(problem.CodeNotFound)
				// An archived workspace takes no write, and only an
				// operator reads it (R364).
				if s.Stream.Named() {
					add(problem.CodeWorkspaceArchived)
				}
				if s.Stream.Named() && s.Creds.Has(registry.AgentSession) {
					add(problem.CodeWorkspaceNotInSession)
				}
				break
			}
		}
		if len(shape.Params) > 0 || shape.Body != nil {
			add(problem.CodeValidationFailed)
		}
		if shape.Body != nil {
			add(problem.CodeTooLarge, problem.CodeUnsupportedMediaType)
		}
	}
	if s.IsWrite() && !s.IsBatch() && hasLintedString(s.In) {
		add(problem.CodeRedactionLint)
	}
	switch s.Key {
	case registry.KeyAccepted:
		add(problem.CodeIdempotencyKeyReused)
	case registry.KeyRequiredForAgents:
		add(problem.CodeIdempotencyKeyReused, problem.CodeIdempotencyKeyRequired)
	}
	if s.Versioned {
		add(problem.CodeVersionRequired, problem.CodeVersionConflict)
	}
	// An approval of a proposal (follow-up plan, section 2): a body other
	// than the one proposed, a proposal no longer open, a key naming none,
	// or a proposal no agent may now make (rulings R82a, R82b).
	if s.Proposable {
		add(problem.CodeProposalMismatch, problem.CodeRequestClosed, problem.CodeInvalidReference, problem.CodeNotProposable)
	}
	return codes
}

// hasLintedString reports whether an input carries a string the lint reads:
// one of class text, identifier or json.
func hasLintedString(in any) bool {
	found := false
	var walk func(t reflect.Type, seen map[reflect.Type]bool)
	walk = func(t reflect.Type, seen map[reflect.Type]bool) {
		for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array || t.Kind() == reflect.Map {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct || seen[t] {
			return
		}
		seen[t] = true
		for _, f := range reflect.VisibleFields(t) {
			if !f.IsExported() || f.Anonymous {
				continue
			}
			switch f.Tag.Get(registry.LintTag) {
			case registry.LintText, registry.LintIdentifier, registry.LintJSON:
				found = true
				return
			}
			walk(f.Type, seen)
		}
	}
	walk(reflect.TypeOf(in), map[reflect.Type]bool{})
	return found
}

// merge returns the union of the lists, sorted and without repeats.
func merge(lists ...[]string) []string {
	set := map[string]bool{}
	for _, l := range lists {
		for _, c := range l {
			set[c] = true
		}
	}
	out := make([]string, 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}
