package workflow

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// columned is Basic with a column WIP limit of 6 on in-progress, which the
// diff tests change.
func columned() Config {
	c := Basic()
	c.Columns = map[string]Column{"in-progress": {WIP: 6}}
	return c
}

// edit returns columned with fn applied to a deep copy.
func edit(fn func(c *Config)) Config {
	c := Basic()
	states := append([]State(nil), c.Workflow.States...)
	c.Workflow.States = states
	edges := make([]Transition, len(c.Workflow.Transitions))
	for i, e := range c.Workflow.Transitions {
		e.From = append([]string(nil), e.From...)
		edges[i] = e
	}
	c.Workflow.Transitions = edges
	c.Columns = map[string]Column{"in-progress": {WIP: 6}}
	fn(&c)
	return c
}

func drop(c *Config, state string) {
	var keep []State
	for _, s := range c.Workflow.States {
		if s.Name != state {
			keep = append(keep, s)
		}
	}
	c.Workflow.States = keep
	var edges []Transition
	for _, e := range c.Workflow.Transitions {
		if e.To == state {
			continue
		}
		var from []string
		for _, f := range e.From {
			if f != state {
				from = append(from, f)
			}
		}
		if len(from) > 0 {
			e.From = from
			edges = append(edges, e)
		}
	}
	c.Workflow.Transitions = edges
}

func paths(cs []Change) map[string]Change {
	out := map[string]Change{}
	for _, c := range cs {
		out[c.Path] = c
	}
	return out
}

// TestConfigDiffKeyed (slice 2d plan, section 7): config.validate's
// changes are keyed by state key and move, never by array index, so a
// reorder reads as one order change and a relabel as one label change.
// Guard diff_keyed.
func TestConfigDiffKeyed(t *testing.T) {
	if d := Diff(Basic(), Basic()); len(d) != 0 {
		t.Fatalf("no edit: %+v", d)
	}
	next := edit(func(c *Config) {
		s := c.Workflow.States
		s[3], s[4] = s[4], s[3] // awaiting-approval before in-review
		s[4].Label = "Review"
		c.Workflow.States = append(s, State{Name: "blocked", Category: CategoryActive})
		c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"in-progress"}, To: "blocked"})
		c.Workflow.Transitions[2].Guards.AllowedRoles = []string{"implementer"}
		c.Columns["in-progress"] = Column{WIP: 4}
		c.Labels = []string{"checkout"}
	})
	got := paths(Diff(columned(), next))
	want := map[string][2]string{
		"states.in-review.label":                            {"In review", "Review"},
		"states.blocked":                                    {"", "blocked"},
		"states.in-progress.wip":                            {"6", "4"},
		"moves.in-progress->blocked":                        {"", "in-progress->blocked"},
		"moves.in-progress->in-review.guards.allowed_roles": {"", `["implementer"]`},
		"labels": {"[]", `["checkout"]`},
	}
	for p, w := range want {
		if c, ok := got[p]; !ok || c.Before != w[0] || c.After != w[1] {
			t.Errorf("%s: %+v, want %q → %q", p, c, w[0], w[1])
		}
	}
	if c := got["states.order"]; !strings.Contains(c.After, "awaiting-approval, in-review") {
		t.Errorf("states.order: %+v", c)
	}
	if len(got) != len(want)+1 {
		t.Errorf("%d changes, want %d: %+v", len(got), len(want)+1, got)
	}
	removed := paths(Diff(columned(), edit(func(c *Config) { drop(c, "approved") })))
	// Approve led there, and no other move of awaiting-approval is one.
	if c, ok := removed["states.approved"]; !ok || c.After != "" || len(removed) != 2 ||
		removed["states.awaiting-approval.approve_to"].Before != "approved" || removed["states.awaiting-approval.approve_to"].After != "" {
		t.Errorf("removing approved: %+v", removed)
	}
}

