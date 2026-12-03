// Helpers for the slice 2b decision tests (e2e/32 to 39): decisions raised
// and answered through the real operations, the undo window's test hook
// (ruling R47), and the hostile words a phone may send.
import type { Locator, Page } from '@playwright/test'
import { want, type BearerClient, type WebClient } from './api'
import { key } from './ticket'

type Client = WebClient | BearerClient

export const QUESTION = 'With a discount code and a gift card, which applies first?'

export const OPTIONS = [
  { key: 'A', label: 'Discount first', explanation: 'Apply the code, then the gift card.', trade_off: 'Matches the terms page' },
  { key: 'B', label: 'Gift card first', explanation: 'Apply the gift card, then the code.', trade_off: 'Simpler; contradicts the terms' },
]

/**
 * Words a phone sends: a combining mark, a zero-width space, an emoji with
 * a skin tone, a line break, a tab, and spaces at either end. None may be
 * changed on the way (I13). A text box keeps a line break as LF, so tests
 * compare what the server holds with the box's own value.
 */
export const HOSTILE = '  A, but list the discount above the gift card: Café ​👍🏽\n\tCheck the émail receipt too.  '
export const COMMENT = 'Agreed with the terms page;\nkeep the receipt order. 👍'

/**
 * A system path the redaction lint refuses (appendix D1), built here so no
 * committed file holds one, after an emoji, so its offsets in code points
 * differ from UTF-16's.
 */
export const LINT_TEXT = `👍🏽 The trace is at ${'/' + ['srv', 'traces', 'run3.log'].join('/')} if it helps.`
export const LINT_PATH = '/' + ['srv', 'traces', 'run3.log'].join('/')

export interface RaiseInput {
  question?: string
  kind?: string
  addressee?: string
  options?: { key: string; label: string; explanation?: string; trade_off?: string; look?: { n: number; fragment?: string }; images?: { image: string; caption?: string; alt?: string }[] }[]
  recommendation?: { option: string; reason?: string }
  blocks?: string[]
  urgency?: 'low' | 'normal' | 'high' | 'urgent'
  default?: { option: string; deadline: number; on_deadline: 'apply_default' | 'escalate' | 'keep_waiting' }
  context?: string
  requires_ratification?: boolean
  supersedes?: string
  unrelated_to?: string[]
  /** Slice 2c: the tickets it concerns, with no wait (R105). */
  about?: string[]
  /** Slice 2c: what to look at first (R127; ruling 33). */
  looks?: { url: string; label: string; kind: 'design' | 'page' | 'pull_request'; image?: string }[]
}

/** Raises a decision; its key and version, and the whole reply. */
export async function raise(c: Client, input: RaiseInput = {}, ws = 'PA'): Promise<{ key: string; version: number; reply: any }> {
  const fields: Record<string, unknown> = {}
  for (const k of ['blocks', 'urgency', 'default', 'context', 'requires_ratification', 'supersedes', 'unrelated_to', 'about', 'looks'] as const) {
    if (input[k] !== undefined) fields[k] = input[k]
  }
  const body = {
    question: input.question ?? QUESTION,
    options: input.options ?? OPTIONS,
    recommendation: input.recommendation ?? { option: 'A', reason: 'Matches the terms; smallest change.' },
    addressee: input.addressee ?? 'role:owner',
    kind: input.kind ?? 'scope',
    idempotency_key: key('raise'),
    fields,
  }
  const r = want(await c.call('POST', `/v1/workspaces/${ws}/decisions`, body), 201, 'decision.raise')
  return { key: r.decision.key, version: r.decision.version, reply: r }
}

/**
 * Decide's queue: its rows and, on a phone, the open card the tab's first
 * decision is drawn as (R121b). Each carries its decision's key in data-key.
 */
export function queueItems(page: Page): Locator {
  return page.locator('[data-testid="decide-row"], [data-testid="queue-card"]')
}

/** A decision whole. */
export async function decision(c: Client, k: string): Promise<any> {
  return want(await c.call('GET', `/v1/decisions/${k}`), 200, 'decision.get').decision
}

