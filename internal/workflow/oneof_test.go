package workflow

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"baton/internal/problem"
)

// Done takes a merge or a result (R208): a move into done with
// merged_revision passes, with result_ref passes, and with neither is
// refused, naming both sets in words, with each form in the fix and the
// nearest set in the fix_call.
func TestDoneTakesMergeOrResult(t *testing.T) {
	cfg := Basic()
	for _, fields := range []map[string]any{{"merged_revision": "9c41e7a"}, {"result_ref": "v1.4.0"}} {
		r := Evaluate(cfg, ticketIn("approved", nil), Move{To: "done", Fields: fields}, agent, Facts{})
		if !r.OK() {
			t.Errorf("with %v: refused %+v", fields, r.Violations)
		}
		r = Evaluate(cfg, ticketIn("approved", fields), Move{To: "done"}, agent, Facts{})
		if !r.OK() {
			t.Errorf("already holding %v: refused %+v", fields, r.Violations)
		}
	}
	r := Evaluate(cfg, ticketIn("approved", nil), Move{To: "done"}, agent, Facts{})
	if r.Code != problem.CodeRequiredFieldsMissing {
		t.Fatalf("code %q, want required_fields_missing", r.Code)
	}
	// one_of marks each, holding each set's missing fields.
	sets := [][]string{{"fields.merged_revision"}, {"fields.result_ref"}}
	want := []problem.Violation{
		{Code: problem.CodeRequiredFieldsMissing, Field: "fields.merged_revision", Type: "revision: 7 to 40 hex characters", Detail: "done needs merged_revision, or result_ref", OneOf: sets},
		{Code: problem.CodeRequiredFieldsMissing, Field: "fields.result_ref", Type: ReferenceType, Detail: "done needs merged_revision, or result_ref", OneOf: sets},
	}
	if !reflect.DeepEqual(r.Violations, want) {
		t.Errorf("violations:\n got %+v\nwant %+v", r.Violations, want)
	}
	p := r.Problems(cfg, 5)[0]
	if p.Detail != "Moving PA-7 to done needs merged_revision, or result_ref." {
		t.Errorf("detail %q", p.Detail)
	}
	if p.Fix != `Resend once with "fields": {"merged_revision":"…"}, or "fields": {"result_ref":"…"}.` {
		t.Errorf("fix %q", p.Fix)
	}
	fc, _ := json.Marshal(p.FixCall)
	if string(fc) != `{"method":"POST","path":"/v1/tickets/PA-7/transition","body":{"expected_version":5,"fields":{"merged_revision":"…"},"to":"done"}}` {
		t.Errorf("fix_call %s", fc)
	}
	// next_transitions names the sets, not each field as a need.
	next := Next(cfg, ticketIn("approved", nil), agent, Facts{})
	for _, tg := range next {
		if tg.To != "done" {
			continue
		}
		if len(tg.Needs) != 0 || !reflect.DeepEqual(tg.NeedsOneOf, [][]string{{"fields.merged_revision"}, {"fields.result_ref"}}) {
			t.Errorf("done's needs %v, needs_one_of %v", tg.Needs, tg.NeedsOneOf)
		}
	}
	next = Next(cfg, ticketIn("approved", map[string]any{"result_ref": "v1.4.0"}), agent, Facts{})
	for _, tg := range next {
		if tg.To == "done" && tg.NeedsOneOf != nil {
			t.Errorf("a ticket holding result_ref: needs_one_of %v", tg.NeedsOneOf)
		}
	}
}

