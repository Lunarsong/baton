package similar_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// The scale fixture (find-step plan, appendix C.3): 2,000 tickets in
// Project A's shop from a seeded generator, each a distinct subject (an
// object and a symptom no other ticket has), with a few hot paths, one
// shared test on 7.5% of them, 5% of creates citing the shared head, and
// hand-offs from that one work.head on 20%. It carries no error text and
// no duplicates: every filing counts toward the false-refusal rate.
const (
	scaleSeed       = 20261116
	scaleTickets    = 2000
	scaleSharedTest = "TestCheckoutFlow"
	scaleHead       = "4e1f0a2c9b7d5e31"
	// scaleWithTest, scaleCiteHead and scaleHandOffs are the tickets
	// naming the shared test, the creates citing the shared head as a
	// commit, and the tickets handed off from it.
	scaleWithTest = 150
	scaleCiteHead = 100
	scaleHandOffs = 400
	// scaleDigest is the SHA-256 of the fixture as JSON: a change to the
	// generator shows here.
	scaleDigest = "015e032b2b2719bd61f1f423071cb3144faf1963edc6cf2c7cd88eb7092169a9"
)

// scaleHot are the hot paths: half the tickets of their area touch one,
// and a fifth of all tickets touch one of them besides their own area.
var scaleHot = []string{"checkout/totals.go", "giftcards/balance.go", "exports/orders.go"}

type scaleArea struct {
	objects []string
	files   []string // the first is the area's hot path, if it has one
}

var scaleAreas = []scaleArea{
	{[]string{"order total", "basket page", "payment step", "card form", "order summary", "confirmation page"},
		[]string{"checkout/totals.go", "checkout/payment.go", "checkout/handlers.go", "checkout/session.go", "checkout/cart.go", "checkout/tax.go"}},
	{[]string{"gift card balance", "gift card code", "gift card email", "gift card top-up", "gift card wallet"},
		[]string{"giftcards/balance.go", "giftcards/redeem.go", "giftcards/issue.go", "giftcards/email.go"}},
	{[]string{"orders export", "accounting journal", "customer export", "product feed", "export schedule"},
		[]string{"exports/orders.go", "exports/accounting.go", "exports/csv.go", "exports/schedule.go"}},
	{[]string{"discount code", "promo banner", "multi-buy offer", "member price", "referral code"},
		[]string{"discounts/rules.go", "discounts/codes.go", "discounts/stacking.go", "discounts/expiry.go"}},
	{[]string{"receipt PDF", "receipt email", "receipt number", "invoice footer"},
		[]string{"receipts/pdf.go", "receipts/render.go", "receipts/email.go"}},
	{[]string{"refund amount", "refund email", "store credit", "return label"},
		[]string{"refunds/refund.go", "refunds/partial.go", "refunds/notify.go"}},
	{[]string{"shipping quote", "delivery estimate", "shipping label", "pickup point"},
		[]string{"shipping/rates.go", "shipping/address.go", "shipping/labels.go"}},
	{[]string{"stock count", "back-in-stock alert", "warehouse transfer", "bundle stock"},
		[]string{"inventory/stock.go", "inventory/sync.go", "inventory/alerts.go"}},
	{[]string{"sign-in page", "password reset", "address book", "account deletion", "wishlist"},
		[]string{"accounts/login.go", "accounts/reset.go", "accounts/profile.go"}},
}

var scaleSymptoms = []string{
	"shows the wrong amount", "is missing", "fails to load", "times out", "shows a server error",
	"is out of date", "appears twice", "loses what was entered", "ignores the customer's currency", "uses the wrong time zone",
	"is not saved", "rounds the wrong way", "is sent twice", "is never sent", "shows another customer's details",
	"cannot be edited", "takes several seconds", "breaks the layout on phones", "is not translated", "accepts invalid input",
	"rejects valid input", "writes personal data to the log", "crashes the page", "shows a blank screen", "is cut off",
	"has the wrong date", "is sorted the wrong way", "repeats its last line", "drops its first line", "leaves out the discount",
	"leaves out the tax", "counts cancelled orders", "counts test orders", "grows without limit", "locks up under load",
	"skips the audit log", "goes to the wrong address", "uses the old price", "shows the wrong store's logo", "ignores the account's language",
	"does not work with a screen reader", "keeps a stale cache", "retries for ever", "reads the wrong setting", "fails after a deploy",
	"flickers while loading", "has no keyboard focus", "shows raw error codes", "differs between web and app", "forgets the chosen store",
}