// TestRemovedStateCountsOnce (R195; 2d.md, "How changes are counted"): a
// removed state is one change, the moves removed with it listed under it
// and not counted again. A move between two removed states is listed once,
// under whichever comes first in the config diffed from, and a move removed
// between kept states stays a change of its own.
func TestRemovedStateCountsOnce(t *testing.T) {
	d := Diff(columned(), edit(func(c *Config) { drop(c, "in-review") }))
	six := []string{"approved->in-review", "awaiting-approval->in-review", "in-progress->in-review", "in-review->awaiting-approval", "in-review->in-progress", "in-review->wont-fix", "ready->in-review"}
	if len(d) != 1 || d[0].Path != "states.in-review" || d[0].Before != "in-review" || d[0].After != "" || !slices.Equal(d[0].Moves, six) {
		t.Fatalf("removing in-review, with its seven moves: %+v, want one change listing %v", d, six)
	}
	d = Diff(columned(), edit(func(c *Config) {
		drop(c, "awaiting-approval")
		drop(c, "approved")
		c.Workflow.Transitions = c.Workflow.Transitions[1:] // backlog->ready
	}))
	want := []Change{
		{Path: "states.awaiting-approval", Before: "awaiting-approval",
			Moves: []string{"awaiting-approval->approved", "awaiting-approval->in-review", "awaiting-approval->wont-fix", "in-review->awaiting-approval"}},
		{Path: "states.approved", Before: "approved", Moves: []string{"approved->done", "approved->in-review", "approved->wont-fix"}},
		{Path: "moves.backlog->ready", Before: "backlog->ready"},
	}
	if d = bare(d); fmt.Sprint(d) != fmt.Sprint(want) {
		t.Fatalf("two states and a move removed:\n got %+v\nwant %+v", d, want)
	}
}

// TestSharedRuleCountsOnce (2d.md, "How changes are counted"): one edit to a
// rule that several moves share is one change, at the first of its moves,
// listing them all. Two edits stay two, two rules are never one, and a rule
// that changed on one move lists no moves.
func TestSharedRuleCountsOnce(t *testing.T) {
	shared := func(from ...string) Transition {
		return Transition{From: from, To: "wont-fix", Guards: Guards{HumanOnly: true, AllowedRoles: []string{"lead"}}}
	}
	// with is columned with the edges into wont-fix, then those out of it, replaced.
	with := func(edges ...Transition) Config {
		return edit(func(c *Config) {
			keep := c.Workflow.Transitions[:0]
			for _, e := range c.Workflow.Transitions {
				if e.To != "wont-fix" {
					keep = append(keep, e)
				}
			}
			c.Workflow.Transitions = append(keep, edges...)
		})
	}
	ruled := func(e Transition, fn func(e *Transition)) Transition {
		fn(&e)
		return e
	}
	three := []string{"backlog->wont-fix", "in-progress->wont-fix", "ready->wont-fix"}
	old := with(shared("backlog", "ready", "in-progress"))
	reason := func(e *Transition) { e.Guards.RequiresReason = true }
	for _, tc := range []struct {
		name     string
		old, new Config
		want     []Change
	}{
		{"a rule added", old, with(ruled(shared("backlog", "ready", "in-progress"), reason)),
			[]Change{{Path: "moves.backlog->wont-fix.guards.requires_reason", After: "true", Moves: three}}},
		{"a rule removed", old, with(ruled(shared("backlog", "ready", "in-progress"), func(e *Transition) { e.Guards.HumanOnly = false })),
			[]Change{{Path: "moves.backlog->wont-fix.guards.human_only", Before: "true", Moves: three}}},
		{"a rule changed, and the moves' name", old, with(ruled(shared("backlog", "ready", "in-progress"), func(e *Transition) {
			e.Guards.AllowedRoles, e.Label = []string{"triager"}, "drop"
		})), []Change{
			{Path: "moves.backlog->wont-fix.label", After: "drop", Moves: three},
			{Path: "moves.backlog->wont-fix.guards.allowed_roles", Before: `["lead"]`, After: `["triager"]`, Moves: three},
		}},
		{"the same edit on two, another on the third", old, with(ruled(shared("backlog", "ready"), reason),
			ruled(shared("in-progress"), func(e *Transition) { e.Guards.RequiresClaim = true })), []Change{
			{Path: "moves.backlog->wont-fix.guards.requires_reason", After: "true", Moves: []string{"backlog->wont-fix", "ready->wont-fix"}},
			{Path: "moves.in-progress->wont-fix.guards.requires_claim", After: "true"},
		}},
		{"one rule given two values", old, with(ruled(shared("backlog", "ready"), func(e *Transition) { e.Guards.AllowedRoles = []string{"triager"} }),
			ruled(shared("in-progress"), func(e *Transition) { e.Guards.AllowedRoles = []string{"reviewer"} })), []Change{
			{Path: "moves.backlog->wont-fix.guards.allowed_roles", Before: `["lead"]`, After: `["triager"]`, Moves: []string{"backlog->wont-fix", "ready->wont-fix"}},
			{Path: "moves.in-progress->wont-fix.guards.allowed_roles", Before: `["lead"]`, After: `["reviewer"]`},
		}},
		{"the same edit written as an edge a move", old, with(ruled(shared("backlog"), reason), ruled(shared("ready"), reason), ruled(shared("in-progress"), reason)),
			[]Change{{Path: "moves.backlog->wont-fix.guards.requires_reason", After: "true", Moves: three}}},
		{"on one move only", with(shared("ready")), with(ruled(shared("ready"), reason)),
			[]Change{{Path: "moves.ready->wont-fix.guards.requires_reason", After: "true"}}},
		{"two rules that read alike, edited alike", with(shared("backlog"), shared("ready")), with(ruled(shared("backlog"), reason), ruled(shared("ready"), reason)), []Change{
			{Path: "moves.backlog->wont-fix.guards.requires_reason", After: "true"},
			{Path: "moves.ready->wont-fix.guards.requires_reason", After: "true"},
		}},
		{"beside a removed state", old, func() Config {
			c := with(ruled(shared("backlog", "ready", "in-progress"), reason))
			drop(&c, "in-progress")
			return c
		}(), []Change{
			{Path: "states.in-progress", Before: "in-progress", Moves: []string{"in-progress->in-review", "in-progress->ready", "in-progress->wont-fix", "in-review->in-progress", "ready->in-progress"}},
			{Path: "moves.backlog->wont-fix.guards.requires_reason", After: "true", Moves: []string{"backlog->wont-fix", "ready->wont-fix"}},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := bare(Diff(tc.old, tc.new)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got  %+v\nwant %+v", got, tc.want)
			}
		})
	}
}

