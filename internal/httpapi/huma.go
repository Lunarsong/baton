// Package httpapi is Baton's HTTP layer: the Huma API built from the
// operation registry, and the checks every request passes before core runs
// it (plan section 2).
//
// This file (the API contract's work package) mounts every operation on Huma
// and passes each request to core.Execute: New serves them, OpenAPI describes
// them, and BindStubs answers an operation no feature package has bound yet.
// The HTTP layer's other files plug in without changing it:
//
//   - a Layer wraps the API's handler (credential extraction, the raw UTF-8
//     check, host and origin checks, security headers, panic recovery, the
//     UI): each adds itself with addLayer from an init function;
//   - the credential a layer extracts reaches the handler through the
//     request's context (withCredential); without one, the handler passes
//     the bearer token or cookie as it came, with no check of its own;
//   - Huma's own refusals (a schema failure, a body over 1 MB or not JSON)
//     go through huma.NewError, which a file may replace.
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
)

var (
	guardSchemaLinks = guard.Declare("huma_schema_links", "keep Huma's default create hooks, which add $schema links to response bodies and schemas")
	guardDocsRoute   = guard.Declare("huma_docs_route", "serve Huma's documentation page, which loads remote scripts, and its schema files")
)

// The API's fixed paths.
const (
	// OpenAPIPath is where Huma serves the description: GET
	// /v1/openapi.json (and .yaml).
	OpenAPIPath = "/v1/openapi"
	// MaxBody is the largest JSON body accepted: 1 MB (plan section 2).
	MaxBody = 1 << 20
)

// The web session cookie's names (plan section 4): browsers refuse a
// __Host- cookie without Secure, so on a loopback origin served over plain
// HTTP it is named baton_session.
const (
	SessionCookie         = "__Host-baton_session"
	SessionCookieLoopback = "baton_session"
)

