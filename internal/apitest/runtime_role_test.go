package apitest_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/config"
	"baton/internal/store"
	"baton/internal/testenv"
)

// psqlBin finds psql: in PG_BIN, which scripts/with-postgres.sh is given,
// on PATH, or where pg_config says PostgreSQL's programs are.
func psqlBin(t *testing.T) string {
	t.Helper()
	if d := os.Getenv("PG_BIN"); d != "" {
		if p := filepath.Join(d, "psql"); exec.Command(p, "--version").Run() == nil {
			return p
		}
	}
	if p, err := exec.LookPath("psql"); err == nil {
		return p
	}
	if out, err := exec.Command("pg_config", "--bindir").Output(); err == nil {
		if p := filepath.Join(strings.TrimSpace(string(out)), "psql"); exec.Command(p, "--version").Run() == nil {
			return p
		}
	}
	t.Fatal("psql is not in PG_BIN, on PATH or in pg_config --bindir; set PG_BIN to PostgreSQL's programs")
	return ""
}

const ownerWarning = "as the role that owns the event table"

// TestRuntimeRoleCannotEditEvents is G6 on PostgreSQL (slice 4 plan,
// sections 4 and 7): a database migrated by its owner and granted with
// scripts/pg-grant-runtime.sql serves as the runtime role. That role may
// neither update nor delete an event, and the owner's redaction function
// takes only the marker's shape; a redaction through the API still makes
// each event carrying the text the marker, through that function, and the
// chain verifies. The server warns at start when its role owns event, as
// the owner does, and not as the runtime role. Guard runtime_role.
func TestRuntimeRoleCannotEditEvents(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		if engine != store.Postgres {
			t.Skip("SQLite has no roles: the server's process owns its database file")
		}
		ctx := context.Background()
		psql := psqlBin(t)
		admin := testenv.NeedPG(t)
		var r [4]byte
		if _, err := rand.Read(r[:]); err != nil {
			t.Fatal(err)
		}
		role := "baton_rt_" + hex.EncodeToString(r[:])
		// Registered first, so it runs after the database is dropped: a
		// role is the cluster's, and goes once nothing grants it anything.
		t.Cleanup(func() {
			if db, err := sql.Open("pgx", admin); err == nil {
				_, _ = db.ExecContext(context.Background(), `DROP ROLE IF EXISTS "`+role+`"`)
				db.Close()
			}
		})
		owner := testenv.DSN(t, engine)
		st, err := store.Open(ctx, store.Options{Engine: engine, DSN: owner})
		if err != nil {
			t.Fatal(err)
		}
		st.Close()
		script := filepath.Join("..", "..", "scripts", "pg-grant-runtime.sql")
		if out, err := exec.CommandContext(ctx, psql, owner, "-X", "-q", "-v", "runtime="+role, "-f", script).CombinedOutput(); err != nil {
			t.Fatalf("the grant script: %v\n%s", err, out)
		}
		db, err := sql.Open("pgx", owner)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `ALTER ROLE "`+role+`" LOGIN`); err != nil {
			t.Fatal(err)
		}
		db.Close()
		u, err := url.Parse(owner)
		if err != nil {
			t.Fatal(err)
		}
		u.User = url.User(role)
		runtime := u.String()

		var logs lockedBuffer
		w := apitest.New(t, engine, apitest.WithConfig(func(c *config.Config) { c.DatabaseURL = runtime }), apitest.WithLog(&logs))
		if strings.Contains(logs.String(), ownerWarning) {
			t.Errorf("the server warns as the runtime role: %s", logs.String())
		}
		var current string
		if err := w.Store().R.QueryRowContext(ctx, "SELECT current_user").Scan(&current); err != nil || current != role {
			t.Fatalf("the server connects as %q (%v), want %q", current, err, role)
		}
		lead := w.Lead()
		var tk api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"title": "Quillfeather totals drift"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		ws := w.WS(apitest.PA)
		var seq int64
		if err := w.Store().R.QueryRowContext(ctx, "SELECT MAX(seq) FROM event WHERE workspace_id = ?", ws).Scan(&seq); err != nil {
			t.Fatal(err)
		}

		// The runtime role may not change an event itself.
		for _, q := range []string{"UPDATE event SET payload = payload WHERE workspace_id = ? AND seq = ?",
			"DELETE FROM event WHERE workspace_id = ? AND seq = ?"} {
			if _, err := w.Store().W.ExecContext(ctx, q, ws, seq); err == nil || !strings.Contains(err.Error(), "permission denied") {
				t.Errorf("%s as the runtime role: %v; want permission denied", strings.Fields(q)[0], err)
			}
		}
		// The owner's function takes the marker's shape alone.
		var n int64
		if err := w.Store().W.QueryRowContext(ctx, "SELECT baton_redact_event(?, ?, ?)", ws, seq, `{"title":"x"}`).Scan(&n); err == nil {
			t.Errorf("baton_redact_event took a payload that is no marker (%d events)", n)
		}

		// A redaction through the API reaches the events through it.
		target := []any{map[string]any{"object": "ticket", "id": tk.Ticket.Key, "field": "title"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, map[string]any{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		var applied api.RedactionApplyOut
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, map[string]any{"targets": target, "reason": "names a client",
			"as_of_seq": plan.AsOfSeq}).WantStatus(t, http.StatusCreated).JSON(t, &applied)
		var carrying int
		if err := w.Store().R.QueryRowContext(ctx, "SELECT COUNT(*) FROM event WHERE workspace_id = ? AND payload LIKE '%Quillfeather%'", ws).
			Scan(&carrying); err != nil || carrying != 0 || applied.Redaction.Counts.Events == 0 {
			t.Errorf("%d events still carry the title (%v); the redaction counted %d", carrying, err, applied.Redaction.Counts.Events)
		}
		w.Check(t)

		// The owner, which the world connects as by default, is warned.
		var ownerLogs lockedBuffer
		apitest.New(t, engine, apitest.WithLog(&ownerLogs))
		if !strings.Contains(ownerLogs.String(), ownerWarning) {
			t.Errorf("the server does not warn as the owner of event: %s", ownerLogs.String())
		}
	})
}
