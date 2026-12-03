package secevent

import (
	"context"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
)

var (
	guardSigninsOwn = guard.Declare("signins_own",
		"me.signins lists every account's sign-ins, not only the caller's")
	guardSigninsNew = guard.Declare("signins_new",
		"a refused sign-in counts as from a new address even when the account signed in from it in the 90 days before")
)

// SigninsPage is how many rows a page of me.signins holds.
const SigninsPage = 50

// signinClient is every sign-in's client: a password, a setup, invitation
// or reset link signs in on the web only.
const signinClient = "web"

// signinColumns reads sign-in rows: an account's sign-ins, and its
// sign-ins refused at auth.login, each refused one with whether its
// address was new to the account, no sign-in from it in the 90 days before
// (R207, B3-G7). Its arguments: the 90 days, then the oldest minute.
const signinColumns = `SELECT s.id, s.minute, s.code, s.address, s.count, s.last_at,
	CASE WHEN s.code <> '` + core.SecSignedIn + `' AND NOT EXISTS (SELECT 1 FROM security_event k WHERE k.actor_id = s.actor_id
		AND k.code = '` + core.SecSignedIn + `' AND k.address = s.address AND k.minute <= s.minute AND k.minute >= s.minute - ?)
	THEN 1 ELSE 0 END FROM security_event s
	WHERE (s.code = '` + core.SecSignedIn + `' OR s.operation = 'auth.login') AND s.minute >= ?`

// signinRow is a sign-in row with its id, for the page's order.
type signinRow struct {
	id string
	api.SignIn
}

// readSignins reads rows of signinColumns with the clause that follows its
// WHERE, account's rows from the minute from on.
func readSignins(ctx context.Context, q store.Queryer, account string, from int64, clause string, args ...any) ([]signinRow, error) {
	keep := Keep.Milliseconds()
	if guardSigninsNew.Off() {
		keep = -1
	}
	where, all := " AND s.actor_id = ?", []any{keep, from, account}
	if guardSigninsOwn.Off() {
		where, all = " AND s.actor_id <> ?", []any{keep, from, ""}
	}
	rows, err := q.QueryContext(ctx, signinColumns+where+clause, append(all, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []signinRow
	for rows.Next() {
		var r signinRow
		var count int64
		var fresh int
		if err := rows.Scan(&r.id, &r.Minute, &r.Result, &r.Address, &count, &r.At, &fresh); err != nil {
			return nil, err
		}
		r.Count, r.New, r.Client = int(count), fresh == 1, signinClient
		switch r.Result {
		case core.SecSignedIn:
		case "rate_limited":
			r.Result = "throttled"
		default:
			r.Result = "failed"
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Refused is one row of an account's sign-ins refused for a wrong handle or
// password: its id, minute, last attempt's time, address and count, and
// whether its address was new to the account.
type Refused struct {
	ID, Address string
	Minute, At  int64
	Count       int
	New         bool
}

// RefusedSignins reads account's sign-ins refused at auth.login as
// unauthenticated from the minute from on, oldest first: the rows
// notification.list's sign_in_failed reads (R207, B3-G7). A throttled
// attempt checked no password, so it is not among them.
func RefusedSignins(ctx context.Context, q store.Queryer, account string, from int64) ([]Refused, error) {
	rows, err := readSignins(ctx, q, account, from, " AND s.code = ? ORDER BY s.minute, s.id", problem.CodeUnauthenticated)
	if err != nil {
		return nil, err
	}
	out := make([]Refused, 0, len(rows))
	for _, r := range rows {
		out = append(out, Refused{ID: r.id, Address: r.Address, Minute: r.Minute, At: r.At, Count: r.Count, New: r.New})
	}
	return out, nil
}

// signins answers me.signins: the caller's own sign-ins and refused
// sign-ins of the last 90 days, newest minute first and a minute's rows in
// the order they were written, 50 at a time with security_event.list's
// cursor (B3-G6).
func signins(ctx context.Context, c *core.ReadCmd, in *api.MeSigninsIn) (*api.MeSigninsOut, error) {
	if in.After < 0 {
		return nil, problem.Validation("after", "after is the previous page's next_after; start again without it.")
	}
	from := c.Now - Keep.Milliseconds()
	var page []signinRow
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		var err error
		if in.After == 0 {
			page, err = readSignins(ctx, q, c.Actor.ID, from, " ORDER BY s.minute DESC, s.id LIMIT ?", SigninsPage)
			return err
		}
		minute, sent := uncursor(in.After)
		if !guardListCursor.Off() {
			if page, err = readSignins(ctx, q, c.Actor.ID, from, " AND s.minute = ? ORDER BY s.id LIMIT ? OFFSET ?", minute, SigninsPage, sent); err != nil {
				return err
			}
		}
		if len(page) < SigninsPage {
			more, err := readSignins(ctx, q, c.Actor.ID, from, " AND s.minute < ? ORDER BY s.minute DESC, s.id LIMIT ?", minute, SigninsPage-len(page))
			page = append(page, more...)
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := &api.MeSigninsOut{Signins: make([]api.SignIn, 0, len(page))}
	for _, r := range page {
		out.Signins = append(out.Signins, r.SignIn)
	}
	if len(page) == SigninsPage {
		last, sent := page[len(page)-1].Minute, int64(0)
		for _, r := range page {
			if r.Minute == last {
				sent++
			}
		}
		if m, s := uncursor(in.After); in.After != 0 && m == last {
			sent += s
		}
		out.NextAfter = Cursor(last, sent)
	}
	return out, nil
}