// mounts holds one typed mount per operation. huma.Register and
// core.BindWrite are generic, and a spec holds its types as values, from
// which Go cannot instantiate a generic function; so each operation's input
// and output types are named here once. A contract change that adds an
// operation adds its line here; New, OpenAPI and BindStubs refuse a registry
// with an operation missing, and CheckMounts reports a line no operation
// uses.
var mounts = []mount{
	// Setup and accounts.
	typed[api.SetupCompleteIn, api.SetupCompleteOut]{},
	typed[api.AuthLoginIn, api.AuthLoginOut]{},
	typed[api.AuthLogoutIn, api.AuthLogoutOut]{},
	typed[api.AuthSessionIn, api.AuthSessionOut]{},
	typed[api.MeUpdateIn, api.MeUpdateOut]{},
	typed[api.MePasswordChangeIn, api.MePasswordChangeOut]{},
	typed[api.PersonCreateIn, api.PersonCreateOut]{},
	typed[api.PersonListIn, api.PersonListOut]{},
	typed[api.PersonUpdateIn, api.PersonUpdateOut]{},
	typed[api.PersonResetLinkIn, api.PersonResetLinkOut]{},
	typed[api.AgentCreateIn, api.AgentCreateOut]{},
	typed[api.AgentListIn, api.AgentListOut]{},
	typed[api.AgentUpdateIn, api.AgentUpdateOut]{},
	typed[api.PasswordLinkAcceptIn, api.PasswordLinkAcceptOut]{},
	// Workspaces and members.
	typed[api.WorkspaceCreateIn, api.WorkspaceCreateOut]{},
	typed[api.WorkspaceArchiveIn, api.WorkspaceArchiveOut]{},
	typed[api.WorkspaceRestoreIn, api.WorkspaceRestoreOut]{},
	typed[api.WorkspaceListIn, api.WorkspaceListOut]{},
	typed[api.WorkspaceGetIn, api.WorkspaceGetOut]{},
	typed[api.ConfigGetIn, api.ConfigGetOut]{},
	typed[api.ConfigChangeIn, api.ConfigChangeOut]{},
	typed[api.ConfigValidateIn, api.ConfigValidateOut]{},
	typed[api.MemberListIn, api.MemberListOut]{},
	typed[api.MemberGetIn, api.MemberGetOut]{},
	typed[api.PersonGetIn, api.PersonGetOut]{},
	typed[api.AgentGetIn, api.AgentGetOut]{},
	typed[api.ConnectionGetIn, api.ConnectionGetOut]{},
	typed[api.SessionGetIn, api.SessionGetOut]{},
	typed[api.TokenGetIn, api.TokenGetOut]{},
	typed[api.MemberAddIn, api.MemberAddOut]{},
	typed[api.MemberUpdateIn, api.MemberUpdateOut]{},
	typed[api.MemberRemoveIn, api.MemberRemoveOut]{},
	// Connections, sessions and tokens.
	typed[api.ConnectionAddIn, api.ConnectionAddOut]{},
	typed[api.ConnectionListIn, api.ConnectionListOut]{},
	typed[api.ConnectionReissueCodeIn, api.ConnectionReissueCodeOut]{},
	typed[api.ConnectionConfirmIn, api.ConnectionConfirmOut]{},
	typed[api.ConnectionRevokeIn, api.ConnectionRevokeOut]{},
	typed[api.ConnectionUpdateIn, api.ConnectionUpdateOut]{},
	typed[api.ConnectionAddWorkspaceIn, api.ConnectionAddWorkspaceOut]{},
	typed[api.ConnectionUpdateBatchIn, api.ConnectionUpdateBatchOut]{},
	typed[api.ConnectionEnrollIn, api.ConnectionEnrollOut]{},
	typed[api.SessionStartIn, api.SessionStartOut]{},
	typed[api.SessionEndIn, api.SessionEndOut]{},
	typed[api.SessionListIn, api.SessionListOut]{},
	typed[api.SessionRevokeIn, api.SessionRevokeOut]{},
	typed[api.TokenCreateIn, api.TokenCreateOut]{},
	typed[api.TokenListIn, api.TokenListOut]{},
	typed[api.TokenRevokeIn, api.TokenRevokeOut]{},
	// Tickets, board and feed.
	typed[api.TicketCreateIn, api.TicketCreateOut]{},
	typed[api.TicketGetIn, api.TicketGetOut]{},
	typed[api.TicketListIn, api.TicketListOut]{},
	typed[api.TicketUpdateIn, api.TicketUpdateOut]{},
	typed[api.TicketTransitionIn, api.TicketTransitionOut]{},
	typed[api.ArcsMoveIn, api.ArcsMoveOut]{},
	typed[api.BoardGetIn, api.BoardGetOut]{},
	typed[api.EventReadIn, api.EventReadOut]{},
	// Summaries and entries (slice 2a).
	typed[api.SummaryGetIn, api.SummaryGetOut]{},
	typed[api.SummaryUpdateIn, api.SummaryUpdateOut]{},
	typed[api.EntryAppendIn, api.EntryAppendOut]{},
	typed[api.EntryListIn, api.EntryListOut]{},
	typed[api.EntryGetIn, api.EntryGetOut]{},
	typed[api.EntrySetStateIn, api.EntrySetStateOut]{},
	// Decisions (slice 2b). decision.deadline is SystemOnly: its mount
	// binds its stub, and build gives it no route.
	typed[api.DecisionRaiseIn, api.DecisionRaiseOut]{},
	typed[api.DecisionAmendIn, api.DecisionAmendOut]{},
	typed[api.DecisionWithdrawIn, api.DecisionWithdrawOut]{},
	typed[api.DecisionReopenIn, api.DecisionReopenOut]{},
	typed[api.DecisionAnswerIn, api.DecisionAnswerOut]{},
	typed[api.DecisionAnswerBatchIn, api.DecisionAnswerBatchOut]{},
	typed[api.TicketTransitionManyIn, api.TicketTransitionManyOut]{},
	typed[api.DecisionRecordIn, api.DecisionRecordOut]{},
	typed[api.DecisionRecordOwnIn, api.DecisionRecordOut]{},
	typed[api.DecisionReclassifyIn, api.DecisionReclassifyOut]{},
	typed[api.DecisionTakeIn, api.DecisionTakeOut]{},
	typed[api.DecisionShareIn, api.DecisionShareOut]{},
	typed[api.DecisionLeanIn, api.DecisionLeanOut]{},
	typed[api.ApprovalShareIn, api.ApprovalShareOut]{},
	typed[api.ApprovalLeanIn, api.ApprovalLeanOut]{},
	typed[api.DecisionGetIn, api.DecisionGetOut]{},
	typed[api.DecisionListIn, api.DecisionListOut]{},
	typed[api.DecisionDeadlineIn, api.DecisionDeadlineOut]{},
	typed[api.ClaimReapIn, api.ClaimReapOut]{},
	typed[api.ServerRestartIn, api.ServerRestartOut]{},
	typed[api.ServerStopIn, api.ServerStopOut]{},
	typed[api.ClockJumpIn, api.ClockJumpOut]{},
	typed[api.ArcTypeUpgradeIn, api.ArcTypeUpgradeOut]{},
	typed[api.DesignTypeUpgradeIn, api.DesignTypeUpgradeOut]{},
	// The slice 2b follow-up: enrolment requests, proposals and
	// provisioning grants (follow-up plan, section 2).
	typed[api.EnrolmentRequestIn, api.EnrolmentRequestOut]{},
	typed[api.EnrolmentStatusIn, api.EnrolmentStatusOut]{},
	typed[api.EnrolmentListIn, api.EnrolmentListOut]{},
	typed[api.EnrolmentGetIn, api.EnrolmentGetOut]{},
	typed[api.EnrolmentApproveIn, api.EnrolmentApproveOut]{},
	typed[api.EnrolmentDenyIn, api.EnrolmentDenyOut]{},
	typed[api.ProposalCreateIn, api.ProposalCreateOut]{},
	typed[api.ProposalListIn, api.ProposalListOut]{},
	typed[api.ProposalGetIn, api.ProposalGetOut]{},
	typed[api.ProposalWithdrawIn, api.ProposalWithdrawOut]{},
	typed[api.ProposalDenyIn, api.ProposalDenyOut]{},
	typed[api.ProposalCollectIn, api.ProposalCollectOut]{},
	typed[api.GrantCreateIn, api.GrantCreateOut]{},
	typed[api.GrantListIn, api.GrantListOut]{},
	typed[api.GrantGetIn, api.GrantGetOut]{},
	typed[api.GrantRevokeIn, api.GrantRevokeOut]{},
	typed[api.WorkspaceGrantCreateIn, api.WorkspaceGrantCreateOut]{},
	typed[api.WorkspaceGrantListIn, api.WorkspaceGrantListOut]{},
	typed[api.WorkspaceGrantEndIn, api.WorkspaceGrantEndOut]{},
	typed[api.ProvisionWorkspaceCreateIn, api.ProvisionWorkspaceCreateOut]{},
	typed[api.ProvisionConnectionAddIn, api.ProvisionConnectionAddOut]{},
	typed[api.ProvisionMemberAddIn, api.ProvisionMemberAddOut]{},
	// Slice 2c: waits, items, links, the owed lists, needs.get, read
	// markers and the feed across workspaces (slice 2c plan, section 2).
	typed[api.WaitAddIn, api.WaitAddOut]{},
	typed[api.WaitCloseIn, api.WaitCloseOut]{},
	typed[api.WaitWithdrawIn, api.WaitWithdrawOut]{},
	typed[api.WaitCancelIn, api.WaitCancelOut]{},
	typed[api.WaitGetIn, api.WaitGetOut]{},
	typed[api.WaitListIn, api.WaitListOut]{},
	typed[api.ItemAddIn, api.ItemAddOut]{},
	typed[api.ItemUpdateIn, api.ItemUpdateOut]{},
	typed[api.ItemGetIn, api.ItemGetOut]{},
	typed[api.ItemListIn, api.ItemListOut]{},
	typed[api.LinkAddIn, api.LinkAddOut]{},
	typed[api.LinkRemoveIn, api.LinkRemoveOut]{},
	typed[api.LinkGetIn, api.LinkGetOut]{},
	typed[api.LinkListIn, api.LinkListOut]{},
	typed[api.OwedListIn, api.OwedListOut]{},
	typed[api.PickupTakeIn, api.PickupTakeOut]{},
	typed[api.InboxListIn, api.InboxListOut]{},
	typed[api.PickupSweepIn, api.PickupSweepOut]{},
	typed[api.NeedsGetIn, api.NeedsGetOut]{},
	typed[api.ReadMarkerSetIn, api.ReadMarkerSetOut]{},
	typed[api.FinishedDismissIn, api.FinishedDismissOut]{},
	typed[api.SaidDoneDismissIn, api.SaidDoneDismissOut]{},
	typed[api.FyiReadIn, api.FyiReadOut]{},
	typed[api.EventListIn, api.EventListOut]{},
	// Slice 4: attachments, the lint, redaction and templates (slice 4
	// plan, section 2). The upload is a multipart route, and the content
	// and thumbnail are file answers (registry.Spec.Raw).
	typed[api.AttachmentUploadIn, api.AttachmentUploadOut]{},
	typed[api.AttachmentListIn, api.AttachmentListOut]{},
	typed[api.TicketPicturesIn, api.TicketPicturesOut]{},
	typed[api.ProgressGetIn, api.ProgressGetOut]{},
	typed[api.AttachmentGetIn, api.AttachmentGetOut]{},
	typed[api.AttachmentContentIn, api.AttachmentFileOut]{},
	typed[api.AttachmentThumbnailIn, api.AttachmentFileOut]{},
	typed[api.AttachmentPageLinkIn, api.AttachmentPageLinkOut]{},
	typed[api.AttachmentWithdrawIn, api.AttachmentWithdrawOut]{},
	typed[api.AdminStorageIn, api.AdminStorageOut]{},
	typed[api.WorkspaceStorageIn, api.WorkspaceStorageOut]{},
	// Slice 2d: the hand-off snapshot, the one-command hand-off, settling
	// items and the session-start digest (slice 2d plan, section 2).
	typed[api.SnapshotGetIn, api.Snapshot]{},
	typed[api.HandoffWriteIn, api.HandoffWriteOut]{},
	typed[api.ItemSettleIn, api.ItemSettleOut]{},
	typed[api.ItemMakeTicketsIn, api.ItemMakeTicketsOut]{},
	typed[api.DigestGetIn, api.Digest]{},
	// Slice 3: claims, reviews, the stream, saved views, notifications,
	// the security list and item cues (slice 3 plan, section 2).
	typed[api.ClaimTakeIn, api.ClaimOut]{},
	typed[api.ClaimRenewIn, api.ClaimRenewOut]{},
	typed[api.ClaimReleaseIn, api.ClaimOut]{},
	typed[api.ClaimTakeoverIn, api.ClaimOut]{},
	typed[api.ClaimBreakIn, api.ClaimOut]{},
	typed[api.ReviewSubmitIn, api.ReviewSubmitOut]{},
	typed[api.EventStreamIn, api.EventListOut]{},
	typed[api.ViewListIn, api.ViewListOut]{},
	typed[api.ViewSaveIn, api.View]{},
	typed[api.ViewDeleteIn, api.ViewDeleteOut]{},
	typed[api.NotificationListIn, api.NotificationListOut]{},
	typed[api.SecurityEventListIn, api.SecurityEventListOut]{},
	typed[api.MeSigninsIn, api.MeSigninsOut]{},
	typed[api.ItemCuesIn, api.ItemCuesOut]{},
	// Arcs: the focus (arcs plan, section 2).
	typed[api.FocusGetIn, api.FocusGetOut]{},
	typed[api.FocusChangeIn, api.FocusChangeOut]{},
	typed[api.FocusValidateIn, api.FocusValidateOut]{},
	typed[api.DocListIn, api.DocListOut]{},
	typed[api.DocReadIn, api.DocReadOut]{},
	typed[api.DocCreateIn, api.DocAck]{},
	typed[api.DocSaveIn, api.DocAck]{},
	typed[api.DocProposeIn, api.DocProposeOut]{},
	typed[api.DocRestoreIn, api.DocAck]{},
	typed[api.DocHistoryIn, api.DocHistoryOut]{},
	typed[api.DocApprovalIn, api.DocApprovalOut]{},
	typed[api.DocCommentIn, api.DocCommentOut]{},
	typed[api.DocCommentStateIn, api.DocCommentOut]{},
	typed[api.DocCommentReopenIn, api.DocCommentOut]{},
	typed[api.DocCommentsIn, api.DocCommentsOut]{},
	typed[api.DocRefsIn, api.DocRefsOut]{},
	typed[api.DocStaleIn, api.DocStaleOut]{},
	typed[api.DocAskIn, api.DocAskOut]{},
	typed[api.DocStillRightIn, api.DocAck]{},
	typed[api.DocAgentSetIn, api.DocAck]{},
	typed[api.DocImportIn, api.DocAck]{},
	typed[api.DocExportIn, api.DocExportOut]{},
	typed[api.DocPrefsIn, api.DocPrefsOut]{},
	typed[api.LintCheckIn, api.LintCheckOut]{},
	typed[api.LintScanIn, api.LintScanOut]{},
	typed[api.LintRuleListIn, api.LintRuleListOut]{},
	typed[api.LintRuleGetIn, api.LintRuleGetOut]{},
	typed[api.LintRuleAddIn, api.LintRuleAddOut]{},
	typed[api.LintRuleUpdateIn, api.LintRuleUpdateOut]{},
	typed[api.LintRuleRemoveIn, api.LintRuleRemoveOut]{},
	typed[api.LintAllowListIn, api.LintAllowListOut]{},
	typed[api.LintMarkListIn, api.LintMarkListOut]{},
	typed[api.AgentCheckCountsIn, api.AgentCheckCountsOut]{},
	typed[api.TicketSimilarIn, api.TicketSimilarOut]{}, typed[api.SearchQueryIn, api.SearchQueryOut]{},
	typed[api.AssigneeSuggestIn, api.AssigneeSuggestOut]{},
	typed[api.SimilarDismissIn, api.SimilarDismissOut]{},
	typed[api.SimilarStatsIn, api.SimilarStatsOut]{},
	typed[api.TicketMarkDuplicateIn, api.TicketMarkDuplicateOut]{},
	typed[api.LintAllowGetIn, api.LintAllowGetOut]{},
	typed[api.LintAllowAddIn, api.LintAllowAddOut]{},
	typed[api.LintAllowUpdateIn, api.LintAllowUpdateOut]{},
	typed[api.LintAllowRemoveIn, api.LintAllowRemoveOut]{},
	typed[api.RedactionPlanIn, api.RedactionPlanOut]{},
	typed[api.RedactionApplyIn, api.RedactionApplyOut]{},
	typed[api.TemplateListIn, api.TemplateListOut]{},
	typed[api.TemplateGetIn, api.TemplateGetOut]{},
	typed[api.TemplateEditIn, api.TemplateEditOut]{},
	typed[api.TemplateActivateIn, api.TemplateActivateOut]{},
	typed[api.TemplateRetireIn, api.TemplateRetireOut]{},
	typed[api.TemplateProposeIn, api.ProposalCreateOut]{},
}

