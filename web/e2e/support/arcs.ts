// The arcs screens' world (arcs plan section 6), built through the real
// operations: arcs filed as ideas, shaped by a planner agent, approved into
// Now by lead, their children held by agents, a focus paused and an idea
// filed by an agent.
import { config } from './approve'
import { agentOn, want, type AgentSession, type BearerClient, type WebClient } from './api'
import { claimMove, move, TO_APPROVAL } from './decision'
import { addWait, goalTicket, moveTo, toApproval } from './needs'
import { key } from './ticket'

type Client = WebClient | BearerClient

/** A new arc in ws, an idea; its key. */
export async function newArc(c: Client, title: string, extra: Record<string, unknown> = {}, ws = 'PA'): Promise<string> {
  const r = want(await c.call('POST', `/v1/workspaces/${ws}/tickets`, { type: 'arc', title, priority: 'normal', idempotency_key: key('arc'), ...extra }), 201, 'ticket.create arc')
  return r.ticket.key
}

/** A task under arc; its key. */
export async function child(c: Client, arc: string, title: string, ws = 'PA'): Promise<string> {
  const r = want(await c.call('POST', `/v1/workspaces/${ws}/tickets`, { type: 'task', title, priority: 'normal', parent: arc, summary: { goal: `${title}, as the customer expects.` }, idempotency_key: key('child') }), 201, 'ticket.create child')
  return r.ticket.key
}

export async function focusOf(c: Client, ws = 'PA'): Promise<any> {
  return want(await c.call('GET', `/v1/workspaces/${ws}/focus`), 200, 'focus.get')
}

/** The focus as focus.change takes it, from focus.get. */
export function focusBody(f: any): Record<string, unknown> {
  return {
    ...(f.release ? { release: f.release } : {}),
    loose_at: f.loose_at,
    now: (f.now ?? []).map((r: any) => ({ arc: r.arc, at_least: r.at_least, ...(r.at_most ? { at_most: r.at_most } : {}) })),
    next: (f.next ?? []).map((r: any) => ({ arc: r.arc })),
    paused: (f.paused ?? []).map((r: any) => ({ arc: r.arc, ...(r.except?.length ? { except: r.except } : {}) })),
  }
}

/** Changes the focus from what it is now: change gets focus.change's body and returns the new one. */
export async function changeFocus(lead: WebClient, change: (b: Record<string, any>) => Record<string, unknown>, ws = 'PA'): Promise<number> {
  const f = await focusOf(lead, ws)
  const r = want(await lead.call('PUT', `/v1/workspaces/${ws}/focus`, { expected_version: f.version, ...change(focusBody(f)) }), 200, 'focus.change')
  return r.version
}

