package similar_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"baton/internal/similar"
)

// TestTerms (appendix B): NFKC, case folding, identifiers split with the
// whole kept, the stop list, short numbers dropped, character pairs where
// a script has no spaces. Engine-agnostic. Guard terms_split.
func TestTerms(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"applyGiftCard", "apply gift card applygiftcard"},
		{"ＨＴＴＰServer timeout", "http server httpserver timeout"},
		{"Straße", "strasse"},
		{"gift_card_total", "gift card total gift_card_total"},
		{"The order 12 of 12345 is NOT paid", "order 12345 not paid"},
		{"v2 checkout", "v2 checkout"},
		{"注文合計", "注文 文合 合計"},
		{"x", ""},
	} {
		if got := strings.Join(similar.Terms(c.in), " "); got != c.want {
			t.Errorf("Terms(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestFingerprintStable (appendix B; design section 3): two reports of one
// failure fingerprint alike whatever their line numbers, addresses,
// goroutines, timings, ids and absolute paths; a signature fingerprints to
// itself; library frames are skipped; the corpus's fingerprint pairs each
// share one, and no other two of its errors do. Engine-agnostic. Guard
// fp_normalise.
func TestFingerprintStable(t *testing.T) {
	same := [][2]string{
		{"panic: jobs: duplicate job id 1425\n\ngoroutine 399 [running]:\nshop/jobs.(*Runner).run(0x14000019c46, 0x12)\n\tshop/jobs/runner.go:230 +0x38e\nnet/http.HandlerFunc.ServeHTTP(0x5d3)\n\tnet/http/server.go:2220 +0x38\n",
			"panic: jobs: duplicate job id 77\n\ngoroutine 12 [running]:\nshop/jobs.(*Runner).run(0x1400aa, 0x3)\n\tshop/jobs/runner.go:231 +0x1\nnet/http.HandlerFunc.ServeHTTP(0x1)\n\tnet/http/server.go:2221 +0x2\n"},
		{"--- FAIL: TestProductExport (0.80s)\n    --- FAIL: TestProductExport/variants (0.01s)\n        products_test.go:82: rows = 8, want 2180 with variants\nFAIL\nFAIL\tshop/exports\t0.824s\n",
			"--- FAIL: TestProductExport (1.20s)\n        products_test.go:90: rows = 3, want 17 with variants\nFAIL\nFAIL\tshop/exports\t1.301s\n"},
		{"2026-09-04T23:39:34Z ERROR web: order 4f3a9c2e81 retry blocked after 3 tries",
			"2026-10-01T08:00:00Z ERROR web: order 99b1d0e7aa retry blocked after 12 tries"},
		{"open /home/dev1/src/shop/config.yaml: no such file (request 5b0e8c1a-1f2d-4e3c-9a8b-7c6d5e4f3a2b)",
			`open C:\Users\dev2\shop\config.yaml: no such file (request 0d9e8f7a-6b5c-4d3e-8f1a-2b3c4d5e6f70)`},
		{"Traceback (most recent call last):\n  File \"/srv/app/shop/cart.py\", line 41, in total\n  File \"/usr/lib/python3/site-packages/lib/x.py\", line 9, in f\nValueError: bad amount '12.50' at 0x7f00aa\n",
			"Traceback (most recent call last):\n  File \"/opt/other/shop/cart.py\", line 44, in total\n  File \"/usr/lib/python3/site-packages/lib/x.py\", line 10, in f\nValueError: bad amount '3' at 0x7f11bb\n"},
		{"TypeError: cannot read 'total' of undefined\n    at applyGiftCard (src/cart/totals.js:12:5)\n    at run (node_modules/lib/index.js:1:1)\n",
			"TypeError: cannot read 'sum' of undefined\n    at applyGiftCard (src/cart/totals.js:40:9)\n    at run (node_modules/lib/index.js:3:3)\n"},
	}
	local := regexp.MustCompile(`/home/|\\Users\\|/srv/|/opt/|0x[0-9a-f]|\d`)
	for i, p := range same {
		s1, f1 := similar.Fingerprint(p[0])
		s2, f2 := similar.Fingerprint(p[1])
		if f1 == "" || f1 != f2 || s1 != s2 {
			t.Errorf("case %d: two reports of one failure fingerprint apart:\n  %q %s\n  %q %s", i, s1, f1, s2, f2)
		}
		if m := local.FindString(s1); m != "" {
			t.Errorf("case %d: signature %q keeps %q", i, s1, m)
		}
		if s, f := similar.Fingerprint(s1); s != s1 || f != f1 {
			t.Errorf("case %d: the signature %q fingerprints to %q %s, not itself (%s)", i, s1, s, f, f1)
		}
		if strings.Contains(s1, "site-packages") || strings.Contains(s1, "index.js") || strings.Contains(s1, "server.go") {
			t.Errorf("case %d: signature %q keeps a library frame", i, s1)
		}
	}
	if s, _ := similar.Fingerprint(same[0][0]); s != "panic: jobs: duplicate job id <n> | (*Runner).run runner.go" {
		t.Errorf("the panic's signature is %q", s)
	}
	if s, _ := similar.Fingerprint(same[1][0]); s != "FAIL TestProductExport: rows = <n>, want <n> with variants | TestProductExport products_test.go" {
		t.Errorf("the test failure's signature is %q", s)
	}
	if s, f := similar.Fingerprint(" \n\t"); s != "" || f != "" {
		t.Errorf("an empty trace gives %q %q", s, f)
	}

	// The corpus (appendix C): its fingerprint pairs share one, and no
	// other two of its errors do.
	c := loadCorpus(t)
	byID := map[string]string{}
	owner := map[string][]string{}
	for _, tk := range c.Tickets {
		if tk.Error == "" {
			continue
		}
		_, fp := similar.Fingerprint(tk.Error)
		byID[tk.ID] = fp
		owner[fp] = append(owner[fp], tk.ID)
	}
	paired := map[string]bool{}
	for _, p := range c.Pairs {
		if p.Basis != basisFingerprint {
			continue
		}
		paired[pairKey(p.A, p.B)] = true
		if byID[p.A] == "" || byID[p.A] != byID[p.B] {
			t.Errorf("the pair %s-%s (%s) fingerprints apart: %s, %s", p.A, p.B, p.Why, byID[p.A], byID[p.B])
		}
	}
	for fp, ids := range owner {
		slices.Sort(ids)
		if len(ids) > 2 || (len(ids) == 2 && !paired[pairKey(ids[0], ids[1])]) {
			t.Errorf("unpaired errors share fingerprint %s: %v", fp, ids)
		}
	}
}
