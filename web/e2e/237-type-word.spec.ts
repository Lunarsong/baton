// Playwright spec 237-type-word (R465; design-work/readability/d17b, C4):
// a small grey word leads the line that says how far an item is. A board
// card keeps "PA-6 task" at its top; its project or effort reads as a line,
// "PA-13 Gift card refunds", then "Effort · 1 of 5 steps" with its steps
// bar, from board.get's arcs. A ticket's header leads its facts with its
// type, "Task ·" before its state's pill, and the type is no longer a fact
// after the priority. Graphite dark, then light, as the design draws it,
// with axe on each.
//
// W4_SHOTS names a folder for the batch's pictures; W4_PHASE (before or
// after, after by default) ends each picture's name.
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Locator, Page } from '@playwright/test'
import { want } from './support/api'
import { boardReady, card, expect, showColumn, test } from './support/fixtures'
import { readabilityWorld } from './support/readability'
import { setLook, type Theme } from './support/ticket'

// The world makes its own workspace PA, so no demo.
test.use({ demo: false })

const shots = process.env.W4_SHOTS
const phase = process.env.W4_PHASE ?? 'after'

/** The page, or one part of it, as `w4-<name>-<project>-<width>-<theme>-<phase>.png`. */
async function shot(page: Page, name: string, theme: Theme, part?: Locator) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  const path = join(shots, `w4-${name}-${test.info().project.name}-${page.viewportSize()!.width}-${theme}-${phase}.png`)
  if (part) await part.screenshot({ path, animations: 'disabled' })
  else await page.screenshot({ path, animations: 'disabled' })
}

async function axe(page: Page) {
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
}

test('a ticket’s header leads its facts with its type, “Task ·” before its state, and the type is no fact of its own @webkit', async ({ leadPage: page, lead, isMobile }) => {
  test.setTimeout(180_000)
  const w = await readabilityWorld(lead.web)
  for (const theme of ['dark', 'light'] as const) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: `/t/${w.t6}` })
    const meta = page.getByTestId('header-meta')
    const type = meta.getByTestId('ticket-type')
    await expect(type).toHaveText('Task ·')
    const first = meta.locator('[data-fgrp]').first()
    await expect(first).toHaveText(/^Task ·\s*in-progress/)
    // The word, then the state's pill, then the priority; no "task" after it.
    expect(await first.evaluate((g) => Array.from(g.children).map((c) => c.getAttribute('data-testid')))).toEqual(['ticket-type', 'ticket-state', 'ticket-priority'])
    await expect(first).not.toContainText(/normal\s*task/)
    // The word sits at the pill's left, on its line.
    const [tb, sb] = [(await type.boundingBox())!, (await meta.getByTestId('ticket-state').boundingBox())!]
    expect(tb.x + tb.width).toBeLessThan(sb.x)
    expect(Math.abs(tb.y + tb.height / 2 - (sb.y + sb.height / 2))).toBeLessThan(3)
    // At 1280 the facts stay on one line.
    if (!isMobile) expect((await meta.boundingBox())!.height).toBeLessThanOrEqual(30)
    await axe(page)
    await shot(page, 'tickh', theme)
  }
})

test('a card names its project or effort with its steps, the type word leading them, and keeps its own type at its top @webkit', async ({ leadPage: page, lead, isMobile }) => {
  test.setTimeout(240_000)
  const w = await readabilityWorld(lead.web, { effort: true })
  const inEffort = want(await lead.web.call('GET', `/v1/workspaces/PA/tickets?parent=${w.effort}&limit=50`), 200, 'ticket.list effort').tickets as { key: string; title: string; state: string }[]
  const refund = inEffort.find((t) => t.title === 'Refund onto the card')!
  const [[total, done], [etotal, edone]] = [w.steps[w.arc]!, w.steps[w.effort]!]
  for (const theme of ['dark', 'light'] as const) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: '/w/PA/board' })
    await boardReady(page)
    // A ticket in the project: its key and title, then Project leading its steps.
    await showColumn(page, 'in-progress')
    const six = card(page, w.t6).first()
    await expect(six.getByTestId('card-arc-name')).toHaveText(`${w.arc} ${w.titles[w.arc]}`)
    await expect(six.getByTestId('card-arc-steps')).toHaveText(`Project · ${done} of ${total} steps`)
    await expect(six.getByTestId('card-arc-steps').locator('[data-bar="segments"] i')).toHaveCount(total)
    // A project of seven steps is wider than a card at 1280: its count
    // goes whole under the bar, never cut to "1 of 7 ste…".
    const words = six.getByTestId('card-arc-steps').locator('[class*="_words_"]')
    expect(await words.evaluate((e) => e.scrollWidth <= e.clientWidth)).toBe(true)
    const [wbox, sixbox] = [(await words.boundingBox())!, (await six.boundingBox())!]
    expect(wbox.x + wbox.width).toBeLessThanOrEqual(sixbox.x + sixbox.width)
    // The card's top keeps its key and type, as today.
    await expect(six.locator('[class*="_cardType_"]')).toHaveText('task')
    await axe(page)
    await shot(page, 'board', theme)
    await shot(page, 'board-card', theme, six)
    // A ticket in the effort: Effort leads its steps.
    await showColumn(page, refund.state)
    const r = card(page, refund.key).first()
    await r.scrollIntoViewIfNeeded()
    await expect(r.getByTestId('card-arc-name')).toHaveText(`${w.effort} ${w.titles[w.effort]}`)
    await expect(r.getByTestId('card-arc-steps')).toHaveText(`Effort · ${edone} of ${etotal} steps`)
    await expect(r.getByTestId('card-arc-steps').locator('[data-bar="segments"] i')).toHaveCount(etotal)
    // The line holds its words on the card at a phone's width too.
    const [line, box] = [(await r.getByTestId('card-arc-steps').boundingBox())!, (await r.boundingBox())!]
    expect(line.x + line.width).toBeLessThanOrEqual(box.x + box.width)
    if (isMobile) expect(line.height).toBeLessThanOrEqual(20)
    await axe(page)
    await shot(page, 'board-effort-card', theme, r)
  }
})
