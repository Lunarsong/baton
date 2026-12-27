// The workflow editor at /w/:ws/admin/workflow (plan section 6;
// docs/design/blend/workflow-editor.html): the map, four tabs, and the bar
// that counts the changes. Each edit is checked with config.validate after
// 400 ms; the review lists the changes, what they do to tickets and the
// warnings; a save sends the whole config with the version it was read at
// and the state map its removals wrote. Admins edit; members see it read
// only. The draft is kept per workspace in this browser until saved or
// discarded. The JSON page, /w/:ws/admin/config, is Advanced. A prepared
// change carried here from Config's workflow card shows above the map as a
// diff with Apply (PreparedChange).
import { useCallback, useEffect, useMemo, useState } from 'react'
import { useLocation, useParams, useSearchParams } from 'react-router'
import { api, ApiError, call } from '../api/client'
import { keys, useConfig, useMembers } from '../api/queries'
import type { Config, ConfigValidateOut, Violation } from '../api/types'
import { invalidate, useApi } from '../api/useApi'
import { archivedWords, RestoreWorkspace, useArchivedHere } from '../components/Archived'
import { Page, useWorkspaceLabel } from '../components/Page'
import { ProblemNotice } from '../components/ProblemNotice'
import { andList } from '../lib/grid'
import { usePhone } from '../lib/hooks'
import { clock, plural } from '../lib/format'
import { limitsField, limitsName, typoFields } from '../lib/limits'
import { droppedWords, pathWords, rebaseDraft, rebaseWords, saversWords } from '../lib/rebase'
import { useSubmit } from '../lib/useSubmit'
import { reviewLabel, stateLabel } from '../lib/workflow'
import { problemAt, problemsByState } from '../lib/workflowProblems'
import {
  addState,
  draftOf,
  edgeOf,
  mapTargets,
  meanwhileWords,
  moveState,
  needsConfirm,
  removeState,
  sameConfig,
  savedWords,
  sendable,
  setAllowed,
  setInitial,
  setOneOf,
  setRule,
  setState,
  setWip,
  splitMove,
  everyChange,
  theirChanges,
  type Draft,
  type SavedMeanwhile,
} from '../lib/workflowDraft'
import { useSession } from '../session'
import { Alert } from '../ui/Alert'
import { Button, ButtonLink } from '../ui/Button'
import { Dialog } from '../ui/Dialog'
import { ErrorState } from '../ui/ErrorState'
import { useAnnouncer } from '../ui/Reorder'
import { Select } from '../ui/Select'
import { StateView } from './workflow/StateView'
import { Tabs } from '../ui/Tabs'
import { useToast } from '../ui/Toast'
import { LimitsTab, limitsFieldId } from './workflow/LimitsTab'
import { AuthorityTab, FieldsTab, MovesTab, problemId, StateProblem, StatesTab, type StatesProps, type TabProps } from './workflow/EditorTabs'
import { AddDialog, ConfirmDialog, RemoveDialog, ReviewSheet, RulesDialog, SplitDialog, violationWords } from './workflow/dialogs'
import { floorOf } from '../lib/configCards'
import { WorkflowMap } from './workflow/Map'
import { ArcTab } from './workflow/ArcTab'
import type { ProposedConfig } from './workflow/proposalCheck'
import { ProposalReview } from './workflow/ProposalReview'
import { PreparedChange } from './workflow/PreparedChange'
import { preparedFrom } from '../lib/prepared'
import { approveKeys, useProposals } from './approve/requests'
import { proposalTitle } from '../lib/approvals'
import { ago } from '../lib/format'
import { proposalWorkspace } from './approve/Flow'
import s from './workflow/Workflow.module.css'

const TABS = [
  { id: 'states', label: 'States and columns' },
  { id: 'moves', label: 'Moves' },
  { id: 'fields', label: 'Required fields' },
  { id: 'arc', label: 'Project workflow' },
  { id: 'authority', label: 'Authority' },
  { id: 'limits', label: 'Limits and timings' },
]

type Open =
  | { kind: 'rules'; from: string; to: string }
  | { kind: 'split'; from: string; to: string }
  | { kind: 'remove'; key: string }
  | { kind: 'add' }
  | { kind: 'review' }
  | { kind: 'confirm' }
  | { kind: 'discard' }

