import { describe, expect, it } from 'vitest'
import type { AgentView, ConnectionRow, ConnectionView, EnrolmentRequestRow, MemberView, PersonView, SessionRow } from '../api/types'
import { keepOrder, arcsHeld, chipCounts, chipOf, chipText, connectionCount, filterRows, invitationState, invitationTo, isDisabled, lastSeenOf, listedSessions, nameTags, pendingOf, reachText, sharedText, sharedWorkspaces, sortOf, sortRows, teamRows, waitingInvitations, type TeamRow } from './team'

const NOW = 1_000_000

function member(handle: string, over: Partial<MemberView> = {}): MemberView {
  return { handle, display_name: handle, kind: 'human', access: 'member', roles: [], version: 1, ...over }
}

function agent(handle: string, roles: string[] = ['implementer']): MemberView {
  return member(handle, { kind: 'agent', access: 'agent', roles })
}

function connection(id: string, agentHandle: string, host: string, over: Partial<ConnectionRow> = {}): ConnectionRow {
  return { id, agent: agentHandle, host_label: host, responsible: 'lead', live_sessions: 0, scopes: ['read', 'write'], workspaces: ['PA'], version: 1, enrolled_at: 1, responsible_confirmed_at: 1, ...over }
}

function request(id: string, agentHandle: string, host: string, over: Partial<EnrolmentRequestRow> = {}): EnrolmentRequestRow {
  return { id, agent: agentHandle, host_label: host, expires_at: NOW + 60_000, requested_at: NOW - 1, scopes: ['read'], state: 'pending', version: 1, workspaces: ['PA'], ...over }
}

function person(handle: string, over: Partial<PersonView> = {}): PersonView {
  return { handle, display_name: handle, operator: false, theme: 'dark', palette: 'slate', shortcuts: true, needs_group: 'kind', version: 1, ...over }
}

function account(handle: string, over: Partial<AgentView> = {}): AgentView {
  return { handle, display_name: handle, version: 1, ...over }
}

it('says an account is disabled by its membership too, all that one who doesn’t run the server reads', () => {
  const [row] = teamRows({ members: [{ ws: 'PA', members: [{ handle: 'rev-13', kind: 'agent', display_name: 'rev-13', access: 'agent', roles: [], version: 1, disabled: true }] }] })
  expect([row.account, isDisabled(row), isDisabled({ ...row, memberships: [] })]).toEqual([undefined, true, false])
})

describe('teamRows (ruling R102)', () => {
  it('merges each workspace’s members by handle, people first, then agents, each by handle', () => {
    const rows = teamRows({
      members: [
        { ws: 'PA', members: [member('lead', { access: 'admin' }), agent('impl-1'), member('dev')] },
        { ws: 'BAT', members: [member('lead', { access: 'admin' }), agent('coord-1', ['coordinator'])] },
      ],
    })
    expect(rows.map((r) => r.handle)).toEqual(['dev', 'lead', 'coord-1', 'impl-1'])
    expect(rows.find((r) => r.handle === 'lead')?.memberships.map((m) => m.ws)).toEqual(['PA', 'BAT'])
  })

  it('lists an operator’s accounts in no workspace, people and agents from their own reads, with their account facts', () => {
    const rows = teamRows({
      members: [{ ws: 'PA', members: [member('lead')] }],
      people: [person('lead', { operator: true }), person('loner', { disabled: true })],
      agents: [account('spare-1')],
      everyone: true,
    })
    const loner = rows.find((r) => r.handle === 'loner')
    expect(loner?.memberships).toEqual([])
    expect(loner?.account?.disabled).toBe(true)
    expect(loner && isDisabled(loner)).toBe(true)
    expect(rows.find((r) => r.handle === 'lead')?.account?.operator).toBe(true)
    expect(rows.find((r) => r.handle === 'spare-1')).toMatchObject({ kind: 'agent', memberships: [] })
    expect(rows.map((r) => r.handle)).toEqual(['lead', 'loner', 'spare-1'])
  })

  it('takes only invitations from an admin’s person.list: no row for an account outside the workspaces read', () => {
    const rows = teamRows({
      members: [{ ws: 'PA', members: [member('lead'), member('dev')] }],
      people: [person('lead'), person('dev', { invitation: 'pending', invitation_expires_at: NOW + 3_600_000 }), person('elsewhere', { invitation: 'expired' })],
    })
    expect(rows.map((r) => r.handle)).toEqual(['dev', 'lead'])
    expect(rows.find((r) => r.handle === 'dev')?.invitation).toEqual({ state: 'pending', expires_at: NOW + 3_600_000 })
    expect(rows.find((r) => r.handle === 'dev')?.account).toBeUndefined()
    expect(rows.find((r) => r.handle === 'lead')?.invitation).toBeUndefined()
  })

  it('joins connections and requests on the agent, live connections first', () => {
    const rows = teamRows({
      members: [{ ws: 'PA', members: [agent('impl-1')] }],
      connections: [connection('m2', 'impl-1', 'box-z', { revoked_at: 5 }), connection('m1', 'impl-1', 'box-a'), connection('m3', 'nobody', 'box-q')],
      requests: [request('er1', 'impl-1', 'box-k'), request('er2', 'new-agent', 'box-n', { new_agent: true })],
    })
    const impl = rows.find((r) => r.handle === 'impl-1')!
    expect(impl.connections.map((c) => c.host_label)).toEqual(['box-a', 'box-z'])
    expect(impl.requests.map((q) => q.id)).toEqual(['er1'])
    // A connection of someone not listed attaches to no row; a request
    // from an agent not listed is a row of its own, asking to join (R121b).
    expect(rows.map((r) => r.handle)).toEqual(['impl-1', 'new-agent'])
    const asking = rows.find((r) => r.handle === 'new-agent')!
    expect(asking).toMatchObject({ kind: 'agent', asking: true, memberships: [] })
    expect(asking.requests.map((q) => q.id)).toEqual(['er2'])
  })

  it('makes no row for an unlisted agent whose request has expired or closed', () => {
    const rows = teamRows({
      members: [{ ws: 'PA', members: [member('lead')] }],
      requests: [request('er1', 'gone-1', 'box-a', { expires_at: NOW - 1 }), request('er2', 'gone-2', 'box-b', { state: 'denied' })],
      now: NOW,
    })
    expect(rows.map((r) => r.handle)).toEqual(['lead'])
  })
})

