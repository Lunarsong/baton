package auth

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
)

// guardEndedWayBack is ruling R224's.
var guardEndedWayBack = guard.Declare("session_ended_way_back",
	"session_ended says neither how the session ended nor how to start another in the roles it acted in")

// sessionEnded is 401 session_ended for r's session, which ended for
// reason (ruling R224): the detail says how, and the fix names the way
// back. For a session token that is baton session start with the roles the
// session acted in, after enrolling again or asking an admin where a
// session start alone would be refused; for a web session, signing in.
func sessionEnded(ctx context.Context, q store.Queryer, r *Cred, reason string) error {
	if guardEndedWayBack.Off() {
		return problem.SessionEnded(r.SessionID, reason)
	}
	web := r.Kind == "web_session"
	var flags []string
	if !web {
		var err error
		if flags, err = roleFlags(ctx, q, r.ActingRoles); err != nil {
			return err
		}
	}
	return endedWayBack(r.SessionID, reason, r.Handle, web, flags)
}

// endedWayBack is sessionEnded's refusal from what it read: flags are the
// session's --role WS=ROLE flags, sorted. The fix keeps as many as fit the
// refusal budget and counts the rest.
func endedWayBack(sessionID, reason, handle string, web bool, flags []string) *problem.Problem {
	p := problem.SessionEnded(sessionID, reason)
	p.Detail = fmt.Sprintf("Session %s has ended: %s (%s).", sessionID, endedHow(reason, web), reason)
	if web {
		p.Fix = "Sign in again."
		return p
	}
	if len(flags) == 0 {
		return p // a person's CLI session, which acts in no role: the code's fix
	}
	fix := func(kept []string, more int) string {
		start := "baton session start " + strings.Join(kept, " ")
		if more > 0 {
			start += fmt.Sprintf(" and a --role for each of its %d other workspaces (baton session show lists them)", more)
		}
		switch reason {
		case EndConnectionRevoked, EndTokenRevoked:
			return "Enrol this host again (baton enroll), then start a session in the roles it acted in: " + start + "."
		case EndActorDisabled:
			return "Ask an admin to enable " + handle + " again, then start a session in the roles it acted in: " + start + "."
		}
		return "Start a session in the roles it acted in: " + start + "."
	}
	n := len(flags)
	for p.Fix = fix(flags, 0); n > 1 && core.RefusalSize(p) > core.RefusalBudget; {
		n--
		p.Fix = fix(flags[:n], len(flags)-n)
	}
	return p
}

// endedHow says how a session ended, by its end reason.
func endedHow(reason string, web bool) string {
	life, idle := SessionLife, Unseen
	if web {
		life, idle = WebAbsolute, WebIdle
	}
	switch reason {
	case EndExpired:
		return "it reached its " + strings.Replace(span(life), " ", "-", 1) + " limit"
	case EndUnseen:
		return "it was unseen for " + span(idle) + "s"
	case EndEnded:
		return "it was ended"
	case EndRevoked:
		return "it was revoked"
	case EndConnectionRevoked:
		return "its connection was revoked"
	case EndTokenRevoked:
		return "the token it started from was revoked"
	case EndActorDisabled:
		return "its account was disabled"
	case EndScopesNarrowed:
		return "its connection's permissions were narrowed"
	case EndWorkspaceArchived:
		return "a workspace it acted in was archived"
	}
	return "it was ended"
}

// span is a session limit in words: 30 days, 24 hours, 30 minutes; the
// limit's adjective, as in a 24-hour limit, joins it with a hyphen and the
// singular unit.
func span(d time.Duration) string {
	switch {
	case d >= 48*time.Hour && d%(24*time.Hour) == 0:
		return fmt.Sprintf("%d day", int(d/(24*time.Hour)))
	case d >= time.Hour && d%time.Hour == 0:
		return fmt.Sprintf("%d hour", int(d/time.Hour))
	}
	return fmt.Sprintf("%d minute", int(d/time.Minute))
}

// roleFlags reads a session's acting roles (JSON by workspace id) as
// --role WS=ROLE flags, sorted, on the refusal path only.
func roleFlags(ctx context.Context, q store.Queryer, acting string) ([]string, error) {
	roles, err := ActingRoles(acting)
	if err != nil || len(roles) == 0 {
		return nil, err
	}
	args := make([]any, 0, len(roles))
	for id := range roles {
		args = append(args, id)
	}
	rows, err := q.QueryContext(ctx, "SELECT id, key FROM workspace w WHERE id IN ("+strings.Repeat(",?", len(args))[1:]+") AND "+core.LiveWorkspace("w"), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var flags []string
	for rows.Next() {
		var id int64
		var key string
		if err := rows.Scan(&id, &key); err != nil {
			return nil, err
		}
		flags = append(flags, "--role "+key+"="+roles[id])
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Strings(flags)
	return flags, nil
}
