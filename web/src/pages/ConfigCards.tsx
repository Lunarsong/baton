// The Config page's cards (R391, the owner's BAT-D87 choice B): one card per
// group of settings in the order drawn, each with its value in one line and
// Edit, which opens the card's form in place; one card is open at a time and
// the page's hash names it (#capacity). A form edits a copy of the config as
// read and sends it whole with expected_version, only its own keys changed
// (withCard), so a key no card shows is kept. A conflict reads the config
// again into the card and says so; a problem lands on the field or row its
// path names, and one in a key the card does not edit shows above the cards.
// Workflow links to the workflow editor; for an admin it holds a prepared
// change a refusal carried here (duplicate_state_missing's), as a diff
// with Apply (PreparedChange). A member who is not an admin
// opens Agents and claims and Decisions read-only (Show). The keyboard
// (option B): opening a card moves the focus to its first field; Cancel,
// Save or Escape gives it back to the card's Edit, and Escape on a card
// with changes asks first.
import { useArchivedHere, useReadOnlyWhy } from '../components/Archived'
import { Fragment, useCallback, useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { Link } from 'react-router'
import { api, ApiError, call } from '../api/client'
import { keys, useMembers } from '../api/queries'
import type { Config, DecisionKind, Field, Violation } from '../api/types'
import { invalidate, useApi } from '../api/useApi'
import { NameList, listChanges, namesOf, rowsOf, type NameRow } from '../components/NameList'
import { ProblemNotice } from '../components/ProblemNotice'
import {
  AGENT_RULES_MAX,
  ATTRIBUTES,
  CARDS,
  CARD_KEYS,
  DEFAULT_ROLE,
  DEFAULT_QUOTA,
  DEFAULT_SEVERITIES,
  FIELD_TYPES,
  TEXT_MAX,
  TEXT_MAX_LIMIT,
  fieldChanges,
  fieldProblems,
  kindChanges,
  kindProblems,
  parseQuota,
  problemsByRow,
  quotaText,
  quotaWords,
  binaryWords,
  retype,
  splitProblems,
  decisionsLines,
  summaryOf,
  withCard,
  abrSettings,
  floorByRow,
  floorNote,
  floorOf,
  shapeOf,
  type CardId,
} from '../lib/configCards'
import { coordinatorChanges } from '../lib/coordinators'
import { humanOnlyKind, kindsOf, raiseRulesOf, SEED_RAISE_RULES } from '../lib/decisions'
import { cx } from '../lib/cx'
import { useDraft } from '../lib/drafts'
import { plural } from '../lib/format'
import { DEFAULT_QUIET_HOURS, heldHint, parseLimit, QUIET_HOURS_MAX, quietHoursOf } from '../lib/limits'
import { noWayBack, stateLabel, states } from '../lib/workflow'
import { preparedState, type Prepared } from '../lib/prepared'
import { conflictText, omittedOf, projectWords } from '../lib/problem'
import { roleLine, rolesInUse } from '../lib/roles'
import { PreparedChange } from './workflow/PreparedChange'
import { useSubmit } from '../lib/useSubmit'
import { Button, ButtonLink } from '../ui/Button'
import { GROUP_TITLES, memberGroups } from '../ui/picker/groups'
import type { PickerGroup } from '../ui/picker/types'
import { GroupedPicker } from '../ui/picker/Picker'
import { Select } from '../ui/Select'
import { Checkbox, Switch } from '../ui/Check'
import { MarkdownEditor } from '../ui/MarkdownEditor'
import { ApproveByReviewForm } from './config/ApproveByReviewForm'
import { CoordinatorsForm } from './config/CoordinatorsForm'
import { useToast } from '../ui/Toast'
import { Warning } from '../icons'
import { Dialog } from '../ui/Dialog'
import d from '../ui/Dialog.module.css'
import { FitLine } from '../ui/FitLine'
import s from './ConfigCards.module.css'

export interface ConfigCardsProps {
  ws: string
  config: Config
  version: number
  admin: boolean
  /** The card open now, from the page's hash. */
  open?: CardId
  setOpen: (card: CardId | 'json' | undefined) => void
  /** Why no card may save now, such as unsaved edits in the JSON. */
  blocked?: string
  /** focus.now_max, once the focus is read. */
  nowMax?: number
  /** Reads the config again (after a conflict) and returns it. */
  reload: () => Promise<Config | undefined>
  onSaved: (config: Config, version: number) => void
  /** The problems a save met in keys its card does not edit, shown above the cards. */
  setElsewhere: (v: Violation[]) => void
  /** Hears the open card's changes, so Edit as JSON asks before it drops them. */
  onChanges?: (n: number) => void
  /** config.get's agent_rules_default: the rules new workspaces start with, for Use the default agent rules (R408). */
  rulesDefault?: string
  /** A prepared change a refusal carried here, shown in the workflow card for an admin. */
  prepared?: Prepared
  /** The prepared change applied (the config saved and its version) or put away. */
  onPrepared?: (applied?: { config: Config; version: number }) => void
}

const FORMS: readonly CardId[] = ['capacity', 'labels', 'types', 'fields', 'agents', 'coordinators', 'review', 'decisions', 'findings', 'files', 'names']
/** The cards a member who is not an admin opens, read-only. */
const SHOWN: readonly CardId[] = ['agents', 'coordinators', 'review', 'decisions']

export function ConfigCards(p: ConfigCardsProps) {
  // An archived workspace is read-only: no way into the editor (R397).
  const archived = useArchivedHere()
  // The Coordinators line counts the agents its roles name.
  const members = useMembers(p.ws)
  const [dirty, setDirty] = useState(0)
  // A conflict's words, kept here: the card remounts at the version read again.
  const [conflict, setConflict] = useState<{ id: CardId; words: string }>()
  useEffect(() => {
    setDirty(0)
    setConflict((c) => (c?.id === p.open ? c : undefined))
  }, [p.open])
  const { onChanges } = p
  useEffect(() => onChanges?.(dirty), [dirty, onChanges])
  // A card closed by Cancel, Save or Escape: its Edit (a member's Show) takes the focus back (option B's keyboard).
  const [back, setBack] = useState<CardId>()
  useEffect(() => {
    if (!back || p.open === back) return
    document.getElementById(`cfg-${back}`)?.querySelector<HTMLElement>(`[data-testid="cfg-edit-${back}"], [data-testid="cfg-show-${back}"]`)?.focus()
    setBack(undefined)
  }, [back, p.open])
  const close = (id: CardId) => {
    setBack(id)
    p.setOpen(undefined)
  }
  return (
    <div className={s.cards} data-testid="cfg-cards">
      {CARDS.map(({ id, name }) => {
        const summary = summaryOf(id, p.config, { nowMax: p.nowMax, members: members.data?.members ?? undefined })
        if (id === p.open && FORMS.includes(id) && (p.admin || SHOWN.includes(id)))
          return <FormCard key={`${id}:${p.version}`} id={id} name={name} {...p} onDirty={setDirty} onClose={() => close(id)} conflict={conflict?.id === id ? conflict.words : undefined} onConflict={(words) => setConflict({ id, words })} />
        const busy = dirty > 0 && p.open !== undefined
        return (
          <section key={id} className={s.card} id={`cfg-${id}`} aria-labelledby={`cfg-${id}-h`} data-testid={`cfg-card-${id}`}>
            <div className={s.head}>
              <h2 id={`cfg-${id}-h`}>{name}</h2>
              {/* Decisions' line fits the card by width: the longest of its lines the card shows whole. */}
              <FitLine className={s.sum} data-testid={`cfg-sum-${id}`} lines={id === 'decisions' ? decisionsLines(p.config) : [summary]} />
              {id === 'workflow' ? (
                !archived && (
                  <ButtonLink variant="ghost" size="sm" to={`/w/${p.ws}/admin/workflow`} data-testid="cfg-open-editor">
                    Open the editor ↗
                  </ButtonLink>
                )
              ) : p.admin ? (
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={`Edit ${name.toLowerCase()}`}
                  disabled={busy}
                  title={busy ? 'Save or cancel the open card first.' : undefined}
                  onClick={() => p.setOpen(id)}
                  data-testid={`cfg-edit-${id}`}
                >
                  Edit
                </Button>
              ) : SHOWN.includes(id) ? (
                // Anyone else reads these two cards' forms, read-only.
                <Button variant="ghost" size="sm" aria-label={`Show ${name.toLowerCase()}`} onClick={() => p.setOpen(id)} data-testid={`cfg-show-${id}`}>
                  Show
                </Button>
              ) : null}
            </div>
            {id === 'workflow' && p.prepared && p.admin && !archived && (
              <PreparedChange
                ws={p.ws}
                prepared={p.prepared}
                version={p.version}
                onApplied={(config, version) => p.onPrepared?.({ config, version })}
                onDismiss={() => p.onPrepared?.()}
                more={
                  <ButtonLink size="sm" to={`/w/${p.ws}/admin/workflow`} state={preparedState(p.prepared)} data-testid="prepared-editor">
                    Open in the editor
                  </ButtonLink>
                }
              />
            )}
          </section>
        )
      })}
    </div>
  )
}

interface FormProps {
  ws: string
  read: Config
  draft: Config
  setDraft: (c: Config) => void
  /** The card's problems by key and row (problemsByRow). */
  problems: Map<string, Map<number, string[]>>
  /** The card's problems as the server sent them, for a form that places them itself (Fields). */
  violations: readonly Violation[]
  nowMax?: number
  /** Marks a field whose text is not a value, so Save waits. */
  setBad: (key: string, on: boolean) => void
  /** A member who is not an admin: the form reads, and nothing changes. */
  ro: boolean
  /** What the draft lowers of the human-only floor, from config.validate's floor_lowered warnings (R398). */
  floor: readonly Violation[]
  /** config.validate's shape_move_missing warnings for the draft: agents_may_shape on, and no move from idea to to-shape. */
  shape: readonly Violation[]
  /** The rules new workspaces start with, once config.get gives them. */
  rulesDefault?: string
}

/** The cards whose draft config.validate checks as the admin edits, for what it lowers of the floor (R398). */
const FLOOR_CARDS: readonly CardId[] = ['decisions', 'fields', 'findings', 'agents', 'coordinators', 'review']

/**
 * config.validate's floor_lowered warnings for a config, and whether it
 * is valid: Save asks only about a save the server would take, and one it
 * refuses shows its problems as before. shape is its shape_move_missing
 * warnings, shown and never asked about.
 */
export const floorCheck = (ws: string, config: Config) =>
  call(() => api.POST('/v1/workspaces/{ws}/config/validate', { params: { path: { ws } }, body: { config } })).then((r) => ({ valid: r.valid !== false, list: floorOf(r.warnings), shape: shapeOf(r.warnings) }))

/**
 * The amber line under a row that opens something to agents, or at the
 * foot of a card (R398): what agents gain, in plain words.
 */
export function FloorLine({ lines, as = 'p', testid = 'cfg-floor' }: { lines?: readonly string[]; as?: 'p' | 'li'; testid?: string }) {
  if (!lines?.length) return null
  const Tag = as
  return (
    <Tag className={s.floor} role={as === 'p' ? 'note' : undefined} data-testid={testid}>
      <Warning size={14} aria-hidden="true" />
      <span>{projectWords(lines.join(' '))}</span>
    </Tag>
  )
}

/** A card opened: its form, its problems, Cancel and its own Save. */
function FormCard(p: ConfigCardsProps & { id: CardId; name: string; onDirty: (n: number) => void; onClose: () => void; conflict?: string; onConflict: (words: string) => void }) {
  const toast = useToast()
  const [draft, setDraft] = useState<Config>(() => structuredClone(p.config))
  const [mine, setMine] = useState<Violation[]>()
  const [note, setNote] = useState<string>()
  // Fields whose text is not a value: Save waits for them.
  const [bad, setBadSet] = useState<ReadonlySet<string>>(new Set())
  const setBad = useCallback((k: string, on: boolean) => setBadSet((b) => (b.has(k) === on ? b : on ? new Set([...b, k]) : new Set([...b].filter((x) => x !== k)))), [])
  const changes = changeCount(p.id, p.config, draft)
  const { onDirty } = p
  useEffect(() => onDirty(changes), [changes, onDirty])
  // A card with changes is an open draft (R361): leaving the page asks first.
  useDraft(changes > 0 && p.admin)
  useEffect(() => {
    document.getElementById(`cfg-${p.id}`)?.scrollIntoView?.({ block: 'nearest' })
  }, [p.id])
  // Opening moves the focus to the card's first field (option B's keyboard).
  const ref = useRef<HTMLElement>(null)
  useEffect(() => {
    const el = ref.current
    const first = el?.querySelector<HTMLElement>('input:not([disabled]), select:not([disabled]), textarea:not([disabled])') ?? el?.querySelector<HTMLElement>('a[href], button:not([disabled])')
    first?.focus({ preventScroll: true })
  }, [])
  // As the admin edits Decisions, Fields, Findings or Agents, config.validate says
  // what the draft lowers of the floor, 400 ms after the last edit (R398).
  const watch = FLOOR_CARDS.includes(p.id) && p.admin
  const [floor, setFloor] = useState<{ key: string; valid: boolean; list: Violation[]; shape?: Violation[] }>()
  const [asked, setAsked] = useState<Violation[]>()
  useEffect(() => {
    if (!watch || !changes || bad.size) {
      setFloor(undefined)
      return
    }
    const next = withCard(p.config, draft, p.id)
    let gone = false
    const t = setTimeout(() => {
      floorCheck(p.ws, next)
        .then((r) => !gone && setFloor({ key: JSON.stringify(next), ...r }))
        .catch(() => undefined)
    }, 400)
    return () => {
      gone = true
      clearTimeout(t)
    }
  }, [watch, changes, bad.size, draft, p.config, p.id, p.ws])
  // Save asks first when the save lowers the floor, naming each thing
  // agents gain; Save anyway saves (R398).
  const save = useSubmit(async (anyway?: boolean) => {
    const next = withCard(p.config, draft, p.id)
    if (watch && !anyway) {
      const key = JSON.stringify(next)
      const r = floor?.key === key ? floor : await floorCheck(p.ws, next).catch(() => ({ valid: true, list: [] as Violation[] }))
      setFloor({ key, ...r })
      if (r.valid && r.list.length) {
        setAsked(r.list)
        return
      }
    }
    setAsked(undefined)
    setMine(undefined)
    setNote(undefined)
    p.setElsewhere([])
    let saved: number
    try {
      saved = (await call(() => api.PUT('/v1/workspaces/{ws}/config', { params: { path: { ws: p.ws } }, body: { config: next, expected_version: p.version } }))).config_version
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      if (e.problem.code === 'version_conflict') {
        // The card is read again from the config as saved now: the page's
        // new version remounts it with its form as stored.
        p.onConflict(`${conflictText('The config', e.problem)} The card now shows it as saved; nothing was saved.`)
        await p.reload()
        return
      }
      if (e.problem.code !== 'config_invalid') throw e
      let list = e.problem.violations ?? []
      // A refusal cut to its envelope: the dry run lists every problem.
      if (omittedOf(e.problem) > 0)
        list = await call(() => api.POST('/v1/workspaces/{ws}/config/validate', { params: { path: { ws: p.ws } }, body: { config: next } }))
          .then((r) => r.violations ?? list)
          .catch(() => list)
      const split = splitProblems(list, p.id, { read: p.config, draft })
      setMine(split.mine)
      p.setElsewhere(split.elsewhere)
      setNote(`${plural(list.length, 'problem')}; nothing was saved.`)
      return
    }
    invalidate(keys.config(p.ws))
    toast(`${p.name}: saved as config version ${saved}.`, 'success')
    p.onSaved(next, saved)
    p.onClose()
  })
  const problems = problemsByRow(mine ?? [])
  const ro = !p.admin
  const form: FormProps = { ws: p.ws, read: p.config, draft, setDraft, problems, violations: mine ?? [], nowMax: p.nowMax, setBad, ro, floor: changes ? (floor?.list ?? []) : [], shape: changes ? (floor?.shape ?? []) : [], rulesDefault: p.rulesDefault }
  // Escape is Cancel; with changes it asks first, and Keep editing (or Escape again) puts the focus back where it was.
  const [asking, setAsking] = useState(false)
  const from = useRef<Element | null>(null)
  const band = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (asking) band.current?.querySelector('button')?.focus()
  }, [asking])
  const keep = () => {
    setAsking(false)
    if (from.current instanceof HTMLElement) from.current.focus()
  }
  const onKeyDown = (e: KeyboardEvent<HTMLElement>) => {
    // The confirm's own Escape is its Cancel.
    if (e.key !== 'Escape' || e.defaultPrevented || asked) return
    e.preventDefault()
    if (asking) keep()
    else if (changes > 0 && !ro) {
      from.current = document.activeElement
      setAsking(true)
    } else p.onClose()
  }
  return (
    <section ref={ref} className={cx(s.card, s.open)} id={`cfg-${p.id}`} aria-labelledby={`cfg-${p.id}-h`} data-testid={`cfg-card-${p.id}`} data-open="true" onKeyDown={onKeyDown}>
      <div className={s.head}>
        <h2 id={`cfg-${p.id}-h`}>{p.name}</h2>
      </div>
      {p.conflict && (
        <p className={s.notice} role="alert" data-testid="cfg-card-conflict">
          {p.conflict}
        </p>
      )}
      {note && (
        <p className={s.notice} role="alert" data-testid="cfg-card-problems">
          {note}
        </p>
      )}
      <ProblemNotice error={save.error} />
      {p.id === 'capacity' && <CapacityForm {...form} />}
      {p.id === 'labels' && <LabelsForm {...form} />}
      {p.id === 'types' && <TypesForm {...form} />}
      {p.id === 'fields' && <FieldsForm {...form} />}
      {p.id === 'agents' && <AgentsForm {...form} />}
      {p.id === 'coordinators' && <CoordinatorsForm ws={p.ws} read={p.config} draft={draft} setDraft={setDraft} ro={ro} violations={mine ?? []} />}
      {p.id === 'review' && <ApproveByReviewForm ws={p.ws} read={p.config} draft={draft} setDraft={setDraft} ro={ro} violations={mine ?? []} floor={<FloorLine lines={form.floor.map((v) => v.detail ?? v.code)} />} />}
      {p.id === 'decisions' && <DecisionsForm {...form} />}
      {p.id === 'findings' && <FindingsForm {...form} />}
      {p.id === 'files' && <FilesForm {...form} />}
      {p.id === 'names' && <NamesForm {...form} />}
      {p.blocked && !ro && <p className={s.hint}>{p.blocked}</p>}
      {asking ? (
        <div ref={band} className={d.discard} role="alertdialog" aria-labelledby={`cfg-${p.id}-discard`} data-testid="cfg-discard">
          <span id={`cfg-${p.id}-discard`}>Discard your changes?</span>
          <Button onClick={keep}>Keep editing</Button>
          <Button variant="danger" onClick={p.onClose}>
            Discard
          </Button>
        </div>
      ) : (
        <div className={s.foot}>
          <span className={s.left} data-testid="cfg-changes">
            {changes ? plural(changes, 'change') : ''}
          </span>
          <Button onClick={p.onClose} data-testid={ro ? `cfg-close-${p.id}` : 'cfg-cancel'}>
            {ro ? 'Close' : 'Cancel'}
          </Button>
          {!ro && (
            <Button variant="primary" busy={save.busy} disabled={!changes || !!p.blocked || bad.size > 0} onClick={() => void save.run()} aria-haspopup={watch ? 'dialog' : undefined} data-testid="cfg-save">
              Save {p.name.toLowerCase()}
            </Button>
          )}
        </div>
      )}
      {asked && (
        <Dialog
          title={`Save ${p.name.toLowerCase()}?`}
          onClose={() => setAsked(undefined)}
          testid="cfg-floor-confirm"
          footer={
            <>
              <Button onClick={() => setAsked(undefined)} data-testid="cfg-floor-cancel">
                Cancel
              </Button>
              <Button variant="primary" busy={save.busy} onClick={() => void save.run(true)} data-testid="cfg-floor-save">
                Save anyway
              </Button>
            </>
          }
        >
          {asked.map((v, i) => (
            <p key={i} className={s.asked}>
              {projectWords(v.detail)}
            </p>
          ))}
          <p className={s.askedNote}>{floorNote(asked)}</p>
        </Dialog>
      )}
    </section>
  )
}

