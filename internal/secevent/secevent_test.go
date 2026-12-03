package secevent_test

import (
	"context"
	"net/http"
	"net/netip"
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/secevent"
	"baton/internal/store"
	"baton/internal/testenv"
)

func rows(t testing.TB, st *store.Store, where string, args ...any) []secevent.Bucket {
	t.Helper()
	rs, err := st.R.QueryContext(context.Background(), `SELECT minute, credential_id, actor_id, address, code, rule_id, count, first_at, last_at
		FROM security_event WHERE `+where+` ORDER BY bucket`, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var out []secevent.Bucket
	for rs.Next() {
		var b secevent.Bucket
		if err := rs.Scan(&b.Minute, &b.CredentialID, &b.ActorID, &b.Address, &b.Code, &b.RuleID, &b.Count, &b.FirstAt, &b.LastAt); err != nil {
			t.Fatal(err)
		}
		out = append(out, b)
	}
	return out
}

// TestStreamAggregatesPerMinute: refusals of one code, by one credential
// (or one attempted handle), from one address, in one minute share a row
// whose count, first and last times add up across flushes; another minute,
// address, code or rule is another row; rows older than 90 days go at the
// next flush.
func TestStreamAggregatesPerMinute(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		st := testenv.Open(t, engine)
		fake := clock.NewFake(clock.TestEpoch)
		s := secevent.New(st, fake)
		ctx := context.Background()
		addr := netip.MustParseAddr("192.0.2.7")
		actor := &core.Actor{ID: "p_1", CredentialID: "cr_1", Handle: "impl-1"}
		s.Record(ctx, core.SecEvent{Code: "human_only", Actor: actor, Addr: addr})
		fake.Advance(10 * time.Second)
		s.Record(ctx, core.SecEvent{Code: "human_only", Actor: actor, Addr: addr})
		s.Record(ctx, core.SecEvent{Code: "unauthenticated", AttemptedHandle: "lead", Addr: addr})
		s.Record(ctx, core.SecEvent{Code: "unauthenticated", AttemptedHandle: "lead", Addr: addr})
		s.Record(ctx, core.SecEvent{Code: "redaction_lint", RuleID: "email", Actor: actor, Addr: addr})
		s.Record(ctx, core.SecEvent{Code: "redaction_lint", RuleID: "token-baton", Actor: actor, Addr: addr})
		if got := len(s.Pending()); got != 4 {
			t.Fatalf("%d pending buckets, want 4", got)
		}
		if err := s.Flush(ctx); err != nil {
			t.Fatal(err)
		}
		if len(s.Pending()) != 0 {
			t.Error("buckets remain after a flush")
		}
		got := rows(t, st, "code = 'human_only'")
		if len(got) != 1 || got[0].Count != 2 || got[0].CredentialID != "cr_1" || got[0].ActorID != "p_1" || got[0].Address != "192.0.2.7" ||
			got[0].FirstAt != clock.TestEpoch || got[0].LastAt != clock.TestEpoch+10000 || got[0].Minute != clock.TestEpoch {
			t.Errorf("human_only rows %+v", got)
		}
		if got := rows(t, st, "code = 'unauthenticated' AND bucket LIKE '%handle:lead%'"); len(got) != 1 || got[0].Count != 2 {
			t.Errorf("failed sign-ins %+v", got)
		}
		if got := rows(t, st, "code = 'redaction_lint'"); len(got) != 2 {
			t.Errorf("lint rows %+v, want one per rule", got)
		}
		// The same bucket in a later flush adds to its row.
		fake.Advance(20 * time.Second)
		s.Record(ctx, core.SecEvent{Code: "human_only", Actor: actor, Addr: addr})
		if err := s.Flush(ctx); err != nil {
			t.Fatal(err)
		}
		if got := rows(t, st, "code = 'human_only'"); len(got) != 1 || got[0].Count != 3 || got[0].LastAt != clock.TestEpoch+30000 {
			t.Errorf("after a second flush: %+v", got)
		}
		// Another minute is another row.
		fake.Advance(time.Minute)
		s.Record(ctx, core.SecEvent{Code: "human_only", Actor: actor, Addr: addr})
		if err := s.Flush(ctx); err != nil {
			t.Fatal(err)
		}
		if got := rows(t, st, "code = 'human_only'"); len(got) != 2 {
			t.Errorf("two minutes give %d rows", len(got))
		}
		// 90 days on, the old rows go.
		fake.Advance(secevent.Keep)
		s.Record(ctx, core.SecEvent{Code: "csrf_failed", Addr: addr})
		if err := s.Flush(ctx); err != nil {
			t.Fatal(err)
		}
		if got := rows(t, st, "1 = 1"); len(got) != 1 || got[0].Code != "csrf_failed" {
			t.Errorf("after 90 days: %+v", got)
		}
	})
}

