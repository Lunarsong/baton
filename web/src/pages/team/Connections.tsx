// An agent's connections on Team (ruling R102; BAT-68): one card per place
// the agent runs, each saying which it is, whether the agent works through
// it now and what it may do there, with the rest under Details. Enrol an
// agent (and an agent's own Add a connection) shows the code, the command
// and a countdown once. A connection's own operations are under its agent's
// path, /v1/agents/{handle}/connections/{id}.
//
// A connection.list row is a summary (appendix C2; slice 1 ruling R14): its
// latest live session in brief and how many there are, never every one;
// "Details" fetches it whole with connection.get, and "+n more" lists its
// live sessions with session.list. What a live session holds and where it
// acts is session.get's, read for a card in use.
//
// How a connection came in, for admins: "under coord-1's grant g_…DE3B,
// given by lead" or "via request er_…ZDSX, approved by lead". Connection
// rows carry neither id, so the page joins on the ids the server does give:
// each grant's uses name their connections, and each approved request
// names its connection (useProvenance).
//
// Ruling R109e (the proposals review's PS-24): a connection's workspaces
// are named only where the viewer shares them; the rest are a count.
import { useEffect, useId, useRef, useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { api, ApiError, call } from '../../api/client'
import { hasAccount, rereadTeam, useAgents, useConfig, useMembers, usePeople, useWorkspaces } from '../../api/queries'
import type { ConnectionAddOut, ConnectionRow, ConnectionUpdateBody, ConnectionView, SessionRow, SessionView } from '../../api/types'
import { useApi } from '../../api/useApi'
import { CheckList } from '../../components/CheckList'
import { GiveButton, PermissionConfirm } from '../../components/PermissionConfirm'
import { ProblemNotice } from '../../components/ProblemNotice'
import { Secret, ShownOnce } from '../../components/Secret'
import { ShowWhole } from '../../components/Whole'
import { Host } from '../../icons'
import { agentMessage } from '../../lib/agentMessage'
import { ago, countdown, dateTime, limitText, plural, shortId, until } from '../../lib/format'
import { allPages, moreThanShown } from '../../lib/pages'
import { checkHandle } from '../../lib/password'
import { BINDING_LABEL, BINDING_WORDS, CHOSEN_SCOPES, connectionConfirm, NEW_CONNECTION_SCOPES, retick, scopeChange, SCOPE_ORDER, SCOPE_WORDS, type Binding, type NewTicks } from '../../lib/approvals'
import { lateCode, madeBefore, newAgentAdminOnly, notKnown } from '../../lib/addAgent'
import { defaultRoleOf } from '../../lib/configCards'
import { asksFirst, givenWords, inUse, maySlots, withScope } from '../../lib/connections'
import { listedSessions, sharedText, sharedWorkspaces } from '../../lib/team'
import { ARC_SCOPES, LEVEL_WORDS, levelOf, scopeName } from '../../lib/grid'
import { newNameHint, refusedWords, runners, type Refused } from '../../lib/newAgent'
import { mayHaveStored, useIdemKey, useSteps, useSubmit, type Step } from '../../lib/useSubmit'
import { useMe, useSession } from '../../session'
import { Badge } from '../../ui/Badge'
import { Button } from '../../ui/Button'
import { Dialog, FootNote } from '../../ui/Dialog'
import { Select } from '../../ui/Select'
import { TextArea, TextField } from '../../ui/TextField'
import f from '../Forms.module.css'
import s from './Connections.module.css'
import { ShortId } from '../../ui/ShortId'
import { WorkspaceTile } from '../../ui/WorkspaceTile'
import { cx } from '../../lib/cx'
import { AT_ONCE, MayDo, NotGiven, sendScopes } from './MayDo'
import { RolePicker } from './RolePicker'
import { useTell } from './tell'

/** A connection's state in words: revoked, enrolled, or waiting for its code. */
export function connectionStatus(m: Pick<ConnectionRow, 'revoked_at' | 'revoke_reason' | 'enrolled_at' | 'code_expires_at'>, now: number): { text: string; tone: 'success' | 'warning' | 'danger' | 'neutral' } {
  if (m.revoked_at) return { text: `revoked ${ago(m.revoked_at, now)}${m.revoke_reason ? `: ${m.revoke_reason}` : ''}`, tone: 'danger' }
  // The usual state, a past event: muted words, not a green pill (round 2, R2-50).
  if (m.enrolled_at) return { text: `enrolled ${ago(m.enrolled_at, now)}`, tone: 'neutral' }
  if (m.code_expires_at && m.code_expires_at > now) return { text: `waiting for enrolment, code expires ${until(m.code_expires_at, now)}`, tone: 'warning' }
  return { text: 'waiting for enrolment; the code expired: reissue it', tone: 'warning' }
}

/** Giving one permission from a card: what asks first, and what follows once it is given. */
export interface GiveWays {
  ask: (m: ConnectionRow, scope: string) => void
  /** Says it, and reads the connections again. */
  done: (text: string, added: string[]) => Promise<void>
  reread: () => Promise<void>
}

const getSession = async (id: string) => (await call(() => api.GET('/v1/sessions/{id}', { params: { path: { id } } }))).session

/** What a connection's row offers its viewer: managing it, and the workspaces it may name. */
export interface ConnectionViewer {
  /** May revoke it and end its sessions. */
  manages: (m: ConnectionRow) => boolean
  /** May change its permissions and reissue its code: the server's rule for connection.update and connection.reissue_code (mayChange). */
  changes: (m: ConnectionRow) => boolean
  /** Whether the viewer shares a workspace (an operator shares every one). */
  mine: (ws: string) => boolean
  /** The viewer's handle: a connection they answer for links to where they confirm it. */
  me: string
}

/** How recently a session must have held baton wait's long-poll to read as listening. */
export const LISTENING_MS = 2 * 60_000

/**
 * Whether a live session listens for Baton's events, holding baton wait's
 * long-poll: "listening" within LISTENING_MS of its last; "starting" when it
 * never has and started within LISTENING_MS, as it has not had the chance;
 * else "not listening for N min" since then, or since it started.
 */
export function listeningText(sess: { started_at: number; listened_at?: number }, now: number): { text: string; on: boolean; starting?: boolean } {
  const last = sess.listened_at ?? 0
  if (last > 0 && now - last < LISTENING_MS) return { text: 'listening', on: true }
  if (last === 0 && now - sess.started_at < LISTENING_MS) return { text: 'starting', on: false, starting: true }
  const min = Math.max(1, Math.floor((now - Math.max(last, sess.started_at)) / 60_000))
  return { text: `not listening for ${min < 120 ? `${min} min` : `${Math.floor(min / 60)} h`}`, on: false }
}

/**
 * A connection's workspaces as the viewer may be told them (R109e): each
 * shared one a tile with its key, read to a screen reader as the key, then
 * the rest in words ("and 1 workspace you are not in").
 */

export function WorkspaceList({ shared }: { shared: ReturnType<typeof sharedWorkspaces> }) {
  // sharedText's words, the names drawn as tiles: "PA and 1 workspace you are not in".
  const full = sharedText(shared)
  const rest = shared.names.length ? full.slice(shared.names.join(', ').length) : full
  return (
    <>
      {shared.names.map((w, i) => (
        <span key={w} className={s.tileItem}>
          {i > 0 && <span className="sr-only">, </span>}
          <WorkspaceTile ws={w} size="sm" spoken />
        </span>
      ))}
      {rest && <span className={s.rest}>{rest}</span>}
    </>
  )
}

/** The most sessions of one connection its card reads whole. */
const SESSIONS_READ = 10

/**
 * One connection of an agent, on a card (BAT-68): which one it is, the host
 * and whether the agent works through it now, over one quiet line; and what
 * the agent may do there (MayDo), each permission it lacks a button that
 * gives it. What waits on someone stands on the card: a code not used yet,
 * with Reissue code, and one not confirmed. Details opens the rest under
 * them: where it came from, who answers for it, what its token takes
 * (connection.get), its live sessions, the latest first, then every one on
 * request (session.list with connection= and live=true), each with Revoke
 * session for those who manage it; then Edit permissions, which also takes
 * them away, and Disconnect.
 */
export function ConnectionItem({
  m,
  now,
  viewer,
  reissue,
  give,
  onRevoke,
  onRescope,
  onRevokeSession,
  cameIn,
}: {
  m: ConnectionRow
  cameIn?: string
  now: number
  viewer: ConnectionViewer
  reissue: { busy: boolean; run: (m: ConnectionRow) => Promise<void> }
  give: GiveWays
  onRevoke: () => void
  onRescope: () => void
  onRevokeSession: (id: string) => void
}) {
  const manages = viewer.manages(m)
  const [open, setOpen] = useState(false)
  const [whole, setWhole] = useState<ConnectionView>()
  const [sessions, setSessions] = useState<SessionRow[]>()
  // Sessions fetched whole (session.get) in place of their cut rows.
  const [wholeSessions, setWholeSessions] = useState<Record<string, SessionView>>({})
  const sessionWhole = useSubmit(async (id: string) => {
    const got = await getSession(id)
    setWholeSessions((x) => ({ ...x, [id]: got }))
  })
  // Details: the connection whole and its sessions, under the card's row.
  const details = useSubmit(async () => {
    setWhole((await call(() => api.GET('/v1/agents/{handle}/connections/{id}', { params: { path: { handle: m.agent, id: m.id } } }))).connection)
  })
  const listSessions = () =>
    allPages(
      (cursor?: string) => call(() => api.GET('/v1/sessions', { params: { query: { connection: m.id, live: true, limit: 200, cursor } } })),
      'sessions',
    )
  const allSessions = useSubmit(async () => setSessions((await listSessions()).sessions ?? []))
  // A revoked connection has no live sessions; one that changed since the
  // sessions were listed lists them again.
  const live = m.live_sessions
  useEffect(() => {
    setSessions(undefined)
  }, [live, m.latest_session?.id])
  // Details shows the connection whole: a row newer than it (an edit of its
  // permissions, a revoke) reads it whole again.
  const wholeVersion = whole?.version
  useEffect(() => {
    if (wholeVersion === undefined || wholeVersion >= m.version) return
    let current = true
    call(() => api.GET('/v1/agents/{handle}/connections/{id}', { params: { path: { handle: m.agent, id: m.id } } }))
      .then((r) => current && setWhole(r.connection))
      .catch(() => current && setWhole(undefined))
    return () => {
      current = false
    }
  }, [wholeVersion, m.version, m.agent, m.id])
  // What its live sessions hold and where they act, which its row does not
  // say. Not read, or refused: the card says what the connection holds.
  const latest = m.latest_session?.id
  const using = useApi(inUse(m) ? `team.connection-sessions:${m.id}:${m.version}:${live}:${latest ?? ''}` : null, async () => {
    const ids = live === 1 && latest ? [latest] : ((await listSessions()).sessions ?? []).map((x) => x.id)
    return Promise.all(ids.slice(0, SESSIONS_READ).map(getSession))
  }).data
  // One press gives it, at once; a stronger one asks first (Team's dialog).
  const idem = useIdemKey()
  const [giving, setGiving] = useState<string>()
  const giveOne = useSubmit(async (scope: string) => {
    setGiving(scope)
    try {
      await sendScopes(m, withScope(m, scope), idem)
      await give.done(givenWords(m, scope), [scope])
    } catch (e) {
      // The row may have changed meanwhile: the next press goes by what it is now.
      void give.reread()
      throw e
    } finally {
      setGiving(undefined)
    }
  })
  const st = connectionStatus(whole ?? m, now)
  const listedWs = whole?.workspaces ?? m.workspaces ?? []
  // A row cut to its budget names only the first workspaces: "and n more".
  const shared = sharedWorkspaces(listedWs, whole ? undefined : m.workspaces_count, viewer.mine)
  // Where its sessions act, said when that is not every workspace it lists.
  const everyAct = [...new Set((using ?? []).flatMap((x) => Object.keys(x.acting_roles)))]
  const acts = everyAct.length < listedWs.length ? everyAct.filter(viewer.mine).sort() : []
  const lastUse = whole?.last_use
  const lastUsedAt = lastUse?.at ?? m.last_used_at
  // The live sessions Details lists (listedSessions).
  const listed = listedSessions(sessions, whole, m)
  const moreSessions = sessions ? 0 : live - listed.length
  const host = whole?.host_label ?? m.host_label
  const detailsId = `connection-details-${m.id}`
  const mayChange = viewer.changes(m)
  const responsible = whole?.responsible ?? m.responsible
  const confirmed = m.responsible_confirmed_at ? (
    '· confirmed'
  ) : m.responsible === viewer.me ? (
    // The viewer confirms it: the tag leads there and says where
    // (audit F31; round 1, R1-47), in the accent of what waits on
    // the viewer, not a warning (R1-14).
    <Link to="/me#connections" className={s.confirmLink} title="You confirm it on your account page">
      <Badge tone="accent">
        not confirmed<span className="sr-only">: confirm it on your account</span>
      </Badge>
    </Link>
  ) : (
    <Badge outline title={`${m.responsible} confirms this on their account page`}>
      not confirmed
    </Badge>
  )
  return (
    <li className={s.connection} data-testid="connection" data-host={m.host_label} data-open={open ? '' : undefined}>
      <div className={s.which}>
        <div className={s.host} data-testid="connection-host">
          <Host size={14} />
          <strong>{host}</strong>
          {st.tone !== 'neutral' ? (
            // A long state wraps in its column rather than being cut.
            <Badge tone={st.tone} className={s.status}>
              <span data-testid="connection-status">{st.text}</span>
            </Badge>
          ) : live > 0 ? (
            <span className={s.inUse}>
              <span className={s.dot} aria-hidden="true" />
              <span data-testid="connection-status">in use now</span>
              {acts.length > 0 && (
                <span className={s.acts} data-testid="connection-acts">
                  in {acts.map((w) => <WorkspaceTile key={w} ws={w} size="sm" spoken />)}
                </span>
              )}
            </span>
          ) : (
            <span className={s.notInUse} data-testid="connection-status">
              not in use
            </span>
          )}
        </div>
        <div className={s.lines} data-testid="connection-seen">
          <span data-testid="connection-last-use">
            {m.last_used_at
              ? `${live > 0 ? 'seen' : 'last used'} ${ago(m.last_used_at, now)}`
              : // When it was last used is told to those who manage it: only to them is a missing time "never".
                m.enrolled_at && !m.revoked_at && `enrolled ${ago(m.enrolled_at, now)}${manages && live === 0 ? ', never used' : ''}`}
          </span>
          {live > 1 && ` · ${plural(live, 'live session')}`}
          {live > 0 && m.latest_session && <Listening s={m.latest_session} now={now} />}
          {(m.last_used_at || (m.enrolled_at && !m.revoked_at)) && <span className={s.between}> · </span>}
          <span className={s.second}>
            <ShortId id={m.id} label="Connection" className={s.idv} />
            {!m.responsible_confirmed_at && !m.revoked_at && (
              <>
                {' '}
                · {responsible} is responsible {confirmed}
              </>
            )}
          </span>
        </div>
        {!m.revoked_at && !m.enrolled_at && manages && mayChange && (
          <Button size="sm" className={s.reissue} onClick={() => void reissue.run(m)} busy={reissue.busy}>
            Reissue code
          </Button>
        )}
      </div>
      {!m.revoked_at && (
        <div className={s.may} data-testid="connection-may">
          {/* A permission is the connection's, so it holds in every workspace it lists. */}
          <div className={s.eyebrow}>
            What {m.agent} may do in{' '}
            <span className={s.workspaces} data-testid="connection-workspaces">
              <WorkspaceList shared={shared} />
            </span>
          </div>
          <MayDo
            slots={maySlots(m, using)}
            host={m.host_label}
            busy={giving}
            give={mayChange ? (scope) => (asksFirst(scope) ? give.ask(m, scope) : void giveOne.run(scope)) : undefined}
          />
        </div>
      )}
      <Button
        size="sm"
        variant="ghost"
        className={s.details}
        onClick={() => {
          setOpen(!open)
          setWhole(undefined)
          if (!open) void details.run()
        }}
        aria-expanded={open}
        aria-controls={open ? detailsId : undefined}
      >
        {open ? 'Hide details' : 'Details'}
      </Button>
      <NotGiven host={m.host_label} error={giveOne.error} />
      <ProblemNotice error={details.error ?? allSessions.error ?? sessionWhole.error} />
      {open && (
        <div className={s.more} id={detailsId}>
          <dl className={s.facts}>
            {m.enrolled_at && (
              <>
                <dt>Enrolled</dt>
                <dd>{dateTime(m.enrolled_at)}</dd>
              </>
            )}
            {cameIn && (
              <>
                <dt>Came in</dt>
                <dd data-testid="connection-came-in">{cameIn}</dd>
              </>
            )}
            <dt>Responsible</dt>
            <dd>
              {responsible} {confirmed}
            </dd>
            {lastUsedAt && (
              <>
                <dt>Last used</dt>
                <dd data-testid="connection-used-from">
                  {ago(lastUsedAt, now)}
                  {lastUse?.address ? ` from ${lastUse.address}` : ''}
                  {lastUse?.install_id && (
                    <>
                      {' '}
                      · install <ShortId id={lastUse.install_id} label="Install" className={s.idv} />
                    </>
                  )}
                </dd>
              </>
            )}
            {whole && (
              <>
                <dt>Works from</dt>
                <dd>{BINDING_WORDS[whole.address_binding as Binding] ?? whole.address_binding}</dd>
                <dt>Token expires</dt>
                <dd>{whole.expires_at ? dateTime(whole.expires_at) : 'never'}</dd>
              </>
            )}
          </dl>
          <div>
            <h2 className={s.sessionsTitle}>{plural(live, 'live session')}</h2>
            {listed.length > 0 && (
              <ul className={s.sessionList}>
                {listed.map((x) => {
                  // A session row cut to its budget names only the first acting
                  // roles and cuts its model: "+N more" fetches it whole
                  // (session.get; finding budgets-08).
                  const sw = wholeSessions[x.id]
                  const roles = sw?.acting_roles ?? x.row?.acting_roles ?? {}
                  const moreRoles = sw ? 0 : moreThanShown(Object.keys(roles).length, x.row?.acting_roles_count)
                  const model = sw ? sw.model : x.row?.model
                  return (
                    <li key={x.id} className={s.session} data-testid="live-session">
                      <ShortId id={x.id} label="Session" className={s.idv} />
                      {x.row && (
                        <span>
                          {Object.entries(roles)
                            .filter(([w]) => viewer.mine(w))
                            .map(([w, r]) => `${w}=${r}`)
                            .join(', ')}
                          {moreRoles > 0 && ` and ${moreRoles} more`}
                        </span>
                      )}
                      <span>
                        started {ago(x.started_at, now)}
                        {x.row?.last_seen_at ? `, seen ${ago(x.row.last_seen_at, now)}` : ''}
                        {x.row && <Listening s={x.row} now={now} />}
                        {model ? ` · ${model}` : ''}
                        {sw?.harness ? ` · ${sw.harness}${sw.harness_version ? ` ${sw.harness_version}` : ''}` : ''}
                      </span>
                      {x.row && !sw && (x.row.truncated || moreRoles > 0) && (
                        <ShowWhole more={moreRoles} what={`of session ${shortId(x.id)}`} busy={sessionWhole.busy} onClick={() => void sessionWhole.run(x.id)} />
                      )}
                      {manages && (
                        <Button size="sm" variant="danger" className={cx(s.quietDanger, s.revoke)} onClick={() => onRevokeSession(x.id)}>
                          Revoke session
                        </Button>
                      )}
                    </li>
                  )
                })}
              </ul>
            )}
            {moreSessions > 0 && (
              <ShowWhole more={listed.length > 0 ? moreSessions : 0} what={`live sessions of ${m.host_label}`} busy={allSessions.busy} onClick={() => void allSessions.run()} />
            )}
          </div>
          {!m.revoked_at && manages && (
            <div className={s.actions} data-testid="connection-actions">
              {mayChange && (
                <Button size="sm" onClick={onRescope} data-testid="connection-rescope">
                  Edit permissions<span className="sr-only"> of {m.host_label}</span>
                </Button>
              )}
              <Button size="sm" variant="danger" className={s.quietDanger} onClick={onRevoke} data-testid="connection-disconnect">
                Disconnect<span className="sr-only"> {m.host_label}</span>
              </Button>
            </div>
          )}
        </div>
      )}
    </li>
  )
}

/** The code, its command and a countdown, shown once. */
export function CodeDialog({ title, out, now, onClose }: { title: string; out: Pick<ConnectionAddOut, 'enrolment_code' | 'enroll_command' | 'code_expires_at'>; now: number; onClose: () => void }) {
  const left = out.code_expires_at - now
  // Esc or the close button, before anything was copied, asks first: the
  // code is shown once, and only Reissue code gives another. Done closes.
  const [copied, setCopied] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const close = () => (copied || confirming || left <= 0 ? onClose() : setConfirming(true))
  return (
    <Dialog
      title={title}
      onClose={close}
      wide
      footer={
        confirming ? (
          <>
            <Button onClick={() => setConfirming(false)}>Keep it open</Button>
            <Button variant="danger" onClick={onClose}>
              Close without copying
            </Button>
          </>
        ) : (
          <Button onClick={onClose}>Done</Button>
        )
      }
    >
      {confirming && (
        <p role="alert" className={s.confirmClose}>
          Nothing was copied. Once this closes, the code is not shown again; Reissue code gives a new one.
        </p>
      )}
      <ShownOnce>Shown once: copy the command now. A new code voids this one.</ShownOnce>
      <Secret label="Enrolment code" value={out.enrolment_code} testId="enrolment-code" onCopied={() => setCopied(true)} />
      <Secret label="Command to run where the agent runs" value={out.enroll_command} testId="enroll-command" oneLine onCopied={() => setCopied(true)} />
      <Secret
        label="Message for the agent"
        value={agentMessage(out.enroll_command, out.code_expires_at, window.location.origin)}
        testId="agent-message"
        lines
        onCopied={() => setCopied(true)}
      />
      <p className={s.countdown} role="timer" aria-live="off" data-testid="code-countdown">
        {left > 0 ? (
          <>
            The code expires in <strong>{countdown(out.code_expires_at, now)}</strong> and is void after 5 wrong attempts.
          </>
        ) : (
          <>The code has expired: reissue it.</>
        )}
      </p>
    </Dialog>
  )
}

/** The Agent select's choice for an agent that is not a member of the workspace yet. */
const OTHER_AGENT = '*other'

/**
 * Enrol an agent (Add agent's A new agent…, which starts on another agent
 * with the handle typed there), and Add a connection for one: a connection is one place
 * an agent runs and signs in from, with its own token, and its code and
 * command are shown once afterwards. Without a workspace (Team's All
 * workspaces) it asks which one first, from choices. The agent is one of
 * the workspace's agent members, or another agent named by its handle, which
 * joins the workspace with the role given before its connection is added; a
 * name no agent has yet makes one there, by the workspace's admin or an
 * operator, in one write (BAT-322). A refusal of the name, or of one more
 * new agent this month, shows under it (lib/newAgent.ts). An agent's own "Add a connection" starts with that agent chosen. Each power its
 * permissions give is confirmed once, at Add, and sent as the server's
 * confirm (R95(a)). Until the workspace's agents are read, Add cannot be
 * pressed and says so beside it, so no agent is taken that was not on show;
 * Cancel sends nothing more, and says what was already made (BAT-265).
 */
export function AddConnectionDialog({
  ws: fixedWs,
  choices,
  agent: preset,
  newHandle,
  startWs,
  title,
  onClose,
  onAdded,
}: {
  ws?: string
  /** The workspaces the viewer may add a connection in, when no ws is given. */
  choices?: { key: string; name: string }[]
  agent?: string
  /** Add agent's A new agent…: another agent, with the handle typed there, if any. */
  newHandle?: string
  /** The workspace chosen first, of choices. */
  startWs?: string
  title: string
  onClose: () => void
  onAdded: (out: ConnectionAddOut, host: string, agent: string) => void
}) {
  const me = useMe()
  const { isAdmin, membership } = useSession()
  const operator = me.person.operator
  const [ws, setWs] = useState(fixedWs ?? (startWs && choices?.some((w) => w.key === startWs) ? startWs : choices?.[0]?.key) ?? '')
  const members = useMembers(ws || undefined)
  const workspaces = useWorkspaces()
  const people = usePeople()
  const idem = useIdemKey()
  const idemAgent = useIdemKey()
  const idemMember = useIdemKey()
  const all = members.data?.members ?? []
  const agents = all.filter((m) => m.kind === 'agent')
  const humans = all.filter((m) => m.kind === 'human' && (m.access === 'admin' || m.access === 'member'))
  const [agent, setAgent] = useState(preset ?? (newHandle !== undefined ? OTHER_AGENT : ''))
  const [otherHandle, setOtherHandle] = useState(newHandle ?? '')
  // Undefined until the person changes it: till then it is the workspace's default role for new agents (its config's default_role).
  const [typedRole, setRole] = useState<string>()
  const [host, setHost] = useState('')
  const [wss, setWss] = useState<string[]>(ws ? [ws] : [])
  const [ticks, setTicks] = useState<NewTicks>({ ticked: [...NEW_CONNECTION_SCOPES] })
  const scopes = ticks.ticked
  const [binding, setBinding] = useState<'subnet' | 'exact' | 'off'>('subnet')
  // The person chosen, else the viewer; none where the workspace does not have them.
  const [chosenHuman, setResponsible] = useState(me.person.handle)
  const responsible = humans.some((m) => m.handle === chosenHuman) ? chosenHuman : ''
  const [days, setDays] = useState('')
  const [checked, setChecked] = useState(false)
  // Adding decide, propose or provision confirms once, at Add (R95(a), revised).
  const [confirming, setConfirming] = useState(false)
  // The steps a submit has already taken, so a retry after a later step's
  // refusal does not take them again.
  const done = useRef<{ handle: string; account?: boolean; joined: string[] }[]>([])
  const doneFor = (h: string) => {
    const at = done.current.find((d) => d.handle === h) ?? { handle: h, joined: [] }
    if (!done.current.includes(at)) done.current.push(at)
    return at
  }
  // Cancelled after an account or a membership was made: the words for it take the focus.
  const [left, setLeft] = useState(false)
  const tell = useTell()
  const leftRef = useRef<HTMLParagraphElement>(null)
  useEffect(() => {
    if (left) leftRef.current?.focus()
  }, [left])
  const noteId = useId()
  const powers = SCOPE_ORDER.filter((sc) => scopes.includes(sc) && CHOSEN_SCOPES.includes(sc))
  const other = agent === OTHER_AGENT
  const config = useConfig(other && ws && (membership(ws) || isAdmin(ws)) ? ws : undefined)
  const startRole = defaultRoleOf(config.data?.config)
  const role = typedRole ?? startRole
  const handle = other ? otherHandle.trim() : agent
  const person = (people.data?.people ?? []).some((p) => p.handle === handle)

  // The first agent member, or, in a workspace with none, another agent.
  const loaded = !!members.data
  useEffect(() => {
    if (!agent && loaded) setAgent(agents.length ? agents[0].handle : OTHER_AGENT)
  }, [agent, agents, loaded])
  // Until the members arrive there is no agent to choose and nobody to
  // answer for it, so Add cannot be pressed; a read that failed is offered again.
  const waits = !!ws && (!loaded || !agent)
  const unread = !loaded && !!members.error
  const notChosen = unread && !members.loading ? 'Not read' : waits ? 'Loading…' : 'Choose a person…'
  // Try again goes away once they are read: the focus it had goes to the agent.
  const retried = useRef(false)
  const formRef = useRef<HTMLFormElement>(null)
  useEffect(() => {
    if (!loaded || !retried.current) return
    retried.current = false
    if (!document.activeElement || document.activeElement === document.body) formRef.current?.querySelector<HTMLElement>('select[name="agent"]')?.focus()
  }, [loaded])

  const chooseWs = (key: string) => {
    setWs(key)
    setWss([key])
    setAgent(preset ?? (other ? OTHER_AGENT : ''))
    setConfirming(false)
  }

  const hostError = !/^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$/.test(host) ? 'Letters, digits, ".", "_" and "-"; at most 40. baton enroll must be given the same label.' : ''
  const daysError = days && !(Number(days) >= 1 && Number(days) <= 3650) ? '1 to 3650 days, or empty for no expiry.' : ''
  const handleError = !other ? '' : !handle ? "The agent's handle." : person ? `${handle} is a person: invite them instead.` : checkHandle(handle)
  const roleError = other && !role.trim() ? 'The role it acts in, in this workspace.' : ''
  const choosable = (workspaces.data?.workspaces ?? []).filter((w) => operator || isAdmin(w.key))

  const wsName = workspaces.data?.workspaces?.find((w) => w.key === ws)?.name ?? ws
  // A refusal in the form's own words: under the name, or above the form (BAT-322).
  const [refused, setRefused] = useState<Refused>()
  const nameRefused = other && refused?.at === 'name' && (refused.name === undefined || refused.name === handle) ? refused : undefined
  useEffect(() => {
    if (refused?.at === 'name') formRef.current?.querySelector<HTMLElement>('input[name="agent_handle"]')?.focus()
  }, [refused])
  // Whether the name is one of an agent on show, so Add adds that one; the server is asked again when it is pressed.
  const listed = (useAgents(other).data?.agents ?? []).some((a) => a.handle === handle)
  const made = other && done.current.some((d) => d.handle === handle && d.joined.includes(ws))
  // A new agent is made for ws and is in no other: a connection for a second one would be refused, the agent already made (BAT-322).
  const startsIn = other && (made || !listed)
  const chosenWss = startsIn ? wss.filter((k) => k === ws) : wss

  // Whether the request on its way, or refused, adds an agent that has an account.
  const adding = useRef(false)
  // The new agent whose making got no answer.
  const lost = useRef('')
  const runs = runners(people.data?.people ?? [])

  /** Makes the agent in the workspace, or adds one that has an account; the name is one or the other's when the server is asked. */
  const join = async (step: Step, exists: boolean) => {
    const was = done.current.find((d) => d.handle === handle)
    if (was?.joined.includes(ws)) return
    const roles = [role.trim()]
    // One whose making got no answer is asked for again, under the same key: it may be in the workspace already.
    adding.current = !!was || exists || (lost.current !== handle && (await hasAccount('agent', handle)))
    if (adding.current) {
      await step(handle, idemMember, (k) => call(() => api.POST('/v1/workspaces/{ws}/members', { params: { path: { ws } }, body: { handle, access: 'agent', roles, idempotency_key: k } })))
    } else {
      const body = { handle, workspace: ws, roles, ...(nameRefused?.like ? { confirm: ['like_handle' as const] } : {}) }
      try {
        await step(handle, idemAgent, (k) => call(() => api.POST('/v1/agents', { body: { ...body, idempotency_key: k } })), JSON.stringify(body))
      } catch (e) {
        if (mayHaveStored(e)) lost.current = handle
        throw e
      }
      doneFor(handle).account = true
    }
    adding.current = false
    doneFor(handle).joined.push(ws)
  }

  const submit = useSteps(async (step) => {
    const exists = addsExisting.current === handle
    addsExisting.current = ''
    adding.current = false
    try {
      await steps(step, exists)
    } catch (e) {
      const words = e instanceof ApiError ? refusedWords(e.problem, { name: handle, ws, wsName, operator, now: Date.now(), adding: adding.current ? runs : undefined }) : undefined
      if (!words || (words.at === 'name' && !other)) throw e
      setRefused(words)
      if (words.at === 'form') throw new ApiError({ ...(e as ApiError).problem, detail: words.text, fix: '', who_can: undefined })
      // Said under the name, and nowhere else.
      throw new DOMException(words.text, 'AbortError')
    }
  })
  // The name refused as in use, when it is the agent meant: it is added, and none is made.
  const addsExisting = useRef('')

  async function steps(step: Step, exists: boolean) {
    if (other) await join(step, exists)
    const r = await step(
      handle,
      idem,
      (k) =>
        call(() =>
          api.POST('/v1/agents/{handle}/connections', {
            params: { path: { handle } },
            body: {
              host_label: host,
              workspaces: chosenWss,
              scopes: scopes as (typeof SCOPE_ORDER)[number][],
              confirm: connectionConfirm(scopes),
              address_binding: binding,
              responsible,
              ...(days ? { expires_in_days: Number(days) } : {}),
              idempotency_key: k,
            },
          }),
        ),
      undefined,
      () => tell(lateCode(handle, host), ...chosenWss),
    )
    onAdded(r, host, handle)
  }

  const close = () =>
    void submit.cancel(() => {
      if (done.current.length) {
        setLeft(true)
        return rereadTeam(...done.current.flatMap((d) => d.joined))
      }
      onClose()
      if (submit.unanswered) tell(notKnown(submit.unanswered), ...chosenWss)
    })

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    // The form's own button makes one, unless it answers what Add NAME asked.
    if (!confirming) addsExisting.current = ''
    go()
  }
  const addExisting = () => {
    addsExisting.current = handle
    go()
  }
  function go() {
    if (waits) return
    setChecked(true)
    if (!ws || !handle || handleError || roleError || hostError || daysError || chosenWss.length === 0 || scopes.length === 0 || !responsible) return
    if (powers.length && !confirming) setConfirming(true)
    else run()
  }
  const run = () => {
    setRefused(undefined)
    void submit.run()
  }

  const note = submit.stopping ?? (unread && !members.loading ? 'Nothing can be added until this is read: try again above.' : waits ? `Loading the members of ${ws}…` : '')

  const agentOptions = [
    // The field shows what Add would send, listed or not, and never the first of the choices in its place.
    ...(other || agents.some((a) => a.handle === agent) ? [] : [{ value: agent, label: !agent ? notChosen : loaded ? `${agent} (not in ${ws} now)` : agent }]),
    ...agents.map((a) => ({ value: a.handle, label: `${a.handle} (${(a.roles ?? []).join(', ') || 'no role'})` })),
    ...(preset ? [] : [{ value: OTHER_AGENT, label: ws ? `Another agent, not in ${ws} yet…` : 'Another agent…' }]),
  ]

  if (left)
    return (
      <Dialog title={title} onClose={onClose} wide footer={<Button onClick={onClose}>Close</Button>}>
        <p data-testid="add-connection-left" tabIndex={-1} ref={leftRef}>
          {madeBefore(done.current, !!submit.unanswered)}
        </p>
      </Dialog>
    )
  const workspaceField = !fixedWs && (
    <Select
      label="Workspace"
      name="workspace"
      value={ws}
      onChange={(e) => chooseWs(e.target.value)}
      options={(choices ?? []).map((w) => ({ value: w.key, label: `${w.key} · ${w.name}` }))}
      error={checked && !ws ? 'Choose the workspace it joins.' : undefined}
    />
  )
  // An operator outside the workspace reads none of its agents, and a new one is its admins' to add: the sentence, and no form (BAT-84).
  if (ws && !membership(ws) && !isAdmin(ws)) {
    const row = workspaces.data?.workspaces?.find((w) => w.key === ws)
    return (
      <Dialog title={title} onClose={onClose} wide footer={<Button onClick={onClose}>Close</Button>}>
        {workspaceField}
        <p data-testid="new-agent-admin-only">{newAgentAdminOnly({ wsName: row?.name ?? ws, admins: row?.admins ?? [] })}</p>
      </Dialog>
    )
  }
  return (
    <Dialog
      title={title}
      onClose={close}
      wide
      footer={
        <>
          <FootNote id={noteId} text={note} quiet={unread && !members.loading} />
          {/* While Add runs, Cancel ends it; before, a confirmation's takes back the asking. */}
          <Button onClick={confirming && !submit.busy ? () => setConfirming(false) : close}>Cancel</Button>
          {confirming && !nameRefused?.like ? (
            <GiveButton type="submit" form="add-connection" busy={submit.busy} blocked={waits} aria-describedby={noteId}>
              Give these permissions
            </GiveButton>
          ) : (
            <Button type="submit" form="add-connection" variant="primary" busy={submit.busy} blocked={waits} aria-describedby={noteId}>
              {nameRefused?.like ? 'Make it anyway' : other && !made && !listed ? 'Make the agent' : 'Add connection'}
            </Button>
          )}
        </>
      }
    >
      <form id="add-connection" ref={formRef} onSubmit={onSubmit} noValidate>
        <ProblemNotice error={submit.error} />
        <p className={f.muted}>A connection is one place the agent runs and signs in from, with its own token. Its code and command are shown once.</p>
        {workspaceField}
        <Select
          label="Agent"
          name="agent"
          value={agent}
          onChange={(e) => setAgent(e.target.value)}
          options={agentOptions}
          hint={preset ? undefined : 'An agent can also ask to join: it runs baton enroll --request where it runs, and its request waits for you on the Dashboard and on Team.'}
        />
        {unread && (
          <ProblemNotice
            title={`${ws}’s members could not be read.`}
            error={members.error}
            action={
              <Button size="sm" busy={members.loading} onClick={() => ((retried.current = true), void members.reload())} data-testid="try-again">
                Try again
              </Button>
            }
          />
        )}
        {other && (
          <div className={f.row}>
            <TextField
              label="Agent's handle"
              name="agent_handle"
              value={otherHandle}
              onChange={(e) => setOtherHandle(e.target.value)}
              autoCapitalize="none"
              spellCheck={false}
              hint={
                made
                  ? `${handle} is made, and is in ${ws}. What is left is its connection.`
                  : operator
                    ? `It joins ${ws || 'the workspace'} as an agent; a name no agent has yet makes a new one.`
                    : newNameHint(ws, runs)
              }
              error={(checked && handleError) || nameRefused?.text}
            />
            <RolePicker ws={ws} label="Role" name="agent_role" value={role} onChange={setRole} placeholder="e.g. implementer" hint={startRole ? `The role its sessions act in there. It starts on ${ws}’s default for new agents, ${startRole}: choose another, or type a new one.` : 'The role its sessions act in there: choose one in use, or type a new one.'} error={checked ? roleError || undefined : undefined} />
          </div>
        )}
        {nameRefused?.taken && (
          <Button size="sm" onClick={addExisting} data-testid="add-existing">
            Add {handle}
          </Button>
        )}
        <TextField
          label="Host label"
          name="host_label"
          value={host}
          onChange={(e) => setHost(e.target.value)}
          placeholder="e.g. box-b"
          hint="The label this connection enrols with; a code pasted anywhere else is refused."
          error={checked ? hostError || undefined : undefined}
          autoCapitalize="none"
          spellCheck={false}
        />
        <CheckList
          legend="Workspaces"
          items={choosable.filter((w) => !startsIn || w.key === ws).map((w) => ({ value: w.key, label: `${w.key} · ${w.name}` }))}
          value={chosenWss}
          onChange={setWss}
          hint={startsIn && choosable.length > 1 ? 'A new agent starts in one workspace: you can add it to another afterwards.' : 'The agent must be a member of each.'}
          error={checked && chosenWss.length === 0 ? 'Choose at least one workspace.' : undefined}
        />
        <div className={f.row}>
          <CheckList
            legend="Permissions"
            items={PERMISSION_ITEMS}
            value={scopes}
            onChange={(v) => {
              setTicks((was) => retick(was, v))
              setConfirming(false)
            }}
            error={checked && scopes.length === 0 ? 'Choose at least one permission.' : undefined}
          />
          <Select
            // The shared words for where a token works from (round 3, R3-60).
            label={BINDING_LABEL}
            name="address_binding"
            value={binding}
            onChange={(e) => setBinding(e.target.value as typeof binding)}
            options={[
              { value: 'subnet', label: BINDING_WORDS.subnet },
              { value: 'exact', label: BINDING_WORDS.exact },
              { value: 'off', label: BINDING_WORDS.off },
            ]}
          />
        </div>
        <div className={f.row}>
          <Select label="Responsible human" name="responsible" value={responsible} onChange={(e) => setResponsible(e.target.value)} options={[...(responsible ? [] : [{ value: '', label: notChosen, disabled: true }]), ...humans.map((h) => h.handle)]} hint="They confirm the connection under their account page." error={checked && !responsible ? 'Choose who answers for it.' : undefined} />
          <TextField label="Token expires after (days)" name="expires_in_days" inputMode="numeric" value={days} onChange={(e) => setDays(e.target.value)} hint="Empty: the token never expires." error={checked ? daysError || undefined : undefined} />
        </div>
        {confirming && <PermissionConfirm who={handle} powers={powers} />}
      </form>
    </Dialog>
  )
}

