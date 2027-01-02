import { describe, expect, it } from 'vitest'
import type { EnrolmentRequestView, ProposalView } from '../api/types'
import {
  confirmWords,
  moveChange,
  moveConfirms,
  proposalAsks,
  reviewConfirmable,
  proposalTitle,
  agentCase,
  approvalRequest,
  approveBody,
  approveProblem,
  approverProblem,
  grantRoleChoices,
  namedRoles,
  approveStop,
  approveQueue,
  bindingChoices,
  blockedText,
  connectionConfirm,
  PROPOSAL_ROUTES,
  bodyCut,
  bodyFields,
  codeProblem,
  consequences,
  emptyGrantDraft,
  grantBody,
  grantProblems,
  grantState,
  initialGrant,
  isNarrowed,
  leftText,
  NEW_CONNECTION_SCOPES,
  normalizeCode,
  retick,
  paramsText,
  proposalApproveProblem,
  focusFields,
  itemChange,
  operationLabel,
  proposalLine,
  requestLine,
  requestRowLine,
  requestState,
  revokeDefaults,
  scopeChange,
  unticked,
  warnings,
  withSetting,
  withEdits,
  batchOutcomeText,
  oneOf,
  onlyDenyText,
} from './approvals'

const NOW = Date.UTC(2026, 9, 12, 10, 30)

function view(over: Partial<EnrolmentRequestView> = {}): EnrolmentRequestView {
  return {
    id: 'er_01JA6Z3E4M7Q8R2S5T6V7W8X9Y',
    state: 'pending',
    agent: 'coord-1',
    new_agent: true,
    agent_exists: false,
    agent_connections: [],
    host_label: 'box-k',
    label_in_use: false,
    install_id: '01JA6Z3E4M7Q8R2S5T6V7W8X9Y',
    client_address: '192.0.2.10',
    address_seen: true,
    client_version: '1.0.3',
    workspaces: [{ workspace: 'PA', role: 'coordinator' }],
    scopes: ['read', 'write', 'decide'],
    address_binding: 'subnet',
    requested_at: NOW - 60_000,
    expires_at: NOW + 9 * 60_000,
    version: 1,
    ...over,
  }
}

describe('normalizeCode', () => {
  it('ignores case, spaces and hyphens, and keeps only codes of the alphabet', () => {
    expect(normalizeCode('wdjb-mjht')).toBe('WDJB-MJHT')
    expect(normalizeCode(' WDJB MJHT ')).toBe('WDJB-MJHT')
    expect(normalizeCode('WDJBMJHT')).toBe('WDJB-MJHT')
    expect(normalizeCode('WDJB-MJH')).toBe('')
    expect(normalizeCode('WDJB-MJHA')).toBe('')
    expect(codeProblem('wdjb-mjha')).toMatch(/A is not among them/)
    expect(codeProblem('wdjb')).toBe('A code has 8 letters; this has 4.')
    expect(codeProblem('wdjb-mjht')).toBe('')
  })
})

describe('retick: attach goes with write in a new connection (BAT-D120)', () => {
  const start = { ticked: [...NEW_CONNECTION_SCOPES] }
  it('takes attach off with write, and brings it back with it', () => {
    const read = retick(start, ['read', 'attach'])
    expect(read.ticked).toEqual(['read'])
    expect(retick(read, ['read', 'write'])).toEqual({ ticked: ['read', 'write', 'attach'], parked: false })
  })
  it('leaves attach as the person set it: unticked itself, it never comes back; ticked alone, it stays', () => {
    const off = retick(start, ['read', 'write'])
    expect(retick(retick(off, ['read']), ['read', 'write']).ticked).toEqual(['read', 'write'])
    const alone = retick(retick(start, ['read', 'attach']), ['read', 'attach'])
    expect(alone.ticked).toEqual(['read', 'attach'])
    expect(retick(retick(alone, ['read']), ['read', 'write']).ticked).toEqual(['read', 'write'])
  })
})

describe('initialGrant (ui_decide_unticked)', () => {
  it('starts with everything asked for except decide, which the approver must choose', () => {
    const g = initialGrant(view())
    expect(g.scopes).toEqual(['read', 'write'])
    expect(g.workspaces).toEqual([{ workspace: 'PA', role: 'coordinator', asked: 'coordinator', on: true, byDefault: false }])
    expect(g.binding).toBe('subnet')
    // Sent as it starts, decide is narrowed away.
    expect(approveBody(view(), g, 'WDJB-MJHT', false, new Set(['new_agent'])).scopes).toEqual(['read', 'write'])
  })

  it('starts without propose and provision too, each said as its consequence once chosen (rulings R82e, R95(a))', () => {
    const v = view({ scopes: ['read', 'write', 'decide', 'propose', 'provision'] })
    const g = initialGrant(v)
    expect(g.scopes).toEqual(['read', 'write'])
    expect(approveBody(v, g, 'WDJB-MJHT', false, new Set(['new_agent'])).scopes).toEqual(['read', 'write'])
    const all = { ...g, scopes: ['read', 'write', 'decide', 'propose', 'provision'] }
    // Not ticks: consequence text, which Approve confirms.
    expect(warnings(v, all, false).map((w) => w.tick)).toEqual(['new_agent'])
    expect(consequences(v, all).map((c) => c.scope)).toEqual(['decide', 'propose', 'provision'])
  })
})

describe('warnings (ui_approve_ticks)', () => {
  it('asks for the warnings of what is granted: binding off only while granted, and decide never as a tick', () => {
    const v = view({ address_binding: 'off', address_seen: false, label_in_use: true })
    const g = initialGrant(v)
    expect(warnings(v, g, true).map((w) => w.tick)).toEqual(['user_code_prefilled', 'new_address', 'label_in_use', 'new_agent', 'binding_off'])
    const tighter = { ...g, binding: 'subnet' as const, scopes: [...g.scopes, 'decide'] }
    expect(warnings(v, tighter, false).map((w) => w.tick)).toEqual(['new_address', 'label_in_use', 'new_agent'])
  })

  it('needs a tick for an existing agent, saying approving adds a connection beside its others', () => {
    const v = view({ new_agent: false, agent_exists: true, agent_connections: [{ id: 'c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y', host_label: 'box-a' }] })
    const w = warnings(v, initialGrant(v), false)
    expect(w.map((x) => x.tick)).toEqual(['existing_agent'])
    expect(w[0].text).toBe('coord-1 already exists; approving adds a connection to it beside box-a.')
  })
})