var scaleConditions = []string{
	"for guest customers", "after a refund", "on the EU store", "in Safari", "at midnight",
	"with three or more items", "after signing in", "for business customers", "on the mobile app", "during a flash sale",
	"after the clock change", "for orders over 500", "with two currencies", "when the warehouse is closed", "for returning customers",
	"on the outlet store", "after an address change", "with a saved card", "for pre-orders", "on slow connections",
	"for customers abroad", "with a long product name", "after a password change", "for staff accounts", "in the nightly run",
	"on the first day of the month", "with an expired session", "for click and collect", "in dark mode", "with gift wrap",
}

var scaleGoals = []string{
	"Customers are not blocked at this step.", "Support stops hearing about it.", "The numbers match finance's report.",
	"It behaves the same on every store.", "Nothing is lost on the way.", "It is right the first time.",
	"Staff can trust what it shows.", "It keeps working under load.", "Customers can finish what they started.",
	"It reads well on every device.", "The data stays private.", "It does what the help page says.",
}

var scaleProducts = []string{
	"the wool scarf", "a ceramic mug", "the linen shirt", "a walnut chopping board", "the canvas tote",
	"a cast-iron pan", "the rain jacket", "a set of tea towels", "the leather wallet", "a beeswax candle",
	"the running socks", "a glass carafe", "the denim apron", "a cork yoga mat", "the enamel teapot",
	"a stoneware bowl", "the cotton hoodie", "a bamboo toothbrush", "the travel pillow", "a brass key ring",
}

// scaleTicket is one generated filing, and whether it is handed off from
// the shared head after its filing.
type scaleTicket struct {
	filing
	HandOff bool `json:"hand_off,omitempty"`
}

type scaleFixture struct {
	Head    string        `json:"head"`
	Tickets []scaleTicket `json:"tickets"`
}

// mix is SplitMix64: a generator whose output the fixture's digest can
// pin, whatever the Go release.
type mix struct{ s uint64 }

