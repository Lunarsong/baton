// Helpers for the slice 2a ticket-page tests (e2e/25 to 30): tickets with a
// summary, entries of every type, and the look (theme and palette), all
// through the real operations.
import { execFile } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { join } from 'node:path'
import { promisify } from 'node:util'
import type { Locator, Page } from '@playwright/test'
import { want, type BearerClient, type WebClient } from './api'
import { expect, type Lead } from './fixtures'
import type { Baton } from './server'

type Client = WebClient | BearerClient

/** A fresh idempotency key, as agents must send on creates. */
export function key(what: string): string {
  return `e2e:${what}:${randomBytes(6).toString('hex')}`
}

export interface SummaryText {
  goal?: string
  status?: string
  next_step?: string
  notes?: string
  status_confidence?: 'verified' | 'inferred' | 'assumed'
  status_evidence?: { url?: string; entry?: string }[]
}

/** Creates a ticket in ws (PA by default) with a summary; its key. */
export async function newTicket(c: Client, title: string, summary?: SummaryText, ws = 'PA'): Promise<string> {
  const body: Record<string, unknown> = { title, type: 'task', priority: 'normal', idempotency_key: key('create') }
  if (summary) body.summary = summary
  const r = want(await c.call('POST', `/v1/workspaces/${ws}/tickets`, body), 201, 'ticket.create')
  return r.ticket.key
}

/** The summary's version now. */
export async function summaryVersion(c: Client, ticket: string): Promise<number> {
  return want(await c.call('GET', `/v1/tickets/${ticket}/summary`), 200, 'summary.get').summary.version
}

/** Edits the summary, naming only what changes. */
export async function editSummary(c: Client, ticket: string, fields: SummaryText): Promise<number> {
  const v = await summaryVersion(c, ticket)
  return want(await c.call('PATCH', `/v1/tickets/${ticket}/summary`, { expected_version: v, idempotency_key: key('summary'), ...fields }), 200, 'summary.update').summary.version
}

export interface EntryInput {
  type: string
  body?: string
  confidence?: 'verified' | 'inferred' | 'assumed'
  evidence?: { url?: string; entry?: string }[]
  fields?: Record<string, unknown>
}

/** Appends an entry; its id. */
export async function append(c: Client, ticket: string, e: EntryInput): Promise<string> {
  return want(await c.call('POST', `/v1/tickets/${ticket}/entries`, { idempotency_key: key(e.type), ...e }), 201, `entry.append ${e.type}`).entry.id
}

/** Appends many entries, a few at a time. */
export async function appendAll(c: Client, ticket: string, es: EntryInput[], at = 6): Promise<string[]> {
  const ids: string[] = new Array(es.length)
  let next = 0
  await Promise.all(
    Array.from({ length: at }, async () => {
      while (next < es.length) {
        const i = next++
        ids[i] = await append(c, ticket, es[i])
      }
    }),
  )
  return ids
}

export type Theme = 'dark' | 'light'
export type Palette = 'slate' | 'graphite'

/** A look: a theme in a palette. A theme alone is that theme in Slate, the default palette. */
export interface Look {
  theme: Theme
  palette: Palette
}

/** The four looks every page is drawn in: Slate and Graphite, each dark and light (look step plan, section 5). */
export const LOOKS: readonly Look[] = [
  { palette: 'slate', theme: 'dark' },
  { palette: 'slate', theme: 'light' },
  { palette: 'graphite', theme: 'dark' },
  { palette: 'graphite', theme: 'light' },
]

/** A look's name in a test's title or a file name: "slate-dark". */
export const lookName = (look: Look) => `${look.palette}-${look.theme}`

/**
 * Sets lead's look on the account (me.update), naming only the fields that
 * differ: me.update records a field it is given, at its value or not.
 *
 * With a page, it then opens path under the look, or reloads the page when
 * no path is given, and waits for both attributes on <html>. A test opens a
 * page this way, never by opening it and then reloading it at once: WebKit
 * can stall that reload for good when it lands as the page starts its first
 * reads. A reload is for a page that has shown what it waits for.
 */
export async function setLook(lead: Lead, look: Look | Theme, open?: { page: Page; path?: string }) {
  const target = typeof look === 'string' ? { theme: look, palette: 'slate' as const } : look
  const me = want(await lead.web.call('GET', '/v1/auth/session'), 200, 'auth.session').person
  const change: Record<string, string> = {}
  if (me.theme !== target.theme) change.theme = target.theme
  if (me.palette !== target.palette) change.palette = target.palette
  if (Object.keys(change).length > 0) want(await lead.web.call('PATCH', '/v1/me', { expected_version: me.version, ...change }), 200, 'me.update')
  if (!open) return
  if (open.path === undefined) await open.page.reload()
  else await open.page.goto(open.path)
  const html = open.page.locator('html')
  await expect(html).toHaveAttribute('data-theme', target.theme)
  await expect(html).toHaveAttribute('data-palette', target.palette)
}

