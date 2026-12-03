package cli_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/similar"
)

// trace is a raw Go panic as a developer's build prints it: absolute
// paths under a home directory, so a user name, a goroutine number,
// addresses and line numbers.
const trace = "panic: runtime error: index out of range [3] with length 3\n\n" +
	"goroutine 17 [running]:\n" +
	"shop/checkout.applyGiftCard(0xc000123450, 0x3)\n" +
	"\t/home/alice/shop/checkout/totals.go:88 +0x1d4\n" +
	"shop/checkout.Total(...)\n" +
	"\t/home/alice/shop/checkout/totals.go:41\n" +
	"net/http.HandlerFunc.ServeHTTP(0xc0001a2b40, {0x9c3f20, 0xc0002b6000}, 0xc000184200)\n" +
	"\t/usr/local/go/src/net/http/server.go:2136 +0x29\n"

// private is what the trace holds that never leaves the host.
var private = []string{"/home/alice", "alice", "/usr/local/go", "goroutine 17", "0xc000123450", "totals.go:88"}

// A raw trace never leaves the host (find-step plan, section 4):
// --error-file, on baton call and on baton similar, reads the file here and
// sends only what similar.Fingerprint, the function the server runs, makes
// of it: the signature and fingerprint in ticket.create's and
// ticket.update's signals.error, the signature as ticket.similar's error.
// Checked at the HTTP layer, on the bytes the server received. An
// operation with no place for it is refused, and nothing is sent. Guard
// error_file_local.
func TestErrorFileLocal(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_cr_01JA6Z3E4M7Q8R2S5T6V7W8X9Y_CODE", "--host-label", "box-a")
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	file := filepath.Join(t.TempDir(), "trace.txt")
	if err := os.WriteFile(file, []byte(trace), 0o600); err != nil {
		t.Fatal(err)
	}
	sig, fp := similar.Fingerprint(trace)
	// The positive control: an empty signature would make the checks
	// below pass on a body that carries none.
	if sig == "" || len(fp) != 16 {
		t.Fatalf("similar.Fingerprint made signature %q and fingerprint %q of a Go panic; want both, the fingerprint 16 hex characters", sig, fp)
	}

	// sent checks what the server received and returns its body.
	sent := func(t *testing.T, method, path string) map[string]json.RawMessage {
		t.Helper()
		got := srv.last(t)
		if got.Method != method || got.Path != path {
			t.Fatalf("sent %s %s; want %s %s", got.Method, got.Path, method, path)
		}
		for _, s := range private {
			if strings.Contains(string(got.Body), s) {
				t.Fatalf("the body sent holds %q from the raw trace: %s", s, got.Body)
			}
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(got.Body, &body); err != nil {
			t.Fatalf("body %s: %v", got.Body, err)
		}
		return body
	}
	// signals checks signals.error against the client's fingerprint, and
	// that the body's own signals are kept beside it.
	signals := func(t *testing.T, body map[string]json.RawMessage, paths []string) {
		t.Helper()
		var s api.Signals
		if err := json.Unmarshal(body["signals"], &s); err != nil || s.Error == nil {
			t.Fatalf("signals %s: no error sent (%v)", body["signals"], err)
		}
		if s.Error.Signature != sig || s.Error.Fingerprint != fp {
			t.Fatalf("signals.error %+v; want the client's signature %q and fingerprint %q", *s.Error, sig, fp)
		}
		if strings.Join(s.Paths, ",") != strings.Join(paths, ",") {
			t.Fatalf("signals.paths %q; want the body's %q", s.Paths, paths)
		}
	}

	t.Run("ticket.create", func(t *testing.T) {
		mustRun(t, "--config-dir", cfg, "call", "ticket.create", "ws=PA", "--error-file", file,
			"--body", `{"title":"Gift card total panics","signals":{"paths":["checkout/totals.go"]}}`)
		body := sent(t, "POST", "/v1/workspaces/PA/tickets")
		signals(t, body, []string{"checkout/totals.go"})
		if string(body["title"]) != `"Gift card total panics"` {
			t.Fatalf("title %s; want the body's", body["title"])
		}
	})
	t.Run("ticket.update", func(t *testing.T) {
		mustRun(t, "--config-dir", cfg, "call", "ticket.update", "key=PA-7", "--error-file", file, "--body", `{"expected_version":3}`)
		body := sent(t, "PATCH", "/v1/tickets/PA-7")
		signals(t, body, nil)
		if string(body["expected_version"]) != "3" {
			t.Fatalf("expected_version %s; want the body's", body["expected_version"])
		}
	})
	t.Run("ticket.similar", func(t *testing.T) {
		mustRun(t, "--config-dir", cfg, "call", "ticket.similar", "ws=PA", "--error-file", file, "--body", `{"text":"gift card total"}`)
		var q api.SimilarQuery
		raw, _ := json.Marshal(sent(t, "POST", "/v1/workspaces/PA/similar"))
		if err := json.Unmarshal(raw, &q); err != nil || q.Error != sig || q.Text != "gift card total" {
			t.Fatalf("query %s (%v); want error %q, the client's signature, and the body's text", raw, err, sig)
		}
	})
	t.Run("baton similar", func(t *testing.T) {
		mustRun(t, "--config-dir", cfg, "similar", "--workspace", "PA", "--text", "gift card total", "--error-file", file)
		var q api.SimilarQuery
		raw, _ := json.Marshal(sent(t, "POST", "/v1/workspaces/PA/similar"))
		if err := json.Unmarshal(raw, &q); err != nil || q.Error != sig || q.Text != "gift card total" {
			t.Fatalf("query %s (%v); want error %q, the client's signature, and the text", raw, err, sig)
		}
	})
	t.Run("no place for it", func(t *testing.T) {
		before := len(srv.requests())
		// An error file of blank lines has no signature: refused, not sent empty.
		blank := filepath.Join(t.TempDir(), "blank.txt")
		if err := os.WriteFile(blank, []byte(" \n\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{
			{"similar", "--workspace", "PA", "--error-file", blank},
			{"call", "ticket.create", "ws=PA", "--error-file", blank, "--body", `{"title":"Gift card"}`},
			{"call", "ticket.get", "key=PA-7", "--error-file", file},
			{"call", "ticket.create", "ws=PA", "--error-file", file, "--body", `{"title":"Gift card","signals":{"error":{"fingerprint":"9f2c41d0a7b3e811"}}}`},
			{"call", "ticket.similar", "ws=PA", "--error-file", file, "--body", `{"error":"9f2c41d0a7b3e811"}`},
			{"call", "ticket.create", "ws=PA", "--error-file", filepath.Join(t.TempDir(), "missing.txt"), "--body", `{"title":"Gift card"}`},
		} {
			if r := run(t, append([]string{"--config-dir", cfg}, args...)...); r.code == 0 {
				t.Errorf("baton %s: exit 0; want a refusal", strings.Join(args, " "))
			}
		}
		if n := len(srv.requests()); n != before {
			t.Fatalf("%d requests sent; want none", n-before)
		}
	})
}

// baton similar sends ticket.similar to the workspace --workspace names,
// or --for's ticket's, with the query its flags give, and prints each row
// (key, score, state, kind when not a ticket, title), its reasons and how
// it was judged; --json prints the answer whole. With no workspace, or
// nothing to rank against, it refuses and sends nothing.
func TestSimilar(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_cr_01JA6Z3E4M7Q8R2S5T6V7W8X9Y_CODE", "--host-label", "box-a")
	reply := api.TicketSimilarOut{AsOfSeq: 812, Rows: []api.SimilarRow{
		{Key: "PA-42", Title: "Checkout flow: wrong total with a gift card", State: "in-progress", Type: "bug", Kind: api.SimilarKindTicket,
			Score: 91, Why: []string{"same error fingerprint", "path checkout/totals.go"}},
		{Key: "PA-3", Title: "Checkout rework", State: "done", Type: "arc", Kind: api.SimilarKindArc, Score: 48,
			Why: []string{"path checkout/totals.go"}, ClosedAs: "done"},
		{Key: "PA-108", Title: "Gift card balance rounds down", State: "wont-fix", Type: "bug", Kind: api.SimilarKindTicket, Score: 41,
			ClosedAs: "closed", Judged: "distinct, impl-2"},
	}}
	answer := func(reply api.TicketSimilarOut) {
		srv.mu.Lock()
		defer srv.mu.Unlock()
		srv.answer = func(w http.ResponseWriter, _ seen) { writeJSON(w, http.StatusOK, reply) }
	}
	answer(reply)

	r := mustRun(t, "--config-dir", cfg, "--json=false", "similar", "--for", "PA-7", "--text", "gift card", "--path", "checkout/totals.go",
		"--path", "checkout/cart.go", "--test", "TestCheckoutTotals", "--commit", "4e1f0a2", "--label", "checkout", "--state", "all", "--limit", "5")
	got := srv.last(t)
	if got.Method != "POST" || got.Path != "/v1/workspaces/PA/similar" {
		t.Fatalf("sent %s %s; want POST /v1/workspaces/PA/similar", got.Method, got.Path)
	}
	want := `{"text":"gift card","paths":["checkout/totals.go","checkout/cart.go"],"tests":["TestCheckoutTotals"],"commits":["4e1f0a2"],` +
		`"labels":["checkout"],"for":"PA-7","state":"all","limit":5}`
	if string(got.Body) != want {
		t.Fatalf("body %s\nwant %s", got.Body, want)
	}
	wantOut := "PA-42   91  in-progress  Checkout flow: wrong total with a gift card\n" +
		"        same error fingerprint; path checkout/totals.go\n" +
		"PA-3    48  done, arc  Checkout rework\n" +
		"        path checkout/totals.go\n" +
		"PA-108  41  wont-fix (closed)  Gift card balance rounds down\n" +
		"        judged distinct, impl-2\n"
	if r.stdout != wantOut {
		t.Fatalf("stdout:\n%s\nwant:\n%s", r.stdout, wantOut)
	}

	r = mustRun(t, "--config-dir", cfg, "--json", "similar", "--workspace", "PA", "--text", "gift card")
	var out api.TicketSimilarOut
	if decode(t, r.stdout, &out); out.AsOfSeq != 812 || len(out.Rows) != 3 {
		t.Fatalf("--json printed %s; want the answer whole", r.stdout)
	}
	if got := srv.last(t); string(got.Body) != `{"text":"gift card"}` {
		t.Fatalf("body %s; want the text alone", got.Body)
	}

	answer(api.TicketSimilarOut{AsOfSeq: 812, Rows: []api.SimilarRow{}})
	if r := mustRun(t, "--config-dir", cfg, "--json=false", "similar", "--workspace", "PA", "--text", "gift card"); r.stdout != "nothing similar among PA's open tickets\n" {
		t.Fatalf("no rows printed %q", r.stdout)
	}

	before := len(srv.requests())
	for _, args := range [][]string{
		{"similar", "--text", "gift card"},
		{"similar", "--workspace", "PA"},
		{"similar", "--workspace", "QA", "--for", "PA-7"},
		{"similar", "--for", "pa-7"},
		{"similar", "--workspace", "PA", "--text", "gift card", "PA-7"},
	} {
		if r := run(t, append([]string{"--config-dir", cfg}, args...)...); r.code == 0 {
			t.Errorf("baton %s: exit 0; want a refusal", strings.Join(args, " "))
		}
	}
	if n := len(srv.requests()); n != before {
		t.Fatalf("%d requests sent; want none", n-before)
	}
}
