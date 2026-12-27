package workspace

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"baton/internal/workflow"
)

// TestReviewTellsTheConfig (BAT-298): over random pairs of configs, the
// stored one and the changes config.validate lists rebuild the proposed
// one, so no two proposals read the same. It holds for both workflows,
// what a state or a move is added with, long texts, long lists and
// sections. A change the page has no room for says that it is cut, and its
// two sides still differ.
func TestReviewTellsTheConfig(t *testing.T) {
	stop, pairs, told, cuts, narrowed := time.Now().Add(4*time.Second), 0, 0, 0, 0
	for ; pairs < 3000 && time.Now().Before(stop); pairs++ {
		r := rand.New(rand.NewPCG(298, uint64(pairs)))
		old := workflow.Normalise(someConfig(r))
		next := workflow.Normalise(someConfig(r))
		if r.IntN(4) > 0 {
			next = workflow.Normalise(edited(r, old))
		}
		changes := workflow.Diff(old, next)
		for _, c := range changes {
			// Cut to its shortest, a change still shows that it is one.
			if c := c.Shortened(workflow.ChangeChars / 4); c.Before == c.After || !c.Cut {
				t.Fatalf("pair %d: %s cut reads the same before and after: %q", pairs, c.Path, c.After)
			}
		}
		out := emptyAnswer()
		pageAnswer(out, nil, changes, nil, nil, true)
		cut, seen := out.ChangesMore > 0, map[string]bool{}
		for i, c := range out.Changes {
			if seen[c.Path] {
				t.Fatalf("pair %d: %s is listed twice", pairs, c.Path)
			}
			seen[c.Path] = true
			if c.Before == c.After {
				t.Fatalf("pair %d: %s reads the same before and after: %q", pairs, c.Path, c.After)
			}
			if c.Cut {
				cut = true
				cuts++
			} else if c.Before != changes[i].Before {
				narrowed++
			}
		}
		if cut {
			continue
		}
		told++
		got, want := meaning(old), meaning(next)
		readChanges(t, got, out.Changes)
		if !reflect.DeepEqual(got, want) {
			for _, k := range slices.Sorted(maps.Keys(want)) {
				if got[k] != want[k] {
					t.Errorf("pair %d, %s: the review tells\n %s\nthe config has\n %s", pairs, k, got[k], want[k])
				}
				delete(got, k)
			}
			for k, v := range got {
				if _, ok := want[k]; !ok {
					t.Errorf("pair %d, %s: the review tells %s, which the config has not", pairs, k, v)
				}
			}
			t.FailNow()
		}
	}
	t.Logf("%d pairs: %d told whole, %d changes narrowed, %d cut", pairs, told, narrowed, cuts)
	if told < pairs/2 || narrowed == 0 {
		t.Error("too few pairs were told whole, or none had a long value")
	}
}

// TestReviewTellsWhichOfTwo (BAT-298): a text that repeats itself, changed
// at one place or at another, is narrowed to as much as tells which.
func TestReviewTellsWhichOfTwo(t *testing.T) {
	const line = "the reviewer opens the branch and answers on the ticket; "
	stored := strings.Repeat(line, 8)
	listed := map[string]int{}
	for i := range 8 {
		next := strings.Repeat(line, i) + strings.Replace(line, "opens", "closes", 1) + strings.Repeat(line, 7-i)
		c := workflow.Change{Path: "states.ready.description", Before: stored, After: next}.Narrowed()
		if got := told(t, c.Path, stored, c.Before, c.After); got != next {
			t.Errorf("line %d changed: %q → %q tells\n%s", i, c.Before, c.After, got)
		}
		if before, ok := listed[c.Before+" → "+c.After]; ok {
			t.Errorf("lines %d and %d changed read the same: %q → %q", before, i, c.Before, c.After)
		}
		listed[c.Before+" → "+c.After] = i
	}
}

