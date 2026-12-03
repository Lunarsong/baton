package needs

import "baton/internal/guard"

// The readability step's Dashboard guards (R464, R465, R469, R472).
// guardcases.txt names each one's test.
var (
	guardRowArc = guard.Declare("needs_row_arc",
		"the Dashboard's rows name no arc, and the read lists no arcs")
	guardRowTypeState = guard.Declare("needs_row_type_state",
		"a row whose subject is a ticket carries no ticket_type, and a reply's or a mention's row no state")
	guardStart = guard.Declare("needs_start",
		"needs.get names no start row")
	guardStartOrder = guard.Declare("needs_start_order",
		"Start here takes the first action row, not the most overdue, then the most urgent, then one that holds up work")
	guardStartAllRows = guard.Declare("needs_start_all_rows",
		"Start here is picked from each section's first page only, so a row past it is never the start")
)
