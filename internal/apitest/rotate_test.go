package apitest_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/cli"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSessionRotateKeepsClaims (A3; slice 1 plan, slice 3's rotation;
// guard cli_replace_claims): an agent run whose session holds claims is
// refused baton session start --replace, which would leave them to be
// revoked, and the held session stays live; --rotate starts the new
// session, resumes each claim in it with a resume: true takeover, then
// ends the held session, and the new session renews them.
func TestSessionRotateKeepsClaims(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		w.Agent("impl-1", "box-a", "implementer")
		var added api.ConnectionAddOut
		w.Lead().Call("connection.add", apitest.P{"handle": "impl-1"}, map[string]any{"host_label": "box-w", "workspaces": []string{apitest.PA},
			"scopes": []string{"read", "write"}, "responsible": apitest.LeadHandle}).WantStatus(t, http.StatusCreated).JSON(t, &added)
		cfg := filepath.Join(t.TempDir(), "baton")
		baton := func(args ...string) cliRun {
			t.Helper()
			var out, errb bytes.Buffer
			root := cli.NewRoot(&out, &errb)
			root.SetArgs(append([]string{"--config-dir", cfg}, args...))
			code := 0
			if err := root.ExecuteContext(context.Background()); err != nil {
				fmt.Fprintln(&errb, "baton:", err)
				code = cli.ExitCode(err)
			}
			return cliRun{code: code, stdout: out.String(), stderr: errb.String()}
		}
		must := func(args ...string) cliRun {
			t.Helper()
			r := baton(args...)
			if r.code != 0 {
				t.Fatalf("baton %s: exit %d\nstdout: %s\nstderr: %s", strings.Join(args, " "), r.code, r.stdout, r.stderr)
			}
			return r
		}
		type started struct {
			Session  api.SessionView `json:"session"`
			Ended    string          `json:"ended_session"`
			Rotation struct {
				Resumed    []string `json:"resumed"`
				NotResumed []string `json:"not_resumed"`
			} `json:"rotation"`
		}
		start := func(args ...string) started {
			t.Helper()
			var s started
			if err := json.Unmarshal([]byte(must(append([]string{"--json", "session", "start", "--role", "PA=implementer"}, args...)...).stdout), &s); err != nil {
				t.Fatal(err)
			}
			return s
		}
		ended := func(id string) bool {
			t.Helper()
			var at *int64
			if err := w.Store().R.QueryRowContext(context.Background(), "SELECT ended_at FROM session WHERE id = ?", id).Scan(&at); err != nil {
				t.Fatal(err)
			}
			return at != nil
		}

		must("enroll", "--server", w.URL, "--code", added.EnrolmentCode, "--host-label", "box-w")
		first := start()
		var keys []string
		for i := 1; i <= 2; i++ {
			var out api.TicketCreateOut
			w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": fmt.Sprintf("rotate-%d", i),
				"title": fmt.Sprintf("Rotation ticket %d", i), "summary": map[string]any{"goal": "A ticket to hold."}}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			keys = append(keys, out.Ticket.Key)
			must("call", "claim.take", "key="+out.Ticket.Key, "--body", "{}")
		}

		r := baton("session", "start", "--role", "PA=implementer", "--replace")
		if r.code != cli.ExitRefused || !strings.Contains(r.stderr, "--rotate") || !strings.Contains(r.stderr, keys[0]+", "+keys[1]) {
			t.Fatalf("--replace while the held session holds claims: exit %d\n%s", r.code, r.stderr)
		}
		if ended(first.Session.ID) {
			t.Fatalf("--replace's refusal ended the held session")
		}

		// A claim lost before the rotation is told of still; the takeovers
		// the rotation makes are the agent's own.
		var third api.TicketCreateOut
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "rotate-3",
			"title": "Rotation ticket 3", "summary": map[string]any{"goal": "A ticket to lose."}}).WantStatus(t, http.StatusCreated).JSON(t, &third)
		var lost api.ClaimOut
		if err := json.Unmarshal([]byte(must("--json", "call", "claim.take", "key="+third.Ticket.Key, "--body", "{}").stdout), &lost); err != nil {
			t.Fatal(err)
		}
		w.Lead().Call("claim.break", apitest.P{"key": third.Ticket.Key}, map[string]any{"reason": "Needed elsewhere.",
			"expected_claim_id": lost.Claim, "expected_claim_version": lost.Version}).WantStatus(t, http.StatusOK)

		r = must("--json", "session", "start", "--role", "PA=implementer", "--rotate")
		var second started
		if err := json.Unmarshal([]byte(r.stdout), &second); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(r.stderr, "notice: "+third.Ticket.Key+": your claim was broken") || strings.Contains(r.stderr, "taken over") ||
			strings.Contains(r.stderr, "no room") {
			t.Fatalf("--rotate says %q; want %s's lost claim, and nothing of the claims it resumed", r.stderr, third.Ticket.Key)
		}
		if second.Session.ID == first.Session.ID || second.Ended != first.Session.ID || !slices.Equal(second.Rotation.Resumed, keys) ||
			len(second.Rotation.NotResumed) != 0 {
			t.Fatalf("--rotate: session %s, ended %q, resumed %v, not resumed %v; want a new session, %s ended, %v resumed",
				second.Session.ID, second.Ended, second.Rotation.Resumed, second.Rotation.NotResumed, first.Session.ID, keys)
		}
		if !ended(first.Session.ID) {
			t.Fatalf("--rotate left the held session live")
		}
		for _, k := range keys {
			var snap api.Snapshot
			w.Lead().Call("snapshot.get", apitest.P{"key": k}, nil).WantStatus(t, http.StatusOK).JSON(t, &snap)
			a := snap.Claim.Active
			if a == nil || a.Session != second.Session.ID || !slices.Contains(a.Flags, "resumed") {
				t.Fatalf("%s's live claim after --rotate: %+v; want the new session's, resumed", k, a)
			}
		}
		var renewed api.ClaimRenewOut
		if err := json.Unmarshal([]byte(must("--json", "call", "claim.renew", "--body", `{"tickets":["`+keys[0]+`","`+keys[1]+`"]}`).stdout), &renewed); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(renewed.Renewed, keys) {
			t.Fatalf("the new session renews %v, want %v", renewed.Renewed, keys)
		}
	})
}
