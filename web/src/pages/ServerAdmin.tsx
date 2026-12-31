// Server admin (/admin, operators only; ruling R102): the account-level
// tools. Accounts, people (person.*) and agents (agent.*) in one list:
// create a person (invitation link shown once) or an agent, disable and
// enable either, set a person's operator flag, and issue a person's reset
// link; a person who has not used their invitation shows as invited.
// Workspaces: every one, and creating one with the Basic workflow and its
// first admin, who holds role owner, then Who works here? (R214): Team's
// Add agent flow for the new workspace, or Skip. Archive… takes a workspace
// out of every list after asking, and the Archived list restores it (R364).
// Agents that make workspaces: which one may, until when, what it made, and
// its end (AgentWorkspaces, BAT-4).
// Team links here from an account (?q=handle finds it).
//
// A row whose display name was cut to its budget (appendix C2; slice 1
// ruling R14) shows it whole on request, with person.get or agent.get.
import { useRef, useState, type FormEvent } from 'react'
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router'
import { api, ApiError, call } from '../api/client'
import { refusedWords, type Refused } from '../lib/newAgent'
import { keys, useAgents, useArchivedWorkspaces, usePeople, useWorkspaces, wholeAgent, wholePerson, wholeWorkspace } from '../api/queries'
import { useRestoreWorkspace } from '../components/Archived'
import { useApi } from '../api/useApi'
import type { AgentView, ConnectionAddOut, PersonView, WorkspaceSummary } from '../api/types'
import { AgentWorkspaces } from './AgentWorkspaces'
import { DatabaseNote } from './DatabaseNote'
import { AddAgentDialog } from './team/AddAgent'
import { AddConnectionDialog, CodeDialog } from './team/Connections'
import { invalidate } from '../api/useApi'
import { Page, Section } from '../components/Page'
import { ProblemNotice } from '../components/ProblemNotice'
import { Secret, ShownOnce } from '../components/Secret'
import { ListShortfall, ShowWhole, useWholeRows } from '../components/Whole'
import { Plus } from '../icons'
import { dateTime, plural } from '../lib/format'
import { bytesText } from '../lib/attachments'
import { binaryWords } from '../lib/configCards'
import { allPages } from '../lib/pages'
import { cx } from '../lib/cx'
import { checkHandle } from '../lib/password'
import { conflictText } from '../lib/problem'
import { useIdemKey, useSubmit } from '../lib/useSubmit'
import { useMe, useSession } from '../session'
import { Avatar } from '../ui/Who'
import { WorkspaceTile } from '../ui/WorkspaceTile'
import { Badge } from '../ui/Badge'
import { Button } from '../ui/Button'
import { Dialog } from '../ui/Dialog'
import { EmptyState } from '../ui/EmptyState'
import { Select } from '../ui/Select'
import { Loading } from '../ui/Spinner'
import { Table } from '../ui/Table'
import { Tabs } from '../ui/Tabs'
import { TextField } from '../ui/TextField'
import { SecurityEvents } from './security/SecurityEvents'
import { useToast } from '../ui/Toast'
import f from './Forms.module.css'

interface ShownLink {
  title: string
  label: string
  url?: string
  expiresAt?: number
  withheld?: boolean
}

/** One account row: a person's (person.list) or an agent's (agent.list). */
export type AccountRow = (PersonView & { kind: 'human' }) | (AgentView & { kind: 'agent'; operator?: undefined; invitation?: undefined })

/** People and agents as one list, by handle. */
export function accountRows(people: readonly PersonView[], agents: readonly AgentView[]): AccountRow[] {
  const rows: AccountRow[] = [...people.map((p): AccountRow => ({ ...p, kind: 'human' })), ...agents.map((a): AccountRow => ({ ...a, kind: 'agent' }))]
  return rows.sort((a, b) => (a.handle < b.handle ? -1 : a.handle > b.handle ? 1 : 0))
}

