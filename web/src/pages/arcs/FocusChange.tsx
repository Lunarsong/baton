// Change focus, /w/:ws/arcs/focus (arcs plan section 6; docs/design/arcs/focus-change.html):
// the focus as a draft kept in this browser. Rank with Reorder or Alt+↑ and
// Alt+↓, set at least and at most, pause with the smaller arcs ticked, and
// read Before you save from focus.validate: its effects and every problem,
// with The changes drawn from the draft against the version it compares
// with, one item per change as focus.validate counts them. A save that meets
// a newer version keeps the draft, reads the focus as it now is, says what
// that version changed and compares the draft with it again (R190, FM-2):
// nothing is lost or merged silently. At propose level Save is Propose.
// Agents at once, the workspace's capacity, is the config's: an admin sets
// it here with the draft, and Save sends config.change first, then the
// focus; anyone else reads it.
import { Fragment, useEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import type { components } from '../../api/schema'
import { api, ApiError, call } from '../../api/client'
import { keys, useConfig } from '../../api/queries'
import { invalidate } from '../../api/useApi'
import { ProblemNotice } from '../../components/ProblemNotice'
import { capacityChange, capacityOptions, capacityWhy, capacityWords, withCapacity, withDraftedCapacity } from '../../lib/capacity'
import { useSession } from '../../session'
import { Page, useWorkspaceLabel } from '../../components/Page'
import { ArrowRight, Calendar, Clock, Dots, Handoff, Info, Note, Pause, Plus } from '../../icons'
import { dueWords, finishedExceptWords, finishedWord, focusLanes, progressParts, shapeWords, versionByWords, type ArcInfo, type Focus, type NowEntry, type PausedEntry } from '../../lib/arcs'
import { bodyOf, changeItems, draftOf, laneOf, looseAt, moveNow, moveTo, placeWords, reorder, sameDraft, setExcept, setLimits, type Draft, type Lane } from '../../lib/focusDraft'
import { cx } from '../../lib/cx'
import { ago, plural } from '../../lib/format'
import { useNow } from '../../lib/hooks'
import { Alert } from '../../ui/Alert'
import { Button } from '../../ui/Button'
import { Checkbox } from '../../ui/Check'
import { Dialog } from '../../ui/Dialog'
import { ErrorState } from '../../ui/ErrorState'
import { Key } from '../../ui/Key'
import { Panel } from '../../ui/Panel'
import { Popover } from '../../ui/Popover'
import { Reorder, reorderKey, useAnnouncer } from '../../ui/Reorder'
import { Select } from '../../ui/Select'
import { Skeleton } from '../../ui/Skeleton'
import { TextArea, TextField } from '../../ui/TextField'
import { useToast } from '../../ui/Toast'
import { ArcTags, Holders } from '../Arcs'
import s0 from './Arcs.module.css'
import { arcKeys, readFocus, useAgentsNow, useArcs, useArcsLevel, useFocus, type Holding } from './data'
import s from './FocusChange.module.css'
import { ShapeThis, useShapeMove } from './ShapeThis'
import { FocusProposal } from './FocusProposal'
import { projectWords, violationText } from '../../lib/problem'

type S = components['schemas']

const storeKey = (ws: string) => `baton.focus-draft:${ws}`

interface Kept {
  version: number
  started: number
  draft: Draft
  /** Agents at once as drafted, when it differs from the version's. */
  capacity?: number
}

/** The draft kept in this browser for a workspace, whichever version it was made on. */
function keptDraft(ws: string): Kept | undefined {
  try {
    const raw = localStorage.getItem(storeKey(ws))
    return raw ? (JSON.parse(raw) as Kept) : undefined
  } catch {
    return undefined
  }
}

function keep(ws: string, k: Kept | undefined) {
  try {
    if (k) localStorage.setItem(storeKey(ws), JSON.stringify(k))
    else localStorage.removeItem(storeKey(ws))
  } catch {
    // A browser that keeps nothing keeps the draft only while the page is open.
  }
}

const releaseWords = (now: number) => (r: S['FocusRelease']) => [r.name, r.date ? dueWords(r.date, now) : ''].filter(Boolean).join(', ')

/** A version saved while the draft was open: who, when, and its history line. */
interface Meanwhile {
  version: number
  by?: string
  at?: number
  change?: string
}

export function FocusChangePage() {
  const { ws = '' } = useParams()
  const wsLabel = useWorkspaceLabel(ws)
  const level = useArcsLevel(ws)
  const focus = useFocus(ws)
  const arcs = useArcs(ws)
  const navigate = useNavigate()
  const pkey = useSearchParams()[0].get('proposal')
  const crumbs: { label: string; to?: string }[] = [
    { label: wsLabel, to: `/w/${ws}/board` },
    { label: 'Projects', to: `/w/${ws}/arcs` },
    { label: 'Change focus' },
  ]
  const sub = 'Rank the projects, set how many agents each may have, and pause what can wait. Anyone with the projects permission at edit level may change the focus; nothing changes for agents until you save.'
  const head = { title: 'Change focus', docTitle: `Change focus · ${wsLabel}`, sub, crumbs }
  if (level === 'none' && !pkey)
    return (
      <Page {...head} testid="focus-change-page">
        <Alert tone="warning" testid="fc-refused" title="You cannot change the focus">
          Your projects level here is none. Someone at edit level changes the focus, and someone at propose level may propose a change. <Link to={`/w/${ws}/arcs`}>Back to Projects</Link>
        </Alert>
      </Page>
    )
  if ((focus.error && !focus.data) || (arcs.error && !arcs.data)) return <Page {...head}><ErrorState error={focus.error ?? arcs.error} what="the focus" onRetry={() => void (focus.reload(), arcs.reload())} /></Page>
  if (!focus.data || !arcs.data) return <Page {...head}><Skeleton what="the focus" kind="rows" rows={6} /></Page>
  if (pkey) {
    const f = focus.data
    // Change… copies the proposal into the draft kept in this browser; the proposal stays open.
    const copy = (draft: Draft) => {
      keep(ws, { version: f.version, started: Date.now(), draft })
      void navigate(`/w/${ws}/arcs/focus`)
    }
    return <FocusProposal ws={ws} pkey={pkey} level={level} focus={f} arcs={arcs.data.arcs} labels={arcs.data.labels} crumbs={crumbs} onCopy={copy} />
  }
  if (level === 'none') return null
  return <FocusEditor key={ws} ws={ws} level={level} stored={focus.data} arcs={arcs.data.arcs} labels={arcs.data.labels} head={head} />
}

function FocusEditor({ ws, level, stored, arcs, labels, head }: { ws: string; level: 'propose' | 'edit'; stored: Focus; arcs: ArcInfo[]; labels: Record<string, string>; head: { title: string; docTitle: string; sub: string; crumbs: { label: string; to?: string }[] } }) {
  const now = useNow(60_000)
  const navigate = useNavigate()
  const toast = useToast()
  const [announce, announcer] = useAnnouncer()
  const kept = useMemo(() => keptDraft(ws), [ws])
  // The version the draft compares with: the one read, or a newer one met on save.
  const [base, setBase] = useState<Focus>(stored)
  const [draft, setDraftState] = useState<Draft>(() => kept?.draft ?? draftOf(stored))
  const [started, setStarted] = useState<number>(() => kept?.started ?? Date.now())
  const [meanwhile, setMeanwhile] = useState<Meanwhile>()
  const [check, setCheck] = useState<S['FocusValidateOut']>()
  const [refused, setRefused] = useState<unknown>()
  const [busy, setBusy] = useState(false)
  const [reason, setReason] = useState('')
  const [pausing, setPausing] = useState<{ arc: string; held: boolean }>()
  // A save's refusal, saying which of the config and the focus was not saved.
  const [saveRefused, setSaveRefused] = useState<{ error: unknown; title: string }>()
  // Agents at once: an admin's select (config.change's floor is admin), else read.
  const admin = useSession().isAdmin(ws) && level === 'edit'
  const config = useConfig(admin ? ws : undefined)
  const [cap, setCapState] = useState<number | undefined>(() => kept?.capacity)
  const baseDraft = useMemo(() => draftOf(base), [base])
  const focusDirty = !sameDraft(baseDraft, draft)
  const capacity = admin ? (cap ?? base.capacity) : base.capacity
  const capDirty = capacity !== base.capacity
  const dirty = focusDirty || capDirty
  const byKey = useMemo(() => new Map(arcs.map((a) => [a.key, a])), [arcs])
  const held = useAgentsNow(ws, arcs)
  // An idea's Shape this (R347): it acts at once, apart from the draft.
  const shapeOf = useShapeMove(ws)
  const shapeAct = (k: string) => {
    const m = shapeOf(byKey.get(k)?.state)
    return m ? <ShapeThis ws={ws} arc={k} move={m} /> : undefined
  }
  const holders = useMemo(() => {
    const m = new Map<string, Holding[]>()
    for (const c of held.data?.holdings ?? []) {
      const k = c.shaping ? c.key : c.arc
      if (k) m.set(k, [...(m.get(k) ?? []), c])
    }
    return m
  }, [held.data])

  /** What this browser keeps: the draft and a drafted Agents at once, or nothing when neither differs. */
  const keptOf = (d: Draft, c: number | undefined): Kept | undefined => {
    const capKept = c !== undefined && c !== base.capacity ? { capacity: c } : undefined
    return sameDraft(d, baseDraft) && !capKept ? undefined : { version: base.version, started, draft: d, ...capKept }
  }
  const setDraft = (d: Draft) => {
    setDraftState(d)
    keep(ws, keptOf(d, cap))
  }
  const setCap = (n: number) => {
    const c = n === base.capacity ? undefined : n
    setCapState(c)
    keep(ws, keptOf(draft, c))
  }

  // The focus as it now is, the draft kept and compared with it again.
  async function readMeanwhile() {
    const fresh = await readFocus(ws)
    const h = fresh.history?.find((x) => x.version === fresh.version)
    setMeanwhile({ version: fresh.version, by: h ? versionByWords(h) : fresh.changed_by, at: h?.at ?? fresh.changed_at, change: h?.change })
    setBase(fresh)
    setCheck(undefined)
    keep(ws, { version: fresh.version, started, draft, ...(cap !== undefined && cap !== fresh.capacity ? { capacity: cap } : {}) })
    invalidate(arcKeys.focus(ws))
  }

  // A draft kept from an older version meets the newer one as a save would.
  const metOnLoad = useRef(false)
  useEffect(() => {
    if (metOnLoad.current || !kept || kept.version === stored.version) return
    metOnLoad.current = true
    void readMeanwhile()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // focus.validate, 400 ms after the last edit, at the version compared with.
  useEffect(() => {
    if (!focusDirty) {
      setCheck(undefined)
      return
    }
    let gone = false
    const t = setTimeout(() => {
      call(() => api.POST('/v1/workspaces/{ws}/focus/validate', { params: { path: { ws } }, body: bodyOf(draft, base.version) }))
        .then((r) => {
          if (gone) return
          if (r.version > base.version) void readMeanwhile()
          else setCheck(r)
        })
        .catch((e) => !gone && setRefused(e))
    }, 400)
    return () => {
      gone = true
      clearTimeout(t)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [draft, base.version, focusDirty])

  const pseudo = (d: Draft): Focus => ({
    ...base,
    now_max: d.now_max,
    loose_at: d.loose_at,
    now: d.now.map((r) => ({ ...r, agents: base.now?.find((x) => x.arc === r.arc)?.agents ?? 0 })),
    next: d.next.map((arc) => ({ arc })),
    paused: d.paused.map((p) => ({ ...p, finishing: base.paused?.find((x) => x.arc === p.arc)?.finishing ?? 0 })),
  })
  const lanes = useMemo(() => focusLanes(pseudo(draft), arcs, now), [draft, arcs, now, base]) // eslint-disable-line react-hooks/exhaustive-deps
  // Later here is every open arc the draft names nowhere: a smaller arc going with an arc in Now or Next (R412) too, so it can be ranked on its own.
  const later = useMemo(() => [...lanes.later, ...[...lanes.goWith.values()].flat()], [lanes])
  // The arc each of those goes with, named on its row.
  const withOf = useMemo(() => new Map([...lanes.goWith].flatMap(([w, ks]) => ks.map((k) => [k, w] as const))), [lanes])
  // Agents at once's change is one item more, the config's; focus.validate
  // read the stored capacity, so what it said of capacity is read again
  // against the drafted one, the agents' claims held now with it (a
  // capacity drafted alone runs no dry run, and still reads them).
  const items = useMemo(() => [...(capDirty ? [capacityChange(base.capacity, capacity)] : []), ...changeItems(baseDraft, draft, releaseWords(now), (k) => finishedWord(byKey.get(k)))], [baseDraft, draft, now, capDirty, base.capacity, capacity, byKey])
  const heldNow = held.data ? { taken: held.data.holdings.filter((h) => !h.human).length, ws } : undefined
  const drafted = capDirty && (check || !focusDirty) ? withDraftedCapacity(check ?? {}, baseDraft, draft, capacity, heldNow) : undefined
  const problems = drafted?.problems ?? check?.violations ?? []
  const warnings = drafted?.warnings ?? check?.warnings ?? []
  const nowArcs = draft.now.length
  const release = draft.release

  // Save: Agents at once first, by config.change on the config as read,
  // then the focus. A refusal of either keeps the draft and says which.
  async function save() {
    setBusy(true)
    setRefused(undefined)
    setSaveRefused(undefined)
    let saved: number | undefined
    try {
      if (capDirty) {
        const c = config.data
        try {
          if (!c) throw new Error('The config is not read yet.')
          saved = (await call(() => api.PUT('/v1/workspaces/{ws}/config', { params: { path: { ws } }, body: { config: withCapacity(c.config, capacity), expected_version: c.config_version } }))).config_version
        } catch (e) {
          invalidate(keys.config(ws))
          setSaveRefused({ error: e, title: `Agents at once was not saved${focusDirty ? ', so the focus was not either' : ''}. Your draft is kept.` })
          return
        }
        invalidate(keys.config(ws))
        invalidate(arcKeys.focus(ws))
        setBase((b) => ({ ...b, capacity }))
        setCapState(undefined)
      }
      const capWords = `Agents at once is ${capacityWords(capacity)}, config version ${saved}`
      if (!focusDirty) {
        keep(ws, undefined)
        toast(`${capWords}. New work follows it from the next claim.`, 'success')
      } else if (level === 'edit') {
        const r = await call(() => api.PUT('/v1/workspaces/{ws}/focus', { params: { path: { ws } }, body: bodyOf(draft, base.version) }))
        keep(ws, undefined)
        invalidate(arcKeys.focus(ws))
        toast(saved ? `Saved version ${r.version}, and ${capWords}. Agents hear it on their next call.` : `Saved version ${r.version}. Agents hear it on their next call.`, 'success')
      } else {
        const r = await call(() =>
          api.POST('/v1/workspaces/{ws}/proposals', { params: { path: { ws } }, body: { operation: 'focus.change', params: { ws }, body: bodyOf(draft, base.version) as unknown as Record<string, unknown>, reason: reason.trim(), idempotency_key: `focus-${ws}-${base.version}-${started}` } }),
        )
        keep(ws, undefined)
        toast(`Proposed as ${r.proposal.key}. Nothing changes until someone at edit level approves it.`, 'success')
      }
      navigate(`/w/${ws}/arcs`)
    } catch (e) {
      const which = `${saved ? `Agents at once was saved as config version ${saved}; the focus was not.` : `The focus was not ${level === 'edit' ? 'saved' : 'proposed'}.`} Your draft is kept.`
      if (e instanceof ApiError && e.problem.code === 'version_conflict') {
        await readMeanwhile()
        if (saved) setSaveRefused({ error: e, title: which })
      } else setSaveRefused({ error: e, title: which })
    } finally {
      setBusy(false)
    }
  }

  function discard() {
    keep(ws, undefined)
    setMeanwhile(undefined)
    setSaveRefused(undefined)
    setStarted(Date.now())
    setDraftState(draftOf(base))
    setCapState(undefined)
  }

  const moveMenu = (arc: string, lane: Lane, extra?: { up?: () => void; down?: () => void; smaller?: boolean }) => (
    <Popover label={`Move ${arc}`} icon={<Dots size={16} />} variant="ghost" size="sm" text={null} fixed testid="fc-move" panelClassName={s.menuItems}>
      {(close) => (
        <>
          {extra?.up && <Button variant="ghost" onClick={() => (close(), extra.up!())}>Move up</Button>}
          {extra?.down && <Button variant="ghost" onClick={() => (close(), extra.down!())}>Move down</Button>}
          {lane !== 'now' && <Button variant="ghost" data-move="now" onClick={() => (close(), setDraft(moveTo(draft, arc, 'now')), announce(`${arc} moved to Now`))}>Move to Now</Button>}
          {lane !== 'next' && <Button variant="ghost" data-move="next" onClick={() => (close(), setDraft(moveTo(draft, arc, 'next')), announce(`${arc} moved to Next`))}>Move to Next</Button>}
          {lane !== 'paused' && <Button variant="ghost" data-move="pause" onClick={() => (close(), setPausing({ arc, held: false }))}>Pause…</Button>}
          {extra?.smaller && <Button variant="ghost" data-move="smaller" onClick={() => (close(), setPausing({ arc, held: true }))}>Efforts…</Button>}
          {lane !== 'later' && <Button variant="ghost" data-move="later" onClick={() => (close(), setDraft(moveTo(draft, arc, 'later')), announce(`${arc} moved to Later`))}>Move to Later</Button>}
        </>
      )}
    </Popover>
  )

  const fromChip = (arc: string) => {
    const was = placeWords(baseDraft, arc)
    const is = placeWords(draft, arc)
    if (was === is) return null
    return (
      <span className={s.from} data-testid="fc-from">
        <ArrowRight size={12} /> From {was}
      </span>
    )
  }

  const arcMain = (arc: string, opts: { paused?: boolean; sub?: string } = {}) => {
    const a = byKey.get(arc)
    return (
      <div className={cx(s0.main, s.arcCell)}>
        <div className={s0.title}>
          <Key>{arc}</Key>
          <Link to={`/t/${encodeURIComponent(arc)}`} className={cx(s0.t, s.arcLink)}>
            {a?.title ?? 'A project this read did not find'}
          </Link>
          {opts.sub && <span className={s0.by}>part of {opts.sub}</span>}
        </div>
        <div className={s0.tags}>
          {fromChip(arc)}
          {a && <ArcTags a={a} labels={labels} now={now} paused={opts.paused} />}
        </div>
      </div>
    )
  }

  const agentsCell = (arc: string, n?: number) => (
    <div className={s.cell}>
      <Holders cards={holders.get(arc)} />
      {n !== undefined && <span className={n > 0 ? s0.n : s0.faint}>{n}</span>}
    </div>
  )

  const agentOptions = (none: string) => [{ value: '0', label: none }, ...Array.from({ length: 6 }, (_, i) => ({ value: String(i + 1), label: plural(i + 1, 'agent') }))]

  const nowRows = lanes.now.length
  const nowRow = (r: NowEntry, i: number) => {
    const onKey = (e: KeyboardEvent) => void reorderKey(e, i, nowRows, r.kind === 'loose' ? 'Loose work' : r.arc, (to) => setDraft(moveNow(draft, i, to)), announce)
    const grab = (name: string) => (
      <span className={s.grab}>
        <Reorder index={i} count={nowRows} name={name} onMove={(to) => setDraft(moveNow(draft, i, to))} announce={announce} />
      </span>
    )
    if (r.kind === 'loose')
      return (
        <Fragment key="loose">
          {release && i === nowRows - 1 && nowArcs > 0 && (
            <div className={s0.split} data-testid="fc-split">
              <Info size={14} /> Not part of {release.name}
            </div>
          )}
          <div className={s.frow} data-testid="fc-row-loose" onKeyDown={onKey}>
            {grab('Loose work')}
            <span className={s0.rank}>{r.rank}</span>
            <div className={s0.main}>
              <div className={s0.title}>
                <span className={s0.t}>Loose work</span>
                <span className={s0.by}>bugs and chores with no project</span>
              </div>
              {held.data && <p className={s0.facts}>{held.data.looseReady > 0 ? `${held.data.looseReady} ready, by their own priority` : 'None ready now'}</p>}
            </div>
            <div className={s.cell}>
              <span className={s0.faint}>{held.data?.looseAgents ? plural(held.data.looseAgents, 'agent') : 'No agent'}</span>
            </div>
            <div className={cx(s.cell, s.wide)}>
              <span className={s0.faint}>No minimum, no cap: what the projects leave</span>
            </div>
            <span />
          </div>
        </Fragment>
      )
    const row = draft.now.find((x) => x.arc === r.arc)!
    return (
      <div key={r.arc} className={s.frow} data-testid="fc-row" data-key={r.arc} onKeyDown={onKey}>
        {grab(r.arc)}
        <span className={s0.rank}>{r.rank}</span>
        {arcMain(r.arc)}
        {agentsCell(r.arc, r.agents)}
        <div className={s.cell}>
          <Select label={`At least, ${r.arc}`} hideLabel options={agentOptions('No minimum')} value={String(row.at_least)} onChange={(e) => setDraft(setLimits(draft, r.arc, { at_least: Number(e.target.value), at_most: row.at_most }))} data-testid="fc-at-least" />
        </div>
        <div className={s.cell}>
          <Select label={`At most, ${r.arc}`} hideLabel options={agentOptions('No cap')} value={String(row.at_most)} onChange={(e) => setDraft(setLimits(draft, r.arc, { at_least: row.at_least, at_most: Number(e.target.value) }))} data-testid="fc-at-most" />
        </div>
        <div className={cx(s.cell, s.menu)}>{moveMenu(r.arc, 'now', { up: i > 0 ? () => setDraft(moveNow(draft, i, i - 1)) : undefined, down: i < nowRows - 1 ? () => setDraft(moveNow(draft, i, i + 1)) : undefined })}</div>
      </div>
    )
  }

  const readyOf = (arc: string) => progressParts(byKey.get(arc)?.rollup).find((p) => p.category === 'ready')?.n ?? 0
  const room = draft.now_max - nowArcs

  // What agents will see: from focus.validate's effects and who holds work under each arc newly paused.
  const newlyPaused = draft.paused.filter((p) => laneOf(baseDraft, p.arc) !== 'paused').map((p) => p.arc)
  const see: ReactNode[] = []
  const fx = check?.effects
  if (fx?.leaving_ready)
    see.push(
      newlyPaused.length === 1 ? (
        <>
          <Key>{newlyPaused[0]}</Key>’s {plural(fx.leaving_ready, 'ready ticket')} leave agents’ lists.
          {lanes.paused.find((p) => p.arc === newlyPaused[0])?.inside.filter((x) => !x.running).map((x) => (
            <Fragment key={x.arc}>
              {' '}Its effort <Key>{x.arc}</Key> is held with it.
            </Fragment>
          ))}
        </>
      ) : (
        <>{plural(fx.leaving_ready, 'ready ticket')} leave agents’ lists.</>
      ),
    )
  for (const arc of newlyPaused)
    for (const c of holders.get(arc) ?? [])
      see.push(
        <>
          {c.actor} finishes its step on <Key>{c.key}</Key>, then hands off. <Key>{c.key}</Key> goes first when <Key>{arc}</Key> is back.
        </>,
      )
  if (fx?.joining_ready) see.push(<>{plural(fx.joining_ready, 'ready ticket')} join agents’ lists.</>)
  if (fx?.minimums_waiting) see.push(<>{plural(fx.minimums_waiting, 'place')} kept for projects’ at least {fx.minimums_waiting === 1 ? 'waits' : 'wait'} for a free agent.</>)

  const count = items.length
  const saveWord = level === 'edit' ? 'Save' : 'Propose'
  const canSave = dirty && (!focusDirty || (!!check && problems.length === 0)) && (!capDirty || !!config.data) && !busy && (level === 'edit' || reason.trim().length > 0)
  const h = base.history?.find((x) => x.version === base.version)

  return (
    <Page
      {...head}
      testid="focus-change-page"
      actions={
        <Button variant="ghost" onClick={discard} disabled={!dirty} data-testid="fc-discard">
          Discard draft
        </Button>
      }
      meta={
        <p className={s.meta} data-testid="fc-meta">
          <span>
            <Clock size={14} /> A draft of <b>version {base.version}</b>
            {h ? `, saved by ${versionByWords(h)} ${ago(h.at, now)}` : base.changed_by ? `, saved by ${base.changed_by}` : ''}
          </span>
          <span>Started {ago(started, now)}</span>
          <span>Kept in this browser until you {saveWord.toLowerCase()} or discard it</span>
          <span>
            <span className={s.lvl}>projects · {level}</span> {level === 'edit' ? 'You can save it' : 'You can propose it; someone at edit level approves it'}
          </span>
        </p>
      }
    >
      {announcer}
      <div className={s0.layout}>
        <div className={s.lanes}>
          {meanwhile && (
            <Alert tone="warning" testid="fc-stale" title={`Version ${meanwhile.version} was saved while you drafted`}>
              {meanwhile.by ? `Saved by ${meanwhile.by}${meanwhile.at ? ` ${ago(meanwhile.at, now)}` : ''}` : 'Saved'}
              {meanwhile.change ? `: ${projectWords(meanwhile.change)}` : '.'} Your draft is kept, and The changes now compare it with version {meanwhile.version}. Review them, then {saveWord.toLowerCase()} again.
            </Alert>
          )}
          <div className={s.top}>
            <section aria-labelledby="fc-release-h">
              <h2 id="fc-release-h">
                <Calendar size={15} /> Release
              </h2>
              <div className={s.pair}>
                <TextField
                  label={<>Name{baseDraft.release?.name !== release?.name && <span className={s.edited}>Edited</span>}</>}
                  value={release?.name ?? ''}
                  maxLength={40}
                  placeholder="No release"
                  onChange={(e) => setDraft({ ...draft, release: e.target.value ? { ...release, name: e.target.value } : undefined })}
                  data-testid="fc-release-name"
                />
                <TextField
                  label={<>Due{baseDraft.release?.date !== release?.date && <span className={s.edited}>Edited</span>}</>}
                  type="date"
                  value={release?.date ?? ''}
                  disabled={!release}
                  onChange={(e) => release && setDraft({ ...draft, release: { ...release, date: e.target.value || undefined } })}
                  data-testid="fc-release-date"
                />
              </div>
              <p className={s.why}>The projects in Now make the release. Each gets one line of facts against the date, never a forecast.</p>
            </section>
            <section aria-labelledby="fc-limits-h">
              <h2 id="fc-limits-h">
                <Handoff size={15} /> Limits
              </h2>
              <div className={s.pair}>
                {admin ? (
                  <Select label="Agents at once" options={capacityOptions(Math.max(base.capacity, capacity))} value={String(capacity)} onChange={(e) => setCap(Number(e.target.value))} data-testid="fc-capacity" />
                ) : (
                  <div className={s.fixed} data-testid="fc-capacity">
                    <span>Agents at once</span>
                    <span className={s.fixedValue}>
                      <b>{base.capacity || 'No limit'}</b> an admin sets it
                    </span>
                  </div>
                )}
                <Select
                  label="Projects in Now, at most"
                  options={Array.from({ length: 20 }, (_, i) => String(i + 1))}
                  value={String(draft.now_max || 3)}
                  onChange={(e) => setDraft({ ...draft, now_max: Number(e.target.value) })}
                  data-testid="fc-now-max"
                />
              </div>
              <p className={s.why} data-testid="fc-capacity-why">{capacityWhy(capacity)}</p>
            </section>
          </div>

          <section className={s0.lane} aria-labelledby="fc-now" data-testid="fc-lane-now">
            <div className={s0.laneHead}>
              <h2 id="fc-now">Now</h2>
              {release && (
                <span className={s0.release}>
                  <Calendar size={14} /> <b>{release.name}</b> {dueWords(release.date, now)}
                </span>
              )}
              <span className={s0.end}>Each project gets its at least first; rank decides the rest · {nowArcs} of at most {draft.now_max} projects</span>
            </div>
            <div className={s.lbody}>
              <div className={s.cols} aria-hidden="true">
                <span />
                <span />
                <span>Project</span>
                <span>Agents now</span>
                <span>At least</span>
                <span>At most</span>
                <span />
              </div>
              {lanes.now.map((r, i) => (
                <Fragment key={r.kind === 'loose' ? 'loose' : r.arc}>
                  {nowRow(r, i)}
                  {room > 0 && r.kind === 'arc' && i === looseAt(draft) - 1 && (
                    <p className={s.room} data-testid="fc-room">
                      <Plus size={14} /> Room for {plural(room, 'more project')}. Use a project’s Move menu, or Alt+↑ on its row.
                    </p>
                  )}
                </Fragment>
              ))}
            </div>
          </section>

          <section className={s0.lane} aria-labelledby="fc-next" data-testid="fc-lane-next">
            <div className={s0.laneHead}>
              <h2 id="fc-next">Next</h2>
              <span className={s0.rule}>Approved, waiting its turn. Not offered to agents.</span>
            </div>
            <div className={s.lbody}>
              {draft.next.length === 0 && <p className={s0.emptyLane}>Nothing waits its turn.</p>}
              {draft.next.map((arc, i) => (
                <div key={arc} className={s.frow} data-testid="fc-row" data-key={arc} onKeyDown={(e) => void reorderKey(e, i, draft.next.length, arc, (to) => setDraft(reorder(draft, 'next', i, to)), announce)}>
                  <span className={s.grab}>
                    <Reorder index={i} count={draft.next.length} name={arc} onMove={(to) => setDraft(reorder(draft, 'next', i, to))} announce={announce} />
                  </span>
                  <span className={cx(s0.rank, s0.glyph)}>
                    <Clock size={16} />
                  </span>
                  {arcMain(arc)}
                  <div className={s.cell}>{readyOf(arc) > 0 ? `${readyOf(arc)} ready` : <span className={s0.faint}>None ready</span>}</div>
                  <div className={cx(s.cell, s.wide)}>
                    <span className={s0.faint}>Not offered until it moves into Now</span>
                  </div>
                  <div className={cx(s.cell, s.menu)}>{moveMenu(arc, 'next')}</div>
                </div>
              ))}
            </div>
          </section>

          <section className={s0.lane} aria-labelledby="fc-paused" data-testid="fc-lane-paused">
            <div className={s0.laneHead}>
              <h2 id="fc-paused">Paused</h2>
              <span className={s0.rule}>Held. Its tickets leave agents’ lists; nothing is cut off mid-step.</span>
            </div>
            <div className={s.lbody}>
              {lanes.paused.length === 0 && <p className={s0.emptyLane}>Nothing is paused.</p>}
              {lanes.paused.map((p) => {
                // A done or dropped arc the pause still lists as its exception is neither held nor kept running (R409).
                const inside = p.inside.filter((x) => !x.finished)
                const heldIn = inside.filter((x) => !x.running)
                const cards = holders.get(p.arc) ?? []
                return (
                  <Fragment key={p.arc}>
                    <div className={s.frow} data-testid="fc-row" data-key={p.arc}>
                      <span />
                      <span className={cx(s0.rank, s0.glyph)}>
                        <Pause size={16} />
                      </span>
                      {arcMain(p.arc, { paused: true })}
                      {agentsCell(p.arc, cards.length || undefined)}
                      <div className={cx(s.cell, s.wide)}>{readyOf(p.arc) > 0 ? `${plural(readyOf(p.arc), 'ready ticket')} held` : <span className={s0.faint}>No ready ticket held</span>}</div>
                      <div className={cx(s.cell, s.menu)}>{moveMenu(p.arc, 'paused', { smaller: inside.length > 0 })}</div>
                      <div className={s.howPause} data-testid="fc-how-pause">
                        <h3>
                          How <Key>{p.arc}</Key> pauses
                        </h3>
                        {cards.length > 0 ? (
                          cards.map((c) => (
                            <p key={c.key}>
                              <b>Hold:</b> {c.actor} finishes its step on <Key>{c.key}</Key>, then hands off. To stop it sooner, Take over or Break claim on <Key>{c.key}</Key> itself.
                            </p>
                          ))
                        ) : (
                          <p>
                            <b>Hold:</b> no one holds work under it, so nothing waits to hand off.
                          </p>
                        )}
                        {inside.length > 0 && (
                          <p className={s0.faint}>
                            Holds {plural(heldIn.length, 'effort')}
                            {heldIn.length > 0 && <>, {heldIn.map((x) => x.arc).join(', ')}</>}. {inside.length - heldIn.length === 0 ? 'None kept running.' : `${inside.length - heldIn.length} kept running.`}{' '}
                            <Button variant="ghost" size="sm" onClick={() => setPausing({ arc: p.arc, held: true })} data-testid="fc-smaller">
                              Efforts…
                            </Button>
                          </p>
                        )}
                      </div>
                    </div>
                    {p.inside.map((x) => (
                      <div key={x.arc} className={cx(s.frow, s.inside)} data-testid="fc-row-inside" data-key={x.arc}>
                        <span />
                        <span />
                        {arcMain(x.arc, { sub: p.arc })}
                        <div className={cx(s.cell, s.wide)} style={{ gridColumn: 'span 3' }}>
                          {x.finished ? (
                            <>
                              <span className={s0.faint}>{finishedExceptWords(byKey.get(x.arc)?.rollup)}</span>{' '}
                              <RemoveFinishedDraft
                                arc={x.arc}
                                category={byKey.get(x.arc)?.category}
                                onRemove={() => {
                                  setDraft(setExcept(draft, p.arc, (draft.paused.find((d) => d.arc === p.arc)?.except ?? []).filter((e) => e !== x.arc)))
                                  announce(`${x.arc} out of the focus in the draft`)
                                }}
                              />
                            </>
                          ) : (
                            <span className={s0.faint}>{x.running ? `Keeps running where ${p.arc} was` : `Held with ${p.arc}, ticked in the pause`}</span>
                          )}
                        </div>
                      </div>
                    ))}
                  </Fragment>
                )
              })}
            </div>
          </section>

          <section className={s0.lane} aria-labelledby="fc-later" data-testid="fc-lane-later">
            <div className={s0.laneHead}>
              <h2 id="fc-later">Later</h2>
              <span className={s0.rule}>Not ranked. Only planner work runs here{withOf.size > 0 && ', except in a project part of one the focus lists: it goes with that project'}. Move a project up to rank it.</span>
            </div>
            <div className={s.lbody}>
              {later.length === 0 && lanes.agentIdeas.length === 0 && <p className={s0.emptyLane}>No project waits here.</p>}
              {later.map((arc) => (
                <div key={arc} className={s.frow} data-testid="fc-row" data-key={arc}>
                  <span />
                  <span className={cx(s0.rank, s0.unranked)} role="img" aria-label="Not ranked">
                    –
                  </span>
                  {arcMain(arc, { sub: withOf.get(arc) })}
                  {agentsCell(arc, holders.get(arc)?.length || undefined)}
                  <div className={cx(s.cell, s.wide)}>
                    {shapeAct(arc) ?? <span className={s0.faint}>{shapeWords(byKey.get(arc)?.category, holders.get(arc)?.find((c) => c.shaping)?.actor)}</span>}
                  </div>
                  <div className={cx(s.cell, s.menu)}>{moveMenu(arc, 'later')}</div>
                </div>
              ))}
              {lanes.agentIdeas.length > 0 && (
                <div className={s0.fold} data-testid="fc-agent-ideas">
                  <Note size={16} />
                  <div className={s0.ideas}>
                    <p>
                      <b>{plural(lanes.agentIdeas.length, 'idea')} from agents.</b> Move one up to rank it, or shape it first.
                    </p>
                    <ul>
                      {lanes.agentIdeas.map((k) => (
                        <li key={k} data-testid="fc-idea" data-key={k}>
                          <span>
                            <Key>{k}</Key> {byKey.get(k)?.title}, from {byKey.get(k)?.createdBy?.handle}
                          </span>
                          <span className={s.ideaActs}>
                            {shapeAct(k)}
                            {moveMenu(k, 'later')}
                          </span>
                        </li>
                      ))}
                    </ul>
                  </div>
                </div>
              )}
            </div>
          </section>
        </div>

        <aside className={s.side} aria-label="Before you save">
          <Panel title="Before you save" level={2} count={count} countOn={count > 0} countTitle={`${plural(count, 'change')}`} countTestid="fc-count" testid="fc-review">
            <div className={s.review}>
            {!dirty ? (
              <p className={s.none}>No changes yet. Move, rank or pause a project, and what it does shows here.</p>
            ) : (
              <>
                {refused !== undefined && <ErrorState error={refused} what="the check" onRetry={() => setDraft({ ...draft })} />}
                {problems.length > 0 && (
                  <Alert tone="danger" testid="fc-problems" title={`${plural(problems.length, 'problem')} to fix before you ${saveWord.toLowerCase()}`}>
                    <ul>
                      {problems.map((v, i) => (
                        <li key={i}>{violationText(v, true) || v.code}</li>
                      ))}
                    </ul>
                  </Alert>
                )}
                {warnings.length > 0 && (
                  <Alert tone="warning" testid="fc-warnings" title="Worth a look">
                    <ul>
                      {warnings.map((v, i) => (
                        <li key={i}>{violationText(v, true) || v.code}</li>
                      ))}
                    </ul>
                  </Alert>
                )}
                {fx && (
                  <p className={s.effects} data-testid="fc-effects">
                    <Handoff size={15} />
                    <span>
                      <b>{fx.holders_told ? plural(fx.holders_told, 'hand-off') : 'No hand-off'}.</b> No claim is broken. {capDirty ? `Capacity goes from ${capacityWords(base.capacity)} to ${capacityWords(capacity)}` : base.capacity ? `Capacity stays at ${base.capacity}` : 'Capacity has no limit'}; it cannot end an agent’s session.
                    </span>
                  </p>
                )}
                {see.length > 0 && (
                  <>
                    <h3 className={s.sideH}>What agents will see</h3>
                    <ol className={s.see} data-testid="fc-see">
                      {see.map((x, i) => (
                        <li key={i}>
                          <span>{i + 1}</span>
                          <span>{x}</span>
                        </li>
                      ))}
                    </ol>
                  </>
                )}
                <h3 className={s.sideH}>The changes</h3>
                <ul className={s.changes} data-testid="fc-changes">
                  {items.map((rows, i) =>
                    rows.map((r, j) => (
                      <li key={`${i}-${j}`} className={r.sign === '+' ? s.plus : s.minus} data-testid={j === 0 ? 'fc-change' : undefined}>
                        <span role="img" aria-label={r.sign === '+' ? 'Added' : 'Removed'}>{r.sign === '+' ? '+' : '−'}</span>
                        <span className={s.place}>{r.place}</span>
                        <span>
                          {r.arc ? <Key>{r.what}</Key> : r.what}
                          {r.note && <span className={s.note}> · {r.note}</span>}
                        </span>
                      </li>
                    )),
                  )}
                </ul>
              </>
            )}
            {level === 'propose' && dirty && <TextArea label="Why this change" value={reason} onChange={(e) => setReason(e.target.value)} rows={2} data-testid="fc-reason" />}
            {saveRefused && (
              <div data-testid="fc-save-refused">
                <ProblemNotice error={saveRefused.error} title={saveRefused.title} />
              </div>
            )}
            <div className={s.foot}>
              <p>
                {level !== 'edit'
                  ? 'Proposes it. Nothing changes until someone at edit level approves it.'
                  : capDirty && !focusDirty
                    ? `Saves Agents at once in the config; the focus stays at version ${base.version}.`
                    : `${capDirty ? 'Saves Agents at once in the config, then ' : 'Saves '}version ${base.version + 1}. Agents hear it on their next call.`}
              </p>
              <Button variant="primary" busy={busy} disabled={!canSave} onClick={() => void save()} data-testid="fc-save">
                {saveWord}
              </Button>
            </div>
            </div>
          </Panel>
        </aside>
      </div>
      {pausing && (
        <PauseDialog
          arc={pausing.arc}
          title={byKey.get(pausing.arc)?.title}
          held={pausing.held}
          inside={focusLanes(pseudo(pausing.held ? draft : moveTo(draft, pausing.arc, 'paused')), arcs, now).paused.find((p) => p.arc === pausing.arc)?.inside ?? []}
          byKey={byKey}
          labels={labels}
          cards={holders.get(pausing.arc) ?? []}
          ready={readyOf(pausing.arc)}
          onClose={() => setPausing(undefined)}
          onPause={(except) => {
            setDraft(pausing.held ? setExcept(draft, pausing.arc, except) : moveTo(draft, pausing.arc, 'paused', except))
            announce(`${pausing.arc} paused in the draft`)
            setPausing(undefined)
          }}
        />
      )}
    </Page>
  )
}

/** Done · remove from focus (R409) on Change focus: takes a done or dropped arc out of the draft, so only a save that keeps the choice removes it. */
function RemoveFinishedDraft({ arc, category, onRemove }: { arc: string; category?: string; onRemove: () => void }) {
  return (
    <Button size="sm" onClick={onRemove} aria-label={`Remove ${arc} from the focus`} data-testid="fc-remove-finished">
      {category === 'closed' ? 'Dropped' : 'Done'} · remove from focus
    </Button>
  )
}

/**
 * The pause dialog (D24): the smaller arcs the pause holds, each ticked;
 * unticking one keeps it running. A done or dropped arc the pause still
 * lists as its exception has no box: it stays an exception unless Done ·
 * remove from focus is chosen (R409).
 */
function PauseDialog({ arc, title, held, inside: all, byKey, labels, cards, ready, onClose, onPause }: { arc: string; title?: string; held: boolean; inside: PausedEntry['inside']; byKey: Map<string, ArcInfo>; labels: Record<string, string>; cards: Holding[]; ready: number; onClose: () => void; onPause: (except: string[]) => void }) {
  // running starts with the finished exceptions too, so keeping these choices keeps them.
  const [running, setRunning] = useState<Set<string>>(() => new Set(all.filter((x) => x.running).map((x) => x.arc)))
  const inside = all.filter((x) => !x.finished)
  const finished = all.filter((x) => x.finished && running.has(x.arc))
  // Focus goes back to what opened it, or, once a menu item is gone, to the arc's Move menu.
  const [opener] = useState(() => document.activeElement as HTMLElement | null)
  return (
    <Dialog
      title={`Pause ${arc} and what it holds?`}
      onClose={onClose}
      testid="fc-pause-dialog"
      returnFocus={() => (opener?.isConnected && opener !== document.body ? opener : document.querySelector<HTMLElement>(`[data-key="${arc}"] [data-testid="fc-move"]`))}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="primary" onClick={() => onPause([...running])} data-testid="fc-pause-confirm">
            {held ? 'Keep these choices' : `Pause ${arc}`}
          </Button>
        </>
      }
    >
      {title && <p className={s.subject}>{title}</p>}
      <p>
        <b>Hold:</b>{' '}
        {cards.length > 0
          ? cards.map((c, i) => (
              <Fragment key={c.key}>
                {i > 0 && ' '}
                {c.actor} finishes its step on <Key>{c.key}</Key>, then hands off.
              </Fragment>
            ))
          : 'no one holds work under it, so nothing waits to hand off.'}{' '}
        {ready > 0 && (
          <>
            <Key>{arc}</Key>’s {plural(ready, 'ready ticket')} leave agents’ lists.
          </>
        )}
      </p>
      {inside.length > 0 && (
        <>
          <div className={s.holdHead}>
            <h3>Efforts it holds</h3>
            <span>Untick one to keep it running</span>
          </div>
          <ul className={s.holdList}>
            {inside.map((x) => {
              const a = byKey.get(x.arc)
              const keepRunning = running.has(x.arc)
              return (
                <li key={x.arc}>
                  <Checkbox
                    label={
                      <>
                        <Key>{x.arc}</Key> {a?.title}
                      </>
                    }
                    hint={keepRunning ? `Keeps running where ${arc} was. The focus records it as an exception to the pause.` : `${a ? (labels[a.state] ?? a.state) : 'A project'}. Held: nothing in it is offered until ${arc} is back.`}
                    checked={!keepRunning}
                    onChange={(e) => {
                      const next = new Set(running)
                      if (e.target.checked) next.delete(x.arc)
                      else next.add(x.arc)
                      setRunning(next)
                    }}
                    data-testid="fc-hold-box"
                  />
                </li>
              )
            })}
          </ul>
        </>
      )}
      {finished.length > 0 && (
        <>
          <div className={s.holdHead}>
            <h3>Done or dropped, still its exception</h3>
          </div>
          <ul className={s.holdList}>
            {finished.map((x) => {
              const a = byKey.get(x.arc)
              return (
                <li key={x.arc} data-testid="fc-hold-finished" data-key={x.arc}>
                  <span>
                    <Key>{x.arc}</Key> {a?.title}
                  </span>{' '}
                  <span className={s0.faint}>{finishedExceptWords(a?.rollup)}</span>{' '}
                  <RemoveFinishedDraft
                    arc={x.arc}
                    category={a?.category}
                    onRemove={() => {
                      const next = new Set(running)
                      next.delete(x.arc)
                      setRunning(next)
                    }}
                  />
                </li>
              )
            })}
          </ul>
        </>
      )}
      <p className={s.dlgNote}>This changes the draft. Nothing changes for agents until you save the focus.</p>
    </Dialog>
  )
}
