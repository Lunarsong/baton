package decision

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The events and object type of decisions (appendix A10; slice 2b plan,
// section 2).
const (
	ObjectType = "decision"

	EventRaised       = "decision.raised"
	EventAmended      = "decision.amended"
	EventWithdrawn    = "decision.withdrawn"
	EventReopened     = "decision.reopened"
	EventAnswered     = "decision.answered"
	EventRecorded     = "decision.recorded"
	EventReclassified = "decision.reclassified"
	EventTaken        = "decision.taken"
	EventSuperseded   = "decision.superseded"
	EventOverridden   = "decision.overridden"
	EventDefaulted    = "decision.defaulted"
	EventEscalated    = "decision.escalated"
	EventMoot         = "decision.moot"
	EventStood        = "ratification.stood"
)

// The addressee that names any human member (design 8).
const anyHuman = "any_human"

// rolePrefix starts an addressee, delegate or ratifier naming a role.
const rolePrefix = "role:"

// row is one decision, as its row holds it. addressee, delegated_to and
// ratified_by hold a member's handle, role:<label> or any_human (handles
// never change); raised_by is the raiser's id, with its identity
// copied as at the raise (I4).
type row struct {
	ID     string
	WS     int64
	WSKey  string
	Number int64

	Kind, Question, Context string
	Options                 []api.DecisionOption
	Rec                     *api.DecisionRecommendation
	DefaultOption           string
	Deadline                int64
	OnDeadline              string
	OnDeadlineSent          string
	// Addressee is the first of Addressees, everyone the request asks
	// (R406); a row from before the list reads as a list of one.
	Addressee              string
	Addressees             []string
	Urgency                string
	Evidence               []api.EvidenceRef
	Looks                  []api.DecisionLook
	RequiresRatification   bool
	State                  string
	Ratification           string
	RatifiedBy             string
	RatificationDue        int64
	EffectiveAnswerID      string
	SupersedesID           string
	SupersedesVersion      int64
	SupersededByID         string
	ReclassifiedToID       string
	UnrelatedTo            []string
	DelegatedTo            string
	EscalatedAt            int64
	Source                 string
	RaisedBy, RaisedByKind string
	RaisedCredential       string
	RaisedSession          string
	RaisedConnection       string
	CreatedSeq             int64
	TakenBy                string
	TakenUntil             int64
	SearchText             string
	Version                int64
	CreatedAt, UpdatedAt   int64
	UpdatedBy              string
	// Shares and Leanings (R406 part 4) are read by withShares, not with
	// the row.
	Shares   []share
	Leanings []leaning
}

// Key is the decision's key: PA-D7.
func (d *row) Key() string { return keyOf(d.WSKey, d.Number) }

func keyOf(ws string, n int64) string { return ws + "-D" + strconv.FormatInt(n, 10) }

// closed reports whether the decision takes no plain answer: answered,
// defaulted, withdrawn or moot.
func (d *row) closed() bool {
	switch d.State {
	case api.DecisionAnswered, api.DecisionDefaulted, api.DecisionWithdrawn, api.DecisionMoot:
		return true
	}
	return false
}

// pending reports whether the decision still waits for an answer: open or
// delegated.
func (d *row) pending() bool { return d.State == api.DecisionOpen || d.State == api.DecisionDelegated }

// option returns the option of key k, or nil.
func (d *row) option(k string) *api.DecisionOption {
	for i := range d.Options {
		if d.Options[i].Key == k {
			return &d.Options[i]
		}
	}
	return nil
}

const rowColumns = `d.id, d.workspace_id, w.key, d.number, d.kind, d.question, d.context, d.options, COALESCE(d.recommendation, ''),
	COALESCE(d.default_option, ''), COALESCE(d.deadline, 0), COALESCE(d.on_deadline, ''), COALESCE(d.on_deadline_sent, ''),
	d.addressee, d.urgency, d.evidence, d.requires_ratification, d.state, COALESCE(d.ratification, ''), COALESCE(d.ratified_by, ''),
	COALESCE(d.ratification_due, 0), COALESCE(d.effective_answer_id, ''), COALESCE(d.supersedes_id, ''),
	COALESCE(d.supersedes_version, 0), COALESCE(d.superseded_by_id, ''), COALESCE(d.reclassified_to_id, ''), d.unrelated_to,
	COALESCE(d.delegated_to, ''), COALESCE(d.escalated_at, 0), COALESCE(d.source, ''), d.raised_by, d.raised_by_kind,
	d.raised_credential, d.raised_session_id, d.raised_connection_id, d.created_seq, COALESCE(d.taken_by, ''),
	COALESCE(d.taken_until, 0), d.search_text, d.version, d.created_at, d.updated_at, d.updated_by, d.looks, d.addressees`

const rowFrom = " FROM decision d JOIN workspace w ON w.id = d.workspace_id"

func scanRow(sc interface{ Scan(...any) error }) (*row, error) {
	d := &row{}
	var opts, rec, ev, unrelated, looks, addrs string
	var rr int64
	if err := sc.Scan(&d.ID, &d.WS, &d.WSKey, &d.Number, &d.Kind, &d.Question, &d.Context, &opts, &rec, &d.DefaultOption, &d.Deadline,
		&d.OnDeadline, &d.OnDeadlineSent, &d.Addressee, &d.Urgency, &ev, &rr, &d.State, &d.Ratification, &d.RatifiedBy,
		&d.RatificationDue, &d.EffectiveAnswerID, &d.SupersedesID, &d.SupersedesVersion, &d.SupersededByID, &d.ReclassifiedToID,
		&unrelated, &d.DelegatedTo, &d.EscalatedAt, &d.Source, &d.RaisedBy, &d.RaisedByKind, &d.RaisedCredential, &d.RaisedSession,
		&d.RaisedConnection, &d.CreatedSeq, &d.TakenBy, &d.TakenUntil, &d.SearchText, &d.Version, &d.CreatedAt, &d.UpdatedAt,
		&d.UpdatedBy, &looks, &addrs); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(addrs), &d.Addressees); err != nil {
		return nil, fmt.Errorf("decision %s: addressees: %w", d.ID, err)
	}
	if len(d.Addressees) == 0 {
		d.Addressees = []string{d.Addressee}
	}
	if err := json.Unmarshal([]byte(looks), &d.Looks); err != nil {
		return nil, fmt.Errorf("decision %s: looks: %w", d.ID, err)
	}
	d.Looks = nonNilLooks(d.Looks)
	d.RequiresRatification = rr == 1
	if err := json.Unmarshal([]byte(opts), &d.Options); err != nil {
		return nil, fmt.Errorf("decision %s: options: %w", d.ID, err)
	}
	if rec != "" {
		d.Rec = &api.DecisionRecommendation{}
		if err := json.Unmarshal([]byte(rec), d.Rec); err != nil {
			return nil, fmt.Errorf("decision %s: recommendation: %w", d.ID, err)
		}
	}
	if err := json.Unmarshal([]byte(ev), &d.Evidence); err != nil {
		return nil, fmt.Errorf("decision %s: evidence: %w", d.ID, err)
	}
	if err := json.Unmarshal([]byte(unrelated), &d.UnrelatedTo); err != nil {
		return nil, fmt.Errorf("decision %s: unrelated_to: %w", d.ID, err)
	}
	if d.Options == nil {
		d.Options = []api.DecisionOption{}
	}
	if d.Evidence == nil {
		d.Evidence = []api.EvidenceRef{}
	}
	return d, nil
}

