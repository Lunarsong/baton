// Playwright test 161 (hotfix batch 20, BAT-98; BAT-138; BAT-163): a held
// card's flags fit inside the card, their words whole, at every board
// width: its held chip, and no Not moved badge, which the board's head says
// in one line (BAT-163); and the busiest row, a chip naming a long-handled
// holder that is not an assignee beside idle holder, For you and Paused,
// wrapping onto lines of their own without leaving the card. The flags are
// served (board.get edited in flight), since a test cannot wait for the
// server to flag a claimed ticket unmoved or idle.
// HF20_SHOTS names a folder for the pictures, with the design page's card
// beside each.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { rewrite } from './support/rewrite'
import { agentOn } from './support/api'
import { heldTicket } from './support/claims'
import { repoDir } from './support/env'
import { boardReady, expect, test } from './support/fixtures'
import { setLook } from './support/ticket'

const shots = process.env.HF20_SHOTS
const phase = process.env.HF20_PHASE ?? 'after'

/** Each of the card's flags that reaches past the card's content box, or cuts its own words. */
function misfits(page: Page, key: string): Promise<string[]> {
  return page.locator(`[data-testid="card"][data-key="${key}"]`).evaluate((card) => {
    const r = card.getBoundingClientRect()
    const cs = getComputedStyle(card)
    const left = r.left + parseFloat(cs.borderLeftWidth) + parseFloat(cs.paddingLeft)
    const right = r.right - parseFloat(cs.borderRightWidth) - parseFloat(cs.paddingRight)
    const flags = card.querySelector('[data-testid="card-held"]')?.parentElement
    const out: string[] = []
    if (!flags) return ['no held chip']
    for (const el of Array.from(flags.children)) {
      if (el.classList.contains('sr-only')) continue
      const b = el.getBoundingClientRect()
      const name = `${el.getAttribute('data-testid') ?? el.className} "${(el.textContent ?? '').trim()}"`
      if (b.left < left - 0.5 || b.right > right + 0.5) out.push(`${name} spans ${Math.round(b.left)} to ${Math.round(b.right)}, the card's content ${Math.round(left)} to ${Math.round(right)}`)
      // A flag that clips cuts its words when they are wider than it; one that does not, when its words reach past the card.
      const words = document.createRange()
      words.selectNodeContents(el)
      const w = words.getBoundingClientRect()
      if (getComputedStyle(el).overflowX !== 'visible' && el.scrollWidth > el.clientWidth + 1) out.push(`${name} cuts its words: ${el.scrollWidth} in ${el.clientWidth}`)
      if (w.left < left - 0.5 || w.right > right + 0.5) out.push(`${name}'s words span ${Math.round(w.left)} to ${Math.round(w.right)}, the card's content ${Math.round(left)} to ${Math.round(right)}`)
    }
    return out
  })
}

async function shot(page: Page, key: string, name: string) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  await page.locator(`[data-testid="card"][data-key="${key}"]`).screenshot({ path: join(shots, `${name}-${phase}.png`), animations: 'disabled' })
  if (phase !== 'after') return
  const d = await page.context().browser()!.newPage({ viewport: page.viewportSize()!, colorScheme: 'light' })
  await d.goto(`file://${repoDir}docs/design/blend/board-3.html`)
  await d.evaluate(() => document.fonts.ready)
  // A held card, as the one pictured, without the Not moved badge cards no longer carry (BAT-163).
  await d.locator('article.card').filter({ has: d.locator('.holder') }).filter({ hasNot: d.locator('.badge.behind') }).first().screenshot({ path: join(shots, `${name}-design.png`), animations: 'disabled' })
  await d.close()
}

/** Two held cards, both served Not moved: impl-2's own, and the busiest, release-coordinator's on a ticket lead was assigned first, served idle, For you and Paused. */
async function heldCards(page: Page, lead: Parameters<typeof agentOn>[0]): Promise<{ held: string; busy: string }> {
  const impl = await agentOn(lead, 'PA', 'impl-2', 'box-c', 'implementer')
  const rel = await agentOn(lead, 'PA', 'release-coordinator', 'build-mac', 'implementer')
  const held = await heldTicket(lead, impl, 'Gift card field at checkout')
  const busy = await heldTicket(lead, rel, 'Merge the refund batch and run its checks', ['lead'])
  await page.route('**/v1/workspaces/PA/board', (route) =>
    rewrite(route, (json) => {
      for (const col of json.columns ?? [])
        for (const c of col.cards ?? []) {
          if (c.key === held || c.key === busy) c.behind = 'claimed_unmoved'
          if (c.key === busy) Object.assign(c, { claim_flags: ['idle'], idle_since: Date.now() - 130 * 60_000, owed_by_me: 'approve', paused: true })
        }
    }),
  )
  return { held, busy }
}

