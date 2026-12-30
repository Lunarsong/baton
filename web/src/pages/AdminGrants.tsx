// Provisioning grants (/w/:ws/admin/grants; slice 2b follow-up plan,
// sections 2 and 6, ruling 10): an admin grants a named agent a bounded
// right to add connections and agent members, ahead of time, in a workspace
// whose provisioning_grants setting is on (off when absent). The page has
// the switch, the ceiling form, and the grants with every use ("box-m for
// impl-4 · by coord-1"). Revoke starts with "also revoke what it made"
// ticked. Grants never give admin access, the operator flag, a human, or
// the provision scope: the server holds that floor; the form only offers
// what a grant can hold.
import { useState, type FormEvent } from 'react'
import { useParams } from 'react-router'
import { api, ApiError, call } from '../api/client'
import { useConfig, useMembers, useWorkspaces } from '../api/queries'
import type { GrantView } from '../api/types'
import { useApi } from '../api/useApi'
import { Count, Page, Section, useWorkspaceLabel } from '../components/Page'
import { CheckList } from '../components/CheckList'
import { ProblemNotice } from '../components/ProblemNotice'
import { SettingSwitch } from '../components/SettingSwitch'
import { BINDING_FACT, BINDING_LABEL, BINDING_WORDS, emptyGrantDraft, grantBody, grantProblems, grantRoleChoices, grantState, namedRoles, retick, revokeDefaults, SCOPE_WORDS, splitList, useLine, type Binding, type GrantDraft } from '../lib/approvals'
import { ago, clock, dateTime, plural, until } from '../lib/format'
import { focusFirstInvalid, useNow } from '../lib/hooks'
import { allPages } from '../lib/pages'
import { useIdemKey, useSubmit } from '../lib/useSubmit'
import { useSession } from '../session'
import { Badge } from '../ui/Badge'
import { Button } from '../ui/Button'
import { Dialog } from '../ui/Dialog'
import { Disclosure } from '../ui/Disclosure'
import { EmptyState } from '../ui/EmptyState'
import { ErrorState } from '../ui/ErrorState'
import { Select } from '../ui/Select'
import { ShortId } from '../ui/ShortId'
import { Skeleton } from '../ui/Skeleton'
import { TextArea, TextField } from '../ui/TextField'
import { useToast } from '../ui/Toast'
import f from './Forms.module.css'
import gs from './AdminGrants.module.css'
import { Avatar } from '../ui/Who'
import { Plus } from '../icons'
import { CardActions } from '../ui/CardActions'

// No grant gives propose or provision: a human gives those to a connection
// directly (follow-up plan, ruling 9; R82c).
const GRANT_SCOPES = ['read', 'write', 'attach', 'decide'] as const

/** Every grant the caller sees, each read whole with its uses. */
function useGrantViews() {
  return useApi('grant.list:whole', async () => {
    const page = await allPages((cursor?: string) => call(() => api.GET('/v1/grants', { params: { query: { limit: 50, cursor } } })), 'grants')
    const views: GrantView[] = []
    for (const g of page.grants ?? []) views.push((await call(() => api.GET('/v1/grants/{id}', { params: { path: { id: g.id } } }))).grant)
    return views
  })
}

