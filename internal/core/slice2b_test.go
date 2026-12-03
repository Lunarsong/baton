package core_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// The slice 2b mechanisms of the write path (slice 2b plan, section 4 and
// rulings R40, R45 and R48), on test operations: a decision key names its
// workspace's stream; the decide scope; a batch whose items are each their
// own command; and an operation only the system runs.

type decisionGetIn struct {
	Key string `path:"key"`
}

type decisionAnswerIn struct {
	Key  string `path:"key" lint:"text"`
	Body decisionAnswerBody
}

type decisionAnswerBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier"`
	Text           string `json:"text" lint:"text"`
}

type decisionOut struct {
	Key      string `json:"key"`
	WS       string `json:"ws"`
	EventSeq int64  `json:"event_seq,omitempty"`
}

type ticketUpdateBatchIn struct {
	Body ticketUpdateBatchBody
}

type ticketUpdateBatchBody struct {
	IdempotencyKey string             `json:"idempotency_key" lint:"identifier"`
	Updates        []ticketUpdateItem `json:"updates"`
}

type ticketUpdateItem struct {
	Key             string `json:"key" lint:"identifier"`
	ExpectedVersion *int64 `json:"expected_version"`
	Title           string `json:"title" lint:"text"`
}

// BatchItems makes each update a test.ticket_update input.
func (in *ticketUpdateBatchIn) BatchItems() []registry.BatchItem {
	var out []registry.BatchItem
	for _, u := range in.Body.Updates {
		out = append(out, registry.BatchItem{Key: u.Key,
			In: &ticketUpdateIn{Key: u.Key, Body: ticketUpdateBody{ExpectedVersion: u.ExpectedVersion, Title: u.Title}}})
	}
	return out
}

type batchResult struct {
	Index   int             `json:"index"`
	Key     string          `json:"key"`
	Status  int             `json:"status"`
	Ack     json.RawMessage `json:"ack,omitempty"`
	Problem json.RawMessage `json:"problem,omitempty"`
}

type batchOut struct {
	Results []batchResult `json:"results"`
}

type systemJobIn struct {
	WS string `path:"ws" lint:"identifier"`
}

type systemJobOut struct {
	EventSeq int64 `json:"event_seq"`
}

