package app_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/app"
	"baton/internal/client"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/httpapi"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// without returns app.Modules() less the module named name.
func without(t *testing.T, name string) []deps.Module {
	t.Helper()
	var out []deps.Module
	for _, m := range app.Modules() {
		if m.Name != name {
			out = append(out, m)
		}
	}
	if len(out) != len(app.Modules())-1 {
		t.Fatalf("app.Modules() has no %s module: %d modules", name, len(app.Modules()))
	}
	return out
}

// TestNewRefusesWithoutWaitSource: as ruling R33 for entries, app.New
// refuses to start with no wait source registered (slice 2b plan, section
// 4), so no_open_waits and the cancelling of a closing ticket's waits (I17)
// never pass for want of one; with the wait module, whose Provide registers
// the source, it starts. Guard wait_source.
func TestNewRefusesWithoutWaitSource(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		old := ticket.Waits()
		t.Cleanup(func() { ticket.UseWaits(old) })

		ticket.UseWaits(nil)
		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Modules: without(t, "wait"), Logger: logger})
		if err == nil {
			a.Close()
			t.Fatal("app.New started with no wait source registered")
		}
		if !strings.Contains(err.Error(), "no wait source is registered") {
			t.Fatalf("app.New refused for another reason: %v", err)
		}

		ticket.UseWaits(nil)
		a, err = app.New(ctx, serverConfig(t, engine), app.Options{Logger: logger})
		if err != nil {
			t.Fatalf("app.New with the wait module: %v", err)
		}
		defer a.Close()
		if ticket.Waits() == nil {
			t.Fatal("the wait module's Provide registered no wait source")
		}
	})
}

// TestNewRefusesWithoutDecisionSource: app.New refuses to start with no
// decision source registered, so the current-state view never leaves out
// the decisions blocking a ticket for want of one; with the decision
// module it starts. Guard decision_source.
func TestNewRefusesWithoutDecisionSource(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		old := ticket.Decisions()
		t.Cleanup(func() { ticket.UseDecisions(old) })

		ticket.UseDecisions(nil)
		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Modules: without(t, "decision"), Logger: logger})
		if err == nil {
			a.Close()
			t.Fatal("app.New started with no decision source registered")
		}
		if !strings.Contains(err.Error(), "no decision source is registered") {
			t.Fatalf("app.New refused for another reason: %v", err)
		}

		ticket.UseDecisions(nil)
		a, err = app.New(ctx, serverConfig(t, engine), app.Options{Logger: logger})
		if err != nil {
			t.Fatalf("app.New with the decision module: %v", err)
		}
		defer a.Close()
		if ticket.Decisions() == nil {
			t.Fatal("the decision module's Provide registered no decision source")
		}
	})
}

// TestSystemOpUnreachable (slice 2b plan, ruling 3; ruling R48):
// decision.deadline, which the deadline job runs, is declared in the
// server's registry and bound, but has no route (the served description
// lists no such operation), no client operation and no CLI command; and
// every caller but the system, with a credential or as a given human, is
// refused as for an operation that does not exist, before its credential
// is looked at. The system actor gets past that refusal. Guard
// system_only.
func TestSystemOpUnreachable(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
		if err != nil {
			t.Fatal(err)
		}
		defer a.Close()

		const op = "decision.deadline"
		s, ok := a.Registry.Spec(op)
		if !ok || !s.SystemOnly || s.Method != "" || s.Path != "" || s.Creds != 0 {
			t.Fatalf("%s in the server's registry: %+v", op, s)
		}
		if _, bound := a.Registry.Binding(op); !bound {
			t.Fatalf("%s has no handler bound", op)
		}
		for _, r := range a.Registry.Specs() {
			if r.Name == op {
				t.Fatalf("%s is among the routed operations", op)
			}
		}
		doc, err := httpapi.OpenAPI(a.Registry)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(doc, []byte(op)) {
			t.Fatalf("the served description names %s", op)
		}
		if _, ok := client.Lookup(op); ok {
			t.Fatalf("the client and the CLI can send %s", op)
		}
		for _, sp := range api.Specs() {
			if sp.SystemOnly {
				t.Fatalf("api.Specs, which the CLI and the client read, lists the SystemOnly %s", sp.Name)
			}
		}

		unknown := func(who string, err error) {
			t.Helper()
			p := problem.As(err)
			if p == nil || p.Code != problem.CodeNotFound || p.Detail != "The operation "+op+" was not found." || p.WhoCan != nil {
				t.Errorf("%s: %v; want the unknown operation's 404", who, err)
			}
		}
		in := func() *api.DecisionDeadlineIn { return &api.DecisionDeadlineIn{Key: "PA-D1"} }
		_, err = a.Deps.Core.Execute(ctx, op, core.CredentialInput{Method: "POST", Bearer: "bt_s_unknown"}, in())
		unknown("an unknown token", err)
		_, err = a.Deps.Core.Execute(ctx, op, core.CredentialInput{Method: "POST", Cookie: "unknown", CSRF: "x"}, in())
		unknown("a cookie", err)
		human := &core.Actor{ID: "p_lead", Handle: "lead", Kind: core.KindHuman, Cred: core.CredWebSession}
		_, err = a.Deps.Core.ExecuteAs(ctx, op, human, in())
		unknown("a human, given", err)
		agent := &core.Actor{ID: "p_impl", Handle: "impl-1", Kind: core.KindAgent, Cred: core.CredSessionToken}
		_, err = a.Deps.Core.ExecuteAs(ctx, op, agent, in())
		unknown("an agent, given", err)

		_, err = a.Deps.Core.ExecuteAs(ctx, op, core.System(""), in())
		if p := problem.As(err); p != nil && p.Detail == "The operation "+op+" was not found." {
			t.Fatalf("the system actor is refused as for an unknown operation: %v", err)
		}
	})
}
