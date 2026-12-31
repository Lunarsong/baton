package proposal_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// filedRefusal checks a proposal refused when it is filed (BAT-131, R364):
// the code, the field, the detail saying approving it would fail and
// naming says, a fix that keeps the operation's own and says to propose it
// again, and no proposal stored.
func (w *world) filedRefusal(name, op string, params map[string]string, b body, status int, code, field, says string) {
	w.t.Helper()
	before := w.count("SELECT COUNT(*) FROM proposal")
	p := w.propose(w.coord, apitest.PA, op, params, b).WantProblem(w.t, status, code)
	if p.Field != field || !strings.HasPrefix(p.Detail, "Approving this proposal would fail: ") || !strings.Contains(p.Detail, says) {
		w.t.Errorf("%s: field %q, detail %q; want %s, saying approving it would fail and %q", name, p.Field, p.Detail, field, says)
	}
	own, again := strings.CutSuffix(p.Fix, "Make that change in the proposal's body and propose it again.")
	if !again || strings.TrimSpace(own) == "" {
		w.t.Errorf("%s: fix %q does not keep the operation's own and say to propose it again", name, p.Fix)
	}
	if n := w.count("SELECT COUNT(*) FROM proposal"); n != before {
		w.t.Errorf("%s: %d proposals after a refused one; want %d", name, n, before)
	}
}

// TestProposalsCheckedWhenFiled (BAT-131, R364; guard proposed_rules): a
// proposal of agent.create, connection.add, connection.update,
// member.update or item.update is checked by its operation's own rules
// over the body when it is filed: a reserved handle, scopes holding two
// arcs levels, an arcs level for an agent member, and an item's drop
// without reason, blank text, owner not a member and verified done without
// evidence are refused then, as their approval would refuse them. Fitting
// ones are filed; a connection's powers are confirmed by its approver.
func TestProposalsCheckedWhenFiled(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.filedRefusal("reserved handle", "agent.create", nil, body{"handle": "system"}, http.StatusBadRequest,
			problem.CodeValidationFailed, "body.handle", `The handle "system" is reserved.`)
		w.proposed(w.coord, apitest.PA, "agent.create", nil, body{"handle": "impl-9"})
		// No proposal makes an agent for a workspace: a person does (BAT-D140 A).
		if p := w.propose(w.coord, apitest.PA, "agent.create", nil, body{"handle": "impl-10", "workspace": apitest.PA}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable); p.Field != "body.workspace" {
			t.Errorf("a proposal of an agent for PA is refused with %+v", p)
		}

		add := func(scopes ...string) body {
			return body{"host_label": "box-z", "workspaces": []string{apitest.PA}, "scopes": scopes, "responsible": apitest.LeadHandle}
		}
		w.filedRefusal("two arcs levels added", "connection.add", map[string]string{"handle": "coord-1"}, add("read", "arcs", "arcs_approve"),
			http.StatusBadRequest, problem.CodeValidationFailed, "body.scopes", "at most one arcs level")
		w.proposed(w.coord, apitest.PA, "connection.add", map[string]string{"handle": "coord-1"}, add("read", "write"))
		// A power's confirmation is the approver's: the proposal's body
		// and hash leave confirm out, so approving with it adds no
		// proposal_mismatch, and approving without it is refused.
		arcs := add("read", "arcs")
		arcs["host_label"] = "box-y"
		ak := w.proposed(w.coord, apitest.PA, "connection.add", map[string]string{"handle": "coord-1"}, arcs)
		w.lead.Call("connection.add", w.params(ak), w.approval(ak)).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeConfirmationRequired)
		confirmed := w.approval(ak)
		confirmed["confirm"] = []string{"arcs"}
		w.lead.Call("connection.add", w.params(ak), confirmed).WantStatus(t, http.StatusCreated)

		id := w.text("SELECT m.id FROM connection m JOIN actor p ON p.id = m.agent_id WHERE p.handle = 'impl-1'")
		var mg api.ConnectionGetOut
		w.lead.Call("connection.get", apitest.P{"id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &mg)
		upd := func(scopes ...string) body { return body{"expected_version": mg.Connection.Version, "scopes": scopes} }
		params := map[string]string{"handle": "impl-1", "id": id}
		w.filedRefusal("two arcs levels updated", "connection.update", params, upd("read", "write", "arcs_propose", "arcs"),
			http.StatusBadRequest, problem.CodeValidationFailed, "body.scopes", "at most one arcs level")
		w.proposed(w.coord, apitest.PA, "connection.update", params, upd("read", "write", "decide"))

		// member.update runs its rules on the membership as it stands; the
		// version is the approval's to judge.
		member := map[string]string{"handle": "impl-1"}
		w.filedRefusal("an agent's arcs", "member.update", member, body{"expected_version": 1, "arcs": "edit"}, http.StatusBadRequest,
			problem.CodeValidationFailed, "body.arcs", "impl-1 is an agent")
		w.proposed(w.coord, apitest.PA, "member.update", member, body{"expected_version": 1, "roles": []string{"reviewer"}})
		// member.remove's last_admin, which proposal.create declares.
		w.filedRefusal("the last admin removed", "member.remove", map[string]string{"handle": apitest.LeadHandle}, body{"expected_version": 1},
			http.StatusUnprocessableEntity, problem.CodeLastAdmin, "", "lead is its last")

		// item.update runs its own checks, as the person who approves it
		// does: a verified done without evidence is refused, not stored
		// assumed as the proposing agent's own change would be (F2).
		var tk api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("t"), "title": "Totals wrong"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		var it api.ItemAddOut
		w.lead.Call("item.add", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": w.key("i"), "text": "Reproduce the bug", "owner": "impl-1"}).
			WantStatus(t, http.StatusCreated).JSON(t, &it)
		item := map[string]string{"key": tk.Ticket.Key, "id": it.Item.ID}
		w.filedRefusal("a drop without reason", "item.update", item, body{"expected_version": 1, "state": "dropped"},
			http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing, "body.reason", "Dropping an item says why")
		w.filedRefusal("blank text", "item.update", item, body{"expected_version": 1, "fields": body{"text": "  "}},
			http.StatusBadRequest, problem.CodeValidationFailed, "body.fields.text", "says what is to be done")
		w.filedRefusal("an owner not a member", "item.update", item, body{"expected_version": 1, "fields": body{"owner": "nobody-9"}},
			http.StatusUnprocessableEntity, problem.CodeNotMember, "body.fields.owner", "nobody-9 is not a member")
		w.filedRefusal("verified without evidence", "item.update", item, body{"expected_version": 1, "state": "done", "fields": body{"confidence": "verified"}},
			http.StatusUnprocessableEntity, problem.CodeEvidenceRequired, "body.fields.confidence", "A verified tag carries evidence")
		w.proposed(w.coord, apitest.PA, "item.update", item, body{"expected_version": 1, "state": "dropped", "reason": "Fixed upstream"})
		w.Check(t)
	})
}

