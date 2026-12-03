// The editor's four tabs (workflow-editor.html): States and columns, Moves,
// Required fields and Authority. Each changes the draft through the pure
// functions of lib/workflowDraft.ts; nothing here stores anything.
import { Fragment, useState } from 'react'
import { Link } from 'react-router'
import type { Config, State, StateEffect, Violation } from '../../api/types'
import { Close, Lock, Warning } from '../../icons'
import { usePhone } from '../../lib/hooks'
import { SUMMARY_LABELS } from '../../lib/summary'
import { floorByRow } from '../../lib/configCards'
import { allows, humanOnly, MAX_SET_FIELDS, MAX_SETS, type Draft } from '../../lib/workflowDraft'
import { cx } from '../../lib/cx'
import { plural } from '../../lib/format'
import { projectWords } from '../../lib/problem'
import { problemWords, type ProblemAt } from '../../lib/workflowProblems'
import { Alert } from '../../ui/Alert'
import { Button } from '../../ui/Button'
import { Switch } from '../../ui/Check'
import { MarkdownEditor } from '../../ui/MarkdownEditor'
import { Reorder, reorderKey } from '../../ui/Reorder'
import { AuthorityTable, othersMayAnswer } from '../decide/Authority'
import s from './Workflow.module.css'

export const CATEGORIES = ['backlog', 'ready', 'active', 'review', 'done', 'closed'] as const

export interface TabProps {
  stored: Config
  draft: Draft
  counts: Record<string, number> | undefined
  effects: readonly StateEffect[]
  sel: string
  label: (key: string) => string
  readOnly: boolean
  onSelect: (key: string) => void
  /** Problems that stop a save, by the state they name (lib/workflowProblems). */
  problems?: ReadonlyMap<string, readonly { v: Violation; at: ProblemAt }[]>
}

export interface StatesProps extends TabProps {
  onLabel: (key: string, label: string) => void
  onDescription: (key: string, text: string) => void
  onCategory: (key: string, category: string) => void
  onAwaits: (key: string, on: boolean) => void
  onWip: (key: string, wip: number | undefined) => void
  onInitial: (key: string) => void
  onReorder: (from: number, to: number) => void
  onRemove: (key: string) => void
  announce: (text: string) => void
  /** Opens the Moves tab on this state, where its problem is fixed. */
  onMoves: (key: string) => void
}

/** The id of the notice that says what is wrong with a state. */
export const problemId = (key: string) => `wf-p-${key}`

/**
 * What is wrong with a state, how to fix it, and its moves where a move
 * fixes it: under its row on a desktop, under the map on a phone.
 */
export function StateProblem(p: { state: string; bad: readonly { v: Violation; at: ProblemAt }[]; label: (key: string) => string; count: number; onMoves: (key: string) => void }) {
  return (
    <Alert tone="danger" role="none" id={problemId(p.state)} tabIndex={-1} className={s.notice} testid="wf-problem">
      {p.bad.map(({ v, at }, j) => {
        const w = problemWords(v, at, p.label, p.count)
        return (
          <div key={j}>
            <p>{w.what}</p>
            {w.fix && <p className={s.fix}>{w.fix}</p>}
            {w.moves && (
              <div className={s.end}>
                <Button size="sm" onClick={() => p.onMoves(p.state)}>
                  {p.label(p.state)}’s moves
                </Button>
              </div>
            )}
            <details>
              <summary>Details</summary>
              {v.code}
              {v.detail ? `: ${projectWords(v.detail)}` : ''}
            </details>
          </div>
        )
      })}
    </Alert>
  )
}

