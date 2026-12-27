// @vitest-environment jsdom
// A focus proposal's check (R459): its problems and what agents will see
// read the server's arc as a project and its smaller arc as an effort, as
// people say them (R457).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { expect, it, vi } from 'vitest'
import type { Focus } from '../../lib/arcs'
import { FocusProposal } from './FocusProposal'

const h =vi.hoisted(() => ({
  checked: {
    violations: [{ code: 'not_an_arc', detail: 'PA-9 is not an arc. Fix: name an arc, or take it out.' }, { code: 'too_many_in_now', field: 'now', count: 4, limit: 3, detail: 'Now holds 4 arcs; now_max is 3. Fix: move 1 to Next, or raise now_max.' }],
    warnings: [{ code: 'except_outside', detail: 'PA-31 is not inside PA-30. Fix: except only the smaller arcs inside the paused arc.' }],
  },
}))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const never = () => new Promise(() => {})
  return { ...real, call: vi.fn(async (send: () => Promise<{ data?: unknown }>) => (await send()).data), api: { GET: never, POST: vi.fn(async () => ({ data: h.checked })) } }
})
vi.mock('../approve/requests', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const proposal = {
    key: 'PA-P4',
    operation: 'focus.change',
    what: 'Change the focus',
    params: { ws: 'PA' },
    body: { expected_version: 12, now_max: 3, now: [{ arc: 'PA-10', at_least: 1 }, { arc: 'PA-9' }], next: [], paused: [], loose_at: 2 },
    body_hash: 'ab'.repeat(32),
    reason: 'Saved carts first.',
    state: 'pending',
    may_approve: true,
    proposed: { at: Date.UTC(2026, 10, 5, 10, 0), by: { kind: 'agent', id: 'a_01JA6Z3E4M7Q8R2S5T6V7W8X9Y', handle: 'plan-1' }, seq: 40 },
    expires_at: Date.UTC(2126, 10, 8),
    version: 1,
  }
  const refused = async () => {
    const { ApiError } = await import('../../api/client')
    throw new ApiError({ type: '', title: 'No', status: 409, code: 'validation_failed', detail: 'PA-9 is an arc no longer open.', fix: 'Read config.get again.', retryable: false })
  }
  return { ...real, getProposal: vi.fn(async () => ({ proposal })), approveProposal: refused }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => ({ roles: [] }), isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => session.me }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const focus: Focus = { workspace: 'PA', version: 12, capacity: 6, places_free: 1, now_max: 3, loose_at: 2, now: [{ arc: 'PA-10', at_least: 1, agents: 1 }], next: [], paused: [] } as unknown as Focus

it('says project where the check says arc, and effort where it says smaller arc', async () => {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () =>
    root.render(
      <MemoryRouter>
        <FocusProposal ws="PA" pkey="PA-P4" level="edit" focus={focus} arcs={[]} labels={{}} crumbs={[{ label: 'Project A' }, { label: 'Projects' }]} onCopy={() => {}} />
      </MemoryRouter>,
    ),
  )
  await act(async () => {})
  await act(async () => {})
  const lines = (sel: string) => [...host.querySelectorAll(sel)].map((li) => li.textContent)
  expect(lines('[data-testid="fp-problems"] li')).toEqual(['PA-9 is not a project. Fix: name a project, or take it out.', 'Now would hold 4 projects; it takes at most 3. Take 1 out of Now, or raise “Projects in Now, at most” in Change focus.'])
  expect(lines('[data-testid="fp-review"] ol li')).toEqual([
    'PA-31 is not inside PA-30. Fix: except only the efforts inside the paused project.',
  ])
  act(() => root.unmount())
  host.remove()
})

it('says a refused approval in the web’s words, with its fix', async () => {
  h.checked = { violations: [], warnings: [] }
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => root.render(<MemoryRouter><FocusProposal ws="PA" pkey="PA-P4" level="edit" focus={focus} arcs={[]} labels={{}} crumbs={[]} onCopy={() => {}} /></MemoryRouter>))
  await act(async () => {})
  await act(async () => {})
  await act(async () => host.querySelector<HTMLElement>('[data-testid="fp-approve"]')!.click())
  await act(async () => host.querySelector<HTMLElement>('[data-testid="fp-send-now"]')!.click())
  await act(async () => new Promise((r) => setTimeout(r, 20)))
  expect(host.querySelector('[data-testid="fp-error"]')!.textContent).toBe('It was not sentPA-9 is a project no longer open. Read the config page again.')
  act(() => root.unmount())
  host.remove()
})
