package needs_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	needspkg "baton/internal/needs"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// offered checks what of proposal key is offered to c: whether lead's
// may_take names c's agent (names), and whether c's own Approve rows list
// the proposal and proposal.get's may_approve reads true for it, exactly
// when c's approval of it passes (want).
func (s *soak) offered(what, key string, c *apitest.Client, names, want bool) {
	s.t.Helper()
	s.offeredWith(what, key, c, names, want, nil)
}

// offeredWith is offered where edit makes the approval's confirmation.
func (s *soak) offeredWith(what, key string, c *apitest.Client, names, want bool, edit func(body)) {
	s.t.Helper()
	lead := &core.Actor{ID: s.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
	got, err := needspkg.MayTakeReads(core.WithClock(context.Background(), s.Clock), s.Store().R, lead, s.Clock.NowMs())
	if err != nil {
		s.t.Fatal(err)
	}
	named, ok := got.Names["proposal/"+key]
	if !ok {
		s.t.Fatalf("lead has no row for %s, %s", key, what)
	}
	var own api.NeedsGetOut
	c.Call("needs.get", apitest.P{"section": "approve", "limit": "50"}, nil).WantStatus(s.t, http.StatusOK).JSON(s.t, &own)
	row := slices.ContainsFunc(own.Sections, func(sec api.NeedsSection) bool {
		return slices.ContainsFunc(sec.Rows, func(o api.OwedRow) bool { return o.Object == key })
	})
	may := mayApprove(c, key)
	a := s.approve(c, key, edit)
	if slices.Contains(named, c.Handle) != names || row != want || may != want || (a.Status < 300) != want {
		s.t.Errorf("%s, %s: may_take %v, its own row %v, may_approve %v, and its act answers %d %.260s; want named %v, passing %v",
			what, c.Handle, named, row, may, a.Status, a.Body, names, want)
	}
}

// second is another session of c's agent, through c's connection.
func (s *soak) second(c *apitest.Client) *apitest.Client {
	s.t.Helper()
	var out api.SessionStartOut
	c.Connection().Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PA: "planner"},
		"install_id": c.InstallID, "host_label": c.HostLabel, "client_version": apitest.ClientVersion}).WantStatus(s.t, http.StatusCreated).JSON(s.t, &out)
	return c.WithToken(out.SessionToken)
}

