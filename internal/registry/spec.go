// Package registry declares Baton's operations: one Spec per operation, from
// which the HTTP routes and the OpenAPI file are generated (design 1.1,
// appendix A1). internal/api declares every spec; feature packages bind a
// handler to each by name (core.BindWrite, core.BindRead); Validate refuses
// to let the server start unless every spec is complete and bound with its
// declared types.
package registry

import (
	"net/http"
	"strings"

	"baton/internal/guard"
)

// Spec declares one operation.
type Spec struct {
	// Name is the operation's dotted name, such as "ticket.update".
	Name string
	// Method and Path are its HTTP route, such as PATCH /v1/tickets/{key}.
	Method, Path string
	// Summary is one line for the OpenAPI file and `baton ops`.
	Summary string
	// Creds is the set of credential kinds that may call it.
	Creds Cred
	// Access is the access the caller needs.
	Access Access
	// Scope is the token scope needed.
	Scope Scope
	// Floor marks the human-only floor: only a web session passes. Admin
	// and Operator operations are always floor (IsFloor).
	Floor bool
	// Stream is the event stream the write locks first: the instance, or a
	// workspace named by a path parameter or by a ticket key's prefix. A
	// read declares it too when it reads one workspace, so that
	// preauthorization can find the workspace. c.LockWorkspaces adds more.
	Stream Stream
	// Key is the write's idempotency-key rule.
	Key KeyRule
	// Versioned marks a write that takes expected_version.
	Versioned bool
	// In and Out are zero values of the input and output types.
	In, Out any
	// Errors lists every problem code the operation may return: OpenAPI,
	// the tests and the soak's allow-lists use it, and test builds fail a
	// request that returns any other.
	Errors []string
	// Events lists every event type the operation may record.
	Events []string
	// Status is the status of a success; 0 means 200. Creates declare 201.
	Status int
	// Reissue names the operation (or operations) that issue a new secret
	// after a keyed replay withheld one: "connection.reissue_code" for
	// connection.add. Required when Out has a field tagged secret:"true".
	Reissue string
	// ReadOnly marks an operation sent with a body (POST) that changes
	// nothing: a dry run such as config.validate. It is bound with
	// core.BindRead, takes no lock, records no event and passes no lint;
	// over a cookie it still needs the CSRF token and the same origin,
	// which go by the HTTP method.
	ReadOnly bool
	// Bookkeeping marks an operation sent with a body (POST) that writes
	// only bookkeeping, outside a command (appendix E2): read_marker.set,
	// which moves the caller's own read marker (slice 2c plan, section 2).
	// Like a ReadOnly operation it is bound with core.BindRead, takes no
	// lock and records no event; over a cookie it still needs the CSRF
	// token and the same origin, which go by the HTTP method. Only a web
	// session sends it, so it is on the floor.
	Bookkeeping bool
	// Batch names the item operation of a batch (slice 2b plan, ruling 2;
	// ruling R45): decision.answer_batch's is decision.answer. core serves
	// a batch itself, with no handler bound: it identifies the caller once
	// (the CSRF check included), then runs each item through the item
	// operation as its own command, with the same credential and its own
	// idempotency key, the batch's key plus "#" and the item's index, and
	// answers 200 with a result per item, in order. The batch's input
	// implements BatchInput; it declares no stream, events or version, and
	// its key rule is KeyRequired.
	Batch string
	// BatchMax is the most items a batch holds, MaxBatchItems when zero and
	// at most BatchItemsLimit. Its key must leave room for "#" and the last
	// item's index within 128 characters.
	BatchMax int
	// SystemOnly marks an operation only the server's own jobs run, through
	// core's ExecuteAs with a system actor (slice 2b plan, ruling 3;
	// ruling R48): it has no route, no tool and no CLI command, so its
	// Method and Path are empty, it lists no credential kind, and its
	// access is System. core refuses it to every other caller as an
	// unknown operation, before identifying the credential.
	SystemOnly bool
	// Proposable marks an admin operation an agent may propose and a human
	// then approves by sending it with "proposal": "PA-P7" and the body
	// exactly as proposed (follow-up plan, section 2; ruling 5). Its spec
	// is otherwise unchanged: it is a floor write, so only a human's web
	// session sends it, and core consumes the proposal at stage 7, after
	// the operation's own floor and access checks, through the proposal
	// hook (core.ProposalHook). Its input implements ProposalInput.
	Proposable bool
	// OriginOptional marks an operation that takes no credential and is
	// sent by a device rather than a browser: enrolment.request (ruling
	// R82f). The HTTP layer accepts it with no Origin and no
	// Sec-Fetch-Site, as a command-line client sends it; one naming an
	// origin, or sent with a browser's Sec-Fetch-Site, is still held to
	// the server's own origin, so a cross-site page cannot file requests
	// from a visitor's browser. auth.login keeps the full check.
	OriginOptional bool
	// OperatorReach marks an operation on the proposal stream that an
	// operator in a web session reaches in any workspace, a member there
	// or not: proposal.get and proposal.deny (ruling R88). Proposals are
	// of admin operations, and operators act at instance level, so core
	// lets such an operator past stage 2a's membership check, the access
	// check and their recheck under the lock; the handler decides what the
	// operator may do. Approving a proposal is the operation itself, whose
	// access is unchanged.
	OperatorReach bool
	// Raw marks an operation whose request body or answer is not JSON
	// (slice 4 plan, sections 2 and 4): RawMultipart, an upload streamed
	// as multipart/form-data, or RawFile, an answer that is a file's bytes.
	// The HTTP layer still serves it inside its layers (the host check,
	// the credential and the same-origin check, the security headers), and
	// core still runs every stage; only the body or the answer travels
	// outside Huma's JSON.
	Raw Raw
}