export function AdminGrantsPage() {
  const { ws = '' } = useParams()
  const { isAdmin, me } = useSession()
  const admin = isAdmin(ws)
  const operator = !!me?.person.operator
  const now = useNow(30_000)
  const config = useConfig(ws)
  const wsLabel = useWorkspaceLabel(ws)
  const grants = useGrantViews()
  const [creating, setCreating] = useState(false)
  const [revoking, setRevoking] = useState<GrantView>()
  const [showEnded, setShowEnded] = useState(false)

  // Loading and failed, the page keeps its own frame, title and sub (round 2, R2-08).
  if (!config.data)
    return config.error ? (
      <ErrorState page="Grants" frame={{ docTitle: `${ws} grants`, sub: wsLabel }} error={config.error} what={`${ws}'s grants`} title={`${ws}'s grants could not be read.`} onRetry={() => config.reload()} />
    ) : (
      <Page title="Grants" docTitle={`${ws} grants`} sub={wsLabel} loading="Loading the grants" />
    )
  const on = config.data.config.provisioning_grants === true
  const all = grants.data ?? []
  const mine = all.filter((g) => (g.workspaces ?? []).includes(ws))
  const live = mine.filter((g) => grantState(g, now) === 'live')
  const ended = mine.filter((g) => grantState(g, now) !== 'live')
  const notBuilt = grants.error instanceof ApiError && grants.error.problem.code === 'internal' && /not built/.test(grants.error.problem.detail ?? '')

  return (
    <Page
      // The page's name is the bar's ("Grants"); what they are is its sub-line
      // (round 2, R2-47).
      title="Grants"
      docTitle={`${ws} grants`}
      sub={`${wsLabel}. Provisioning grants let a named agent add connections and agents within limits.`}
      actions={
        admin && on ? (
          <Button variant="primary" icon={<Plus size={14} />} onClick={() => setCreating(true)} data-testid="grant-new">
            Grant an agent
          </Button>
        ) : undefined
      }
    >
      <div className={gs.switchPanel}>
      <SettingSwitch
        ws={ws}
        name="provisioning_grants"
        label="Provisioning grants"
        on={on}
        onText={`Admins of ${ws} may grant agents a bounded right to add connections and agent members here.`}
        offText={`No agent may be granted the right to provision in ${ws}; grants already made stop working here.`}
        config={config.data.config}
        version={config.data.config_version}
        admin={admin}
        onSaved={() => void config.reload()}
        testid="grants-switch"
      />
      </div>

      <p className={f.muted} data-testid="grants-explained">
        {/* Only what the sub-line and the switch do not already say (round 2, R2-81). */}
        Each use acts on your authority, narrowed to the grant and checked every time; you answer for what it makes.
      </p>

      {/* Not known while loading or after a failed read: "–", never 0 (round 3, R3-37). */}
      <Section title="Live grants" count={grants.data ? live.length : null}>
        {grants.loading && !grants.data ? (
          <Skeleton kind="rows" what="Loading the grants" />
        ) : notBuilt ? (
          <p className={f.muted} data-testid="grants-not-built">
            This server does not list grants yet.
          </p>
        ) : grants.error && !grants.data ? (
          <ErrorState inline error={grants.error} what={`${ws}'s grants`} onRetry={() => grants.reload()} />
        ) : live.length === 0 ? (
          <EmptyState title="No live grant.">{on ? 'Grant an agent to let it add connections and agents within limits.' : 'Turn provisioning grants on to grant one.'}</EmptyState>
        ) : (
          live.map((g) => <GrantCard key={g.id} g={g} now={now} onRevoke={admin || operator ? () => setRevoking(g) : undefined} />)
        )}
      </Section>

      {/* Ended grants fold as every disclosure does, the kit's (round 1,
          R1-37), its count the quiet chip (R1-60). */}
      {ended.length > 0 && (
        <Disclosure
          summary={
            <>
              Ended grants <Count n={ended.length} />
            </>
          }
          onToggle={setShowEnded}
          testid="grants-ended"
        >
          {showEnded && ended.map((g) => <GrantCard key={g.id} g={g} now={now} onRevoke={admin || operator ? () => setRevoking(g) : undefined} />)}
        </Disclosure>
      )}

      {creating && (
        <GrantDialog
          ws={ws}
          operator={operator}
          onClose={() => setCreating(false)}
          onDone={(id) => {
            setCreating(false)
            // The new grant in view above the toast, whose words name it
            // (round 2, R2-80).
            void grants.reload().then(() => requestAnimationFrame(() => document.querySelector(`[data-testid="grant"][data-id="${CSS.escape(id)}"]`)?.scrollIntoView({ block: 'center' })))
          }}
        />
      )}
      {revoking && (
        <RevokeDialog
          g={revoking}
          onClose={() => setRevoking(undefined)}
          onDone={() => {
            setRevoking(undefined)
            void grants.reload()
          }}
        />
      )}
    </Page>
  )
}