async function fits(page: Page, held: string, busy: string, at: string) {
  const one = page.locator(`[data-testid="card"][data-key="${held}"]`)
  const many = page.locator(`[data-testid="card"][data-key="${busy}"]`)
  // Served Not moved, the cards carry no badge for it (BAT-163).
  await expect(one.getByTestId('card-not-moved')).toHaveCount(0)
  await expect(many.getByTestId('card-not-moved')).toHaveCount(0)
  await expect(one.getByTestId('card-held')).toHaveText(/^held · \d+ min$/)
  await expect(many.getByTestId('card-held')).toHaveText(/^held by release-coordinator · \d+ min$/)
  await expect(many.getByTestId('card-idle')).toBeVisible()
  await expect(many.getByTestId('for-you')).toBeVisible()
  await expect(many.getByTestId('card-paused')).toHaveText('Paused · finishing')
  expect(await misfits(page, held), `${held} at ${at}`).toEqual([])
  expect(await misfits(page, busy), `${busy} at ${at}`).toEqual([])
}

test('@desktop @webkit a held card\'s chip, and the busiest flag row, fit inside the card at 1024, 1280 and 1440', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await setLook(lead, { palette: 'slate', theme: 'light' })
  const { held, busy } = await heldCards(page, lead.web)
  for (const width of [1280, 1024, 1440]) {
    await page.setViewportSize({ width, height: 900 })
    await page.goto('/w/PA/board')
    await boardReady(page)
    await fits(page, held, busy, `${width}`)
    if (width === 1280) await shot(page, held, 'badge-1280')
  }
})

test('@phone a held card\'s chip, and the busiest flag row, fit inside the card at 390', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await setLook(lead, { palette: 'slate', theme: 'light' })
  const { held, busy } = await heldCards(page, lead.web)
  await page.goto('/w/PA/board')
  await boardReady(page)
  await page.getByRole('tab', { name: /in-progress/i }).first().click()
  await fits(page, held, busy, '390')
})

test('@desktop @webkit a handed-off card\'s badge fits inside the card at the narrowest board width, its full words in its hover text and name (R388)', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await setLook(lead, { palette: 'slate', theme: 'light' })
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-c', 'implementer')
  const key = await heldTicket(lead.web, impl, 'Gift card field at checkout')
  await page.route('**/v1/workspaces/PA/board', (route) =>
    rewrite(route, (json) => {
      for (const col of json.columns ?? []) for (const c of col.cards ?? []) if (c.key === key) Object.assign(c, { holder: undefined, claim_flags: ['unheld', 'handed_off'] })
    }),
  )
  await page.setViewportSize({ width: 1024, height: 900 })
  await page.goto('/w/PA/board')
  await boardReady(page)
  const badge = page.locator(`[data-testid="card"][data-key="${key}"]`).getByTestId('card-handed-off')
  await expect(badge).toBeVisible()
  const out = await badge.evaluate((el) => {
    const card = el.closest('[data-testid="card"]')!
    const r = card.getBoundingClientRect()
    const cs = getComputedStyle(card)
    const left = r.left + parseFloat(cs.borderLeftWidth) + parseFloat(cs.paddingLeft)
    const right = r.right - parseFloat(cs.borderRightWidth) - parseFloat(cs.paddingRight)
    const words = document.createRange()
    words.selectNodeContents(el)
    const b = el.getBoundingClientRect()
    const w = words.getBoundingClientRect()
    const misfit: string[] = []
    if (b.left < left - 0.5 || b.right > right + 0.5) misfit.push(`the badge spans ${Math.round(b.left)} to ${Math.round(b.right)}, the card's content ${Math.round(left)} to ${Math.round(right)}`)
    if (el.scrollWidth > el.clientWidth + 1) misfit.push(`the badge cuts its words: ${el.scrollWidth} in ${el.clientWidth}`)
    if (w.left < left - 0.5 || w.right > right + 0.5) misfit.push(`its words span ${Math.round(w.left)} to ${Math.round(w.right)}`)
    return misfit
  })
  expect.soft(out, `${key} at 1024`).toEqual([])
  await expect(badge).toHaveText('handed off · waiting')
  await expect(badge).toHaveAttribute('title', /^Handed off · waiting to be picked up/)
  await expect(badge).toHaveAccessibleName('handed off · waiting to be picked up')
})
