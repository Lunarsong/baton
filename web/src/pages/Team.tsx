// Team (/team; ruling R102, the owner's answer to BAT-D5; R121b, as the
// blend's team.html draws it): one page for the people and agents the
// viewer works with. /w/:ws/admin/members opens it scoped to that workspace.
//
// - Scope comes from the workspace switcher: ?ws=PA for one workspace, none
//   for All workspaces. What All shows depends on the viewer: an operator
//   sees every account on the server, anyone else the members of their own
//   workspaces.
// - The header offers Add agent and Invite a person to those who may;
//   under All workspaces each asks which workspace. Add agent (R214) picks
//   agents that already exist, or A new agent…, which enrols one; an
//   agent's row offers Add to a workspace…, the same flow.
// - Waiting for you, at the top: the enrolment requests the viewer could
//   approve, each with Deny and "Review and approve", which opens its card
//   on /approve, then the people whose invitation is unused, with Reissue
//   link for an operator (team/Waiting; R102).
// - Chips (Everyone, People, Agents, Pending), a search and Sort (last
//   seen, name or kind) share one row (?chip=, ?q=, ?sort=); on a phone
//   the chips wrap and the search and Sort each take a row.
// - The list: Name, with what waits on the row as tags ("Invited", "1
//   request", "Asking to join"); Workspaces and
//   access, a chip with each workspace's tile; Arcs, the arcs permission
//   held (team-arcs-permission.html); Last seen, for agents; how
//   many connections an agent has; and a chevron. Rows carry no buttons: a
//   row opens to its detail (team/Detail), where its actions are, with an
//   agent's connections as team.html's compact cards. ?open=coord-1,lead
//   (or all) keeps rows open. On a phone the table is one panel of rows,
//   each its name and chevron, its workspaces, then last seen and its
//   connections, as team.html draws it at 390.
// - An agent no workspace read lists, asking to join, has a row of its own.
// - What the page notes (a connection the viewer confirms, who may change
//   members, where account actions are) is one quiet line at its foot.
// - Ruling R109e: an outside agent's workspaces are named only where the
//   viewer shares them, and counted otherwise.
//
// The reads: member.list per workspace; person.list and agent.list for an
// operator's All; person.list for an admin's or an operator's invitations,
// for one workspace when the page is scoped; connection.list and
// enrolment.list.
import { useEffect, useMemo, useRef, useState } from 'react'
import { Link, useLocation } from 'react-router'
import { api, call } from '../api/client'
import { getMember, keys, useAgents, useAllConnections, useConnections, useMembers, usePeople, useTeamMembers, useWorkspaces, useNeedsSection } from '../api/queries'
import type { ConnectionAddOut, ConnectionRow, MemberView } from '../api/types'
import { invalidate, useApi } from '../api/useApi'
import { Page } from '../components/Page'
import { ProblemNotice } from '../components/ProblemNotice'
import { useWholeRows } from '../components/Whole'
import { Agent as AgentIcon, Lock, Plus, User } from '../icons'
import { orList } from '../lib/addAgent'
import { ago, plural, shortId } from '../lib/format'
import { useNow, useQuery } from '../lib/hooks'
import { isDisabled,
  arcsHeld,
  chipCounts,
  CHIPS,
  chipOf,
  chipText,
  connectionCount,
  filterRows,
  lastSeenOf,
  nameTags,
  reachText,
  sharedWorkspaces,
  sortOf,
  sortRows,
  SORTS,
  teamRows,
  toConfirmBy,
  waitingInvitations,
  type TeamMembership,
  type TeamRow,
} from '../lib/team'
import { teamMarks, type Coordinators } from '../lib/coordinators'
import { mayChange } from '../lib/grid'
import { useSubmit } from '../lib/useSubmit'
import { useMe, useSession } from '../session'
import { Alert } from '../ui/Alert'
import { Badge } from '../ui/Badge'
import { Button } from '../ui/Button'
import { Chips } from '../ui/Chips'
import { CoordChip } from '../ui/CoordChip'
import { Tabs } from '../ui/Tabs'
import { Grid } from './team/Grid'
import { DisclosureChevron } from '../ui/Disclosure'
import { Dialog } from '../ui/Dialog'
import { EmptyState } from '../ui/EmptyState'
import { ErrorState } from '../ui/ErrorState'
import { SearchField } from '../ui/SearchField'
import { Select } from '../ui/Select'
import { Skeleton } from '../ui/Skeleton'
import { Table, type Column } from '../ui/Table'
import { useToast } from '../ui/Toast'
import { AgentTag, Avatar } from '../ui/Who'
import { useRequests } from './approve/requests'
import { ArcsGrant } from './team/ArcsGrant'
import { WorkspaceChip } from './team/Chip'
import { AddConnectionDialog, CodeDialog, PermissionsDialog, ReasonDialog, useProvenance, type ConnectionViewer } from './team/Connections'
import { AddAgentDialog, type AddAgentResult } from './team/AddAgent'
import { RowDetail } from './team/Detail'
import { GiveDialog } from './team/MayDo'
import { InvitationLink, InviteDialog, MemberDialog, RemoveMemberDialog, type ShownLink } from './team/MemberDialogs'
import { WaitingForYou } from './team/Waiting'
import f from './Forms.module.css'
import s from './Team.module.css'

