// The hand-off's own parts (ticket-2d.html, "handing off" and "a hand-off
// refused"; slice 2d plan, section 6): the writer's open items, each with
// Keep, Done, Drop or Move; Also edit the summary; Also move to…, with
// other people's open items listed as information. The composer sends them
// with the hand-off's fields as one handoff.write.

import { useState } from 'react'
import { ApiError } from '../../api/client'
import { useConfig, useTicket } from '../../api/queries'
import type { CurrentView, ItemRow, MemberView, TicketView } from '../../api/types'
import { ArrowRight } from '../../icons'
import { useApi } from '../../api/useApi'
import { wsOfTicket } from '../../lib/current'
import { afterChoice, afterLine, checkPlan, emptyPlan, moveFields, partitionItems, readyLine, settleIndex, settleList, type After, type HandoffPlan, type SettleTo } from '../../lib/handoff'
import { emptyInput, stateLabel } from '../../lib/workflow'
import { saidRedacted } from '../../lib/redacted'
import { ProblemNotice } from '../../components/ProblemNotice'
import { FieldInput } from '../../components/FieldInputs'
import { TicketPicker } from '../../components/TicketPicker'
import { useSession } from '../../session'
import { Checkbox } from '../../ui/Check'
import { Select } from '../../ui/Select'
import { TextArea, TextField } from '../../ui/TextField'
import { cx } from '../../lib/cx'
import { useClaim } from './HoldLine'
import { itemsKey, readItems } from './ItemsBlock'
import s from './Handoff.module.css'

const CHOICES: { to: SettleTo; label: string }[] = [
  { to: 'keep', label: 'Keep' },
  { to: 'done', label: 'Done' },
  { to: 'dropped', label: 'Drop' },
  { to: 'moved', label: 'Move' },
]

/** A ticket's open items, the reader's own (ticket.Mine: the handle, or a role held) apart from other people's. Reads only while active. */
function useOpenItems(ticket: string, active: boolean) {
  const ws = wsOfTicket(ticket)
  const { me, membership } = useSession()
  // The items block's own fetcher: the key holds one, so every reader of it reads cut rows whole (readItems).
  const items = useApi(active ? itemsKey(ticket) : null, () => readItems(ticket))
  return { ...partitionItems(items.data?.items ?? [], me?.person.handle ?? '', membership(ws ?? '')?.roles ?? []), reload: items.reload }
}

/** The hand-off's plan and what it reads: the ticket, its items, the writer's roles. Reads only while the draft is a hand-off. */
export function useHandoff(ticket: string, active: boolean, moveTo?: string) {
  const ws = wsOfTicket(ticket)
  const view = useTicket(active ? ticket : undefined)
  const config = useConfig(active ? ws : undefined)
  const items = useOpenItems(ticket, active)
  const [plan, setPlan] = useState<HandoffPlan>(() => emptyPlan(moveTo))
  const { mine, others } = items
  const t = view.data?.ticket
  const targets = view.data?.next_transitions ?? []
  const target = targets.find((x) => x.to === plan.to)
  const cfg = config.data?.config
  // The fields the chosen move still needs, asked for in the card and sent with the move.
  const fields = moveFields(cfg, targets, plan.to, plan.summaryOn)
  const errors = active ? checkPlan(mine, plan, !!target?.needs?.includes('reason'), fields, ticket, target?.needs ?? []) : {}
  // The claim's fate after the hand-off is the writer's to pick only while
  // they hold the claim (ticket-3.html); Park needs an open wait.
  const { me } = useSession()
  const live = useClaim(active ? ticket : undefined).data?.active ?? undefined
  const holds = !!live && !!live.human && live.actor === me?.person.handle
  const waits = view.data?.current?.waits
  const openWaits = waits?.count ?? 0
  const { after, parkOff } = afterChoice(plan.after, holds, openWaits)
  return {
    ws,
    plan,
    holds,
    after,
    parkOff,
    openWaits,
    firstWait: waits?.waits?.[0],
    role: live?.role || undefined,
    setPlan,
    mine,
    others,
    errors,
    targets,
    fields,
    cfg,
    t,
    versions: { ticket: t?.version ?? 0, summary: view.data?.current?.summary.version ?? 0 },
    /** The settle entries as they would be sent: a refusal's settle[i] names the i-th. */
    sent: () => settleList(mine, plan),
    reset: () => setPlan(emptyPlan()),
    reload: () => Promise.all([view.reload(), items.reload()]),
  }
}

