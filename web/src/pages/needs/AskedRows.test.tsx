// @vitest-environment jsdom
// The Dashboard's rows for the asker (R241, R243, ask-choices.html question 1 B
// and 2 C): an answered question of the viewer's shows the answer, with
// Accept, Reply and Reopen; Accept sets the question marker, then closes a
// question ticket that holds no other open work by a move needing nothing,
// or only a reference, which the accepted answer fills; else the toast says
// why it stays open. FYI's reply row opens the entry, and Mark read moves
// the workspace's fyi marker to it.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { CheckRow, Config, OwedRow, Target } from '../../api/types'
import { clock, dayClock } from '../../lib/format'
import { ToastProvider } from '../../ui/Toast'
import { closeChoice } from './asked'
import { CheckRowView, OwedRowView } from './rows'

const post = vi.fn(async (..._a: unknown[]) => ({ data: { entry: { version: 5 } } }))
const get = vi.fn(async (..._a: unknown[]) => ({ data: ticket() }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (...a: unknown[]) => post(...a), GET: (...a: unknown[]) => get(...a) } }
})
const entryGet = vi.fn((_k: string, id: string) => (id === 'e_q' ? { id, version: 4, answers: ['e_a1', 'e_a2'], resolution: { entry: 'e_a2' } } : { id, body: 'Yes, all 214 refunds, read whole.' }))
const cfg = {
  workflow: { states: [{ name: 'backlog', category: 'backlog' }, { name: 'done', category: 'done' }, { name: 'wont-fix', category: 'closed' }] },
  fields: { result_ref: { type: 'reference' }, merged_revision: { type: 'revision' }, wont_fix_reason: { type: 'text' } },
} as unknown as Config
vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, getEntry: async (k: string, id: string) => entryGet(k, id), useConfig: () => ({ data: { config: cfg } }) }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => ({ roles: ['lead'] }), isAdmin: () => false }
  return { ...real, useSession: () => session }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
// jsdom draws nothing, so the answer's line is never cut by its box; More shows for the row's cut text.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
} as unknown as typeof ResizeObserver
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  post.mockClear()
  get.mockClear()
})

const at = Date.UTC(2026, 10, 4, 14, 5)
const free: Target[] = [{ to: 'wont-fix', needs: ['fields.wont_fix_reason'] }, { to: 'done', needs: [] }]
function ticket(next: Target[] = free, current: Record<string, unknown> = {}) {
  return { ticket: { key: 'PA-62', version: 3 }, next_transitions: next, current: { waits: { count: 0 }, items: { count: 0 }, open_questions: [], open_findings: [], ...current } }
}
const asked = {
  section: 'answer',
  kind: 'question',
  workspace: 'PA',
  ticket: 'PA-62',
  object: 'e_q',
  what: 'Did October’s export include refunds?',
  owed_by: 'impl-2',
  since: at - 25 * 60_000,
  state: 'answered',
  answer: { by: 'impl-2', at, text: 'Yes. Refunds are rows with a negative total.' },
} as OwedRow

function mount(node: React.ReactNode) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <ToastProvider>
          <ul>{node}</ul>
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

const flush = () =>
  act(async () => {
    for (let i = 0; i < 10; i++) await new Promise((r) => setTimeout(r, 0))
  })
const click = async (host: HTMLElement, testid: string) => {
  act(() => host.querySelector<HTMLButtonElement>(`[data-testid="${testid}"]`)!.click())
  await flush()
}
const posted = (suffix: string) => post.mock.calls.filter((c) => (c[0] as string).endsWith(suffix)).map((c) => (c[1] as { body: Record<string, unknown> }).body)