// mount is one operation's types, and what needs them statically.
type mount interface {
	types() (in, out reflect.Type)
	// register adds the operation to Huma, handled by h.
	register(hapi huma.API, op huma.Operation, spec *registry.Spec, h handler)
	// bindStub binds a stub handler to the operation in r.
	bindStub(r *registry.Registry, spec *registry.Spec, answer func(*registry.Spec) error)
	// registerMultipart describes a multipart operation (raw.go) and, when
	// h serves it, mounts it on mux.
	registerMultipart(mux humago.Mux, hapi huma.API, op huma.Operation, spec *registry.Spec, h handler) error
	// formRoute is a JSON or multipart operation's multipart route
	// (raw.go), which build mounts beside Huma's JSON one.
	formRoute(hapi huma.API, op huma.Operation, spec *registry.Spec, h handler) (http.HandlerFunc, error)
}

type typed[I, O any] struct{}

func (typed[I, O]) types() (reflect.Type, reflect.Type) {
	return reflect.TypeFor[I](), reflect.TypeFor[O]()
}

// reply is what every operation answers Huma: a function that writes the
// response itself, so that a write's body is core's canonical bytes (which
// a keyed replay repeats) and the success schema is the spec's output type,
// set on the operation before Huma registers it.
type reply struct {
	Body func(huma.Context)
}

