package workspace

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/workflow"
)

// TestValidatePage (R174's CM2D-G5; BAT-298): a change of config.validate's
// over 200 characters says what differs, and past the page's room for long
// ones is cut to 200, ending in "…", marked cut and still starting where
// its sides differ; the first 40 are listed, or with full=true as many as a
// 64 KB page holds, and changes_more counts the rest. A change's list of
// moves is never cut.
func TestValidatePage(t *testing.T) {
	long := strings.Repeat("\u0001", workflow.MaxStateDescription)
	none, room := 0, workflow.LongChanges
	ch := workflow.Change{Path: "states.in-progress.description", Before: long + "a" + long, After: long + "b" + long}.Fit(&none)
	if n := utf8.RuneCountInString(ch.Path + ch.Before + ch.After); n > workflow.ChangeChars || !ch.Cut || !strings.HasSuffix(ch.Before, "…") || !strings.HasSuffix(ch.After, "…") ||
		!strings.Contains(ch.Before, "a") || !strings.Contains(ch.After, "b") {
		t.Errorf("cut to %d characters: %+v", n, ch)
	}
	words := strings.Repeat("the author answers ", 25)
	ch = workflow.Change{Path: "states.in-progress.description", Before: words + "and closes it", After: words + "and reopens it"}.Fit(&room)
	if ch.Cut || !strings.HasPrefix(ch.Before, "…") || !strings.HasSuffix(ch.Before, "answers and closes it") || !strings.HasSuffix(ch.After, "answers and reopens it") ||
		utf8.RuneCountInString(ch.Before) > 80 || room >= workflow.LongChanges {
		t.Errorf("a long value with a short difference: %+v, %d left", ch, room)
	}
	if short := (workflow.Change{Path: "states.ready.label", After: "Ready"}).Fit(&none); short.After != "Ready" || short.Cut {
		t.Errorf("a short change was cut: %+v", short)
	}
	all := make([]workflow.Change, 5000)
	for i := range all {
		all[i] = workflow.Change{Path: "states.in-progress.description", Before: long, After: long}
	}
	out := emptyAnswer()
	pageAnswer(out, nil, all, nil, nil, false)
	if len(out.Changes) != changesListed || out.ChangesMore != len(all)-changesListed {
		t.Errorf("without full: %d listed, %d more", len(out.Changes), out.ChangesMore)
	}
	out = emptyAnswer()
	pageAnswer(out, nil, all, nil, nil, true)
	if n := core.EncodedLen(out); n > validatePage || out.ChangesMore == 0 || len(out.Changes)+out.ChangesMore != len(all) {
		t.Errorf("full: %d bytes, %d listed, %d more", n, len(out.Changes), out.ChangesMore)
	}
	// The moves a change lists count towards the page: each change is
	// listed with all of them, or not listed and counted.
	name := strings.Repeat("k", workflow.MaxName)
	moves := make([]string, workflow.MaxStates-1)
	for i := range moves {
		moves[i] = name + "->" + name
	}
	all = all[:changesListed]
	for i := range all {
		all[i] = workflow.Change{Path: "moves." + moves[0] + ".guards.human_only", After: "true", Moves: moves}
	}
	out = emptyAnswer()
	pageAnswer(out, nil, all, nil, nil, false)
	if n := core.EncodedLen(out); n > validatePage || len(out.Changes) == 0 || out.ChangesMore == 0 || len(out.Changes)+out.ChangesMore != len(all) {
		t.Errorf("a rule %d moves share: %d bytes, %d listed, %d more", len(moves), n, len(out.Changes), out.ChangesMore)
	}
	for _, ch := range out.Changes {
		if len(ch.Moves) != len(moves) {
			t.Errorf("a change lists %d of its %d moves", len(ch.Moves), len(moves))
		}
	}
}

// pageScripts are the golden tests' four texts (R14): Latin, a three-byte
// script, quote-heavy text with a control character, and a six-byte
// escape throughout.
var pageScripts = []struct{ name, fill string }{{"latin", "x"}, {"three-byte", "漢"}, {"quote-heavy", "\"\\<&\x01"}, {"six-byte", "\x01"}}

