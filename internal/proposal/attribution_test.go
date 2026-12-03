package proposal_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestApprovedEventsNameProposal (ruling R82g; findings F2 and r-03): every
// event an approval records names the proposal and its proposer
// (proposal, proposed_by): config.changed in the workspace's stream for a
// config change, connection.added in the instance's for a connection, and
// proposal.approved. The same operations sent without a proposal name
// none. audit verify checks the approval's first event and every event
// naming a proposal (w.Check). Guard proposal_stamp (core's).
func TestApprovedEventsNameProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		coordID := w.text("SELECT id FROM actor WHERE handle = 'coord-1'")
		type stamp struct {
			Proposal   string `json:"proposal"`
			ProposedBy string `json:"proposed_by"`
		}
		want := func(stream int64, typ, key string) {
			t.Helper()
			var st stamp
			w.payload(stream, typ, &st)
			if st.Proposal != key || st.ProposedBy != coordID {
				t.Errorf("%s names proposal %q and proposer %q; want %s and %s", typ, st.Proposal, st.ProposedBy, key, coordID)
			}
		}

		cfg, v := w.labelsConfig(apitest.PA, "design")
		key := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantStatus(t, http.StatusOK)
		want(w.WS(apitest.PA), "config.changed", key)
		want(w.WS(apitest.PA), "proposal.approved", key)

		mkey := w.proposed(w.coord, apitest.PA, "connection.add", map[string]string{"handle": "coord-1"}, body{"host_label": "box-z",
			"workspaces": []string{apitest.PA}, "scopes": []string{"read", "write"}, "responsible": apitest.LeadHandle})
		var added api.ConnectionAddOut
		w.lead.Call("connection.add", w.params(mkey), w.approval(mkey)).WantStatus(t, http.StatusCreated).JSON(t, &added)
		want(store.InstanceStream, "connection.added", mkey)

		// Sent directly, nothing names a proposal.
		cfg2, v2 := w.labelsConfig(apitest.PA, "security")
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": v2, "config": cfg2}).WantStatus(t, http.StatusOK)
		var st stamp
		w.payload(w.WS(apitest.PA), "config.changed", &st)
		if st.Proposal != "" || st.ProposedBy != "" {
			t.Errorf("a direct config.change names %+v", st)
		}
		w.Check(t)
	})
}

// TestCollectAfterReissue (finding r-15; the plan's F4): once an admin has
// reissued an approved connection's code with connection.reissue_code, the
// proposer's collect is 409 request_closed (code_reissued), not a server
// error, and the admin's code still enrols the connection. A collect replayed
// with its key withholds the code. Guard code_reissued (identity's).
func TestCollectAfterReissue(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		add := body{"host_label": "box-m", "workspaces": []string{apitest.PA}, "scopes": []string{"read", "write"},
			"responsible": apitest.LeadHandle}
		key := w.proposed(w.coord, apitest.PA, "connection.add", map[string]string{"handle": "coord-1"}, add)
		var added api.ConnectionAddOut
		w.lead.Call("connection.add", w.params(key), w.approval(key)).WantStatus(t, http.StatusCreated).JSON(t, &added)
		var re api.ConnectionReissueCodeOut
		w.lead.Call("connection.reissue_code", apitest.P{"id": added.Connection.ID}, body{"expected_version": added.Connection.Version}).
			WantStatus(t, http.StatusCreated).JSON(t, &re)
		p := w.coord.Call("proposal.collect", apitest.P{"key": key}, body{"idempotency_key": w.key("collect")}).
			WantProblem(t, http.StatusConflict, "request_closed")
		if p.Extra["state"] != "code_reissued" {
			t.Errorf("the refusal's state is %v, want code_reissued", p.Extra["state"])
		}
		w.Token(re.EnrolmentCode).Call("connection.enroll", nil, body{"install_id": "01JA6Z3E4M7Q8R2S5T6V7W8X9Y", "host_label": "box-m", "client_version": "1.0.0"}).
			WantStatus(t, http.StatusCreated)

		// A collect replayed with its own key withholds the code.
		key2 := w.proposed(w.coord, apitest.PA, "connection.add", map[string]string{"handle": "coord-1"}, body{"host_label": "box-q", "workspaces": []string{apitest.PA},
			"scopes": []string{"read", "write"}, "responsible": apitest.LeadHandle})
		w.lead.Call("connection.add", w.params(key2), w.approval(key2)).WantStatus(t, http.StatusCreated)
		ck := body{"idempotency_key": w.key("collect")}
		first := w.coord.Call("proposal.collect", apitest.P{"key": key2}, ck).WantStatus(t, http.StatusCreated)
		again := w.coord.Call("proposal.collect", apitest.P{"key": key2}, ck)
		if !strings.Contains(string(first.Body), "bt_") || strings.Contains(string(again.Body), "bt_") {
			t.Errorf("the collect %s, replayed %d %s", first.Body, again.Status, again.Body)
		}
		w.Check(t)
	})
}