// TestDiffNamesEveryChange: over random pairs of configs, Diff names each
// value that differs exactly once, with what it was and is: a state added,
// removed or edited, the columns' order, the initial state, a section, a
// move added or removed, and each member of a kept move's rule, in a change
// of its own or among another's moves. One edit to one stored rule counts
// once. What differs is read from the configs here, without Diff's helpers.
// It stops after two seconds.
func TestDiffNamesEveryChange(t *testing.T) {
	const seed = 41
	stop, pairs, grouped, under := time.Now().Add(2*time.Second), 0, 0, 0
	for ; pairs < 3000 && time.Now().Before(stop); pairs++ {
		r := rand.New(rand.NewPCG(seed, uint64(pairs)))
		old := randomConfig(r)
		next := randomConfig(r)
		if r.IntN(4) > 0 {
			next = mutated(r, old)
		}
		want := map[string]int{}
		differs := func(path, a, b string) {
			if a != b {
				want[fmt.Sprintf("%s: %s -> %s", path, a, b)]++
			}
		}
		var order [2][]string
		for _, o := range old.Workflow.States {
			at := slices.IndexFunc(next.Workflow.States, func(s State) bool { return s.Name == o.Name })
			if at < 0 {
				differs("states."+o.Name, o.Name, "")
				continue
			}
			n, p := next.Workflow.States[at], "states."+o.Name
			order[0] = append(order[0], o.Name)
			differs(p+".label", o.Label, n.Label)
			differs(p+".awaits_human", fmt.Sprint(o.AwaitsHuman), fmt.Sprint(n.AwaitsHuman))
			differs(p+".wip", fmt.Sprint(old.Columns[o.Name].WIP), fmt.Sprint(next.Columns[o.Name].WIP))
		}
		for _, n := range next.Workflow.States {
			if slices.ContainsFunc(old.Workflow.States, func(s State) bool { return s.Name == n.Name }) {
				order[1] = append(order[1], n.Name)
			} else {
				differs("states."+n.Name, "", n.Name)
			}
		}
		differs("states.order", strings.Join(order[0], ", "), strings.Join(order[1], ", "))
		differs("workflow.initial", old.Workflow.Initial, next.Workflow.Initial)
		differs("labels", `["`+old.Labels[0]+`"]`, `["`+next.Labels[0]+`"]`)
		was, is := byMove(old), byMove(next)
		for k, o := range was {
			n, kept := is[k]
			if !kept {
				want[k+" removed"]++
				continue
			}
			for _, m := range ruleMembers {
				if a, b := m.of(o.edge), m.of(n.edge); a != b {
					want[fmt.Sprintf("%s.%s: %s -> %s", k, m.name, a, b)]++
				}
			}
		}
		for k := range is {
			if _, had := was[k]; !had {
				want[k+" added"]++
			}
		}
		// The same change to the arc workflow reads the same, under its name.
		var arcs []Change
		for _, c := range Diff(Config{Workflow: old.Workflow}, Config{Workflow: next.Workflow}) {
			c.Path = arcAt + strings.TrimPrefix(c.Path, "workflow.")
			arcs = append(arcs, c)
		}
		if of := Diff(Config{ArcWorkflow: &old.Workflow}, Config{ArcWorkflow: &next.Workflow}); !reflect.DeepEqual(of, arcs) {
			t.Fatalf("pair %d: the arc workflow's changes\n %+v\nthe ticket workflow's\n %+v", pairs, of, arcs)
		}
		got, edits, seen := map[string]int{}, map[string]string{}, map[string]bool{}
		for _, c := range Diff(old, next) {
			if seen[c.Path] {
				t.Fatalf("pair %d: two changes at %s", pairs, c.Path)
			}
			seen[c.Path] = true
			rest, ok := strings.CutPrefix(c.Path, "moves.")
			if !ok {
				got[fmt.Sprintf("%s: %s -> %s", c.Path, c.Before, c.After)]++
				for _, k := range c.Moves {
					got[k+" removed"]++
					under++
				}
				continue
			}
			move, member, isRule := strings.Cut(rest, ".")
			if !isRule {
				got[move+map[bool]string{true: " added", false: " removed"}[c.Before == ""]]++
				continue
			}
			on := []string{move}
			if c.Moves != nil {
				if on = c.Moves; len(on) < 2 || on[0] != move {
					t.Fatalf("pair %d: %s lists the moves %v", pairs, c.Path, on)
				}
				grouped++
			}
			for _, k := range on {
				got[fmt.Sprintf("%s.%s: %s -> %s", k, member, c.Before, c.After)]++
				if was[k].at != was[move].at {
					t.Fatalf("pair %d: %s lists %s, which had another rule", pairs, c.Path, k)
				}
			}
			edit := fmt.Sprintf("edge %d %s -> %s", was[move].at, member, c.After)
			if first := edits[edit]; first != "" {
				t.Fatalf("pair %d: one edit counted at %s and %s", pairs, first, c.Path)
			}
			edits[edit] = c.Path
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("seed %d, pair %d: named\n %v\nwhat differs\n %v", seed, pairs, got, want)
		}
	}
	t.Logf("%d pairs: %d changes on several moves, %d moves under a removed state", pairs, grouped, under)
	if grouped == 0 || under == 0 {
		t.Error("the pairs held no shared edit, or no removed state")
	}
}