describe('the name’s tags, last seen, the connections count and Sort (R121b)', () => {
  const rows = teamRows({
    members: [{ ws: 'PA', members: [member('zed'), member('lead'), agent('impl-1'), agent('impl-2'), agent('quiet-1'), agent('rev-1', ['reviewer'])] }],
    connections: [
      connection('m1', 'impl-1', 'box-a', { last_used_at: NOW - 60_000 }),
      connection('m2', 'impl-1', 'box-b', { last_used_at: NOW - 5_000, responsible_confirmed_at: undefined }),
      connection('m3', 'impl-2', 'box-c', { last_used_at: NOW - 600_000 }),
      connection('m4', 'impl-2', 'box-old', { revoked_at: 5, last_used_at: NOW - 1 }),
      connection('m5', 'rev-1', 'box-r', { enrolled_at: undefined, code_expires_at: NOW + 60_000 }),
    ],
    requests: [request('er1', 'rev-1', 'box-k'), request('er2', 'impl-4', 'box-n', { new_agent: true })],
    now: NOW,
  })
  const row = (h: string) => rows.find((r) => r.handle === h)!

  it('tags what waits: the viewer’s own in the accent, the rest quiet, and an agent asking to join', () => {
    expect(nameTags(row('impl-1'), NOW, 'lead')).toEqual([{ text: '1 for you to confirm', mine: true }])
    expect(nameTags(row('impl-1'), NOW, 'pat')).toEqual([{ text: '1 waits for lead to confirm', outline: true }])
    expect(nameTags(row('rev-1'), NOW, 'lead')).toEqual([
      { text: '1 request', mine: true },
      { text: '1 code not used yet', outline: true },
    ])
    expect(nameTags(row('impl-4'), NOW, 'lead')).toEqual([{ text: 'Asking to join', outline: true }])
    expect(nameTags(row('lead'), NOW, 'lead')).toEqual([])
  })

  it('says when an agent was last seen, and counts the connections not revoked', () => {
    expect(lastSeenOf(row('impl-1'))).toBe(NOW - 5_000)
    // A revoked connection's last use still says when the agent was last seen.
    expect(lastSeenOf(row('impl-2'))).toBe(NOW - 1)
    expect(lastSeenOf(row('rev-1'))).toBeUndefined()
    expect(connectionCount(row('impl-2'))).toBe(1)
    expect(connectionCount(row('impl-4'))).toBe(0)
  })

  it('sorts by last seen: people by handle, then agents seen last first, the never seen, then those asking to join; by name; and by kind', () => {
    expect(sortRows(rows, 'seen').map((r) => r.handle)).toEqual(['lead', 'zed', 'impl-2', 'impl-1', 'quiet-1', 'rev-1', 'impl-4'])
    expect(sortRows(rows, 'handle').map((r) => r.handle)).toEqual(['impl-1', 'impl-2', 'impl-4', 'lead', 'quiet-1', 'rev-1', 'zed'])
    expect(sortRows(rows, 'kind').map((r) => r.handle)).toEqual(['lead', 'zed', 'impl-1', 'impl-2', 'quiet-1', 'rev-1', 'impl-4'])
    expect(sortOf('handle')).toBe('handle')
    expect(sortOf('kind')).toBe('kind')
    expect(sortOf(null)).toBe('seen')
    expect(sortOf('nonsense')).toBe('seen')
  })

  it('words a workspace chip: a person’s access, an agent’s role and how many more', () => {
    expect(chipText(member('lead', { access: 'admin', roles: ['owner'] }))).toEqual({ text: 'admin', title: 'admin, owner' })
    expect(chipText(agent('impl-1'))).toEqual({ text: 'implementer', title: 'agent, implementer' })
    expect(chipText(agent('many', ['a', 'b', 'c']))).toEqual({ text: 'a +2', title: 'agent, a, b, c' })
    // A row cut to its budget counts the roles it left out.
    expect(chipText(member('cut', { access: 'agent', roles: ['a'], roles_count: 20 }))).toEqual({ text: 'a +19', title: 'agent, a and 19 more' })
    expect(chipText(agent('none', []))).toEqual({ text: 'agent', title: 'agent' })
  })

  it('finds a row by the host of a connection or a request', () => {
    expect(filterRows(rows, 'everyone', 'BOX-B', NOW).map((r) => r.handle)).toEqual(['impl-1'])
    expect(filterRows(rows, 'everyone', 'box-n', NOW).map((r) => r.handle)).toEqual(['impl-4'])
  })
})

