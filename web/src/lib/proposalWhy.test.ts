// Every proposal says at its top who asks, why it waits and what approving
// does, and its heading says the change in a few words: one entry for each
// operation the API marks proposable.
import { describe, expect, it } from 'vitest'
import openapi from '../../../api/openapi.json?raw'
import { approvalWhy, proposalHeading, WHY, type WhyOf } from './proposalWhy'

type Op = { operationId?: string; 'x-baton'?: { proposable?: boolean; admin_agents?: boolean; access?: string } }
const ops = Object.values(JSON.parse(openapi).paths as Record<string, Record<string, Op>>)
  .flatMap((path) => Object.values(path))
  .filter((o) => o['x-baton']?.proposable)

const agent = { by: { kind: 'agent', handle: 'planner-1' } }
const of = (operation: string, what: string, body: unknown = {}, params: Record<string, string> = { ws: 'SHOP' }): WhyOf => ({ key: 'SHOP-P2', operation, what, body, params, proposed: agent }) as unknown as WhyOf
const line = (p: WhyOf) => {
  const w = approvalWhy(p)!
  return `${w.who} ${w.rule} ${w.does}`
}

const ALSO = ', or an agent allowed to approve'

// For each kind: a proposal, its heading and its line.
const kinds: [WhyOf, string, string][] = [
  [of('agent.create', 'Create the agent builder-4', { handle: 'builder-4' }, {}), 'Create the agent builder-4', 'planner-1, an agent, asks for this. A new agent waits for a person who runs this server. Approving creates builder-4, which can do nothing until it is added to a workspace and given a connection.'],
  [
    of('workspace.create', 'Create the workspace PORT, The port; planner-1 joins it with read, write as implementer', { key: 'PORT', name: 'The port', admin: 'lead', join: { roles: ['implementer'], scopes: ['read', 'write'] } }, {}),
    'Create the workspace PORT, The port',
    'planner-1, an agent, asks for this. Only you can approve it, because planner-1 named you as the workspace’s admin. Approving makes PORT at once.',
  ],
  [of('member.add', 'Add builder-4 to SHOP with agent access as implementer', { handle: 'builder-4', access: 'agent', roles: ['implementer'] }), 'Add builder-4 to SHOP', `planner-1, an agent, asks for this. An agent’s change to a workspace’s members waits for an admin of it${ALSO}. Approving adds builder-4 to SHOP at once.`],
  [of('member.update', 'Give builder-1 in SHOP roles reviewer; now roles implementer', { roles: ['reviewer'] }, { ws: 'SHOP', handle: 'builder-1' }), 'Change builder-1’s roles in SHOP', `planner-1, an agent, asks for this. An agent’s change to a workspace’s members waits for an admin of it${ALSO}. Approving changes builder-1’s roles at once.`],
  [of('member.remove', 'Remove builder-1 from SHOP', {}, { ws: 'SHOP', handle: 'builder-1' }), 'Remove builder-1 from SHOP', `planner-1, an agent, asks for this. An agent’s change to a workspace’s members waits for an admin of it${ALSO}. Approving takes builder-1 out of SHOP at once.`],
  [
    of('connection.add', 'Add connection box-2 for planner-1 in SHOP with read, write; planner-1 collects its enrolment code', { host_label: 'box-2', scopes: ['read', 'write'], workspaces: ['SHOP'] }, { handle: 'planner-1' }),
    'Add the connection box-2 for planner-1',
    `planner-1, an agent, asks for this. An agent’s new connection waits for an admin of every workspace it reaches, a person who runs this server${ALSO}. Approving adds it: planner-1 then collects its enrolment code, and whoever holds that code acts as planner-1.`,
  ],
  [
    of('connection.update', "Set connection box-a (builder-1)'s scopes from read, write to read, write, decide", { scopes: ['read', 'write', 'decide'] }, { handle: 'builder-1', id: 'c_1' }),
    'Change box-a (builder-1)’s permissions',
    `planner-1, an agent, asks for this. An agent’s change to a connection’s permissions waits for an admin of every workspace it reaches, a person who runs this server${ALSO}. Approving gives it the new permissions at once, in the session it is in.`,
  ],
  [of('connection.revoke', 'Revoke connection box-a (builder-1)', { reason: 'lost' }, { handle: 'builder-1', id: 'c_1' }), 'Revoke the connection box-a (builder-1)', `planner-1, an agent, asks for this. An agent’s wish to end a connection waits for a workspace admin, a person who runs this server${ALSO}. Approving ends it in this workspace, and in any other you are an admin of; approved by a person who runs this server, it ends everywhere.`],
  [{ ...of('config.change', "Change SHOP's config: labels", { expected_version: 4, config: {} }), diff: [{ path: 'labels[3]', after: 'web-ui' }] } as WhyOf, 'Add label web-ui', `planner-1, an agent, asks for this. An agent’s change to a workspace’s config waits for an admin of it${ALSO}. Approving puts it in force at once, as config version 5.`],
  [of('focus.change', "Set SHOP's focus: Now SHOP-1; Next none; paused none", { expected_version: 2 }), 'Change SHOP’s focus', `planner-1, an agent, asks for this. An agent’s change to the focus waits for someone with the projects permission at edit level${ALSO}. Approving saves it as focus version 3; agents hear it on their next call.`],
  [of('template.edit', 'Write version 3 of template bug in SHOP, and make it the active one', { activate: true }, { ws: 'SHOP', key: 'bug' }), 'Change the template bug', `planner-1, an agent, asks for this. An agent’s change to a template waits for a workspace admin${ALSO}. Approving saves it as version 3 and makes that the active one.`],
  [of('lint_allow.add', 'Let "/opt/shop" pass the lint rule local-path in SHOP', { pattern: '/opt/shop', rule: 'local-path' }), 'Allow a text past the lint rule local-path', `planner-1, an agent, asks for this. An agent’s exception to a lint rule waits for a workspace admin${ALSO}. Approving lets the text below past the rule across SHOP.`],
  [of('item.update', 'On SHOP-11\'s item "Ask the courier", reword it to "Ask twice"', { fields: { text: 'Ask twice' } }, { key: 'SHOP-11', id: 'i_1' }), 'Reword an item on SHOP-11', `planner-1, an agent, asks for this. An agent changes only the items it or its role owns, so this waits for a person${ALSO}. Approving changes the item at once.`],
  [of('ticket.transition', "Move SHOP-3 from Backlog to Won't fix", { to: 'wont-fix' }, { key: 'SHOP-3' }), "Move SHOP-3 from Backlog to Won't fix", `planner-1, an agent, asks for this. The workflow keeps this move for people, so it waits for a person who may make it${ALSO}. Approving moves the ticket at once.`],
  [of('arcs.move', 'Move 2 projects: SHOP-4 to To shape, SHOP-5 to To shape', { moves: [{}, {}] }), 'Move 2 projects', `planner-1, an agent, asks for this. The workflow keeps these moves for people, so they wait for someone with the projects permission at edit level${ALSO}. Approving makes the moves you leave ticked, at once.`],
  [{ ...of('doc.save', 'Change to the document “Delivery”', { expected_version: 1 }, { ws: 'SHOP', doc: 'SHOP-R1' }) }, 'Change to the document “Delivery”', 'planner-1, an agent, made this change. An agent’s change to a document waits for a person, or an agent allowed to approve. Approving saves it as a new version; earlier versions can be restored from History.'],
]

