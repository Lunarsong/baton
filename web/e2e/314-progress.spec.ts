// The Progress page (BAT-66; BAT-D126 to D128): what was built, newest day
// first. A busy day has rows where a picture shows the result or a person
// approved, and one line that counts the technical tickets by project; Show
// opens their titles, ten at first; a quiet day all technical is that line
// alone, and today, with nothing done, is not drawn. Group by project puts a
// slim header over each project's part of the day, In no project last, and
// this browser remembers it. A picture opens in the viewer and gives the
// focus back. Nothing scrolls sideways at 390 or 320, whatever a project is
// called. axe on each. PROGRESS_SHOTS names a folder for the pictures that
// go beside the drawings.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { want, type WebClient } from './support/api'
import { child, newArc } from './support/arcs'
import { move, TO_APPROVAL } from './support/decision'
import { expect, test } from './support/fixtures'
import { attach, ready } from './support/pictures'
import { newTicket, scrollsSideways, writeDb } from './support/ticket'

test.use({ demo: false })

const shots = process.env.PROGRESS_SHOTS
const LONG = 'Gift cards at the checkout, a part of one or several, with what is left on each shown at every step and on the receipt'

async function picture(page: Page, name: string) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  await page.screenshot({ path: join(shots, `${name}-${page.viewportSize()!.width}.png`), animations: 'disabled', fullPage: true })
}

type Baton = Parameters<typeof writeDb>[0]

/** Has tickets done at noon, daysAgo days before the browser's today. A ticket with no move of its own reads as finished by agents; one a person approved keeps that. */
async function finish(baton: Baton, page: Page, tickets: string[], daysAgo: number) {
  const at = await page.evaluate((n) => new Date(new Date().getFullYear(), new Date().getMonth(), new Date().getDate() - n, 12).getTime(), daysAgo)
  await writeDb(baton, `UPDATE ticket SET state = 'done', state_entered_at = ${at} WHERE workspace_id = (SELECT id FROM workspace WHERE key = 'PA') AND number IN (${tickets.map((t) => t.split('-')[1]).join(', ')})`)
}

/**
 * Two days ago: Gift cards has two tickets with pictures of the result and
 * one technical; Receipts twelve technical; no project has one lead
 * approved and one technical. Five days ago: one technical, in no project.
 */
