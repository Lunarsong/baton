package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// config.validate's page (slice 2d plan, section 5; R174's CM2D-G5;
// R176): the whole answer at most 64 KB even with full=true, the first 40
// changes without it, and at most 20 ticket keys a state. A change over 200
// characters says only what differs, whole while the 16 KB the page keeps
// for long changes last; past them its before and after are cut with "…"
// and it is marked cut (BAT-298).
const (
	validatePage     = 64 << 10
	longChanges      = 16 << 10
	changesListed    = 40
	changeChars      = 200
	effectTicketKeys = 20
)

// validateConfig is config.validate: config.change's checks on a proposed
// config, on its code path, without storing it, answering every problem at
// once, with the editor's preview: the changes keyed by state and move,
// what each state's tickets undergo, and the warnings (ruling 10). A dry
// run: it takes no lock and records no event.
func validateConfig(ctx context.Context, c *core.ReadCmd, in *api.ConfigValidateIn) (*api.ConfigValidateOut, error) {
	out := &api.ConfigValidateOut{Workspace: c.WSKey, Violations: []problem.Violation{}, Changes: []workflow.Change{},
		Warnings: []problem.Violation{}}
	var (
		violations, warnings []problem.Violation
		changes              []workflow.Change
		effects              []api.StateEffect
	)
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		w, err := loadWorkspace(ctx, q, c.WS)
		if err != nil {
			return err
		}
		out.ConfigVersion = w.ConfigVersion
		tickets, err := ticketsByState(ctx, q, c.WS, w.Config.ArcType(), w.Config.DesignType())
		if err != nil {
			return err
		}
		cfg, m := workflow.Normalise(in.Body.Config), in.Body.StateMap
		checked := m
		if guardValidateSamePath.Off() {
			checked = nil
		}
		gv, err := grantViewOf(ctx, q, c.Actor, c.WS, c.Now)
		if err != nil {
			return err
		}
		vs, err := checkConfig(ctx, q, c.WS, w.Config, cfg, checked, tickets, gv)
		if err != nil {
			return err
		}
		violations = vs
		if len(vs) == 0 {
			if _, err := configJSON(cfg); err != nil {
				violations = append(violations, problem.Violation{Code: problem.CodeValidationFailed, Field: "config",
					Detail: "The config cannot be stored: " + err.Error()})
			}
		}
		after := workflow.After(cfg, m, tickets)
		// What the change lowers comes first, so a page cut short keeps it
		// (ruling R398).
		if !guardFloorWarning.Off() {
			warnings = workflow.FloorWarnings(w.Config, cfg)
		}
		warnings = append(append(warnings, workflow.Warnings(cfg, after)...), workflow.RequiredFieldsAdded(w.Config, cfg, after)...)
		warnings = append(append(warnings, workflow.CoordinatorMovesAdded(w.Config, cfg)...), workflow.ExitWarnings(cfg)...)
		if effects, err = stateEffects(ctx, q, c.WS, c.WSKey, w.Config, cfg, m, tickets); err != nil {
			return err
		}
		changes = workflow.Diff(workflow.Normalise(w.Config), cfg)
		return nil
	})
	if err != nil {
		return nil, err
	}
	out.Problems, out.Valid = len(violations), len(violations) == 0
	pageAnswer(out, violations, changes, effects, warnings, in.Full)
	return out, nil
}

