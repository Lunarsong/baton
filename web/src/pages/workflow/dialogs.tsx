// The editor's dialogs (workflow-editor.html): a move's rules, "Edit all n,
// or split this one?", removing a state, adding one, the review sheet with
// its changes, effects and warnings, and the confirm F16 asks for.
import { useState, type ReactNode } from 'react'
import type { Change, Config, StateEffect, Transition, Violation } from '../../api/types'
import { Info, Warning } from '../../icons'
import { isChange, type DiffChange } from '../../lib/diff'
import { plural } from '../../lib/format'
import { appliesWords } from '../../lib/limits'
import { REVIEW_BY, RULE, unlisted, WAIT_KINDS, type Label } from '../../lib/ruleWords'
import { changeWords, coordinatorGains, coordinatorMovesSaid, edgeOf, LONG_LINE, mayFold, newMoves, ofProjects } from '../../lib/workflowDraft'
import { Button } from '../../ui/Button'
import { Checkbox, Switch } from '../../ui/Check'
import { Dialog } from '../../ui/Dialog'
import { Diff } from '../../ui/Diff'
import { TextField } from '../../ui/TextField'
import { projectWords } from '../../lib/problem'
import { COORDINATOR_MOVE_ADDED, moveAddedWords } from '../../lib/coordinators'
import { CATEGORIES } from './EditorTabs'
import s from './Workflow.module.css'

export function RulesDialog({ cfg, from, to, label, readOnly, onApply, onClose }: { cfg: Config; from: string; to: string; label: Label; readOnly: boolean; onApply: (patch: Partial<Transition>) => void; onClose: () => void }) {
  const edge = edgeOf(cfg, from, to)?.edge
  const g0 = edge?.guards ?? {}
  const [name, setName] = useState(edge?.label ?? '')
  const [g, setG] = useState({ ...g0 })
  const [roles, setRoles] = useState((g0.allowed_roles ?? []).join(', '))
  const flip = (k: keyof typeof g, on: boolean) => setG((x) => ({ ...x, [k]: on }))
  const findings = !!g.no_open?.findings?.length
  const items = !!g.no_open?.items
  const questions = !!g.no_open?.questions
  const setNoOpen = (patch: Record<string, unknown>) => setG((x) => ({ ...x, no_open: { ...(x.no_open ?? {}), ...patch } }))
  const apply = () => {
    const no = Object.fromEntries(Object.entries(g.no_open ?? {}).filter(([, v]) => v !== undefined && v !== false && !(Array.isArray(v) && !v.length)))
    const list = roles
      .split(',')
      .map((r) => r.trim())
      .filter(Boolean)
    onApply({
      label: name.trim(),
      guards: {
        human_only: g.human_only,
        allowed_roles: list.length ? list : undefined,
        requires_reason: g.requires_reason,
        requires_summary_edit: g.requires_summary_edit,
        requires_handoff: g.requires_handoff,
        review_by_other: g.review_by_other,
        settle_items: g.settle_items,
        no_open: Object.keys(no).length ? no : undefined,
        no_open_waits: g.no_open_waits?.length ? g.no_open_waits : undefined,
      },
    })
  }
  return (
    <Dialog
      title={`${label(from)} → ${label(to)}`}
      onClose={onClose}
      testid="wf-rules"
      footer={
        readOnly ? (
          <Button onClick={onClose}>Close</Button>
        ) : (
          <>
            <Button onClick={onClose}>Cancel</Button>
            <Button variant="primary" onClick={apply} data-testid="wf-rules-apply">
              Apply
            </Button>
          </>
        )
      }
    >
      <div className={s.fields}>
        <TextField label="Label (optional)" hint="The move’s button says this instead of the state’s name." value={name} disabled={readOnly} onChange={(e) => setName(e.target.value)} />
        <fieldset className={s.fields}>
          <legend>Who may make it</legend>
          <Switch label={RULE.human_only} stateWord checked={!!g.human_only} disabled={readOnly} onChange={(e) => flip('human_only', e.target.checked)} />
          <TextField label={RULE.allowed_roles} hint="Comma-separated. None: anyone who may move tickets." value={roles} disabled={readOnly} onChange={(e) => setRoles(e.target.value)} />
        </fieldset>
        <fieldset className={s.fields}>
          <legend>Before it moves</legend>
          <Checkbox label={RULE.requires_reason} checked={!!g.requires_reason} disabled={readOnly} onChange={(e) => flip('requires_reason', e.target.checked)} />
          <Checkbox label={RULE.requires_summary_edit(label(from))} checked={!!g.requires_summary_edit} disabled={readOnly} onChange={(e) => flip('requires_summary_edit', e.target.checked)} />
          <Checkbox label={RULE.requires_handoff} checked={!!g.requires_handoff} disabled={readOnly} onChange={(e) => flip('requires_handoff', e.target.checked)} />
          <Checkbox
            label={RULE.review_by_other}
            checked={!!g.review_by_other}
            disabled={readOnly}
            onChange={(e) => setG((x) => ({ ...x, review_by_other: e.target.checked ? 'session' : undefined }))}
          />
          {!!g.review_by_other && (
            <div className={s['review-by']} role="radiogroup" aria-label="Who may review" data-testid="wf-review-by">
              <Opt name="review-by" checked={g.review_by_other === 'session'} disabled={readOnly} onChange={() => setG((x) => ({ ...x, review_by_other: 'session' }))} title={REVIEW_BY.session} sub="An agent may review its own work in a separate pass." />
              <Opt name="review-by" checked={g.review_by_other === true} disabled={readOnly} onChange={() => setG((x) => ({ ...x, review_by_other: true }))} title={REVIEW_BY.other} />
            </div>
          )}
          <Checkbox label={RULE.no_open.findings(g.no_open?.findings?.length ? g.no_open.findings : undefined)} checked={findings} disabled={readOnly} onChange={(e) => setNoOpen({ findings: e.target.checked ? ['blocker', 'major'] : undefined })} />
          <Checkbox label={RULE.no_open.items(g.no_open?.items)} checked={items} disabled={readOnly} onChange={(e) => setNoOpen({ items: e.target.checked ? true : undefined })} />
          <Checkbox label={RULE.settle_items} checked={!!g.settle_items} disabled={readOnly} onChange={(e) => flip('settle_items', e.target.checked)} />
          <Checkbox label={RULE.no_open.questions} checked={questions} disabled={readOnly} onChange={(e) => setNoOpen({ questions: e.target.checked || undefined })} />
          <Checkbox
            label={RULE.no_open_waits(g.no_open_waits?.length ? g.no_open_waits : undefined)}
            checked={!!g.no_open_waits?.length}
            disabled={readOnly}
            onChange={(e) => setG((x) => ({ ...x, no_open_waits: e.target.checked ? (g0.no_open_waits?.length ? g0.no_open_waits : WAIT_KINDS) : undefined }))}
          />
        </fieldset>
      </div>
    </Dialog>
  )
}