// TestDiffSaysWhatIsAdded (BAT-298): a state or a move added or removed
// lists its settings, a state's approvers are compared, and the arc
// workflow is Baton's default or the config's own.
func TestDiffSaysWhatIsAdded(t *testing.T) {
	seeded := func(fn func(w *Workflow)) Config {
		w := ArcWorkflowSeed()
		if fn != nil {
			fn(&w)
		}
		return Config{ArcWorkflow: &w}
	}
	rule := Guards{HumanOnly: true, AllowedRoles: []string{"lead"}}
	for _, tc := range []struct {
		name      string
		old, next Config
		want      []Change
	}{
		{"a step and its move", seeded(nil), seeded(func(w *Workflow) {
			w.States = slices.Insert(w.States, 1, State{Name: "costing", Category: CategoryReview, Label: "Costing", Approvers: ApproversArcs, RequiredFields: []string{"cost", "risk"}})
			w.Transitions = append(w.Transitions, Transition{From: []string{"idea"}, To: "costing", Label: "cost it", Guards: rule})
		}), []Change{
			{Path: "arc_workflow.states.costing", After: "costing", With: []Setting{{"after", "idea"}, {"label", "Costing"}, {"category", "review"}, {"approvers", "arcs"}, {"required_fields", "cost, risk"}}},
			{Path: "arc_workflow.moves.idea->costing", After: "idea->costing", With: []Setting{{"label", "cost it"}, {"guards.allowed_roles", `["lead"]`}, {"guards.human_only", "true"}}}}},
		{"a step's approvers", seeded(nil), seeded(func(w *Workflow) {
			w.States[slices.IndexFunc(w.States, func(s State) bool { return s.Name == "checking" })].Approvers = ""
		}), []Change{{Path: "arc_workflow.states.checking.approvers", Before: "arcs"}}},
		{"the default written out", Config{}, seeded(nil), []Change{{Path: "arc_workflow", Before: "default", After: "own"}}},
		{"the default edited", Config{}, seeded(func(w *Workflow) { w.Initial = "to-shape" }),
			[]Change{{Path: "arc_workflow.initial", Before: "idea", After: "to-shape"}}},
		{"back to the default", seeded(func(w *Workflow) { w.Initial = "to-shape" }), Config{},
			[]Change{{Path: "arc_workflow", Before: "own", After: "default"}, {Path: "arc_workflow.initial", Before: "to-shape", After: "idea"}}},
	} {
		if got := Diff(tc.old, tc.next); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s:\ngot  %+v\nwant %+v", tc.name, got, tc.want)
		}
	}
}