// byNumber reads a decision by its number in a workspace; nil when there
// is none.
func byNumber(ctx context.Context, q store.Queryer, ws, n int64) (*row, error) {
	d, err := scanRow(q.QueryRowContext(ctx, "SELECT "+rowColumns+rowFrom+" WHERE d.workspace_id = ? AND d.number = ?", ws, n))
	if store.IsNoRows(err) {
		return nil, nil
	}
	return d, err
}

// byID reads a decision by its id in a workspace; nil when there is none.
func byID(ctx context.Context, q store.Queryer, ws int64, id string) (*row, error) {
	if id == "" {
		return nil, nil
	}
	d, err := scanRow(q.QueryRowContext(ctx, "SELECT "+rowColumns+rowFrom+" WHERE d.workspace_id = ? AND d.id = ?", ws, id))
	if store.IsNoRows(err) {
		return nil, nil
	}
	return d, err
}

// byKey reads the decision a key names in workspace ws, or the 404 of an
// unknown decision: the same refusal core gives a key outside the caller's
// scope (ruling R40).
func byKey(ctx context.Context, q store.Queryer, ws int64, key string) (*row, error) {
	_, n, ok := core.SplitDecisionKey(key)
	if !ok {
		return nil, problem.NotFound("Decision " + key)
	}
	d, err := byNumber(ctx, q, ws, n)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, problem.NotFound("Decision " + key)
	}
	return d, nil
}

