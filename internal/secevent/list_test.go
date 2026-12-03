package secevent_test

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/clock"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSecurityEventList pages the stream as security_event holds it,
// newest minute first, a minute's rows in the order they were written:
// a bucket written between pages to the minute a page stopped in comes on
// a later page, and no row is repeated or skipped (sec_list_cursor). A
// failed sign-in names its attempted handle, another bucket its actor's
// handle; a member who is not an operator is refused.
func TestSecurityEventList(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		st := w.Store()
		w.Agent("impl-1", "box-a", "implementer")
		impl := w.ActorID("impl-1")
		const m1, m2, m3 = 1_800_000_000_000 - 120_000, 1_800_000_000_000 - 60_000, 1_800_000_000_000
		seq := 0
		insert := func(minute int64, who, actor string) string {
			seq++
			addr := "198.51.100." + strconv.Itoa(seq)
			bucket := fmt.Sprintf("%d|%s|%s|access_required|", minute, who, addr)
			if _, err := st.W.ExecContext(context.Background(), `INSERT INTO security_event
				(id, minute, bucket, credential_id, actor_id, address, code, rule_id, count, first_at, last_at)
				VALUES (?, ?, ?, '', ?, ?, 'access_required', '', ?, ?, ?)`,
				clock.NewID(clock.SecurityEventPrefix), minute, bucket, actor, addr, seq, minute, minute); err != nil {
				t.Fatal(err)
			}
			return addr
		}
		var want []string
		for _, m := range []int64{m3, m3, m3, m2, m2, m2, m2, m2, m1, m1} {
			want = append(want, insert(m, "handle:nobody", ""))
		}
		page := func(after int64) api.SecurityEventListOut {
			var out api.SecurityEventListOut
			q := apitest.P{"limit": "4"}
			if after != 0 {
				q["after"] = strconv.FormatInt(after, 10)
			}
			w.Lead().Call("security_event.list", q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out
		}
		var got []string
		first := page(0)
		for _, e := range first.Events {
			got = append(got, e.Address)
		}
		if e := first.Events[0]; e.Minute != m3 || e.Actor != "nobody" || e.Code != "access_required" || e.Count != 1 {
			t.Fatalf("the newest bucket reads %+v; want minute %d, actor nobody, count 1", e, int64(m3))
		}
		// Written between pages: one to the minute the first page stopped
		// in, which a later page brings, and one to a minute it passed.
		late := insert(m2, "cr_x", impl)
		insert(m3, "cr_y", impl)
		want = append(want[:8], append([]string{late}, want[8:]...)...)
		for after := first.NextAfter; after != 0; {
			p := page(after)
			for _, e := range p.Events {
				got = append(got, e.Address)
				if e.Address == late && e.Actor != "impl-1" {
					t.Errorf("the late bucket names %q; want impl-1", e.Actor)
				}
			}
			after = p.NextAfter
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("paged %v\nwant  %v", got, want)
		}
		w.Human("pat", apitest.Member, apitest.PA).Call("security_event.list", nil, nil).WantStatus(t, http.StatusForbidden)
	})
}

// TestSecurityEventOperation (R226 item 8, B2-G28): a row names the
// operation refused and its object, so it is worded "Tried to move PB-7".
func TestSecurityEventOperation(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		w.Agent("impl-1", "box-a", "implementer")
		const minute = 1_800_000_000_000
		if _, err := w.Store().W.ExecContext(context.Background(), `INSERT INTO security_event
			(id, minute, bucket, credential_id, actor_id, address, code, rule_id, operation, object, count, first_at, last_at)
			VALUES (?, ?, 'b', '', ?, '198.51.100.9', 'human_only', '', 'ticket.transition', 'PA-7', 1, ?, ?)`,
			clock.NewID(clock.SecurityEventPrefix), minute, w.ActorID("impl-1"), minute, minute); err != nil {
			t.Fatal(err)
		}
		var out struct {
			Events []map[string]any `json:"events"`
		}
		w.Lead().Call("security_event.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		if len(out.Events) != 1 || out.Events[0]["operation"] != "ticket.transition" || out.Events[0]["object"] != "PA-7" {
			t.Fatalf("security_event.list's row %v; want operation ticket.transition on PA-7", out.Events)
		}
	})
}
