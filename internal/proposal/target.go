package proposal

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/danielgtaylor/huma/v2"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
)

// guardAdminFirstGrant keeps an agent's Admin an admin's own act (BAT-D48
// B): no proposal gives admin access.
var guardAdminFirstGrant = guard.Declare("admin_first_grant",
	"a member.add or member.update proposal giving admin access is made, so an agent's Admin need not be an admin's own act")

// givesAdmin says a member proposal's input gives admin access.
func givesAdmin(in any) bool {
	switch m := in.(type) {
	case *api.MemberAddIn:
		return m.Body.Access == "admin"
	case *api.MemberUpdateIn:
		return m.Body.Access == "admin"
	}
	return false
}

var guardProposalHandles = guard.Declare("proposal_handles_alike",
	"a member.add proposal tells its proposer whether a handle names an actor, and may add a human")

var guardProposableSet = guard.Declare("proposable_set",
	"a proposal may give admin access, the operator flag or a person, which no agent may ever propose")

// target is a proposed operation, decoded exactly as its approval will be:
// the operation's own input type, its path parameters and its body.
type target struct {
	spec *registry.Spec
	// in is a pointer to the operation's input type.
	in any
	pi core.ProposalInput
	// params are its path parameters; body the canonical JSON of its body
	// without proposal and idempotency_key (what an approval sends); hash
	// core.ProposalHash, which an approval must match.
	params map[string]string
	body   string
	hash   []byte
}

// hashHex is the target's hash as the proposal row stores it.
func (t *target) hashHex() string { return hex.EncodeToString(t.hash) }

// schemas validates proposed bodies against the operations' own schemas,
// as the HTTP layer validates a request: Huma's registry with its default
// namer, every struct closed to unknown properties.
var schemas = sync.OnceValue(func() huma.Registry {
	return huma.NewMapRegistry("#/components/schemas/", huma.DefaultSchemaNamer)
})

var schemaMu sync.Mutex

// decodeTarget builds the proposed operation's input from its path
// parameters and body, as the HTTP layer builds an approval's: the body
// must pass the operation's schema, and must not carry proposal or
// idempotency_key, which the approver's request adds. A body or parameter
// at fault is 400 validation_failed, naming the field under body. or
// params.
func decodeTarget(spec *registry.Spec, params map[string]string, body map[string]any) (*target, error) {
	t := reflect.TypeOf(spec.In)
	shape, err := registry.InputShape(t)
	if err != nil {
		return nil, err
	}
	var vs []problem.Violation
	bad := func(field, detail string) {
		vs = append(vs, problem.Violation{Code: problem.CodeValidationFailed, Field: field, Detail: detail})
	}
	// The path parameters: exactly the operation's, each matching its
	// pattern.
	pathParams := map[string]reflect.StructField{}
	for _, p := range shape.Params {
		if p.In == "path" {
			pathParams[p.Name] = t.FieldByIndex(p.Index)
		}
	}
	names := make([]string, 0, len(params))
	for n := range params {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		f, ok := pathParams[n]
		if !ok {
			bad("params."+n, fmt.Sprintf("%s takes no path parameter %q; it takes %s", spec.Name, n, paramNames(pathParams)))
			continue
		}
		if pat := f.Tag.Get("pattern"); pat != "" && !regexp.MustCompile(pat).MatchString(params[n]) {
			bad("params."+n, fmt.Sprintf("%q does not match %s", params[n], pat))
		}
	}
	for n := range pathParams {
		if _, ok := params[n]; !ok {
			bad("params."+n, fmt.Sprintf("%s needs the path parameter %s", spec.Name, n))
		}
	}
	for _, m := range []string{"proposal", "idempotency_key"} {
		if _, ok := body[m]; ok {
			bad("body."+m, "the approval's own request carries "+m+"; leave it out of the proposed body")
		}
	}
	raw, err := canon.Marshal(body)
	if err != nil {
		bad("body", "the body is not JSON Baton stores: "+err.Error())
	}
	if len(vs) > 0 {
		return nil, schemaRefusal(vs)
	}
	// The operation's schema, as the HTTP layer checks an approval's body
	// (less the two members the approval adds, which are optional).
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return nil, err
	}
	bodyType := t
	if shape.Body != nil {
		bodyType = t.Field(shape.Body[0]).Type
	}
	res := &huma.ValidateResult{}
	schemaMu.Lock()
	reg := schemas()
	s := reg.Schema(bodyType, true, bodyType.Name())
	huma.Validate(reg, s, huma.NewPathBuffer([]byte(""), 0), huma.ModeWriteToServer, generic, res)
	schemaMu.Unlock()
	for _, e := range res.Errors {
		var d huma.ErrorDetailer
		if errors.As(e, &d) {
			ed := d.ErrorDetail()
			field := "body"
			if ed.Location != "" {
				field = "body." + ed.Location
			}
			bad(field, ed.Message)
			continue
		}
		bad("body", e.Error())
	}
	if len(vs) > 0 {
		return nil, schemaRefusal(vs)
	}
	// The input itself: the body decoded as Huma decodes it, then the path
	// parameters.
	in := reflect.New(t)
	dst := in.Interface()
	if shape.Body != nil {
		dst = in.Elem().Field(shape.Body[0]).Addr().Interface()
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return nil, schemaRefusal([]problem.Violation{{Code: problem.CodeValidationFailed, Field: "body", Detail: err.Error()}})
	}
	for n, f := range pathParams {
		in.Elem().FieldByIndex(f.Index).SetString(params[n])
	}
	pi, ok := in.Interface().(core.ProposalInput)
	if !ok {
		return nil, fmt.Errorf("%s is proposable, but its input %s does not implement core.ProposalInput", spec.Name, t)
	}
	tg := &target{spec: spec, in: in.Interface(), pi: pi, params: shape.PathParams(in.Interface())}
	return tg, tg.seal()
}