// declareTestOps2b declares and binds slice 2b's test operations.
func declareTestOps2b(r *registry.Registry) {
	inDecision := registry.Decision("key")
	r.Declare(registry.Spec{Name: "test.decision_get", Method: "GET", Path: "/v1/test-decisions/{key}", Summary: "Read a test decision",
		Creds: registry.ReadCreds, Access: registry.Viewer, Scope: registry.Read, Stream: inDecision,
		In: decisionGetIn{}, Out: decisionOut{}, Errors: []string{problem.CodeUnauthenticated, problem.CodeSessionEnded, problem.CodeNotFound}})
	r.Declare(registry.Spec{Name: "test.decision_answer", Method: "POST", Path: "/v1/test-decisions/{key}/answers", Summary: "Answer a test decision",
		Creds: registry.WriteCreds, Access: registry.Writer, Scope: registry.Decide, Stream: inDecision, Key: registry.KeyAccepted,
		In: decisionAnswerIn{}, Out: decisionOut{}, Events: []string{"test.answered"},
		Errors: []string{problem.CodeUnauthenticated, problem.CodeSessionEnded, problem.CodeNotFound, problem.CodeScopeMissing,
			problem.CodeValidationFailed, problem.CodeIdempotencyKeyReused}})
	r.Declare(registry.Spec{Name: "test.ticket_update_batch", Method: "POST", Path: "/v1/test-tickets/updates", Summary: "Update test tickets in a batch",
		Creds: registry.WriteCreds, Access: registry.Writer, Scope: registry.Write, Batch: "test.ticket_update", Key: registry.KeyRequired,
		In: ticketUpdateBatchIn{}, Out: batchOut{},
		Errors: []string{problem.CodeUnauthenticated, problem.CodeSessionEnded, problem.CodeValidationFailed, problem.CodeScopeMissing}})
	r.Declare(registry.Spec{Name: "test.system_job", SystemOnly: true, Summary: "Run a test job as the system",
		Access: registry.System, Scope: registry.NoScope, Stream: registry.Workspace("ws"), Key: registry.KeyNone,
		In: systemJobIn{}, Out: systemJobOut{}, Events: []string{"test.system_ran"}, Errors: []string{problem.CodeNotFound}})

	core.BindRead(r, "test.decision_get", func(ctx context.Context, c *core.ReadCmd, in *decisionGetIn) (*decisionOut, error) {
		var out *decisionOut
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			if _, err := loadDecision(ctx, q, c.WS, in.Key); err != nil {
				return err
			}
			out = &decisionOut{Key: in.Key, WS: c.WSKey}
			return nil
		})
		return out, err
	})
	core.BindWrite(r, "test.decision_answer", core.Write[decisionAnswerIn, string, decisionOut]{
		Load: func(c *core.Cmd, in *decisionAnswerIn) (*string, error) {
			id, err := loadDecision(c.Ctx, c.Q, c.WS, in.Key)
			if err != nil {
				return nil, err
			}
			c.SetTarget("decision", id, in.Key)
			return &id, nil
		},
		Apply: func(c *core.Cmd, in *decisionAnswerIn, id *string) (*decisionOut, error) {
			seq, err := c.Emit(core.EventIn{Type: "test.answered", ObjectType: "decision", ObjectID: *id, VersionAfter: 1,
				Payload: map[string]any{"key": in.Key, "text": in.Body.Text}})
			if err != nil {
				return nil, err
			}
			return &decisionOut{Key: in.Key, WS: c.WSKey, EventSeq: seq}, nil
		},
	})
	core.BindWrite(r, "test.system_job", core.Write[systemJobIn, struct{}, systemJobOut]{
		Apply: func(c *core.Cmd, in *systemJobIn, _ *struct{}) (*systemJobOut, error) {
			seq, err := c.Emit(core.EventIn{Type: "test.system_ran", ObjectType: "workspace", ObjectID: in.WS})
			if err != nil {
				return nil, err
			}
			return &systemJobOut{EventSeq: seq}, nil
		},
	})
}

// loadDecision finds a decision of workspace ws by its key, or the 404 of
// an unknown decision, as the decision package will.
func loadDecision(ctx context.Context, q store.Queryer, ws int64, key string) (string, error) {
	_, n, ok := core.SplitDecisionKey(key)
	if !ok {
		return "", problem.NotFound("Decision " + key)
	}
	var id string
	err := q.QueryRowContext(ctx, "SELECT id FROM decision WHERE workspace_id = ? AND number = ?", ws, n).Scan(&id)
	if store.IsNoRows(err) {
		return "", problem.NotFound("Decision " + key)
	}
	return id, err
}

// decision inserts decision number n of workspace ws by hand.
func (f *fx) decision(ws, n int64) {
	f.t.Helper()
	now := clock.TestEpoch
	f.exec(`INSERT INTO decision (id, workspace_id, number, kind, question, addressee, state, raised_by, raised_by_kind, created_seq,
		created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, 'scope', 'Which applies first?', 'any_human', 'open', 'p_lead',
		'human', 0, ?, 'p_lead', ?, 'p_lead')`, fmt.Sprintf("d_%d_%d", ws, n), ws, n, now, now)
}

// outsider adds an agent that is a member of PB only.
func (f *fx) outsider(id, handle string) {
	f.t.Helper()
	now := clock.TestEpoch
	f.exec(`INSERT INTO actor (id, kind, handle, operator, created_at, created_by, updated_at, updated_by)
		VALUES (?, 'agent', ?, 0, ?, 'system', ?, 'system')`, id, handle, now, now)
	f.exec(`INSERT INTO membership (workspace_id, actor_id, access, role_labels, created_at, created_by, updated_at, updated_by)
		VALUES (2, ?, 'agent', '["implementer"]', ?, 'system', ?, 'system')`, id, now, now)
}

