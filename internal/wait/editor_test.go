package wait_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
	"baton/internal/workflow"
	"baton/internal/workspace"
)

func (w *world) validate(cfg workflow.Config, m map[string]string) api.ConfigValidateOut {
	w.t.Helper()
	b := body{"config": cfg}
	if m != nil {
		b["state_map"] = m
	}
	var out api.ConfigValidateOut
	w.lead.Call("config.validate", apitest.P{"ws": apitest.PA}, b).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out
}

func keyed(vs []problem.Violation) string {
	var out []string
	for _, v := range vs {
		out = append(out, v.Code+" "+v.Field)
	}
	return fmt.Sprint(out)
}

// TestValidateMatchesChange (slice 2d plan, ruling 10): config.validate
// takes config.change's code path, state map included: the same
// violations for a config change refuses, valid for one it accepts, with
// the preview's effects. Guard validate_same_path.
func TestValidateMatchesChange(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a, b := w.ticket(w.impl, nil), w.ticket(w.impl, nil)
		w.walk(a, "approved")
		w.walk(b, "approved")
		cfg, v := w.typedConfig()
		next := without(cfg, "approved")
		for _, m := range []map[string]string{nil, {"ready": "backlog"}, {"approved": "done"}} {
			got := w.validate(next, m)
			p := w.change(w.lead, next, v, m).WantProblem(t, http.StatusUnprocessableEntity, "config_invalid")
			if got.Valid || keyed(got.Violations) != keyed(p.Violations) {
				t.Errorf("map %v: validate %s, change %s", m, keyed(got.Violations), keyed(p.Violations))
			}
		}
		m := map[string]string{"approved": "in-review"}
		got := w.validate(next, m)
		if !got.Valid || len(got.Effects) == 0 {
			t.Fatalf("a valid map: %+v", got)
		}
		e := got.Effects[0]
		if e.State != "approved" || e.Remapped != 2 || e.RemapTo != "in-review" || fmt.Sprint(e.Tickets) != fmt.Sprint([]string{a, b}) {
			t.Errorf("effects: %+v", got.Effects)
		}
		removed := false
		for _, c := range got.Changes {
			removed = removed || (c.Path == "states.approved" && c.After == "")
		}
		if !removed {
			t.Errorf("changes: %+v", got.Changes)
		}
		w.change(w.lead, next, v, m).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestRemapHookRequired (slice 2d plan, section 4: fail closed): with no
// remap hook registered, config.change refuses a state map that moves
// tickets rather than store the config and strand them. Guard remap_hook.
func TestRemapHookRequired(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a := w.ticket(w.impl, nil)
		w.walk(a, "approved")
		cfg, v := w.typedConfig()
		w.AllowInternal()
		workspace.UseRemapper(nil)
		defer workspace.UseRemapper(ticket.Remap)
		w.change(w.lead, without(cfg, "approved"), v, map[string]string{"approved": "in-review"}).WantStatus(t, http.StatusInternalServerError)
		workspace.UseRemapper(ticket.Remap)
		if _, now := w.typedConfig(); now != v || w.state(a).State != "approved" {
			t.Errorf("config_version %d (was %d), %s in %s", now, v, a, w.state(a).State)
		}
		w.Check(t)
	})
}

// TestRemapFlagsFieldsMissing (R31; slice 2d plan, section 4): a remap
// never enforces the new state's required fields; the event names those
// missing, and config.validate counts the tickets that will show them.
// Guard remap_fields_flagged.
func TestRemapFlagsFieldsMissing(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a := w.ticket(w.impl, nil)
		w.walk(a, "approved")
		cfg, v := w.typedConfig()
		next := without(cfg, "approved")
		next.Workflow.States = append(next.Workflow.States, workflow.State{Name: "staging", Category: workflow.CategoryReview,
			RequiredFields: []string{"approval_comment"}})
		next.Workflow.Transitions = append(next.Workflow.Transitions, workflow.Transition{From: []string{"in-review"}, To: "staging"},
			workflow.Transition{From: []string{"staging"}, To: "done"})
		m := map[string]string{"approved": "staging"}
		got := w.validate(next, m)
		found := false
		for _, e := range got.Effects {
			found = found || (e.State == "staging" && e.FieldsMissing == 1)
		}
		if !found {
			t.Errorf("effects: %+v", got.Effects)
		}
		head := w.head(apitest.PA)
		w.change(w.lead, next, v, m).WantStatus(t, http.StatusOK)
		if n := w.count(`SELECT COUNT(*) FROM event WHERE type = 'ticket.state_remapped' AND seq > ? AND payload LIKE '%"fields_missing":["fields.approval_comment"]%'`, head); n != 1 {
			t.Errorf("%d remaps name the missing field, want 1", n)
		}
		w.Check(t)
	})
}