describe('approveBody (ui_approve_power_confirm, ruling R95(a))', () => {
  it('confirms each powerful permission granted, with no tick of its own, so the server does not refuse it', () => {
    const v = view({ scopes: ['read', 'write', 'decide', 'propose'] })
    const g = { ...initialGrant(v), scopes: ['read', 'write', 'decide', 'propose'] }
    const ticked = new Set(['new_agent'])
    expect(approveProblem(v, g, 'WDJB-MJHT', false, ticked)).toBe('')
    expect(approveBody(v, g, 'WDJB-MJHT', false, ticked).confirm).toEqual(['new_agent', 'decide', 'propose'])
  })

  it('starts at the arcs level asked, confirms it, and sends a lower level as narrowed (R273, R220)', () => {
    const v = view({ scopes: ['read', 'write', 'arcs'] })
    const ticked = new Set(['new_agent'])
    const g = initialGrant(v)
    expect(g.scopes).toEqual(['read', 'write', 'arcs'])
    expect(approveBody(v, g, 'WDJB-MJHT', false, ticked)).toMatchObject({ confirm: ['new_agent', 'arcs'] })
    const lower = approveBody(v, { ...g, scopes: ['read', 'write', 'arcs_propose'] }, 'WDJB-MJHT', false, ticked)
    expect([lower.scopes, lower.confirm]).toEqual([['read', 'write', 'arcs_propose'], ['new_agent', 'arcs_propose']])
    // A connection extended at a level asks its tick, as decide's.
    const ext = view({ extends: { id: 'cn_1', host_label: 'box-k', scopes: ['read', 'arcs_approve'], address_binding: 'subnet' } as never })
    expect(warnings(ext, initialGrant(ext), false).map((w) => w.tick)).toContain('arcs_approve')
  })

  it('confirms none that was narrowed away', () => {
    const v = view({ scopes: ['read', 'write', 'decide'] })
    expect(approveBody(v, initialGrant(v), 'WDJB-MJHT', false, new Set(['new_agent'])).confirm).toEqual(['new_agent'])
  })

  it('says each consequence in words, as the card shows it under the checkbox', () => {
    const v = view()
    expect(consequences(v, { scopes: ['read', 'decide'] })).toEqual([
      { scope: 'decide', text: 'coord-1 may answer the decisions its roles cover. Decisions only humans may answer stay refused.' },
    ])
  })
})

describe('scopeChange (R95(a): Save confirms what it adds)', () => {
  it('names the powerful permissions added, and none taken away or kept', () => {
    expect(scopeChange(['read', 'write'], ['write', 'read', 'decide', 'provision'])).toEqual({ next: ['read', 'write', 'decide', 'provision'], added: ['decide', 'provision'], removed: [], powers: ['decide', 'provision'], same: false })
    expect(scopeChange(['read', 'decide'], ['read', 'decide']).powers).toEqual([])
    expect(scopeChange(['read', 'decide'], ['read']).powers).toEqual([])
  })
})

describe('agentCase (ruling R54)', () => {
  it('offers only Deny when the new flag disagrees with what exists', () => {
    expect(agentCase({ new_agent: true, agent_exists: false })).toBe('creates')
    expect(agentCase({ new_agent: false, agent_exists: true })).toBe('adds')
    expect(agentCase({ new_agent: true, agent_exists: true })).toBe('exists_but_new')
    expect(agentCase({ new_agent: false, agent_exists: false })).toBe('missing')
    const v = view({ agent_exists: true })
    expect(blockedText(v)).toMatch(/^The request asks to create the agent coord-1, but coord-1 already exists/)
    expect(approveProblem(v, initialGrant(v), 'WDJB-MJHT', false, new Set(['existing_agent', 'new_agent']))).toBe('It cannot be approved: deny it.')
  })
})

describe('approveBody (ui_user_code_typed)', () => {
  it('always sends the code, a prefilled one with its tick, and every tick the card showed', () => {
    const v = view()
    const g = initialGrant(v)
    expect(approveProblem(v, g, '', false, new Set(['new_agent']))).toBe('Type the code the device shows.')
    expect(approveProblem(v, g, 'wdjb mjht', true, new Set(['new_agent']))).toBe('Tick the warning: the code came with the link.')
    const ticked = new Set(['new_agent', 'user_code_prefilled'])
    expect(approveProblem(v, g, 'wdjb mjht', true, ticked)).toBe('')
    expect(approveBody(v, g, 'wdjb mjht', true, ticked)).toEqual({ expected_version: 1, user_code: 'WDJB-MJHT', confirm: ['user_code_prefilled', 'new_agent'], scopes: ['read', 'write'] })
  })

  it('sends a tick only for a warning still shown', () => {
    const v = view({ address_binding: 'off' })
    const g = { ...initialGrant(v), binding: 'exact' as const }
    expect(approveBody(v, g, 'WDJB-MJHT', false, new Set(['new_agent', 'binding_off'])).confirm).toEqual(['new_agent'])
  })
})

describe('approveBody (ui_request_cut_workspaces)', () => {
  it('sends workspaces only when narrowed, and never when the card lists only some', () => {
    const v = view({ workspaces: [{ workspace: 'PA', role: 'coordinator' }, { workspace: 'PB', role: 'implementer' }] })
    const g = initialGrant(v)
    const ticks = new Set(['new_agent'])
    expect(approveBody(v, g, 'WDJB-MJHT', false, ticks).workspaces).toBeUndefined()
    const off = { ...g, workspaces: g.workspaces.map((w) => (w.workspace === 'PB' ? { ...w, on: false } : w)) }
    expect(approveBody(v, off, 'WDJB-MJHT', false, ticks).workspaces).toEqual([{ workspace: 'PA', role: 'coordinator' }])
    const role = { ...g, workspaces: g.workspaces.map((w) => (w.workspace === 'PB' ? { ...w, role: 'reviewer' } : w)) }
    expect(approveBody(v, role, 'WDJB-MJHT', false, ticks).workspaces).toEqual([
      { workspace: 'PA', role: 'coordinator' },
      { workspace: 'PB', role: 'reviewer' },
    ])
    expect(isNarrowed(v, role)).toBe(true)
    // Ten of twelve listed: the two unseen would be dropped.
    const cut = { ...v, workspaces_count: 12 }
    expect(approveBody(cut, off, 'WDJB-MJHT', false, ticks).workspaces).toBeUndefined()
  })
})