export type Handoff = ReturnType<typeof useHandoff>

/** The item a refusal names, by its settle index, and the refusal's words. */
export function refusedItem(h: Handoff, error: unknown): { id: string; detail: string } | undefined {
  const p = (error as { problem?: { field?: string; detail?: string } } | undefined)?.problem
  const i = settleIndex(p?.field)
  const e = i === undefined ? undefined : h.sent()[i]
  return e ? { id: e.id, detail: p?.detail ?? '' } : undefined
}

function SettleRow({ it, h, n, error, refused }: { it: ItemRow; h: Handoff; n: number; error?: string; refused?: string }) {
  const c = h.plan.settle[it.id] ?? { reason: '', ticket: '' }
  const set = (patch: Partial<typeof c>) => h.setPlan((p) => ({ ...p, settle: { ...p.settle, [it.id]: { ...c, ...patch } } }))
  const bad = !!refused || !!error
  const errId = `ho-err-${n}`
  return (
    <li className={cx(s.row, bad && s.bad)} data-testid="handoff-item" data-item={it.id}>
      <span className={s.text}>{it.text}</span>
      <fieldset className={s.seg}>
        <legend className="sr-only">{it.text}</legend>
        {CHOICES.map((ch) => (
          <label key={ch.to}>
            <input type="radio" name={`settle-${n}`} value={ch.to} checked={c.to === ch.to} onChange={() => set({ to: ch.to })} />
            {ch.label}
          </label>
        ))}
      </fieldset>
      {c.to === 'moved' && (
        <div className={s.wide}>
          <TicketPicker
            label="Move it to"
            addLabel="The ticket it moves to"
            max={1}
            value={c.ticket ? [c.ticket.trim().toUpperCase()] : []}
            onChange={(keys) => set({ ticket: keys[0] ?? '' })}
            invalid={bad}
            describedBy={bad ? errId : undefined}
            testid={`settle-ticket-${n}`}
          />
        </div>
      )}
      {(c.to === 'dropped' || c.to === 'moved') && (
        <TextField className={s.wide} label="Why" name={`settle-reason-${n}`} value={c.reason} onChange={(e) => set({ reason: e.target.value })} maxLength={200} />
      )}
      {bad && (
        <p className={s.err} id={errId} data-testid="handoff-item-error">
          {refused || error}
        </p>
      )}
    </li>
  )
}

