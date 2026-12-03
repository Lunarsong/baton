package workflow

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// TestAuthorityDefaults (slice 2b plan, section 3; ruling R36): a config
// that names no decision kinds, raise rules or answers_need_web, as every
// config before slice 2b, reads as design 8's seed: six kinds strictest
// first, with their authority, deadlines and ratification, each standing
// after 7 days (ruling R46); agents raising technical and process, and
// scope otherwise; and every human answer on the web. A config that names
// them reads as named. The new fields leave a stored config's JSON as it
// was. Guard authority_defaults.
func TestAuthorityDefaults(t *testing.T) {
	old := Basic()
	b, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"decision_kinds", "raise_rules", "answers_need_web"} {
		if strings.Contains(string(b), f) {
			t.Errorf("a config without authority stores %q", f)
		}
	}

	kinds := old.DecisionKindList()
	var names []string
	for _, k := range kinds {
		names = append(names, k.Name)
		if k.StandsAfter() != 7*24*60*60 {
			t.Errorf("%s stands after %d s, want 7 days", k.Name, k.StandsAfter())
		}
	}
	if got := strings.Join(names, ","); got != "reversal,product-direction,merge,scope,process,technical" {
		t.Fatalf("the seed's kinds, strictest first: %s", got)
	}
	for _, c := range []struct {
		name                       string
		humanOnly, delegable, auto bool
		minDeadline                int64
		ratification               string
		roles, answerableBy        []string
	}{
		{"reversal", true, false, false, 0, "", []string{"owner"}, []string{"human"}},
		{"product-direction", true, true, false, 0, "", []string{"owner"}, []string{"human"}},
		{"merge", true, false, false, 0, "", nil, []string{"human"}},
		{"scope", true, true, false, 0, "", nil, []string{"human"}},
		{"process", false, false, true, 24 * 60 * 60, "required", nil, []string{"human", "role:coordinator"}},
		{"technical", false, true, true, 4 * 60 * 60, "on_request", nil, []string{"any"}},
	} {
		k, i, ok := old.DecisionKindByName(c.name)
		if !ok || k.HumanOnly() != c.humanOnly || k.Delegable != c.delegable || k.AutoDefault != c.auto || k.MinDeadline != c.minDeadline ||
			k.Ratification != c.ratification || k.RatificationBlocks || !reflect.DeepEqual(k.Roles, c.roles) ||
			!reflect.DeepEqual(k.AnswerableBy, c.answerableBy) || names[i] != c.name {
			t.Errorf("%s: %+v (found %v at %d)", c.name, k, ok, i)
		}
	}
	if r := old.RaiseRuleSet(); r.AgentDefaultKind != "scope" || strings.Join(r.AgentKinds, ",") != "technical,process" {
		t.Errorf("the seed's raise rules: %+v", r)
	}
	if !old.AnswersNeedWebOn() {
		t.Error("answers_need_web is off in a config that does not name it")
	}

	// Named, they read as named; a kind given no ratification_stands_after
	// stands after 7 days.
	off := false
	named := Basic()
	named.DecisionKinds = []DecisionKind{{Name: "drill", AnswerableBy: []string{"any"}, MinDeadline: 2}}
	named.RaiseRules = &RaiseRules{AgentDefaultKind: "drill", AgentKinds: []string{"drill"}}
	named.AnswersNeedWeb = &off
	if ks := named.DecisionKindList(); len(ks) != 1 || ks[0].Name != "drill" || ks[0].StandsAfter() != DefaultRatificationStandsAfter {
		t.Errorf("named kinds read as %+v", ks)
	}
	if _, _, ok := named.DecisionKindByName("reversal"); ok {
		t.Error("a config naming its kinds still reads the seed's")
	}
	if r := named.RaiseRuleSet(); r.AgentDefaultKind != "drill" || named.AnswersNeedWebOn() {
		t.Errorf("named raise rules %+v, answers_need_web %v", r, named.AnswersNeedWebOn())
	}
	// Each call returns a fresh seed.
	kinds[0].Roles[0] = "changed"
	if old.DecisionKindList()[0].Roles[0] != "owner" {
		t.Error("the seed is shared between calls")
	}
}