describe('bindingChoices', () => {
  it('offers the binding asked for or tighter', () => {
    expect(bindingChoices('off')).toEqual(['exact', 'subnet', 'off'])
    expect(bindingChoices('subnet')).toEqual(['exact', 'subnet'])
    expect(bindingChoices('exact')).toEqual(['exact'])
    expect(bindingChoices('')).toEqual(['exact', 'subnet'])
  })
})

describe('requestState and leftText', () => {
  it('derives expiry from the clock as the server does, and says the time left', () => {
    expect(requestState(view(), NOW)).toBe('pending')
    expect(requestState(view(), NOW + 10 * 60_000)).toBe('expired')
    expect(requestState(view({ state: 'approved' }), NOW + 10 * 60_000)).toBe('approved')
    expect(leftText(NOW + 7 * 60_000 - 1, NOW)).toBe('7 min left')
    expect(leftText(NOW + 40_000, NOW)).toBe('40 s left')
    expect(leftText(NOW, NOW)).toBe('expired')
    expect(leftText(NOW + 24 * 3_600_000 - 60_000, NOW)).toBe('1 d left')
  })

  it('lists a request in one line', () => {
    const r = { agent: 'impl-4', new_agent: false, host_label: 'box-k', workspaces: ['PA'], scopes: ['write', 'read'], expires_at: NOW + 7 * 60_000 }
    expect(requestLine(r, NOW)).toBe('impl-4 on box-k · PA · read, write · 7 min left')
    expect(requestLine(r, NOW, { workspaces: [{ workspace: 'PA', role: 'implementer' }] })).toBe('impl-4 on box-k · PA implementer · read, write · 7 min left')
    expect(requestLine(r, NOW, { workspaces: [{ workspace: 'PA', default_role: 'implementer' }] })).toBe('impl-4 on box-k · PA implementer (its default role) · read, write · 7 min left')
  })

  it('starts a workspace the request names no role in on its default role, and sends that role as shown (BAT-D37)', () => {
    const v = view({ workspaces: [{ workspace: 'PA', default_role: 'builder' }] })
    const g = initialGrant(v)
    expect(g.workspaces).toEqual([{ workspace: 'PA', role: 'builder', asked: 'builder', on: true, byDefault: true }])
    expect(approveBody(v, g, 'WDJB-MJHT', false, new Set(['new_agent'])).workspaces).toEqual([{ workspace: 'PA', role: 'builder' }])
    const picked = { ...g, workspaces: [{ ...g.workspaces[0], role: 'reviewer' }] }
    expect(approveBody(v, picked, 'WDJB-MJHT', false, new Set(['new_agent'])).workspaces).toEqual([{ workspace: 'PA', role: 'reviewer' }])
  })

  it('gives a request row one line, with no handle or host (round 2, R2-63)', () => {
    const at = new Date(2026, 9, 16, 16, 13).getTime()
    const r = { workspaces: ['PA', 'OPS'], workspaces_count: 2, scopes: ['write', 'read'], requested_at: at, expires_at: at + 10 * 60_000 }
    expect(requestRowLine(r, at)).toBe('PA, OPS · read, write · asked 16:13 · 10 min left')
    const whole = { workspaces: [{ workspace: 'PA', role: 'implementer' }, { workspace: 'OPS', role: 'implementer' }], workspaces_count: 2, address_seen: false, client_address: '10.0.0.5' }
    expect(requestRowLine(r, at, whole, (ws) => ws === 'PA')).toBe('PA as implementer, a workspace you are not in · read, write · from 10.0.0.5 · asked 16:13 · 10 min left')
    // The Dashboard's rows name each workspace by its name (needs.html; review round 1, N2).
    expect(requestRowLine(r, at, whole, (ws) => ws === 'PA', (ws) => (ws === 'PA' ? 'Project A' : ws))).toBe(
      'Project A as implementer, a workspace you are not in · read, write · from 10.0.0.5 · asked 16:13 · 10 min left',
    )
    // Asked on another day: its day too, as dayClock says it.
    expect(requestRowLine(r, at + 86_400_000)).toBe('PA, OPS · read, write · asked Fri 16:13 · expired')
  })
})

describe('approveQueue', () => {
  it('lists pending requests and proposals together, soonest expiry first', () => {
    const req = (id: string, at: number, state = 'pending') => ({ id, state, agent: 'a', host_label: 'h', workspaces: ['PA'], scopes: ['read'], requested_at: 0, expires_at: at, version: 1 }) as never
    const prop = (key: string, at: number) => ({ key, operation: 'config.change', what: 'w', proposer: 'coord-1', state: 'pending', proposed_at: 0, expires_at: at, version: 1, may_approve: true }) as never
    const q = approveQueue([req('er_b', NOW + 300_000), req('er_old', NOW - 1), req('er_d', NOW + 1, 'denied')], [prop('PA-P2', NOW + 86_400_000), prop('PA-P1', NOW + 60_000)], NOW)
    expect(q.map((i) => i.id)).toEqual(['PA-P1', 'er_b', 'PA-P2'])
  })

  // R281: the queue lists a proposal only when its row says the viewer may approve it.
  it('leaves out a proposal whose may_approve is false or absent', () => {
    const prop = (key: string, may?: boolean) => ({ key, operation: 'connection.update', what: 'w', proposer: 'coord-1', state: 'pending', proposed_at: 0, expires_at: NOW + 60_000, version: 1, ...(may === undefined ? {} : { may_approve: may }) }) as never
    const q = approveQueue([], [prop('PA-P1', true), prop('PA-P2', false), prop('PA-P3')], NOW)
    expect(q.map((i) => i.id)).toEqual(['PA-P1'])
  })
})

function proposal(over: Partial<ProposalView> = {}): ProposalView {
  return {
    key: 'PA-P7',
    operation: 'config.change',
    what: "Add the state review to PA's workflow",
    params: { ws: 'PA' },
    body: { expected_version: 4, config: { workflow: { states: [] } } },
    body_hash: 'ab',
    reason: 'Reviews need their own column.',
    state: 'pending',
    proposed: { at: NOW, seq: 9, by: { kind: 'agent', handle: 'coord-1' } as never },
    expires_at: NOW + 7 * 86_400_000,
    version: 1,
    ...over,
  }
}

