package identity_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// lockedBuffer is the server's log, written from its goroutines.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// TestExtensionNeedsProof (R202 F1), the review's probe: a host at another
// address claims an enrolled host's install id and label.
//   - Its request without proof, with another agent's connection token, with
//     the token of the same agent's connection on another host, or with a
//     token that is no one's, is refused 409 install_id_in_use when made,
//     and writes no request.
//   - The enrolled host's own request, with its token, shows the connection
//     extended and is approved. Picked up with replace from another address
//     of the subnet without the token, or with another connection's, it is
//     refused 409 install_id_in_use and nothing is revoked; with the token,
//     it gets a new one and the old one is refused.
//   - No token sent as proof is in any stored row or log line.
func TestExtensionNeedsProof(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		logs := &lockedBuffer{}
		w := realWorld(t, engine, apitest.WithLog(logs))
		lead := w.Lead()
		d := newDevice(1, "box-k")
		ask(t, w, d, askBody(d, "coord-1", true, map[string]string{apitest.PA: "coordinator"}))
		approve(t, lead, d, body{"confirm": newTicks}).WantStatus(t, http.StatusOK)
		var first api.ConnectionEnrollOut
		pickup(w, d).WantStatus(t, http.StatusCreated).JSON(t, &first)
		o := newDevice(2, "box-o")
		ask(t, w, o, askBody(o, "coord-2", true, map[string]string{apitest.PA: "coordinator"}))
		approve(t, lead, o, body{"confirm": newTicks}).WantStatus(t, http.StatusOK)
		var other api.ConnectionEnrollOut
		pickup(w, o).WantStatus(t, http.StatusCreated).JSON(t, &other)
		// coord-1's own connection on box-j, whose token is not box-k's.
		j := newDevice(3, "box-j")
		ask(t, w, j, askBody(j, "coord-1", false, map[string]string{apitest.PA: "coordinator"}))
		approve(t, lead, j, body{"confirm": []string{"existing_agent", "new_address"}}).WantStatus(t, http.StatusOK)
		var sibling api.ConnectionEnrollOut
		pickup(w, j).WantStatus(t, http.StatusCreated).JSON(t, &sibling)

		x := &device{addr: "10.200.9.10", install: d.install, host: "box-k"}
		for _, proof := range []string{"", other.ConnectionToken, sibling.ConnectionToken, "bt_c_" + strings.Repeat("A", 43)} {
			x.proof = proof
			w.Anonymous().From(x.addr).Call("enrolment.request", nil, askBody(x, "coord-1", false, map[string]string{apitest.PB: "implementer"})).
				WantProblem(t, http.StatusConflict, "install_id_in_use")
		}
		if n := count(t, w, "enrolment_request WHERE install_id = ?", d.install); n != 1 {
			t.Errorf("%d requests from the install id, want the first one alone", n)
		}

		e := &device{addr: d.addr, install: d.install, host: "box-k", proof: first.ConnectionToken}
		ask(t, w, e, askBody(e, "coord-1", false, map[string]string{apitest.PB: "implementer"}))
		v := card(t, lead, e.out.Request.ID)
		if v.Extends == nil || v.Extends.ID != first.Connection.ID {
			t.Fatalf("card: extends %+v, want %s", v.Extends, first.Connection.ID)
		}
		ticks := []string{"existing_agent"}
		if !v.AddressSeen {
			ticks = append(ticks, "new_address")
		}
		approve(t, lead, e, body{"confirm": ticks}).WantStatus(t, http.StatusOK)

		replace := func(addr, proof string) *apitest.Response {
			b := body{"install_id": e.install, "host_label": e.host, "client_version": "1.0.0", "replace": true}
			if proof != "" {
				b["proof"] = proof
			}
			return w.Token(e.out.RequestCode).From(addr).Call("connection.enroll", nil, b)
		}
		for _, proof := range []string{"", other.ConnectionToken, sibling.ConnectionToken} {
			replace("10.200.1.11", proof).WantProblem(t, http.StatusConflict, "install_id_in_use")
		}
		if n := count(t, w, "credential WHERE connection_id = ? AND kind = 'connection_token' AND revoked_at IS NULL", first.Connection.ID); n != 1 {
			t.Errorf("after the refused pickups: %d live tokens of the connection, want its own", n)
		}
		var got api.ConnectionEnrollOut
		replace(d.addr, first.ConnectionToken).WantStatus(t, http.StatusCreated).JSON(t, &got)
		if !got.Extended || got.ConnectionToken == "" || got.Connection.ID != first.Connection.ID {
			t.Errorf("pickup: extended %v, token sent %v, connection %s", got.Extended, got.ConnectionToken != "", got.Connection.ID)
		}
		start := func(token string) int {
			return w.Token(token).From(d.addr).Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PB: "implementer"},
				"install_id": d.install, "host_label": d.host, "client_version": "1.0.0"}).Status
		}
		if s := start(first.ConnectionToken); s != http.StatusUnauthorized {
			t.Errorf("the replaced token's session.start: %d, want 401", s)
		}
		if s := start(got.ConnectionToken); s != http.StatusCreated {
			t.Errorf("the new token's session.start in PB: %d, want 201", s)
		}

		log := logs.String()
		t.Logf("server log: %d bytes", len(log))
		for name, tok := range map[string]string{"the host's": first.ConnectionToken, "another connection's": other.ConnectionToken} {
			if tb := tablesHolding(t, w, engine, tok); len(tb) > 0 {
				t.Errorf("%s token, sent as proof, is stored in %v", name, tb)
			}
			if strings.Contains(log, tok) {
				t.Errorf("%s token, sent as proof, is in the server's log", name)
			}
		}
	})
}

