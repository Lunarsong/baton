package similar

import "baton/internal/guard"

// The similar package's guards (find-step plan, appendix B): the ranker
// and its operations (sub-lane 1b), the profile's mark and redaction
// (1c), and related_open (2b). guardcases.txt names each guard's test;
// similar_rebuild's test is the command line's (internal/cli).
var (
	guardSimilarRebuild = guard.Declare("similar_rebuild",
		"baton similar rebuild rewrites only the tickets with no profile, so a stale profile or signal row is never rewritten")
	guardSimilarScope = guard.Declare("similar_scope",
		"ticket.similar ranks tickets of another workspace")
	guardSimilarNotLogged = guard.Declare("similar_not_logged",
		"ticket.similar's body is stored or logged")
	guardSimilarParity = guard.Declare("similar_parity",
		"the ranking depends on the engine's order, so the engines disagree")
	guardFpNormalise = guard.Declare("fp_normalise",
		"fingerprints keep line numbers, addresses, ids or absolute paths")
	guardTermsSplit = guard.Declare("terms_split",
		"terms are not NFKC-normalised, case-folded or split at identifiers")
	guardIndexCatchup = guard.Declare("index_catchup",
		"the in-memory postings do not apply the profiles written above their mark before a ranking")
	guardIndexCap = guard.Declare("index_cap",
		"a workspace over the postings' cap is held in memory, not scanned")
	guardStatsReproduced = guard.Declare("stats_reproduced",
		"similar.stats counts something other than the events and the refusals' rows")
	guardSimilarFit = guard.Declare("similar_fit",
		"the find step's replies are sent whole, whatever their size")
	guardProfileSeq = guard.Declare("profile_seq",
		"a write of a ticket's signal rows leaves its profile's updated_seq, so the re-score misses it")
	guardSimilarRedact = guard.Declare("similar_redact",
		"a redaction leaves the profile and signal rows its text sourced, so ticket.similar still matches it")
	guardRelatedPushStructural = guard.Declare("related_push_structural",
		"related_open lists a ticket with no structural match")
	guardRelatedDismissed = guard.Declare("related_dismissed",
		"related_open lists a dismissed pair")
	guardRelatedCap = guard.Declare("related_cap",
		"related_open scores more than the 200 tickets with the highest structural score")
)
