package secevent_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/clock"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestMeSignins: me.signins lists the caller's own sign-ins and refused
// sign-ins, each refused one saying whether its address was new to the
// account; it pages 50 rows with the minute and count cursor, never
// repeating or skipping a row, and keeps 90 days (signins_own,
// signins_new, sec_list_cursor).
func TestMeSignins(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.NewReal(t, engine)
		pat := w.Human("pat", apitest.Member, apitest.PA)
		login := func(from, handle, pw string, status int) {
			r := w.Anonymous().From(from).Call("auth.login", nil, map[string]any{"handle": handle, "password": pw})
			if status == http.StatusOK {
				r.WantStatus(t, status)
			} else {
				r.WantProblem(t, status, "unauthenticated")
			}
		}
		login("198.51.100.30", "lead", w.Lead().Password, http.StatusOK)
		for i := 0; i < 2; i++ {
			login("198.51.100.30", "lead", "not the password", 401)
		}
		for i := 0; i < 3; i++ {
			login("198.51.100.40", "lead", "not the password", 401)
		}
		login("198.51.100.50", "pat", "not the password", 401)
		w.RunJob(t, "secevent.flush")

		read := func(c *apitest.Client, after int64) api.MeSigninsOut {
			var out api.MeSigninsOut
			q := apitest.P{}
			if after != 0 {
				q["after"] = strconv.FormatInt(after, 10)
			}
			c.Call("me.signins", q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out
		}
		type key struct {
			result, address string
			count           int
			fresh           bool
		}
		got := map[key]int{}
		first := read(w.Lead(), 0).Signins
		for _, r := range first {
			if r.Client != "web" {
				t.Errorf("row %+v: client %q, want web", r, r.Client)
			}
			got[key{r.Result, r.Address, r.Count, r.New}]++
		}
		for _, k := range []key{{"signed_in", "198.51.100.30", 1, false}, {"failed", "198.51.100.30", 2, false}, {"failed", "198.51.100.40", 3, true}} {
			if got[k] != 1 {
				t.Errorf("lead's sign-in activity %+v; want one row %+v", got, k)
			}
		}
		for k := range got {
			if k.address == "198.51.100.50" {
				t.Errorf("lead's sign-in activity lists pat's failed sign-in: %+v", got)
			}
		}
		var patFailed []api.SignIn
		for _, r := range read(pat, 0).Signins {
			if r.Result == "failed" {
				patFailed = append(patFailed, r)
			}
		}
		if len(patFailed) != 1 || patFailed[0].Address != "198.51.100.50" || !patFailed[0].New {
			t.Errorf("pat's failed sign-ins %+v; want one, from a new address", patFailed)
		}

		// 60 more refused sign-ins over two minutes, and one past 90 days.
		lead := w.ActorID(apitest.LeadHandle)
		now := w.Clock.NowMs()
		m3 := now - now%60000 - 3_600_000
		insert := func(minute int64, n int) {
			addr := "203.0.113." + strconv.Itoa(n)
			if _, err := w.Store().W.ExecContext(context.Background(), `INSERT INTO security_event
				(id, minute, bucket, credential_id, actor_id, address, code, rule_id, operation, count, first_at, last_at)
				VALUES (?, ?, ?, '', ?, ?, 'unauthenticated', '', 'auth.login', 1, ?, ?)`,
				clock.NewID(clock.SecurityEventPrefix), minute, strconv.FormatInt(minute, 10)+"|handle:lead|"+addr+"|unauthenticated||auth.login|",
				lead, addr, minute, minute); err != nil {
				t.Fatal(err)
			}
		}
		for i := 1; i <= 60; i++ {
			insert(m3-int64(i%2)*60000, i)
		}
		insert(now-91*24*3_600_000, 200)
		seen, pages := map[string]bool{}, 0
		for after := int64(0); ; pages++ {
			out := read(w.Lead(), after)
			if len(out.Signins) > 50 {
				t.Fatalf("a page of %d rows, want at most 50", len(out.Signins))
			}
			for _, r := range out.Signins {
				k := r.Result + "|" + r.Address + "|" + strconv.FormatInt(r.Minute, 10)
				if seen[k] {
					t.Errorf("row %s repeated on page %d", k, pages+1)
				}
				seen[k] = true
				if r.Address == "203.0.113.200" {
					t.Errorf("a row past 90 days is listed: %+v", r)
				}
			}
			if after = out.NextAfter; after == 0 {
				break
			}
		}
		if want := len(first) + 60; len(seen) != want || pages != 1 {
			t.Errorf("%d rows over %d pages; want %d rows over 2 pages", len(seen), pages+1, want)
		}
	})
}