describe('approvalRequest (ui_proposal_body_verbatim)', () => {
  it("sends the operation's own route with the stored body, adding only proposal and idempotency_key", () => {
    const p = proposal()
    const r = approvalRequest(p, 'k1', { version: 5 })
    expect(r).toEqual({ method: 'PUT', path: '/v1/workspaces/PA/config', body: { expected_version: 4, config: { workflow: { states: [] } }, proposal: 'PA-P7', idempotency_key: 'k1' } })
    expect(approvalRequest(proposal({ operation: 'member.update', params: { ws: 'PA', handle: 'impl-1' }, body: { roles: ['reviewer'] } }), 'k2').path).toBe('/v1/workspaces/PA/members/impl-1')
    expect(approvalRequest(proposal({ operation: 'connection.update', params: { handle: 'impl-1', id: 'c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y' }, body: { scopes: ['read'] } }), 'k3')).toEqual({
      method: 'PATCH',
      path: '/v1/agents/impl-1/connections/c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y',
      body: { scopes: ['read'], proposal: 'PA-P7', idempotency_key: 'k3' },
    })
    expect(() => approvalRequest(proposal({ operation: 'member.update', params: { ws: 'PA' } }), 'k4')).toThrow('the proposal names no handle for member.update')
  })

  it('routes every proposable operation by its own path', () => {
    expect(Object.keys(PROPOSAL_ROUTES).sort()).toEqual(['agent.create', 'arcs.move', 'config.change', 'connection.add', 'connection.revoke', 'connection.update', 'doc.save', 'focus.change', 'item.update', 'lint_allow.add', 'member.add', 'member.remove', 'member.update', 'template.edit', 'ticket.transition', 'workspace.create'])
    expect(approvalRequest(proposal({ operation: 'workspace.create', params: {}, body: { key: 'PB', name: 'Project B', admin: 'lead' } }), 'k9')).toEqual({
      method: 'POST',
      path: '/v1/workspaces',
      body: { key: 'PB', name: 'Project B', admin: 'lead', proposal: 'PA-P7', idempotency_key: 'k9' },
    })
    // Design documents (R348): a proposed edit is approved through doc.save, its body as proposed.
    expect(approvalRequest(proposal({ operation: 'doc.save', params: { ws: 'PA', doc: 'PA-DOC3' }, body: { expected_version: 6, text: '## A\n' } }), 'k6')).toEqual({
      method: 'PUT',
      path: '/v1/workspaces/PA/docs/PA-DOC3',
      body: { expected_version: 6, text: '## A\n', proposal: 'PA-P7', idempotency_key: 'k6' },
    })
    // Approved again by one who was told of a redaction of what it changes; before that it says nothing.
    const over = (on: boolean) => approvalRequest(proposal({ operation: 'item.update', params: { key: 'PA-7', id: 'i1' }, body: { expected_version: 1 } }), 'k7', undefined, [], on).body
    expect(over(false)).toEqual({ expected_version: 1, proposal: 'PA-P7', idempotency_key: 'k7' })
    expect(PROPOSAL_ROUTES['item.update']).toMatchObject({ method: 'PATCH', path: '/v1/tickets/{key}/items/{id}' })
    expect(PROPOSAL_ROUTES['ticket.transition']).toMatchObject({ method: 'POST', path: '/v1/tickets/{key}/transition' })
    expect(PROPOSAL_ROUTES['arcs.move']).toMatchObject({ method: 'POST', path: '/v1/workspaces/{ws}/arcs/moves' })
    // Slice 4 (plan section 2): a template's version and an allowed text are proposable.
    expect(PROPOSAL_ROUTES['template.edit']).toMatchObject({ method: 'POST', path: '/v1/workspaces/{ws}/templates/{key}' })
    expect(PROPOSAL_ROUTES['lint_allow.add']).toMatchObject({ method: 'POST', path: '/v1/workspaces/{ws}/lint/allow' })
    expect(PROPOSAL_ROUTES['agent.create']).toMatchObject({ method: 'POST', path: '/v1/agents' })
    expect(PROPOSAL_ROUTES['connection.revoke']).toMatchObject({ method: 'POST', path: '/v1/agents/{handle}/connections/{id}/revoke' })
  })

  it('knows a cut card body, which must be read whole before approving', () => {
    expect(bodyCut(proposal())).toBe(false)
    expect(bodyCut(proposal({ omitted: { body_bytes: 812 } }))).toBe(true)
    expect(bodyCut(proposal({ truncated: true }))).toBe(true)
  })
})

describe('connectionConfirm (ui_connection_confirm_sent; R95(a))', () => {
  it('confirms each power the scopes give that the connection does not hold yet', () => {
    expect(connectionConfirm(['read', 'write', 'decide'])).toEqual(['decide'])
    expect(connectionConfirm(['read', 'decide', 'propose', 'provision'], ['read', 'decide'])).toEqual(['propose', 'provision'])
    expect(connectionConfirm(['read', 'write'])).toBeUndefined()
    expect(connectionConfirm(['read', 'decide'], ['read', 'decide'])).toBeUndefined()
  })

  it("sends confirm with a connection proposal's approval, the stored body otherwise unchanged", () => {
    const add = proposal({ operation: 'connection.add', params: { ws: 'PA', handle: 'coord-1' }, body: { host_label: 'box-c', workspaces: ['PA'], scopes: ['read', 'decide'], responsible: 'lead' } })
    expect(approvalRequest(add, 'k5')).toEqual({
      method: 'POST',
      path: '/v1/agents/coord-1/connections',
      body: { host_label: 'box-c', workspaces: ['PA'], scopes: ['read', 'decide'], responsible: 'lead', proposal: 'PA-P7', idempotency_key: 'k5', confirm: ['decide'] },
    })
    const update = proposal({ operation: 'connection.update', params: { handle: 'impl-1', id: 'c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y' }, body: { expected_version: 2, scopes: ['read', 'write', 'decide', 'propose'] } })
    expect(approvalRequest(update, 'k6').body.confirm).toEqual(['decide', 'propose'])
    // The arcs level is a power the server confirms too (R273).
    const level = proposal({ operation: 'connection.update', params: { handle: 'impl-1', id: 'c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y' }, body: { expected_version: 2, scopes: ['read', 'arcs', 'decide'] } })
    expect(approvalRequest(level, 'k8').body.confirm).toEqual(['decide', 'arcs'])
    // Any other operation sends nothing but the stored body, proposal and key.
    expect(approvalRequest(proposal(), 'k7').body).not.toHaveProperty('confirm')
  })
})

