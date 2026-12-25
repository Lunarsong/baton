// Playwright test 202 (hotfix batch 30a, BAT-163, the owner's choice C):
// Not moved is one quiet line in the board's head, "3 tickets haven't moved
// · Show" (on a phone "3 haven't moved"), and the cards carry no Not moved
// badge. Show opens a short list: each ticket's key and title, why it is Not
// moved, naming the agent, and the move it needs; a row opens its ticket in
// place. The board's filter applies to the count as it does to the cards,
// and lanes change nothing. The flags are served (board.get edited in
// flight), since a test cannot wait a day for the server to flag a ticket.
import type { Page } from '@playwright/test'
import type { WebClient } from './support/api'
import { boardReady, expect, test } from './support/fixtures'
import { goalTicket, moveTo, toApproval } from './support/needs'
import { rewrite } from './support/rewrite'

interface World {
  ready: string
  gift: string
  balance: string
  quiet: string
}

/** Four tickets, three served Not moved: plan-1's work in ready and in backlog, and impl-2's hand-off. */
async function world(page: Page, lead: WebClient): Promise<World> {
  const ready = await goalTicket(lead, 'Plan the refund flow for split payments')
  await moveTo(lead, ready, 'ready')
  const gift = await goalTicket(lead, 'Plan the gift-card refund rules')
  const balance = await goalTicket(lead, 'Check the gift-card balance before a refund')
  const quiet = await goalTicket(lead, 'Show refund status on the order page')
  const served: Record<string, object> = {
    [ready]: { behind: 'working_unmoved', behind_by: 'plan-1' },
    [gift]: { behind: 'working_unmoved', behind_by: 'plan-1' },
    // Handed off a day ago: the server keeps handed_off beside unheld until someone takes it (R389),
    // and stale beside both from a day after the hand-off.
    [balance]: { behind: 'handoff_unmoved', behind_by: 'impl-2', claim_flags: ['stale', 'unheld', 'handed_off'], stale_since: Date.now() - 2 * 86_400_000 },
  }
  await page.route('**/v1/workspaces/PA/board', (route) =>
    rewrite(route, (json) => {
      for (const col of json.columns ?? []) for (const c of col.cards ?? []) if (served[c.key]) Object.assign(c, served[c.key])
    }),
  )
  return { ready, gift, balance, quiet }
}

const line = (page: Page) => page.getByTestId('board-not-moved')
const words = (page: Page) => page.getByTestId('board-not-moved-words')
const rows = (page: Page) => page.getByTestId('board-not-moved-row')