// TestMayTakeAsksTheMovesClaim: a move's proposal is offered to a
// coordinator only where the claim rule lets its approval make the move:
// with the ticket's live claim, which only the session holding it uses, or
// where the move needs none and no one else holds the ticket.
func TestMayTakeAsksTheMovesClaim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		s := &soak{world: w, t: t}
		scopes := apitest.WithScopes("read", "write", "decide", "propose", "arcs")
		hold := w.Agent("hold-coord", "box-h", "planner", scopes)
		other := w.Agent("other-coord", "box-o", "planner", scopes)
		// halves-coord holds the arcs permission on one connection and the
		// claims on the other.
		level := w.Agent("halves-coord", "box-l1", "planner", scopes)
		holds := w.Agent("halves-coord", "box-l2", "planner", apitest.WithScopes("read", "write", "arcs_propose"))
		again := s.second(hold)
		w.editConfig(func(c map[string]any) {
			c["coordinators"] = body{"agents": []string{"hold-coord", "other-coord", "halves-coord"}}
			// A claim leaves its ticket where it is.
			c["claim_moves"] = false
			c["limits"] = body{"workspace": 50}
			wf := c["workflow"].(map[string]any)
			wf["transitions"] = append(wf["transitions"].([]any),
				body{"from": []string{"backlog"}, "to": "in-progress", "label": "start", "guards": body{"human_only": true}},
				body{"from": []string{"backlog"}, "to": "approved", "label": "skip", "guards": body{"human_only": true, "requires_claim": true}},
				body{"from": []string{"wont-fix"}, "to": "in-progress", "label": "resume", "guards": body{"human_only": true, "requires_claim": true}})
		})
		at := func(state string, by *apitest.Client) string {
			key := w.ticket(apitest.PA, "Old coupon banner")
			if state != "backlog" {
				w.move(w.lead, key, "ready", nil)
			}
			if by != nil {
				s.claim(by, key)
			}
			if state == "in-progress" {
				w.move(w.lead, key, state, nil)
			}
			return key
		}
		wontFix := func(state string, by *apitest.Client) func() string {
			return func() string { return s.propose(w.coord, at(state, by)) }
		}
		to := func(state string, by *apitest.Client) func() string {
			return func() string {
				key := at("backlog", by)
				return s.suggest(w.coord, "ticket.transition", map[string]string{"key": key}, body{"to": state, "expected_version": s.version(key)})
			}
		}
		// arc is a proposal to drop an arc in state, held by by, alone or as
		// arcs.move's.
		arc := func(state string, by *apitest.Client, many bool) func() string {
			return func() string {
				key := s.create("Gift wrap", body{"type": "arc"})
				s.try(w.lead, key, "to-shape", nil).WantStatus(t, http.StatusOK)
				s.try(w.lead, key, "shaping", nil).WantStatus(t, http.StatusOK)
				if state != "shaping" {
					s.try(w.lead, key, state, nil).WantStatus(t, http.StatusOK)
				}
				if by != nil {
					s.claim(by, key)
				}
				move := body{"to": "dropped", "reason": "No budget.", "expected_version": s.version(key)}
				if many {
					move["key"] = key
					return s.suggest(w.coord, "arcs.move", nil, body{"moves": []body{move}})
				}
				return s.suggest(w.coord, "ticket.transition", map[string]string{"key": key}, move)
			}
		}
		resume := func() string {
			key := at("backlog", nil)
			w.move(w.lead, key, "wont-fix", body{"fields": body{"wont_fix_reason": "A duplicate."}})
			return s.suggest(w.coord, "ticket.transition", map[string]string{"key": key}, body{"to": "in-progress", "expected_version": s.version(key)})
		}
		type offer struct {
			c           *apitest.Client
			names, want bool
		}
		no := func(cs ...*apitest.Client) (out []offer) {
			for _, c := range cs {
				out = append(out, offer{c, false, false})
			}
			return out
		}
		for _, r := range []struct {
			what   string
			make   func() string
			offers []offer
		}{
			{"a Won't fix in Ready, unheld", wontFix("ready", nil), []offer{{hold, true, true}, {again, true, true}, {other, true, true}}},
			{"a Won't fix in Ready, held by impl-1", wontFix("ready", w.impl), no(hold, other)},
			{"a Won't fix in progress, unheld", wontFix("in-progress", nil), no(hold, other)},
			{"a Won't fix in progress, held by impl-1", wontFix("in-progress", w.impl), no(hold, other)},
			{"a Won't fix in progress, held by hold-coord", wontFix("in-progress", hold), []offer{{hold, true, true}, {again, true, false}, {other, false, false}}},
			{"a Won't fix in progress, held through one of two connections", wontFix("in-progress", holds), []offer{{holds, true, true}, {level, true, false}}},
			{"a move into In progress, unheld", to("in-progress", nil), no(hold, other)},
			{"a move into In progress, held by hold-coord", to("in-progress", hold), []offer{{hold, true, true}, {other, false, false}}},
			{"a move that requires the claim, unheld", to("approved", nil), no(hold, other)},
			{"a move out of Won't fix that requires the claim", resume, []offer{{other, true, true}}},
			{"a drop from Shaping, unheld", arc("shaping", nil, false), no(other)},
			{"arcs.move's drop from Shaping, unheld", arc("shaping", nil, true), no(other)},
			{"a drop from Shaping, held by hold-coord", arc("shaping", hold, false), []offer{{hold, true, true}, {other, false, false}}},
			{"arcs.move's drop from Shaping, held by hold-coord", arc("shaping", hold, true), []offer{{hold, true, true}, {other, false, false}}},
			{"a drop from Shaping, held through a connection below edit", arc("shaping", holds, false), no(level, holds)},
			{"a drop from Plan review, held by hold-coord", arc("plan-review", hold, false), []offer{{other, true, true}}},
		} {
			for _, o := range r.offers {
				s.offered(r.what, r.make(), o.c, o.names, o.want)
			}
		}
	})
}

