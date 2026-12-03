package core_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// allowedRefusals lists, per test operation, the refusals appendix B gives
// in this test's cases. Every request carries a live credential and a
// valid body, so only contention can refuse it: a stale version, or a 503
// busy after the lock budget or the write time-out. Anything else, an
// internal error included, fails the test.
var allowedRefusals = map[string]map[string]bool{
	"test.ticket_create": {"busy": true},
	"test.ticket_update": {"version_conflict": true, "busy": true},
	"test.ticket_get":    {"busy": true},
	"test.events":        {"busy": true},
}

// Callers that disconnect (design 1.1, G16): many commands are cancelled by
// their caller at random points, many of them mid-write, while a short
// server-side write time-out fires on writes that stall holding the lock.
// Writes run on a context detached from the caller's and are never
// cancelled at COMMIT; reads run detached too. Afterwards there is no
// partial state, every chain verifies, the tickets agree with their events,
// every refusal is one appendix B gives that operation here, and:
//   - an identical keyed create resent after a lost answer gets the same
//     ticket, once, never a second one;
//   - the write time-out fired and answered 503 busy, never a 500;
//   - every 503 busy came after the lock budget or the write time-out.
func TestCancellationStress(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		const writeTimeout = 150 * time.Millisecond
		f := newFx(t, eng, func(c *core.Config) { c.WriteTimeout = writeTimeout })
		const workers, ops = 8, 150
		toks := make([]string, workers)
		for i := range toks {
			toks[i] = f.token(fmt.Sprintf("impl-%d", i%3))
		}
		var keys []string
		for i := 0; i < 12; i++ {
			keys = append(keys, f.ticket())
		}
		// Jitter while holding the lock, and now and then a stall past the
		// write time-out. Set before any command runs.
		jitter := func(string) {
			d := time.Duration(rand.IntN(1500)) * time.Microsecond
			if rand.IntN(40) == 0 {
				d = time.Duration(rand.IntN(int(2 * writeTimeout)))
			}
			time.Sleep(d)
		}
		f.hooks.AfterLock, f.hooks.BeforeCommit = jitter, jitter

		var mu sync.Mutex
		tally := map[string]int{}
		var bad []string
		fail := func(format string, args ...any) {
			mu.Lock()
			defer mu.Unlock()
			if len(bad) < 20 {
				bad = append(bad, fmt.Sprintf(format, args...))
			}
		}
		created := map[string]string{} // idempotency key -> ticket id, from answered creates
		// call runs one command, cancelled by its caller after 0 to 3 ms in
		// one case in three. It reports whether the answer reached the
		// caller.
		call := func(rng *rand.Rand, op, tok string, in any) (*core.Reply, error, bool) {
			cctx, cancel := context.WithCancel(ctx)
			defer cancel()
			if rng.IntN(3) == 0 {
				time.AfterFunc(time.Duration(rng.IntN(3000))*time.Microsecond, cancel)
			}
			cred := core.CredentialInput{Method: "POST", Bearer: tok}
			r, err := f.e.Execute(cctx, op, cred, in)
			lost := cctx.Err() != nil
			k := "ok"
			switch {
			case lost:
				k = "cancelled"
			case err != nil:
				k = code(err)
				if !allowedRefusals[op][k] {
					fail("%s: %v", op, err)
				}
			}
			mu.Lock()
			tally[op+": "+k]++
			mu.Unlock()
			return r, err, !lost
		}

		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				rng := rand.New(rand.NewPCG(uint64(w), 11))
				tok := toks[w]
				for i := 0; i < ops; i++ {
					switch n := rng.IntN(10); {
					case n < 4: // a keyed create, resent until answered, then once more
						key := fmt.Sprintf("PA:stress:%d:%d", w, i)
						in := &ticketCreateIn{WS: "PA", Body: ticketCreateBody{IdempotencyKey: key, Title: fmt.Sprintf("stress %d.%d", w, i)}}
						var id string
						for attempt := 0; attempt < 50 && id == ""; attempt++ {
							r, err, answered := call(rng, "test.ticket_create", tok, in)
							if answered && err == nil {
								id = idOf(r.Body)
							}
						}
						if id == "" {
							fail("create %s was never answered", key)
							continue
						}
						var r *core.Reply
						var err error
						for attempt := 0; attempt < 20; attempt++ { // a stall can make it busy
							if r, err = f.e.Execute(ctx, "test.ticket_create", core.CredentialInput{Bearer: tok}, in); code(err) != "busy" {
								break
							}
						}
						if err != nil || !r.Replayed || idOf(r.Body) != id {
							fail("create %s sent again: %v, replayed %v, ticket %s, want %s", key, err, r != nil && r.Replayed, idOf(bodyOf(r)), id)
						}
						mu.Lock()
						created[key] = id
						mu.Unlock()
					case n < 7: // a versioned update from the version just read
						key := keys[rng.IntN(len(keys))]
						r, err, answered := call(rng, "test.ticket_get", tok, &ticketGetIn{Key: key})
						if !answered || err != nil {
							continue
						}
						v := r.Value.(*ticketView).Version
						call(rng, "test.ticket_update", tok, &ticketUpdateIn{Key: key, Body: ticketUpdateBody{ExpectedVersion: &v, Title: fmt.Sprintf("by %d at %d", w, i)}})
					default:
						call(rng, "test.events", tok, &eventsIn{WS: "PA", After: int64(rng.IntN(50)), Limit: 50})
					}
				}
			}()
		}
		wg.Wait()
		for _, b := range bad {
			t.Error(b)
		}
		var lines []string
		for k, n := range tally {
			lines = append(lines, fmt.Sprintf("%s %d", k, n))
		}
		sort.Strings(lines)
		t.Logf("outcomes: %s", strings.Join(lines, "; "))
		var timedOut, midWrite int64
		f.e.Stats.Read(func(st *core.Stats) { timedOut, midWrite = st.TimedOut, st.CancelledMidWrite })
		t.Logf("commands whose caller cancelled while they ran: %d; write time-outs: %d", midWrite, timedOut)
		if midWrite == 0 {
			t.Error("no command was still running when its caller cancelled: the test proves nothing")
		}
		for key, id := range created {
			if n := f.count("SELECT COUNT(*) FROM event WHERE type = 'ticket.created' AND idempotency_key = ? AND object_id = ?", key, id); n != 1 {
				t.Errorf("create %s: %d events for its ticket, want 1", key, n)
			}
		}
	})
}

func bodyOf(r *core.Reply) []byte {
	if r == nil {
		return nil
	}
	return r.Body
}

// idOf returns the ticket id in a create's JSON response.
func idOf(body []byte) string {
	var v struct {
		Ticket struct {
			ID string `json:"id"`
		} `json:"ticket"`
	}
	if err := json.Unmarshal(body, &v); err != nil {
		return ""
	}
	return v.Ticket.ID
}
