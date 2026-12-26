// The Progress page (BAT-66; BAT-D126 to D128): what was built, newest day
// first. A busy day has rows where a picture shows the result or a person
// approved, and one line that counts the technical tickets by project; Show
// opens their titles, ten at first; a quiet day all technical is that line
// alone, and today, with nothing done, is not drawn. Group by project puts a
// slim header over each project's part of the day, In no project last, and
// this browser remembers it. A picture opens in the viewer and gives the
// focus back. Back from a ticket, and Forward to the page, finds the reader's
// place. A read that fails leaves the focus on Try again. Nothing scrolls
// sideways at 390 or 320, whatever a project is called. axe on each. PROGRESS_SHOTS names a folder for the pictures that
// go beside the drawings.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { agentOn, want, type WebClient } from './support/api'
import { config } from './support/approve'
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

/** Has tickets done at noon, daysAgo days before the browser's today. A ticket with no move of its own reads as nobody's; one moved to done keeps who approved or closed it. */
async function finish(baton: Baton, page: Page, tickets: string[], daysAgo: number) {
  const at = await page.evaluate((n) => new Date(new Date().getFullYear(), new Date().getMonth(), new Date().getDate() - n, 12).getTime(), daysAgo)
  await writeDb(baton, `UPDATE ticket SET state = 'done', state_entered_at = ${at} WHERE workspace_id = (SELECT id FROM workspace WHERE key = 'PA') AND number IN (${tickets.map((t) => t.split('-')[1]).join(', ')})`)
}

const DONE = { fields: { merged_revision: 'a1b2c3d4' } }

/** Moves a ticket along to, by who. */
async function moves(who: Parameters<typeof move>[0], key: string, to: [string, Record<string, unknown>][]) {
  for (const [state, extra] of to) want(await move(who, key, state, extra), 200, `${key} to ${state}`)
}

/**
 * Two days ago: Gift cards has two tickets with pictures of the result, one
 * closed by lead and one by an agent, and one technical; Receipts twelve
 * technical; no project has one lead approved and one technical. Five days
 * ago: one technical, in no project. The workflow lets anyone close a ticket
 * from review.
 */
