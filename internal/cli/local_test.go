package cli_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"baton/internal/app"
	"baton/internal/canon"
	"baton/internal/check"
	"baton/internal/cli"
	"baton/internal/config"
	"baton/internal/deps"
	"baton/internal/store"
	"baton/internal/testenv"
)

// localStore returns the flags and the config of a fresh database on eng
// for the local commands.
func localStore(t *testing.T, eng store.Engine) ([]string, config.Config) {
	t.Helper()
	cfg := config.Default()
	cfg.Data = t.TempDir()
	args := []string{"--data", cfg.Data}
	if eng == store.Postgres {
		cfg.DatabaseURL = testenv.DSN(t, eng)
		args = append(args, "--database-url", cfg.DatabaseURL)
	}
	return args, cfg
}

// The command line matches the store's instance-lock error by its text,
// since it may not import the store (plan section 12); this pins the text.
func TestInstanceLockedMatchesTheSentinel(t *testing.T) {
	if !cli.IsInstanceLocked(fmt.Errorf("open: %w (held by host 42)", store.ErrInstanceLocked)) {
		t.Fatalf("the store's sentinel %q is not recognised", store.ErrInstanceLocked)
	}
	if cli.IsInstanceLocked(errors.New("connection refused")) || cli.IsInstanceLocked(nil) {
		t.Fatal("another error is taken for the instance lock")
	}
}

// setupLinkModule stands in for the identity module's Start, which writes
// the setup link to the data directory while no operator exists: it
// writes link, or removes the file when link is empty.
func setupLinkModule(link string) deps.Module {
	return deps.Module{Name: "test-setup-link", Start: func(_ context.Context, d deps.Deps) error {
		if link == "" {
			err := os.Remove(d.Config.SetupLinkFile())
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		return os.WriteFile(d.Config.SetupLinkFile(), []byte(link+"\n"), 0o600)
	}}
}

func withModule(t *testing.T, m deps.Module) {
	t.Helper()
	cli.SetAppOptions(t, func(*cobra.Command) app.Options {
		return app.Options{Modules: append(app.Modules(), m)}
	})
}

// baton admin setup-link beside a running server prints the link that
// server wrote, rather than failing on the instance lock it holds; with no
// server running, it starts Baton on the data, whose start makes the link,
// and prints that; once an operator exists there is none, and it says so
// (plan section 4). Guard cli_setup_link_file.
func TestSetupLink(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		args, cfg := localStore(t, eng)
		cmd := append([]string{"admin", "setup-link", "--json"}, args...)

		// A server is running: it holds the instance lock and has written
		// its link.
		st, err := app.OpenStore(context.Background(), cfg, false)
		if err != nil {
			t.Fatal(err)
		}
		const served = "http://127.0.0.1:8080/setup#bt_l_written_by_the_server"
		writePrivate(t, cfg.SetupLinkFile(), served+"\n")
		var shown struct {
			SetupLink string `json:"setup_link"`
			Source    string `json:"source"`
		}
		r := run(t, cmd...)
		if r.code != 0 {
			st.Close()
			t.Fatalf("setup-link beside a running server: exit %d: %s", r.code, r.stderr)
		}
		decode(t, r.stdout, &shown)
		if shown.SetupLink != served || shown.Source != "server" {
			st.Close()
			t.Fatalf("beside a running server it printed %s", r.stdout)
		}
		if err := st.Close(); err != nil {
			t.Fatal(err)
		}

		// No server: starting Baton makes the link.
		const fresh = "http://localhost:8080/setup#bt_l_made_at_start"
		withModule(t, setupLinkModule(fresh))
		r = mustRun(t, cmd...)
		decode(t, r.stdout, &shown)
		if shown.SetupLink != fresh || shown.Source != "new" {
			t.Fatalf("with no server it printed %s", r.stdout)
		}
		if r := mustRun(t, append(cmd, "--json=false")...); strings.TrimSpace(r.stdout) != fresh {
			t.Fatalf("as text it printed %q", r.stdout)
		}

		// An operator exists: no link.
		withModule(t, setupLinkModule(""))
		if r := run(t, cmd...); r.code != cli.ExitRefused || !strings.Contains(r.stderr, "setup is done") {
			t.Fatalf("with no link: exit %d: %s", r.code, r.stderr)
		}
	})
	if r := run(t, "admin", "setup-link"); r.code != cli.ExitRefused || !strings.Contains(r.stderr, "--data") {
		t.Fatalf("without --data: exit %d: %s", r.code, r.stderr)
	}
}

// appendEvents appends n system events to the instance stream as core
// would, linking each to the one before and moving the stream's head.
func appendEvents(t *testing.T, st *store.Store, n int, tamper bool) {
	t.Helper()
	ctx := context.Background()
	seq, prev, err := store.StreamHead(ctx, st.R, store.InstanceStream)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		payload := fmt.Sprintf(`{"n":%d}`, seq+1)
		e := store.Event{WS: store.InstanceStream, Seq: seq + 1, At: 1_700_000_000_000 + seq,
			Actor: `{"credential":"system","handle":"system","kind":"system"}`, ActorKind: "system",
			Type: "test.recorded", ObjectType: "test", ObjectID: "x", VersionAfter: 1, TicketIDs: "[]",
			Payload: payload, PayloadHash: canon.SHA256([]byte(payload)), PrevHash: prev, LintRulesetVersion: 1}
		e.Hash = check.ChainHash(&e)
		if tamper && i == n-1 {
			e.Hash = strings.Repeat("0", len(e.Hash))
		}
		if err := store.InsertEvent(ctx, st.W, &e); err != nil {
			t.Fatal(err)
		}
		if _, err := st.W.ExecContext(ctx, "UPDATE instance SET event_seq = ?, head_hash = ? WHERE id = 1", e.Seq, e.Hash); err != nil {
			t.Fatal(err)
		}
		seq, prev = e.Seq, e.Hash
	}
}

