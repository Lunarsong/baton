package similar_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
)

// Appendix C's targets (find-step plan, appendix C; design section 7),
// fixed before the ranker exists. A miss is reported as missed (R90): the
// weights stay fixed, and a change goes to slice 5 as a recorded ruling.
const (
	// recallDepth is Recall@k's k: a duplicate pair is recalled when
	// ticket.similar for its later ticket lists the earlier one among its
	// first recallDepth rows.
	recallDepth = 5
	// recallStructural is the least Recall@5 over the duplicate pairs that
	// share a fingerprint or a test.
	recallStructural = 0.9
	// recallText is the least Recall@5 over the duplicate pairs that share
	// text alone.
	recallText = 0.6
	// strongPrecision is the least share of strong pairs labelled
	// duplicate. A strong pair is an unordered pair of tickets, either of
	// which ticket.similar lists for the other at strongScore or more; a
	// related or unlabelled one counts against it, and an empty strong band
	// counts as 0.
	strongPrecision = 0.9
	// falseRefusalMax is the largest share of filings that meet a strong
	// candidate when the ticket filed is no duplicate of one filed before
	// it: every filing but a duplicate pair's later ticket in the corpus,
	// and every filing in the scale fixture.
	falseRefusalMax = 0.05
	// strongScore is the strong band's floor, the workspace's default
	// (plan section 3).
	strongScore = 70
)

// The corpus as appendix C.2 sizes it: 300 tickets, 40 duplicate and 30
// related pairs, half with error text, a quarter with paraphrased titles.
const (
	corpusTickets     = 300
	corpusDuplicates  = 40
	corpusRelated     = 30
	corpusWithError   = 150
	corpusParaphrased = 75
)

// acceptEnv turns on the scale half of appendix C's acceptance, the 2,000
// tickets, which runs where measures run: check-all's acceptance step sets
// it (R426). The corpus half, the 300 tickets, runs in every suite run.
const acceptEnv = "BATON_FIND_ACCEPT"

func requireAccept(t *testing.T) {
	t.Helper()
	if os.Getenv(acceptEnv) != "1" {
		t.Skipf("the scale fixture's acceptance runs only with %s=1, where measures run (R426)", acceptEnv)
	}
}

// corpus is testdata/corpus.json: synthetic tickets in Project A's shop,
// in filing order, and the labelled pairs among them. A pair not listed is
// neither duplicate nor related.
type corpus struct {
	About   string         `json:"about"`
	Tickets []corpusTicket `json:"tickets"`
	Pairs   []corpusPair   `json:"pairs"`
}

type corpusTicket struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Type  string `json:"type"`
	Goal  string `json:"goal"`
	Notes string `json:"notes,omitempty"`
	// Error is the raw error text; the client turns it into a signature
	// and fingerprint with similar.Fingerprint, as --error-file does.
	Error string   `json:"error,omitempty"`
	Paths []string `json:"paths,omitempty"`
	Tests []string `json:"tests,omitempty"`
	// ParaphraseOf names the earlier ticket whose subject the title
	// restates in other words.
	ParaphraseOf string `json:"paraphrase_of,omitempty"`
}

// The values of corpusPair.Label and corpusPair.Basis.
const (
	labelDuplicate = "duplicate"
	labelRelated   = "related"
	labelNeither   = "neither"

	basisFingerprint = "fingerprint"
	basisTest        = "test"
	basisText        = "text"
)

// corpusPair is a labelled pair: A is filed before B. A duplicate's basis
// is what the pair shares: a fingerprint, a test, or text alone.
type corpusPair struct {
	A     string `json:"a"`
	B     string `json:"b"`
	Label string `json:"label"`
	Basis string `json:"basis,omitempty"`
	Why   string `json:"why"`
}

