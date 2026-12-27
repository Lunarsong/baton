package search

import "baton/internal/guard"

// The package's guards; guardcases.txt names each one's test.
var (
	guardSearchFold = guard.Declare("search_fold",
		"a text's folded copy keeps its accents and width, so a word typed without them is not found")
	guardSearchCopy = guard.Declare("search_copy",
		"a command that writes a text leaves the folded copy as it was")
	guardSearchRedact = guard.Declare("search_redact",
		"a redaction leaves the folded copy of the text it redacted")
	guardSearchCheck = guard.Declare("search_check",
		"the check passes a folded copy that differs from its text")
)