// baton audit verify verifies every chain head first and reports each
// stream with its head's hash, then runs every check, the modules'
// included, in one read-only snapshot; an event whose hash does not match
// makes it fail, naming the stream and sequence number (E7), and so does a
// row a module's check finds without its event. It never makes a database
// that is not there.
func TestAuditVerify(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		args, cfg := localStore(t, eng)
		cmd := append([]string{"audit", "verify", "--json"}, args...)
		if eng == store.SQLite {
			if r := run(t, cmd...); r.code == 0 || !strings.Contains(r.stderr, "no database") {
				t.Fatalf("on an empty data directory: exit %d: %s", r.code, r.stderr)
			}
			if _, err := os.Stat(cfg.DSN()); err == nil {
				t.Fatal("audit verify made a database")
			}
		}
		st, err := app.OpenStore(context.Background(), cfg, false)
		if err != nil {
			t.Fatal(err)
		}
		appendEvents(t, st, 3, false)
		_, head, err := store.StreamHead(context.Background(), st.R, store.InstanceStream)
		if err != nil {
			t.Fatal(err)
		}
		st.Close()

		type stream struct {
			Stream   string `json:"stream"`
			Events   int64  `json:"events"`
			HeadHash string `json:"head_hash"`
			Error    string `json:"error"`
		}
		type checked struct {
			Check string `json:"check"`
			Error string `json:"error"`
		}
		var res struct {
			OK      bool      `json:"ok"`
			Streams []stream  `json:"streams"`
			Checks  []checked `json:"checks"`
		}
		r := mustRun(t, cmd...)
		decode(t, r.stdout, &res)
		if !res.OK || len(res.Streams) == 0 || res.Streams[0].Stream != "instance" || res.Streams[0].Events != 3 || res.Streams[0].HeadHash != head {
			t.Fatalf("a sound chain: %s", r.stdout)
		}
		// Every check runs but the chain's, which is the streams' lines.
		want := map[string]bool{}
		for _, c := range app.AuditChecks() {
			if c.Group != check.GroupChain {
				want[c.Name] = true
			}
		}
		for _, c := range res.Checks {
			if c.Error != "" {
				t.Fatalf("check %q failed on a sound store: %s", c.Check, c.Error)
			}
			delete(want, c.Check)
		}
		if len(want) != 0 || len(res.Checks) == 0 {
			t.Fatalf("checks not run: %v (ran %d)", want, len(res.Checks))
		}
		if r := mustRun(t, append(cmd, "--json=false")...); !strings.Contains(r.stdout, "instance: 3 events verify, head "+head) ||
			!strings.Contains(r.stdout, "a person without their person.created: none") || !strings.Contains(r.stdout, "every chain and every check verifies") {
			t.Fatalf("as text: %s", r.stdout)
		}

		// Beside a running server, which holds the instance lock (plan
		// section 7: verify only reads, as export does).
		st, err = app.OpenStore(context.Background(), cfg, false)
		if err != nil {
			t.Fatal(err)
		}
		r = run(t, cmd...)
		res.OK, res.Streams = false, nil
		if r.code == 0 {
			decode(t, r.stdout, &res)
		}
		if r.code != 0 || !res.OK || len(res.Streams) == 0 || res.Streams[0].Events != 3 {
			t.Fatalf("beside a server holding the instance lock: exit %d: %s %s", r.code, r.stdout, r.stderr)
		}

		// A person with no person.created: identity's check finds it.
		if _, err := st.W.ExecContext(context.Background(),
			"INSERT INTO actor (id, kind, handle, created_at, created_by, updated_at, updated_by) VALUES ('a_01JA6Z3E4M7Q8R2S5T6V7W8X9Y', 'human', 'nobody', 1, 'x', 1, 'x')"); err != nil {
			t.Fatal(err)
		}
		r = run(t, cmd...)
		res.OK, res.Streams, res.Checks = true, nil, nil
		decode(t, r.stdout, &res)
		found := false
		for _, c := range res.Checks {
			found = found || c.Check == "a person without their person.created" && c.Error != ""
		}
		if r.code != cli.ExitFailure || res.OK || !found {
			t.Fatalf("a row without its event: exit %d: %s %s", r.code, r.stdout, r.stderr)
		}
		if _, err := st.W.ExecContext(context.Background(), "DELETE FROM actor WHERE handle = 'nobody'"); err != nil {
			t.Fatal(err)
		}

		appendEvents(t, st, 1, true)
		st.Close()
		r = run(t, cmd...)
		res.OK, res.Streams = true, nil
		decode(t, r.stdout, &res)
		if r.code != cli.ExitFailure || res.OK || res.Streams[0].Error == "" || !strings.Contains(res.Streams[0].Error, "seq 4") {
			t.Fatalf("a tampered event: exit %d: %s %s", r.code, r.stdout, r.stderr)
		}
	})
}
