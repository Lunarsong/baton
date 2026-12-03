package ticket_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// omittedViolations is how many violations a refusal counts under omitted.
func omittedViolations(p *problem.Problem) int {
	if o, ok := p.Extra["omitted"].(map[string]any); ok && o["violations"] != nil {
		return int(o["violations"].(float64))
	}
	return 0
}

// requiredOf reads a state's required fields through config.get, the
// operation a refusal names for them.
func requiredOf(t *testing.T, c *apitest.Client, ws, state string) map[string]bool {
	t.Helper()
	var out api.ConfigGetOut
	c.Call("config.get", apitest.P{"ws": ws}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	got := map[string]bool{}
	for _, s := range out.Config.Workflow.States {
		if s.Name == state {
			for _, f := range s.RequiredFields {
				got["fields."+f] = true
			}
		}
	}
	return got
}

// TestRefusalPointsToFullList: a ticket write refused with more violations
// than its 1.5 KB holds lists those that fit, counts the rest under
// omitted, and its fix names an operation that lists them all, which does
// (slice 1 ruling R14): for a create or an update missing many required
// fields, config.get, whose required_fields of the state are every one the
// write must send or keep; for violations of other kinds, such as fields
// the config does not define or values outside a field's, config.get, which
// lists every field it does with its values; for assignees who are not
// members, member.list, which lists every member. (A move's missing fields
// are TestManyRequiredFieldsListed's: ticket.get.) Guards fit_names_rest,
// assignee_pointer.
func TestRefusalPointsToFullList(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		const n = 30
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		configPath := "config.get (GET /v1/workspaces/" + apitest.PA + "/config)"

		check := func(what string, r *apitest.Response, code, wantInFix string, all []string, source map[string]bool) {
			t.Helper()
			status := http.StatusUnprocessableEntity
			if code == problem.CodeValidationFailed {
				status = http.StatusBadRequest
			}
			p := wantRefusalFits(t, what, r, status, code)
			left := omittedViolations(p)
			if left == 0 || len(p.Violations)+left != len(all) {
				t.Fatalf("%s: %d violations listed and %d omitted, want %d in all, some left out", what, len(p.Violations), left, len(all))
			}
			if !strings.Contains(p.Fix, fmt.Sprintf("violations lists %d of the %d;", len(p.Violations), len(all))) || !strings.Contains(p.Fix, wantInFix) {
				t.Errorf("%s: fix %q does not name %q for the rest", what, p.Fix, wantInFix)
			}
			for _, f := range all {
				if !source[f] {
					t.Errorf("%s: %s, which the refusal counts, is not where its fix points", what, f)
				}
			}
		}

		// A create missing every one of the initial state's 30 required
		// fields.
		names := manyFields(w, n)
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			req := state(t, cfg, "in-progress")["required_fields"]
			state(t, cfg, "backlog")["required_fields"] = req
		})
		var all []string
		for _, name := range names {
			all = append(all, "fields."+name)
		}
		r := agent.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Checkout flow: wrong total", "idempotency_key": "PA:pointer:1"})
		check("create", r, problem.CodeRequiredFieldsMissing, configPath+" names them all, as the required_fields of backlog, the initial state.",
			all, requiredOf(t, w.lead, apitest.PA, "backlog"))

		// An update emptying all 30 of in-progress's.
		filled := body{}
		for _, name := range names {
			filled[name] = "filled"
		}
		key := w.create(agent, apitest.PA, body{"fields": filled})
		w.move(agent, key, "ready", nil)
		w.move(agent, key, "in-progress", nil)
		empty := body{}
		for _, name := range names {
			empty[name] = ""
		}
		r = w.update(agent, key, body{"fields": empty})
		check("update", r, problem.CodeRequiredFieldsMissing, configPath+" names them all, as the required_fields of in-progress.",
			all, requiredOf(t, w.lead, apitest.PA, "in-progress"))

		// A create naming 30 fields the config does not define.
		undefined := body{"title": "Checkout flow: wrong total", "idempotency_key": "PA:pointer:2", "fields": body{}}
		for _, name := range names {
			undefined["fields"].(body)[name] = "filled"
		}
		var unknown []string
		for i := 0; i < 50-n; i++ {
			name := fmt.Sprintf("u%02d_", i) + strings.Repeat("y", 36)
			undefined["fields"].(body)[name] = "x"
			unknown = append(unknown, "fields."+name)
		}
		r = agent.Call("ticket.create", apitest.P{"ws": apitest.PA}, undefined)
		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		notDefined := map[string]bool{}
		for _, f := range unknown {
			if _, ok := cfg.Config.Fields[strings.TrimPrefix(f, "fields.")]; !ok {
				notDefined[f] = true
			}
		}
		check("undefined fields", r, problem.CodeInvalidReference, configPath+" lists every field, type, priority and label the config defines",
			unknown, notDefined)
		if raw, _ := json.Marshal(cfg.Config.Fields); len(raw) == 0 {
			t.Error("config.get lists no fields")
		}

		// A create with 20 labels the config does not declare and 10
		// assignees who are not members, all of 40 characters: the labels
		// come first, so the assignees are left out, and the fix names
		// member.list, which lists every member, beside config.get, which
		// lists every label (finding budgets-04). Guard assignee_pointer.
		var labels, assignees []string
		for i := 0; i < 20; i++ {
			labels = append(labels, fmt.Sprintf("l%02d_", i)+strings.Repeat("z", 36))
		}
		for i := 0; i < 10; i++ {
			assignees = append(assignees, fmt.Sprintf("n%02d-", i)+strings.Repeat("q", 36))
		}
		r = agent.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Checkout flow: wrong total", "idempotency_key": "PA:pointer:3",
			"labels": labels, "assignees": assignees, "fields": filled}) // backlog's required fields
		p := wantRefusalFits(t, "labels and assignees", r, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		listedAssignees := 0
		for _, v := range p.Violations {
			if v.Field == "assignees" {
				listedAssignees++
			}
		}
		if left := omittedViolations(p); left == 0 || len(p.Violations)+left != 30 || listedAssignees == 10 {
			t.Fatalf("labels and assignees: %d listed (%d assignees) and %d omitted; want 30 in all, assignees among those left out", len(p.Violations), listedAssignees, left)
		}
		membersPath := "member.list (GET /v1/workspaces/" + apitest.PA + "/members) lists every member"
		if !strings.Contains(p.Fix, membersPath) || !strings.Contains(p.Fix, configPath) {
			t.Errorf("labels and assignees: fix %q does not name %q and %q for the rest", p.Fix, membersPath, configPath)
		}
		var members api.MemberListOut
		w.lead.CallQuery("member.list", apitest.P{"ws": apitest.PA}, url.Values{"limit": {"200"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &members)
		isMember := map[string]bool{}
		for _, m := range members.Members {
			isMember[m.Handle] = true
		}
		if members.NextCursor != "" || len(isMember) == 0 {
			t.Fatalf("member.list of PA: %d members, cursor %q", len(isMember), members.NextCursor)
		}
		for _, h := range assignees {
			if isMember[h] {
				t.Errorf("member.list lists %s, which the refusal counts as no member", h)
			}
		}
		declared := map[string]bool{}
		for _, l := range cfg.Config.Labels {
			declared[l] = true
		}
		for _, l := range labels {
			if declared[l] {
				t.Errorf("config.get declares %s, which the refusal counts as undeclared", l)
			}
		}

		// A create giving 20 enum fields a value outside their values,
		// beside backlog's 30 required fields (50 in all, the schema's
		// limit): config.get lists each field's values.
		var enums []string
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			fields := cfg["fields"].(map[string]any)
			for i := 0; i < 50-n; i++ {
				name := fmt.Sprintf("e%02d_", i) + strings.Repeat("v", 36)
				enums = append(enums, "fields."+name)
				fields[name] = map[string]any{"type": "enum", "values": []any{"one", "two"}}
			}
		})
		bad := body{}
		for _, f := range enums {
			bad[strings.TrimPrefix(f, "fields.")] = "three"
		}
		for _, name := range names {
			bad[name] = "filled" // backlog's required fields
		}
		r = agent.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Checkout flow: wrong total", "idempotency_key": "PA:pointer:4",
			"fields": bad})
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		outside := map[string]bool{}
		for _, f := range enums {
			if def, ok := cfg.Config.Fields[strings.TrimPrefix(f, "fields.")]; ok && !slices.Contains(def.Values, "three") {
				outside[f] = true
			}
		}
		check("invalid field values", r, problem.CodeValidationFailed, configPath+" lists every field, type, priority and label the config defines",
			enums, outside)
	})
}