describe('pendingOf and the chips', () => {
  const rows = teamRows({
    members: [{ ws: 'PA', members: [member('lead'), member('Dana Smith'.toLowerCase().replace(' ', '-'), { display_name: 'Dana Smith' }), agent('impl-1'), agent('rev-1', ['reviewer'])] }],
    connections: [
      connection('m1', 'impl-1', 'box-a', { enrolled_at: undefined, code_expires_at: NOW + 60_000 }),
      connection('m2', 'rev-1', 'box-r', { responsible_confirmed_at: undefined }),
      connection('m3', 'rev-1', 'box-old', { enrolled_at: undefined, code_expires_at: NOW - 1, revoked_at: 9 }),
    ],
    requests: [request('er1', 'rev-1', 'box-k'), request('er2', 'rev-1', 'box-gone', { expires_at: NOW - 1 })],
  })

  it('says in words what waits on a row: a code, a confirmation, a request; nothing for a revoked one or an expired request', () => {
    expect(pendingOf(rows.find((r) => r.handle === 'impl-1')!, NOW)).toEqual(['box-a waits for its code to be used'])
    expect(pendingOf(rows.find((r) => r.handle === 'rev-1')!, NOW)).toEqual(['box-r waits for lead to confirm it', 'box-k asks to connect'])
    expect(pendingOf(rows.find((r) => r.handle === 'lead')!, NOW)).toEqual([])
  })

  it('filters by chip and by search, and counts each chip under the search', () => {
    expect(filterRows(rows, 'people', '', NOW).map((r) => r.handle)).toEqual(['dana-smith', 'lead'])
    expect(filterRows(rows, 'agents', '', NOW).map((r) => r.handle)).toEqual(['impl-1', 'rev-1'])
    expect(filterRows(rows, 'pending', '', NOW).map((r) => r.handle)).toEqual(['impl-1', 'rev-1'])
    // By display name, ignoring case.
    expect(filterRows(rows, 'everyone', 'SMITH', NOW).map((r) => r.handle)).toEqual(['dana-smith'])
    expect(chipCounts(rows, '', NOW)).toEqual({ everyone: 4, people: 2, agents: 2, pending: 2 })
    expect(chipCounts(rows, 'rev', NOW)).toEqual({ everyone: 1, people: 0, agents: 1, pending: 1 })
  })

  it('reads a chip from the URL, Everyone when unknown', () => {
    expect(chipOf('agents')).toBe('agents')
    expect(chipOf('robots')).toBe('everyone')
    expect(chipOf(null)).toBe('everyone')
  })
})