const accountKey = (p: AccountRow) => `${p.kind}:${p.handle}`
const wholeAccount = async (p: AccountRow): Promise<AccountRow> => (p.kind === 'human' ? { ...(await wholePerson(p)), kind: 'human' } : { ...(await wholeAgent(p)), kind: 'agent' })
const workspaceKey = (w: WorkspaceSummary) => w.key

/** A workspace key as the API takes it: 2 to 10 capitals or digits, starting with a letter. */
export function checkWorkspaceKey(key: string): string {
  return /^[A-Z][A-Z0-9]{1,9}$/.test(key) ? '' : '2 to 10 capital letters or digits, starting with a letter.'
}

export function ServerAdminPage() {
  const me = useMe()
  if (!me.person.operator) {
    return (
      <Page title="Server admin">
        <EmptyState title="Only operators manage the server.">
          Accounts and workspaces are an operator&rsquo;s. The people and agents you work with are on <Link to="/team">Team</Link>.
        </EmptyState>
      </Page>
    )
  }
  return <AdminTabs />
}

/**
 * The page's two tabs, as security.html draws them: Workspaces, the
 * accounts and workspaces with the storage line, and Security
 * (/admin#security), what Baton refused or caught on this server.
 */
function AdminTabs() {
  const { hash, search } = useLocation()
  const navigate = useNavigate()
  const ws = useWorkspaces()
  const security = hash === '#security'
  return (
    <Page title="Server admin" sub={security ? undefined : 'Every account and workspace on this Baton server. Only operators see this page; who works where is on Team.'}>
      <Tabs
        label="Server admin shows"
        value={security ? 'security' : 'workspaces'}
        // A tab keeps the address's query (?q= finds an account).
        onChange={(v) => navigate({ search, hash: v === 'security' ? 'security' : '' }, { replace: true })}
        tabs={[
          { id: 'workspaces', label: 'Workspaces', count: ws.data ? ws.data.total : '–' },
          { id: 'security', label: 'Security' },
        ]}
      />
      {security ? (
        <SecurityEvents />
      ) : (
        <>
          <StorageLine />
          <Accounts />
          <Workspaces />
          <AgentWorkspaces />
          <ArchivedWorkspaces />
        </>
      )}
    </Page>
  )
}