const storeKey = (ws: string) => `baton.workflow-draft:${ws}`

/** The draft kept in this browser for a workspace, when it was made on this version. */
export function storedDraft(ws: string, version: number): Draft | undefined {
  try {
    const raw = localStorage.getItem(storeKey(ws))
    if (!raw) return undefined
    const v = JSON.parse(raw) as { version: number; draft: Draft }
    return v.version === version ? v.draft : undefined
  } catch {
    return undefined
  }
}

function keepDraft(ws: string, version: number, d: Draft | undefined) {
  try {
    if (d) localStorage.setItem(storeKey(ws), JSON.stringify({ version, draft: d }))
    else localStorage.removeItem(storeKey(ws))
  } catch {
    // A browser that keeps nothing keeps the draft only while the page is open.
  }
}

export function WorkflowEditorPage() {
  const { ws = '' } = useParams()
  const config = useConfig(ws)
  const board = useApi(ws ? `board.get:${ws}` : null, () => call(() => api.GET('/v1/workspaces/{ws}/board', { params: { path: { ws } } })))
  const wsLabel = useWorkspaceLabel(ws)
  const { isAdmin, me } = useSession()
  const readOnly = !isAdmin(ws)
  // An archived workspace's editor is read-only and says so, with Restore,
  // as its Config does (R397); only an operator reads it.
  const archived = useArchivedHere()
  // A member's view names who may change the workflow: the workspace's admins;
  // an admin's Limits and timings offers the members' roles and agents.
  const members = useMembers(ws || undefined)
  const admins = (members.data?.members ?? []).filter((m) => m.access === 'admin').map((m) => m.handle)
  const toast = useToast()
  const phone = usePhone()
  const [announce, live] = useAnnouncer()
  // ?proposal=KEY: a config.change proposal reviewed here (R64); and the
  // banner while one waits for this workspace.
  const [params, setParams] = useSearchParams()
  const pkey = params.get('proposal') ?? ''
  // A prepared change carried from Config's workflow card (a refusal's,
  // duplicate_state_missing's): shown above the map, with Apply, until it
  // is applied or put away.
  const prepared = preparedFrom(useLocation().state)
  const proposals = useProposals(!readOnly)
  const waiting = (proposals.data?.proposals ?? []).filter((x) => x.operation === 'config.change' && proposalWorkspace(x.key) === ws && x.state === 'pending')

  // The config the draft was made from, and its version: from the read,
  // then from each save, or from a config saved meanwhile.
  const [base, setBase] = useState<{ cfg: Config; version: number }>()
  const [draft, setDraft] = useState<Draft>()
  const [sel, setSel] = useState('')
  const [tab, setTab] = useState(() => TABS.find((t) => t.id === params.get('tab'))?.id ?? 'states')
  const [open, setOpen] = useState<Open>()
  const [check, setCheck] = useState<ConfigValidateOut>()
  const [checking, setChecking] = useState(false)
  // A refusal of the request's schema (a timing out of its range), drawn on
  // Limits and timings; and each of that tab's fields as typed.
  const [refused, setRefused] = useState<Violation[]>([])
  const [ltText, setLtText] = useState<Record<string, string>>({})
  // Saved meanwhile: who saved and what, and whose save the draft is now on top of (R190).
  const [meanwhile, setMeanwhile] = useState<{ version: number; who: string; what: string; whom: string; onTopOf: string; both: string[]; dropped: string }>()

  const loaded = config.data
  useEffect(() => {
    if (!loaded || base) return
    setBase({ cfg: loaded.config, version: loaded.config_version })
    const d = (!readOnly && storedDraft(ws, loaded.config_version)) || draftOf(loaded.config)
    setDraft(d)
    setSel(d.cfg.workflow.states?.[0]?.name ?? '')
  }, [loaded, base, ws, readOnly])

  const dirty = useMemo(() => !!draft && !!base && (Object.keys(draft.map).length > 0 || !sameConfig(draft.cfg, base.cfg)), [draft, base])

  const change = useCallback(
    (f: (d: Draft) => Draft) =>
      setDraft((d) => {
        if (!d || readOnly) return d
        const next = f(d)
        if (base) keepDraft(ws, base.version, next)
        return next
      }),
    [base, ws, readOnly],
  )

  // The saves since a version, from the feed: the config.changed events
  // after the board's read, when the board was read at that version or
  // before. Otherwise none is named, and the alert says someone saved.
  async function savesSince(version: number): Promise<SavedMeanwhile[]> {
    const b = board.data
    if (!b || b.config_version > version) return []
    const r = await call(() => api.GET('/v1/workspaces/{ws}/events', { params: { path: { ws }, query: { after: b.as_of_seq, wait: 0, limit: 50, types: ['config.changed'] } } })).catch(() => undefined)
    return (r?.events ?? [])
      .filter((x) => (x.version ?? 0) > version)
      .map((x) => ({ who: x.actor.handle ?? 'someone', yours: !!me && x.actor.handle === me.person.handle && x.actor.session === me.sessionId, at: x.at }))
  }

  // Saved meanwhile: the draft is put on top of the config now stored,
  // change by change, and reviewed again, never saved blind (R190). The
  // saves are a version conflict's, or the feed's when a check meets the
  // newer version first. stale says the draft changed since it was checked;
  // the next check puts that one on top. It answers whether anything of the
  // draft is left to review.
  async function putOnTop(from: Draft, saves: readonly SavedMeanwhile[] | undefined, stale: () => boolean): Promise<boolean> {
    if (!base) return false
    const fresh = await call(() => api.GET('/v1/workspaces/{ws}/config', { params: { path: { ws } } }))
    // What they changed: the version the draft was read at, checked
    // against the one stored, before and after swapped.
    const theirs = await call(() => api.POST('/v1/workspaces/{ws}/config/validate', { params: { path: { ws }, query: { full: true } }, body: { config: base.cfg } })).then(
      (r) => theirChanges(r.changes ?? []),
      () => undefined,
    )
    const said = saves ?? (await savesSince(base.version))
    if (stale()) return false
    // A state by the name you knew it by: the draft's base, else the new version.
    const named = reviewLabel(base.cfg, fresh.config, fresh.arc_workflow_effective)
    const words = meanwhileWords({ saves: said, version: fresh.config_version, changes: theirs, label: named, clock })
    const { draft: next, both, lost, dropped } = rebaseDraft(base.cfg, fresh.config, from)
    const savers = saversWords(said, fresh.config_version)
    // A state they removed stays removed, and what of yours went with it is listed (R191).
    const gone = droppedWords({ who: savers.whom, lost: lost.map((k) => named(k)), dropped: dropped.map((p) => pathWords(p, named)) })
    keepDraft(ws, base.version, undefined)
    setBase({ cfg: fresh.config, version: fresh.config_version })
    setDraft(next)
    setCheck(undefined)
    if (!Object.keys(next.map).length && sameConfig(next.cfg, fresh.config)) {
      // Nothing of the draft is left to save: the new version holds it all.
      setMeanwhile(undefined)
      setOpen(undefined)
      toast(`${words.who}${words.what} ${gone ? `${gone} Nothing else is left to save.` : 'It holds all your changes, so nothing is left to save.'}`, 'info')
      return false
    }
    keepDraft(ws, fresh.config_version, next)
    setMeanwhile({ version: fresh.config_version, ...words, ...savers, both: both.map((p) => pathWords(p, named)), dropped: gone })
    return true
  }

  // config.validate, 400 ms after the last edit: the changes, their effects,
  // and every problem, the way a save would see them. A check that meets a
  // version saved meanwhile puts the draft on top of it first, so the count
  // and the review hold only your changes (R190).
  useEffect(() => {
    if (!draft || !dirty) {
      setCheck(undefined)
      setRefused([])
      return
    }
    let gone = false
    setChecking(true)
    const t = setTimeout(() => {
      everyChange((full) => call(() => api.POST('/v1/workspaces/{ws}/config/validate', { params: { path: { ws }, ...(full ? { query: { full } } : {}) }, body: sendable(draft) })))
        .then(async (r) => {
          if (gone) return
          setRefused([])
          if (base && r.config_version > base.version) await putOnTop(draft, undefined, () => gone)
          else setCheck(r)
        })
        .catch((e) => {
          // A value outside the schema's range fails the request (400), not
          // the check: its field is drawn on Limits and timings, the bar
          // counts it, and the last check's changes stay for the count. A
          // refusal of one field names it in field, with no violations list.
          const one = (p: ApiError['problem']): Violation[] => (p.field ? [{ code: p.code, field: p.field, detail: p.detail } as Violation] : [])
          const v = !gone && e instanceof ApiError && e.status === 400 ? (e.problem.violations ?? one(e.problem)).filter((x) => limitsField(x.field)) : []
          if (v.length) setRefused(v)
        })
        .finally(() => !gone && setChecking(false))
    }, 400)
    return () => {
      gone = true
      clearTimeout(t)
    }
  }, [draft, dirty, ws, base?.version])

  // A draft with no changes (saved, discarded, or typed back) shows each
  // Limits and timings field as the config holds it.
  useEffect(() => {
    if (!dirty) setLtText({})
  }, [dirty])

  const save = useSubmit(async () => {
    if (!draft || !base) return
    try {
      const r = await call(() => api.PUT('/v1/workspaces/{ws}/config', { params: { path: { ws } }, body: { ...sendable(draft), expected_version: base.version } }))
      // As drawn: the version, whose save it is on top of, and the tickets it moved (R191).
      toast(savedWords({ version: r.config_version, onTopOf: meanwhile?.onTopOf, effects: check?.effects ?? [], moved: r.remapped ?? 0, label: (k) => stateLabel(draft.cfg, k) }), 'success')
      keepDraft(ws, base.version, undefined)
      setBase({ cfg: draft.cfg, version: r.config_version })
      setDraft({ cfg: structuredClone(draft.cfg), map: {} })
      setMeanwhile(undefined)
      setOpen(undefined)
      invalidate(keys.config(ws))
      invalidate(`board.get:${ws}`)
    } catch (e) {
      // Saved meanwhile: the draft is put on top of the config now stored,
      // change by change, and reviewed again, never saved blind (R190).
      if (e instanceof ApiError && e.problem.code === 'version_conflict') {
        const saves = (e.problem.events_since ?? [])
          .filter((x) => x.type === 'config.changed')
          .map((x) => ({ who: String((x.actor as { handle?: string }).handle ?? 'someone'), yours: x.yours, at: x.at }))
        // Save was pressed, so the review opens again on what is left.
        if (await putOnTop(draft, saves, () => false)) setOpen({ kind: 'review' })
        return
      }
      throw e
    }
  })

  if (!loaded || !base || !draft)
    return config.error ? (
      <ErrorState page="Workflow" frame={{ docTitle: `${ws} workflow`, sub: wsLabel }} error={config.error} what={`The ${ws} workflow`} onRetry={() => config.reload()} />
    ) : (
      <Page title="Workflow" docTitle={`${ws} workflow`} sub={wsLabel} loading="Loading the workflow" />
    )

  const cfg = draft.cfg
  const label = (key: string) => stateLabel(cfg, key) === key ? stateLabel(base.cfg, key) : stateLabel(cfg, key)
  const columns = board.data?.columns ?? []
  const counts = board.data ? Object.fromEntries(columns.map((c) => [c.state, c.count])) : undefined
  const countOf = (k: string) => counts?.[k] ?? 0
  const states = cfg.workflow.states ?? []
  const effects = check?.effects ?? []
  // A schema refusal stands for the whole check: the server checked nothing else.
  const violations = refused.length ? refused : (check?.violations ?? [])
  // Limits and timings' problems: refused fields, then fields whose text is not a value.
  const typos = typoFields(ltText)
  const ltProblems = [...new Set([...violations.map((v) => limitsField(v.field)).filter(Boolean), ...typos])]
  const problems = problemsByState(
    violations.filter((v) => !limitsField(v.field)),
    cfg,
  )
  const nProblems = problems.size ? violations.length + typos.length : ltProblems.length
  const ltOnly = !problems.size && ltProblems.length > 0
  const bad = new Set([...problems.keys()].filter(Boolean))
  const loose = problems.get('') ?? []
  // The bar and the review go to a problem: the States tab, its row
  // selected, its notice focused (workflow-editor.html, "Problems that stop a save").
  // On a phone, ?state=<key> opens a state's own view from the map's Edit
  // <state> (workflow-editor-phone.html); the breadcrumb leads back.
  const editing = phone ? (params.get('state') ?? '') : ''
  const viewing = !!editing && states.some((x) => x.name === editing)
  const edit = (key: string) =>
    setParams((q) => {
      const next = new URLSearchParams(q)
      if (key) next.set('state', key)
      else next.delete('state')
      return next
    })
  const goTo = (key: string) => {
    setOpen(undefined)
    if (editing) edit('')
    setTab('states')
    if (key) setSel(key)
    requestAnimationFrame(() => document.getElementById(problemId(key))?.focus())
  }
  // The first problem: a state's, else a field on Limits and timings, focused.
  const goFirst = () => {
    if (problems.size || !ltProblems.length) return goTo(problems.keys().next().value ?? '')
    setOpen(undefined)
    if (editing) edit('')
    setTab('limits')
    requestAnimationFrame(() => document.getElementById(limitsFieldId(ltProblems[0]))?.focus())
  }
  const changes = check?.changes ?? []
  const nChanges = changes.length + (check?.changes_more ?? 0)
  // What the draft lowers of the human-only floor: Save asks first, naming each (R398).
  const floor = floorOf(check?.warnings)
  const confirm = needsConfirm(changes, effects, draft.map, floor, (check?.changes_more ?? 0) + (check?.effects_more ?? 0))
  const inReview = reviewLabel(cfg, base.cfg, loaded.arc_workflow_effective)

  const shift = (key: string, by: -1 | 1) => {
    const i = states.findIndex((x) => x.name === key)
    const to = i + by
    if (i < 0 || to < 0 || to >= states.length) return
    change((d) => moveState(d, i, to))
    announce(`${label(key)}, ${to + 1} of ${states.length}`)
  }
  const rules = (from: string, to: string) => {
    const at = edgeOf(cfg, from, to)
    if (!at) return
    setOpen(at.shared > 1 && !readOnly ? { kind: 'split', from, to } : { kind: 'rules', from, to })
  }
  const allow = (from: string, to: string, on: boolean) => {
    change((d) => setAllowed(d, from, to, on))
    if (on) setOpen({ kind: 'rules', from, to })
  }
  const remove = (key: string) => setOpen({ kind: 'remove', key })

  const onLimits = tab === 'limits' && !readOnly
  // The Arc workflow tab shows no ticket state: no board map, no board words.
  const onArc = tab === 'arc' && !readOnly
  const tabProps: TabProps = { stored: base.cfg, draft, counts, effects, sel, label, readOnly, onSelect: setSel, problems }
  const status = checking ? 'checking…' : nProblems ? undefined : 'checked: nothing stops a save'

  if (pkey)
    return (
      <ProposalReview
        steps={loaded.arc_workflow_effective}
        key={pkey}
        ws={ws}
        wsLabel={wsLabel}
        pkey={pkey}
        base={base}
        counts={counts}
        onActed={() => {
          invalidate(approveKeys.proposals)
          invalidate(`board.get:${ws}`)
          void call(() => api.GET('/v1/workspaces/{ws}/config', { params: { path: { ws } } })).then((fresh) => {
            invalidate(keys.config(ws))
            if (fresh.config_version === base.version) return
            keepDraft(ws, base.version, undefined)
            setBase({ cfg: fresh.config, version: fresh.config_version })
            setDraft(draftOf(fresh.config))
          })
        }}
        onCopy={(body: ProposedConfig) => {
          const d = { ...draftOf(body.config), map: { ...(body.state_map ?? {}) } }
          keepDraft(ws, base.version, d)
          setDraft(d)
          setParams({})
          toast(`${pkey} copied into your draft; it still waits for an answer.`, 'success')
        }}
      />
    )

  const stateProps: StatesProps = {
    ...tabProps,
    announce,
    onLabel: (k, v) => change((d) => setState(d, k, { label: v })),
    onDescription: (k, v) => change((d) => setState(d, k, { description: v })),
    onCategory: (k, v) => change((d) => setState(d, k, { category: v })),
    onAwaits: (k, v) => change((d) => setState(d, k, { awaits_human: v })),
    onWip: (k, v) => change((d) => setWip(d, k, v)),
    onInitial: (k) => change((d) => setInitial(d, k)),
    onReorder: (f, t) => change((d) => moveState(d, f, t)),
    onRemove: remove,
    onMoves: (k) => {
      setSel(k)
      setTab('moves')
      if (editing) edit('')
    },
  }
  const tabChoice = phone ? (
    <Select className={s.tabsel} label="Show" hideLabel options={TABS.map((t) => ({ value: t.id, label: t.label }))} value={tab} onChange={(e) => setTab(e.target.value)} data-testid="wf-tabsel" />
  ) : (
    <Tabs className={s.tabs} label="Edit the workflow" tabs={TABS} value={tab} onChange={setTab} />
  )

  return (
    <Page
      title={viewing ? label(editing) : 'Workflow'}
      docTitle={viewing ? `${label(editing)} · ${ws} workflow` : `${ws} workflow`}
      crumbs={viewing ? [{ label: 'Workflow', to: `/w/${ws}/admin/workflow` }, { label: label(editing) }] : [{ label: wsLabel || ws, to: `/w/${ws}/board` }, { label: 'Workflow' }]}
      testid="workflow-page"
      actions={
        !viewing &&
        (archived ? (
          <RestoreWorkspace w={archived} />
        ) : (
          !readOnly && (
            <ButtonLink variant="ghost" size="sm" to={`/w/${ws}/admin/config`}>
              {phone ? 'Advanced' : 'Advanced (JSON)'}
            </ButtonLink>
          )
        ))
      }
    >
      {live}
      {viewing ? (
        <StateView {...stateProps} state={editing} />
      ) : (
        <>
      {/* A member sees the map, read only, and who may change it: no fields and no bar (workflow-editor.html, a member's view). */}
      {readOnly ? (
        <p className={s.explain} data-testid="wf-readonly">
          How tickets move on {wsLabel || ws}’s board. {archived ? archivedWords(archived, wsLabel || ws) : `Only admins change it${admins.length ? `: ${andList(admins)}` : ''}.`}
        </p>
      ) : phone ? tabChoice : onLimits || onArc ? null : <p className={s.explain}>How tickets move on {wsLabel || ws}’s board. Select a column to see its moves and change them, here or in the tables below. Nothing changes on the board until you save.</p>}
      {waiting.map((x) => (
        <Alert
          key={x.key}
          tone="neutral"
          testid="wf-proposal-banner"
          action={
            <ButtonLink size="sm" to={`?proposal=${x.key}`}>
              Review {x.key}
            </ButtonLink>
          }
        >
          <b>{x.proposer} proposes a change to this workflow</b> ({x.key}, {ago(x.proposed_at, Date.now())}): {proposalTitle(x)}.
        </Alert>
      ))}
      {prepared && !readOnly && !archived && (
        <PreparedChange
          ws={ws}
          prepared={prepared}
          version={base.version}
          onApplied={(cfg, version) => {
            keepDraft(ws, base.version, undefined)
            setBase({ cfg, version })
            setDraft(draftOf(cfg))
            setParams(params, { replace: true })
          }}
          onDismiss={() => setParams(params, { replace: true })}
        />
      )}
      {/* Limits and timings is not about the columns: the tabs, then its sections (workflow-limits.html). */}
      {!onLimits && !onArc && <WorkflowMap
        stored={base.cfg}
        draft={cfg}
        counts={counts}
        sel={sel}
        label={label}
        readOnly={readOnly}
        onSelect={setSel}
        onAdd={() => setOpen({ kind: 'add' })}
        onAllow={(f, t) => allow(f, t, true)}
        onStop={(f, t) => change((d) => setAllowed(d, f, t, false))}
        onRules={rules}
        onShift={shift}
        onRemove={remove}
        onEdit={phone ? edit : undefined}
        bad={bad}
      />}
      {loose.length > 0 && (
        <Alert tone="danger" role="none" id={problemId('')} tabIndex={-1} testid="wf-problems">
          {loose.map(({ v }, i) => (
            <p key={i}>{violationWords(v)}</p>
          ))}
        </Alert>
      )}
      {phone && bad.size > 0 && (
        <div className={s.phoneNotices}>
          {states
            .filter((x) => bad.has(x.name))
            .map((x) => (
              <StateProblem key={x.name} state={x.name} bad={problems.get(x.name) ?? []} label={label} count={countOf(x.name)} onMoves={stateProps.onMoves} />
            ))}
        </div>
      )}
      {!readOnly && (
        <>
          {/* The line is the ticket workflow's; the Arc workflow tab says once, in its head, where the arc workflow changes. */}
          {!dirty && !onArc && (
            <p className={s.empty} role="status" data-testid="wf-unchanged">
              No changes. This is version {base.version}, the workflow the board uses now.
            </p>
          )}
          {!phone && tabChoice}
          {tab === 'states' && !phone && <StatesTab {...stateProps} />}
          {tab === 'moves' && <MovesTab {...tabProps} onAllow={allow} onRules={rules} floor={floor} />}
          {tab === 'fields' && <FieldsTab {...tabProps} onFields={(k, f) => change((d) => setState(d, k, { required_fields: f }))} onOneOf={(k, sets) => change((d) => setOneOf(d, k, sets))} />}
          {onArc && loaded && <ArcTab wf={loaded.arc_workflow_effective} />}
          {tab === 'authority' && <AuthorityTab ws={ws} draft={draft} />}
          {tab === 'limits' && (
            <LimitsTab
              ws={ws}
              stored={base.cfg}
              draft={draft}
              change={change}
              members={members.data?.members ?? []}
              refused={violations.filter((v) => limitsField(v.field))}
              text={ltText}
              setText={setLtText}
              typos={typos}
              held={board.data ? (board.data.claims_held ?? 0) : undefined}
            />
          )}
        </>
      )}
        </>
      )}

      {dirty && !readOnly && (
        <div className={s['wf-bar']} role="region" aria-label="Your changes" data-testid="wf-bar" data-foot-bar="">
          <p className={s['wf-bar-text']} aria-live="polite">
            <b>{check ? plural(nChanges, 'change') : 'Changes'}</b>
            {' · '}
            {status ?? (
              <>
                {ltOnly && 'checked: '}
                <button type="button" className={s.bad} onClick={goFirst} data-testid="wf-bar-problems">
                  {plural(nProblems, 'problem')} {nProblems === 1 ? 'stops' : 'stop'} {ltOnly ? 'a' : 'the'} save
                </button>
                {ltOnly && ltProblems.length === 1 && `, ${limitsName(ltProblems[0])}`}
              </>
            )}
            <span className={s.saved}>{ltOnly ? 'Fix it to review and save.' : 'Your draft is kept in this browser until you save or discard it.'}</span>
          </p>
          {!status && !ltOnly ? (
            <Button variant="ghost" onClick={goFirst} data-testid="wf-go-first">
              Go to the first
            </Button>
          ) : (
            <Button variant="ghost" onClick={() => setOpen({ kind: 'discard' })}>
              Discard…
            </Button>
          )}
          <Button
            variant="primary"
            aria-haspopup="dialog"
            disabled={!check || ltProblems.length > 0}
            aria-describedby={ltProblems.length && tab === 'limits' ? `${limitsFieldId(ltProblems[0])}-err` : undefined}
            onClick={() => setOpen({ kind: 'review' })}
            data-testid="wf-review-open"
          >
            Review and save
          </Button>
        </div>
      )}

      {open?.kind === 'rules' && (
        <RulesDialog
          cfg={cfg}
          from={open.from}
          to={open.to}
          label={label}
          readOnly={readOnly}
          onClose={() => setOpen(undefined)}
          onApply={(patch) => {
            change((d) => setRule(d, open.from, open.to, patch))
            setOpen(undefined)
          }}
        />
      )}
      {open?.kind === 'split' && (
        <SplitDialog
          from={open.from}
          to={open.to}
          shared={edgeOf(cfg, open.from, open.to)?.edge.from ?? []}
          label={label}
          onClose={() => setOpen(undefined)}
          onEditAll={() => setOpen({ kind: 'rules', from: open.from, to: open.to })}
          onSplit={() => {
            change((d) => splitMove(d, open.from, open.to))
            setOpen({ kind: 'rules', from: open.from, to: open.to })
          }}
        />
      )}
      {open?.kind === 'remove' && (
        <RemoveDialog
          state={open.key}
          count={(base.cfg.workflow.states ?? []).some((x) => x.name === open.key) ? countOf(open.key) : 0}
          keys={(columns.find((c) => c.state === open.key)?.cards ?? []).slice(0, 5).map((c) => c.key)}
          targets={mapTargets(base.cfg, cfg, open.key)}
          label={label}
          wipOf={(k) => cfg.columns?.[k]?.wip}
          countOf={countOf}
          awaits={(k) => !!states.find((x) => x.name === k)?.awaits_human}
          onClose={() => setOpen(undefined)}
          onRemove={(to) => {
            const i = states.findIndex((x) => x.name === open.key)
            change((d) => removeState(d, open.key, to))
            setSel(states[i + 1]?.name ?? states[i - 1]?.name ?? '')
            setOpen(undefined)
          }}
        />
      )}
      {open?.kind === 'add' && (
        <AddDialog
          onClose={() => setOpen(undefined)}
          onAdd={(name, cat) => {
            const r = addState(draft, name, cat, Math.max(0, states.findIndex((x) => x.name === sel)))
            change(() => r.draft)
            setSel(r.key)
            setOpen(undefined)
          }}
        />
      )}
      {open?.kind === 'review' && check && (
        <ReviewSheet
          wsLabel={wsLabel || ws}
          version={base.version}
          onTopOf={meanwhile?.onTopOf}
          changes={changes}
          changesMore={check.changes_more ?? 0}
          effects={effects}
          effectsMore={check.effects_more}
          warnings={check.warnings ?? []}
          warningsMore={check.warnings_more}
          violations={violations}
          onGo={(v) => goTo(problemAt(v, cfg).state)}
          label={inReview}
          phone={phone}
          confirm={confirm}
          busy={save.busy}
          notice={
            <>
              {meanwhile !== undefined && (
                <Alert tone="warning" testid="wf-meanwhile" className={s.notice}>
                  <p>
                    <b>{meanwhile.who}</b>
                    {meanwhile.what}
                  </p>
                  {/* The second line is the notice's muted fix line, as drawn (workflow-editor.html, frame 13). */}
                  <p className={s.fix}>{rebaseWords({ changes: changes.length + (check.changes_more ?? 0), version: meanwhile.version, who: meanwhile.whom, both: meanwhile.both, phone })}</p>
                  {meanwhile.dropped && (
                    <p className={s.fix} data-testid="wf-dropped">
                      {meanwhile.dropped}
                    </p>
                  )}
                </Alert>
              )}
              <ProblemNotice error={save.error} />
            </>
          }
          onClose={() => setOpen(undefined)}
          onSave={() => (confirm ? setOpen({ kind: 'confirm' }) : void save.run())}
        />
      )}
      {open?.kind === 'confirm' && <ConfirmDialog changes={changes} effects={effects} effectsMore={check?.effects_more} label={inReview} busy={save.busy} onClose={() => setOpen({ kind: 'review' })} onSave={() => void save.run()} floor={floor} />}
      {open?.kind === 'discard' && (
        <Dialog
          title="Discard your changes?"
          onClose={() => setOpen(undefined)}
          testid="wf-discard"
          footer={
            <>
              <Button onClick={() => setOpen(undefined)}>Keep editing</Button>
              <Button
                variant="danger"
                onClick={() => {
                  keepDraft(ws, base.version, undefined)
                  setDraft(draftOf(base.cfg))
                  setOpen(undefined)
                }}
              >
                Discard
              </Button>
            </>
          }
        >
          <p>The workflow stays as version {base.version}; the draft kept in this browser goes.</p>
        </Dialog>
      )}
    </Page>
  )
}