describe('every proposable operation', () => {
  it('is one the API marks proposable, with its line here', () => {
    expect(ops.map((o) => o.operationId).sort()).toEqual(Object.keys(WHY).sort())
    expect(kinds.map(([p]) => p.operation).sort()).toEqual(Object.keys(WHY).sort())
  })
  it('says a projects level raised holds at once, and one lowered ends the live sessions', () => {
    const line = (from: string, to: string) =>
      approvalWhy(of('connection.update', `Set connection box-a (builder-1)'s scopes from read, ${from} to read, ${to}`, { scopes: ['read', to] }, { handle: 'builder-1', id: 'c_1' }))!.does
    expect(line('arcs_propose', 'arcs')).toBe('Approving gives it the new permissions at once, in the session it is in.')
    expect(line('arcs', 'arcs_propose')).toBe('Approving changes them at once and ends its live sessions.')
  })
  it.each(kinds.map(([p, h, l]) => [p.operation, p, h, l] as const))('%s: a short heading, and the line', (_, p, heading, why) => {
    expect(proposalHeading(p)).toBe(heading)
    expect(line(p)).toBe(why)
  })
  it('names an agent as an approver unless only an operator approves it', () => {
    for (const o of ops) {
      const [p] = kinds.find(([k]) => k.operation === o.operationId)!
      // A proposed agent.create makes an agent for no workspace, which an operator alone does; an admin's is never proposed.
      const access = o.operationId === 'agent.create' ? 'operator' : o['x-baton']!.access
      expect(approvalWhy(p)!.rule.includes('an agent allowed to approve'), o.operationId).toBe(access !== 'operator')
      // An admin operation says an admin, one for any writer does not; a new workspace's names its own admin-to-be.
      expect(/\badmin\b/.test(approvalWhy(p)!.rule), o.operationId).toBe(access === 'admin' || o.operationId === 'template.edit' || o.operationId === 'workspace.create')
    }
  })
})

