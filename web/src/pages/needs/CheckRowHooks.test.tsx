// @vitest-environment jsdom
// CheckRowView calls its hooks before any early return: a row drawn again
// as another kind (a ticket's row that becomes its agent's group line)
// keeps them in order, so React keeps the config read's effect and cleans
// it up when the row goes, as it does a query's subscription.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { describe, expect, it, vi } from 'vitest'
import type { CheckRow, Config } from '../../api/types'
import { ToastProvider } from '../../ui/Toast'
import { CheckRowView } from './rows'

const cfg = { workflow: { states: [{ name: 'in-progress', label: 'In progress', category: 'active' }] } } as unknown as Config
// The config reads that are subscribed, as the real useConfig's query is
// while its component is drawn.
const live = { n: 0 }
vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const { useEffect } = await import('react')
  return {
    ...real,
    useConfig: () => {
      useEffect(() => {
        live.n++
        return () => {
          live.n--
        }
      }, [])
      return { data: { config: cfg } }
    },
  }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => ({ roles: ['admin'], name: 'Project A' }), isAdmin: () => true }
  return { ...real, useSession: () => session }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const now = 1000 + 2 * 3600_000
const row: CheckRow = { id: 'e1.11', at: 1001, source: 'behind', workspace: 'PA', ticket: 'PA-1', title: 'Retry failed uploads once', state: 'in-progress', code: 'handoff_unmoved', actor: 'impl-1', what: '' }
const line: CheckRow = {
  id: 'e1.14',
  at: 1004,
  source: 'behind',
  workspace: 'PA',
  actor: 'impl-1',
  code: 'handoff_unmoved',
  count: 5,
  group: 'g1.handoff_unmoved.a_01JA6Z3E4M7Q8R2S5T6V7W8X9Y',
  tickets: ['PA-1', 'PA-2', 'PA-3', 'PA-4', 'PA-5'],
  stale_at: 1004,
  what: 'impl-1 handed off 5 tickets that nobody picked up',
}

describe('CheckRowView', () => {
  it('keeps its hooks in order when a row is drawn again as a group line', () => {
    const box = document.createElement('div')
    document.body.append(box)
    const root = createRoot(box)
    const draw = (r: CheckRow) =>
      act(() =>
        root.render(
          <MemoryRouter>
            <ToastProvider>
              <ul>
                <CheckRowView r={r} now={now} />
              </ul>
            </ToastProvider>
          </MemoryRouter>,
        ),
      )
    const errors = vi.spyOn(console, 'error').mockImplementation(() => {})
    let thrown: unknown
    try {
      draw(row)
      draw(line)
    } catch (e) {
      thrown = e
    }
    const said = [String(thrown ?? ''), ...errors.mock.calls.map((c) => c.map(String).join(' '))].join('\n')
    errors.mockRestore()
    expect(said).not.toMatch(/hooks|static flag/i)
    expect(box.querySelector('li')).not.toBeNull()
    act(() => root.unmount())
    box.remove()
    expect(live.n).toBe(0)
  })
})
