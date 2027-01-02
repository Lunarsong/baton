// The Lint page (/w/:ws/admin/lint; slice 4 plan, sections 2 and 6; D3;
// rulings 33 and 37; lint.html view 1), a workspace admin's, in Team's frame
// as look-step-layouts.md gives Grants and Server admin: a title row, then
// each list a panel of rows, its actions small and quiet at the row's end.
// Nothing here shows the text a rule matched.
//
// - This workspace's rules: literal or RE2, a confidential one marked, so
//   agents see only its id; Edit and Remove.
// - Allowed: entries that let a text pass one rule, an agent's proposal
//   waiting with Review (approved only on its card, R64); secrets never pass.
// - Try a text: lint.check against the workspace's rules; nothing is kept.
// - Scan: text written under an older ruleset, over rows, events or
//   attachments (ruling 37), each hit a place, a field (or a file's line),
//   characters and a rule, with Redact….
// - Baton's rules, always on and read only.
//
// One primary: Add a rule.
import { useEffect, useMemo, useRef, useState, type RefObject } from 'react'
import { Link, useLocation, useParams } from 'react-router'
import { api, ApiError, call } from '../api/client'
import type { components } from '../api/schema'
import { useApi, invalidate } from '../api/useApi'
import { Page } from '../components/Page'
import { ProblemNotice } from '../components/ProblemNotice'
import { OldTextLine, oldTextKey } from '../components/OldText'
import { useNamedSection } from '../lib/hooks'
import { fieldName, RedactDialog, type RedactionTarget } from '../components/RedactDialog'
import { Lock, Plus, Scan } from '../icons'
import { cx } from '../lib/cx'
import { agoShort, clock, dateTime, plural, shortId } from '../lib/format'
import { guard } from '../lib/guard'
import { allPages } from '../lib/pages'
import { useIdemKey, useSubmit } from '../lib/useSubmit'
import { useSession } from '../session'
import { Badge } from '../ui/Badge'
import { Button } from '../ui/Button'
import { Checkbox } from '../ui/Check'
import { Dialog } from '../ui/Dialog'
import { EmptyState } from '../ui/EmptyState'
import { Panel } from '../ui/Panel'
import { Select } from '../ui/Select'
import { TextArea, TextField } from '../ui/TextField'
import { useToast } from '../ui/Toast'
import s from './AdminLint.module.css'

type Rule = components['schemas']['LintRuleView']
type Allow = components['schemas']['LintAllowView']
type Hit = components['schemas']['LintScanHit']
type Match = components['schemas']['LintMatch']

const SCOPES = [
  { value: 'rows', label: 'Tickets, entries and decisions' },
  { value: 'events', label: 'The record of events' },
  { value: 'attachments', label: 'Attachments: text, archives and pictures’ metadata' },
] as const
type ScanScope = (typeof SCOPES)[number]['value']

const lintKeys = {
  rules: (ws: string) => `lint_rule.list:${ws}`,
  allow: (ws: string) => `lint_allow.list:${ws}`,
}

/** A scan hit's place in words, and where it leads: "PA-9 · entry", "PA-D7 · an answer". */
export function hitPlace(h: Pick<Hit, 'object' | 'id' | 'ticket' | 'member' | 'metadata' | 'line' | 'field'>): { text: string; to?: string } {
  // A row hit names its ticket, or a decision's key for a decision's text
  // and an answer's; one that names neither (a template's) shows a short id.
  const t = h.ticket ?? (h.object === 'decision' ? undefined : shortId(h.id))
  switch (h.object) {
    case 'entry':
      return { text: `${t} · entry`, to: h.ticket ? `/t/${h.ticket}#entry-${h.id}` : undefined }
    case 'summary':
      return { text: `${t} · summary`, to: h.ticket ? `/t/${h.ticket}` : undefined }
    case 'ticket':
      return { text: `${t ?? h.id} · its title`, to: `/t/${t ?? h.id}` }
    case 'item':
    case 'link':
    case 'wait':
      return { text: `${t} · ${h.object}`, to: h.ticket ? `/t/${h.ticket}` : undefined }
    case 'decision':
      return { text: `${h.ticket ?? shortId(h.id)} · the request`, to: h.ticket ? `/d/${h.ticket}` : undefined }
    case 'decision_answer':
      return { text: `${t ?? 'a decision'} · an answer`, to: t?.includes('-D') ? `/d/${t}` : undefined }
    case 'proposal':
      return { text: `${h.ticket ?? shortId(h.id)} · a request` }
    case 'attachment': {
      const at = h.member ? `${h.member}${h.line ? `, line ${h.line}` : ''}` : h.metadata ? `its ${h.metadata}` : h.line ? `line ${h.line}` : 'a file'
      return { text: `${t} · a file, ${at}`, to: h.ticket ? `/t/${h.ticket}#attachments` : undefined }
    }
    case 'template':
      return { text: `${t} · ${h.field === 'retire_reason' ? 'the retired template’s reason' : `a template’s ${fieldName(h.field ?? 'text')}`}` }
    default:
      return { text: `${h.object} ${h.id}` }
  }
}

const noEffect = guard('ui_lint_no_effect', 'an allow entry for a secret rule shows as if it let its text pass')

/** What an allow entry's row says beside its rule: a secret rule's entry covers nothing (R209, BAT-55). */
export function allowEffect(a: Pick<Allow, 'no_effect'>): string | null {
  return a.no_effect && !noEffect.off() ? 'No effect: secrets never pass' : null
}

