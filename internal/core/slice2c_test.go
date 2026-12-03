package core_test

import (
	"strings"
	"testing"

	"baton/internal/check"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// addressIn is the test operation that records two events, the first
// addressed to the parties named.
type addressIn struct {
	WS   string `path:"ws" lint:"identifier"`
	Body struct {
		Audience []string `json:"audience" lint:"identifier"`
	}
}

type addressOut struct {
	Addressed int64 `json:"addressed"`
	Plain     int64 `json:"plain"`
}

// declareTestOps2c declares and binds slice 2c's test operation.
func declareTestOps2c(r *registry.Registry) {
	r.Declare(registry.Spec{Name: "test.address", Method: "POST", Path: "/v1/test-workspaces/{ws}/address", Summary: "Record an addressed event",
		Creds: registry.WriteCreds, Access: registry.Writer, Scope: registry.Write, Stream: registry.Workspace("ws"), Key: registry.KeyNone,
		In: addressIn{}, Out: addressOut{}, Events: []string{"test.addressed", "test.plain"},
		Errors: []string{problem.CodeUnauthenticated, problem.CodeSessionEnded, problem.CodeNotFound, problem.CodeValidationFailed}})
	core.BindWrite(r, "test.address", core.Write[addressIn, struct{}, addressOut]{
		Apply: func(c *core.Cmd, in *addressIn, _ *struct{}) (*addressOut, error) {
			a, err := c.Emit(core.EventIn{Type: "test.addressed", ObjectType: "test", ObjectID: "a", Audience: in.Body.Audience})
			if err != nil {
				return nil, err
			}
			p, err := c.Emit(core.EventIn{Type: "test.plain", ObjectType: "test", ObjectID: "p"})
			if err != nil {
				return nil, err
			}
			return &addressOut{Addressed: a, Plain: p}, nil
		},
	})
}

// TestEmitWritesAudience (slice 2c plan, section 10's fixed interface):
// Emit writes one event_audience row per party an event names, each once,
// in the command, and none for an event that names none; a party that is
// not actor:<id>, role:<label> or any_human fails the command, which then
// records nothing.
func TestEmitWritesAudience(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		tok := f.token("impl-1")
		send := func(audience ...string) (*core.Reply, error) {
			in := &addressIn{WS: "PA"}
			in.Body.Audience = audience
			return f.e.Execute(ctx, "test.address", bearer(tok), in)
		}
		r, err := send("actor:p_lead", "role:reviewer", "actor:p_lead", "any_human")
		f.must(err)
		out := r.Value.(*addressOut)
		if n := f.count("SELECT COUNT(*) FROM event_audience WHERE workspace_id = 1 AND seq = ?", out.Addressed); n != 3 {
			t.Fatalf("the addressed event has %d audience rows, want 3", n)
		}
		for _, p := range []string{"actor:p_lead", "role:reviewer", "any_human"} {
			if n := f.count("SELECT COUNT(*) FROM event_audience WHERE workspace_id = 1 AND seq = ? AND party = ?", out.Addressed, p); n != 1 {
				t.Errorf("the addressed event has %d rows for %s, want 1", n, p)
			}
		}
		if n := f.count("SELECT COUNT(*) FROM event_audience WHERE workspace_id = 1 AND seq = ?", out.Plain); n != 0 {
			t.Fatalf("the plain event has %d audience rows, want none", n)
		}

		// Every row names an event of its workspace (P-12): the
		// foundation's check passes, and fails on a row naming none.
		f.checkAll()
		var audience check.Check
		for _, c := range check.Foundation() {
			if strings.HasPrefix(c.Name, "an event_audience row") {
				audience = c
			}
		}
		if audience.Run == nil {
			t.Fatal("no foundation check reads event_audience")
		}
		if _, err := f.st.W.ExecContext(ctx, "INSERT INTO event_audience (workspace_id, seq, party) VALUES (1, ?, 'any_human')", out.Plain+1000); err != nil {
			t.Fatal(err)
		}
		if err := audience.Run(ctx, f.st.R); err == nil {
			t.Error("the check passed a row naming no event of its workspace")
		}
		if _, err := f.st.W.ExecContext(ctx, "DELETE FROM event_audience WHERE workspace_id = 1 AND seq = ?", out.Plain+1000); err != nil {
			t.Fatal(err)
		}

		before := f.count("SELECT COUNT(*) FROM event")
		f.allowInternal++
		if _, err := send("p_lead"); err == nil {
			t.Fatal("an audience party with no form was written")
		}
		if n := f.count("SELECT COUNT(*) FROM event"); n != before {
			t.Fatalf("the refused command recorded %d events", n-before)
		}
	})
}