// TestDiffSaysWhereApproveLeads (BAT-298): of two moves that may approve,
// the first in the config is Approve, so their order alone changes where it
// leads; a state's place, a move or a rule can too. A new order that leaves
// Approve as it was changes nothing.
func TestDiffSaysWhereApproveLeads(t *testing.T) {
	ordered := func(targets ...string) Config {
		c := Config{Workflow: Workflow{Initial: "ready", States: []State{{Name: "ready", Category: CategoryReady}, {Name: "in-review", Category: CategoryReview, AwaitsHuman: true},
			{Name: "checked", Category: CategoryReview}, {Name: "shipped", Category: CategoryReview}}}}
		for _, to := range targets {
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: []string{"in-review"}, To: to, Guards: Guards{HumanOnly: true}})
		}
		return c
	}
	old := ordered("checked", "shipped", "ready")
	want := []Change{{Path: "states.in-review.approve_to", Before: "checked", After: "shipped"}}
	if got := Diff(old, ordered("shipped", "checked", "ready")); !reflect.DeepEqual(got, want) {
		t.Errorf("the approving moves swapped: %+v, want %+v", got, want)
	}
	if got := Diff(old, ordered("ready", "checked", "shipped")); len(got) != 0 {
		t.Errorf("a move back put first: %+v, want no change", got)
	}
	// Approve leads to a later state, so a state's place alone gives it one or takes it.
	at := func(c Config, order ...int) Config {
		var states []State
		for _, i := range order {
			states = append(states, c.Workflow.States[i])
		}
		c.Workflow.States = states
		return c
	}
	back := func(c Config) Config { return at(c, 0, 2, 3, 1) }
	member := func(changes []Change) string {
		var out []string
		for _, c := range changes {
			out = append(out, c.Path+" "+c.Before+">"+c.After)
		}
		return strings.Join(out, "; ")
	}
	agents := func(c Config, to string, guards Guards, label string) Config {
		c.Workflow.Transitions = slices.Clone(c.Workflow.Transitions)
		for i := range c.Workflow.Transitions {
			if c.Workflow.Transitions[i].To == to {
				c.Workflow.Transitions[i].Guards, c.Workflow.Transitions[i].Label = guards, label
			}
		}
		return c
	}
	const p = "states.in-review.approve_to "
	for name, x := range map[string]struct {
		old, new Config
		want     string
	}{
		"the state put last":              {old, back(old), "states.order ready, in-review, checked, shipped>ready, checked, shipped, in-review; " + p + "checked>"},
		"the state put before":            {back(old), old, "states.order ready, checked, shipped, in-review>ready, in-review, checked, shipped; " + p + ">checked"},
		"another state put first":         {old, at(old, 2, 0, 1, 3), "states.order ready, in-review, checked, shipped>checked, ready, in-review, shipped; " + p + "checked>shipped"},
		"a new move before it":            {ordered("checked", "ready"), ordered("shipped", "checked", "ready"), p + "checked>shipped; moves.in-review->shipped >in-review->shipped"},
		"a new move after it":             {ordered("checked", "ready"), ordered("checked", "shipped", "ready"), "moves.in-review->shipped >in-review->shipped"},
		"its move taken away":             {old, ordered("shipped", "ready"), p + "checked>shipped; moves.in-review->checked in-review->checked>"},
		"the other move alone a person's": {agents(agents(old, "checked", Guards{}, ""), "shipped", Guards{}, ""), agents(old, "checked", Guards{}, ""), p + "checked>shipped; moves.in-review->shipped.guards.human_only >true"},
		"another move labelled Approve":   {old, agents(old, "shipped", Guards{HumanOnly: true}, "Approve"), p + "checked>shipped; moves.in-review->shipped.label >Approve"},
	} {
		if got := member(Diff(x.old, x.new)); got != x.want {
			t.Errorf("%s: %s, want %s", name, got, x.want)
		}
	}
	// On a project's page Approve is the first move on that asks no reason,
	// whoever may make it: a person's move put after it does not take it.
	arcs := func(first bool, g Guards) Config {
		c, arc := Basic(), ArcWorkflowSeed()
		add := []Transition{{From: []string{"plan-review"}, To: "checking", Guards: g}}
		if arc.Transitions = append(arc.Transitions, add...); first {
			arc.Transitions = append(add, ArcWorkflowSeed().Transitions...)
		}
		c.ArcWorkflow = &arc
		return c
	}
	const moved, added = "arc_workflow.states.plan-review.approve_to building>checking; ", "arc_workflow.moves.plan-review->checking >plan-review->checking"
	for name, x := range map[string]struct {
		new  Config
		want string
	}{
		"a person's move put last":    {arcs(false, Guards{HumanOnly: true}), added},
		"a move put first":            {arcs(true, Guards{}), moved + added},
		"a move with a reason, first": {arcs(true, Guards{RequiresReason: true}), added},
	} {
		if got := member(Diff(Basic(), x.new)); got != x.want {
			t.Errorf("out of plan review, %s: %s, want %s", name, got, x.want)
		}
	}
	// A state that waits for no approval has no Approve to say.
	quiet := func(c Config) Config {
		c.Workflow.States = slices.Clone(c.Workflow.States)
		c.Workflow.States[1].AwaitsHuman = false
		return c
	}
	if got := Diff(quiet(old), quiet(ordered("shipped", "checked", "ready"))); len(got) != 0 {
		t.Errorf("a state that awaits no one: %+v, want no change", got)
	}
}