export function TeamPage() {
  const me = useMe()
  const { isAdmin, membership, refresh } = useSession()
  const operator = me.person.operator
  const toast = useToast()
  const [params, set] = useQuery()
  const workspaces = useWorkspaces()
  const wsList = useMemo(() => workspaces.data?.workspaces ?? [], [workspaces.data])

  // The scope: ?ws= when the viewer can see that workspace (kept while the
  // list loads), else All.
  const wsParam = params.get('ws') ?? ''
  const wsKnown = !wsParam || !!membership(wsParam) || wsList.some((w) => w.key === wsParam)
  const scope = wsParam && (wsKnown || !workspaces.data) ? wsParam : ''
  const scopeName = wsList.find((w) => w.key === scope)?.name ?? membership(scope)?.name
  const admin = !!scope && isAdmin(scope)
  const chip = chipOf(params.get('chip'))
  const q = params.get('q') ?? ''
  const sort = sortOf(params.get('sort'))
  const view = params.get('view') === 'connections' ? 'connections' : 'people'
  const giveParam = params.get('give') ?? ''
  const openParam = params.get('open') ?? ''
  const open = useMemo(() => new Set(openParam.split(',').filter(Boolean)), [openParam])

  // The reads: one workspace's members, or All's (an operator's every
  // workspace, anyone else's own), every account for an operator's All,
  // the people whose invitations an admin or an operator sees, the
  // connections the viewer may list, and the requests they could approve.
  const allWs = useMemo(() => (operator ? wsList.map((w) => w.key) : me.memberships.map((m) => m.workspace)), [operator, wsList, me.memberships])
  const single = useMembers(scope || undefined)
  const many = useTeamMembers(scope || (operator && !workspaces.data) ? null : allWs)
  const everyone = operator && !scope
  const seesPeople = scope ? operator || isAdmin(scope) : operator || me.memberships.some((m) => m.access === 'admin')
  const people = usePeople(seesPeople, scope || undefined)
  const agents = useAgents(everyone)
  const scoped = useConnections(scope || undefined)
  const every = useAllConnections(!scope)
  // The coordinator's mark (BAT-D55 A): each workspace's coordinators
  // setting, which names agents by handle or role.
  const coordWs = scope ? [scope] : allWs
  const coordSets = useApi(coordWs.length ? `team.coordinators:${coordWs.join(',')}` : null, async () => {
    const out = new Map<string, Coordinators | undefined>()
    await Promise.all(
      coordWs.map(async (ws) => {
        const got = await call(() => api.GET('/v1/workspaces/{ws}/config', { params: { path: { ws } } })).catch(() => undefined)
        out.set(ws, got?.config?.coordinators)
      }),
    )
    return out
  })
  const connections = scope ? scoped : every
  const requests = useRequests()
  // Which requests wait on the viewer, and so the panel's count, come from
  // the Approve source that the Dashboard and Decide read (slice 2c plan,
  // section 0); the rows' words from the requests read.
  const approveSource = useNeedsSection('approve')

  const members = scope ? (single.data ? [{ ws: scope, members: single.data.members ?? [] }] : undefined) : many.data
  const memberRead = scope ? single : many
  const connectionList = useMemo(() => connections.data?.connections ?? [], [connections.data])
  const liveConnections = useMemo(() => connectionList.filter((c) => !c.revoked_at), [connectionList])
  // Requests that concern the scope and wait on the viewer: the Approve
  // source's request rows; before it is read, those listing the scope.
  const requestList = useMemo(() => {
    const owed = approveSource.data ? new Set((approveSource.data.rows ?? []).filter((r) => r.kind === 'enrolment_request').map((r) => r.object)) : undefined
    return (requests.data?.requests ?? []).filter(
      (r) => r.state === 'pending' && (!owed || owed.has(r.id)) && (!scope || (r.workspaces ?? []).includes(scope) || (r.workspaces_count ?? 0) > (r.workspaces ?? []).length),
    )
  }, [requests.data, scope, approveSource.data])
  const mine = (ws: string) => operator || !!membership(ws)
  const manages = (c: ConnectionRow) => operator || (scope ? isAdmin(scope) : (c.workspaces ?? []).some((w) => isAdmin(w)))
  const changes = (c: ConnectionRow) => mayChange(c, { operator, isAdmin })
  const viewer: ConnectionViewer = { manages, changes, mine, me: me.person.handle }

  // A code waiting to be used, and sessions, change outside this page: look
  // again every few seconds while a code waits, and now and then otherwise.
  const waiting = connectionList.some((c) => !c.enrolled_at && !c.revoked_at)
  const now = useNow(waiting ? 1000 : 15_000)
  const reloadConnections = connections.reload
  useEffect(() => {
    const t = setInterval(() => void reloadConnections(), waiting ? 3000 : 15000)
    return () => clearInterval(t)
  }, [waiting, reloadConnections])

  // A membership cut to its budget (appendix C2) is fetched whole on
  // request, from its own workspace, and before it is edited.
  const whole = useWholeRows<TeamMembership>(
    (x) => `${x.ws}/${x.member.handle}`,
    async (x) => ({ ws: x.ws, member: await getMember(x.ws, x.member.handle) }),
  )
  const rows = useMemo(() => {
    const ms = (members ?? []).map((x) => ({ ws: x.ws, members: whole.show(x.members.map((member) => ({ ws: x.ws, member }))).map((t) => t.member) }))
    return teamRows({
      members: ms,
      people: seesPeople ? (people.data?.people ?? undefined) : undefined,
      agents: everyone ? (agents.data?.agents ?? undefined) : undefined,
      everyone,
      connections: connectionList,
      requests: requestList,
      now,
    })
    // whole.show is a fresh function each render; its rows are its state.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [members, everyone, seesPeople, people.data, agents.data, connectionList, requestList, now, whole.busyKey, whole.error])
  const myConfirms = rows.reduce((n, r) => n + toConfirmBy(r, me.person.handle), 0)
  const invitations = waitingInvitations(rows, now)

  const provenance = useProvenance(connectionList, connectionList.some(manages))
  const shown = sortRows(filterRows(rows, chip, q, now), sort)
  const counts = chipCounts(rows, q, now)

  const toggle = (handle: string) => {
    const now = openParam === 'all' ? new Set(shown.map((r) => r.handle)) : new Set(open)
    if (now.has(handle)) now.delete(handle)
    else now.add(handle)
    set({ open: [...now].join(',') })
  }
  const opened = (handle: string) => openParam === 'all' || open.has(handle)

  // Who may invite and enrol, and where: an admin of the workspace (an
  // operator too must be one to change members); an operator adds a
  // connection anywhere.
  const adminWs = wsList.filter((w) => isAdmin(w.key))
  const inviteChoices = scope ? undefined : adminWs
  const canInvite = scope ? admin : adminWs.length > 0
  const enrolChoices = scope ? undefined : operator ? wsList : adminWs
  const canEnrol = scope ? admin || operator : (enrolChoices ?? []).length > 0

  // Dialogs.
  const [inviting, setInviting] = useState(false)
  const [link, setLink] = useState<ShownLink>()
  const [editing, setEditing] = useState<{ ws: string; member: MemberView }>()
  const [removing, setRemoving] = useState<{ ws: string; member: MemberView }>()
  const [connecting, setConnecting] = useState<{ agent?: string; choices?: { key: string; name: string }[]; startWs?: string; newHandle?: string }>()
  const [adding, setAdding] = useState<{ agent?: string; choices?: { key: string; name: string }[] }>()
  type Code = { title: string; out: Pick<ConnectionAddOut, 'enrolment_code' | 'enroll_command' | 'code_expires_at'> }
  const [code, setCode] = useState<Code>()
  // Add agent's separate connections, each code shown once after the one before.
  const laterCodes = useRef<Code[]>([])
  const added = (r: AddAgentResult) => {
    setAdding(undefined)
    const who = [...r.extended, ...r.codes.map((c) => c.agent)]
    toast(`${who.join(', ')} ${who.length === 1 ? 'is' : 'are'} in ${r.ws}${r.codes.length ? `; ${r.codes.map((c) => c.host).join(', ')} enrol${r.codes.length === 1 ? 's' : ''} with the code shown` : ''}.`, 'success')
    const codes = r.codes.map((c) => ({ title: `Enrol ${c.host}`, out: c.out }))
    laterCodes.current = codes.slice(1)
    setCode(codes[0])
    const shut = who.filter((h) => !opened(h))
    if (shut.length) set({ open: [...open, ...shut].join(',') })
    afterConnections()
    invalidate(keys.agents)
    invalidate(keys.members(r.ws))
  }
  const [rescoping, setRescoping] = useState<ConnectionRow>()
  const [giving, setGiving] = useState<{ m: ConnectionRow; scope: string }>()
  const [revoking, setRevoking] = useState<ConnectionRow>()
  const [endingSession, setEndingSession] = useState<string>()
  const edit = useSubmit(async (ws: string, m: MemberView) => setEditing({ ws, member: m.truncated ? await getMember(ws, m.handle) : m }))
  const reissue = useSubmit(async (c: ConnectionRow) => {
    const r = await call(() => api.POST('/v1/agents/{handle}/connections/{id}/enrolment-code', { params: { path: { handle: c.agent, id: c.id } } }))
    setCode({ title: `New code for ${c.host_label}`, out: r })
    void connections.reload()
  })
  // A person's invitation link again (person.reset_link, operators only),
  // shown once; earlier links stop working.
  const reissueLink = useSubmit(async (handle: string) => {
    const r = await call(() => api.POST('/v1/people/{handle}/reset-link', { params: { path: { handle } } }))
    setLink({ title: `New link for ${handle}`, url: r.reset_link, expiresAt: r.reset_link_expires_at })
    invalidate(keys.people)
  })
  const afterMembers = async (ws: string) => {
    whole.reset()
    invalidate(keys.members(ws))
    invalidate(keys.team)
    invalidate(keys.workspaces)
    await refresh().catch(() => {})
  }
  // C's way in ticks from the connections read after a change's refetch (rowsRead).
  const [rowsRead, setRowsRead] = useState(true)
  const afterConnections = () => {
    setRowsRead(false)
    const read = connections.reload().finally(() => setRowsRead(true))
    invalidate(keys.team)
    if (scope) invalidate(keys.connections(scope))
    return read
  }
  // A connection's permissions changed. C's way in: what was added to one is
  // offered for others, in the grid with those lacking it ticked.
  const permissionsChanged = (text: string, added: string[]) => {
    const give = added[0]
    toast(
      give ? (
        <>
          {text}{' '}
          <button type="button" className={s.linkBtn} onClick={() => set({ view: 'connections', give })} data-testid="give-to-others">
            Give {give} to others…
          </button>
        </>
      ) : (
        text
      ),
      'success',
    )
    return afterConnections()
  }

  const title = scope ? `Team of ${scope}` : 'Team'
  const loadingFirst = (memberRead.loading && !memberRead.data) || (operator && !scope && !workspaces.data)
  // The Agents strip's chip opens Team at the agent's row (R102): the row is scrolled to once the rows are read.
  const { hash } = useLocation()
  useEffect(() => {
    if (loadingFirst || !hash.startsWith('#member-')) return
    document.getElementById(decodeURIComponent(hash.slice(1)))?.scrollIntoView({ block: 'center' })
  }, [hash, loadingFirst])
  const failed = memberRead.error && !memberRead.data

  const columns: Column<TeamRow>[] = [
    {
      key: 'who',
      header: 'Name',
      role: 'primary',
      className: s.nameCol,
      render: (r) => (
        <span className={s.who}>
          {/* The face, as team.html's .tname draws it: a person's circle,
              an agent's squircle with its badge, and its Agent tag says so
              in words; a person's kind is said to a screen reader (R1-47,
              R1-56). The face and the handle never part (round 2, R2-21).
              An agent asking to join has the dashed face; a person whose
              invitation is unused has their own, tagged Invited. */}
          {r.kind !== 'agent' && <span className="sr-only">person </span>}
          <span className={s.whoKey}>
            <Avatar handle={r.handle} kind={r.kind === 'agent' ? 'agent' : 'human'} size={28} pending={!!r.asking} />
            <strong className={s.handle}>{r.handle}</strong>
          </span>
          {r.name && r.name !== r.handle && (
            <span className={s.name} data-testid="team-display-name">
              {r.name}
            </span>
          )}
          {r.handle === me.person.handle && (
            <span className={s.you} data-testid="team-you">
              you
            </span>
          )}
          {r.kind === 'agent' && <AgentTag />}
          {teamMarks(r, (ws) => coordSets.data?.get(ws)).coordinator && <CoordChip />}
          {teamMarks(r, (ws) => coordSets.data?.get(ws)).admin && <CoordChip admin />}
          {r.account?.operator && <AgentTag testid="team-operator">operator</AgentTag>}
          {isDisabled(r) && <Badge tone="danger">disabled</Badge>}
          {/* What waits on the row, each part a badge of its own (R121b):
              the accent for what waits on the viewer, else the quiet one. */}
          {nameTags(r, now, me.person.handle).map((t) => (
            <span key={t.text} data-testid="team-tag" className={s.tag}>
              <Badge tone={t.outline ? 'neutral' : 'accent'}>{t.text}</Badge>
            </span>
          ))}
        </span>
      ),
    },
    {
      // No phone role: on a phone the row lays its own cells out, as
      // team.html does at 390 (Team.module.css).
      key: 'workspaces',
      header: scope ? 'Access' : 'Workspaces and access',
      className: s.wsCol,
      render: (r) => {
        if (r.asking) {
          // What it asks to join, named where the viewer shares it (R109e).
          const asked = [...new Set(r.requests.flatMap((q) => (q.workspaces ?? []).map((w) => w.split(' ')[0])))]
          const shared = sharedWorkspaces(asked, undefined, mine)
          return (
            <span className={s.wsList}>
              {shared.names.map((w) => (
                <WorkspaceChip key={w} ws={w} text="requested" />
              ))}
              {shared.notMine > 0 && <span className={f.muted}>{plural(shared.notMine, 'workspace')} you are not in</span>}
            </span>
          )
        }
        return r.memberships.length ? (
          <span className={s.wsList}>
            {r.memberships.map(({ ws, member }) => {
              const c = chipText(member)
              return <WorkspaceChip key={ws} ws={ws} text={c.text} title={`${ws}: ${c.title}`} />
            })}
          </span>
        ) : (
          <span className={f.muted}>no workspace</span>
        )
      },
    },
    {
      // team-arcs-permission.html's Arcs, after access: the level held as
      // its chip, an admin's "as admin", "–" for none (gone on a phone);
      // under All workspaces a person's each beside its workspace's tile.
      key: 'arcs',
      header: 'Projects',
      className: s.arcsCol,
      render: (r) => {
        const held = arcsHeld(r, scope || undefined)
        if (!held.length)
          return (
            <span className={s.arcsNone} data-testid="team-arcs-cell">
              <span aria-hidden="true">–</span>
              <span className="sr-only">No projects permission</span>
            </span>
          )
        return (
          <span className={s.arcs} data-testid="team-arcs-cell">
            {held.map((a) => (
              <span key={`${a.ws}-${a.chip}`} className={s.arcsOne}>
                {!scope && a.ws && <WorkspaceChip ws={a.ws} />}
                <span className={a.strong ? s.arcsStrong : s.arcsPerm}>{a.chip}</span>
                {a.asAdmin && <span className={s.arcsAs}>as admin</span>}
              </span>
            ))}
          </span>
        )
      },
    },
    {
      // Agents only: no read says when a person was last seen (R121b).
      key: 'seen',
      header: 'Last seen',
      className: s.seenCol,
      render: (r) => {
        if (r.kind !== 'agent') return null
        const at = lastSeenOf(r)
        if (at) return <span className={s.seen}>{ago(at, now)}</span>
        // Never: a new agent, or one whose connections' use the viewer may read.
        const known = r.asking || r.connections.some(manages)
        return known ? <span className={s.seen}>never</span> : null
      },
    },
    {
      key: 'connections',
      header: 'Connections',
      className: s.connCol,
      render: (r) => {
        if (r.kind !== 'agent') return null
        if (r.asking)
          return (
            <span className={s.conn}>
              {[...new Set(r.requests.map((q) => q.host_label))].join(', ')}
            </span>
          )
        const n = connectionCount(r)
        return <span className={s.conn}>{n ? plural(n, 'connection') : 'none'}</span>
      },
    },
    {
      // team.html's .open-btn: the row's one control, a disclosure; a
      // press anywhere else on the row does the same with a mouse.
      key: 'open',
      header: '',
      label: 'Details',
      className: s.chevCol,
      render: (r) => {
        const isOpen = opened(r.handle)
        return (
          <Button
            size="sm"
            variant="ghost"
            className={s.chevron}
            icon={<DisclosureChevron open={isOpen} size={16} />}
            aria-expanded={isOpen}
            aria-controls={isOpen ? `team-detail-${r.handle}` : undefined}
            aria-label={`${r.handle}: details${r.kind === 'agent' ? ' and connections' : ''}`}
            onClick={() => toggle(r.handle)}
            data-testid="team-row-toggle"
          />
        )
      },
    },
  ]

  // The page's one quiet line (R121b): what waits on the viewer to confirm,
  // who may change members, and where account actions are.
  // The admins to ask: on an operator's row of a workspace they are outside (BAT-84), else among the members the page lists.
  const scopeAdmins = wsList.find((w) => w.key === scope)?.admins ?? (single.data?.members ?? []).filter((m) => m.access === 'admin' && m.kind === 'human' && !m.disabled).map((m) => m.handle)
  const notes = [
    myConfirms > 0 && (
      <span key="confirm" data-testid="team-confirm-line">
        {myConfirms === 1 ? '1 connection waits' : `${myConfirms} connections wait`} for you to confirm on <Link to="/me#connections">your account</Link>.
      </span>
    ),
    scope && !admin && (
      <span key="read-only" data-testid="members-read-only">
        Only an admin of {scope} can add, change or remove members{operator ? ' (operators too must be admins here)' : ''}.{scopeAdmins.length ? ` Ask ${orList(scopeAdmins)}.` : ''}
      </span>
    ),
    operator && (
      <span key="admin" data-testid="team-admin-note">
        Disabling an account, resetting a password and the operator flag are in <Link to="/admin">Server admin</Link>.
      </span>
    ),
  ].filter(Boolean)

  return (
    <Page
      // The page's name; its scope is in the sub-line, once (the switcher shows it too).
      title="Team"
      // team.html's .phead h1: 28 / 34 at 800, 24 / 30 on a phone.
      titleClassName={s.title}
      docTitle={title}
      testid="team-page"
      // team.html's frame, 1,180 pixels, and on a phone the head's actions under the title (round 3, R3-01, R3-05).
      roomy
      item
      actionsEnd
      // team.html's .phead p: the body's role, 15 / 22, muted.
      sub={<span className={s.sub}>{reachText(scope, operator, scopeName)}</span>}
      // team.html's two: the secondary first, the one primary last (R92,
      // R110); on a phone they share the row in equal halves.
      actions={
        canEnrol || canInvite ? (
          <div className={s.acts}>
            {canEnrol && (
              <Button icon={<AgentIcon size={14} />} onClick={() => setAdding({ choices: enrolChoices })} data-testid="team-add-agent">
                Add agent
              </Button>
            )}
            {canInvite && (
              <Button variant="primary" icon={<Plus size={14} />} onClick={() => setInviting(true)}>
                Invite a person
              </Button>
            )}
          </div>
        ) : undefined
      }
    >
      {/* team.html's .phead ends 22 pixels above what follows it. */}
      <div className={s.body}>
      <ArcsGrant where={scope ? scopeName || scope : 'a workspace'} admins={scope ? single.data?.members?.filter((m) => m.access === 'admin').map((m) => m.handle) : undefined} />
      {wsParam && !wsKnown && workspaces.data && (
        <Alert tone="warning" testid="team-unknown-ws">
          You are not in a workspace called {wsParam}, or it does not exist, so this shows every workspace you can see.
        </Alert>
      )}

      <WaitingForYou
        requests={requestList}
        invitations={invitations}
        operator={operator}
        reissue={reissueLink}
        error={requests.error}
        known={requests.data !== undefined}
        now={now}
        mine={mine}
      />

      {/* What Team shows: people and agents, or the connections' permissions
          as a grid (BAT-38, part D). */}
      <Tabs
        label="Team shows"
        value={view}
        onChange={(v) => set({ view: v === 'connections' ? v : '' })}
        tabs={[
          { id: 'people', label: 'People and agents', count: memberRead.data ? rows.length : '–' },
          { id: 'connections', label: 'Connections', count: connections.data ? liveConnections.length : '–' },
        ]}
      />

      {view === 'connections' ? (
        <>
          <ProblemNotice error={connections.error} />
          {connections.loading && !connections.data ? (
            <Skeleton kind="rows" what="Loading the connections" />
          ) : (
            <Grid rows={liveConnections} viewer={{ operator, isAdmin }} workspaces={wsList} give={giveParam || undefined} onGiven={() => set({ give: '' })} read={rowsRead} onSaved={afterConnections} />
          )}
        </>
      ) : (
      <>
      {/* team.html's .team-tools: the chips, a compact search and Sort, one row. */}
      <div className={s.tools} data-testid="team-tools">
        <Chips
          label="Show"
          value={chip}
          onChange={(v) => set({ chip: v === 'everyone' ? '' : v })}
          chips={CHIPS.map((x) => ({
            id: x.id,
            label:
              x.id === 'people' ? (
                <>
                  <User size={14} />
                  {x.label}
                </>
              ) : x.id === 'agents' ? (
                <>
                  <AgentIcon size={14} />
                  {x.label}
                </>
              ) : (
                x.label
              ),
            count: memberRead.data ? counts[x.id] : '–',
          }))}
          className={s.chips}
          testid="team-chips"
        />
        {/* The kit's one search field, as Decide's (round 2, R2-25). */}
        <SearchField label="Search by handle or host" placeholder="Search by handle or host" value={q} onChange={(v) => set({ q: v })} className={s.search} testid="team-search" />
        <Select label="Sort" hideLabel className={s.sort} value={sort} onChange={(e) => set({ sort: e.target.value === 'seen' ? '' : e.target.value })} options={SORTS.map((x) => ({ value: x.id, label: x.label }))} data-testid="team-sort" />
      </div>

      {failed ? (
        <ErrorState inline error={memberRead.error} what={scope ? `${scope}'s members` : 'Your team'} title={scope ? `${scope}'s members could not be read.` : 'Your team could not be read.'} onRetry={() => memberRead.reload()} />
      ) : (
        <>
          {memberRead.error ? <ProblemNotice error={memberRead.error} /> : null}
          <ProblemNotice error={connections.error ?? people.error ?? agents.error ?? whole.error ?? edit.error ?? reissue.error} />
          {loadingFirst ? (
            <Skeleton kind="rows" what="Loading the team" />
          ) : (
            <div className={s.list} data-testid="team-list">
              <Table
                rows={shown}
                rowKey={(r) => r.handle}
                rowId={(r) => `member-${r.handle}`}
                rowTestId="team-row"
                rowClass={(r) => (opened(r.handle) ? s.openRow : undefined)}
                onRowClick={(r) => toggle(r.handle)}
                columns={columns}
                detail={(r) =>
                  opened(r.handle) ? (
                    <RowDetail
                      row={r}
                      now={now}
                      viewer={viewer}
                      cameIn={provenance}
                      reissue={reissue}
                      operator={operator}
                      canEdit={(ws) => isAdmin(ws)}
                      editBusy={edit.busy}
                      onEdit={(ws, m) => void edit.run(ws, m)}
                      onRemove={(ws, m) => setRemoving({ ws, member: m })}
                      whole={{ busyKey: whole.busyKey, fetch: (ws, m) => void whole.fetchWhole({ ws, member: m }) }}
                      canAdd={r.kind === 'agent' && !r.asking && (operator || r.memberships.some((x) => isAdmin(x.ws)))}
                      onAdd={() =>
                        setConnecting({
                          agent: r.handle,
                          choices: scope ? undefined : wsList.filter((w) => r.memberships.some((x) => x.ws === w.key) && (operator || isAdmin(w.key))),
                        })
                      }
                      canAddTo={r.kind === 'agent' && !r.asking && (enrolChoices ?? wsList.filter((w) => operator || isAdmin(w.key))).some((w) => !r.memberships.some((x) => x.ws === w.key))}
                      onAddTo={() => setAdding({ agent: r.handle, choices: (enrolChoices ?? wsList.filter((w) => operator || isAdmin(w.key))).filter((w) => !r.memberships.some((x) => x.ws === w.key)) })}
                      give={{ ask: (m, sc) => setGiving({ m, scope: sc }), done: permissionsChanged, reread: afterConnections }}
                      onRevoke={setRevoking}
                      onRescope={setRescoping}
                      onRevokeSession={setEndingSession}
                      arcs={{ canSet: (ws) => isAdmin(ws), onSaved: afterMembers }}
                    />
                  ) : null
                }
                empty={
                  <EmptyState title={q || chip !== 'everyone' ? 'Nobody matches.' : 'Nobody here yet.'} testid="team-empty">
                    {q || chip !== 'everyone' ? (
                      <Button size="sm" onClick={() => set({ q: '', chip: '' })}>
                        Show everyone
                      </Button>
                    ) : canInvite ? (
                      'Invite a person, or add an agent.'
                    ) : (
                      'An admin adds people and agents to a workspace.'
                    )}
                  </EmptyState>
                }
              />
            </div>
          )}
        </>
      )}
      </>
      )}

      {notes.length > 0 && (
        <p className={s.foot} data-testid="team-foot">
          <Lock size={14} />
          <span>
            {notes.map((n, i) => (
              <span key={i}>
                {i > 0 && ' '}
                {n}
              </span>
            ))}
          </span>
        </p>
      )}
      </div>

      {inviting && (
        <InviteDialog
          ws={scope || undefined}
          choices={inviteChoices}
          onClose={() => setInviting(false)}
          onInvited={async (ws, l) => {
            setInviting(false)
            if (l) setLink(l)
            invalidate(keys.people)
            await afterMembers(ws)
          }}
        />
      )}
      {link && (
        <Dialog title={link.title} onClose={() => setLink(undefined)} wide footer={<Button onClick={() => setLink(undefined)}>Done</Button>}>
          <InvitationLink link={link} />
        </Dialog>
      )}
      {editing && <MemberDialog ws={editing.ws} member={editing.member} onClose={() => setEditing(undefined)} onSaved={async () => (setEditing(undefined), await afterMembers(editing.ws))} />}
      {removing && <RemoveMemberDialog ws={removing.ws} member={removing.member} onClose={() => setRemoving(undefined)} onRemoved={async () => (setRemoving(undefined), await afterMembers(removing.ws))} />}
      {connecting && (
        <AddConnectionDialog
          ws={scope || undefined}
          startWs={connecting.startWs}
          choices={connecting.choices}
          agent={connecting.agent}
          newHandle={connecting.newHandle}
          title={connecting.agent ? `Add a connection for ${connecting.agent}` : 'Enrol an agent'}
          onClose={() => setConnecting(undefined)}
          onAdded={(out, host, agent) => {
            setConnecting(undefined)
            setCode({ title: `Enrol ${host}`, out })
            // The new connection shows under its agent, opened.
            if (!opened(agent)) set({ open: [...open, agent].join(',') })
            afterConnections()
            invalidate(keys.team)
            if (scope) invalidate(keys.members(scope))
          }}
        />
      )}
      {adding && (
        <AddAgentDialog
          ws={adding.agent ? undefined : scope || undefined}
          choices={adding.choices ?? (scope && scopeName ? [{ key: scope, name: scopeName }] : undefined)}
          agent={adding.agent}
          onClose={() => setAdding(undefined)}
          onDone={added}
          onNew={(typed, ws) => {
            setAdding(undefined)
            setConnecting({ choices: scope ? undefined : enrolChoices, startWs: ws, newHandle: typed })
          }}
        />
      )}
      {code && <CodeDialog key={code.out.enrolment_code} title={code.title} out={code.out} now={Date.now()} onClose={() => setCode(laterCodes.current.shift())} />}
      {rescoping && (
        <PermissionsDialog
          m={rescoping}
          onClose={() => setRescoping(undefined)}
          onDone={(text, added) => {
            setRescoping(undefined)
            void permissionsChanged(text, added)
          }}
        />
      )}
      {giving && (
        <GiveDialog
          m={connectionList.find((c) => c.id === giving.m.id) ?? giving.m}
          scope={giving.scope}
          reread={afterConnections}
          onClose={() => setGiving(undefined)}
          onDone={(text, added) => {
            setGiving(undefined)
            void permissionsChanged(text, added)
          }}
        />
      )}
      {revoking && (
        <ReasonDialog
          title={`Disconnect ${revoking.host_label}`}
          lead="Its token is revoked and its sessions end; their long-polls close within a second. An admin of only some of its workspaces removes only theirs."
          action="Disconnect"
          onClose={() => setRevoking(undefined)}
          send={async (reason) => {
            const r = await call(() => api.POST('/v1/agents/{handle}/connections/{id}/revoke', { params: { path: { handle: revoking.agent, id: revoking.id } }, body: { reason } }))
            const c = r.connection
            toast(
              c.revoked
                ? `${revoking.host_label} disconnected; ${plural(r.sessions_ended, 'session')} ended.`
                : `${plural(c.workspaces_removed, 'workspace')} removed from ${revoking.host_label}; it stays connected for the rest.`,
              'success',
            )
            setRevoking(undefined)
            afterConnections()
          }}
        />
      )}
      {endingSession && (
        <ReasonDialog
          title={`Revoke session ${shortId(endingSession)}`}
          lead="The session ends now; its next request is refused."
          action="Revoke session"
          onClose={() => setEndingSession(undefined)}
          send={async (reason) => {
            await call(() => api.POST('/v1/sessions/{id}/revoke', { params: { path: { id: endingSession } }, body: { reason } }))
            toast(`Session ${shortId(endingSession)} ended.`, 'success')
            setEndingSession(undefined)
            afterConnections()
          }}
        />
      )}
    </Page>
  )
}