export function SplitDialog({ from, to, shared, label, onEditAll, onSplit, onClose }: { from: string; to: string; shared: string[]; label: Label; onEditAll: () => void; onSplit: () => void; onClose: () => void }) {
  const [pick, setPick] = useState<'all' | 'one'>('all')
  const rest = shared.filter((x) => x !== from).map((x) => label(x))
  return (
    <Dialog
      title={`A rule ${shared.length} moves share`}
      onClose={onClose}
      testid="wf-split"
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="primary" onClick={pick === 'all' ? onEditAll : onSplit}>
            Continue
          </Button>
        </>
      }
    >
      <p>
        {label(from)} → {label(to)} shares its rule with the moves into {label(to)} from {rest.join(', ')}.
      </p>
      <fieldset className={s.fields}>
        <legend>Change</legend>
        <Opt name="split" checked={pick === 'all'} onChange={() => setPick('all')} title={`Edit all ${shared.length}`} sub={`One rule, as now: what you change applies to every move into ${label(to)}.`} />
        <Opt name="split" checked={pick === 'one'} onChange={() => setPick('one')} title="Split this one" sub={`${label(from)} → ${label(to)} gets its own copy of the rule; the other ${shared.length - 1} keep theirs.`} />
      </fieldset>
    </Dialog>
  )
}

function Opt({ name, checked, disabled, onChange, title, sub }: { name: string; checked: boolean; disabled?: boolean; onChange: () => void; title: ReactNode; sub?: ReactNode }) {
  return (
    <label className={s['opt-row']}>
      <input type="radio" name={name} checked={checked} disabled={disabled} onChange={onChange} />
      <b>{title}</b>
      {sub && <span className={s.s}>{sub}</span>}
    </label>
  )
}

