package core_test

import (
	"bytes"
	"context"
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

// The slice 2b follow-up's mechanisms of the write path (follow-up plan,
// sections 2 and 4), on test operations: a proposal key names its
// workspace's stream; and an approval of a proposal is the proposable
// operation itself, whose floor and access checks come first, after which
// core hands the proposal to the hook under the operation's lock.

type proposalGetIn struct {
	Key string `path:"key"`
}

type proposalWithdrawIn struct {
	Key  string `path:"key" lint:"text"`
	Body proposalWithdrawBody
}

type proposalWithdrawBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier"`
}

type proposalOut struct {
	Key      string `json:"key"`
	WS       string `json:"ws"`
	EventSeq int64  `json:"event_seq,omitempty"`
}

// settingChangeIn is a proposable workspace operation's input.
type settingChangeIn struct {
	WS   string `path:"ws" lint:"identifier"`
	Body settingChangeBody
}

type settingChangeBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier"`
	Proposal       string `json:"proposal,omitempty" lint:"identifier"`
	Value          string `json:"value" lint:"text"`
}

func (in *settingChangeIn) ProposalKey() string { return in.Body.Proposal }

func (in *settingChangeIn) ProposalBody() any {
	b := in.Body
	b.Proposal, b.IdempotencyKey = "", ""
	return b
}

// connectionChangeIn is a proposable instance operation's input; its Load
// locks PB, as connection.revoke locks the workspaces its sessions act in.
type connectionChangeIn struct {
	ID   string `path:"id" lint:"identifier"`
	Body settingChangeBody
}

func (in *connectionChangeIn) ProposalKey() string { return in.Body.Proposal }

func (in *connectionChangeIn) ProposalBody() any {
	b := in.Body
	b.Proposal, b.IdempotencyKey = "", ""
	return b
}

type changeOut struct {
	EventSeq int64  `json:"event_seq"`
	Proposal string `json:"proposal,omitempty"`
}

// authorized counts the proposable test operations' Authorize phases, so
// the hook can tell whether one ran before it.
var authorized atomic.Int64

