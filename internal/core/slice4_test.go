package core_test

import (
	"testing"
	"time"

	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// attachIn is the test operation that needs the attach scope, as
// attachment.upload and attachment.withdraw do.
type attachIn struct {
	WS   string `path:"ws" lint:"identifier"`
	Body struct {
		Name string `json:"name" lint:"text"`
	}
}

type attachOut struct {
	// Prepared and Applied say whether each phase ran on a command's
	// context (core.InCommand).
	Prepared bool  `json:"prepared"`
	Applied  bool  `json:"applied"`
	EventSeq int64 `json:"event_seq"`
}

// declareTestOps4 declares and binds slice 4's test operation.
func declareTestOps4(r *registry.Registry) {
	r.Declare(registry.Spec{Name: "test.attach", Method: "POST", Path: "/v1/test-workspaces/{ws}/attach", Summary: "Record a test attachment",
		Creds: registry.WriteCreds, Access: registry.Writer, Scope: registry.Attach, Stream: registry.Workspace("ws"), Key: registry.KeyNone,
		In: attachIn{}, Out: attachOut{}, Events: []string{"test.attached"},
		Errors: []string{problem.CodeUnauthenticated, problem.CodeSessionEnded, problem.CodeNotFound, problem.CodeValidationFailed,
			problem.CodeScopeMissing}})
	core.BindWrite(r, "test.attach", core.Write[attachIn, struct{}, attachOut]{
		Prepare: func(p *core.Pre, in *attachIn) (any, error) {
			if in.Body.Name == lateLog {
				time.Sleep(150 * time.Millisecond)
				p.Received()
			}
			return core.InCommand(p.Ctx), nil
		},
		Apply: func(c *core.Cmd, _ *attachIn, _ *struct{}) (*attachOut, error) {
			seq, err := c.Emit(core.EventIn{Type: "test.attached", ObjectType: "test", ObjectID: "a"})
			if err != nil {
				return nil, err
			}
			return &attachOut{Prepared: c.Prepared.(bool), Applied: core.InCommand(c.Ctx), EventSeq: seq}, nil
		},
	})
}

// lateLog is the name of a test attachment whose Prepare phase says, 150 ms
// in, that its body has just arrived.
const lateLog = "late.log"

// TestReceivedIsForForms: an operation whose body is JSON, which has
// arrived before its write begins, cannot start its write time-out again
// (core.Pre.Received): one that says so after the time-out passed is still
// refused as busy, and records nothing.
func TestReceivedIsForForms(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		tok := f.token("impl-1")
		f.limit(tok, []string{"read", "write", "attach"}, nil)
		f.hooks.WriteTimeout = func(string) time.Duration { return 100 * time.Millisecond }
		in := &attachIn{WS: "PA"}
		in.Body.Name = lateLog
		_, err := f.e.Execute(ctx, "test.attach", bearer(tok), in)
		f.wantCode(err, "busy")
		if n := f.count("SELECT COUNT(*) FROM event WHERE type = 'test.attached'"); n != 0 {
			t.Errorf("%d events recorded", n)
		}
	})
}

func (f *fx) attach(tok string) (*core.Reply, error) {
	in := &attachIn{WS: "PA"}
	in.Body.Name = "build.log"
	return f.e.Execute(ctx, "test.attach", bearer(tok), in)
}

// TestAttachScope (slice 4 plan, ruling 36): attach is a scope of its own,
// which write does not imply, so a token with read and write alone gets
// 403 scope_missing naming attach and nothing is recorded; a token that
// names attach passes; and attach does not imply write. Guard
// attach_scope.
func TestAttachScope(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		writer := f.token("impl-1")
		f.limit(writer, []string{"read", "write"}, nil)
		_, err := f.attach(writer)
		p := f.wantCode(err, problem.CodeScopeMissing)
		if p.Extra["scope"] != "attach" {
			t.Errorf("a write-only token's upload: %+v", p)
		}
		if n := f.count("SELECT COUNT(*) FROM event WHERE type = 'test.attached'"); n != 0 {
			t.Fatalf("%d attachments recorded from a token without attach", n)
		}

		attacher := f.token("impl-2")
		f.limit(attacher, []string{"read", "write", "attach"}, nil)
		if _, err := f.attach(attacher); err != nil {
			t.Fatalf("a token with attach: %v", err)
		}

		onlyAttach := f.token("impl-0")
		f.limit(onlyAttach, []string{"read", "attach"}, nil)
		_, err = f.update(onlyAttach, f.ticketIn("PA"), 1, "attach is not write", "")
		f.wantCode(err, problem.CodeScopeMissing)
	})
}

// TestInCommand (slice 4 plan, section 10's fixed interface): a write's
// phases under the lock run on a command's context, which core.InCommand
// reports, and its Prepare phase, before the lock, does not; so the
// outbound client may stage a file before the lock and refuses a call
// while the lock is held.
func TestInCommand(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		if core.InCommand(ctx) {
			t.Fatal("a plain context reads as a command's")
		}
		tok := f.token("impl-1")
		f.limit(tok, []string{"read", "write", "attach"}, nil)
		r, err := f.attach(tok)
		f.must(err)
		out := r.Value.(*attachOut)
		if out.Prepared {
			t.Error("the Prepare phase, before the lock, ran on a command's context")
		}
		if !out.Applied {
			t.Error("Apply, under the lock, did not run on a command's context")
		}
	})
}