function GrantCard({ g, now, onRevoke }: { g: GrantView; now: number; onRevoke?: () => void }) {
  const state = grantState(g, now)
  const uses = g.uses ?? []
  // Team's connection card (team.html's .panel.conn): the agent's face and
  // handle, its limits and its expiry, then Revoke, small and quiet in the
  // danger tone (the written layouts, "Grants").
  return (
    <article className={gs.card} data-testid="grant" data-id={g.id} data-state={state}>
      <div className={gs.head}>
        <Avatar handle={g.grantee} kind="agent" size={28} />
        <div className={gs.headText}>
          <h3 className={gs.title}>
            <strong>{g.grantee}</strong> <span className={gs.muted}>may provision in {(g.workspaces ?? []).join(', ')}</span>
          </h3>
          <p className={gs.line} data-testid="grant-line">
            {/* The usual state in plain words; tone only for what is not the usual (round 2, R2-50). */}
            {state === 'live' ? <span>live</span> : <Badge>{state}</Badge>} {g.used_count} of {plural(g.max_count, 'use')} · {state === 'live' ? `expires ${until(g.expires_at, now)}` : `expired ${dateTime(g.expires_at)}`} · granted by {g.granted.by.handle} {ago(g.granted.at, now)} · <ShortId id={g.id} label="Grant" />
          </p>
        </div>
      </div>
      <dl className={gs.facts}>
        <div>
          <dt>Permissions, at most</dt>
          <dd className={gs.perms}>
            {(g.scopes ?? []).map((sc) => (
              <span key={sc} className={f.perm}>
                {sc}
              </span>
            ))}
          </dd>
        </div>
        <div>
          <dt>Roles</dt>
          <dd>{(g.roles ?? []).length ? (g.roles ?? []).join(', ') : 'none'}</dd>
        </div>
        <div>
          <dt>Connections for</dt>
          <dd>
            {g.grantee}, agents it makes{(g.agents ?? []).length ? `, and ${(g.agents ?? []).join(', ')}` : ''}
          </dd>
        </div>
        <div>
          <dt>New agents</dt>
          <dd>{g.new_agents ? 'may create them' : 'no'}</dd>
        </div>
        <div>
          <dt>{BINDING_FACT}, at widest</dt>
          <dd>{BINDING_WORDS[g.binding as Binding] ?? g.binding}</dd>
        </div>
      </dl>
      {g.revoked && (
        <p className={gs.line}>
          Revoked by {g.revoked.by.handle} {ago(g.revoked.at, now)}
          {g.revoke_reason ? `: ${g.revoke_reason}` : ''}.
        </p>
      )}
      <h4 className={gs.eyebrow}>
        Uses <Count n={uses.length} />
      </h4>
      {uses.length === 0 ? (
        <p className={gs.line}>Not used yet.</p>
      ) : (
        <ul className={gs.uses} data-testid="grant-uses">
          {uses.map((u) => (
            <li key={u.seq} data-testid="grant-use">
              {/* The grant is the card's own: its id is not repeated (R1-31). */}
              {useLine(u, g)} · <span className={gs.muted}>{clock(u.at)}</span>
            </li>
          ))}
        </ul>
      )}
      {(g.live_made ?? 0) > 0 && state !== 'live' && (
        <p className={gs.line} data-testid="grant-live-made">
          {plural(g.live_made ?? 0, 'thing')} it made {(g.live_made ?? 0) === 1 ? 'is' : 'are'} still in place: a connection, a member or a role it added.
        </p>
      )}
      {onRevoke && (state === 'live' || (g.live_made ?? 0) > 0) && (
        <CardActions>
          <Button size="sm" variant="danger" className={gs.quietDanger} onClick={onRevoke} data-testid="grant-revoke">
            {g.revoked ? 'Undo what it made' : 'Revoke'}
          </Button>
        </CardActions>
      )}
    </article>
  )
}

