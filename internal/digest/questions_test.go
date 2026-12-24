package digest_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/digest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestSessionStartQuestions (BAT-53): the digest a session starts with names
// what a person asked the agent, each way a question can wait on it: to its
// handle, on a ticket it holds and on one it does not, and to a role it
// holds, which each of its holders is told, under owed; a note that mentions
// it, under mentions. It leaves out
// a question answered, withdrawn, asked of someone else, asked by the agent
// itself, or in a workspace the agent is no member of. A coordinator's, and
// one's of an agent that holds Admin, names the questions to any person
// under for_people, which owed neither lists nor counts. The questions are
// those needs.get's Answer lists for the same agent, each once, also when a
// ticket waits on one. Guards: digest_questions_for_people, own_question.
func TestSessionStartQuestions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		impl2 := w.Agent("impl-2", "box-b", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		coord := w.Agent("lead-coord", "box-c", "coordinator")
		admin := w.Agent("plan-1", "box-d", "planner")
		var members api.MemberListOut
		lead.Call("member.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &members)
		for _, m := range members.Members {
			if m.Handle == "plan-1" {
				lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": m.Handle}, map[string]any{"expected_version": m.Version, "access": "admin"}).
					WantStatus(t, http.StatusOK)
			}
		}
		var cfg api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"}}
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, map[string]any{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).
			WantStatus(t, http.StatusOK)

		ticket := func(ws, title string) string {
			t.Helper()
			var out api.TicketCreateOut
			lead.Call("ticket.create", apitest.P{"ws": ws}, map[string]any{"title": title,
				"summary": map[string]any{"goal": "The export runs each night."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Ticket.Key
		}
		held, free, other := ticket(apitest.PA, "Export the orders"), ticket(apitest.PA, "Export the returns"), ticket(apitest.PB, "Export the invoices")
		impl.Call("claim.take", apitest.P{"key": held}, map[string]any{"ttl_s": 7200}).WantSuccess(t)

		n := 0
		write := func(c *apitest.Client, key, typ, body string, fields map[string]any) string {
			t.Helper()
			n++
			in := map[string]any{"idempotency_key": fmt.Sprintf("%s:start:%d", key, n), "type": typ, "body": body}
			if fields != nil {
				in["fields"] = fields
			}
			var e api.EntryAppendOut
			c.Call("entry.append", apitest.P{"key": key}, in).WantStatus(t, http.StatusCreated).JSON(t, &e)
			return e.Entry.ID
		}
		ask := func(c *apitest.Client, key, to, body string) string {
			t.Helper()
			return write(c, key, "question", body, map[string]any{"addressee": to})
		}

		type asked struct {
			name, id string
			where    string // the digest part that names it, "" for none
		}
		toHandleHeld := ask(lead, held, "impl-1", "Does the export include refunds?")
		toHandleFree := ask(lead, free, "impl-1", "Which day do returns close?")
		toRole := ask(lead, free, "role:implementer", "Who has room for the returns export?")
		note := write(lead, free, "note", "@impl-1 the returns list has a new column.", nil)
		lead.Call("wait.add", apitest.P{"key": held}, map[string]any{"kind": "question", "target": toHandleHeld}).WantStatus(t, http.StatusCreated)
		answered := ask(lead, held, "impl-1", "Is the test file current?")
		write(impl, held, "answer", "Yes, since this morning.", map[string]any{"target": answered})
		withdrawn := ask(lead, held, "impl-1", "Is the export on hold?")
		lead.Call("entry.set_state", apitest.P{"key": held, "id": withdrawn}, map[string]any{"expected_version": 1, "state": "withdrawn"}).
			WantStatus(t, http.StatusOK)
		anyone := ask(lead, held, "any_human", "Who signs off the export?")
		ownToRole := ask(impl, free, "role:implementer", "Has another implementer seen this column?")
		ownToPeople := ask(impl, free, "any_human", "May the export skip empty days?")
		unread := ask(lead, other, "role:implementer", "Who has room for the invoices export?")

		for _, c := range []struct {
			agent *apitest.Client
			role  string
			want  []asked
		}{
			{impl, "implementer", []asked{{"to its handle, on a ticket it holds", toHandleHeld, "owed"},
				{"to its handle, on a ticket it does not hold", toHandleFree, "owed"}, {"to a role it holds", toRole, "owed"},
				{"a note that mentions it", note, "mentions"}, {"answered", answered, ""}, {"withdrawn", withdrawn, ""},
				{"to any person", anyone, ""}, {"its own, to a role it holds", ownToRole, ""}, {"its own, to any person", ownToPeople, ""},
				{"in a workspace it is no member of", unread, ""}}},
			{impl2, "implementer", []asked{{"to a role it holds too", toRole, "owed"},
				{"another agent's, to a role both hold", ownToRole, "owed"}, {"in another workspace it acts in", unread, "owed"},
				{"to another agent", toHandleHeld, ""}}},
			{coord, "coordinator", []asked{{"to any person, which this coordinator answers for people", anyone, "for people"},
				{"an agent's to any person, which this coordinator answers for people", ownToPeople, "for people"},
				{"to another agent", toHandleHeld, ""}, {"to a role it does not hold", toRole, ""}}},
			{admin, "planner", []asked{{"to any person, which an agent holding Admin answers for people", anyone, "for people"},
				{"to another agent", toHandleHeld, ""}}},
		} {
			m := c.agent.Connection()
			acting := map[string]string{apitest.PA: c.role}
			if c.agent == impl2 {
				acting[apitest.PB] = c.role
			}
			var started api.SessionStartOut
			m.Call("session.start", nil, map[string]any{"acting_roles": acting,
				"install_id": m.InstallID, "host_label": m.HostLabel, "client_version": "1.0.0"}).
				WantStatus(t, http.StatusCreated).JSON(t, &started)
			if started.Digest == nil {
				t.Fatalf("%s: session.start answered no digest", c.agent.Handle)
			}
			var named, forPeople []string
			in := map[string]string{}
			for _, r := range started.Digest.Mentions.Rows {
				in[r.Entry] = "mentions"
			}
			for _, r := range started.Digest.Owed.Rows {
				if r.Entry != "" {
					named, in[r.Entry] = append(named, r.Entry), "owed"
				}
				if r.Entry == toRole && r.Why != "answer, role implementer" {
					t.Errorf("%s: a question to its role says %q, want the role named", c.agent.Handle, r.Why)
				}
			}
			owed := len(named)
			if p := started.Digest.ForPeople; p != nil {
				for _, r := range p.Rows {
					named, forPeople, in[r.Entry] = append(named, r.Entry), append(forPeople, r.Entry), "for people"
				}
				if p.Count != len(forPeople) || p.Count == 0 || p.Call != digest.CallForPeople {
					t.Errorf("%s: %d questions for people counted, %d named, call %q; want them all, or no part, and %q", c.agent.Handle, p.Count, len(forPeople),
						p.Call, digest.CallForPeople)
				}
			}
			for _, a := range c.want {
				if in[a.id] != a.where {
					t.Errorf("%s: a question %s is under %q of the digest, want %q", c.agent.Handle, a.name, in[a.id], a.where)
				}
			}

			var needs api.NeedsGetOut
			c.agent.Call("needs.get", apitest.P{"section": api.SectionAnswer}, nil).WantStatus(t, http.StatusOK).JSON(t, &needs)
			var answer []string
			for _, s := range needs.Sections {
				for _, r := range s.Rows {
					if s.Section == api.SectionAnswer {
						answer = append(answer, r.Object)
					}
				}
			}
			if d := started.Digest; d.Owed.Count != owed || d.Owed.Call != digest.CallOwed || d.AnswerWith != digest.AnswerWith {
				t.Errorf("%s: owed counts %d for %d questions, call %q, answered with %q; want %q and %q", c.agent.Handle, d.Owed.Count, owed,
					d.Owed.Call, d.AnswerWith, digest.CallOwed, digest.AnswerWith)
			}
			slices.Sort(named)
			slices.Sort(answer)
			if !slices.Equal(named, answer) {
				t.Errorf("%s: the digest's questions are %q; needs.get's Answer lists %q", c.agent.Handle, named, answer)
			}
			// owed.list lists its own alone: none for people, none it asked.
			var list api.OwedListOut
			c.agent.Call("owed.list", apitest.P{"section": api.SectionAnswer}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
			for _, r := range list.Rows {
				if in[r.Object] != "owed" {
					t.Errorf("%s: owed.list lists %s, which the digest has under %q", c.agent.Handle, r.Object, in[r.Object])
				}
			}
		}
	})
}