/** What a key absent from the config reads as, so writing it out is no change. */
const ABSENT: Readonly<Record<string, unknown>> = {
  severities: DEFAULT_SEVERITIES,
  raise_rules: SEED_RAISE_RULES,
  others_may_answer: true,
  answers_need_web: true,
  assign_on_claim: true,
  agents_may_shape: false,
  agents_may_save_docs: false,
  agent_checks: 'warn',
  flow_checks: 'warn',
  claim_moves: false,
  release_moves_back: false,
  'behind_check_after_h.not_moved': 24,
  'timings.quiet_hours': DEFAULT_QUIET_HOURS,
  done_words: [],
  agent_rules: '',
  default_role: DEFAULT_ROLE,
  arc_finished: 'free',
  fold_steps: 'finished',
}

/**
 * The changes a card's draft holds: each name added or removed in a list
 * and one for its order (severities against the default when the config
 * names none); each field or decision kind added, removed or changed; one
 * for each other key, read against its default when absent.
 */
export function changeCount(card: CardId, read: Config, draft: Config): number {
  const a = withCard(read, draft, card) as unknown as Record<string, unknown>
  const b = read as unknown as Record<string, unknown>
  let n = 0
  for (const path of CARD_KEYS[card]) {
    const get = (o: Record<string, unknown>) => path.split('.').reduce<unknown>((v, k) => (v && typeof v === 'object' ? (v as Record<string, unknown>)[k] : undefined), o)
    const x = get(b) ?? ABSENT[path]
    const y = get(a) ?? ABSENT[path]
    // Approve by review: its setting read against its defaults when absent, one change (BAT-249).
    // Coordinators: each name added or removed, and each power whose state changes.
    if (path === 'coordinators') n += coordinatorChanges(read, a as Config)
    else if (path === 'approve_by_review') n += JSON.stringify(abrSettings(read)) === JSON.stringify(abrSettings(a as Config)) ? 0 : 1
    else if (path === 'fields') n += fieldChanges(x as Record<string, unknown>, y as Record<string, unknown>)
    else if (path === 'decision_kinds') n += kindChanges(x as DecisionKind[], y as DecisionKind[])
    else if (Array.isArray(x) || Array.isArray(y)) n += listChanges((x as string[]) ?? [], (y as string[]) ?? [])
    else if (JSON.stringify(x) !== JSON.stringify(y)) n++
  }
  return n
}