// refByKey reads the decision a key names in workspace ws for a reference
// in a request (supersedes, unrelated_to): nil when there is none or the
// key names another workspace.
func refByKey(ctx context.Context, q store.Queryer, ws int64, wsKey, key string) (*row, error) {
	k, n, ok := core.SplitDecisionKey(key)
	if !ok || k != wsKey {
		return nil, nil
	}
	return byNumber(ctx, q, ws, n)
}

// answer is one answer row: insert-only (I13).
type answer struct {
	ID, DecisionID       string
	Seq                  int64
	Kind, Option         string
	Text, Comment        string
	Reasoning            string
	Evidence             []api.EvidenceRef
	Images               []api.DecisionImage
	DelegateTo           string
	Overrides            string
	RequestsRatification bool
	HumanBacked          bool
	ConfigVersion        int64
	Addressee            string
	Source               string
	By, ByKind           string
	Credential           string
	CredentialID         string
	Session, Connection  string
	HostLabel            string
	ActingRole           string
	Client, ClientHint   string
	Batch                string
	At                   int64
}

// viaToken reports whether a human answered from a token: shown "via
// token", never human-backed (appendix A3).
func (a *answer) viaToken() bool {
	return a.ByKind == core.KindHuman && a.Credential != core.CredWebSession
}

const answerColumns = `a.id, a.decision_id, a.seq, a.kind, COALESCE(a.option_key, ''), COALESCE(a.text, ''), COALESCE(a.comment, ''),
	COALESCE(a.reasoning, ''), a.evidence, COALESCE(a.delegate_to, ''), COALESCE(a.overrides_answer_id, ''), a.requests_ratification,
	a.human_backed, a.config_version, COALESCE(a.addressee, ''), COALESCE(a.source, ''), a.answered_by, a.answered_by_kind,
	a.credential, a.credential_id, a.session_id, a.connection_id, a.host_label, a.acting_role, a.client, COALESCE(a.client_hint, ''),
	COALESCE(a.batch, ''), a.at, a.images`

func scanAnswer(sc interface{ Scan(...any) error }) (*answer, error) {
	a := &answer{}
	var ev, images string
	var rr, hb int64
	if err := sc.Scan(&a.ID, &a.DecisionID, &a.Seq, &a.Kind, &a.Option, &a.Text, &a.Comment, &a.Reasoning, &ev, &a.DelegateTo,
		&a.Overrides, &rr, &hb, &a.ConfigVersion, &a.Addressee, &a.Source, &a.By, &a.ByKind, &a.Credential, &a.CredentialID,
		&a.Session, &a.Connection, &a.HostLabel, &a.ActingRole, &a.Client, &a.ClientHint, &a.Batch, &a.At, &images); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(images), &a.Images); err != nil {
		return nil, fmt.Errorf("answer %s: images: %w", a.ID, err)
	}
	a.RequestsRatification, a.HumanBacked = rr == 1, hb == 1
	if err := json.Unmarshal([]byte(ev), &a.Evidence); err != nil {
		return nil, fmt.Errorf("answer %s: evidence: %w", a.ID, err)
	}
	if a.Evidence == nil {
		a.Evidence = []api.EvidenceRef{}
	}
	return a, nil
}