// limit gives a token scopes and workspaces, as a connection's are.
func (f *fx) limit(tok string, scopes []string, workspaces []int64) {
	f.t.Helper()
	s, _ := json.Marshal(scopes)
	w, _ := json.Marshal(workspaces)
	if workspaces == nil {
		w = []byte("[]")
	}
	f.exec("UPDATE credential SET scopes = ?, workspaces = ? WHERE secret_hash = ?", string(s), string(w), clock.TokenHash(tok))
}

func (f *fx) readDecision(tok, key string) (*core.Reply, error) {
	return f.e.Execute(ctx, "test.decision_get", core.CredentialInput{Method: "GET", Bearer: tok}, &decisionGetIn{Key: key})
}

func (f *fx) answerDecision(tok, key, idem string) (*core.Reply, error) {
	return f.e.Execute(ctx, "test.decision_answer", bearer(tok), &decisionAnswerIn{Key: key, Body: decisionAnswerBody{IdempotencyKey: idem, Text: "B, but only for new carts."}})
}

// body is a refusal's document as a client reads it.
func body(t *testing.T, err error) string {
	t.Helper()
	b, merr := json.Marshal(problemOf(t, err))
	if merr != nil {
		t.Fatal(merr)
	}
	return string(b)
}

// TestDecisionKeyLocatesItsWorkspace (ruling R40): an operation on
// /v1/decisions/{key} locks or reads the workspace of the key's prefix, so
// a decision write lands in PA's stream; and a non-member, a token without
// the workspace, an unknown number or prefix and a malformed key all get
// the 404 of an unknown decision, from the same lookups, telling nothing.
// Guard decision_stream.
func TestDecisionKeyLocatesItsWorkspace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		f.decision(1, 1)
		f.decision(2, 1)
		member := f.token("impl-1")

		// A member's write lands in PA's stream, and only there.
		paBefore, pbBefore := f.count("SELECT COUNT(*) FROM event WHERE workspace_id = 1"), f.count("SELECT COUNT(*) FROM event WHERE workspace_id = 2")
		r, err := f.answerDecision(member, "PA-D1", "PA-D1:answer")
		f.must(err)
		out := r.Value.(*decisionOut)
		if out.WS != "PA" {
			t.Fatalf("the answer to PA-D1 ran in workspace %q, want PA", out.WS)
		}
		var ws int64
		var typ, object string
		f.must(f.st.R.QueryRowContext(ctx, "SELECT workspace_id, type, object_id FROM event WHERE workspace_id = 1 AND seq = ?", out.EventSeq).
			Scan(&ws, &typ, &object))
		if typ != "test.answered" || object != "d_1_1" {
			t.Fatalf("PA's event %d is %s on %s, want test.answered on d_1_1", out.EventSeq, typ, object)
		}
		if pa, pb := f.count("SELECT COUNT(*) FROM event WHERE workspace_id = 1"), f.count("SELECT COUNT(*) FROM event WHERE workspace_id = 2"); pa != paBefore+1 || pb != pbBefore {
			t.Fatalf("events: PA %d to %d, PB %d to %d; want one more in PA, none in PB", paBefore, pa, pbBefore, pb)
		}
		if r, err := f.readDecision(member, "PB-D1"); err != nil || r.Value.(*decisionOut).WS != "PB" {
			t.Fatalf("PB-D1 read as %v, %v; want it in PB", r, err)
		}

		// The 404s. Each is the refusal an unknown decision gets, naming the
		// key as sent: an outsider's on a decision that exists is the same
		// as on one that does not, and as a member's on an unknown number.
		f.outsider("p_out-1", "out-1")
		outsider := f.token("out-1")
		scoped := f.token("impl-2")
		f.limit(scoped, nil, []int64{2})
		unknown := func(key string) string {
			return body(t, problem.NotFound("Decision "+key))
		}
		for _, c := range []struct {
			who, tok, key string
		}{
			{"a non-member", outsider, "PA-D1"},
			{"a non-member", outsider, "PA-D2"},
			{"a token without PA", scoped, "PA-D1"},
			{"a member, an unknown number", member, "PA-D2"},
			{"a member, an unknown prefix", member, "ZZ-D1"},
			{"a member, a malformed key", member, "pa-d1"},
			{"a member, a malformed key", member, "PA-D01"},
			{"a member, a ticket's key", member, "PA-1"},
			{"a member, a malformed key", member, "PA-D"},
		} {
			_, rerr := f.readDecision(c.tok, c.key)
			if got, want := body(t, rerr), unknown(c.key); got != want {
				t.Errorf("%s reading %s: %s\nwant exactly %s", c.who, c.key, got, want)
			}
			_, werr := f.answerDecision(c.tok, c.key, "")
			if got, want := body(t, werr), unknown(c.key); got != want {
				t.Errorf("%s answering %s: %s\nwant exactly %s", c.who, c.key, got, want)
			}
		}
		// A long malformed key is named cut, never echoed whole.
		long := "PA-D" + strings.Repeat("9", 300)
		_, err = f.readDecision(member, long)
		if p := problemOf(t, err); p.Code != problem.CodeNotFound || len(p.Detail) > 64 {
			t.Errorf("a 304-character key: %s %q", p.Code, p.Detail)
		}
		if n := f.count("SELECT COUNT(*) FROM event WHERE type = 'test.answered'"); n != 1 {
			t.Errorf("%d answers recorded, want the member's one", n)
		}
	})
}