// declareTestOpsFollowup declares and binds the follow-up's test
// operations.
func declareTestOpsFollowup(r *registry.Registry) {
	inProposal := registry.Proposal("key")
	r.Declare(registry.Spec{Name: "test.proposal_get", Method: "GET", Path: "/v1/test-proposals/{key}", Summary: "Read a test proposal",
		Creds: registry.ReadCreds, Access: registry.Viewer, Scope: registry.Read, Stream: inProposal,
		In: proposalGetIn{}, Out: proposalOut{}, Errors: []string{problem.CodeUnauthenticated, problem.CodeSessionEnded, problem.CodeNotFound}})
	r.Declare(registry.Spec{Name: "test.proposal_withdraw", Method: "POST", Path: "/v1/test-proposals/{key}/withdraw", Summary: "Withdraw a test proposal",
		Creds: registry.WriteCreds, Access: registry.Writer, Scope: registry.Write, Stream: inProposal, Key: registry.KeyAccepted,
		In: proposalWithdrawIn{}, Out: proposalOut{}, Events: []string{"test.withdrawn"},
		Errors: []string{problem.CodeUnauthenticated, problem.CodeSessionEnded, problem.CodeNotFound, problem.CodeValidationFailed,
			problem.CodeIdempotencyKeyReused}})
	proposable := []string{problem.CodeUnauthenticated, problem.CodeSessionEnded, problem.CodeNotFound, problem.CodeHumanOnly,
		problem.CodeAccessRequired, problem.CodeValidationFailed, problem.CodeProposalMismatch, problem.CodeRequestClosed,
		problem.CodeInvalidReference}
	r.Declare(registry.Spec{Name: "test.setting_change", Method: "PUT", Path: "/v1/test-workspaces/{ws}/setting", Summary: "Change a test setting",
		Creds: registry.Web, Access: registry.Admin, Scope: registry.NoScope, Stream: registry.Workspace("ws"), Key: registry.KeyAccepted,
		Proposable: true, In: settingChangeIn{}, Out: changeOut{}, Events: []string{"test.changed", "proposal.approved"}, Errors: proposable})
	r.Declare(registry.Spec{Name: "test.connection_change", Method: "PATCH", Path: "/v1/test-connections/{id}", Summary: "Change a test connection",
		Creds: registry.Web, Access: registry.Admin, Scope: registry.NoScope, Stream: registry.Instance, Key: registry.KeyAccepted,
		Proposable: true, In: connectionChangeIn{}, Out: changeOut{}, Events: []string{"test.changed", "proposal.approved"}, Errors: proposable})

	core.BindRead(r, "test.proposal_get", func(ctx context.Context, c *core.ReadCmd, in *proposalGetIn) (*proposalOut, error) {
		var out *proposalOut
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			if _, err := loadProposal(ctx, q, c.WS, in.Key); err != nil {
				return err
			}
			out = &proposalOut{Key: in.Key, WS: c.WSKey}
			return nil
		})
		return out, err
	})
	core.BindWrite(r, "test.proposal_withdraw", core.Write[proposalWithdrawIn, string, proposalOut]{
		Load: func(c *core.Cmd, in *proposalWithdrawIn) (*string, error) {
			id, err := loadProposal(c.Ctx, c.Q, c.WS, in.Key)
			if err != nil {
				return nil, err
			}
			c.SetTarget("proposal", id, in.Key)
			return &id, nil
		},
		Apply: func(c *core.Cmd, in *proposalWithdrawIn, id *string) (*proposalOut, error) {
			seq, err := c.Emit(core.EventIn{Type: "test.withdrawn", ObjectType: "proposal", ObjectID: *id, VersionAfter: 2,
				Payload: map[string]any{"key": in.Key}})
			if err != nil {
				return nil, err
			}
			return &proposalOut{Key: in.Key, WS: c.WSKey, EventSeq: seq}, nil
		},
	})
	// apply records the change in the operation's own stream; core names
	// the proposal and its proposer on it when the command approves one
	// (ruling R82g).
	apply := func(c *core.Cmd, value string) (*changeOut, error) {
		payload := map[string]any{"value": value}
		out := &changeOut{}
		if p := c.Proposal(); p != nil {
			out.Proposal = p.Key
		}
		seq, err := c.Emit(core.EventIn{Type: "test.changed", ObjectType: "setting", ObjectID: "s", Payload: payload})
		if err != nil {
			return nil, err
		}
		out.EventSeq = seq
		return out, nil
	}
	core.BindWrite(r, "test.setting_change", core.Write[settingChangeIn, struct{}, changeOut]{
		Authorize: func(c *core.Cmd, in *settingChangeIn, _ *struct{}) error {
			authorized.Add(1)
			return nil
		},
		Apply: func(c *core.Cmd, in *settingChangeIn, _ *struct{}) (*changeOut, error) {
			return apply(c, in.Body.Value)
		},
	})
	core.BindWrite(r, "test.connection_change", core.Write[connectionChangeIn, struct{}, changeOut]{
		Load: func(c *core.Cmd, in *connectionChangeIn) (*struct{}, error) {
			return &struct{}{}, c.LockWorkspaces([]int64{2})
		},
		Authorize: func(c *core.Cmd, in *connectionChangeIn, _ *struct{}) error {
			authorized.Add(1)
			return nil
		},
		Apply: func(c *core.Cmd, in *connectionChangeIn, _ *struct{}) (*changeOut, error) {
			return apply(c, in.Body.Value)
		},
	})
}

// loadProposal finds a proposal of workspace ws by its key, or the 404 of
// an unknown proposal, as the proposal package will.
func loadProposal(ctx context.Context, q store.Queryer, ws int64, key string) (string, error) {
	_, n, ok := core.SplitProposalKey(key)
	if !ok {
		return "", problem.NotFound("Proposal " + key)
	}
	var id string
	err := q.QueryRowContext(ctx, "SELECT id FROM proposal WHERE workspace_id = ? AND number = ?", ws, n).Scan(&id)
	if store.IsNoRows(err) {
		return "", problem.NotFound("Proposal " + key)
	}
	return id, err
}

// proposal inserts proposal number n of workspace ws by hand, proposed by
// impl-1.
func (f *fx) proposal(ws, n int64) {
	f.t.Helper()
	now := clock.TestEpoch
	f.exec(`INSERT INTO proposal (id, workspace_id, number, operation, body, body_hash, reason, state, expires_at, proposed_by,
		proposed_by_kind, created_seq, created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, 'config.change', '{}', '', 'Why',
		'pending', ?, 'p_impl-1', 'agent', 0, ?, 'p_impl-1', ?, 'p_impl-1')`, fmt.Sprintf("pp_%d_%d", ws, n), ws, n, now+7*86400000, now, now)
}

