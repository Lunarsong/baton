// @vitest-environment jsdom
// Sign-out while a proposal's approval or denial waits out its undo window
// (BAT-217): it is sent at once, and the session ends only once it is answered.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { expect, it, vi } from 'vitest'
import type { ProposalView } from '../../api/types'
import { sendAllHeld } from '../../lib/heldSend'
import { useProposalSend } from './Flow'
import { newProposalDraft } from './ProposalCard'

const h = vi.hoisted(() => ({ answer: () => {}, sent: 0 }))
vi.mock('./requests', async (orig) => ({
  ...((await orig()) as object),
  getProposal: async () => ({ proposal: {} }),
  denyProposal: () => (h.sent++, new Promise<void>((r) => (h.answer = r))),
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
