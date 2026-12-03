package identity_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/identity"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestApproveExtendsConnection (BAT-25): a request from the install id a
// live connection of its agent holds names that connection on its card,
// which is not another connection using the label. Its approval refuses
// another label, and any change to the connection's permissions, binding,
// expiry or responsible human, and asks no tick for the decide the request
// asks for. Approved, it adds the workspace to that connection, whose
// scopes stay, and the pickup without replace sends no token.
func TestApproveExtendsConnection(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		d := newDevice(1, "box-k")
		ask(t, w, d, askBody(d, "coord-1", true, map[string]string{apitest.PA: "coordinator"}))
		approve(t, lead, d, body{"confirm": newTicks}).WantStatus(t, http.StatusOK)
		var first api.ConnectionEnrollOut
		pickup(w, d).WantStatus(t, http.StatusCreated).JSON(t, &first)

		// The same directory asks for PB under another label.
		z := &device{addr: d.addr, install: d.install, host: "box-z", proof: first.ConnectionToken}
		ask(t, w, z, askBody(z, "coord-1", false, map[string]string{apitest.PB: "implementer"}))
		if p := approve(t, lead, z, body{"confirm": []string{"existing_agent", "new_address"}}).WantProblem(t, http.StatusBadRequest, "validation_failed"); p.Field != "host_label" {
			t.Errorf("another label: field %q, want host_label", p.Field)
		}

		e := &device{addr: d.addr, install: d.install, host: "box-k", proof: first.ConnectionToken}
		ask(t, w, e, askBody(e, "coord-1", false, map[string]string{apitest.PB: "implementer"}, "read", "write", "decide"))
		v := card(t, lead, e.out.Request.ID)
		if v.Extends == nil || v.Extends.ID != first.Connection.ID || v.Extends.HostLabel != "box-k" || v.LabelInUse {
			t.Fatalf("card: extends %+v, label_in_use %v; want %s on box-k, not in use", v.Extends, v.LabelInUse, first.Connection.ID)
		}
		ticks := []string{"existing_agent"}
		if !v.AddressSeen {
			ticks = append(ticks, "new_address")
		}
		for _, change := range []body{{"scopes": []string{"read"}}, {"address_binding": "exact"}, {"expires_in_days": 30}, {"responsible": "lead"}} {
			change["confirm"] = ticks
			approve(t, lead, e, change).WantProblem(t, http.StatusBadRequest, "validation_failed")
		}
		var out api.EnrolmentApproveOut
		approve(t, lead, e, body{"confirm": ticks}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if !out.Extended || out.Connection.ID != first.Connection.ID {
			t.Errorf("approved: %+v, want extended %s", out, first.Connection.ID)
		}
		if s, ws := one[string](t, w, "SELECT scopes FROM connection WHERE id = ?", first.Connection.ID),
			one[string](t, w, "SELECT workspaces FROM connection WHERE id = ?", first.Connection.ID); s != `["read","write"]` ||
			ws != "["+itoa(int(w.WS(apitest.PA)))+","+itoa(int(w.WS(apitest.PB)))+"]" {
			t.Errorf("connection: scopes %s, workspaces %s", s, ws)
		}
		if n := count(t, w, "connection WHERE revoked_at IS NULL AND agent_id = (SELECT id FROM actor WHERE handle = ?)", "coord-1"); n != 1 {
			t.Errorf("%d live connections of coord-1, want 1", n)
		}
		var got api.ConnectionEnrollOut
		pickup(w, e).WantStatus(t, http.StatusCreated).JSON(t, &got)
		if !got.Extended || got.ConnectionToken != "" || got.Connection.ID != first.Connection.ID {
			t.Errorf("pickup: extended %v, token sent %v, connection %s", got.Extended, got.ConnectionToken != "", got.Connection.ID)
		}
		if g := card(t, lead, e.out.Request.ID).Granted; g == nil || !g.Extended || len(g.Scopes) != 2 {
			t.Errorf("granted: %+v, want extended with the connection's two scopes", g)
		}
	})
}