func (typed[I, O]) register(hapi huma.API, op huma.Operation, spec *registry.Spec, h handler) {
	huma.Register(hapi, op, func(ctx context.Context, in *I) (*reply, error) {
		return &reply{Body: func(hc huma.Context) { h(ctx, hc, spec, in) }}, nil
	})
}

func (typed[I, O]) bindStub(r *registry.Registry, spec *registry.Spec, answer func(*registry.Spec) error) {
	if spec.IsWrite() {
		core.BindWrite(r, spec.Name, core.Write[I, struct{}, O]{
			Apply: func(_ *core.Cmd, _ *I, _ *struct{}) (*O, error) {
				if err := answer(spec); err != nil {
					return nil, err
				}
				return new(O), nil
			},
		})
		return
	}
	core.BindRead(r, spec.Name, func(_ context.Context, _ *core.ReadCmd, _ *I) (*O, error) {
		if err := answer(spec); err != nil {
			return nil, err
		}
		return new(O), nil
	})
}

// mountFor finds an operation's typed mount by its input type, and checks
// the output type too.
func mountFor(spec *registry.Spec) (mount, error) {
	in, out := reflect.TypeOf(spec.In), reflect.TypeOf(spec.Out)
	for _, m := range mounts {
		mi, mo := m.types()
		if mi != in {
			continue
		}
		if mo != out {
			return nil, fmt.Errorf("%s: internal/httpapi/huma.go mounts it with output %s, the spec declares %s", spec.Name, mo, out)
		}
		return m, nil
	}
	return nil, fmt.Errorf("%s: internal/httpapi/huma.go has no typed mount for %s; add typed[%s, %s]{} to mounts", spec.Name, in, in, out)
}

// CheckMounts reports every operation in r without a typed mount, and every
// mount no operation uses.
func CheckMounts(r *registry.Registry) error {
	var errs []error
	used := map[reflect.Type]bool{}
	for _, s := range r.AllSpecs() {
		if _, err := mountFor(s); err != nil {
			errs = append(errs, err)
		}
		used[reflect.TypeOf(s.In)] = true
	}
	for _, m := range mounts {
		if in, _ := m.types(); !used[in] {
			errs = append(errs, fmt.Errorf("internal/httpapi/huma.go mounts %s, which no operation declares", in))
		}
	}
	return errors.Join(errs...)
}

// BindStubs binds a stub handler to every operation in r that has none yet,
// so that a server or a test world starts before every feature package has
// bound its operations. answer decides each call: an error refuses it, and
// nil makes the stub succeed with its output type's zero value, recording
// nothing. A nil answer refuses every call with 500 internal, saying the
// handler is not built yet. A batch gets none: core serves it, running
// each item through its item operation's handler or stub.
func BindStubs(r *registry.Registry, answer func(*registry.Spec) error) error {
	if answer == nil {
		answer = notBuilt
	}
	for _, s := range r.AllSpecs() {
		if _, bound := r.Binding(s.Name); bound || s.IsBatch() {
			continue
		}
		m, err := mountFor(s)
		if err != nil {
			return err
		}
		m.bindStub(r, s, answer)
	}
	return nil
}

func notBuilt(spec *registry.Spec) error {
	return problem.Internal(spec.Name + " is declared, but its handler is not built yet.")
}

// handler serves one decoded request.
type handler func(ctx context.Context, hc huma.Context, spec *registry.Spec, in any)