describe('You asked, an answered question', () => {
  it('shows whom it asked, when, the answer, and Accept, Reply and Reopen; no Withdraw', () => {
    const host = mount(<OwedRowView r={asked} now={at + 60_000} kindOf={() => 'agent'} onChanged={vi.fn()} testid="needs-asked-row" asked />)
    expect(host.querySelector('[data-testid="needs-row-meta"]')?.textContent).toBe(`to impl-2asked ${clock(asked.since)}answered ${clock(at)}`)
    expect(host.querySelector('[data-testid="needs-answer"]')?.textContent).toBe('impl-2’s answer:Yes. Refunds are rows with a negative total.')
    // When the answer was written, two days before it was marked the answer: the weekday and time.
    const written = at - 2 * 86_400_000
    const earlier = mount(<OwedRowView r={{ ...asked, answer: { ...asked.answer!, written } }} now={at + 60_000} kindOf={() => 'agent'} onChanged={vi.fn()} asked />)
    expect(earlier.querySelector('[data-testid="needs-row-meta"]')?.textContent).toBe(`to impl-2asked ${clock(asked.since)}answered ${new Date(written).toLocaleDateString('en-GB', { weekday: 'short' })}\u00a0${clock(written)}`)
    // Asked on an earlier day: the asking says its day too.
    const old = mount(<OwedRowView r={{ ...asked, since: written - 86_400_000, answer: { ...asked.answer!, written } }} now={at + 60_000} kindOf={() => 'agent'} onChanged={vi.fn()} asked />)
    expect(old.querySelector('[data-testid="needs-row-meta"]')?.textContent).toBe(`to impl-2asked ${dayClock(written - 86_400_000, at + 60_000)}answered ${dayClock(written, at + 60_000)}`)
    expect(dayClock(written - 86_400_000, at + 60_000)).toMatch(/^[A-Z][a-z]{2}\u00a0\d\d:\d\d$/)
    expect([...host.querySelectorAll('button, a[data-testid]')].map((b) => b.getAttribute('data-testid'))).toEqual(['needs-row-link', 'needs-accept', 'needs-reply', 'needs-reopen'])
    expect(host.querySelector<HTMLAnchorElement>('[data-testid="needs-reply"]')!.getAttribute('href')).toBe('/t/PA-62?reply=e_q')
    expect(host.textContent).not.toContain('Withdraw')
  })

  it('a row cut to its budget shows what it holds without reading more; More opens the answer whole in the row, and Less closes it (R250, R263)', async () => {
    const cut = 'Yes. Refunds are rows with a negative total, and the export keeps…'
    const [gets, reads] = [get.mock.calls.length, entryGet.mock.calls.length]
    const host = mount(<OwedRowView r={{ ...asked, truncated: true, answer: { ...asked.answer!, text: cut } }} now={at} kindOf={() => 'agent'} onChanged={vi.fn()} asked />)
    await flush()
    expect([get.mock.calls.length, entryGet.mock.calls.length]).toEqual([gets, reads])
    expect(host.querySelector('[data-testid="needs-answer"]')?.textContent).toBe(`impl-2’s answer:${cut}`)
    expect(host.querySelector('[data-testid="needs-read-all"]')).toBeNull()
    const more = () => host.querySelector<HTMLButtonElement>('[data-testid="needs-answer-more"]')!
    expect([more().textContent, more().getAttribute('aria-expanded')]).toEqual(['More', 'false'])
    await click(host, 'needs-answer-more')
    // The question, then the entry its resolution names: the answer, whole.
    expect(entryGet.mock.calls.slice(reads).map((c) => c[1])).toEqual(['e_q', 'e_a2'])
    expect(host.querySelector('[data-testid="needs-answer-whole"]')?.textContent?.trim()).toBe('Yes, all 214 refunds, read whole.')
    expect([more().textContent, more().getAttribute('aria-expanded')]).toEqual(['Less', 'true'])
    // Opening the ticket stays the row's own link, never a composer: here
    // the question's entry, as the row names no answer (R270); More led nowhere.
    expect(host.querySelector('[data-testid="needs-row-link"]')!.getAttribute('href')).toBe('/t/PA-62#entry-e_q')
    await click(host, 'needs-answer-more')
    expect(host.querySelector('[data-testid="needs-answer-whole"]')).toBeNull()
    expect(host.querySelector('[data-testid="needs-answer"]')?.textContent).toBe(`impl-2’s answer:${cut}`)
    expect(more().textContent).toBe('More')
    const whole = mount(<OwedRowView r={asked} now={at} kindOf={() => 'agent'} onChanged={vi.fn()} asked />)
    expect(whole.querySelector('[data-testid="needs-answer-more"]')).toBeNull()
  })

  it('Reopen says what it does, naming who answered, as its title and its accessible description (R263)', () => {
    const host = mount(<OwedRowView r={asked} now={at} kindOf={() => 'agent'} onChanged={vi.fn()} asked />)
    const reopen = host.querySelector<HTMLButtonElement>('[data-testid="needs-reopen"]')!
    const words = 'The answer doesn’t settle it: your question opens again for impl-2'
    expect(reopen.title).toBe(words)
    expect(document.getElementById(reopen.getAttribute('aria-describedby') ?? '')?.textContent).toBe(words)
  })

  it('Accept on a ticket that is no question ticket sets the question marker and moves nothing', async () => {
    const onChanged = vi.fn()
    const host = mount(<OwedRowView r={asked} now={at} kindOf={() => 'agent'} onChanged={onChanged} asked />)
    await click(host, 'needs-accept')
    expect(posted('/read-markers')).toEqual([{ scope: 'question', workspace: 'PA', entry: 'e_q', at }])
    expect(get).not.toHaveBeenCalled()
    expect(posted('/transition')).toHaveLength(0)
    expect(onChanged).toHaveBeenCalled()
    expect(document.body.textContent).toContain('You accepted impl-2’s answer on PA-62.')
  })

  it('Accept on a question ticket closes it after the marker, by the move needing nothing', async () => {
    const host = mount(<OwedRowView r={{ ...asked, question_ticket: true }} now={at} kindOf={() => 'agent'} onChanged={vi.fn()} asked />)
    await click(host, 'needs-accept')
    expect(post.mock.calls.map((c) => c[0])).toEqual(['/v1/read-markers', '/v1/tickets/{key}/transition'])
    expect(posted('/transition')[0]).toMatchObject({ to: 'done', expected_version: 3 })
    expect(posted('/transition')[0].fields).toBeUndefined()
    expect(document.body.textContent).toContain('PA-62 is closed: done.')
  })

  it('Accept fills a move needing only a reference with the accepted answer, the newest', async () => {
    get.mockResolvedValueOnce({ data: ticket([{ to: 'done', needs: [], needs_one_of: [['fields.merged_revision'], ['fields.result_ref']] }]) })
    const host = mount(<OwedRowView r={{ ...asked, question_ticket: true }} now={at} kindOf={() => 'agent'} onChanged={vi.fn()} asked />)
    await click(host, 'needs-accept')
    expect(posted('/transition')[0]).toMatchObject({ to: 'done', fields: { result_ref: 'e_a2' } })
  })

  it('Accept leaves a question ticket open that holds other open work, and the toast says why and links it', async () => {
    get.mockResolvedValueOnce({ data: ticket(free, { waits: { count: 1 } }) })
    const host = mount(<OwedRowView r={{ ...asked, question_ticket: true }} now={at} kindOf={() => 'agent'} onChanged={vi.fn()} asked />)
    await click(host, 'needs-accept')
    expect(posted('/read-markers')).toHaveLength(1)
    expect(posted('/transition')).toHaveLength(0)
    expect(document.body.textContent).toContain('You accepted impl-2’s answer. PA-62 stays open: it holds 1 open wait.')
    expect([...document.querySelectorAll('a')].some((a) => a.getAttribute('href') === '/t/PA-62' && a.textContent === 'PA-62')).toBe(true)
  })

  it.each([
    ['an open item', { items: { count: 2 } }, '2 open items'],
    ['another open question', { open_questions: [{ id: 'e_q' }, { id: 'e_q2' }] }, '1 other open question'],
    ['an open finding', { open_findings: [{ id: 'e_f' }] }, '1 open finding'],
  ])('Accept leaves a question ticket open that holds %s', async (_, current, words) => {
    get.mockResolvedValueOnce({ data: ticket(free, current) })
    const host = mount(<OwedRowView r={{ ...asked, question_ticket: true }} now={at} kindOf={() => 'agent'} onChanged={vi.fn()} asked />)
    await click(host, 'needs-accept')
    expect(posted('/transition')).toHaveLength(0)
    expect(document.body.textContent).toContain(`PA-62 stays open: it holds ${words}.`)
  })

  it('Reopen takes the question back to open at its version', async () => {
    const host = mount(<OwedRowView r={asked} now={at} kindOf={() => 'agent'} onChanged={vi.fn()} asked />)
    await click(host, 'needs-reopen')
    expect(posted('/state')).toEqual([expect.objectContaining({ state: 'open', expected_version: 4 })])
    expect(document.body.textContent).toContain('Your question on PA-62 is open again.')
  })
})

