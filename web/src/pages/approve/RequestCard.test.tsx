// @vitest-environment jsdom
// The request card (follow-up plan, section 4's phishing risk; ruling 4):
// the device's note is plain text as typed, never markdown or a link; the
// label it claims is shown and cannot be edited; each warning has its tick.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it } from 'vitest'
import type { EnrolmentRequestView } from '../../api/types'
import { approveBody, approveStop, initialGrant, isNarrowed } from '../../lib/approvals'
import { newRequestDraft, RequestCard, type RequestDraft } from './RequestCard'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const NOW = Date.UTC(2026, 9, 12, 10, 30)
const NOTE = 'Coordinator for Project A. [Open the setup](https://example.org/setup) **now** <b>bold</b>\nSecond line.'

const v: EnrolmentRequestView = {
  id: 'er_01JA6Z3E4M7Q8R2S5T6V7W8X9Y',
  state: 'pending',
  agent: 'coord-1',
  new_agent: true,
  agent_exists: false,
  agent_connections: [],
  host_label: 'box-k',
  label_in_use: true,
  install_id: '01JA6Z3E4M7Q8R2S5T6V7W8X9Y',
  client_address: '198.51.100.7',
  address_seen: false,
  client_version: '1.0.3',
  workspaces: [{ workspace: 'PA', role: 'coordinator' }],
  scopes: ['read', 'write', 'decide'],
  address_binding: 'subnet',
  note: NOTE,
  requested_at: NOW - 60_000,
  expires_at: NOW + 9 * 60_000,
  version: 1,
}

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount(mode: 'page' | 'batch' = 'batch', choice: '' | 'approve' | 'deny' = '', scopes?: string[], view: EnrolmentRequestView = v) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const grant = initialGrant(view)
  act(() =>
    root.render(
      <MemoryRouter>
        {/* On /approve the card hands its Deny… to the page's Send bar (round 1, R1-26): a footer stands in for the bar. */}
        <RequestCard v={view} draft={newRequestDraft(scopes ? { ...grant, scopes } : grant, 'WDJB-MJHT', 'link', choice)} onDraft={() => undefined} now={NOW} me="lead" mode={mode} footer={(deny) => <div data-testid="bar">{deny}</div>} />
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

describe('RequestCard (ui_request_note_plain)', () => {
  it('shows the note as plain text, as typed: no link, no formatting', () => {
    const host = mount()
    const note = host.querySelector('[data-testid="request-note"]')!
    expect(note.textContent).toBe(NOTE)
    expect(note.querySelectorAll('a, strong, b, em').length).toBe(0)
  })
})

describe('RequestCard', () => {
  it('shows the claimed label without a field to change it, and a tick per warning, decide unticked', () => {
    const host = mount()
    const inputs = [...host.querySelectorAll('input')].map((i) => i.value)
    expect(inputs).not.toContain('box-k')
    expect(host.querySelector('[data-testid="fact-label"]')!.textContent).toContain("box-k (the device's own label; a live connection already uses it)")
    expect([...host.querySelectorAll('[data-tick]')].map((e) => e.getAttribute('data-tick'))).toEqual(['user_code_prefilled', 'new_address', 'label_in_use', 'new_agent'])
    expect((host.querySelector('[data-testid="grant-scope-decide"]') as HTMLInputElement).checked).toBe(false)
  })
})

describe('RequestCard (ruling R95(a), revised)', () => {
  it('says what decide gives under its checkbox, in words, with no tick of its own', () => {
    const host = mount('batch', '', ['read', 'write', 'decide'])
    expect(host.querySelector('[data-testid="grant-consequence-decide"]')!.textContent).toBe(
      'coord-1 may answer the decisions its roles cover. Decisions only humans may answer stay refused. Approving gives it.',
    )
    expect(host.querySelector('[data-tick="decide"]')).toBeNull()
    expect(host.querySelector('[data-testid="tick-decide"]')).toBeNull()
  })
  it('says nothing for decide while it is not granted', () => {
    const host = mount()
    expect(host.querySelector('[data-testid="grant-consequence-decide"]')).toBeNull()
  })
})

describe('RequestCard (ruling R92: one primary action)', () => {
  const labels = (host: HTMLElement) => [...host.querySelectorAll('button')].map((b) => b.textContent)
  it('on /approve has no Approve of its own: approving is the Send bar\'s, and the card gives the bar Deny…', () => {
    const host = mount('page', 'approve')
    expect(host.querySelector('[data-testid="choose-approve"]')).toBeNull()
    expect(labels(host)).not.toContain('Approve')
    expect(host.querySelector('[data-testid="bar"] [data-testid="choose-deny"]')!.textContent).toBe('Deny…')
  })
  it('denying on /approve asks why, and offers Don\'t deny in place of Deny…', () => {
    const host = mount('page', 'deny')
    expect(host.querySelector('[data-testid="deny-reason"]')).not.toBeNull()
    expect(host.querySelector('[data-testid="choose-deny"]')).toBeNull()
    expect(host.querySelector('[data-testid="bar"] [data-testid="cancel-deny"]')).not.toBeNull()
  })
  it('in a batch each card still chooses Approve or Deny, for the batch\'s Send', () => {
    const host = mount('batch')
    expect(host.querySelector('[data-testid="choose-approve"]')!.textContent).toBe('Approve')
    expect(host.querySelector('[data-testid="choose-deny"]')!.textContent).toBe('Deny')
  })
})

describe('a request from a host already enrolled for its agent (BAT-25)', () => {
  const ext: EnrolmentRequestView = {
    ...v,
    new_agent: false,
    agent_exists: true,
    label_in_use: false,
    extends: { id: 'c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y', host_label: 'box-k', scopes: ['read', 'write'], address_binding: 'subnet' },
    workspaces: [{ workspace: 'PB', role: 'implementer' }],
  }
  it('says approving adds to its connection, offers no permission, binding, expiry or responsible human, and sends none', () => {
    const host = mount('page', 'approve', undefined, ext)
    expect(host.querySelector('[data-testid="request-agent-case"]')?.textContent).toBe('coord-1 already exists; approving adds the workspaces to its connection on box-k.')
    expect(host.querySelector('[data-testid="extends-note"]')?.textContent).toContain('Approving adds to that connection: it gains the workspaces and roles below')
    for (const id of ['grant-scope-read', 'grant-scope-decide', 'not-granted-decide', 'grant-binding', 'grant-expiry', 'grant-responsible']) expect(host.querySelector(`[data-testid="${id}"]`)).toBeNull()
    const ticks = new Set(['existing_agent', 'new_address'])
    expect(approveStop(ext, initialGrant(ext), 'WDJB-MJHT', false, ticks)).toBeUndefined()
    const body = approveBody(ext, initialGrant(ext), 'WDJB-MJHT', false, ticks)
    expect([body.scopes, body.address_binding, body.expires_in_days, body.responsible]).toEqual([undefined, undefined, undefined, undefined])
    expect(body.confirm).toEqual(['new_address', 'existing_agent'])
  })
  it('shows each power the connection already holds, which applies in the workspaces added, and Approve waits for its tick', () => {
    const held: EnrolmentRequestView = { ...ext, extends: { ...ext.extends!, scopes: ['read', 'write', 'decide'] } }
    const host = mount('page', 'approve', undefined, held)
    expect(host.querySelector('[data-testid="extends-powers"]')?.textContent).toBe('This connection already holds: decide, which will apply in PB too.')
    expect(host.querySelector('[data-testid="tick-decide"]')).not.toBeNull()
    for (const id of ['grant-scope-decide', 'tick-propose', 'tick-provision']) expect(host.querySelector(`[data-testid="${id}"]`)).toBeNull()
    const ticks = new Set(['existing_agent', 'new_address'])
    expect(approveStop(held, initialGrant(held), 'WDJB-MJHT', false, ticks)?.text).toContain('decide')
    ticks.add('decide')
    expect(approveStop(held, initialGrant(held), 'WDJB-MJHT', false, ticks)).toBeUndefined()
    expect(approveBody(held, initialGrant(held), 'WDJB-MJHT', false, ticks).confirm).toEqual(['new_address', 'existing_agent', 'decide'])
  })
  it('says the host proved it holds the connection, and that the connection’s own permissions apply (R202)', () => {
    const host = mount('page', 'approve', undefined, ext)
    expect(host.querySelector('[data-testid="extends-proof"]')?.textContent?.trim()).toBe("This host proved it holds coord-1's connection on box-k.")
    expect(host.querySelector('[data-testid="fact-scopes"]')?.textContent).toBe('read, write, decide (its connection does not hold decide, and approving does not add it)')
    expect(mount('page', 'approve', undefined, v).querySelector('[data-testid="fact-scopes"]')?.textContent).not.toContain('own permissions')
  })
  it('asks the binding-off tick when the connection has no address binding, and Approve waits for it (R202)', () => {
    const off: EnrolmentRequestView = { ...ext, extends: { ...ext.extends!, address_binding: 'off' } }
    const host = mount('page', 'approve', undefined, off)
    expect(host.querySelector('[data-testid="tick-binding_off"]')).not.toBeNull()
    expect(host.querySelector('[data-testid="tick-binding_off"]')?.closest('label')?.textContent).toContain("coord-1's connection on box-k has no address binding")
    expect(mount('page', 'approve', undefined, ext).querySelector('[data-testid="tick-binding_off"]')).toBeNull()
    const ticks = new Set(['existing_agent', 'new_address'])
    expect(approveStop(off, initialGrant(off), 'WDJB-MJHT', false, ticks)).toBeDefined()
    ticks.add('binding_off')
    expect(approveStop(off, initialGrant(off), 'WDJB-MJHT', false, ticks)).toBeUndefined()
    expect(approveBody(off, initialGrant(off), 'WDJB-MJHT', false, ticks).confirm).toContain('binding_off')
  })
  it('names the connection the card shows extended in the body, and none for a new connection', () => {
    const ticks = new Set(['existing_agent', 'new_address', 'new_agent'])
    expect(approveBody(ext, initialGrant(ext), 'WDJB-MJHT', false, ticks).extends).toBe('c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y')
    expect('extends' in approveBody(v, initialGrant(v), 'WDJB-MJHT', false, ticks)).toBe(false)
  })
})

describe('what a request already enrolled for its agent brings to the workspaces added', () => {
  it('names every permission its connection holds, which are the ones that apply there, whatever it asks for', () => {
    const ext: EnrolmentRequestView = {
      ...v,
      new_agent: false,
      agent_exists: true,
      scopes: ['read', 'write'],
      extends: { id: 'c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y', host_label: 'box-k', scopes: ['attach', 'read', 'write'], address_binding: 'subnet' },
      workspaces: [{ workspace: 'PB', role: 'implementer' }],
    }
    expect(mount('page', 'approve', undefined, ext).querySelector('[data-testid="extends-note"]')?.textContent).toContain('Its permissions (read, write, attach), address binding,')
  })
  it('says which permission it asks for that its connection does not hold, since approving does not add it', () => {
    const asks = (scopes: string[], held: string[]) =>
      mount('page', 'approve', undefined, {
        ...v,
        new_agent: false,
        agent_exists: true,
        scopes,
        extends: { id: 'c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y', host_label: 'box-k', scopes: held, address_binding: 'subnet' },
      }).querySelector('[data-testid="fact-scopes"]')?.textContent
    expect(asks(['read', 'write', 'attach'], ['read', 'write'])).toBe('read, write, attach (its connection does not hold attach, and approving does not add it)')
    expect(asks(['read', 'write', 'attach', 'decide'], ['read', 'write'])).toBe('read, write, attach, decide (its connection does not hold attach or decide, and approving does not add them)')
    expect(asks(['read', 'write'], ['attach', 'read', 'write'])).toBe("read, write (the connection's own permissions apply)")
    // Edit holds Propose only.
    expect(asks(['read', 'arcs_propose'], ['read', 'arcs'])).toContain("(the connection's own permissions apply)")
    expect(asks(['read', 'arcs_approve'], ['read', 'arcs'])).toContain('(its connection does not hold projects · Edit and approve, and approving does not add it)')
  })
})

describe('a request that asks for attach (R235)', () => {
  const pics: EnrolmentRequestView = { ...v, scopes: ['read', 'write', 'attach'] }
  const ticks = new Set(['new_address', 'label_in_use', 'new_agent'])
  it('shows attach as a tick beside the others, ticked, saying what it does, with no confirmation', () => {
    const host = mount('batch', '', undefined, pics)
    expect([...host.querySelectorAll('[data-testid^="grant-scope-"]')].map((e) => e.getAttribute('data-testid'))).toEqual(['grant-scope-read', 'grant-scope-write', 'grant-scope-attach'])
    const box = host.querySelector<HTMLInputElement>('[data-testid="grant-scope-attach"]')!
    expect(box.checked).toBe(true)
    expect(box.closest('label')!.textContent).toContain('Attaches files and pictures to tickets')
    expect(host.querySelector('[data-testid="grant-consequence-attach"]')).toBeNull()
    expect(host.querySelector('[data-tick="attach"]')).toBeNull()
    const body = approveBody(pics, initialGrant(pics), 'WDJB-MJHT', false, ticks)
    expect(body.scopes).toBeUndefined()
    expect(body.confirm).not.toContain('attach')
  })
  it('lets the approver narrow attach away: unticking it sends the permissions left', () => {
    const drafts: RequestDraft[] = []
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    act(() =>
      root.render(
        <MemoryRouter>
          <RequestCard v={pics} draft={newRequestDraft(initialGrant(pics), 'WDJB-MJHT', 'link')} onDraft={(d) => drafts.push(d)} now={NOW} me="lead" mode="batch" footer={(deny) => <div>{deny}</div>} />
        </MemoryRouter>,
      ),
    )
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    act(() => host.querySelector<HTMLInputElement>('[data-testid="grant-scope-attach"]')!.click())
    const g = drafts.at(-1)!.grant
    expect(g.scopes).toEqual(['read', 'write'])
    expect(isNarrowed(pics, g)).toBe(true)
    expect(approveBody(pics, g, 'WDJB-MJHT', false, ticks).scopes).toEqual(['read', 'write'])
    expect(mount('batch', '', ['read', 'write'], pics).querySelector<HTMLInputElement>('[data-testid="grant-scope-attach"]')!.checked).toBe(false)
  })
  it('takes attach off with write, as the forms that make a connection do, and brings it back with it (BAT-D120)', () => {
    const start = newRequestDraft(initialGrant(pics), 'WDJB-MJHT', 'link')
    let draft = start
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    const render = () =>
      act(() =>
        root.render(
          <MemoryRouter>
            <RequestCard v={pics} draft={draft} onDraft={(d) => (draft = d)} now={NOW} me="lead" mode="batch" footer={(deny) => <div>{deny}</div>} />
          </MemoryRouter>,
        ),
      )
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    const write = () => {
      act(() => host.querySelector<HTMLInputElement>('[data-testid="grant-scope-write"]')!.click())
      render()
    }
    render()
    write()
    expect(approveBody(pics, draft.grant, 'WDJB-MJHT', false, ticks).scopes).toEqual(['read'])
    write()
    // As it was, so the card no longer says narrowed.
    expect(JSON.stringify(draft.grant)).toBe(JSON.stringify(start.grant))
  })
})