// TestProposerGone (finding r-09): a pending proposal outlives no
// proposer. Once its connection is revoked, its actor disabled, or it is
// removed from the workspace, the card and the row say proposer_gone, and
// an approval is 409 request_closed (proposer_gone) that applies nothing;
// a human still denies it. Guard proposer_gone.
func TestProposerGone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, c := range []struct {
			name string
			gone func(w *world)
		}{
			{"connection_revoked", func(w *world) {
				id := w.text("SELECT m.id FROM connection m JOIN actor p ON p.id = m.agent_id WHERE p.handle = 'coord-1'")
				w.lead.Call("connection.revoke", apitest.P{"id": id}, body{"reason": "Misbehaving"}).WantStatus(t, http.StatusOK)
			}},
			{"disabled", func(w *world) {
				var ag api.AgentGetOut
				w.lead.Call("agent.get", apitest.P{"handle": "coord-1"}, nil).WantStatus(t, http.StatusOK).JSON(t, &ag)
				w.lead.Call("agent.update", apitest.P{"handle": "coord-1"}, body{"expected_version": ag.Agent.Version, "disabled": true}).
					WantStatus(t, http.StatusOK)
			}},
			{"removed", func(w *world) {
				var mg api.MemberGetOut
				w.lead.Call("member.get", apitest.P{"ws": apitest.PA, "handle": "coord-1"}, nil).WantStatus(t, http.StatusOK).JSON(t, &mg)
				w.lead.Call("member.remove", apitest.P{"ws": apitest.PA, "handle": "coord-1"}, body{"expected_version": mg.Member.Version}).
					WantStatus(t, http.StatusOK)
			}},
		} {
			t.Run(c.name, func(t *testing.T) {
				w := newWorld(t, engine)
				cfg, v := w.labelsConfig(apitest.PA, "design")
				key := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
				if p := w.get(w.lead, key); p.ProposerGone {
					t.Fatalf("gone before anything happened")
				}
				c.gone(w)
				if p := w.get(w.lead, key); !p.ProposerGone || p.State != "pending" {
					t.Fatalf("after %s: proposer_gone %v, state %s", c.name, p.ProposerGone, p.State)
				}
				var list api.ProposalListOut
				w.lead.Call("proposal.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
				if len(list.Proposals) != 1 || !list.Proposals[0].ProposerGone {
					t.Fatalf("the row: %+v", list.Proposals)
				}
				p := w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantProblem(t, http.StatusConflict, "request_closed")
				if p.Extra["state"] != "proposer_gone" {
					t.Errorf("the refusal's state %v", p.Extra["state"])
				}
				if _, now := w.config(apitest.PA); now != v {
					t.Fatalf("the config moved to %d", now)
				}
				w.lead.Call("proposal.deny", apitest.P{"key": key}, body{"reason": "Its proposer is gone"}).WantStatus(t, http.StatusOK)
				w.Check(t)
			})
		}
	})
}

// TestMemberAddProposalHandles (finding r-24): a member.add proposal is
// judged on its body alone: an agent member of any handle is proposable,
// existing or not (the approval finds out, where a human reads it), and a
// human's access is not proposable whoever the handle names. So a
// proposal tells its proposer nothing of the instance's handles. Guard
// proposal_handles_alike.
func TestMemberAddProposalHandles(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		for _, h := range []string{"nobody-x", "lead"} {
			w.propose(w.coord, apitest.PA, "member.add", nil, body{"handle": h, "access": "member", "roles": []string{"implementer"}}).
				WantProblem(t, http.StatusUnprocessableEntity, "not_proposable")
			w.proposed(w.coord, apitest.PA, "member.add", nil, body{"handle": h, "access": "agent", "roles": []string{"implementer"}})
		}
		w.Check(t)
	})
}
