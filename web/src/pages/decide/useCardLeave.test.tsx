// @vitest-environment jsdom
// The decision's page goes from one decision to another without going away
// itself (BAT-217): what waits for the first is sent at once, a toast says
// so, and its reply never lands on the second's card.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, expect, it, vi } from 'vitest'
import type { DecisionView } from '../../api/types'
import { ToastProvider } from '../../ui/Toast'
import { useSingleCard, type SingleCard } from './useCard'

const post = vi.fn(async (..._a: unknown[]) => ({ data: { unblocked: [], entries_created: [] } }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (...a: unknown[]) => post(...a) } }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let done = () => {}
afterEach(() => done())

const decision = (key: string) => ({ key, version: 4, state: 'open', options: [{ key: 'A', label: 'Code first' }, { key: 'B', label: 'Gift card first' }] }) as unknown as DecisionView

it('sends what waits for the last decision, says so, and leaves the next one’s card alone', async () => {
  let card: SingleCard | undefined
  function Page({ d }: { d: DecisionView }) {
    card = useSingleCard(d, 'answer')
    return null
  }
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const show = (key: string) => act(async () => root.render(<ToastProvider><Page d={decision(key)} /></ToastProvider>))
  done = () => {
    act(() => root.unmount())
    host.remove()
  }
  await show('PA-D3')
  act(() => card!.setState({ draft: { ...card!.state.draft, mode: 'option', option: 'B' } }))
  act(() => card!.send())
  expect(card!.waiting).toBe(true)
  await show('PA-D4')
  expect(post).toHaveBeenCalledTimes(1)
  expect(post.mock.calls[0][1]).toMatchObject({ params: { path: { key: 'PA-D3' } }, body: { option: 'B', expected_version: 4 }, keepalive: true })
  expect(host.querySelector('[data-testid="toast"]')!.textContent).toContain('Sent: PA-D3, B: Gift card first.')
  expect(card!.waiting).toBe(false)
  expect(card!.state.ack).toBeUndefined()
  expect(card!.state.draft.mode).toBe('')
})
