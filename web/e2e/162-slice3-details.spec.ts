// Playwright test 162 (hotfix batch 20, BAT-104 and BAT-105): slice 3's
// screens as their design pages draw them. The closed View select says
// "View: <name>" and fits its words (board-3.html), at 1280 and 390; a
// phone's view line names the view and its filters and opens the filters;
// Progress puts each note's work pointer under the note (ticket-3.html);
// the bell's failed sign-ins row keeps its title to what happened
// (bell-3.html); a Not moved Check row names its ticket and its time in
// state while held (needs-3.html); a hand-off's FYI row says what the
// hand-off says. The bell's sign-in row and the Check row are served
// (edited in flight), since a test cannot wait a day or fail sign-ins.
// HF20_SHOTS names a folder for the pictures: the owner's view, and after
// the change the design page's part beside it. HF20_PHASE=before shoots the
// old screens; there the FYI row is served with the old server's empty words.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Locator, Page } from '@playwright/test'
import { agentOn, want, type WebClient } from './support/api'
import { heldTicket } from './support/claims'
import { repoDir } from './support/env'
import { rewrite } from './support/rewrite'
import { boardReady, expect, test } from './support/fixtures'
import { append, newTicket, openTicket, setLook } from './support/ticket'

const shots = process.env.HF20_SHOTS
const phase = process.env.HF20_PHASE ?? 'after'

/** The owner's view: target's box, else the clip, else the viewport. */
async function own(page: Page, name: string, target?: Locator, clip?: { x: number; y: number; width: number; height: number }) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  const path = join(shots, `${name}-${phase}.png`)
  if (target && (await target.count()) > 0) await target.first().screenshot({ path, animations: 'disabled' })
  else await page.screenshot({ path, clip, animations: 'disabled' })
}

/** The design page's part, at the same viewport, in its light theme, after the change only. */
async function design(page: Page, file: string, pick: (d: Page) => Locator, name: string) {
  if (!shots || phase !== 'after') return
  const d = await page.context().browser()!.newPage({ viewport: page.viewportSize()!, colorScheme: 'light' })
  await d.goto(`file://${repoDir}docs/design/blend/${file}`)
  await d.evaluate(() => document.fonts.ready)
  await pick(d).first().screenshot({ path: join(shots, `${name}-design.png`), animations: 'disabled' })
  await d.close()
}

/** lead's view "Stuck work": words and a changed-since time, two filters. */
async function stuckView(lead: WebClient) {
  await newTicket(lead, 'Stuck payment retries', { goal: 'A retried payment charges once.' })
  const since = new Date(Date.now() - 2 * 86_400_000).toISOString()
  want(await lead.call('POST', '/v1/workspaces/PA/views', { name: 'Stuck work', filter: { q: 'stuck', changed_since: since }, idempotency_key: `v-${Date.now()}` }), 200, 'view.save')
}

async function pickView(page: Page, name: string) {
  const select = page.getByTestId('board-view')
  const value = await select.locator('option').filter({ hasText: name }).first().getAttribute('value')
  await select.selectOption(value!)
}

/** How the closed View select fails to fit its face: the face outside the select's box, its words cut, the select's width outside 148 to 240, or the select's own words showing. */
function viewMisfits(page: Page): Promise<string[]> {
  return page.getByTestId('board-view').evaluate((sel) => {
    const face = document.querySelector<HTMLElement>('[data-testid="board-view-name"]')
    if (!face) return ['no face']
    const out: string[] = []
    const s = sel.getBoundingClientRect()
    const f = face.getBoundingClientRect()
    if (f.left < s.left - 0.5 || f.right > s.right + 0.5 || f.top < s.top - 0.5 || f.bottom > s.bottom + 0.5) {
      out.push(`the face spans ${Math.round(f.left)} to ${Math.round(f.right)}, ${Math.round(f.top)} to ${Math.round(f.bottom)}; the select ${Math.round(s.left)} to ${Math.round(s.right)}, ${Math.round(s.top)} to ${Math.round(s.bottom)}`)
    }
    if (face.scrollWidth > face.clientWidth + 1) out.push(`the face cuts its words: ${face.scrollWidth} in ${face.clientWidth}`)
    if (s.width < 147.5 || s.width > 240.5) out.push(`the select is ${s.width} wide`)
    const words = getComputedStyle(sel).color
    if (words !== 'rgba(0, 0, 0, 0)') out.push(`the select's own words show, ${words}`)
    return out
  })
}