// TestValidatePageWhole (R176): config.validate's whole answer is at most
// 64 KB, measured at 50 states at the limits in the four texts, with
// full=true: three violations a state, the first of each always listed;
// every change the editor's limits allow (7 a state, 8 a move); an effect
// for each state with every count at its largest and 20 ticket keys; and
// four warnings a state, each detail 160 characters. The parts come in
// R176's order, each cut counted. A small answer is never cut.
func TestValidatePageWhole(t *testing.T) {
	for _, sc := range pageScripts {
		t.Run(sc.name, func(t *testing.T) {
			fill := func(n int) string { return runes(sc.fill, n) }
			var (
				violations, warnings []problem.Violation
				changes              []workflow.Change
				effects              []api.StateEffect
			)
			states := make([]string, workflow.MaxStates)
			for i := range states {
				states[i] = fmt.Sprintf("s%02d-%s", i, strings.Repeat("k", workflow.MaxName-4))
			}
			for i, s := range states {
				for j := 0; j < 3; j++ {
					violations = append(violations, problem.Violation{Code: workflow.ProblemStateInUse, Field: "workflow.states." + s, Detail: fill(160)})
				}
				for j := 0; j < 4; j++ {
					warnings = append(warnings, problem.Violation{Code: "wip_exceeded", Field: "workflow.states." + s, Detail: fill(160)})
				}
				for _, m := range []string{"label", "description", "category", "awaits_human", "required_fields", "order", "wip"} {
					changes = append(changes, workflow.Change{Path: "states." + s + "." + m, Before: fill(workflow.MaxStateDescription),
						After: fill(workflow.MaxStateDescription)})
				}
				keys := make([]string, effectTicketKeys)
				for k := range keys {
					keys[k] = fmt.Sprintf("PA-%d", 1000000+k)
				}
				effects = append(effects, api.StateEffect{State: s, Remapped: workflow.MaxRemapPerCommand, RemapTo: states[(i+1)%len(states)],
					WaitsAdded: workflow.MaxRemapPerCommand, WaitsCancelled: workflow.MaxRemapPerCommand, OverWIP: true,
					FieldsMissing: workflow.MaxRemapPerCommand, Tickets: keys})
			}
			for i := 0; i < workflow.MaxMoves; i++ {
				move := "moves." + states[i%len(states)] + "->" + states[(i+1+i/len(states))%len(states)]
				for _, m := range []string{"", ".label", ".guards.allowed_roles", ".guards.human_only", ".guards.review_by_other",
					".guards.required_fields", ".guards.no_open", ".guards.requires_handoff"} {
					changes = append(changes, workflow.Change{Path: move + m, Before: fill(80), After: fill(80)})
				}
			}
			out := emptyAnswer()
			out.Problems = len(violations)
			pageAnswer(out, violations, changes, effects, warnings, true)
			n := core.EncodedLen(out)
			t.Logf("%s: %d bytes; violations %d of %d; changes %d (+%d); effects %d (+%d); warnings %d (+%d)", sc.name, n,
				len(out.Violations), len(violations), len(out.Changes), out.ChangesMore, len(out.Effects), out.EffectsMore,
				len(out.Warnings), out.WarningsMore)
			if n > validatePage {
				t.Errorf("the answer is %d bytes; the page is %d", n, validatePage)
			}
			listed := map[string]bool{}
			for _, v := range out.Violations {
				listed[v.Field] = true
			}
			for _, s := range states {
				if !listed["workflow.states."+s] {
					t.Errorf("no violation of %s is listed", s)
				}
			}
			if len(out.Changes)+out.ChangesMore != len(changes) || len(out.Effects)+out.EffectsMore != len(effects) ||
				len(out.Warnings)+out.WarningsMore != len(warnings) || out.Problems != len(violations) {
				t.Errorf("the counts do not add up: %+v", map[string]int{"changes": len(out.Changes), "changes_more": out.ChangesMore,
					"effects": len(out.Effects), "effects_more": out.EffectsMore, "warnings": len(out.Warnings), "warnings_more": out.WarningsMore})
			}

			small := emptyAnswer()
			pageAnswer(small, violations[:3], changes[:7], effects[:1], warnings[:4], false)
			if len(small.Violations) != 3 || len(small.Changes) != 7 || len(small.Effects) != 1 || len(small.Warnings) != 4 ||
				small.ChangesMore+small.EffectsMore+small.WarningsMore != 0 {
				t.Errorf("a small answer was cut: %d violations, %d changes, %d effects, %d warnings", len(small.Violations),
					len(small.Changes), len(small.Effects), len(small.Warnings))
			}
		})
	}
}

// runes is n characters of script, repeated.
func runes(script string, n int) string {
	return string([]rune(strings.Repeat(script, n))[:n])
}

// emptyAnswer is config.validate's answer before its page is filled.
func emptyAnswer() *api.ConfigValidateOut {
	return &api.ConfigValidateOut{Workspace: "PA", ConfigVersion: 1, Violations: []problem.Violation{}, Changes: []workflow.Change{},
		Warnings: []problem.Violation{}}
}
