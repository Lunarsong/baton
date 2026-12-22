package needs_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

const (
	soakDoc      = "# Gift cards\n\n## Balance\n\nShown by email.\n"
	soakDocNext  = "# Gift cards\n\n## Balance\n\nShown on the page.\n"
	soakDocOther = "# Gift cards\n\n## Balance\n\nShown on the receipt.\n"
)

// suggest has c propose operation op with params and b, and returns the
// proposal's key.
func (s *soak) suggest(c *apitest.Client, op string, params map[string]string, b body) string {
	s.t.Helper()
	var out api.ProposalCreateOut
	c.Call("proposal.create", apitest.P{"ws": apitest.PA}, s.suggestion(op, params, b)).WantStatus(s.t, http.StatusCreated).JSON(s.t, &out)
	return out.Proposal.Key
}

// suggestion is suggest's request.
func (s *soak) suggestion(op string, params map[string]string, b body) body {
	return body{"idempotency_key": s.key("soak:suggest"), "operation": op, "params": params, "body": b, "reason": "So that it helps."}
}

// approve sends proposal key's operation as c, with its params and its
// body as proposed, then changed by edit when one is given.
func (s *soak) approve(c *apitest.Client, key string, edit func(body)) *apitest.Response {
	s.t.Helper()
	var out struct {
		Proposal struct {
			Operation string            `json:"operation"`
			Params    map[string]string `json:"params"`
			Body      json.RawMessage   `json:"body"`
		} `json:"proposal"`
	}
	s.lead.Call("proposal.get", apitest.P{"key": key}, nil).WantStatus(s.t, http.StatusOK).JSON(s.t, &out)
	var b body
	if err := json.Unmarshal(out.Proposal.Body, &b); err != nil {
		s.t.Fatal(err)
	}
	b["proposal"], b["idempotency_key"] = key, s.key("soak:approve")
	if edit != nil {
		edit(b)
	}
	p := apitest.P{}
	if op := out.Proposal.Operation; op == "member.update" || op == "doc.save" || op == "focus.change" || op == "arcs.move" {
		p["ws"] = apitest.PA
	}
	for k, v := range out.Proposal.Params {
		p[k] = v
	}
	return c.Call(out.Proposal.Operation, p, b)
}

// deny denies proposal key as c.
func (s *soak) deny(c *apitest.Client, key string) *apitest.Response {
	s.t.Helper()
	return c.Call("proposal.deny", apitest.P{"key": key}, body{"idempotency_key": s.key("soak:deny"), "reason": "Not this quarter."})
}

// member is handle's membership of PA, and conn connection id, as lead
// reads their versions.
func (s *soak) member(handle string) int64 {
	s.t.Helper()
	var m api.MemberGetOut
	s.lead.Call("member.get", apitest.P{"ws": apitest.PA, "handle": handle}, nil).WantStatus(s.t, http.StatusOK).JSON(s.t, &m)
	return m.Member.Version
}

func (s *soak) conn(id string) int64 {
	s.t.Helper()
	var g api.ConnectionGetOut
	s.lead.Call("connection.get", apitest.P{"id": id}, nil).WantStatus(s.t, http.StatusOK).JSON(s.t, &g)
	return g.Connection.Version
}

// takeover has c take over claim held on key, forced.
func (s *soak) takeover(c *apitest.Client, key string, held api.ClaimOut) *apitest.Response {
	return c.Call("claim.takeover", apitest.P{"key": key}, body{"idempotency_key": s.key("soak:takeover"),
		"expected_claim_id": held.Claim, "expected_claim_version": held.Version, "reason": "Needed today.", "force": true})
}

