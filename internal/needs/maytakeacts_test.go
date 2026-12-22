package needs_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/clock"
	"baton/internal/core"
	needspkg "baton/internal/needs"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestMayTakeNamesWhoMayAct: lead's may_take names an agent on a
// decision, a proposal or an approval exactly when that agent's own act on
// it passes, under each of the powers it leans on, in two workspaces. PA
// names lead-coord by handle and night-coord by role; PB names pb-coord
// alone, which PA does not, and lead-coord is in both. Each agent acts on
// a row of its own, so no act decides another's row. ops-bot, which holds
// Admin in PA and no setting names, is on no row, though its acts pass
// (decision.CoordinatorAgents says why). Every agent here holds the scopes
// the acts need; TestMayTakeNamesWhoMayActByConnection varies those.
func TestMayTakeNamesWhoMayAct(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		s := &soak{world: w, t: t}
		scopes, both := apitest.WithScopes("read", "write", "decide", "propose"), apitest.OnWorkspaces(apitest.PA, apitest.PB)
		lc := w.Agent("lead-coord", "box-c", "planner", scopes, both)
		nc := w.Agent("night-coord", "box-n", "dispatcher", scopes)
		pb := w.Agent("pb-coord", "box-p", "builder", scopes, both)
		w.Agent("ops-bot", "box-o", "builder", scopes)
		w.lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "ops-bot"},
			body{"idempotency_key": w.key("admin"), "expected_version": s.member("ops-bot"), "access": "admin"}).WantStatus(t, http.StatusOK)
		var cfg struct {
			ConfigVersion int64          `json:"config_version"`
			Config        map[string]any `json:"config"`
		}
		w.lead.Call("config.get", apitest.P{"ws": apitest.PB}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config["coordinators"] = body{"agents": []any{"pb-coord"}}
		w.lead.Call("config.change", apitest.P{"ws": apitest.PB}, body{"idempotency_key": w.key("config"), "expected_version": cfg.ConfigVersion, "config": cfg.Config}).
			WantStatus(t, http.StatusOK)

		raise := func(by *apitest.Client, ws, kind string) string {
			var out api.DecisionRaiseOut
			by.Call("decision.raise", apitest.P{"ws": ws}, body{"idempotency_key": w.key("raise"), "kind": kind, "addressee": apitest.LeadHandle,
				"question": "Does the gift card show its balance?", "options": []any{
					body{"key": "A", "label": "Yes", "explanation": "On the page.", "trade_off": "One more read"},
					body{"key": "B", "label": "No", "explanation": "By email.", "trade_off": "Slower"}},
				"recommendation": body{"option": "A", "reason": "People ask for it."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Decision.Key
		}
		propose := func(by *apitest.Client, ws string) string {
			var out api.ProposalCreateOut
			key := w.ticket(ws, "Old coupon banner")
			by.Call("proposal.create", apitest.P{"ws": ws}, body{"idempotency_key": w.key("propose"), "operation": "ticket.transition",
				"params": map[string]string{"key": key}, "reason": "A duplicate of an earlier ticket.",
				"body": body{"to": "wont-fix", "expected_version": s.version(key), "fields": body{"wont_fix_reason": "A duplicate."}}}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Proposal.Key
		}
		weigh := func(string) string {
			key := raise(w.impl, apitest.PA, "scope")
			var d api.DecisionGetOut
			w.lead.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
			w.lead.Call("decision.share", apitest.P{"key": key}, body{"idempotency_key": w.key("share"), "expected_version": d.Decision.Version,
				"to": []string{"role:planner"}, "level": "weigh_in"}).WantStatus(t, http.StatusOK)
			return key
		}
		answer := func(c *apitest.Client, key string) *apitest.Response {
			return s.reply(c, key, body{"kind": "option", "option": "A"})
		}
		approve := func(c *apitest.Client, key string) *apitest.Response { return s.try(c, key, "approved", nil) }
		rows := []struct {
			what, kind, ws string
			make           func(ws string) string
			act            func(*apitest.Client, string) *apitest.Response
		}{
			{"a decision", "decision", apitest.PA, func(ws string) string { return raise(w.impl, ws, "scope") }, answer},
			{"a decision whose kind names a role", "decision", apitest.PA, func(ws string) string { return raise(w.impl, ws, "reversal") }, answer},
			{"a decision lead-coord raised", "decision", apitest.PA, func(ws string) string { return raise(lc, ws, "scope") }, answer},
			{"a decision that asks planners to weigh in", "decision", apitest.PA, weigh, answer},
			{"a proposal", "proposal", apitest.PA, func(ws string) string { return propose(w.coord, ws) }, s.approveProposal},
			{"a proposal lead-coord made", "proposal", apitest.PA, func(ws string) string { return propose(lc, ws) }, s.approveProposal},
			{"an approval", "approval", apitest.PA, func(ws string) string { return w.awaitingApproval(ws, "Round invoice totals") }, approve},
			{"PB's decision", "decision", apitest.PB, func(ws string) string { return raise(w.impl, ws, "scope") }, answer},
			{"PB's proposal", "proposal", apitest.PB, func(ws string) string { return propose(lc, ws) }, s.approveProposal},
			{"PB's approval", "approval", apitest.PB, func(ws string) string { return w.awaitingApproval(ws, "Round invoice totals") }, approve},
		}
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
		named := 0
		for _, powers := range []body{nil, {"decisions": false}, {"proposals": false}, {"close": false}, {"review_moves": false}, {"own_work": false}, {"pass_roles": true}} {
			s.name(powers)
			set, _ := json.Marshal(powers)
			for _, r := range rows {
				agents := []*apitest.Client{lc, nc, pb}
				if r.ws == apitest.PB {
					agents = []*apitest.Client{lc, pb}
				}
				for _, c := range agents {
					key := r.make(r.ws)
					got, err := needspkg.MayTakeReads(core.WithClock(context.Background(), w.Clock), w.Store().R, lead, w.Clock.NowMs())
					if err != nil {
						t.Fatal(err)
					}
					names, ok := got.Names[r.kind+"/"+key]
					if !ok {
						t.Fatalf("powers %s: lead has no %s row for %s, %s", set, r.kind, key, r.what)
					}
					if slices.Contains(names, "ops-bot") {
						t.Errorf("powers %s, %s, %s: may_take %v names ops-bot, an Admin agent named nowhere", set, r.what, key, names)
					}
					has := slices.Contains(names, c.Handle)
					if has {
						named++
					}
					may := r.kind == "proposal" && mayApprove(c, key)
					a := r.act(c, key)
					if r.kind == "proposal" && may != (a.Status < 300) {
						t.Errorf("powers %s, %s, %s: may_approve %v to %s, whose act answers %d %.120s", set, r.what, key, may, c.Handle, a.Status, a.Body)
					}
					if has != (a.Status < 300) {
						t.Errorf("powers %s, %s, %s: may_take %v, but %s's act answers %d %s", set, r.what, key, names, c.Handle, a.Status, a.Body)
					}
				}
			}
		}
		if named == 0 {
			t.Error("no row named an agent")
		}
	})
}

// TestMayTakeNamesWhoMayActByConnection: may_take names a coordinator
// exactly when an act through one of its connections passes for people.
// With proposals off, which no row here turns off, an agent at edit and
// approve may still approve a document's edit as itself, and is
// deliberately not named: may_take is of coordinators. Every agent
// here is named by handle with the powers at their defaults, so its
// connections alone tell them apart: one that only reads, or lacks the
// scope the act needs; one revoked, never enrolled, expired or not listing
// the workspace; and pairs of them, where what no one connection holds
// whole names no one. A connection its person has not confirmed acts, so
// it names its agent. An agent at edit and approve is refused its own
// document edit, which a coordinator below that level approves.
func TestMayTakeNamesWhoMayActByConnection(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		s := &soak{world: w, t: t}
		all := []string{"read", "write", "decide", "propose"}
		on := func(handle, host string, scopes []string, ws ...string) *apitest.Client {
			return w.Agent(handle, host, "planner", apitest.WithScopes(scopes...), apitest.OnWorkspaces(ws...))
		}
		revoke := func(c *apitest.Client) *apitest.Client {
			w.lead.Call("connection.revoke", apitest.P{"handle": c.Handle, "id": c.ConnectionID}, body{"reason": "Its host is retired."}).WantStatus(t, http.StatusOK)
			return c
		}
		add := func(handle, host string) api.ConnectionAddOut {
			var added api.ConnectionAddOut
			w.lead.Call("connection.add", apitest.P{"handle": handle}, body{"idempotency_key": w.key("conn"), "host_label": host, "workspaces": []string{apitest.PA},
				"scopes": all, "confirm": apitest.Powers(all), "address_binding": "off", "responsible": apitest.LeadHandle, "expires_in_days": 1}).
				WantStatus(t, http.StatusCreated).JSON(t, &added)
			return added
		}
		agents := map[string][]*apitest.Client{
			"full-coord":    {on("full-coord", "box-f", all, apitest.PA)},
			"read-coord":    {on("read-coord", "box-r", []string{"read"}, apitest.PA)},
			"nodec-coord":   {on("nodec-coord", "box-n", []string{"read", "write"}, apitest.PA)},
			"nowrite-coord": {on("nowrite-coord", "box-w", []string{"read", "decide"}, apitest.PA)},
			"gone-coord":    {revoke(on("gone-coord", "box-g", all, apitest.PA))},
			"away-coord":    {revoke(on("away-coord", "box-a1", all, apitest.PA)), on("away-coord", "box-a2", all, apitest.PB)},
			"split-coord":   {on("split-coord", "box-s1", []string{"read"}, apitest.PA), on("split-coord", "box-s2", all, apitest.PB)},
			"pair-coord":    {on("pair-coord", "box-p1", []string{"read"}, apitest.PA), on("pair-coord", "box-p2", all, apitest.PA)},
			"halves-coord":  {on("halves-coord", "box-h1", []string{"read", "decide"}, apitest.PA), on("halves-coord", "box-h2", []string{"read", "write"}, apitest.PA)},
			"arcs-coord":    {on("arcs-coord", "box-e", append(slices.Clone(all), "arcs"), apitest.PA)},
			"approve-coord": {on("approve-coord", "box-v", append(slices.Clone(all), "arcs_approve"), apitest.PA)},
			"level-coord":   {on("level-coord", "box-t", []string{"read", "arcs_approve"}, apitest.PA)},
			"levels-coord":  {on("levels-coord", "box-l1", append(slices.Clone(all), "arcs_approve"), apitest.PA), on("levels-coord", "box-l2", all, apitest.PA)},
			"code-coord":    {revoke(on("code-coord", "box-c1", all, apitest.PA))},
			"new-coord":     {revoke(on("new-coord", "box-c2", all, apitest.PA))},
		}
		add("code-coord", "box-c3") // its code is never used
		added := add("new-coord", "box-c4")
		var enrolled api.ConnectionEnrollOut
		install := clock.Secret(16)
		w.Token(added.EnrolmentCode).Call("connection.enroll", nil, body{"install_id": install, "host_label": "box-c4", "client_version": apitest.ClientVersion}).
			WantStatus(t, http.StatusCreated).JSON(t, &enrolled)
		var started api.SessionStartOut
		w.Token(enrolled.ConnectionToken).Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PA: "planner"}, "install_id": install,
			"host_label": "box-c4", "client_version": apitest.ClientVersion}).WantStatus(t, http.StatusCreated).JSON(t, &started)
		agents["new-coord"] = append(agents["new-coord"], w.Token(started.SessionToken))
		handles := slices.Sorted(maps.Keys(agents))
		// A people-only move that approves a plan, so that an agent proposes it.
		arcs := workflow.ArcWorkflowSeed()
		arcs.Transitions = append(arcs.Transitions, workflow.Transition{From: []string{"plan-review"}, To: "checking", Guards: workflow.Guards{HumanOnly: true}})
		w.editConfig(func(c map[string]any) {
			c["coordinators"], c["arc_workflow"] = body{"agents": handles}, arcs
		})

		edit := func(by *apitest.Client) string {
			var doc api.DocAck
			w.lead.Call("doc.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("doc"), "title": "Gift cards", "text": soakDoc}).
				WantStatus(t, http.StatusCreated).JSON(t, &doc)
			var out api.DocProposeOut
			by.Call("doc.propose", apitest.P{"ws": apitest.PA, "doc": doc.Doc}, body{"idempotency_key": w.key("edit"), "read": 1, "sections": []string{"h2"},
				"text": soakDocNext, "reason": "The balance moves to the page."}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Proposal
		}
		answer := func(c *apitest.Client, key string) *apitest.Response {
			return s.reply(c, key, body{"kind": "option", "option": "A"})
		}
		approve := func(c *apitest.Client, key string) *apitest.Response { return s.approve(c, key, nil) }
		arc := func() string { return s.create("Gift cards at the till", body{"type": "arc"}) }
		focus := s.create("Refunds at the till", body{"type": "arc"})
		focused := 0
		few := []string{"approve-coord", "arcs-coord", "full-coord", "levels-coord"}
		rows := []struct {
			what, kind string
			make       func(by *apitest.Client) string // "" when by can't make it
			act        func(*apitest.Client, string) *apitest.Response
			named      []string // of those make gives a row
		}{
			{"a decision", "decision", func(*apitest.Client) string { return w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil) }, answer,
				[]string{"approve-coord", "arcs-coord", "full-coord", "halves-coord", "levels-coord", "new-coord", "nowrite-coord", "pair-coord"}},
			{"an approval", "approval", func(*apitest.Client) string { return w.awaitingApproval(apitest.PA, "Round invoice totals") },
				func(c *apitest.Client, key string) *apitest.Response { return s.try(c, key, "approved", nil) },
				[]string{"approve-coord", "arcs-coord", "full-coord", "halves-coord", "levels-coord", "new-coord", "nodec-coord", "pair-coord"}},
			{"a move's proposal", "proposal", func(*apitest.Client) string { return s.propose(w.coord, w.ticket(apitest.PA, "Old coupon banner")) }, approve,
				[]string{"approve-coord", "arcs-coord", "full-coord", "halves-coord", "levels-coord", "new-coord", "nodec-coord", "pair-coord"}},
			{"a document's edit", "proposal", func(*apitest.Client) string { return edit(w.impl) }, approve,
				[]string{"approve-coord", "arcs-coord", "full-coord", "halves-coord", "levels-coord", "new-coord", "nodec-coord", "pair-coord"}},
			{"its own document edit", "proposal", func(by *apitest.Client) string {
				if !slices.Contains(few, by.Handle) {
					return ""
				}
				return edit(by)
			}, approve, []string{"arcs-coord", "full-coord", "levels-coord"}},
			{"a focus change", "proposal", func(*apitest.Client) string {
				next := []body{{"arc": focus}}
				if focused%2 == 1 {
					next = []body{}
				}
				return s.suggest(w.lead, "focus.change", nil, body{"expected_version": focused, "next": next})
			}, func(c *apitest.Client, key string) *apitest.Response {
				r := approve(c, key)
				if r.Status < 300 {
					focused++
				}
				return r
			}, []string{"approve-coord", "arcs-coord", "level-coord", "levels-coord"}},
			{"an arc's move", "proposal", func(*apitest.Client) string {
				key := arc()
				return s.suggest(w.coord, "ticket.transition", map[string]string{"key": key}, body{"to": "dropped", "expected_version": s.version(key), "reason": "No budget."})
			}, approve, []string{"approve-coord", "arcs-coord", "levels-coord"}},
			{"moves of two arcs", "proposal", func(*apitest.Client) string {
				one, two := arc(), arc()
				return s.suggest(w.coord, "arcs.move", nil, body{"moves": []body{{"key": one, "to": "to-shape", "expected_version": s.version(one)},
					{"key": two, "to": "to-shape", "expected_version": s.version(two)}}})
			}, approve, []string{"approve-coord", "arcs-coord", "levels-coord"}},
			{"a change of a step coordinators own", "proposal", func(*apitest.Client) string {
				key := arc()
				var it api.ItemAddOut
				w.lead.Call("item.add", apitest.P{"key": key}, body{"idempotency_key": w.key("step"), "text": "Shoppers see the balance", "done_when": "A shopper sees it",
					"owner": "role:planner"}).
					WantSuccess(t).JSON(t, &it)
				return s.suggest(w.coord, "item.update", map[string]string{"key": key, "id": it.Item.ID}, body{"expected_version": 1, "fields": body{"text": "Shoppers see it on the page"}})
			}, approve, []string{"approve-coord", "arcs-coord", "full-coord", "halves-coord", "levels-coord", "new-coord", "nodec-coord", "pair-coord"}},
			{"a change of a step impl-1 owns", "proposal", func(*apitest.Client) string {
				key := arc()
				var it api.ItemAddOut
				w.lead.Call("item.add", apitest.P{"key": key}, body{"idempotency_key": w.key("step"), "text": "Shoppers see the balance", "done_when": "A shopper sees it",
					"owner": w.impl.Handle}).
					WantSuccess(t).JSON(t, &it)
				return s.suggest(w.coord, "item.update", map[string]string{"key": key, "id": it.Item.ID}, body{"expected_version": 1, "fields": body{"text": "Shoppers see it on the page"}})
			}, approve, nil},
			{"an arc's plan approval", "proposal", func(by *apitest.Client) string {
				if !slices.Contains(few, by.Handle) {
					return "" // each plan holds one of the six claims there may be
				}
				key, _ := arcPlanBy(t, w, w.impl, "Gift cards by post", 1, false)
				return s.suggest(w.coord, "ticket.transition", map[string]string{"key": key}, body{"to": "checking", "expected_version": s.version(key)})
			}, approve, []string{"approve-coord", "levels-coord"}},
		}
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
		namesAt := func(kind, key string, now int64) []string {
			got, err := needspkg.MayTakeReads(core.WithClock(context.Background(), w.Clock), w.Store().R, lead, now)
			if err != nil {
				t.Fatal(err)
			}
			names, ok := got.Names[kind+"/"+key]
			if !ok {
				t.Fatalf("lead has no %s row for %s", kind, key)
			}
			return names
		}
		for _, r := range rows {
			var named []string
			for _, h := range handles {
				key := r.make(agents[h][0])
				if key == "" {
					continue
				}
				names := namesAt(r.kind, key, w.Clock.NowMs())
				has, passed := slices.Contains(names, h), false
				var last *apitest.Response
				for _, c := range agents[h] {
					may := r.kind == "proposal" && mayApprove(c, key)
					if last = r.act(c, key); r.kind == "proposal" && may != (last.Status < 300) {
						t.Errorf("%s, %s: may_approve %v to %s on %s, whose act answers %d %.120s", r.what, key, may, h, c.HostLabel, last.Status, last.Body)
					}
					if last.Status < 300 {
						passed = true
						break
					}
				}
				if has != passed {
					t.Errorf("%s, %s: may_take %v, but %s's act through %d connections answers %d %.300s", r.what, key, names, h, len(agents[h]), last.Status, last.Body)
				}
				if passed {
					named = append(named, h)
				}
			}
			if !slices.Equal(named, r.named) {
				t.Errorf("%s: the acts of %v pass, want %v", r.what, named, r.named)
			}
		}

		// new-coord's connection lasts a day.
		key := w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil)
		if names := namesAt("decision", key, w.Clock.NowMs()); !slices.Contains(names, "new-coord") {
			t.Errorf("may_take %v, want new-coord among them", names)
		}
		if names := namesAt("decision", key, w.Clock.NowMs()+25*time.Hour.Milliseconds()); slices.Contains(names, "new-coord") || !slices.Contains(names, "full-coord") {
			t.Errorf("a day later: may_take %v, want full-coord and not new-coord, whose connection expired", names)
		}

		// A coordinator's own needs.get offers what its session may do.
		w.ask(w.impl, w.ticket(apitest.PA, "Totals on the receipt"), core.AudienceAnyHuman)
		for _, x := range []struct {
			handle                    string
			decide, approvals, answer bool
		}{{"full-coord", true, true, true}, {"read-coord", false, false, false}, {"nodec-coord", false, true, true}, {"nowrite-coord", true, false, false}} {
			var out api.NeedsGetOut
			agents[x.handle][0].Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			rows := map[string]int{}
			for _, sec := range out.Sections {
				rows[sec.Section] = len(sec.Rows)
			}
			if rows[api.SectionDecide] > 0 != x.decide || rows[api.SectionApprove] > 0 != x.approvals || rows[api.SectionAnswer] > 0 != x.answer {
				t.Errorf("%s's needs.get lists %v, want Decide rows %v, Approve rows %v and Answer rows %v", x.handle, rows, x.decide, x.approvals, x.answer)
			}
		}

		// The level that approves a document's edit is no use without write:
		// neither owed.list nor may_approve offers the edit.
		edited := edit(w.impl)
		for handle, want := range map[string]bool{"approve-coord": true, "level-coord": false} {
			c := agents[handle][0]
			var owed api.OwedListOut
			c.Call("owed.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &owed)
			lists := slices.ContainsFunc(owed.Rows, func(r api.OwedRow) bool { return r.Operation == "doc.save" })
			var got struct {
				Proposal struct {
					MayApprove bool `json:"may_approve"`
				} `json:"proposal"`
			}
			c.Call("proposal.get", apitest.P{"key": edited}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			if lists != want || got.Proposal.MayApprove != want {
				t.Errorf("%s: owed.list lists a document's edit %v, may_approve %v; want %v", handle, lists, got.Proposal.MayApprove, want)
			}
		}
	})
}