// TestMayTakeAsksTheMovesFields: a move's proposal that sets a people-only
// field is offered to a coordinator only where the act lets it set the
// field: one the target requires, a comment on a send back, or a value the
// ticket holds already. A template's own field counts.
func TestMayTakeAsksTheMovesFields(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		s := &soak{world: w, t: t}
		lc := w.Agent("lead-coord", "box-c", "planner", apitest.WithScopes("read", "write", "decide", "propose"))
		w.editConfig(func(c map[string]any) { c["coordinators"] = body{"agents": []string{"lead-coord"}} })
		w.lead.Call("template.edit", apitest.P{"ws": apitest.PA, "key": "campaign"}, body{"target_kind": "ticket", "target": "task", "sections": []any{},
			"fields": []any{body{"name": "budget_line", "type": "text", "writable_by": "human"}}, "activate": true}).WantSuccess(t)
		move := func(key, to string, fields body) string {
			return s.suggest(w.coord, "ticket.transition", map[string]string{"key": key}, body{"to": to, "reason": "It helps.", "expected_version": s.version(key), "fields": fields})
		}
		set := func(key string, fields body) string {
			w.lead.Call("ticket.update", apitest.P{"key": key}, body{"expected_version": s.version(key), "fields": fields}).WantStatus(t, http.StatusOK)
			return key
		}
		ticket := func() string { return w.ticket(apitest.PA, "Old coupon banner") }
		of := func() string { return s.create("Spring sale", body{"template": "campaign"}) }
		approved := func() string {
			key := w.awaitingApproval(apitest.PA, "Round invoice totals")
			w.move(w.lead, key, "approved", nil)
			return key
		}
		for _, r := range []struct {
			what string
			make func() string
			want bool
		}{
			{"a Won't fix with its reason", func() string { return move(ticket(), "wont-fix", body{"wont_fix_reason": "A duplicate."}) }, true},
			{"a Won't fix with an approval comment", func() string {
				return move(ticket(), "wont-fix", body{"wont_fix_reason": "A duplicate.", "approval_comment": "Fine."})
			}, false},
			{"a Won't fix with the comment it has", func() string {
				return move(set(ticket(), body{"approval_comment": "Fine."}), "wont-fix", body{"wont_fix_reason": "A duplicate.", "approval_comment": "Fine."})
			}, true},
			{"a Won't fix with a template's people-only field", func() string {
				return move(of(), "wont-fix", body{"wont_fix_reason": "A duplicate.", "budget_line": "Spring"})
			}, false},
			{"a send back with an approval comment", func() string { return move(approved(), "in-review", body{"approval_comment": "One total is off."}) }, true},
		} {
			s.offered(r.what, r.make(), lc, r.want, r.want)
		}

		// Shape this is the agent's own move where agents_may_shape is on,
		// so it is made for no one and opens no people-only field.
		arcs := workflow.ArcWorkflowSeed()
		for i, st := range arcs.States {
			if st.Name == "to-shape" {
				arcs.States[i].RequiredFields = []string{"approval_comment"}
			}
		}
		shaper := w.Agent("shape-coord", "box-s", "planner", apitest.WithScopes("read", "write", "decide", "propose", "arcs"))
		for _, on := range []bool{false, true} {
			w.editConfig(func(c map[string]any) {
				c["coordinators"], c["arc_workflow"], c["agents_may_shape"] = body{"agents": []string{"shape-coord"}}, arcs, on
			})
			key := move(s.create("Gift wrap", body{"type": "arc"}), "to-shape", body{"approval_comment": "Fine."})
			s.offered(fmt.Sprintf("a Shape this with a comment it requires, agents_may_shape %v", on), key, shaper, !on, !on)
		}
		// It then needs no power either.
		for _, on := range []bool{false, true} {
			w.editConfig(func(c map[string]any) {
				c["coordinators"], c["agents_may_shape"] = body{"agents": []string{"shape-coord"}, "powers": body{"other_moves": false}}, on
				delete(c, "arc_workflow")
			})
			s.offered(fmt.Sprintf("a Shape this with other_moves off, agents_may_shape %v", on), move(s.create("Gift wrap", body{"type": "arc"}), "to-shape", nil), shaper, on, on)
		}
	})
}

// TestMayTakeAsksTheMovesWeighIn: a move's proposal that approves or sends
// back a ticket is offered to no coordinator the approval asks only to
// weigh in, whom the move refuses 403 weigh_in_only. An agent proposes one
// only before the state awaits a person.
func TestMayTakeAsksTheMovesWeighIn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		s := &soak{world: w, t: t}
		scopes := apitest.WithScopes("read", "write", "decide", "propose")
		asked, free := w.Agent("asked-coord", "box-a1", "planner", scopes), w.Agent("free-coord", "box-f", "builder", scopes)
		awaits := func(on bool) {
			w.editConfig(func(c map[string]any) {
				c["coordinators"] = body{"agents": []string{"asked-coord", "free-coord"}}
				for _, x := range c["workflow"].(map[string]any)["states"].([]any) {
					if st := x.(map[string]any); st["name"] == "approved" {
						st["awaits_human"] = on
					}
				}
			})
		}
		for _, r := range []struct {
			c     *apitest.Client
			share bool
			want  bool
		}{{asked, false, true}, {asked, true, false}, {free, true, true}} {
			awaits(false)
			key := w.awaitingApproval(apitest.PA, "Round invoice totals")
			w.move(w.lead, key, "approved", nil)
			p := s.suggest(w.coord, "ticket.transition", map[string]string{"key": key}, body{"to": "in-review", "reason": "One total is off.", "expected_version": s.version(key)})
			awaits(true)
			if r.share {
				w.lead.Call("approval.share", apitest.P{"key": key}, body{"idempotency_key": w.key("share"), "to": []string{"role:planner"}, "level": "weigh_in"}).
					WantStatus(t, http.StatusOK)
			}
			what := "a send back, the approval not shared"
			if r.share {
				what = "a send back, the planners asked only to weigh in"
			}
			s.offered(what, p, r.c, r.want, r.want)
		}
	})
}

