package feed_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/store"
	"baton/internal/testenv"
)

// The feed's response budgets (appendix C2; plan section 9's golden-size
// tests): an empty long-poll is at most 100 bytes, and a page of 50 compact
// events at most 16 KB. Compact events carry no free text, so their size
// turns on the identity values each actor records (C1: handle, host label
// and role label up to 40 characters; a workspace key up to 10).
const (
	emptyPollBudget = 100
	pageBudget      = 16 * 1024
)

func TestFeedSizes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		t.Run("empty_long_poll", func(t *testing.T) {
			a := f.agent("impl-1", "box-a", "implementer")
			a.create("PA", "Checkout flow")
			head := f.head("PA")
			status, _, body := a.get(fmt.Sprintf("/v1/workspaces/PA/events?after=%d&wait=1", head))
			if status != http.StatusOK || len(body) > emptyPollBudget {
				t.Fatalf("%d, %d bytes: %s", status, len(body), body)
			}
			// The same reply when the stream is 99,999,999 events long.
			var p api.EventReadOut
			if err := json.Unmarshal(body, &p); err != nil {
				t.Fatal(err)
			}
			p.NextAfter, p.HeadSeq = 99_999_999, 99_999_999
			if n := len(encode(t, p)); n > emptyPollBudget {
				t.Fatalf("an empty long-poll at sequence 99,999,999 is %d bytes", n)
			}
			t.Logf("an empty long-poll is %d bytes", len(body))
		})
		t.Run("page_of_50", func(t *testing.T) {
			a := f.agent("impl-2", "box-b", "implementer", "PB")
			key := a.create("PB", "Checkout flow")
			after := f.head("PB")
			for i := 0; i < 50; i++ {
				a.update(key, fmt.Sprintf("Checkout flow, take %d", i))
			}
			n := pageBytes(t, a, "PB", after)
			if n > pageBudget {
				t.Fatalf("a page of 50 compact events is %d bytes, over %d", n, pageBudget)
			}
			t.Logf("a page of 50 compact events is %d bytes", n)
		})
	})
}

// At every identity limit at once (a 40-character handle, role label and
// host label, in a workspace with a 10-character key) a compact event is
// about 405 bytes, so 50 of them, 20,270 bytes, pass C2's 16 KB. A page
// stops at 16 KB as well as at its limit (slice 1 ruling R14): it says
// has_more, its next_after is the last event it holds, and the next page
// carries on from there, so paging reaches the head with every event once,
// in order.
func TestFeedPageAtIdentityLimits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		const wsKey = "ABCDEFGHIJ"
		now := f.clock.NowMs()
		f.exec(`INSERT INTO workspace (id, key, name, config, next_ticket_no, created_at, created_by, updated_at, updated_by)
			VALUES (3, ?, 'Project limits', '{}', 100000, ?, 'system', ?, 'system')`, wsKey, now, now)
		f.exec("UPDATE instance SET next_workspace_id = 4 WHERE id = 1")
		f.ws[wsKey] = 3
		handle := "a" + strings.Repeat("g", 39)
		role := "R" + strings.Repeat("r", 39)
		host := "H" + strings.Repeat("h", 39)
		a := f.agent(handle, host, role, wsKey)
		key := a.create(wsKey, "Checkout flow")
		after := f.head(wsKey)
		for i := 0; i < 50; i++ {
			a.update(key, fmt.Sprintf("Checkout flow, take %d", i))
		}
		head := f.head(wsKey)
		var got []int64
		pages := 0
		for cursor := after; ; pages++ {
			status, _, body := a.get(fmt.Sprintf("/v1/workspaces/%s/events?after=%d&limit=50", wsKey, cursor))
			var p api.EventReadOut
			if status != http.StatusOK || json.Unmarshal(body, &p) != nil || len(p.Events) == 0 {
				t.Fatalf("page %d after %d: %d: %.300s", pages, cursor, status, body)
			}
			if n := len(body); n > pageBudget {
				t.Fatalf("page %d: %d compact events at the identity limits are %d bytes, over %d", pages, len(p.Events), n, pageBudget)
			}
			got = append(got, seqs(&p)...)
			if last := p.Events[len(p.Events)-1].Seq; p.HasMore && p.NextAfter != last {
				t.Fatalf("page %d says has_more with next_after %d, not its last event %d", pages, p.NextAfter, last)
			}
			if pages == 0 && (!p.HasMore || len(p.Events) == 50) {
				t.Fatalf("the first page holds %d of 50 events and has_more %v: it should stop at the byte budget", len(p.Events), p.HasMore)
			}
			cursor = p.NextAfter
			if !p.HasMore {
				break
			}
		}
		if len(got) != 50 || got[0] != after+1 || got[49] != head {
			t.Fatalf("paging read %d events, %v, want the 50 from %d to %d", len(got), got, after+1, head)
		}
		for i := 1; i < len(got); i++ {
			if got[i] != got[i-1]+1 {
				t.Fatalf("paging skipped or repeated an event: %v", got)
			}
		}
		t.Logf("50 compact events at every identity limit came in %d pages of at most %d bytes", pages+1, pageBudget)
	})
}

// pageBytes reads the 50 events after after in ws over HTTP, as w, and
// returns the body's size.
func pageBytes(t *testing.T, w *who, ws string, after int64) int {
	t.Helper()
	status, _, body := w.get(fmt.Sprintf("/v1/workspaces/%s/events?after=%d&limit=50", ws, after))
	var p api.EventReadOut
	if status != http.StatusOK || json.Unmarshal(body, &p) != nil || len(p.Events) != 50 {
		t.Fatalf("%d: %.300s", status, body)
	}
	return len(body)
}

// encode is the HTTP layer's encoding of a reply: compact JSON, HTML left
// unescaped, no trailing newline.
func encode(t *testing.T, v any) []byte {
	t.Helper()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
}