// Layer wraps the API's handler. New applies the layers by Order, lowest
// outermost; a layer sees every request but /healthz and /readyz, which
// internal/app serves itself.
type Layer struct {
	Name  string
	Order int
	Wrap  func(d deps.Deps, next http.Handler) http.Handler
}

var layers []Layer

// addLayer adds a layer. The HTTP layer's other files call it from init.
func addLayer(l Layer) { layers = append(layers, l) }

type credentialKey struct{}

// withCredential returns ctx carrying the credential a layer extracted, for
// the handler to pass to core.Execute as stage 1's input.
func withCredential(ctx context.Context, c core.CredentialInput) context.Context {
	return context.WithValue(ctx, credentialKey{}, c)
}

func credentialFrom(ctx context.Context) (core.CredentialInput, bool) {
	c, ok := ctx.Value(credentialKey{}).(core.CredentialInput)
	return c, ok
}

// New returns the HTTP handler of every operation in r, served by d.Core,
// with the not-found answer for any other path and the OpenAPI description
// at GET /v1/openapi.json, wrapped by every Layer. It panics when an
// operation has no typed mount: a contract change that missed this file.
func New(d deps.Deps, r *registry.Registry) http.Handler {
	s := &server{engine: d.Core, d: d}
	mux, err := newRouteMux(r, s.handle)
	if err != nil {
		panic(fmt.Sprintf("httpapi: %v", err))
	}
	var h http.Handler = mux
	ls := append([]Layer(nil), layers...)
	sort.SliceStable(ls, func(i, j int) bool { return ls[i].Order < ls[j].Order })
	for i := len(ls) - 1; i >= 0; i-- {
		h = ls[i].Wrap(d, h)
	}
	return slowLog(d.Logger, h)
}

// Routes lists every pattern New mounts for r, in the order mounted: each
// routed operation's ("POST /v1/enroll"), Huma's own, which serve the
// API's description, and "/", the not-found answer for any other path.
// The API hostname's block-list test reads it, so a route mounted outside
// the registry cannot go unseen.
func Routes(r *registry.Registry) ([]string, error) {
	mux, err := newRouteMux(r, nil)
	if err != nil {
		return nil, err
	}
	return append([]string(nil), mux.patterns...), nil
}

// routeMux is a ServeMux that keeps each pattern it is given.
type routeMux struct {
	*http.ServeMux
	patterns []string
}

func (m *routeMux) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	m.patterns = append(m.patterns, pattern)
	m.ServeMux.HandleFunc(pattern, h)
}

// newRouteMux builds the API on a new mux: every operation in r, served by
// h (described only, when h is nil), Huma's own routes, and the not-found
// answer for any other path.
func newRouteMux(r *registry.Registry, h handler) (*routeMux, error) {
	mux := &routeMux{ServeMux: http.NewServeMux()}
	if _, err := build(mux, r, h); err != nil {
		return nil, err
	}
	mux.HandleFunc("/", notFound)
	return mux, nil
}

// OpenAPI returns the OpenAPI 3.1 description of every operation in r,
// built without a database, byte for byte as New serves it at GET
// /v1/openapi.json.
func OpenAPI(r *registry.Registry) ([]byte, error) {
	hapi, err := build(http.NewServeMux(), r, nil)
	if err != nil {
		return nil, err
	}
	return json.Marshal(hapi.OpenAPI())
}

// Config returns Huma's settings (plan section 2, each pinned by a test): no
// documentation page, which would load remote scripts; no create hooks,
// which would add a $schema link to every response body and break the
// 200-byte write acknowledgement; the description at /v1/openapi; JSON only;
// unknown query parameters refused.
func Config() huma.Config {
	cfg := huma.DefaultConfig("Baton", "1")
	cfg.Info.Description = "A self-hosted ticket and Kanban tracker for humans and AI coding agents. " +
		"Every write passes one pipeline that checks identity, the redaction lint, authority, the version and the workflow, " +
		"then records a hash-chained event. Refusals are RFC 9457 problem documents with a code, a fix and retryable. " +
		"Humans use a web session (cookie and X-CSRF-Token); agents use session tokens started from a connection token. " +
		api.PeopleSeeProjects
	cfg.OpenAPIPath = OpenAPIPath
	cfg.DocsPath = ""
	cfg.SchemasPath = ""
	cfg.CreateHooks = nil
	if guardDocsRoute.Off() {
		cfg.DocsPath, cfg.SchemasPath = "/v1/docs", "/v1/schemas"
	}
	if guardSchemaLinks.Off() {
		cfg.CreateHooks = huma.DefaultConfig("Baton", "1").CreateHooks
		cfg.SchemasPath = "/v1/schemas"
	}
	cfg.Formats = map[string]huma.Format{"application/json": huma.DefaultJSONFormat, "json": huma.DefaultJSONFormat}
	cfg.RejectUnknownQueryParameters = true
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"bearer": {Type: "http", Scheme: "bearer",
			Description: "A session, connection or personal token; or, for their own operations, a setup, invitation or reset link's token or an enrolment code"},
		"session_cookie": {Type: "apiKey", In: "cookie", Name: SessionCookie,
			Description: "The web session cookie; named " + SessionCookieLoopback + " on a loopback origin served over plain HTTP"},
		"csrf": {Type: "apiKey", In: "header", Name: "X-CSRF-Token",
			Description: "Required with the cookie on every request other than GET; auth.session returns it"},
	}
	return cfg
}