test('@desktop the closed View select says "View: <name>" and fits its words at 1280', async ({ leadPage: page, lead }) => {
  await setLook(lead, { palette: 'slate', theme: 'light' })
  await page.setViewportSize({ width: 1280, height: 900 })
  await stuckView(lead.web)
  await page.goto('/w/PA/board')
  await boardReady(page)
  await pickView(page, 'Stuck work')
  await own(page, 'view-select-1280', page.getByTestId('board-tools'))
  await design(page, 'board-3.html', (d) => d.locator('.board-tools').filter({ has: d.locator('button.select.view') }), 'view-select-1280')
  await expect(page.getByTestId('board-view-name')).toHaveText('View: Stuck work')
  expect(await viewMisfits(page)).toEqual([])
})

test('@phone a phone\'s view line names the view and its filters and opens the filters, and the View select fits at 390', async ({ leadPage: page, lead }) => {
  await setLook(lead, { palette: 'slate', theme: 'light' })
  expect(page.viewportSize()?.width).toBe(390)
  await stuckView(lead.web)
  await page.goto('/w/PA/board')
  await boardReady(page)
  await pickView(page, 'Stuck work')
  await own(page, 'view-line-390', undefined, { x: 0, y: 0, width: 390, height: 360 })
  await design(page, 'board-3.html', (d) => d.locator('.agents-one.m-only').filter({ hasText: 'Stuck work' }), 'view-line-390')
  const line = page.getByTestId('board-view-line')
  await expect(line).toHaveText('Stuck work · 2 filters')
  await expect(page.getByTestId('board-view-name')).toHaveText('View: Stuck work')
  expect(await viewMisfits(page)).toEqual([])
  const panel = page.getByTestId('board-filter-panel')
  await expect(panel).toBeHidden()
  await line.click()
  await expect(panel).toBeVisible()
  await expect(page.getByTestId('board-filter')).toHaveAttribute('aria-expanded', 'true')
  await expect(panel.getByLabel('Changed since')).toBeVisible()
})

test('@desktop pictures: Break claim beside the holder, quiet as ticket-3.html draws it', async ({ leadPage: page, lead }) => {
  await setLook(lead, { palette: 'slate', theme: 'light' })
  await page.setViewportSize({ width: 1280, height: 900 })
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-b', 'implementer')
  const t = await heldTicket(lead.web, impl, 'Stop charging twice on a retried payment')
  await openTicket(page, t)
  await expect(page.getByTestId('hold-line').getByTestId('hold-break')).toBeVisible()
  await own(page, 'break-claim-1280', page.getByTestId('hold-line'))
  await design(page, 'ticket-3.html', (d) => d.locator('.btn.ghost.danger').locator('xpath=../..'), 'break-claim-1280')
})

test('@desktop Progress puts each note\'s work pointer under the note, and none at the foot when the newest says it', async ({ leadPage: page, lead }) => {
  await setLook(lead, { palette: 'slate', theme: 'light' })
  await page.setViewportSize({ width: 1280, height: 900 })
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-b', 'implementer')
  const t = await heldTicket(lead.web, impl, 'Retry the payment call once on a timeout')
  const renew = async (note: string, head: string) =>
    want(await impl.session.call('POST', '/v1/claims/renew', { tickets: [t], progress: { note, work: { branch: 'fix/retry-once', head } } }), 200, 'claim.renew')
  await renew('The timeout is reproduced in a test.', '4be1d02')
  await renew('One retry is in; the double charge is gone.', '9c41e7a')
  await openTicket(page, t)
  const notes = page.getByTestId('progress-note')
  await expect(notes).toHaveCount(2)
  await own(page, 'progress-1280', notes.first().locator('xpath=ancestor::section[1]'))
  await design(page, 'ticket-3.html', (d) => d.locator('section[aria-labelledby="prog-h"]'), 'progress-1280')
  await expect(notes.nth(0).getByTestId('progress-note-work')).toHaveText('branch fix/retry-once · at 9c41e7a')
  await expect(notes.nth(1).getByTestId('progress-note-work')).toHaveText('branch fix/retry-once · at 4be1d02')
  await expect(page.getByTestId('progress-work')).toHaveCount(0)
})