/** The permissions as checkboxes, each with what it does under it (R95(a), revised). */
export const PERMISSION_ITEMS = SCOPE_ORDER.map((sc) => ({ value: sc, label: sc, hint: SCOPE_WORDS[sc] }))

/**
 * connection.update on the web (finding r-21): a connection's permissions,
 * each saying what it lets its sessions do. Adding decide, propose or
 * provision confirms once, at Save (ruling R95(a), revised), and Save
 * sends each as the server's confirm. Taking any
 * away ends the connection's live sessions at once (ruling R82d), which
 * the dialog says.
 */
export function PermissionsDialog({ m, onClose, onDone }: { m: ConnectionRow; onClose: () => void; onDone: (text: string, added: string[]) => void }) {
  const [scopes, setScopes] = useState<string[]>(() => [...(m.scopes ?? [])])
  const [checked, setChecked] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const idem = useIdemKey()
  const change = scopeChange(m.scopes ?? [], scopes)
  // The arcs level is not among the boxes: the set keeps it as held, and the
  // dialog names it (arcs plan, section 4, ruling 6: Team's arcs column changes it).
  const level = levelOf(m.scopes ?? [])
  const isArc = (sc: string) => (ARC_SCOPES as readonly string[]).includes(sc)
  const said = [...change.next.filter((sc) => !isArc(sc)), ...change.next.filter(isArc)].map(scopeName).join(', ')
  const problem = scopes.length === 0 ? 'Choose at least one permission.' : change.same ? 'Nothing changes.' : ''
  const submit = useSubmit(async () => {
    const r = await sendScopes(m, { scopes: change.next as ConnectionUpdateBody['scopes'], confirm: connectionConfirm(change.next, m.scopes ?? []) }, idem)
    onDone(`${m.host_label} now has ${said}${r.sessions_ended ? `; ${plural(r.sessions_ended, 'live session')} ended` : ''}.`, change.added)
  })
  const save = () => {
    setChecked(true)
    if (problem) return
    if (change.powers.length) setConfirming(true)
    else void submit.run()
  }
  return (
    <Dialog
      title={`Permissions of ${m.host_label}`}
      onClose={onClose}
      footer={
        confirming ? (
          <>
            <Button onClick={() => setConfirming(false)}>Cancel</Button>
            <GiveButton busy={submit.busy} onClick={() => void submit.run()}>
              Give these permissions
            </GiveButton>
          </>
        ) : (
          <>
            <Button onClick={onClose}>Cancel</Button>
            <Button variant="primary" busy={submit.busy} onClick={save} data-testid="rescope-save">
              Save permissions
            </Button>
          </>
        )
      }
    >
      <ProblemNotice error={submit.error} />
      <CheckList
        legend="Permissions"
        items={PERMISSION_ITEMS}
        value={scopes}
        onChange={(v) => {
          setScopes(v)
          setConfirming(false)
        }}
        error={checked && problem ? problem : undefined}
      />
      {level !== 'none' && (
        <p className={f.muted} data-testid="rescope-arcs">
          projects · {LEVEL_WORDS[level]}: this dialog keeps it. Change it in Team’s projects column.
        </p>
      )}
      {change.removed.length > 0 && (
        <p className={f.muted} data-testid="rescope-narrowing">
          Taking away {change.removed.join(' and ')} ends {m.host_label}'s live sessions now; the agent starts a new one with what is left.
        </p>
      )}
      {change.added.length > 0 && change.removed.length === 0 && !confirming && <p className={f.muted}>{AT_ONCE}</p>}
      {confirming && <PermissionConfirm who={m.agent} powers={change.powers} note={change.removed.length === 0 ? AT_ONCE : undefined} />}
    </Dialog>
  )
}

