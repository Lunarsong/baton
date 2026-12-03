package assign

import (
	"strings"
	"testing"

	"baton/internal/api"
)

func keys(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "PA-" + string(rune('1'+i))
	}
	return out
}

// TestSureRule: the leading eligible agent is picked only with at least 2
// similar tickets, a weight of at least 1.0, and at least 1.5 times the
// next eligible agent's weight.
func TestSureRule(t *testing.T) {
	for _, c := range []struct {
		name    string
		ws      []worker
		to      string
		reason  string
		ticketN int
	}{
		{"one ticket is never enough", []worker{{handle: "impl-1", score: 95, keys: keys(1)}}, "", api.AssignNotSure, 1},
		{"two tickets at weight 1.0", []worker{{handle: "impl-1", score: 100, keys: keys(2)}}, "impl-1", api.AssignSimilar, 2},
		{"two tickets under weight 1.0", []worker{{handle: "impl-1", score: 99, keys: keys(2)}}, "", api.AssignNotSure, 2},
		{"a lead of exactly 1.5", []worker{{handle: "impl-1", score: 150, keys: keys(3)}, {handle: "impl-2", score: 100, keys: keys(2)}},
			"impl-1", api.AssignSimilar, 3},
		{"a lead under 1.5", []worker{{handle: "impl-1", score: 150, keys: keys(3)}, {handle: "impl-2", score: 101, keys: keys(2)}},
			"", api.AssignNotSure, 3},
		{"the runner-up left out", []worker{{handle: "impl-1", score: 150, keys: keys(3)},
			{handle: "rev-1", score: 140, keys: keys(3), out: api.AssignDetailRole}}, "impl-1", api.AssignSimilar, 3},
	} {
		v := decide(c.ws)
		if v.To != c.to || v.Reason != c.reason || v.Sure != (c.to != "") || v.N != c.ticketN {
			t.Errorf("%s: got %+v, want to %q reason %s n %d", c.name, v, c.to, c.reason, c.ticketN)
		}
		if c.to == "" && v.Best != c.ws[0].handle {
			t.Errorf("%s: best is %q, want %q", c.name, v.Best, c.ws[0].handle)
		}
	}
}

// TestDecideReasons: with no sure pick, the reason names the real cause.
func TestDecideReasons(t *testing.T) {
	strong := func(h, out string) worker { return worker{handle: h, score: 300, keys: keys(3), out: out} }
	weak := func(h string) worker { return worker{handle: h, score: 60, keys: keys(1)} }
	for _, c := range []struct {
		name                     string
		ws                       []worker
		to, reason, detail, best string
	}{
		{"nobody worked on them", nil, "", api.AssignNoHistory, "", ""},
		{"only a reviewer did", []worker{strong("rev-1", api.AssignDetailRole)}, "", api.AssignNoAgent, api.AssignDetailRole, "rev-1"},
		{"the leader is away", []worker{strong("impl-1", api.AssignDetailAway)}, "", api.AssignNoAgent, api.AssignDetailAway, "impl-1"},
		{"the leader is disabled", []worker{strong("impl-1", api.AssignDetailDisabled)}, "", api.AssignNoAgent, api.AssignDetailDisabled, "impl-1"},
		{"the leader has 5 open tickets", []worker{strong("impl-1", api.AssignDetailOpen)}, "", api.AssignBusy, api.AssignDetailOpen, "impl-1"},
		{"the leader is at its claim limit, the next unsure", []worker{strong("impl-1", api.AssignDetailClaims), weak("impl-2")},
			"", api.AssignBusy, api.AssignDetailClaims, "impl-1"},
		{"the leader is busy, the next sure", []worker{strong("impl-1", api.AssignDetailOpen), strong("impl-2", "")},
			"impl-2", api.AssignSimilar, "", ""},
		{"a reviewer leads, an implementer is unsure", []worker{strong("rev-1", api.AssignDetailRole), weak("impl-2")},
			"", api.AssignNotSure, "", "impl-2"},
	} {
		v := decide(c.ws)
		if v.To != c.to || v.Reason != c.reason || v.Detail != c.detail || v.Best != c.best {
			t.Errorf("%s: got %+v, want to %q reason %s detail %q best %q", c.name, v, c.to, c.reason, c.detail, c.best)
		}
	}
}

// TestAssignFits: a pick is cut to its budget by dropping its least
// similar tickets; the longest pick today's handles and keys allow fits
// assignee.suggest's reply and a ticket's auto_assigned whole.
func TestAssignFits(t *testing.T) {
	long := []string{"ABCDEFGHIJ-999999999999999991", "ABCDEFGHIJ-999999999999999992", "ABCDEFGHIJ-999999999999999993"}
	v := api.AssignedView{To: strings.Repeat("a", 40), Sure: true, Reason: api.AssignSimilar, Tickets: append([]string(nil), long...), N: 20}
	one := v
	one.Tickets = long[:1]
	budget := jsonLen(one)
	fit(&v, &v.Tickets, budget)
	if n := jsonLen(v); n > budget || len(v.Tickets) != 1 {
		t.Errorf("cut to %d bytes: %d bytes, tickets %v; want the most similar alone", budget, n, v.Tickets)
	}
	worst := api.AssigneeSuggestOut{AssignedView: api.AssignedView{Best: strings.Repeat("b", 40), Reason: api.AssignNoAgent,
		Detail: api.AssignDetailDisabled, Tickets: long, N: 20}, AsOfSeq: 1<<63 - 1}
	if n := jsonLen(worst); n > api.AssignSuggestMax {
		t.Errorf("the longest reply is %d bytes, over %d", n, api.AssignSuggestMax)
	}
	// files_in at its widest: state and not_ready names of 40 characters,
	// each four bytes or escaped, and why at 160 bytes as sent. Its why,
	// then its not_ready, are cut; its state stays whole.
	for _, c := range []string{"\U0001D11E", "<", "\x01"} {
		name := strings.Repeat(c, 40)
		r := worst
		r.Tickets = append([]string(nil), long...)
		r.FilesIn = &api.AutoFiling{State: name, NotReady: name, Why: strings.Repeat(c, api.AutoFilingWhyMax/len(c))}
		fitSuggest(&r, api.AssignSuggestMax)
		if n := jsonLen(r); n > api.AssignSuggestMax || r.FilesIn.State != name {
			t.Errorf("files_in of %q: %d bytes, state %q; want at most %d, the state whole", c, n, r.FilesIn.State, api.AssignSuggestMax)
		}
	}
	auto := api.AssignedView{To: strings.Repeat("a", 40), Sure: true, Reason: api.AssignSimilar, Tickets: long, N: 20}
	if n := jsonLen(auto); n > api.AutoAssignedMax {
		t.Errorf("the longest auto_assigned is %d bytes, over %d", n, api.AutoAssignedMax)
	}
}
