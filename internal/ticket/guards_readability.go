package ticket

import "baton/internal/guard"

// The readability step's arc briefs (R465, R472). guardcases.txt names
// each one's test.
var (
	guardArcBriefsSteps = guard.Declare("arc_briefs_steps",
		"an arc brief counts its dropped steps among its steps")
	guardArcBriefsParent = guard.Declare("arc_briefs_parent",
		"the arcs list leaves out an effort's parent")
	guardBoardArcs = guard.Declare("board_arcs",
		"board.get lists no arcs for its cards' arc keys")
)
