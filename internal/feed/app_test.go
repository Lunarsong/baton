package feed_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/feed"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// event.read as baton serve builds it: the app with every module, the real
// identifier, the HTTP layer, the ticket package's writes and the identity
// package's session.end and connection.revoke. The feed is the app's own module,
// held by the test so it can see when a poll waits. A part whose operation
// another work package has not bound yet is skipped, and says so.
func TestEventReadThroughApp(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		fd := feed.New()
		w := apitest.New(t, eng, apitest.WithModule(fd.Module(), "feed"))
		lead := w.Lead()
		polls := newPollSet(t, w)

		t.Run("attribution", func(t *testing.T) {
			// One agent on two connections: each event names the connection and
			// session that wrote it (the demo's steps 8 to 11).
			boxA := w.Agent("impl-1", "box-a", "implementer")
			boxB := w.Agent("impl-1", "box-b", "implementer")
			after := headOf(t, boxA, "PA")
			got := polls.open(boxA, "PA", fmt.Sprintf("after=%d&wait=10", after))
			waitFor(t, "box-a's poll to wait", func() bool { return fd.OpenPolls(boxA.CredentialID) == 1 })
			r := boxB.Call("ticket.create", apitest.P{"ws": "PA"}, map[string]any{
				"idempotency_key": "PA:feed:checkout", "title": "Checkout flow: wrong total"}).WantStatus(t, http.StatusCreated)
			var created api.TicketCreateOut
			r.JSON(t, &created)
			res := within(t, 2*time.Second, "box-a's poll after box-b's create", got)
			page := res.page(t, http.StatusOK)
			if len(page.Events) != 1 {
				t.Fatalf("the poll woke with %d events: %s", len(page.Events), res.body)
			}
			e := page.Events[0]
			want := api.Actor{Handle: "impl-1", Kind: "agent", Credential: "session_token", Role: "implementer",
				HostLabel: "box-b", Session: boxB.SessionID}
			if e.Type != "ticket.created" || e.Object != created.Ticket.Key || !reflect.DeepEqual(e.Actor, want) || e.Seq != after+1 {
				t.Fatalf("the poll woke with %+v; want ticket.created on %s by %+v", e, created.Ticket.Key, want)
			}
			if page.HeadSeq != e.Seq || page.NextAfter != e.Seq || page.Epoch == "" {
				t.Fatalf("head_seq %d, next_after %d, epoch %q after event %d", page.HeadSeq, page.NextAfter, page.Epoch, e.Seq)
			}
			v := int64(1)
			boxA.Call("ticket.update", apitest.P{"key": created.Ticket.Key}, api.TicketUpdateBody{
				ExpectedVersion: &v, Title: "Checkout flow: wrong total with a gift card"}).WantStatus(t, http.StatusOK)
			var p api.EventReadOut
			boxB.Call("event.read", apitest.P{"ws": "PA", "ticket": created.Ticket.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &p)
			var lines []string
			for _, e := range p.Events {
				lines = append(lines, fmt.Sprintf("%s by %s (%s) on %s, session %s", e.Type, e.Actor.Handle, e.Actor.Role, e.Actor.HostLabel, e.Actor.Session))
			}
			wantLines := []string{
				fmt.Sprintf("ticket.created by impl-1 (implementer) on box-b, session %s", boxB.SessionID),
				fmt.Sprintf("ticket.updated by impl-1 (implementer) on box-a, session %s", boxA.SessionID),
			}
			if strings.Join(lines, "\n") != strings.Join(wantLines, "\n") {
				t.Fatalf("attribution:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(wantLines, "\n"))
			}
		})

		t.Run("reported_host_label", func(t *testing.T) {
			// A human CLI session, started with a personal token, reports
			// its own host label; its events say so even in compact form
			// ("lead via token on box-d", appendix A3).
			for _, op := range []string{"token.create", "session.start"} {
				if !w.Built(op) {
					t.Fatalf("%s is not bound; every slice 1 operation is", op)
				}
			}
			var tok api.TokenCreateOut
			lead.Call("token.create", nil, map[string]any{"label": "laptop CLI", "workspaces": []string{"PA"},
				"scopes": []string{"read", "write"}, "expires_in_days": 30}).WantStatus(t, success(t, w, "token.create")).JSON(t, &tok)
			var s api.SessionStartOut
			w.Token(tok.PersonalToken).Call("session.start", nil, map[string]any{"acting_roles": map[string]string{"PA": "owner"},
				"install_id": "01JA6Z3E4M7Q8R2S5T6V7W8X9Y", "host_label": "box-d", "client_version": "1.0.0"}).
				WantStatus(t, success(t, w, "session.start")).JSON(t, &s)
			cli := w.Token(s.SessionToken)
			var created api.TicketCreateOut
			cli.Call("ticket.create", apitest.P{"ws": "PA"}, map[string]any{"idempotency_key": "PA:feed:docs", "title": "Docs: checkout flow"}).
				WantStatus(t, http.StatusCreated).JSON(t, &created)
			var p api.EventReadOut
			cli.Call("event.read", apitest.P{"ws": "PA", "ticket": created.Ticket.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &p)
			want := api.Actor{Handle: apitest.LeadHandle, Kind: "human", Credential: "session_token", Role: "owner",
				HostLabel: "box-d", HostLabelReported: true, Session: s.Session.ID}
			if len(p.Events) != 1 || !reflect.DeepEqual(p.Events[0].Actor, want) {
				t.Fatalf("the event's compact actor: %+v; want %+v", p.Events, want)
			}
		})

		t.Run("session_end_closes_poll", func(t *testing.T) {
			if !w.Built("session.end") {
				t.Fatal("session.end is not bound; every slice 1 operation is")
			}
			a := w.Agent("impl-2", "box-c", "implementer")
			got := polls.open(a, "PA", fmt.Sprintf("after=%d&wait=10", headOf(t, a, "PA")))
			waitFor(t, "the poll to wait", func() bool { return fd.OpenPolls(a.CredentialID) == 1 })
			t0 := time.Now()
			a.Call("session.end", apitest.P{"id": a.SessionID}, map[string]any{}).WantStatus(t, http.StatusOK)
			res := within(t, 3*time.Second, "the poll after session.end", got)
			p := res.problem(t, http.StatusUnauthorized, problem.CodeSessionEnded)
			if p.Extra["end_reason"] != "ended" {
				t.Fatalf("end_reason %v, want ended: %s", p.Extra["end_reason"], res.body)
			}
			if d := res.at.Sub(t0); d > time.Second {
				t.Fatalf("the poll closed %s after session.end returned, over 1 s", d)
			}
		})

		t.Run("connection_revoke_closes_polls", func(t *testing.T) {
			if !w.Built("connection.revoke") {
				t.Fatal("connection.revoke is not bound; every slice 1 operation is")
			}
			a := w.Agent("impl-3", "box-d", "implementer")
			after := fmt.Sprintf("after=%d&wait=10", headOf(t, a, "PA"))
			bySession, byConnection := polls.open(a, "PA", after), polls.open(a.Connection(), "PA", after)
			waitFor(t, "both polls to wait", func() bool {
				return fd.OpenPolls(a.CredentialID) == 1 && fd.OpenPolls(a.Connection().CredentialID) == 1
			})
			t0 := time.Now()
			lead.Call("connection.revoke", apitest.P{"id": a.ConnectionID}, map[string]any{"reason": "Connection retired"}).WantStatus(t, http.StatusOK)
			for _, c := range []struct {
				name, code, reason string
				got                <-chan httpResult
			}{
				{"the session token's poll", problem.CodeSessionEnded, "connection_revoked", bySession},
				{"the connection token's poll", problem.CodeTokenRevoked, "", byConnection},
			} {
				res := within(t, 3*time.Second, c.name, c.got)
				p := res.problem(t, http.StatusUnauthorized, c.code)
				if c.reason != "" && p.Extra["end_reason"] != c.reason {
					t.Fatalf("%s: end_reason %v, want %s", c.name, p.Extra["end_reason"], c.reason)
				}
				if d := res.at.Sub(t0); d > time.Second {
					t.Fatalf("%s closed %s after connection.revoke returned, over 1 s", c.name, d)
				}
			}
		})

		t.Run("admin_revoke_narrows_polls", func(t *testing.T) {
			// An admin of PA alone revokes a connection that also lists PB: PA
			// leaves the connection's tokens and its sessions' acting roles,
			// and the rest lives on (A3). Polls on PA close within 1 s with
			// the 404 an unknown key gets; PB still reads.
			if !w.Built("connection.revoke") {
				t.Fatal("connection.revoke is not bound; every slice 1 operation is")
			}
			a := w.Agent("impl-5", "box-f", "implementer", apitest.OnWorkspaces("PA", "PB"))
			admin := w.Human("dev-admin", apitest.Admin, "PA")
			after := fmt.Sprintf("after=%d&wait=10", headOf(t, a, "PA"))
			bySession, byConnection := polls.open(a, "PA", after), polls.open(a.Connection(), "PA", after)
			waitFor(t, "both polls to wait", func() bool {
				return fd.OpenPolls(a.CredentialID) == 1 && fd.OpenPolls(a.Connection().CredentialID) == 1
			})
			t0 := time.Now()
			admin.Call("connection.revoke", apitest.P{"id": a.ConnectionID}, map[string]any{"reason": "Leaves Project A"}).WantStatus(t, http.StatusOK)
			unknown := a.Call("event.read", apitest.P{"ws": "ZZ"}, nil)
			for _, c := range []struct {
				name string
				got  <-chan httpResult
			}{{"the session token's poll", bySession}, {"the connection token's poll", byConnection}} {
				res := within(t, 3*time.Second, c.name, c.got)
				res.problem(t, http.StatusNotFound, problem.CodeNotFound)
				if string(res.body) != strings.ReplaceAll(string(unknown.Body), "ZZ", "PA") {
					t.Fatalf("%s: %s\nunknown key: %s", c.name, res.body, unknown.Body)
				}
				if d := res.at.Sub(t0); d > time.Second {
					t.Fatalf("%s closed %s after connection.revoke returned, over 1 s", c.name, d)
				}
			}
			a.Call("event.read", apitest.P{"ws": "PB"}, nil).WantStatus(t, http.StatusOK)
			a.Connection().Call("event.read", apitest.P{"ws": "PB"}, nil).WantStatus(t, http.StatusOK)
		})

		t.Run("fifth_poll", func(t *testing.T) {
			a := w.Agent("impl-4", "box-e", "implementer")
			head := headOf(t, a, "PA")
			for i := 0; i < feed.MaxPollsPerCredential; i++ {
				polls.open(a, "PA", fmt.Sprintf("after=%d&wait=30", head))
			}
			waitFor(t, "four open polls", func() bool { return fd.OpenPolls(a.CredentialID) == feed.MaxPollsPerCredential })
			r := a.Call("event.read", apitest.P{"ws": "PA", "after": fmt.Sprint(head), "wait": "30"}, nil)
			p := r.WantProblem(t, http.StatusTooManyRequests, problem.CodeRateLimited)
			if r.Header.Get("Retry-After") == "" || p.RetryAfterMs <= 0 {
				t.Fatalf("Retry-After %q, retry_after_ms %d: %s", r.Header.Get("Retry-After"), p.RetryAfterMs, r.Body)
			}
		})

		t.Run("out_of_scope", func(t *testing.T) {
			h := w.Human("dev-1", apitest.Member, "PA")
			outside := h.Call("event.read", apitest.P{"ws": "PB"}, nil)
			unknown := h.Call("event.read", apitest.P{"ws": "ZZ"}, nil)
			outside.WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
			if string(outside.Body) != strings.ReplaceAll(string(unknown.Body), "ZZ", "PB") {
				t.Fatalf("outside the scope: %s\nunknown key: %s", outside.Body, unknown.Body)
			}
			h.Call("event.read", apitest.P{"ws": "PA"}, nil).WantStatus(t, http.StatusOK)
		})
	})
}

// success returns the status an operation answers when it succeeds.
func success(t *testing.T, w *apitest.World, op string) int {
	t.Helper()
	spec, ok := w.Registry().Spec(op)
	if !ok {
		t.Fatalf("no operation %s", op)
	}
	return spec.SuccessStatus()
}

// headOf returns a workspace's head_seq, read as c.
func headOf(t *testing.T, c *apitest.Client, ws string) int64 {
	t.Helper()
	var p api.EventReadOut
	c.Call("event.read", apitest.P{"ws": ws, "limit": "1"}, nil).WantStatus(t, http.StatusOK).JSON(t, &p)
	return p.HeadSeq
}

// pollSet sends long-polls in the background, each on its own goroutine,
// and cancels any still open when the test ends, before the world's server
// closes (which waits for them).
type pollSet struct {
	w      *apitest.World
	ctx    context.Context
	client *http.Client
}

func newPollSet(t *testing.T, w *apitest.World) *pollSet {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel) // runs before the world's cleanup, which was registered first
	return &pollSet{w: w, ctx: ctx, client: &http.Client{}}
}