describe('keepOrder (BAT-31: a reissued invitation keeps its place)', () => {
  const r = (handle: string) => ({ handle }) as TeamRow
  it('keeps the order rows were first shown in, whatever order they come in now', () => {
    expect(keepOrder(['ari', 'cora'], [r('cora'), r('ari')]).map((x) => x.handle)).toEqual(['ari', 'cora'])
  })
  it('puts rows not shown before after the others, in the order they come', () => {
    expect(keepOrder(['ari'], [r('dana'), r('cora'), r('ari')]).map((x) => x.handle)).toEqual(['ari', 'dana', 'cora'])
  })
  it('leaves out rows that are gone', () => {
    expect(keepOrder(['ari', 'cora'], [r('cora')]).map((x) => x.handle)).toEqual(['cora'])
  })
})

describe('waitingInvitations (ui_invitation_pending; R102)', () => {
  const rows = teamRows({
    members: [{ ws: 'PA', members: [member('lead'), member('dev'), member('ops'), member('late'), agent('impl-1')] }],
    people: [
      person('lead'),
      person('dev', { invitation: 'pending', invitation_expires_at: NOW + 7_200_000 }),
      person('ops', { invitation: 'expired' }),
      person('late', { invitation: 'pending', invitation_expires_at: NOW + 60_000 }),
    ],
  })

  it('lists the people whose invitation is unused: the expired first, then the soonest to expire', () => {
    expect(waitingInvitations(rows, NOW).map((r) => r.handle)).toEqual(['ops', 'late', 'dev'])
  })

  it('reads a pending invitation past its expiry as expired, as the server does', () => {
    expect(invitationState({ state: 'pending', expires_at: NOW - 1 }, NOW)).toBe('expired')
    expect(invitationState({ state: 'pending', expires_at: NOW + 1 }, NOW)).toBe('pending')
    expect(invitationState(undefined, NOW)).toBeUndefined()
    expect(nameTags(rows.find((r) => r.handle === 'late')!, NOW + 3_600_000).map((t) => t.text)).toEqual(['Invitation expired'])
  })

  it('tags the row Invited or Invitation expired, and counts it under Pending', () => {
    const tags = (h: string) => nameTags(rows.find((r) => r.handle === h)!, NOW).map((t) => t.text)
    expect(tags('dev')).toEqual(['Invited'])
    expect(tags('ops')).toEqual(['Invitation expired'])
    expect(tags('lead')).toEqual([])
    expect(pendingOf(rows.find((r) => r.handle === 'ops')!, NOW)).toEqual(["ops's invitation expired unused"])
    expect(filterRows(rows, 'pending', '', NOW).map((r) => r.handle)).toEqual(['dev', 'late', 'ops'])
  })

  it('titles an invitation by the workspaces the viewer shares, with the access when it is one (R102)', () => {
    const qa = teamRows({
      members: [
        { ws: 'PA', members: [member('qa')] },
        { ws: 'PB', members: [member('qa')] },
        { ws: 'PC', members: [member('qa', { access: 'admin' })] },
      ],
    })[0]
    const only = (...keys: string[]) => (ws: string) => keys.includes(ws)
    expect(invitationTo(qa, only('PA'))).toBe(' to PA, as a member')
    expect(invitationTo(qa, only('PC'))).toBe(' to PC, as an admin')
    expect(invitationTo(qa, only('PA', 'PB'))).toBe(' to PA and PB, as a member')
    expect(invitationTo(qa, only('PA', 'PB', 'PC'))).toBe(' to PA, PB and PC')
    expect(invitationTo(qa, only('BASIC'))).toBe('')
  })
})

describe('sharedWorkspaces (ui_team_shared_workspaces, ruling R109e)', () => {
  const paOnly = (ws: string) => ws === 'PA'

  it('names only the workspaces the viewer shares, and counts the rest', () => {
    expect(sharedText(sharedWorkspaces(['PA', 'PB'], undefined, paOnly))).toBe('PA and 1 workspace you are not in')
    expect(sharedText(sharedWorkspaces(['PB', 'PC'], undefined, paOnly))).toBe('2 workspaces you are not in')
    expect(sharedText(sharedWorkspaces(['PB'], undefined, paOnly))).toBe('a workspace you are not in')
    expect(sharedText(sharedWorkspaces(['PA'], undefined, paOnly))).toBe('PA')
  })

  it('never names a workspace the viewer is not in', () => {
    const text = sharedText(sharedWorkspaces(['PA', 'SECRET'], undefined, paOnly))
    expect(text).not.toContain('SECRET')
  })

  it('counts the workspaces a cut row did not list', () => {
    expect(sharedText(sharedWorkspaces(['PA'], 3, paOnly))).toBe('PA and 2 more')
    expect(sharedText(sharedWorkspaces(['PA', 'PB'], 4, paOnly))).toBe('PA, 1 workspace you are not in and 2 more')
  })

  it('names every workspace to an operator, who shares them all', () => {
    expect(sharedText(sharedWorkspaces(['PA', 'PB'], undefined, () => true))).toBe('PA, PB')
  })
})

