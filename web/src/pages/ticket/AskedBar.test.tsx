// @vitest-environment jsdom
// The bar and the mark's rules (R277, asked-prominence.html B with A): which
// of the viewer's You asked rows wait on a ticket, the answer each marks,
// the question's first words, two bars then "N more answers wait on you",
// and an answer that waits drawn whole, never collapsed. The bar's actions
// are You asked's own: the same Accept call and toast.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { EntryRow, OwedRow } from '../../api/types'
import { drawnCollapsed, groupStream } from '../../lib/entries'
import { clock } from '../../lib/format'
import { ToastProvider } from '../../ui/Toast'
import { barsOf, firstWords, moreWords, waitingAnswers, waitingOn } from '../needs/asked'
import { AskedBars } from './AskedBar'

const post = vi.fn(async (..._a: unknown[]) => ({ data: {} }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (...a: unknown[]) => post(...a), GET: vi.fn() } }
})
vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, useConfig: () => ({ data: undefined }) }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => ({ roles: ['lead'] }), isAdmin: () => false }
  return { ...real, useSession: () => session }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  post.mockClear()
})

const at = Date.UTC(2026, 10, 4, 10, 52)
const ask = (n: number, x: Partial<OwedRow> = {}): OwedRow =>
  ({
    kind: 'question',
    section: 'answer',
    read: 'entry.get',
    workspace: 'PA',
    ticket: 'PA-31',
    object: `e_q${n}`,
    state: 'answered',
    since: at,
    what: 'Did October’s export include refunds? The accounts close the month on Friday.',
    answer: { by: 'impl-2', at, text: 'Yes.', entry: `e_a${n}` },
    ...x,
  }) as OwedRow

function mount(node: React.ReactNode) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <ToastProvider>{node}</ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

describe('the answers that wait on the viewer (R277)', () => {
  it('are the ticket’s You asked rows answered with their answer, nothing else', () => {
    const rows = [ask(1), ask(2, { ticket: 'PA-9' }), ask(3, { state: 'open', answer: undefined }), ask(4, { answer: undefined }), ask(5, { kind: 'decision' })]
    expect(waitingOn(rows, 'PA-31').map((r) => r.object)).toEqual(['e_q1'])
    expect(waitingOn(undefined, 'PA-31')).toEqual([])
  })

  it('mark the answer the row names, else the stream’s answer to its question, else nothing', () => {
    const named = ask(1)
    const unnamed = ask(2, { answer: { by: 'impl-2', at, text: 'Yes.' } })
    const lost = ask(3, { answer: { by: 'impl-2', at, text: 'Yes.' } })
    const m = waitingAnswers([named, unnamed, lost], new Map([['e_note2', 'e_q2']]))
    expect([...m].map(([id, r]) => [id, r.object])).toEqual([
      ['e_a1', 'e_q1'],
      ['e_note2', 'e_q2'],
    ])
  })

  it('show two bars, then “N more answers wait on you”', () => {
    expect(barsOf([1])).toEqual({ shown: [1], rest: [] })
    expect(barsOf([1, 2])).toEqual({ shown: [1, 2], rest: [] })
    expect(barsOf([1, 2, 3, 4])).toEqual({ shown: [1, 2], rest: [3, 4] })
    expect(moreWords(1)).toBe('1 more answer waits on you')
    expect(moreWords(2)).toBe('2 more answers wait on you')
  })

  it('name the question by its first words: its first sentence, or its words cut at a space', () => {
    expect(firstWords('Did October’s export include refunds? The accounts close the month on Friday.')).toBe('Did October’s export include refunds?')
    expect(firstWords('Which file?')).toBe('Which file?')
    expect(firstWords('Is the export in   the shared\nfolder')).toBe('Is the export in the shared folder')
    expect(firstWords('Is the export in the shared folder', 80, true)).toBe('Is the export in the shared folder…')
    const long = 'Should the refunds that crossed into November sit in October’s file with a flag, as the accounts agreed last quarter, or move?'
    expect(firstWords(long)).toBe('Should the refunds that crossed into November sit in October’s file with a flag…')
    expect(firstWords('See ![the chart](attachment:at_1) now? Then tell me.')).toBe('See (picture) now?')
    // Words already cut drop an opener the cut left open; words not cut keep it (R286).
    expect(firstWords('Run `baton export --level', 80, true)).toBe('Run baton export --level…')
    expect(firstWords('Run `baton export --level')).toBe('Run `baton export --level')
  })

  it('quotes a question that starts with a fenced block by its plain words (R283, BAT-91)', () => {
    const long = 'Three levels: the summary row for each month, the line per order with its refunds and chargebacks, and the raw export.'
    expect(firstWords(['```', long, '```', '', 'Which level should the accounts file start from?'].join('\n'))).toBe('Three levels: the summary row for each month, the line per order with its…')
    expect(firstWords('```\nWhich file?\n```')).toBe('Which file?')
    expect(firstWords('## **Which** `snake_case` file?')).toBe('Which snake_case file?')
  })

  it('is never drawn collapsed: an aged answer that waits is an entry of its own, not a line in a run', () => {
    const aged = (id: string, type = 'note') => ({ id, type, author: 'impl-2', state: 'open', why: { reason: 'aged' } }) as unknown as EntryRow
    const rows = [aged('e_n1'), aged('e_a'), aged('e_n2')]
    const none = new Map<string, EntryRow[]>()
    expect(drawnCollapsed(rows[1], none)).toBe(true)
    expect(drawnCollapsed(rows[1], none, new Set(['e_a']))).toBe(false)
    expect(groupStream(rows, (r) => drawnCollapsed(r, none)).map((it) => it.kind)).toEqual(['run'])
    expect(groupStream(rows, (r) => drawnCollapsed(r, none, new Set(['e_a']))).map((it) => (it.kind === 'entry' ? it.row.id : it.kind))).toEqual(['e_n1', 'e_a', 'e_n2'])
  })
})