// meaning is all a config says, by the names its changes have.
func meaning(cfg workflow.Config) map[string]string {
	out := map[string]string{"arc_workflow": "default"}
	set := func(k, v string) {
		if v != "" && v != "false" {
			out[k] = v
		}
	}
	text := func(v any) string {
		b, _ := json.Marshal(v)
		return tidy(string(b))
	}
	if cfg.ArcWorkflow != nil {
		out["arc_workflow"] = "own"
	}
	for at, wf := range map[string]workflow.Workflow{"": cfg.Workflow, "arc_workflow.": cfg.ArcWorkflowOf()} {
		var order []string
		for _, s := range wf.States {
			p := at + "states." + s.Name
			order = append(order, s.Name)
			out[p] = s.Name
			set(p+".label", s.Label)
			set(p+".description", s.Description)
			set(p+".category", s.Category)
			set(p+".awaits_human", strconv.FormatBool(s.AwaitsHuman))
			set(p+".approvers", s.Approvers)
			set(p+".required_fields", strings.Join(s.RequiredFields, ", "))
			set(p+".required_one_of", workflow.OneOfText(s.RequiredOneOf))
			if n := cfg.Columns[s.Name].WIP; n > 0 && at == "" {
				set(p+".wip", strconv.Itoa(n))
			}
		}
		out[at+"states.order"] = strings.Join(order, ", ")
		out[map[bool]string{true: "workflow.initial", false: at + "initial"}[at == ""]] = wf.Initial
		for _, e := range wf.Transitions {
			for _, from := range e.From {
				p := at + "moves." + from + "->" + e.To
				out[p] = from + "->" + e.To
				set(p+".label", e.Label)
				var guards map[string]any
				_ = json.Unmarshal([]byte(text(e.Guards)), &guards)
				for k, v := range guards {
					out[p+".guards."+k] = text(v)
				}
			}
		}
	}
	var sections map[string]any
	_ = json.Unmarshal([]byte(text(cfg)), &sections)
	for k, v := range sections {
		if k != "workflow" && k != "columns" && k != "arc_workflow" {
			out[k] = text(v)
		}
	}
	return out
}

