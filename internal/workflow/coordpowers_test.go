package workflow

import (
	"slices"
	"strings"
	"testing"

	"baton/internal/problem"
)

// The powers table holds settings/powers.md's 15 keys in six groups, 11 on
// by default (BAT-D52 A), and EdgePower maps every seeded people-only move
// by the states' shape (design section 5).
func TestCoordinatorPowerDefaults(t *testing.T) {
	want := map[string]bool{
		PowerClose: true, PowerReviewMoves: true, PowerReopen: true, PowerOtherMoves: true,
		PowerDecisions: true, PowerQuestions: true, PowerProposals: true,
		PowerPassWIP: true, PowerPassWaits: true, PowerPassReview: true,
		PowerCancelWait: false, PowerCloseExternal: false, PowerBreakClaim: false,
		PowerPassRoles: false, PowerOwnWork: true,
	}
	groups := map[string]bool{}
	on := 0
	for _, p := range CoordinatorPowers {
		d, ok := want[p.Key]
		if !ok || d != p.Default {
			t.Errorf("power %s: default %v, want %v (known %v)", p.Key, p.Default, d, ok)
		}
		if p.Words == "" || p.Doc == "" || p.Group == "" {
			t.Errorf("power %s lacks its words, doc or group", p.Key)
		}
		groups[p.Group] = true
		if p.Default {
			on++
		}
	}
	if len(CoordinatorPowers) != 15 || len(groups) != 6 || on != 11 {
		t.Fatalf("%d powers in %d groups, %d on; want 15 in 6, 11 on", len(CoordinatorPowers), len(groups), on)
	}
	// An absent key reads as its default; named coordinators or not.
	cfg := Basic()
	for _, p := range CoordinatorPowers {
		if cfg.PowerOn(p.Key) != p.Default {
			t.Errorf("absent %s reads %v, want its default %v", p.Key, cfg.PowerOn(p.Key), p.Default)
		}
	}
	if cfg.PowerOn("fly") {
		t.Error("an unknown power reads as on")
	}

	type edge struct{ from, to, power string }
	basic := Basic()
	arc := Config{Workflow: ArcWorkflowSeed()}
	cases := []struct {
		name  string
		w     Workflow
		edges []edge
	}{
		{"basic", basic.Workflow, []edge{
			{"awaiting-approval", "approved", PowerReviewMoves},
			{"awaiting-approval", "in-review", PowerReviewMoves},
			{"approved", "in-review", PowerReviewMoves},
			{"backlog", "wont-fix", PowerClose}, {"ready", "wont-fix", PowerClose}, {"in-progress", "wont-fix", PowerClose},
			{"in-review", "wont-fix", PowerClose}, {"awaiting-approval", "wont-fix", PowerClose}, {"approved", "wont-fix", PowerClose},
			{"done", "ready", PowerReopen}, {"wont-fix", "ready", PowerReopen},
		}},
		{"arc", arc.Workflow, []edge{
			{"idea", "to-shape", PowerOtherMoves},
			{"plan-review", "shaping", PowerReviewMoves},
			{"building", "shaping", PowerReviewMoves},
			{"checking", "building", PowerReviewMoves},
			{"done", "building", PowerReopen},
			{"idea", "dropped", PowerClose}, {"to-shape", "dropped", PowerClose}, {"shaping", "dropped", PowerClose},
			{"plan-review", "dropped", PowerClose}, {"building", "dropped", PowerClose}, {"checking", "dropped", PowerClose},
			{"dropped", "idea", PowerReopen}, {"dropped", "to-shape", PowerReopen}, {"dropped", "shaping", PowerReopen}, {"dropped", "building", PowerReopen},
		}},
	}
	for _, c := range cases {
		// Every seeded people-only move, from each of its from-states, is
		// pinned here.
		seen := map[[2]string]bool{}
		for _, e := range c.edges {
			seen[[2]string{e.from, e.to}] = true
			if got := EdgePower(c.w, e.from, e.to); got != e.power {
				t.Errorf("%s %s -> %s needs %s, want %s", c.name, e.from, e.to, got, e.power)
			}
		}
		for _, tr := range c.w.Transitions {
			for _, f := range tr.From {
				if tr.Guards.HumanOnly && !seen[[2]string{f, tr.To}] {
					t.Errorf("%s: the seeded people-only move %s -> %s is not pinned", c.name, f, tr.To)
				}
			}
		}
	}
}

// Who a coordinator is: an agent the setting names by handle or by the
// role it acts with, and none while both lists are empty. A power set off
// is off; one left out reads as its default.
func TestCoordinatorNamed(t *testing.T) {
	cfg := Basic()
	if cfg.Coordinator("lead-coord", "coordinator") {
		t.Fatal("no setting, yet an agent is a coordinator")
	}
	cfg.Coordinators = &Coordinators{Powers: map[string]bool{PowerCancelWait: true}}
	if cfg.Coordinator("lead-coord", "coordinator") {
		t.Fatal("no names, yet an agent is a coordinator")
	}
	cfg.Coordinators = &Coordinators{Agents: []string{"lead-coord"}, Roles: []string{"coordinator"},
		Powers: map[string]bool{PowerClose: false, PowerCancelWait: true}}
	for _, c := range []struct {
		handle, role string
		want         bool
	}{{"lead-coord", "", true}, {"other", "coordinator", true}, {"other", "", false}, {"other", "builder", false}} {
		if got := cfg.Coordinator(c.handle, c.role); got != c.want {
			t.Errorf("Coordinator(%q, %q) = %v, want %v", c.handle, c.role, got, c.want)
		}
	}
	if cfg.PowerOn(PowerClose) || !cfg.PowerOn(PowerCancelWait) || cfg.PowerOn(PowerBreakClaim) || !cfg.PowerOn(PowerReopen) {
		t.Fatalf("powers in force: close %v cancel_wait %v break_claim %v reopen %v; want false true false true",
			cfg.PowerOn(PowerClose), cfg.PowerOn(PowerCancelWait), cfg.PowerOn(PowerBreakClaim), cfg.PowerOn(PowerReopen))
	}
}

