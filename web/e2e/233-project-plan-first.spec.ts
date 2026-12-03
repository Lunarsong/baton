// Playwright spec 233-project-plan-first (R464 and R468 with d15c; readability
// plan, W2): a project's page is one column at every width. In Plan review
// the call (Approve plan) comes first, with What approving does opening When
// you approve in place under it; then the plan, framed and full width, headed
// "Review the plan: N steps". In Building the decision call and How it is
// going come first, then the plan, full width. Each step's title is a size up,
// Done when a muted label, and its tickets sit indented on a rail, muted only
// in Plan review. The side panels fold into one row under the plan, "More on
// this project", each chip with its fact, opening its panel in place. Under
// the title, R465's line: "Project · 2 of 8 steps done", or Effort's on an
// effort (d17b C4).
//
// W2_SHOTS names a folder for the batch's pictures; W2_PHASE (before or
// after, after by default) ends each picture's name.
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Locator, Page } from '@playwright/test'
import { readabilityWorld } from './support/readability'
import { setLook, type Theme } from './support/ticket'
import { expect, test } from './support/fixtures'

test.use({ demo: false })

const shots = process.env.W2_SHOTS
const phase = process.env.W2_PHASE ?? 'after'

/** The page, or one part of it, as `w2b-<name>-<width>-<theme>-<phase>.png`. */
async function shot(page: Page, name: string, theme: Theme, part?: Locator, full = false) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  const path = join(shots, `w2b-${name}-${page.viewportSize()!.width}-${theme}-${phase}.png`)
  if (part) await part.screenshot({ path, animations: 'disabled' })
  else await page.screenshot({ path, fullPage: full, animations: 'disabled' })
}

const box = async (l: Locator) => (await l.boundingBox())!
const axe = async (page: Page, part: string) => (await new AxeBuilder({ page }).include(part).analyze()).violations
/** The theme's muted text colour, as the browser computes it. */
const mutedColour = (page: Page) =>
  page.evaluate(() => {
    const e = document.createElement('span')
    e.style.color = 'var(--text-muted)'
    document.body.append(e)
    const c = getComputedStyle(e).color
    e.remove()
    return c
  })
const style = (l: Locator, prop: string) => l.evaluate((e, p) => getComputedStyle(e).getPropertyValue(p), prop)

/** R465's line under the title: the type word, then the steps bar with "n of m steps done" (d17b C4). */
async function typeLine(page: Page, word: string, [total, done]: [number, number]) {
  const line = page.getByTestId('ticket-head').getByTestId('ticket-steps')
  await expect(line).toHaveText(`${word} · ${done} of ${total} steps done`)
  await expect(line.locator('[data-bar="segments"] i')).toHaveCount(total)
  // d17b's sizes: the words 14 px semibold, the type word 13 px.
  expect([await style(line, 'font-size'), await style(line, 'font-weight'), await style(line.locator('span').first(), 'font-size')]).toEqual(['14px', '600', '13px'])
  const [l, t] = [await box(line), await box(page.getByTestId('ticket-title'))]
  expect(l.y).toBeGreaterThanOrEqual(t.y + t.height - 1)
  expect(Math.abs(l.x - t.x)).toBeLessThan(2)
  // The steps strip close under the header (d17b: 6 pixels, 12 on a phone):
  // under the line itself, or on a phone under Edit brief's row, which the line is above.
  const [strip, head] = [await box(page.getByTestId('arc-strip')), await box(page.getByTestId('ticket-head'))]
  if (page.viewportSize()!.width >= 700) expect(strip.y - (l.y + l.height)).toBeLessThanOrEqual(8)
  else expect(strip.y - (head.y + head.height)).toBeLessThanOrEqual(14)
  // The steps strip names the same type.
  await expect(page.getByTestId('arc-kind')).toHaveText(word)
}

