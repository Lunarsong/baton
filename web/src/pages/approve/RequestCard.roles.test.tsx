// @vitest-environment jsdom
// The request card's role (BAT-180): the role picker, as Team's, listing the
// workspace's roles with what each allows and who holds it, from the role
// the agent asked for; a role the config names is the agent's first, not a
// typo.
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import type { EnrolmentRequestView } from '../../api/types'
import { initialGrant } from '../../lib/approvals'
import { newRequestDraft, RequestCard, type RequestDraft } from './RequestCard'

const config = { data: { config: { grants: { finding_decline: ['keeper'] } } } }
const members = { data: { members: [{ handle: 'scribe-1', roles: ['implementer'] }, { handle: 'lead', roles: ['owner'] }] } }
vi.mock('../../api/queries', async (orig) => ({ ...(await orig<object>()), useConfig: (ws?: string) => (ws ? config : {}), useMembers: (ws?: string) => (ws ? members : {}) }))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const NOW = Date.UTC(2026, 9, 12, 10, 30)
const v: EnrolmentRequestView = {
  id: 'er_01JA6Z3E4M7Q8R2S5T6V7W8X9Y',
  state: 'pending',
  agent: 'coord-1',
  new_agent: true,
  agent_exists: false,
  agent_connections: [],
  host_label: 'box-k',
  label_in_use: false,
  install_id: '01JA6Z3E4M7Q8R2S5T6V7W8X9Y',
  client_address: '198.51.100.7',
  address_seen: false,
  client_version: '1.0.3',
  workspaces: [{ workspace: 'PA', role: 'coordinator' }],
  scopes: ['read', 'write'],
  address_binding: 'subnet',
  requested_at: NOW - 60_000,
  expires_at: NOW + 9 * 60_000,
  version: 1,
}

let unmount: (() => void) | undefined
afterEach(() => {
  unmount?.()
  document.body.innerHTML = ''
})

function Host({ req = v }: { req?: EnrolmentRequestView }) {
  const [draft, setDraft] = useState<RequestDraft>(() => newRequestDraft(initialGrant(req), 'WDJB-MJHT', 'link'))
  return (
    <MemoryRouter>
      <RequestCard v={req} draft={draft} onDraft={setDraft} now={NOW} me="lead" />
    </MemoryRouter>
  )
}

it('shows the default role a request naming none would get, and its field, without unfolding (BAT-D37)', () => {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<Host req={{ ...v, workspaces: [{ workspace: 'PA', default_role: 'implementer' }] }} />))
  unmount = () => act(() => root.unmount())
  const field = host.querySelector<HTMLInputElement>('[data-testid="grant-role-PA"]')!
  expect(field.value).toBe('implementer')
  // Not inside the folded Role, address and token: the approver sees the role granted.
  expect(field.closest('details')).toBeNull()
  expect(host.textContent).toContain('The default role in PA: the request names none.')
})

const type = (field: HTMLInputElement, text: string) =>
  act(() => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(field, text)
    field.dispatchEvent(new Event('input', { bubbles: true }))
  })

it('offers the workspace’s roles with what each allows and who holds it, from the role asked for', () => {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<Host />))
  unmount = () => act(() => root.unmount())
  const field = host.querySelector<HTMLInputElement>('[data-testid="grant-role-PA"]')!
  expect(field.getAttribute('role')).toBe('combobox')
  expect(field.value).toBe('coordinator')
  act(() => field.focus())
  type(field, '')
  const option = (role: string) => host.querySelector<HTMLElement>(`[role="option"][data-role="${role}"]`)
  expect(option('keeper')?.textContent).toContain('may decline a finding')
  expect(option('implementer')?.textContent).toContain('held by scribe-1')
  act(() => option('keeper')!.click())
  expect(field.value).toBe('keeper')
  // The config names keeper, so the agent would be its first holder: no "check the spelling".
  expect(host.textContent).toContain('Asked for coordinator. No one in PA holds keeper yet; coord-1 would be the first.')
  // Unticked, PA is not granted, so its role is not chosen: the field is disabled.
  act(() => host.querySelector<HTMLInputElement>('[data-testid="grant-ws-PA"]')!.click())
  expect(field.disabled).toBe(true)
})