// bare is changes without what a state or a move is made with.
func bare(changes []Change) []Change {
	for i := range changes {
		changes[i].With = nil
	}
	return changes
}

// ruleMembers are the members of a rule the random workflows set, each with
// its text as a change words it.
var ruleMembers = []struct {
	name string
	of   func(Transition) string
}{
	{"label", func(e Transition) string { return e.Label }},
	{"guards.human_only", func(e Transition) string { return map[bool]string{true: "true"}[e.Guards.HumanOnly] }},
	{"guards.requires_reason", func(e Transition) string { return map[bool]string{true: "true"}[e.Guards.RequiresReason] }},
	{"guards.allowed_roles", func(e Transition) string {
		if len(e.Guards.AllowedRoles) == 0 {
			return ""
		}
		return `["` + strings.Join(e.Guards.AllowedRoles, `","`) + `"]`
	}},
}

type placed struct {
	at   int
	edge Transition
}

// byMove gives each move of cfg its edge and the edge's place in the list.
func byMove(cfg Config) map[string]placed {
	out := map[string]placed{}
	for i, e := range cfg.Workflow.Transitions {
		for _, f := range e.From {
			out[f+"->"+e.To] = placed{i, e}
		}
	}
	return out
}

func randomRule(r *rand.Rand, e *Transition) {
	switch r.IntN(4) {
	case 0:
		e.Label = []string{"", "drop", "close"}[r.IntN(3)]
	case 1:
		e.Guards.HumanOnly = !e.Guards.HumanOnly
	case 2:
		e.Guards.RequiresReason = !e.Guards.RequiresReason
	default:
		e.Guards.AllowedRoles = [][]string{nil, {"lead"}, {"lead", "triager"}}[r.IntN(3)]
	}
}

// randomConfig is a workflow of three to six states whose moves, each
// defined once, stand on edges of one move or several.
func randomConfig(r *rand.Rand) Config {
	var c Config
	names := []string{"a", "b", "c", "d", "e", "f"}[:3+r.IntN(4)]
	r.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
	c.Columns = map[string]Column{}
	for _, n := range names {
		c.Workflow.States = append(c.Workflow.States, State{Name: n, Category: CategoryActive})
		c.Columns[n] = Column{WIP: 1 + r.IntN(3)}
	}
	c.Workflow.Initial = names[0]
	c.Labels = []string{"checkout"}
	for _, to := range names {
		edges := make([]Transition, 1+r.IntN(2))
		for i := range edges {
			edges[i].To = to
			randomRule(r, &edges[i])
			randomRule(r, &edges[i])
		}
		for _, from := range names {
			if e := &edges[r.IntN(len(edges))]; from != to && r.IntN(4) > 0 {
				e.From = append(e.From, from)
			}
		}
		for _, e := range edges {
			if len(e.From) > 0 {
				c.Workflow.Transitions = append(c.Workflow.Transitions, e)
			}
		}
	}
	return c
}

