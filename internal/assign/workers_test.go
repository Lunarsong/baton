package assign

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"
)

// The worker labels the corpus replay reads (BAT-225): who worked on each
// of the find corpus's 300 tickets, which the corpus itself does not say.
// Five agents: four implementers, each owning 2 or 3 of the corpus's 10
// areas (a ticket's area is its paths' top directory), and a reviewer,
// whose role may not start work. Each ticket has its area owner's claim;
// a ticket whose second area has another owner has that owner's hand-off;
// about 20% of the rest a hand-off by another implementer, 10% a claim
// another implementer abandoned (noise), and 30% a reviewer's hand-off,
// which the pick must leave out. The truth is the owner of the ticket's
// area, either owner for two areas. Tickets with no area path are
// labelled by hand from their text, each with its why. The labels are
// made once by the generator below (BATON_WRITE_WORKERS=1), never by
// running the ranker, and are committed; TestWorkersShape pins them.

const workersFile = "testdata/workers.json"

// Workers is workers.json.
type Workers struct {
	About   string            `json:"about"`
	Agents  []WorkerAgent     `json:"agents"`
	Owners  map[string]string `json:"owners"`
	Tickets []WorkerTicket    `json:"tickets"`
}

// WorkerAgent is one of the five agents.
type WorkerAgent struct {
	Handle string `json:"handle"`
	Role   string `json:"role"`
}

// WorkerTicket is one corpus ticket's workers, in filing order.
type WorkerTicket struct {
	ID        string   `json:"id"`
	Areas     []string `json:"areas"`
	Truth     []string `json:"truth"`
	Claims    []string `json:"claims"`
	Abandoned []string `json:"abandoned,omitempty"`
	Handoffs  []string `json:"handoffs,omitempty"`
	Why       string   `json:"why,omitempty"`
}

var workerOwners = map[string]string{
	"checkout": "impl-1", "shipping": "impl-1", "inventory": "impl-1",
	"giftcards": "impl-2", "refunds": "impl-2", "accounts": "impl-2",
	"exports": "impl-3", "receipts": "impl-3",
	"web": "impl-4", "discounts": "impl-4",
}

var implementers = []string{"impl-1", "impl-2", "impl-3", "impl-4"}

// handAreas labels the tickets whose paths name no area, from their text.
var handAreas = map[string]struct {
	areas []string
	why   string
}{
	"c009": {[]string{"exports"}, "background jobs are the nightly export's runner (paths only under jobs/)"},
	"c122": {[]string{"exports"}, "the nightly export holds the pool the health check needs (paths only under jobs/)"},
	"c024": {[]string{"accounts"}, "password reset links are the accounts area's"},
	"c034": {[]string{"checkout"}, "the checkout flow test"},
	"c075": {[]string{"exports"}, "the orders export's column order"},
	"c083": {[]string{"checkout", "receipts"}, "the paid basket (checkout) and the confirmation mail (receipts)"},
	"c130": {[]string{"exports"}, "the nightly export file"},
	"c132": {[]string{"checkout"}, "retrying payment at checkout"},
	"c149": {[]string{"receipts"}, "invoices are receipts"},
	"c157": {[]string{"shipping", "discounts"}, "the free-shipping minimum (shipping) after a discount (discounts)"},
	"c163": {[]string{"accounts"}, "password reset tokens"},
	"c166": {[]string{"refunds", "giftcards"}, "store credit on returns (refunds) of gift-card purchases (giftcards)"},
	"c167": {[]string{"giftcards"}, "the gift card ledger's cache"},
	"c169": {[]string{"exports"}, "the daily export"},
	"c173": {[]string{"checkout"}, "the payment step reusing the address"},
	"c174": {[]string{"discounts"}, "the discount stacking test"},
	"c175": {[]string{"giftcards"}, "gift card codes (paths under giftcards/ and the shared codes/)"},
	"c187": {[]string{"accounts"}, "logging in"},
	"c196": {[]string{"giftcards"}, "the gift card balance"},
	"c216": {[]string{"discounts"}, "promo codes in the basket"},
	"c228": {[]string{"receipts"}, "printed receipts"},
	"c230": {[]string{"exports"}, "export dates"},
	"c242": {[]string{"discounts", "giftcards"}, "promo codes (discounts) on gift cards (giftcards)"},
	"c248": {[]string{"discounts"}, "promo codes' case"},
	"c278": {[]string{"checkout"}, "the order summary at checkout"},
	"c279": {[]string{"exports"}, "the orders export test"},
	"c281": {[]string{"exports"}, "the bookkeeping file is an export"},
	"c283": {[]string{"checkout", "giftcards"}, "paying (checkout) with a gift card (giftcards)"},
	"c285": {[]string{"refunds"}, "telling customers about refunds"},
	"c287": {[]string{"refunds", "accounts"}, "refunded orders (refunds) in the account's order list (accounts)"},
	"c293": {[]string{"discounts"}, "discount codes (paths under discounts/ and the shared codes/)"},
	"c299": {[]string{"inventory"}, "stock on the product page"},
}

type corpusTicket struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	Paths []string `json:"paths"`
}