export function GrantDialog({ ws, operator, onClose, onDone }: { ws: string; operator: boolean; onClose: () => void; onDone: (id: string) => void }) {
  const [d, setD] = useState<GrantDraft>(() => emptyGrantDraft(ws))
  const [checked, setChecked] = useState(false)
  const idem = useIdemKey()
  const toast = useToast()
  const members = useMembers(ws)
  const workspaces = useWorkspaces()
  const { isAdmin } = useSession()
  const agents = (members.data?.members ?? []).filter((m) => m.kind === 'agent').map((m) => m.handle)
  // The role labels someone holds here, offered as the form's choices; a
  // label nobody holds is flagged, a likely typo (finding r-37).
  const held = [...new Set((members.data?.members ?? []).flatMap((m) => m.roles ?? []))].sort()
  const unheld = members.data ? splitList(d.roles).filter((r) => !held.includes(r)) : []
  // A role the config names is the first of its kind, not a typo (round 1, R1-79).
  const config = useConfig(ws).data?.config
  const named = namedRoles(config)
  const typos = unheld.filter((r) => !named.has(r))
  const firsts = unheld.filter((r) => named.has(r))
  // The roles offered as check boxes: held here, or named by the config (R3-61).
  const roleChoices = grantRoleChoices(config, members.data?.members ?? [])
  const [rolesTicked, setRolesTicked] = useState<string[]>([])
  const [otherRoles, setOtherRoles] = useState('')
  const setRoles = (ticked: string[], other: string) => {
    setRolesTicked(ticked)
    setOtherRoles(other)
    set({ roles: [...new Set([...ticked, ...splitList(other)])].join(', ') })
  }
  const adminOf = (workspaces.data?.workspaces ?? []).filter((w) => isAdmin(w.key)).map((w) => w.key)
  const problems = grantProblems(d)
  const set = (p: Partial<GrantDraft>) => setD((x) => ({ ...x, ...p }))
  const submit = useSubmit(async () => {
    setChecked(true)
    if (Object.keys(problems).length) {
      // A refused Grant shows where: the first field that needs attention,
      // even on a phone's full-screen dialog (C-34).
      requestAnimationFrame(() => focusFirstInvalid(document.querySelector('[data-testid="grant-form"]')))
      return
    }
    try {
      const r = await call(() => api.POST('/v1/grants', { body: { ...grantBody(d), idempotency_key: idem.get() } }))
      idem.settle()
      toast(`Granted ${d.grantee} ${plural(Number(d.maxCount), 'use')} in ${d.workspaces.join(', ')}.`, 'success')
      onDone(r.grant.id)
    } catch (e) {
      idem.settle(e)
      throw e
    }
  })
  const err = (k: keyof GrantDraft) => (checked ? problems[k] : undefined)
  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    void submit.run()
  }
  return (
    <Dialog
      title="Grant an agent the right to provision"
      onClose={onClose}
      wide
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="primary" type="submit" form="grant-form" busy={submit.busy} data-testid="grant-submit">
            Grant
          </Button>
        </>
      }
    >
      <form id="grant-form" onSubmit={onSubmit} noValidate data-testid="grant-form">
        <ProblemNotice error={submit.error} />
        <TextField label="Agent" kind="handle" value={d.grantee} onChange={(e) => set({ grantee: e.target.value })} list="grant-agents" autoComplete="off" error={err('grantee')} hint="The agent that may use it, such as a coordinator." data-testid="grant-grantee" />
        <datalist id="grant-agents">
          {agents.map((a) => (
            <option key={a} value={a} />
          ))}
        </datalist>
        <GranteeConnections ws={ws} grantee={d.grantee.trim()} />
        {/* The kit's CheckList: an error in the error style, named to a
            screen reader, with each permission's words under it (critique C-34). */}
        <CheckList
          legend="Workspaces"
          // Named as the token dialog names them: "PA · Project A" (round 1, R1-62).
          items={(adminOf.length ? adminOf : [ws]).map((w) => {
            const name = (workspaces.data?.workspaces ?? []).find((x) => x.key === w)?.name
            return { value: w, label: name ? `${w} · ${name}` : w }
          })}
          value={d.workspaces}
          onChange={(v) => set({ workspaces: v })}
          hint="Each needs provisioning grants on, and you an admin of it."
          error={err('workspaces')}
        />
        <CheckList
          legend="Permissions, at most"
          items={GRANT_SCOPES.map((sc) => ({ value: sc, label: sc, hint: SCOPE_WORDS[sc] }))}
          value={d.scopes}
          onChange={(v) => {
            const t = retick({ ticked: d.scopes, parked: d.parked }, v)
            set({ scopes: t.ticked, parked: t.parked })
          }}
          hint="Never propose or provision: a human gives those to a connection directly. Never admin access or the operator flag."
          error={err('scopes')}
        />
        {/* The workspace's roles as check boxes, as Edit details offers labels,
            so a second role is as easy as the first and none is mistyped: the
            roles held here and every role the config names, as the role
            picker lists them; a role nobody holds and the config does not name
            goes in Another role (round 3, R3-61; BAT-180). */}
        {roleChoices.length > 0 && (
          <CheckList
            legend="Roles a member may hold"
            items={roleChoices.map((r) => ({ value: r }))}
            value={rolesTicked}
            onChange={(v) => setRoles(v, otherRoles)}
            hint={splitList(d.roles).length ? undefined : 'None: members it adds hold no role.'}
          />
        )}
        <div className={f.row}>
          <TextField
            label={roleChoices.length ? 'Another role (optional)' : 'Roles a member may hold'}
            value={otherRoles}
            onChange={(e) => setRoles(rolesTicked, e.target.value)}
            hint={`${roleChoices.length ? 'A role not listed above; comma-separated.' : 'Comma-separated, such as implementer.'}${firsts.length ? ` No one here holds ${firsts.join(', ')} yet; the members it adds would be the first.` : ''}${typos.length ? ` Nobody here holds ${typos.join(', ')}: check the spelling.` : ''}`}
            data-testid="grant-form-roles"
          />
          <TextField label="Other agents it may add connections for" value={d.agents} onChange={(e) => set({ agents: e.target.value })} hint="Besides itself and the agents it makes. Comma-separated." data-testid="grant-form-agents" />
        </div>
        <label className={f.check}>
          <input type="checkbox" checked={d.newAgents} disabled={!operator} onChange={(e) => set({ newAgents: e.target.checked })} data-testid="grant-form-new-agents" />
          <span>It may create new agents{operator ? '' : ' (only an operator may grant this)'}</span>
        </label>
        <div className={f.row}>
          <Select label={`${BINDING_LABEL}, at widest`} value={d.binding} onChange={(e) => set({ binding: e.target.value as GrantDraft['binding'] })} options={[{ value: 'subnet', label: BINDING_WORDS.subnet }, { value: 'exact', label: BINDING_WORDS.exact }]} data-testid="grant-form-binding" />
          <TextField label="Uses" inputMode="numeric" value={d.maxCount} onChange={(e) => set({ maxCount: e.target.value })} error={err('maxCount')} hint="1 to 50 in all." data-testid="grant-form-max" />
          <TextField label="Expires after (days)" inputMode="numeric" value={d.expiresInDays} onChange={(e) => set({ expiresInDays: e.target.value })} error={err('expiresInDays')} hint="1 to 30." data-testid="grant-form-days" />
        </div>
      </form>
    </Dialog>
  )
}