test("@desktop @webkit the board says Not moved in one line; Show lists each ticket's reason and move, a row opens its ticket, and the filter changes the count", async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const w = await world(page, lead.web)
  await page.goto('/w/PA/board')
  await boardReady(page)

  // The cards carry nothing for it; their claim flags stay.
  await expect(page.locator(`[data-testid="card"][data-key="${w.ready}"]`)).toBeVisible()
  await expect(page.getByTestId('card-not-moved')).toHaveCount(0)
  await expect(page.locator('[data-testid="card"]', { hasText: 'Not moved' })).toHaveCount(0)
  // The handed-off card keeps its one pill, with no "unheld" or "stale" beside it (R389, R392);
  // its name and hover text say how long it has been stale.
  const balance = page.locator(`[data-testid="card"][data-key="${w.balance}"]`)
  const handedOff = balance.getByTestId('card-handed-off')
  await expect(handedOff).toHaveText('handed off · waiting')
  await expect(balance.getByTestId('card-unheld')).toHaveCount(0)
  await expect(balance.getByTestId('card-stale')).toHaveCount(0)
  await expect(balance).not.toContainText('unheld')
  await expect(balance).not.toContainText('stale')
  await expect(handedOff).toHaveAccessibleName('handed off · waiting to be picked up · stale · 2 days')
  await expect(handedOff).toHaveAttribute('title', /\. Stale for 2 days: no substantive change past its stale limit$/)

  // One line in the title row, after Live; its hover text and name say what it is.
  await expect(words(page)).toHaveText("3 tickets haven't moved")
  await expect(line(page)).toHaveAttribute('title', 'Not moved: 3 tickets an agent worked on, held or handed off, that nobody has moved since. Show lists each with the move it needs.')
  const show = page.getByTestId('board-not-moved-show')
  await expect(show).toHaveAccessibleName("Show the 3 tickets that haven't moved")
  // The word drawn, the name's sr-only words aside.
  const drawn = show.locator('[aria-hidden="true"]:visible')
  await expect(drawn).toHaveText('Show')
  const h1 = await page.getByRole('heading', { name: 'Board', level: 1 }).boundingBox()
  const at = await line(page).boundingBox()
  expect(Math.abs(at!.y + at!.height / 2 - (h1!.y + h1!.height / 2)), 'the line sits in the title row').toBeLessThan(8)
  const nt = await page.getByTestId('board-toolbar').getByRole('link', { name: /New ticket/ }).boundingBox()
  expect(Math.abs(nt!.y + nt!.height / 2 - (h1!.y + h1!.height / 2)), 'New ticket stays on the title row').toBeLessThan(12)

  // Show opens the list: key and title, why, naming the agent, and the move.
  await show.click()
  await expect(drawn).toHaveText('Hide')
  await expect(show).toHaveAccessibleName("Hide the 3 tickets that haven't moved")
  const panel = page.getByRole('group', { name: "3 tickets haven't moved" })
  await expect(panel).toBeVisible()
  await expect(rows(page)).toHaveCount(3)
  // In the board's order: backlog's two before ready's one.
  await expect(rows(page).last()).toHaveAttribute('data-key', w.ready)
  const row = (k: string) => page.locator(`[data-testid="board-not-moved-row"][data-key="${k}"]`)
  await expect(row(w.gift)).toHaveText(`${w.gift} Plan the gift-card refund rulesplan-1 worked on this but hasn't moved it out of backlogMove it to ready, then in-progress →`)
  await expect(row(w.ready)).toHaveText(`${w.ready} Plan the refund flow for split paymentsplan-1 worked on this but hasn't moved it out of readyMove it to in-progress →`)
  await expect(row(w.balance)).toContainText('impl-2 handed it off a day ago and nobody picked it up')
  await expect(row(w.balance)).toContainText('Pick it up, or ask a person who should →')
  await expect(row(w.quiet)).toHaveCount(0)

  // A row opens its ticket in place, as its card does; the list closes.
  await row(w.ready).click()
  await expect(page.getByTestId('ticket-peek')).toBeVisible()
  await expect(page.getByTestId('ticket-peek')).toContainText('Plan the refund flow for split payments')
  await expect(page).toHaveURL(new RegExp(`peek=${w.ready}`))
  await expect(panel).toBeHidden()
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('ticket-peek')).toBeHidden()

  // The filter applies to the count as it does to the cards; none left, no line.
  await page.getByTestId('board-search').fill('gift')
  await expect(words(page)).toHaveText("2 tickets haven't moved")
  await page.getByTestId('board-search').fill('order page')
  await expect(line(page)).toHaveCount(0)
  // The search keeps its width while the filter leaves no line: the board has Not moved tickets.
  expect((await page.getByTestId('board-search').boundingBox())!.width).toBeLessThanOrEqual(141)
  await page.getByTestId('board-search').fill('')
  await expect(words(page)).toHaveText("3 tickets haven't moved")
  // At 140 the placeholder fits whole: "Filter cards", its last letter not cut.
  const room = await page.getByTestId('board-search').evaluate((el: HTMLInputElement) => {
    const st = getComputedStyle(el), g = document.createElement('canvas').getContext('2d')!
    g.font = `${st.fontWeight} ${st.fontSize} ${st.fontFamily}`
    return el.clientWidth - parseFloat(st.paddingLeft) - parseFloat(st.paddingRight) - g.measureText(el.placeholder).width
  })
  expect(room, 'the placeholder fits the search').toBeGreaterThanOrEqual(0)

  // Lanes draw the same cards, so the count stays.
  await page.getByRole('combobox', { name: 'Lanes' }).selectOption('assignee')
  await expect(page.getByRole('combobox', { name: 'Lanes' })).toHaveValue('assignee')
  await expect(words(page)).toHaveText("3 tickets haven't moved")
})