func (m *mix) next() uint64 {
	m.s += 0x9e3779b97f4a7c15
	z := m.s
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (m *mix) intn(n int) int { return int(m.next() % uint64(n)) }

func (m *mix) perm(n int) []int {
	p := make([]int, n)
	for i := range p {
		p[i] = i
	}
	for i := n - 1; i > 0; i-- {
		j := m.intn(i + 1)
		p[i], p[j] = p[j], p[i]
	}
	return p
}

// pick returns k distinct indexes below n.
func (m *mix) pick(n, k int) map[int]bool {
	out := map[int]bool{}
	for _, i := range m.perm(n)[:k] {
		out[i] = true
	}
	return out
}

// genScale generates the scale fixture: n tickets from seed.
func genScale(seed uint64, n int) scaleFixture {
	m := &mix{s: seed}
	type subject struct{ area, object, symptom int }
	var subjects []subject
	for a, ar := range scaleAreas {
		for o := range ar.objects {
			for s := range scaleSymptoms {
				subjects = append(subjects, subject{a, o, s})
			}
		}
	}
	order := m.perm(len(subjects))[:n]
	withTest, citeHead, handOff := m.pick(n, scaleWithTest), m.pick(n, scaleCiteHead), m.pick(n, scaleHandOffs)
	fx := scaleFixture{Head: scaleHead}
	for i, si := range order {
		sj := subjects[si]
		ar := scaleAreas[sj.area]
		title := ar.objects[sj.object] + " " + scaleSymptoms[sj.symptom] + " " + scaleConditions[m.intn(len(scaleConditions))]
		r, size := utf8.DecodeRuneInString(title)
		f := filing{
			Title: string(unicode.ToUpper(r)) + title[size:],
			Type:  "bug",
			Goal:  scaleGoals[m.intn(len(scaleGoals))],
			Notes: "Seen on order " + strconv.Itoa(10000+m.intn(90000)) + " for " + scaleProducts[m.intn(len(scaleProducts))] + ".",
		}
		if m.intn(100) < 15 {
			f.Type = "task"
		}
		own := ar.files[1+m.intn(len(ar.files)-1)]
		if slices.Contains(scaleHot, ar.files[0]) && m.intn(2) == 0 {
			own = ar.files[0]
		} else if !slices.Contains(scaleHot, ar.files[0]) {
			own = ar.files[m.intn(len(ar.files))]
		}
		f.Paths = []string{own}
		if m.intn(5) == 0 {
			if hot := scaleHot[m.intn(len(scaleHot))]; hot != own {
				f.Paths = append(f.Paths, hot)
			}
		}
		if withTest[i] {
			f.Tests = []string{scaleSharedTest}
		}
		if citeHead[i] {
			f.Commits = []string{scaleHead}
		}
		if handOff[i] {
			f.Assignees = []string{"impl-1"}
		}
		fx.Tickets = append(fx.Tickets, scaleTicket{filing: f, HandOff: handOff[i]})
	}
	return fx
}

// TestScaleFixtureShape holds the generator to appendix C.3: 2,000
// tickets, distinct titles, a few hot paths, the shared test on 5 to 10%,
// hand-offs from one head, the same fixture from the same seed, and its
// digest. It needs no ranker and always runs.
func TestScaleFixtureShape(t *testing.T) {
	fx := genScale(scaleSeed, scaleTickets)
	if len(fx.Tickets) != scaleTickets {
		t.Fatalf("%d tickets, want %d", len(fx.Tickets), scaleTickets)
	}
	titles := map[string]bool{}
	paths := map[string]int{}
	tests, cites, handOffs := 0, 0, 0
	for _, st := range fx.Tickets {
		if titles[st.Title] || len(st.Title) > 200 {
			t.Errorf("title %q is repeated or too long", st.Title)
		}
		titles[st.Title] = true
		for _, p := range st.Paths {
			paths[p]++
		}
		if slices.Contains(st.Tests, scaleSharedTest) {
			tests++
		}
		if slices.Contains(st.Commits, fx.Head) {
			cites++
		}
		if st.HandOff {
			handOffs++
			if !slices.Contains(st.Assignees, "impl-1") {
				t.Errorf("%q is handed off by impl-1, so assigned to it", st.Title)
			}
		}
	}
	share := float64(tests) / scaleTickets
	if share < 0.05 || share > 0.10 {
		t.Errorf("the shared test is on %.3f of the tickets, want 5 to 10%%", share)
	}
	if cites != scaleCiteHead || handOffs != scaleHandOffs {
		t.Errorf("%d creates cite the head and %d are handed off, want %d and %d", cites, handOffs, scaleCiteHead, scaleHandOffs)
	}
	var hot []string
	for _, p := range scaleHot {
		if paths[p] < scaleTickets/20 {
			t.Errorf("hot path %s is on %d tickets, fewer than 5%%", p, paths[p])
		}
		hot = append(hot, p+" "+strconv.Itoa(paths[p]))
	}
	for p, k := range paths {
		if !slices.Contains(scaleHot, p) && k >= scaleTickets/20 {
			t.Errorf("%s is on %d tickets but is not a hot path", p, k)
		}
	}
	t.Logf("hot paths: %s; shared test on %d; %d creates cite the head; %d hand-offs", strings.Join(hot, ", "), tests, cites, handOffs)

	b, err := json.Marshal(fx)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := json.Marshal(genScale(scaleSeed, scaleTickets))
	if string(again) != string(b) {
		t.Error("the same seed generates another fixture")
	}
	sum := sha256.Sum256(b)
	if got := hex.EncodeToString(sum[:]); got != scaleDigest {
		t.Errorf("the fixture's digest is %s, want %s: the generator changed", got, scaleDigest)
	}
}