/**
 * The grantee's connections in the workspace and their permissions
 * (finding r-21): a grant is of no use until one of them holds provision,
 * which only a human gives (Team, Edit permissions), so the form says so.
 */
function GranteeConnections({ ws, grantee }: { ws: string; grantee: string }) {
  const connections = useApi(grantee ? `connection.list:${ws}:grantee` : null, () =>
    allPages((cursor?: string) => call(() => api.GET('/v1/connections', { params: { query: { workspace: ws, limit: 200, cursor } } })), 'connections'),
  )
  if (!grantee || !connections.data) return null
  const mine = (connections.data.connections ?? []).filter((c) => c.agent === grantee && !c.revoked_at)
  const provisions = mine.some((c) => (c.scopes ?? []).includes('provision'))
  return (
    <div data-testid="grant-grantee-connections">
      {mine.length > 0 && (
        <p className={f.muted}>
          {grantee}'s connections here: {mine.map((c) => `${c.host_label} (${(c.scopes ?? []).join(', ')})`).join('; ')}.
        </p>
      )}
      {!provisions && (
        <p className={f.muted} role="note" data-testid="grant-no-provision">
          None of {grantee}'s connections here has the provision permission, so it cannot use this grant until a human gives one provision: Team, Change permissions.
        </p>
      )}
    </div>
  )
}