// build creates the Huma API on mux and mounts every operation in r on it.
// With h nil, the operations are described but never served.
func build(mux humago.Mux, r *registry.Registry, h handler) (huma.API, error) {
	fm := &formMux{Mux: mux, forms: map[string]http.HandlerFunc{}}
	hapi := humago.New(fm, Config())
	hreg := hapi.OpenAPI().Components.Schemas
	problemRef := problemSchema(hreg)
	if h == nil {
		h = func(_ context.Context, hc huma.Context, _ *registry.Spec, _ any) {
			writeProblem(hc, problem.Internal("This API is only described, not served."))
		}
	}
	var errs []error
	for _, s := range r.Specs() {
		m, err := mountFor(s)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		// A SystemOnly operation has no route (slice 2b plan, ruling 3):
		// Specs lists none, and none is ever mounted.
		if !s.Routed() {
			continue
		}
		op := operation(s, hreg, problemRef)
		if s.IsBatch() {
			batchProblems(hreg, s, problemRef)
		}
		if s.Raw == registry.RawMultipart {
			if err := m.registerMultipart(mux, hapi, op, s, h); err != nil {
				errs = append(errs, err)
			}
			continue
		}
		if s.Raw == registry.RawJSONOrMultipart {
			form, err := m.formRoute(hapi, op, s, h)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			fm.forms[s.Method+" "+s.Path] = form
			m.register(hapi, op, s, h)
			describeForm(hapi, op)
			continue
		}
		m.register(hapi, op, s, h)
	}
	errs = append(errs, boolOrWord(hreg))
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	prune(hapi.OpenAPI())
	return hapi, nil
}

// boolOrWords are the config's values that take a boolean or one word. Huma
// describes their Go type, an interface, as taking any value; each is
// described instead as one of a boolean and its word, which the schema
// check holds a request to and the UI's types follow.
var boolOrWords = []struct{ schema, property, word string }{
	{"Guards", "review_by_other", "session"},
}

// boolOrWord describes each of boolOrWords as a boolean or its word.
func boolOrWord(hreg huma.Registry) error {
	all := hreg.Map()
	for _, b := range boolOrWords {
		s, ok := all[b.schema]
		if !ok || s.Properties[b.property] == nil {
			return fmt.Errorf("httpapi: no %s.%s to describe as a boolean or %q", b.schema, b.property, b.word)
		}
		word := &huma.Schema{Type: huma.TypeString, Enum: []any{b.word}}
		word.PrecomputeMessages()
		p := &huma.Schema{Description: s.Properties[b.property].Description,
			OneOf: []*huma.Schema{{Type: huma.TypeBoolean}, word}}
		p.PrecomputeMessages()
		s.Properties[b.property] = p
	}
	return nil
}

// operation describes one spec for Huma: its route and summary, its
// success response from the spec's output type, a problem response per
// status its errors use, its credentials as security requirements, and the
// spec's rules as the x-baton extension.
func operation(s *registry.Spec, hreg huma.Registry, problemRef *huma.Schema) huma.Operation {
	op := huma.Operation{
		OperationID:   s.Name,
		Method:        s.Method,
		Path:          s.Path,
		Summary:       s.Summary,
		Tags:          []string{strings.SplitN(s.Name, ".", 2)[0]},
		DefaultStatus: s.SuccessStatus(),
		MaxBodyBytes:  MaxBody,
		Security:      security(s),
		Extensions:    map[string]any{"x-baton": extension(s)},
		Responses:     map[string]*huma.Response{},
		// A schema refusal past its envelope lists its fields in this
		// order (fitSchemaRefusal).
		Metadata: map[string]any{fieldOrder: declaredFields(s.In)},
	}
	out := reflect.TypeOf(s.Out)
	body, hint := out, s.Name+"Response"
	if f, ok := out.FieldByName("Body"); ok && f.IsExported() {
		body = f.Type
	}
	ok := &huma.Response{
		Description: http.StatusText(s.SuccessStatus()),
		Content:     map[string]*huma.MediaType{"application/json": {Schema: hreg.Schema(body, true, hint)}},
	}
	if s.Raw == registry.RawFile {
		// A file answer's body is the file's bytes; a 304 has none.
		ok.Content = fileContent()
		op.Responses[strconv.Itoa(http.StatusNotModified)] = &huma.Response{Description: "Not Modified: If-None-Match names the file's ETag"}
	}
	if _, stream := s.In.(api.EventStreamIn); stream {
		// The stream answers server-sent events (R207, B3-G2).
		ok.Content = map[string]*huma.MediaType{"text/event-stream": {Schema: &huma.Schema{Type: huma.TypeString,
			Description: "Server-sent events: each frame's id is the cursor map to resume after its event, and its data the event, " +
				"as event.list lists it; a comment keeps a quiet stream open, and a refusal after the start is a last frame, event: problem"}}}
	}
	for _, f := range reflect.VisibleFields(out) {
		if name := f.Tag.Get("header"); name != "" && name != "Content-Type" {
			if ok.Headers == nil {
				ok.Headers = map[string]*huma.Param{}
			}
			ok.Headers[name] = &huma.Param{Description: f.Tag.Get("doc"), Schema: &huma.Schema{Type: huma.TypeString}}
		}
	}
	op.Responses[strconv.Itoa(s.SuccessStatus())] = ok
	byStatus := map[int][]string{}
	for _, c := range s.Errors {
		if i, found := problem.Lookup(c); found {
			byStatus[i.Status] = append(byStatus[i.Status], c)
		}
	}
	// Any operation may meet a server error or a busy lock; a write's
	// failed COMMIT leaves its outcome unknown (G16).
	byStatus[http.StatusInternalServerError] = append(byStatus[http.StatusInternalServerError], problem.CodeInternal)
	if s.IsWrite() {
		byStatus[http.StatusInternalServerError] = append(byStatus[http.StatusInternalServerError], problem.CodeOutcomeUnknown)
	}
	byStatus[http.StatusServiceUnavailable] = append(byStatus[http.StatusServiceUnavailable], problem.CodeBusy)
	for status, codes := range byStatus {
		sort.Strings(codes)
		op.Responses[strconv.Itoa(status)] = &huma.Response{
			Description: http.StatusText(status) + ": " + strings.Join(codes, ", "),
			Content:     map[string]*huma.MediaType{"application/problem+json": {Schema: problemRef}},
		}
	}
	return op
}