/** The writer's open items, Also edit the summary and Also move to…, under the hand-off's own fields. */
export function HandoffExtras({ h, checked, error }: { h: Handoff; checked: boolean; error?: unknown }) {
  const refused = refusedItem(h, error)
  const from = h.t?.state ?? ''
  const fromName = stateLabel(h.cfg, from)
  const plan = h.plan
  const set = (patch: Partial<HandoffPlan>) => h.setPlan((p) => ({ ...p, ...patch }))
  return (
    <>
      {h.mine.length > 0 && (
        <>
          <p className={s.h3} id="ho-items">
            Your open items · {h.mine.length}
          </p>
          <ul className={s.settle} aria-labelledby="ho-items" data-testid="handoff-items">
            {h.mine.map((it, n) => (
              <SettleRow key={it.id} it={it} h={h} n={n} error={checked ? h.errors[it.id] : undefined} refused={refused?.id === it.id ? refused.detail : undefined} />
            ))}
          </ul>
        </>
      )}
      <div className={s.also}>
        <div className={s.alsoRow}>
          <Checkbox label="Also edit the summary" checked={plan.summaryOn} onChange={(e) => set({ summaryOn: e.target.checked })} data-testid="handoff-summary-on" />
          {plan.summaryOn && (
            <div className={s.alsoFields}>
              <TextArea label="Status" name="ho-status" rows={2} value={plan.status} onChange={(e) => set({ status: e.target.value })} maxLength={600} error={checked ? h.errors.summary : undefined} />
              <TextField label="Next step" name="ho-next-step" value={plan.nextStep} onChange={(e) => set({ nextStep: e.target.value })} maxLength={300} />
            </div>
          )}
        </div>
        <div className={s.alsoRow}>
          <Checkbox label="Also move to…" checked={plan.moveOn} onChange={(e) => set({ moveOn: e.target.checked })} data-testid="handoff-move-on" />
          {plan.moveOn && (
            <div className={s.alsoFields}>
              <Select
                label={`Move ${h.t?.key ?? ''} to`}
                hideLabel
                name="ho-move"
                value={plan.to}
                onChange={(e) => set({ to: e.target.value })}
                options={[{ value: '', label: 'Choose…' }, ...h.targets.map((x) => ({ value: x.to, label: `${stateLabel(h.cfg, x.to)}${x.human_only ? ' · human only' : ''}` }))]}
                hint={`Only the moves ${fromName} allows. The move checks only your own open items, and this hand-off settles them.`}
                error={checked ? h.errors.move : undefined}
                data-testid="handoff-move"
              />
              {h.targets.find((x) => x.to === plan.to)?.needs?.includes('reason') && (
                <TextField label="Reason for the move" name="ho-move-reason" value={plan.moveReason} onChange={(e) => set({ moveReason: e.target.value })} />
              )}
              {h.fields.length > 0 && (
                <div className={s.moveFields} data-testid="handoff-move-fields">
                  {h.fields.map((sp) => (
                    <FieldInput
                      key={sp.path}
                      spec={sp}
                      ws={h.ws}
                      value={plan.fields[sp.path] ?? emptyInput(sp)}
                      onChange={(v) => h.setPlan((p) => ({ ...p, fields: { ...p.fields, [sp.path]: v } }))}
                      error={checked ? h.errors[sp.path] : undefined}
                    />
                  ))}
                </div>
              )}
              <OthersNote ticket={h.t?.key ?? ''} others={h.others} testid="handoff-others" />
            </div>
          )}
        </div>
      </div>
      {h.holds && <AfterRow h={h} />}
    </>
  )
}

const AFTERS: { to: After; label: string }[] = [
  { to: 'keep', label: 'Keep holding' },
  { to: 'release', label: 'Release' },
  { to: 'park', label: 'Park' },
]

/** The claim's fate after the hand-off (ticket-3.html): Keep holding, Release or Park, Park off without an open wait and saying so, and who picks the ticket up. */
function AfterRow({ h }: { h: Handoff }) {
  const key = h.t?.key ?? ''
  const words = afterLine({
    after: h.after,
    state: stateLabel(h.cfg, h.t?.state ?? ''),
    openWaits: h.openWaits,
    wait: h.firstWait,
    assignees: h.t?.assignees ?? [],
    role: h.role,
  })
  return (
    <div className={s.after} data-testid="handoff-after">
      <p className={s.h3} id="ho-after">
        Your claim, after the hand-off
      </p>
      <fieldset className={s.seg} aria-labelledby="ho-after" aria-describedby={h.parkOff ? 'park-why' : undefined}>
        <legend className="sr-only">Your claim, after the hand-off</legend>
        {AFTERS.map((a) => {
          const off = a.to === 'park' && h.parkOff
          return (
            <label key={a.to} aria-disabled={off || undefined}>
              <input type="radio" name="ho-after" value={a.to} checked={h.after === a.to} disabled={off} onChange={() => h.setPlan((p) => ({ ...p, after: a.to }))} />
              {a.label}
            </label>
          )
        })}
      </fieldset>
      {h.parkOff && (
        <p className={s.hint} id="park-why">
          Park needs an open wait: {key} waits on nothing. Add a wait to park it.
        </p>
      )}
      <p className={s.ready} data-testid="handoff-after-line">
        <ArrowRight size={14} aria-hidden="true" />
        <span>
          <b>Who picks it up:</b> {words}
        </span>
      </p>
    </div>
  )
}

