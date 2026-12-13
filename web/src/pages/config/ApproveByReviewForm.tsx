// Config's Approve by review card (BAT-249, A's config): on or off, the
// ticket types and priorities it covers, the labels that keep a ticket
// with a person, and whose reviews count. The form starts from the
// setting as read, its defaults when absent, and always writes every list,
// since a list left empty covers every type or priority.
import { useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import type { Config, Violation } from '../../api/types'
import { useReadOnlyWhy } from '../../components/Archived'
import { abrSettings, type AbrSettings } from '../../lib/configCards'
import { cx } from '../../lib/cx'
import { Switch } from '../../ui/Check'
import { Popover, PopoverItem } from '../../ui/Popover'
import { Select } from '../../ui/Select'
import s from '../ConfigCards.module.css'
import c from './ApproveByReviewForm.module.css'

/** One list as chips, each removable, and Add: a menu of what is left, or a word typed. */
export function ChipList(p: { id: string; label: string; values: readonly string[]; options?: readonly string[]; addText: string; danger?: boolean; chipClass?: string; ro: boolean; onChange: (v: string[]) => void }) {
  const [typing, setTyping] = useState(false)
  const [text, setText] = useState('')
  const left = (p.options ?? []).filter((o) => !p.values.includes(o))
  const add = (v: string) => {
    const w = v.trim()
    if (w && !p.values.includes(w)) p.onChange([...p.values, w])
    setText('')
    setTyping(false)
  }
  return (
    <span className={s.c} role="group" aria-labelledby={`${p.id}-l`} data-testid={p.id}>
      {p.values.map((v) => (
        <span key={v} className={cx(c.chip, p.danger && c.danger, p.chipClass)} data-testid={`${p.id}-chip`}>
          {v}
          {!p.ro && (
            <button type="button" className={c.x} aria-label={`Remove ${v}`} onClick={() => p.onChange(p.values.filter((x) => x !== v))}>
              ×
            </button>
          )}
        </span>
      ))}
      {!p.ro &&
        (p.options ? (
          left.length > 0 && (
            <Popover label={`${p.addText} to ${p.label.toLowerCase()}`} text={p.addText} variant="ghost" size="sm" align="start" className={c.addLink} testid={`${p.id}-add`}>
              {(close) =>
                left.map((o) => (
                  <PopoverItem
                    key={o}
                    onClick={() => {
                      close()
                      add(o)
                    }}
                    testid={`${p.id}-option`}
                  >
                    {o}
                  </PopoverItem>
                ))
              }
            </Popover>
          )
        ) : typing ? (
          <input
            className={cx(s.input, c.word)}
            aria-label={`${p.addText} to ${p.label.toLowerCase()}`}
            autoFocus
            value={text}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault()
                add(text)
              } else if (e.key === 'Escape') {
                e.preventDefault()
                setText('')
                setTyping(false)
              }
            }}
            onBlur={() => add(text)}
            data-testid={`${p.id}-word`}
          />
        ) : (
          <button type="button" className={c.addLink} onClick={() => setTyping(true)} data-testid={`${p.id}-add`}>
            {p.addText}
          </button>
        ))}
    </span>
  )
}

export interface AbrFormProps {
  ws: string
  read: Config
  draft: Config
  setDraft: (c: Config) => void
  ro: boolean
  violations: readonly Violation[]
  /** The amber line of what turning it on or widening it gives agents, from config.validate. */
  floor: ReactNode
}