function Accounts() {
  const me = useMe()
  const toast = useToast()
  const [params, setParams] = useSearchParams()
  const q = params.get('q') ?? ''
  const people = usePeople()
  const agents = useAgents()
  const whole = useWholeRows<AccountRow>(accountKey, wholeAccount)
  const [creating, setCreating] = useState(false)
  const [link, setLink] = useState<ShownLink>()

  // A stale row (the person accepted a link, or another operator acted):
  // the list is fetched again, and the page says who changed it.
  const [conflict, setConflict] = useState('')
  const update = useSubmit(async (p: AccountRow, body: { disabled?: boolean; operator?: boolean }) => {
    setConflict('')
    let r
    try {
      // A person through person.update, an agent through agent.update, which has no operator flag.
      r =
        p.kind === 'human'
          ? await call(() => api.PATCH('/v1/people/{handle}', { params: { path: { handle: p.handle } }, body: { expected_version: p.version, ...body } }))
          : await call(() => api.PATCH('/v1/agents/{handle}', { params: { path: { handle: p.handle } }, body: { expected_version: p.version, disabled: body.disabled } }))
    } catch (e) {
      if (e instanceof ApiError && e.code === 'version_conflict') {
        invalidate(keys.people)
        invalidate(keys.agents)
        setConflict(`${conflictText(p.handle, e.problem)} The list now shows the latest; try again if it still applies.`)
        return
      }
      throw e
    }
    toast(
      body.disabled !== undefined
        ? `${p.handle} ${body.disabled ? `disabled; ${plural(r.sessions_ended ?? 0, 'session')} ended` : 'enabled'}.`
        : `${p.handle} ${body.operator ? 'is now an operator' : 'is no longer an operator'}.`,
      'success',
    )
    invalidate(keys.people)
    invalidate(keys.agents)
    invalidate(keys.team)
  })
  const reset = useSubmit(async (p: AccountRow) => {
    const r = await call(() => api.POST('/v1/people/{handle}/reset-link', { params: { path: { handle: p.handle } } }))
    setLink({ title: `Password reset link for ${p.handle}`, label: 'Password reset link', url: r.reset_link, expiresAt: r.reset_link_expires_at })
    invalidate(keys.people)
  })

  const all = whole.show(accountRows(people.data?.people ?? [], agents.data?.agents ?? []))
  const loaded = people.data && agents.data
  const listError = people.error ?? agents.error
  const needle = q.trim().toLowerCase()
  const list = needle ? all.filter((p) => p.handle.toLowerCase().includes(needle) || p.display_name.toLowerCase().includes(needle)) : all
  return (
    <Section
      title="Accounts"
      actions={
        <Button variant="primary" icon={<Plus size={14} />} onClick={() => setCreating(true)}>
          Create account
        </Button>
      }
    >
      <p className={f.muted}>
        {people.data && agents.data ? `${plural(people.data.total + agents.data.total, 'account')}, people and agents.` : 'People and agents.'} Disabling an account ends its sessions everywhere.
      </p>
      <ProblemNotice error={update.error ?? reset.error ?? whole.error} />
      {conflict && (
        <p role="alert" className={f.notice} data-testid="person-conflict">
          {conflict}
        </p>
      )}
      {q && (
        <p className={f.muted} data-testid="accounts-filter">
          Showing accounts matching &ldquo;{q}&rdquo;.{' '}
          <Button size="sm" variant="ghost" onClick={() => setParams({}, { replace: true })}>
            Show every account
          </Button>
        </p>
      )}
      <ListShortfall shown={all.filter((p) => p.kind === 'human').length} page={people.data} />
      <ListShortfall shown={all.filter((p) => p.kind === 'agent').length} page={agents.data} />
      {(people.loading || agents.loading) && !loaded && !listError ? (
        <Loading what="Loading accounts" />
      ) : (
        <Table
          rows={list}
          rowKey={accountKey}
          error={listError}
          what="The accounts"
          onRetry={() => {
            void people.reload()
            void agents.reload()
          }}
          columns={[
            {
              key: 'who',
              header: 'Account',
              role: 'primary',
              render: (p) => (
                <span className={f.inline}>
                  {/* The account's face, as Team's rows draw it. */}
                  <Avatar handle={p.handle} kind={p.kind === 'agent' ? 'agent' : 'human'} size={28} />
                  <strong>{p.handle}</strong>
                  {p.display_name !== p.handle && <span className={f.muted}>{p.display_name}</span>}
                  {p.truncated && <ShowWhole more={0} what={`of ${p.handle}'s name`} busy={whole.busyKey === accountKey(p)} onClick={() => void whole.fetchWhole(p)} />}
                  {/* "you" beside the name, as Team marks it (round 2, R2-21, R2-84). */}
                  {p.handle === me.person.handle && <Badge>you</Badge>}
                </span>
              ),
            },
            // human or agent, the words entries and the rest of the app use (round 1, R1-32).
            { key: 'kind', header: 'Kind', role: 'meta', render: (p) => (p.kind === 'agent' ? 'agent' : 'human') },
            {
              // Only a state that is not the usual one shows, so no column of
              // green "active" runs down the table (round 1, R1-21).
              key: 'state',
              header: 'State',
              role: 'meta',
              render: (p) =>
                p.disabled || p.operator || p.invitation ? (
                  <span className={f.inline}>
                    {p.disabled && <Badge tone="danger">disabled</Badge>}
                    {p.operator && <Badge outline>operator</Badge>}
                    {/* A person who has not set a password yet (audit F32). */}
                    {p.invitation && (
                      <span data-testid="account-invited" data-state={p.invitation}>
                        <Badge outline title={p.invitation === 'pending' && p.invitation_expires_at ? `The invitation's link expires ${dateTime(p.invitation_expires_at)}` : undefined}>
                          {p.invitation === 'pending' ? 'invited' : 'invitation expired'}
                        </Badge>
                      </span>
                    )}
                  </span>
                ) : null,
            },
            {
              key: 'act',
              header: '',
              label: 'Actions',
              role: 'actions',
              render: (p) =>
                p.handle === me.person.handle ? null : (
                  // The neutral actions first, Disable last (audit F32).
                  <span className={f.inline}>
                    {p.kind === 'human' && (
                      <>
                        {/* Rarely used: the kit's quiet ghost buttons, as Disable is,
                            so no column of framed buttons runs down the table
                            (round 3, R3-06). */}
                        <Button size="sm" variant="ghost" busy={update.busy} onClick={() => void update.run(p, { operator: !p.operator })}>
                          {p.operator ? 'Remove operator' : 'Make operator'}
                        </Button>
                        <Button size="sm" variant="ghost" busy={reset.busy} onClick={() => void reset.run(p)}>
                          Password reset link
                        </Button>
                      </>
                    )}
                    {/* Disable last, quiet until pointed at (round 1, R1-21). */}
                    <Button size="sm" variant={p.disabled ? 'secondary' : 'ghost'} data-tone={p.disabled ? undefined : 'danger'} busy={update.busy} onClick={() => void update.run(p, { disabled: !p.disabled })}>
                      {p.disabled ? 'Enable' : 'Disable'}
                    </Button>
                  </span>
                ),
            },
          ]}
        />
      )}
      {creating && (
        <CreateAccountDialog
          onClose={() => setCreating(false)}
          onCreated={(l) => {
            setCreating(false)
            if (l) setLink(l)
            invalidate(keys.people)
            invalidate(keys.agents)
            invalidate(keys.team)
          }}
        />
      )}
      {link && (
        <Dialog title={link.title} onClose={() => setLink(undefined)} wide footer={<Button onClick={() => setLink(undefined)}>Done</Button>}>
          {link.withheld || !link.url ? (
            <p>The link was withheld from this replayed request. Issue a reset link for a new one.</p>
          ) : (
            <>
              <ShownOnce>Shown once: send it to them privately. It works once, for 24 hours.</ShownOnce>
              <Secret label={link.label} value={link.url} testId="person-link" />
              {link.expiresAt && <p className={f.muted}>Expires {dateTime(link.expiresAt)}.</p>}
            </>
          )}
        </Dialog>
      )}
    </Section>
  )
}

