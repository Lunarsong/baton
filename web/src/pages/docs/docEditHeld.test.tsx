// @vitest-environment jsdom
// A proposed edit approved with the person's own edits, and its page left
// while the approval counts (BAT-217): undone from another page, its page
// opens in the editor on the text as they had it, and approving again sends
// that text.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Route, Routes } from 'react-router'
import { expect, it, vi } from 'vitest'
import { api } from '../../api/client'
import { sessionOver } from '../../lib/heldSend'
import { ToastProvider } from '../../ui/Toast'
import { DocProposalPage } from './DocProposal'

vi.mock('../../components/Page', async (orig) => ({ ...((await orig()) as object), Page: ({ children }: { children: React.ReactNode }) => <main>{children}</main>, useWorkspaceLabel: () => 'Project A' }))
vi.mock('../../session', async (orig) => {
  const session = { me: { person: { handle: 'lead', kind: 'human', operator: true }, memberships: [] }, isAdmin: () => true, membership: () => ({ access: 'admin', roles: ['owner'] }) }
  return { ...((await orig()) as object), useSession: () => session, useMe: () => session.me }
})
const h = vi.hoisted(() => ({ sent: [] as unknown[] }))
const p = { key: 'PA-P4', operation: 'doc.save', what: 'Change the document', state: 'pending', may_approve: true, expires_at: 9e15, version: 1, body_hash: 'abcdef0123456789', body: { doc: 'plan', text: '# Plan\n\nAs proposed.\n', expected_version: 3 }, proposed: { by: { handle: 'impl-1', kind: 'agent' }, at: 1 } }
vi.mock('../approve/requests', async (orig) => ({ ...((await orig()) as object), getProposal: async () => ({ proposal: p }), approveProposal: async (_p: unknown, _k: string, _c: unknown, edit: unknown) => void h.sent.push(edit) }))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
Element.prototype.scrollIntoView = () => {}
vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })

it('undone from another page, the editor is open on the text as it was, and that text is what goes', async () => {
  vi.useFakeTimers()
  const outline = [{ id: 's1', heading: 'Plan', level: 1 }]
  vi.spyOn(api, 'GET').mockImplementation((async (path: string, o: { params: { query?: { section?: string } } }) => ({
    data: path.includes('/proposals/') ? { read: 3, text: '# Plan\n\nAs proposed.\n', sections: [], since: [], blocked: [] } : { key: 'plan', title: 'Plan', version: 3, outline, ...(o.params.query?.section ? { section: outline[0], text: '# Plan\n\nAs saved.\n' } : {}) },
    response: new Response(),
  })) as never)
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  const draw = (here: boolean) => act(async () => (root.render(<MemoryRouter initialEntries={['/w/PA/docs/plan?proposal=PA-P4']}><ToastProvider>{here && <Routes><Route path="/w/:ws/docs/:key" element={<DocProposalPage />} /></Routes>}</ToastProvider></MemoryRouter>), await vi.advanceTimersByTimeAsync(50)))
  const q = <T extends HTMLElement>(id: string) => el.querySelector<T>(`[data-testid="${id}"]`)
  const click = (id: string) => act(async () => (q(id)!.click(), await vi.advanceTimersByTimeAsync(50)))
  const box = () => el.querySelector<HTMLTextAreaElement>('#doc-proposal-text')!
  await draw(true)
  await click('doc-proposal-edit')
  act(() => {
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(box(), '# Plan\n\nAs I want it.\n')
    box().dispatchEvent(new Event('input', { bubbles: true }))
  })
  await click('send')
  await draw(false)
  await click('held-undo')
  expect(h.sent).toEqual([])
  await draw(true)
  expect(box().value).toBe('# Plan\n\nAs I want it.\n')
  await click('send')
  await draw(false)
  await act(async () => void (await vi.advanceTimersByTimeAsync(10_000)))
  expect(h.sent).toEqual([{ text: '# Plan\n\nAs I want it.\n', version: 3 }])
  act(() => root.unmount())
  sessionOver()
  vi.useRealTimers()
})