/** Answers a decision at its current version; the reply (a status and a body). */
export async function answer(c: Client, k: string, body: Record<string, unknown>) {
  const d = await decision(c, k)
  return c.call('POST', `/v1/decisions/${k}/answers`, { idempotency_key: key('answer'), expected_version: d.version, ...body })
}

/** Sets Send's undo window for the page, before it loads (ruling R47): only 33-decision-card runs the real 10 s. */
export async function undoWindow(page: Page, ms: number): Promise<void> {
  await page.addInitScript((m) => {
    ;(window as unknown as { __BATON_UNDO_MS__: number }).__BATON_UNDO_MS__ = m
  }, ms)
}

/** A ticket's version now. */
export async function ticketVersion(c: Client, t: string): Promise<number> {
  return want(await c.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get').ticket.version
}

/** A ticket's state now. */
export async function ticketState(c: Client, t: string): Promise<string> {
  return want(await c.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get').ticket.state
}

/** Moves a ticket at its current version; the reply. */
export async function move(c: Client, t: string, to: string, extra: Record<string, unknown> = {}) {
  return c.call('POST', `/v1/tickets/${t}/transition`, { expected_version: await ticketVersion(c, t), to, ...extra })
}

/** An agent claims a ticket and moves it in the same command (claim.take with move_to), as it starts work; the reply. */
export async function claimMove(c: Client, t: string, to: string) {
  return c.call('POST', `/v1/tickets/${t}/claim`, { expected_version: await ticketVersion(c, t), move_to: to })
}

/**
 * An agent takes a ticket's claim and gives it up with a hand-off, as a
 * release from an active state needs one (BAT-D50 B). Having held it since
 * the ticket entered its state, its entries and summary edits there are
 * work, which can flag the ticket Not moved (R381, R386).
 */
export async function claimAndRelease(c: Client, t: string) {
  want(await c.call('POST', `/v1/tickets/${t}/claim`, { idempotency_key: key('take') }), 200, `claim.take on ${t}`)
  want(await c.call('POST', `/v1/tickets/${t}/handoff`, { idempotency_key: key('release'), stopped_at: 'Stopped here for now.', release: true }), 201, `handoff.write with release on ${t}`)
}

/** The Basic workflow's way from backlog to awaiting-approval, with what each state needs on entry. */
export const TO_APPROVAL: [string, Record<string, unknown>][] = [
  ['ready', {}],
  ['in-progress', {}],
  ['in-review', { fields: { head_revision: 'a1b2c3d4', verification: [{ check: 'unit tests', result: 'pass', evidence: 'go test ./... ok' }] } }],
  ['awaiting-approval', {}],
]

/** The workspace's head sequence now, to long-poll from. */
export async function headSeq(c: Client, ws = 'PA'): Promise<number> {
  return want(await c.call('GET', `/v1/workspaces/${ws}/events`, undefined, { after: 0, limit: 1 }), 200, 'event.read').head_seq
}

/** The decision entries on a ticket, each whole. */
export async function decisionEntries(c: Client, t: string): Promise<any[]> {
  const list = want(await c.call('GET', `/v1/tickets/${t}/entries`, undefined, { type: 'decision', state: 'all', limit: 200 }), 200, 'entry.list')
  const out = []
  for (const r of list.entries ?? []) out.push(want(await c.call('GET', `/v1/tickets/${t}/entries/${r.id}`), 200, 'entry.get').entry)
  return out
}

/** UTF-8 bytes, to compare words byte for byte. */
export const utf8 = (s: string) => [...new TextEncoder().encode(s)]

/**
 * A card's comment box. On a phone it waits behind "Add a comment" (round
 * 1, R1-24), as a batch card's does: the link is pressed first when shown.
 */
export async function commentBox(card: Locator): Promise<Locator> {
  const add = card.getByTestId('add-comment')
  if (await add.isVisible()) await add.click()
  return card.getByTestId('comment')
}
