// A Team row, opened (R121b), as team.html's .detail draws impl-1's: the
// rows carry no buttons, so a row's actions live here. A member's
// workspaces whole, with Edit and Remove for an admin of each, and a
// person's arcs permission in each (team/ArcsPermission); an
// operator's way to the account on Server admin; and an agent's
// connections (R97, R98's words): where it runs, its workspaces, its
// permissions, when it was last seen and how it came in, with their
// actions, and its requests to connect, each opening its card on /approve.
// Each part is led by a bold word and a muted note (.detail-head).
import { Fragment } from 'react'
import { Link } from 'react-router'
import type { ConnectionRow, MemberView } from '../../api/types'
import { ShowWhole } from '../../components/Whole'
import { Plus } from '../../icons'
import { leftText } from '../../lib/approvals'
import { foldedWords, shelve } from '../../lib/connections'
import { moreThanShown } from '../../lib/pages'
import type { TeamRow } from '../../lib/team'
import { Button } from '../../ui/Button'
import { Disclosure } from '../../ui/Disclosure'
import { ArcsPermission } from './ArcsPermission'
import { WorkspaceChip } from './Chip'
import { ConnectionItem, type ConnectionViewer, type GiveWays } from './Connections'
import c from './Connections.module.css'
import s from './Detail.module.css'

export interface DetailProps {
  row: TeamRow
  now: number
  viewer: ConnectionViewer
  cameIn: Record<string, string>
  reissue: { busy: boolean; run: (m: ConnectionRow) => Promise<void> }
  operator: boolean
  /** Whether the viewer may change who is in a workspace: its admin. */
  canEdit: (ws: string) => boolean
  editBusy: boolean
  onEdit: (ws: string, m: MemberView) => void
  onRemove: (ws: string, m: MemberView) => void
  /** A membership cut to its budget, fetched whole on request. */
  whole: { busyKey?: string; fetch: (ws: string, m: MemberView) => void }
  canAdd: boolean
  onAdd: () => void
  /** Add to a workspace… (R214): the viewer administers a workspace the agent is not in. */
  canAddTo?: boolean
  onAddTo?: () => void
  /** One permission given from a connection's card. */
  give: GiveWays
  onRevoke: (m: ConnectionRow) => void
  onRescope: (m: ConnectionRow) => void
  onRevokeSession: (id: string) => void
  /** A person's arcs permission, set by an admin of each workspace (BAT-D40). */
  arcs?: { canSet: (ws: string) => boolean; onSaved: (ws: string) => Promise<void> }
}

