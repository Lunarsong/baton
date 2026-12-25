// Add agent (R214, BAT-60; add-agent-team.html, add-agent-detail.html,
// add-agent-create.html): one flow, opened from Team's header, an agent's
// row (Add to a workspace…) and a new workspace's second step (Who works
// here?). The picker chooses agents that already exist, or A new agent…,
// which is enrolment. For each agent chosen: its role in the workspace,
// the connection it joins through, and every permission that connection
// holds as ticks set as held. Left as they are, the connection gains the
// workspace with the membership (connection.add_workspace) and its
// permissions apply there too; changed in either direction, the agent gets
// a separate connection for the workspace with the ticked permissions
// (member.add, then connection.add, its code shown once). Each power that
// applies in the workspace is confirmed once, at Add. Only an admin of the
// workspace adds a member there, so the separate way is an admin's alone:
// anyone else, an operator included, is told so before Add, with the admins
// named where the dialog knows them, and is offered the extension (R278).
// A separate add refused after member.add keeps the membership for a retry;
// cancelling then says the agent is a member with no connection, and offers
// Remove.
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { api, ApiError, call } from '../../api/client'
import { getMember, keys, useConfig } from '../../api/queries'
import type { ConnectionAddOut, ConnectionRow } from '../../api/types'
import { invalidate, useApi } from '../../api/useApi'
import { PermissionConfirm } from '../../components/PermissionConfirm'
import { ProblemNotice } from '../../components/ProblemNotice'
import { Host } from '../../icons'
import { adminOnly, extendable, halfAdded, isIn, joinWay, levelRefusal, listText, separateHost } from '../../lib/addAgent'
import { defaultRoleOf } from '../../lib/configCards'
import { allPages } from '../../lib/pages'
import { LEVEL_WORDS, levelOf, NEW_CONNECTION_SCOPES, powersGiven, retick, SCOPE_ORDER, sortScopes } from '../../lib/approvals'
import { plural } from '../../lib/format'
import { useIdemKey, useSubmit } from '../../lib/useSubmit'
import { useMe, useSession } from '../../session'
import { Button } from '../../ui/Button'
import { Checkbox } from '../../ui/Check'
import { Dialog } from '../../ui/Dialog'
import { Select } from '../../ui/Select'
import { TextField } from '../../ui/TextField'
import { Avatar } from '../../ui/Who'
import f from '../Forms.module.css'
import { AgentPicker } from './AgentPicker'
import { PERMISSION_ITEMS } from './Connections'
import { RolePicker } from './RolePicker'
import s from './AddAgent.module.css'

/** One agent's part of the dialog, as the person set it. */
export interface Join {
  role: string
  /** The connection it joins through, when it has one that can gain the workspace. */
  conn?: ConnectionRow
  ticked: string[]
  /** attach was unticked with write, and comes back with it (retick). */
  parked?: boolean
  /** A separate connection's host label. */
  host: string
  /** Its connections and role have been read. */
  ready: boolean
}

/** What Add did: the connections that gained the workspace, and each separate connection's code. */
export interface AddAgentResult {
  ws: string
  extended: string[]
  codes: { host: string; agent: string; out: ConnectionAddOut }[]
}

const HOST_RE = /^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$/

