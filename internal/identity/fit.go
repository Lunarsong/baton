package identity

import (
	"sort"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
)

// The response budgets of the identity operations hold at the write limits
// (appendix C2, plan section 9; slice 1 ruling R14): a list row is at most
// core.RowBudget bytes (a connection.list row api.ConnectionRowMax, R181)
// and a page core.PageBudget; a sign-in's answer and
// session.start's at most core.AnswerBudget. What does not fit is cut in a
// fixed order, each list it shortens counted, and the row or answer says
// truncated; the operation its contract names returns it whole.
var (
	guardRowFit = guard.Declare("identity_row_fit",
		"person, agent, token, session and connection rows are sent whole, past their budgets at the write limits")
	guardAnswerFit = guard.Declare("answer_fit",
		"a sign-in's memberships and session.start's session are sent whole, past the 1 KB answer at the write limits")
	guardGetScope = guard.Declare("get_scope",
		"person.get, agent.get, connection.get, session.get and token.get return any object, whoever asks, not only what the list shows the caller")
)

// fitPage stops a page at core.PageBudget bytes as well as at its limit,
// keeping at least one of its n rows: page(k) sets the page's first k rows
// and its next cursor, which carries on from row k whenever the page stops
// short of the rows read or more follow them; size is the page's encoded
// size.
func fitPage(n int, page func(k int), size func() int) {
	k := core.FitPage(n, core.PageBudget, func(k int) int { page(k); return size() })
	page(k)
}

// fitPersonRow cuts a person.list row's display name to
// core.DisplayBytes when the row is over core.RowBudget; person.get
// returns it whole.
func fitPersonRow(v *api.PersonView) {
	if guardRowFit.Off() {
		return
	}
	core.Fit(func() int { return core.EncodedLen(v) }, core.RowBudget, &v.Truncated,
		func() { core.Cut(&v.DisplayName, core.DisplayBytes) })
}

// fitAgentRow cuts an agent.list row to core.RowBudget: its display name to
// core.DisplayBytes, then its workspaces and its hosts to the first that
// fit, each with its count; agent.get returns the agent whole.
func fitAgentRow(v *api.AgentView) {
	if guardRowFit.Off() {
		return
	}
	size := func() int { return core.EncodedLen(v) }
	core.Fit(size, core.RowBudget, &v.Truncated,
		func() { core.Cut(&v.DisplayName, core.DisplayBytes) },
		func() { keepList(&v.Workspaces, &v.WorkspacesCount, 1, core.RowBudget, size) },
		func() { keepList(&v.Hosts, &v.HostsCount, 1, core.RowBudget, size) })
}

// fitTokenRow cuts a token.list row to core.RowBudget: its label to
// core.DisplayBytes, then its workspaces to the first that fit, with
// workspaces_count, then its last use's install id, then the last use.
// token.get returns it whole.
func fitTokenRow(v *api.TokenView) {
	if guardRowFit.Off() {
		return
	}
	size := func() int { return core.EncodedLen(v) }
	core.Fit(size, core.RowBudget, &v.Truncated,
		func() { core.Cut(&v.Label, core.DisplayBytes) },
		func() { keepList(&v.Workspaces, &v.WorkspacesCount, 0, core.RowBudget, size) },
		func() {
			if v.LastUse != nil {
				u := *v.LastUse
				u.InstallID = ""
				v.LastUse = &u
			}
		},
		func() { v.LastUse = nil })
}

// fitTokenAnswer cuts token.create's answer to core.AnswerBudget, as a
// token.list row is cut: its label, then its workspaces, with
// workspaces_count. token.get returns the token whole.
func fitTokenAnswer(out *api.TokenCreateOut) {
	if guardAnswerFit.Off() {
		return
	}
	v := &out.Token
	size := func() int { return core.EncodedLen(out) }
	core.Fit(size, core.AnswerBudget, &v.Truncated,
		func() { core.Cut(&v.Label, core.DisplayBytes) },
		func() { keepList(&v.Workspaces, &v.WorkspacesCount, 0, core.AnswerBudget, size) })
}

// fitEnrollAnswer cuts connection.enroll's answer to core.AnswerBudget: the
// connection's workspaces to the first that fit, at least one, with
// workspaces_count. connection.get returns the connection whole.
func fitEnrollAnswer(out *api.ConnectionEnrollOut) {
	if guardAnswerFit.Off() {
		return
	}
	v := &out.Connection
	size := func() int { return core.EncodedLen(out) }
	core.Fit(size, core.AnswerBudget, &v.Truncated,
		func() { keepList(&v.Workspaces, &v.WorkspacesCount, 1, core.AnswerBudget, size) })
}