/** Shapes an idea: lead's Shape this, the planner's claim and its plan items, then the plan to review. */
export async function shape(lead: WebClient, planner: AgentSession, arc: string, items: string[]): Promise<void> {
  want(await move(lead, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(planner.session, arc, 'shaping'), 200, 'claim and shape')
  for (const text of items) want(await planner.session.call('POST', `/v1/tickets/${arc}/items`, { text, idempotency_key: key('item') }), 201, 'item.add')
  want(await move(planner.session, arc, 'plan-review'), 200, 'submit plan')
  want(await planner.session.call('POST', `/v1/tickets/${arc}/claim/release`, { idempotency_key: key('release') }), 200, 'claim.release after the plan')
}

/** A child readied by lead and claimed into in-progress by agent. */
export async function heldChild(lead: WebClient, agent: AgentSession, arc: string, title: string): Promise<string> {
  const t = await child(lead, arc, title)
  want(await move(lead, t, 'ready'), 200, 'child to ready')
  want(await claimMove(agent.session, t, 'in-progress'), 200, 'child claimed')
  return t
}

export interface ArcsWorld {
  planner: AgentSession
  impl1: AgentSession
  impl2: AgentSession
  /** In Now first, building, a child held by impl-1. */
  checkout: string
  /** Paused, building, a child impl-2 still finishes. */
  search: string
  /** To shape inside the paused arc. */
  searchSmall: string
  /** In Next, to shape. */
  gifts: string
  /** Later, its plan of three items waiting on lead. */
  invoices: string
  /** Later, held by plan-2 while it shapes it. */
  shaping: string
  planner2: AgentSession
  /** Ready tickets with no arc: the loose row's. */
  loose: string[]
  /** An agent's idea. */
  idea: string
  /** Dropped. */
  dropped: string
}

/** The full Arcs page: Now with a loose row, Next, Paused with an arc inside, Later, an agent's idea, a dropped arc, a release and capacity 6. */
export async function arcsWorld(lead: WebClient): Promise<ArcsWorld> {
  const c = await config(lead)
  want(await lead.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: { ...c.config, limits: { ...(c.config.limits ?? {}), workspace: 6 } } }), 200, 'config.change capacity 6')
  const planner = await agentOn(lead, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const impl1 = await agentOn(lead, 'PA', 'impl-1', 'box-a', 'implementer')
  const impl2 = await agentOn(lead, 'PA', 'impl-2', 'box-b', 'implementer')

  const checkout = await newArc(lead, 'Checkout that takes gift cards')
  await shape(lead, planner, checkout, ['Totals for gift cards', 'Receipts list the gift card'])
  want(await move(lead, checkout, 'building', { place: 'now:1' }), 200, 'approve plan into Now 1')
  await heldChild(lead, impl1, checkout, 'Gift card totals')
  await child(lead, checkout, 'Gift card on the receipt')
  // Each state of the rollup: one done, one in review, two ready, one of them blocked.
  const done = await child(lead, checkout, 'Gift card balance check')
  await toApproval(lead, done)
  await moveTo(lead, done, 'approved')
  await moveTo(lead, done, 'done', { fields: { merged_revision: 'a1b2c3d4' } })
  // In review, short of awaiting approval: a wait on a person would count it blocked.
  const review = await child(lead, checkout, 'Gift card refunds to the card')
  for (const [to, extra] of TO_APPROVAL.slice(0, 3)) await moveTo(lead, review, to, extra)
  const first = await child(lead, checkout, 'Gift card terms page')
  await moveTo(lead, first, 'ready')
  const blocked = await child(lead, checkout, 'Gift card emails')
  await moveTo(lead, blocked, 'ready')
  await addWait(lead, blocked, { kind: 'ticket', target: first, reason: 'The terms page says what the email links to.' })

  const search = await newArc(lead, 'Search that forgives typos')
  await shape(lead, planner, search, ['Fuzzy match on titles'])
  want(await move(lead, search, 'building', { place: 'now:2' }), 200, 'approve plan into Now 2')
  await heldChild(lead, impl2, search, 'Fuzzy title match')
  await moveTo(lead, await child(lead, search, 'Fuzzy match on tags'), 'ready')
  const searchSmall = await newArc(lead, 'Typo hints in the search box', { parent: search })
  want(await move(lead, searchSmall, 'to-shape'), 200, 'shape this, inside')

  const gifts = await newArc(lead, 'Gift cards in the phone app')
  want(await move(lead, gifts, 'to-shape'), 200, 'shape this, gifts')

  const invoices = await newArc(lead, 'Invoices in one click')
  await shape(lead, planner, invoices, ['One-click invoice from an order', 'The invoice as a PDF', 'Invoices listed on the order page'])

  // A planner shaping an arc in Later holds it: Agents now lists it, and Capacity counts it.
  const planner2 = await agentOn(lead, 'PA', 'plan-2', 'box-q', 'coordinator', ['read', 'write', 'arcs_propose'])
  const shaping = await newArc(lead, 'Order history export')
  want(await move(lead, shaping, 'to-shape'), 200, 'shape this, order history')
  want(await claimMove(planner2.session, shaping, 'shaping'), 200, 'plan-2 claims and shapes')

  const loose: string[] = []
  for (const title of ['Fix the footer link', 'Tidy the logs', 'Rename the build job']) {
    const t = await goalTicket(lead, title)
    await moveTo(lead, t, 'ready')
    loose.push(t)
  }

  const idea = await newArc(planner.session, 'Receipts by text message')
  const dropped = await newArc(lead, 'A loyalty points ledger')
  want(await move(lead, dropped, 'dropped', { reason: 'Gift cards cover it this quarter.' }), 200, 'drop')

  await changeFocus(lead, (b) => ({
    ...b,
    release: { name: 'Spring release', date: new Date(Date.now() + 11 * 86_400_000).toISOString().slice(0, 10) },
    now: (b.now as any[]).filter((r) => r.arc !== search),
    loose_at: 2,
    next: [{ arc: gifts }],
    paused: [{ arc: search }],
  }))
  return { planner, impl1, impl2, checkout, search, searchSmall, gifts, invoices, shaping, planner2, loose, idea, dropped }
}

/** A child made from a plan item, taken through review and approval to done. */
async function doneChild(lead: WebClient, arc: string, item: string, title: string): Promise<string> {
  const t = want(
    await lead.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title, priority: 'normal', parent: arc, fields: { from_item: item }, summary: { goal: `${title}, as the customer expects.` }, idempotency_key: key('built') }),
    201,
    'ticket.create from a plan item',
  ).ticket.key as string
  await toApproval(lead, t)
  await moveTo(lead, t, 'approved')
  await moveTo(lead, t, 'done', { fields: { merged_revision: 'a1b2c3d4' } })
  return t
}

export interface BuiltArc {
  arc: string
  /** The plan's items: two met with evidence, the third dropped as a leftover. */
  items: { id: string; text: string }[]
  /** The tickets made from the two items, done. */
  done: string[]
  /** A ticket filed under the arc and still open: children_open holds the arc in Building until it closes. */
  open: string
}