// TestRefusalsRecordedAsSecurityEvents: each refusal is recorded once, by
// whoever made it, in the security-event stream: a failed sign-in with the
// handle tried, a cookie write without its CSRF token, a token used from
// another address, a floor operation tried with a token, a missing scope,
// and a lint refusal by rule id, never its text (guard sec_events). A
// handle that names no actor is recorded as core.UnknownHandle, never
// as typed, since it is often a password.
func TestRefusalsRecordedAsSecurityEvents(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.NewReal(t, engine)
		a := w.Agent("impl-1", "box-a", "implementer")
		ro := w.Agent("impl-2", "box-b", "implementer", apitest.WithScopes("read"))
		for i := 0; i < 2; i++ {
			w.Anonymous().From("198.51.100.9").Call("auth.login", nil, map[string]any{"handle": "lead", "password": "not the password"}).
				WantProblem(t, 401, "unauthenticated")
		}
		var s struct {
			Person struct{ Version int64 } `json:"person"`
		}
		w.Lead().Call("auth.session", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
		w.Lead().WithCSRF("").Call("me.update", nil, map[string]any{"expected_version": s.Person.Version, "theme": "light"}).
			WantProblem(t, 403, "csrf_failed")
		a.From("10.99.0.1").Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantProblem(t, 403, "connection_mismatch")
		a.Call("agent.create", nil, map[string]any{"handle": "impl-9"}).WantProblem(t, 403, "human_only")
		ro.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"title": "Checkout flow", "idempotency_key": "PA:sec:1"}).
			WantProblem(t, 403, "scope_missing")
		a.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"title": "Checkout flow logs in /home/builder/checkout",
			"idempotency_key": "PA:sec:2"}).WantProblem(t, 422, "redaction_lint")

		// A refusal an identity handler builds: an admin of PA alone
		// revoking a session that spans PB.
		span := w.Agent("rev-1", "box-c", "reviewer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		dev := w.Human("dev-1", apitest.Admin, apitest.PA)
		dev.Call("session.revoke", apitest.P{"id": span.SessionID}, map[string]any{"reason": "Left running"}).WantProblem(t, 403, "access_required")
		// Throttled sign-ins are recorded too; a handle that names no
		// actor as core.UnknownHandle.
		for i := 0; i < 6; i++ {
			w.Anonymous().From("198.51.100.20").Call("auth.login", nil, map[string]any{"handle": "nobody", "password": "not the password"}).
				WantProblem(t, 401, "unauthenticated")
		}
		w.Anonymous().From("198.51.100.20").Call("auth.login", nil, map[string]any{"handle": "nobody", "password": "not the password"}).
			WantProblem(t, 429, "rate_limited")

		w.RunJob(t, "secevent.flush")
		st := w.Store()
		if got := rows(t, st, "code = 'access_required' AND actor_id = ?", w.ActorID("dev-1")); len(got) != 1 {
			t.Errorf("the handler's access_required: %+v, want one row", got)
		}
		if got := rows(t, st, "code = 'rate_limited' AND bucket LIKE ?", "%handle:"+core.UnknownHandle+"%"); len(got) != 1 {
			t.Errorf("the throttled sign-in: %+v, want one row", got)
		}
		if got := rows(t, st, "bucket LIKE '%nobody%'"); len(got) != 0 {
			t.Errorf("a handle naming no actor was stored: %+v", got)
		}
		if got := rows(t, st, "code = 'unauthenticated' AND bucket LIKE '%handle:lead%'"); len(got) != 1 || got[0].Count != 2 ||
			got[0].Address != "198.51.100.9" {
			t.Errorf("failed sign-ins %+v, want one row counting 2 from 198.51.100.9", got)
		}
		lead := w.ActorID(apitest.LeadHandle)
		for _, c := range []struct {
			code, who string
		}{{"csrf_failed", lead}, {"connection_mismatch", w.ActorID("impl-1")}, {"human_only", w.ActorID("impl-1")},
			{"scope_missing", w.ActorID("impl-2")}} {
			if got := rows(t, st, "code = ? AND actor_id = ?", c.code, c.who); len(got) != 1 || got[0].Count != 1 {
				t.Errorf("%s by %s: %+v, want one row counting 1", c.code, c.who, got)
			}
		}
		// The path matches home-path and user-name: one row per rule.
		if got := rows(t, st, "code = 'redaction_lint'"); len(got) != 2 || got[0].RuleID != "home-path" || got[1].RuleID != "user-name" ||
			got[0].CredentialID != a.CredentialID || got[0].Count != 1 {
			t.Errorf("lint refusal rows %+v, want one for each of home-path and user-name", got)
		}
		var leaked int
		if err := st.R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM security_event WHERE bucket LIKE '%builder%'").Scan(&leaked); err != nil || leaked != 0 {
			t.Errorf("the lint's text reached the stream: %d %v", leaked, err)
		}
	})
}