// TestProposalKeyLocatesItsWorkspace (follow-up plan, section 2, as ruling
// R40 for decisions): an operation on /v1/proposals/{key} locks or reads
// the workspace of the key's prefix, so a proposal write lands in PA's
// stream; and a non-member, a token without the workspace, an unknown
// number or prefix and a malformed key all get the 404 of an unknown
// proposal, from the same lookups. Guard proposal_stream.
func TestProposalKeyLocatesItsWorkspace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		f.proposal(1, 1)
		f.proposal(2, 1)
		member := f.token("impl-1")
		read := func(tok, key string) (*core.Reply, error) {
			return f.e.Execute(ctx, "test.proposal_get", core.CredentialInput{Method: "GET", Bearer: tok}, &proposalGetIn{Key: key})
		}
		withdraw := func(tok, key string) (*core.Reply, error) {
			return f.e.Execute(ctx, "test.proposal_withdraw", bearer(tok), &proposalWithdrawIn{Key: key})
		}

		paBefore, pbBefore := f.count("SELECT COUNT(*) FROM event WHERE workspace_id = 1"), f.count("SELECT COUNT(*) FROM event WHERE workspace_id = 2")
		r, err := withdraw(member, "PA-P1")
		f.must(err)
		if out := r.Value.(*proposalOut); out.WS != "PA" {
			t.Fatalf("the withdrawal of PA-P1 ran in workspace %q, want PA", out.WS)
		}
		if pa, pb := f.count("SELECT COUNT(*) FROM event WHERE workspace_id = 1"), f.count("SELECT COUNT(*) FROM event WHERE workspace_id = 2"); pa != paBefore+1 || pb != pbBefore {
			t.Fatalf("events: PA %d to %d, PB %d to %d; want one more in PA, none in PB", paBefore, pa, pbBefore, pb)
		}
		if r, err := read(member, "PB-P1"); err != nil || r.Value.(*proposalOut).WS != "PB" {
			t.Fatalf("PB-P1 read as %v, %v; want it in PB", r, err)
		}

		f.outsider("p_out-1", "out-1")
		outsider := f.token("out-1")
		scoped := f.token("impl-2")
		f.limit(scoped, nil, []int64{2})
		for _, c := range []struct {
			who, tok, key string
		}{
			{"a non-member", outsider, "PA-P1"},
			{"a non-member", outsider, "PA-P2"},
			{"a token without PA", scoped, "PA-P1"},
			{"a member, an unknown number", member, "PA-P2"},
			{"a member, an unknown prefix", member, "ZZ-P1"},
			{"a member, a malformed key", member, "PA-P01"},
			{"a member, a decision's key", member, "PA-D1"},
			{"a member, a ticket's key", member, "PA-1"},
			{"a member, a malformed key", member, "PA-P"},
		} {
			want := body(t, problem.NotFound("Proposal "+c.key))
			_, rerr := read(c.tok, c.key)
			if got := body(t, rerr); got != want {
				t.Errorf("%s reading %s: %s\nwant exactly %s", c.who, c.key, got, want)
			}
			_, werr := withdraw(c.tok, c.key)
			if got := body(t, werr); got != want {
				t.Errorf("%s withdrawing %s: %s\nwant exactly %s", c.who, c.key, got, want)
			}
		}
		_, err = read(member, "PA-P"+strings.Repeat("9", 300))
		if p := problemOf(t, err); p.Code != problem.CodeNotFound || len(p.Detail) > 64 {
			t.Errorf("a 304-character key: %s %q", p.Code, p.Detail)
		}
		if n := f.count("SELECT COUNT(*) FROM event WHERE type = 'test.withdrawn'"); n != 1 {
			t.Errorf("%d withdrawals recorded, want the member's one", n)
		}
	})
}

// TestSplitProposalKey: a proposal key is the workspace key, "-P" and a
// number without a leading zero; no ticket or decision key is one.
func TestSplitProposalKey(t *testing.T) {
	for _, c := range []struct {
		key string
		ws  string
		n   int64
		ok  bool
	}{
		{"PA-P7", "PA", 7, true},
		{"ABCDEFGHIJ-P999999999999999999", "ABCDEFGHIJ", 999999999999999999, true},
		{"PA-7", "", 0, false},
		{"PA-D7", "", 0, false},
		{"PA-P07", "", 0, false},
		{"PA-P0", "", 0, false},
		{"pa-P7", "", 0, false},
		{"P-P7", "", 0, false},
		{"PA-P", "", 0, false},
		{"PA-P7x", "", 0, false},
		{"PA-P1234567890123456789", "", 0, false},
		{"", "", 0, false},
	} {
		ws, n, ok := core.SplitProposalKey(c.key)
		if ws != c.ws || n != c.n || ok != c.ok {
			t.Errorf("SplitProposalKey(%q) = %q, %d, %v; want %q, %d, %v", c.key, ws, n, ok, c.ws, c.n, c.ok)
		}
		_, _, isTicket := core.SplitTicketKey(c.key)
		_, _, isDecision := core.SplitDecisionKey(c.key)
		if c.ok && (isTicket || isDecision) {
			t.Errorf("%q is a proposal key and a ticket or decision key", c.key)
		}
	}
}