// TestSplitDecisionKey: a decision key is the workspace key, "-D" and a
// number without a leading zero; no ticket key is one, and no decision key
// is a ticket key.
func TestSplitDecisionKey(t *testing.T) {
	for _, c := range []struct {
		key string
		ws  string
		n   int64
		ok  bool
	}{
		{"PA-D7", "PA", 7, true},
		{"ABCDEFGHIJ-D999999999999999999", "ABCDEFGHIJ", 999999999999999999, true},
		{"P2-D10", "P2", 10, true},
		{"PA-7", "", 0, false},
		{"PA-D07", "", 0, false},
		{"PA-D0", "", 0, false},
		{"pa-D7", "", 0, false},
		{"2A-D7", "", 0, false},
		{"P-D7", "", 0, false},
		{"ABCDEFGHIJK-D7", "", 0, false},
		{"PA-D", "", 0, false},
		{"PA-D7x", "", 0, false},
		{"PA-D1234567890123456789", "", 0, false},
		{"PA-DD7", "", 0, false},
		{"", "", 0, false},
	} {
		ws, n, ok := core.SplitDecisionKey(c.key)
		if ws != c.ws || n != c.n || ok != c.ok {
			t.Errorf("SplitDecisionKey(%q) = %q, %d, %v; want %q, %d, %v", c.key, ws, n, ok, c.ws, c.n, c.ok)
		}
		if _, _, isTicket := core.SplitTicketKey(c.key); isTicket && c.ok {
			t.Errorf("%q is both a decision key and a ticket key", c.key)
		}
	}
}

// TestDecideScopeRequired (slice 2b plan, ruling 5): answering a decision
// needs the decide scope, which write does not imply; nor does decide
// imply write. Guard decide_scope.
func TestDecideScopeRequired(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		f.decision(1, 1)
		writer := f.token("impl-1")
		f.limit(writer, []string{"read", "write"}, nil)
		_, err := f.answerDecision(writer, "PA-D1", "")
		p := f.wantCode(err, problem.CodeScopeMissing)
		if p.Extra["scope"] != "decide" || !strings.Contains(p.Detail, "decide") {
			t.Errorf("a write-only token's answer: %+v", p)
		}
		if n := f.count("SELECT COUNT(*) FROM event WHERE type = 'test.answered'"); n != 0 {
			t.Fatalf("%d answers recorded from a token without decide", n)
		}

		decider := f.token("impl-2")
		f.limit(decider, []string{"read", "write", "decide"}, nil)
		if _, err := f.answerDecision(decider, "PA-D1", ""); err != nil {
			t.Fatalf("a token with decide: %v", err)
		}

		onlyDecide := f.token("impl-0")
		f.limit(onlyDecide, []string{"read", "decide"}, nil)
		ticket := f.ticketIn("PA")
		_, err = f.update(onlyDecide, ticket, 1, "decide is not write", "")
		f.wantCode(err, problem.CodeScopeMissing)
	})
}