// Raw says how an operation's body or answer travels when it is not JSON.
type Raw uint8

const (
	// RawNone is a JSON body, or none, and a JSON answer.
	RawNone Raw = iota
	// RawMultipart is a write whose body is multipart/form-data, streamed:
	// the HTTP layer sets the input's path parameters and hands the body
	// to its ReadMultipart (MultipartInput), which reads the form's small
	// parts, the idempotency key among them, and keeps the file's part,
	// whose bytes the write's Prepare phase streams outside the lock.
	RawMultipart
	// RawFile is a read whose answer is a file: its output implements
	// FileAnswer, and the HTTP layer streams the bytes with the headers the
	// output's header-tagged fields hold.
	RawFile
	// RawJSONOrMultipart is a write whose body is JSON, served as any
	// operation's, or multipart/form-data: a part named body holding the
	// same JSON, then files, which the input's ReadMultipart reads up to
	// the first file and keeps for the write's Prepare phase to stream, as
	// RawMultipart's file (doc.import's pictures, R340).
	RawJSONOrMultipart
)

func (r Raw) String() string {
	switch r {
	case RawMultipart:
		return "multipart"
	case RawFile:
		return "file"
	case RawJSONOrMultipart:
		return "json_or_multipart"
	}
	return ""
}

// IsWrite reports whether the operation is a command: every method but
// GET, unless the spec is ReadOnly or Bookkeeping. A SystemOnly operation,
// which has no method, is a write.
func (s *Spec) IsWrite() bool { return s.Method != http.MethodGet && !s.ReadOnly && !s.Bookkeeping }

// IsBatch reports whether the operation is a batch of another's items.
func (s *Spec) IsBatch() bool { return s.Batch != "" }

// adminTemplateOps are the template operations an agent holding Admin
// calls (BAT-D48 B): Writer access with Floor, which are config.
var adminTemplateOps = map[string]bool{"template.edit": true, "template.activate": true, "template.retire": true}

