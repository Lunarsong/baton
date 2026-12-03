package core_test

import (
	"testing"

	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// claimIn is the test operation that needs the claim scope, as claim.take,
// claim.renew, claim.release and claim.takeover do.
type claimIn struct {
	WS string `path:"ws" lint:"identifier"`
}

type claimOut struct {
	EventSeq int64 `json:"event_seq"`
}

// declareTestOps3 declares and binds slice 3's test operation.
func declareTestOps3(r *registry.Registry) {
	r.Declare(registry.Spec{Name: "test.claim", Method: "POST", Path: "/v1/test-workspaces/{ws}/claim", Summary: "Record a test claim",
		Creds: registry.WriteCreds, Access: registry.Writer, Scope: registry.Claim, Stream: registry.Workspace("ws"), Key: registry.KeyNone,
		In: claimIn{}, Out: claimOut{}, Events: []string{"test.claimed"},
		Errors: []string{problem.CodeUnauthenticated, problem.CodeSessionEnded, problem.CodeNotFound, problem.CodeValidationFailed,
			problem.CodeScopeMissing}})
	core.BindWrite(r, "test.claim", core.Write[claimIn, struct{}, claimOut]{
		Apply: func(c *core.Cmd, _ *claimIn, _ *struct{}) (*claimOut, error) {
			seq, err := c.Emit(core.EventIn{Type: "test.claimed", ObjectType: "test", ObjectID: "c"})
			if err != nil {
				return nil, err
			}
			return &claimOut{EventSeq: seq}, nil
		},
	})
}

// TestClaimScope (R85c): write implies claim, read at authorisation, so a
// token stored with read and write claims with no scope rewritten; a token
// with claim alone claims too, and claim does not imply write; a read-only
// token gets 403 scope_missing naming claim and nothing is recorded.
func TestClaimScope(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		claim := func(tok string) error {
			_, err := f.e.Execute(ctx, "test.claim", bearer(tok), &claimIn{WS: "PA"})
			return err
		}
		reader := f.token("impl-0")
		f.limit(reader, []string{"read"}, nil)
		p := f.wantCode(claim(reader), problem.CodeScopeMissing)
		if p.Extra["scope"] != "claim" {
			t.Errorf("a read-only token's claim: %+v", p)
		}
		if n := f.count("SELECT COUNT(*) FROM event WHERE type = 'test.claimed'"); n != 0 {
			t.Fatalf("%d claims recorded from a read-only token", n)
		}

		writer := f.token("impl-1")
		f.limit(writer, []string{"read", "write"}, nil)
		if err := claim(writer); err != nil {
			t.Fatalf("a token with read and write: %v", err)
		}

		claimer := f.token("impl-2")
		f.limit(claimer, []string{"read", "claim"}, nil)
		if err := claim(claimer); err != nil {
			t.Fatalf("a token with claim: %v", err)
		}
		_, err := f.update(claimer, f.ticketIn("PA"), 1, "claim is not write", "")
		f.wantCode(err, problem.CodeScopeMissing)
	})
}