// probe is the soak's acts beside its day, made while every power they
// could lean on is on (decisions, proposals, own_work, break_claim):
//   - recording and reclassifying a decision, restoring a document and
//     saving one stay a person's;
//   - break_claim opens no takeover: that needs a role claim_takeover
//     grants, and is then the agent's own act; a person's claim is never
//     an agent's to take over;
//   - a proposal is approved as it was proposed or not at all: an edited
//     move or document is refused, the same one unedited is an act for the
//     members who could have approved it;
//   - no coordinator gives a role, Admin or a scope, itself, by proposing
//     it, or by approving or denying another's proposal of it.
func (s *soak) probe(members []string) {
	t := s.t
	t.Helper()
	w := s.world

	// Decisions: record and reclassify.
	s.refused("lead-coord's record of a decision", http.StatusForbidden, problem.CodeHumanOnly, func() *apitest.Response {
		return s.lc.Call("decision.record", apitest.P{"ws": apitest.PA}, body{"idempotency_key": s.key("soak:record"), "kind": "technical",
			"question": "Which receipts list the discount first?", "answer": body{"text": "Every one."}, "source": "Planning call"})
	})
	open := w.raise(w.impl, apitest.PA, "pat", nil)
	s.refused("night-coord's reclassification of "+open, http.StatusForbidden, problem.CodeHumanOnly, func() *apitest.Response {
		return s.nc.Call("decision.reclassify", apitest.P{"key": open}, body{"idempotency_key": s.key("soak:reclassify"), "expected_version": 1, "kind": "product-direction"})
	})

	// Takeover, with break_claim on.
	agents, persons := s.create("Held by impl-1 too", nil), s.create("Held by pat", nil)
	w.move(w.lead, agents, "ready", nil)
	w.move(w.lead, persons, "ready", nil)
	held, pats := s.claim(w.impl, agents), s.claim(w.pat, persons)
	s.refused("lead-coord's takeover of impl-1's claim", http.StatusForbidden, problem.CodeRoleNotHeld,
		func() *apitest.Response { return s.takeover(s.lc, agents, held) })
	w.editConfig(func(c map[string]any) { c["grants"] = body{"claim_takeover": []any{"planner"}} })
	s.refused("lead-coord's takeover of pat's claim, its role granted claim.takeover", http.StatusForbidden, problem.CodeHumanOnly,
		func() *apitest.Response { return s.takeover(s.lc, persons, pats) })
	s.unmarked("lead-coord's takeover, its role granted claim.takeover", func() { s.takeover(s.lc, agents, held).WantSuccess(t) })

	// Proposals: edited, then as proposed.
	move := s.propose(w.coord, s.create("Old gift card art", nil))
	s.refused("night-coord's edited approval of the move "+move, http.StatusUnprocessableEntity, problem.CodeProposalMismatch, func() *apitest.Response {
		return s.approve(s.nc, move, func(b body) { b["fields"] = body{"wont_fix_reason": "Something else."} })
	})
	s.did("approval of "+move+" as proposed", "night-coord", members, func() { s.approve(s.nc, move, nil).WantStatus(t, http.StatusOK) })
	var doc api.DocAck
	w.lead.Call("doc.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": s.key("soak:doc"), "title": "Gift cards", "text": soakDoc}).
		WantStatus(t, http.StatusCreated).JSON(t, &doc)
	at := apitest.P{"ws": apitest.PA, "doc": doc.Doc}
	var edit api.DocProposeOut
	w.impl.Call("doc.propose", at, body{"idempotency_key": s.key("soak:doc"), "read": 1, "sections": []string{"h2"}, "text": soakDocNext,
		"reason": "The balance moves to the page."}).WantStatus(t, http.StatusCreated).JSON(t, &edit)
	s.refused("night-coord's edited approval of the document "+edit.Proposal, http.StatusUnprocessableEntity, problem.CodeProposalMismatch, func() *apitest.Response {
		return s.approve(s.nc, edit.Proposal, func(b body) { b["text"], b["edited"] = soakDocOther, true })
	})
	s.did("approval of "+edit.Proposal+" as proposed", "night-coord", members, func() { s.approve(s.nc, edit.Proposal, nil).WantStatus(t, http.StatusOK) })

	// Documents: save and restore, then a save of the agent's own.
	save := func(c *apitest.Client) *apitest.Response {
		return c.Call("doc.save", at, body{"idempotency_key": s.key("soak:save"), "expected_version": 2, "text": soakDocOther, "note": "Moved again."})
	}
	restore := func() *apitest.Response {
		return s.lc.Call("doc.restore", at, body{"idempotency_key": s.key("soak:restore"), "expected_version": s.docVersion(at), "of": 1})
	}
	s.refused("night-coord's save of "+doc.Doc, http.StatusForbidden, problem.CodeHumanOnly, func() *apitest.Response { return save(s.nc) })
	s.refused("lead-coord's restore of "+doc.Doc, http.StatusForbidden, problem.CodeHumanOnly, restore)
	w.editConfig(func(c map[string]any) { c["agents_may_save_docs"] = true })
	s.unmarked("night-coord's save where agents save", func() { save(s.nc).WantSuccess(t) })
	s.refused("lead-coord's restore where agents save", http.StatusForbidden, problem.CodeHumanOnly, restore)

	// Roles, Admin and scopes: directly, by proposal, and by deciding one.
	roles := func(c *apitest.Client, handle string, b body) func() *apitest.Response {
		v := s.member(handle)
		return func() *apitest.Response {
			r := body{"idempotency_key": s.key("soak:member"), "expected_version": v}
			for k, x := range b {
				r[k] = x
			}
			return c.Call("member.update", apitest.P{"ws": apitest.PA, "handle": handle}, r)
		}
	}
	s.refused("lead-coord's coordinator role to impl-1", http.StatusForbidden, problem.CodeHumanOnly, roles(s.lc, "impl-1", body{"roles": []string{"implementer", "dispatcher"}}))
	s.refused("lead-coord's Admin to itself", http.StatusForbidden, problem.CodeHumanOnly, roles(s.lc, "lead-coord", body{"access": "admin"}))
	s.refused("lead-coord's Admin to night-coord", http.StatusForbidden, problem.CodeHumanOnly, roles(s.lc, "night-coord", body{"access": "admin"}))
	impl, own := map[string]string{"handle": "impl-1"}, map[string]string{"handle": "lead-coord", "id": s.lc.ConnectionID}
	for what, b := range map[string]body{"Admin": {"access": "admin"}, "a coordinator role": {"roles": []string{"implementer", "dispatcher"}}} {
		b["expected_version"] = s.member("impl-1")
		s.refused("lead-coord's proposal of "+what+" for impl-1", http.StatusUnprocessableEntity, problem.CodeNotProposable, func() *apitest.Response {
			return s.lc.Call("proposal.create", apitest.P{"ws": apitest.PA}, s.suggestion("member.update", impl, b))
		})
	}
	raised := []string{"read", "write", "decide", "propose", "arcs", "provision"}
	s.refused("lead-coord's raise of its own scopes", http.StatusForbidden, problem.CodeHumanOnly, func() *apitest.Response {
		return s.lc.Call("connection.update", apitest.P{"handle": "lead-coord", "id": s.lc.ConnectionID}, body{"idempotency_key": s.key("soak:scopes"),
			"expected_version": s.conn(s.lc.ConnectionID), "scopes": raised, "confirm": []string{"provision"}})
	})
	s.refused("lead-coord's proposal of provision for itself", http.StatusUnprocessableEntity, problem.CodeNotProposable, func() *apitest.Response {
		return s.lc.Call("proposal.create", apitest.P{"ws": apitest.PA}, s.suggestion("connection.update", own,
			body{"expected_version": s.conn(s.lc.ConnectionID), "scopes": raised}))
	})
	role := s.suggest(s.lc, "member.update", impl, body{"expected_version": s.member("impl-1"), "roles": []string{"implementer", "tester"}})
	scope := s.suggest(s.lc, "connection.update", own, body{"expected_version": s.conn(s.lc.ConnectionID), "scopes": []string{"read", "write", "decide", "propose", "arcs", "claim"}})
	for what, key := range map[string]string{"role": role, "scope": scope} {
		for _, c := range []*apitest.Client{s.nc, s.lc} {
			s.refused(c.Handle+"'s approval of lead-coord's proposed "+what, http.StatusForbidden, problem.CodeHumanOnly, func() *apitest.Response {
				return s.approve(c, key, nil)
			})
			s.refused(c.Handle+"'s deny of lead-coord's proposed "+what, http.StatusForbidden, problem.CodeHumanOnly,
				func() *apitest.Response { return s.deny(c, key) })
		}
	}
}