// TestBatchItemsAreCommands (ruling R45): a batch answers 200 with a result
// per item, in order; each item is its own command, with its own
// idempotency key (the batch's, "#" and its index), so a refused item
// leaves the others applied, and a retried batch replays the items it
// applied without applying them twice. A request refused as a whole gets
// its own status. Guard batch_items.
func TestBatchItemsAreCommands(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a, b, c := f.ticket(), f.ticket(), f.ticket()
		tok := f.token("impl-1")
		v1, stale := int64(1), int64(7)
		in := func() *ticketUpdateBatchIn {
			return &ticketUpdateBatchIn{Body: ticketUpdateBatchBody{IdempotencyKey: "batch-1", Updates: []ticketUpdateItem{
				{Key: a, ExpectedVersion: &v1, Title: "first"},
				{Key: b, ExpectedVersion: &stale, Title: "stale"},
				{Key: c, ExpectedVersion: &v1, Title: "third"},
			}}}
		}
		run := func() batchOut {
			t.Helper()
			r, err := f.e.Execute(ctx, "test.ticket_update_batch", bearer(tok), in())
			f.must(err)
			if r.Status != 200 {
				t.Fatalf("the batch answered %d, want 200", r.Status)
			}
			var out batchOut
			f.must(json.Unmarshal(r.Body, &out))
			if len(out.Results) != 3 {
				t.Fatalf("%d results, want 3: %s", len(out.Results), r.Body)
			}
			for i, res := range out.Results {
				if res.Index != i || res.Key != []string{a, b, c}[i] {
					t.Fatalf("result %d is %+v, want index %d for %s", i, res, i, []string{a, b, c}[i])
				}
			}
			return out
		}
		updates := func() int { return f.count("SELECT COUNT(*) FROM event WHERE type = 'ticket.updated'") }

		first := run()
		if first.Results[0].Status != 200 || first.Results[2].Status != 200 || first.Results[1].Status != 409 ||
			!strings.Contains(string(first.Results[1].Problem), `"code":"version_conflict"`) {
			t.Fatalf("results %+v; want 200, 409 version_conflict, 200", first.Results)
		}
		if f.version(a) != 2 || f.version(b) != 1 || f.version(c) != 2 {
			t.Fatalf("versions %d, %d, %d; want the refused item's ticket alone unchanged", f.version(a), f.version(b), f.version(c))
		}
		if n := updates(); n != 2 {
			t.Fatalf("%d ticket.updated events, want 2", n)
		}
		// Each applied item is its own command: its own event, and its own
		// idempotency record under the batch's key, "#" and its index.
		var seqA, seqC struct {
			EventSeq int64 `json:"event_seq"`
		}
		f.must(json.Unmarshal(first.Results[0].Ack, &seqA))
		f.must(json.Unmarshal(first.Results[2].Ack, &seqC))
		if seqA.EventSeq == 0 || seqA.EventSeq == seqC.EventSeq {
			t.Fatalf("the items' events %d and %d; want one each", seqA.EventSeq, seqC.EventSeq)
		}
		for _, k := range []string{"batch-1#0", "batch-1#2"} {
			if n := f.count("SELECT COUNT(*) FROM idempotency WHERE key = ?", k); n != 1 {
				t.Errorf("idempotency records for %s: %d, want 1", k, n)
			}
		}
		if n := f.count("SELECT COUNT(*) FROM idempotency WHERE key IN ('batch-1', 'batch-1#1')"); n != 0 {
			t.Errorf("%d idempotency records for the batch itself or its refused item, want none", n)
		}

		// The same batch again: the applied items replay, nothing applies
		// twice, and the refused one is refused again.
		again := run()
		for _, i := range []int{0, 2} {
			if again.Results[i].Status != 200 || !replayed(again.Results[i].Ack) || !sameResult(again.Results[i].Ack, first.Results[i].Ack) {
				t.Errorf("item %d of the retry: %d %s; want the first answer, replayed", i, again.Results[i].Status, again.Results[i].Ack)
			}
		}
		if again.Results[1].Status != 409 {
			t.Errorf("the stale item of the retry: %d, want 409", again.Results[1].Status)
		}
		if n := updates(); n != 2 || f.version(a) != 2 || f.version(c) != 2 {
			t.Fatalf("after the retry: %d updates, versions %d and %d; want nothing applied twice", n, f.version(a), f.version(c))
		}

		// Refused as a whole: no key, no items, more than 50.
		for name, bad := range map[string]*ticketUpdateBatchIn{
			"no key":                      {Body: ticketUpdateBatchBody{Updates: in().Body.Updates}},
			"a key a batch cannot extend": {Body: ticketUpdateBatchBody{IdempotencyKey: strings.Repeat("k", 126), Updates: in().Body.Updates}},
			"no items":                    {Body: ticketUpdateBatchBody{IdempotencyKey: "batch-2"}},
			"51 items":                    {Body: ticketUpdateBatchBody{IdempotencyKey: "batch-3", Updates: make([]ticketUpdateItem, 51)}},
		} {
			_, err := f.e.Execute(ctx, "test.ticket_update_batch", bearer(tok), bad)
			f.wantCode(err, problem.CodeValidationFailed)
			if n := updates(); n != 2 {
				t.Fatalf("%s: %d updates; a batch refused whole applies nothing", name, n)
			}
		}
		_, err := f.e.Execute(ctx, "test.ticket_update_batch", bearer("bt_s_unknown"), in())
		f.wantCode(err, problem.CodeUnauthenticated)
	})
}