describe('reachText (R100’s words, R102’s scope)', () => {
  it('states what the page covers for its scope and viewer', () => {
    expect(reachText('PA', false, 'Project A')).toBe('Who works in PA · Project A, with their access and roles there, and where each agent connects from.')
    expect(reachText('', true)).toBe('Everyone with an account on this Baton server, and the workspaces each is in.')
    expect(reachText('', false)).toBe('Everyone you share a workspace with, and the workspaces each is in.')
  })
})

describe('listedSessions (ui_latest_session_whole)', () => {
  const session = (id: string, started_at: number) => ({ id, started_at, kind: 'agent_run', actor: 'impl-1', acting_roles: { PA: 'implementer' } }) as SessionRow
  const whole = { latest_session: { ...session('s_2', 20), expires_at: 99 } } as Pick<ConnectionView, 'latest_session'>
  it('lists the latest from the connection read whole when the row was cut', () => {
    expect(listedSessions(undefined, whole, {}).map((x) => x.id)).toEqual(['s_2'])
    expect(listedSessions(undefined, whole, {})[0].row?.acting_roles).toEqual({ PA: 'implementer' })
  })
  it('lists the row’s latest before Details reads the connection, and every one once listed', () => {
    expect(listedSessions(undefined, undefined, { latest_session: { id: 's_1', started_at: 10 } })).toEqual([{ id: 's_1', started_at: 10 }])
    expect(listedSessions(undefined, undefined, {})).toEqual([])
    expect(listedSessions([session('s_1', 10), session('s_2', 20)], whole, {}).map((x) => x.id)).toEqual(['s_1', 's_2'])
  })
})

describe('the Arcs cell (team-arcs-permission.html’s .tarcs)', () => {
  const row = (handle: string, kind: 'human' | 'agent', memberships: TeamRow['memberships'], connections: ConnectionRow[] = []): TeamRow => ({ handle, name: handle, kind, memberships, connections, requests: [] })

  it('reads a person’s level in each workspace, an admin’s edit as admin, and nothing for none', () => {
    expect(arcsHeld(row('qa', 'human', [{ ws: 'PA', member: member('qa') }]))).toEqual([])
    expect(arcsHeld(row('pat', 'human', [{ ws: 'PA', member: member('pat', { arcs: 'propose' }) }, { ws: 'PB', member: member('pat', { arcs: 'edit' }) }]))).toEqual([
      { ws: 'PA', chip: 'projects · propose only', strong: false, asAdmin: false },
      { ws: 'PB', chip: 'projects · edit', strong: true, asAdmin: false },
    ])
    expect(arcsHeld(row('lead', 'human', [{ ws: 'PA', member: member('lead', { access: 'admin', arcs: 'edit' }) }]))).toEqual([{ ws: 'PA', chip: 'projects · edit', strong: true, asAdmin: true }])
  })

  it('reads an agent’s levels from its live connections, in the scope’s workspace, lowest first', () => {
    const conns = [
      connection('c1', 'plan-1', 'box-p', { scopes: ['read', 'arcs_approve'] }),
      connection('c2', 'plan-1', 'box-q', { scopes: ['read', 'arcs_propose'] }),
      connection('c3', 'plan-1', 'box-r', { scopes: ['read', 'arcs'], workspaces: ['PB'] }),
      connection('c4', 'plan-1', 'box-s', { scopes: ['read', 'arcs'], revoked_at: 5 }),
    ]
    const r = row('plan-1', 'agent', [{ ws: 'PA', member: agent('plan-1') }], conns)
    expect(arcsHeld(r, 'PA').map((x) => [x.chip, x.strong])).toEqual([['projects · propose only', false], ['projects · edit and approve', true]])
    expect(arcsHeld(r).map((x) => x.chip)).toEqual(['projects · propose only', 'projects · edit', 'projects · edit and approve'])
    expect(arcsHeld(row('impl-1', 'agent', [], [connection('c5', 'impl-1', 'box-a')]))).toEqual([])
  })
})
