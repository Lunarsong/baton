// @vitest-environment jsdom
// /p/KEY opens a proposal's own page where it has one: a document's edit its
// review, a focus change that waits its page in Projects.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ProposalPage } from './Proposal'

const h = vi.hoisted(() => ({ proposal: {} as Record<string, unknown>, arcs: 'edit' }))
vi.mock('./approve/requests', async (orig) => ({ ...((await orig()) as object), getProposal: vi.fn(async () => ({ proposal: h.proposal })) }))
vi.mock('./arcs/data', async (orig) => ({ ...((await orig()) as object), useArcsLevel: () => h.arcs }))
vi.mock('./approve/Flow', () => ({ ProposalFlow: () => <p>the card</p>, firstProposalDraft: () => ({ choice: 'approve', reason: '' }) }))
vi.mock('./approve/ProposalCard', async (orig) => ({ ...((await orig()) as object), ProposalFacts: () => null }))
vi.mock('../components/Page', async (orig) => ({ ...((await orig()) as object), Page: ({ children }: { children?: React.ReactNode }) => <main>{children}</main> }))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const made = { key: 'PA-P4', what: 'A change', params: { ws: 'PA' }, body: {}, body_hash: 'ab', reason: 'Why', state: 'pending', proposed: { at: 1, by: { handle: 'plan-1' } }, expires_at: 2, version: 1 }
let close = () => {}
afterEach(() => close())

async function open(p: Record<string, unknown>) {
  h.proposal = { ...made, ...p }
  const router = createMemoryRouter([{ path: '/p/:key', element: <ProposalPage /> }, { path: '*', element: <p>elsewhere</p> }], { initialEntries: ['/', '/p/PA-P4'], initialIndex: 1 })
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => root.render(<RouterProvider router={router} />))
  await act(async () => {})
  close = () => {
    act(() => root.unmount())
    host.remove()
    h.arcs = 'edit'
  }
  return { router, host, at: () => router.state.location.pathname + router.state.location.search }
}

describe('/p/KEY', () => {
  it.each(['pending', 'approved'])('a document’s edit (%s) goes to its review, and Back goes to the page before', async (state) => {
    const { router, at } = await open({ operation: 'doc.save', state, params: { ws: 'PA', doc: 'PA-12' } })
    expect(at()).toBe('/w/PA/docs/PA-12?proposal=PA-P4')
    await act(async () => router.navigate(-1))
    expect(at()).toBe('/')
  })

  it('a focus change that waits goes to its page in Projects', async () => {
    const { at } = await open({ operation: 'focus.change' })
    expect(at()).toBe('/w/PA/arcs/focus?proposal=PA-P4')
  })

  it('a decided focus change stays, since the focus it was made against has gone', async () => {
    const { at, host } = await open({ operation: 'focus.change', state: 'approved' })
    expect(at()).toBe('/p/PA-P4')
    expect(host.textContent).toContain('the card')
  })

  it('a focus change stays for someone with no projects permission, whom its page refuses', async () => {
    h.arcs = 'none'
    const { at, host } = await open({ operation: 'focus.change' })
    expect(at()).toBe('/p/PA-P4')
    expect(host.textContent).toContain('the card')
  })

  it('any other proposal stays', async () => {
    const { at } = await open({ operation: 'item.update', params: { key: 'PA-7', id: 'i_1' } })
    expect(at()).toBe('/p/PA-P4')
  })
})
