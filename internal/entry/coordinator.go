package entry

import (
	"context"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

// guardCoordQuestions is the questions power's gate (design section 5): a
// coordinator marks a question asked of any_human answered only while it
// is on.
var guardCoordQuestions = guard.Declare("coord_questions",
	"a coordinator marks a question asked of any_human answered while the workspace's questions power is off")

// CoordinatorOwed is Answer's part of coordinator a's needs.get (design
// section 5): the open questions asked of any_human in the workspaces ws
// where it answers them for people, while the questions power is on
// (askedOf) and its credential holds the scope that marks one answered,
// never one it asked. A workspace naming no coordinator adds
// none.
func CoordinatorOwed(ctx context.Context, q store.Queryer, a *core.Actor, ws []int64) ([]api.OwedRow, error) {
	var out []api.OwedRow
	if a == nil || a.Kind != core.KindAgent {
		return out, nil
	}
	for _, w := range ws {
		cfg, err := loadConfig(ctx, q, w)
		if err != nil {
			return nil, err
		}
		if !answersForPeople(a, w, cfg) {
			continue
		}
		list, err := openQuestions(ctx, q, w, nil)
		if err != nil {
			return nil, err
		}
		for _, x := range list {
			if !forPeople(x, a) {
				continue
			}
			r, err := questionRow(ctx, q, w, x)
			if err != nil {
				return nil, err
			}
			out = append(out, r)
		}
	}
	return out, nil
}

// AnswersForPeople says actor a answers workspace ws's questions to
// any_human for people, under the config in force: those CoordinatorOwed
// lists for it. The feed wakes a on such a question by it.
func AnswersForPeople(ctx context.Context, q store.Queryer, a *core.Actor, ws int64) (bool, error) {
	if a == nil || a.Kind != core.KindAgent {
		return false, nil
	}
	cfg, err := loadConfig(ctx, q, ws)
	if err != nil {
		return false, err
	}
	return answersForPeople(a, ws, cfg), nil
}

// answersForPeople says agent a answers workspace ws's questions to
// any_human for people: a coordinator there under cfg while the questions
// power is on, or an agent holding Admin, whose credential holds the scope
// that marks one answered.
func answersForPeople(a *core.Actor, ws int64, cfg *workflow.Config) bool {
	return core.MayActFor(a, ws, cfg, workflow.PowerQuestions) && core.Reaches(a, ws, api.ScopeOf("entry.set_state")) && !guardCoordQuestions.Off()
}

// forPeople says x is one such question for a: to any_human, by another.
func forPeople(x openQuestion, a *core.Actor) bool {
	return x.addressee == core.AudienceAnyHuman && x.author != a.ID
}