// mutated is old after one to four edits: a rule changed, a move split off
// its rule and changed, a move removed, a state removed or edited, the
// initial state or the labels changed.
func mutated(r *rand.Rand, old Config) Config {
	c := old
	c.Workflow.States = slices.Clone(old.Workflow.States)
	c.Workflow.Transitions = slices.Clone(old.Workflow.Transitions)
	for i := range c.Workflow.Transitions {
		c.Workflow.Transitions[i].From = slices.Clone(c.Workflow.Transitions[i].From)
	}
	for n := 1 + r.IntN(4); n > 0 && len(c.Workflow.Transitions) > 0; n-- {
		i := r.IntN(len(c.Workflow.Transitions))
		e := &c.Workflow.Transitions[i]
		switch r.IntN(7) {
		case 0, 1:
			randomRule(r, e)
		case 2:
			own := *e
			own.From, e.From = e.From[:1:1], e.From[1:]
			randomRule(r, &own)
			c.Workflow.Transitions = append(c.Workflow.Transitions, own)
		case 3:
			e.From = e.From[1:]
		case 4:
			s := &c.Workflow.States[r.IntN(len(c.Workflow.States))]
			s.Label, s.AwaitsHuman = []string{"", "Named"}[r.IntN(2)], r.IntN(2) == 0
			c.Columns = map[string]Column{}
			for _, s := range c.Workflow.States {
				c.Columns[s.Name] = Column{WIP: 1 + r.IntN(3)}
			}
		case 5:
			c.Workflow.Initial = c.Workflow.States[r.IntN(len(c.Workflow.States))].Name
			c.Labels = []string{[]string{"checkout", "returns"}[r.IntN(2)]}
		default:
			if len(c.Workflow.States) > 2 {
				drop(&c, c.Workflow.States[len(c.Workflow.States)-1].Name)
			}
		}
		c.Workflow.Transitions = slices.DeleteFunc(c.Workflow.Transitions, func(e Transition) bool { return len(e.From) == 0 })
	}
	return c
}