// AdminAgentOpens says an agent holding Admin may call the operation
// (BAT-D48 B): every Admin-access operation but person.* and agent.*,
// which stay with operators and people as the Operator operations do, and
// the three template operations. Never an Operator or Self operation.
func (s *Spec) AdminAgentOpens() bool {
	if adminTemplateOps[s.Name] {
		return true
	}
	return s.Access == Admin && !strings.HasPrefix(s.Name, "person.") && !strings.HasPrefix(s.Name, "agent.")
}

// Routed reports whether the operation has an HTTP route: every one but a
// SystemOnly operation.
func (s *Spec) Routed() bool { return !s.SystemOnly }

// HasBody reports whether the operation is sent with a method other than
// GET: a write, a ReadOnly dry run or Bookkeeping. Such a request over a
// cookie needs the CSRF token and the same origin.
func (s *Spec) HasBody() bool { return s.Method != http.MethodGet }

// IsFloor reports whether only a web session passes: Floor, and every Admin
// and Operator operation (guard floor_pinned).
func (s *Spec) IsFloor() bool {
	return s.Floor || (s.Access == Admin || s.Access == Operator) && !guardFloorPinned.Off()
}

// guardFloorPinned is the floor's own guard (follow-up plan, section 4):
// with it off, an Admin or Operator operation is floor only when it says
// so, so the floor set shrinks.
var guardFloorPinned = guard.Declare("floor_pinned",
	"an Admin or Operator operation is not on the human-only floor unless its spec sets Floor")

// SuccessStatus returns Status, or 200.
func (s *Spec) SuccessStatus() int {
	if s.Status == 0 {
		return http.StatusOK
	}
	return s.Status
}

// AllowsError reports whether code is in Errors.
func (s *Spec) AllowsError(code string) bool {
	for _, c := range s.Errors {
		if c == code {
			return true
		}
	}
	return false
}

// Cred is a set of credential kinds.
type Cred uint16

// The credential kinds (plan section 2's notation).
const (
	// Web is a human's web session: cookie plus CSRF token. Only it passes
	// the human-only floor.
	Web Cred = 1 << iota
	// AgentSession is an agent run's session token.
	AgentSession
	// CLISession is a human's CLI session token, started with a personal
	// token.
	CLISession
	// Connection is a connection token: it only starts sessions and reads.
	Connection
	// Personal is a personal token: it only starts human CLI sessions.
	Personal
	// Link is a setup, invitation or password-reset link.
	Link
	// Code is an enrolment code.
	Code
	// None is no credential at all (auth.login).
	None
	// Request is an enrolment request's code (bt_r_; follow-up plan,
	// section 2): it polls its own request and, once a human approved it,
	// is exchanged for a connection token by connection.enroll, once, from the
	// install id and address that asked.
	Request
)

// The plan's shorthands: a session is either kind of session token; read
// accepts a web session, a session token or a connection token; write accepts
// a web session or a session token.
const (
	Session    = AgentSession | CLISession
	ReadCreds  = Web | Session | Connection
	WriteCreds = Web | Session
)

var credNames = []struct {
	c    Cred
	name string
}{
	{Web, "web_session"}, {AgentSession, "agent_session"}, {CLISession, "cli_session"}, {Connection, "connection_token"},
	{Personal, "personal_token"}, {Link, "link"}, {Code, "enrolment_code"}, {None, "none"},
	{Request, "enrolment_request"},
}

// Has reports whether every kind in k is in c.
func (c Cred) Has(k Cred) bool { return k != 0 && c&k == k }

// Kinds names the kinds in c.
func (c Cred) Kinds() []string {
	var out []string
	for _, n := range credNames {
		if c&n.c != 0 {
			out = append(out, n.name)
		}
	}
	return out
}

func (c Cred) String() string { return strings.Join(c.Kinds(), "|") }

// Access is the access an operation needs.
type Access uint8