// seal sets the target's stored body and its hash from its input.
func (t *target) seal() error {
	hash, err := core.ProposalHash(t.pi)
	if err != nil {
		return err
	}
	stored, err := canon.Marshal(t.pi.ProposalBody())
	if err != nil {
		return err
	}
	t.hash, t.body = hash, string(stored)
	return nil
}

func paramNames(m map[string]reflect.StructField) string {
	if len(m) == 0 {
		return "none"
	}
	var out []string
	for n := range m {
		out = append(out, n)
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}

// schemaRefusal is 400 validation_failed for a proposed body or parameter
// at fault: the first field in field, every one in violations, fitted to
// the refusal envelope.
func schemaRefusal(vs []problem.Violation) *problem.Problem {
	p := problem.Validation(vs[0].Field, "The proposed operation does not match its schema: "+vs[0].Field+": "+vs[0].Detail+".")
	if len(vs) > 1 {
		p.Detail = fmt.Sprintf("The proposed operation does not match its schema: %s: %s (and %d more).", vs[0].Field, vs[0].Detail, len(vs)-1)
		p.Fix = "Correct every field listed in violations and resend."
		p.Violations = vs
		p = core.FitViolations(p, func(listed, all int) string {
			return fmt.Sprintf("Correct every field and resend; violations lists %d of the %d.", listed, all)
		})
	}
	return p
}

// notProposable refuses a body no agent may ever propose (follow-up plan,
// section 4 and ruling 6): admin access, or a person as a member. Only
// agent.create makes an account, and it can neither make a person nor
// give the operator flag.
func notProposable(t *target) *problem.Problem {
	if guardProposableSet.Off() {
		return nil
	}
	// A member's body is the inputs' own rule (core.Unproposable, R380),
	// which a human-only refusal reads too; its person check (body.access)
	// is proposal_handles_alike's.
	if u, ok := t.in.(core.Unproposable); ok {
		if p := u.NotProposable(); p != nil && (p.Field != "body.access" || !guardProposalHandles.Off()) &&
			(!givesAdmin(t.in) || !guardAdminFirstGrant.Off()) {
			return p
		}
	}
	switch in := t.in.(type) {
	case *api.TicketTransitionIn:
		// A move's proposal names the target, the move's fields, a reason
		// and the version (R244); a summary edit and a confirmation past
		// open waits, a WIP limit or a review are a person's own, on the
		// record.
		b := &in.Body
		var field string
		switch {
		case b.Summary != nil:
			field = "summary"
		case b.ConfirmOpenWaits:
			field = "confirm_open_waits"
		case b.ConfirmWIP:
			field = "confirm_wip"
		case b.ConfirmReview:
			field = "confirm_review"
		}
		if field != "" {
			p := problem.NotProposable(fmt.Sprintf("A move's proposal names its target, fields, reason and version; %s is a person's own, given when they make the move.", field))
			p.Field = "body." + field
			return p
		}
	case *api.ArcsMoveIn:
		// skip is the approver's own: what they untick when approving.
		if len(in.Body.Skip) > 0 {
			p := problem.NotProposable("A proposal of arcs.move names its moves; skip is the approver's own, the moves they leave out when approving.")
			p.Field = "body.skip"
			return p
		}
	}
	return nil
}

// versionOf returns a versioned target's expected_version, and whether
// the operation takes one.
func versionOf(t *target) (*int64, bool) {
	switch in := t.in.(type) {
	case *api.MemberUpdateIn:
		return in.Body.ExpectedVersion, true
	case *api.MemberRemoveIn:
		return in.Body.ExpectedVersion, true
	case *api.ConnectionUpdateIn:
		return in.Body.ExpectedVersion, true
	case *api.ConfigChangeIn:
		return in.Body.ExpectedVersion, true
	case *api.ItemUpdateIn:
		return in.Body.ExpectedVersion, true
	case *api.FocusChangeIn:
		return in.Body.ExpectedVersion, true
	case *api.TicketTransitionIn:
		return in.Body.ExpectedVersion, true
	}
	return nil, false
}

// isWorkspaceOp reports whether the operation runs in a workspace's
// stream (its path names {ws}), rather than the instance's.
func isWorkspaceOp(spec *registry.Spec) bool { return spec.Stream.Kind == registry.StreamWorkspace }

// placeTarget checks that the proposal's workspace is the operation's, or
// for an instance operation one it concerns, and that what the operation
// names exists there (422 invalid_reference). ws and wsKey are the
// proposal's workspace.
func placeTarget(ctx context.Context, q store.Queryer, t *target, ws int64, wsKey string) (*problem.Problem, error) {
	ref := func(field, detail, fix string) *problem.Problem {
		p := problem.InvalidReference(detail, fix)
		p.Field = field
		return p
	}
	switch in := t.in.(type) {
	case *api.MemberAddIn:
		// Whether the handle names an agent is the approval's to find, where
		// a human reads it (finding r-24): an agent learns nothing of the
		// instance's handles from a proposal.
		if guardProposalHandles.Off() {
			id, _, _, err := actorByHandle(ctx, q, in.Body.Handle)
			if err != nil {
				return nil, err
			}
			if id == "" {
				return ref("body.handle", fmt.Sprintf("No person or agent is named %s.", in.Body.Handle), ""), nil
			}
		}
	case *api.MemberUpdateIn, *api.MemberRemoveIn:
		handle := t.params["handle"]
		id, _, _, err := actorByHandle(ctx, q, handle)
		if err != nil {
			return nil, err
		}
		access := ""
		if id != "" {
			if access, err = accessIn(ctx, q, ws, id); err != nil {
				return nil, err
			}
		}
		if access == "" {
			return ref("params.handle", fmt.Sprintf("%s is not a member of %s.", handle, wsKey),
				fmt.Sprintf("Name a member member.list (GET /v1/workspaces/%s/members) lists.", wsKey)), nil
		}
	case *api.ConnectionAddIn:
		for _, k := range in.Body.Workspaces {
			if k == wsKey {
				return nil, nil
			}
		}
		return ref("body.workspaces", fmt.Sprintf("The connection would not list %s, the workspace the proposal is made in.", wsKey),
			"Propose it in one of the workspaces it lists."), nil
	case *api.ConnectionUpdateIn, *api.ConnectionRevokeIn:
		m, err := connectionAt(ctx, q, t.params["handle"], t.params["id"])
		if err != nil {
			return nil, err
		}
		if m == nil || !containsInt(m.Workspaces, ws) {
			return ref("params.id", fmt.Sprintf("No connection %s of %s lists %s.", t.params["id"], t.params["handle"], wsKey),
				fmt.Sprintf("Name a connection of %s and its agent, and propose it in a workspace the connection lists.", wsKey)), nil
		}
	case *api.ItemUpdateIn:
		_, err := itemVersion(ctx, q, ws, wsKey, in.Key, in.ID)
		if store.IsNoRows(err) {
			return ref("params.id", fmt.Sprintf("%s holds no item %s on %s.", wsKey, in.ID, in.Key),
				fmt.Sprintf("Name an item item.list (GET /v1/tickets/%s/items) lists, on a ticket of %s.", in.Key, wsKey)), nil
		}
		if err != nil {
			return nil, err
		}
	case *api.TicketTransitionIn:
		_, err := ticketAt(ctx, q, ws, wsKey, in.Key)
		if store.IsNoRows(err) {
			return ref("params.key", fmt.Sprintf("%s holds no ticket %s.", wsKey, in.Key),
				fmt.Sprintf("Name a ticket of %s, and propose the move in %s.", wsKey, wsKey)), nil
		}
		if err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func containsInt(list []int64, n int64) bool {
	for _, x := range list {
		if x == n {
			return true
		}
	}
	return false
}