func loadCorpus(t *testing.T) *corpus {
	t.Helper()
	f, err := os.Open("testdata/corpus.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	var c corpus
	if err := dec.Decode(&c); err != nil {
		t.Fatalf("testdata/corpus.json: %v", err)
	}
	return &c
}

func (c *corpus) filing(tk corpusTicket) filing {
	return filing{Title: tk.Title, Type: tk.Type, Goal: tk.Goal, Notes: tk.Notes, ErrorText: tk.Error, Paths: tk.Paths, Tests: tk.Tests}
}

// pairKey is an unordered pair's key.
func pairKey(a, b string) string {
	if b < a {
		a, b = b, a
	}
	return a + " " + b
}

// TestCorpusShape holds testdata/corpus.json to appendix C.2's sizes and
// to its own rules: every pair labelled with a one-line why, its earlier
// ticket first, each ticket in at most one pair; a duplicate's basis true
// of its tickets; signals within ticket.create's limits, paths relative.
// It needs no ranker and always runs.
func TestCorpusShape(t *testing.T) {
	c := loadCorpus(t)
	if c.About == "" {
		t.Error("the corpus says nothing about itself")
	}
	if len(c.Tickets) != corpusTickets {
		t.Errorf("%d tickets, want %d", len(c.Tickets), corpusTickets)
	}
	at := map[string]int{}
	errs, paraphrased := 0, 0
	for i, tk := range c.Tickets {
		if _, ok := at[tk.ID]; ok || tk.ID == "" {
			t.Errorf("ticket %d: id %q is empty or repeated", i, tk.ID)
		}
		at[tk.ID] = i
		if tk.Title == "" || len(tk.Title) > 200 || tk.Goal == "" || len(tk.Goal) > 300 || len(tk.Notes) > 2000 {
			t.Errorf("%s: title, goal or notes empty or past ticket.create's limits", tk.ID)
		}
		if tk.Type != "bug" && tk.Type != "task" {
			t.Errorf("%s: type %q is not one of Basic's", tk.ID, tk.Type)
		}
		if len(tk.Paths) > 20 || len(tk.Tests) > 10 {
			t.Errorf("%s: %d paths and %d tests, past the signals' limits", tk.ID, len(tk.Paths), len(tk.Tests))
		}
		for _, p := range tk.Paths {
			if p == "" || len(p) > 200 || strings.HasPrefix(p, "/") || strings.Contains(p, "..") || strings.Contains(p, `\`) {
				t.Errorf("%s: path %q is not repository-relative", tk.ID, p)
			}
		}
		if tk.Error != "" {
			errs++
			if strings.Contains(tk.Error, "\t/") || strings.Contains(tk.Error, " /") || strings.HasPrefix(tk.Error, "/") {
				t.Errorf("%s: the error text holds an absolute path", tk.ID)
			}
		}
		if tk.ParaphraseOf != "" {
			paraphrased++
			if j, ok := at[tk.ParaphraseOf]; !ok || j >= i {
				t.Errorf("%s: paraphrase_of %s is not an earlier ticket", tk.ID, tk.ParaphraseOf)
			}
		}
	}
	if errs != corpusWithError {
		t.Errorf("%d tickets carry error text, want %d (half)", errs, corpusWithError)
	}
	if paraphrased != corpusParaphrased {
		t.Errorf("%d tickets have paraphrased titles, want %d (a quarter)", paraphrased, corpusParaphrased)
	}

	byID := map[string]corpusTicket{}
	for _, tk := range c.Tickets {
		byID[tk.ID] = tk
	}
	labels, bases := map[string]int{}, map[string]int{}
	paired, seen := map[string]bool{}, map[string]bool{}
	for _, p := range c.Pairs {
		name := p.A + "-" + p.B
		ia, okA := at[p.A]
		ib, okB := at[p.B]
		if !okA || !okB || ia >= ib {
			t.Errorf("pair %s: both tickets must exist, the earlier first", name)
			continue
		}
		if seen[pairKey(p.A, p.B)] {
			t.Errorf("pair %s is listed twice", name)
		}
		seen[pairKey(p.A, p.B)] = true
		for _, id := range []string{p.A, p.B} {
			if paired[id] {
				t.Errorf("pair %s: %s is in another pair too", name, id)
			}
			paired[id] = true
		}
		if p.Why == "" || strings.ContainsAny(p.Why, "\n\r") || len(p.Why) > 200 {
			t.Errorf("pair %s: its why must be one line of at most 200 bytes", name)
		}
		labels[p.Label]++
		a, b := byID[p.A], byID[p.B]
		switch p.Label {
		case labelDuplicate:
			bases[p.Basis]++
			switch p.Basis {
			case basisFingerprint:
				if a.Error == "" || b.Error == "" {
					t.Errorf("pair %s shares a fingerprint, so both carry error text", name)
				}
			case basisTest:
				if !shares(a.Tests, b.Tests) {
					t.Errorf("pair %s shares a test, so both name it", name)
				}
			case basisText:
				if shares(a.Tests, b.Tests) || shares(a.Paths, b.Paths) || (a.Error != "" && b.Error != "") {
					t.Errorf("pair %s shares text alone, so no test, path or error text", name)
				}
			default:
				t.Errorf("pair %s: basis %q is not fingerprint, test or text", name, p.Basis)
			}
		case labelRelated, labelNeither:
			if p.Basis != "" {
				t.Errorf("pair %s: only a duplicate has a basis", name)
			}
		default:
			t.Errorf("pair %s: label %q is not duplicate, related or neither", name, p.Label)
		}
	}
	if labels[labelDuplicate] != corpusDuplicates || labels[labelRelated] != corpusRelated {
		t.Errorf("%d duplicate and %d related pairs, want %d and %d", labels[labelDuplicate], labels[labelRelated], corpusDuplicates, corpusRelated)
	}
	t.Logf("pairs: %v; duplicates by basis: %v", labels, bases)
}

func shares(a, b []string) bool {
	for _, x := range a {
		if slices.Contains(b, x) {
			return true
		}
	}
	return false
}

// filing is one ticket.create as the acceptance runs send it. lead, a
// person, files it, so the find check never refuses it; its error text
// becomes a signature and fingerprint on the client, as --error-file does.
type filing struct {
	Title     string   `json:"title"`
	Type      string   `json:"type"`
	Goal      string   `json:"goal"`
	Notes     string   `json:"notes,omitempty"`
	ErrorText string   `json:"error_text,omitempty"`
	Paths     []string `json:"paths,omitempty"`
	Tests     []string `json:"tests,omitempty"`
	Commits   []string `json:"commits,omitempty"`
	Assignees []string `json:"assignees,omitempty"`
}

func (f filing) body() map[string]any {
	summary := map[string]any{"goal": f.Goal}
	if f.Notes != "" {
		summary["notes"] = f.Notes
	}
	b := map[string]any{"title": f.Title, "type": f.Type, "summary": summary}
	sig := map[string]any{}
	if len(f.Paths) > 0 {
		sig["paths"] = f.Paths
	}
	if len(f.Tests) > 0 {
		sig["tests"] = f.Tests
	}
	if len(f.Commits) > 0 {
		sig["commits"] = f.Commits
	}
	if f.ErrorText != "" {
		e := map[string]any{}
		s, fp := similar.Fingerprint(f.ErrorText)
		if s != "" {
			e["signature"] = s
		}
		if fp != "" {
			e["fingerprint"] = fp
		}
		if len(e) > 0 {
			sig["error"] = e
		}
	}
	if len(sig) > 0 {
		b["signals"] = sig
	}
	if len(f.Assignees) > 0 {
		b["assignees"] = f.Assignees
	}
	return b
}

// accept is an acceptance run's world: PA, with lead filing.
type accept struct {
	t    *testing.T
	w    *apitest.World
	lead *apitest.Client
}

func newAccept(t *testing.T, engine store.Engine) *accept {
	w := apitest.New(t, engine)
	return &accept{t: t, w: w, lead: w.Lead()}
}

func (a *accept) file(f filing) string {
	a.t.Helper()
	var out api.TicketCreateOut
	a.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, f.body()).WantStatus(a.t, http.StatusCreated).JSON(a.t, &out)
	return out.Ticket.Key
}

// similarFor is ticket.similar for key, open and closed, at the most rows
// a call returns.
func (a *accept) similarFor(key string) []api.SimilarRow {
	a.t.Helper()
	var out api.TicketSimilarOut
	a.lead.Call("ticket.similar", apitest.P{"ws": apitest.PA}, map[string]any{"for": key, "state": "all", "limit": 20}).WantSuccess(a.t).JSON(a.t, &out)
	for _, r := range out.Rows {
		if r.Key == key {
			a.t.Fatalf("ticket.similar for %s lists %s itself", key, key)
		}
	}
	return out.Rows
}

func strongRows(rows []api.SimilarRow) int {
	n := 0
	for _, r := range rows {
		if r.Score >= strongScore {
			n++
		}
	}
	return n
}

func scoreOf(rows []api.SimilarRow, key string) (int, bool) {
	for _, r := range rows {
		if r.Key == key {
			return r.Score, true
		}
	}
	return 0, false
}

// controlPair is the corpus's first duplicate pair sharing a fingerprint:
// a ranker that does not list its earlier ticket as strong for its later
// one is not built, and every figure below would mean nothing.
func (c *corpus) controlPair(t *testing.T) corpusPair {
	t.Helper()
	for _, p := range c.Pairs {
		if p.Label == labelDuplicate && p.Basis == basisFingerprint {
			return p
		}
	}
	t.Fatal("the corpus has no duplicate pair sharing a fingerprint")
	return corpusPair{}
}

func requireControl(t *testing.T, rows []api.SimilarRow, later, earlier, what string) {
	t.Helper()
	if s, ok := scoreOf(rows, earlier); !ok || s < strongScore {
		t.Fatalf("positive control: ticket.similar for %s lists %s at %d (listed %v), want %d or more (%s); "+
			"the ranker (1b) and ticket.create's signals and Index (1c) are not working", later, earlier, s, ok, strongScore, what)
	}
}

// TestCorpusRecall (appendix C.2): the corpus filed in order, then
// ticket.similar for every ticket. Recall@5 over the duplicate pairs that
// share a fingerprint or test, and over those that share text alone;
// strong-band precision; and the rankings byte-identical on both engines.
func TestCorpusRecall(t *testing.T) {
	c := loadCorpus(t)
	control := c.controlPair(t)
	label := map[string]corpusPair{}
	for _, p := range c.Pairs {
		label[pairKey(p.A, p.B)] = p
	}
	rankings := map[store.Engine][]byte{}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		a := newAccept(t, engine)
		key, id := map[string]string{}, map[string]string{}
		for _, tk := range c.Tickets {
			k := a.file(c.filing(tk))
			key[tk.ID], id[k] = k, tk.ID
		}
		rows := map[string][]api.SimilarRow{}
		var all []string
		for _, tk := range c.Tickets {
			rows[tk.ID] = a.similarFor(key[tk.ID])
			b, err := json.Marshal(rows[tk.ID])
			if err != nil {
				t.Fatal(err)
			}
			all = append(all, key[tk.ID]+" "+string(b))
		}
		rankings[engine] = []byte(strings.Join(all, "\n"))
		requireControl(t, rows[control.B], key[control.B], key[control.A], "the pair "+control.A+"-"+control.B)

		hits, pairs := map[bool]int{}, map[bool]int{}
		for _, p := range c.Pairs {
			if p.Label != labelDuplicate {
				continue
			}
			structural := p.Basis != basisText
			pairs[structural]++
			top := rows[p.B][:min(recallDepth, len(rows[p.B]))]
			if _, ok := scoreOf(top, key[p.A]); ok {
				hits[structural]++
			} else {
				t.Logf("missed: %s for %s (%s, %s): %s", key[p.A], key[p.B], p.A+"-"+p.B, p.Basis, p.Why)
			}
		}
		strong := map[string]int{}
		for _, tk := range c.Tickets {
			for _, r := range rows[tk.ID] {
				if r.Score >= strongScore {
					k := pairKey(tk.ID, id[r.Key])
					strong[k] = max(strong[k], r.Score)
				}
			}
		}
		right := 0
		for k, s := range strong {
			if p, ok := label[k]; ok && p.Label == labelDuplicate {
				right++
			} else {
				what := labelNeither + ", unlabelled"
				if ok {
					what = p.Label + ": " + p.Why
				}
				t.Logf("strong but no duplicate: %s at %d (%s)", k, s, what)
			}
		}
		recallS := ratio(hits[true], pairs[true])
		recallT := ratio(hits[false], pairs[false])
		precision := ratio(right, len(strong))
		t.Logf("Recall@%d: %d of %d structural pairs (%.3f), %d of %d text pairs (%.3f); strong-band precision %d of %d (%.3f)",
			recallDepth, hits[true], pairs[true], recallS, hits[false], pairs[false], recallT, right, len(strong), precision)
		if recallS < recallStructural {
			t.Errorf("missed: Recall@%d over pairs sharing a fingerprint or test is %.3f, target %.2f", recallDepth, recallS, recallStructural)
		}
		if recallT < recallText {
			t.Errorf("missed: Recall@%d over pairs sharing text alone is %.3f, target %.2f", recallDepth, recallT, recallText)
		}
		if precision < strongPrecision {
			// Reported, not asserted (R434; R90): the weights stay fixed
			// until slice 5.
			t.Logf("missed, reported: strong-band precision is %.3f, target %.2f", precision, strongPrecision)
		}
	})
	sameOnBoth(t, rankings)
}

func ratio(n, d int) float64 {
	if d == 0 {
		return 0
	}
	return float64(n) / float64(d)
}

// sameOnBoth compares the engines' rankings byte for byte, when both ran.
func sameOnBoth(t *testing.T, rankings map[store.Engine][]byte) {
	t.Helper()
	l, p := rankings[store.SQLite], rankings[store.Postgres]
	if l == nil || p == nil {
		t.Logf("the engines' rankings were not compared: only %d engine ran", len(rankings))
		return
	}
	if string(l) != string(p) {
		ll, pl := strings.Split(string(l), "\n"), strings.Split(string(p), "\n")
		for i := range min(len(ll), len(pl)) {
			if ll[i] != pl[i] {
				t.Fatalf("missed: the engines rank differently; first at line %d:\nsqlite   %s\npostgres %s", i+1, ll[i], pl[i])
			}
		}
		t.Fatalf("missed: the engines rank differently: %d and %d lines", len(ll), len(pl))
	}
}

// refusals counts, as tickets are filed in order, the filings that meet a
// strong candidate, and how many strong candidates each create meets.
type refusals struct {
	filed, counted, refused int
	perCreate               map[int]int
}

func (r *refusals) add(strong int, counted bool) {
	if r.perCreate == nil {
		r.perCreate = map[int]int{}
	}
	r.filed++
	r.perCreate[strong]++
	if counted {
		r.counted++
		if strong > 0 {
			r.refused++
		}
	}
}

func (r *refusals) report(t *testing.T, what string) {
	t.Helper()
	var dist []string
	for n := range 21 {
		if r.perCreate[n] > 0 {
			dist = append(dist, fmt.Sprintf("%d: %d", n, r.perCreate[n]))
		}
	}
	rate := ratio(r.refused, r.counted)
	t.Logf("%s: %d of %d non-duplicate filings meet a strong candidate (%.3f); strong candidates per create, of %d creates: %s",
		what, r.refused, r.counted, rate, r.filed, strings.Join(dist, ", "))
	if r.counted == 0 || rate > falseRefusalMax {
		t.Errorf("missed: %s's false refusals are %.3f of %d filings, target at most %.2f", what, rate, r.counted, falseRefusalMax)
	}
}

// TestFalseRefusals (appendix C.3): the corpus and then the scale fixture
// filed in order, each ticket ranked at its filing against those before
// it, as the find check ranks a create. At most 5% of the filings that
// duplicate nothing filed before meet a strong candidate; the distribution
// of strong candidates per create is logged beside it.
func TestFalseRefusals(t *testing.T) {
	c := loadCorpus(t)
	control := c.controlPair(t)
	later := map[string]bool{}
	for _, p := range c.Pairs {
		if p.Label == labelDuplicate {
			later[p.B] = true
		}
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		t.Run("corpus", func(t *testing.T) {
			a := newAccept(t, engine)
			key := map[string]string{}
			var r refusals
			for _, tk := range c.Tickets {
				key[tk.ID] = a.file(c.filing(tk))
				rows := a.similarFor(key[tk.ID])
				if tk.ID == control.B {
					requireControl(t, rows, key[tk.ID], key[control.A], "the pair "+control.A+"-"+control.B)
				}
				n := strongRows(rows)
				if n > 0 && !later[tk.ID] {
					t.Logf("refused: %s (%s) meets %s at %d", key[tk.ID], tk.ID, rows[0].Key, rows[0].Score)
				}
				r.add(n, !later[tk.ID])
			}
			r.report(t, "the corpus")
		})
		t.Run("scale", func(t *testing.T) {
			requireAccept(t)
			a := newAccept(t, engine)
			impl := a.w.Agent("impl-1", "box-a", "implementer")
			fx := genScale(scaleSeed, scaleTickets)
			var r refusals
			var first string
			for i, st := range fx.Tickets {
				k := a.file(st.filing)
				if i == 0 {
					first = k
				}
				rows := a.similarFor(k)
				r.add(strongRows(rows), true)
				if st.HandOff {
					a.handOff(impl, k, fx.Head, st.Paths)
				}
			}
			r.report(t, "the scale fixture")
			again := fx.Tickets[0].filing
			again.Assignees = nil
			k := a.file(again)
			requireControl(t, a.similarFor(k), k, first, "a copy of the fixture's first ticket")
		})
	})
}

// handOff takes key through ready into in-progress as lead, then impl
// claims it and writes a hand-off from head touching paths, releasing it.
func (a *accept) handOff(impl *apitest.Client, key, head string, paths []string) {
	a.t.Helper()
	a.move(key, "ready")
	a.move(key, "in-progress")
	impl.Call("claim.take", apitest.P{"key": key}, map[string]any{}).WantSuccess(a.t)
	impl.Call("handoff.write", apitest.P{"key": key}, map[string]any{"idempotency_key": "scale:" + key,
		"stopped_at": "Stopped at the shared head.", "work": map[string]any{"head": head, "paths": paths}, "release": true}).WantSuccess(a.t)
}

func (a *accept) move(key, to string) {
	a.t.Helper()
	var g api.TicketGetOut
	a.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(a.t, http.StatusOK).JSON(a.t, &g)
	a.lead.Call("ticket.transition", apitest.P{"key": key}, map[string]any{"expected_version": g.Ticket.Version, "to": to, "confirm_wip": true}).WantStatus(a.t, http.StatusOK)
}