test("@desktop an approved ticket its agent has not closed: the board's list and the Check row say so, with the move to done (BAT-269)", async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const t = await goalTicket(lead.web, 'Split a refund across two cards')
  await toApproval(lead.web, t)
  await moveTo(lead.web, t, 'approved')
  await page.route('**/v1/workspaces/PA/board', (route) =>
    rewrite(route, (json) => {
      for (const col of json.columns ?? []) for (const c of col.cards ?? []) if (c.key === t) Object.assign(c, { behind: 'approved_unmoved', behind_by: 'impl-1' })
    }),
  )
  await page.route('**/v1/needs**', async (route) => {
    if (new URL(route.request().url()).searchParams.get('fields') === 'counts') return route.fallback()
    await rewrite(route, (json) => {
      const row = { id: 'e1.9999', at: Date.now() - 3_600_000, source: 'behind', workspace: 'PA', ticket: t, actor: 'impl-1', code: 'approved_unmoved', what: 'impl-1 has not closed it since it was approved', read: 'ticket.get', state: 'approved', span_s: 90_000 }
      const sections = json.sections ?? []
      let check = sections.find((x: { section: string }) => x.section === 'check')
      if (!check) sections.push((check = { section: 'check', count: 0, checks: [] }))
      check.checks = [row, ...(check.checks ?? [])]
      check.count += 1
      return { ...json, sections }
    })
  })

  await page.goto('/w/PA/board')
  await boardReady(page)
  await page.getByTestId('board-not-moved-show').click()
  const row = page.locator(`[data-testid="board-not-moved-row"][data-key="${t}"]`)
  await expect(row).toHaveText(`${t} Split a refund across two cardsimpl-1 has not closed it since it was approvedMove it to done →`)

  await page.goto('/')
  const check = page.locator('[data-testid="needs-check-row"][data-source="behind"]')
  await expect(check).toHaveCount(1)
  await expect(check).toContainText(`impl-1 has not closed ${t} since it was approved`)
  await expect(check).toContainText('Not moved for a day')
  await expect(check).toContainText(`you can move it on ${t}`)
})

test("@phone the line sits under the tools, says it shorter, and its list fits the screen", async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const w = await world(page, lead.web)
  await page.goto('/w/PA/board')
  await boardReady(page)
  await expect(page.getByTestId('card-not-moved')).toHaveCount(0)
  await expect(words(page)).toHaveText("3 haven't moved")
  const lanes = await page.getByRole('combobox', { name: 'Lanes' }).boundingBox()
  const at = await line(page).boundingBox()
  expect(at!.y, 'the line is under View and Lanes').toBeGreaterThanOrEqual(lanes!.y + lanes!.height - 1)
  await page.getByTestId('board-not-moved-show').click()
  await expect(rows(page)).toHaveCount(3)
  const panel = await page.getByTestId('board-not-moved-show-panel').boundingBox()
  expect(panel!.x, 'the list starts on the screen').toBeGreaterThanOrEqual(0)
  expect(panel!.x + panel!.width, 'the list ends on the screen').toBeLessThanOrEqual(390)
  await page.locator(`[data-testid="board-not-moved-row"][data-key="${w.balance}"]`).click()
  await expect(page.getByTestId('ticket-peek')).toContainText('Check the gift-card balance before a refund')
})