function CreateAccountDialog({ onClose, onCreated }: { onClose: () => void; onCreated: (l?: ShownLink) => void }) {
  const idem = useIdemKey()
  const toast = useToast()
  const [kind, setKind] = useState<'human' | 'agent'>('human')
  const [handle, setHandle] = useState('')
  const [name, setName] = useState('')
  const [operator, setOperator] = useState(false)
  const [checked, setChecked] = useState(false)
  const handleError = checkHandle(handle)
  // An agent's name that reads like another's is asked about once, and made at the next press (BAT-322).
  const [refused, setRefused] = useState<Refused>()
  const like = kind === 'agent' && refused?.name === handle ? refused : undefined

  // A person through person.create, with an invitation link shown once;
  // an agent through agent.create.
  const submit = useSubmit(async () => {
    const display = name.trim() ? { display_name: name.trim() } : {}
    try {
      if (kind === 'human') {
        const r = await call(() => api.POST('/v1/people', { body: { handle, ...display, operator, idempotency_key: idem.get() } }))
        idem.settle()
        toast(`${r.person.handle} created.`, 'success')
        onCreated({ title: `Invitation for ${handle}`, label: 'Invitation link', url: r.invitation_link, expiresAt: r.invitation_expires_at, withheld: !r.invitation_link })
      } else {
        const r = await call(() => api.POST('/v1/agents', { body: { handle, ...display, ...(like ? { confirm: ['like_handle' as const] } : {}), idempotency_key: idem.get() } }))
        idem.settle()
        toast(`${r.agent.handle} created.`, 'success')
        onCreated(undefined)
      }
    } catch (e) {
      idem.settle(e)
      const words = e instanceof ApiError && kind === 'agent' ? refusedWords(e.problem, { name: handle, ws: '', wsName: '', operator: true, now: Date.now() }) : undefined
      if (!words?.like) throw e
      setRefused(words)
    }
  })

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    setChecked(true)
    setRefused(undefined)
    if (!handleError) void submit.run()
  }

  return (
    <Dialog
      title="Create an account"
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" form="person-form" variant="primary" busy={submit.busy}>
            {like ? 'Make it anyway' : 'Create'}
          </Button>
        </>
      }
    >
      <form id="person-form" onSubmit={onSubmit} noValidate>
        <ProblemNotice error={submit.error} />
        <Select
          label="Kind"
          name="kind"
          value={kind}
          onChange={(e) => setKind(e.target.value as 'human' | 'agent')}
          options={[
            { value: 'human', label: 'person (gets an invitation link)' },
            { value: 'agent', label: 'agent (connects with an enrolment code)' },
          ]}
        />
        <TextField label="Handle" name="handle" value={handle} onChange={(e) => setHandle(e.target.value)} autoCapitalize="none" spellCheck={false} error={(checked && handleError) || like?.text} />
        <TextField label="Display name" name="display_name" value={name} onChange={(e) => setName(e.target.value)} maxLength={80} hint="Defaults to the handle." />
        {kind === 'human' && (
          <label className={f.check}>
            <input type="checkbox" checked={operator} onChange={(e) => setOperator(e.target.checked)} />
            <span>Operator: may administer accounts, connections and workspaces</span>
          </label>
        )}
      </form>
    </Dialog>
  )
}