/** A dialog that asks for a reason (at most 200 characters) and sends it. */
export function ReasonDialog({ title, lead, action, onClose, send }: { title: string; lead: string; action: string; onClose: () => void; send: (reason: string) => Promise<void> }) {
  const [reason, setReason] = useState('')
  const submit = useSubmit(async () => send(reason.trim()))
  const err = reason.trim() === '' ? 'A reason is recorded with it.' : [...reason].length > 200 ? 'At most 200 characters.' : ''
  const [checked, setChecked] = useState(false)
  return (
    <Dialog
      title={title}
      onClose={onClose}
      dirty={reason.trim() !== '' && !submit.busy}
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button type="submit" form="reason-form" variant="danger" busy={submit.busy}>
            {action}
          </Button>
        </>
      }
    >
      <form
        id="reason-form"
        noValidate
        onSubmit={(e) => {
          e.preventDefault()
          setChecked(true)
          if (!err) void submit.run()
        }}
      >
        <p>{lead}</p>
        <ProblemNotice error={submit.error} />
        <TextArea label="Reason" name="reason" value={reason} onChange={(e) => setReason(e.target.value)} rows={2} hint={limitText(200 - [...reason].length, 200)} error={checked ? err || undefined : undefined} />
      </form>
    </Dialog>
  )
}

