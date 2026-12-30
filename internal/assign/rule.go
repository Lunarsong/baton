package assign

import (
	"encoding/json"
	"sort"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/ticket"
)

// The rule's numbers (build plan 3.2), fixed before the corpus replay
// measured them: the board is sure of the leading eligible agent when it
// worked on at least minTickets similar tickets, their scores sum to at
// least minScore (a weight of 1.0), and that sum is at least leadNum /
// leadDen of the next eligible agent's (1.5 times).
const (
	minTickets = 2
	minScore   = 100
	leadNum    = 3
	leadDen    = 2
)

// The eligibility numbers: an agent is away with no session started in
// recentMs, and busy with openCap open tickets assigned to it.
const (
	recentMs = ticket.RecentSessionMs
	openCap  = 5
)

// worker is one agent's evidence: the similar tickets it worked on, each
// counted once whatever its claims, worth its score. out is why it may not
// be picked, an api.AssignDetail* code, or "" when it is eligible.
type worker struct {
	handle string
	score  int      // the sum of its tickets' scores, 100 times the weight
	keys   []string // its tickets, most similar first
	out    string
}

// rank orders workers by weight, then by how many tickets, then by
// handle, so both engines lead with the same agent.
func rank(ws []worker) {
	sort.SliceStable(ws, func(i, j int) bool {
		a, b := ws[i], ws[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if len(a.keys) != len(b.keys) {
			return len(a.keys) > len(b.keys)
		}
		return a.handle < b.handle
	})
}

// sure is the rule: lead worked on at least 2 similar tickets, with a
// weight of at least 1.0 and of at least 1.5 times next's (0 with none).
func sure(lead worker, next int) bool {
	if guardAssignSure.Off() {
		return true
	}
	return len(lead.keys) >= minTickets && lead.score >= minScore && leadDen*lead.score >= leadNum*next
}

// busyOnly says out is a load cause: the agent would be eligible but for
// its claims or its open tickets.
func busyOnly(out string) bool {
	return out == api.AssignDetailClaims || out == api.AssignDetailOpen
}

// decide is the pick from ranked workers (rank's order). Only eligible
// workers are judged by the rule, so a busy leader's work can go to the
// next agent when it is sure. With no sure pick it says why, truthfully:
// no_history when no agent worked on a similar ticket; not_sure, naming the
// eligible leader, when one worked on them; otherwise the overall leader's
// cause: busy when its load alone keeps it out, no_agent with its detail
// when anything else does. A busy overall leader is named even when an
// eligible agent trails it unsure, since its load is why the board is not
// sure.
func decide(ws []worker) api.AssignedView {
	if len(ws) == 0 {
		return api.AssignedView{Reason: api.AssignNoHistory}
	}
	var elig []worker
	for _, w := range ws {
		if w.out == "" || guardAssignEligible.Off() {
			elig = append(elig, w)
		}
	}
	if len(elig) > 0 {
		next := 0
		if len(elig) > 1 {
			next = elig[1].score
		}
		if sure(elig[0], next) {
			return view(elig[0], true, api.AssignSimilar, "")
		}
	}
	lead := ws[0]
	switch {
	case lead.out != "" && busyOnly(lead.out) && !guardAssignEligible.Off():
		return view(lead, false, api.AssignBusy, lead.out)
	case len(elig) > 0:
		return view(elig[0], false, api.AssignNotSure, "")
	default:
		return view(lead, false, api.AssignNoAgent, lead.out)
	}
}

// view is a worker as a pick (sure) or as the best with no pick.
func view(w worker, isSure bool, reason, detail string) api.AssignedView {
	v := api.AssignedView{Sure: isSure, Reason: reason, Detail: detail, N: len(w.keys), Tickets: w.keys[:min(3, len(w.keys))]}
	if isSure {
		v.To = w.handle
	} else {
		v.Best = w.handle
	}
	return v
}

// fit holds v within max bytes as JSON: it drops tickets from the least
// similar first. The handles and keys are bounded, so a reply over budget
// means a longer key or handle than today's patterns allow.
func fit[T any](v *T, tickets *[]string, max int) {
	if guardAssignFit.Off() {
		return
	}
	for len(*tickets) > 0 && jsonLen(v) > max {
		*tickets = (*tickets)[:len(*tickets)-1]
	}
	if len(*tickets) == 0 {
		*tickets = nil
	}
}

// fitSuggest holds assignee.suggest's reply within max bytes as JSON: fit
// drops its tickets first; then files_in's why, and then its not_ready,
// are cut, ending in "…", or left out. Its state is never cut: a client
// compares it with a state's name, and the longest name fits whole.
func fitSuggest(out *api.AssigneeSuggestOut, max int) {
	fit(out, &out.Tickets, max)
	f := out.FilesIn
	if f == nil || guardAssignFit.Off() {
		return
	}
	for _, s := range []*string{&f.Why, &f.NotReady} {
		if over := jsonLen(out) - max; over > 0 && *s != "" {
			*s = cutBy(*s, over)
		}
	}
}

// cutBy is s cut by at least over bytes as JSON sends it, ending in "…",
// or "" when less than the ellipsis would be left.
func cutBy(s string, over int) string {
	n := jsonLen(s) - 2 - over
	if n < len(core.Ellipsis) {
		return ""
	}
	return core.CutSent(s, n)
}

func jsonLen(v any) int {
	b, _ := json.Marshal(v)
	return len(b)
}