export function RowDetail({ row, now, viewer, cameIn, reissue, operator, canEdit, editBusy, onEdit, onRemove, whole, canAdd, onAdd, canAddTo, onAddTo, give, onRevoke, onRescope, onRevokeSession, arcs }: DetailProps) {
  // The connection the agent works through first, the ones it does not folded (BAT-68).
  const { front, folded } = shelve(row.connections)
  const rest = foldedWords(folded, now)
  const cards = (ms: ConnectionRow[]) => (
    <ul className={c.connections}>
      {ms.map((m) => (
        <ConnectionItem
          key={m.id}
          m={m}
          now={now}
          viewer={viewer}
          reissue={reissue}
          give={give}
          onRevoke={() => onRevoke(m)}
          onRescope={() => onRescope(m)}
          onRevokeSession={onRevokeSession}
          cameIn={cameIn[m.id]}
        />
      ))}
    </ul>
  )
  const asks = row.requests.filter((q) => q.state === 'pending' && q.expires_at > now)
  // A person's arcs permission in each workspace the viewer administers
  // (team-arcs-permission.html), under Access; an agent's level is its
  // connection's, set in the Connections grid.
  const arcsSets = row.kind !== 'agent' && arcs ? row.memberships.filter((x) => arcs.canSet(x.ws)) : []
  const several = row.memberships.length > 1
  const arcsPart = arcs && arcsSets.length > 0 && (
    <div data-testid="team-arcs">
      <div className={s.head}>
        <b>Projects permission</b>
        <span className={s.note}>for a person, none, propose only or edit; apart from access</span>
      </div>
      {arcsSets.map(({ ws, member }) => (
        <ArcsPermission key={ws} ws={ws} member={member} showWs={several} onSaved={() => arcs.onSaved(ws)} />
      ))}
    </div>
  )
  const memberships = (row.memberships.length > 0 || (operator && !row.asking) || canAddTo) && (
    <div className={s.members}>
      {/* A person's Access head for every viewer, as team-arcs-permission.html
          draws it; the arcs panel's choices below are an admin's alone. */}
      {row.kind !== 'agent' && row.memberships.length > 0 && (
        <div className={s.head} data-testid="team-access-head">
          <b>Access</b>
          <span className={s.note}>{several ? 'in each workspace, which an admin there changes' : `in ${row.memberships[0].ws}, which an admin here changes`}</span>
        </div>
      )}
      {row.kind === 'agent' && (
        <div className={s.head} data-testid="team-ws-head">
          <b>Workspaces</b>
          <span className={s.note}>its role in each, which an admin there changes</span>
          {canAddTo && (
            <Button size="sm" variant="ghost" icon={<Plus size={14} />} onClick={onAddTo} className={s.add} data-testid="team-add-to-workspace" aria-label={`Add ${row.handle} to a workspace…`}>
              Add to a workspace…
            </Button>
          )}
        </div>
      )}
      {row.memberships.map(({ ws, member: m }) => {
        const roles = m.roles ?? []
        const rolesText = roles.length ? (
          <span>
            {/* Each role whole; a wrap falls between them (round 3, R3-01). */}
            {roles.map((role, i) => (
              <Fragment key={role}>
                {i > 0 && ', '}
                <span className={s.nowrap}>{role}</span>
              </Fragment>
            ))}
          </span>
        ) : (
          !m.roles_count && <span className={s.faint}>no role</span>
        )
        return (
          <div key={ws} className={s.member} data-testid="team-membership" data-ws={ws}>
            {/* A person's access on the chip, then their roles; an agent's
                access is always agent, so its chip holds its roles. */}
            <WorkspaceChip ws={ws} text={m.access === 'agent' ? undefined : m.access} />
            <span className={s.roles} data-testid="team-roles">
              {rolesText}
              {m.truncated && <ShowWhole more={moreThanShown(roles.length, m.roles_count)} what={`of ${m.handle}'s roles in ${ws}`} busy={whole.busyKey === `${ws}/${m.handle}`} onClick={() => whole.fetch(ws, m)} />}
            </span>
            {canEdit(ws) && (
              // Edit, then Remove last, quiet until pointed at (round 1, R1-21).
              <span className={s.memberActions}>
                <Button size="sm" busy={editBusy} onClick={() => onEdit(ws, m)}>
                  Edit<span className="sr-only"> {m.handle} in {ws}</span>
                </Button>
                <Button size="sm" variant="ghost" data-tone="danger" onClick={() => onRemove(ws, m)}>
                  Remove<span className="sr-only"> {m.handle} from {ws}</span>
                </Button>
              </span>
            )}
          </div>
        )
      })}
      {arcsPart}
      {/* An operator reaches the account from here (round 1, R1-21). */}
      {operator && !row.asking && (
        <Link to={`/admin?q=${encodeURIComponent(row.handle)}`} className={s.account}>
          {row.handle}&rsquo;s account on Server admin
        </Link>
      )}
    </div>
  )
  return (
    <div id={`team-detail-${row.handle}`} className={s.detail} data-testid="team-detail" data-row={row.handle}>
      {/* A person's detail is their workspaces; an agent's starts with its
          connections, as team.html's does, its workspaces under them. */}
      {row.kind !== 'agent' && memberships}
      {row.kind === 'agent' && (
        <div data-testid="team-connections" data-agent={row.handle}>
          <div className={s.head} data-testid="team-detail-head">
            <b>Connections</b>
            <span className={s.note} data-testid="team-detail-note">
              each place it runs holds its own token and permissions
            </span>
            {canAdd && (
              <Button size="sm" variant="ghost" icon={<Plus size={14} />} onClick={onAdd} className={s.add} data-testid="team-add-connection">
                {/* Named for its target, so it is not a second "Enrol an
                    agent" beside the page's (round 2, R2-83); the target is
                    said to a screen reader (round 3, R3-01). */}
                Add a connection<span className="sr-only"> for {row.handle}</span>
              </Button>
            )}
          </div>
          {/* The requests to connect, which have no card here (round 3, R3-57). */}
          {asks.length > 0 && (
            <ul className={s.asks} data-testid="team-pending-list">
              {asks.map((q) => (
                <li key={q.id}>
                  <Link to={`/approve/${q.id}`}>{q.host_label} asks to connect</Link>
                  <span className={s.faint}> · {leftText(q.expires_at, now)}</span>
                </li>
              ))}
            </ul>
          )}
          {row.connections.length === 0 ? (
            !asks.length && <p className={s.none}>No connections you can see. An agent connects with an enrolment code, or asks with baton enroll --request.</p>
          ) : (
            <div className={c.shelf}>
              {cards(front)}
              {folded.length > 0 && (
                <Disclosure
                  plain
                  flush
                  className={c.folded}
                  testid="connections-folded"
                  summary={
                    <>
                      <b>{rest.what}</b>
                      {rest.when && ` · ${rest.when}`}
                    </>
                  }
                >
                  {cards(folded)}
                </Disclosure>
              )}
            </div>
          )}
        </div>
      )}
      {row.kind === 'agent' && memberships}
    </div>
  )
}