// httpResult is what a background long-poll got, and when.
type httpResult struct {
	status int
	header http.Header
	body   []byte
	err    error
	at     time.Time
}

// open sends GET /v1/workspaces/{ws}/events?query (event.read) as c's
// bearer token, from c's client address, as the harness's own client does.
// It never fails the test itself: it runs off the test's goroutine.
func (s *pollSet) open(c *apitest.Client, ws, query string) <-chan httpResult {
	return s.get(c, "/v1/workspaces/"+ws+"/events?"+query)
}

// get sends GET path as open does.
func (s *pollSet) get(c *apitest.Client, path string) <-chan httpResult {
	ch := make(chan httpResult, 1)
	go func() {
		var r httpResult
		defer func() { r.at = time.Now(); ch <- r }()
		req, err := http.NewRequestWithContext(s.ctx, http.MethodGet, s.w.URL+path, nil)
		if err != nil {
			r.err = err
			return
		}
		req.Header.Set("Authorization", "Bearer "+c.Secret())
		req.Header.Set("Baton-Client", "cli/apitest")
		if c.Addr != "" {
			req.Header.Set("X-Forwarded-For", c.Addr)
		}
		res, err := s.client.Do(req)
		if err != nil {
			r.err = err
			return
		}
		defer res.Body.Close()
		r.status, r.header = res.StatusCode, res.Header
		r.body, r.err = io.ReadAll(res.Body)
	}()
	return ch
}

// page decodes a 200 page, failing the test on anything else.
func (r httpResult) page(t *testing.T, status int) api.EventReadOut {
	t.Helper()
	var p api.EventReadOut
	if r.err != nil || r.status != status || json.Unmarshal(r.body, &p) != nil {
		t.Fatalf("%v: %d %s; want %d and a page", r.err, r.status, r.body, status)
	}
	return p
}

// problem decodes a refusal, failing the test unless it has status and code.
func (r httpResult) problem(t *testing.T, status int, code string) *problem.Problem {
	t.Helper()
	var p problem.Problem
	if r.err != nil || r.status != status || json.Unmarshal(r.body, &p) != nil || p.Code != code {
		t.Fatalf("%v: %d %s; want %d %s", r.err, r.status, r.body, status, code)
	}
	if p.Fix == "" {
		t.Errorf("%s carries no fix: %s", code, r.body)
	}
	return &p
}