// unknownOutcome arms test.ticket_update to end 500 outcome_unknown, as a
// COMMIT that failed does, for an update to unknownOutcomeTitle.
var unknownOutcome atomic.Bool

const unknownOutcomeTitle = "the commit fails"

// TestBatchItemOutcomeUnknown (ruling R45; review r-17): a batch item whose
// COMMIT fails ends 500 outcome_unknown, retryable under its own key, and
// says so in its result; the items after it still run and apply. Sent
// again, the batch replays the items it applied and runs the unknown one,
// which applies once. On PostgreSQL the COMMIT itself fails, raised by a
// deferred constraint trigger; SQLite cannot be made to fail a COMMIT and
// recover, so there the item's command ends as a failed COMMIT does. Guard
// batch_continues.
func TestBatchItemOutcomeUnknown(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a, b, c := f.ticket(), f.ticket(), f.ticket()
		tok := f.token("impl-1")
		v1 := int64(1)
		in := func() *ticketUpdateBatchIn {
			return &ticketUpdateBatchIn{Body: ticketUpdateBatchBody{IdempotencyKey: "batch-u", Updates: []ticketUpdateItem{
				{Key: a, ExpectedVersion: &v1, Title: "first"},
				{Key: b, ExpectedVersion: &v1, Title: unknownOutcomeTitle},
				{Key: c, ExpectedVersion: &v1, Title: "third"},
			}}}
		}
		run := func() batchOut {
			t.Helper()
			r, err := f.e.Execute(ctx, "test.ticket_update_batch", bearer(tok), in())
			f.must(err)
			var out batchOut
			f.must(json.Unmarshal(r.Body, &out))
			if r.Status != 200 || len(out.Results) != 3 {
				t.Fatalf("the batch answered %d with %d results, want 200 with 3: %s", r.Status, len(out.Results), r.Body)
			}
			return out
		}
		var raw *sql.DB
		if eng == store.Postgres {
			raw = f.rawWriter()
			for _, q := range []string{
				`CREATE FUNCTION fail_commit() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RAISE EXCEPTION ''the commit fails''; END'`,
				`CREATE CONSTRAINT TRIGGER fail_commit AFTER UPDATE ON ticket DEFERRABLE INITIALLY DEFERRED FOR EACH ROW
				 WHEN (NEW.title = '` + unknownOutcomeTitle + `') EXECUTE FUNCTION fail_commit()`,
			} {
				_, err := raw.ExecContext(ctx, q)
				f.must(err)
			}
			f.allowInternal = 1 // a failed COMMIT is counted as an internal error too
		} else {
			unknownOutcome.Store(true)
			defer unknownOutcome.Store(false)
		}

		first := run()
		p := struct {
			Code      string `json:"code"`
			Retryable bool   `json:"retryable"`
		}{}
		f.must(json.Unmarshal(first.Results[1].Problem, &p))
		if first.Results[0].Status != 200 || first.Results[1].Status != 500 || p.Code != problem.CodeOutcomeUnknown || !p.Retryable ||
			first.Results[2].Status != 200 {
			t.Fatalf("results %+v; want 200, 500 outcome_unknown (retryable), 200", first.Results)
		}
		if f.version(a) != 2 || f.version(b) != 1 || f.version(c) != 2 {
			t.Fatalf("versions %d, %d, %d; want the items after the unknown one applied", f.version(a), f.version(b), f.version(c))
		}

		// The failure is gone: the retry replays a and c, and applies b once.
		if raw != nil {
			_, err := raw.ExecContext(ctx, "DROP TRIGGER fail_commit ON ticket")
			f.must(err)
		} else {
			unknownOutcome.Store(false)
		}
		again := run()
		for _, i := range []int{0, 2} {
			if !replayed(again.Results[i].Ack) || !sameResult(again.Results[i].Ack, first.Results[i].Ack) {
				t.Errorf("item %d of the retry: %d %s; want the first answer, replayed", i, again.Results[i].Status, again.Results[i].Ack)
			}
		}
		if again.Results[1].Status != 200 || replayed(again.Results[1].Ack) {
			t.Fatalf("the unknown item, retried: %d %s; want it applied now", again.Results[1].Status, again.Results[1].Ack)
		}
		if f.version(a) != 2 || f.version(b) != 2 || f.version(c) != 2 ||
			f.count("SELECT COUNT(*) FROM event WHERE type = 'ticket.updated'") != 3 {
			t.Fatalf("after the retry: versions %d, %d, %d; want each item applied once", f.version(a), f.version(b), f.version(c))
		}
	})
}

