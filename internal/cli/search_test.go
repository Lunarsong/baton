package cli_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
)

// baton search sends search.query its words, however the shell cut them,
// with the workspace, status, limit and cursor its flags give, and prints
// each ticket (key, state, title), then where the words are, by whom and
// when, and the sentence. It says in words that there is more and how to get
// it, that the server's texts are not whole yet, and that nothing was found,
// which exits 0; while they are not whole it never says that no ticket has
// the words. With no word, or flags that contradict, it sends nothing.
func TestSearch(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_cr_01JA6Z3E4M7Q8R2S5T6V7W8X9Y_CODE", "--host-label", "box-a")
	answer := func(reply api.SearchQueryOut) {
		srv.mu.Lock()
		defer srv.mu.Unlock()
		srv.answer = func(w http.ResponseWriter, _ seen) { writeJSON(w, http.StatusOK, reply) }
	}
	search := func(args ...string) string {
		t.Helper()
		return mustRun(t, append([]string{"--config-dir", cfg, "--json=false", "search"}, args...)...).stdout
	}
	body := func(want string) {
		t.Helper()
		if got := srv.last(t); got.Method != "POST" || got.Path != "/v1/search" || string(got.Body) != want {
			t.Errorf("sent %s %s %s; want POST /v1/search %s", got.Method, got.Path, got.Body, want)
		}
	}
	prints := func(got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("stdout:\n%s\nwant:\n%s", got, want)
		}
	}

	rows := []api.SearchRow{
		{Key: "PA-42", Title: "Gift card total", State: "in-progress", In: api.SearchInTitle},
		{Key: "PA-3", Title: "Checkout rework", State: "wont-fix", ClosedAs: "closed", In: "entry", ID: "e_1", Type: "finding", EntryState: "superseded",
			By: "impl-1", At: 1766566800000, Text: "The total is wrong when the gift card comes first."},
		{Key: "PA-108", Title: "Balance", State: "done", ClosedAs: "done", In: "next step", Text: "Try a gift card's total."},
	}
	shown := "PA-42   in-progress  Gift card total\n" +
		"        title\n" +
		"PA-3    wont-fix (closed)  Checkout rework\n" +
		"        superseded finding entry by impl-1, 2025-12-24 09:00 UTC: The total is wrong when the gift card comes first.\n" +
		"PA-108  done  Balance\n" +
		"        next step: Try a gift card's total.\n"
	const filling = "The server still prepares its texts for searching after an upgrade, so a ticket that has the words may be missing: search again in some minutes.\n"

	answer(api.SearchQueryOut{Rows: rows})
	prints(search("gift", "card total"), shown)
	body(`{"words":"gift card total"}`)

	answer(api.SearchQueryOut{Rows: rows, NextCursor: "eyJvIjozfQ", Filling: true})
	prints(search("gift card total", "--ws", "PA", "--closed", "--limit", "3"),
		shown+"More tickets have these words. For the next ones, run the same search with --cursor eyJvIjozfQ\n"+filling)
	body(`{"words":"gift card total","ws":"PA","status":"closed","limit":3}`)
	r := mustRun(t, "--config-dir", cfg, "--json", "search", "gift", "--open", "--cursor", "eyJvIjozfQ")
	body(`{"words":"gift","status":"open","cursor":"eyJvIjozfQ"}`)
	var out api.SearchQueryOut
	if decode(t, r.stdout, &out); len(out.Rows) != 3 || out.NextCursor == "" || !out.Filling || out.Rows[1] != rows[1] {
		t.Errorf("--json printed %s; want the answer whole", r.stdout)
	}

	answer(api.SearchQueryOut{Rows: []api.SearchRow{}})
	prints(search("gift"), "no ticket in your workspaces has all of these words\n")
	prints(search("gift", "card", "--ws", "PA", "--open"), "no open ticket in PA has all of these words; try fewer of them, since a ticket must have each\n")
	answer(api.SearchQueryOut{Rows: []api.SearchRow{}, Filling: true})
	prints(search("gift"), "nothing found yet\n"+filling)

	before := len(srv.requests())
	for _, args := range [][]string{
		{"search"},
		{"search", " ", ""},
		{"search", "gift", "--ws", "pa"},
		{"search", "gift", "--open", "--closed"},
	} {
		if r := run(t, append([]string{"--config-dir", cfg}, args...)...); r.code != 2 || !strings.Contains(r.stderr, "Fix: ") {
			t.Errorf("baton %s: exit %d, %q; want exit 2 with a fix", strings.Join(args, " "), r.code, r.stderr)
		}
	}
	if n := len(srv.requests()); n != before {
		t.Errorf("%d requests sent; want none", n-before)
	}
}