// batchProblems describes a batch reply's per-item problem as the
// ProblemDocument every refusal is (ruling R45): the output type holds it
// as any, which describes nothing.
func batchProblems(hreg huma.Registry, s *registry.Spec, problemRef *huma.Schema) {
	out := reflect.TypeOf(s.Out)
	if f, ok := out.FieldByName("Body"); ok && f.IsExported() {
		out = f.Type
	}
	reply := hreg.SchemaFromRef(hreg.Schema(out, true, s.Name+"Response").Ref)
	if reply == nil || reply.Properties["results"] == nil || reply.Properties["results"].Items == nil {
		return
	}
	result := hreg.SchemaFromRef(reply.Properties["results"].Items.Ref)
	if result == nil || result.Properties["problem"] == nil {
		return
	}
	doc := result.Properties["problem"].Description
	result.Properties["problem"] = &huma.Schema{Ref: problemRef.Ref, Description: doc}
}

// security states which credentials an operation accepts, as alternatives.
func security(s *registry.Spec) []map[string][]string {
	var out []map[string][]string
	if s.Creds.Has(registry.Web) {
		if s.HasBody() {
			out = append(out, map[string][]string{"session_cookie": {}, "csrf": {}})
		} else {
			out = append(out, map[string][]string{"session_cookie": {}})
		}
	}
	if s.Creds&^(registry.Web|registry.None) != 0 {
		out = append(out, map[string][]string{"bearer": {}})
	}
	if s.Creds.Has(registry.None) {
		out = append(out, map[string][]string{})
	}
	return out
}

// Extension is the x-baton member of each operation: the spec's rules, for
// generated clients and readers of the description.
type Extension struct {
	Credentials  []string `json:"credentials"`
	Access       string   `json:"access"`
	Scope        string   `json:"scope"`
	Floor        bool     `json:"floor"`
	AdminAgents  bool     `json:"admin_agents,omitempty" doc:"An agent holding Admin in the call's workspace calls it too, by its session or a connection token, as a full admin; never an Operator or Self operation"`
	Bookkeeping  bool     `json:"bookkeeping,omitempty"`
	Raw          string   `json:"raw,omitempty" doc:"multipart for a body of multipart/form-data, json_or_multipart for a body of JSON or of multipart/form-data whose body part is that JSON and whose file parts follow it, file for an answer that is a file's bytes"`
	Stream       string   `json:"stream,omitempty"`
	Batch        string   `json:"batch,omitempty"`
	Proposable   bool     `json:"proposable,omitempty"`
	Key          string   `json:"key,omitempty"`
	Versioned    bool     `json:"versioned,omitempty"`
	Errors       []string `json:"errors"`
	Events       []string `json:"events,omitempty"`
	SecretFields []string `json:"secret_fields,omitempty"`
	Reissue      string   `json:"reissue,omitempty"`
}

func extension(s *registry.Spec) Extension {
	x := Extension{Credentials: s.Creds.Kinds(), Access: s.Access.String(), Scope: s.Scope.String(), Floor: s.IsFloor(),
		Bookkeeping: s.Bookkeeping, Raw: s.Raw.String(), Batch: s.Batch, Proposable: s.Proposable, Versioned: s.Versioned, Errors: s.Errors,
		Events: s.Events, Reissue: s.Reissue, AdminAgents: core.AdminAgentOpens(s)}
	switch s.Stream.Kind {
	case registry.StreamInstance:
		x.Stream = "instance"
	case registry.StreamWorkspace:
		x.Stream = "workspace:" + s.Stream.Param
	case registry.StreamTicket:
		x.Stream = "ticket:" + s.Stream.Param
	case registry.StreamDecision:
		x.Stream = "decision:" + s.Stream.Param
	case registry.StreamProposal:
		x.Stream = "proposal:" + s.Stream.Param
	}
	if s.IsWrite() {
		switch s.Key {
		case registry.KeyNone:
			x.Key = "none"
		case registry.KeyAccepted:
			x.Key = "accepted"
		case registry.KeyRequiredForAgents:
			x.Key = "required_for_agents"
		case registry.KeyRequired:
			x.Key = "required"
		}
	}
	for _, p := range registry.SecretPaths(reflect.TypeOf(s.Out)) {
		x.SecretFields = append(x.SecretFields, strings.Join(p, "."))
	}
	return x
}

// ProblemDocument describes every refusal's body (appendix B): the fixed
// members problem.Problem writes, in its order, and any extra members, such
// as allowed, from, to, waits, withheld or end_reason.
type ProblemDocument struct {
	Type         string              `json:"type" doc:"urn:baton:problem:<code>"`
	Title        string              `json:"title" doc:"The HTTP status text"`
	Status       int                 `json:"status"`
	Code         string              `json:"code"`
	Detail       string              `json:"detail"`
	Field        string              `json:"field,omitempty" doc:"The input field a validation_failed refers to"`
	Fix          string              `json:"fix" doc:"What to do about it"`
	Retryable    bool                `json:"retryable" doc:"True only when the identical request may succeed later: busy, rate_limited, and outcome_unknown under an idempotency key"`
	RetryAfterMs int64               `json:"retry_after_ms,omitempty"`
	WhoCan       *problem.WhoCan     `json:"who_can,omitempty" doc:"Who could make the request; on every 403"`
	FixCall      *problem.FixCall    `json:"fix_call,omitempty" doc:"A corrected request"`
	Current      any                 `json:"current,omitempty" doc:"The object as it stands, in compact form (version_conflict)"`
	EventsSince  []problem.EventRef  `json:"events_since,omitempty" doc:"Up to 10 events since the version sent (version_conflict)"`
	Violations   []problem.Violation `json:"violations,omitempty" doc:"Every broken rule, at once"`
}

// problemSchema registers ProblemDocument, with every code as an enum and
// extra members allowed, and returns a reference to it.
func problemSchema(hreg huma.Registry) *huma.Schema {
	ref := hreg.Schema(reflect.TypeFor[ProblemDocument](), true, "ProblemDocument")
	if s := hreg.SchemaFromRef(ref.Ref); s != nil {
		s.AdditionalProperties = true
		if code := s.Properties["code"]; code != nil {
			for _, c := range problem.Codes() {
				code.Enum = append(code.Enum, c)
			}
		}
	}
	return ref
}