describe('proposalLine and paramsText', () => {
  it('lists a proposal under its title without repeating it, and names its params in words', () => {
    expect(proposalLine({ proposer: 'coord-1', expires_at: NOW + 6 * 86_400_000 }, NOW)).toBe('coord-1 · 6 d left')
    expect(paramsText({ ws: 'PA', handle: 'impl-1' })).toBe('in PA · member impl-1')
    expect(paramsText({ id: 'c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y' })).toBe('connection c_…8X9Y')
    expect(paramsText({ handle: 'impl-1', id: 'c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y' }, 'connection.update')).toBe('agent impl-1 · connection c_…8X9Y')
    expect(paramsText({ key: 'PA-7', id: 'i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y' }, 'item.update')).toBe('ticket PA-7')
  })
})

describe('bodyFields', () => {
  it('flattens a body to fields', () => {
    expect(bodyFields({ agent: 'impl-1', scopes: ['read', 'write'], config: { a: { b: { c: 1 } } } })).toEqual([
      { path: 'agent', value: 'impl-1' },
      { path: 'scopes', value: 'read, write' },
      { path: 'config.a.b', value: 'see the technical details' },
    ])
  })
})

describe('withSetting (ui_setting_alone)', () => {
  it('changes one setting and keeps the rest of the config as read', () => {
    const cfg = { workflow: { states: [{ key: 'todo' }] }, labels: ['ui'], others_may_answer: true }
    expect(withSetting(cfg, 'others_may_answer', false)).toEqual({ workflow: { states: [{ key: 'todo' }] }, labels: ['ui'], others_may_answer: false })
    expect(withSetting(cfg, 'provisioning_grants', true)).toEqual({ ...cfg, provisioning_grants: true })
  })
})

describe('revokeDefaults (ui_revoke_cascade)', () => {
  it('starts with "also revoke what it made" ticked', () => {
    expect(revokeDefaults()).toEqual({ reason: '', cascade: true })
  })
})

describe('grants', () => {
  it('starts with attach ticked beside read and write, as a new connection does (BAT-D120), and sends what the form shows', () => {
    expect(emptyGrantDraft('PA').scopes).toEqual([...NEW_CONNECTION_SCOPES])
    expect(grantBody({ ...emptyGrantDraft('PA'), grantee: 'coord-1' }).scopes).toEqual(['read', 'write', 'attach'])
  })
  it('checks a draft and builds its body, never with provision', () => {
    const d = { ...emptyGrantDraft('PA'), grantee: 'coord-1', scopes: ['write', 'read', 'provision'], roles: 'implementer, implementer', newAgents: true }
    expect(grantProblems(d)).toEqual({})
    expect(grantBody(d)).toEqual({ grantee: 'coord-1', workspaces: ['PA'], scopes: ['read', 'write'], roles: ['implementer'], new_agents: true, binding: 'subnet', max_count: 2, expires_in_days: 1 })
    expect(grantProblems({ ...d, grantee: 'Coord 1', maxCount: '51', expiresInDays: '0' })).toEqual({
      grantee: 'Name the agent: a handle such as coord-1.',
      maxCount: 'A whole number of uses, 1 to 50.',
      expiresInDays: 'A whole number of days, 1 to 30.',
    })
    expect(grantState({ expires_at: NOW + 1, used_count: 2, max_count: 2 }, NOW)).toBe('used up')
    expect(grantState({ expires_at: NOW, used_count: 0, max_count: 2 }, NOW)).toBe('expired')
  })

  it('lists unticked warnings', () => {
    const v = view({ address_seen: false })
    const w = warnings(v, initialGrant(v), false)
    expect(unticked(w, new Set(['new_agent'])).map((x) => x.tick)).toEqual(['new_address'])
  })
})

describe('agentCase for an agent the viewer cannot see (finding r-13)', () => {
  it('reads unknown, not missing, and cannot be approved', () => {
    const v = view({ new_agent: false, agent_exists: false, agent_unknown: true })
    expect(agentCase(v)).toBe('unknown')
    expect(blockedText(v)).toMatch(/not shown to you/)
    expect(agentCase(view({ new_agent: false, agent_exists: false }))).toBe('missing')
  })
})

describe('requestState past the pickup deadline (finding r-20)', () => {
  it('reads pickup_expired once an approved request was not picked up in time', () => {
    const v = view({ state: 'approved', pickup_by: NOW + 60_000 })
    expect(requestState(v, NOW)).toBe('approved')
    expect(requestState(v, NOW + 60_000)).toBe('pickup_expired')
    expect(requestState({ ...v, collected_at: NOW }, NOW + 60_000)).toBe('approved')
  })
})

describe('approverProblem: the approver\'s authority on the card (finding r-35)', () => {
  const admin = { operator: false, admin: (ws: string) => ws === 'PA', runs: ['lead'] }
  it('an admin approves a new agent for one workspace they administer, and an operator for all (BAT-322)', () => {
    const v = view()
    const g = { ...initialGrant(v, admin), scopes: ['read', 'write'] }
    expect([approverProblem(v, g, admin), approveProblem(v, g, 'WDJB-MJHT', false, new Set(['new_agent']), admin)]).toEqual(['', ''])
    const both = view({ workspaces: [{ workspace: 'PA', role: 'x' }, { workspace: 'PB', role: 'x' }] })
    const two = { operator: false, admin: () => true }
    const all = initialGrant(both, two)
    expect([oneOf(both, two), approverProblem(both, all, two)]).toEqual([['PA', 'PB'], `Approve ${v.agent} for one of PA, PB, and leave the others out: you can add it to them afterwards.`])
    expect(approverProblem(both, { ...all, workspaces: all.workspaces.map((w, i) => ({ ...w, on: i === 1 })) }, two)).toBe('')
    const op = { operator: true, admin: () => false }
    expect([oneOf(both, op), approverProblem(both, all, op)]).toEqual([[], ''])
  })
  it('a full month stops an admin, who picks another workspace or asks who runs the server (BAT-322)', () => {
    const at = Date.now() + 20 * 86_400_000
    const v = view({ workspaces: [{ workspace: 'PA', role: 'x', next_agent_at: at }, { workspace: 'PB', role: 'x' }] })
    expect(approverProblem(v, initialGrant(v, admin), admin)).toMatch(/^PA’s admins have made as many new agents as they may in 30 days: ask lead to approve it now, or have the device ask again from .+\.$/)
    expect(onlyDenyText(v, admin)).toMatch(/^PA’s admins/)
    expect(onlyDenyText(v, { ...admin, runs: [] })).toContain('ask the person who runs this server to approve it now')
    // PB is not full, so whoever administers both picks it.
    expect(onlyDenyText(v, { operator: false, admin: () => true })).toBe('')
    expect(onlyDenyText(v, { operator: true, admin: () => true })).toBe('')
  })
  it('a name that is taken or reads like another can only be denied; an operator ticks one that reads like another (BAT-322)', () => {
    const refused = view({ handle_refused: true })
    expect(blockedText({ ...refused, looks_like: 'rev-13' })).toBe(`${refused.agent} reads like rev-13, so it cannot be approved. Deny it, and have the device ask again with another name.`)
    expect(blockedText(refused)).toBe(`${refused.agent}, or a name that reads like it, is in use on this server, so it cannot be approved. Deny it, and have the device ask again with another name.`)
    const like = view({ looks_like: 'rev-13' })
    const g = initialGrant(like)
    expect([blockedText(like), approveStop(like, g, 'WDJB-MJHT', false, new Set(['new_agent']))?.text]).toEqual(['', 'Tick the warning: a name like another’s.'])
    expect(approveBody(like, g, 'WDJB-MJHT', false, new Set(['new_agent', 'like_handle'])).confirm).toEqual(expect.arrayContaining(['new_agent', 'like_handle']))
  })
  it('a workspace the approver does not administer starts off, and granting it is refused', () => {
    const v = view({ new_agent: false, agent_exists: true, workspaces: [{ workspace: 'PA', role: 'coordinator' }, { workspace: 'PB', role: 'coordinator' }] })
    const g = initialGrant(v, admin)
    expect(g.workspaces.map((w) => w.on)).toEqual([true, false])
    expect(approverProblem(v, g, admin)).toBe('')
    const both = { ...g, workspaces: g.workspaces.map((w) => ({ ...w, on: true })) }
    expect(approverProblem(v, both, admin)).toBe('You do not administer PB: leave it out.')
  })
})

