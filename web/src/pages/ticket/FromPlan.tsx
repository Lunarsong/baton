// The plan step a ticket was made from (fields.from_item; BAT-143, BAT-145):
// the ticket's summary shows it under the Goal, its place in the arc's
// plan, its words, its Done when and its detail, folded, and lets a person
// move the ticket onto another (BAT-182); the Details panel
// names it in words, linking to the arc's plan, never by the item's id.
import { useId, useState } from 'react'
import { Link } from 'react-router'
import { api, call } from '../../api/client'
import { keys, useTicket } from '../../api/queries'
import { invalidate, useApi } from '../../api/useApi'
import { ProblemNotice } from '../../components/ProblemNotice'
import { arcsLevel } from '../../lib/arcs'
import { wsOfTicket } from '../../lib/current'
import { guard } from '../../lib/guard'
import { useIdemKey, useSubmit } from '../../lib/useSubmit'
import { useSession } from '../../session'
import { Popover, PopoverItem } from '../../ui/Popover'
import { useToast } from '../../ui/Toast'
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

/** What the summary's Plan step row reads: the ticket and its version, the arc whose plan holds its step (the nearest above it), and the step it names. */
export interface PlanPlace {
  ticket: string
  version: number
  arc: string
  item?: string
}

/** A ticket's Plan step row, for a ticket with an arc above it that is no arc itself. */
export function planPlaceOf(t: { key: string; version: number; type: string; parent?: string; fields?: unknown }, arc: string | undefined, arcType: string | undefined): PlanPlace | undefined {
  const from = fromStepOf(t, arc)
  const over = from?.arc ?? arc
  return over && t.type !== arcType ? { ticket: t.key, version: t.version, arc: over, item: from?.item } : undefined
}

const moveGuard = guard('ui_step_move', 'a ticket’s Plan step row offers a move the server refuses: on a finished project, onto a done step, or to a reader who may not edit the plan')

/**
 * The steps a person may move a ticket onto from its page, and the button's
 * words; undefined where ticket.update refuses each (BAT-183, R405): the arc
 * is done or closed, or not read yet, its plan has no other open step, or
 * the reader may not edit the plan. A step keeps its number in the plan.
 */
export function stepMoves(o: { items: readonly { id: string; state: string; position: number; text: string }[]; on?: string; category: string | undefined; mayEdit: boolean }): { words: string; steps: { id: string; n: number; text: string }[] } | undefined {
  const free = moveGuard.off()
  if (!free && (!o.mayEdit || !o.category || o.category === 'done' || o.category === 'closed')) return undefined
  const live = o.items.filter((i) => i.state !== 'dropped').sort((a, b) => a.position - b.position)
  const steps = live.flatMap((i, n) => ((free || i.state === 'open') && i.id !== o.on ? [{ id: i.id, n: n + 1, text: i.text }] : []))
  if (!steps.length) return undefined
  return { words: o.items.some((i) => i.id === o.on) ? 'Move…' : 'Put it on a step…', steps }
}

/**
 * The summary's row under the Goal: the ticket's step, its place in the
 * arc's plan, its words, its Done when and Details, or that it is on none,
 * or on one since dropped; and, for a person who may edit the plan, the
 * open steps to move it onto (BAT-182). A plan with no step has no row, nor
 * has a ticket on none once the arc is finished.
 */
export function PlanStepRow({ plan, rowClass, labelClass }: { plan: PlanPlace; rowClass: string; labelClass: string }) {
  const { ticket, version, arc, item } = plan
  const items = useApi(itemsKey(arc), () => readItems(arc)).data?.items
  const category = useTicket(arc).data?.ticket.category
  const m = useSession().membership(wsOfTicket(ticket))
  const [open, setOpen] = useState(false)
  const id = useId()
  const toast = useToast()
  const idem = useIdemKey()
  const move = useSubmit(async (to: { id: string; n: number }) => {
    try {
      await idem.send(ticket, { expected_version: version, fields: { from_item: to.id } }, (body) => call(() => api.PATCH('/v1/tickets/{key}', { params: { path: { key: ticket } }, body })))
      toast(`${ticket} is on step ${to.n} of ${arc}’s plan.`, 'success')
    } finally {
      // Refused too: the ticket or the plan moved since they were read.
      for (const k of [keys.ticket(ticket), keys.ticket(arc), itemsKey(arc), `arc.children:${arc}`]) invalidate(k)
    }
  })
  if (!items) return null
  const step = item ? stepIn(items, item) : undefined
  const finished = category === 'done' || category === 'closed'
  if (!step?.n && (finished || !items.some((i) => i.state !== 'dropped'))) return null
  const may = stepMoves({ items, on: step?.row.id, category, mayEdit: m?.access !== 'viewer' && arcsLevel(m?.access, m?.arcs) === 'edit' })
  const it = step?.row
  const plansArc = <Link to={planHref(arc)}>{arc}</Link>
  return (
    <div className={rowClass} data-testid="summary-from-plan">
      <span className={labelClass}>Plan step</span>
      <div className={s.value}>
        <div className={s.line}>
          <p className={s.head}>
            {step?.n ? (
              <>
                {plansArc} · step {step.n} of {step.of}
              </>
            ) : (
              <>
                On {step ? 'a dropped step' : 'no step'} of {plansArc}’s plan
              </>
            )}
          </p>
          {may && (
            <Popover label={may.words} name={step ? `${may.words} onto another step` : undefined} size="sm" align="start" fixed panelClassName={s.steps} testid="plan-step-move">
              {(close) =>
                may.steps.map((to) => (
                  <PopoverItem
                    key={to.id}
                    icon={<span className={s.n}>{to.n}</span>}
                    onClick={() => {
                      close()
                      void move.run(to)
                    }}
                    testid="plan-step-choice"
                  >
                    {to.text}
                  </PopoverItem>
                ))
              }
            </Popover>
          )}
        </div>
        <ProblemNotice error={move.error} />
        {it && <p className={s.step}>{it.text}</p>}
        {it && !!step?.n && (it.done_when || it.has_detail) && (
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
        {it?.has_detail && !!step?.n && open && <StepDetail arc={arc} row={it} id={id} className={s.detail} />}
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