// guard sets the guards of PA's edge from from to to, beside human_only.
func (s *soak) guard(c map[string]any, from, to string, guards body) {
	s.t.Helper()
	for _, x := range c["workflow"].(map[string]any)["transitions"].([]any) {
		if e := x.(map[string]any); e["to"] == to && slices.Contains(e["from"].([]any), any(from)) {
			g := body{"human_only": true}
			for k, v := range guards {
				g[k] = v
			}
			e["guards"] = g
			return
		}
	}
	s.t.Fatalf("no edge from %s to %s", from, to)
}

// TestMayTakeAsksTheMovesConfirmations: a move's proposal that needs a
// confirmation now, past an open wait or into a full column, is offered to
// a coordinator only while the power for it is on, as a person confirms it
// and a coordinator without the power is refused; with nothing to confirm,
// whatever the powers. An agent holding Admin confirms past each.
func TestMayTakeAsksTheMovesConfirmations(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		s := &soak{world: w, t: t}
		scopes := apitest.WithScopes("read", "write", "decide", "propose")
		lc, ops := w.Agent("lead-coord", "box-c", "planner", scopes), w.Agent("ops-bot", "box-o", "builder", scopes)
		w.lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "ops-bot"},
			body{"idempotency_key": w.key("admin"), "expected_version": s.member("ops-bot"), "access": "admin"}).WantStatus(t, http.StatusOK)
		wontFix := func(waits bool) func() string {
			return func() string {
				key := w.ticket(apitest.PA, "Old coupon banner")
				w.move(w.lead, key, "ready", nil)
				p := s.propose(w.coord, key)
				if waits {
					w.lead.Call("wait.add", apitest.P{"key": key}, body{"kind": "actor", "target": "pat", "reason": "Pat's sign-off."}).WantSuccess(t)
				}
				return p
			}
		}
		reopen := func() string {
			key := w.ticket(apitest.PA, "Old coupon banner")
			w.move(w.lead, key, "wont-fix", body{"fields": body{"wont_fix_reason": "A duplicate."}})
			return s.suggest(w.coord, "ticket.transition", map[string]string{"key": key}, body{"to": "ready", "reason": "Needed.", "expected_version": s.version(key)})
		}
		pastWait, intoFull := func(b body) { b["confirm_open_waits"] = true }, func(b body) { b["confirm_wip"] = true }
		for _, r := range []struct {
			what   string
			powers body
			wip    int
			make   func() string
			edit   func(body)
			want   bool
		}{
			{"a Won't fix past an open wait, pass_waits off", body{"pass_waits": false}, 0, wontFix(true), pastWait, false},
			{"a Won't fix past an open wait, only pass_waits on", body{"pass_wip": false, "pass_review": false}, 0, wontFix(true), pastWait, true},
			{"a Won't fix with no wait open, pass_waits off", body{"pass_waits": false}, 0, wontFix(false), nil, true},
			{"a reopen into a full column, pass_wip off", body{"pass_wip": false}, 1, reopen, intoFull, false},
			{"a reopen into a full column, only pass_wip on", body{"pass_waits": false, "pass_review": false}, 1, reopen, intoFull, true},
			{"a reopen into a column with room, pass_wip off", body{"pass_wip": false}, 90, reopen, nil, true},
		} {
			w.editConfig(func(c map[string]any) {
				c["coordinators"] = body{"agents": []string{"lead-coord"}, "powers": r.powers}
				delete(c, "columns")
				if r.wip > 0 {
					c["columns"] = body{"ready": body{"wip": r.wip}}
				}
				s.guard(c, "ready", "wont-fix", body{"no_open_waits": []string{"actor"}})
			})
			if r.wip == 1 {
				w.lead.Call("ticket.transition", apitest.P{"key": w.ticket(apitest.PA, "Gift cards")}, body{"to": "ready", "expected_version": 1, "confirm_wip": true}).
					WantStatus(t, http.StatusOK)
			}
			key := r.make()
			s.offeredWith(r.what, key, lc, r.want, r.want, r.edit)
			if !r.want {
				s.approve(w.lead, key, r.edit).WantStatus(t, http.StatusOK)
			}
			s.offeredWith(r.what, r.make(), ops, false, true, r.edit)
		}
	})
}