/** The words of the problems on a key's row -1 (the key itself). */
const keyErr = (problems: FormProps['problems'], key: string) => problems.get(key)?.get(-1)?.join(' ')

type Fold = 'finished' | 'all_but_active'
const FOLD_LABEL: Record<Fold, string> = { finished: 'Finished steps', all_but_active: 'All but the steps being worked' }
const FOLD_TEXT: Record<Fold, string> = {
  finished: 'A project’s page folds each step with nothing left to do while it is built. Each person may choose otherwise for themselves.',
  all_but_active: 'A project’s page folds every step but one being worked or waiting on the viewer while it is built. Each person may choose otherwise for themselves.',
}

type Finished = 'free' | 'move_up'
const FINISHED_LABEL: Record<Finished, string> = { free: 'Leave its place free', move_up: 'Move up the first project in Next' }
const FINISHED_TEXT: Record<Finished, string> = {
  free: 'A done or dropped project leaves the focus by itself; its place in Now stays free until someone changes the focus.',
  move_up: 'A done or dropped project leaves the focus by itself, and the first project in Next moves up to the end of Now.',
}

/** Capacity (as drawn): Agents at once, a plain field; arcs in Now with a link to Change focus; when an arc finishes; the editor's limits named. */
function CapacityForm(f: FormProps) {
  const stored = f.read.limits?.workspace || 0
  const [text, setText] = useState(stored ? String(stored) : '')
  const typed = parseLimit(text)
  const now = f.draft.limits?.workspace || 0
  const board = useApi(`board.get:${f.ws}`, () => call(() => api.GET('/v1/workspaces/{ws}/board', { params: { path: { ws: f.ws } } })))
  const held = board.data ? (board.data.claims_held ?? 0) : undefined
  const err = Number.isNaN(typed) ? 'A whole number, or empty for no limit.' : keyErr(f.problems, 'limits.workspace')
  const { setBad } = f
  useEffect(() => setBad('agents', Number.isNaN(typed)), [typed, setBad])
  const wasFinished: Finished = f.read.arc_finished ?? 'free'
  const finished: Finished = f.draft.arc_finished ?? 'free'
  const wasFold: Fold = f.read.fold_steps ?? 'finished'
  const fold: Fold = f.draft.fold_steps ?? 'finished'
  return (
    <div className={s.rows}>
      <div className={cx(s.row, now !== stored && s.changed, err && s.bad)}>
        <label className={s.l} htmlFor="cfg-agents">
          Agents at once
        </label>
        <span className={s.c}>
          <input
            id="cfg-agents"
            className={cx(s.input, err && s.inputBad)}
            inputMode="numeric"
            placeholder="No limit"
            value={text}
            aria-invalid={err ? true : undefined}
            aria-describedby={err ? 'cfg-agents-err' : 'cfg-agents-hint'}
            onChange={(e) => {
              setText(e.target.value)
              const n = parseLimit(e.target.value)
              if (!Number.isNaN(n)) {
                const l = { ...(f.draft.limits ?? {}) }
                if (n === undefined) delete l.workspace
                else l.workspace = n
                f.setDraft({ ...f.draft, limits: l })
              }
            }}
            data-testid="cfg-agents"
          />
          {now !== stored && <span className={s.was}>was: {stored || 'no limit'}</span>}
        </span>
        {err ? (
          <span className={s.err} id="cfg-agents-err">
            {err}
          </span>
        ) : (
          <span className={s.hint} id="cfg-agents-hint">
            The most tickets agents hold at once in {f.ws}. {heldHint(held)}
          </span>
        )}
      </div>
      <div className={s.row}>
        <span className={s.l}>Projects in Now, at most</span>
        <span className={s.c}>
          <b data-testid="cfg-now-max">{f.nowMax || 3}</b>
          <Link to={`/w/${f.ws}/arcs/focus`} data-testid="cfg-change-focus">
            Change focus
          </Link>
        </span>
        <span className={s.hint}>Set where Now is planned, with the projects.</span>
      </div>
      <div className={cx(s.row, finished !== wasFinished && s.changed)} data-testid="cfg-arc-finished-row">
        <label className={s.l} htmlFor="cfg-arc-finished">
          When a project finishes
        </label>
        <span className={s.c}>
          <Select
            id="cfg-arc-finished"
            labelOutside
            name="arc_finished"
            value={finished}
            disabled={f.ro}
            options={[
              { value: 'free', label: FINISHED_LABEL.free },
              { value: 'move_up', label: FINISHED_LABEL.move_up },
            ]}
            aria-describedby="cfg-arc-finished-hint"
            onChange={(e) => f.setDraft({ ...f.draft, arc_finished: e.target.value === wasFinished ? f.read.arc_finished : (e.target.value as Finished) })}
            data-testid="cfg-arc-finished"
          />
          {finished !== wasFinished && <span className={s.was}>was: {FINISHED_LABEL[wasFinished].toLowerCase()}</span>}
        </span>
        <span className={s.hint} id="cfg-arc-finished-hint">
          {keyErr(f.problems, 'arc_finished') ?? FINISHED_TEXT[finished]}
        </span>
      </div>
      <div className={cx(s.row, fold !== wasFold && s.changed)} data-testid="cfg-fold-steps-row">
        <label className={s.l} htmlFor="cfg-fold-steps">
          Steps that fold
        </label>
        <span className={s.c}>
          <Select
            id="cfg-fold-steps"
            labelOutside
            name="fold_steps"
            value={fold}
            disabled={f.ro}
            options={[
              { value: 'finished', label: FOLD_LABEL.finished },
              { value: 'all_but_active', label: FOLD_LABEL.all_but_active },
            ]}
            aria-describedby="cfg-fold-steps-hint"
            onChange={(e) => f.setDraft({ ...f.draft, fold_steps: e.target.value === wasFold ? f.read.fold_steps : (e.target.value as Fold) })}
            data-testid="cfg-fold-steps"
          />
          {fold !== wasFold && <span className={s.was}>was: {FOLD_LABEL[wasFold].toLowerCase()}</span>}
        </span>
        <span className={s.hint} id="cfg-fold-steps-hint">
          {keyErr(f.problems, 'fold_steps') ?? FOLD_TEXT[fold]}
        </span>
      </div>
      <p className={s.more}>
        Limits for each role and each agent, and how long a claim lasts:{' '}
        <Link to={`/w/${f.ws}/admin/workflow?tab=limits`} data-testid="cfg-limits-link">
          Limits and timings
        </Link>{' '}
        in the workflow editor.
      </p>
    </div>
  )
}

/** One list of names in a card, its rows kept while the card is open; severities the config names none of start as the default. */
function ListOf(f: FormProps & { k: 'labels' | 'types' | 'priorities' | 'severities'; what: string; addText: string; placeholder: string }) {
  const [rows, setRows] = useState<NameRow[]>(() => rowsOf(f.read[f.k] ?? (f.k === 'severities' ? DEFAULT_SEVERITIES : [])))
  const onRows = (r: NameRow[]) => {
    setRows(r)
    f.setDraft({ ...f.draft, [f.k]: namesOf(r) })
  }
  const err = keyErr(f.problems, f.k)
  return (
    <>
      {err && <p className={s.err}>{err}</p>}
      <NameList what={f.what} rows={rows} onRows={onRows} problems={f.problems.get(f.k)} placeholder={f.placeholder} addText={f.addText} testid={`cfg-${f.k}`} />
    </>
  )
}

function LabelsForm(f: FormProps) {
  return (
    <>
      <p className={s.why}>The labels a ticket may carry, in the order the board’s filter lists them. A ticket may only carry a label listed here.</p>
      <ListOf {...f} k="labels" what="label" placeholder="A new label" addText="Add label" />
    </>
  )
}

/** Types and priorities: two lists in the one card, with the draft passed through so each keeps the other's edits. */
function TypesForm(f: FormProps) {
  return (
    <>
      <h3 className={s.sub}>Types</h3>
      <p className={s.why}>What a ticket may be. The project and design types are named apart, under Names.</p>
      <ListOf {...f} k="types" what="type" placeholder="A new type" addText="Add type" />
      <h3 className={s.sub}>Priorities</h3>
      <p className={s.why}>The priorities a ticket may have, in order, highest first.</p>
      <ListOf {...f} k="priorities" what="priority" placeholder="A new priority" addText="Add priority" />
    </>
  )
}

/** What a field of each type holds, for the types that take no limit here. */
const TYPE_NOTE: Readonly<Record<string, string>> = {
  revision: '7 to 40 hexadecimal characters.',
  url: 'An http or https address.',
  reference: 'A revision, an address, an entry or attachment id, or a tag name.',
}

const WHO = [
  { value: 'anyone', label: 'Anyone' },
  { value: 'people', label: 'Only people' },
]

/** Names typed with commas: each one trimmed, none blank. */
const commaList = (text: string) =>
  text
    .split(',')
    .map((x) => x.trim())
    .filter(Boolean)

/**
 * A kind with its Goes to or Weighs in as picked (R407): each name once,
 * as the server keeps them; emptied, the key goes, unless the kind as read
 * named it empty.
 */
function listed(k: DecisionKind, was: DecisionKind | undefined, key: 'goes_to' | 'weighs_in', picked: readonly string[]): DecisionKind {
  const to = [...new Set(picked)]
  const next: DecisionKind = { ...k }
  if (to.length) next[key] = to
  else if (was && was[key] !== undefined && !was[key]?.length) next[key] = was[key]
  else delete next[key]
  return next
}

/** A text field's max as typed: 1 to the largest, empty for the default, NaN otherwise. */
function parseMax(text: string): number | undefined {
  const t = text.trim()
  if (!t) return undefined
  const n = /^\d+$/.test(t) ? Number(t) : NaN
  return n >= 1 && n <= TEXT_MAX_LIMIT ? n : NaN
}

/**
 * Fields: each definition a row, its name, type, the limit its type takes
 * and who writes it (writable_by); add, edit and remove, a removed row
 * struck through with Undo until the card saves. A removal the server
 * refuses because a state requires the field lands on the field's row,
 * naming the state. Below, the ticket attributes only people change
 * (human_only_fields); a name there the form does not show is kept.
 */