describe('You asked, an open question with a reply (R306)', () => {
  const replied = { ...asked, state: 'open', answer: { by: 'impl-1', at, entry: 'e_r', written: at, text: 'Refunds are rows with a negative total.' } } as OwedRow

  it('shows the newest reply, when it came, and Accept, Reply and Reopen', () => {
    const host = mount(<OwedRowView r={replied} now={at + 60_000} kindOf={() => 'agent'} onChanged={vi.fn()} asked />)
    expect(host.querySelector('[data-testid="needs-row-meta"]')?.textContent).toBe(`to impl-2asked ${clock(asked.since)}replied ${clock(at)}`)
    expect(host.querySelector('[data-testid="needs-answer"]')?.textContent).toBe('impl-1’s reply:Refunds are rows with a negative total.')
    expect([...host.querySelectorAll('button, a[data-testid]')].map((b) => b.getAttribute('data-testid'))).toEqual(['needs-row-link', 'needs-accept', 'needs-reply', 'needs-reopen'])
    expect(host.querySelector<HTMLButtonElement>('[data-testid="needs-reopen"]')!.title).toBe('The reply doesn’t settle it: your question stays open for impl-1')
    // An open question without a reply offers none of them.
    const bare = mount(<OwedRowView r={{ ...asked, state: 'open', answer: undefined }} now={at} kindOf={() => 'agent'} onChanged={vi.fn()} asked />)
    expect(bare.querySelector('[data-testid="needs-accept"]')).toBeNull()
  })

  it('Accept marks the question answered with the reply, at its version, and sets no marker', async () => {
    const onChanged = vi.fn()
    const host = mount(<OwedRowView r={replied} now={at} kindOf={() => 'agent'} onChanged={onChanged} asked />)
    await click(host, 'needs-accept')
    expect(posted('/state')).toEqual([{ state: 'answered', answer: 'e_r', as_read: replied.object, expected_version: 4, idempotency_key: expect.any(String) }])
    expect(posted('/read-markers')).toHaveLength(0)
    expect(onChanged).toHaveBeenCalled()
    expect(document.body.textContent).toContain('You accepted impl-1’s reply as the answer on PA-62.')
  })

  it('Accept on a question ticket closes it after, the reply filling a reference', async () => {
    get.mockResolvedValueOnce({ data: ticket([{ to: 'done', needs: [], needs_one_of: [['fields.result_ref']] }]) })
    const host = mount(<OwedRowView r={{ ...replied, question_ticket: true }} now={at} kindOf={() => 'agent'} onChanged={vi.fn()} asked />)
    await click(host, 'needs-accept')
    expect(post.mock.calls.map((c) => c[0])).toEqual(['/v1/tickets/{key}/entries/{id}/state', '/v1/tickets/{key}/transition'])
    expect(posted('/transition')[0]).toMatchObject({ to: 'done', fields: { result_ref: 'e_r' } })
  })

  it('Reopen sets the reply aside with the question marker at the reply; the question stays open', async () => {
    const host = mount(<OwedRowView r={replied} now={at} kindOf={() => 'agent'} onChanged={vi.fn()} asked />)
    await click(host, 'needs-reopen')
    expect(posted('/read-markers')).toEqual([{ scope: 'question', workspace: 'PA', entry: 'e_q', at }])
    expect(posted('/state')).toHaveLength(0)
    expect(document.body.textContent).toContain('Your question on PA-62 stays open.')
  })

  it('More reads the reply whole by its own entry', async () => {
    const reads = entryGet.mock.calls.length
    const host = mount(<OwedRowView r={{ ...replied, truncated: true }} now={at} kindOf={() => 'agent'} onChanged={vi.fn()} asked />)
    await click(host, 'needs-answer-more')
    expect(entryGet.mock.calls.slice(reads).map((c) => c[1])).toEqual(['e_r'])
  })
})

