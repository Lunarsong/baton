package main

import (
	"reflect"
	"testing"
)

// A state's required_one_of is owed as its required fields are: a move into
// Basic's done needs merged_revision, or result_ref (R208), so the soak
// predicts required_fields_missing when the move and the ticket set
// neither, and fills the first set when it means the move to pass.
func TestModelRequiredOneOf(t *testing.T) {
	m := newWorkflowModel(map[string]any{"workflow": map[string]any{"states": []any{
		map[string]any{"name": "approved", "category": "active"},
		map[string]any{"name": "done", "category": "done", "required_one_of": []any{[]any{"merged_revision"}, []any{"result_ref"}}},
	}, "transitions": []any{map[string]any{"from": []any{"approved"}, "to": "done"}}}})
	if got := m.missing("done", nil, nil); !reflect.DeepEqual(got, []string{"merged_revision"}) {
		t.Fatalf("a move into done with neither field: missing %v, want [merged_revision]", got)
	}
	if got := m.missing("done", nil, map[string]any{"merged_revision": "0a1b2c3d"}); len(got) != 0 {
		t.Fatalf("a move that sets merged_revision: missing %v, want none", got)
	}
	if got := m.missing("done", map[string]any{"result_ref": "PA-2"}, nil); len(got) != 0 {
		t.Fatalf("a ticket that has result_ref: missing %v, want none", got)
	}
	if got := m.oneOfOwed("done", map[string]any{"result_ref": "PA-2"}, nil); got != nil {
		t.Fatalf("a ticket that has result_ref owes %v, want nothing", got)
	}
}

// oneOfModel has review, then done, which needs merged_revision or
// result_ref; released, which needs both merged_revision and release_note,
// or result_ref; and verified, which requires verification.
func oneOfModel() *workflowModel {
	return newWorkflowModel(map[string]any{"workflow": map[string]any{
		"states": []any{
			map[string]any{"name": "review", "category": "active"},
			map[string]any{"name": "done", "category": "done", "required_one_of": []any{[]any{"merged_revision"}, []any{"result_ref"}}},
			map[string]any{"name": "released", "category": "done", "required_one_of": []any{[]any{"merged_revision", "release_note"}, []any{"result_ref"}}},
			map[string]any{"name": "verified", "category": "done", "required_fields": []any{"verification"}},
		},
		"transitions": []any{map[string]any{"from": []any{"review"}, "to": "done"}, map[string]any{"from": []any{"review"}, "to": "released"},
			map[string]any{"from": []any{"review"}, "to": "verified"}},
	}})
}

// A state that needs one of several field sets (done: merged_revision or
// result_ref) refuses a move that fills no set, with
// required_fields_missing, as the server rules it; a set filled by the
// ticket or by the move is enough (R287). A set of two needs both: one of
// them is not the set (R289 N3).
func TestMoveCodesRequiredOneOf(t *testing.T) {
	m := oneOfModel()
	for _, c := range []struct {
		name, to  string
		have, set map[string]any
		want      []string
	}{
		{"no set filled", "done", nil, nil, []string{"required_fields_missing"}},
		{"the move fills one", "done", nil, map[string]any{"result_ref": "0a1b2c3d"}, nil},
		{"the ticket fills one", "done", map[string]any{"merged_revision": "0a1b2c3d"}, nil, nil},
		{"one field of a set of two", "released", nil, map[string]any{"merged_revision": "0a1b2c3d"}, []string{"required_fields_missing"}},
		{"both fields of a set of two", "released", nil, map[string]any{"merged_revision": "0a1b2c3d", "release_note": "n"}, nil},
		{"a set of two, the ticket filling one and the move the other", "released", map[string]any{"merged_revision": "0a1b2c3d"},
			map[string]any{"release_note": "n"}, nil},
	} {
		f := facts{state: "review", fields: c.have}
		if got := m.moveCodes(f, move{human: true, to: c.to, set: c.set}); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: moveCodes = %v, want %v", c.name, got, c.want)
		}
	}
}

// The report's case checks label a refusal for a field set apart from one
// for a required field, so a run shows it met that path (R289 N3).
func TestRefusalLabelFieldSet(t *testing.T) {
	m := oneOfModel()
	for _, c := range []struct {
		to   string
		set  map[string]any
		want string
	}{
		{"done", nil, "required_fields_missing, one of a field set"},
		{"released", map[string]any{"merged_revision": "0a1b2c3d"}, "required_fields_missing, one of a field set"},
		{"verified", nil, "required_fields_missing"},
		{"done", map[string]any{"result_ref": "0a1b2c3d"}, ""},
	} {
		if got := m.refusalLabel(facts{state: "review"}, move{human: true, to: c.to, set: c.set}); got != c.want {
			t.Errorf("to %s with %v: label %q, want %q", c.to, c.set, got, c.want)
		}
	}
}
