// Slice 3's claims in the browser: a ticket an agent holds, as it starts
// work; and the board, ticket and the Dashboard reads served with the claim
// badges a test cannot wait out (R266: stale_active_s is at least an hour).
import type { Page } from '@playwright/test'
import { agentOn, want, type AgentSession, type WebClient } from './api'
import { claimMove, move, ticketVersion } from './decision'
import { assign } from './needs'
import { rewrite } from './rewrite'
import { newTicket } from './ticket'
import { withReviewByOther } from './workflow'

/**
 * A new ticket in PA, moved to ready by lead, then claimed and moved to
 * in-progress by the agent. With `assignees`, lead assigns it first, so its
 * holder is not its assignee: a claim never replaces one (R367).
 */
export async function heldTicket(lead: WebClient, agent: AgentSession, title: string, assignees?: string[]): Promise<string> {
  const t = await newTicket(lead, title, { goal: `${title}, as the customer expects.` })
  if (assignees) await assign(lead, t, assignees)
  want(await move(lead, t, 'ready'), 200, 'ticket.transition to ready')
  want(await claimMove(agent.session, t, 'in-progress'), 200, 'claim.take with move_to')
  return t
}

/** impl-1 on box-b, an implementer, holding one new ticket; and one ticket nobody holds. */
export async function oneHeld(lead: WebClient): Promise<{ impl: AgentSession; held: string; free: string }> {
  const impl = await agentOn(lead, 'PA', 'impl-1', 'box-b', 'implementer')
  const held = await heldTicket(lead, impl, 'Retry the payment call once on a timeout')
  const free = await newTicket(lead, 'Let support void a gift card')
  return { impl, held, free }
}

/** The cards board-3.html draws each claim badge on, in PA. */
export interface BadgeWorld {
  impl: AgentSession
  /** impl-1 holds both, so its two claims meet a limit of 2; idle reads as an idle holder. */
  idle: string
  held: string
  /** In in-progress with nobody holding them: stale, unheld (as served), stranded and parked. */
  stale: string
  unheld: string
  stranded: string
  parked: string
  /** In awaiting-approval: lead held it, then passed its review, confirming past review_by_other. */
  selfReviewed: string
}

/** A ticket lead moves to in-progress, which nobody holds: the server's flag for it is unheld. */
async function active(lead: WebClient, title: string): Promise<string> {
  const t = await newTicket(lead, title, { goal: `${title}, as the customer expects.` })
  want(await move(lead, t, 'ready'), 200, 'ticket.transition to ready')
  want(await move(lead, t, 'in-progress'), 200, 'ticket.transition to in-progress')
  return t
}

