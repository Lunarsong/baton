package doc_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestAgentSaveCutOff (BAT-D118): with agents_may_save_docs on, an agent
// whose standing in the workspace is cut saves nothing: its membership
// removed, the agent disabled, its connection or
// session revoked, its session expired; and an agent of both workspaces
// saves PA's document neither through PB, whose setting is on, nor in PA,
// whose setting is off.
func TestAgentSaveCutOff(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		agentsSave(t, w.lead, apitest.PA, true)
		both := w.Agent("both-1", "box-b", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		refused := func(why string, c *apitest.Client) {
			t.Helper()
			if r := w.saveAs(c, 1, guestFlow, ""); r.Status < 400 {
				t.Errorf("%s: %s's save %d %s, want a refusal", why, c.Handle, r.Status, r.Body)
			}
			if h := history(t, w.lead, w.doc); len(h.Versions) != 1 {
				t.Fatalf("%s: %d versions, want lead's alone", why, len(h.Versions))
			}
		}
		memberVersion := func(handle string) int64 {
			var out api.MemberListOut
			w.lead.Call("member.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, m := range out.Members {
				if m.Handle == handle {
					return m.Version
				}
			}
			t.Fatalf("%s is not a member of PA", handle)
			return 0
		}

		// An agent's access is agent or admin, never below write: its
		// connection's scope is what withholds write (TestAgentSaveRefusedOn).
		w.lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "plan-1"}, body{"expected_version": memberVersion("plan-1"), "access": "viewer"}).
			WantStatus(t, http.StatusBadRequest)
		gone := w.Agent("gone-1", "box-g", "implementer")
		w.lead.Call("member.remove", apitest.P{"ws": apitest.PA, "handle": "gone-1"}, body{"expected_version": memberVersion("gone-1")}).
			WantStatus(t, http.StatusOK)
		refused("removed from PA", gone)
		off := w.Agent("off-1", "box-f", "implementer")
		var agents api.AgentListOut
		w.lead.Call("agent.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &agents)
		i := slices.IndexFunc(agents.Agents, func(a api.AgentView) bool { return a.Handle == "off-1" })
		w.lead.Call("agent.update", apitest.P{"handle": "off-1"}, body{"expected_version": agents.Agents[i].Version, "disabled": true}).
			WantStatus(t, http.StatusOK)
		refused("disabled", off)
		cut := w.Agent("cut-1", "box-c", "implementer")
		w.lead.Call("connection.revoke", apitest.P{"id": cut.ConnectionID}, body{"reason": "Connection retired"}).WantStatus(t, http.StatusOK)
		refused("connection revoked", cut)
		ended := w.Agent("end-1", "box-n", "implementer")
		w.lead.Call("session.revoke", apitest.P{"id": ended.SessionID}, body{"reason": "Left running"}).WantStatus(t, http.StatusOK)
		refused("session revoked", ended)

		agentsSave(t, w.lead, apitest.PB, true)
		agentsSave(t, w.lead, apitest.PA, false)
		both.Call("doc.save", apitest.P{"ws": apitest.PB, "doc": w.doc}, body{"idempotency_key": w.key("save"), "expected_version": 1,
			"text": guestFlow}).WantStatus(t, http.StatusNotFound)
		refused("off in PA, on in PB", both)
		agentsSave(t, w.lead, apitest.PA, true)
		w.Advance(25 * time.Hour)
		refused("session expired", both)
		w.Check(t)
	})
}

// TestAgentSaveRedacted (BAT-D118; R321): an agent's own version, its
// note warned as asking a person, redacts as a person's does: its text and
// note read the marker, no row keeps the words, and baton audit verify
// (app.AuditVerify) and every replay check pass.
func TestAgentSaveRedacted(t *testing.T) {
	const word, asked = "Vellumtraskery", "Brindlewickmoor"
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newProposedWorld(t, engine)
		agentsSave(t, w.lead, apitest.PA, true)
		text := strings.Replace(guestFlow, "Pay as a guest.", "Pay as a guest at "+word+".", 1)
		var ack api.DocAck
		w.saveAs(w.plan, 1, text, "@lead, could you please check "+asked+" for me?").WantSuccess(t).JSON(t, &ack)
		if len(ack.Warnings) != 1 {
			t.Fatalf("plan-1's save warned %+v, want ask_as_question", ack.Warnings)
		}
		var version string
		if err := w.Store().R.QueryRowContext(context.Background(), `SELECT v.id FROM document_version v JOIN ticket t ON t.id = v.ticket_id
			WHERE t.number = ? AND v.number = 2`, strings.TrimPrefix(w.doc, "PA-")).Scan(&version); err != nil {
			t.Fatal(err)
		}
		ws := apitest.P{"ws": apitest.PA}
		for i, field := range []string{"note", "text"} {
			targets, seen := []any{body{"object": "document_version", "id": version, "field": field}}, map[string]bool{}
			var plan api.RedactionPlanOut
			w.lead.Call("redaction.plan", ws, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
			events := []int64{}
			for _, o := range plan.Occurrences {
				if o.Seq == 0 {
					continue
				}
				events = append(events, o.Seq)
				for _, n := range o.Needs {
					if k := n.Object + n.ID + n.Field; !seen[k] && !(n.Object == "document_version" && n.ID == version && n.Field == field) {
						seen[k] = true
						targets = append(targets, body{"object": n.Object, "id": n.ID, "field": n.Field})
					}
				}
			}
			w.lead.Call("redaction.apply", ws, body{"targets": targets, "events": events, "reason": "a code name", "as_of_seq": plan.AsOfSeq,
				"idempotency_key": "r:" + string(rune('a'+i))}).WantStatus(t, http.StatusCreated)
		}
		for _, q := range []string{"SELECT COUNT(*) FROM document_version WHERE text LIKE ? OR note LIKE ?", "SELECT COUNT(*) FROM event WHERE payload LIKE ? OR payload LIKE ?"} {
			if n := w.count(q, "%"+word+"%", "%"+asked+"%"); n != 0 {
				t.Errorf("%s: %d rows still hold the words", q, n)
			}
		}
		if n := w.count("SELECT COUNT(*) FROM agent_check WHERE object = 'doc_version' AND object_id = ?", version); n != 1 {
			t.Errorf("%d agent_check rows of the redacted version, want 1", n)
		}
		w.Audit(t)
		w.Check(t)
	})
}