const (
	accessUnset Access = iota
	// Viewer is read access: any member of the workspace, viewers
	// included.
	Viewer
	// Writer is member, agent or admin access to the workspace.
	Writer
	// Admin is admin of the workspace (or of every workspace the operation
	// touches). Always floor.
	Admin
	// Operator is the instance's operator flag. Always floor.
	Operator
	// Self is the caller acting on its own account, session or token, or a
	// single-use link or code acting as its own authority.
	Self
	// Public needs no prior authority: auth.login, which proves it.
	Public
	// System is the server's own jobs, through a system actor: a
	// SystemOnly operation's access (slice 2b plan, ruling 3).
	System
)

var accessNames = map[Access]string{Viewer: "viewer", Writer: "writer", Admin: "admin", Operator: "operator", Self: "self", Public: "public",
	System: "system"}

func (a Access) String() string {
	if n, ok := accessNames[a]; ok {
		return n
	}
	return "unset"
}

// Scope is the token scope an operation needs.
type Scope uint8

const (
	scopeUnset Scope = iota
	// Read is the read scope.
	Read
	// Write is the write scope.
	Write
	// NoScope marks an operation no scoped token calls: one that only a
	// web session, a link, a code or no credential reaches.
	NoScope
	// Decide is the decide scope (design 6; slice 2b plan, ruling 5):
	// answering and taking decisions. It is a scope of its own, which
	// write does not imply, so a connection answers decisions only once an
	// admin grants it, on the record.
	Decide
	// Propose is the propose scope (design 6, extended to admin
	// proposals; follow-up plan, ruling 9): proposing an admin operation
	// for a human to approve. Only a human gives it, to a connection; no
	// other scope implies it, and no provisioning grant gives it.
	Propose
	// Provision is the provision scope (follow-up plan, ruling 9): using a
	// provisioning grant to add connections and agent members within its
	// ceiling. Only a human gives it; no other scope implies it, and no
	// grant gives it.
	Provision
	// Attach is the attach scope (design 6; slice 4 plan, ruling 36):
	// uploading and withdrawing attachments, evidence written as files.
	// No other scope implies it: a grant, a provisioned connection and a
	// person's token carry it only when they name it.
	Attach
	// Claim is the claim scope (design 6; R85c): taking, renewing,
	// releasing and taking over claims. Write implies it, read at
	// authorisation, so no stored scope is rewritten.
	Claim
	// ArcsPropose, Arcs and ArcsApprove are an agent's levels of the arcs
	// permission (arcs plan, ruling 6; BAT-D41, BAT-D44): propose only
	// (validating and proposing focus changes), edit (changing the focus)
	// and edit and approve (also approving a plan and accepting an
	// outcome). A connection holds at most one; each allows what the
	// levels below it allow. No other scope implies them.
	ArcsPropose
	Arcs
	ArcsApprove
)

func (s Scope) String() string {
	switch s {
	case Read:
		return "read"
	case Write:
		return "write"
	case NoScope:
		return "none"
	case Decide:
		return "decide"
	case Propose:
		return "propose"
	case Provision:
		return "provision"
	case Attach:
		return "attach"
	case Claim:
		return "claim"
	case ArcsPropose:
		return "arcs_propose"
	case Arcs:
		return "arcs"
	case ArcsApprove:
		return "arcs_approve"
	}
	return "unset"
}

// Token reports whether tokens carry the scope: read, write, decide,
// propose, provision, attach, claim or one of the arcs permission's three.
func (s Scope) Token() bool {
	return s == Read || s == Write || s == Decide || s == Propose || s == Provision || s == Attach || s == Claim ||
		s == ArcsPropose || s == Arcs || s == ArcsApprove
}

// ScopedInput is implemented by an input (a pointer to it) whose body
// names what the call does, so the token scope it needs is read from the
// body: core checks it at stage 2a in place of the operation's own (R256:
// proposal.create of focus.change needs the arcs permission at propose
// only or above, every other operation the propose scope).
type ScopedInput interface {
	// InputScope is the scope the call needs, given the operation's own,
	// and what needs it, as scope_missing names it.
	InputScope(declared Scope) (need Scope, what string)
}