describe('closeChoice', () => {
  it('passes over moves of roles the asker lacks; a move needing more than a reference is why it stays open', () => {
    expect(closeChoice([{ to: 'done', needs: [], roles: ['reviewer'] }, { to: 'wont-fix', needs: [] }], cfg, ['lead'])).toEqual({ to: 'wont-fix' })
    expect(closeChoice([{ to: 'wont-fix', needs: ['fields.wont_fix_reason'] }], cfg, ['lead'])).toEqual({ why: 'its move to won’t fix needs a reason' })
    const shipped = { ...cfg, workflow: { states: [{ name: 'done', category: 'done', label: 'Shipped' }] } } as unknown as Config
    expect(closeChoice([{ to: 'done', needs: ['fields.merged_revision', 'reason'] }], shipped, [])).toEqual({ why: 'its move to Shipped needs a merged revision and a reason' })
    expect(closeChoice([{ to: 'done', needs: [] }], cfg, [])).toEqual({ to: 'done' })
    expect('why' in closeChoice([{ to: 'backlog', needs: [] }], cfg, [])).toBe(true)
  })
})

describe('FYI, a reply on a ticket you filed', () => {
  const reply = { id: 'e1.57', at, source: 'reply', workspace: 'PA', ticket: 'PA-60', object: 'e_r', title: 'A print view for invoices', entry_type: 'note', actor: 'coord-1', what: 'Layout B fits A4 and Letter.' } as CheckRow

  it('shows the ticket, "you filed it · a reply at", the reply; Open opens the entry, Mark read moves the fyi marker to it', async () => {
    const onChanged = vi.fn()
    const host = mount(<CheckRowView r={reply} now={at} testid="needs-fyi-row" onChanged={onChanged} />)
    expect(host.querySelector('a')?.textContent).toBe('PA-60A print view for invoices')
    expect(host.querySelector('[data-testid="needs-row-meta"]')?.textContent).toBe(`you filed ita reply at ${clock(at)}`)
    expect(host.querySelector('[data-testid="needs-reply-words"]')?.textContent).toBe('coord-1’s note:Layout B fits A4 and Letter.')
    expect(host.querySelector('[data-testid="needs-open"]')?.getAttribute('href')).toBe('/t/PA-60#entry-e_r')
    await click(host, 'needs-mark-read')
    expect(posted('/read-markers')).toEqual([{ scope: 'fyi', workspace: 'PA', seq: 57 }])
    expect(onChanged).toHaveBeenCalled()
  })

  it('names Baton as the author of a note the system wrote, which has no actor, and calls it a note, not a reply (BAT-247)', () => {
    const host = mount(<CheckRowView r={{ ...reply, actor: undefined, what: 'Merged from PA-9.' }} now={at} testid="needs-fyi-row" />)
    expect(host.querySelector('[data-testid="needs-row-meta"]')?.textContent).toBe(`you filed ita note at ${clock(at)}`)
    expect(host.querySelector('[data-testid="needs-reply-words"]')?.textContent).toBe('Baton:Merged from PA-9.')
  })
})