function RevokeDialog({ g, onClose, onDone }: { g: GrantView; onClose: () => void; onDone: () => void }) {
  const [v, setV] = useState(revokeDefaults)
  const [checked, setChecked] = useState(false)
  // A grant revoked already is only cascaded: what it made is undone, and
  // its own revocation stays as it was (finding r-08).
  const revoked = !!g.revoked
  const cascade = revoked || v.cascade
  const idem = useIdemKey()
  const toast = useToast()
  const submit = useSubmit(async () => {
    try {
      const r = await call(() => api.POST('/v1/grants/{id}/revoke', { params: { path: { id: g.id } }, body: { reason: v.reason.trim(), cascade, idempotency_key: idem.get() } }))
      idem.settle()
      // The grant by its grantee, and only what was undone (round 2, R2-80).
      const parts = [r.connections_revoked ? `${plural(r.connections_revoked, 'connection')} revoked` : '', r.members_removed ? `${plural(r.members_removed, 'member')} removed` : '', r.roles_removed ? `${plural(r.roles_removed, 'role')} taken back` : ''].filter(Boolean)
      const undone = parts.length ? `${parts.join(', ')}.` : 'It had made nothing.'
      toast(revoked ? `Undid what ${g.grantee}’s grant made: ${undone}` : `Revoked ${g.grantee}’s grant.${cascade ? ` ${undone}` : ''}`, 'success')
      onDone()
    } catch (e) {
      idem.settle(e)
      throw e
    }
  })
  return (
    <Dialog
      title={revoked ? `Undo what ${g.grantee}'s grant made` : `Revoke ${g.grantee}'s grant`}
      onClose={onClose}
      dirty={v.reason.trim() !== '' && !submit.busy}
      initialFocus="[data-testid=grant-revoke-reason]"
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button
            variant="danger"
            busy={submit.busy}
            onClick={() => {
              // Revoke stays enabled, and an empty Why says so (finding r-36).
              setChecked(true)
              if (v.reason.trim()) void submit.run()
            }}
            data-testid="grant-revoke-confirm"
          >
            {revoked ? 'Undo what it made' : 'Revoke'}
          </Button>
        </>
      }
    >
      <ProblemNotice error={submit.error} />
      <p>
        {revoked ? `It is revoked already, and stays so as it was. ` : `${g.grantee} can no longer use it. `}
        {(g.uses ?? []).length ? `It was used ${plural((g.uses ?? []).length, 'time')}: ${(g.uses ?? []).map((u) => useLine(u, g).split(' · ')[0]).join('; ')}.` : 'It has not been used.'}
      </p>
      <label className={f.check}>
        <input type="checkbox" checked={cascade} disabled={revoked} onChange={(e) => setV({ ...v, cascade: e.target.checked })} data-testid="grant-revoke-cascade" />
        <span>Also revoke what it made: its connections are revoked, ending their sessions, the members it added are removed, and the roles it added to other members are taken back.</span>
      </label>
      <TextArea label="Why" rows={2} maxLength={200} value={v.reason} onChange={(e) => setV({ ...v, reason: e.target.value })} error={checked && !v.reason.trim() ? 'Say why: it is kept with the revocation.' : undefined} data-testid="grant-revoke-reason" />
    </Dialog>
  )
}