/** The composer bar's line: what the one command does, in order, ending with the claim's fate. */
export function oneCommand(after: After): string {
  if (after === 'keep') return ONE_COMMAND
  return `One command: your items first, then the hand-off, the summary and the move, then the ${after}. If one part is refused, none is stored.`
}

/** The hand-off's button, naming the claim's fate. */
export const handoffButton = (after: After) => (after === 'keep' ? 'Hand off' : `Hand off and ${after}`)

/** Other people's open items on a ticket, as information under a move: they never block it (R170). Nothing when there are none. */
function OthersNote({ ticket, others, testid }: { ticket: string; others: readonly ItemRow[]; testid: string }) {
  if (!others.length) return null
  return (
    <div role="note" className={s.info} data-testid={testid}>
      <b>Also open on {ticket}, for your information:</b>{' '}
      {others.map((it, i) => (
        <span key={it.id}>
          {i > 0 ? '; ' : ''}“{it.text}”{it.owner ? `, ${it.owner.startsWith('role:') ? `kept for role ${it.owner.slice(5)}` : `${it.owner}’s`}` : ''}
        </span>
      ))}
      . Other people’s open items never block the move.
    </div>
  )
}

/** The move dialog's list of other people's open items (plan section 6, R170): read while the dialog shows. */
export function OthersInMove({ ticket }: { ticket: string }) {
  const { others } = useOpenItems(ticket, true)
  return <OthersNote ticket={ticket} others={others} testid="move-others" />
}

/** A refused hand-off's notice title: one command, so nothing of it is stored (ticket-2d.html, "a hand-off refused"). */
export const HANDOFF_REFUSED = 'Nothing was handed off. What you wrote is kept, to send again.'

/** The notice's title for a hand-off's error: only a refusal (4xx) says nothing was stored; an outcome not known says nothing of it. */
export function refusedTitle(error: unknown): string | undefined {
  return error instanceof ApiError && error.status >= 400 && error.status < 500 ? HANDOFF_REFUSED : undefined
}

/** A hand-off's refusal. One whose summary edit writes over a redaction says so in the page's words; handing off again says its writer has seen it. */
export function HandoffRefused({ error, ticket }: { error: unknown; ticket: string }) {
  const brief = saidRedacted(error) ? `Words of ${ticket}’s summary were redacted, and yours may still hold them. Your text is kept: take them out, then hand off again.` : undefined
  return <ProblemNotice error={error} title={refusedTitle(error)} brief={brief} />
}

/** The hand-off card's last line: what one command does, then Cancel and Hand off. */
export const ONE_COMMAND = 'One command: your items first, then the hand-off, the summary and the move. If one part is refused, none is stored.'

/**
 * The line under the newest hand-off that says who picks the ticket up
 * (ticket-2d.html; R169, R170): ready_for=me as the ticket's assignees and
 * the hand-off's role find it, in words (lib/handoff readyLine).
 */
export function ReadyLine({ t, cur, members, wsName }: { t: TicketView; cur: CurrentView; members: readonly MemberView[]; wsName?: string }) {
  const words = readyLine({
    category: t.category,
    openWaits: cur.waits?.count ?? 0,
    assignees: (t.assignees ?? []).map((a) => ({ handle: a, agent: members.find((m) => m.handle === a)?.kind === 'agent' })),
    role: cur.last_handoff?.by.role,
    workspace: wsName || (wsOfTicket(t.key) ?? ''),
  })
  if (!words) return null
  return (
    <p className={s.ready} data-testid="ready-line">
      <ArrowRight size={14} aria-hidden="true" />
      <span>
        <b>Who picks it up:</b> {words}
      </span>
    </p>
  )
}