// pageAnswer fills config.validate's 64 KB page in R176's order: the
// violations, never cut below the first that names each state; then the
// changes, a long one narrowed or cut (fitChange), the first 40 unless
// full; then the effects; then the warnings. Each part stops at the first row that does
// not fit, and its cut is counted (changes_more, effects_more,
// warnings_more); problems counts every violation.
func pageAnswer(out *api.ConfigValidateOut, violations []problem.Violation, changes []workflow.Change, effects []api.StateEffect,
	warnings []problem.Violation, full bool) {
	used := core.EncodedLen(out) + len(`,"changes_more":999999,"effects":[],"effects_more":999999,"warnings_more":999999`)
	fits := func(v any) bool {
		n := core.EncodedLen(v) + 1
		if used+n > validatePage {
			return false
		}
		used += n
		return true
	}
	floor, named := make([]bool, len(violations)), map[string]bool{}
	for i, v := range violations {
		if s := violationState(v.Field); s != "" && !named[s] {
			floor[i], named[s] = true, true
			used += core.EncodedLen(v) + 1
		}
	}
	room := true
	for i, v := range violations {
		if floor[i] || room && fits(v) {
			out.Violations = append(out.Violations, v)
			continue
		}
		room = false
	}
	long := longChanges
	for i, ch := range changes {
		if !full && i >= changesListed {
			break
		}
		if ch = fitChange(ch, &long); !fits(ch) {
			break
		}
		out.Changes = append(out.Changes, ch)
	}
	out.ChangesMore = len(changes) - len(out.Changes)
	for _, e := range effects {
		if !fits(e) {
			break
		}
		out.Effects = append(out.Effects, e)
	}
	out.EffectsMore = len(effects) - len(out.Effects)
	for _, v := range warnings {
		if !fits(v) {
			break
		}
		out.Warnings = append(out.Warnings, v)
	}
	out.WarningsMore = len(warnings) - len(out.Warnings)
}

// violationState is the state a violation's field names, by key in a
// state map's entry, a state or a column, or by index in Validate's own
// fields (R176's B3-G2); "" for none.
func violationState(field string) string {
	for _, prefix := range []string{"state_map.", "workflow.states.", "columns."} {
		if rest, ok := strings.CutPrefix(field, prefix); ok {
			name, _, _ := strings.Cut(rest, ".")
			return name
		}
	}
	if rest, ok := strings.CutPrefix(field, "workflow.states["); ok {
		if i := strings.IndexByte(rest, ']'); i >= 0 {
			return "[" + rest[:i] + "]"
		}
	}
	return ""
}

// fitChange is a change as the page lists it: whole within changeChars
// characters, its moves apart; over them, only what differs, whole while
// long, the page's room for long changes, lasts; and then cut, and marked
// so.
func fitChange(ch workflow.Change, long *int) workflow.Change {
	n := utf8.RuneCountInString(ch.Path) + utf8.RuneCountInString(ch.Before) + utf8.RuneCountInString(ch.After)
	for _, s := range ch.With {
		n += utf8.RuneCountInString(s.Name) + utf8.RuneCountInString(s.Value)
	}
	if n <= changeChars {
		return ch
	}
	narrow := ch.Narrowed()
	if n = core.EncodedLen(narrow); n <= *long {
		*long -= n
		return narrow
	}
	return ch.Shortened(max(changeChars-utf8.RuneCountInString(ch.Path), changeChars/2) / 2)
}