// testHook is a proposal hook for the tests: it records each call, with
// the locks held and the Authorize phases run when it was called, accepts
// proposal number 1 of either workspace and refuses number 2 as another
// body, and records each approval as proposal.approved in the proposal's
// workspace stream, which it must hold.
type testHook struct {
	calls    []hookCall
	approved []string
}

type hookCall struct {
	op, key    string
	hash       []byte
	lockedPA   bool
	lockedPB   bool
	authorized int64
}

func (h *testHook) Consume(c *core.Cmd, spec *registry.Spec, key string, hash []byte) (*core.ProposalRef, error) {
	h.calls = append(h.calls, hookCall{op: spec.Name, key: key, hash: hash, lockedPA: c.Locked(1), lockedPB: c.Locked(2),
		authorized: authorized.Load()})
	ws, n, ok := core.SplitProposalKey(key)
	if !ok {
		return nil, problem.InvalidReference("Proposal "+key+" names no proposal.", "")
	}
	id := map[string]int64{"PA": 1, "PB": 2}[ws]
	switch {
	case id == 0:
		return nil, problem.InvalidReference("Proposal "+key+" names no proposal.", "")
	case n == 2:
		return nil, problem.ProposalMismatch("The body is not the one "+key+" proposed.", key)
	}
	return &core.ProposalRef{Key: key, Proposer: "impl-1", ProposedBy: "p_impl-1", WS: id}, nil
}

func (h *testHook) Approved(c *core.Cmd, p *core.ProposalRef) error {
	h.approved = append(h.approved, p.Key)
	_, err := c.Emit(core.EventIn{Stream: p.WS, Type: "proposal.approved", ObjectType: "proposal", ObjectID: p.Key,
		Payload: map[string]any{"proposal": p.Key}})
	return err
}