export function ApproveByReviewForm(f: AbrFormProps) {
  const was = abrSettings(f.read)
  const cur = abrSettings(f.draft)
  const set = (patch: Partial<AbrSettings>) => f.setDraft({ ...f.draft, approve_by_review: { ...cur, ...patch } })
  const why = useReadOnlyWhy(f.ws, 'it')
  const err = f.violations.map((v) => v.detail ?? v.code).join(' ') || undefined
  const same = (a: readonly string[], b: readonly string[]) => a.join('\n') === b.join('\n')
  const roles = cur.reviewer_roles
  const row = (id: string, label: string, changed: boolean, control: ReactNode, hint: ReactNode) => (
    <div className={cx(s.row, changed && s.changed)} data-testid={`${id}-row`}>
      <span className={s.l} id={`${id}-l`}>
        {label}
      </span>
      {control}
      <span className={s.hint}>{hint}</span>
    </div>
  )
  return (
    <>
      <p className={s.why}>An independent READY review approves a ticket waiting for approval, in the scope set here. Everything outside it still needs a person.</p>
      <div className={s.rows}>
        <div className={cx(s.row, cur.on !== was.on && s.changed, err && s.bad)} data-testid="cfg-abr-on" data-on={cur.on ? 'true' : 'false'}>
          <span className={s.l} id="cfg-abr-on-l">
            {f.ro ? `Approve by review: ${cur.on ? 'on' : 'off'}` : 'Approve by review'}
          </span>
          <span className={s.c}>{!f.ro && <Switch checked={cur.on} stateWord aria-labelledby="cfg-abr-on-l" aria-describedby="cfg-abr-on-hint" onChange={() => set({ on: !cur.on })} data-testid="cfg-abr-on-switch" />}</span>
          <span className={err ? s.err : s.hint} id="cfg-abr-on-hint" role={err ? 'alert' : undefined}>
            {err ?? 'A READY review by an agent that held no claim on the ticket approves it. Default: off.'}
            {f.ro && !err ? ` ${why}` : ''}
          </span>
        </div>
        {row(
          'cfg-abr-types',
          'Ticket types',
          !same(cur.types, was.types),
          <ChipList id="cfg-abr-types" label="Ticket types" values={cur.types} options={f.draft.types ?? []} addText="Add type" ro={f.ro} onChange={(types) => set({ types })} />,
          cur.types.length ? 'Only these types.' : 'Every type.',
        )}
        {row(
          'cfg-abr-priorities',
          'Priorities',
          !same(cur.priorities, was.priorities),
          <ChipList id="cfg-abr-priorities" label="Priorities" values={cur.priorities} options={f.draft.priorities ?? []} addText="Add" ro={f.ro} onChange={(priorities) => set({ priorities })} />,
          cur.priorities.length ? `${(f.draft.priorities ?? []).filter((x) => !cur.priorities.includes(x)).join(' and ') || 'No priority'} still need${(f.draft.priorities ?? []).filter((x) => !cur.priorities.includes(x)).length === 1 ? 's' : ''} a person.`.replace(/^./, (x) => x.toUpperCase()) : 'Every priority, urgent too.',
        )}
        {row(
          'cfg-abr-labels',
          'Never with labels',
          !same(cur.exclude_labels, was.exclude_labels),
          <ChipList id="cfg-abr-labels" label="Never with labels" values={cur.exclude_labels} addText="Add label" danger ro={f.ro} onChange={(exclude_labels) => set({ exclude_labels })} />,
          'A ticket that ever carried one needs a person.',
        )}
        {row(
          'cfg-abr-reviewers',
          'Reviewers',
          !same(roles, was.reviewer_roles),
          <span className={s.c}>
            <Select
              id="cfg-abr-reviewers-select"
              labelOutside
              aria-labelledby="cfg-abr-reviewers-l"
              value={roles.length ? 'roles' : 'any'}
              disabled={f.ro}
              onChange={(e) => set({ reviewer_roles: e.target.value === 'roles' ? ['reviewer'] : [] })}
              options={[
                { value: 'any', label: 'Any other agent' },
                { value: 'roles', label: 'Agents in roles' },
              ]}
              data-testid="cfg-abr-reviewers"
            />
            {roles.length > 0 && <ChipList id="cfg-abr-roles" label="Reviewer roles" values={roles} addText="Add role" ro={f.ro} onChange={(reviewer_roles) => set({ reviewer_roles })} />}
          </span>,
          'Or only agents acting in roles you name, such as reviewer.',
        )}
      </div>
      {f.floor}
      <p className={c.listed}>
        <strong>Every approval is listed.</strong> Whoever would have approved sees each one on the Dashboard under <Link to="/?view=finished">Finished</Link>, with Send back; the ticket says which review approved it.
      </p>
    </>
  )
}