function FieldsForm(f: FormProps) {
  const read = f.read.fields ?? {}
  const defs = f.draft.fields ?? {}
  const [order, setOrder] = useState<string[]>(() => Object.keys(read))
  // Each removed field's definition as it was, for Undo.
  const [gone, setGone] = useState<Record<string, Field>>({})
  // A limit's text as typed, by field and key.
  const [texts, setTexts] = useState<Record<string, string>>({})
  const [typed, setTyped] = useState('')
  const probs = fieldProblems(f.violations, f.read, f.draft)
  // What each field's change lowers of the floor, on its row; human_only_fields under the attributes (R398).
  const fl = floorByRow(f.floor, 'fields.', Object.keys({ ...(f.read.fields ?? {}), ...(f.draft.fields ?? {}) }))
  const setDefs = (next: Record<string, Field>) => f.setDraft({ ...f.draft, fields: next })
  const setDef = (n: string, def: Field) => setDefs({ ...defs, [n]: def })
  const setText = (key: string, text?: string) =>
    setTexts((t) => {
      const next = { ...t }
      if (text === undefined) delete next[key]
      else next[key] = text
      return next
    })
  const name = typed.trim()
  const taken = name !== '' && order.includes(name)
  const add = () => {
    if (!name || taken) return
    setOrder([...order, name])
    setDefs({ ...defs, [name]: { type: 'text' } })
    setTyped('')
  }
  const remove = (n: string) => {
    const { [n]: def, ...rest } = defs
    if (n in read) setGone({ ...gone, [n]: def })
    else setOrder(order.filter((x) => x !== n))
    setDefs(rest)
  }
  const undo = (n: string) => {
    const { [n]: def, ...rest } = gone
    setGone(rest)
    setDefs({ ...defs, [n]: def })
  }
  const maxBad = (n: string) => defs[n]?.type === 'text' && texts[`${n}:max`] !== undefined && Number.isNaN(parseMax(texts[`${n}:max`]))
  const anyBad = order.some(maxBad)
  const { setBad } = f
  useEffect(() => setBad('fields-max', anyBad), [anyBad, setBad])
  const hof = f.draft.human_only_fields ?? []
  const toggle = (a: string) => {
    const was = f.read.human_only_fields ?? []
    // A name read before goes back to its place, so ticking it again is no change.
    const next = hof.includes(a) ? hof.filter((x) => x !== a) : was.includes(a) ? [...was.filter((x) => x === a || hof.includes(x)), ...hof.filter((x) => !was.includes(x))] : [...hof, a]
    f.setDraft({ ...f.draft, human_only_fields: next.length || f.read.human_only_fields ? next : undefined })
  }
  return (
    <>
      <p className={s.why}>
        The fields a ticket may carry: each one’s type, the limit its type takes, and who writes it, anyone or only people (not an agent). Which fields a state requires is set in the workflow editor, under{' '}
        <Link to={`/w/${f.ws}/admin/workflow?tab=fields`} data-testid="cfg-required-link">
          Required fields
        </Link>
        .
      </p>
      {probs.card.length > 0 && <p className={s.err}>{probs.card.join(' ')}</p>}
      <ul className={s.fields} data-testid="cfg-fields">
        <li className={s.fhead} aria-hidden="true">
          <span>Field</span>
          <span>Type</span>
          <span>Limit</span>
          <span>Who writes</span>
          <span />
        </li>
        {order.map((n, i) => {
          const removed = !(n in defs)
          const def = defs[n] ?? gone[n]
          if (!def) return null
          const added = !(n in read)
          const changed = !added && !removed && fieldChanges({ [n]: read[n] }, { [n]: def }) > 0
          const bad = !removed && maxBad(n)
          const errs = [...(bad ? [`A whole number from 1 to ${TEXT_MAX_LIMIT}, or empty for ${TEXT_MAX}.`] : []), ...(probs.byField.get(n) ?? [])]
          const errId = `cfg-field-err-${i}`
          const described = errs.length ? errId : undefined
          const listKey = def.type === 'enum' ? 'values' : def.type === 'table' ? 'columns' : undefined
          const limit =
            def.type === 'text' ? (
              <>
                <input
                  className={cx(s.input, bad && s.inputBad)}
                  inputMode="numeric"
                  aria-label={`Max length of ${n}`}
                  placeholder={String(TEXT_MAX)}
                  value={texts[`${n}:max`] ?? (def.max ? String(def.max) : '')}
                  aria-invalid={bad || undefined}
                  aria-describedby={described}
                  onChange={(e) => {
                    setText(`${n}:max`, e.target.value)
                    const m = parseMax(e.target.value)
                    if (Number.isNaN(m)) return
                    const next: Field = { ...def }
                    if (m === undefined) delete next.max
                    else next.max = m
                    setDef(n, next)
                  }}
                  data-testid={`cfg-field-max-${n}`}
                />
                <span className={s.unit}>characters</span>
              </>
            ) : listKey ? (
              <input
                className={cx(s.input, s.wide)}
                aria-label={`${listKey === 'values' ? 'Allowed values' : 'Columns'} of ${n}`}
                placeholder={`${listKey === 'values' ? 'Values' : 'Columns'}, with commas`}
                value={texts[`${n}:${listKey}`] ?? (def[listKey] ?? []).join(', ')}
                aria-describedby={described}
                onChange={(e) => {
                  setText(`${n}:${listKey}`, e.target.value)
                  setDef(n, { ...def, [listKey]: commaList(e.target.value) })
                }}
                data-testid={`cfg-field-${listKey}-${n}`}
              />
            ) : (
              <span className={s.hint}>{TYPE_NOTE[def.type] ?? ''}</span>
            )
          return (
            <Fragment key={n}>
            <li className={cx(s.frow, (added || changed) && s.changed, removed && s.gone, errs.length > 0 && s.bad)} data-testid="cfg-fields-row" data-name={n} data-bad={errs.length ? 'true' : undefined}>
              <span className={s.fname}>
                <span className={s.fn}>{n}</span>
                {added && <span className={s.tag}>new</span>}
                {removed && <span className={s.tag}>removed when you save</span>}
              </span>
              {removed ? (
                <span className={s.fgone}>{def.type}</span>
              ) : (
                <>
                  <Select
                    className={s.ftype}
                    label={`Type of ${n}`}
                    hideLabel
                    options={(FIELD_TYPES as readonly string[]).includes(def.type) ? [...FIELD_TYPES] : [...FIELD_TYPES, def.type]}
                    value={def.type}
                    aria-describedby={described}
                    onChange={(e) => {
                      for (const k of ['max', 'values', 'columns']) setText(`${n}:${k}`)
                      setDef(n, retype(def, e.target.value, read[n]))
                    }}
                    data-testid={`cfg-field-type-${n}`}
                  />
                  <span className={s.flim}>{limit}</span>
                  <Select
                    className={s.fwho}
                    label={`Who writes ${n}`}
                    hideLabel
                    options={WHO}
                    value={def.writable_by === 'human' ? 'people' : 'anyone'}
                    onChange={(e) => {
                      const next: Field = { ...def }
                      if (e.target.value === 'people') next.writable_by = 'human'
                      else delete next.writable_by
                      setDef(n, next)
                    }}
                    data-testid={`cfg-field-who-${n}`}
                  />
                </>
              )}
              <span className={s.facts}>
                {removed ? (
                  <Button variant="ghost" size="sm" aria-label={`Undo removing ${n}`} onClick={() => undo(n)}>
                    Undo
                  </Button>
                ) : (
                  <Button variant="ghost" size="sm" aria-label={`Remove ${n}`} onClick={() => remove(n)}>
                    Remove
                  </Button>
                )}
              </span>
              {errs.length > 0 && (
                <p className={s.ferr} id={errId}>
                  {errs.join(' ')}
                </p>
              )}
            </li>
            <FloorLine as="li" lines={fl.byRow.get(n)} testid={`cfg-floor-${n}`} />
            </Fragment>
          )
        })}
      </ul>
      <div className={s.fadd}>
        <input
          className={cx(s.input, s.addInput, taken && s.inputBad)}
          value={typed}
          placeholder="A new field"
          aria-label="A new field"
          aria-invalid={taken || undefined}
          aria-describedby={taken ? 'cfg-fields-taken' : undefined}
          onChange={(e) => setTyped(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault()
              add()
            }
          }}
          data-testid="cfg-fields-new"
        />
        <Button onClick={add} disabled={!name || taken} data-testid="cfg-fields-add">
          Add field
        </Button>
        {taken && (
          <span className={s.err} id="cfg-fields-taken">
            There is a field named “{name}” already.
          </span>
        )}
      </div>
      <h3 className={s.sub}>Only people change</h3>
      <p className={s.why}>The ticket attributes that, once a ticket is made, only people change.</p>
      <div className={s.attrs} data-testid="cfg-attrs">
        {ATTRIBUTES.map((a) => (
          <Checkbox key={a} label={a} checked={hof.includes(a)} onChange={() => toggle(a)} data-testid={`cfg-attr-${a}`} />
        ))}
      </div>
      {probs.attrs.length > 0 && <p className={s.err}>{probs.attrs.join(' ')}</p>}
      <FloorLine lines={fl.rest.map((v) => v.detail ?? v.code)} />
    </>
  )
}

/** Findings: the severities, most severe first, and the roles that may decline a finding besides its author and people. */
function FindingsForm(f: FormProps) {
  // Bare role labels, as the config keeps them; the picker's values are role:<label>.
  const [labels, setLabels] = useState<string[]>(() => f.read.grants?.finding_decline ?? [])
  const onChange = (vs: string[]) => {
    const next = vs.map((v) => v.replace(/^role:/, ''))
    setLabels(next)
    f.setDraft({ ...f.draft, grants: { ...(f.draft.grants ?? {}), finding_decline: next.length ? next : undefined } })
  }
  // The roles in use (held, or named in the config) and those chosen now, so a role no one holds stays listed.
  const members = useMembers(f.ws)
  const inUse = rolesInUse(f.read, members.data?.members ?? [])
  const fresh = labels.filter((l) => !inUse.some((r) => r.role === l)).map((role) => ({ role, does: [], holders: [] }))
  const roles: PickerGroup[] = [{ kind: 'roles', title: GROUP_TITLES.roles, options: [...inUse, ...fresh].map((r) => ({ value: `role:${r.role}`, label: r.role, detail: roleLine(r) })) }]
  // The server names a refused role by its place among those sent: the picker's error says which.
  const rowsErr = [...(f.problems.get('grants.finding_decline') ?? [])].filter(([i]) => i >= 0).map(([i, ps]) => (labels[i] !== undefined ? `“${labels[i]}”: ${ps.join(' ')}` : ps.join(' ')))
  const err = [keyErr(f.problems, 'grants.finding_decline'), ...rowsErr].filter(Boolean).join(' ') || undefined
  return (
    <>
      <h3 className={s.sub}>Severities</h3>
      <p className={s.why}>How serious a finding is, most severe first. A move that waits for no open findings names some of these.</p>
      <ListOf {...f} k="severities" what="severity" placeholder="A new severity" addText="Add severity" />
      <h3 className={s.sub}>Who may decline a finding</h3>
      <p className={s.why}>A finding’s author and people may always decline it. Holders of the roles listed here may too; with none listed, no one else may.</p>
      <GroupedPicker
        label="Who may decline a finding"
        hideLabel
        groups={roles}
        multi
        value={labels.map((l) => `role:${l}`)}
        onChange={onChange}
        offer={(q) => (roles[0].options.some((o) => o.label === q) ? undefined : { value: `role:${q}`, label: `Use “${q}”`, detail: 'no member holds it yet' })}
        placeholder="Search roles, or type a new one"
        empty="No role"
        error={err}
        disabled={f.ro}
        testid="cfg-decline"
      />
      <FloorLine lines={f.floor.map((v) => v.detail ?? v.code)} />
    </>
  )
}