/** The attachment store's figures (admin.storage; ruling 35), every page of them. */
function useStorage() {
  return useApi('admin.storage', () => allPages((cursor?: string) => call(() => api.GET('/v1/admin/storage', { params: { query: { limit: 200, cursor } } })), 'workspaces'))
}

/**
 * Storage, under the tabs in the meta role (attach.md; ruling 35): the
 * store and, for the disk store, its free space against the floor under
 * which uploads stop. A quota or floor reached is said in the warning tone.
 * Under it, whether redacted text is still in the database's own files.
 */
function StorageLine() {
  const st = useStorage()
  const fig = st.data?.store
  if (!fig) return st.error ? <ProblemNotice error={st.error} title="The store's figures could not be read." /> : null
  const low = fig.kind === 'disk' && fig.free_bytes !== undefined && fig.min_free_bytes > 0 && fig.free_bytes < fig.min_free_bytes * 2
  return (
    <>
      <p className={cx(f.storeLine, low && f.warnTone)} data-testid="storage-line">
        {storeLine(fig)}
      </p>
      <DatabaseNote database={st.data!.database} reload={st.reload} />
    </>
  )
}

/** "Disk store · 182 GB free · uploads stop under 5 GB"; "S3-compatible store · 2.1 GB stored". */
export function storeLine(fig: { kind: 'disk' | 's3'; free_bytes?: number; min_free_bytes: number; stored_bytes: number }): string {
  if (fig.kind === 's3') return `S3-compatible store · ${bytesText(fig.stored_bytes)} stored`
  return ['Disk store', fig.free_bytes !== undefined ? `${bytesText(fig.free_bytes)} free` : '', fig.min_free_bytes > 0 ? `uploads stop under ${bytesText(fig.min_free_bytes)}` : ''].filter(Boolean).join(' · ')
}