// TestRefusedMovePointsToEveryMove: a move the workflow does not allow is
// refused with the allowed moves that fit 1.5 KB, the rest counted under
// omitted, and a fix naming ticket.get, whose next_transitions lists every
// one (slice 1 ruling R14). Guard fit_names_rest.
func TestRefusedMovePointsToEveryMove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		const n = 30
		w := newWorld(t, engine)
		var targets []string
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			wf := cfg["workflow"].(map[string]any)
			for i := 0; i < n; i++ {
				name := fmt.Sprintf("s%02d-", i) + strings.Repeat("z", 36)
				targets = append(targets, name)
				wf["states"] = append(wf["states"].([]any), map[string]any{"name": name, "category": "active"})
				wf["transitions"] = append(wf["transitions"].([]any), map[string]any{"from": []any{"backlog"}, "to": name})
			}
		})
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, nil)
		r := w.try(agent, key, "nowhere", nil)
		p := wantRefusalFits(t, "a move to nowhere", r, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
		left := 0
		if o, ok := p.Extra["omitted"].(map[string]any); ok && o["allowed"] != nil {
			left = int(o["allowed"].(float64))
		}
		listed, _ := p.Extra["allowed"].([]any)
		if left == 0 || !strings.Contains(p.Fix, fmt.Sprintf("allowed lists %d of the %d; ticket.get (GET /v1/tickets/%s) lists every one in next_transitions.", len(listed), len(listed)+left, key)) {
			t.Errorf("%d allowed listed, %d omitted, fix %q", len(listed), left, p.Fix)
		}
		next := map[string]bool{}
		for _, tg := range w.get(agent, key, nil).NextTransitions {
			next[tg.To] = true
		}
		for _, name := range targets {
			if !next[name] {
				t.Errorf("ticket.get's next_transitions does not list %s", name)
			}
		}
	})
}