test('in Plan review the call comes first with What approving does in place, then the plan framed and full width, then the panels folded @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(240_000)
  const w = await readabilityWorld(lead.web)
  for (const theme of ['dark', 'light'] as const) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: `/t/${w.rarc}` })
    const call = page.getByTestId('arc-call')
    const plan = page.getByTestId('arc-plan')
    const more = page.getByTestId('arc-more')
    await expect(call).toBeVisible()
    await expect(plan.getByRole('heading', { name: 'Review the plan: 8 steps' })).toBeVisible()
    await typeLine(page, 'Project', w.steps[w.rarc]!)
    // One column: no side column; the plan is as wide as the brief above it, first under the call.
    await expect(page.getByTestId('ticket-side')).toHaveCount(0)
    expect(Math.abs((await box(plan)).width - (await box(page.getByTestId('arc-top'))).width)).toBeLessThan(2)
    const c = await box(call)
    expect((await box(plan)).y).toBeGreaterThan(c.y + c.height)
    await expect(page.getByTestId('arc-when')).toHaveCount(0)
    // The step's title a size up, Done when a muted label, its ticket on a rail, muted until approved.
    const step = plan.getByTestId('arc-item').nth(1)
    expect(await style(step.locator('h3 > span').nth(1), 'font-size')).toBe('17px')
    expect(await style(step.locator('p b').first(), 'color')).toBe(await mutedColour(page))
    const child = step.getByTestId('arc-child')
    expect(await style(child, 'margin-left')).toBe('44px')
    expect(await style(child, 'border-left-width')).toBe('2px')
    expect(await style(child.locator('a').first(), 'color')).toBe(await mutedColour(page))
    // The panels, folded into one row under the plan.
    const p = await box(plan)
    expect((await box(more)).y).toBeGreaterThan(p.y + p.height)
    await expect(more.getByRole('heading', { name: 'More on this project' })).toBeVisible()
    await expect(more.getByTestId('fold-chip')).toHaveText(['Waits1, approval', 'Decisionsnone', 'Size3 tickets', 'FocusLater', 'Plannerplan-1', 'Details'])
    expect(await axe(page, '[data-testid="top-screen"]')).toEqual([])
    await shot(page, 'review-first', theme)

    // What approving does opens When you approve under the call, and closes it.
    const what = page.getByTestId('arc-what-approving')
    await expect(what).toHaveAttribute('aria-expanded', 'false')
    await what.click()
    await expect(what).toHaveAttribute('aria-expanded', 'true')
    await expect(page.getByTestId('arc-when')).toBeVisible()
    const cc = await box(call)
    expect((await box(page.getByTestId('arc-when'))).y).toBeGreaterThan(cc.y + cc.height - 1)
    expect((await box(page.getByTestId('arc-when'))).y).toBeLessThan((await box(plan)).y)
    expect(await axe(page, '[data-testid="arc-when"]')).toEqual([])
    await shot(page, 'review-when', theme)
    await what.click()
    await expect(page.getByTestId('arc-when')).toHaveCount(0)

    // A chip opens its panel in place, under the row; another closes it.
    const size = more.locator('[data-testid="fold-chip"][data-fold="size"]')
    await size.click()
    await expect(size).toHaveAttribute('aria-expanded', 'true')
    await expect(more.getByTestId('arc-size-tickets')).toHaveText('3')
    expect(await axe(page, '[data-testid="arc-more"]')).toEqual([])
    await more.locator('[data-testid="fold-chip"][data-fold="details"]').click()
    await expect(size).toHaveAttribute('aria-expanded', 'false')
    await expect(more.getByTestId('arc-size')).toHaveCount(0)
    await expect(more.getByTestId('details')).toBeVisible()
    await more.locator('[data-testid="fold-chip"][data-fold="waits"]').click()
    await expect(more.getByTestId('waits-block')).toContainText('Approval')
    await shot(page, 'review-more', theme, more)
  }
})