/** A workspace's stored bytes against its quota, in the Files card's units: "2.1 GiB of 10 GiB", and whether past 80 percent. */
export function storedText(w: { stored_bytes: number; quota_bytes: number }): { text: string; high: boolean } {
  return { text: `${binaryWords(w.stored_bytes)} of ${binaryWords(w.quota_bytes)}`, high: w.quota_bytes > 0 && w.stored_bytes > w.quota_bytes * 0.8 }
}

function Workspaces() {
  const ws = useWorkspaces()
  const storage = useStorage()
  const stored = new Map((storage.data?.workspaces ?? []).map((w) => [w.workspace, w]))
  const whole = useWholeRows<WorkspaceSummary>(workspaceKey, wholeWorkspace)
  const [creating, setCreating] = useState(false)
  const [archiving, setArchiving] = useState<WorkspaceSummary>()
  const [who, setWho] = useState<{ key: string; name: string; admin: string }>()
  const [enrol, setEnrol] = useState<{ ws: string; handle: string }>()
  type Code = { title: string; out: Pick<ConnectionAddOut, 'enrolment_code' | 'enroll_command' | 'code_expires_at'> }
  const [code, setCode] = useState<Code>()
  const later = useRef<Code[]>([])
  const toast = useToast()
  const list = whole.show(ws.data?.workspaces ?? [])
  return (
    <Section
      title={<span id="workspaces">Workspaces</span>}
      actions={
        // The page's one primary is Create account; this is secondary (R92, R110; round 1, R1-06).
        <Button icon={<Plus size={14} />} onClick={() => setCreating(true)}>
          Create workspace
        </Button>
      }
    >
      <ProblemNotice error={whole.error} />
      <ListShortfall shown={list.length} page={ws.data} />
      {ws.loading && !ws.data ? (
        <Loading what="Loading workspaces" />
      ) : (
        <Table
          rows={list}
          rowKey={(w) => w.key}
          rowTestId="admin-workspace"
          error={ws.error}
          what="The workspaces"
          onRetry={() => ws.reload()}
          columns={[
            {
              key: 'key',
              header: 'Key',
              role: 'primary',
              render: (w) => (
                <span className={f.inline}>
                  <WorkspaceTile ws={w.key} />
                  <Link to={`/w/${w.key}/board`}>{w.key}</Link>
                </span>
              ),
            },
            {
              key: 'name',
              header: 'Name',
              role: 'meta',
              render: (w) => (
                <>
                  {w.name}
                  {w.truncated && <ShowWhole more={0} what={`of ${w.key}'s name`} busy={whole.busyKey === w.key} onClick={() => void whole.fetchWhole(w)} />}
                </>
              ),
            },
            { key: 'open', header: 'Open tickets', role: 'meta', render: (w) => plural(w.open_tickets, 'ticket') },
            {
              key: 'stored',
              header: 'Stored',
              role: 'meta',
              render: (w) => {
                const x = stored.get(w.key)
                if (!x) return <span className={f.muted}>–</span>
                const t = storedText(x)
                return (
                  <span className={t.high ? f.warnTone : undefined} data-testid="ws-stored" title={t.high ? 'Past 80 percent of its quota' : undefined}>
                    {t.text}
                  </span>
                )
              },
            },
            { key: 'access', header: 'Your access', role: 'meta', render: (w) => w.access ?? 'none (operator)' },
            {
              key: 'team',
              header: '',
              label: 'Actions',
              role: 'actions',
              render: (w) => (
                <span className={f.rowActions}>
                  <Link to={`/team?ws=${w.key}`}>Team of {w.key}</Link>
                  {/* Archive… asks first (R364); its name carries the key. */}
                  <Button size="sm" onClick={() => setArchiving(w)} aria-label={`Archive ${w.key}…`}>
                    Archive…
                  </Button>
                </span>
              ),
            },
          ]}
        />
      )}
      {archiving &&<ArchiveWorkspaceDialog w={archiving} onClose={() => setArchiving(undefined)} />}
      {creating &&<CreateWorkspaceDialog onClose={() => setCreating(false)} onCreated={(w) => (setCreating(false), setWho(w))} />}
      {/* Step 2 of 2, Who works here? (R214): Add agent's flow for the new workspace, or Skip. */}
      {who && (
        <AddAgentDialog
          ws={who.key}
          choices={[{ key: who.key, name: who.name }]}
          admins={[who.admin]}
          title={`Who works in ${who.name}?`}
          kicker="Step 2 of 2"
          onSkip={() => setWho(undefined)}
          onClose={() => setWho(undefined)}
          onDone={(r) => {
            setWho(undefined)
            toast(`${[...r.extended, ...r.codes.map((c) => c.agent)].join(', ')} added to ${r.ws}.`, 'success')
            later.current = r.codes.map((c) => ({ title: `Enrol ${c.host}`, out: c.out })).slice(1)
            setCode(r.codes[0] && { title: `Enrol ${r.codes[0].host}`, out: r.codes[0].out })
            invalidate(keys.workspaces)
            invalidate(keys.agents)
          }}
          onNew={(typed, key) => (setWho(undefined), setEnrol({ ws: key, handle: typed }))}
        />
      )}
      {enrol && (
        <AddConnectionDialog
          ws={enrol.ws}
          newHandle={enrol.handle}
          title="Enrol an agent"
          onClose={() => setEnrol(undefined)}
          onAdded={(out, host) => {
            setEnrol(undefined)
            setCode({ title: `Enrol ${host}`, out })
            invalidate(keys.agents)
          }}
        />
      )}
      {code && <CodeDialog key={code.out.enrolment_code} title={code.title} out={code.out} now={Date.now()} onClose={() => setCode(later.current.shift())} />}
    </Section>
  )
}

