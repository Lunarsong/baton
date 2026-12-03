package apitest

import (
	"fmt"
	"sync"
	"testing"
)

// titles are distinct ticket titles from the Project A world, each 26
// characters, as "Checkout flow: wrong total" is, so a reply's size does not
// move with the title a helper picks. No two share a term: the find check
// refuses an agent's ticket whose title nearly matches an open one in its
// workspace (R414), so a test that files several tickets gives each its own.
var titles = []string{
	"Checkout flow: wrong total",
	"Receipt omits gift card id",
	"Refund email shows no date",
	"Search misses colour words",
	"Cart badge count is behind",
	"Tax rounding on split bill",
	"Coupon field rejects space",
	"Wishlist loses saved items",
	"Shipping quote is too slow",
	"Invoice PDF cuts last line",
	"Login form hides the error",
	"Stock levels turn negative",
	"Address book drops a value",
	"Order history sorted badly",
	"Online payment taken twice",
	"Hero image blurs on phones",
	"Wrapping option is missing",
	"Currency change clears bag",
	"Password reset link lapses",
	"Product photos load slowly",
	"Review stars drawn as text",
	"Footer links open new tabs",
	"Newsletter signups crashed",
	"Delivery slot picker stuck",
	"Return label printed blank",
	"Loyalty points never added",
	"Size chart table overflows",
	"Store locator map is empty",
	"Basket merge after sign in",
	"Sale banner covers the nav",
}

// Title is the nth distinct title, from 0. Past the list it numbers the
// case with six digits, which the find check's terms keep.
func Title(n int) string {
	if n < len(titles) {
		return titles[n]
	}
	return fmt.Sprintf("Checkout flow: case %d", 100000+n)
}

var (
	titlesMu   sync.Mutex
	titlesNext = map[testing.TB]int{}
)

// NextTitle is the next distinct title for t: "Checkout flow: wrong total"
// first, then the others in turn, for helpers that file a ticket with a
// default title.
func NextTitle(t testing.TB) string {
	titlesMu.Lock()
	defer titlesMu.Unlock()
	n, ok := titlesNext[t]
	if !ok {
		t.Cleanup(func() {
			titlesMu.Lock()
			defer titlesMu.Unlock()
			delete(titlesNext, t)
		})
	}
	titlesNext[t] = n + 1
	return Title(n)
}