describe('the line', () => {
  it('calls a person’s own proposal a person’s', () => {
    const w = approvalWhy({ ...of('focus.change', '', { expected_version: 2 }), proposed: { by: { kind: 'human', handle: 'priya' } } } as unknown as WhyOf)!
    expect(w.who).toBe('priya asks for this.')
    expect(w.rule).toBe('A change to the focus waits for someone with the projects permission at edit level, or an agent allowed to approve.')
  })
  it('names no one who runs the server where a connection’s projects permission changes', () => {
    const w = (now: string[], was = 'read, write') => approvalWhy(of('connection.update', `Set connection box-a (b)'s scopes from ${was} to ${now.join(', ')}`, { scopes: now }))!.rule
    expect(w(['read', 'write', 'arcs'])).not.toContain('runs this server')
    expect(w(['read', 'arcs'], 'read, arcs')).toContain('runs this server')
    expect(approvalWhy(of('connection.add', '', { scopes: ['read', 'arcs_propose'] }))!.rule).not.toContain('runs this server')
  })
  it('says a connection losing a permission ends its sessions', () => {
    expect(approvalWhy(of('connection.update', "Set connection box-a (b)'s scopes from read, write to read", { scopes: ['read'] }))!.does).toBe('Approving changes them at once and ends its live sessions.')
  })
  it('says one project’s move as one, and names it in the heading', () => {
    const p = of('arcs.move', 'Move 1 project: SHOP-13 to To shape', { moves: [{}] })
    expect(proposalHeading(p)).toBe('Move SHOP-13 to To shape')
    expect(line(p)).toBe('planner-1, an agent, asks for this. The workflow keeps this move for people, so it waits for someone with the projects permission at edit level, or an agent allowed to approve. Approving makes the move at once.')
  })
  it('says a template version left inactive', () => {
    expect(approvalWhy(of('template.edit', 'Write version 3 of template bug in SHOP', {}, { key: 'bug' }))!.does).toBe('Approving saves it as version 3; the active version stays until someone changes it.')
  })
  it('promises nothing of approving what approving would not do', () => {
    const p = of('item.update', '', {}, { key: 'SHOP-11' })
    expect(approvalWhy({ ...p, stale: true })!.does).toBe('')
    expect(approvalWhy({ ...p, proposer_gone: true })!.does).toBe('')
  })
  it('is none for an operation it does not know', () => {
    expect(approvalWhy(of('thing.do', 'Do it'))).toBeUndefined()
    expect(proposalHeading(of('thing.do', 'Do it'))).toBe('Do it')
  })
})

describe('an item’s heading', () => {
  const h = (body: unknown) => proposalHeading(of('item.update', 'long', body, { key: 'SHOP-11' }))
  it('says the one thing that changes, or that several do', () => {
    expect(h({ fields: { text: 'a', done_when: 'b' } })).toBe('Reword an item on SHOP-11')
    expect(h({ fields: { done_when: 'b' } })).toBe('Say when an item on SHOP-11 is done')
    expect(h({ state: 'done' })).toBe('Tick an item done on SHOP-11')
    expect(h({ state: 'open' })).toBe('Reopen an item on SHOP-11')
    expect(h({ state: 'dropped', reason: 'x' })).toBe('Drop an item on SHOP-11')
    expect(h({ fields: { owner: 'role:reviewer' } })).toBe('Give an item on SHOP-11 to the reviewer role')
    expect(h({ fields: { owner: 'sam' } })).toBe('Give an item on SHOP-11 to sam')
    expect(h({ fields: { position: 2 } })).toBe('Move an item on SHOP-11')
    expect(h({ state: 'done', fields: { evidence: [] } })).toBe('Tick an item done on SHOP-11')
    expect(h({ fields: { text: 'a', owner: 'sam' } })).toBe('Change an item on SHOP-11')
    expect(h(null)).toBe('Change an item on SHOP-11')
  })
})
