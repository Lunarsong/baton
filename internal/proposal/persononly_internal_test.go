package proposal

import (
	"testing"

	"baton/internal/problem"
	"baton/internal/workflow"
)

// TestPersonOnlyLowering (rulings R418, R444): a lowering alone is
// proposable, but not turning similar.agents_may_merge on, which stays a
// person's edit; its refusal names the setting.
func TestPersonOnlyLowering(t *testing.T) {
	changes := []workflow.FloorChange{{Path: "answers_need_web", Detail: "a human's answer would no longer need a web session"}}
	if p := personOnlyRefusal("PA", changes); p != nil {
		t.Fatalf("answers_need_web refused: %+v", p)
	}
	changes = append(changes, workflow.FloorChange{Path: "similar.agents_may_merge", Detail: "agents could merge a ticket into one it duplicates"})
	p := personOnlyRefusal("PA", changes)
	if p == nil || p.Code != problem.CodeNotProposable || p.Field != "body.config.similar.agents_may_merge" {
		t.Fatalf("agents_may_merge: %+v", p)
	}
}