describe('approveStop: a phone bar\'s short words where the sentence is longer than its two lines', () => {
  const admin = { operator: false, admin: (ws: string) => ws === 'PA', runs: ['lead'] }
  it('gives short words for the authority and the expiry, and none where the sentence fits', () => {
    const v = view()
    const full = view({ workspaces: [{ workspace: 'PA', role: 'x', next_agent_at: Date.now() }] })
    expect(approveStop(full, initialGrant(full, admin), 'WDJB-MJHT', false, new Set(['new_agent']), admin)).toEqual({ text: expect.stringMatching(/ask lead/), short: 'The month is full: ask lead.' })
    const adds = view({ new_agent: false, agent_exists: true, workspaces: [{ workspace: 'PA', role: 'coordinator' }, { workspace: 'PB', role: 'coordinator' }] })
    const both = { ...initialGrant(adds, admin), workspaces: initialGrant(adds, admin).workspaces.map((w) => ({ ...w, on: true })) }
    expect(approveStop(adds, both, 'WDJB-MJHT', false, new Set(), admin)).toEqual({ text: 'You do not administer PB: leave it out.', short: 'Leave out what you do not administer.' })
    const op = initialGrant(v)
    expect(approveStop(v, { ...op, expiresInDays: '0' }, 'WDJB-MJHT', false, new Set(['new_agent']))).toEqual({ text: 'The expiry is a whole number of days, 1 to 3,650, or empty for never.', short: 'Expiry: 1 to 3,650 days, or empty.' })
    expect(approveStop(v, op, '', false, new Set(['new_agent']))).toEqual({ text: 'Type the code the device shows.' })
    expect(approveStop(v, op, 'WDJB-MJHT', false, new Set(['new_agent']))).toBeUndefined()
  })
})

describe('proposalApproveProblem (R281)', () => {
  it('offers Approve only when the server says the viewer may approve it, whatever the operation', () => {
    for (const operation of ['connection.add', 'connection.update', 'config.change', 'focus.change', 'item.update']) {
      const row = (may?: boolean): Partial<ProposalView> => (may === undefined ? { operation } : { operation, may_approve: may })
      expect(proposalApproveProblem(row(true))).toBe('')
      expect(proposalApproveProblem(row(false))).toBe('You can’t approve it; you can deny it.')
      // Absent means false.
      expect(proposalApproveProblem(row())).toBe('You can’t approve it; you can deny it.')
    }
  })
})

describe('a request whose text was redacted while it waited (ui_proposal_redacted)', () => {
  it('can only be denied, whatever its may_approve and its operation, and says so first', () => {
    for (const operation of ['lint_allow.add', 'config.change', 'doc.save', 'focus.change', 'workspace.create'])
      for (const may_approve of [true, false]) expect(proposalApproveProblem({ operation, may_approve, redacted: true })).toBe('Its text was redacted after it was proposed, so it can only be denied.')
    expect(proposalApproveProblem({ operation: 'lint_allow.add', may_approve: true, redacted: false })).toBe('')
  })
})

describe('focusFields', () => {
  it('names a focus change’s projects by place, never its JSON', () => {
    expect(focusFields({ expected_version: 2, now: [{ arc: 'PA-1', at_least: 1 }, { arc: 'PA-4' }], next: [], paused: null })).toEqual([
      { path: 'Now', value: 'PA-1, PA-4' },
      { path: 'Next', value: 'none' },
      { path: 'Paused', value: 'none' },
    ])
  })
})

describe('itemChange (BAT-65)', () => {
  it("says an item.update's change in the Edit dialog's words, never the JSON", () => {
    expect(itemChange({ expected_version: 2, fields: { text: 'Reproduce on a clean install', owner: 'role:reviewer', done_when: '' } })).toEqual([
      { label: 'Item', value: 'Reproduce on a clean install', markdown: true },
      { label: 'Owner', value: 'Role reviewer' },
      { label: 'Done when', value: 'Cleared' },
    ])
    // Read with the item, each field has what it is now, and the item's own words name it.
    const was = { text: 'Reproduce it', owner: 'rev-1', done_when: 'It fails twice' }
    expect(itemChange({ fields: { text: 'Reproduce on a clean install', owner: 'role:reviewer', done_when: '' } }, was)).toEqual([
      { label: 'Item', value: 'Reproduce on a clean install', was: 'Reproduce it', markdown: true },
      { label: 'Owner', value: 'Role reviewer', was: 'rev-1' },
      { label: 'Done when', value: '', was: 'It fails twice', markdown: true },
    ])
    expect(itemChange({ fields: { detail: 'Use a fresh box.' } }, was)).toEqual([
      { label: 'Item', value: 'Reproduce it', markdown: true },
      { label: 'Notes', value: 'Use a fresh box.', was: '', markdown: true },
    ])
    expect(itemChange({ state: 'dropped', reason: 'Not needed', fields: { owner: 'rev-1', position: 2, evidence: [{}] } })).toEqual([
      { label: 'Owner', value: 'rev-1' },
      { label: 'State', value: 'Dropped: Not needed' },
      { label: 'Place', value: '2 among the open items' },
      { label: 'Evidence', value: '1 reference' },
    ])
    expect(itemChange(null)).toEqual([])
  })
})


