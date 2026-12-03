package identity

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/auth"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
)

// personalToken is a personal token's row.
type personalToken struct {
	ID, ActorID, Label   string
	Scopes               []string
	Workspaces           []int64
	IssuedAt             int64
	ExpiresAt, RevokedAt sql.NullInt64
}

const tokenCols = "id, COALESCE(actor_id, ''), label, scopes, workspaces, issued_at, expires_at, revoked_at"

func scanToken(row interface{ Scan(...any) error }) (*personalToken, error) {
	var t personalToken
	var scopes, ws string
	if err := row.Scan(&t.ID, &t.ActorID, &t.Label, &scopes, &ws, &t.IssuedAt, &t.ExpiresAt, &t.RevokedAt); err != nil {
		return nil, err
	}
	if err := unmarshal(scopes, &t.Scopes); err != nil {
		return nil, err
	}
	return &t, unmarshal(ws, &t.Workspaces)
}

func (s *svc) tokenView(ctx context.Context, q store.Queryer, all map[int64]workspace, t *personalToken) (api.TokenView, error) {
	v := api.TokenView{ID: t.ID, Label: t.Label, Workspaces: keysOf(all, t.Workspaces), Scopes: t.Scopes, IssuedAt: t.IssuedAt,
		ExpiresAt: t.ExpiresAt.Int64, RevokedAt: t.RevokedAt.Int64}
	if v.Scopes == nil {
		v.Scopes = []string{}
	}
	u, ok, err := s.a.Touches.LastUse(ctx, q, t.ID)
	if err != nil {
		return v, err
	}
	if ok {
		v.LastUse = &api.LastUse{At: u.At, Address: u.Address, InstallID: u.InstallID}
	}
	return v, nil
}

type tokenRevokeTarget struct {
	t        *personalToken
	sessions []*session
}