// prune removes the component schemas no operation refers to, so that the
// description does not change with whatever huma.NewError returns (Huma
// registers its error type's schema for every operation).
func prune(o *huma.OpenAPI) {
	all := o.Components.Schemas.Map()
	keep := map[string]bool{}
	var visit func(v any)
	visit = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, val := range x {
				if s, ok := val.(string); ok && k == "$ref" {
					name := strings.TrimPrefix(s, "#/components/schemas/")
					if !keep[name] {
						keep[name] = true
						if sch, ok := all[name]; ok {
							visit(asJSON(sch))
						}
					}
					continue
				}
				visit(val)
			}
		case []any:
			for _, val := range x {
				visit(val)
			}
		}
	}
	visit(asJSON(o.Paths))
	for name := range all {
		if !keep[name] {
			delete(all, name)
		}
	}
}

func asJSON(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out any
	_ = json.Unmarshal(b, &out)
	return out
}

// server passes each request to the engine.
type server struct {
	engine *core.Engine
	d      deps.Deps
}

// handle is the plain handler: it takes the credential a layer extracted or
// else the bearer token or cookie as they came, runs the operation through
// core.Execute, and writes its reply or refusal.
func (s *server) handle(ctx context.Context, hc huma.Context, spec *registry.Spec, in any) {
	noteRequest(ctx, hc, spec)
	if s.engine == nil {
		writeProblem(hc, problem.Internal("No engine serves "+spec.Name+"."))
		return
	}
	cred, ok := credentialFrom(ctx)
	if !ok {
		cred = plainCredential(hc)
	}
	if st, ok := in.(*api.EventStreamIn); ok {
		s.stream(ctx, hc, spec, cred, st)
		return
	}
	cred.ReadLimit = askedReadLimit(hc, spec)
	rep, err := s.engine.Execute(ctx, spec.Name, cred, in)
	if err != nil {
		if p := problem.As(err); p != nil {
			writeProblem(hc, p)
			return
		}
		if ctx.Err() != nil {
			return // the caller left; no one is there to answer
		}
		writeProblem(hc, problem.Internal(spec.Name+" failed inside the server."))
		return
	}
	if spec.Raw == registry.RawFile {
		writeFile(hc, rep)
		return
	}
	if !takesMarks(hc) {
		rep.Value = withBarePlaces(rep.Value)
	}
	s.writeReply(ctx, hc, rep)
}

// plainCredential reads the request's credential as it came: the bearer
// token, the session cookie and its CSRF token, the origin headers and the
// direct peer's address. It applies no rule of its own.
func plainCredential(hc huma.Context) core.CredentialInput {
	c := core.CredentialInput{
		Method:       hc.Method(),
		CSRF:         hc.Header("X-CSRF-Token"),
		Origin:       hc.Header("Origin"),
		SecFetchSite: hc.Header("Sec-Fetch-Site"),
		Host:         hc.Host(),
	}
	if b, ok := strings.CutPrefix(hc.Header("Authorization"), "Bearer "); ok {
		c.Bearer = strings.TrimSpace(b)
	}
	for _, name := range []string{SessionCookie, SessionCookieLoopback} {
		if ck, err := huma.ReadCookie(hc, name); err == nil && ck.Value != "" {
			c.Cookie = ck.Value
			break
		}
	}
	if ap, err := netip.ParseAddrPort(hc.RemoteAddr()); err == nil {
		c.Addr = ap.Addr().Unmap()
	}
	return c
}

// writeReply writes a success: a write's canonical body as core made it
// (a replay's included), or a read's output as JSON, with any header the
// output names, and a session token's notices as its last member.
func (s *server) writeReply(ctx context.Context, hc huma.Context, rep *core.Reply) {
	body := rep.Body
	if body == nil {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(registry.OutputBody(rep.Value)); err != nil {
			writeProblem(hc, problem.Internal("The response could not be encoded."))
			return
		}
		body = bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	}
	body = withNotices(ctx, s.d, rep, hc.Query("wait") != "", body)
	if rep.Value != nil {
		setHeaders(hc, rep.Value)
	}
	hc.SetHeader("Content-Type", "application/json")
	hc.SetStatus(rep.Status)
	_, _ = hc.BodyWriter().Write(body)
}

// setHeaders sets the response headers an output's header-tagged fields
// hold: a string, or a list of them.
func setHeaders(hc huma.Context, out any) {
	v := reflect.ValueOf(out)
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return
	}
	for _, f := range reflect.VisibleFields(v.Type()) {
		name := f.Tag.Get("header")
		if name == "" || !f.IsExported() {
			continue
		}
		switch fv := v.FieldByIndex(f.Index); fv.Kind() {
		case reflect.String:
			if fv.String() != "" {
				hc.SetHeader(name, fv.String())
			}
		case reflect.Slice:
			for i := 0; i < fv.Len(); i++ {
				if s, ok := fv.Index(i).Interface().(string); ok && s != "" {
					hc.AppendHeader(name, s)
				}
			}
		}
	}
}

// writeProblem writes a refusal as application/problem+json, with
// Retry-After when it carries retry_after_ms. An internal problem httpapi
// built itself is counted here.
func writeProblem(hc huma.Context, p *problem.Problem) {
	body, err := p.MarshalJSON()
	if err != nil {
		body = []byte(`{"status":500,"code":"internal","detail":"The refusal could not be encoded.","fix":"This is a bug in Baton: report it with the time of the request.","retryable":false}`)
		p = problem.Internal("The refusal could not be encoded.")
	}
	countInternal(hc.Context(), p)
	hc.SetHeader("Content-Type", "application/problem+json")
	if p.RetryAfterMs > 0 {
		hc.SetHeader("Retry-After", strconv.FormatInt((p.RetryAfterMs+999)/1000, 10))
	}
	hc.SetStatus(p.Status)
	_, _ = hc.BodyWriter().Write(body)
}

// notFound answers any path no operation serves, and an operation's path
// with another method, with the 404 of plan section 2's status table.
func notFound(w http.ResponseWriter, r *http.Request) {
	p := problem.NotFound("The path " + r.Method + " " + r.URL.Path)
	p.Fix = "The API is described at GET " + OpenAPIPath + ".json."
	body, err := p.MarshalJSON()
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write(body)
}