// TestApproveExtendsHeldPowers (BAT-25): a connection's permissions apply
// in every workspace it holds, so a request extending one that holds
// decide shows it on the card, and its approval is refused 422 without
// the decide tick, naming it, and taken with it.
func TestApproveExtendsHeldPowers(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		d := newDevice(1, "box-k")
		ask(t, w, d, askBody(d, "coord-1", true, map[string]string{apitest.PA: "coordinator"}, "read", "write", "decide"))
		approve(t, lead, d, body{"confirm": append(append([]string(nil), newTicks...), "decide")}).WantStatus(t, http.StatusOK)
		var first api.ConnectionEnrollOut
		pickup(w, d).WantStatus(t, http.StatusCreated).JSON(t, &first)

		e := &device{addr: d.addr, install: d.install, host: "box-k", proof: first.ConnectionToken}
		ask(t, w, e, askBody(e, "coord-1", false, map[string]string{apitest.PB: "implementer"}))
		v := card(t, lead, e.out.Request.ID)
		if v.Extends == nil || !slices.Contains(v.Extends.Scopes, "decide") || len(v.Extends.Scopes) != 3 {
			t.Fatalf("card: extends %+v, want the connection's read, write and decide", v.Extends)
		}
		ticks := []string{"existing_agent"}
		if !v.AddressSeen {
			ticks = append(ticks, "new_address")
		}
		p := approve(t, lead, e, body{"confirm": ticks}).WantProblem(t, http.StatusUnprocessableEntity, "confirmation_required")
		if needed, _ := p.Extra["needed"].([]any); len(needed) != 1 || needed[0] != "decide" || !strings.Contains(p.Detail, "decide") {
			t.Errorf("refusal: needed %v, detail %q; want decide named", p.Extra["needed"], p.Detail)
		}
		if n := count(t, w, "connection WHERE id = ? AND workspaces = ?", first.Connection.ID, "["+itoa(int(w.WS(apitest.PA)))+"]"); n != 1 {
			t.Errorf("refused approval changed the connection's workspaces")
		}
		var out api.EnrolmentApproveOut
		approve(t, lead, e, body{"confirm": append(ticks, "decide")}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if !out.Extended || out.Connection.ID != first.Connection.ID {
			t.Errorf("approved: %+v, want extended %s", out, first.Connection.ID)
		}
	})
}

// TestApproveExtendsBindingOff (R202 F2): a connection's binding applies
// in every workspace it holds, so a request extending one with no address
// binding shows it on the card, and its approval is refused 422 without
// the binding_off tick, naming it, and taken with it.
func TestApproveExtendsBindingOff(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		d := newDevice(1, "box-k")
		b := askBody(d, "coord-1", true, map[string]string{apitest.PA: "coordinator"})
		b["address_binding"] = "off"
		ask(t, w, d, b)
		approve(t, lead, d, body{"confirm": append(append([]string(nil), newTicks...), "binding_off")}).WantStatus(t, http.StatusOK)
		var first api.ConnectionEnrollOut
		pickup(w, d).WantStatus(t, http.StatusCreated).JSON(t, &first)

		e := &device{addr: d.addr, install: d.install, host: "box-k", proof: first.ConnectionToken}
		ask(t, w, e, askBody(e, "coord-1", false, map[string]string{apitest.PB: "implementer"}))
		v := card(t, lead, e.out.Request.ID)
		if v.Extends == nil || v.Extends.AddressBinding != "off" {
			t.Errorf("card: extends %+v, want the connection's binding off", v.Extends)
		}
		ticks := []string{"existing_agent"}
		if !v.AddressSeen {
			ticks = append(ticks, "new_address")
		}
		p := approve(t, lead, e, body{"confirm": ticks}).WantProblem(t, http.StatusUnprocessableEntity, "confirmation_required")
		if needed, _ := p.Extra["needed"].([]any); len(needed) != 1 || needed[0] != "binding_off" {
			t.Errorf("refusal: needed %v; want binding_off", p.Extra["needed"])
		}
		var out api.EnrolmentApproveOut
		approve(t, lead, e, body{"confirm": append(ticks, "binding_off")}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if !out.Extended || out.Connection.ID != first.Connection.ID {
			t.Errorf("approved: %+v, want extended %s", out, first.Connection.ID)
		}
	})
}