type MarkRow = components['schemas']['LintMarkView']

/** A marked entry's place: "PA-31 · note", leading to the entry. */
export function markPlace(m: Pick<MarkRow, 'ticket' | 'type' | 'entry'>): { text: string; to: string } {
  return { text: `${m.ticket} · ${m.type}`, to: `/t/${m.ticket}#entry-${m.entry}` }
}

/**
 * Paths on hosts (needed-paths.html, B's Lint page): every entry that marks
 * a path with its host, newest first, by place, host, how many paths and
 * who; each with Redact…, which takes the entry's text whole (R209, BAT-29).
 */
function MarksPanel({ ws }: { ws: string }) {
  const first = useApi(ws ? `lint_mark.list:${ws}` : null, () => call(() => api.GET('/v1/workspaces/{ws}/lint/marks', { params: { path: { ws }, query: { limit: 50 } } })))
  const [after, setAfter] = useState<{ rows: MarkRow[]; next?: string }>()
  const [redact, setRedact] = useState<MarkRow>()
  const [gone, setGone] = useState<string[]>([])
  const cursor = after ? after.next : first.data?.next_cursor
  const more = useSubmit(async () => {
    const r = await call(() => api.GET('/v1/workspaces/{ws}/lint/marks', { params: { path: { ws }, query: { limit: 50, cursor } } }))
    setAfter((a) => ({ rows: [...(a?.rows ?? []), ...(r.marks ?? [])], next: r.next_cursor || undefined }))
  })
  const rows = [...(first.data?.marks ?? []), ...(after?.rows ?? [])].filter((m) => !gone.includes(m.entry))
  return (
    <Panel title="Paths on hosts" count={rows.length} testid="lint-marks">
      <ProblemNotice error={first.error ?? more.error} title="The marked paths could not be read." />
      {first.data && rows.length === 0 ? (
        <div className={s.body}>
          <EmptyState title="No path is marked yet.">A writer marks a path a reader needs with its host, [PATH](host:LABEL), and it is listed here.</EmptyState>
        </div>
      ) : (
        rows.length > 0 && (
          <table className={s.table}>
            <thead>
              <tr>
                <th scope="col">Where</th>
                <th scope="col">Host</th>
                <th scope="col">Paths</th>
                <th scope="col">Who</th>
                <th scope="col">
                  <span className="sr-only">Actions</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {rows.map((m) => {
                const p = markPlace(m)
                return (
                  <tr key={m.entry} data-testid="lint-mark-row">
                    <td>
                      <Link to={p.to}>{p.text}</Link>
                    </td>
                    <td data-label="Host">{[...new Set((m.marks ?? []).map((x) => x.host))].join(', ')}</td>
                    <td className={s.cell} data-label="Paths" title={(m.marks ?? []).map((x) => x.path).join('\n')}>
                      {(m.marks ?? []).length}
                    </td>
                    <td className={s.cell} data-label="Who">
                      {m.written.by?.handle ?? ''} · {agoShort(m.written.at, Date.now())}
                    </td>
                    <td className={s.acts}>
                      <Button variant="ghost" size="sm" onClick={() => setRedact(m)} aria-label={`Redact ${p.text}`}>
                        Redact…
                      </Button>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        )
      )}
      {cursor && (
        <p className={s.more}>
          <Button size="sm" busy={more.busy} onClick={() => void more.run()}>
            Show more
          </Button>
        </p>
      )}
      <p className={s.foot}>Every path a writer marked with its host, by place and host, newest first. Redact… takes the entry’s text whole.</p>
      {redact && (
        <RedactDialog
          ws={ws}
          targets={[{ object: 'entry', id: redact.entry, field: 'body' }]}
          subject={markPlace(redact).text}
          about="The whole text of the entry is redacted, not only its paths."
          onClose={() => setRedact(undefined)}
          onDone={() => setGone((g) => [...g, redact.entry])}
        />
      )}
    </Panel>
  )
}

type CheckPlace = components['schemas']['AgentCheckPlace']

/**
 * An agent-check place in words, and where it leads: "PA-7 · entry" to the entry, "PA-8 · summary" to its ticket, "PA-3 · step" to the
 * step on its arc, "PA-9 · title" to its ticket, "PA-3 · plan" to its arc, "PA-D3 · decision" to its page.
 */
export function checkPlace(p: Pick<CheckPlace, 'object' | 'ticket' | 'entry' | 'item' | 'decision'>): { text: string; to: string } {
  if (p.object === 'decision') return { text: `${p.decision} · decision`, to: `/d/${p.decision}` }
  if (p.object === 'entry') return { text: `${p.ticket} · entry`, to: `/t/${p.ticket}#entry-${p.entry}` }
  if (p.object === 'item') return { text: `${p.ticket} · step`, to: `/t/${p.ticket}#step-${p.item}` }
  if (p.object === 'ticket') return { text: `${p.ticket} · title`, to: `/t/${p.ticket}` }
  if (p.object === 'plan') return { text: `${p.ticket} · plan`, to: `/t/${p.ticket}` }
  return { text: `${p.ticket} · summary`, to: `/t/${p.ticket}` }
}

/** The codes each count of the arc checks holds (R408). */
const planCodes: CheckPlace['code'][] = ['step_measure', 'done_when_pull_request', 'plan_long', 'steps_alike', 'steps_without_tickets', 'ticket_without_step']

/** A place of the arc checks: a ticket on no step of its arc's plan says so ("PA-9 · no step"); the rest read as checkPlace's. */
function planPlace(p: CheckPlace): { text: string; to: string } {
  return p.code === 'ticket_without_step' ? { text: `${p.ticket} · no step`, to: `/t/${p.ticket}` } : checkPlace(p)
}

/** The find check's code (R414): a near-duplicate warned or refused. */
const POSSIBLE_DUPLICATE = 'possible_duplicate'

/**
 * A near-duplicate's place (agent_check.counts, possible_duplicate): a
 * warning on ticket.create, object ticket, names the ticket filed ("PA-21 ·
 * warned"); a refused filing, object refusal, which filed nothing, the top
 * candidate it was refused beside ("refused beside PA-4").
 */
function duplicatePlace(p: CheckPlace): { text: string; to: string } {
  const text = p.object === 'refusal' ? `refused beside ${p.ticket}` : `${p.ticket} · warned`
  return { text, to: `/t/${p.ticket}` }
}

/** One agent's count of one check, its newest places as links, and how many more it holds. */
function CheckCount({ label, count, places, place = checkPlace }: { label: string; count: number; places: CheckPlace[]; place?: (p: CheckPlace) => { text: string; to: string } }) {
  const more = count - places.length
  return (
    <td className={s.cell} data-label={label} data-testid="lint-agent-count" data-count={count}>
      <span className={s.checks}>
        <b className={s.checkNum}>{count}</b>
        {places.map((p, i) => {
          const x = place(p)
          return (
            <Link key={i} to={x.to} title={dateTime(p.at)}>
              {x.text}
            </Link>
          )
        })}
        {more > 0 && places.length > 0 && <span>and {more} more</span>}
      </span>
    </td>
  )
}

/**
 * Agent checks (R297, R306): each agent warned in the last 7 days, most
 * warnings first, with its asks left in a note, a hand-off or a summary,
 * its decisions sent without their pictures, its notes left where a
 * person's question is open, its arc steps and plans written as tasks and
 * its tickets on no step of their arc's plan, its steps and titles naming
 * another tracker's issue (R408), and its near-duplicate tickets, warned
 * and refused (R414; agent_check.counts); each count links to its newest
 * places, and the agents left out of the reply are counted below.
 */
export function AgentChecksPanel({ ws }: { ws: string }) {
  const q = useApi(ws ? `agent_check.counts:${ws}` : null, () => call(() => api.GET('/v1/workspaces/{ws}/lint/agent-checks', { params: { path: { ws } } })))
  const agents = q.data?.agents ?? []
  const cut = q.data?.cut ?? 0
  return (
    <Panel title="Agent checks" count={agents.length + cut} testid="lint-agent-checks">
      <ProblemNotice error={q.error} title="The agent checks could not be read." />
      {q.data && agents.length === 0 ? (
        <div className={s.body}>
          <EmptyState title="No agent was warned in the last 7 days.">
            An agent that asks a person in a note, a hand-off or a summary, sends a decision without its pictures, leaves a note where a person’s question is open, writes a project’s step or plan
            as tasks, leaves a ticket on no step of its project’s plan, names another tracker’s issue in a step or a title, or files a ticket like one already open, is warned with the fix, and counted here.
          </EmptyState>
        </div>
      ) : (
        agents.length > 0 && (
          <table className={s.table}>
            <thead>
              <tr>
                <th scope="col">Agent</th>
                <th scope="col">Asks outside Answer and Decide</th>
                <th scope="col">Decisions without pictures</th>
                <th scope="col">Answers sent as notes</th>
                <th scope="col">Plans as tasks, tickets on no step</th>
                <th scope="col">Other trackers’ issues</th>
                <th scope="col">Near-duplicates</th>
              </tr>
            </thead>
            <tbody>
              {agents.map((a) => (
                <tr key={a.agent} data-testid="lint-agent-row" data-agent={a.agent}>
                  <td>
                    <b>{a.agent}</b>
                  </td>
                  {/* Two codes of up to ten places each: the newest ten. */}
                  <CheckCount label="Asks" count={a.asks} places={(a.places ?? []).filter((p) => p.code === 'ask_as_question' || p.code === 'choices_as_question').slice(0, 10)} />
                  <CheckCount label="Pictures" count={a.pictures} places={(a.places ?? []).filter((p) => p.code === 'pictures_not_in_decision')} />
                  <CheckCount label="Answers" count={a.answers} places={(a.places ?? []).filter((p) => p.code === 'answer_as_note')} />
                  {/* Six codes of up to ten places each: the newest ten, as each other count shows. */}
                  <CheckCount label="Plans" place={planPlace} count={a.plans} places={(a.places ?? []).filter((p) => planCodes.includes(p.code)).slice(0, 10)} />
                  <CheckCount label="Trackers" count={a.trackers} places={(a.places ?? []).filter((p) => p.code === 'outside_tracker')} />
                  <CheckCount label="Near-duplicates" count={a.duplicates} places={(a.places ?? []).filter((p) => p.code === POSSIBLE_DUPLICATE)} place={duplicatePlace} />
                </tr>
              ))}
            </tbody>
          </table>
        )
      )}
      {cut > 0 && (
        <p className={s.cut} data-testid="lint-agent-cut">
          {plural(cut, 'more agent')} left out, with fewer warnings.
        </p>
      )}
      <p className={s.foot}>
        The last 7 days. An agent asks a person with a question, or a decision with its pictures in it, and answers a person’s question with an answer, never in a note; it writes a project’s steps
        as outcomes, with a Baton ticket for each piece of work; it adds its report to a ticket already open, links it, or says why it differs. Each warning names the fix; a near-duplicate
        that is too close is refused until it does.
      </p>
    </Panel>
  )
}

/** A hit's redaction target: the whole field, or the whole file (span redaction is cut: B1-G4). */
export function hitTarget(h: Hit): RedactionTarget {
  if (h.object === 'attachment') return { object: 'attachment', id: h.id, field: 'content' }
  return { object: h.object as RedactionTarget['object'], id: h.id, field: h.field ?? 'body' }
}

/** Above a table: why some of its rows are marked, when a redaction led here. */
function MarkedLine({ count }: { count: number }) {
  if (count === 0) return null
  return (
    <p className={s.foot} data-testid="lint-marked">
      {count === 1 ? 'The marked row holds' : `The ${count} marked rows hold`} some of the words that a redaction took out, unless edited since. If they have to go here too, edit {count === 1 ? 'it: a removed one keeps its text' : 'them: a removed one keeps its text'}.
    </p>
  )
}

export function AdminLintPage() {
  const { ws = '' } = useParams()
  const { me, membership } = useSession()
  const m = membership(ws)
  const admin = m?.access === 'admin'
  const rules = useApi(ws && admin ? lintKeys.rules(ws) : null, () => allPages((cursor?: string) => call(() => api.GET('/v1/workspaces/{ws}/lint/rules', { params: { path: { ws }, query: { limit: 100, cursor } } })), 'rules'))
  const allow = useApi(ws && admin ? lintKeys.allow(ws) : null, () => allPages((cursor?: string) => call(() => api.GET('/v1/workspaces/{ws}/lint/allow', { params: { path: { ws }, query: { limit: 100, cursor } } })), 'allow'))
  const proposals = useApi(ws && admin ? `proposal.list:${ws}:lint_allow` : null, () => call(() => api.GET('/v1/proposals', { params: { query: { workspace: ws, limit: 50 } } })))
  const [adding, setAdding] = useState<Rule | 'new'>()
  const [allowing, setAllowing] = useState<Allow | 'new'>()
  const [removing, setRemoving] = useState<{ kind: 'rule' | 'allow'; id: string; name: string; version: number }>()
  // The list cuts a long row to fit, so an edit starts from the rule or
  // allowed text as it is now, whole: a save would keep the cut.
  const editRule = useSubmit(async (row: Rule) => {
    const now = (await call(() => api.GET('/v1/workspaces/{ws}/lint/rules/{id}', { params: { path: { ws, id: row.id } } }))).rule
    if (now.version !== row.version) reload()
    setAdding(now)
  })
  const editAllow = useSubmit(async (row: Allow) => {
    const now = (await call(() => api.GET('/v1/workspaces/{ws}/lint/allow/{id}', { params: { path: { ws, id: row.id } } }))).allow
    if (now.version !== row.version) reload()
    setAllowing(now)
  })
  // Baton's own rules come first, each with its words (lint_rule.list's
  // builtin rows): the text rules and the two that read a picture's metadata.
  const own = (rules.data?.rules ?? []).filter((r) => !r.builtin)
  const defaults = (rules.data?.rules ?? []).filter((r) => r.builtin)
  const waiting = (proposals.data?.proposals ?? []).filter((p) => p.operation === 'lint_allow.add')
  const ruleName = useMemo(() => new Map((rules.data?.rules ?? []).map((r) => [r.rule, r.reason ?? ''])), [rules.data])
  const ruleset = rules.data?.ruleset
  // The rules and allowed texts a redaction led here for, the one followed
  // first: /w/PA/admin/lint#rule-partner-name,allow-la_…. Its row comes to the
  // middle, so that the line above the table, which says why, is seen too.
  const hash = useLocation().hash.slice(1)
  const named = /^(rule|allow)-/.test(hash) ? hash.split(',') : []
  const namedRow = useNamedSection(named.length > 0 ? hash : 'rule-', !!rules.data && (!!allow.data || !named.some((n) => n.startsWith('allow-'))), 'center') as RefObject<HTMLTableRowElement | null>
  const marking = (row: string) => ({ 'aria-current': named.includes(row) || undefined, ref: named[0] === row ? namedRow : undefined })

  if (!admin) {
    return (
      <Page title="Lint">
        <EmptyState title="Only a workspace’s admins see its lint rules.">Ask an admin of {ws} to add a rule or allow a text.</EmptyState>
      </Page>
    )
  }
  const reload = () => {
    invalidate(lintKeys.rules(ws))
    invalidate(lintKeys.allow(ws))
    invalidate(oldTextKey(ws))
    invalidate(`proposal.list:${ws}:lint_allow`)
  }
  return (
    <Page
      title="Lint"
      sub={`Baton refuses text and files that match these rules before anything is kept. ${m?.name ?? ws}${ruleset ? ` · ruleset ${ruleset}` : ''}`}
      actions={
        <Button variant="primary" icon={<Plus size={14} />} onClick={() => setAdding('new')} data-testid="lint-add-rule">
          Add a rule
        </Button>
      }
      testid="lint-page"
    >
      <div className={s.stack}>
      <OldTextLine ws={ws} runsServer={!!me?.person.operator} />
      <ProblemNotice error={rules.error ?? editRule.error} title="The rules could not be read." />
      <Panel title="This workspace’s rules" count={own.length} testid="lint-rules">
        {own.length === 0 ? (
          <div className={s.body}>
            <EmptyState title="No rules of this workspace’s yet.">Baton’s own rules, under the list, always apply. Add a rule for a name or a number of your own that must never be kept.</EmptyState>
          </div>
        ) : (
          <>
          <MarkedLine count={own.filter((r) => named.includes(`rule-${r.rule}`)).length} />
          <table className={s.table}>
            <thead>
              <tr>
                <th scope="col">Rule</th>
                <th scope="col">Why</th>
                <th scope="col">Added</th>
                <th scope="col">
                  <span className="sr-only">Actions</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {own.map((r) => (
                <tr key={r.id} data-testid="lint-rule" data-rule={r.rule} {...marking(`rule-${r.rule}`)}>
                  <td>
                    <code className={s.pattern}>{r.pattern ?? '(confidential)'}</code>
                    <span className={s.meta}>
                      <code>{r.rule}</code> · {r.kind === 're2' ? 'Pattern' : 'Literal text'}
                      {r.confidential && (
                        <Badge outline className={s.conf}>
                          <Lock size={12} /> Confidential
                        </Badge>
                      )}
                    </span>
                  </td>
                  <td>{r.reason}</td>
                  <td className={s.cell}>{r.added ? `${r.added.by?.handle ?? ''} · ${agoShort(r.added.at, Date.now())}` : ''}</td>
                  <td className={s.acts}>
                    <Button variant="ghost" size="sm" onClick={() => void editRule.run(r)} aria-label={`Edit rule ${r.rule}`}>
                      Edit
                    </Button>
                    <Button variant="danger" size="sm" className={s.remove} onClick={() => setRemoving({ kind: 'rule', id: r.id, name: r.rule, version: r.version })} aria-label={`Remove rule ${r.rule}`}>
                      Remove
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          </>
        )}
        <p className={s.foot}>A confidential rule’s pattern shows only here. Agents and the command line see its id, in a refusal and a scan.</p>
      </Panel>

      <Panel
        title="Allowed"
        count={(allow.data?.allow ?? []).length + waiting.length}
        testid="lint-allow"
        action={
          <Button variant="ghost" size="sm" icon={<Plus size={14} />} onClick={() => setAllowing('new')} data-testid="lint-allow-add">
            Allow a text
          </Button>
        }
      >
        <ProblemNotice error={allow.error ?? editAllow.error} title="The allowed texts could not be read." />
        {(allow.data?.allow ?? []).length + waiting.length === 0 ? (
          <div className={s.body}>
            <EmptyState title="Nothing is allowed past a rule.">An agent proposes what to allow, and a person approves it here.</EmptyState>
          </div>
        ) : (
          <>
          <MarkedLine count={(allow.data?.allow ?? []).filter((a: Allow) => named.includes(`allow-${a.id}`)).length} />
          <table className={s.table}>
            <thead>
              <tr>
                <th scope="col">Text</th>
                <th scope="col">Passes the rule</th>
                <th scope="col">Why</th>
                <th scope="col">Added</th>
                <th scope="col">
                  <span className="sr-only">Actions</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {(allow.data?.allow ?? []).map((a: Allow) => (
                <tr key={a.id} data-testid="lint-allow-row" data-allow={a.id} {...marking(`allow-${a.id}`)}>
                  <td>
                    <code className={s.pattern}>{a.pattern}</code>
                  </td>
                  <td>
                    <code>{a.rule}</code>
                    {allowEffect(a) && (
                      <Badge className={s.conf} testid="lint-allow-no-effect">
                        {allowEffect(a)}
                      </Badge>
                    )}
                  </td>
                  <td>{a.reason}</td>
                  <td className={s.cell}>{a.added ? `${a.added.by?.handle ?? ''} · ${agoShort(a.added.at, Date.now())}` : ''}</td>
                  <td className={s.acts}>
                    <Button variant="ghost" size="sm" onClick={() => void editAllow.run(a)} aria-label={`Edit the allowed text ${a.pattern}`}>
                      Edit
                    </Button>
                    <Button variant="danger" size="sm" className={s.remove} onClick={() => setRemoving({ kind: 'allow', id: a.id, name: a.pattern, version: a.version })} aria-label={`Remove the allowed text ${a.pattern}`}>
                      Remove
                    </Button>
                  </td>
                </tr>
              ))}
              {waiting.map((p) => (
                <tr key={p.key} data-testid="lint-allow-proposal">
                  <td colSpan={3}>
                    {p.what}
                    <Badge tone="warning" className={s.conf}>
                      waits for approval
                    </Badge>
                  </td>
                  <td className={s.cell}>
                    proposed by {p.proposer} · {agoShort(p.proposed_at, Date.now())}
                  </td>
                  <td className={s.acts}>
                    <Link to={`/p/${p.key}`}>Review</Link>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          </>
        )}
        <p className={s.foot}>An agent proposes what to allow, and a person approves it. Secrets never pass: no text is allowed for a token, a key or a password.</p>
      </Panel>

      <MarksPanel ws={ws} />
      <AgentChecksPanel ws={ws} />
      <TryText ws={ws} names={ruleName} />
      <ScanPanel key={ws} ws={ws} names={ruleName} ruleset={ruleset} />

      <Panel title="Baton’s rules, always on" count={defaults.length} testid="lint-defaults">
        <dl className={s.defaults}>
          {defaults.map((r) => (
            <div key={r.rule}>
              <dt>
                <code>{r.rule}</code>
              </dt>
              <dd>{r.reason}</dd>
            </div>
          ))}
        </dl>
      </Panel>

      </div>
      {adding && <RuleDialog ws={ws} rule={adding === 'new' ? undefined : adding} onClose={() => setAdding(undefined)} onDone={reload} />}
      {allowing && <AllowDialog ws={ws} entry={allowing === 'new' ? undefined : allowing} rules={rules.data?.rules ?? []} onClose={() => setAllowing(undefined)} onDone={reload} />}
      {removing && <RemoveDialog ws={ws} what={removing} onClose={() => setRemoving(undefined)} onDone={reload} />}
    </Page>
  )
}

/** Try a text: lint.check with the workspace's rules; nothing typed here is kept. */
function TryText({ ws, names }: { ws: string; names: Map<string, string> }) {
  const [text, setText] = useState('')
  const [out, setOut] = useState<components['schemas']['LintCheckOut']>()
  const check = useSubmit(async () => {
    setOut(await call(() => api.POST('/v1/lint/check', { body: { text, workspace: ws } })))
  })
  return (
    <Panel title="Try a text" testid="lint-try">
      <div className={s.body}>
        <TextArea label="A text to check" hideLabel rows={3} value={text} onChange={(e) => setText(e.target.value)} placeholder="Paste a text to see which rules it meets." data-testid="lint-try-text" />
        <p className={s.row}>
          <Button size="sm" busy={check.busy} disabled={!text.trim()} onClick={() => void check.run()} data-testid="lint-try-check">
            Check
          </Button>
          <span className={s.meta}>Nothing you type here is kept.</span>
        </p>
        <ProblemNotice error={check.error} />
        {out &&
          (out.clean ? (
            <p className={s.clean} role="status" data-testid="lint-try-clean">
              No rule matches it.
            </p>
          ) : (
            <ul className={s.matches} data-testid="lint-try-matches">
              {(out.matches ?? []).map((x: Match, i) => (
                <li key={i}>
                  <b>Line {x.line ?? 1}</b>
                  <span>
                    <code>{x.rule}</code> {names.get(x.rule) ?? ''}
                    {x.fix && <span className={s.meta}>{x.fix}</span>}
                  </span>
                </li>
              ))}
              {out.omitted ? <li className={s.meta}>And {plural(out.omitted, 'more match', 'more matches')}.</li> : null}
            </ul>
          ))}
      </div>
    </Panel>
  )
}

const scanReadsOn = guard('ui_scan_reads_on', 'Scan stops after one page, which on a large workspace may hold no match and more to read')
const scanCleanAtEnd = guard('ui_scan_clean_at_end', 'Scan says that nothing was found while there is more to read')
/** Scan reads on by itself until it has this many more matches. */
const SCAN_ENOUGH = 50

/**
 * Scan: what is stored under an older ruleset, by place, never the text; each
 * hit with Redact…. One page of a large workspace's text is a small part of
 * it, so a press reads page after page, to the end or to SCAN_ENOUGH matches,
 * and says that nothing was found only at the end (BAT-339).
 */
export function ScanPanel({ ws, names, ruleset }: { ws: string; names: Map<string, string>; ruleset?: number }) {
  const [scope, setScope] = useState<ScanScope>('rows')
  const [hits, setHits] = useState<Hit[]>()
  const [next, setNext] = useState<string>()
  const [at, setAt] = useState<number>()
  const [redact, setRedact] = useState<Hit>()
  const gone = useRef(false)
  useEffect(() => {
    gone.current = false
    return () => {
      gone.current = true
    }
  }, [])
  const scan = useSubmit(async (from?: string) => {
    let after = from
    let found = 0
    if (!from) {
      setHits(undefined)
      setNext(undefined)
    }
    do {
      const r = await call(() => api.GET('/v1/workspaces/{ws}/lint/scan', { params: { path: { ws }, query: { scope, after, limit: 50 } } }))
      const first = !after
      setHits((h) => (first ? (r.hits ?? []) : [...(h ?? []), ...(r.hits ?? [])]))
      found += r.hits?.length ?? 0
      after = r.next || undefined
      setNext(after)
      setAt(Date.now())
    } while (after && found < SCAN_ENOUGH && !gone.current && !scanReadsOn.off())
  })
  const changeScope = (to: ScanScope) => {
    setScope(to)
    setHits(undefined) // and next and the error: all are the other scope's
    setNext(undefined)
    scan.setError(undefined)
  }
  const places = new Set((hits ?? []).map((h) => `${h.object}:${h.id}`)).size
  return (
    <Panel title="Scan" count={hits?.length} testid="lint-scan">
      <div className={s.body}>
        <p className={s.lead}>Text written before a rule existed can still hold a match. Scan reads the workspace’s stored text{ruleset ? ` against ruleset ${ruleset}` : ''} and lists where each match is, never the text.</p>
        <div className={s.row}>
          <Select label="What to scan" hideLabel value={scope} disabled={scan.busy} onChange={(e) => changeScope(e.target.value as ScanScope)} options={SCOPES.map((x) => ({ value: x.value, label: x.label }))} data-testid="lint-scan-scope" />
          <Button size="sm" icon={<Scan size={14} />} busy={scan.busy} onClick={() => void scan.run()} data-testid="lint-scan-run">
            Scan
          </Button>
          {at !== undefined && hits && (
            <span className={cx(s.meta, s.end)} role="status">
              {scan.busy ? 'Reading on · ' : next ? 'Not read to the end · ' : `Scanned ${clock(at)} · `}
              {plural(hits.length, 'match', 'matches')} in {plural(places, 'place')}
              {scan.busy || next ? ' so far' : ''}
            </span>
          )}
        </div>
        <ProblemNotice error={scan.error} />
      </div>
      {hits && hits.length > 0 && (
        <table className={s.table} data-testid="lint-scan-hits">
          <thead>
            <tr>
              <th scope="col">Where</th>
              <th scope="col">Field</th>
              <th scope="col">Characters</th>
              <th scope="col">Rule</th>
              <th scope="col">
                <span className="sr-only">Actions</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {hits.map((h, i) => {
              const p = hitPlace(h)
              return (
                <tr key={i} data-testid="lint-scan-hit" data-object={h.object}>
                  <td>{p.to ? <Link to={p.to}>{p.text}</Link> : p.text}</td>
                  <td className={s.cell}>{h.field ?? (h.object === 'attachment' ? 'file' : '')}</td>
                  <td className={s.cell}>
                    {h.line ? `line ${h.line}, ` : ''}
                    {h.start} to {h.end}
                  </td>
                  <td>
                    <code>{h.rule}</code> {names.get(h.rule) ?? ''}
                  </td>
                  <td className={s.acts}>
                    <Button variant="ghost" size="sm" onClick={() => setRedact(h)} data-testid="lint-scan-redact">
                      Redact…
                    </Button>
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      )}
      {hits && hits.length === 0 && ((!next && !scan.busy) || scanCleanAtEnd.off()) && (
        <div className={s.body}>
          <p className={s.clean} role="status" data-testid="lint-scan-clean">
            Nothing stored meets a rule it was not checked against.
          </p>
        </div>
      )}
      {next && !scan.busy && (
        <p className={s.more}>
          <Button size="sm" onClick={() => void scan.run(next)}>
            Scan further
          </Button>
        </p>
      )}
      {redact && (
        <RedactDialog
          ws={ws}
          targets={[hitTarget(redact)]}
          subject={hitPlace(redact).text}
          about={redact.object === 'attachment' ? undefined : `The whole ${redact.field && redact.field !== 'body' ? fieldName(redact.field) : 'text'} is redacted, not only the part that ${redact.rule} matched.`}
          onClose={() => setRedact(undefined)}
          onDone={() => setHits((h) => (h ?? []).filter((x) => x !== redact))}
        />
      )}
    </Panel>
  )
}

/** Add a rule, or edit one: kind, pattern, confidential, why; lint_pattern_invalid at the top with its fix. */
function RuleDialog({ ws, rule, onClose, onDone }: { ws: string; rule?: Rule; onClose: () => void; onDone: () => void }) {
  const toast = useToast()
  const idem = useIdemKey()
  const [kind, setKind] = useState<'literal' | 're2'>(rule?.kind ?? 'literal')
  const [pattern, setPattern] = useState(rule?.pattern ?? '')
  const [id, setId] = useState(rule?.rule ?? '')
  const [confidential, setConfidential] = useState(!!rule?.confidential)
  const [reason, setReason] = useState(rule?.reason ?? '')
  const save = useSubmit(async () => {
    try {
      if (rule) {
        await call(() => api.PATCH('/v1/workspaces/{ws}/lint/rules/{id}', { params: { path: { ws, id: rule.id } }, body: { expected_version: rule.version, kind, pattern, confidential, reason, idempotency_key: idem.get() } }))
      } else {
        await call(() => api.POST('/v1/workspaces/{ws}/lint/rules', { params: { path: { ws } }, body: { rule: id.trim(), kind, pattern, confidential, reason, idempotency_key: idem.get() } }))
      }
      idem.settle()
      toast(rule ? `Rule ${rule.rule} saved.` : `Rule ${id.trim()} added.`, 'success')
      onDone()
      onClose()
    } catch (e) {
      idem.settle(e)
      throw e
    }
  })
  const invalid = save.error instanceof ApiError && save.error.code === 'lint_pattern_invalid'
  return (
    <Dialog
      title={rule ? `Edit rule ${rule.rule}` : 'Add a rule'}
      onClose={onClose}
      dirty={(!!pattern || !!reason) && !save.busy}
      testid="lint-rule-dialog"
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button variant="primary" busy={save.busy} disabled={!pattern.trim() || !reason.trim() || (!rule && !id.trim())} onClick={() => void save.run()} data-testid="lint-rule-save">
            {rule ? 'Save rule' : 'Add rule'}
          </Button>
        </>
      }
    >
      <ProblemNotice error={save.error} title={invalid ? 'The pattern does not compile.' : undefined} />
      <div className={s.form}>
        {!rule && <TextField label="Rule id" kind="handle" value={id} onChange={(e) => setId(e.target.value)} maxLength={40} hint="How refusals and scans name it: lower-case letters, digits and -." data-testid="lint-rule-id" />}
        <Select
          label="Kind"
          value={kind}
          onChange={(e) => setKind(e.target.value as 'literal' | 're2')}
          options={[
            { value: 'literal', label: 'Literal text' },
            { value: 're2', label: 'Pattern (an RE2 regular expression)' },
          ]}
        />
        <TextField label="Pattern" value={pattern} onChange={(e) => setPattern(e.target.value)} maxLength={500} spellCheck={false} autoCapitalize="none" className={s.mono} data-testid="lint-rule-pattern" />
        <Checkbox label="Confidential" hint="its pattern and matches never reach a token: agents see only its id" checked={confidential} onChange={(e) => setConfidential(e.target.checked)} />
        <TextField label="Why" value={reason} onChange={(e) => setReason(e.target.value)} maxLength={200} data-testid="lint-rule-reason" />
      </div>
    </Dialog>
  )
}

/** Allow a text past one rule, never past token-baton; or edit an allowed text, whose rule stays. */
function AllowDialog({ ws, entry, rules, onClose, onDone }: { ws: string; entry?: Allow; rules: Rule[]; onClose: () => void; onDone: () => void }) {
  const toast = useToast()
  const idem = useIdemKey()
  const [kind, setKind] = useState<'literal' | 're2'>(entry?.kind ?? 'literal')
  const [pattern, setPattern] = useState(entry?.pattern ?? '')
  const [rule, setRule] = useState(entry?.rule ?? '')
  const [reason, setReason] = useState(entry?.reason ?? '')
  // A text rule a text may pass: never token-baton, nor a picture rule, which
  // reads a picture's metadata and takes no allow entry.
  const choices = rules.filter((r) => r.rule !== 'token-baton' && (!r.builtin || r.default))
  const save = useSubmit(async () => {
    try {
      if (entry) await call(() => api.PATCH('/v1/workspaces/{ws}/lint/allow/{id}', { params: { path: { ws, id: entry.id } }, body: { expected_version: entry.version, kind, pattern, reason, idempotency_key: idem.get() } }))
      else await call(() => api.POST('/v1/workspaces/{ws}/lint/allow', { params: { path: { ws } }, body: { kind, pattern, rule, reason, idempotency_key: idem.get() } }))
      idem.settle()
      toast(entry ? 'The allowed text is saved.' : `Allowed past ${rule}.`, 'success')
      onDone()
      onClose()
    } catch (e) {
      idem.settle(e)
      throw e
    }
  })
  return (
    <Dialog
      title={entry ? 'Edit the allowed text' : 'Allow a text'}
      onClose={onClose}
      dirty={(!!pattern || !!reason) && !save.busy}
      testid="lint-allow-dialog"
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button variant="primary" busy={save.busy} disabled={!pattern.trim() || !rule || !reason.trim()} onClick={() => void save.run()} data-testid="lint-allow-save">
            {entry ? 'Save' : 'Allow it'}
          </Button>
        </>
      }
    >
      <ProblemNotice error={save.error} />
      {entry && (
        <p className={s.lead}>
          It passes the rule <code>{entry.rule}</code>. Once saved, a text it no longer covers meets that rule again.
        </p>
      )}
      <div className={s.form}>
        <TextField label="Text" value={pattern} onChange={(e) => setPattern(e.target.value)} maxLength={500} spellCheck={false} autoCapitalize="none" className={s.mono} data-testid="lint-allow-pattern" />
        <Select
          label="Kind"
          value={kind}
          onChange={(e) => setKind(e.target.value as 'literal' | 're2')}
          options={[
            { value: 'literal', label: 'Literal text' },
            { value: 're2', label: 'Pattern (an RE2 regular expression)' },
          ]}
        />
        {!entry && <Select label="Passes the rule" value={rule} onChange={(e) => setRule(e.target.value)} options={[{ value: '', label: 'Choose a rule…' }, ...choices.map((r) => ({ value: r.rule, label: `${r.rule}${r.reason ? `: ${r.reason}` : ''}` }))]} hint="A token, a key or a password never passes." data-testid="lint-allow-rule" />}
        <TextField label="Why" value={reason} onChange={(e) => setReason(e.target.value)} maxLength={200} data-testid="lint-allow-reason" />
      </div>
    </Dialog>
  )
}

/** Remove a rule or an allowed text, with a reason. */
function RemoveDialog({ ws, what, onClose, onDone }: { ws: string; what: { kind: 'rule' | 'allow'; id: string; name: string; version: number }; onClose: () => void; onDone: () => void }) {
  const idem = useIdemKey()
  const toast = useToast()
  const [reason, setReason] = useState('')
  const go = useSubmit(async () => {
    try {
      const body = { reason, expected_version: what.version, idempotency_key: idem.get() }
      if (what.kind === 'rule') await call(() => api.POST('/v1/workspaces/{ws}/lint/rules/{id}/remove', { params: { path: { ws, id: what.id } }, body }))
      else await call(() => api.POST('/v1/workspaces/{ws}/lint/allow/{id}/remove', { params: { path: { ws, id: what.id } }, body }))
      idem.settle()
      toast(what.kind === 'rule' ? `Rule ${what.name} removed.` : 'The allowed text is removed.', 'success')
      onDone()
      onClose()
    } catch (e) {
      idem.settle(e)
      throw e
    }
  })
  return (
    <Dialog
      title={what.kind === 'rule' ? `Remove rule ${what.name}?` : 'Remove the allowed text?'}
      onClose={onClose}
      dirty={reason.trim() !== '' && !go.busy}
      testid="lint-remove-dialog"
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button variant="danger" busy={go.busy} disabled={!reason.trim()} onClick={() => void go.run()}>
            Remove
          </Button>
        </>
      }
    >
      <ProblemNotice error={go.error} />
      <p className={s.lead}>{what.kind === 'rule' ? 'Text that only this rule refused is kept from now on. Text already kept stays as it is. Baton keeps a removed rule’s pattern in its records. If its words have to go, edit it first, then remove it.' : `${what.name} meets its rule again from now on. Baton keeps a removed text in its records. If its words have to go, edit it first, then remove it.`}</p>
      <TextField label="Why" value={reason} onChange={(e) => setReason(e.target.value)} maxLength={200} />
    </Dialog>
  )
}