// TestConfigProposalCheckedAsConfigChange (BAT-131, R364; guard
// proposed_rules): a config.change proposal is checked when it is filed by
// config.change's own check path, the one config.validate runs. A config
// whose types name "arc" with no arc_type, which config.validate refuses
// arc_type_taken, is refused when filed with config.validate's violations,
// each named under body.config, and no proposal is stored.
func TestConfigProposalCheckedAsConfigChange(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		cfg, v := w.config(apitest.PA)
		types, _ := cfg["types"].([]any)
		cfg["types"] = append(append([]any(nil), types...), "arc")
		delete(cfg, "arc_type")
		var dry api.ConfigValidateOut
		w.coord.Call("config.validate", apitest.P{"ws": apitest.PA}, body{"config": cfg}).WantStatus(t, http.StatusOK).JSON(t, &dry)
		if dry.Valid || len(dry.Violations) != 1 || dry.Violations[0].Code != "arc_type_taken" {
			t.Fatalf("config.validate of types naming arc with no arc_type: %+v", dry.Violations)
		}
		before := w.count("SELECT COUNT(*) FROM proposal")
		p := w.propose(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeConfigInvalid)
		if !strings.HasPrefix(p.Detail, "Approving this proposal would fail: ") ||
			!strings.HasSuffix(p.Fix, "Make that change in the proposal's body and propose it again.") {
			t.Errorf("detail %q, fix %q; want approving it would fail, and to propose it again", p.Detail, p.Fix)
		}
		if len(p.Violations) != len(dry.Violations) {
			t.Errorf("violations %+v; want config.validate's %+v", p.Violations, dry.Violations)
		}
		for i := 0; i < len(p.Violations) && i < len(dry.Violations); i++ {
			got, want := p.Violations[i], dry.Violations[i]
			if got.Code != want.Code || got.Detail != want.Detail || got.Field != "body.config."+want.Field {
				t.Errorf("violation %d: %+v; want config.validate's %+v, named under body.config", i, got, want)
			}
		}
		if n := w.count("SELECT COUNT(*) FROM proposal"); n != before {
			t.Errorf("%d proposals after a refused one; want %d", n, before)
		}
		w.Check(t)
	})
}