// stateEffects is what the change does to each state's tickets: those a
// state map moves and where, the approval waits a remap or an
// awaits_human edit adds or cancels, a column pushed past its WIP limit,
// and the tickets that will show ticket fields missing, each with at most
// 20 of its tickets' keys. A summary field the state requires shows on
// the ticket's own view.
func stateEffects(ctx context.Context, q store.Queryer, ws int64, wsKey string, old, cfg workflow.Config, m workflow.StateMap,
	tickets map[string]int) ([]api.StateEffect, error) {
	byState := map[string]*api.StateEffect{}
	var order []string
	get := func(state string) *api.StateEffect {
		if e := byState[state]; e != nil {
			return e
		}
		e := &api.StateEffect{State: state}
		byState[state], order = e, append(order, state)
		return e
	}
	sources := map[string][]string{}
	for _, s := range cfg.Workflow.States {
		if tickets[s.Name] > 0 {
			sources[s.Name] = append(sources[s.Name], s.Name)
		}
	}
	for _, r := range remapsOf(old, cfg, m, tickets) {
		src, _ := old.StateByName(r[0])
		dst, ok := cfg.StateByName(r[1])
		if !ok {
			continue
		}
		n := tickets[r[0]]
		e := get(r[0])
		e.Remapped, e.RemapTo = n, r[1]
		if src.AwaitsHuman {
			e.WaitsCancelled += n
		}
		if dst.AwaitsHuman {
			get(r[1]).WaitsAdded += n
		}
		sources[r[1]] = append(sources[r[1]], r[0])
	}
	for _, s := range toggled(old, cfg, m, tickets) {
		e := get(s.Name)
		if s.AwaitsHuman {
			e.WaitsAdded += tickets[s.Name]
		} else {
			e.WaitsCancelled += tickets[s.Name]
		}
	}
	after := workflow.After(cfg, m, tickets)
	for _, s := range cfg.Workflow.States {
		limit := cfg.Columns[s.Name].WIP
		if limit > 0 && after[s.Name] > limit && (after[s.Name] != tickets[s.Name] || limit != old.Columns[s.Name].WIP) {
			get(s.Name).OverWIP = true
		}
		// A state's sets count as a move applies them (R208).
		sets, oldSets := s.RequiredOneOf, [][]string(nil)
		if guardPreviewOneOf.Off() {
			sets = nil
		}
		if (len(s.RequiredFields) == 0 && len(sets) == 0) || after[s.Name] == 0 {
			continue
		}
		o, kept := old.StateByName(s.Name)
		if sets != nil {
			oldSets = o.RequiredOneOf
		}
		if kept && after[s.Name] == tickets[s.Name] && fmt.Sprint(o.RequiredFields) == fmt.Sprint(s.RequiredFields) && fmt.Sprint(oldSets) == fmt.Sprint(sets) {
			continue
		}
		n, err := missingCount(ctx, q, ws, sources[s.Name], s.RequiredFields, sets)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			get(s.Name).FieldsMissing = n
		}
	}
	out := make([]api.StateEffect, 0, len(order))
	for _, state := range order {
		e := byState[state]
		keys, err := ticketKeys(ctx, q, ws, wsKey, sources[state], state)
		if err != nil {
			return nil, err
		}
		e.Tickets = keys
		out = append(out, *e)
	}
	return out, nil
}

// ticketKeys lists at most 20 keys of the tickets a state holds, or, for
// a removed state, of those it holds now.
func ticketKeys(ctx context.Context, q store.Queryer, ws int64, wsKey string, sources []string, state string) ([]string, error) {
	if len(sources) == 0 {
		sources = []string{state}
	}
	var out []string
	for _, s := range sources {
		rows, err := q.QueryContext(ctx, "SELECT number FROM ticket WHERE workspace_id = ? AND state = ? ORDER BY number LIMIT ?", ws, s, effectTicketKeys)
		if err != nil {
			return nil, err
		}
		for rows.Next() && len(out) < effectTicketKeys {
			var n int64
			if err := rows.Scan(&n); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, fmt.Sprintf("%s-%d", wsKey, n))
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

var guardPreviewOneOf = guard.Declare("preview_one_of",
	"config.change's preview counts no ticket missing a state's required_one_of sets, nor warns of the sets it changes")

// missingCount counts the tickets in the source states that lack a ticket
// field required lists, or fill none of sets.
func missingCount(ctx context.Context, q store.Queryer, ws int64, sources, required []string, sets [][]string) (int, error) {
	var names []string
	for _, r := range required {
		if !workflow.IsSummaryField(r) {
			names = append(names, r)
		}
	}
	if len(names) == 0 && len(sets) == 0 {
		return 0, nil
	}
	n := 0
	for _, s := range sources {
		rows, err := q.QueryContext(ctx, "SELECT fields FROM ticket WHERE workspace_id = ? AND state = ?", ws, s)
		if err != nil {
			return 0, err
		}
		for rows.Next() {
			var raw string
			if err := rows.Scan(&raw); err != nil {
				rows.Close()
				return 0, err
			}
			var fields map[string]any
			_ = json.Unmarshal([]byte(raw), &fields)
			filled := func(name string) bool { return workflow.Filled(fields[name]) }
			lacks := !workflow.OneOfMet(sets, filled)
			for _, name := range names {
				lacks = lacks || !filled(name)
			}
			if lacks {
				n++
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return 0, err
		}
	}
	return n, nil
}