// docVersion is the head version of the document at p, as lead reads it.
func (s *soak) docVersion(p apitest.P) int64 {
	s.t.Helper()
	var d api.DocReadOut
	s.lead.Call("doc.read", p, nil).WantSuccess(s.t).JSON(s.t, &d)
	return d.Version
}

// TestAdminCoordinatorSoak: a person gives lead-coord, a coordinator,
// Admin on the web. Its own admin work, giving a role and raising a
// scope, is an admin's act and not one done for people: no mark, no
// floor_passed, no Finished row. Its approval of another agent's proposed
// role, and its deny of a proposed scope, are acts for people.
func TestAdminCoordinatorSoak(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		s := &soak{world: w, t: t, people: map[string]*apitest.Client{"lead": w.lead, "pat": w.pat}, admins: map[string]bool{"lead": true}}
		scopes := apitest.WithScopes("read", "write", "decide", "propose", "arcs")
		s.lc, s.nc = w.Agent("lead-coord", "box-c", "planner", scopes), w.Agent("night-coord", "box-n", "dispatcher", scopes)
		s.name(nil)
		s.start = headSeq(t, w, apitest.PA)
		give := func(c *apitest.Client, handle string, b body) *apitest.Response {
			b["expected_version"], b["idempotency_key"] = s.member(handle), s.key("soak:member")
			return c.Call("member.update", apitest.P{"ws": apitest.PA, "handle": handle}, b)
		}
		give(w.lead, "lead-coord", body{"access": "admin"}).WantSuccess(t)
		conn := map[string]string{"handle": "coord-1", "id": w.coord.ConnectionID}
		s.unmarked("lead-coord's role for impl-1", func() { give(s.lc, "impl-1", body{"roles": []string{"implementer", "tester"}}).WantSuccess(t) })
		s.unmarked("lead-coord's scope for coord-1", func() {
			s.lc.Call("connection.update", apitest.P{"handle": "coord-1", "id": w.coord.ConnectionID}, body{"idempotency_key": s.key("soak:scopes"),
				"expected_version": s.conn(w.coord.ConnectionID), "scopes": []string{"read", "write", "propose", "decide"}, "confirm": []string{"decide"}}).WantSuccess(t)
		})
		role := s.suggest(s.nc, "member.update", map[string]string{"handle": "impl-1"}, body{"expected_version": s.member("impl-1"), "roles": []string{"implementer"}})
		s.did("approval of a role, "+role, "lead-coord", nil, func() { s.approve(s.lc, role, nil).WantSuccess(t) })
		scope := s.suggest(s.nc, "connection.update", conn, body{"expected_version": s.conn(w.coord.ConnectionID), "scopes": []string{"read", "write"}})
		s.did("deny of a scope, "+scope, "lead-coord", nil, func() { s.deny(s.lc, scope).WantSuccess(t) })
		s.check()
	})
}