export function StatesTab(p: StatesProps) {
  const { stored, draft, counts, sel, label, readOnly } = p
  const states = draft.cfg.workflow.states ?? []
  const saved = new Map((stored.workflow.states ?? []).map((x) => [x.name, x]))
  return (
    <div role="tabpanel" aria-label="States and columns" data-testid="wf-states">
      <p className={s.explain}>
        One row per column, in board order. The display name is what the board shows; the key is what agents and the API use, and it never changes once saved, so a rename moves no ticket. Move up and Move down, or Alt+↑ and Alt+↓, change the order.
      </p>
      <div className={s.scroll} tabIndex={0} role="region" aria-label="States and columns">
        <table className={s.table}>
          <thead>
            <tr>
              <th scope="col" className={s.narrow}>
                <span className="sr-only">Order</span>
              </th>
              <th scope="col">Display name</th>
              <th scope="col">Key</th>
              <th scope="col">Category</th>
              <th scope="col">WIP limit</th>
              <th scope="col">Awaits a human</th>
              <th scope="col">Starts here</th>
              <th scope="col">Tickets</th>
              <th scope="col">
                <span className="sr-only">More</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {states.flatMap((st, i) => {
              const key = st.name
              const was = saved.get(key)
              const name = label(key)
              const wasName = was ? was.label || was.name : undefined
              const on = key === sel
              const bad = p.problems?.get(key) ?? []
              const named = (part: string) => (bad.some((x) => x.at.part === part) ? { 'aria-invalid': true as const, 'aria-describedby': problemId(key) } : {})
              const rows = [
                <tr
                  key={key}
                  className={cx(on && s.sel, bad.length > 0 && s.bad)}
                  data-key={key}
                  onFocus={() => !on && p.onSelect(key)}
                  onKeyDown={(e) => !readOnly && reorderKey(e, i, states.length, name, (to) => p.onReorder(i, to), p.announce)}
                >
                  <td className={s.narrow}>{!readOnly && <Reorder index={i} count={states.length} name={name} onMove={(to) => p.onReorder(i, to)} announce={p.announce} />}</td>
                  <td>
                    <input
                      className={s.input}
                      aria-label={was ? `Display name of ${key}` : 'Display name of the new state'}
                      value={st.label ?? key}
                      disabled={readOnly}
                      onChange={(e) => p.onLabel(key, e.target.value === key ? '' : e.target.value)}
                    />
                    {was && wasName !== name && <span className={s.effect}>was {wasName}</span>}
                  </td>
                  <td>
                    {was ? (
                      <span className={s.keychip}>
                        <Lock size={12} />
                        {key}
                      </span>
                    ) : (
                      <span className={cx(s.keychip, s.draft)} title="Made from the name; fixed once saved">
                        {key}
                      </span>
                    )}
                  </td>
                  <td>
                    <select className={s.select} aria-label={`Category of ${name}`} {...named('category')} value={st.category} disabled={readOnly} onChange={(e) => p.onCategory(key, e.target.value)}>
                      {CATEGORIES.map((c) => (
                        <option key={c}>{c}</option>
                      ))}
                    </select>
                  </td>
                  <td>
                    <input
                      className={cx(s.input, s.num)}
                      type="number"
                      min={0}
                      inputMode="numeric"
                      aria-label={`WIP limit of ${name}`}
                      placeholder="none"
                      value={draft.cfg.columns?.[key]?.wip ?? ''}
                      disabled={readOnly}
                      onChange={(e) => p.onWip(key, e.target.value ? Number(e.target.value) : undefined)}
                    />
                  </td>
                  <td>
                    <Switch aria-label={`${name} awaits a human`} stateWord {...named('awaits_human')} checked={!!st.awaits_human} disabled={readOnly} onChange={(e) => p.onAwaits(key, e.target.checked)} />
                  </td>
                  <td>
                    <label className={s['radio-only']}>
                      <input type="radio" name="wf-initial" aria-label={`New tickets start in ${name}`} checked={draft.cfg.workflow.initial === key} disabled={readOnly} onChange={() => p.onInitial(key)} />
                    </label>
                  </td>
                  <td>{counts?.[key] ?? (was ? '' : 0)}</td>
                  <td>
                    {!readOnly && (
                      <button type="button" className={s.rules} aria-haspopup="dialog" aria-label={`Remove ${name}…`} onClick={() => p.onRemove(key)}>
                        Remove…
                      </button>
                    )}
                  </td>
                </tr>,
              ]
              if (bad.length)
                rows.push(
                  <tr key={`${key}-problem`} className={cx(s.bad, s.problem)}>
                    <td colSpan={9}>
                      <StateProblem state={key} bad={bad} label={label} count={counts?.[key] ?? 0} onMoves={p.onMoves} />
                    </td>
                  </tr>,
                )
              if (on)
                rows.push(
                  <tr key={`${key}-desc`} className={cx(s.sel, s.desc)}>
                    <td />
                    <td colSpan={8}>
                      <MarkdownEditor
                        label="Description"
                        variant="inline"
                        rows={2}
                        value={st.description ?? ''}
                        readOnly={readOnly}
                        maxBytes={500}
                        hint="The board shows it under the column’s name. Markdown, up to 500 characters."
                        onChange={(v) => p.onDescription(key, v)}
                        testId="wf-desc"
                      />
                    </td>
                  </tr>,
                )
              return rows
            })}
          </tbody>
        </table>
      </div>
    </div>
  )
}

