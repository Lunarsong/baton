// Helpers for slice 2c's tests (e2e/47 to 54) and its screens: waits,
// items and links through the real operations, needs.get as lead reads it,
// and a world that holds something in every section of the Dashboard, drawn
// after needs.html's (two workspaces, decisions, approvals, a request,
// questions, waits and items).
import { agentOn, humanOn, want, type AgentSession, type BearerClient, type WebClient } from './api'
import { askToEnrol, NEW_ADDRESS } from './approve'
import { answer, raise, TO_APPROVAL } from './decision'
import type { Lead } from './fixtures'
import type { Baton } from './server'
import { append, key, newTicket } from './ticket'
import { reviewByOther } from './workflow'

type Client = WebClient | BearerClient

/** A ticket's version now. */
export async function version(c: Client, t: string): Promise<number> {
  return want(await c.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get').ticket.version
}

/** Moves a ticket at its current version; fails unless it moves. */
export async function moveTo(c: Client, t: string, to: string, extra: Record<string, unknown> = {}) {
  return want(await c.call('POST', `/v1/tickets/${t}/transition`, { expected_version: await version(c, t), to, ...extra }), 200, `ticket.transition ${t} to ${to}`)
}

/**
 * A READY review by c before a move to `to` when the target needs one
 * (review_by_other): c held no claim on the ticket, so its review counts.
 */
export async function reviewFirst(c: Client, t: string, to: string) {
  const got = want(await c.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get')
  const next = (got.next_transitions ?? []) as { to: string; needs?: string[] }[]
  if (!next.some((n) => n.to === to && n.needs?.includes('review'))) return
  want(await c.call('POST', `/v1/tickets/${t}/reviews`, { idempotency_key: key('review'), verdict: 'READY', body: 'Reviewed before the move.' }), 200, `review.submit ${t}`)
}

/** Takes a ticket from backlog to awaiting-approval, the review and the last move by mover. */
export async function toApproval(c: Client, t: string, mover: Client = c) {
  for (const [to, extra] of TO_APPROVAL) {
    if (to === 'awaiting-approval') await reviewFirst(mover, t, to)
    await moveTo(to === 'awaiting-approval' ? mover : c, t, to, extra)
  }
}

/**
 * Nothing of the demo waits on its lead c: the ticket in review reviewed
 * and moved to approval, and every ticket awaiting approval approved.
 */
export async function demoDone(c: Client, ws = 'PA') {
  const board = want(await c.call('GET', `/v1/workspaces/${ws}/board`), 200, 'board.get')
  const cards = (state: string): string[] => (board.columns.find((x: { state: string }) => x.state === state)?.cards ?? []).map((x: { key: string }) => x.key)
  const review = cards('in-review')
  for (const t of review) {
    await reviewFirst(c, t, 'awaiting-approval')
    await moveTo(c, t, 'awaiting-approval')
  }
  for (const t of [...cards('awaiting-approval'), ...review]) await moveTo(c, t, 'approved')
}

/**
 * Names who (lead by default) as the reviewer of the demo's tickets in
 * review in ws, beside their assignees: a review never falls to a person by
 * default (R346), so a world whose person reviews names them.
 */
export async function demoReviewer(c: Client, who = 'lead', ws = 'PA') {
  const board = want(await c.call('GET', `/v1/workspaces/${ws}/board`), 200, 'board.get')
  for (const card of board.columns.find((x: { state: string }) => x.state === 'in-review')?.cards ?? []) {
    const tk = want(await c.call('GET', `/v1/tickets/${card.key}`), 200, 'ticket.get').ticket
    await assign(c, card.key, [...(tk.assignees ?? []), who])
  }
}

/** A ticket with a goal, so it may move to ready; its key. */
export async function goalTicket(c: Client, title: string, ws = 'PA'): Promise<string> {
  return newTicket(c, title, { goal: `${title}: done as the ticket says.` }, ws)
}

/** Assigns a ticket. */
export async function assign(c: Client, t: string, assignees: string[]) {
  return want(await c.call('PATCH', `/v1/tickets/${t}`, { expected_version: await version(c, t), assignees, idempotency_key: key('assign') }), 200, 'ticket.update assignees')
}

/** Adds a wait to a ticket (wait.add); the wait. */
export async function addWait(c: Client, t: string, body: Record<string, unknown>): Promise<any> {
  return want(await c.call('POST', `/v1/tickets/${t}/waits`, { idempotency_key: key('wait'), ...body }), 201, `wait.add ${t}`).wait
}

/** Adds an item to a ticket (item.add); the item. */
export async function addItem(c: Client, t: string, body: Record<string, unknown>): Promise<any> {
  return want(await c.call('POST', `/v1/tickets/${t}/items`, { idempotency_key: key('item'), ...body }), 201, `item.add ${t}`).item
}

/** Adds a link to a ticket (link.add); the reply. */
export async function addLink(c: Client, t: string, body: Record<string, unknown>): Promise<any> {
  return want(await c.call('POST', `/v1/tickets/${t}/links`, { idempotency_key: key('link'), ...body }), 201, `link.add ${t}`)
}

/** needs.get as c reads it. */
export async function needs(c: Client, q: Record<string, string | number> = {}): Promise<any> {
  return want(await c.call('GET', '/v1/needs', undefined, q), 200, 'needs.get')
}

/** The one count, as needs.get?fields=counts gives it. */
export async function counts(c: Client): Promise<any> {
  return (await needs(c, { fields: 'counts' })).counts
}

/** A ticket's waits, open. */
export async function waits(c: Client, t: string): Promise<any[]> {
  return want(await c.call('GET', `/v1/tickets/${t}/waits`, undefined, { state: 'open' }), 200, 'wait.list').waits ?? []
}

/** What the world holds, for the tests and screens to name. */
export interface NeedsWorld {
  impl: AgentSession
  rev: AgentSession
  pat: WebClient
  /** Tickets waiting for lead's approval, in PA, the first moved there by rev-1. */
  approvals: string[]
  /** A ticket in PB waiting for approval, moved by impl-3. */
  pbApproval: string
  /** A decision raised to lead, with two looks, blocking a ticket. */
  looks: { key: string; blocks: string }
  /** A decision lead asked of pat: You asked. */
  asked: string
  /** A question to lead, and one naming no one on a ticket lead is assigned. */
  questions: { toLead: string; noOne: string; ticket: string; noOneTicket: string }
  /** impl-1's wait on lead, an unassigned ticket another waits on, and lead's items. */
  unblock: { actorWaitTicket: string; waiting: string; unassigned: string; items: string }
}

/**
 * A world with something in every section of lead's Dashboard, after
 * needs.html: Decide (one with looks, and one lead asked of pat), Approve
 * (approvals in PA and PB, a connection request), Answer (a question to
 * lead, one naming no one on a ticket lead is assigned), Unblock (an actor
 * wait, a ticket wait on an unassigned ticket, items), and Check (an
 * agent's answer for lead). The demo's PA-6 waits for approval too.
 */
export async function needsWorld(baton: Baton, lead: Lead): Promise<NeedsWorld> {
  const web = lead.web
  // Review: PA's move out of in-review takes a review by someone else, as an
  // admin ticks it (the Basic workflow ships with it off). A review never
  // falls to a person by default (R346), so the demo's ticket in review
  // names lead as its reviewer, and waits on lead.
  await reviewByOther(web)
  await demoReviewer(web)
  // lead holds owner and reviewer; PB is a second workspace lead administers.
  const m = want(await web.call('GET', '/v1/workspaces/PA/members/lead'), 200, 'member.get').member
  want(await web.call('PATCH', '/v1/workspaces/PA/members/lead', { expected_version: m.version, roles: ['owner', 'reviewer'] }), 200, 'member.update')
  const pbs = want(await web.call('GET', '/v1/workspaces?limit=200'), 200, 'workspace.list').workspaces ?? []
  if (!pbs.some((w: { key: string }) => w.key === 'PB')) want(await web.call('POST', '/v1/workspaces', { key: 'PB', name: 'Project B', admin: 'lead' }), 201, 'workspace.create')
  const impl = await agentOn(web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'decide'])
  const rev = await agentOn(web, 'PA', 'rev-1', 'box-c', 'reviewer', ['read', 'write', 'decide'])
  const impl3 = await agentOn(web, 'PB', 'impl-3', 'box-d', 'implementer', ['read', 'write'])
  const coord = await agentOn(web, 'PB', 'coordinator', 'box-e', 'coordinator', ['read', 'write', 'decide'])
  const pat = await humanOn(web, 'PA', 'pat', 'member', ['owner'])

  // Approve: tickets waiting for approval, moved there by rev-1 and impl-3.
  const approvals: string[] = []
  for (const title of ['Show the gift card balance on the account page', 'Gift card codes in the order email', 'Refund a gift card to the card that paid for it']) {
    const t = await goalTicket(web, title)
    await toApproval(web, t, rev.session)
    approvals.push(t)
  }
  // The work on the second, as its review step shows it: a pull request and
  // a build, evidence, a hand-off, an open minor finding, and rev-1's word.
  const email = approvals[1]
  await addLink(web, email, { kind: 'external', url: 'https://git.example.org/shop/pulls/52', url_kind: 'pull_request' })
  await addLink(web, email, { kind: 'external', url: 'https://ci.example.org/runs/9120', url_kind: 'build' })
  await append(impl.session, email, { type: 'evidence', body: 'Snapshot tests for the order email: 14 passed.', confidence: 'verified', evidence: [{ url: 'https://ci.example.org/runs/9120' }], fields: { evidence_key: 'email-snapshots' } })
  await append(impl.session, email, { type: 'handoff', fields: { stopped_at: 'the HTML email masked and tested.', next: ['rev-1 reviews; the plain-text template after'] } })
  await append(rev.session, email, { type: 'finding', body: 'The plain-text email still shows the whole code.', fields: { severity: 'minor' } })
  await append(rev.session, email, { type: 'note', body: '**Approve, with one minor finding open.** The HTML email masks the code; the plain-text one does not yet.' })
  // The third waits on a decision too: another wait holds its move.
  await raise(impl.session, { question: 'Can a refund go back to a card that has since expired?', addressee: 'pat', blocks: [approvals[2]] })
  const pbApproval = await goalTicket(web, 'Track parcels in the order history', 'PB')
  await toApproval(web, pbApproval, impl3.session)
  // A connection request lead may approve.
  await askToEnrol(baton, { agent: 'impl-4', newAgent: true, host: 'box-c', from: NEW_ADDRESS, workspaces: [{ workspace: 'PA', role: 'implementer' }] })

  // Decide: a decision with two looks, blocking a ticket; one coordinator asks in PB.
  const checkout = await goalTicket(web, 'Gift card field at checkout')
  const withLooks = await raise(impl.session, {
    question: 'Where should the gift card field go at checkout?',
    addressee: 'lead',
    blocks: [checkout],
    options: [
      { key: 'A', label: 'Under the payment methods', explanation: 'One more row in the payment step.', trade_off: 'Familiar; pushes Pay down', look: { n: 1, fragment: '#payment' } },
      { key: 'B', label: 'In the order summary', explanation: 'Beside the totals it changes.', trade_off: 'Seen with the total; new place', look: { n: 1, fragment: '#summary' } },
    ],
    looks: [
      { url: 'https://design.example.org/checkout/gift-card', label: 'Checkout: the gift card field', kind: 'design' },
      { url: 'https://code.example.org/pulls/412', label: 'Pull request 412: the field, behind a flag', kind: 'pull_request' },
    ],
  })
  const parcel = await goalTicket(coord.session, 'Send gift cards by post', 'PB')
  await raise(coord.session, { question: 'Send gift cards by post as well as by email?', addressee: 'lead', blocks: [parcel], kind: 'scope' }, 'PB')
  // You asked: a decision lead raised to pat; not counted.
  const askedOfPat = await raise(web, { question: 'Can the support tool show the whole code to verified staff?', addressee: 'pat', kind: 'scope' })

  // Answer: a question to lead, and one naming no one on a ticket lead is assigned.
  const q1Ticket = approvals[1]
  const toLead = await append(impl.session, q1Ticket, { type: 'question', body: 'Should the plain-text email keep the last four characters, as the HTML one does?', fields: { addressee: 'lead' } })
  const capTicket = await goalTicket(web, 'Cap a discount at half the order')
  await assign(web, capTicket, ['lead'])
  const noOne = await append(rev.session, capTicket, { type: 'question', body: 'Is the 50% cap per order, or per discount code?' })

  // Unblock: impl-1 waits on lead; a ticket waits on one nobody is assigned; lead's items.
  await addWait(impl.session, capTicket, { kind: 'actor', target: 'lead', reason: 'confirm the rounding rule for the cap' })
  const unassigned = await goalTicket(web, 'Print the gift card number on the receipt')
  const waiting = await goalTicket(web, 'Show the gift card on the receipt')
  await addWait(web, waiting, { kind: 'ticket', target: unassigned, reason: 'the receipt needs the number first' })
  const itemsTicket = await goalTicket(web, 'Put a printed card in each gift card parcel', 'PB')
  await addItem(web, itemsTicket, { text: 'Write the words on the printed card', owner: 'lead', done_when: `the words are a note on ${itemsTicket}` })
  await addItem(web, itemsTicket, { text: 'Choose the card stock with the printer', owner: 'lead', done_when: 'a sample is approved by photo' })
  await addItem(web, itemsTicket, { text: 'Agree who packs the card', owner: 'lead' })

  // Check: an agent lead answers for answers a decision for them.
  const forImpl = await raise(rev.session, { question: 'Keep the old coupon table for 30 days?', addressee: 'impl-1', kind: 'technical' })
  want(await answer(impl.session, forImpl.key, { kind: 'option', option: 'A' }), 201, 'decision.answer by impl-1')

  return {
    impl,
    rev,
    pat,
    approvals,
    pbApproval,
    looks: { key: withLooks.key, blocks: checkout },
    asked: askedOfPat.key,
    questions: { toLead, noOne, ticket: q1Ticket, noOneTicket: capTicket },
    unblock: { actorWaitTicket: capTicket, waiting, unassigned, items: itemsTicket },
  }
}