// TestMayTakeNamesArcMoves: an arc's move names a coordinator, in
// may_take, in its own Approve rows and in may_approve, exactly when its
// approval passes: along an edge with allowed_roles, alone and among
// arcs.move's, and out of a dropped arc, which a coordinator restores only
// to where it was dropped from (restore_to).
func TestMayTakeNamesArcMoves(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		s := &soak{world: w, t: t}
		scopes := apitest.WithScopes("read", "write", "decide", "propose", "arcs")
		// lead reads a role's move only while it holds the role.
		w.lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": apitest.LeadHandle}, body{"idempotency_key": w.key("role"),
			"expected_version": s.member(apitest.LeadHandle), "roles": []string{"owner", "dispatcher"}}).WantStatus(t, http.StatusOK)
		agents := []*apitest.Client{w.Agent("arcs-coord", "box-e", "planner", scopes), w.Agent("disp-coord", "box-d", "dispatcher", scopes)}
		arcs := workflow.ArcWorkflowSeed()
		for i, tr := range arcs.Transitions {
			if tr.To == "to-shape" && slices.Contains(tr.From, "idea") {
				arcs.Transitions[i].Guards.AllowedRoles = []string{"dispatcher"}
			}
		}
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
		move := func(to string, dropped bool) string {
			key := s.create("Gift wrap", body{"type": "arc"})
			if dropped {
				s.try(w.lead, key, "dropped", body{"reason": "No budget."}).WantStatus(t, http.StatusOK)
			}
			return s.suggest(w.coord, "ticket.transition", map[string]string{"key": key}, body{"to": to, "reason": "It has a budget.", "expected_version": s.version(key)})
		}
		moves := func(to string, dropped bool) string {
			key := s.create("Gift wrap", body{"type": "arc"})
			if dropped {
				s.try(w.lead, key, "dropped", body{"reason": "No budget."}).WantStatus(t, http.StatusOK)
			}
			return s.suggest(w.coord, "arcs.move", nil, body{"moves": []body{{"key": key, "to": to, "reason": "It has a budget.", "expected_version": s.version(key)}}})
		}
		both := []string{"arcs-coord", "disp-coord"}
		for _, pass := range []bool{false, true} {
			w.editConfig(func(c map[string]any) {
				c["coordinators"], c["arc_workflow"] = body{"agents": both, "powers": body{"pass_roles": pass}}, arcs
			})
			byRole := []string{"disp-coord"}
			if pass {
				byRole = both
			}
			for _, r := range []struct {
				what  string
				make  func() string
				named []string
			}{
				{"a move along a role's edge", func() string { return move("to-shape", false) }, byRole},
				{"arcs.move along a role's edge", func() string { return moves("to-shape", false) }, byRole},
				{"a restore to restore_to", func() string { return move("idea", true) }, both},
				{"a restore elsewhere", func() string { return move("to-shape", true) }, nil},
				{"arcs.move's restore elsewhere", func() string { return moves("to-shape", true) }, nil},
			} {
				for _, c := range agents {
					key := r.make()
					got, err := needspkg.MayTakeReads(core.WithClock(context.Background(), w.Clock), w.Store().R, lead, w.Clock.NowMs())
					if err != nil {
						t.Fatal(err)
					}
					names, ok := got.Names["proposal/"+key]
					if !ok {
						t.Fatalf("lead has no row for %s, %s", key, r.what)
					}
					want := slices.Contains(r.named, c.Handle)
					var own api.NeedsGetOut
					c.Call("needs.get", apitest.P{"section": "approve", "limit": "50"}, nil).WantStatus(t, http.StatusOK).JSON(t, &own)
					row := slices.ContainsFunc(own.Sections, func(sec api.NeedsSection) bool {
						return slices.ContainsFunc(sec.Rows, func(o api.OwedRow) bool { return o.Object == key })
					})
					may := mayApprove(c, key)
					a := s.approve(c, key, nil)
					if has := slices.Contains(names, c.Handle); has != want || row != want || may != want || (a.Status < 300) != want {
						t.Errorf("pass_roles %v, %s, %s: may_take %v, its own row %v, may_approve %v, and its act answers %d %.200s; want %v", pass, r.what, c.Handle, names, row, may, a.Status, a.Body, want)
					}
				}
			}
		}
	})
}

// mayApprove is may_approve on proposal key as c reads it; false where c
// can't read it.
func mayApprove(c *apitest.Client, key string) bool {
	r := c.Call("proposal.get", apitest.P{"key": key}, nil)
	var got struct {
		Proposal struct {
			MayApprove bool `json:"may_approve"`
		} `json:"proposal"`
	}
	return r.Status == http.StatusOK && json.Unmarshal(r.Body, &got) == nil && got.Proposal.MayApprove
}