/**
 * On top of arcsWorld: an arc in Later, its plan of three items approved
 * with no place, a done ticket for each of the first two items, those items
 * done with their evidence, the third dropped with its reason, and one
 * ticket still open. toChecking closes that ticket and takes it to Checking.
 */
export async function builtArc(lead: WebClient, w: ArcsWorld): Promise<BuiltArc> {
  const arc = await newArc(lead, 'Discount codes at checkout')
  want(await move(lead, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(w.planner.session, arc, 'shaping'), 200, 'claim and shape')
  const plan: [string, string][] = [
    ['Enter and check a code', 'A valid code lowers the total before payment.'],
    ['Totals the server trusts', 'The payment call charges the server’s total, rounded half up to the cent.'],
    ['Rate limits for the code endpoint', 'A client is told to wait after ten tries a minute.'],
  ]
  for (const [text, done_when] of plan) want(await w.planner.session.call('POST', `/v1/tickets/${arc}/items`, { text, done_when, idempotency_key: key('item') }), 201, 'item.add')
  want(await move(w.planner.session, arc, 'plan-review'), 200, 'submit plan')
  want(await w.planner.session.call('POST', `/v1/tickets/${arc}/claim/release`, { idempotency_key: key('release') }), 200, 'claim.release after the plan')
  want(await move(lead, arc, 'building'), 200, 'approve plan, left in Later')
  const items = want(await lead.call('GET', `/v1/tickets/${arc}/items`, undefined, { state: 'all' }), 200, 'item.list').items as { id: string; text: string; version: number }[]
  const done = [await doneChild(lead, arc, items[0]!.id, 'Discount code field on the payment step'), await doneChild(lead, arc, items[1]!.id, 'Round discounts half up to the cent')]
  for (const [i, run] of [[0, 9512], [1, 9518]] as const) {
    want(
      await lead.call('PATCH', `/v1/tickets/${arc}/items/${items[i]!.id}`, { expected_version: items[i]!.version, state: 'done', fields: { confidence: 'verified', evidence: [{ url: `https://ci.example.org/runs/${run}`, url_kind: 'ci_run' }] }, idempotency_key: key('met') }),
      200,
      'item done with evidence',
    )
  }
  want(await lead.call('PATCH', `/v1/tickets/${arc}/items/${items[2]!.id}`, { expected_version: items[2]!.version, state: 'dropped', reason: 'Moved to a follow-up arc for abuse limits.', idempotency_key: key('left') }), 200, 'item dropped as a leftover')
  const open = await child(lead, arc, 'Codes in the admin’s order view')
  return { arc, items, done, open }
}

/** Closes the built arc's open ticket, then the planner takes the arc to Checking and lets it go. */
export async function toChecking(lead: WebClient, w: ArcsWorld, b: BuiltArc): Promise<void> {
  await moveTo(lead, b.open, 'wont-fix', { fields: { wont_fix_reason: 'The admin view waits for the next arc.' } })
  want(await claimMove(w.planner.session, b.arc, 'checking'), 200, 'the planner takes it to Checking')
  want(await w.planner.session.call('POST', `/v1/tickets/${b.arc}/claim/release`, { idempotency_key: key('release') }), 200, 'claim.release after the outcome')
}

/**
 * A target's hit area (plan section 6, "Every page uses 44-pixel targets";
 * R279 B-S4): the link's own box, or the box its stretched ::after covers,
 * and whether a press at the area's corners and centre lands on the link.
 */
export async function hitArea(target: import('@playwright/test').Locator): Promise<{ w: number; h: number; lands: boolean }> {
  return target.evaluate((el) => {
    const host = getComputedStyle(el, '::after').position === 'absolute' && el instanceof HTMLElement && el.offsetParent ? el.offsetParent : el
    host.scrollIntoView({ block: 'center' })
    const r = host.getBoundingClientRect()
    const pts = [
      [r.left + 3, r.top + 3],
      [r.right - 3, r.bottom - 3],
      [r.left + r.width / 2, r.top + r.height / 2],
    ]
    const lands = pts.every(([x, y]) => {
      const e = document.elementFromPoint(x, y)
      return !!e && (e === el || el.contains(e))
    })
    return { w: Math.round(r.width), h: Math.round(r.height), lands }
  })
}

/** Every target is at least 44 pixels each way and takes a press anywhere in its area. */
export async function expect44(targets: import('@playwright/test').Locator): Promise<void> {
  const all = await targets.all()
  if (all.length === 0) throw new Error('expect44: no targets')
  for (const t of all) {
    const a = await hitArea(t)
    const name = (await t.textContent())?.trim().slice(0, 40)
    if (a.w < 44 || a.h < 44 || !a.lands) throw new Error(`target "${name}" is ${a.w}x${a.h}${a.lands ? '' : ', and a press at its edge misses it'}`)
  }
}