// TestApprovalConsumesItsProposal (follow-up plan, sections 2 and 4): an
// approval is the proposable operation itself. Its floor comes first, so an
// agent sending it gets 403 human_only and the hook is never asked; then,
// at stage 7 after the handler's Authorize phase, core hands the proposal
// and the hash of the request's params and body to the hook, under the
// operation's lock, and an instance operation's approval holds the
// proposal's workspace too, locked in order with its Load's. A refusal
// from the hook applies nothing; an accepted proposal is named in the
// operation's events (Cmd.Proposal) and recorded by the hook after Apply,
// in the same command. With no hook registered an approval is refused.
// Guard proposal_consume.
func TestApprovalConsumesItsProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		h := &testHook{}
		old := core.Proposals()
		core.UseProposals(h)
		t.Cleanup(func() { core.UseProposals(old) })
		lead, agent := f.token("lead"), f.token("impl-1")
		setting := func(tok, ws, proposal, value string) (*core.Reply, error) {
			return f.e.Execute(ctx, "test.setting_change", bearer(tok),
				&settingChangeIn{WS: ws, Body: settingChangeBody{Proposal: proposal, Value: value}})
		}
		connection := func(tok, id, proposal, value string) (*core.Reply, error) {
			return f.e.Execute(ctx, "test.connection_change", bearer(tok),
				&connectionChangeIn{ID: id, Body: settingChangeBody{Proposal: proposal, Value: value}})
		}
		changes := func() int { return f.count("SELECT COUNT(*) FROM event WHERE type = 'test.changed'") }

		// An agent sending an approval meets the floor first.
		_, err := setting(agent, "PA", "PA-P1", "on")
		f.wantCode(err, problem.CodeHumanOnly)
		if len(h.calls) != 0 {
			t.Fatalf("the hook was asked about an agent's approval: %+v", h.calls)
		}

		// Without a proposal the operation is an ordinary one.
		_, err = setting(lead, "PA", "", "on")
		f.must(err)
		if len(h.calls) != 0 {
			t.Fatalf("the hook was asked about a call naming no proposal: %+v", h.calls)
		}

		// A proposal the hook refuses applies nothing.
		before := changes()
		_, err = setting(lead, "PA", "PA-P2", "off")
		f.wantCode(err, problem.CodeProposalMismatch)
		if changes() != before || len(h.approved) != 0 {
			t.Fatalf("a refused approval recorded %d changes and approvals %v", changes()-before, h.approved)
		}
		if len(h.calls) != 1 || h.calls[0].key != "PA-P2" || h.calls[0].op != "test.setting_change" {
			t.Fatalf("the hook's calls: %+v", h.calls)
		}

		// An accepted one: the hook is asked after Authorize, under PA's
		// lock, with the hash of the params and body; the change names the
		// proposal and its proposer, and the approval is recorded after it.
		authBefore := authorized.Load()
		in := &settingChangeIn{WS: "PA", Body: settingChangeBody{IdempotencyKey: "PA:approve:1", Proposal: "PA-P1", Value: "off"}}
		r, err := f.e.Execute(ctx, "test.setting_change", bearer(lead), in)
		f.must(err)
		call := h.calls[len(h.calls)-1]
		if call.authorized != authBefore+1 || !call.lockedPA {
			t.Fatalf("the hook was asked with %d Authorize phases run (want %d) and PA locked %v", call.authorized, authBefore+1, call.lockedPA)
		}
		want, err := core.ProposalHash(in)
		f.must(err)
		if !bytes.Equal(call.hash, want) {
			t.Fatalf("the hook got hash %x, want %x", call.hash, want)
		}
		other, _ := core.ProposalHash(&settingChangeIn{WS: "PA", Body: settingChangeBody{Value: "on"}})
		elsewhere, _ := core.ProposalHash(&settingChangeIn{WS: "PB", Body: settingChangeBody{Value: "off"}})
		unkeyed, _ := core.ProposalHash(&settingChangeIn{WS: "PA", Body: settingChangeBody{Value: "off"}})
		if bytes.Equal(other, want) || bytes.Equal(elsewhere, want) || !bytes.Equal(unkeyed, want) {
			t.Fatalf("the hash does not cover the body and params alone: another body %v, another workspace %v, without key and proposal %v",
				bytes.Equal(other, want), bytes.Equal(elsewhere, want), bytes.Equal(unkeyed, want))
		}
		if out := r.Value.(*changeOut); out.Proposal != "PA-P1" {
			t.Fatalf("the change does not name its proposal: %+v", out)
		}
		var payload string
		f.must(f.st.R.QueryRowContext(ctx, "SELECT payload FROM event WHERE workspace_id = 1 AND type = 'test.changed' ORDER BY seq DESC LIMIT 1").Scan(&payload))
		if !strings.Contains(payload, `"proposal":"PA-P1"`) || !strings.Contains(payload, `"proposed_by":"p_impl-1"`) {
			t.Fatalf("the change's event does not name the proposal and proposer: %s", payload)
		}
		if strings.Join(h.approved, ",") != "PA-P1" || f.count("SELECT COUNT(*) FROM event WHERE workspace_id = 1 AND type = 'proposal.approved'") != 1 {
			t.Fatalf("approvals recorded: %v", h.approved)
		}

		// An instance operation's approval holds the proposal's workspace,
		// locked in order with the workspace its Load locks (PB), whether
		// the proposal lives below it (PA) or in it (PB).
		for _, key := range []string{"PA-P1", "PB-P1"} {
			_, err := connection(lead, "m_1", key, "on")
			f.must(err)
			c := h.calls[len(h.calls)-1]
			if c.key != key || c.lockedPA != (key == "PA-P1") || !c.lockedPB {
				t.Fatalf("approving %s on the instance: PA locked %v, PB locked %v", key, c.lockedPA, c.lockedPB)
			}
		}
		if f.count("SELECT COUNT(*) FROM event WHERE workspace_id = 2 AND type = 'proposal.approved'") != 1 {
			t.Fatal("PB-P1's approval is not in PB's stream")
		}

		// With no hook, an approval is refused and nothing applied.
		core.UseProposals(nil)
		before = changes()
		_, err = setting(lead, "PA", "PA-P1", "on")
		f.wantCode(err, problem.CodeInvalidReference)
		if changes() != before {
			t.Fatal("an approval applied with no proposal hook registered")
		}
	})
}