export function RemoveDialog({ state, count, keys, targets, label, wipOf, countOf, awaits, onRemove, onClose }: { state: string; count: number; keys: string[]; targets: string[]; label: Label; wipOf: (k: string) => number | undefined; countOf: (k: string) => number; awaits: (k: string) => boolean; onRemove: (to?: string) => void; onClose: () => void }) {
  const [to, setTo] = useState(targets[0] ?? '')
  const held = count > 0
  const stuck = held && !targets.length
  return (
    <Dialog
      title={`Remove ${label(state)}?`}
      onClose={onClose}
      testid="wf-remove-dialog"
      footer={
        <>
          <Button onClick={onClose}>Keep {label(state)}</Button>
          <Button variant="primary" disabled={stuck} onClick={() => onRemove(held ? to : undefined)} data-testid="wf-remove-go">
            {held ? `Remove, move them to ${label(to)}` : 'Remove'}
          </Button>
        </>
      }
    >
      {held ? (
        <>
          <p>
            {plural(count, 'ticket')} {count === 1 ? 'is' : 'are'} in {label(state)}
            {keys.length ? ` (${keys.join(', ')})` : ''}. Move them to…
          </p>
          {stuck ? (
            <p>{label(state)} moves to no state that can take them. Allow a move out of it first, into a state that is neither done nor closed.</p>
          ) : (
            <fieldset className={s.fields}>
              <legend>Where {label(state)} moves them today</legend>
              {targets.map((t) => {
                const after = countOf(t) + count
                const wip = wipOf(t)
                const sub = wip && after > wip ? `${label(t)} will hold ${after}, over its limit of ${wip}.` : awaits(t) ? 'Each gets an approval wait: they wait for a person.' : `${label(t)} will hold ${after}.`
                return <Opt key={t} name="remap" checked={to === t} onChange={() => setTo(t)} title={label(t)} sub={sub} />
              })}
            </fieldset>
          )}
          <p className={s.effect}>Only the states {label(state)} moves to are offered. Done and closed states are not: removing a state never closes a ticket. Nor is the state its approval reaches: moving them never approves them.</p>
        </>
      ) : (
        <p>{label(state)} holds no tickets. Its moves go with it.</p>
      )}
    </Dialog>
  )
}

export function AddDialog({ onAdd, onClose }: { onAdd: (name: string, category: string) => void; onClose: () => void }) {
  const [name, setName] = useState('')
  const [cat, setCat] = useState('active')
  return (
    <Dialog
      title="Add a state"
      onClose={onClose}
      testid="wf-add-dialog"
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="primary" disabled={!name.trim()} onClick={() => onAdd(name, cat)} data-testid="wf-add-go">
            Add
          </Button>
        </>
      }
    >
      <div className={s.fields}>
        <TextField label="Display name" hint="Its key is made from the name, and fixed once saved." value={name} onChange={(e) => setName(e.target.value)} autoFocus />
        <label className={s.fields}>
          <span>Category</span>
          <select className={s.select} value={cat} onChange={(e) => setCat(e.target.value)}>
            {CATEGORIES.map((c) => (
              <option key={c}>{c}</option>
            ))}
          </select>
        </label>
      </div>
    </Dialog>
  )
}

/** What a save does to tickets, in words with keys: "Moves 2 tickets to Doing (PA-9, PA-10)". */
export function effectWords(e: StateEffect, label: Label): string[] {
  const keys = e.tickets?.length ? ` (${e.tickets.join(', ')})` : ''
  const out: string[] = []
  if (e.remapped) out.push(`Moves ${plural(e.remapped, 'ticket')} from ${label(e.state)} to ${label(e.remap_to ?? '')}${keys}${e.over_wip ? `; ${label(e.remap_to ?? '')} will be over its limit` : ''}.`)
  if (e.waits_added) out.push(`Adds ${plural(e.waits_added, 'approval wait')} in ${label(e.state)}${e.remapped ? '' : keys}.`)
  if (e.waits_cancelled) out.push(`Cancels ${plural(e.waits_cancelled, 'approval wait')} in ${label(e.state)}.`)
  if (e.fields_missing) out.push(`${plural(e.fields_missing, 'ticket')} in ${label(e.state)} will show fields missing until someone fills them. Nothing moves or is refused.`)
  if (!out.length && e.over_wip) out.push(`${label(e.state)} will be over its limit.`)
  return out
}

