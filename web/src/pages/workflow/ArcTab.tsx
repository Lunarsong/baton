// The workflow editor's Arc workflow tab (arc-steps-compare.html, option B):
// the arc workflow in force, config.get's arc_workflow_effective, in three
// sections, Steps, Moves and Required fields. Only arcs use it, and the
// board never shows an arc. It is read here; it is changed in Advanced (JSON).
import { useMemo, useState } from 'react'
import type { components } from '../../api/schema'
import { CategoryShape, Lock } from '../../icons'
import { arcMoves, firstApproval } from '../../lib/arcSteps'
import { cx } from '../../lib/cx'
import { plural } from '../../lib/format'
import { usePhone } from '../../lib/hooks'
import { Tabs } from '../../ui/Tabs'
import a from './ArcTab.module.css'
import s from './Workflow.module.css'

type Workflow = components['schemas']['Workflow']

const SECTIONS = [
  { id: 'steps', label: 'Steps' },
  { id: 'moves', label: 'Moves' },
  { id: 'fields', label: 'Required fields' },
]

export function ArcTab({ wf }: { wf: Workflow }) {
  const phone = usePhone()
  const [section, setSection] = useState('steps')
  const steps = wf.states ?? []
  const moves = useMemo(() => arcMoves(wf), [wf])
  const [sel, setSel] = useState(() => {
    const m = firstApproval(wf, moves)
    return m ? `${m.from}->${m.to}` : ''
  })
  const label = (key: string) => steps.find((x) => x.name === key)?.label || key
  const move = (from: string, to: string) => moves.find((m) => m.from === from && m.to === to)
  const open = moves.find((m) => `${m.from}->${m.to}` === sel)
  const name = (m: { from: string; to: string; humanOnly: boolean }) => `${label(m.from)} → ${label(m.to)}${m.humanOnly ? ', human only' : ''}`
  const pick = (m: { from: string; to: string; humanOnly: boolean }) => (
    <button type="button" className={cx(a.pick, m.humanOnly && a.ho)} aria-pressed={sel === `${m.from}->${m.to}`} aria-label={name(m)} onClick={() => setSel(`${m.from}->${m.to}`)}>
      {m.humanOnly ? <Lock size={13} /> : <span aria-hidden="true">✓</span>}
    </button>
  )

  return (
    <div data-testid="wf-arc">
      <p className={s.explain} data-testid="wf-arc-head">
        <b>Project workflow · {plural(steps.length, 'step')} · {plural(moves.length, 'move')}.</b> Only projects use these steps; the board never shows a project. To change them, edit arc_workflow in Advanced (JSON).
      </p>
      <Tabs className={a.sections} label="The project workflow's sections" tabs={SECTIONS} value={section} onChange={setSection} />
      {section === 'steps' && (
        <div role="tabpanel" aria-label="Steps" className={s.scroll} tabIndex={0}>
          <table className={s.table} data-testid="wf-arc-steps">
            <caption className="sr-only">The project workflow's steps, in order</caption>
            <thead>
              <tr>
                <th scope="col">Step</th>
                <th scope="col">Kind</th>
                <th scope="col">Approved by</th>
              </tr>
            </thead>
            <tbody>
              {steps.map((x) => (
                <tr key={x.name}>
                  <th scope="row">
                    <span className={a.step}>
                      <CategoryShape category={x.category} />
                      {label(x.name)}
                      {x.name === wf.initial && <span className={a.muted}>, where a project starts</span>}
                    </span>
                  </th>
                  <td>{x.category[0].toUpperCase() + x.category.slice(1)}</td>
                  <td>{x.approvers ? 'The projects approvers' : '–'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {section === 'moves' && (
        <div role="tabpanel" aria-label="Moves" data-testid="wf-arc-moves">
          <p className={s.explain}>From a step in a row to a step in a column. Only projects use these. Choose a move to see its rules below.</p>
          {phone ? (
            <ul className={a.list}>
              {moves.map((m) => (
                <li key={`${m.from}->${m.to}`}>
                  {pick(m)}
                  <span>
                    {label(m.from)} → {label(m.to)}
                  </span>
                </li>
              ))}
            </ul>
          ) : (
            <div className={s.scroll} tabIndex={0} role="region" aria-label="Moves, from each step to each step">
              <table className={cx(s.table, a.grid)}>
                <caption className="sr-only">Moves in the project workflow: each row is the step a project leaves, each column the step it enters</caption>
                <thead>
                  <tr>
                    <th scope="col">From ↓ · to →</th>
                    {steps.map((t) => (
                      <th key={t.name} scope="col">
                        {label(t.name)}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {steps.map((f) => (
                    <tr key={f.name}>
                      <th scope="row">{label(f.name)}</th>
                      {steps.map((t) => {
                        const m = move(f.name, t.name)
                        return (
                          <td key={t.name} className={cx(f.name === t.name && s.self)}>
                            {f.name === t.name ? <span aria-label="the same step">–</span> : m ? pick(m) : <span className="sr-only">not allowed</span>}
                          </td>
                        )
                      })}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          <p className={a.legend} aria-hidden="true">
            <span>✓ Allowed</span>
            <span>
              <Lock size={12} /> Human only
            </span>
          </p>
          {open && (
            <section className={a.rules} aria-label={`${label(open.from)} → ${label(open.to)}`} data-testid="wf-arc-move">
              <h2>
                {label(open.from)} → {label(open.to)}
              </h2>
              <dl>
                <dt>Label</dt>
                <dd data-testid="wf-arc-move-label">{open.label || 'None'}</dd>
                <dt>Who</dt>
                <dd data-testid="wf-arc-move-who">{open.who}</dd>
              </dl>
            </section>
          )}
        </div>
      )}
      {section === 'fields' && (
        <div role="tabpanel" aria-label="Required fields" className={s.scroll}>
          <table className={s.table} data-testid="wf-arc-fields">
            <caption className="sr-only">The fields each project step requires</caption>
            <thead>
              <tr>
                <th scope="col">Step</th>
                <th scope="col">Required fields</th>
              </tr>
            </thead>
            <tbody>
              {steps.map((x) => (
                <tr key={x.name}>
                  <th scope="row">{label(x.name)}</th>
                  <td>{x.required_fields?.length ? x.required_fields.join(', ') : 'None'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
