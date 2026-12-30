// Agents that may make workspaces by themselves (BAT-4, BAT-D134 A), in
// Server admin under Workspaces: a person who runs the server lets one
// agent, on one computer, make up to five of them within thirty days, sees
// what it made and what is left, and ends it. The person is the admin of
// each. The form says all of it before Allow, with everything the agent can
// do in a workspace it joins, since no one is asked before each one.
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { api, call } from '../api/client'
import { keys } from '../api/queries'
import type { WorkspaceGrantConnection, WorkspaceGrantRow } from '../api/types'
import { invalidate } from '../api/useApi'
import { EndAllowedDialog, useAllowed } from '../components/EndAllowed'
import { Section } from '../components/Page'
import { ProblemNotice } from '../components/ProblemNotice'
import { ListShortfall } from '../components/Whole'
import { Plus } from '../icons'
import { changedSince, dayTime, DAYS, endOf, keysProblem, mayMake, MOST, named, NO_LEADER, refusedFields, rolesOf, rolesProblem, whyOver } from '../lib/agentWorkspaces'
import { cx } from '../lib/cx'
import { DEFAULT_ROLE } from '../lib/configCards'
import { plural, shortDate, until } from '../lib/format'
import { guard } from '../lib/guard'
import { focusFirstInvalid, useNow } from '../lib/hooks'
import { joinCan, joinPowers, list } from '../lib/newWorkspace'
import { useIdemKey, useSubmit } from '../lib/useSubmit'
import { useMe } from '../session'
import { Alert } from '../ui/Alert'
import { Button } from '../ui/Button'
import { Checkbox } from '../ui/Check'
import { Dialog } from '../ui/Dialog'
import { EmptyState } from '../ui/EmptyState'
import { ErrorState } from '../ui/ErrorState'
import { Select } from '../ui/Select'
import { Loading } from '../ui/Spinner'
import { TextField } from '../ui/TextField'
import { useToast } from '../ui/Toast'
import { Avatar } from '../ui/Who'
import g_ from './AdminGrants.module.css'
import s from './AgentWorkspaces.module.css'

const asRead = guard('ui_let_agent_as_read', 'the form allows whatever the connection may do by the time it is sent, not what the person read')
const saysWhat = guard('ui_let_agent_says_what_changed', 'a refused form shows the server’s words, not what changed since it was opened')
const oneEach = guard('ui_let_agent_one_each', 'an agent that may make workspaces already can be chosen again')
const powersFirst = guard('ui_let_agent_powers', 'the form leaves out what an agent that joins can do beyond reading and writing')

const OLDER = 'This server may be older than this page: reload the page.'

/** Those over that show at first; the rest on request. */
const OVER_SHOWN = 5

export function AgentWorkspaces() {
  const me = useMe().person.handle
  const now = useNow(30_000)
  const allowed = useAllowed()
  const [letting, setLetting] = useState(false)
  const [ending, setEnding] = useState<WorkspaceGrantRow>()
  const [all, setAll] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const rows = allowed.data?.grants ?? []
  const live = rows.filter((g) => g.state === 'live')
  const over = rows.filter((g) => g.state !== 'live')
  const shown = [...live, ...(all ? over : over.slice(0, OVER_SHOWN))]
  const rowOf = (id: string) => box.current?.querySelector<HTMLElement>(`[data-id="${CSS.escape(id)}"]`)
  return (
    <Section
      title={<span id="agent-workspaces">Agents that make workspaces</span>}
      actions={
        <Button icon={<Plus size={14} />} onClick={() => setLetting(true)}>
          Allow an agent…
        </Button>
      }
    >
      <div ref={box} data-testid="agent-workspaces">
        <ListShortfall shown={rows.length} page={allowed.data} />
        {!allowed.data ? (
          allowed.error ? (
            <ErrorState inline error={allowed.error} what="The list of agents that may make workspaces" notHereText={OLDER} onRetry={() => allowed.reload()} />
          ) : (
            <Loading what="Loading the agents that may make workspaces" />
          )
        ) : shown.length === 0 ? (
          <EmptyState title="No agent may make workspaces by itself.">Allow one, and it makes as many as you say before a date you choose, without asking you each time. You are the admin of each.</EmptyState>
        ) : (
          <ul className={s.rows}>
            {shown.map((g) => (
              <Allowed key={g.id} g={g} me={me} now={now} onEnd={() => setEnding(g)} />
            ))}
          </ul>
        )}
        {over.length > OVER_SHOWN && !all && (
          <Button size="sm" onClick={() => setAll(true)}>
            Show {over.length - OVER_SHOWN} more that are over
          </Button>
        )}
      </div>
      {letting && (
        <LetAgentDialog
          onClose={() => setLetting(false)}
          onDone={(id) => {
            setLetting(false)
            void allowed.reload().then(() => requestAnimationFrame(() => rowOf(id)?.scrollIntoView({ block: 'center' })))
          }}
        />
      )}
      {ending && (
        <EndAllowedDialog
          g={ending}
          onClose={() => setEnding(undefined)}
          onEnded={() => {
            // The button goes with what it ended: the keyboard goes on from the row.
            const row = rowOf(ending.id)
            setEnding(undefined)
            requestAnimationFrame(() => row?.focus())
          }}
        />
      )}
    </Section>
  )
}

