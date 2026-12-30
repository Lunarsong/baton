package core

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	"baton/internal/canon"
	"baton/internal/guard"
	"baton/internal/lint"
	"baton/internal/store"
)

var (
	guardActorCopy = guard.Declare("actor_copy",
		"an event records only its actor's ids, so its handle, host label, role and client are whatever they are when read")
	guardHumanRoles = guard.Declare("human_roles", "a human's event records no role labels, so which role authorised a move is lost once a label is removed")
)

// ChainHash is an event's hash: the SHA-256 of the RFC 8785 canonical JSON
// of what store.Event.HashFields covers (appendix E7).
func ChainHash(e *store.Event) string { return canon.SHA256(canon.MustMarshal(e.HashFields())) }

// ActorJSON is what an event records of its actor, as at write time (I4):
// id, handle, kind, credential kind and id, connection and host label, session,
// acting role in the event's workspace, a human's role labels there (roles,
// read under the lock: humans act with all their labels), responsible
// human, launched_by, the client, and the model and harness as the client
// reported them. Empty values are left out.
func ActorJSON(a *Actor, ws int64, roles []string) map[string]any {
	m := map[string]any{}
	set := func(k, v string) {
		if v != "" {
			m[k] = v
		}
	}
	set("id", a.ID)
	set("kind", a.Kind)
	if guardActorCopy.Off() {
		set("session", a.SessionID)
		set("connection", a.ConnectionID)
		return m
	}
	set("handle", a.Handle)
	set("credential", a.Cred)
	set("credential_id", a.CredentialID)
	set("connection", a.ConnectionID)
	set("host_label", a.HostLabel)
	if a.HostReported && a.HostLabel != "" {
		m["host_label_reported"] = true
	}
	set("session", a.SessionID)
	if ws > 0 {
		set("role", a.Roles[ws])
		if len(roles) > 0 {
			m["roles"] = roles
		}
	}
	set("responsible", a.Responsible)
	set("client", a.Client)
	set("model", a.Model)
	set("harness", a.Harness)
	set("harness_version", a.HarnessVersion)
	return m
}

// appendEvent appends an event to a locked stream: the next sequence number,
// the canonical payload and its hash, the actor and its four copied
// columns, and the chain hash over all of them and the previous hash.
func (w *wtx) appendEvent(ws int64, a *Actor, in EventIn, key string) (int64, error) {
	st, ok := w.streams[ws]
	if !ok {
		return 0, fmt.Errorf("%s: event %s for stream %d, which the command has not locked", w.op, in.Type, ws)
	}
	if !st.loaded { // only with the lock guard off: read the head as late as possible
		seq, hash, err := store.StreamHead(w.ctx, w.tx, ws)
		if err != nil {
			return 0, err
		}
		st.seq, st.hash, st.loaded = seq, hash, true
	}
	tickets := in.TicketIDs
	if tickets == nil {
		tickets = []string{}
	}
	payload := in.Payload
	if payload == nil {
		payload = map[string]any{}
	}
	pb, err := canon.Marshal(payload)
	if err != nil {
		return 0, fmt.Errorf("%s: event %s payload: %w", w.op, in.Type, err)
	}
	roles, err := w.humanLabels(a, ws)
	if err != nil {
		return 0, err
	}
	ab, err := canon.Marshal(ActorJSON(a, ws, roles))
	if err != nil {
		return 0, fmt.Errorf("%s: event %s actor: %w", w.op, in.Type, err)
	}
	e := store.Event{
		WS: ws, Seq: st.seq + 1, At: w.now,
		Actor: string(ab), ActorID: a.ID, ActorKind: a.Kind, ActorSessionID: a.SessionID, ActorConnectionID: a.ConnectionID,
		Type: in.Type, ObjectType: in.ObjectType, ObjectID: in.ObjectID, VersionAfter: in.VersionAfter,
		TicketIDs: string(canon.MustMarshal(tickets)), Payload: string(pb), PayloadHash: canon.SHA256(pb),
		PrevHash: st.hash, LintRulesetVersion: lint.DefaultsVersion, IdempotencyKey: key,
	}
	if e.LintRulesetVersion, err = w.lintVersion(ws); err != nil {
		return 0, err
	}
	e.Hash = ChainHash(&e)
	if err := store.InsertEvent(w.ctx, w.tx, &e); err != nil {
		return 0, err
	}
	st.seq, st.hash, st.dirty = e.Seq, e.Hash, true
	return e.Seq, nil
}

// lintVersion is the ruleset version an event of stream ws records (slice
// 4 plan, ruling 6): the workspace's lint_version, read under the lock and
// kept for the rest of the command, or Baton's defaults' version on the
// instance stream and for a workspace whose row the command has not
// written yet.
func (w *wtx) lintVersion(ws int64) (int64, error) {
	if ws <= 0 {
		return lint.DefaultsVersion, nil
	}
	if v, ok := w.lintVersions[ws]; ok {
		return v, nil
	}
	var v int64
	err := w.tx.QueryRowContext(w.ctx, "SELECT lint_version FROM workspace WHERE id = ?", ws).Scan(&v)
	switch {
	case store.IsNoRows(err):
		return lint.DefaultsVersion, nil
	case err != nil:
		return 0, err
	}
	if w.lintVersions == nil {
		w.lintVersions = map[int64]int64{}
	}
	w.lintVersions[ws] = v
	return v, nil
}