// TestApproveExtendsChangedMeanwhile (BAT-25): the approval extends the
// connection only while it is live at the version the approval read; a
// connection changed or revoked between that read and the update is
// refused 409 version_conflict, and nothing is extended.
func TestApproveExtendsChangedMeanwhile(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		d := newDevice(1, "box-k")
		ask(t, w, d, askBody(d, "coord-1", true, map[string]string{apitest.PA: "coordinator"}))
		approve(t, lead, d, body{"confirm": newTicks}).WantStatus(t, http.StatusOK)
		var first api.ConnectionEnrollOut
		pickup(w, d).WantStatus(t, http.StatusCreated).JSON(t, &first)

		e := &device{addr: d.addr, install: d.install, host: "box-k", proof: first.ConnectionToken}
		ask(t, w, e, askBody(e, "coord-1", false, map[string]string{apitest.PB: "implementer"}))
		ticks := []string{"existing_agent"}
		if !card(t, lead, e.out.Request.ID).AddressSeen {
			ticks = append(ticks, "new_address")
		}
		for _, meanwhile := range []string{
			"UPDATE connection SET version = version + 1 WHERE id = ?",
			"UPDATE connection SET revoked_at = 1, revoke_reason = 'revoked', version = version + 1 WHERE id = ?",
		} {
			identity.SetBeforeExtend(t, func(c *core.Cmd) {
				if _, err := c.Tx.ExecContext(c.Ctx, meanwhile, first.Connection.ID); err != nil {
					t.Errorf("meanwhile: %v", err)
				}
			})
			approve(t, lead, e, body{"confirm": ticks}).WantProblem(t, http.StatusConflict, "version_conflict")
			if n := count(t, w, "connection WHERE id = ? AND workspaces = ? AND revoked_at IS NULL", first.Connection.ID,
				"["+itoa(int(w.WS(apitest.PA)))+"]"); n != 1 {
				t.Errorf("%s: the connection was extended or left revoked", meanwhile)
			}
			if s := card(t, lead, e.out.Request.ID).State; s != "pending" {
				t.Errorf("%s: request %s, want pending", meanwhile, s)
			}
		}
	})
}

// TestApproveExtendsAsShown (BAT-25): the approval names the connection its
// card showed extended, or none, and is refused 409 version_conflict,
// saying what changed, when the one shown was revoked since. Once another
// connection holds the install id, which the request never proved it holds,
// every approval is refused 409 install_id_in_use (R202). Nothing is made
// or extended.
func TestApproveExtendsAsShown(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		d := newDevice(1, "box-k")
		ask(t, w, d, askBody(d, "coord-1", true, map[string]string{apitest.PA: "coordinator"}))
		approve(t, lead, d, body{"confirm": newTicks}).WantStatus(t, http.StatusOK)
		var first api.ConnectionEnrollOut
		pickup(w, d).WantStatus(t, http.StatusCreated).JSON(t, &first)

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
		approveAs := func(extends string) *apitest.Response {
			b := body{"expected_version": v.Version, "user_code": e.out.UserCode, "confirm": ticks}
			if extends != "" {
				b["extends"] = extends
			}
			return lead.Call("enrolment.approve", apitest.P{"id": e.out.Request.ID}, b)
		}
		refused := func(what string, r *apitest.Response, says string) {
			t.Helper()
			if p := r.WantProblem(t, http.StatusConflict, "version_conflict"); !strings.Contains(p.Detail, says) {
				t.Errorf("%s: detail %q, want it to say %q", what, p.Detail, says)
			}
			if s := card(t, lead, e.out.Request.ID).State; s != "pending" {
				t.Errorf("%s: request %s, want pending", what, s)
			}
			if n := count(t, w, "connection WHERE request_id = ?", e.out.Request.ID); n != 0 {
				t.Errorf("%s: the approval made %d connections", what, n)
			}
		}

		// Revoked between the card and Approve.
		lead.Call("connection.revoke", apitest.P{"id": first.Connection.ID}, body{"reason": "Connection retired"}).WantStatus(t, http.StatusOK)
		refused("revoked", approveAs(first.Connection.ID), "was revoked: approving now makes a new connection")

		// Another request from the install id is approved and picked up.
		// The first request proved only the revoked connection, so it
		// neither extends the new one nor makes a second connection beside
		// it, whatever its approval names (R202).
		g := &device{addr: d.addr, install: d.install, host: "box-k"}
		ask(t, w, g, askBody(g, "coord-1", false, map[string]string{apitest.PA: "coordinator"}))
		approve(t, lead, g, body{"confirm": ticks}).WantStatus(t, http.StatusOK)
		var second api.ConnectionEnrollOut
		pickup(w, g).WantStatus(t, http.StatusCreated).JSON(t, &second)
		if v := card(t, lead, e.out.Request.ID); v.Extends != nil {
			t.Errorf("card: extends %s, which the request never proved it holds", v.Extends.ID)
		}
		for _, names := range []string{"", first.Connection.ID, second.Connection.ID} {
			approveAs(names).WantProblem(t, http.StatusConflict, "install_id_in_use")
			if n := count(t, w, "connection WHERE request_id = ?", e.out.Request.ID); n != 0 {
				t.Errorf("naming %q: the approval made %d connections", names, n)
			}
		}
		if n := count(t, w, "connection WHERE id = ? AND workspaces = ?", second.Connection.ID, "["+itoa(int(w.WS(apitest.PA)))+"]"); n != 1 {
			t.Errorf("a refused approval extended %s", second.Connection.ID)
		}
	})
}
