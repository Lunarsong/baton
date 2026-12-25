// The line over a project's tickets that are on no step (BAT-182, BAT-D125):
// how many there are and one press that asks the agent that wrote the plan
// to put each where it belongs; then that it is asked, and once it answered
// what it did and its own words on the rest. The ask is a question to the
// agent, marked sort_steps, so it reaches the agent as any question does.
// With no agent to ask it points at the ticket's own page, never a button
// that asks nobody. For a person who may edit the plan, on a project that is
// not finished; its words are lib/sortSteps.ts's.
import { useEffect, useRef } from 'react'
import { Link } from 'react-router'
import { api, ApiError, call } from '../../api/client'
import { getEntry } from '../../api/queries'
import { invalidate, useApi } from '../../api/useApi'
import { ProblemNotice } from '../../components/ProblemNotice'
import type { ArcChild, PlanGroup } from '../../lib/arcPage'
import { askNames, askText, offersAsk, sortLine, type SortAsk, type SortPlanner } from '../../lib/sortSteps'
import { useIdemKey, useSubmit } from '../../lib/useSubmit'
import { Button } from '../../ui/Button'
import { usePlanner } from './ArcPage'
import s from './SortLine.module.css'

/** The key the project's ask is read under: the page's feed reads it again. */
export const sortAskKey = (arc: string) => `arc.sort:${arc}`

/** The project's ask that stands, else the last one answered, and its answer; one withdrawn or closed was never answered. Pages stop at the first. */
async function readSortAsk(arc: string): Promise<SortAsk | null> {
  let cursor: string | undefined
  do {
    const page = await call(() => api.GET('/v1/tickets/{key}/entries', { params: { path: { key: arc }, query: { sort_steps: true, state: 'all', limit: 200, cursor } } }))
    const marked = page.entries ?? []
    const row = marked.find((r) => r.state === 'open') ?? marked.find((r) => r.state === 'answered')
    if (row) {
      const answer = row.state === 'answered' ? row.why : undefined
      const [ask, by] = await Promise.all([getEntry(arc, row.id), answer?.by ? getEntry(arc, answer.by).catch(() => undefined) : undefined])
      return {
        id: row.id,
        to: ask.fields.addressee ?? row.addressee ?? '',
        at: row.created_at,
        ...askNames(ask.body),
        answer: row.state === 'answered' ? { entry: by?.id, by: by?.created.by.handle ?? answer?.actor ?? '', at: by?.created.at ?? answer?.at ?? row.created_at, words: by?.body } : undefined,
      }
    }
    cursor = page.next_cursor
  } while (cursor)
  return null
}

/** Who can sort them: whoever the page names as the planner, an agent with a live connection; read only while the ask is offered. */
function useSortPlanner(ws: string, arc: string, offered: boolean): SortPlanner | undefined {
  const hold = usePlanner(arc)
  const agent = hold.data && !hold.data.human ? hold.data.actor : undefined
  const member = useApi(offered && agent ? `member.live:${ws}:${agent}` : null, () =>
    call(() => api.GET('/v1/workspaces/{ws}/members/{handle}', { params: { path: { ws, handle: agent! } } })).then((r) => r.member),
  )
  if (!agent) return hold.data || hold.at !== undefined || hold.error ? { live: false } : undefined
  // One that left the workspace is not found, and has no connection to it.
  if (member.error) return { handle: agent, live: false }
  return member.data && { handle: agent, live: !!member.data.live_connection && !member.data.disabled }
}

/**
 * The line, over the tickets added after the plan. children are the
 * project's tickets and groups its live steps; none are those on no step.
 * With none left, alone draws it in their section's place.
 */
export function SortLine({ ws, arc, children, groups, none, now, alone, className }: { ws: string; arc: string; children: readonly ArcChild[]; groups: readonly Pick<PlanGroup, 'item'>[]; none: readonly ArcChild[]; now: number; alone?: boolean; className?: string }) {
  const read = useApi(sortAskKey(arc), () => readSortAsk(arc))
  const ask = read.data ?? undefined
  const steps = groups.flatMap((g, i) => (g.item.state === 'open' ? [{ id: g.item.id, n: i + 1, text: g.item.text }] : []))
  const at = { none: none.map((c) => c.key), openSteps: steps.map((x) => x.id), ask }
  const planner = useSortPlanner(ws, arc, read.data !== undefined && offersAsk(at))
  const idem = useIdemKey()
  const said = useRef<HTMLParagraphElement>(null)
  const pressed = useRef(false)
  const send = useSubmit(async (to: string) => {
    try {
      await idem.send(arc, { type: 'question' as const, body: askText({ ws, arc, tickets: at.none, steps, tag: Date.now().toString(36) }), fields: { addressee: to, sort_steps: true } }, (body) => call(() => api.POST('/v1/tickets/{key}/entries', { params: { path: { key: arc } }, body })))
    } catch (e) {
      // Someone else pressed first: theirs stands, and the line shows it.
      if (!(e instanceof ApiError && e.code === 'already_asked')) throw e
    } finally {
      pressed.current = true
      invalidate(sortAskKey(arc))
    }
  })
  // The button goes once the ask stands: focus goes on to the line that says so.
  const standing = !!ask && !ask.answer
  useEffect(() => {
    if (!standing || !pressed.current) return
    pressed.current = false
    if (!document.activeElement || document.activeElement === document.body) said.current?.focus()
  }, [standing])
  if (read.data === undefined) return null
  const on = new Set(groups.map((g) => g.item.id))
  const line = sortLine({ ...at, children: children.map((c) => ({ key: c.key, onStep: !!c.fromItem && on.has(c.fromItem) })), planner, now })
  if (!line.said && !line.offer) return null
  const box = (
    <div className={alone ? `${s.box} ${s.alone}` : s.box} data-testid="arc-sort">
      {/* The answer, said as it comes and without the time, which moves on each minute; what a press did is said by the focus it moves. */}
      <span className="sr-only" role="status">
        {ask?.answer && line.said?.lead}
      </span>
      <div className={s.said}>
        {line.said && (
          <p ref={said} tabIndex={-1} data-testid="arc-sort-said">
            <b>{line.said.lead}</b>
            {line.said.rest}
            {line.said.whole && (
              <>
                {' '}
                <Link to={`/t/${arc}#entry-${line.said.whole}`}>Read the whole answer</Link>
              </>
            )}
          </p>
        )}
      </div>
      {line.offer && (
        <div className={s.offer} data-testid="arc-sort-offer">
          <p>
            <b>{line.offer.lead}</b> {line.offer.rest}
          </p>
          {line.offer.ask && (
            <Button variant="primary" size="sm" className={s.ask} busy={send.busy} onClick={() => void send.run(line.offer!.ask!)} data-testid="arc-sort-ask">
              Ask {line.offer.ask} to sort {none.length === 1 ? 'it' : 'them'}
            </Button>
          )}
        </div>
      )}
      <ProblemNotice error={send.error} />
    </div>
  )
  return alone ? (
    <section className={className} data-testid="arc-sorted">
      {box}
    </section>
  ) : (
    box
  )
}