/** Files and templates: the files quota, unlinted files, and who edits templates. */
function FilesForm(f: FormProps) {
  const stored = f.read.attachments?.quota_bytes
  const [text, setText] = useState(quotaText(stored))
  const typed = parseQuota(text)
  const quotaErr = Number.isNaN(typed) ? 'A number of GiB, or empty for 10 GiB.' : keyErr(f.problems, 'attachments.quota_bytes')
  const { setBad } = f
  useEffect(() => setBad('quota', Number.isNaN(typed)), [typed, setBad])
  const attach = (patch: Partial<NonNullable<Config['attachments']>>) => {
    const a = { ...(f.draft.attachments ?? {}), ...patch }
    for (const k of Object.keys(a) as (keyof typeof a)[]) if (a[k] === undefined) delete a[k]
    f.setDraft({ ...f.draft, attachments: a })
  }
  const unlinted = !!f.draft.attachments?.unlinted_binaries
  const editors = f.draft.templates?.editors === 'admins' ? 'admins' : 'members'
  const changedQuota = (f.draft.attachments?.quota_bytes ?? DEFAULT_QUOTA) !== (stored ?? DEFAULT_QUOTA)
  const st = useApi(`workspace.storage:${f.ws}`, () => call(() => api.GET('/v1/workspaces/{ws}/storage', { params: { path: { ws: f.ws } } })))
  return (
    <div className={s.rows}>
      <div className={cx(s.row, changedQuota && s.changed, quotaErr && s.bad)}>
        <label className={s.l} htmlFor="cfg-quota">
          Files, at most
        </label>
        <span className={s.c}>
          <input
            id="cfg-quota"
            className={cx(s.input, quotaErr && s.inputBad)}
            inputMode="decimal"
            placeholder="10"
            value={text}
            aria-invalid={quotaErr ? true : undefined}
            aria-describedby={quotaErr ? 'cfg-quota-err' : 'cfg-quota-hint'}
            onChange={(e) => {
              setText(e.target.value)
              const n = parseQuota(e.target.value)
              if (!Number.isNaN(n)) attach({ quota_bytes: e.target.value.trim() === quotaText(stored) ? stored : n })
            }}
            data-testid="cfg-quota"
          />
          <span className={s.unit}>GiB</span>
          {changedQuota && <span className={s.was}>was: {quotaWords(stored ?? DEFAULT_QUOTA)}</span>}
        </span>
        {quotaErr ? (
          <span className={s.err} id="cfg-quota-err">
            {quotaErr}
          </span>
        ) : (
          <span className={s.hint} id="cfg-quota-hint">
            The most the workspace’s files take, each set of identical bytes once. Empty: 10 GiB.
            {st.data ? ` ${st.data.stored_bytes ? binaryWords(st.data.stored_bytes) : 'Nothing'} stored now.` : ''}
          </span>
        )}
      </div>
      <div className={cx(s.row, unlinted !== !!f.read.attachments?.unlinted_binaries && s.changed)}>
        <span className={s.l} id="cfg-unlinted-l">
          Unlinted files
        </span>
        <span className={s.c}>
          <Switch checked={unlinted} stateWord aria-labelledby="cfg-unlinted-l" aria-describedby="cfg-unlinted-hint" onChange={() => attach({ unlinted_binaries: unlinted ? undefined : true })} data-testid="cfg-unlinted" />
        </span>
        <span className={s.hint} id="cfg-unlinted-hint">
          {unlinted ? 'A file the lint cannot read is accepted, marked not linted.' : 'A file the lint cannot read is refused.'}
          {keyErr(f.problems, 'attachments.unlinted_binaries') ? ` ${keyErr(f.problems, 'attachments.unlinted_binaries')}` : ''}
        </span>
      </div>
      <div className={cx(s.row, editors !== (f.read.templates?.editors === 'admins' ? 'admins' : 'members') && s.changed)}>
        <label className={s.l} htmlFor="cfg-editors">
          Who edits templates
        </label>
        <span className={s.c}>
          <Select
            id="cfg-editors"
            labelOutside
            options={[
              { value: 'members', label: 'Members' },
              { value: 'admins', label: 'Admins only' },
            ]}
            value={editors}
            onChange={(e) => {
              const t = { ...(f.draft.templates ?? {}) }
              if (e.target.value === 'admins') t.editors = 'admins'
              else delete t.editors
              f.setDraft({ ...f.draft, templates: t })
            }}
            data-testid="cfg-editors"
          />
        </span>
        <span className={keyErr(f.problems, 'templates.editors') ? s.err : s.hint}>
          {keyErr(f.problems, 'templates.editors') ?? 'Who edits, activates and retires templates: members with write access, or admins alone.'}
        </span>
      </div>
    </div>
  )
}

/** Names: the arc and design types' names. */
function NamesForm(f: FormProps) {
  const one = (key: 'arc_type' | 'design_type', label: string, fallback: string, hint: string) => {
    const err = keyErr(f.problems, key)
    const value = f.draft[key] ?? ''
    return (
      <div className={cx(s.row, value !== (f.read[key] ?? '') && s.changed, err && s.bad)}>
        <label className={s.l} htmlFor={`cfg-${key}`}>
          {label}
        </label>
        <span className={s.c}>
          <input
            id={`cfg-${key}`}
            className={cx(s.input, err && s.inputBad)}
            placeholder={fallback}
            value={value}
            aria-invalid={err ? true : undefined}
            aria-describedby={`cfg-${key}-hint`}
            onChange={(e) => {
              const next = { ...f.draft }
              if (e.target.value.trim()) next[key] = e.target.value
              else delete next[key]
              f.setDraft(next)
            }}
            data-testid={`cfg-${key}`}
          />
          {value !== (f.read[key] ?? '') && <span className={s.was}>was: {f.read[key] || fallback}</span>}
        </span>
        <span className={err ? s.err : s.hint} id={`cfg-${key}-hint`}>
          {err ?? hint}
        </span>
      </div>
    )
  }
  return (
    <div className={s.rows}>
      {one('arc_type', 'Projects are called', 'arc', 'The project type’s name; none of the ticket types. Empty: arc.')}
      {one('design_type', 'Designs are called', 'design', 'The design type’s name; a document is a ticket of it. Empty: design.')}
    </div>
  )
}

/** A switch that is on when its key is absent: its row, or for a member its state in words. */
function SwitchRow(p: { ws: string; id: string; label: string; on: boolean; changed: boolean; onText: string; offText: string; err?: string; ro: boolean; onToggle: () => void }) {
  const why = useReadOnlyWhy(p.ws, 'it')
  return (
    <div className={cx(s.row, p.changed && s.changed, p.err && s.bad)} data-testid={p.id} data-on={p.on ? 'true' : 'false'}>
      <span className={s.l} id={`${p.id}-l`}>
        {p.ro ? `${p.label}: ${p.on ? 'on' : 'off'}` : p.label}
      </span>
      <span className={s.c}>{!p.ro && <Switch checked={p.on} stateWord aria-labelledby={`${p.id}-l`} aria-describedby={`${p.id}-hint`} onChange={p.onToggle} data-testid={`${p.id}-switch`} />}</span>
      <span className={p.err ? s.err : s.hint} id={`${p.id}-hint`}>
        {p.err ?? (p.on ? p.onText : p.offText)}
        {p.ro && !p.err ? ` ${why}` : ''}
      </span>
    </div>
  )
}

/** A switch's next value: false when turned off; on, true, or absent again when the config read had it absent. */
const switched = (on: boolean, read: boolean | undefined) => (on ? (read === undefined ? undefined : true) : false)

type Checks = 'warn' | 'refuse'
const CHECKS_TEXT: Readonly<Record<Checks, string>> = {
  warn: 'An agent’s note, hand-off or summary that asks a person, a decision that leaves out its pictures, a project step whose Done when names a pull request, and a step or ticket that names an issue in another tracker are kept with a warning that gives the fix.',
  refuse: 'An agent’s note, hand-off or summary that asks a person, a decision that leaves out its pictures, a project step whose Done when names a pull request, and a step or ticket that names an issue in another tracker are refused with the same fix; nothing is stored.',
}