// config.validate checks the setting's shape and refuses an unknown power
// and a role that is the default role.
func TestCoordinatorValidate(t *testing.T) {
	cfg := Basic()
	cfg.DefaultRole = "builder"
	cfg.Coordinators = &Coordinators{Agents: []string{"lead-coord"}, Roles: []string{"coordinator"}, Powers: map[string]bool{PowerPassRoles: true}}
	if v := Validate(cfg); len(v) != 0 {
		t.Fatalf("a good setting is refused: %+v", v)
	}
	cfg.Coordinators = &Coordinators{Agents: []string{"Bad Handle"}, Roles: []string{"builder", "-x"}, Powers: map[string]bool{"fly": true}}
	got := map[string]string{}
	for _, v := range Validate(cfg) {
		got[v.Field] = v.Code
	}
	want := map[string]string{
		"coordinators.agents[0]":  problem.CodeConfigInvalid,
		"coordinators.roles[0]":   ProblemCoordinatorDefaultRole,
		"coordinators.roles[1]":   problem.CodeConfigInvalid,
		"coordinators.powers.fly": ProblemCoordinatorPowerUnknown,
	}
	for f, c := range want {
		if got[f] != c {
			t.Errorf("%s: code %q, want %q (all: %v)", f, got[f], c, got)
		}
	}
	many := make([]string, MaxCoordinatorAgents+1)
	for i := range many {
		many[i] = "a" + strings.Repeat("b", i%5) + string(rune('a'+i%26))
	}
	cfg.Coordinators = &Coordinators{Agents: many}
	if v := Validate(cfg); len(v) == 0 || v[len(v)-1].Field != "coordinators.agents" {
		t.Errorf("21 agents pass: %+v", v)
	}
}

// Naming a coordinator lowers the floor at coordinators, from none or from
// some; turning a power on lowers it at coordinators.powers.<key>, from
// absent-off or from off, and from on-by-default once a key set off is
// dropped; turning one off, removing names, or setting a key to the value
// already in force lowers nothing.
func TestCoordinatorFloor(t *testing.T) {
	with := func(k *Coordinators) Config { c := Basic(); c.Coordinators = k; return c }
	paths := func(cur, next Config) []string {
		var out []string
		for _, ch := range FloorChanges(cur, next) {
			if strings.HasPrefix(ch.Path, "coordinators") {
				out = append(out, ch.Path)
				if ch.Words == "" || len([]rune(ch.Words)) > 200 {
					t.Errorf("%s: words %q", ch.Path, ch.Words)
				}
			}
		}
		return out
	}
	named := &Coordinators{Agents: []string{"lead-coord"}}
	allOn := []string{"coordinators"}
	for _, p := range CoordinatorPowers {
		if p.Default {
			allOn = append(allOn, "coordinators.powers."+p.Key)
		}
	}
	cases := []struct {
		name      string
		cur, next *Coordinators
		want      []string
	}{
		{"off to on", nil, named, allOn},
		{"on to on with more", named, &Coordinators{Agents: []string{"lead-coord"}, Roles: []string{"coordinator"}}, []string{"coordinators"}},
		{"names removed", &Coordinators{Agents: []string{"lead-coord", "b"}}, named, nil},
		{"absent off to on", named, &Coordinators{Agents: named.Agents, Powers: map[string]bool{PowerCancelWait: true}}, []string{"coordinators.powers.cancel_wait"}},
		{"off to on", &Coordinators{Agents: named.Agents, Powers: map[string]bool{PowerBreakClaim: false}},
			&Coordinators{Agents: named.Agents, Powers: map[string]bool{PowerBreakClaim: true}}, []string{"coordinators.powers.break_claim"}},
		{"set off dropped, default on", &Coordinators{Agents: named.Agents, Powers: map[string]bool{PowerClose: false}}, named, []string{"coordinators.powers.close"}},
		{"on to off", named, &Coordinators{Agents: named.Agents, Powers: map[string]bool{PowerClose: false}}, nil},
		{"absent to its default", &Coordinators{Agents: named.Agents, Powers: map[string]bool{PowerClose: true, PowerPassRoles: false}}, named, nil},
		{"power on with no names", nil, &Coordinators{Powers: map[string]bool{PowerCancelWait: true}}, nil},
	}
	for _, c := range cases {
		got := paths(with(c.cur), with(c.next))
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: lowered at %v, want %v", c.name, got, c.want)
		}
	}
	// The plain words name who is named and what opens.
	for _, ch := range FloorChanges(with(nil), with(&Coordinators{Agents: []string{"lead-coord", "triage-2"}})) {
		if ch.Path == "coordinators" && ch.Words != "lead-coord and triage-2 may now act for people as coordinators. Only people could before." {
			t.Errorf("the words: %q", ch.Words)
		}
	}
}