export interface ReviewProps {
  wsLabel: string
  version: number
  /** Whose save the draft was put on top of, when someone saved meanwhile (R190): "pat’s". */
  onTopOf?: string
  changes: readonly Change[]
  changesMore: number
  effects: readonly StateEffect[]
  /** The states' effects and the warnings the page of the check did not hold. */
  effectsMore?: number
  warnings: readonly Violation[]
  warningsMore?: number
  violations: readonly Violation[]
  /** Goes to the problem's row in the editor. */
  onGo?: (v: Violation) => void
  label: Label
  /** On a phone the change list folds past four rows, as drawn. */
  phone?: boolean
  confirm: boolean
  busy: boolean
  notice?: ReactNode
  onSave: () => void
  onClose: () => void
}

export function ReviewSheet(p: ReviewProps) {
  const { changes, effects, violations, label } = p
  // A coordinator_move_added warning shows beside the move it names, when that row is drawn.
  const { placed, rest: warnings } = splitNotes(changes, p.warnings, p.phone)
  const n = changes.length + p.changesMore
  const moved = effects.reduce((a, e) => a + (e.remapped ?? 0), 0)
  return (
    <Dialog
      side
      kicker={`${p.wsLabel} · workflow version ${p.version}`}
      title="Review your changes"
      onClose={p.onClose}
      testid="wf-review"
      footer={
        <>
          <span className={s.sendText} data-testid="wf-review-sum">
            <b>
              {plural(n, 'change')}, {movesWords(moved, p.effectsMore) ?? 'no ticket moves'}
            </b>
            <span>
              Saved as version {p.version + 1}, {p.onTopOf ? `on top of ${p.onTopOf}` : 'as yours'}
            </span>
            {/* On a phone the bar is the summary's own line above the buttons (R189's FM-4), and this goes back to the list. */}
            <Button variant="ghost" size="sm" className={s.showChanges} onClick={() => document.getElementById('wf-rv-ch')?.scrollIntoView({ block: 'start' })}>
              Show the changes
            </Button>
          </span>
          <Button onClick={p.onClose}>Back to editing</Button>
          <Button variant="primary" busy={p.busy} disabled={violations.length > 0} aria-haspopup={p.confirm ? 'dialog' : undefined} onClick={p.onSave} data-testid="wf-save">
            {p.confirm ? 'Save…' : 'Save'}
          </Button>
        </>
      }
    >
      {p.notice}
      <section aria-labelledby="wf-rv-ch">
        <h3 className={s['rv-h']} id="wf-rv-ch">
          Changes · {n}
        </h3>
        <ChangeList changes={changes} more={p.changesMore} label={label} effects={effects} fold={p.phone} notes={placed} />
      </section>
      <section aria-labelledby="wf-rv-fx">
        <h3 className={s['rv-h']} id="wf-rv-fx">
          What it does to tickets
        </h3>
        <EffectList effects={effects} more={p.effectsMore} label={label} />
      </section>
      {violations.length > 0 && (
        <section aria-labelledby="wf-rv-bad">
          <h3 className={s['rv-h']} id="wf-rv-bad">
            Problems that stop a save · {violations.length}
          </h3>
          <ul className={`${s.fx} ${s.bad}`} data-testid="wf-violations">
            {violations.map((v, i) => (
              <li key={i}>
                <Warning size={14} />
                <span>{violationWords(v)}</span>
                {p.onGo && (
                  <Button variant="ghost" size="sm" onClick={() => p.onGo?.(v)}>
                    Go to it
                  </Button>
                )}
              </li>
            ))}
          </ul>
        </section>
      )}
      {warnings.length + (p.warningsMore ?? 0) > 0 && (
        <section aria-labelledby="wf-rv-wn">
          <h3 className={s['rv-h']} id="wf-rv-wn">
            Warnings · {warnings.length + (p.warningsMore ?? 0)}
          </h3>
          <WarningList warnings={warnings} more={p.warningsMore} />
        </section>
      )}
    </Dialog>
  )
}