// TestSecurityEventsFlushedAtShutdown: what the stream holds when the
// server stops is written before the store closes.
func TestSecurityEventsFlushedAtShutdown(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		for i := 0; i < 3; i++ {
			w.Anonymous().Call("auth.login", nil, map[string]any{"handle": "nobody", "password": "not the password"}).
				WantProblem(t, 401, "unauthenticated")
		}
		dsn := w.Store().DSN()
		if err := w.App.Close(); err != nil {
			t.Fatal(err)
		}
		st, err := store.Open(context.Background(), store.Options{Engine: engine, DSN: dsn, ReadOnly: true})
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		if got := rows(t, st, "code = 'unauthenticated' AND bucket LIKE ?", "%handle:"+core.UnknownHandle+"%"); len(got) != 1 || got[0].Count != 3 {
			t.Errorf("after shutdown: %+v, want one row counting 3", got)
		}
	})
}

// TestOverflowWritten: past MaxBuckets, a refusal that would open a bucket
// is counted in its minute's overflow bucket for its code, with no
// credential, handle or address, and that bucket reaches the table, so an
// operator sees that events were lost; a refusal of a bucket already held
// still counts there (guard sec_overflow; finding
// security-secevent-drop-on-flood).
func TestOverflowWritten(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		old := secevent.MaxBuckets
		secevent.MaxBuckets = 3
		t.Cleanup(func() { secevent.MaxBuckets = old })
		st := testenv.Open(t, engine)
		s := secevent.New(st, clock.NewFake(clock.TestEpoch))
		ctx := context.Background()
		for i := 0; i < 10; i++ {
			s.Record(ctx, core.SecEvent{Code: "unauthenticated", AttemptedHandle: core.UnknownHandle,
				Addr: netip.AddrFrom4([4]byte{198, 51, 100, byte(i)})})
		}
		s.Record(ctx, core.SecEvent{Code: "unauthenticated", AttemptedHandle: core.UnknownHandle, Addr: netip.MustParseAddr("198.51.100.0")})
		if err := s.Flush(ctx); err != nil {
			t.Fatal(err)
		}
		if got := rows(t, st, "bucket LIKE ?", "%|"+secevent.Overflow+"|%"); len(got) != 1 || got[0].Count != 7 || got[0].Address != "" ||
			got[0].Code != "unauthenticated" || got[0].CredentialID != "" {
			t.Errorf("overflow rows %+v; want one counting the 7 refusals past the cap", got)
		}
		if got := rows(t, st, "address = '198.51.100.0'"); len(got) != 1 || got[0].Count != 2 {
			t.Errorf("the first address's row %+v; want it to count 2", got)
		}
		if s.Dropped() != 7 {
			t.Errorf("Dropped() %d; want 7", s.Dropped())
		}
	})
}
