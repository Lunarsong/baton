// @vitest-environment jsdom
// Decide's and Approve's quiet line (R406; decision-audience pair-1-sam):
// what sam may still answer or approve that is asked of lead, one line
// never counted. Decide's Show opens Decide with decision.list's others;
// Approve's opens the approvals in place, read with needs.get's others, each
// row saying whom it is for.
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Config, NeedsSection, OwedRow } from '../../api/types'
import { ToastProvider } from '../../ui/Toast'
import { QuietLine, QuietRows } from './quiet'

const approval: OwedRow = {
  section: 'approve',
  kind: 'approval',
  workspace: 'PA',
  ticket: 'PA-1',
  what: 'Round invoice totals per line',
  state: 'awaiting-approval',
  owed_by: 'lead',
  by: 'impl-1',
  since: Date.now() - 60_000,
  read: 'ticket.get',
} as OwedRow
const get = vi.fn(async (..._a: unknown[]) => ({ data: { counts: {}, sections: [{ section: 'approve', count: 0, others: 1, others_of: ['lead'], rows: [approval], more: 0 }] } }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { GET: (...a: unknown[]) => get(...a) } }
})
const cfg = { workflow: { states: [{ name: 'awaiting-approval', category: 'review' }] } } as unknown as Config
vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, useConfig: () => ({ data: { config: cfg } }) }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'sam', kind: 'human' } }, membership: () => ({ roles: ['implementer'] }), isAdmin: () => false }
  return { ...real, useSession: () => session }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let host: HTMLDivElement | undefined
afterEach(() => {
  host?.remove()
  host = undefined
  get.mockClear()
})

function Both({ sec }: { sec: NeedsSection }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <QuietLine sec={sec} open={open} onToggle={() => setOpen(!open)} />
      {sec.section === 'approve' && <QuietRows open={open} now={Date.now()} kindOf={() => 'agent'} onChanged={() => {}} />}
    </>
  )
}

async function render(sec: NeedsSection) {
  host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () =>
    root.render(
      <MemoryRouter>
        <ToastProvider>
          <Both sec={sec} />
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  return host
}

describe('the quiet line (R406)', () => {
  it('under Decide says how many more sam may answer and of whom, its Show opening Decide with them', async () => {
    const el = await render({ section: 'decide', count: 1, others: 2, others_of: ['lead'], more: 0 } as NeedsSection)
    const line = el.querySelector('[data-testid="needs-quiet"]')
    expect(line?.textContent).toBe('2 more you may answer, asked of lead.Show')
    expect(el.querySelector('[data-testid="needs-quiet-show"]')?.getAttribute('href')).toBe('/?view=decisions&others=1')
    // Show is described by the line's words, not a bare "Show".
    const words = el.querySelector('[data-testid="needs-quiet-show"]')?.getAttribute('aria-describedby')
    expect(words && el.querySelector(`#${words}`)?.textContent).toBe('2 more you may answer, asked of lead.')
    expect(get).not.toHaveBeenCalled()
  })

  it('under Approve says whom they wait on, and Show opens them in place, each for lead', async () => {
    const el = await render({ section: 'approve', count: 0, others: 1, others_of: ['lead'], more: 0 } as NeedsSection)
    expect(el.querySelector('[data-testid="needs-quiet"]')?.textContent).toBe('1 waits on lead.Show')
    expect(el.querySelector('[data-testid="needs-quiet-row"]')).toBeNull()
    expect(get).not.toHaveBeenCalled()
    const show = el.querySelector<HTMLButtonElement>('[data-testid="needs-quiet-show"]')!
    await act(async () => show.click())
    expect(show.getAttribute('aria-expanded')).toBe('true')
    expect(show.textContent).toBe('Hide')
    const query = (get.mock.calls[0]?.[1] as { params: { query: Record<string, unknown> } }).params.query
    expect(query).toMatchObject({ section: 'approve', others: true })
    const row = el.querySelector('[data-testid="needs-quiet-row"]')
    expect(row?.textContent).toContain('Round invoice totals per line')
    expect(row?.querySelector('[data-testid="needs-row-for"]')?.textContent).toBe('for lead')
  })

  it('says how many more there are past the rows it reads', async () => {
    get.mockResolvedValueOnce({ data: { counts: {}, sections: [{ section: 'approve', count: 0, others: 53, others_of: ['lead'], rows: [approval], more: 52 }] } })
    const el = await render({ section: 'approve', count: 0, others: 53, others_of: ['lead'], more: 0 } as NeedsSection)
    await act(async () => el.querySelector<HTMLButtonElement>('[data-testid="needs-quiet-show"]')!.click())
    expect(el.querySelectorAll('[data-testid="needs-quiet-row"]')).toHaveLength(1)
    expect(el.querySelector('[data-testid="needs-quiet-more"]')?.textContent).toBe('And 52 more.')
  })

  it('is absent when nothing is asked of someone else', async () => {
    const el = await render({ section: 'approve', count: 2, more: 0 } as NeedsSection)
    expect(el.querySelector('[data-testid="needs-quiet"]')).toBeNull()
  })
})