export function AddAgentDialog({
  ws: fixedWs,
  choices,
  agent: preset,
  admins: knownAdmins,
  title,
  kicker,
  onSkip,
  onClose,
  onDone,
  onNew,
}: {
  /** The workspace they join; without it, the dialog asks, from choices. */
  ws?: string
  choices?: { key: string; name: string }[]
  /** The agent's own row: that agent, no picker. */
  agent?: string
  /** The workspace's admins, when the opener knows them: a new workspace's step names the one just chosen. */
  admins?: string[]
  title?: string
  kicker?: string
  /** The new workspace's step: Skip closes it, nobody added. */
  onSkip?: () => void
  onClose: () => void
  onDone: (r: AddAgentResult) => void
  /** A new agent…: enrolment, with the text typed. */
  onNew?: (typed: string, ws: string) => void
}) {
  const me = useMe()
  const operator = me.person.operator
  const { isAdmin, membership } = useSession()
  // The agent's own row offers the workspaces it is not in yet: agent.list's
  // in says whether it is in the one chosen, whatever its row keeps, and one
  // it is in already is dropped from the choices.
  const [inKnown, setInKnown] = useState<string[]>([])
  const offered = (choices ?? []).filter((w) => !inKnown.includes(w.key))
  const [picked, setWs] = useState(fixedWs ?? '')
  const ws = fixedWs ?? (offered.some((w) => w.key === picked) ? picked : (offered[0]?.key ?? ''))
  const wsName = choices?.find((w) => w.key === ws)?.name ?? ws
  // Only an admin of the workspace adds a member there, so the separate way is theirs alone (R278).
  const adminHere = isAdmin(ws)
  // The admins anyone else is told to ask: the opener's, or member.list's to a member of the workspace.
  // An operator outside it can read none before a refusal names them.
  const adminRows = useApi(ws && !adminHere && !knownAdmins && membership(ws) ? `${keys.members(ws)}:admins` : null, () =>
    call(() => api.GET('/v1/workspaces/{ws}/members', { params: { path: { ws }, query: { limit: 200 } } })),
  )
  const admins = knownAdmins ?? (adminRows.data?.members ?? []).filter((m) => m.access === 'admin' && m.kind === 'human').map((m) => m.handle)
  const presetRow = useApi(preset && ws ? `${keys.agents}:in=${ws}:q=${preset}` : null, () => call(() => api.GET('/v1/agents', { params: { query: { q: preset!, in: ws, limit: 200 } } })))
  const inAlready = !!presetRow.data?.agents?.some((a) => a.handle === preset && isIn(a))
  useEffect(() => {
    if (inAlready && !inKnown.includes(ws)) setInKnown((k) => [...k, ws])
  }, [inAlready, ws, inKnown])
  // Whether the chosen workspace is one the agent is not in yet, as the server says.
  const presetSettled = !preset || (!!presetRow.data && !inAlready)
  const [step, setStep] = useState<'pick' | 'set'>(preset ? 'set' : 'pick')
  const [chosen, setChosen] = useState<string[]>(preset ? [preset] : [])
  // Each agent's part, by workspace and handle, so another workspace starts afresh.
  const [byKey, setJoins] = useState<Record<string, Join>>({})
  const joins: Record<string, Join> = Object.fromEntries(chosen.flatMap((h) => (byKey[`${ws} ${h}`] ? [[h, byKey[`${ws} ${h}`]]] : [])))
  const [checked, setChecked] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [pressed, setPressed] = useState(false)
  const idemExtend = useIdemKey()
  const idemMember = useIdemKey()
  const idemConn = useIdemKey()
  // The steps a submit has taken, so a retry after a later refusal does not take them again;
  // joined is the membership's version once member.add made it.
  const done = useRef<Record<string, { joined?: number; result?: 'extended' | AddAgentResult['codes'][number] }>>({})
  // Cancelling after a separate add made the membership and not the connection: those agents (R278).
  const [leaving, setLeaving] = useState<string[]>()
  // The words take the focus the closing control had, so they are read first.
  const halfRef = useRef<HTMLParagraphElement>(null)
  useEffect(() => {
    if (leaving) halfRef.current?.focus()
  }, [leaving])
  const close =(then: () => void) => () => {
    const half = chosen.filter((h) => done.current[`${ws} ${h}`]?.joined && !done.current[`${ws} ${h}`]?.result)
    if (half.length) setLeaving(half)
    else then()
  }
  const left = () => {
    invalidate(keys.team)
    invalidate(keys.members(ws))
    invalidate(keys.agents)
    onClose()
  }
  const remove = useSubmit(async () => {
    for (const h of leaving ?? []) {
      const d = done.current[`${ws} ${h}`]
      if (!d?.joined) continue
      await call(() => api.POST('/v1/workspaces/{ws}/members/{handle}/remove', { params: { path: { ws, handle: h } }, body: { expected_version: d.joined } }))
      d.joined = undefined
    }
    left()
  })

  const set = (h: string, patch: Partial<Join>) => setJoins((js) => ({ ...js, [`${ws} ${h}`]: { ...(js[`${ws} ${h}`] ?? { role: '', ticked: [], host: '', ready: false }), ...patch } }))
  const ways = chosen.map((h) => {
    const j = joins[h]
    const way = j?.conn ? joinWay(j.conn.scopes ?? [], j.ticked) : 'separate'
    return { h, j, way }
  })
  // The powers each agent holds in the workspace after Add: the connection's, or those ticked,
  // an arcs level among them, named as the grid's chip (R273).
  const powers = ways.map(({ h, j, way }) => ({ h, powers: powersGiven(way === 'extend' ? (j?.conn?.scopes ?? []) : (j?.ticked ?? [])) ?? [] })).filter((p) => p.powers.length > 0)
  const errors = (h: string, j: Join | undefined, way: string) => ({
    role: !j?.role.trim() ? `${h}'s role in ${wsName}.` : '',
    ticked: (j?.ticked.length ?? 0) === 0 ? 'At least one permission.' : '',
    host: way === 'separate' && !HOST_RE.test(j?.host ?? '') ? 'Letters, digits, ".", "_" and "-"; at most 40. baton enroll must be given the same label.' : '',
  })
  const ready = ways.every(({ j }) => j?.ready)
  // A part that would take the separate way, to anyone but the workspace's admin (R278).
  const adminOnlyPart = !adminHere && ways.some(({ j, way }) => j?.ready && way === 'separate')
  const valid = ready && !adminOnlyPart && ways.every(({ h, j, way }) => !Object.values(errors(h, j, way)).some(Boolean))

  const submit = useSubmit(async () => {
    const step = async <T,>(key: ReturnType<typeof useIdemKey>, of: string, run: (k: string) => Promise<T>): Promise<T> => {
      try {
        const r = await run(key.get(of))
        key.settle()
        return r
      } catch (e) {
        key.settle(e)
        throw e
      }
    }
    const result: AddAgentResult = { ws, extended: [], codes: [] }
    for (const { h, j, way } of ways) {
      const d = (done.current[`${ws} ${h}`] ??= {})
      if (!d.result && way === 'extend' && j.conn) {
        const c = j.conn
        try {
          await step(idemExtend, `${h} ${c.id} ${ws}`, (k) =>
            call(() =>
              api.POST('/v1/agents/{handle}/connections/{id}/workspaces', {
                params: { path: { handle: h, id: c.id } },
                body: { workspace: ws, roles: [j.role.trim()], confirm: powersGiven(c.scopes ?? []), expected_version: c.version, idempotency_key: k },
              }),
            ),
          )
        } catch (e) {
          // Only the workspace's admin gives the connection's arcs level there (R274): say so, naming
          // them as who_can does, to a member of the workspace and to an operator (R276). With
          // nobody named, the fix asks "an admin".
          if (!(e instanceof ApiError && e.code === 'access_required' && levelOf(c.scopes ?? []) !== 'none')) throw e
          throw new ApiError(levelRefusal(e.problem, { agent: h, host: c.host_label, scopes: c.scopes ?? [], wsName, admins: e.problem.who_can?.actors ?? [] }))
        }
        d.result = 'extended'
      } else if (!d.result) {
        if (!d.joined) {
          const m = await step(idemMember, `${h} ${ws}`, (k) => call(() => api.POST('/v1/workspaces/{ws}/members', { params: { path: { ws } }, body: { handle: h, access: 'agent', roles: [j.role.trim()], idempotency_key: k } })))
          d.joined = m.member.version
        }
        const out = await step(idemConn, `${h} ${ws} ${j.host}`, (k) =>
          call(() =>
            api.POST('/v1/agents/{handle}/connections', {
              params: { path: { handle: h } },
              body: {
                host_label: j.host,
                workspaces: [ws],
                scopes: j.ticked as (typeof SCOPE_ORDER)[number][],
                confirm: powersGiven(j.ticked),
                address_binding: 'subnet',
                responsible: me.person.handle,
                idempotency_key: k,
              },
            }),
          ),
        )
        d.result = { host: j.host, agent: h, out }
      }
      if (d.result === 'extended') result.extended.push(h)
      else if (d.result) result.codes.push(d.result)
    }
    onDone(result)
  })

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (step === 'pick') {
      if (chosen.length && ws) setStep('set')
      return
    }
    add()
  }

  function add() {
    setChecked(true)
    if (!ready) return setPressed(true)
    if (!valid || !ws) return
    if (powers.length && !confirming) setConfirming(true)
    else void submit.run()
  }

  // An Add pressed before each agent's part has loaded is carried out once they have, as Add connection's is.
  useEffect(() => {
    if (!pressed || !ready) return
    setPressed(false)
    add()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pressed, ready])

  const many = chosen.length > 1
  const heading =
    step === 'pick'
      ? (title ?? `Add agents to ${wsName}`)
      : preset
        ? `Add ${preset} to ${fixedWs ? wsName : 'a workspace'}`
        : `Add ${many ? plural(chosen.length, 'agent') : chosen[0]} to ${wsName}`
  const addText = preset ? `Add to ${ws ? wsName : 'the workspace'}` : `Add ${many ? plural(chosen.length, 'agent') : chosen[0]}`

  return (
    <Dialog
      title={step === 'pick' || !title ? heading : title}
      kicker={kicker}
      onClose={leaving ? left : close(onClose)}
      wide
      testid="add-agent"
      footer={
        leaving ? (
          <>
            <Button onClick={left}>Keep</Button>
            <Button variant="primary" busy={remove.busy} onClick={() => void remove.run()} data-testid="add-agent-remove">
              Remove from {wsName}
            </Button>
          </>
        ) : confirming ? (
          <>
            <Button onClick={() => setConfirming(false)}>Cancel</Button>
            <Button type="submit" form="add-agent-form" variant="primary" busy={submit.busy} data-testid="permission-confirm-give">
              Give these permissions
            </Button>
          </>
        ) : step === 'pick' ? (
          <>
            {onSkip ? <Button onClick={close(onSkip)}>Skip</Button> : <Button onClick={close(onClose)}>Cancel</Button>}
            <Button type="submit" form="add-agent-form" variant="primary" disabled={!chosen.length} data-testid="add-agent-next">
              {chosen.length ? `Next: ${plural(chosen.length, 'agent')}` : 'Next'}
            </Button>
          </>
        ) : (
          <>
            {preset ? <Button onClick={close(onClose)}>Cancel</Button> : <Button onClick={() => (setStep('pick'), setConfirming(false), setPressed(false))}>Back</Button>}
            <Button type="submit" form="add-agent-form" variant="primary" busy={submit.busy || (checked && !ready)} disabled={adminOnlyPart} data-testid="add-agent-add">
              {addText}
            </Button>
          </>
        )
      }
    >
      {leaving ? (
        <>
          <ProblemNotice error={remove.error} />
          <p data-testid="add-agent-half" tabIndex={-1} ref={halfRef}>
            {halfAdded(leaving, wsName)}
          </p>
        </>
      ) : (
      <form id="add-agent-form" onSubmit={onSubmit} noValidate>
        <ProblemNotice error={submit.error} />
        {!fixedWs && (
          <Select
            label="Workspace"
            name="workspace"
            value={ws}
            onChange={(e) => (setWs(e.target.value), setConfirming(false), setPressed(false))}
            options={(preset ? offered : (choices ?? [])).map((w) => ({ value: w.key, label: `${w.key} · ${w.name}` }))}
            error={!ws ? 'No workspace to add it to: you administer none it is not in already.' : undefined}
          />
        )}
        {step === 'pick' ? (
          <>
            <AgentPicker ws={ws} multiple value={chosen} onChange={setChosen} onNew={onNew ? (typed) => onNew(typed, ws) : undefined} />
            <p className={f.muted}>Next: each agent&rsquo;s role in {wsName}, and the connection that will hold it.</p>
          </>
        ) : (
          ws &&
          presetSettled && (
            <>
              <div className={s.joins}>
                {chosen.map((h) => (
                  <JoinPart key={`${ws} ${h}`} ws={ws} wsName={wsName} handle={h} join={joins[h]} set={(p) => set(h, p)} errors={checked ? errors(h, joins[h], ways.find((w) => w.h === h)!.way) : undefined} mayExtend={(c) => operator || (c.workspaces ?? []).some((w) => isAdmin(w))} separateOk={adminHere} admins={admins} />
                ))}
              </div>
              <p className={f.muted}>A connection is one token on one host, with one set of permissions in every workspace it holds; one revocation ends it everywhere.</p>
            </>
          )
        )}
        {confirming &&
          powers.map((p) => (
            <PermissionConfirm key={p.h} who={p.h} powers={p.powers} note={`They apply in ${wsName} too.`} />
          ))}
      </form>
      )}
    </Dialog>
  )
}

