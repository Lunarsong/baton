// @vitest-environment jsdom
// A move that reopens an arc while the focus names its most arcs keeps the
// arc but places nothing: the reply's focus_full words show as a quiet
// toast beside the move's news, from every page that builds useMoveFlow
// (the ticket page, the board and its peek).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ToastProvider } from '../ui/Toast'
import { useMoveFlow, type MoveSubject } from './MoveFlow'

const words = 'The focus is full, so PA-51 is not placed; place it by hand.'
const post = vi.fn(async (..._a: unknown[]) => ({
  data: { event_seq: 7, ticket: { key: 'PA-51', version: 4 }, warnings: [{ code: 'focus_full', field: 'focus', detail: words }] },
}))
vi.mock('../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (...a: unknown[]) => post(...a), GET: vi.fn() } }
})
vi.mock('../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, useDecisionQueue: () => ({ data: undefined }) }
})
vi.mock('../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' }, memberships: [{ workspace: 'PA', roles: [], access: 'member' }] } }
  return { ...real, useSession: () => session }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount() {
  const flow: { move?: (t: MoveSubject, to: string) => void } = {}
  const onMoved = vi.fn()
  function Harness() {
    const m = useMoveFlow({ config: undefined, onMoved, onConflict: vi.fn() })
    flow.move = m.move
    return <>{m.ui}</>
  }
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <ToastProvider>
          <Harness />
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return { flow, onMoved }
}

describe('useMoveFlow and a reopen into a full focus', () => {
  it('shows the reply’s focus_full words as news, beside the move’s own', async () => {
    const { flow, onMoved } = mount()
    await act(async () => flow.move!({ key: 'PA-51', version: 3, from: 'done' }, 'active'))
    expect(post).toHaveBeenCalledWith('/v1/tickets/{key}/transition', expect.objectContaining({ body: { expected_version: 3, to: 'active' } }))
    expect(onMoved).toHaveBeenCalledOnce()
    // Each toast's words, without the phone's count of the others.
    const news = [...document.querySelectorAll('[role="status"] [data-testid="toast"]')].map((t) => t.querySelector('div')?.textContent)
    expect(news).toEqual(['PA-51 moved to active.', words])
    expect(document.querySelectorAll('[role="alert"] [data-testid="toast"]')).toHaveLength(0)
  })
})