// Round 3, R3-28: a connection's and a member's change in the UI's words.
describe('proposalTitle (R98 words)', () => {
  it('says connection and permissions, built from the server’s sentence', () => {
    expect(proposalTitle({ operation: 'connection.update', what: "Set connection box-a (impl-1)'s scopes from read, write to read, write, decide" })).toBe(
      "Change box-a (impl-1)'s permissions: read, write → read, write, decide",
    )
    expect(proposalTitle({ operation: 'connection.revoke', what: 'Revoke connection box-a (impl-1)' })).toBe('Revoke the connection box-a (impl-1)')
    expect(proposalTitle({ operation: 'connection.add', what: 'Add connection box-c for coord-1 in PA with read, decide; coord-1 collects its enrolment code' })).toBe(
      'Add the connection box-c for coord-1 in PA with read, decide; coord-1 collects its enrolment code',
    )
    expect(proposalTitle({ operation: 'member.update', what: 'Give impl-1 in PA roles implementer, reviewer; now roles implementer' })).toBe(
      "Set impl-1's roles in PA to implementer, reviewer (now implementer)",
    )
    expect(proposalTitle({ operation: 'member.update', what: 'Give dev-2 in PA admin access; now member access' })).toBe('Change dev-2 in PA: admin access (now member access)')
    // Anything else keeps the server's words.
    expect(proposalTitle({ operation: 'member.remove', what: 'Remove impl-1 from PA' })).toBe('Remove impl-1 from PA')
  })

  it('names a lone change of a one-line value, and leaves a text with line breaks to its sentence (BAT-176)', () => {
    const what = 'Change the workflow config of PA'
    expect(proposalTitle({ operation: 'config.change', what, diff: [{ path: 'agent_checks', before: 'warn', after: 'refuse' }] })).toBe('Change agent check from warn to refuse')
    expect(proposalTitle({ operation: 'config.change', what, diff: [{ path: 'agent_rules', before: 'One.\nTwo.', after: 'One.\nThree.' }] })).toBe(what)
    expect(proposalTitle({ operation: 'config.change', what, diff: [{ path: 'agent_rules', after: 'One.\nTwo.' }] })).toBe(what)
  })

  it('names no config word for a lone change to a workflow: its list says it (BAT-298)', () => {
    const title = (path: string, said: string) => proposalTitle({ operation: 'config.change', what: `Change PA's config: ${said}`, diff: [{ path, before: true }] })
    expect(title('workflow.transitions[5].guards.human_only', 'workflow')).toBe("Change PA's config: workflow")
    expect(title('arc_workflow.transitions[2].guards.requires_reason', 'arc workflow')).toBe("Change PA's config: project workflow")
    expect(title('columns.in-review.wip', 'columns')).toBe("Change PA's config: columns")
  })

  it('says a lowering of the human-only floor in plain words, never its diff’s leaf (R444)', () => {
    const what = 'Change the workflow config of PA'
    const diff = [{ path: 'workflow.transitions[5].guards.human_only', before: true }]
    const lowers = ['Agents may now move a ticket from backlog to wont-fix. Only people could before.']
    expect(proposalTitle({ operation: 'config.change', what, diff, lowers })).toBe('Lower who must be a person: backlog → wont-fix')
    expect(proposalTitle({ operation: 'config.change', what, diff, lowers: [...lowers, 'Agents may now write wont_fix_reason. Only people could before.'] })).toBe('Lower who must be a person: 2 rules')
    expect(proposalTitle({ operation: 'config.change', what, lowers_floor: true })).toBe('Lower who must be a person')
  })

  it('names the lone move in the workflow’s labels, a ticket’s or an arc’s, and no move a label leaves unclear (R445)', () => {
    const what = 'Change the workflow config of PA'
    const title = (l: string) => proposalTitle({ operation: 'config.change', what, lowers: [l] })
    expect(title('Agents may now move a ticket from Awaiting approval to Won’t fix. Only people could before.')).toBe('Lower who must be a person: Awaiting approval → Won’t fix')
    expect(title('Agents may now move an arc from Idea to To shape. Only people could before.')).toBe('Lower who must be a person: Idea → To shape')
    expect(title('Agents may now move a ticket from In review to Approved. Only people moved a ticket into Approved before.')).toBe('Lower who must be a person: In review → Approved')
    expect(title('Agents may now move a ticket from Ready to start to Doing. Only people could before.')).toBe('Lower who must be a person')
    expect(title('Agents may now write wont_fix_reason. Only people could before.')).toBe('Lower who must be a person')
  })
})