export interface MovesProps extends TabProps {
  onAllow: (from: string, to: string, on: boolean) => void
  onRules: (from: string, to: string) => void
  /**
   * config.validate's floor_lowered warnings for the draft (R398): each
   * shows above the grid, in the server's order (a state's lost wait and a
   * new starting state too), and a move's, by moves.<from>-><to>, on its box.
   */
  floor?: readonly Violation[]
}

export function MovesTab(p: MovesProps) {
  const { draft, sel, label, readOnly } = p
  const phone = usePhone()
  const states = draft.cfg.workflow.states ?? []
  const fl = floorByRow(p.floor ?? [], 'moves.', states.flatMap((f) => states.map((t) => `${f.name}->${t.name}`)))
  const cell = (from: string, to: string) => {
    const on = allows(draft.cfg, from, to)
    const ho = on && humanOnly(draft.cfg, from, to)
    const lowers = fl.byRow.get(`${from}->${to}`)?.map(projectWords)
    const words = `Allow ${label(from)} → ${label(to)}${ho ? ', human only' : ''}${lowers ? `. ${lowers.join(' ')}` : ''}`
    return (
      <div className={s.cell}>
        <label className={s.box}>
          <input type="checkbox" checked={on} disabled={readOnly} aria-label={words} onChange={(e) => p.onAllow(from, to, e.target.checked)} />
        </label>
        {ho && (
          <span className={s['ho-b']} aria-hidden="true">
            <Lock size={12} />
            human only
          </span>
        )}
        {lowers && (
          <span className={s['floor-b']} title={lowers.join(' ')} aria-hidden="true" data-testid={`wf-floor-${from}->${to}`}>
            <Warning size={12} />
          </span>
        )}
        {on && (
          <button type="button" className={s.rules} aria-haspopup="dialog" aria-label={`Rules for ${label(from)} → ${label(to)}`} onClick={() => p.onRules(from, to)}>
            Rules…
          </button>
        )}
      </div>
    )
  }
  return (
    <div role="tabpanel" aria-label="Moves" data-testid="wf-moves">
      <p className={s.explain}>Each row is the state a ticket leaves, each column the state it enters. A human-only move says so beside its box, and Rules… opens the move’s rules.</p>
      {!!p.floor?.length && (
        <ul className={`${s.fx} ${s.warn}`} data-testid="wf-floor-moves">
          {p.floor.map((w, i) => (
            <li key={i}>
              <Warning size={14} />
              <span>{projectWords(w.detail) || w.code}</span>
            </li>
          ))}
        </ul>
      )}
      {phone ? (
        <div className={s.phoneMoves}>
          {states.map((f) => (
            <fieldset key={f.name}>
              <legend>From {label(f.name)}</legend>
              {states
                .filter((t) => t.name !== f.name)
                .map((t) => (
                  <div key={t.name} className={s.phoneMove}>
                    {cell(f.name, t.name)}
                    <span>{label(t.name)}</span>
                  </div>
                ))}
            </fieldset>
          ))}
        </div>
      ) : (
        <div className={s.scroll} tabIndex={0} role="region" aria-label="Moves, from each state to each state">
          <table className={cx(s.table, s.grid)}>
            <caption className="sr-only">Moves: each row is the state a ticket leaves, each column the state it enters</caption>
            <thead>
              <tr>
                <th scope="col">From ↓ · to →</th>
                {states.map((t) => (
                  <th key={t.name} scope="col">
                    {label(t.name)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {states.map((f) => (
                <tr key={f.name} className={cx(f.name === sel && s.sel)}>
                  <th scope="row">{label(f.name)}</th>
                  {states.map((t) =>
                    t.name === f.name ? (
                      <td key={t.name} className={s.self} aria-label="the same state">
                        –
                      </td>
                    ) : (
                      <td key={t.name}>{cell(f.name, t.name)}</td>
                    ),
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}

/** The fields a state may require: the summary's four, then the config's own fields. */
export function fieldChoices(cfg: Config): { id: string; label: string }[] {
  return [
    ...Object.entries(SUMMARY_LABELS).map(([k, v]) => ({ id: `summary.${k}`, label: `summary.${k} (${v})` })),
    ...Object.keys(cfg.fields ?? {})
      .sort()
      .map((k) => ({ id: k, label: k })),
  ]
}

export interface FieldsProps extends TabProps {
  onFields: (key: string, fields: string[]) => void
  /** A state's field sets (required_one_of): a move needs every field of one. */
  onOneOf: (key: string, sets: string[][]) => void
}

/** A state's field sets, each a list; a set names ticket fields only (R208). */
const setsOf = (st: State): string[][] => (st.required_one_of ?? []).map((set) => set ?? [])

/**
 * The one control that adds a field set, beside the required-fields
 * picker: the set holds the field chosen. A field in a set already is not
 * offered (a field is in one set), and none at 4 sets.
 */
function AddSet({ st, name, fields, onOneOf }: { st: State; name: string; fields: readonly string[]; onOneOf: (sets: string[][]) => void }) {
  const sets = setsOf(st)
  const left = fields.filter((f) => !sets.some((x) => x.includes(f)))
  if (sets.length >= MAX_SETS || left.length === 0) return null
  return (
    <select className={s.select} aria-label={`Add a field set to ${name}: a move needs every field of one set`} value="" onChange={(e) => e.target.value && onOneOf([...sets, [e.target.value]])}>
      <option value="">Add a set…</option>
      {left.map((f) => (
        <option key={f} value={f}>
          {f}
        </option>
      ))}
    </select>
  )
}

/**
 * A state's field sets under its required fields, "or" between them; a
 * set's fields as the picker's chips, with a field added to the set by its
 * own Add, which offers no field of any set. Removing a set's last field
 * removes the set.
 */
function OneOfSets({ st, name, readOnly, fields, onOneOf }: { st: State; name: string; readOnly: boolean; fields: readonly string[]; onOneOf: (sets: string[][]) => void }) {
  const sets = setsOf(st)
  if (sets.length === 0) return null
  const change = (i: number, set: string[]) => onOneOf(sets.map((x, j) => (j === i ? set : x)))
  const left = fields.filter((f) => !sets.some((x) => x.includes(f)))
  return (
    <div className={s.sets} role="group" aria-label={`Field sets ${name} requires: every field of one set`} data-testid="wf-sets">
      {sets.map((set, i) => {
        const which = `${name}’s set ${i + 1}`
        return (
          <Fragment key={i}>
            {i > 0 && <span className={s.or}>or</span>}
            <span className={s.oset} role="group" aria-label={which}>
              {set.map((f) => (
                <span key={f} className={s.pchip}>
                  {f}
                  {!readOnly && (
                    <button type="button" aria-label={`Remove ${f} from ${which}`} onClick={() => change(i, set.filter((x) => x !== f))}>
                      <Close size={12} />
                    </button>
                  )}
                </span>
              ))}
              {!readOnly && set.length < MAX_SET_FIELDS && left.length > 0 && (
                <select className={s.select} aria-label={`Add a field to ${which}`} value="" onChange={(e) => e.target.value && change(i, [...set, e.target.value])}>
                  <option value="">and…</option>
                  {left.map((f) => (
                    <option key={f} value={f}>
                      {f}
                    </option>
                  ))}
                </select>
              )}
            </span>
          </Fragment>
        )
      })}
    </div>
  )
}

export function FieldsTab(p: FieldsProps) {
  const { draft, effects, label, readOnly, sel } = p
  const states = draft.cfg.workflow.states ?? []
  const choices = fieldChoices(draft.cfg)
  const setFields = Object.keys(draft.cfg.fields ?? {}).sort()
  const phone = usePhone()
  const [all, setAll] = useState(false)
  const explain = (
    <p className={s.explain}>
      The fields a ticket needs before it moves into each state; of a state’s field sets, with “or” between them, every field of one set is enough. A ticket already there that lacks one shows “fields missing” until someone fills it; nothing moves or is refused.
    </p>
  )
  const sets = (st: State) => (
    <OneOfSets st={st} name={label(st.name)} readOnly={readOnly} fields={setFields} onOneOf={(x) => p.onOneOf(st.name, x)} />
  )
  // Add a set… on a state with sets and on the selected state only: the
  // rest keep their one picker. Focusing a state's row selects it.
  const addSet = (st: State) => !readOnly && (setsOf(st).length > 0 || st.name === sel) && <AddSet st={st} name={label(st.name)} fields={setFields} onOneOf={(x) => p.onOneOf(st.name, x)} />
  const select = (st: State) => () => st.name !== sel && p.onSelect(st.name)
  // On a phone, a section per state that requires a field (or is selected);
  // the rest behind one button that names them (workflow-editor-phone.html).
  if (phone) {
    const none = all ? [] : states.filter((st) => !st.required_fields?.length && !st.required_one_of?.length && st.name !== sel)
    return (
      <div role="tabpanel" aria-label="Required fields" data-testid="wf-fields">
        {explain}
        {states
          .filter((st) => !none.includes(st))
          .map((st) => {
            const req = st.required_fields ?? []
            const missing = effects.find((e) => e.state === st.name)?.fields_missing ?? 0
            const left = choices.filter((c) => !req.includes(c.id))
            const id = `wf-rq-${st.name}`
            return (
              <section key={st.name} className={s.msec} aria-labelledby={id} onFocus={select(st)}>
                <h2 id={id}>{label(st.name)}</h2>
                <div className={s.picker} role="group" aria-label={`Fields ${label(st.name)} requires`}>
                  {req.map((f) => (
                    <span key={f} className={s.pchip}>
                      {f}
                      {!readOnly && (
                        <button type="button" aria-label={`Stop requiring ${f} in ${label(st.name)}`} onClick={() => p.onFields(st.name, req.filter((x) => x !== f))}>
                          <Close size={12} />
                        </button>
                      )}
                    </span>
                  ))}
                  {!readOnly && left.length > 0 && (
                    <select className={s.select} aria-label={`Require a field in ${label(st.name)}`} value="" onChange={(e) => e.target.value && p.onFields(st.name, [...req, e.target.value])}>
                      <option value="">Add a field…</option>
                      {left.map((c) => (
                        <option key={c.id} value={c.id}>
                          {c.label}
                        </option>
                      ))}
                    </select>
                  )}
                  {addSet(st)}
                </div>
                {sets(st)}
                {missing > 0 && <p className={cx(s.effect, s.cost)}>{plural(missing, 'ticket')} will show fields missing</p>}
              </section>
            )
          })}
        {none.length > 0 && (
          <Button variant="ghost" size="sm" aria-expanded={false} className={s.fieldsMore} onClick={() => setAll(true)} data-testid="wf-fields-more">
            {plural(none.length, 'state')} {none.length === 1 ? 'requires' : 'require'} none: {none.map((st) => label(st.name)).join(', ')}
          </Button>
        )}
      </div>
    )
  }
  return (
    <div role="tabpanel" aria-label="Required fields" data-testid="wf-fields">
      {explain}
      <div className={s.scroll} tabIndex={0} role="region" aria-label="Required fields, by state">
        <table className={s.table}>
          <thead>
            <tr>
              <th scope="col">State</th>
              <th scope="col">Required fields</th>
            </tr>
          </thead>
          <tbody>
            {states.map((st) => {
              const req = st.required_fields ?? []
              const missing = effects.find((e) => e.state === st.name)?.fields_missing ?? 0
              const left = choices.filter((c) => !req.includes(c.id))
              return (
                <tr key={st.name} className={cx(st.name === sel && s.sel)} onFocus={select(st)}>
                  <th scope="row">{label(st.name)}</th>
                  <td>
                    <div className={s.picker} role="group" aria-label={`Fields ${label(st.name)} requires`}>
                      {req.map((f) => (
                        <span key={f} className={s.pchip}>
                          {f}
                          {!readOnly && (
                            <button type="button" aria-label={`Stop requiring ${f} in ${label(st.name)}`} onClick={() => p.onFields(st.name, req.filter((x) => x !== f))}>
                              <Close size={12} />
                            </button>
                          )}
                        </span>
                      ))}
                      {!req.length && !st.required_one_of?.length && <span className={s.effect}>none</span>}
                      {!readOnly && left.length > 0 && (
                        <select className={s.select} aria-label={`Require a field in ${label(st.name)}`} value="" onChange={(e) => e.target.value && p.onFields(st.name, [...req, e.target.value])}>
                          <option value="">Add a field…</option>
                          {left.map((c) => (
                            <option key={c.id} value={c.id}>
                              {c.label}
                            </option>
                          ))}
                        </select>
                      )}
                      {addSet(st)}
                    </div>
                    {sets(st)}
                    {missing > 0 && <span className={cx(s.effect, s.cost)}>{plural(missing, 'ticket')} will show fields missing</span>}
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
    </div>
  )
}

export function AuthorityTab({ ws, draft }: { ws: string; draft: Draft }) {
  const others = othersMayAnswer(draft.cfg)
  return (
    <div role="tabpanel" aria-label="Authority" data-testid="wf-authority">
      <p className={s.explain}>Who answers each kind of decision, strictest first. The map above is not part of this tab.</p>
      <AuthorityTable
        config={draft.cfg}
        edited={
          <>
            Read only here: authority is edited in Config, on its Decisions card; each save is a recorded config version and applies from the next answer.{' '}
            <Link to={`/w/${ws}/admin/config#authority`} data-testid="wf-authority-config">
              Edit it in Config
            </Link>
          </>
        }
      />
      <div className={s.stack}>
        <div className={s.switchRow} data-testid="wf-others">
          <div>
            <b>Others may answer: {others ? 'On' : 'Off'}</b>
            <p>A request addressed to one person may be answered by another whose authority covers its kind. Read only here: it is set in Config, on its Decisions card.</p>
          </div>
          <Link className={s.rules} to={`/w/${ws}/admin/config#authority`}>
            Open Config
          </Link>
        </div>
      </div>
    </div>
  )
}