async function world(baton: Baton, lead: WebClient, page: Page) {
  want(await lead.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const cards = await newArc(lead, LONG)
  const receipts = await newArc(lead, 'Receipts: one a person can read')
  const shown = [await child(lead, cards, 'The total is wrong when a gift card and a discount are combined'), await child(lead, cards, 'Pay a part with a gift card')]
  for (const t of shown) await ready(lead, t, await attach(lead, t, 'a-desktop.png'))
  const technical = [await child(lead, cards, 'Store a card number once')]
  for (let i = 1; i <= 12; i++) technical.push(await child(lead, receipts, `Receipt line ${i} reads from one place`))
  technical.push(await newTicket(lead, 'Run the export tests twice as fast', { goal: 'The export tests take half as long.' }))
  const approved = await newTicket(lead, 'The search field keeps its words', { goal: 'Going back to the search shows the **same words**.' })
  for (const [to, extra] of [...TO_APPROVAL, ['approved', {}], ['done', { fields: { merged_revision: 'a1b2c3d4' } }]] as [string, Record<string, unknown>][]) want(await move(lead, approved, to, extra), 200, `${approved} to ${to}`)
  const quiet = await newTicket(lead, 'Name the build in the log', { goal: 'The log names the build.' })
  await page.goto('/')
  await finish(baton, page, [...shown, ...technical, approved], 2)
  await finish(baton, page, [quiet], 5)
  return { cards, receipts, shown, approved, quiet }
}

const axe = async (page: Page) => expect((await new AxeBuilder({ page }).include('main').analyze()).violations).toEqual([])

/** The page at its own width, then at 390 and 320: nothing past the screen's edge. */
async function fits(page: Page) {
  const own = page.viewportSize()!
  for (const width of [own.width, 390, 320]) {
    await page.setViewportSize({ width, height: own.height })
    expect(await scrollsSideways(page), `sideways at ${width}`).toBe(false)
    const card = (await page.getByTestId('progress-day').first().locator('> ul').boundingBox())!
    expect(card.x + card.width, `the card's end at ${width}`).toBeLessThanOrEqual(width)
  }
  await page.setViewportSize(own)
}

test('a busy day has rows and one technical line, a quiet day the line alone; Show opens titles, ten at first, by the keyboard', async ({ baton, lead, leadPage: page }, info) => {
  test.setTimeout(180_000)
  const { shown, approved, receipts } = await world(baton, lead.web, page)
  await page.goto('/w/PA/board')
  if (info.project.name === 'phone') await page.getByRole('button', { name: 'Menu' }).click()
  await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Progress' }).click()
  await expect(page).toHaveURL(/\/w\/PA\/progress$/)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Progress')

  const days = page.getByTestId('progress-day')
  await expect(days).toHaveCount(2) // today, with nothing done, is not drawn
  const [busy, quiet] = [days.nth(0), days.nth(1)]
  await expect(busy.getByRole('heading', { level: 2 })).toHaveText(/ · 17 finished$/)
  await expect(quiet.getByRole('heading', { level: 2 })).toHaveText(/ · 1 finished$/)
  await expect(page.getByTestId('progress-earlier')).toHaveCount(0)

  // Rows: those with pictures first, then what lead approved.
  const rows = busy.getByTestId('progress-row')
  await expect(rows).toHaveCount(3)
  expect([...(await rows.evaluateAll((els) => els.map((e) => e.getAttribute('data-ticket')!)))].slice(0, 2).sort()).toEqual([...shown].sort())
  await expect(rows.nth(2)).toHaveAttribute('data-ticket', approved)
  await expect(rows.nth(2)).toContainText('approved by lead')
  await expect(rows.nth(2).locator('strong')).toHaveText('same words')
  await expect(rows.nth(0)).toContainText('approved by agents')
  await expect(busy.getByTestId('progress-technical')).toContainText(`14 technical tickets, approved by agents: 12 in ${receipts} Receipts, 1 in `)
  await expect(quiet.getByTestId('progress-row')).toHaveCount(0)
  await expect(quiet.getByTestId('progress-technical')).toContainText('1 technical ticket, approved by agents')
  await fits(page)
  await axe(page)
  await picture(page, 'off')

  // Show, by the keyboard: ten titles, then the rest, with the focus on the first new one.
  const show = busy.getByTestId('progress-technical').getByRole('button', { name: /^Show 14 technical tickets/ })
  await show.focus()
  await page.keyboard.press('Enter')
  const titles = busy.getByTestId('progress-titles').getByRole('link')
  await expect(titles).toHaveCount(10)
  await busy.getByRole('button', { name: 'Show 4 more' }).focus()
  await page.keyboard.press('Enter')
  await expect(titles).toHaveCount(14)
  await expect(titles.nth(10)).toBeFocused()
  await fits(page)
  await axe(page)
  await picture(page, 'off-opened')
  await busy.getByRole('button', { name: /^Hide 14 technical tickets/ }).click()
  await expect(titles).toHaveCount(0)
})

test('Group by project: a slim header a project, In no project last, remembered; a long name never widens the page', async ({ baton, lead, leadPage: page }) => {
  test.setTimeout(180_000)
  const { cards, receipts } = await world(baton, lead.web, page)
  await page.goto('/w/PA/progress')
  const by = page.getByRole('checkbox', { name: 'Group by project' })
  await expect(by).not.toBeChecked()
  await by.focus()
  await page.keyboard.press('Space')
  const groups = page.getByTestId('progress-day').first().getByTestId('progress-project')
  await expect(groups).toHaveCount(3)
  expect(await groups.evaluateAll((els) => els.map((e) => e.getAttribute('data-project')))).toEqual([cards, receipts, 'none'])

  const [first, all, none] = [groups.nth(0), groups.nth(1), groups.nth(2)]
  await expect(first).toContainText('3 finished')
  // The answer cuts a project's title to 90 bytes.
  await expect(first.getByRole('link', { name: LONG.slice(0, 60) })).toHaveAttribute('href', `/t/${cards}`)
  await expect(first.getByTestId('progress-technical')).toContainText('1 technical ticket')
  await expect(all).toContainText('12 technical tickets')
  await expect(none.getByRole('heading', { level: 3 })).toHaveText('In no project')
  await expect(none).toContainText('2 finished')
  // Its header weighs less than the day: no taller than a line and its padding on a wide screen, and unlike a project's.
  const heads = await groups.evaluateAll((els) => els.map((e) => [e.firstElementChild!.getBoundingClientRect().height, getComputedStyle(e.firstElementChild!).backgroundColor] as const))
  if (page.viewportSize()!.width > 700) for (const [h] of heads) expect(h).toBeLessThanOrEqual(36)
  expect(heads[0]![1]).toBe(heads[1]![1])
  expect(heads[2]![1]).not.toBe(heads[0]![1])
  await fits(page)
  await axe(page)
  await picture(page, 'on')

  await all.getByRole('button', { name: /^Show 12 technical tickets/ }).click()
  await expect(all.getByTestId('progress-titles').getByRole('link')).toHaveCount(10)
  await expect(all.getByRole('button', { name: 'Show 2 more' })).toBeVisible()
  await fits(page)
  await axe(page)
  await picture(page, 'on-opened')

  await page.reload()
  await expect(by).toBeChecked()
  await expect(groups).toHaveCount(3)
})

test('a picture opens in the viewer, and Escape gives the focus back to it', async ({ baton, lead, leadPage: page }) => {
  test.setTimeout(180_000)
  const { shown } = await world(baton, lead.web, page)
  await page.goto('/w/PA/progress')
  const shot = page.locator(`[data-ticket="${shown[0]}"]`).getByTestId('progress-pictures').getByRole('button').first()
  await shot.focus()
  await page.keyboard.press('Enter')
  const viewer = page.locator('dialog[data-viewer]')
  await expect(viewer).toBeVisible()
  await expect(viewer).toContainText(shown[0]!)
  await page.keyboard.press('Escape')
  await expect(viewer).toHaveCount(0)
  await expect(shot).toBeFocused()
})

test('a workspace that finished nothing says so, with no switch', async ({ lead, leadPage: page }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  await page.goto('/w/PA/progress')
  await expect(page.getByTestId('progress-empty')).toContainText('Nothing finished yet')
  await expect(page.getByTestId('progress-by-project')).toHaveCount(0)
  await axe(page)
  await picture(page, 'empty')
})

test('one project’s part of Progress, and the way back to all', async ({ baton, lead, leadPage: page }) => {
  test.setTimeout(180_000)
  const { cards } = await world(baton, lead.web, page)
  await page.goto(`/w/PA/progress?arc=${cards}`)
  await expect(page.getByTestId('progress-day')).toHaveCount(1)
  await expect(page.getByTestId('progress-day').getByRole('heading', { level: 2 })).toHaveText(/ · 3 finished$/)
  await expect(page.getByTestId('progress-by-project')).toHaveCount(0)
  await axe(page)
  await page.getByRole('link', { name: 'Show every project' }).click()
  await expect(page.getByTestId('progress-day')).toHaveCount(2)
})
