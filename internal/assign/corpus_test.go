package assign_test

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/assign"
	"baton/internal/store"
	"baton/internal/testenv"
)

// The replay's targets (build plan 3.2), fixed in the lane's results
// before the rule was coded. A miss is reported as missed (R90): the rule's
// numbers and the worker labels stay as they are. Precision when sure, the
// reviewer rule, cold start and the engines' agreement fail the test; the
// sure share and the honest runs (the title only, the path-less tickets)
// are reported without failing (R479).
const (
	precisionTarget = 0.90 // of sure picks, over tickets 31 to 300
	precisionFrom   = 30   // index of ticket 31
	shareTarget     = 0.50 // sure picks, over tickets 101 to 300, New ticket's input
	shareFrom       = 100  // index of ticket 101
	reviewer        = "rev-1"
)

// The caveat the plan states: the truth is the owner of a ticket's area,
// and an area is its paths' top directory, which the ranker's path signal
// also reads, so the replay is partly circular. The honest numbers are the
// title-only run (a question's input, no signals) and the tickets with no
// paths, reported apart, as are the tickets with two areas. The history
// stays in backlog, where nobody's open-ticket count reads it: the cap is
// TestSuggestEligible's.

// replayTicket is a corpus ticket as the replay files it.
type replayTicket struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	Type  string   `json:"type"`
	Goal  string   `json:"goal"`
	Notes string   `json:"notes"`
	Error string   `json:"error"`
	Paths []string `json:"paths"`
	Tests []string `json:"tests"`
}

func (r replayTicket) filing() filing {
	return filing{Title: r.Title, Type: r.Type, Goal: r.Goal, Notes: r.Notes, Error: r.Error, Paths: r.Paths, Tests: r.Tests}
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// run is one input's answers, ticket by ticket in filing order.
type run struct {
	name  string
	views []api.AssignedView
}

// tally is a run's figures over a set of tickets.
type tally struct{ sure, right, n int }

func (t tally) String() string {
	return fmt.Sprintf("sure %d of %d (%.3f), right %d of %d (precision %.3f)", t.sure, t.n, ratio(t.sure, t.n), t.right, t.sure, ratio(t.right, t.sure))
}

func ratio(n, d int) float64 {
	if d == 0 {
		return 0
	}
	return float64(n) / float64(d)
}

// TestCorpusReplay (build plan 3.2): the find corpus's 300 tickets filed
// in order with their workers (testdata/workers.json), each suggested just
// before it is filed, so its history is the tickets before it. Two inputs:
// New ticket's (title, goal, notes and signals) and a question's (the
// title alone). Only implementers may start work; rev-1, a reviewer, hands
// off on 30% of tickets and must never be picked.
func TestCorpusReplay(t *testing.T) {
	var corpus struct {
		Tickets []replayTicket `json:"tickets"`
	}
	readJSON(t, "../similar/testdata/corpus.json", &corpus)
	var labels assign.Workers
	readJSON(t, "testdata/workers.json", &labels)
	if len(labels.Tickets) != len(corpus.Tickets) {
		t.Fatalf("workers.json has %d tickets, the corpus %d", len(labels.Tickets), len(corpus.Tickets))
	}
	answers := map[store.Engine]string{}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		for _, a := range labels.Agents {
			w.agent(a.Handle, a.Role)
		}
		w.startersOnly("implementer")
		full, title := run{name: "New ticket's input"}, run{name: "the title only"}
		for i, tk := range corpus.Tickets {
			lb := labels.Tickets[i]
			if lb.ID != tk.ID {
				t.Fatalf("workers.json's ticket %d is %s, the corpus's %s", i, lb.ID, tk.ID)
			}
			f := tk.filing()
			full.views = append(full.views, w.suggest(w.lead, f.suggestion()).AssignedView)
			title.views = append(title.views, w.suggest(w.lead, body{"text": tk.Title, "type": tk.Type}).AssignedView)
			key := w.file(f)
			for _, h := range lb.Claims {
				w.claimed(h, key)
			}
			for _, h := range lb.Abandoned {
				w.claimed(h, key)
			}
			for _, h := range lb.Handoffs {
				w.handedOff(h, key)
			}
		}
		var all []string
		for _, r := range []run{full, title} {
			report(t, r, corpus.Tickets, labels, r.name == full.name)
			for i, v := range r.views {
				b, _ := json.Marshal(v)
				all = append(all, r.name+" "+corpus.Tickets[i].ID+" "+string(b))
			}
		}
		answers[engine] = strings.Join(all, "\n")
	})
	l, p := answers[store.SQLite], answers[store.Postgres]
	switch {
	case l == "" || p == "":
		t.Logf("the engines' answers were not compared: only %d engine ran", len(answers))
	case l != p:
		ll, pl := strings.Split(l, "\n"), strings.Split(p, "\n")
		for i := range min(len(ll), len(pl)) {
			if ll[i] != pl[i] {
				t.Fatalf("missed: the engines answer differently; first:\nsqlite   %s\npostgres %s", ll[i], pl[i])
			}
		}
	}
}