// TestSystemOnlyRunsOnlyAsSystem (slice 2b plan, ruling 3; ruling R48): an
// operation only the system runs is refused to every other caller, with a
// token or as a given human, as an operation that does not exist, before
// the credential is looked at, and records nothing; the system actor runs
// it. The registry lists it among its specs to bind and check, never among
// those that get routes. Guard system_only.
func TestSystemOnlyRunsOnlyAsSystem(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		tok := f.token("impl-1")
		human := &core.Actor{ID: "p_lead", Handle: "lead", Kind: core.KindHuman, Cred: core.CredWebSession}
		ran := func() int { return f.count("SELECT COUNT(*) FROM event WHERE type = 'test.system_ran'") }
		want := func(err error) {
			t.Helper()
			p := f.wantCode(err, problem.CodeNotFound)
			if p.Detail != "The operation test.system_job was not found." || p.WhoCan != nil {
				t.Errorf("refusal %q, who_can %+v; want the unknown operation's, naming no one", p.Detail, p.WhoCan)
			}
		}
		_, err := f.e.Execute(ctx, "test.system_job", bearer(tok), &systemJobIn{WS: "PA"})
		want(err)
		_, err = f.e.Execute(ctx, "test.system_job", bearer("bt_s_unknown"), &systemJobIn{WS: "PA"})
		want(err)
		_, err = f.e.ExecuteAs(ctx, "test.system_job", human, &systemJobIn{WS: "PA"})
		want(err)
		if n := ran(); n != 0 {
			t.Fatalf("the job ran %d times for callers other than the system", n)
		}
		r, err := f.e.ExecuteAs(ctx, "test.system_job", core.System(""), &systemJobIn{WS: "PA"})
		f.must(err)
		if r.Value.(*systemJobOut).EventSeq == 0 || ran() != 1 {
			t.Fatalf("the system's run recorded %d events", ran())
		}
	})
}