async function world(baton: Baton, lead: WebClient, page: Page) {
  want(await lead.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const cards = await newArc(lead, LONG)
  const receipts = await newArc(lead, 'Receipts: one a person can read')
  const shown = [await child(lead, cards, 'The total is wrong when a gift card and a discount are combined'), await child(lead, cards, 'Pay a part with a gift card')]
  for (const t of shown) await ready(lead, t, await attach(lead, t, 'a-desktop.png'))
  const { config: cfg, config_version } = await config(lead)
  cfg.workflow.transitions.push({ from: ['in-review'], to: 'done' })
  want(await lead.call('PUT', '/v1/workspaces/PA/config', { expected_version: config_version, config: cfg }), 200, 'config.change')
  const impl = await agentOn(lead, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write'])
  for (const t of shown) await moves(lead, t, TO_APPROVAL.slice(0, 3))
  await moves(lead, shown[0]!, [['done', DONE]])
  await moves(impl.session, shown[1]!, [['done', DONE]])
  const technical = [await child(lead, cards, 'Store a card number once')]
  for (let i = 1; i <= 12; i++) technical.push(await child(lead, receipts, `Receipt line ${i} reads from one place`))
  technical.push(await newTicket(lead, 'Run the export tests twice as fast', { goal: 'The export tests take half as long.' }))
  const approved = await newTicket(lead, 'The search field keeps its words', { goal: 'Going back to the search shows the **same words**.' })
  await moves(lead, approved, [...TO_APPROVAL, ['approved', {}], ['done', DONE]])
  const quiet = await newTicket(lead, 'Name the build in the log', { goal: 'The log names the build.' })
  await page.goto('/')
  await finish(baton, page, [...shown, ...technical, approved], 2)
  await finish(baton, page, [quiet], 5)
  return { cards, receipts, shown, approved, quiet }
}

/** From the board to Progress, by the bar's link. */
async function fromTheBar(page: Page, phone: boolean) {
  await page.goto('/w/PA/board')
  if (phone) await page.getByRole('button', { name: 'Menu' }).click()
  await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Progress' }).click()
  await expect(page).toHaveURL(/\/w\/PA\/progress$/)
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
  await fromTheBar(page, info.project.name === 'phone')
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
  await expect(busy.locator(`[data-ticket="${shown[0]}"]`)).toContainText('closed by lead')
  await expect(busy.locator(`[data-ticket="${shown[1]}"]`)).toContainText('closed by agents')
  await expect(busy.getByTestId('progress-technical')).toContainText(`14 technical tickets: 12 in ${receipts} Receipts, 1 in `)
  await expect(quiet.getByTestId('progress-row')).toHaveCount(0)
  await expect(quiet.getByTestId('progress-technical')).toHaveText('1 technical ticketShow')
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

/** Five days that finished something: twelve technical tickets two days ago, one on each day before. */
async function fiveDays(baton: Baton, lead: WebClient, page: Page) {
  want(await lead.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const twelve: string[] = []
  for (let i = 1; i <= 12; i++) twelve.push(await newTicket(lead, `Export line ${i} reads from one place`, { goal: 'The export reads each line once.' }))
  await page.goto('/')
  await finish(baton, page, twelve, 2)
  for (let day = 3; day <= 6; day++) await finish(baton, page, [await newTicket(lead, `Name the build in log ${day}`)], day)
}

test('Back from a ticket, and Forward to the page, finds the days, the open list, the scroll and the link followed', async ({ baton, lead, leadPage: page }, info) => {
  test.setTimeout(180_000)
  await fiveDays(baton, lead.web, page)
  await page.setViewportSize({ width: page.viewportSize()!.width, height: 500 })
  await fromTheBar(page, info.project.name === 'phone')
  const days = page.getByTestId('progress-day')
  await expect(days).toHaveCount(3)
  await page.getByTestId('progress-earlier').click()
  await expect(days).toHaveCount(5)
  await days.first().getByRole('button', { name: 'Show 12 technical tickets' }).click()
  await days.first().getByRole('button', { name: 'Show 2 more' }).click()
  const titles = days.first().getByTestId('progress-titles').getByRole('link')
  await expect(titles).toHaveCount(12)
  const link = titles.nth(10)
  const key = (await link.getAttribute('href'))!.slice(3)
  await page.evaluate(() => window.scrollTo(0, 260))
  const at = await page.evaluate(() => window.scrollY)
  expect(at).toBeGreaterThan(100)

  const found = async () => {
    await expect(page).toHaveURL(/\/progress$/)
    await expect(days).toHaveCount(5)
    await expect(titles).toHaveCount(12)
    await expect(link).toBeFocused()
    await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(at)
  }
  await link.click()
  await expect(page).toHaveURL(new RegExp(`/t/${key}$`))
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  await page.goBack()
  await found()
  await page.goBack()
  await expect(page).toHaveURL(/\/board$/)
  await page.goForward()
  await found()

  // Reopened while the reader is on it, it has left its day: the day's heading has the focus.
  await page.goForward()
  await expect(page).toHaveURL(new RegExp(`/t/${key}$`))
  want(await move(lead.web, key, 'ready', { reason: 'One line still reads from two.' }), 200, `${key} reopened`)
  await page.goBack()
  await expect(titles).toHaveCount(11)
  await expect(days.first().getByRole('heading', { level: 2 })).toHaveText(/ · 11 finished$/)
  await expect(days.first().getByRole('heading', { level: 2 })).toBeFocused()

  // A visit of its own starts afresh.
  await fromTheBar(page, info.project.name === 'phone')
  await expect(days).toHaveCount(3)
  await expect(titles).toHaveCount(0)
})

test('Earlier or Show more that fails leaves one Try again, with the focus on it, and goes on from there', async ({ baton, lead, leadPage: page }) => {
  test.setTimeout(180_000)
  await fiveDays(baton, lead.web, page)
  await page.goto('/w/PA/progress')
  const days = page.getByTestId('progress-day')
  await expect(days).toHaveCount(3)
  const reads = (u: URL) => u.pathname.endsWith('/progress') && u.pathname.startsWith('/v1/')
  const refuse = () => page.route(reads, (r) => r.fulfill({ status: 500, contentType: 'application/problem+json', body: JSON.stringify({ title: 'Internal error', status: 500 }) }))
  const again = page.getByRole('button', { name: 'Try again' })

  await days.first().getByRole('button', { name: 'Show 12 technical tickets' }).click()
  const titles = days.first().getByTestId('progress-titles').getByRole('link')
  await expect(titles).toHaveCount(10)
  await refuse()
  await days.first().getByRole('button', { name: 'Show 2 more' }).focus()
  await page.keyboard.press('Enter')
  await expect(again).toHaveCount(1)
  await expect(again).toBeFocused()
  await axe(page)
  await page.unroute(reads)
  await page.keyboard.press('Enter')
  await expect(titles).toHaveCount(12)
  await expect(titles.nth(10)).toBeFocused()

  await refuse()
  await page.getByTestId('progress-earlier').focus()
  await page.keyboard.press('Enter')
  await expect(again).toHaveCount(1)
  await expect(again).toBeFocused()
  await expect(page.getByTestId('progress-earlier')).toHaveCount(0)
  await axe(page)
  await picture(page, 'earlier-failed')
  await page.unroute(reads)
  await page.keyboard.press('Enter')
  await expect(days).toHaveCount(5)
  await expect(days.nth(3).getByRole('heading', { level: 2 })).toBeFocused()
})