describe('FYI, a reply to an entry of the viewer (BAT-78)', () => {
  it('says who replied and when, not that the viewer filed the ticket', () => {
    const replied = { id: 'e1.60', at, source: 'replied', workspace: 'PA', ticket: 'PA-61', object: 'e_r', title: 'Receipts by email', entry_type: 'note', actor: 'lead', read: 'entry.get', what: 'Which refunds?' } as CheckRow
    const host = mount(<CheckRowView r={replied} now={at} testid="needs-fyi-row" />)
    expect(host.querySelector('[data-testid="needs-row-meta"]')?.textContent).toBe(`replied to you at ${clock(at)}`)
    expect(host.querySelector('[data-testid="needs-reply-words"]')?.textContent).toContain('Which refunds?')
  })

  it('says what a correction of a reply, an answer or a mention corrects (BAT-316)', () => {
    const words = (more: Partial<CheckRow>) => {
      const r = { id: 'e1.61', at, source: 'replied', workspace: 'PA', ticket: 'PA-61', object: 'e_c', title: 'Receipts by email', entry_type: 'correction', actor: 'lead', read: 'entry.get', what: 'Not Tuesday: Thursday.', ...more } as CheckRow
      const host = mount(<CheckRowView r={r} now={at} testid="needs-fyi-row" />)
      expect(host.querySelector('[data-testid="needs-reply-words"]')?.textContent).toBe('lead’s correction:Not Tuesday: Thursday.')
      return host.querySelector('[data-testid="needs-row-meta"]')?.textContent
    }
    expect(words({ corrects: 'note' })).toBe(`corrected a reply to you at ${clock(at)}`)
    expect(words({ corrects: 'answer' })).toBe(`corrected an answer to you at ${clock(at)}`)
    expect(words({ source: 'mention', corrects: 'note' })).toBe(`corrected a note that mentions you at ${clock(at)}`)
    expect(words({ source: 'mention' })).toBe(`mentioned you at ${clock(at)}`)
  })

  it('names who took a correction back, and not as the writer of the words that hold again (BAT-325)', () => {
    const r = { id: 'e1.62', at, source: 'replied', workspace: 'PA', ticket: 'PA-61', object: 'e_q', title: 'Receipts by email', entry_type: 'question', corrects: 'question', taken_back: true, actor: 'ana', read: 'entry.get', what: 'On Tuesday?' } as CheckRow
    const host = mount(<CheckRowView r={r} now={at} testid="needs-fyi-row" />)
    expect(host.querySelector('[data-testid="needs-row-meta"]')?.textContent).toBe(`ana took back a correction of a question you answered at ${clock(at)}`)
    expect(host.querySelector('[data-testid="needs-reply-words"]')?.textContent).toBe('This holds again:On Tuesday?')
  })
})