func readCorpus(t *testing.T) []corpusTicket {
	t.Helper()
	b, err := os.ReadFile("../similar/testdata/corpus.json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Tickets []corpusTicket `json:"tickets"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return c.Tickets
}

// draw is a ticket's fixed number in [0, 1) for one purpose: a hash of the
// salt and the id, so the labels do not depend on the order they are made in.
func draw(salt, id string) float64 {
	h := sha256.Sum256([]byte(salt + "/" + id))
	return float64(binary.BigEndian.Uint64(h[:8])>>11) / float64(1<<53)
}

// pickOther is an implementer other than the ones named, by a draw.
func pickOther(salt, id string, not ...string) string {
	var pool []string
	for _, h := range implementers {
		if !contains(not, h) {
			pool = append(pool, h)
		}
	}
	return pool[int(draw(salt, id)*float64(len(pool)))]
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// areasOf is a ticket's areas: its paths' top directories that are areas,
// in first-path order, or its hand label.
func areasOf(c corpusTicket) (areas []string, why string) {
	if h, ok := handAreas[c.ID]; ok {
		return h.areas, h.why
	}
	for _, p := range c.Paths {
		a := strings.SplitN(p, "/", 2)[0]
		if _, ok := workerOwners[a]; ok && !contains(areas, a) {
			areas = append(areas, a)
		}
	}
	return areas, ""
}

func makeWorkers(t *testing.T) Workers {
	w := Workers{
		About:  "Who worked on each ticket of internal/similar/testdata/corpus.json, for automatic assignment's replay (BAT-225). Made by TestWriteWorkers from fixed rules and a hash of each id; tickets whose paths name no area are labelled by hand, with why.",
		Agents: []WorkerAgent{{"impl-1", "implementer"}, {"impl-2", "implementer"}, {"impl-3", "implementer"}, {"impl-4", "implementer"}, {"rev-1", "reviewer"}},
		Owners: workerOwners,
	}
	for _, c := range readCorpus(t) {
		areas, why := areasOf(c)
		if len(areas) == 0 {
			t.Fatalf("%s has no area and no hand label", c.ID)
		}
		wt := WorkerTicket{ID: c.ID, Areas: areas, Why: why}
		for _, a := range areas {
			if o := workerOwners[a]; !contains(wt.Truth, o) {
				wt.Truth = append(wt.Truth, o)
			}
		}
		wt.Claims = []string{wt.Truth[0]}
		if len(wt.Truth) > 1 {
			wt.Handoffs = append(wt.Handoffs, wt.Truth[1])
		} else if draw("handoff", c.ID) < 0.2 {
			wt.Handoffs = append(wt.Handoffs, pickOther("handoff-who", c.ID, wt.Truth...))
		}
		if draw("abandoned", c.ID) < 0.1 {
			wt.Abandoned = []string{pickOther("abandoned-who", c.ID)}
		}
		if draw("review", c.ID) < 0.3 {
			wt.Handoffs = append(wt.Handoffs, "rev-1")
		}
		w.Tickets = append(w.Tickets, wt)
	}
	return w
}

// TestWriteWorkers writes workers.json, only with BATON_WRITE_WORKERS=1.
func TestWriteWorkers(t *testing.T) {
	if os.Getenv("BATON_WRITE_WORKERS") != "1" {
		t.Skip("set BATON_WRITE_WORKERS=1 to write " + workersFile)
	}
	b, err := json.MarshalIndent(makeWorkers(t), "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(workersFile, append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestWorkersShape pins workers.json: the generator's output, every corpus
// ticket in filing order, the reviewer never the truth, and its counts.
func TestWorkersShape(t *testing.T) {
	b, err := os.ReadFile(workersFile)
	if err != nil {
		t.Fatal(err)
	}
	var w Workers
	if err := json.Unmarshal(b, &w); err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(makeWorkers(t))
	got, _ := json.Marshal(w)
	if string(want) != string(got) {
		t.Fatalf("%s is not the generator's output: rerun with BATON_WRITE_WORKERS=1 only if the rules changed", workersFile)
	}
	n := map[string]int{}
	areaCount := map[string]int{}
	for _, wt := range w.Tickets {
		if contains(wt.Truth, "rev-1") {
			t.Errorf("%s: the reviewer is its truth", wt.ID)
		}
		if len(wt.Truth) > 1 {
			n["cross"]++
		}
		if wt.Why != "" {
			n["hand"]++
		}
		if len(wt.Abandoned) > 0 {
			n["abandoned"]++
		}
		for _, h := range wt.Handoffs {
			if h == "rev-1" {
				n["review"]++
			} else {
				n["handoff"]++
			}
		}
		for _, a := range wt.Areas {
			areaCount[a]++
		}
	}
	n["tickets"] = len(w.Tickets)
	n["areas"] = len(areaCount)
	keys := make([]string, 0, len(n))
	for k := range n {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t.Logf("%s %d", k, n[k])
	}
	for k, v := range workersPinned {
		if n[k] != v {
			t.Errorf("%s: %d, pinned %d", k, n[k], v)
		}
	}
}

// workersPinned are workers.json's counts.
var workersPinned = map[string]int{"tickets": 300, "areas": 10, "cross": 22, "hand": 32, "handoff": 81, "abandoned": 24, "review": 89}