// humanLabels returns the role labels a human actor holds in workspace ws,
// read under the lock and kept for the rest of the command, or nil for
// any other actor, the instance stream, or a human who is no member.
func (w *wtx) humanLabels(a *Actor, ws int64) ([]string, error) {
	if a == nil || a.Kind != KindHuman || ws <= 0 || a.ID == "" || guardHumanRoles.Off() {
		return nil, nil
	}
	if l, ok := w.labels[ws]; ok {
		return l, nil
	}
	var text string
	err := w.tx.QueryRowContext(w.ctx, "SELECT role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, a.ID).Scan(&text)
	var labels []string
	switch {
	case store.IsNoRows(err):
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal([]byte(text), &labels); err != nil {
			return nil, fmt.Errorf("membership role_labels: %w", err)
		}
	}
	if w.labels == nil {
		w.labels = map[int64][]string{}
	}
	w.labels[ws] = labels
	return labels, nil
}

// The audience parties' forms (slice 2c plan, ruling 20).
// AudienceArcsApprovers is the arcs permission's approvers (arcs plan,
// section 3; R188): admins and people at edit, and agents whose token
// holds arcs_approve.
const (
	AudienceArcsApprovers = "arcs_approvers"
	AudienceActor         = "actor:"
	AudienceRole          = "role:"
	AudienceAnyHuman      = "any_human"
)

var guardAudienceDeclared = guard.Declare("audience_declared",
	"a command's events are written with no audience, so addressed_to=me never reads them")

var guardUnaddressed = guard.Declare("event_unaddressed",
	"an event that names its tickets and tells no one is addressed to their assignees and holders all the same")

// AudienceFunc adds parties to a workspace event's audience, in its
// command: the ticket package's adds the assignees of the tickets the
// event names (appendix A9: changes on tickets a party is assigned).
type AudienceFunc func(c *Cmd, in *EventIn) ([]string, error)

var (
	audienceMu  sync.Mutex
	audienceFns = map[string]AudienceFunc{}
)

// UseAudience registers fn under name, replacing any registered so; a nil
// fn removes it. Emit calls every one for each workspace event.
func UseAudience(name string, fn AudienceFunc) {
	audienceMu.Lock()
	defer audienceMu.Unlock()
	if fn == nil {
		delete(audienceFns, name)
		return
	}
	audienceFns[name] = fn
}

// AudienceRegistered reports whether an AudienceFunc is registered under
// name; internal/app refuses to start without the claim package's.
func AudienceRegistered(name string) bool {
	audienceMu.Lock()
	defer audienceMu.Unlock()
	return audienceFns[name] != nil
}

// audience is an event's whole audience: the parties its command named,
// and those every registered AudienceFunc adds, unless it is Unaddressed.
func (c *Cmd) audience(stream int64, in *EventIn) ([]string, error) {
	if stream == store.InstanceStream || stream == 0 || in.Unaddressed && !guardUnaddressed.Off() {
		return in.Audience, nil
	}
	audienceMu.Lock()
	names := make([]string, 0, len(audienceFns))
	for n := range audienceFns {
		names = append(names, n)
	}
	sort.Strings(names)
	fns := make([]AudienceFunc, 0, len(names))
	for _, n := range names {
		fns = append(fns, audienceFns[n])
	}
	audienceMu.Unlock()
	out := append([]string(nil), in.Audience...)
	for _, fn := range fns {
		more, err := fn(c, in)
		if err != nil {
			return nil, err
		}
		out = append(out, more...)
	}
	return out, nil
}

// addressEvent writes the event's audience (EventIn.Audience): one
// event_audience row per party named, each once, in the command's
// transaction. The rows sit outside the hash chain. An instance event
// carries none.
func (w *wtx) addressEvent(ws, seq int64, in EventIn) error {
	if len(in.Audience) == 0 || guardAudienceDeclared.Off() {
		return nil
	}
	if ws == 0 {
		return fmt.Errorf("%s: event %s names an audience, which only a workspace's events carry", w.op, in.Type)
	}
	return w.addParties(ws, seq, in.Type, in.Audience)
}

// addParties adds parties to the audience of event seq, each once, keeping
// those it has. typ is the event's type, for an error's words.
func (w *wtx) addParties(ws, seq int64, typ string, add []string) error {
	if guardAudienceDeclared.Off() {
		return nil
	}
	parties := append([]string(nil), add...)
	sort.Strings(parties)
	for i, p := range parties {
		if i > 0 && p == parties[i-1] {
			continue
		}
		if !validAudience(p) {
			return fmt.Errorf("%s: event %s: audience %q is not actor:<id>, role:<label>, any_human or arcs_approvers", w.op, typ, p)
		}
		if _, err := w.tx.ExecContext(w.ctx, "INSERT INTO event_audience (workspace_id, seq, party) VALUES (?, ?, ?) ON CONFLICT DO NOTHING", ws, seq, p); err != nil {
			return fmt.Errorf("%s: event %s audience: %w", w.op, typ, err)
		}
	}
	return nil
}

// validAudience reports whether p is a stored audience party.
func validAudience(p string) bool {
	if p == AudienceAnyHuman || p == AudienceArcsApprovers {
		return true
	}
	for _, prefix := range []string{AudienceActor, AudienceRole} {
		if rest, ok := strings.CutPrefix(p, prefix); ok {
			return rest != ""
		}
	}
	return false
}
