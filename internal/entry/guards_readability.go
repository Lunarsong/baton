package entry

import "baton/internal/guard"

// BAT-212's duplicate: a question under the person's Answer, on a ticket
// they filed, is no reply in their FYI as well. guardcases.txt names its
// test.
var guardReplySkipsAsked = guard.Declare("reply_skips_asked",
	"a question under the person's Answer, on a ticket they filed, is listed in FYI as a reply as well")
