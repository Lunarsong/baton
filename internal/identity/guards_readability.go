package identity

import "baton/internal/guard"

// The Dashboard's grouping (R464, R469), set by me.update as the palette is.
// guardcases.txt names its test.
var guardMeUpdateNeedsGroup = guard.Declare("me_update_needs_group",
	"me.update accepts a needs_group and drops it: the person keeps their grouping, and person.updated does not name it")

// Which steps a project's page folds for a person (BAT-D113), set by
// me.update as the grouping is. guardcases.txt names its test.
var guardMeUpdateFoldSteps = guard.Declare("me_update_fold_steps",
	"me.update accepts a fold_steps and drops it: the person keeps their choice, and person.updated does not name it")