// A set of two fields needs both; the fix_call fills the set missing
// fewest; a field the state also requires is listed once.
func TestOneOfSetsOfSeveral(t *testing.T) {
	cfg := Basic()
	cfg.Fields["release_note"] = Field{Type: FieldText}
	done := &cfg.Workflow.States[6]
	done.RequiredFields = []string{"wont_fix_reason"}
	done.RequiredOneOf = [][]string{{"merged_revision", "release_note", "wont_fix_reason"}, {"result_ref"}}
	if vs := Validate(cfg); len(vs) > 0 {
		t.Fatalf("config: %+v", vs)
	}
	r := Evaluate(cfg, ticketIn("approved", map[string]any{"merged_revision": "9c41e7a", "wont_fix_reason": "x"}), Move{To: "done"}, agent, Facts{})
	if got := codes(r.Violations); !reflect.DeepEqual(got, []string{"required_fields_missing:fields.release_note", "required_fields_missing:fields.result_ref"}) {
		t.Fatalf("violations %v", got)
	}
	p := r.Problems(cfg, 2)[0]
	if p.Detail != "Moving PA-7 to done needs merged_revision and release_note and wont_fix_reason, or result_ref." {
		t.Errorf("detail %q", p.Detail)
	}
	r = Evaluate(cfg, ticketIn("approved", map[string]any{"merged_revision": "9c41e7a"}), Move{To: "done", Fields: map[string]any{"release_note": "Shipped."}}, agent, Facts{})
	if got := codes(r.Violations); !reflect.DeepEqual(got, []string{"required_fields_missing:fields.wont_fix_reason", "required_fields_missing:fields.result_ref"}) {
		t.Fatalf("with a plain field missing: violations %v", got)
	}
	p = r.Problems(cfg, 2)[0]
	if p.Detail != "Moving PA-7 to done needs 1 field; and merged_revision and release_note and wont_fix_reason, or result_ref." {
		t.Errorf("detail %q", p.Detail)
	}
	// The field listed keeps the ordinary resend wording; the sets follow.
	if p.Fix != `Resend once with it; and with "fields": {"wont_fix_reason":"…"}, or "fields": {"result_ref":"…"}.` {
		t.Errorf("fix %q", p.Fix)
	}
	// wont_fix_reason is a plain violation (required_fields lists it);
	// result_ref carries the sets' missing fields.
	if r.Violations[0].OneOf != nil || !reflect.DeepEqual(r.Violations[1].OneOf, [][]string{{"fields.wont_fix_reason"}, {"fields.result_ref"}}) {
		t.Errorf("one_of: %+v", r.Violations)
	}
	fc, _ := json.Marshal(p.FixCall.Body)
	if string(fc) != `{"expected_version":2,"fields":{"wont_fix_reason":"…"},"to":"done"}` {
		t.Errorf("fix_call body %s", fc)
	}
}

// A reference field and required_one_of pass Validate; Validate refuses an
// empty set, an unknown field, a summary field, a field twice in a set or
// in two sets, a set of 5 and 5 sets.
func TestValidateRequiredOneOf(t *testing.T) {
	cfg := Basic()
	done := &cfg.Workflow.States[6]
	done.RequiredOneOf = [][]string{{}, {"merged_revison"}, {"summary.goal"}, {"result_ref", "result_ref"},
		{"merged_revision", "result_ref", "head_revision", "verification", "wont_fix_reason"}}
	got := map[string]string{}
	for _, v := range Validate(cfg) {
		got[v.Field] = v.Detail
	}
	at := "workflow.states[6].required_one_of"
	want := map[string]string{
		at:            "required_one_of has 5 sets; at most 4",
		at + "[0]":    "a set names no field; name 1 to 4 fields, or remove the set",
		at + "[1][0]": `the field "merged_revison" is not defined in fields; did you mean "merged_revision"?`,
		at + "[2][0]": `"summary.goal" is a summary field; a set names ticket fields, and required_fields names summary fields`,
		at + "[3][1]": `the field "result_ref" is listed twice in the set`,
		at + "[4]":    "a set names 5 fields; at most 4",
		at + "[4][1]": `the field "result_ref" is in both required_one_of[3] and required_one_of[4]; name each field in one set only`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("violations:\n got %v\nwant %v", got, want)
	}
}

