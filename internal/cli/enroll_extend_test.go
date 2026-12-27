package cli_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/cli"
	"baton/internal/store"
	"baton/internal/testenv"
)

// enrolByRequest runs baton enroll --request from cfg with args against
// w's server, approves the request as lead on the web once it is pending,
// with the code it shows and a tick for each warning on its card, and
// returns how enroll ended.
func enrolByRequest(t *testing.T, w *apitest.World, cfg string, args ...string) result {
	t.Helper()
	done, stop := make(chan result, 1), make(chan struct{})
	go func() {
		done <- run(t, append([]string{"--config-dir", cfg, "enroll", "--request", "--server", w.URL}, args...)...)
	}()
	// The server's clock runs 200 times as fast as the test's, and enroll
	// waits 10 ms a second (TestEnrollRequestExtends), so it never polls
	// early on the server's clock.
	go func() {
		for tick := time.NewTicker(5 * time.Millisecond); ; {
			select {
			case <-stop:
				tick.Stop()
				return
			case <-tick.C:
				w.Clock.Idle(time.Second)
			}
		}
	}()
	defer close(stop)
	var id string
	for deadline := time.Now().Add(20 * time.Second); id == ""; time.Sleep(5 * time.Millisecond) {
		select {
		case r := <-done:
			t.Fatalf("enroll ended before its request was pending: exit %d\nstdout: %s\nstderr: %s", r.code, r.stdout, r.stderr)
		default:
		}
		var page api.EnrolmentListOut
		w.Lead().Call("enrolment.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &page)
		if len(page.Requests) > 0 {
			id = page.Requests[0].ID
		} else if time.Now().After(deadline) {
			t.Fatal("no enrolment request is pending")
		}
	}
	var code string
	if err := w.Store().R.QueryRowContext(context.Background(), "SELECT user_code FROM enrolment_request WHERE id = ?", id).Scan(&code); err != nil {
		t.Fatal(err)
	}
	var card api.EnrolmentGetOut
	w.Lead().Call("enrolment.get", apitest.P{"id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &card)
	v, confirm := card.Request, []string{"new_agent"}
	if v.AgentExists {
		confirm[0] = "existing_agent"
	}
	if !v.AddressSeen {
		confirm = append(confirm, "new_address")
	}
	if v.LabelInUse {
		confirm = append(confirm, "label_in_use")
	}
	b := map[string]any{"expected_version": v.Version, "user_code": code, "confirm": confirm}
	if v.Extends != nil {
		b["extends"] = v.Extends.ID
	}
	w.Lead().Call("enrolment.approve", apitest.P{"id": id}, b).
		WantStatus(t, http.StatusOK)
	select {
	case r := <-done:
		return r
	case <-time.After(30 * time.Second):
		t.Fatal("enroll did not end after its request was approved")
	}
	return result{}
}

// storedCredentials reads what baton enroll stored in cfg.
func storedCredentials(t *testing.T, cfg string) (c struct {
	InstallID       string                 `json:"install_id"`
	Connection      api.ConnectionEnrolled `json:"connection"`
	ConnectionToken string                 `json:"connection_token"`
}) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(cfg, "credentials.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// TestEnrollRequestExtends (BAT-25): a host enrolled for one workspace
// asks, from the same configuration directory, for another workspace's
// role with baton enroll --request. Approved, the request adds the
// workspace and its role to the host's connection, instead of a second
// connection whose pickup is refused (403 connection_mismatch). Without
// --replace the host keeps its token, which now starts a session in the
// new workspace; with --replace it gets a new token for the same
// connection, and the old token is refused.
func TestEnrollRequestExtends(t *testing.T) {
	cli.SetPollUnit(t, 10*time.Millisecond)
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		for _, replace := range []bool{false, true} {
			agent, label := map[bool]string{false: "coord-1", true: "coord-2"}[replace], map[bool]string{false: "box-k", true: "box-m"}[replace]
			cfg := newConfigDir(t)
			if r := enrolByRequest(t, w, cfg, "--host-label", label, "--agent", agent, "--new-agent", "--role", "PA=coordinator", "--scope", "read,write"); r.code != 0 {
				t.Fatalf("%s's first enrolment: exit %d\nstdout: %s\nstderr: %s", agent, r.code, r.stdout, r.stderr)
			}
			before := storedCredentials(t, cfg)
			args := []string{"--host-label", label, "--agent", agent, "--role", "PB=implementer", "--scope", "read,write"}
			if replace {
				// A live session the --replace ends first.
				mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=coordinator")
				args = append(args, "--replace")
			}
			r := enrolByRequest(t, w, cfg, args...)
			if r.code != 0 || !strings.Contains(r.stdout, `"extended": true`) || strings.Contains(r.stderr, "This directory was") {
				t.Fatalf("replace %v: exit %d\nstdout: %s\nstderr: %s", replace, r.code, r.stdout, r.stderr)
			}
			after := storedCredentials(t, cfg)
			if after.Connection.ID != before.Connection.ID || !reflect.DeepEqual(after.Connection.Workspaces, []string{apitest.PA, apitest.PB}) {
				t.Errorf("replace %v: stored connection %s %v, want %s [PA PB]", replace, after.Connection.ID, after.Connection.Workspaces, before.Connection.ID)
			}
			if kept := after.ConnectionToken == before.ConnectionToken; kept == replace {
				t.Errorf("replace %v: token kept %v", replace, kept)
			}
			var live int
			if err := w.Store().R.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM connection WHERE revoked_at IS NULL
				AND agent_id = (SELECT id FROM actor WHERE handle = ?)`, agent).Scan(&live); err != nil || live != 1 {
				t.Errorf("replace %v: %d live connections of %s, want 1 (%v)", replace, live, agent, err)
			}
			// The token the directory holds starts a session in the new
			// workspace.
			mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PB=implementer", "--replace")
			if replace {
				old := w.Token(before.ConnectionToken).Call("session.start", nil, map[string]any{"acting_roles": map[string]string{apitest.PA: "coordinator"},
					"install_id": before.InstallID, "host_label": label, "client_version": "1.0.0"})
				if old.Status != http.StatusUnauthorized {
					t.Errorf("the replaced token: %d, want 401: %s", old.Status, old.Body)
				}
			}
		}
	})
}

// TestEnrollRequestProofGoesHome (R202): baton enroll --request sends the
// connection token the directory holds as proof only to the server that
// issued it, and only for the install id it was issued to. A request to
// another server, or from a directory whose install id is another, carries
// no proof, and the token reaches that server in no other way.
func TestEnrollRequestProofGoesHome(t *testing.T) {
	home, other := newFake(t), newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", home.URL, "--code", "bt_e_x_CODE", "--host-label", "box-k")
	held := storedCredentials(t, cfg)
	if held.ConnectionToken == "" {
		t.Fatal("enroll stored no connection token")
	}
	// proofs returns the proof each enrolment request f received carried.
	proofs := func(f *fakeServer) (got []string) {
		t.Helper()
		for _, s := range f.requests() {
			if s.Method == http.MethodPost && s.Path == "/v1/enrolment-requests" {
				var in api.EnrolmentRequestBody
				if err := json.Unmarshal(s.Body, &in); err != nil {
					t.Fatal(err)
				}
				got = append(got, in.Proof)
			}
		}
		return got
	}
	// The fakes' answer holds no request code, so enroll ends there.
	ask := func(f *fakeServer) {
		t.Helper()
		if r := run(t, "--config-dir", cfg, "enroll", "--request", "--server", f.URL, "--host-label", "box-k",
			"--agent", "coord-1", "--role", "PB=implementer", "--scope", "read,write"); r.code == 0 {
			t.Fatalf("enroll --request at %s: exit 0\nstdout: %s", f.URL, r.stdout)
		}
	}
	ask(home)
	if got := proofs(home); len(got) != 1 || got[0] != held.ConnectionToken {
		t.Fatalf("the server that issued the token: proofs %q, want the token held", got)
	}
	ask(other)
	if got := proofs(other); len(got) != 1 || got[0] != "" {
		t.Errorf("another server: proofs %q, want none", got)
	}
	for _, s := range other.requests() {
		if strings.Contains(string(s.Body), held.ConnectionToken) || strings.Contains(s.Auth, held.ConnectionToken) {
			t.Errorf("another server received the token: %s %s", s.Method, s.Path)
		}
	}
	another := "0123456789ABCDEFGHJKMNPQRS"
	if another == held.InstallID {
		another = "SRQPNMKJHGFEDCBA9876543210"
	}
	writePrivate(t, filepath.Join(cfg, "install-id"), another+"\n")
	ask(home)
	if got := proofs(home); len(got) != 2 || got[1] != "" {
		t.Errorf("another install id: proofs %q, want none on the second request", got)
	}
}

// enrolmentProofs returns the proof each enrolment request f received
// carried.
func enrolmentProofs(t *testing.T, f *fakeServer) (got []string) {
	t.Helper()
	for _, s := range f.requests() {
		if s.Method == http.MethodPost && s.Path == "/v1/enrolment-requests" {
			var in api.EnrolmentRequestBody
			if err := json.Unmarshal(s.Body, &in); err != nil {
				t.Fatal(err)
			}
			got = append(got, in.Proof)
		}
	}
	return got
}

// askToEnrol runs baton enroll --request at server, which the fakes answer
// with no request code, so it ends there.
func askToEnrol(t *testing.T, cfg, server string) result {
	t.Helper()
	r := run(t, "--config-dir", cfg, "enroll", "--request", "--server", server, "--host-label", "box-k",
		"--agent", "coord-1", "--role", "PB=implementer", "--scope", "read,write")
	if r.code == 0 {
		t.Fatalf("enroll --request at %s: exit 0\nstdout: %s", server, r.stdout)
	}
	return r
}

// TestEnrollRequestProofOneServer (R205): the server a directory holds and
// the one --server names compare as one origin, whatever the host's case.
// The proof goes to the server written another way, and so it does from a
// directory an earlier version wrote, which holds the server as it was
// given; session start and call take the server written either way.
func TestEnrollRequestProofOneServer(t *testing.T) {
	f := newFake(t)
	lower := strings.Replace(f.URL, "127.0.0.1", "localhost", 1)
	mixed := strings.Replace(f.URL, "127.0.0.1", "LocalHost", 1)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", lower, "--code", "bt_e_x_CODE", "--host-label", "box-k")
	held := storedCredentials(t, cfg)
	askToEnrol(t, cfg, mixed)
	if got := enrolmentProofs(t, f); len(got) != 1 || got[0] != held.ConnectionToken {
		t.Fatalf("the server written another way: proofs %q, want the token held", got)
	}
	p := filepath.Join(cfg, "credentials.json")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	raw["server"] = mixed
	if b, err = json.Marshal(raw); err != nil {
		t.Fatal(err)
	}
	writePrivate(t, p, string(b))
	askToEnrol(t, cfg, lower)
	if got := enrolmentProofs(t, f); len(got) != 2 || got[1] != held.ConnectionToken {
		t.Errorf("the server held as an earlier version wrote it: proofs %q, want the token held", got)
	}
	mustRun(t, "--config-dir", cfg, "session", "start", "--server", mixed, "--role", "PA=implementer")
	mustRun(t, "--config-dir", cfg, "call", "--server", lower, "ticket.get", "key=PA-7")
}

// TestEnrollRequestDamagedCredentials (R205): credentials the directory
// holds but cannot read are reported, naming the file, and no request is
// sent: a failed read is never taken as no token held.
func TestEnrollRequestDamagedCredentials(t *testing.T) {
	f := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", f.URL, "--code", "bt_e_x_CODE", "--host-label", "box-k")
	writePrivate(t, filepath.Join(cfg, "credentials.json"), "{")
	if r := askToEnrol(t, cfg, f.URL); !strings.Contains(r.stderr, "credentials.json") {
		t.Errorf("enroll --request with damaged credentials: stderr %q, want it to name credentials.json", r.stderr)
	}
	if got := enrolmentProofs(t, f); len(got) != 0 {
		t.Errorf("enrolment requests sent: proofs %q, want none", got)
	}
}

// One directory holds one agent. A request for a second agent, refused
// while the first's session is live, says that nobody was asked and how to
// have both; made after it has ended, it says whose token went (BAT-304).
func TestEnrollBesideAnotherAgent(t *testing.T) {
	cli.SetPollUnit(t, 10*time.Millisecond)
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		cfg := newConfigDir(t)
		first := enrolByRequest(t, w, cfg, "--host-label", "box-k", "--agent", "coord-1", "--new-agent", "--role", "PA=coordinator")
		if first.code != 0 || first.stderr != "" {
			t.Fatalf("the first enrolment: exit %d: %s", first.code, first.stderr)
		}
		second := []string{"--host-label", "box-m", "--agent", "coord-2", "--new-agent", "--role", "PA=coordinator"}
		mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=coordinator")
		r := run(t, append([]string{"--config-dir", cfg, "enroll", "--request", "--server", w.URL}, second...)...)
		if want := "nobody was asked. This directory is coord-1's: to enrol coord-2 beside it, pass --config-dir DIR"; r.code != cli.ExitRefused || !strings.Contains(r.stderr, want) || strings.Contains(r.stderr, "enrolment code") {
			t.Errorf("a request beside a live session: exit %d: %s\nwant %q", r.code, r.stderr, want)
		}
		mustRun(t, "--config-dir", cfg, "session", "end")
		r = enrolByRequest(t, w, cfg, second...)
		if want := "This directory was coord-1's, as box-k in PA. It is now coord-2's, as box-m, and the token it held for the first is gone.\nTo run both here,"; r.code != 0 || !strings.HasPrefix(r.stderr, want) || !strings.Contains(r.stderr, "This did not revoke the first's connection") || secretRe.MatchString(r.stderr) {
			t.Errorf("the second enrolment: exit %d: %s\nwant %q", r.code, r.stderr, want)
		}
		// Its connection revoked, coord-2 is enrolled here anew: its own old
		// token was dead already. Another server's enrolment says whose.
		w.Lead().Call("connection.revoke", apitest.P{"handle": "coord-2", "id": storedCredentials(t, cfg).Connection.ID}, map[string]any{"reason": "Again"}).WantStatus(t, http.StatusOK)
		if r = enrolByRequest(t, w, cfg, "--host-label", "box-m", "--agent", "coord-2", "--role", "PA=coordinator"); r.code != 0 || r.stderr != "" {
			t.Errorf("coord-2 enrolled anew: exit %d: %s", r.code, r.stderr)
		}
		other := newFake(t)
		r = run(t, "--config-dir", cfg, "enroll", "--server", other.URL, "--code", "bt_e_x_CODE", "--host-label", "box-m")
		if want := "This directory was coord-2's, as box-m in PA at " + w.URL + ". It is now "; r.code != 0 || !strings.HasPrefix(r.stderr, want) {
			t.Errorf("an enrolment at another server: exit %d: %s\nwant %q", r.code, r.stderr, want)
		}
		// Also when the agent there has the same name.
		r = run(t, "--config-dir", cfg, "enroll", "--server", newFake(t).URL, "--code", "bt_e_x_CODE", "--host-label", "box-m")
		if want := "This directory was impl-1's, as box-m in PA at " + other.URL + ". It is now impl-1's"; r.code != 0 || !strings.HasPrefix(r.stderr, want) {
			t.Errorf("an enrolment of the same name at another server: exit %d: %s\nwant %q", r.code, r.stderr, want)
		}
	})
}
