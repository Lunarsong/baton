// The plan step a ticket was made from (fields.from_item; BAT-143, BAT-145):
// the ticket's summary shows it under the Goal, its place in the arc's
// plan, its words, its Done when and its detail, folded; the Details panel
// names it in words, linking to the arc's plan, never by the item's id.
import { useId, useState } from 'react'
import { Link } from 'react-router'
import { useApi } from '../../api/useApi'
import { DetailsToggle, StepDetail } from '../arcs/StepDetail'
import { itemsKey, readItems } from './ItemsBlock'
import s from './FromPlan.module.css'

/**
 * A ticket's plan step: its item, fields.from_item, and the arc whose plan
 * holds it: the nearest above the ticket, which may stand over its parent,
 * as ticket.get's arc block names it. The parent stands in where the read
 * left that block out for size. Undefined for any other ticket.
 */
export function fromStepOf(t: { parent?: string; fields?: unknown }, arc: string | undefined): { arc: string; item: string } | undefined {
  const item = (t.fields as Record<string, unknown> | undefined)?.from_item
  const over = arc || t.parent
  return over && typeof item === 'string' && item ? { arc: over, item } : undefined
}

/** A step among the arc's items, numbered as the plan numbers its steps, among those not dropped; a step since dropped has no number (n 0). */
export function stepIn<T extends { id: string; state: string; position: number }>(items: readonly T[], id: string) {
  const live = items.filter((i) => i.state !== 'dropped').sort((a, b) => a.position - b.position)
  const n = live.findIndex((i) => i.id === id)
  const row = n >= 0 ? live[n] : items.find((i) => i.id === id)
  return row ? { row, n: n + 1, of: live.length } : undefined
}

/** The step, read from the arc's items (the arc page's read); null once they are read and it is none of them. */
export function useFromStep(from: { arc: string; item: string } | undefined) {
  const list = useApi(from ? itemsKey(from.arc) : null, () => readItems(from!.arc))
  return from ? (stepIn(list.data?.items ?? [], from.item) ?? (list.data ? null : undefined)) : undefined
}

/** The arc's plan on its page. */
export function planHref(arc: string): string {
  return `/t/${encodeURIComponent(arc)}#plan`
}

/** The summary's row under the Goal: "From the plan", the arc and the step's place, its words, its Done when, and Details. */
export function FromPlanRow({ from, rowClass, labelClass }: { from: { arc: string; item: string }; rowClass: string; labelClass: string }) {
  const step = useFromStep(from)
  const [open, setOpen] = useState(false)
  const id = useId()
  if (!step?.n) return null
  const it = step.row
  return (
    <div className={rowClass} data-testid="summary-from-plan">
      <span className={labelClass}>From the plan</span>
      <div className={s.value}>
        <p className={s.head}>
          <Link to={planHref(from.arc)}>{from.arc}</Link> · step {step.n} of {step.of}
        </p>
        <p className={s.step}>{it.text}</p>
        {(it.done_when || it.has_detail) && (
          <p className={s.when}>
            {it.done_when && <b>Done when</b>}
            {it.done_when}
            {it.has_detail && (
              <>
                {' '}
                <DetailsToggle open={open} controls={id} onToggle={() => setOpen((o) => !o)} testid="from-plan-details" />
              </>
            )}
          </p>
        )}
        {it.has_detail && open && <StepDetail arc={from.arc} row={it} id={id} className={s.detail} />}
      </div>
    </div>
  )
}

/** The Details panel's value: the step in words, linking to the arc's plan. */
export function FromPlanLink({ from }: { from: { arc: string; item: string } }) {
  const step = useFromStep(from)
  if (step === null) return 'A step of a project’s plan'
  return (
    <Link to={planHref(from.arc)} data-testid="detail-from-plan">
      {step ? `${from.arc}, ${step.n ? `step ${step.n}` : 'a dropped step'}: ${step.row.text}` : `A step of ${from.arc}’s plan`}
    </Link>
  )
}
