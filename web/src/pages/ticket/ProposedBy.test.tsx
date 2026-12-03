// @vitest-environment jsdom
// A history row names the proposal an approval made and its proposer
// (R82g, BAT-42): the event carries the proposal's key; the proposer's
// handle comes from the proposal when its reader may read it, and the row
// still links the proposal when they may not.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { FeedEvent } from '../../api/types'
import { eventProposal } from '../../lib/events'
import { ProposedBy } from './ProposedBy'

const readable = new Set<string>()
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    call: vi.fn(async (send: () => Promise<{ data?: unknown }>) => (await send()).data),
    api: {
      GET: vi.fn(async (_path: string, init: { params: { path: { key: string } } }) => {
        const key = init.params.path.key
        if (!readable.has(key)) throw new Error('not_found')
        return { data: { proposal: { key, proposed: { at: 0, by: { kind: 'agent', id: 'a_01', handle: 'coord-1', host_label: 'box-c' }, seq: 4 } } } }
      }),
    },
  }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
const cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup.splice(0)) c()
  readable.clear()
})

async function mount(proposal: string) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () =>
    root.render(
      <MemoryRouter>
        <ProposedBy proposal={proposal} />
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

describe('a history row approving a proposal', () => {
  it('reads the proposal key from the event', () => {
    const e = { seq: 9, type: 'ticket.transitioned', data: { from: 'backlog', to: 'wont-fix', proposal: 'PA-P9', proposed_by: 'a_01' } } as unknown as FeedEvent
    expect(eventProposal(e)).toBe('PA-P9')
    expect(eventProposal({ ...e, data: { from: 'backlog', to: 'done' } } as unknown as FeedEvent)).toBeUndefined()
  })

  it('names the proposer and links the proposal', async () => {
    readable.add('PA-P9')
    const host = await mount('PA-P9')
    expect(host.textContent).toBe(', approving coord-1’s proposal PA-P9')
    expect(host.querySelector('a')?.getAttribute('href')).toBe('/p/PA-P9')
  })

  it('still links the proposal for a reader who may not read it', async () => {
    const host = await mount('PA-P8')
    expect(host.textContent).toBe(', approving proposal PA-P8')
    expect(host.querySelector('a')?.getAttribute('href')).toBe('/p/PA-P8')
  })
})
