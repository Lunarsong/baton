package workflow

import "baton/internal/guard"

// guardFloorMergeSwitch is the floor on similar.agents_may_merge
// (find-step plan, section 3; sub-lane 2a): turning it on lowers the
// floor, so FloorChanges lists it and no proposal may make it.
// guardcases.txt names its test.
var guardFloorMergeSwitch = guard.Declare("floor_merge_switch",
	"turning similar.agents_may_merge on is not a floor change, so a proposal may make it")