// LoadScopedInput is implemented by an input (a pointer to it) whose call
// needs the token scope of what it acts on, which stage 2a has not read:
// core skips the operation's own scope there, and the handler's Load
// checks the scope with core.Cmd.NeedScope once it has read its target
// (R257: proposal.withdraw and proposal.collect need the scope their
// proposal's create needed).
type LoadScopedInput interface {
	ScopeOnLoad()
}

// StreamKind says which stream an operation locks first.
type StreamKind uint8

const (
	streamUnset StreamKind = iota
	// StreamInstance is the instance stream (identity writes, A4).
	StreamInstance
	// StreamWorkspace is the workspace whose key a path parameter holds.
	StreamWorkspace
	// StreamTicket is the workspace named by a ticket key's prefix ("PA" in
	// PA-7), held by a path parameter.
	StreamTicket
	// StreamDecision is the workspace named by a decision key's prefix
	// ("PA" in PA-D7), held by a path parameter (slice 2b plan, ruling
	// R40): a decision key names its workspace as a ticket key does, so
	// every operation on /v1/decisions/{key} locks or reads that
	// workspace, and a caller outside it gets the 404 of an unknown key.
	StreamDecision
	// StreamProposal is the workspace named by a proposal key's prefix
	// ("PA" in PA-P7), held by a path parameter (follow-up plan, section
	// 2), located as StreamDecision is (ruling R40): a caller outside the
	// workspace gets the 404 of an unknown key.
	StreamProposal
)

// Stream is the stream an operation locks first.
type Stream struct {
	Kind StreamKind
	// Param is the path parameter naming the workspace key or ticket key.
	Param string
}

// Instance is the instance stream.
var Instance = Stream{Kind: StreamInstance}

// Workspace is the workspace whose key the path parameter param holds.
func Workspace(param string) Stream { return Stream{Kind: StreamWorkspace, Param: param} }

// Ticket is the workspace of the ticket whose key the path parameter param
// holds.
func Ticket(param string) Stream { return Stream{Kind: StreamTicket, Param: param} }

// Decision is the workspace of the decision whose key (PA-D7) the path
// parameter param holds (ruling R40).
func Decision(param string) Stream { return Stream{Kind: StreamDecision, Param: param} }

// Proposal is the workspace of the proposal whose key (PA-P7) the path
// parameter param holds (follow-up plan, section 2).
func Proposal(param string) Stream { return Stream{Kind: StreamProposal, Param: param} }

// Named reports whether the stream is a workspace named by a path
// parameter: a workspace key, or a ticket, decision or proposal key's
// prefix.
func (s Stream) Named() bool {
	return s.Kind == StreamWorkspace || s.Kind == StreamTicket || s.Kind == StreamDecision || s.Kind == StreamProposal
}

// KeyRule is a write's idempotency-key rule (appendix A1, A8).
type KeyRule uint8

const (
	keyUnset KeyRule = iota
	// KeyNone takes no key (session.start, whose reply is its token).
	KeyNone
	// KeyAccepted accepts a key from anyone.
	KeyAccepted
	// KeyRequiredForAgents accepts a key and requires one from agents
	// (creates).
	KeyRequiredForAgents
	// KeyRequired requires a key from every caller: a batch, whose items'
	// keys derive from it (ruling R45). Its schema makes the key required,
	// so a request without one is refused whole (400).
	KeyRequired
)

// The lint classes of string input fields (appendix D2), set with a
// `lint:"..."` struct tag on every string field of a write's input.
const (
	LintTag        = "lint"
	LintText       = "text"
	LintIdentifier = "identifier"
	LintSecret     = "secret"
	LintJSON       = "json"
)

// SecretTag marks an output field that carries a secret shown once:
// `secret:"true"`. core never stores it for a replay (plan section 3).
const SecretTag = "secret"
