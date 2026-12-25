package needs_test

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// randomID is an object's id, the one part of an answer a fake clock does
// not fix.
var randomID = regexp.MustCompile(`\b[a-z]+_[0-9A-HJKMNP-TV-Z]{26}\b`)

// heads is an answer's workspaces and how many events each holds, which
// counts how its world was made: seeded, or with the real operations
// (BATON_APITEST_REAL), which write more events and one more workspace.
var heads = regexp.MustCompile(`"heads":\{[^{}]*\}`)

// namedIDs is b with each id replaced by its order of first appearance and
// its heads left empty.
func namedIDs(b []byte) []byte {
	seen := map[string]string{}
	return randomID.ReplaceAllFunc(heads.ReplaceAll(b, []byte(`"heads":{}`)), func(id []byte) []byte {
		if seen[string(id)] == "" {
			seen[string(id)] = fmt.Sprintf("id-%d", len(seen)+1)
		}
		return []byte(seen[string(id)])
	})
}

// TestNeedsWithoutSince: a read that sends no since answers the bytes
// testdata/needs_without_since.txt holds, for an agent with a claim about
// to lapse, an answered decision, an answered question and a lost claim,
// and for a person: nothing since brings shows in it. BATON_GOLDEN=1
// writes the file.
func TestNeedsWithoutSince(t *testing.T) {
	file := filepath.Join("testdata", "needs_without_since.txt")
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		held, lost := w.ticket(apitest.PA, "Totals on the receipt"), w.ticket(apitest.PA, "Totals on the invoice")
		for _, key := range []string{held, lost} {
			w.move(w.lead, key, "ready", nil)
			w.impl.Call("claim.take", apitest.P{"key": key}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		}
		w.answer(w.lead, w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil))
		w.raise(w.lead, apitest.PA, "impl-1", nil)
		w.ask(w.lead, held, "impl-1")
		q := w.ask(w.impl, held, apitest.LeadHandle)
		w.lead.Call("entry.append", apitest.P{"key": held}, body{"idempotency_key": w.key("answer"), "type": "answer", "body": "The one with tax.",
			"fields": body{"target": q}}).WantStatus(t, http.StatusCreated)
		w.Advance(10 * time.Minute)
		w.impl.Call("claim.renew", nil, body{"tickets": []string{held}}).WantSuccess(t)
		w.Advance(12 * time.Minute)
		w.RunJob(t, "claim.reap")
		var got bytes.Buffer
		for _, c := range []struct {
			who string
			c   *apitest.Client
		}{{"agent", w.impl}, {"connection", w.impl.Connection()}, {"person", w.lead}} {
			for _, q := range []url.Values{nil, {"fields": {"counts"}}, {"section": {"check"}}, {"section": {"answer"}}} {
				own, _ := c.c.CallQuery("needs.get", nil, q, nil).WantStatus(t, http.StatusOK).OwnBytes()
				fmt.Fprintf(&got, "== %s ?%s\n%s\n", c.who, q.Encode(), bytes.TrimSpace(namedIDs(own)))
			}
		}
		if os.Getenv("BATON_GOLDEN") != "" {
			if err := os.MkdirAll("testdata", 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, got.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
			return
		}
		want, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Bytes(), want) {
			t.Errorf("needs.get without since answers\n%s\nwant\n%s", got.Bytes(), want)
		}
	})
}