/** Agents and claims: the agent rules (Markdown, at most 2,000 characters), the agent checks, and assign on claim. */
function AgentsForm(f: FormProps) {
  const rules = f.draft.agent_rules ?? ''
  const n = [...rules].length
  const over = n > AGENT_RULES_MAX
  const { setBad } = f
  useEffect(() => setBad('agent_rules', over), [over, setBad])
  const checks: Checks = f.draft.agent_checks ?? 'warn'
  const assign = f.draft.assign_on_claim !== false
  const shape = f.draft.agents_may_shape === true
  const saves = f.draft.agents_may_save_docs === true
  const count = (x: number) => x.toLocaleString('en-GB')
  const why = useReadOnlyWhy(f.ws, 'them')
  const role = f.draft.default_role ?? ''
  const wasRole = f.read.default_role ?? DEFAULT_ROLE
  const roleErr = keyErr(f.problems, 'default_role')
  return (
    <>
      <div className={s.rows}>
        <div className={cx(s.row, (role || DEFAULT_ROLE) !== wasRole && s.changed, roleErr && s.bad)}>
          <label className={s.l} htmlFor="cfg-default-role">
            Default role for new agents
          </label>
          <span className={s.c}>
            <input
              id="cfg-default-role"
              className={cx(s.input, roleErr && s.inputBad)}
              placeholder={DEFAULT_ROLE}
              value={role}
              readOnly={f.ro}
              aria-invalid={roleErr ? true : undefined}
              aria-describedby={roleErr ? 'cfg-default-role-err' : 'cfg-default-role-hint'}
              onChange={(e) => f.setDraft({ ...f.draft, default_role: e.target.value === '' && f.read.default_role === undefined ? undefined : e.target.value })}
              data-testid="cfg-default-role"
            />
            {(role || DEFAULT_ROLE) !== wasRole && <span className={s.was}>was: {wasRole}</span>}
          </span>
          {roleErr ? (
            <span className={s.err} id="cfg-default-role-err">
              {roleErr}
            </span>
          ) : (
            <span className={s.hint} id="cfg-default-role-hint">
              The role an agent asking to join {f.ws} gets when it names none; the person approving sees it and may pick another. Add agent starts on it. {DEFAULT_ROLE} when empty.
            </span>
          )}
        </div>
      </div>
      <p className={s.why}>
        Agents get these rules when a session starts, in Markdown; people read them here. New workspaces start with rules on asking a person (a question or a decision, never a note) and on writing a decision: its question, its context, each option’s own pictures and a recommendation.
      </p>
      <MarkdownEditor
        apiField="config.change config.agent_rules"
        label="Rules for agents (Markdown)"
        name="agent_rules"
        value={rules}
        onChange={(t) => f.setDraft({ ...f.draft, agent_rules: t === '' && f.read.agent_rules === undefined ? undefined : t })}
        readOnly={f.ro}
        rows={8}
        variant="block"
        error={over ? `${count(n)} characters; at most ${count(AGENT_RULES_MAX)}.` : keyErr(f.problems, 'agent_rules')}
        hint={f.ro ? why : `${count(n)} of ${count(AGENT_RULES_MAX)} characters.`}
        testId="agent-rules-text"
        footer={
          !f.ro && f.rulesDefault !== undefined ? (
            <div className={s.rulesDefault}>
              <Button size="sm" onClick={() => f.setDraft({ ...f.draft, agent_rules: f.rulesDefault })} data-testid="agent-rules-default">
                Use the default agent rules
              </Button>
              <span className={s.hint}>Fills in the rules new workspaces start with; you can edit them before you save.</span>
            </div>
          ) : undefined
        }
      />
      <Select
        label="Agent checks"
        name="agent_checks"
        value={checks}
        onChange={(e) => f.setDraft({ ...f.draft, agent_checks: e.target.value === (f.read.agent_checks ?? 'warn') ? f.read.agent_checks : (e.target.value as Checks) })}
        disabled={f.ro}
        options={[
          { value: 'warn', label: 'Warn' },
          { value: 'refuse', label: 'Refuse' },
        ]}
        hint={keyErr(f.problems, 'agent_checks') ?? CHECKS_TEXT[checks]}
        data-testid="agent-checks"
      />
      <div className={s.rows}>
        <SwitchRow
          ws={f.ws}
          id="assign-on-claim"
          label="Assign on claim"
          on={assign}
          changed={assign !== (f.read.assign_on_claim !== false)}
          onText="A claim on a ticket with no assignee makes the claimer its assignee, and the ticket’s history says the claim did. An agent’s claim assigns no one while assignees are a human-only field."
          offText="A claim leaves a ticket’s assignees as they are; people and agents assign tickets themselves."
          err={keyErr(f.problems, 'assign_on_claim')}
          ro={f.ro}
          onToggle={() => f.setDraft({ ...f.draft, assign_on_claim: switched(!assign, f.read.assign_on_claim) })}
        />
        {/* Off when absent, so switching it back off over an absent value writes nothing (BAT-D32). */}
        <SwitchRow
          ws={f.ws}
          id="agents-may-shape"
          label="Agents shape projects"
          on={shape}
          changed={shape !== (f.read.agents_may_shape === true)}
          onText="Agents with the projects permission at Edit, or Edit and approve, move a project from Idea to To shape themselves, and its history names the agent and when. No other move only people make opens to agents."
          offText="Only people move a project from Idea to To shape; an agent proposes the move for a person to approve."
          err={keyErr(f.problems, 'agents_may_shape')}
          ro={f.ro}
          onToggle={() => f.setDraft({ ...f.draft, agents_may_shape: !shape ? true : f.read.agents_may_shape === undefined ? undefined : false })}
        />
        {/* Off when absent, as Agents shape projects is (BAT-D118). */}
        <SwitchRow
          ws={f.ws}
          id="agents-may-save-docs"
          label="Agents may save changes to documents"
          on={saves}
          changed={saves !== (f.read.agents_may_save_docs === true)}
          onText="An agent’s change is saved at once. The document’s history names the agent, and a person who can write can restore an earlier version."
          offText="An agent’s change waits for someone to approve it. On, it is saved at once, and a person who can write can restore an earlier version."
          err={keyErr(f.problems, 'agents_may_save_docs')}
          ro={f.ro}
          onToggle={() => f.setDraft({ ...f.draft, agents_may_save_docs: !saves ? true : f.read.agents_may_save_docs === undefined ? undefined : false })}
        />
      </div>
      {/* Shape this is found by the arc workflow's state names idea and to-shape. */}
      <FloorLine lines={f.shape.length ? ['The project workflow has no move from idea to to-shape, the one move this switch opens to agents, so it opens none.'] : undefined} testid="cfg-shape-missing" />
      <FlowRows {...f} />
    </>
  )
}

type Flow = 'warn' | 'off'
const FLOW_TEXT: Readonly<Record<Flow, string>> = {
  warn: 'An agent’s note, summary edit or picture on a ticket it has not claimed, in Backlog or Ready, is kept with a warning that tells it to claim the ticket if it is working on it; a note or hand-off that says the work is done on a ticket not yet in review is kept with a warning that names the move to review. Answers, questions, decisions and notes that mention someone pass quietly.',
  off: 'Agents get neither warning, and no ticket reads Not moved for either.',
}
/** Baton's own words that say work is done, as the server's DoneWordsSeed. */
const DONE_WORDS_SEED = 'installed, merged, fixed in, shipped, deployed'
/** Hours as a field shows them; '' when absent. */
const hoursOf = (h: number | undefined) => (h === undefined ? '' : String(h))
/** A whole number of hours from min to max, undefined when empty, NaN otherwise. */
function parseWholeHours(text: string, min = 1, max = 720): number | undefined {
  const t = text.trim()
  if (!t) return undefined
  const n = /^\d+$/.test(t) ? Number(t) : NaN
  return n >= min && n <= max ? n : NaN
}

/** Names as a sentence joins them: "In progress", "In progress and Testing", "A, B and C". */
const joined = (xs: readonly string[], word = 'and') => (xs.length < 2 ? (xs[0] ?? '') : `${xs.slice(0, -1).join(', ')} ${word} ${xs[xs.length - 1]}`)

/**
 * How long a quiet ticket waits (BAT-D121, timings.quiet_hours), beside
 * Release moves back; and, in a workflow with an active state it has no way
 * back from, what happens there and the move that is missing.
 */
function QuietRow(f: FormProps) {
  const [text, setText] = useState(hoursOf(f.draft.timings?.quiet_hours))
  const typed = parseWholeHours(text, 0, QUIET_HOURS_MAX)
  const bad = Number.isNaN(typed)
  const { setBad } = f
  useEffect(() => setBad('timings.quiet_hours', bad), [bad, setBad])
  function change(t: string) {
    setText(t)
    const n = parseWholeHours(t, 0, QUIET_HOURS_MAX)
    if (Number.isNaN(n)) return
    const next = { ...f.draft.timings, quiet_hours: n }
    if (n === undefined) delete next.quiet_hours
    f.setDraft({ ...f.draft, timings: Object.keys(next).length ? next : undefined })
  }
  const err = keyErr(f.problems, 'timings.quiet_hours') ?? (bad ? `A whole number of hours, from 0 to ${QUIET_HOURS_MAX}.` : undefined)
  const [was, now] = [quietHoursOf(f.read), typed ?? DEFAULT_QUIET_HOURS]
  const name = (key: string) => stateLabel(f.draft, key)
  const ready = joined(states(f.draft).filter((st) => st.category === 'ready').map((st) => name(st.name)), 'or') || 'a ready state'
  const lines = noWayBack(f.draft).map(({ from, roles }) =>
    roles.length
      ? `From ${joined(from.map(name), 'or')}, only an agent in the role ${joined(roles, 'or')} may move a ticket to ${ready} by itself.`
      : `The workflow has no move from ${joined(from.map(name), 'or')} to ${ready} that an agent may make by itself, with no reason to give.`,
  )
  return (
    <>
      <div className={cx(s.row, now !== was && s.changed, err && s.bad)} data-testid="cfg-quiet-row">
        <label className={s.l} htmlFor="cfg-quiet-hours">
          Quiet ticket waits (hours)
        </label>
        <span className={s.c}>
          <input id="cfg-quiet-hours" className={cx(s.input, err && s.inputBad)} inputMode="numeric" placeholder={String(DEFAULT_QUIET_HOURS)} value={text} readOnly={f.ro} aria-invalid={err ? true : undefined} aria-describedby="cfg-quiet-hours-hint" onChange={(e) => change(e.target.value)} data-testid="cfg-quiet-hours" />
          {now !== was && !bad && <span className={s.was}>was: {was}</span>}
        </span>
        <span className={err ? s.err : s.hint} id="cfg-quiet-hours-hint">
          {err ??
            `How long a ticket stays where it is after its holder’s claim runs out, before it goes back to ${ready}; anyone may take it meanwhile, and what the holder writes on it starts the hours again. From 0 to ${QUIET_HOURS_MAX}: 0 sends it back at once. ${DEFAULT_QUIET_HOURS} when empty. The same hours hold for a project being shaped.`}
        </span>
      </div>
      {lines.length > 0 && (
        <p className={s.floor} role="note" data-testid="cfg-quiet-stays">
          <Warning size={14} aria-hidden="true" />
          <span>
            {lines.join(' ')} A quiet ticket that cannot go back stays there, and when its hours end the person who answers for its agent is asked to look at it.{' '}
            <Link to={`/w/${f.ws}/admin/workflow?tab=moves`} data-testid="cfg-quiet-moves">
              {f.ro ? 'See the workflow’s moves' : 'Add the move'}
            </Link>
          </span>
        </p>
      )}
    </>
  )
}

/**
 * How agents move tickets (BAT-D50 B): the flow checks, claim moves,
 * release moves back, the hours before a Not moved ticket's Check row and
 * the workspace's own done words. An admin edits them; a member reads them.
 */