function CreateWorkspaceDialog({ onClose, onCreated }: { onClose: () => void; onCreated: (w: { key: string; name: string; admin: string }) => void }) {
  const me = useMe()
  const { refresh } = useSession()
  const toast = useToast()
  const idem = useIdemKey()
  const [key, setKey] = useState('')
  const [name, setName] = useState('')
  const [admin, setAdmin] = useState(me.person.handle)
  const [checked, setChecked] = useState(false)
  const keyError = checkWorkspaceKey(key)
  const adminError = checkHandle(admin)

  const submit = useSubmit(async () => {
    try {
      await call(() => api.POST('/v1/workspaces', { body: { key, name: name.trim(), admin, idempotency_key: idem.get() } }))
      idem.settle()
    } catch (e) {
      idem.settle(e)
      throw e
    }
    toast(`${key} created with the Basic workflow; ${admin} is its admin.`, 'success')
    invalidate(keys.workspaces)
    invalidate(keys.team)
    await refresh().catch(() => {})
    onCreated({ key, name: name.trim(), admin })
  })

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    setChecked(true)
    if (!keyError && name.trim() && !adminError) void submit.run()
  }

  return (
    <Dialog
      title="Create a workspace"
      onClose={onClose}
      dirty={!!(key || name) && !submit.busy}
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button type="submit" form="workspace-form" variant="primary" busy={submit.busy}>
            Create
          </Button>
        </>
      }
    >
      <form id="workspace-form" onSubmit={onSubmit} noValidate>
        <ProblemNotice error={submit.error} />
        <TextField label="Key" name="key" value={key} onChange={(e) => setKey(e.target.value.toUpperCase())} maxLength={10} hint="The prefix of its ticket keys, such as PA in PA-7." error={checked ? keyError || undefined : undefined} />
        <TextField label="Name" name="name" value={name} onChange={(e) => setName(e.target.value)} maxLength={80} placeholder="e.g. Project A" error={checked && !name.trim() ? 'Required.' : undefined} />
        <TextField label="First admin" name="admin" value={admin} onChange={(e) => setAdmin(e.target.value)} hint="A person's handle; they hold role owner." error={checked ? adminError || undefined : undefined} />
      </form>
    </Dialog>
  )
}