/** What a review says of the tickets moved: at least how many, when the check did not list every state's effects. */
export function movesWords(moved: number, more = 0): string | undefined {
  if (more) return `moves at least ${plural(moved, 'ticket')}`
  return moved ? `moves ${plural(moved, 'ticket')}` : undefined
}

/** A review's warnings, and how many the check's page did not hold. */
export function WarningList({ warnings, more, testid = 'wf-warnings' }: { warnings: readonly Violation[]; more?: number; testid?: string }) {
  const said = [...warnings.map(violationWords), ...[unlisted(more, 'more warning')].filter((x) => x !== undefined)]
  return (
    <ul className={`${s.fx} ${s.warn}`} data-testid={testid}>
      {said.map((t, i) => (
        <li key={i}>
          <Warning size={14} />
          <span>{t}</span>
        </li>
      ))}
    </ul>
  )
}

/** The rows a phone's review shows before "N more changes" (workflow-editor-phone.html). */
const FOLDED_ROWS = 4

/** The rows a folded list shows: the first four, and every later one that takes a rule away or gives a right (mayFold). */
const foldedRows = (changes: readonly Change[]) => changes.filter((c, i) => i < FOLDED_ROWS || !mayFold(c))

/**
 * config.validate's coordinator_move_added warnings whose move is a row
 * the change list draws (foldedRows when folded), to show beside it,
 * a project workflow's among them; the rest, a move past the list's end,
 * stay with the other warnings. One whose move a coordinator_power row
 * names, which never folds, is in neither: that row says it (BAT-301).
 */
export function splitNotes(changes: readonly Change[], warnings: readonly Violation[], fold?: boolean): { placed: Violation[]; rest: Violation[] } {
  const rows = new Set((fold ? foldedRows(changes) : changes).map((c) => c.path))
  const said = coordinatorMovesSaid(changes)
  const added = warnings.filter((v) => v.code === COORDINATOR_MOVE_ADDED)
  const placed = added.filter((v) => rows.has(v.field ?? '') && !said.has(v.field ?? ''))
  return { placed, rest: warnings.filter((v) => !placed.includes(v) && !(added.includes(v) && said.has(v.field ?? ''))) }
}

/** A text's change line by line; a long line is drawn short until its whole is asked for, and fold shows the first six changes. */
function TextLines({ head, rows, fold }: { head: string; rows: DiffChange[]; fold?: boolean }) {
  const long = rows.some((r) => isChange(r) && Math.max(r.before?.length ?? 0, r.after?.length ?? 0) > LONG_LINE)
  const [whole, setWhole] = useState(!long)
  return (
    <div className={whole ? s.dlines : `${s.dlines} ${s.dshort}`}>
      <Diff changes={rows} label={`${head}, line by line`} layout="one" limit={fold ? 6 : undefined} testId="wf-change-lines" />
      {!whole && (
        <Button variant="ghost" size="sm" className={s.dmore} onClick={() => setWhole(true)} data-testid="wf-change-whole">
          Show the whole text
        </Button>
      )}
    </div>
  )
}

/**
 * A config's changes against the stored one, marked + and − (the review's
 * and a proposal's). A removed state says where its tickets go, from the
 * effects, with the moves removed with it beneath, not counted again; an
 * edit to a rule several moves share is one row, with those moves beneath;
 * a state or a move added has what it is made with beneath. The project
 * workflow's changes come last, under its name. A text with line breaks is
 * said line by line (BAT-176). fold, on a phone's review and in Approve
 * together, shows the first four, and any later one that takes a rule away
 * or gives a right (BAT-298), then "N more changes", as drawn, with how many of them are
 * new moves, which shows the rest.
 */
