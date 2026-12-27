package workflow

import (
	"slices"
	"strings"
	"testing"
)

// TestDiffSaysCoordinatorMoves (BAT-301): the coordinator power a
// people-only move asks follows from the states' order, categories and
// approvals, so a change of one of them alone can let a coordinator make a
// move, or stop one, and a new move can come under a power that is on; the
// review says which moves, once for each power and way. It says nothing while no coordinator is named, while both powers are
// on or both off, or of what another change says.
func TestDiffSaysCoordinatorMoves(t *testing.T) {
	made := func(powers map[string]bool, order ...string) Config {
		all := map[string]State{"ready": {Name: "ready", Category: CategoryReady}, "doing": {Name: "doing", Category: CategoryActive},
			"checked": {Name: "checked", Category: CategoryActive}, "done": {Name: "done", Category: CategoryDone}}
		c := Config{Workflow: Workflow{Initial: "ready"}, Coordinators: &Coordinators{Agents: []string{"lead-coord"}, Powers: powers}}
		for _, name := range order {
			c.Workflow.States = append(c.Workflow.States, all[name])
		}
		c.Workflow.Transitions = []Transition{{From: []string{"doing", "checked"}, To: "ready", Guards: Guards{HumanOnly: true}},
			{From: []string{"ready"}, To: "doing"}, {From: []string{"checked"}, To: "done", Guards: Guards{HumanOnly: true}}}
		return c
	}
	with := func(c Config, change func(*Config)) Config {
		c.Workflow.States, c.Workflow.Transitions = slices.Clone(c.Workflow.States), slices.Clone(c.Workflow.Transitions)
		change(&c)
		return c
	}
	nobody := func(c *Config) { c.Coordinators = &Coordinators{Powers: c.Coordinators.Powers} }
	arc := func(c Config) Config {
		out := Basic()
		out.Coordinators, out.ArcWorkflow = c.Coordinators, &c.Workflow
		return out
	}
	said := func(old, new Config) string {
		var out []string
		for _, c := range Diff(old, new) {
			if strings.HasSuffix(c.Path, ".coordinator_power") {
				out = append(out, strings.TrimSpace(c.Path+" "+c.Before+">"+c.After+" "+strings.Join(c.Moves, ",")))
			}
		}
		return strings.Join(out, "; ")
	}
	noReview, noOther := map[string]bool{PowerReviewMoves: false}, map[string]bool{PowerOtherMoves: false}
	first := []string{"ready", "doing", "checked", "done"}
	last := []string{"doing", "checked", "ready", "done"}
	between := []string{"doing", "ready", "checked", "done"}
	const both = " checked->ready,doing->ready"
	for name, x := range map[string]struct {
		old, new Config
		want     string
	}{
		"an order that opens two moves": {made(noReview, first...), made(noReview, last...), "moves.checked->ready.coordinator_power >other_moves" + both},
		"moves added": {with(made(nil, first...), func(c *Config) { c.Workflow.Transitions = c.Workflow.Transitions[1:2] }), made(nil, first...),
			"moves.checked->done.coordinator_power >other_moves; moves.checked->ready.coordinator_power >review_moves" + both},
		"one added beside one an order opens": {with(made(noReview, first...), func(c *Config) { c.Workflow.Transitions[0].From = []string{"doing"} }), made(noReview, last...),
			"moves.checked->ready.coordinator_power >other_moves" + both},
		"moves added under a power off": {with(made(noReview, first...), func(c *Config) { c.Workflow.Transitions = c.Workflow.Transitions[1:] }), made(noReview, first...), ""},
		"a move added for any agent": {made(nil, first...), with(made(nil, first...), func(c *Config) {
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"doing"}, To: "done"})
		}), ""},
		"moves taken away":                   {made(nil, first...), with(made(nil, first...), func(c *Config) { c.Workflow.Transitions = c.Workflow.Transitions[1:2] }), ""},
		"a coordinator named with one added": {with(made(nil, first...), func(c *Config) { nobody(c); c.Workflow.Transitions = c.Workflow.Transitions[1:] }), made(nil, first...), ""},
		"a state renamed": {made(noOther, first...), with(made(noOther, first...), func(c *Config) {
			c.Workflow.States[1].Name = "making"
			c.Workflow.Transitions[0].From = []string{"making", "checked"}
		}),
			"moves.making->ready.coordinator_power >review_moves"},
		"two of the project workflow":    {arc(made(noReview, first...)), arc(made(noReview, last...)), "arc_workflow.moves.checked->ready.coordinator_power >other_moves" + both},
		"an order that closes them":      {made(noReview, last...), made(noReview, first...), "moves.checked->ready.coordinator_power other_moves>" + both},
		"the other power off":            {made(noOther, last...), made(noOther, first...), "moves.checked->ready.coordinator_power >review_moves" + both},
		"one move of the two":            {made(noReview, first...), made(noReview, between...), "moves.doing->ready.coordinator_power >other_moves"},
		"both powers on":                 {made(nil, first...), made(nil, last...), ""},
		"the project workflow":           {arc(made(noReview, first...)), arc(made(noReview, between...)), "arc_workflow.moves.doing->ready.coordinator_power >other_moves"},
		"a category":                     {made(noOther, first...), with(made(noOther, first...), func(c *Config) { c.Workflow.States[3].Category = CategoryClosed }), "moves.checked->done.coordinator_power >close"},
		"an approval":                    {made(noOther, first...), with(made(noOther, first...), func(c *Config) { c.Workflow.States[2].AwaitsHuman = true }), "moves.checked->done.coordinator_power >review_moves"},
		"two ways in one change":         {made(noOther, first...), with(made(noOther, last...), func(c *Config) { c.Workflow.States[2].Category = CategoryDone; c.Workflow.States[1].AwaitsHuman = true }), "moves.checked->done.coordinator_power >review_moves; moves.doing->ready.coordinator_power review_moves>"},
		"no coordinator":                 {with(made(noReview, first...), nobody), with(made(noReview, last...), nobody), ""},
		"a coordinator named with it":    {with(made(noReview, first...), nobody), made(noReview, last...), ""},
		"the coordinators taken out":     {made(noReview, first...), with(made(noReview, last...), nobody), ""},
		"moves opened to any agent":      {made(noReview, first...), with(made(noReview, last...), func(c *Config) { c.Workflow.Transitions[0].Guards = Guards{} }), ""},
		"a power turned on, same order":  {made(noReview, first...), made(nil, first...), ""},
		"a power turned on with it":      {made(map[string]bool{PowerReviewMoves: false, PowerOtherMoves: false}, first...), made(noReview, last...), "moves.checked->ready.coordinator_power >other_moves" + both},
		"a power turned off, still open": {made(nil, first...), made(noReview, last...), ""},
		"moves that any agent makes":     {with(made(noReview, first...), func(c *Config) { c.Workflow.Transitions[0].Guards = Guards{} }), made(noReview, last...), ""},
	} {
		if got := said(x.old, x.new); got != x.want {
			t.Errorf("%s: %q, want %q", name, got, x.want)
		}
	}
}