describe('FYI, a mention in a summary (R376)', () => {
  const mention = { id: 'e1.58', at, source: 'mention', workspace: 'PA', ticket: 'PA-61', title: 'Receipts by email', entry_type: 'summary', section: 'notes', actor: 'lead', read: 'summary.get', what: '@pat, the wording is yours.' } as CheckRow

  it('says who mentioned the viewer and in which field, and Open opens the ticket', () => {
    const host = mount(<CheckRowView r={mention} now={at} testid="needs-fyi-row" />)
    expect(host.querySelector('[data-testid="needs-row-meta"]')?.textContent).toBe(`mentioned you at ${clock(at)}`)
    // Not from today: its day, "on Wed 14:05", and for a reply too.
    const later = at + 3 * 86_400_000
    expect(mount(<CheckRowView r={mention} now={later} testid="needs-fyi-row" />).querySelector('[data-testid="needs-row-meta"]')?.textContent).toBe(`mentioned you on ${dayClock(at, later)}`)
    expect(mount(<CheckRowView r={{ ...mention, source: 'reply' }} now={later} testid="needs-fyi-row" />).querySelector('[data-testid="needs-row-meta"]')?.textContent).toBe(`you filed ita reply on ${dayClock(at, later)}`)
    expect(host.querySelector('[data-testid="needs-reply-words"]')?.textContent).toBe('lead in the description:@pat, the wording is yours.')
    expect(host.querySelector('[data-testid="needs-open"]')?.getAttribute('href')).toBe('/t/PA-61')
  })
})
