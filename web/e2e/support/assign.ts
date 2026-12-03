// Automatic assignment's world (BAT-225, BAT-226): Project A with its lead,
// a person (sam), a coordinator agent (plan-1), two implementers and a
// reviewer, and done tickets the implementers worked on, so the board has
// history to pick from. impl-2 worked on three gift card balance tickets,
// impl-1 on a checkout total, and both on one ticket that touches both
// areas. Each worker claims the ticket, writes a hand-off and gives the
// claim back; lead then takes the ticket through review to done, as a
// person, whose claims are never a worker's.
import { agentOn, humanOn, want, type AgentSession, type WebClient } from './api'
import { claimAndRelease, TO_APPROVAL } from './decision'
import { moveTo, reviewFirst } from './needs'
import { append } from './ticket'

/** The world: its members, and its done tickets by who worked on them. */
export interface AssignWorld {
  sam: WebClient
  plan: AgentSession
  impl1: AgentSession
  impl2: AgentSession
  rev: AgentSession
  /** Three gift card balance tickets impl-2 worked on, in filing order. */
  byImpl2: string[]
  /** A checkout total ticket impl-1 worked on. */
  byImpl1: string
  /** A gift card total at checkout: impl-1 claimed it and impl-2 handed off on it. */
  crossArea: string
}

/** A new ticket in PA with a goal and the paths it touches, in backlog; its key. */
export async function ticketWithPaths(lead: WebClient, title: string, goal: string, paths: string[]): Promise<string> {
  const body = { title, type: 'bug', summary: { goal }, signals: { paths } }
  return want(await lead.call('POST', '/v1/workspaces/PA/tickets', body), 201, 'ticket.create').ticket.key
}

/** workers claim t in turn, each writing a hand-off before giving the claim back. */
export async function workOn(t: string, workers: AgentSession[]): Promise<void> {
  for (const w of workers) {
    await claimAndRelease(w.session, t)
    await append(w.session, t, { type: 'handoff', fields: { stopped_at: `${w.handle} stopped after the fix and its test`, next: ['Review the fix'] } })
  }
}

/** lead takes t from ready through review and approval to done. */
export async function toDone(lead: WebClient, t: string): Promise<void> {
  for (const [to, extra] of TO_APPROVAL.slice(1)) {
    if (to === 'awaiting-approval') await reviewFirst(lead, t, to)
    await moveTo(lead, t, to, extra)
  }
  await moveTo(lead, t, 'approved')
  await moveTo(lead, t, 'done', { fields: { merged_revision: 'a1b2c3d4' } })
}

/** A done ticket the workers worked on; its key. */
async function doneBy(lead: WebClient, workers: AgentSession[], title: string, goal: string, paths: string[]): Promise<string> {
  const t = await ticketWithPaths(lead, title, goal, paths)
  await moveTo(lead, t, 'ready')
  await workOn(t, workers)
  await toDone(lead, t)
  return t
}

/** Builds the world in PA, whose lead is lead. */
export async function assignWorld(lead: WebClient): Promise<AssignWorld> {
  const sam = await humanOn(lead, 'PA', 'sam', 'member')
  const plan = await agentOn(lead, 'PA', 'plan-1', 'box-p', 'coordinator')
  const impl1 = await agentOn(lead, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'claim'])
  const impl2 = await agentOn(lead, 'PA', 'impl-2', 'box-b', 'implementer', ['read', 'write', 'claim'])
  const rev = await agentOn(lead, 'PA', 'rev-1', 'box-r', 'reviewer')
  const balance = ['giftcards/balance.go', 'giftcards/ledger.go']
  // In filing order: impl-2, impl-1, impl-2, both, impl-2.
  const first = await doneBy(lead, [impl2], 'Gift card balance is wrong after a partial refund', 'The gift card balance is right after a partial refund.', balance)
  const byImpl1 = await doneBy(lead, [impl1], 'Checkout total rounds the tax twice', 'The checkout total rounds the tax once.', ['checkout/totals.go'])
  const third = await doneBy(lead, [impl2], 'Gift card balance shows the old amount after a purchase', 'The gift card balance updates as soon as a purchase is paid.', balance)
  const crossArea = await doneBy(lead, [impl1, impl2], 'Checkout total ignores the gift card balance', 'The checkout total takes off the gift card balance.', [
    'checkout/totals.go',
    'giftcards/balance.go',
  ])
  const fifth = await doneBy(lead, [impl2], 'Gift card balance check times out on large ledgers', 'The gift card balance check answers quickly on any ledger.', balance)
  const byImpl2 = [first, third, fifth]
  return { sam, plan, impl1, impl2, rev, byImpl2, byImpl1, crossArea }
}