/** Opens a ticket and waits for its top screen and its stream. */
export async function openTicket(page: Page, ticket: string) {
  await page.goto(`/t/${ticket}`)
  await expect(page.getByTestId('top-screen')).toBeVisible()
  await expect(page.getByTestId('summary')).toBeVisible()
  // The stream has loaded: its skeleton rows are gone (round 3, R3-04), and
  // its count shows ("6 entries", or "Showing 50 of 200 entries"), or, with
  // no entry at all, only its empty state (round 1, R1-16 shows no count
  // over nothing). The owner's report F3 dropped "Showing" when all show.
  await expect(page.getByTestId('stream-empty').or(page.getByTestId('stream-count').filter({ hasText: /\bentr(y|ies)\b/ }))).toBeVisible()
  await expect(page.getByTestId('stream-skeleton')).toHaveCount(0)
  // The header's live mark: History draws no second one (round 3, R3-54).
  await expect(page.getByTestId('ticket-live')).toHaveAttribute('data-state', 'live')
}

/** Whether the page scrolls sideways. */
export const scrollsSideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)

/** Text of exactly n characters in a script: Latin (1 byte each) or a three-byte script. */
export function text(n: number, script: 'latin' | 'cjk', seed = ''): string {
  const unit = [...(script === 'latin' ? `${seed}Lorem ipsum dolor sit amet, consectetur adipiscing elit. ` : `${seed}検証の結果を記録する。合計は規則に従う。`)]
  const out: string[] = []
  for (let i = 0; out.length < n; i++) out.push(unit[i % unit.length])
  return out.join('')
}

/** A string of at most n bytes of UTF-8, built from text(). */
export function bytesOf(n: number, script: 'latin' | 'cjk', seed = ''): string {
  const out: string[] = []
  let size = 0
  for (const c of text(n, script, seed)) {
    const b = new TextEncoder().encode(c).length
    if (size + b > n) break
    out.push(c)
    size += b
  }
  return out.join('')
}

/**
 * Test only: moves back, by minutes, the time a ticket's summary first
 * stopped reflecting a change, as if 30 minutes had passed: the server's
 * clock cannot be moved from a browser test, and "summary behind" (design
 * 7.1) waits 30 minutes. A direct write to the database, outside the
 * server's commands, into a column outside the ticket's version (E3); the
 * server's own test of the flag uses a fake clock (TestSummaryBehind).
 */
export async function ageSummarySignal(baton: Baton, ticket: string, minutes = 31): Promise<void> {
  const [ws, n] = [ticket.slice(0, ticket.lastIndexOf('-')), Number(ticket.slice(ticket.lastIndexOf('-') + 1))]
  if (!/^[A-Z][A-Z0-9]{1,9}$/.test(ws) || !Number.isInteger(n)) throw new Error(`not a ticket key: ${ticket}`)
  await writeDb(baton, `UPDATE ticket SET unsummarised_since = unsummarised_since - ${minutes * 60_000} WHERE unsummarised_since IS NOT NULL AND number = ${n} AND workspace_id = (SELECT id FROM workspace WHERE key = '${ws}')`)
}

/**
 * Test only: moves an entry's time back by days, as if they had passed: a
 * note older than 14 days collapses as aged (internal/entry/model.go), and
 * the server's clock cannot be moved from a browser test. A direct write to
 * the database, outside the server's commands; the stream's order is by
 * sequence, so the entry keeps its place.
 */
export async function ageEntry(baton: Baton, id: string, days = 15): Promise<void> {
  if (!/^e_[0-9A-Z]{26}$/.test(id)) throw new Error(`not an entry id: ${id}`)
  await writeDb(baton, `UPDATE entry SET created_at = created_at - ${days * 86_400_000} WHERE id = '${id}'`)
}

/** Runs SQL on the server's database, by its engine's own client; what it prints, trimmed. */
export async function writeDb(baton: Baton, sql: string): Promise<string> {
  const run = promisify(execFile)
  if (baton.engine === 'postgres') {
    const psql = process.env.PG_BIN ? join(process.env.PG_BIN, 'psql') : 'psql'
    return (await run(psql, ['-qtA', baton.databaseUrl!, '-c', sql])).stdout.trim()
  } else {
    return (await run('sqlite3', ['-cmd', '.timeout 5000', join(baton.dataDir, 'baton.db'), sql])).stdout.trim()
  }
}

/**
 * Moves a ticket from its page: the header's Move, then the target in the
 * picker (round 1, R1-19: the page's own list of moves is gone). Returns
 * the picker, to read its notes first, when wanted.
 */
export async function pickMove(page: Page, ticket: string, to: string, beforePick?: (picker: Locator) => Promise<void>) {
  await page.getByTestId('move-ticket').click()
  const picker = page.getByRole('dialog', { name: `Move ${ticket}` })
  await expect(picker).toBeVisible()
  if (beforePick) await beforePick(picker)
  await picker.locator(`[data-item="${to}"]`).click()
}