// TestStateProblems (slice 2d plan, sections 2 and 4; rulings 8 and 9):
// each problem a state map and the occupied states raise, keyed by state.
// Guards state_map_required, remap_terminal and dead_end_in_use.
func TestStateProblems(t *testing.T) {
	noApproved := edit(func(c *Config) { drop(c, "approved") })
	noAwaiting := edit(func(c *Config) { drop(c, "awaiting-approval") })
	for _, tc := range []struct {
		name     string
		next     Config
		m        StateMap
		occupied map[string]int
		want     []string // code field
	}{
		{"removed, unmapped", noApproved, nil, map[string]int{"approved": 2},
			[]string{"state_in_use workflow.states.approved"}},
		{"removed, mapped", noApproved, StateMap{"approved": "in-review"}, map[string]int{"approved": 2}, nil},
		{"empty, mapped", noApproved, StateMap{"approved": "in-review"}, nil, nil},
		{"empty, unmapped", noApproved, nil, map[string]int{"done": 3}, nil},
		{"kept source", noApproved, StateMap{"ready": "backlog"}, nil, []string{"remap_invalid state_map.ready"}},
		{"unknown source", noApproved, StateMap{"nope": "backlog"}, nil, []string{"remap_invalid state_map.nope"}},
		{"removed target", noApproved, StateMap{"approved": "approved"}, map[string]int{"approved": 1},
			[]string{"remap_invalid state_map.approved"}},
		{"Approve's target", noAwaiting, StateMap{"awaiting-approval": "approved"}, map[string]int{"awaiting-approval": 1},
			[]string{"remap_invalid state_map.awaiting-approval"}},
		// R176: only Approve's target is barred; Reject moves a ticket
		// away from approval, so its target may be a map's.
		{"Reject's target", noAwaiting, StateMap{"awaiting-approval": "in-review"}, map[string]int{"awaiting-approval": 1}, nil},
		{"open to done", noApproved, StateMap{"approved": "done"}, map[string]int{"approved": 1},
			[]string{"remap_terminal state_map.approved"}},
		{"too large", noApproved, StateMap{"approved": "in-review"}, map[string]int{"approved": 1001},
			[]string{"remap_too_large state_map"}},
		{"category across", edit(func(c *Config) { c.Workflow.States[5].Category = CategoryDone }), nil, map[string]int{"approved": 1},
			[]string{"category_in_use workflow.states.approved.category"}},
		{"occupied dead end", edit(func(c *Config) { c.Workflow.Transitions = c.Workflow.Transitions[:7] }), nil, map[string]int{"approved": 1},
			[]string{"dead_end_in_use workflow.states.approved"}},
		{"remapped into a dead end", edit(func(c *Config) {
			drop(c, "approved")
			c.Workflow.States = append(c.Workflow.States, State{Name: "parked", Category: CategoryActive})
		}), StateMap{"approved": "parked"}, map[string]int{"approved": 1}, []string{"dead_end_in_use workflow.states.parked"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, v := range StateProblems(Basic(), tc.next, tc.m, tc.occupied) {
				got = append(got, v.Code+" "+v.Field)
				if v.Code != ProblemRemapInvalid && v.Code != ProblemRemapTooLarge && !strings.Contains(v.Detail, "ticket") {
					t.Errorf("%s: the detail names no count: %q", v.Code, v.Detail)
				}
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// TestWarnings: what is allowed but worth a look, never a refusal.
func TestWarnings(t *testing.T) {
	cfg := edit(func(c *Config) {
		c.Workflow.States = append(c.Workflow.States, State{Name: "parked", Category: CategoryActive})
		c.Workflow.States[3].RequiredFields = append(c.Workflow.States[3].RequiredFields, "approval_comment")
	})
	var got []string
	for _, v := range Warnings(cfg, map[string]int{"in-progress": 7}) {
		got = append(got, v.Code+" "+v.Field)
	}
	want := "[wip_below_count workflow.states.in-progress.wip state_unreachable workflow.states.parked dead_end workflow.states.parked]"
	if fmt.Sprint(got) != want {
		t.Errorf("warnings %v, want %s", got, want)
	}
	added := RequiredFieldsAdded(Basic(), cfg, map[string]int{"in-review": 2, "done": 1})
	if len(added) != 1 || added[0].Field != "workflow.states.in-review.required_fields" || !strings.Contains(added[0].Detail, "approval_comment") {
		t.Errorf("required fields added: %+v", added)
	}
}

// TestApproveIntoDone (R189's B3-G10): with approve going straight to a
// done state, F10 reads the edge labelled approve, so reject's target may
// take a removed state's tickets, and the warnings say the review does not
// offer that approve as Approve.
func TestApproveIntoDone(t *testing.T) {
	straight := func(c *Config) {
		for i := range c.Workflow.Transitions {
			if c.Workflow.Transitions[i].Label == "approve" {
				c.Workflow.Transitions[i].To = "done"
			}
		}
	}
	old := edit(straight)
	next := edit(func(c *Config) { straight(c); drop(c, "awaiting-approval") })
	occupied := map[string]int{"awaiting-approval": 1}
	if got := StateProblems(old, next, StateMap{"awaiting-approval": "in-review"}, occupied); len(got) != 0 {
		t.Errorf("reject's target: %+v, want no problem", got)
	}
	if got := StateProblems(old, next, StateMap{"awaiting-approval": "done"}, occupied); len(got) != 1 || got[0].Code != ProblemRemapInvalid {
		t.Errorf("approve's target: %+v, want remap_invalid", got)
	}
	var got []string
	for _, v := range Warnings(old, nil) {
		if v.Code == WarnApproveIntoDone {
			got = append(got, v.Field+": "+v.Detail)
		}
	}
	if len(got) != 1 || !strings.HasPrefix(got[0], `workflow.states.awaiting-approval: "awaiting-approval"'s approve goes to "done", a done state`) {
		t.Errorf("approve into done: %q", got)
	}
	for _, v := range Warnings(Basic(), nil) {
		if v.Code == WarnApproveIntoDone {
			t.Errorf("Basic: %+v", v)
		}
	}
}

// TestValidateEditorLimits (slice 2d plan, section 3): 50 states, 500
// moves, 40-character labels and 500-character descriptions.
func TestValidateEditorLimits(t *testing.T) {
	cfg := edit(func(c *Config) {
		c.Workflow.States[1].Label = strings.Repeat("é", MaxStateLabel+1)
		c.Workflow.States[2].Description = strings.Repeat("x", MaxStateDescription+1)
		for i := len(c.Workflow.States); i <= MaxStates; i++ {
			c.Workflow.States = append(c.Workflow.States, State{Name: fmt.Sprintf("s%d", i), Category: CategoryActive})
		}
		var all []string
		for _, s := range c.Workflow.States {
			all = append(all, s.Name)
		}
		for _, s := range c.Workflow.States[:11] {
			c.Workflow.Transitions = append(c.Workflow.Transitions, Transition{From: all, To: s.Name})
		}
	})
	var got []string
	for _, v := range Validate(cfg) {
		if strings.Contains(v.Detail, "at most") || strings.Contains(v.Detail, "is over") {
			got = append(got, v.Field)
		}
	}
	want := "[workflow.states workflow.transitions workflow.states.ready.label workflow.states.in-progress.description]"
	if fmt.Sprint(got) != want {
		t.Errorf("limits %v, want %s", got, want)
	}
	if vs := Validate(Basic()); len(vs) != 0 {
		t.Errorf("Basic: %+v", vs)
	}
}