func (s *svc) bindToken(r *registry.Registry) {
	type createTarget struct {
		all     map[int64]workspace
		ids     []int64
		unknown []string
		ms      []membership // the caller's, read in Load
	}
	core.BindWrite(r, "token.create", core.Write[api.TokenCreateIn, createTarget, api.TokenCreateOut]{
		Load: func(c *core.Cmd, in *api.TokenCreateIn) (*createTarget, error) {
			all, err := workspaces(c.Ctx, c.Q)
			if err != nil {
				return nil, err
			}
			t := &createTarget{all: all}
			t.ids, t.unknown = byKey(all, in.Body.Workspaces)
			// Read here, where a database failure is an error core turns
			// into its counted 500 with a fixed detail, not a violation
			// that would show the driver's text.
			if t.ms, err = membershipsOf(c.Ctx, c.Q, c.Actor.ID); err != nil {
				return nil, err
			}
			return t, nil
		},
		Rules: func(c *core.Cmd, in *api.TokenCreateIn, t *createTarget, v *core.Violations) {
			bad := append([]string(nil), t.unknown...)
			for _, id := range t.ids {
				if !memberOf(t.ms, id) {
					bad = append(bad, t.all[id].Key)
				}
			}
			// One violation for every workspace named that the caller
			// does not belong to, naming those that fit and counting
			// the rest, so the refusal stays within its envelope at the
			// schema's 50 workspaces (slice 1 ruling R14; finding
			// budgets-01). auth.session lists every membership whole.
			const rest = "auth.session (GET /v1/auth/session) lists every workspace you belong to."
			v.Add(groupedRefusal(problem.CodeInvalidReference, "workspaces", bad, groupKeyBytes(1), func(list string, n int) string {
				if n == 1 {
					return "You belong to no workspace " + list + "."
				}
				return fmt.Sprintf("You belong to none of these %d workspaces: %s.", n, list)
			}, "Name workspaces you are a member of; "+rest))
			v.Rest(rest)
		},
		Apply: func(c *core.Cmd, in *api.TokenCreateIn, t *createTarget) (*api.TokenCreateOut, error) {
			if err := refuseArchivedIn(c, t.all, t.ids...); err != nil {
				return nil, err
			}
			scopes := append([]string(nil), in.Body.Scopes...)
			sort.Strings(scopes)
			token, hash := auth.NewToken(auth.KindPersonal)
			rc := cred{ID: newID(clock.CredentialPrefix), Kind: "personal_token", ActorID: c.Actor.ID, Label: in.Body.Label,
				Scopes: scopes, Workspaces: t.ids, ExpiresAt: c.Now + int64(in.Body.ExpiresInDays)*24*3600*1000, SecretHash: hash}
			if err := insertCred(c, rc); err != nil {
				return nil, err
			}
			seq, err := issued(c, rc, map[string]any{"label": rc.Label, "scopes": scopes, "workspaces": keysOf(t.all, t.ids)})
			if err != nil {
				return nil, err
			}
			view := api.TokenView{ID: rc.ID, Label: rc.Label, Workspaces: keysOf(t.all, t.ids), Scopes: scopes, IssuedAt: c.Now, ExpiresAt: rc.ExpiresAt}
			out := &api.TokenCreateOut{Token: view, PersonalToken: token, EventSeq: seq}
			fitTokenAnswer(out)
			return out, nil
		},
	})

	core.BindRead(r, "token.list", func(ctx context.Context, c *core.ReadCmd, in *api.TokenListIn) (*api.TokenListOut, error) {
		out := &api.TokenListOut{Tokens: []api.TokenView{}}
		limit := in.Limit
		if limit <= 0 {
			limit = 20
		}
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			*out = api.TokenListOut{Tokens: []api.TokenView{}}
			all, err := workspaces(ctx, q)
			if err != nil {
				return err
			}
			if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM credential WHERE actor_id = ? AND kind = 'personal_token'",
				c.Actor.ID).Scan(&out.Total); err != nil {
				return err
			}
			// Newest first; the cursor is the last row's issued_at and id.
			where, args := "", []any{c.Actor.ID}
			if in.Cursor != "" {
				at, id, ok := strings.Cut(in.Cursor, ".")
				n, err := strconv.ParseInt(at, 10, 64)
				if !ok || err != nil {
					return problem.Validation("cursor", "The cursor is not one token.list gave.")
				}
				where, args = " AND (issued_at < ? OR issued_at = ? AND id < ?)", append(args, n, n, id)
			}
			rows, err := q.QueryContext(ctx, "SELECT "+tokenCols+` FROM credential WHERE actor_id = ? AND kind = 'personal_token'`+where+`
				ORDER BY issued_at DESC, id DESC LIMIT ?`, append(args, limit+1)...)
			if err != nil {
				return err
			}
			var list []*personalToken
			for rows.Next() {
				t, err := scanToken(rows)
				if err != nil {
					rows.Close()
					return err
				}
				list = append(list, t)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
			more := len(list) > limit
			if more {
				list = list[:limit]
			}
			page := make([]api.TokenView, 0, len(list))
			for _, t := range list {
				v, err := s.tokenView(ctx, q, all, t)
				if err != nil {
					return err
				}
				fitTokenRow(&v)
				page = append(page, v)
			}
			// The page stops at core.PageBudget bytes as well as at limit
			// (appendix C2; slice 1 ruling R14).
			fitPage(len(page), func(k int) {
				out.Tokens, out.NextCursor = page[:k], ""
				if k < len(page) || more {
					last := list[k-1]
					out.NextCursor = strconv.FormatInt(last.IssuedAt, 10) + "." + last.ID
				}
			}, func() int { return core.EncodedLen(out) })
			return nil
		})
		if err != nil {
			return nil, err
		}
		return out, nil
	})

	core.BindRead(r, "token.get", func(ctx context.Context, c *core.ReadCmd, in *api.TokenGetIn) (*api.TokenGetOut, error) {
		var out *api.TokenGetOut
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			t, err := scanToken(q.QueryRowContext(ctx, "SELECT "+tokenCols+" FROM credential WHERE id = ? AND kind = 'personal_token'", in.ID))
			if store.IsNoRows(err) || err == nil && t.ActorID != c.Actor.ID && !guardGetScope.Off() {
				return notFound("Token", in.ID)
			}
			if err != nil {
				return err
			}
			all, err := workspaces(ctx, q)
			if err != nil {
				return err
			}
			v, err := s.tokenView(ctx, q, all, t)
			if err != nil {
				return err
			}
			out = &api.TokenGetOut{Token: v}
			return nil
		})
		return out, err
	})

	core.BindWrite(r, "token.revoke", core.Write[api.TokenRevokeIn, tokenRevokeTarget, api.TokenRevokeOut]{
		Load: func(c *core.Cmd, in *api.TokenRevokeIn) (*tokenRevokeTarget, error) {
			t, err := scanToken(c.Q.QueryRowContext(c.Ctx, "SELECT "+tokenCols+" FROM credential WHERE id = ? AND kind = 'personal_token'", in.ID))
			if store.IsNoRows(err) || (err == nil && t.ActorID != c.Actor.ID && !c.Actor.Operator) {
				return nil, notFound("Token", in.ID)
			}
			if err != nil {
				return nil, err
			}
			c.SetTarget("credential", t.ID)
			sessions, err := sessionsWhere(c.Ctx, c.Q, `ended_at IS NULL AND credential_id IN
				(SELECT id FROM credential WHERE parent_id = ? AND kind = 'session_token')`, t.ID)
			if err != nil {
				return nil, err
			}
			return &tokenRevokeTarget{t: t, sessions: sessions}, lockFor(c, sessions)
		},
		Apply: func(c *core.Cmd, in *api.TokenRevokeIn, t *tokenRevokeTarget) (*api.TokenRevokeOut, error) {
			out := &api.TokenRevokeOut{Token: api.TokenRevoked{ID: t.t.ID, Revoked: true}}
			if t.t.RevokedAt.Valid {
				return out, nil
			}
			_, seq, err := revokeCreds(c, "revoked", "id = ?", t.t.ID)
			if err != nil {
				return nil, err
			}
			n, last, err := endSessions(c, t.sessions, auth.EndTokenRevoked)
			if err != nil {
				return nil, err
			}
			out.SessionsEnded, out.EventSeq = n, max(seq, last)
			return out, nil
		},
	})
}