// sessionRow is a session as session.list lists it, cut to core.RowBudget
// (fitSessionRow).
func sessionRow(v api.SessionView) api.SessionRow {
	r := api.SessionRow{ID: v.ID, Kind: v.Kind, Actor: v.Actor, HostLabel: v.HostLabel, ActingRoles: v.ActingRoles,
		StartedAt: v.StartedAt, LastSeenAt: v.LastSeenAt, ListenedAt: v.ListenedAt, EndedAt: v.EndedAt, EndReason: v.EndReason, Model: v.Model, Harness: v.Harness}
	fitSessionRow(&r)
	return r
}

// fitSessionRow cuts a session.list row to core.RowBudget: the model and
// harness to core.DisplayBytes, then the acting roles to the first
// workspaces, by key, that fit, with acting_roles_count, then the names
// (the actor, the host label, each acting role) to core.NameBytes,
// then the model and harness are left out. session.get returns it whole.
func fitSessionRow(r *api.SessionRow) {
	if guardRowFit.Off() {
		return
	}
	size := func() int { return core.EncodedLen(r) }
	core.Fit(size, core.RowBudget, &r.Truncated,
		func() { core.Cut(&r.Model, core.DisplayBytes); core.Cut(&r.Harness, core.DisplayBytes) },
		func() { keepRoles(&r.ActingRoles, &r.ActingRolesCount, 1, core.RowBudget, size) },
		func() {
			core.Cut(&r.Actor, core.NameBytes)
			core.Cut(&r.HostLabel, core.NameBytes)
			cutRoles(r.ActingRoles)
		},
		func() { r.Model, r.Harness = "", "" })
}

// fitSessionAnswer cuts session.start's answer to core.AnswerBudget: the
// session's model, harness and harness version to core.DisplayBytes, then
// its acting roles to the first workspaces, by key, that fit, with
// acting_roles_count, then its names (the actor, host label,
// responsible human, each acting role) to core.NameBytes, then what the
// client reported of itself is left out. session.get returns the session
// whole. It is fitted with digest_omitted set, so the acknowledgement fits
// whether or not session.start's After reads the digest, which comes on
// top of it (slice 2d plan, section 5: 1 KB plus the digest).
func fitSessionAnswer(out *api.SessionStartOut) {
	if guardAnswerFit.Off() {
		return
	}
	omitted := out.DigestOmitted
	out.DigestOmitted = true
	defer func() { out.DigestOmitted = omitted }()
	v := &out.Session
	size := func() int { return core.EncodedLen(out) }
	core.Fit(size, core.AnswerBudget, &v.Truncated,
		func() {
			core.Cut(&v.Model, core.DisplayBytes)
			core.Cut(&v.Harness, core.DisplayBytes)
			core.Cut(&v.HarnessVersion, core.DisplayBytes)
		},
		func() { keepRoles(&v.ActingRoles, &v.ActingRolesCount, 1, core.AnswerBudget, size) },
		func() { keepNotices(out, size) },
		func() {
			core.Cut(&v.Actor, core.NameBytes)
			core.Cut(&v.HostLabel, core.NameBytes)
			core.Cut(&v.Responsible, core.NameBytes)
			cutRoles(v.ActingRoles)
		},
		func() { v.Client, v.ClientVersion, v.Model, v.Harness, v.HarnessVersion = "", "", "", "", "" })
}

// keepNotices leaves out session.start's notices from the end, counting
// them in notices_more, until the answer fits: its fit cuts the acting
// roles first, then the notices (R200, CM3-G3).
func keepNotices(out *api.SessionStartOut, size func() int) {
	for size() > core.AnswerBudget && len(out.Notices) > 0 {
		out.Notices = out.Notices[:len(out.Notices)-1]
		out.NoticesMore++
	}
	if len(out.Notices) == 0 {
		out.Notices = nil
	}
}

// connectionRow is a connection as connection.list lists it, cut to
// api.ConnectionRowMax (fitConnectionRow).
func connectionRow(v api.ConnectionView) api.ConnectionRow {
	r := api.ConnectionRow{ID: v.ID, Agent: v.Agent, HostLabel: v.HostLabel, Workspaces: v.Workspaces, Scopes: v.Scopes,
		Responsible: v.Responsible, ResponsibleConfirmedAt: v.ResponsibleConfirmedAt, EnrolledAt: v.EnrolledAt,
		CodeExpiresAt: v.CodeExpiresAt, RevokedAt: v.RevokedAt, RevokeReason: v.RevokeReason, LiveSessions: v.LiveSessions,
		WaitingPickup: v.WaitingPickup, OverduePickup: v.OverduePickup, Version: v.Version}
	if v.LastUse != nil {
		r.LastUsedAt = v.LastUse.At
	}
	if v.LatestSession != nil {
		r.LatestSession = &api.SessionBrief{ID: v.LatestSession.ID, StartedAt: v.LatestSession.StartedAt, ListenedAt: v.LatestSession.ListenedAt}
	}
	fitConnectionRow(&r)
	return r
}