describe('a move proposal (BAT-42, R244, R246)', () => {
  const move = proposal({ key: 'PA-P9', operation: 'ticket.transition', params: { key: 'PA-19' }, body: { to: 'wont-fix', expected_version: 3, fields: { wont_fix_reason: 'Duplicate of PA-12' } } })
  it('approves by the move itself, adding a confirm only when the person gives it', () => {
    expect(approvalRequest(move, 'k1')).toEqual({
      method: 'POST',
      path: '/v1/tickets/PA-19/transition',
      body: { to: 'wont-fix', expected_version: 3, fields: { wont_fix_reason: 'Duplicate of PA-12' }, proposal: 'PA-P9', idempotency_key: 'k1' },
    })
    expect(approvalRequest(move, 'k2', undefined, ['confirm_open_waits', 'confirm_wip']).body).toMatchObject({ confirm_open_waits: true, confirm_wip: true })
    // Only a move takes one.
    expect(approvalRequest(proposal(), 'k3', undefined, ['confirm_wip']).body).not.toHaveProperty('confirm_wip')
  })
  it('a new agent whose name reads like another is approved once its person says the name is meant (BAT-322)', () => {
    const agent = proposal({ operation: 'agent.create', params: {}, body: { handle: 'rev-l3' } })
    const refused = { code: 'confirmation_required', like: 'rev-13' }
    expect([proposalAsks(agent, refused), confirmWords(['like_handle'])]).toEqual([['like_handle'], 'Make it anyway'])
    expect(approvalRequest(agent, 'k1', undefined, ['like_handle']).body).toEqual({ handle: 'rev-l3', proposal: agent.key, idempotency_key: 'k1', confirm: ['like_handle'] })
    expect(approvalRequest(agent, 'k2').body).not.toHaveProperty('confirm')
    // Nothing else is asked for, of it or of another operation; a move's asks are its own.
    expect([proposalAsks(agent, { code: 'validation_failed' }), proposalAsks(agent, undefined), proposalAsks(proposal(), refused), proposalAsks(move, { code: 'wip_limit_reached' })]).toEqual([[], [], [], ['confirm_wip']])
    expect(approvalRequest(proposal(), 'k3', undefined, ['like_handle']).body).not.toMatchObject({ confirm: ['like_handle'] })
  })
  it('asks for a confirm only where a move past it may go, as the move dialog does', () => {
    expect(moveConfirms({ code: 'wip_limit_reached' })).toEqual(['confirm_wip'])
    expect(moveConfirms({ code: 'blocked', waits: [{ kind: 'decision' }], violations: [{ code: 'blocked', field: 'waits' }] })).toEqual(['confirm_open_waits'])
    expect(moveConfirms({ code: 'blocked', waits: [{ kind: 'decision' }], violations: [{ code: 'blocked', field: 'waits' }, { code: 'blocked', field: 'wip' }] })).toEqual(['confirm_open_waits', 'confirm_wip'])
    // An open finding is closed, never confirmed past; anything else asks nothing.
    expect(moveConfirms({ code: 'blocked', waits: [{ kind: 'decision' }], violations: [{ code: 'blocked', field: 'waits' }, { code: 'open_findings', field: 'findings' }] })).toEqual([])
    expect(moveConfirms({ code: 'version_conflict' })).toEqual([])
    expect(moveConfirms(undefined)).toEqual([])
    expect(confirmWords(['confirm_open_waits', 'confirm_wip'])).toBe('Move anyway, past its open waits and the WIP limit (recorded as yours)')
  })
  it('offers a move past a required review only to a person its who_can names, when nothing else holds it (R303)', () => {
    const review = { code: 'review_required', field: 'review' }
    const refused = (actors: string[], violations = [review]) => ({ code: 'review_required', violations, who_can: { kind: 'human', credential: 'web_session', actors } })
    expect(reviewConfirmable(refused(['lead', 'pat']), 'pat')).toBe(true)
    // A refusal with no violations list is the one review_required.
    expect(reviewConfirmable({ code: 'review_required', who_can: { actors: ['pat'] } }, 'pat')).toBe(true)
    // Not named: an agent's handle, or another person's.
    expect(reviewConfirmable(refused(['lead']), 'pat')).toBe(false)
    expect(reviewConfirmable(refused(['lead']), 'impl-1')).toBe(false)
    expect(reviewConfirmable(refused(['pat']), undefined)).toBe(false)
    // Anything else holding the move: no confirm passes it here.
    expect(reviewConfirmable(refused(['pat'], [review, { code: 'items_unsettled', field: 'items' }]), 'pat')).toBe(false)
    expect(reviewConfirmable({ code: 'blocked', who_can: { actors: ['pat'] } }, 'pat')).toBe(false)
    expect(reviewConfirmable({ code: 'review_required' }, 'pat')).toBe(false)
    expect(reviewConfirmable(undefined, 'pat')).toBe(false)
  })
  it('says the move in words, labelled', () => {
    expect(operationLabel('ticket.transition')).toBe('Ticket move')
    expect(moveChange(move.body)).toEqual([
      { label: 'Won’t fix reason', value: 'Duplicate of PA-12' },
    ])
  })
})

describe('withEdits (Edit before approving, R330, R338)', () => {
  it('sends the person’s text on the version they read, marked edited, keeping the proposal and the key', () => {
    const stored = { text: '## A\n\nProposed.\n', expected_version: 1, note: 'Why', proposal: 'PA-P1', idempotency_key: 'k' }
    expect(withEdits(stored, { text: '## A\n\nMine.\n', version: 3 })).toEqual({ text: '## A\n\nMine.\n', expected_version: 3, note: 'Why', proposal: 'PA-P1', idempotency_key: 'k', edited: true })
    // The stored body is left as it was.
    expect(stored).not.toHaveProperty('edited')
  })
})

describe('the grant form’s roles (BAT-180)', () => {
  // A role the config names only as a decliner of findings, a taker-over of stalled claims or a claim limit
  // is offered as a check box, as the role picker lists it, and is the first of its kind, not a typo.
  const config = { grants: { finding_decline: ['keeper'], claim_takeover: ['steward'] }, limits: { roles: { scribe: 1 } }, workflow: { transitions: [{ from: 'review', to: 'merged', guards: { allowed_roles: ['reviewer'] } }] } } as never
  it('names the roles the config gives powers to, wherever it names them', () => {
    expect([...namedRoles(config)].sort()).toEqual(['keeper', 'reviewer', 'scribe', 'steward'])
  })
  it('offers the roles held and the roles the config names, once each', () => {
    expect(grantRoleChoices(config, [{ roles: ['implementer', 'reviewer'] }, { roles: ['implementer'] }])).toEqual(['implementer', 'keeper', 'reviewer', 'scribe', 'steward'])
  })
})

describe('batchOutcomeText', () => {
  it('counts what the server took, not what was tried, and names the refused with the unsent', () => {
    expect(batchOutcomeText([{ name: 'PA-P1', done: true }, { name: 'PA-P2', done: false }, { name: 'PA-P3' }])).toBe('1 of 3 went. Not approved or denied: PA-P2, PA-P3.')
  })
  it('never says one was refused when its reply was lost', () => {
    expect(batchOutcomeText([{ name: 'PA-P1', done: true }, { name: 'PA-P2', unknown: true }])).toBe('1 of 2 went. Baton didn’t confirm PA-P2; check it.')
    expect(batchOutcomeText([{ name: 'PA-P1', unknown: true }, { name: 'PA-P2', unknown: true }, { name: 'PA-P3' }])).toBe('0 of 3 went. Not approved or denied: PA-P3. Baton didn’t confirm PA-P1, PA-P2; check them.')
  })
})

describe('an approval refused because of a redaction (ui_approve_over_redacted)', () => {
  it('says so when its approver, told, approves it again', () => {
    const r = approvalRequest(proposal({ operation: 'item.update', params: { key: 'PA-7', id: 'i1' }, body: { expected_version: 1, fields: { text: 'Call twice' } } }), 'k1', undefined, [], true)
    expect(r.body).toEqual({ expected_version: 1, fields: { text: 'Call twice' }, proposal: 'PA-P7', idempotency_key: 'k1', over_redacted: true })
  })
})