// TestRemapRecordsLabels (R190, FM-1): ticket.state_remapped records the
// removed and the target states' labels beside their keys, so the ticket's
// notice names a removed state as it was shown; a state with no label
// records none.
func TestRemapRecordsLabels(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a := w.ticket(w.impl, nil)
		w.walk(a, "approved")
		cfg, v := w.typedConfig()
		for i := range cfg.Workflow.States {
			if cfg.Workflow.States[i].Name == "approved" {
				cfg.Workflow.States[i].Label = "Signed off"
			}
		}
		w.change(w.lead, cfg, v, nil).WantStatus(t, http.StatusOK)
		next := without(cfg, "approved")
		next.Workflow.States = append(next.Workflow.States, workflow.State{Name: "staging", Label: "Staging", Category: workflow.CategoryReview})
		next.Workflow.Transitions = append(next.Workflow.Transitions, workflow.Transition{From: []string{"in-review"}, To: "staging"},
			workflow.Transition{From: []string{"staging"}, To: "done"})
		head := w.head(apitest.PA)
		w.change(w.lead, next, v+1, map[string]string{"approved": "staging"}).WantStatus(t, http.StatusOK)
		if n := w.count(`SELECT COUNT(*) FROM event WHERE type = 'ticket.state_remapped' AND seq > ? AND payload LIKE '%"from":"approved","from_label":"Signed off"%'
			AND payload LIKE '%"to":"staging","to_label":"Staging"%'`, head); n != 1 {
			t.Errorf("%d remaps record both states' labels beside their keys, want 1", n)
		}
		// An unlabelled state records no label.
		cfg, v = w.typedConfig()
		back := without(cfg, "staging")
		back.Workflow.States = append(back.Workflow.States, workflow.State{Name: "shipping", Category: workflow.CategoryReview})
		back.Workflow.Transitions = append(back.Workflow.Transitions, workflow.Transition{From: []string{"in-review"}, To: "shipping"},
			workflow.Transition{From: []string{"shipping"}, To: "done"})
		head = w.head(apitest.PA)
		w.change(w.lead, back, v, map[string]string{"staging": "shipping"}).WantStatus(t, http.StatusOK)
		if n := w.count(`SELECT COUNT(*) FROM event WHERE type = 'ticket.state_remapped' AND seq > ? AND payload LIKE '%"from_label":"Staging"%'
			AND payload NOT LIKE '%"to_label"%'`, head); n != 1 {
			t.Errorf("%d remaps record the labelled state's label and none for the unlabelled one, want 1", n)
		}
		w.Check(t)
	})
}

// TestRenameIsLabelOnly (slice 2d plan, ruling 7): a label is for display
// only; changing it moves no ticket, and moves still name the key.
func TestRenameIsLabelOnly(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a := w.ticket(w.impl, nil)
		w.walk(a, "in-progress")
		cfg, v := w.typedConfig()
		for i := range cfg.Workflow.States {
			if cfg.Workflow.States[i].Name == "in-progress" {
				cfg.Workflow.States[i].Label = "Doing"
			}
		}
		head := w.head(apitest.PA)
		var out api.ConfigChangeOut
		w.change(w.lead, cfg, v, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Remapped != 0 || w.count("SELECT COUNT(*) FROM event WHERE type = 'ticket.state_remapped' AND seq > ?", head) != 0 {
			t.Errorf("a relabel remapped: %+v", out)
		}
		b := w.ticket(w.impl, nil)
		w.walk(b, "in-progress")
		if w.state(b).State != "in-progress" {
			t.Errorf("%s: %s", b, w.state(b).State)
		}
		w.Check(t)
	})
}

// TestTicketStateKnown (slice 2d plan, section 3): baton audit verify
// reports a ticket in a state its workspace's config does not have.
// Guard ticket_state_known.
func TestTicketStateKnown(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a := w.ticket(w.impl, nil)
		w.walk(a, "in-progress")
		w.StoreConfig(apitest.PA, func(cfg map[string]any) {
			wf := cfg["workflow"].(map[string]any)
			for _, x := range wf["states"].([]any) {
				if s := x.(map[string]any); s["name"] == "in-progress" {
					s["name"] = "doing"
				}
			}
		})
		for _, c := range workspace.Checks() {
			if !strings.Contains(c.Name, "ticket_state_known") {
				continue
			}
			err := c.Run(context.Background(), w.Store().R)
			if err == nil || !strings.Contains(err.Error(), a) {
				t.Errorf("ticket_state_known: %v", err)
			}
			return
		}
		t.Fatal("no ticket_state_known check")
	})
}