function FlowRows(f: FormProps) {
  const flow: Flow = f.draft.flow_checks ?? 'warn'
  const claim = f.draft.claim_moves === true
  const release = f.draft.release_moves_back === true
  const after = f.draft.behind_check_after_h
  const [notMoved, setNotMoved] = useState(hoursOf(after?.not_moved))
  const [saidDone, setSaidDone] = useState(hoursOf(after?.said_done))
  const [words, setWords] = useState((f.draft.done_words ?? []).join(', '))
  const bad = [notMoved, saidDone].some((t) => Number.isNaN(parseWholeHours(t)))
  const { setBad } = f
  useEffect(() => setBad('behind_check_after_h', bad), [bad, setBad])
  function hours(key: 'not_moved' | 'said_done', text: string) {
    ;(key === 'not_moved' ? setNotMoved : setSaidDone)(text)
    const n = parseWholeHours(text)
    if (Number.isNaN(n)) return
    const next = { ...f.draft.behind_check_after_h, [key]: n }
    if (n === undefined) delete next[key]
    f.setDraft({ ...f.draft, behind_check_after_h: Object.keys(next).length ? next : undefined })
  }
  function doneWords(text: string) {
    setWords(text)
    const list = text
      .split(',')
      .map((w) => w.trim())
      .filter(Boolean)
    f.setDraft({ ...f.draft, done_words: list.length ? list : undefined })
  }
  // absent is what an empty box reads as: undefined is off, no Check row.
  const hourRow = (key: 'not_moved' | 'said_done', label: string, text: string, absent: number | undefined, hint: string) => {
    const id = `cfg-check-after-${key.replace('_', '-')}`
    const err = keyErr(f.problems, `behind_check_after_h.${key}`) ?? (Number.isNaN(parseWholeHours(text)) ? 'A whole number of hours, from 1 to 720.' : undefined)
    const was = f.read.behind_check_after_h?.[key] ?? absent
    const now = parseWholeHours(text) ?? absent
    return (
      <div className={cx(s.row, now !== was && s.changed, err && s.bad)}>
        <label className={s.l} htmlFor={id}>
          {label}
        </label>
        <span className={s.c}>
          <input id={id} className={cx(s.input, err && s.inputBad)} inputMode="numeric" placeholder={absent === undefined ? 'Off' : String(absent)} value={text} readOnly={f.ro} aria-invalid={err ? true : undefined} aria-describedby={`${id}-hint`} onChange={(e) => hours(key, e.target.value)} data-testid={id} />
          {now !== was && !Number.isNaN(now) && <span className={s.was}>was: {was ?? 'off'}</span>}
        </span>
        <span className={err ? s.err : s.hint} id={`${id}-hint`}>
          {err ?? hint}
        </span>
      </div>
    )
  }
  const wordsErr = keyErr(f.problems, 'done_words')
  return (
    <>
      <Select
        label="Flow checks"
        name="flow_checks"
        value={flow}
        onChange={(e) => f.setDraft({ ...f.draft, flow_checks: e.target.value === (f.read.flow_checks ?? 'warn') ? f.read.flow_checks : (e.target.value as Flow) })}
        disabled={f.ro}
        options={[
          { value: 'warn', label: 'Warn' },
          { value: 'off', label: 'Off' },
        ]}
        hint={keyErr(f.problems, 'flow_checks') ?? FLOW_TEXT[flow]}
        data-testid="flow-checks"
      />
      <div className={s.rows}>
        {/* Both are off when absent, so switching one back off over an absent value writes nothing. */}
        <SwitchRow
          ws={f.ws}
          id="claim-moves"
          label="Claim moves"
          on={claim}
          changed={claim !== (f.read.claim_moves === true)}
          onText="An agent’s claim on a ticket in Backlog or Ready moves it into In progress, through Ready from Backlog, when the claim names no move; a move the workflow refuses is left out and the claim kept, with a warning saying why."
          offText="A claim moves nothing unless it names a move; the agent moves the ticket itself."
          err={keyErr(f.problems, 'claim_moves')}
          ro={f.ro}
          onToggle={() => f.setDraft({ ...f.draft, claim_moves: !claim ? true : f.read.claim_moves === undefined ? undefined : false })}
        />
        <SwitchRow
          ws={f.ws}
          id="release-moves-back"
          label="Release moves back"
          on={release}
          changed={release !== (f.read.release_moves_back === true)}
          onText="An agent’s release from In progress, after its hand-off, moves the ticket back to Ready by a move the agent may take, as a lapsed claim does, and the agent stops being its assignee when its own claim assigned it."
          offText="A release leaves the ticket where it is, with a warning to the agent when it is still in progress."
          err={keyErr(f.problems, 'release_moves_back')}
          ro={f.ro}
          onToggle={() => f.setDraft({ ...f.draft, release_moves_back: !release ? true : f.read.release_moves_back === undefined ? undefined : false })}
        />
        <QuietRow {...f} />
        {hourRow('not_moved', 'Check after, Not moved (hours)', notMoved, 24, 'How long a ticket stays Not moved before the person responsible for its agent gets a Check row. 24 when empty.')}
        {hourRow('said_done', 'Check after, said done (hours)', saidDone, undefined, 'How long a ticket its agent said is done stays out of review before that person gets a Check row with Move it… and Not done. Off when empty: the agent is still warned.')}
        <div className={cx(s.row, words.trim() !== (f.read.done_words ?? []).join(', ') && s.changed, wordsErr && s.bad)}>
          <label className={s.l} htmlFor="cfg-done-words">
            Done words
          </label>
          <span className={s.c}>
            <input id="cfg-done-words" className={cx(s.input, wordsErr && s.inputBad)} placeholder="released, in production" value={words} readOnly={f.ro} aria-invalid={wordsErr ? true : undefined} aria-describedby="cfg-done-words-hint" onChange={(e) => doneWords(e.target.value)} data-testid="cfg-done-words" />
          </span>
          <span className={wordsErr ? s.err : s.hint} id="cfg-done-words-hint">
            {wordsErr ?? `The workspace’s own words that say work is done in an agent’s note or hand-off, separated by commas, at most 20; with Baton’s own: ${DONE_WORDS_SEED}.`}
          </span>
        </div>
      </div>
    </>
  )
}

type Who = 'people' | 'agents' | 'any'
const WHO_ANSWERS: { value: Who; label: string }[] = [
  { value: 'people', label: 'People only' },
  { value: 'agents', label: 'People, and agents with a role' },
  { value: 'any', label: 'People, and any agent' },
]
const RATIFICATION = [
  { value: 'none', label: 'None' },
  { value: 'on_request', label: 'On request' },
  { value: 'required', label: 'Required' },
]
/** Who answers a kind, from its answerable_by: any agent, agents with a role, or people only. */
const whoOf = (k: DecisionKind): Who => ((k.answerable_by ?? []).includes('any') ? 'any' : (k.answerable_by ?? []).some((a) => a.startsWith('role:')) ? 'agents' : 'people')
const agentRolesOf = (k: DecisionKind) => (k.answerable_by ?? []).filter((a) => a.startsWith('role:')).map((a) => a.slice(5))
/** A deadline in hours as its field shows it; '' for none. */
const hoursText = (secs: number | undefined) => (secs ? String(Math.round((secs / 3600) * 1000) / 1000) : '')
/** The deadline field's seconds: undefined when empty, NaN when not a number of hours. */
function parseHours(text: string): number | undefined {
  const t = text.trim()
  if (!t) return undefined
  if (!/^\d+(\.\d+)?$/.test(t)) return NaN
  return Math.round(Number(t) * 3600)
}

/**
 * Decisions: each kind a row (who answers it, the role a person needs,
 * delegable, its earliest deadline, its ratification), added and removed;
 * the kinds agents may raise and the kind their other requests take; and
 * the two switches. A kind's keys the row does not show are kept.
 */