/** board-3.html's badges, each on a ticket of its own (the stale, stranded and parked ones are served). */
export async function badgeWorld(lead: WebClient): Promise<BadgeWorld> {
  // in-progress takes eight more, with no WIP limit, as board-3.html draws it;
  // the move into awaiting-approval needs a review, which selfReviewed confirms past.
  const cfg = want(await lead.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  const columns = { ...(cfg.config.columns ?? {}) }
  delete columns['in-progress']
  want(await lead.call('PUT', '/v1/workspaces/PA/config', { expected_version: cfg.config_version, config: withReviewByOther({ ...cfg.config, columns }) }), 200, 'config.change')
  const impl = await agentOn(lead, 'PA', 'impl-1', 'box-b', 'implementer')
  const idle = await heldTicket(lead, impl, 'Email a receipt when a gift card is refunded')
  const held = await heldTicket(lead, impl, 'Retry the payment call once on a timeout')
  const stale = await active(lead, 'Gift card terms on the checkout page')
  const unheld = await active(lead, 'Address autocomplete on the delivery step')
  const stranded = await active(lead, 'Refund the shipping fee with the order')
  const parked = await active(lead, 'Split a payment across two gift cards')
  // A person's own review: lead claims it, moves it to review, then passes
  // it, confirming past review_by_other; the server marks it self-reviewed.
  const selfReviewed = await newTicket(lead, 'Gift card PDF in the order email', { goal: 'The order email carries the gift card as a PDF.' })
  want(await move(lead, selfReviewed, 'ready'), 200, 'ticket.transition to ready')
  want(await lead.call('POST', `/v1/tickets/${selfReviewed}/claim`, { expected_version: await ticketVersion(lead, selfReviewed), move_to: 'in-progress' }), 200, 'claim.take with move_to')
  const fields = { head_revision: '3be42a0', verification: [{ check: 'unit tests', result: 'pass', evidence: '12 of 12 passed' }] }
  want(await move(lead, selfReviewed, 'in-review', { fields }), 200, 'ticket.transition to in-review')
  want(await move(lead, selfReviewed, 'awaiting-approval', { confirm_review: true }), 200, 'ticket.transition past review_by_other')
  return { impl, idle, held, stale, unheld, stranded, parked, selfReviewed }
}

const MIN = 60_000
const DAY = 86_400_000

/**
 * Serves PA's board.get, the badge tickets' snapshot.get and needs.get
 * through page.route: each is the e2e server's own answer, fetched and then
 * edited in flight. The idle card's holder has made no progress for 1 h
 * 20 min, on the board and its ticket's claim line; the stale card went stale 3 days ago, its last claim released by
 * impl-1 then, and it is lead's Check row ("has not changed in 1 day", the
 * workspace's default stale_active_s); the stranded and parked cards carry
 * those flags, the parked one parked on the held ticket; impl-1's limit is
 * its two claims. The event stream is left alone, so the pages reach Live.
 * Install it after every write, so no event refetches a read mid-test
 * (each refetch is served the same edits).
 */
export async function serveBadges(page: Page, w: BadgeWorld): Promise<void> {
  const now = Date.now()
  const flags: Record<string, Record<string, unknown>> = {
    [w.idle]: { claim_flags: ['idle'], idle_since: now - 80 * MIN },
    [w.stale]: { claim_flags: ['stale'], stale_since: now - 3 * DAY },
    [w.stranded]: { claim_flags: ['stranded'] },
    [w.parked]: { claim_flags: ['parked'], wait: { kind: 'ticket', target: w.held } },
  }
  await page.route('**/v1/workspaces/PA/board', (route) =>
    rewrite(route, (json) => {
      for (const col of json.columns ?? []) for (const c of col.cards ?? []) Object.assign(c, flags[c.key] ?? {})
      // The stale card last changed when it went stale, three days and a day's stale_active_s ago.
      for (const col of json.columns ?? []) for (const c of col.cards ?? []) if (c.key === w.stale && c.changed) c.changed.at = now - 4 * DAY
      for (const a of json.agents ?? []) if (a.actor === 'impl-1') a.limit = a.claims
    }),
  )
  await page.route(`**/v1/tickets/${w.idle}/snapshot`, (route) =>
    rewrite(route, (json) => {
      if (json.claim?.active) {
        Object.assign(json.claim.active, { flags: ['idle'], progress_at: now - 80 * MIN })
        json.claim.progress = [{ at: now - 80 * MIN, claim: json.claim.active.id, note: 'Receipt template drafted; waiting on the refund event.' }]
      }
    }),
  )
  await page.route(`**/v1/tickets/${w.stale}/snapshot`, (route) =>
    rewrite(route, (json) => {
      json.claim = { ...json.claim, last: { id: 'c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y', actor: 'impl-1', host_label: 'box-b', role: 'implementer', state: 'released', ended_at: now - 3 * DAY, ended_by: 'impl-1' } }
    }),
  )
  const row = { id: `stale-${w.stale}`, source: 'stale', at: now - 5 * MIN, actor: 'impl-1', ticket: w.stale, state: 'in-progress', span_s: 86_400, workspace: 'PA', what: `${w.stale} has not changed in 1 day, and nobody holds it` }
  await page.route(/\/v1\/needs(\?|$)/, (route) =>
    rewrite(route, (json) => {
      const only = new URL(route.request().url()).searchParams.get('section')
      if (json.counts) json.counts.check = (json.counts.check ?? 0) + 1
      if (json.sections && (!only || only === 'check')) {
        let check = json.sections.find((s: { section: string }) => s.section === 'check')
        if (!check) json.sections.push((check = { section: 'check', count: 0, more: 0, checks: [] }))
        check.count += 1
        check.checks = [row, ...(check.checks ?? [])]
      }
    }),
  )
}
