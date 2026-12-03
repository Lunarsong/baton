package api

// SignalFromMerge is the source of the signal rows a merge carries onto
// the ticket it goes into: the duplicate's rows, each with the duplicate's
// id as its source id, which the unmerge removes (find-step plan, section
// 5; R428). The index treats them as any other source's.
const SignalFromMerge = "merge"