// tidy is JSON text with its members in order; any other text as it is.
func tidy(s string) string {
	var v any
	if json.Unmarshal([]byte(s), &v) != nil {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// readChanges is a careful reader of the review: it knows the stored
// config, m, and changes it as each change says.
func readChanges(t *testing.T, m map[string]string, changes []workflow.Change) {
	t.Helper()
	drop := func(k string) {
		delete(m, k)
		for x := range m {
			if strings.HasPrefix(x, k+".") {
				delete(m, x)
			}
		}
	}
	type state struct{ at, name, after string }
	var added []state
	for _, c := range changes {
		// An edit to the default arc workflow makes it the config's own.
		if strings.HasPrefix(c.Path, "arc_workflow.") {
			m["arc_workflow"] = "own"
		}
	}
	for _, c := range changes {
		at, path := "", c.Path
		if rest, ok := strings.CutPrefix(path, "arc_workflow."); ok {
			at, path = "arc_workflow.", rest
		}
		if strings.HasSuffix(path, ".approve_to") || strings.HasSuffix(path, ".coordinator_power") {
			continue // It follows from the states, the moves and their order.
		}
		if strings.HasPrefix(path, "states.") && strings.Count(path, ".") == 1 && path != "states.order" || strings.HasPrefix(path, "moves.") && !strings.Contains(path, ".guards.") && !strings.HasSuffix(path, ".label") {
			if c.After == "" {
				drop(c.Path)
				for _, k := range c.Moves {
					drop(at + "moves." + k)
				}
				if name, ok := strings.CutPrefix(path, "states."); ok {
					order := strings.Split(m[at+"states.order"], ", ")
					m[at+"states.order"] = strings.Join(slices.DeleteFunc(order, func(s string) bool { return s == name }), ", ")
				}
				continue
			}
			m[c.Path] = c.After
			placed := state{at, c.After, ""}
			for _, s := range c.With {
				if s.Name == "after" {
					placed.after = s.Value
					continue
				}
				m[c.Path+"."+s.Name] = tidyRule(s.Name, s.Value)
			}
			if strings.HasPrefix(path, "states.") {
				added = append(added, placed)
			}
			continue
		}
		on := []string{c.Path}
		if move, member, ok := strings.Cut(strings.TrimPrefix(path, "moves."), "."); ok && strings.HasPrefix(path, "moves.") && len(c.Moves) > 0 {
			on = on[:0]
			if c.Moves[0] != move {
				t.Fatalf("%s lists its moves as %v", c.Path, c.Moves)
			}
			for _, k := range c.Moves {
				on = append(on, at+"moves."+k+"."+member)
			}
		}
		for _, k := range on {
			if v := told(t, k, m[k], c.Before, c.After); v == "" || v == "false" && strings.HasSuffix(k, ".awaits_human") {
				delete(m, k)
			} else {
				m[k] = tidyRule(k, v)
			}
		}
	}
	// The states added stand after the one each names, in turn.
	for _, s := range added {
		order := slices.DeleteFunc(strings.Split(m[s.at+"states.order"], ", "), func(x string) bool { return x == "" })
		m[s.at+"states.order"] = strings.Join(slices.Insert(order, slices.Index(order, s.after)+1, s.name), ", ")
	}
}

// tidyRule tidies the values written as JSON: a rule's and a section's.
func tidyRule(name, v string) string {
	if strings.Contains(name, "guards.") || !strings.Contains(name, ".") && name != "description" && name != "label" {
		return tidy(v)
	}
	return v
}

// told is the value a change gives a setting that is stored as was.
func told(t *testing.T, path, was, before, after string) string {
	t.Helper()
	if before == was || before == "false" && was == "" || before == "" || after == "" {
		return after
	}
	switch {
	case strings.HasSuffix(path, ".required_fields"), strings.HasSuffix(path, "states.order"):
		list := func(s string) []any {
			var out []any
			for _, x := range strings.Split(s, ", ") {
				out = append(out, x)
			}
			return out
		}
		var out []string
		for _, v := range put(t, path, list(was), list(before), list(after)).([]any) {
			out = append(out, v.(string))
		}
		return strings.Join(out, ", ")
	case !strings.Contains(path, ".") || strings.Contains(path, ".guards."):
		var w, b, a any
		if json.Unmarshal([]byte(was), &w) != nil || json.Unmarshal([]byte(before), &b) != nil || json.Unmarshal([]byte(after), &a) != nil {
			t.Fatalf("%s is no JSON: %s, %s, %s", path, was, before, after)
		}
		out, _ := json.Marshal(put(t, path, w, b, a))
		return string(out)
	}
	return put(t, path, was, before, after).(string)
}

// put changes was as a narrowed before and after say.
func put(t *testing.T, path string, was, before, after any) any {
	t.Helper()
	if reflect.DeepEqual(was, before) {
		return after
	}
	switch b := before.(type) {
	case string:
		w, wok := was.(string)
		a, aok := after.(string)
		if !wok || !aok {
			return after
		}
		if strings.HasPrefix(b, "…") && strings.HasPrefix(a, "…") {
			b, a = strings.TrimPrefix(b, "…"), strings.TrimPrefix(a, "…")
		}
		if strings.HasSuffix(b, "…") && strings.HasSuffix(a, "…") {
			b, a = strings.TrimSuffix(b, "…"), strings.TrimSuffix(a, "…")
		}
		first, _, ok := strings.Cut(w, b)
		if !ok || strings.Contains(w[len(first)+1:], b) {
			t.Fatalf("%s: %q does not stand once in %q", path, b, w)
		}
		return first + a + w[len(first)+len(b):]
	case []any:
		w, a := was.([]any), after.([]any)
		if len(b) > 0 && b[0] == "…" {
			b, a = b[1:], a[1:]
		}
		if len(b) > 0 && b[len(b)-1] == "…" {
			b, a = b[:len(b)-1], a[:len(a)-1]
		}
		for i := 0; i+len(b) <= len(w); i++ {
			if reflect.DeepEqual(w[i:i+len(b)], b) {
				return slices.Concat(w[:i], a, w[i+len(b):])
			}
		}
		t.Fatalf("%s: %v does not stand in %v", path, b, w)
	case map[string]any:
		w, a := maps.Clone(was.(map[string]any)), after.(map[string]any)
		for k, v := range b {
			if x, ok := a[k]; ok {
				w[k] = put(t, path+"."+k, w[k], v, x)
			} else {
				delete(w, k)
			}
		}
		for k, v := range a {
			if _, ok := b[k]; !ok {
				w[k] = v
			}
		}
		return w
	}
	return after
}

var someWords = strings.Fields("the reviewer opens the branch and reads the change then writes what it found on the ticket so the author can answer")

func someText(r *rand.Rand, most int) string {
	var out []string
	for n := r.IntN(most / 6); n > 0; n-- {
		out = append(out, someWords[r.IntN(len(someWords))])
	}
	return strings.Join(out, []string{" ", "\n"}[r.IntN(10)/9])
}

func someNames(r *rand.Rand, stem string, most int) []string {
	var out []string
	for i := range most {
		if r.IntN(2) == 0 {
			out = append(out, fmt.Sprintf("%s-%d", stem, i))
		}
	}
	r.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

func pick[T any](r *rand.Rand, of ...T) T { return of[r.IntN(len(of))] }

func someState(r *rand.Rand, name string, arc bool) workflow.State {
	s := workflow.State{Name: name, Category: pick(r, workflow.CategoryActive, workflow.CategoryBacklog, workflow.CategoryDone),
		Label: pick(r, "", "Named", "Doing"), RequiredFields: someNames(r, "field", pick(r, 0, 2, 30))}
	if r.IntN(3) == 0 {
		s.Description = someText(r, workflow.MaxStateDescription)
	}
	if arc {
		s.Approvers = pick(r, "", workflow.ApproversArcs)
	} else {
		s.AwaitsHuman = r.IntN(3) == 0
	}
	if r.IntN(4) == 0 {
		s.RequiredOneOf = [][]string{{"field-1", "field-2"}, {"field-3"}}[:1+r.IntN(2)]
	}
	return s
}

func someRule(r *rand.Rand, e *workflow.Transition) {
	g := &e.Guards
	for n := r.IntN(4); n > 0; n-- {
		switch r.IntN(11) {
		case 0:
			e.Label = pick(r, "", "drop", "close")
		case 1:
			g.HumanOnly = !g.HumanOnly
		case 2:
			g.AllowedRoles = someNames(r, "role", pick(r, 2, 20))
		case 3:
			g.RequiresReason = !g.RequiresReason
		case 4:
			g.RequiresClaim = !g.RequiresClaim
		case 5:
			g.RequiresSummaryEdit = !g.RequiresSummaryEdit
		case 6:
			g.RequiresHandoff = !g.RequiresHandoff
		case 7:
			g.SettleItems = !g.SettleItems
		case 8:
			g.ReviewByOther = pick[any](r, nil, true, "session")
		case 9:
			g.NoOpen = pick(r, nil, &workflow.NoOpen{Items: pick[any](r, true, "unverified"), Questions: r.IntN(2) == 0},
				&workflow.NoOpen{Findings: pick(r, []string{"blocker"}, []string{"blocker", "major"})})
		default:
			g.NoOpenWaits = pick(r, nil, []string{"ticket"}, []string{"ticket", "decision"})
		}
	}
}

func someWorkflow(r *rand.Rand, arc bool) workflow.Workflow {
	var w workflow.Workflow
	names := []string{"a", "b", "c", "d", "e", "f"}[:3+r.IntN(4)]
	names = slices.Clone(names)
	r.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
	for _, n := range names {
		w.States = append(w.States, someState(r, n, arc))
	}
	w.Initial = pick(r, names...)
	for _, to := range names {
		edges := make([]workflow.Transition, 1+r.IntN(2))
		for i := range edges {
			edges[i].To = to
			someRule(r, &edges[i])
		}
		for _, from := range names {
			if e := &edges[r.IntN(len(edges))]; from != to && r.IntN(3) > 0 {
				e.From = append(e.From, from)
			}
		}
		for _, e := range edges {
			if len(e.From) > 0 {
				w.Transitions = append(w.Transitions, e)
			}
		}
	}
	return w
}

func someConfig(r *rand.Rand) workflow.Config {
	c := workflow.Config{Workflow: someWorkflow(r, false), Columns: map[string]workflow.Column{}}
	for _, s := range c.Workflow.States {
		c.Columns[s.Name] = workflow.Column{WIP: r.IntN(3)}
	}
	if r.IntN(3) > 0 {
		w := someWorkflow(r, true)
		c.ArcWorkflow = &w
	}
	for n := r.IntN(6); n > 0; n-- {
		someSection(r, &c)
	}
	return c
}

func someSection(r *rand.Rand, c *workflow.Config) {
	switch r.IntN(9) {
	case 0:
		c.Labels = someNames(r, "label", pick(r, 3, 60))
	case 1:
		c.AgentRules = someText(r, workflow.AgentRulesMax)
	case 2:
		c.Severities = pick(r, []string{"blocker", "major", "minor"}, []string{"major", "blocker", "minor"})
	case 3:
		c.Fields = map[string]workflow.Field{}
		for _, n := range someNames(r, "field", 20) {
			c.Fields[n] = workflow.Field{Type: pick(r, "text", "enum"), Max: r.IntN(300), Values: someNames(r, "value", 5)}
		}
	case 4:
		c.DecisionKinds = nil
		for _, n := range someNames(r, "kind", 8) {
			c.DecisionKinds = append(c.DecisionKinds, workflow.DecisionKind{Name: n, AnswerableBy: pick(r, []string{"human"}, []string{"any"}), MinDeadline: int64(r.IntN(9000))})
		}
	case 5:
		c.Limits = &workflow.Limits{Workspace: r.IntN(3), Agents: map[string]int{}}
		for _, n := range someNames(r, "builder", 30) {
			c.Limits.Agents[n] = 1 + r.IntN(4)
		}
	case 6:
		c.DefaultRole = pick(r, "", "builder", "reviewer")
	case 7:
		c.Coordinators = pick(r, nil, &workflow.Coordinators{Roles: []string{"lead"}}, &workflow.Coordinators{Roles: []string{"lead"}, Powers: map[string]bool{workflow.PowerReviewMoves: false}})
	default:
		c.AgentsMayShape = pick(r, nil, new(bool))
	}
}

// edited is old after one to five edits to either workflow or a section.
func edited(r *rand.Rand, old workflow.Config) workflow.Config {
	var c workflow.Config
	b, _ := json.Marshal(old)
	if err := json.Unmarshal(b, &c); err != nil {
		panic(err)
	}
	for n := 1 + r.IntN(5); n > 0; n-- {
		w, arc := &c.Workflow, false
		if r.IntN(2) == 0 {
			own := c.ArcWorkflowOf()
			c.ArcWorkflow = &own
			w, arc = c.ArcWorkflow, true
		}
		i := r.IntN(len(w.States))
		switch r.IntN(9) {
		case 0, 1:
			if len(w.Transitions) > 0 {
				someRule(r, &w.Transitions[r.IntN(len(w.Transitions))])
			}
		case 2:
			w.States[i] = someState(r, w.States[i].Name, arc)
		case 3:
			// One word of a description changes, wherever it stands.
			if words := strings.Fields(w.States[i].Description); len(words) > 0 {
				words[r.IntN(len(words))] = pick(r, "closes", "reads", "")
				w.States[i].Description = strings.Join(words, " ")
			}
		case 4:
			s := someState(r, fmt.Sprintf("new-%d", r.IntN(4)), arc)
			if !slices.ContainsFunc(w.States, func(x workflow.State) bool { return x.Name == s.Name }) {
				e := workflow.Transition{From: []string{w.States[i].Name}, To: s.Name}
				someRule(r, &e)
				w.Transitions = append(w.Transitions, e)
				w.States = slices.Insert(w.States, r.IntN(len(w.States)+1), s)
			}
		case 5:
			if len(w.States) > 2 {
				gone := w.States[i].Name
				w.States = slices.Delete(w.States, i, i+1)
				for j := range w.Transitions {
					w.Transitions[j].From = slices.DeleteFunc(w.Transitions[j].From, func(f string) bool { return f == gone || w.Transitions[j].To == gone })
				}
				w.Transitions = slices.DeleteFunc(w.Transitions, func(e workflow.Transition) bool { return len(e.From) == 0 })
				w.Initial = w.States[0].Name
			}
		case 6:
			w.States[0], w.States[i] = w.States[i], w.States[0]
		case 7:
			if words := strings.Fields(c.AgentRules); len(words) > 0 {
				words[r.IntN(len(words))] = "never"
				c.AgentRules = strings.Join(words, " ")
			}
		default:
			someSection(r, &c)
		}
	}
	return c
}