// fitConnectionRow cuts a connection.list row to api.ConnectionRowMax: its workspaces
// to the first that fit, at least one, with workspaces_count; then its
// revoke reason to core.DisplayBytes; then its latest session is left out
// (live_sessions still counts it); then the names (the agent, host label
// and responsible human) are cut to core.NameBytes; then the last use is
// left out; then the revoke reason. connection.get returns it whole.
func fitConnectionRow(r *api.ConnectionRow) {
	if guardRowFit.Off() {
		return
	}
	size := func() int { return core.EncodedLen(r) }
	core.Fit(size, api.ConnectionRowMax, &r.Truncated,
		func() { keepList(&r.Workspaces, &r.WorkspacesCount, 1, api.ConnectionRowMax, size) },
		func() { core.Cut(&r.RevokeReason, core.DisplayBytes) },
		func() { r.LatestSession = nil },
		func() {
			core.Cut(&r.Agent, core.NameBytes)
			core.Cut(&r.HostLabel, core.NameBytes)
			core.Cut(&r.Responsible, core.NameBytes)
		},
		func() { r.LastUsedAt = 0 },
		func() { r.RevokeReason = "" })
}

// fitSignedIn caps a sign-in's memberships to the first, by key, with
// which the answer is within core.AnswerBudget, with memberships_count;
// auth.session lists them all.
func fitSignedIn(out *api.SignedIn) {
	if guardAnswerFit.Off() {
		return
	}
	size := func() int { return core.EncodedLen(out) }
	core.Fit(size, core.AnswerBudget, &out.Truncated,
		func() { keepList(&out.Memberships, &out.MembershipsCount, 0, core.AnswerBudget, size) })
}

// keepList keeps the first entries of *list, at least min, with which
// size() is within budget, setting *count to how many there are when it
// keeps fewer.
func keepList[T any](list *[]T, count *int, min, budget int, size func() int) {
	all := *list
	*count = len(all)
	if core.KeepFitting(list, budget, size) < min && len(all) >= min {
		*list = all[:min]
	}
	if len(*list) == len(all) {
		*count = 0
	}
}

// keepRoles keeps the acting roles of the first workspaces, by key, at
// least min, with which size() is within budget, setting *count to how
// many there are when it keeps fewer.
func keepRoles(m *map[string]string, count *int, min, budget int, size func() int) {
	full := *m
	keys := make([]string, 0, len(full))
	for k := range full {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	list := keys
	set := func() {
		mm := make(map[string]string, len(list))
		for _, k := range list {
			mm[k] = full[k]
		}
		*m = mm
	}
	*count = len(keys)
	core.KeepFitting(&list, budget, func() int { set(); return size() })
	if len(list) < min && len(keys) >= min {
		list = keys[:min]
	}
	set()
	if len(list) == len(keys) {
		*count = 0
	}
}

// cutRoles cuts each acting role to core.NameBytes.
func cutRoles(m map[string]string) {
	for k, r := range m {
		m[k], _ = core.CutText(r, core.NameBytes)
	}
}

var guardGroupedRefusal = guard.Declare("grouped_refusal",
	"a rule broken once per workspace named (token.create, connection.add, disabling a last admin) is one violation per workspace, so the refusal's envelope leaves most of them out")

// groupKeyBytes is how many bytes of keys each of groups violations that
// group a rule broken per workspace names (core.KeyList): the 1.5 KB
// refusal envelope less what the rest of the refusal takes, shared out.
// Each group's detail is sent twice when it is the first violation (as the
// refusal's detail and in violations).
func groupKeyBytes(groups int) int {
	switch groups {
	case 1:
		return 400
	case 2:
		return 200
	}
	return 120
}

// groupedRefusal is one refusal with code for a rule broken in each of
// keys, which detail(list, len(keys)) words around the keys that fit in n
// bytes ("PA, PB and 41 more"), with fix; nil when keys is empty. With
// guard grouped_refusal off, it is one violation per key, returned as a
// refusal whose violations hold them all.
func groupedRefusal(code, field string, keys []string, n int, detail func(list string, count int) string, fix string) *problem.Problem {
	if len(keys) == 0 {
		return nil
	}
	if guardGroupedRefusal.Off() {
		p := problem.New(code, detail(keys[0], 1), fix)
		p.Field = field
		for _, k := range keys {
			p.Violations = append(p.Violations, problem.Violation{Code: code, Field: field, Detail: detail(k, 1)})
		}
		return p
	}
	list, _ := core.KeyList(keys, n)
	p := problem.New(code, detail(list, len(keys)), fix)
	p.Field = field
	return p
}