// Validate refuses sets that share a field, naming the field and both
// sets, so a move's dialog never asks for one value twice (R208).
func TestValidateOneOfSharedField(t *testing.T) {
	cfg := Basic()
	cfg.Workflow.States[6].RequiredOneOf = [][]string{{"merged_revision", "result_ref"}, {"head_revision"}, {"result_ref"}}
	got := Validate(cfg)
	want := []problem.Violation{{Code: problem.CodeConfigInvalid, Field: "workflow.states[6].required_one_of[2][0]",
		Detail: `the field "result_ref" is in both required_one_of[0] and required_one_of[2]; name each field in one set only`}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("violations:\n got %+v\nwant %+v", got, want)
	}
}

// Each form of a reference is accepted; a value that fits none is refused.
func TestReferenceForms(t *testing.T) {
	for _, s := range []string{"9c41e7a", strings.Repeat("a", 40), "https://example.test/runs/7", "http://example.test",
		"e_01JB8Z5Q2W4K6M8N0P2R4T6V8X", "at_01JB8Z5Q2W4K6M8N0P2R4T6V8X", "v1.4.0", "release/2026-11", strings.Repeat("t", 100),
		"abcdef"} {
		if why := ReferenceProblem(s, 2000); why != "" {
			t.Errorf("%q refused: %s", s, why)
		}
	}
	for _, s := range []string{"file:///etc/hosts", "release 1", "", strings.Repeat("t", 101), "ftp://example.test/x",
		"https://" + strings.Repeat("a", 2000), "v1.4.0!", "a@b"} {
		if ReferenceProblem(s, 2000) == "" {
			t.Errorf("%q accepted", s)
		}
	}
}

// The workflow diff shows a change to a state's sets.
func TestDiffShowsRequiredOneOf(t *testing.T) {
	old := Basic()
	old.Workflow.States[6].RequiredOneOf = nil
	old.Workflow.States[6].RequiredFields = []string{"merged_revision"}
	var line *Change
	for _, c := range Diff(old, Basic()) {
		if c.Path == "states.done.required_one_of" {
			c := c
			line = &c
		}
	}
	if line == nil || line.Before != "" || line.After != "merged_revision, or result_ref" {
		t.Fatalf("the diff's required_one_of line: %+v", line)
	}
}

// Sets on an occupied state warn only when a ticket that qualified before
// may fill none of them: moving merged_revision from done's required
// fields into a set beside result_ref warns of nothing; sets on a state
// that required nothing, or one set put in place of another, warn.
func TestOneOfWarnsOnlyWhenTighter(t *testing.T) {
	done := func(required []string, sets [][]string) Config {
		c := Basic()
		c.Workflow.States[6].RequiredFields = required
		c.Workflow.States[6].RequiredOneOf = sets
		return c
	}
	for _, c := range []struct {
		name     string
		old, new Config
		want     string
	}{
		{"merged_revision into a set beside result_ref", done([]string{"merged_revision"}, nil), Basic(), ""},
		{"sets on a state that required nothing", done(nil, nil), Basic(),
			`"done" now needs merged_revision, or result_ref; its 23 tickets show the fields missing until one set is filled`},
		{"result_ref's set in place of merged_revision's", done(nil, [][]string{{"merged_revision"}}), done(nil, [][]string{{"result_ref"}}),
			`"done" now needs result_ref; its 23 tickets show the fields missing until one set is filled`},
		{"result_ref's set in place of required merged_revision", done([]string{"merged_revision"}, nil), done(nil, [][]string{{"result_ref"}}),
			`"done" now needs result_ref; its 23 tickets show the fields missing until one set is filled`},
	} {
		got := ""
		for _, v := range RequiredFieldsAdded(c.old, c.new, map[string]int{"done": 23}) {
			if v.Field != "workflow.states.done.required_one_of" || v.Code != WarnRequiredFieldsAdded {
				t.Errorf("%s: %+v", c.name, v)
			}
			got = v.Detail
		}
		if got != c.want {
			t.Errorf("%s: warning %q, want %q", c.name, got, c.want)
		}
	}
}
