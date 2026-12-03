package cli

import "baton/internal/guard"

// The find step's guard in the CLI (find-step plan, appendix B; sub-lane
// 4b). guardcases.txt names its test. similar_rebuild is the similar
// package's, where the rebuild is.
var guardErrorFileLocal = guard.Declare("error_file_local",
	"--error-file sends the raw trace, not the fingerprint computed on the client")
