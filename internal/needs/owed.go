package needs

import (
	"context"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
)

// owedList is owed.list: what a party owes (dir=by), or what is owed to it
// (dir=to), in the workspaces the caller shares with it, overdue first,
// then the oldest; 20 rows by default, at most 200, and at most 8 KB a
// page.
func owedList(ctx context.Context, c *core.ReadCmd, in *api.OwedListIn) (*api.OwedListOut, error) {
	dir := api.OwedDir(in.Dir)
	if dir == "" {
		dir = api.OwedDirBy
	}
	after, err := decodeCursor(in.Cursor)
	if err != nil {
		return nil, err
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	out := &api.OwedListOut{Dir: string(dir), Rows: []api.OwedRow{}}
	err = c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		mine, err := scopeOf(ctx, q, c.Actor)
		if err != nil {
			return err
		}
		p, name, err := resolveParty(ctx, q, c.Actor, in.Party, mine)
		if err != nil {
			return err
		}
		out.Party = name
		read := dir
		if guardOwedLists.Off() {
			read = api.OwedDirBy
		}
		rows, err := owedRows(ctx, q, p, read, c.Now)
		if err != nil {
			return errorf("owed.list", err)
		}
		rows = filterRows(rows, in.Section, in.Workspace, in.Urgency)
		out.Total = len(rows)
		for i := range rows {
			fitRow(&rows[i])
		}
		page, next := pageRows(rows, keyOf, after, limit, func(rs []api.OwedRow, next string) int {
			o := *out
			o.Rows, o.NextCursor = rs, next
			return encodedPage(&o)
		}, core.PageBudget)
		out.Rows, out.NextCursor = page, next
		if out.Rows == nil {
			out.Rows = []api.OwedRow{}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// resolveParty reads owed.list's party: me, actor:<handle> or
// role:<label>, over the workspaces the caller shares with it. An actor
// the caller shares no workspace with is the 404 of an unknown handle.
func resolveParty(ctx context.Context, q store.Queryer, a *core.Actor, party string, mine []space) (api.Party, string, error) {
	kind, name := handleKey(party)
	switch kind {
	case "me":
		return partyOf(a, mine), a.Handle, nil
	case "role":
		p := partyOf(a, mine)
		p.Kind, p.Actor, p.Handle, p.Human, p.Role = "role", "", "", false, name
		return p, "role:" + name, nil
	case "actor":
		var id, k string
		err := q.QueryRowContext(ctx, "SELECT id, kind FROM actor WHERE handle = ?", name).Scan(&id, &k)
		if store.IsNoRows(err) {
			return api.Party{}, "", problem.NotFound("Actor " + name)
		}
		if err != nil {
			return api.Party{}, "", err
		}
		p := api.Party{Kind: "actor", Actor: id, Handle: name, Human: k == core.KindHuman}
		for _, s := range mine {
			var n int
			if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM membership WHERE workspace_id = ? AND actor_id = ?", s.id, id).Scan(&n); err != nil {
				return api.Party{}, "", err
			}
			if n > 0 {
				p.Workspaces = append(p.Workspaces, s.id)
			}
		}
		if len(p.Workspaces) == 0 && id != a.ID {
			return api.Party{}, "", problem.NotFound("Actor " + name)
		}
		return p, name, nil
	}
	return api.Party{}, "", problem.Validation("party", "party is me, actor:<handle> or role:<label>.")
}