// answersOf reads a decision's answers, oldest first.
func answersOf(ctx context.Context, q store.Queryer, ws int64, decisionID string) ([]*answer, error) {
	rows, err := q.QueryContext(ctx, "SELECT "+answerColumns+" FROM decision_answer a WHERE a.workspace_id = ? AND a.decision_id = ? ORDER BY a.seq",
		ws, decisionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*answer
	for rows.Next() {
		a, err := scanAnswer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// answerByID reads one answer; nil when there is none.
func answerByID(ctx context.Context, q store.Queryer, ws int64, id string) (*answer, error) {
	if id == "" {
		return nil, nil
	}
	a, err := scanAnswer(q.QueryRowContext(ctx, "SELECT "+answerColumns+" FROM decision_answer a WHERE a.workspace_id = ? AND a.id = ?", ws, id))
	if store.IsNoRows(err) {
		return nil, nil
	}
	return a, err
}

// humanBacked reports whether a decision is human-backed (appendix A6): its
// effective answer was given, recorded, overridden or ratified by a human
// in a web session.
func humanBacked(d *row, eff *answer) bool {
	if eff == nil {
		return false
	}
	return eff.HumanBacked || d.Ratification == api.RatificationRatified
}

// inForce reports whether a decision is in force (appendix A6): it has an
// effective answer and is neither superseded nor marked reclassified.
func inForce(d *row) bool {
	return d.EffectiveAnswerID != "" && d.SupersededByID == "" && d.ReclassifiedToID == "" &&
		(d.State == api.DecisionAnswered || d.State == api.DecisionDefaulted)
}

// space is a workspace as the decision operations read it: its key, its
// config and config version.
type space struct {
	ID            int64
	Key           string
	Config        workflow.Config
	ConfigVersion int64
	EventSeq      int64
}

func loadSpace(ctx context.Context, q store.Queryer, ws int64) (*space, error) {
	sp := &space{ID: ws}
	var cfg string
	if err := q.QueryRowContext(ctx, "SELECT key, config, config_version, event_seq FROM workspace WHERE id = ?", ws).
		Scan(&sp.Key, &cfg, &sp.ConfigVersion, &sp.EventSeq); err != nil {
		return nil, fmt.Errorf("workspace %d: %w", ws, err)
	}
	if err := json.Unmarshal([]byte(cfg), &sp.Config); err != nil {
		return nil, fmt.Errorf("workspace %s: config: %w", sp.Key, err)
	}
	return sp, nil
}

// member is one member of a workspace, as authority reads it.
type member struct {
	ID, Handle, Kind, Access string
	Labels                   []string
	Disabled                 bool
}

func (m *member) holds(role string) bool { return contains(m.Labels, role) }

// writes reports whether the member can write: not a viewer, not
// disabled.
func (m *member) writes() bool { return m.Access != "viewer" && !m.Disabled }

// members reads every member of a workspace, by handle.
func members(ctx context.Context, q store.Queryer, ws int64) ([]*member, error) {
	rows, err := q.QueryContext(ctx, `SELECT p.id, p.handle, p.kind, m.access, m.role_labels, CASE WHEN p.disabled_at IS NULL THEN 0 ELSE 1 END
		FROM membership m JOIN actor p ON p.id = m.actor_id WHERE m.workspace_id = ? ORDER BY p.handle`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*member
	for rows.Next() {
		m := &member{}
		var labels string
		var dis int64
		if err := rows.Scan(&m.ID, &m.Handle, &m.Kind, &m.Access, &labels, &dis); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(labels), &m.Labels); err != nil {
			return nil, fmt.Errorf("membership role_labels: %w", err)
		}
		m.Disabled = dis == 1
		out = append(out, m)
	}
	return out, rows.Err()
}

// handleOf reads an actor's handle by id; "" when there is none.
func handleOf(ctx context.Context, q store.Queryer, id string) (string, error) {
	if id == "" || id == "system" {
		return id, nil
	}
	var h string
	err := q.QueryRowContext(ctx, "SELECT handle FROM actor WHERE id = ?", id).Scan(&h)
	if store.IsNoRows(err) {
		return "", nil
	}
	return h, err
}

// handles reads the handles of actor ids.
func handles(ctx context.Context, q store.Queryer, ids []string) (map[string]string, error) {
	out := map[string]string{"system": "system"}
	var want []any
	for _, id := range uniq(ids) {
		if id != "" && id != "system" {
			want = append(want, id)
		}
	}
	if len(want) == 0 {
		return out, nil
	}
	rows, err := q.QueryContext(ctx, "SELECT id, handle FROM actor WHERE id IN ("+placeholders(len(want))+")", want...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, h string
		if err := rows.Scan(&id, &h); err != nil {
			return nil, err
		}
		out[id] = h
	}
	return out, rows.Err()
}

// eventActor reads the actor JSON an event recorded, as the API's actor.
func eventActor(ctx context.Context, q store.Queryer, ws, seq int64) (api.Actor, error) {
	var raw string
	err := q.QueryRowContext(ctx, "SELECT actor FROM event WHERE workspace_id = ? AND seq = ?", ws, seq).Scan(&raw)
	if store.IsNoRows(err) {
		return api.Actor{}, nil
	}
	if err != nil {
		return api.Actor{}, err
	}
	var a api.Actor
	_ = json.Unmarshal([]byte(raw), &a)
	return a, nil
}

// compact keeps what a list or a brief shows of an actor.
func compact(a api.Actor) api.Actor {
	return api.Actor{Handle: a.Handle, Kind: a.Kind, Credential: a.Credential, Role: a.Role, HostLabel: a.HostLabel,
		HostLabelReported: a.HostLabelReported, Session: a.Session}
}

// keysOf maps decision ids to keys, for the decisions named.
func keysOf(ctx context.Context, q store.Queryer, ws int64, wsKey string, ids []string) (map[string]string, error) {
	out := map[string]string{}
	var want []any
	for _, id := range uniq(ids) {
		if id != "" {
			want = append(want, id)
		}
	}
	if len(want) == 0 {
		return out, nil
	}
	rows, err := q.QueryContext(ctx, "SELECT id, number FROM decision WHERE workspace_id = ? AND id IN ("+placeholders(len(want))+")",
		append([]any{ws}, want...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var n int64
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = keyOf(wsKey, n)
	}
	return out, rows.Err()
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func uniq(list []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range list {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullableInt(n int64) any {
	if n == 0 {
		return nil
	}
	return n
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// oneRow checks that a conditional update changed exactly one row.
func oneRow(res sql.Result, err error, what string) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("%s: the conditional update changed %d rows under the lock", what, n)
	}
	return nil
}

// IDOf names a decision of workspace ws by its id, from its key: "" when
// the key names none, or another workspace's (an item's source_decision).
func IDOf(ctx context.Context, q store.Queryer, ws int64, wsKey, key string) (string, error) {
	d, err := refByKey(ctx, q, ws, wsKey, key)
	if err != nil || d == nil {
		return "", err
	}
	return d.ID, nil
}

// KeyOf names a decision of workspace ws by its key, from its id: "" when
// there is none.
func KeyOf(ctx context.Context, q store.Queryer, ws int64, id string) (string, error) {
	d, err := byID(ctx, q, ws, id)
	if err != nil || d == nil {
		return "", err
	}
	return d.Key(), nil
}