test('@desktop the bell\'s failed sign-ins row says what happened in its title, and from where and when under it', async ({ leadPage: page, lead }) => {
  await setLook(lead, { palette: 'slate', theme: 'light' })
  await page.setViewportSize({ width: 1280, height: 900 })
  await page.route('**/v1/notifications**', (route) =>
    rewrite(route, (json) => {
      const signin = { id: 'signin:s1', at: Date.now() - 60_000, kind: 'sign_in_failed', new: true, text: '5 failed sign-ins to your account, from an address new to you, 09:12 to 09:40' }
      return { ...json, notifications: [signin, ...(json.notifications ?? [])] }
    }),
  )
  await page.goto('/w/PA/board')
  await boardReady(page)
  await page.getByTestId('bell').click()
  const list = page.getByTestId('bell-list')
  const row = list.getByTestId('bell-row').filter({ hasText: 'failed sign-ins' })
  await expect(row).toHaveCount(1)
  await own(page, 'bell-1280', list)
  await design(page, 'bell-3.html', (d) => d.locator('.notif-pop'), 'bell-1280')
  await expect(row.locator(':scope > span').first()).toHaveText('5 failed sign-ins to your account')
  // Under the title, "New" and from where and when, and no age: the row
  // names its times, and bell-3.html draws none.
  await expect(row.locator(':scope > span').nth(1).locator(':scope > span')).toHaveText(['New', 'From an address new to you · 09:12 to 09:40'])
})

test('@desktop a Not moved Check row names its ticket, in the warning\'s tone, and its time in state while held', async ({ leadPage: page, lead }) => {
  await setLook(lead, { palette: 'slate', theme: 'light' })
  await page.setViewportSize({ width: 1280, height: 900 })
  const t = await newTicket(lead.web, 'Export the ledger as CSV', { goal: 'The ledger opens in a spreadsheet.' })
  await page.route('**/v1/needs**', async (route) => {
    if (new URL(route.request().url()).searchParams.get('fields') === 'counts') return route.fallback()
    await rewrite(route, (json) => {
      const row = { id: 'e1.9999', at: Date.now() - 3_600_000, source: 'behind', workspace: 'PA', ticket: t, actor: 'impl-1', code: 'claimed_unmoved', what: 'Not moved: claimed, unmoved', read: 'ticket.get', state: 'ready', span_s: 93_600 }
      const sections = json.sections ?? []
      let check = sections.find((s: { section: string }) => s.section === 'check')
      if (!check) sections.push((check = { section: 'check', count: 0, checks: [] }))
      check.checks = [row, ...(check.checks ?? [])]
      check.count += 1
      return { ...json, sections }
    })
  })
  await page.goto('/')
  const row = page.locator('[data-testid="needs-check-row"][data-source="behind"]')
  await expect(row).toHaveCount(1)
  await own(page, 'check-row-1280', row)
  await design(page, 'needs-3.html', (d) => d.locator('li.nrow').filter({ hasText: 'has not moved it' }), 'check-row-1280')
  await expect(row).toContainText(`impl-1 holds ${t} but has not moved it`)
  // PA's Basic workflow names the state "ready"; needs-3.html's workspace, "Ready".
  await expect(row).toContainText('claimed, unmoved: in ready for 26 h while held')
  await expect(row).toContainText('it hears this on its next call')
  await expect(row).toContainText(`you can move it on ${t}`)
})

test('@desktop a hand-off\'s FYI row says what the hand-off says', async ({ leadPage: page, lead }) => {
  await setLook(lead, { palette: 'slate', theme: 'light' })
  await page.setViewportSize({ width: 1280, height: 900 })
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-c', 'implementer')
  const t = await newTicket(lead.web, 'Mask card numbers in the receipt email', { goal: 'No receipt shows a whole card number.' })
  await append(impl.session, t, { type: 'handoff', fields: { stopped_at: 'F3 fixed at 9c41e7a; CI green.', next: ['Reviewer re-checks F3', 'Merge'] } })
  if (phase === 'before') {
    // The row as the server answered it before BAT-105: no words.
    await page.route('**/v1/needs**', (route) =>
      rewrite(route, (json) => {
        for (const s of json.sections ?? []) for (const r of s.checks ?? []) if (r.source === 'reply') r.what = ''
      }),
    )
  }
  await page.goto('/')
  const row = page.locator('[data-testid="needs-fyi-row"][data-source="reply"]')
  await expect(row).toHaveCount(1)
  await own(page, 'fyi-row-1280', row)
  await design(page, 'ask-3.html', (d) => d.locator('li').filter({ hasText: 'a reply at 15:10' }), 'fyi-row-1280')
  await expect(row.getByTestId('needs-reply-words')).toContainText('impl-2’s hand-off:F3 fixed at 9c41e7a; CI green.')
})
