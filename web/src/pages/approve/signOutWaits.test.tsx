// @vitest-environment jsdom
// Sign-out while a proposal's approval or denial waits out its undo window
// (BAT-217): it is sent at once, and the session ends only once it is
// answered. One whose page is left counts on with the toasts, which say what
// became of it; undone there, its page has the answer back.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { expect, it, vi } from 'vitest'
import { ApiError, toProblem } from '../../api/client'
import type { ProposalView } from '../../api/types'
import { sendAllHeld, sessionOver } from '../../lib/heldSend'
import { ToastProvider } from '../../ui/Toast'
import { firstProposalDraft, keptProposal, useProposalSend } from './Flow'
import { newProposalDraft } from './ProposalCard'

const h = vi.hoisted(() => ({ answer: () => {}, refuse: (_e: unknown) => {}, sent: 0 }))
vi.mock('./requests', async (orig) => ({
  ...((await orig()) as object),
  getProposal: async () => ({ proposal: {} }),
  denyProposal: () => (h.sent++, new Promise<void>((r, no) => ((h.answer = r), (h.refuse = no)))),
}))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

it('waits for the answer to a proposal’s denial', async () => {
  const p = { key: 'PA-P4', operation: 'config.change', state: 'pending', expires_at: 9e15, version: 1 } as unknown as ProposalView
  let flow!: ReturnType<typeof useProposalSend>
  function Page() {
    flow = useProposalSend({ p, setP: () => {}, draft: { ...newProposalDraft(), choice: 'deny', reason: 'Not now.' }, onActed: () => {}, now: 1 })
    return null
  }
  const root = createRoot(document.createElement('div'))
  await act(async () => root.render(<Page />))
  act(() => flow.send())
  expect(h.sent).toBe(0)
  let ended = false
  await act(async () => void sendAllHeld().then(() => (ended = true)))
  expect([h.sent, ended]).toEqual([1, false])
  await act(async () => h.answer())
  await act(async () => new Promise((r) => setTimeout(r, 10)))
  expect(ended).toBe(true)
  act(() => root.unmount())
})

const acted = vi.fn()
it.each([
  ['Sent: your denial of PA-P4.', () => h.answer()],
  ['Not sent: your denial of PA-P4. It closed meanwhile. Open PA-P4', () => h.refuse(new ApiError(toProblem({ status: 409, code: 'request_closed', detail: 'It closed meanwhile.' }, new Response(null, { status: 409 }))))],
])('left while it waits, it counts on, goes in its time, and a toast says: %s', async (says, reply) => {
  const p = { key: 'PA-P4', operation: 'config.change', state: 'pending', expires_at: 9e15, version: 1 } as unknown as ProposalView
  let flow!: ReturnType<typeof useProposalSend>
  function Page() {
    flow = useProposalSend({ p, setP: () => {}, draft: { ...newProposalDraft(), choice: 'deny', reason: 'Not now.' }, onActed: acted, now: 1 })
    return null
  }
  const host = document.createElement('div')
  const root = createRoot(host)
  const draw = (here: boolean) => act(async () => root.render(<MemoryRouter><ToastProvider>{here && <Page />}</ToastProvider></MemoryRouter>))
  await draw(true)
  h.sent = 0
  acted.mockClear()
  vi.useFakeTimers()
  act(() => flow.send())
  await draw(false)
  expect([h.sent, host.querySelector('[data-testid="held-words"]')?.textContent]).toEqual([0, 'Sending your denial of PA-P4, in 10 s.'])
  await act(async () => vi.advanceTimersByTimeAsync(10_000))
  expect(h.sent).toBe(1)
  await act(async () => (reply(), vi.advanceTimersByTimeAsync(0)))
  // Its page is gone, and what the answer changed is still read again.
  expect(acted).toHaveBeenCalledTimes(says.startsWith('Sent') ? 1 : 0)
  expect(host.querySelector('[data-testid="toast"]')?.textContent).toBe(says)
  if (says.startsWith('Not')) expect(firstProposalDraft(p)).toMatchObject({ choice: 'deny', reason: 'Not now.' })
  act(() => root.unmount())
  sessionOver()
  vi.useRealTimers()
})

it.each([undefined, 'deny'])('undone from another page, a denial’s reason and what its page was editing are back for the page that opens on it (%s)', async (as) => {
  const p = { key: 'PA-P4', operation: 'doc.save', state: 'pending', expires_at: 9e15, version: 1 } as unknown as ProposalView
  const page = { text: 'The text as edited.' }
  let flow!: ReturnType<typeof useProposalSend>
  function Page() {
    flow = useProposalSend({ p, setP: () => {}, draft: { ...newProposalDraft(), choice: 'deny', reason: 'Not now.' }, onActed: () => {}, now: 1, page, as })
    return null
  }
  const host = document.createElement('div')
  const root = createRoot(host)
  const draw = (here: boolean) => act(async () => root.render(<MemoryRouter><ToastProvider>{here && <Page />}</ToastProvider></MemoryRouter>))
  await draw(true)
  h.sent = 0
  act(() => flow.send())
  await draw(false)
  await act(async () => host.querySelector<HTMLElement>('[data-testid="held-undo"]')!.click())
  expect(host.querySelector('[data-testid="toast"]')?.textContent).toContain('Not sent: your denial of PA-P4.')
  expect(keptProposal('PA-P4', as)?.kept).toMatchObject({ draft: { choice: 'deny', reason: 'Not now.' }, page })
  expect(h.sent).toBe(0)
  act(() => root.unmount())
  sessionOver()
})