test('in Building the decision call and How it is going come first, then the plan full width at full colour, then the panels folded @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(240_000)
  const w = await readabilityWorld(lead.web)
  for (const theme of ['dark', 'light'] as const) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: `/t/${w.arc}` })
    const call = page.getByTestId('arc-decision')
    const going = page.getByTestId('arc-going')
    const plan = page.getByTestId('arc-plan')
    const more = page.getByTestId('arc-more')
    await expect(call).toBeVisible()
    await expect(plan.getByTestId('arc-child').first()).toBeVisible()
    await typeLine(page, 'Project', w.steps[w.arc]!)
    await expect(page.getByTestId('ticket-side')).toHaveCount(0)
    expect((await box(call)).y).toBeLessThan((await box(going)).y)
    expect((await box(going)).y).toBeLessThan((await box(plan)).y)
    expect(Math.abs((await box(plan)).width - (await box(going)).width)).toBeLessThan(2)
    expect(Math.abs((await box(plan)).width - (await box(page.getByTestId('arc-top'))).width)).toBeLessThan(2)
    // The tickets are the live work: on the rail at full colour.
    const child = plan.getByTestId('arc-child').first()
    expect(await style(child, 'margin-left')).toBe('44px')
    expect(await style(child.locator('a').first(), 'color')).not.toBe(await mutedColour(page))
    expect(await style(plan.getByTestId('arc-item').first().locator('h3 > span').nth(1), 'font-size')).toBe('17px')
    const p = await box(plan)
    expect((await box(more)).y).toBeGreaterThan(p.y + p.height)
    await expect(more.getByTestId('fold-chip')).toHaveText(['Waitsnone', 'Decisions4 on its tickets', 'FocusNow 1', 'Agents2', 'Plannerplan-1', 'Details'])
    expect(await axe(page, '[data-testid="top-screen"]')).toEqual([])
    await shot(page, 'build-first', theme)

    // Agents opens in place; Details reads the no-gos one per line (BAT-210).
    await more.locator('[data-testid="fold-chip"][data-fold="agents"]').click()
    await expect(more.getByTestId('arc-agents')).toContainText('impl-1')
    await more.locator('[data-testid="fold-chip"][data-fold="details"]').click()
    await expect(more.getByTestId('arc-agents')).toHaveCount(0)
    await expect(more.getByTestId('details').locator('li')).toHaveText(['No cards that never expire', 'No cash for a card’s balance'])
    expect(await axe(page, '[data-testid="arc-more"]')).toEqual([])
    await shot(page, 'build-more', theme, more)
  }
})

test('an effort’s title leads its steps with Effort, under the title @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(240_000)
  const w = await readabilityWorld(lead.web, { effort: true })
  for (const theme of ['dark', 'light'] as const) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: `/t/${w.effort}` })
    await typeLine(page, 'Effort', w.steps[w.effort]!)
    await expect(page.getByTestId('arc-more').getByRole('heading')).toHaveText('More on this effort')
    expect(await axe(page, '[data-testid="ticket-head"]')).toEqual([])
    await shot(page, 'type-effort', theme)
  }
})

test('pictures: the call, the plan and the folded panels in Plan review and Building, both themes', async ({ leadPage: page, lead }) => {
  test.skip(!shots, 'pictures only')
  test.setTimeout(300_000)
  const w = await readabilityWorld(lead.web)
  for (const theme of ['dark', 'light'] as const) {
    for (const [name, k] of [['pic-review', w.rarc], ['pic-build', w.arc]] as const) {
      await setLook(lead, { palette: 'graphite', theme }, { page, path: `/t/${k}` })
      await expect(page.getByTestId('arc-more')).toBeVisible()
      await shot(page, `${name}-first`, theme)
      await shot(page, `${name}-full`, theme, undefined, true)
      await shot(page, `${name}-plan`, theme, page.getByTestId('arc-plan'))
    }
  }
})