// TestProofHonoursTheBinding (R205), the review's probe P3: the enrolled
// host's own token, sent as proof from an address its connection's binding
// refuses (a token copied off the host), proves nothing.
//   - The request from there is refused 409 install_id_in_use, in the words
//     a request without proof gets, and writes no request. From another
//     address of the host's subnet it is taken.
//   - A replacing pickup from there, of a request that came from there (as
//     one taken before this rule did), is refused 409 install_id_in_use,
//     and nothing is revoked.
//   - A connection whose binding is off takes its token as proof from any
//     address, at the request and at the replacing pickup.
func TestProofHonoursTheBinding(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		d := newDevice(1, "box-k")
		ask(t, w, d, askBody(d, "coord-1", true, map[string]string{apitest.PA: "coordinator"}))
		approve(t, lead, d, body{"confirm": newTicks}).WantStatus(t, http.StatusOK)
		var first api.ConnectionEnrollOut
		pickup(w, d).WantStatus(t, http.StatusCreated).JSON(t, &first)
		request := func(x *device) *apitest.Response {
			return w.Anonymous().From(x.addr).Call("enrolment.request", nil, askBody(x, "coord-1", false, map[string]string{apitest.PB: "implementer"}))
		}
		x := &device{addr: "10.200.9.10", install: d.install, host: "box-k"}
		none := request(x).WantProblem(t, http.StatusConflict, "install_id_in_use")
		x.proof = first.ConnectionToken
		copied := request(x).WantProblem(t, http.StatusConflict, "install_id_in_use")
		if copied.Detail != none.Detail || copied.Fix != none.Fix {
			t.Errorf("the copied token's refusal is not a refusal without proof:\n%s %s\n%s %s", copied.Detail, copied.Fix, none.Detail, none.Fix)
		}
		if n := count(t, w, "enrolment_request WHERE install_id = ?", d.install); n != 1 {
			t.Errorf("%d requests from the install id, want the first one alone", n)
		}

		e := &device{addr: "10.200.1.11", install: d.install, host: "box-k", proof: first.ConnectionToken}
		ask(t, w, e, askBody(e, "coord-1", false, map[string]string{apitest.PB: "implementer"}))
		exec(t, w, "UPDATE enrolment_request SET client_address = ? WHERE id = ?", x.addr, e.out.Request.ID)
		v := card(t, lead, e.out.Request.ID)
		if v.Extends == nil || v.Extends.ID != first.Connection.ID {
			t.Fatalf("card: extends %+v, want %s", v.Extends, first.Connection.ID)
		}
		ticks := []string{"existing_agent"}
		if !v.AddressSeen {
			ticks = append(ticks, "new_address")
		}
		approve(t, lead, e, body{"confirm": ticks}).WantStatus(t, http.StatusOK)
		w.Token(e.out.RequestCode).From(x.addr).Call("connection.enroll", nil, body{"install_id": e.install, "host_label": e.host,
			"client_version": "1.0.0", "replace": true, "proof": first.ConnectionToken}).WantProblem(t, http.StatusConflict, "install_id_in_use")
		if n := count(t, w, "credential WHERE connection_id = ? AND kind = 'connection_token' AND revoked_at IS NULL", first.Connection.ID); n != 1 {
			t.Errorf("after the refused pickup: %d live tokens of the connection, want its own", n)
		}

		f := newDevice(4, "box-f")
		b := askBody(f, "coord-4", true, map[string]string{apitest.PA: "coordinator"})
		b["address_binding"] = "off"
		ask(t, w, f, b)
		approve(t, lead, f, body{"confirm": []string{"new_address", "new_agent", "binding_off"}}).WantStatus(t, http.StatusOK)
		var free api.ConnectionEnrollOut
		pickup(w, f).WantStatus(t, http.StatusCreated).JSON(t, &free)
		y := &device{addr: "10.200.9.20", install: f.install, host: "box-f", proof: free.ConnectionToken}
		ask(t, w, y, askBody(y, "coord-4", false, map[string]string{apitest.PB: "implementer"}))
		v = card(t, lead, y.out.Request.ID)
		if v.Extends == nil || v.Extends.ID != free.Connection.ID {
			t.Fatalf("binding off: card extends %+v, want %s", v.Extends, free.Connection.ID)
		}
		ticks = []string{"existing_agent", "binding_off"}
		if !v.AddressSeen {
			ticks = append(ticks, "new_address")
		}
		approve(t, lead, y, body{"confirm": ticks}).WantStatus(t, http.StatusOK)
		var got api.ConnectionEnrollOut
		w.Token(y.out.RequestCode).From(y.addr).Call("connection.enroll", nil, body{"install_id": y.install, "host_label": y.host,
			"client_version": "1.0.0", "replace": true, "proof": free.ConnectionToken}).WantStatus(t, http.StatusCreated).JSON(t, &got)
		if got.ConnectionToken == "" || got.Connection.ID != free.Connection.ID {
			t.Errorf("binding off: pickup token sent %v, connection %s, want a new token for %s", got.ConnectionToken != "", got.Connection.ID, free.Connection.ID)
		}
	})
}

// tablesHolding lists the tables with a row holding s in any column.
func tablesHolding(t *testing.T, w *apitest.World, engine store.Engine, s string) []string {
	t.Helper()
	ctx := context.Background()
	q := w.Store().R
	query := "SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'"
	if engine == store.Postgres {
		query = "SELECT table_name FROM information_schema.tables WHERE table_schema = current_schema()"
	}
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, n)
	}
	rows.Close()
	if len(tables) < 20 {
		t.Fatalf("read %d tables", len(tables))
	}
	var out []string
	for _, tb := range tables {
		rs, err := q.QueryContext(ctx, "SELECT * FROM "+tb)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rs.Columns()
		found := false
		for rs.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rs.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			for _, v := range vals {
				if b, ok := v.([]byte); ok {
					v = string(b)
				}
				if strings.Contains(fmt.Sprint(v), s) {
					found = true
				}
			}
		}
		rs.Close()
		if found {
			out = append(out, tb)
		}
	}
	return out
}