// TestCoordinatorDeniesWhatItIsNotOffered: a deny asks less than an
// approval. What stops a coordinator's approval of a move, and so takes
// the proposal off what it is offered, stops no deny: the ticket's claim,
// a people-only field, a role the edge names since, restore_to, a weigh-in
// or a confirmation whose power is off.
func TestCoordinatorDeniesWhatItIsNotOffered(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		s := &soak{world: w, t: t}
		lc := w.Agent("lead-coord", "box-c", "planner", apitest.WithScopes("read", "write", "decide", "propose", "arcs"))
		config := func(edit func(map[string]any)) {
			w.editConfig(func(c map[string]any) {
				c["coordinators"], c["claim_moves"] = body{"agents": []string{"lead-coord"}, "powers": body{"pass_waits": false}}, false
				edit(c)
			})
		}
		config(func(map[string]any) {})
		ready := func() string {
			key := w.ticket(apitest.PA, "Old coupon banner")
			w.move(w.lead, key, "ready", nil)
			return key
		}
		started := func(by *apitest.Client) string {
			key := ready()
			if by != nil {
				s.claim(by, key)
			}
			w.move(w.lead, key, "in-progress", nil)
			return key
		}
		for _, r := range []struct {
			what string
			make func() string
		}{
			{"a Won't fix in progress, unheld", func() string { return s.propose(w.coord, started(nil)) }},
			{"a Won't fix in progress, held by impl-1", func() string { return s.propose(w.coord, started(w.impl)) }},
			{"a Won't fix with an approval comment", func() string {
				key := ready()
				return s.suggest(w.coord, "ticket.transition", map[string]string{"key": key}, body{"to": "wont-fix", "expected_version": s.version(key),
					"fields": body{"wont_fix_reason": "A duplicate.", "approval_comment": "Fine."}})
			}},
			{"a restore elsewhere than restore_to", func() string {
				key := s.create("Gift wrap", body{"type": "arc"})
				s.try(w.lead, key, "dropped", body{"reason": "No budget."}).WantStatus(t, http.StatusOK)
				return s.suggest(w.coord, "ticket.transition", map[string]string{"key": key}, body{"to": "to-shape", "reason": "It has a budget.", "expected_version": s.version(key)})
			}},
			{"a Won't fix past an open wait, pass_waits off", func() string {
				config(func(c map[string]any) { s.guard(c, "ready", "wont-fix", body{"no_open_waits": []string{"actor"}}) })
				key := ready()
				w.lead.Call("wait.add", apitest.P{"key": key}, body{"kind": "actor", "target": "pat", "reason": "Pat's sign-off."}).WantSuccess(t)
				return s.propose(w.coord, key)
			}},
			{"a Won't fix whose edge names a role since", func() string {
				config(func(c map[string]any) { s.guard(c, "ready", "wont-fix", nil) })
				p := s.propose(w.coord, ready())
				config(func(c map[string]any) { s.guard(c, "ready", "wont-fix", body{"allowed_roles": []string{"reviewer"}}) })
				return p
			}},
			{"a send back the planners are asked only to weigh in on", func() string {
				awaits := func(on bool) {
					config(func(c map[string]any) {
						for _, x := range c["workflow"].(map[string]any)["states"].([]any) {
							if st := x.(map[string]any); st["name"] == "approved" {
								st["awaits_human"] = on
							}
						}
					})
				}
				key := w.awaitingApproval(apitest.PA, "Round invoice totals")
				w.move(w.lead, key, "approved", nil)
				p := s.suggest(w.coord, "ticket.transition", map[string]string{"key": key}, body{"to": "in-review", "reason": "One total is off.", "expected_version": s.version(key)})
				awaits(true)
				w.lead.Call("approval.share", apitest.P{"key": key}, body{"idempotency_key": w.key("share"), "to": []string{"role:planner"}, "level": "weigh_in"}).
					WantStatus(t, http.StatusOK)
				return p
			}},
		} {
			key := r.make()
			if may, a := mayApprove(lc, key), s.approve(lc, key, nil); may || a.Status < 300 {
				t.Errorf("%s: may_approve %v, and its approval answers %d; want neither", r.what, may, a.Status)
			}
			if d := s.deny(lc, key); d.Status != http.StatusOK {
				t.Errorf("%s: its deny answers %d %.260s, want 200", r.what, d.Status, d.Body)
			}
		}
	})
}