function DecisionsForm(f: FormProps) {
  const readKinds = kindsOf(f.read)
  const readOf = new Map(readKinds.map((k) => [k.name, k]))
  // A list emptied here stays empty, each row marked removed; a list read empty is the seed.
  const kinds = f.draft.decision_kinds && (f.draft.decision_kinds.length > 0 || (f.read.decision_kinds?.length ?? 0) > 0) ? f.draft.decision_kinds : readKinds
  const byName = new Map(kinds.map((k) => [k.name, k]))
  const [order, setOrder] = useState<string[]>(() => readKinds.map((k) => k.name))
  // Each removed kind as it was, for Undo; the text as typed and a chosen "who answers", by kind.
  const [gone, setGone] = useState<Record<string, DecisionKind>>({})
  const [texts, setTexts] = useState<Record<string, string>>({})
  const [modes, setModes] = useState<Record<string, Who>>({})
  // Where each removed kind stood among the kinds agents may raise, so Undo puts it back in its place.
  const [raisedAt, setRaisedAt] = useState<Record<string, number>>({})
  const [typed, setTyped] = useState('')
  const probs = kindProblems(f.violations, f.read, f.draft)
  // What each kind's change lowers of the floor, on its row; the switches' at the foot (R398).
  const fl = floorByRow(f.floor, 'decision_kinds.', [...kindsOf(f.read), ...(f.draft.decision_kinds ?? [])].map((k) => k.name))
  const setKinds = (next: DecisionKind[]) => f.setDraft({ ...f.draft, decision_kinds: next })
  const setKind = (k: DecisionKind) => setKinds(kinds.map((x) => (x.name === k.name ? k : x)))
  const setText = (key: string, text: string) => setTexts((t) => ({ ...t, [key]: text }))
  // Goes to and Weighs in name people and the roles a member who can write holds, never an agent (R407, BAT-226).
  const members = useMembers(f.ws)
  const whom = memberGroups(members.data?.members ?? [], { kinds: ['people', 'roles'], canHold: (m) => m.access !== 'viewer' })
  const name = typed.trim()
  const taken = name !== '' && order.includes(name)
  const add = () => {
    if (!name || taken) return
    setOrder([...order, name])
    setKinds([...kinds, { name, answerable_by: ['human'] }])
    setTyped('')
  }
  // A kind removed is no kind agents may raise: it leaves raise rules written
  // out (the server refuses a name there that is no kind), and Undo puts it back.
  const remove = (n: string) => {
    if (readOf.has(n)) setGone({ ...gone, [n]: byName.get(n)! })
    else setOrder(order.filter((x) => x !== n))
    const at = (f.draft.raise_rules ?? raiseRulesOf(f.read)).agent_kinds?.indexOf(n) ?? -1
    if (at >= 0) setRaisedAt({ ...raisedAt, [n]: at })
    const r = f.draft.raise_rules
    const out = r?.agent_kinds?.includes(n) ? { raise_rules: { ...r, agent_kinds: r.agent_kinds.filter((x) => x !== n) } } : {}
    f.setDraft({ ...f.draft, decision_kinds: kinds.filter((k) => k.name !== n), ...out })
  }
  const undo = (n: string) => {
    const { [n]: k, ...rest } = gone
    setGone(rest)
    const { [n]: at, ...others } = raisedAt
    setRaisedAt(others)
    const r = f.draft.raise_rules
    const ak = r?.agent_kinds ?? []
    const back = r && at !== undefined && !ak.includes(n) ? { raise_rules: { ...r, agent_kinds: [...ak.slice(0, at), n, ...ak.slice(at)] } } : {}
    f.setDraft({ ...f.draft, decision_kinds: order.filter((x) => x === n || byName.has(x)).map((x) => (x === n ? k : byName.get(x)!)), ...back })
  }
  const deadlineBad = (n: string) => texts[`${n}:deadline`] !== undefined && Number.isNaN(parseHours(texts[`${n}:deadline`]))
  const anyBad = order.some((n) => byName.has(n) && deadlineBad(n))
  const { setBad } = f
  useEffect(() => setBad('kinds-deadline', anyBad), [anyBad, setBad])
  const rr = f.draft.raise_rules ?? raiseRulesOf(f.read)
  const setRaise = (patch: Partial<typeof rr>) => {
    const next = { ...rr, ...patch }
    // A kind removed in this draft is not written out as one agents may raise.
    if (next.agent_kinds) next.agent_kinds = next.agent_kinds.filter((x) => byName.has(x))
    f.setDraft({ ...f.draft, raise_rules: next })
  }
  const raisable = kinds.filter((k) => !humanOnlyKind(k))
  const others = f.draft.others_may_answer !== false
  const web = f.draft.answers_need_web !== false
  const comma = (xs: readonly string[] | null | undefined) => (xs ?? []).join(', ')
  const why = useReadOnlyWhy(f.ws, 'them')
  return (
    <>
      <p className={s.why}>
        Who answers each kind of decision, in the order the server checks them: a kind agents may answer is never looser than one after it. Each save is a recorded config version and applies from the next answer.
        {f.ro ? ` ${why}` : ''}
      </p>
      {probs.card.length > 0 && <p className={s.err}>{probs.card.join(' ')}</p>}
      <ul className={s.kinds} data-testid="cfg-kinds">
        {order.map((n, i) => {
          const removed = !byName.has(n)
          const k = byName.get(n) ?? gone[n]
          if (!k) return null
          const was = readOf.get(n)
          const added = !was
          const changed = !added && !removed && kindChanges([was], [k]) > 0
          const bad = !removed && deadlineBad(n)
          const errs = [...(bad ? ['A number of hours, or empty for any.'] : []), ...(probs.byKind.get(n) ?? [])]
          const errId = `cfg-kind-err-${i}`
          const described = errs.length ? errId : undefined
          const who = modes[n] ?? whoOf(k)
          // Each control under its caption; the control's own name says the kind.
          const field = (caption: string, control: ReactNode) => (
            <div className={s.kf}>
              <span aria-hidden="true">{caption}</span>
              {control}
            </div>
          )
          return (
            <Fragment key={n}>
            <li className={cx(s.krow, (added || changed) && s.changed, removed && s.gone, errs.length > 0 && s.bad)} data-testid="cfg-kinds-row" data-name={n} data-bad={errs.length ? 'true' : undefined}>
              <span className={s.fname}>
                <span className={s.fn}>{n}</span>
                {added && <span className={s.tag}>new</span>}
                {removed && <span className={s.tag}>removed when you save</span>}
                {n === 'reversal' && <span className={s.tag}>required</span>}
              </span>
              <span className={s.facts}>
                {/* reversal is required whenever kinds are named: it has no Remove. */}
                {f.ro || n === 'reversal' ? null : removed ? (
                  <Button variant="ghost" size="sm" aria-label={`Undo removing ${n}`} onClick={() => undo(n)}>
                    Undo
                  </Button>
                ) : (
                  <Button variant="ghost" size="sm" aria-label={`Remove ${n}`} onClick={() => remove(n)}>
                    Remove
                  </Button>
                )}
              </span>
              {!removed && (
                <div className={s.kctl}>
                  <div className={s.kline}>
                  {field(
                    'Who answers',
                    <Select
                    className={s.kwho}
                    label={`Who answers ${n}`}
                    hideLabel
                    options={WHO_ANSWERS}
                    value={who}
                    disabled={f.ro}
                    aria-describedby={described}
                    onChange={(e) => {
                      const v = e.target.value as Who
                      setModes({ ...modes, [n]: v })
                      // The agents' roles as typed go: People only takes them off, and agents again start from the kind's.
                      setTexts((t) => Object.fromEntries(Object.entries(t).filter(([key]) => key !== `${n}:agents`)))
                      const by = was && whoOf(was) === v ? was.answerable_by : v === 'any' ? ['any'] : v === 'people' ? ['human'] : ['human', ...agentRolesOf(k).map((r) => `role:${r}`)]
                      setKind({ ...k, answerable_by: [...(by ?? ['human'])] })
                    }}
                    data-testid={`cfg-kind-who-${n}`}
                  />,
                  )}
                  {who === 'agents' &&
                    field(
                      'Agents with the role',
                      <input
                        className={s.input}
                        disabled={f.ro}
                        placeholder="Roles, with commas"
                        aria-label={`Agents with the role, for ${n}`}
                        aria-describedby={described}
                        value={texts[`${n}:agents`] ?? comma(agentRolesOf(k))}
                        onChange={(e) => {
                          setText(`${n}:agents`, e.target.value)
                          const roles = commaList(e.target.value)
                          const human = (k.answerable_by ?? []).includes('human') || roles.length === 0
                          setKind({ ...k, answerable_by: [...(human ? ['human'] : []), ...roles.map((r) => `role:${r}`)] })
                        }}
                        data-testid={`cfg-kind-agents-${n}`}
                      />,
                    )}
                  {field(
                    'People with the role',
                    <input
                      className={s.input}
                      disabled={f.ro}
                      placeholder="Any person"
                      aria-label={`People with the role, for ${n}`}
                      aria-describedby={described}
                      value={texts[`${n}:roles`] ?? comma(k.roles)}
                      onChange={(e) => {
                        setText(`${n}:roles`, e.target.value)
                        const roles = commaList(e.target.value)
                        const next: DecisionKind = { ...k }
                        if (roles.length) next.roles = roles
                        else if (was && was.roles !== undefined && !was.roles?.length) next.roles = was.roles
                        else delete next.roles
                        setKind(next)
                      }}
                      data-testid={`cfg-kind-roles-${n}`}
                    />,
                  )}
                  {field(
                    'Goes to',
                    <div className={s.kgoes}>
                      <GroupedPicker
                        label={`Goes to, for ${n}`}
                        hideLabel
                        groups={whom}
                        multi
                        value={k.goes_to ?? []}
                        onChange={(vs) => setKind(listed(k, was, 'goes_to', vs))}
                        placeholder="Search people and roles"
                        empty="Only whom it asks"
                        disabled={f.ro}
                        describedby={described}
                        testid={`cfg-kind-goes-${n}`}
                      />
                    </div>,
                  )}
                  {field(
                    'Weighs in',
                    <div className={s.kweigh}>
                      <GroupedPicker
                        label={`Weighs in, for ${n}`}
                        hideLabel
                        groups={whom}
                        multi
                        value={k.weighs_in ?? []}
                        onChange={(vs) => setKind(listed(k, was, 'weighs_in', vs))}
                        placeholder="Search people and roles"
                        empty="No one"
                        disabled={f.ro}
                        describedby={described}
                        testid={`cfg-kind-weighs-${n}`}
                      />
                    </div>,
                  )}
                  </div>
                  {field(
                    'Earliest deadline',
                    <span className={s.flim}>
                      <input
                        className={cx(s.input, s.kshort, bad && s.inputBad)}
                        disabled={f.ro}
                        inputMode="decimal"
                        placeholder="Any"
                        aria-label={`Earliest deadline of ${n}, in hours`}
                        aria-invalid={bad || undefined}
                        aria-describedby={described}
                        value={texts[`${n}:deadline`] ?? hoursText(k.min_deadline)}
                        onChange={(e) => {
                          setText(`${n}:deadline`, e.target.value)
                          const secs = parseHours(e.target.value)
                          if (Number.isNaN(secs)) return
                          const next: DecisionKind = { ...k }
                          if (was && e.target.value.trim() === hoursText(was.min_deadline)) {
                            if (was.min_deadline === undefined) delete next.min_deadline
                            else next.min_deadline = was.min_deadline
                          } else if (secs === undefined) delete next.min_deadline
                          else next.min_deadline = secs
                          setKind(next)
                        }}
                        data-testid={`cfg-kind-deadline-${n}`}
                      />
                      <span className={s.unit}>hours</span>
                    </span>,
                  )}
                  {field(
                    'Ratification',
                    <Select
                    className={s.kwho}
                    label={`Ratification of ${n}`}
                    hideLabel
                    options={RATIFICATION}
                    value={k.ratification ?? 'none'}
                    disabled={f.ro}
                    onChange={(e) => {
                      const v = e.target.value
                      const next: DecisionKind = { ...k }
                      if (v === (was?.ratification ?? 'none')) {
                        if (was?.ratification === undefined) delete next.ratification
                        else next.ratification = was.ratification
                      } else if (v === 'none') delete next.ratification
                      else next.ratification = v as DecisionKind['ratification']
                      setKind(next)
                    }}
                    data-testid={`cfg-kind-ratification-${n}`}
                  />,
                  )}
                  <Checkbox
                    className={s.kcheck}
                    label="Delegable"
                    checked={!!k.delegable}
                    disabled={f.ro}
                    onChange={() => {
                      const next: DecisionKind = { ...k }
                      if (!k.delegable) next.delegable = true
                      else if (was?.delegable === false) next.delegable = false
                      else delete next.delegable
                      setKind(next)
                    }}
                    data-testid={`cfg-kind-delegable-${n}`}
                  />
                </div>
              )}
              {errs.length > 0 && (
                <p className={s.ferr} id={errId}>
                  {errs.join(' ')}
                </p>
              )}
            </li>
            <FloorLine as="li" lines={removed ? undefined : fl.byRow.get(n)} testid={`cfg-floor-${n}`} />
            </Fragment>
          )
        })}
      </ul>
      <FloorLine lines={fl.rest.map((v) => v.detail ?? v.code)} />
      {kinds.length === 0 && (
        <p className={s.hint} data-testid="cfg-kinds-none">
          No kinds named: the default kinds apply.
        </p>
      )}
      {!f.ro && (
        <div className={s.fadd}>
          <input
            className={cx(s.input, s.addInput, taken && s.inputBad)}
            value={typed}
            placeholder="A new kind"
            aria-label="A new kind"
            aria-invalid={taken || undefined}
            aria-describedby={taken ? 'cfg-kinds-taken' : undefined}
            onChange={(e) => setTyped(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault()
                add()
              }
            }}
            data-testid="cfg-kinds-new"
          />
          <Button onClick={add} disabled={!name || taken} data-testid="cfg-kinds-add">
            Add kind
          </Button>
          {taken && (
            <span className={s.err} id="cfg-kinds-taken">
              There is a kind named “{name}” already.
            </span>
          )}
        </div>
      )}
      <h3 className={s.sub}>What agents may raise</h3>
      <p className={s.why}>Agents may raise any kind only people answer, and of the others the ones ticked here. Any other kind an agent sends is stored as the kind chosen below.</p>
      <div className={s.attrs} data-testid="cfg-raise">
        {raisable.map((k) => (
          <Checkbox
            key={k.name}
            label={k.name}
            checked={!!rr.agent_kinds?.includes(k.name)}
            disabled={f.ro}
            onChange={() => setRaise({ agent_kinds: rr.agent_kinds?.includes(k.name) ? rr.agent_kinds.filter((x) => x !== k.name) : [...(rr.agent_kinds ?? []), k.name] })}
            data-testid={`cfg-raise-${k.name}`}
          />
        ))}
        {raisable.length === 0 && <span className={s.hint}>No kind lets agents answer.</span>}
      </div>
      <div className={s.rows}>
        <div className={cx(s.row, probs.raise.length > 0 && s.bad)}>
          <label className={s.l} htmlFor="cfg-raise-default">
            Other kinds are stored as
          </label>
          <span className={s.c}>
            <Select
              id="cfg-raise-default"
              labelOutside
              disabled={f.ro}
              options={[...new Set([...kinds.map((k) => k.name), rr.agent_default_kind])].filter(Boolean)}
              value={rr.agent_default_kind}
              onChange={(e) => setRaise({ agent_default_kind: e.target.value })}
              data-testid="cfg-raise-default"
            />
          </span>
          <span className={probs.raise.length ? s.err : s.hint}>{probs.raise.length ? probs.raise.join(' ') : 'The kind an agent’s request takes when it names one agents may not raise.'}</span>
        </div>
        <SwitchRow
          ws={f.ws}
          id="others-may-answer"
          label="Others may answer"
          on={others}
          changed={others !== (f.read.others_may_answer !== false)}
          onText="A human whose authority covers a request’s kind may answer one addressed to another human; the answer records both."
          offText="Only the human a request is addressed to may answer it (and admins once it escalates). Requests to a role or to any human, a delegate’s final, ratify and override are unaffected."
          err={probs.keys.get('others_may_answer')?.join(' ')}
          ro={f.ro}
          onToggle={() => f.setDraft({ ...f.draft, others_may_answer: switched(!others, f.read.others_may_answer) })}
        />
        <SwitchRow
          ws={f.ws}
          id="answers-need-web"
          label="Answers need the web"
          on={web}
          changed={web !== (f.read.answers_need_web !== false)}
          onText="People answer from a signed-in browser."
          offText="People may also answer with a personal token that has the decide permission; such answers are not human-backed."
          err={probs.keys.get('answers_need_web')?.join(' ')}
          ro={f.ro}
          onToggle={() => f.setDraft({ ...f.draft, answers_need_web: switched(!web, f.read.answers_need_web) })}
        />
      </div>
    </>
  )
}