export function ChangeList({ changes, more, label, effects, fold, notes = [], Heading = 'h4' }: { changes: readonly Change[]; more: number; label: Label; effects?: readonly StateEffect[]; fold?: boolean; notes?: readonly Violation[]; Heading?: 'h3' | 'h4' }) {
  const [open, setOpen] = useState(false)
  const shown = fold && !open ? foldedRows(changes) : changes
  const folded = shown.length < changes.length
  const left = changes.length + more - shown.length
  const added = newMoves(changes) - newMoves(shown)
  const projects = shown.filter(ofProjects)
  const others = shown.filter((c) => !ofProjects(c))
  const row = (c: Change) => {
    const w = changeWords(c, label, effects)
    return (
      <li key={c.path}>
        <span className={s.dmark} aria-hidden="true">
          {w.mark}
        </span>
        <span>
          <span className="sr-only">{w.mark === '+' ? 'Added: ' : w.mark === '−' ? 'Removed: ' : 'Changed: '}</span>
          {w.lines?.head ?? w.text}
        </span>
        {w.lines && <TextLines {...w.lines} fold={fold} />}
        {w.sub && <span className={s.dsub}>{w.sub}</span>}
        {notes
          .filter((v) => v.field === c.path)
          .map((v, i) => (
            <span key={i} className={s.dnote} data-testid="wf-change-coord">
              <Warning size={12} aria-hidden="true" />
              <span>{moveAddedWords(v)}</span>
            </span>
          ))}
      </li>
    )
  }
  const rest = folded ? (
    <li>
      <Button variant="ghost" size="sm" className={s.dmore} onClick={() => setOpen(true)} data-testid="wf-changes-more">
        {plural(left, 'more change')}
        {added > 0 && (added < left ? `, ${added} of them ${added === 1 ? 'a new move' : 'new moves'}` : left === 1 ? ', a new move' : ', all new moves')}
      </Button>
    </li>
  ) : (
    more > 0 && <li className={s.dsub}>and {plural(more, 'more change')}</li>
  )
  return (
    <>
      {(others.length > 0 || !projects.length) && (
        <ul className={s.diff} data-testid="wf-changes">
          {others.map(row)}
          {!projects.length && rest}
        </ul>
      )}
      {projects.length > 0 && (
        <>
          <Heading className={s['rv-h']}>Project workflow</Heading>
          <ul className={s.diff} aria-label="Changes to the project workflow" data-testid="wf-changes-project">
            {projects.map(row)}
            {rest}
          </ul>
        </>
      )}
    </>
  )
}

/** What a config does to tickets, in words with their keys, and how many states' effects the check's page did not hold. */
export function EffectList({ effects, more, label }: { effects: readonly StateEffect[]; more?: number; label: Label }) {
  const fx = [...effects.flatMap((e) => effectWords(e, label)), ...[unlisted(more, 'more state')].filter((x) => x !== undefined)]
  return (
    <ul className={s.fx} data-testid="wf-effects">
      {(fx.length ? fx : ['No ticket moves, gets a wait or shows fields missing.']).map((t) => (
        <li key={t}>
          <Info size={14} />
          <span>{t}</span>
        </li>
      ))}
    </ul>
  )
}

export function violationWords(v: Violation): string {
  return projectWords(v.detail) || [v.code.replace(/_/g, ' '), v.field].filter(Boolean).join(': ')
}

export function ConfirmDialog({ changes, effects, label, busy, onSave, onClose, floor = [], effectsMore }: { changes: readonly Change[]; effects: readonly StateEffect[]; effectsMore?: number; label: Label; busy: boolean; onSave: () => void; onClose: () => void; floor?: readonly Violation[] }) {
  const fx = effects.flatMap((e) => effectWords(e, label))
  const waits = effects.reduce((a, e) => a + (e.waits_added ?? 0), 0)
  const applies = appliesWords(changes)
  const lowers = [...floor.map(violationWords), ...coordinatorGains(changes, label)]
  return (
    <Dialog
      title="Save the workflow?"
      onClose={onClose}
      testid="wf-confirm"
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="primary" busy={busy} onClick={onSave} data-testid="wf-confirm-save">
            {lowers.length ? 'Save anyway' : 'Save'}
          </Button>
        </>
      }
    >
      {lowers.length > 0 && (
        <ul className={`${s.fx} ${s.warn}`} data-testid="wf-confirm-floor">
          {lowers.map((t, i) => (
            <li key={i}>
              <Warning size={14} />
              <span>{t}</span>
            </li>
          ))}
        </ul>
      )}
      <p>
        {effectsMore ? [...fx, unlisted(effectsMore, 'more state')].join(' ') : `${fx.length ? fx.join(' ') : 'No ticket moves.'}${waits ? '' : ' Adds no approval waits.'}`}
      </p>
      {applies.lines.length > 0 && (
        <p className={s.effect} data-testid="wf-confirm-applies">
          {applies.lines.join(' ')}
        </p>
      )}
      {applies.moves && <p className={s.effect}>The board shows it at once; agents meet the new moves at their next move.</p>}
    </Dialog>
  )
}