/** One agent that may, or could, make workspaces. */
function Allowed({ g, me, now, onEnd }: { g: WorkspaceGrantRow; me: string; now: number; onEnd: () => void }) {
  const live = g.state === 'live'
  const made = g.made ?? []
  const end = g.connection_expires_at ?? g.expires_at
  return (
    <li className={cx(g_.card, s.row)} tabIndex={-1} data-testid="agent-allowed" data-id={g.id} data-state={g.state}>
      <div className={cx(g_.head, s.what)}>
        <Avatar handle={g.agent} kind="agent" size={28} />
        <div className={g_.headText}>
          <h3 className={g_.title}>
            {g.agent} <span className={g_.muted}>on {g.host_label}</span> {mayMake(g)}
          </h3>
          <p className={g_.line}>
            {live ? `Until ${dayTime(end, now)} (${until(end, now)})${g.connection_expires_at ? ', when its connection expires' : ''}` : whyOver(g, me, now)}
            {g.key_prefix && ` · keys starting ${g.key_prefix}`}
            {live && !made.length && ' · made none yet'}
            {made.map((m, i) => (
              <span key={m.workspace}>
                {i ? ', ' : ' · made '}
                <Link className={s.made} to={`/w/${m.workspace}/board`}>
                  {m.workspace}
                </Link>{' '}
                on {shortDate(m.at, now).replaceAll(' ', '\u00a0')}
              </span>
            ))}
            {g.giver !== me && ` · allowed by ${g.giver}, the admin of each`}
          </p>
          {live && (
            <p className={g_.line}>
              {g.join_roles?.length ? `Joins each one as ${list(g.join_roles)}. ${[joinPowers(g.join_scopes ?? []), joinCan(g.join_scopes ?? [])].filter(Boolean).join(' ')}.` : 'Joins none: it can’t enter what it makes until someone adds it.'}
            </p>
          )}
        </div>
      </div>
      {live && (
        <Button size="sm" variant="danger" className={cx(g_.quietDanger, s.end)} aria-haspopup="dialog" onClick={onEnd}>
          Stop…<span className="sr-only"> {g.agent} making workspaces</span>
        </Button>
      )}
      {g.join_changed && (
        <Alert tone="warning" role="none" className={s.stuck} title="It can make none for now.">
          What {g.agent} can do on {g.host_label} has changed since {g.giver === me ? 'you' : g.giver} allowed this. Stop it, then allow it again.
        </Alert>
      )}
    </li>
  )
}

type Choices = { all: WorkspaceGrantConnection[]; total: number }

const readChoices = async (agent?: string): Promise<Choices> => {
  const out = await call(() => api.GET('/v1/workspace-grants', { params: { query: { connections: true, limit: 1, ...(agent && { agent }) } } }))
  return { all: out.connections ?? [], total: out.connections_total ?? 0 }
}

// Its role starts as a new workspace's agents do on Team, in sight once it joins.
const START = { conn: '', count: '1', days: '7', keys: '', joins: false, roles: DEFAULT_ROLE }