/**
 * Archive… asks first (R364), naming what archiving does: the workspace
 * leaves every list, its agents' sessions there end, writes in it are
 * refused, and its history stays, to restore from the Archived list.
 */
function ArchiveWorkspaceDialog({ w, onClose }: { w: WorkspaceSummary; onClose: () => void }) {
  const toast = useToast()
  const idem = useIdemKey()
  const go = useSubmit(async () => {
    let ended = 0
    try {
      ended = (await call(() => api.POST('/v1/workspaces/{ws}/archive', { params: { path: { ws: w.key } }, body: { idempotency_key: idem.get() } }))).sessions_ended
      idem.settle()
    } catch (e) {
      idem.settle(e)
      throw e
    }
    toast(ended > 0 ? `${w.key} is archived. ${plural(ended, 'agent session')} ended.` : `${w.key} is archived.`, 'success')
    // It leaves the switcher, this page's list and Team's at once.
    invalidate(keys.workspaces)
    invalidate(keys.team)
    onClose()
  })
  return (
    <Dialog
      title={`Archive ${w.key}?`}
      onClose={onClose}
      testid="workspace-archive-dialog"
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button variant="danger" busy={go.busy} onClick={() => void go.run()}>
            Archive {w.key}
          </Button>
        </>
      }
    >
      <ProblemNotice error={go.error} />
      <ul className={f.effects}>
        <li>
          {w.name} ({w.key}) leaves every list: the workspace switcher, the Dashboard, the digest and notices.
        </li>
        <li>Its agents&rsquo; sessions there end, and no new session can name it.</li>
        <li>Writes in it are refused; operators can still read it.</li>
        <li>Its history stays whole, and an operator can restore it from the Archived list on this page.</li>
      </ul>
    </Dialog>
  )
}

/**
 * The archived workspaces (workspace.list archived=true; R364), each with
 * when it was archived and Restore: shown while there is one.
 */
function ArchivedWorkspaces() {
  const archived = useArchivedWorkspaces()
  const [restoring, setRestoring] = useState('')
  // The same Restore as an archived workspace's own pages' (R397).
  const restore = useRestoreWorkspace()
  const list = archived.data?.workspaces ?? []
  if (list.length === 0 && !archived.error) return null
  return (
    <Section title={<span id="archived">Archived</span>}>
      <div data-testid="archived-workspaces">
        <ProblemNotice error={restore.error} />
        <Table
          rows={list}
          rowKey={(w) => w.key}
          error={archived.error}
          what="The archived workspaces"
          onRetry={() => archived.reload()}
          columns={[
            {
              key: 'key',
              header: 'Key',
              role: 'primary',
              render: (w) => (
                <span className={f.inline}>
                  <WorkspaceTile ws={w.key} />
                  <Link to={`/w/${w.key}/board`}>{w.key}</Link>
                </span>
              ),
            },
            { key: 'name', header: 'Name', role: 'meta', render: (w) => w.name },
            {
              key: 'archived',
              header: 'Archived',
              role: 'meta',
              render: (w) =>
                w.archived_at ? (
                  <time data-testid="archived-at" dateTime={new Date(w.archived_at).toISOString()}>
                    {dateTime(w.archived_at)}
                  </time>
                ) : (
                  <span className={f.muted}>–</span>
                ),
            },
            {
              key: 'restore',
              header: '',
              label: 'Actions',
              role: 'actions',
              render: (w) => (
                <Button
                  size="sm"
                  busy={restore.busy && restoring === w.key}
                  onClick={() => {
                    setRestoring(w.key)
                    void restore.run(w)
                  }}
                >
                  Restore<span className="sr-only"> {w.key}</span>
                </Button>
              ),
            },
          ]}
        />
      </div>
    </Section>
  )
}