/** One agent's role, connection and permissions in the workspace. */
function JoinPart({
  ws,
  wsName,
  handle,
  join,
  set,
  errors,
  mayExtend,
  separateOk,
  admins,
}: {
  ws: string
  /** The workspace's name, which the words say. */
  wsName: string
  handle: string
  join?: Join
  set: (p: Partial<Join>) => void
  errors?: { role: string; ticked: string; host: string }
  mayExtend: (c: ConnectionRow) => boolean
  /** The viewer is the workspace's admin, who alone takes the separate way (R278). */
  separateOk: boolean
  /** The admins anyone else is told to ask, where known. */
  admins: readonly string[]
}) {
  const conns = useApi(`connection.list:agent=${handle}`, () => allPages((cursor?: string) => call(() => api.GET('/v1/connections', { params: { query: { agent: handle, limit: 200, cursor } } })), 'connections'))
  const rows = conns.data?.connections ?? []
  const open = extendable(rows, ws)
  const can = open.filter(mayExtend)
  // The role it holds elsewhere, from the first workspace its connections name.
  const elsewhere = rows.flatMap((c) => c.workspaces ?? []).find((w) => w !== ws)
  const member = useApi(conns.data && elsewhere ? `member.get:${elsewhere}:${handle}` : null, () => getMember(elsewhere!, handle))
  // Else the workspace's default role for new agents (its config's default_role).
  const config = useConfig(ws)
  const roleRead = (!elsewhere || !!member.data || !!member.error) && (!!config.data || !!config.error)
  useEffect(() => {
    if (join?.ready || !conns.data || !roleRead) return
    const c = can[0]
    set({ role: member.data?.roles?.[0] ?? defaultRoleOf(config.data?.config), conn: c, ticked: c ? sortScopes([...(c.scopes ?? [])]) : [...NEW_CONNECTION_SCOPES], host: separateHost(c?.host_label ?? handle, ws), ready: true })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [conns.data, roleRead, join?.ready])

  const c = join?.conn
  const way = c ? joinWay(c.scopes ?? [], join?.ticked ?? []) : 'separate'
  const others = (c?.workspaces ?? []).filter((w) => w !== ws)
  return (
    <section className={s.join} data-testid="add-agent-join" data-agent={handle} data-way={join?.ready ? way : undefined}>
      <h3 className={s.who}>
        <Avatar handle={handle} kind="agent" size={28} />
        {handle}
      </h3>
      {!join?.ready ? (
        <p className={f.muted} role="status">
          {conns.error ? `${handle}'s connections could not be read: close this and try again.` : `Reading ${handle}'s connections…`}
        </p>
      ) : !c && !separateOk ? (
        <p className={s.way} data-testid="add-agent-admin-only">
          {adminOnly({ agent: handle, wsName, admins })}
        </p>
      ) : (
        <div className={s.grid}>
          <RolePicker ws={ws} label={`Role in ${wsName}`} name={`role-${handle}`} value={join.role} onChange={(role) => set({ role })} placeholder="e.g. implementer" error={errors?.role || undefined} />
          <div className={s.through}>
            <span className={s.label}>Joins through</span>
            {can.length > 1 ? (
              <Select
                label="Connection"
                hideLabel
                name={`conn-${handle}`}
                value={c?.id ?? ''}
                onChange={(e) => {
                  const n = can.find((x) => x.id === e.target.value)!
                  set({ conn: n, ticked: sortScopes([...(n.scopes ?? [])]), parked: false, host: separateHost(n.host_label, ws) })
                }}
                options={can.map((x) => ({ value: x.id, label: `${x.host_label}, which holds ${listText(x.workspaces ?? [])}` }))}
              />
            ) : c ? (
              <p className={s.host}>
                <Host size={14} />
                <span>
                  <b>{c.host_label}</b>, its {rows.filter((x) => x.enrolled_at && !x.revoked_at).length === 1 ? 'one connection' : 'connection'}
                  {others.length ? `, which holds ${listText(others)}` : ''}
                </span>
              </p>
            ) : (
              <p className={s.host} data-testid="add-agent-none">
                {open.length
                  ? `Only an operator, or an admin of ${wsName} who also administers a workspace its connection holds, may give that connection ${wsName}; it gets a separate connection here.`
                  : `No connection of ${handle}’s you can see can hold ${wsName}; it gets a separate connection here.`}
              </p>
            )}
            {/* add-agent-choices' 06-B: the permissions as a row of ticks, each one's words on hover. */}
            <fieldset className={s.ticks}>
              <legend className={s.label}>{c ? `Permissions, ticked as ${c.host_label} holds them` : 'Permissions'}</legend>
              <div className={s.tickRow}>
                {PERMISSION_ITEMS.map((p) => (
                  <Checkbox
                    key={p.value}
                    label={p.label}
                    title={p.hint}
                    checked={join.ticked.includes(p.value)}
                    onChange={(e) => set(retick(join, sortScopes(e.target.checked ? [...join.ticked, p.value] : join.ticked.filter((x) => x !== p.value))))}
                  />
                ))}
              </div>
              {/* The arcs level is no box here: it is named as the grid's chip, so the checklist shows what the connection keeps (R273). */}
              {c && levelOf(join.ticked) !== 'none' && (
                <p className={f.muted} data-testid="add-agent-arcs">
                  projects · {LEVEL_WORDS[levelOf(join.ticked)]}, as {c.host_label} holds it: {way === 'extend' ? `it applies in ${wsName} too` : 'the separate connection keeps it'}. Change it in Team’s projects column.
                </p>
              )}
              {errors?.ticked && (
                <p className={s.error} role="alert">
                  {errors.ticked}
                </p>
              )}
            </fieldset>
            {way === 'extend' && c ? (
              <p className={s.way} data-testid="add-agent-way">
                Left as they are, so {c.host_label}&rsquo;s connection gains {wsName}, and its permissions apply there too.
              </p>
            ) : c && !separateOk ? (
              <p className={s.way} role="status" data-testid="add-agent-admin-only">
                {adminOnly({ agent: handle, wsName, admins, host: c.host_label })}
              </p>
            ) : (
              <>
                <p className={s.way} data-testid="add-agent-way">
                  {c
                    ? `Changed, so ${handle} gets a separate connection for ${wsName} with these permissions: a connection’s permissions apply in every workspace it holds, and ${c.host_label}’s stay as they are.`
                    : `${handle} gets a separate connection for ${wsName} with these permissions.`}
                </p>
                <TextField
                  label="Its host label"
                  name={`host-${handle}`}
                  value={join.host}
                  onChange={(e) => set({ host: e.target.value })}
                  hint={`Its code is shown once after Add; ${c ? c.host_label : 'its host'} runs baton enroll --code with it.`}
                  error={errors?.host || undefined}
                  autoCapitalize="none"
                  spellCheck={false}
                />
              </>
            )}
          </div>
        </div>
      )}
    </section>
  )
}