/** The form. What a connection may do is what it was when the form was read, until a refusal reads it again and says what changed: never something else than the person has read. */
function LetAgentDialog({ onClose, onDone }: { onClose: () => void; onDone: (id: string) => void }) {
  const toast = useToast()
  const idem = useIdemKey()
  const now = useNow(60_000)
  const [choices, setChoices] = useState<Choices>()
  const [unread, setUnread] = useState<unknown>()
  const [find, setFind] = useState('')
  const [start, setStart] = useState(START)
  const [d, setD] = useState(START)
  const [checked, setChecked] = useState(false)
  const [changed, setChanged] = useState('')
  const [badRoles, setBadRoles] = useState('')
  const body = useRef<HTMLFormElement>(null)
  const set = (p: Partial<typeof START>) => setD((x) => ({ ...x, ...p }))

  // The last read asked for is the one shown: a handle is read as it is typed.
  const asked = useRef(0)
  const read = async (agent?: string) => {
    const mine = ++asked.current
    setUnread(undefined)
    try {
      const got = await readChoices(agent)
      if (mine === asked.current) setChoices(got)
      return got
    } catch (e) {
      if (mine === asked.current) setUnread(e)
      return undefined
    }
  }
  useEffect(() => {
    void read().then((got) => {
      const free = got?.all.filter((c) => !c.grant) ?? []
      // One that can be chosen, of one: it is.
      if (free.length !== 1 || got!.total > 1 + got!.all.length - free.length) return
      const first = { ...START, conn: free[0]!.id }
      setStart(first)
      setD(first)
    })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])
  const ready = !!choices?.all.length
  useEffect(() => {
    if (ready) body.current?.querySelector<HTMLElement>('select')?.focus()
  }, [ready])


  const options = named(choices?.all ?? [])
  const chosen = options.find((o) => o.c.id === d.conn)
  const agent = chosen?.c.agent ?? 'The agent'
  const scopes = chosen?.c.scopes ?? []
  const end = endOf(now, Number(d.days), chosen?.c)
  const problems = {
    conn: chosen ? '' : 'Choose an agent.',
    keys: keysProblem(d.keys),
    roles: d.joins ? badRoles || rolesProblem(d.roles) : '',
  }
  const err = (k: keyof typeof problems) => (checked && problems[k]) || undefined
  const invalid = () => requestAnimationFrame(() => focusFirstInvalid(body.current))

  const submit = useSubmit(async () => {
    setChecked(true)
    setChanged('')
    if (!chosen || problems.keys || problems.roles) return void invalid()
    const send = {
      connection: chosen.c.id,
      max_count: Number(d.count),
      expires_in_days: Number(d.days),
      ...(d.keys && { key_prefix: d.keys }),
      ...(d.joins && { join: { roles: rolesOf(d.roles), ...(!asRead.off() && { scopes: scopes as never }) } }),
    }
    try {
      const out = await idem.send('', send, (b) => call(() => api.POST('/v1/workspace-grants', { body: b })))
      toast(`${out.agent} may make ${plural(send.max_count, 'workspace')} until ${dayTime(Math.min(out.expires_at, chosen.c.expires_at ?? Infinity), Date.now())}.`, 'success')
      invalidate(keys.workspaceGrants)
      onDone(out.grant.id)
    } catch (e) {
      const at = refusedFields(e)
      if (at.includes('join.roles')) {
        setBadRoles(NO_LEADER)
        return void invalid()
      }
      if (saysWhat.off() || !at.some((x) => x === 'connection' || x === 'join.scopes')) throw e
      // The connection is not what it was: read again, say how, and wait for another press.
      const got = await read(find.trim() || undefined)
      const what = got && changedSince(chosen.name, chosen.c, got.all.find((c) => c.id === chosen.c.id))
      if (!what) throw e
      setChanged(what)
    }
  })

  // Allow is at the foot, a refusal at the head.
  useEffect(() => {
    if (changed || submit.error) body.current?.querySelector('[role="alert"]')?.scrollIntoView({ block: 'center' })
  }, [changed, submit.error])

  return (
    <Dialog
      title="Let an agent make workspaces"
      onClose={onClose}
      fill
      testid="let-agent-dialog"
      dirty={JSON.stringify(d) !== JSON.stringify(start) && !submit.busy}
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            {choices && !ready && !find ? 'Close' : 'Cancel'}
          </Button>
          {(ready || find) && (
            <Button type="submit" form="let-agent-form" variant="primary" busy={submit.busy}>
              Allow
            </Button>
          )}
        </>
      }
    >
      {!choices && (unread ? <ErrorState inline error={unread} what="The list of agents to choose from" notHereText={OLDER} onRetry={() => void read()} /> : <Loading what="Loading the agents" />)}
      {choices && !ready && !find && (
        <EmptyState title="No agent can be chosen yet.">
          An agent needs the permission “Add agents” on its connection, and none has it. Give it on <Link to="/team">Team</Link>, then come back here.
        </EmptyState>
      )}
      {(ready || find) && (
        <form
          id="let-agent-form"
          data-testid="let-agent-form"
          ref={body}
          noValidate
          onSubmit={(e: FormEvent) => {
            e.preventDefault()
            void submit.run()
          }}
        >
          <p className={s.lead}>The agent names and makes them by itself, without asking you each time.</p>
          <ProblemNotice error={submit.error} />
          {changed && (
            <Alert tone="warning" role="alert" title="Nothing was allowed." testid="let-agent-changed">
              {changed}
            </Alert>
          )}
          {choices!.total > choices!.all.length || find ? (
            <TextField
              label="Find an agent"
              kind="handle"
              value={find}
              onChange={(e) => {
                setFind(e.target.value)
                void read(e.target.value.trim() || undefined)
              }}
              hint={find ? 'Its whole handle, such as coord-1.' : `The first ${choices!.all.length} of ${choices!.total} are listed. Write a whole handle to list that agent’s.`}
            />
          ) : null}
          <Select
            label="Agent and its computer"
            value={d.conn}
            onChange={(e) => {
              set({ conn: e.target.value })
              setChanged('')
            }}
            options={[{ value: '', label: 'Choose one' }, ...options.map((o) => ({ value: o.c.id, label: o.c.grant && !oneEach.off() ? `${o.name}: may make some already; stop that first` : o.name, disabled: !!o.c.grant && !oneEach.off() }))]}
            error={err('conn')}
            hint={
              <>
                Not listed? Its connection needs the permission “Add agents”. Give it on <Link to="/team">Team</Link>.
              </>
            }
          />
          <div className={s.pair}>
            <Select label="How many" value={d.count} onChange={(e) => set({ count: e.target.value })} options={Array.from({ length: MOST }, (_, i) => ({ value: String(i + 1), label: plural(i + 1, 'workspace') }))} />
            <Select label="Until" value={d.days} onChange={(e) => set({ days: e.target.value })} options={DAYS.map((n) => ({ value: String(n), label: plural(n, 'day') }))} hint={`${dayTime(end.at, now)}${end.cut ? ', when its connection expires' : ''}`} />
          </div>
          <TextField
            label="Their keys start with (optional)"
            value={d.keys}
            onChange={(e) => set({ keys: e.target.value.toUpperCase().trim() })}
            maxLength={9}
            kind="keys"
            hint="A key is what a workspace’s tickets start with, such as XA in XA-7. Leave it blank to let the agent choose."
            error={err('keys')}
          />
          <Checkbox label={`${agent} joins each one as an ordinary member`} checked={d.joins} onChange={(e) => set({ joins: e.target.checked })} />
          <div className={s.joins}>
            {d.joins ? (
              <>
                <TextField
                  label="Its roles there"
                  kind="handle"
                  value={d.roles}
                  onChange={(e) => {
                    set({ roles: e.target.value })
                    setBadRoles('')
                  }}
                  hint="What it works as: which moves and decisions are open to it there. Commas separate several."
                  error={err('roles')}
                />
                {chosen ? (
                  <div className={s.can} data-testid="let-agent-can">
                    {joinPowers(scopes) && !powersFirst.off() && <p>{joinPowers(scopes)}</p>} <p>{joinCan(scopes)}.</p>
                  </div>
                ) : (
                  <p className={s.note}>Choose the agent to read what it can do there.</p>
                )}
              </>
            ) : (
              <p className={s.note}>Without this it can’t enter what it makes until you add it.</p>
            )}
          </div>
          <ul className={s.facts}>
            <li>
              You are the admin of each one. {agent} never is.
            </li>
            <li>Each one shows on your Dashboard, under Check.</li>
            <li>You can stop this at any time, here or from Check. What it made stays.</li>
          </ul>
        </form>
      )}
    </Dialog>
  )
}