/**
 * How each listed connection came in, by its id, from what the server
 * names exactly: a grant's uses (grant.get) and an approved request's
 * connection (enrolment.get, read only for requests whose agent and label
 * match a listed connection). Only for those who manage them.
 */
export function useProvenance(ms: ConnectionRow[], enabled: boolean): Record<string, string> {
  const sig = ms.map((m) => `${m.id}:${m.agent}:${m.host_label}`).join(',')
  const got = useApi(enabled && ms.length ? `connection.provenance:${sig}` : null, async () => {
    const out: Record<string, string> = {}
    const ids = new Set(ms.map((m) => m.id))
    const grants = await allPages((cursor?: string) => call(() => api.GET('/v1/grants', { params: { query: { limit: 50, cursor } } })), 'grants').catch(() => undefined)
    for (const g of grants?.grants ?? []) {
      if (!g.used_count) continue
      const v = (await call(() => api.GET('/v1/grants/{id}', { params: { path: { id: g.id } } }))).grant
      for (const u of v.uses ?? []) if (u.connection && ids.has(u.connection)) out[u.connection] = `under ${v.grantee}'s grant ${shortId(v.id)}, given by ${v.granted.by.handle}`
    }
    const pairs = new Set(ms.map((m) => `${m.agent} ${m.host_label}`))
    const reqs = await call(() => api.GET('/v1/enrolment-requests', { params: { query: { state: 'approved', limit: 50 } } })).catch(() => undefined)
    for (const r of reqs?.requests ?? []) {
      if (!pairs.has(`${r.agent} ${r.host_label}`)) continue
      const v = (await call(() => api.GET('/v1/enrolment-requests/{id}', { params: { path: { id: r.id } } }))).request
      if (v.connection && ids.has(v.connection)) out[v.connection] = `via request ${shortId(v.id)}, approved by ${v.decided?.by?.handle ?? 'a human'}`
    }
    return out
  })
  return got.data ?? {}
}

/** A live session's listening state, after a dot: listening, or not and for how long. */
function Listening({ s: sess, now }: { s: { started_at: number; listened_at?: number }; now: number }) {
  const l = listeningText(sess, now)
  return (
    <span data-testid="session-listening" data-on={l.on} className={l.on || l.starting ? undefined : s.notListening}>
      {` · ${l.text}`}
    </span>
  )
}
