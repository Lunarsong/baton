package apitest_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/app"
	"baton/internal/check"
	"baton/internal/store"
	"baton/internal/testenv"
)

// auditVerify runs app.AuditVerify on a read-only open of the world's
// database, beside its running server, and checks that it ran every
// stream, with its head, and every check but the chain's.
func auditVerify(t *testing.T, w *apitest.World) *app.AuditReport {
	t.Helper()
	ctx := context.Background()
	st := w.OpenReadOnly(t)
	r, err := app.AuditVerify(ctx, st)
	if err != nil {
		t.Fatalf("app.AuditVerify: %v", err)
	}
	streams, err := check.Streams(ctx, w.Store().R)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Streams) != len(streams) {
		t.Fatalf("app.AuditVerify verified %d streams of %d", len(r.Streams), len(streams))
	}
	for i, s := range r.Streams {
		if s.ID != streams[i] {
			t.Fatalf("stream %d is %d, want %d: the instance first, then the workspaces by id", i, s.ID, streams[i])
		}
		if s.Err != nil {
			continue
		}
		seq, hash, err := store.StreamHead(ctx, w.Store().R, s.ID)
		if err != nil {
			t.Fatal(err)
		}
		if s.Events != seq || s.HeadHash != hash || hash == "" {
			t.Errorf("%s: %d events, head %s; the stream's head is %d, %s", s.Name, s.Events, s.HeadHash, seq, hash)
		}
	}
	var want []string
	for _, c := range app.AuditChecks() {
		if c.Group != check.GroupChain {
			want = append(want, c.Name)
		}
	}
	var got []string
	for _, c := range r.Checks {
		got = append(got, c.Name)
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("app.AuditVerify ran the checks\n%s\nwant every check but the chain's\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	return r
}

// TestAuditVerifyRunsEveryCheck (R115a, ruling 8):
// baton audit verify's report, on a read-only open beside a running
// server, verifies every stream with its head's hash and runs the
// foundation's and every module's checks, each module's among them, and
// all pass; a proposal row whose params no longer match its
// proposal.created then fails the proposal replay, and only it.
func TestAuditVerifyRunsEveryCheck(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.NewReal(t, engine)
		coord := w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "propose"))
		w.Agent("impl-1", "box-a", "implementer")
		coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:propose:audit", "operation": "member.update",
			"params": map[string]string{"handle": "impl-1"}, "body": map[string]any{"expected_version": 1, "roles": []string{"implementer", "reviewer"}},
			"reason": "impl-1 reviews too."}).WantStatus(t, http.StatusCreated)

		r := auditVerify(t, w)
		if !r.OK() {
			for _, s := range r.Streams {
				if s.Err != nil {
					t.Errorf("%s: %v", s.Name, s.Err)
				}
			}
			for _, c := range r.Checks {
				if c.Err != nil {
					t.Errorf("%s: %v", c.Name, c.Err)
				}
			}
			t.Fatal("a fresh world does not verify")
		}
		groups := map[string]bool{}
		for _, c := range r.Checks {
			groups[c.Group] = true
		}
		for _, m := range app.Modules() {
			if len(m.Checks) > 0 && !groups[m.Checks[0].Group] {
				t.Errorf("no check of the %s module ran", m.Name)
			}
		}
		var names []string
		for _, s := range r.Streams {
			names = append(names, s.Name)
		}
		if len(names) < 3 || names[0] != "instance" || !strings.Contains(strings.Join(names, ","), apitest.PA+","+apitest.PB) {
			t.Errorf("the streams verified are %v, want the instance's first, then PA's and PB's among the workspaces'", names)
		}

		if _, err := w.Store().W.ExecContext(context.Background(), `UPDATE proposal SET params = ? WHERE workspace_id = ? AND number = 1`,
			`{"handle":"lead","ws":"PA"}`, w.WS(apitest.PA)); err != nil {
			t.Fatal(err)
		}
		r = auditVerify(t, w)
		var failed []string
		for _, s := range r.Streams {
			if s.Err != nil {
				failed = append(failed, s.Name+": "+s.Err.Error())
			}
		}
		for _, c := range r.Checks {
			if c.Err != nil {
				failed = append(failed, c.Name+": "+c.Err.Error())
			}
		}
		if r.OK() || len(failed) != 1 || !strings.Contains(failed[0], "rebuild") || !strings.Contains(failed[0], "params") {
			t.Fatalf("after editing the proposal's params, the failures are %q; want the proposal replay alone, naming params", failed)
		}
	})
}