// report logs a run's figures. It fails on a wrong reviewer pick, a sure
// pick at cold start, and, for New ticket's input, precision under its
// target; the sure share and the title-only run are reported (R479).
func report(t *testing.T, r run, tickets []replayTicket, labels assign.Workers, newTicket bool) {
	t.Helper()
	var after30, after100, cross, pathless tally
	reasons, picks := map[string]int{}, map[string]int{}
	earlier := map[string]int{}
	for i, v := range r.views {
		lb := labels.Tickets[i]
		right := v.Sure && contains(lb.Truth, v.To)
		add := func(x *tally) {
			x.n++
			if v.Sure {
				x.sure++
			}
			if right {
				x.right++
			}
		}
		if i >= precisionFrom {
			add(&after30)
		}
		if i >= shareFrom {
			add(&after100)
		}
		if len(lb.Areas) > 1 {
			add(&cross)
		}
		if len(tickets[i].Paths) == 0 {
			add(&pathless)
		}
		key := v.Reason
		if v.Detail != "" {
			key += "/" + v.Detail
		}
		reasons[key]++
		if v.Sure {
			picks[v.To]++
			if !right {
				t.Logf("%s: wrong: %s (%s) picked %s from %v, the truth %v", r.name, lb.ID, tickets[i].Title, v.To, v.Tickets, lb.Truth)
			}
		}
		if v.To == reviewer || (v.Sure && v.To == "") {
			t.Errorf("missed: %s: %s picked %q", r.name, lb.ID, v.To)
		}
		cold := true
		for _, a := range lb.Areas {
			if earlier[a] >= 2 {
				cold = false
			}
		}
		if cold && v.Sure {
			t.Errorf("missed: %s: %s is sure of %s with fewer than 2 earlier tickets in %v", r.name, lb.ID, v.To, lb.Areas)
		}
		for _, a := range lb.Areas {
			earlier[a]++
		}
	}
	t.Logf("%s: tickets 31-300 %s", r.name, after30)
	t.Logf("%s: tickets 101-300 %s", r.name, after100)
	t.Logf("%s: two-area tickets %s; path-less tickets %s", r.name, cross, pathless)
	t.Logf("%s: reasons %s; sure picks by agent %s", r.name, counts(reasons), counts(picks))
	p := ratio(after30.right, after30.sure)
	switch {
	case after30.sure == 0:
		t.Logf("%s: no sure picks over tickets 31-300, so no precision to measure", r.name)
	case p < precisionTarget && newTicket:
		t.Errorf("missed: %s: precision of sure picks over tickets 31-300 is %.3f, target %.2f", r.name, p, precisionTarget)
	case p < precisionTarget:
		t.Logf("missed, reported (R479): %s: precision of sure picks over tickets 31-300 is %.3f, target %.2f", r.name, p, precisionTarget)
	}
	// The sure share is reported, never failed on (R479): the band stays
	// at possible, and same-area evidence on this corpus mostly scores
	// below it.
	if s := ratio(after100.sure, after100.n); s < shareTarget {
		t.Logf("missed, reported (R479): %s: sure share over tickets 101-300 is %.3f, target %.2f", r.name, s, shareTarget)
	}
}

func counts(m map[string]int) string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	var out []string
	for _, k := range ks {
		out = append(out, fmt.Sprintf("%s %d", k, m[k]))
	}
	return strings.Join(out, ", ")
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