describe('the bar', () => {
  it('says who answered, the question’s first words and the answer’s time, with Accept the primary, Reply, Reopen and Show answer', () => {
    const onShow = vi.fn()
    const onReply = vi.fn()
    const host = mount(<AskedBars rows={[ask(1)]} now={at + 60_000} entryOf={(r) => r.answer!.entry!} onReply={onReply} onShow={onShow} />)
    const bars = host.querySelectorAll<HTMLElement>('[data-testid="asked-bar"]')
    expect(bars).toHaveLength(1)
    expect(bars[0].dataset.entry).toBe('e_a1')
    expect(bars[0].querySelector('h2')!.textContent).toBe('impl-2 answered your question')
    expect(bars[0].getAttribute('aria-labelledby')).toBe(bars[0].querySelector('h2')!.id)
    expect(bars[0].querySelector('[data-testid="asked-bar-line"]')!.textContent).toBe(`“Did October’s export include refunds?” · ${clock(at)}`)
    const accept = bars[0].querySelector<HTMLButtonElement>('[data-testid="needs-accept"]')!
    expect(accept.dataset.variant).toBe('primary')
    expect([...bars[0].querySelectorAll('button')].map((b) => b.dataset.testid)).toEqual(['needs-accept', 'needs-reply', 'needs-reopen', 'asked-show'])
    act(() => bars[0].querySelector<HTMLButtonElement>('[data-testid="asked-show"]')!.click())
    expect(onShow).toHaveBeenCalledWith(expect.objectContaining({ object: 'e_q1' }))
    act(() => bars[0].querySelector<HTMLButtonElement>('[data-testid="needs-reply"]')!.click())
    expect(onReply).toHaveBeenCalledWith(expect.objectContaining({ object: 'e_q1' }))
    expect(host.querySelector('[data-testid="asked-more"]')).toBeNull()
  })

  // The question may be marked answered after its answer was written; Accept still sends at.
  it('gives when the answer was written: the weekday and time within the week, else the day', () => {
    const line = (written: number) => {
      const r = ask(1)
      const host = mount(<AskedBars rows={[{ ...r, answer: { ...r.answer!, written } }]} now={at + 60_000} entryOf={(x) => x.answer!.entry!} onReply={vi.fn()} onShow={vi.fn()} />)
      return host.querySelector('[data-testid="asked-bar-line"]')!.textContent
    }
    const twoDays = at - 2 * 86_400_000
    expect(line(twoDays)).toBe(`“Did October’s export include refunds?” · ${new Date(twoDays).toLocaleDateString('en-GB', { weekday: 'short' })}\u00a0${clock(twoDays)}`)
    const old = at - 15 * 86_400_000
    expect(line(old)).toBe(`“Did October’s export include refunds?” · ${new Date(old).toLocaleDateString('en-GB', { day: 'numeric', month: 'short' }).replace(' ', '\u00a0')}`)
  })

  it('accepts as You asked does: the question’s marker, and the same toast', async () => {
    // The marker's at is when the question was answered, never when its answer was written.
    const host = mount(<AskedBars rows={[{ ...ask(1), answer: { ...ask(1).answer!, written: at - 86_400_000 } }]} entryOf={(r) => r.answer!.entry!} onReply={vi.fn()} onShow={vi.fn()} />)
    await act(async () => host.querySelector<HTMLButtonElement>('[data-testid="needs-accept"]')!.click())
    expect(post).toHaveBeenCalledWith('/v1/read-markers', { body: { scope: 'question', workspace: 'PA', entry: 'e_q1', at } })
    expect(document.body.textContent).toContain('You accepted impl-2’s answer on PA-31.')
  })

  it('shows none for no rows, two for two, and two with “1 more answer waits on you” for three, which opens the third', () => {
    expect(mount(<AskedBars rows={[]} entryOf={() => ''} onReply={vi.fn()} onShow={vi.fn()} />).querySelector('[data-testid="asked-bars"]')).toBeNull()
    expect(mount(<AskedBars rows={[ask(1), ask(2)]} entryOf={(r) => r.answer!.entry!} onReply={vi.fn()} onShow={vi.fn()} />).querySelectorAll('[data-testid="asked-bar"]')).toHaveLength(2)
    const host = mount(<AskedBars rows={[ask(1), ask(2), ask(3)]} entryOf={(r) => r.answer!.entry!} onReply={vi.fn()} onShow={vi.fn()} />)
    const shown = () => [...host.querySelectorAll<HTMLElement>('[data-testid="asked-bar"]')].map((b) => b.dataset.entry)
    expect(shown()).toEqual(['e_a1', 'e_a2'])
    const more = host.querySelector<HTMLButtonElement>('[data-testid="asked-more"]')!
    expect(more.textContent).toBe('1 more answer waits on you')
    expect(more.getAttribute('aria-expanded')).toBe('false')
    act(() => more.click())
    expect(more.getAttribute('aria-expanded')).toBe('true')
    expect(shown()).toEqual(['e_a1', 'e_a2', 'e_a3'])
    expect(document.getElementById(more.getAttribute('aria-controls')!)!.querySelector('[data-entry="e_a3"]')).not.toBeNull()
  })

  it('holds the page’s one primary: the first bar’s Accept; every other bar’s Accept is a plain button, opened ones too', () => {
    const host = mount(<AskedBars rows={[ask(1), ask(2), ask(3)]} entryOf={(r) => r.answer!.entry!} onReply={vi.fn()} onShow={vi.fn()} />)
    act(() => host.querySelector<HTMLButtonElement>('[data-testid="asked-more"]')!.click())
    const variants = [...host.querySelectorAll<HTMLElement>('[data-testid="asked-bar"]')].map((b) => [b.dataset.entry, b.querySelector<HTMLElement>('[data-testid="needs-accept"]')!.dataset.variant])
    expect(variants).toEqual([
      ['e_a1', 'primary'],
      ['e_a2', 'secondary'],
      ['e_a3', 'secondary'],
    ])
    expect(host.querySelectorAll('[data-variant="primary"]')).toHaveLength(1)
  })

  it('holds no primary while the approval call holds it (Review): every bar’s Accept is a plain button', () => {
    const host = mount(<AskedBars rows={[ask(1), ask(2)]} primary={false} entryOf={(r) => r.answer!.entry!} onReply={vi.fn()} onShow={vi.fn()} />)
    const accepts = [...host.querySelectorAll<HTMLElement>('[data-testid="needs-accept"]')].map((b) => b.dataset.variant)
    expect(accepts).toEqual(['secondary', 'secondary'])
    expect(host.querySelectorAll('[data-variant="primary"]')).toHaveLength(0)
  })
})
