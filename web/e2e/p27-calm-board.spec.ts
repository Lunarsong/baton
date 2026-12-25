// Playwright test p27 (the fidelity round, R121b): the board as the
// blend's board.html draws it. The title is one line, "Board" and the live
// mark, with the workspace named in the switcher. Each column is one
// region, a well holding its head, its cards and its foot; a full column's
// badge and the approvals waiting there sit on a line under its head, so
// the state's name stays whole. Each open column's head has a "+" that
// opens New ticket with its state chosen; the form asks for what every
// state on the way needs, and the ticket is made there one move at a time,
// a refused move leaving it at the last state it reached with the refusal
// shown. A finished column's head has "…", which hides or shows its cards
// for this viewer. The first column ends with a "+ New ticket" row. On a
// phone, a lane's 40-character handle wraps on screen, its counts after it.
import { humanOn, want } from './support/api'
import { move } from './support/decision'
import { boardReady, card, column, expect, test } from './support/fixtures'
import { newTicket } from './support/ticket'

const head = (page: import('@playwright/test').Page, state: string) => page.locator(`[data-testid="column-head"][data-state="${state}"]`)

test('the title is one line; open columns offer "+", finished ones "…"; the first column ends with New ticket @desktop', async ({ leadPage: page }) => {
  await page.goto('/w/PA/board')
  await boardReady(page)
  const title = (await page.getByRole('heading', { name: 'Board', exact: true }).boundingBox())!
  const live = (await page.getByTestId('live-mark').boundingBox())!
  expect(Math.abs(live.y + live.height / 2 - (title.y + title.height / 2))).toBeLessThan(6)
  expect(live.x).toBeGreaterThan(title.x + title.width)
  await expect(page.getByTestId('page-sub')).toHaveCount(0)

  // Basic's six open states each have a "+"; done and wont-fix have "…".
  for (const [st, label] of Object.entries({ backlog: 'Backlog', ready: 'Ready', 'in-progress': 'In progress', 'in-review': 'In review', 'awaiting-approval': 'Awaiting approval', approved: 'Approved' })) {
    await expect(head(page, st).getByRole('link', { name: `New ticket in ${label}` })).toBeVisible()
    await expect(head(page, st).getByTestId('column-more')).toHaveCount(0)
  }
  for (const [st, label] of Object.entries({ done: 'Done', 'wont-fix': "Won't fix" })) {
    await expect(head(page, st).getByRole('button', { name: `More for ${label}` })).toBeVisible()
    await expect(head(page, st).getByTestId('column-add')).toHaveCount(0)
  }
  // The heading is the state's name alone (board.html's .col-name); its
  // count and action are not part of it.
  await expect(head(page, 'ready').getByRole('heading', { level: 2 })).toHaveText('Ready')
  // A 32-pixel target with a mouse (R121c).
  const plus = (await head(page, 'ready').getByTestId('column-add').boundingBox())!
  expect(plus.width).toBeGreaterThanOrEqual(32)
  expect(plus.height).toBeGreaterThanOrEqual(32)

  // The first column's foot: "+ New ticket", after its last card.
  const row = column(page, 'backlog').getByTestId('column-add-row')
  await expect(row).toHaveText('New ticket')
  const lastCard = (await column(page, 'backlog').getByTestId('card').last().boundingBox())!
  expect((await row.boundingBox())!.y).toBeGreaterThan(lastCard.y + lastCard.height - 1)
  await expect(page.getByTestId('column-add-row')).toHaveCount(1)
  await row.click()
  await expect(page).toHaveURL(/\/w\/PA\/new$/)
  // Automatic is New ticket's default and files it in ready (D34 A).
  await expect(page.getByTestId('new-state')).toHaveValue('ready')
})

test('a full column\'s badge sits on a line under its head, so the state\'s name stays whole; each column is one region @desktop', async ({ leadPage: page, lead }) => {
  const board = want(await lead.web.call('GET', '/v1/workspaces/PA/board'), 200, 'board.get')
  const ready = board.columns.find((c: { state: string }) => c.state === 'ready').count as number
  test.skip(ready < 1, 'the demo needs a ticket in ready')
  const cfg = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: cfg.config_version, config: { ...cfg.config, columns: { ...(cfg.config.columns ?? {}), ready: { wip: ready } } } }), 200, 'config.change')
  await page.goto('/w/PA/board')
  await boardReady(page)

  // The column is one region, named in words: its state, its tickets and its limit.
  const region = page.getByRole('region', { name: `Ready, ${ready} ${ready === 1 ? 'ticket' : 'tickets'}, full at its limit of ${ready}`, exact: true })
  await expect(region).toBeVisible()
  await expect(region.getByRole('heading', { level: 2 })).toHaveText('Ready')
  await expect(region.getByTestId('card')).toHaveCount(ready)

  // The badge is on the line under the head, the name whole above it.
  const note = head(page, 'ready').getByTestId('column-note')
  await expect(note).toHaveText(`${ready}/${ready} · full`)
  const name = head(page, 'ready').getByRole('heading', { level: 2 })
  expect((await note.boundingBox())!.y).toBeGreaterThanOrEqual((await name.boundingBox())!.y + (await name.boundingBox())!.height)
  expect(await name.evaluate((e) => e.scrollWidth <= e.clientWidth)).toBe(true)
  // The head's own count is said, not drawn, while the badge draws it.
  await expect(head(page, 'ready').locator('header [data-tone]')).toHaveCount(0)

  // The well reaches at least the window's foot, less the board's foot
  // padding and its pinned sideways bar (BAT-139), its cards inside it.
  const well = (await region.boundingBox())!
  const last = (await region.getByTestId('card').last().boundingBox())!
  expect(last.y + last.height).toBeLessThan(well.y + well.height)
  const foot = await page.evaluate(() => document.documentElement.clientHeight - (document.querySelector('[data-testid="board-bar"]')?.getBoundingClientRect().height ?? 0) - 12)
  expect(well.y + well.height).toBeGreaterThanOrEqual(foot - 1)
})

test('"+" on a column makes the ticket in that state, asking for what the states on the way need @desktop', async ({ leadPage: page, lead }) => {
  await page.goto('/w/PA/board')
  await boardReady(page)
  await head(page, 'in-progress').getByRole('link', { name: 'New ticket in In progress' }).click()
  await expect(page).toHaveURL(/\/w\/PA\/new\?state=in-progress$/)
  const form = page.getByTestId('new-ticket')
  await expect(form.getByTestId('new-state')).toHaveValue('in-progress')
  await expect(form.getByTestId('new-state').locator('option:checked')).toHaveText('In progress')
  await expect(form.getByText('Made in Backlog, then moved to Ready, then In progress.')).toBeVisible()
  // Ready needs a goal, so the goal is asked for, not optional.
  await form.getByLabel('Title').fill('Receipts: show the gift card last')
  await form.getByRole('button', { name: 'Create ticket' }).click()
  await expect(page).toHaveURL(/\/w\/PA\/new\?state=in-progress$/)
  await expect(form.getByText('Required.')).toBeVisible()
  await form.getByTestId('new-goal').fill('The receipt lists the gift card last.')
  await form.getByRole('button', { name: 'Create ticket' }).click()
  await expect(page.getByTestId('ticket-page')).toBeVisible()
  const t = new URL(page.url()).pathname.split('/').pop()!
  await expect(page.getByTestId('toast').filter({ hasText: `${t} created in In progress.` })).toBeVisible()
  expect(want(await lead.web.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get').ticket.state).toBe('in-progress')

  // Choosing another state on the form asks for that state's fields too.
  await page.goto('/w/PA/new?state=in-review')
  await expect(form.getByTestId('new-state')).toHaveValue('in-review')
  // In-review's fields, asked for and open, not optional.
  await expect(page.getByTestId('new-ticket-fields')).toContainText('Head revision')
  await expect(page.getByTestId('new-ticket-fields')).toContainText('Verification')
  await expect(page.getByTestId('new-ticket-fields')).not.toContainText('(optional)')
  await form.getByTestId('new-state').selectOption('backlog')
  await expect(form.getByText('Made in Backlog, then moved')).toHaveCount(0)
  await expect(form.getByText('Goal (optional)', { exact: true })).toBeVisible()
})

test('a refused move on the way leaves the ticket where it reached, with the refusal shown @desktop', async ({ leadPage: page, lead }) => {
  // Ready at its WIP limit: the move into it is refused.
  const inReady = want(await lead.web.call('GET', '/v1/workspaces/PA/board'), 200, 'board.get').columns.find((c: { state: string }) => c.state === 'ready').count
  const cfg = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: cfg.config_version, config: { ...cfg.config, columns: { ...(cfg.config.columns ?? {}), ready: { wip: inReady } } } }), 200, 'config.change')

  await page.goto('/w/PA/new?state=in-progress')
  const form = page.getByTestId('new-ticket')
  await form.getByLabel('Title').fill('Receipts: list the tax line')
  await form.getByTestId('new-goal').fill('The receipt lists the tax line.')
  await form.getByRole('button', { name: 'Create ticket' }).click()
  await expect(page.getByTestId('ticket-page')).toBeVisible()
  const t = new URL(page.url()).pathname.split('/').pop()!
  await expect(page.getByTestId('toast').filter({ hasText: `${t} was created in Backlog. The move to Ready was refused:` })).toBeVisible()
  expect(want(await lead.web.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get').ticket.state).toBe('backlog')
})

test('"…" on a finished column hides its cards for this viewer, counted, until Show @desktop', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Receipts: a layout nobody asked for')
  const open = await newTicket(lead.web, 'Receipts: the totals line')
  want(await move(lead.web, t, 'wont-fix', { fields: { wont_fix_reason: 'Not doing' } }), 200, 'to wont-fix')
  await page.goto('/w/PA/board')
  await boardReady(page)
  await expect(card(page, t)).toBeVisible()
  // A finished card draws no priority, as board.html's done column draws them;
  // an open card draws its bars.
  await expect(card(page, t).locator('[data-level]')).toHaveCount(0)
  await expect(card(page, open).locator('[data-level]')).toBeVisible()
  const more = head(page, 'wont-fix').getByRole('button', { name: "More for Won't fix" })
  await more.click()
  await expect(more).toHaveAttribute('aria-expanded', 'true')
  await page.getByRole('button', { name: "Hide the cards in Won't fix" }).click()
  await expect(card(page, t)).toHaveCount(0)
  await expect(column(page, 'wont-fix').getByTestId('column-hidden')).toContainText('1 card hidden')
  // The head still counts the column's cards.
  await expect(head(page, 'wont-fix').getByTestId('column-count')).toHaveText('1')
  await expect(more).toBeFocused()

  // Kept for this viewer across a reload; Show brings the cards back.
  await page.reload()
  await boardReady(page)
  await expect(card(page, t)).toHaveCount(0)
  await column(page, 'wont-fix').getByRole('button', { name: "Show the cards in Won't fix" }).click()
  await expect(card(page, t)).toBeVisible()
  await expect(column(page, 'wont-fix').getByTestId('column-hidden')).toHaveCount(0)
})

test('a viewer is offered no "+" and no New ticket row', async ({ page, context, lead, baton }) => {
  const dev = await humanOn(lead.web, 'PA', 'dev-1', 'viewer')
  await context.addCookies([dev.browserCookie(baton.url)])
  await page.goto('/w/PA/board')
  await boardReady(page)
  await expect(page.getByTestId('column-add')).toHaveCount(0)
  await expect(page.getByTestId('column-add-row')).toHaveCount(0)
})

test('Filter cards and Filter narrow the board, kept in the address; the heads still count every card @desktop', async ({ leadPage: page, lead }) => {
  const board = want(await lead.web.call('GET', '/v1/workspaces/PA/board'), 200, 'board.get')
  const all = (board.columns as { cards?: { key: string; title: string; labels?: string[] }[] }[]).flatMap((c) => c.cards ?? [])
  const checkout = all.filter((c) => (c.labels ?? []).includes('checkout'))
  const backlogCount = board.columns.find((c: { state: string }) => c.state === 'backlog').count
  expect(checkout.length).toBeGreaterThan(0)
  expect(checkout.length).toBeLessThan(all.length)
  await page.goto('/w/PA/board')
  await boardReady(page)

  // The toolbar in board.html's order: Filter cards, Filter, Lanes, New ticket.
  const xs = await Promise.all(
    [page.getByRole('searchbox', { name: 'Filter cards' }), page.getByTestId('board-filter'), page.getByRole('combobox', { name: 'Lanes', exact: true }), page.getByTestId('board-toolbar').getByRole('link', { name: 'New ticket' })].map(async (l) => (await l.boundingBox())!.x),
  )
  expect([...xs].sort((a, b) => a - b)).toEqual(xs)

  // Filter: a label chosen keeps only its cards, and says how many.
  const filter = page.getByTestId('board-filter')
  await expect(filter).toHaveAccessibleName('Filter')
  await filter.click()
  await expect(filter).toHaveAttribute('aria-expanded', 'true')
  await page.getByTestId('board-filter-panel').getByRole('checkbox', { name: 'checkout' }).check()
  await expect(page).toHaveURL(/[?&]label=checkout/)
  await expect(page.getByTestId('card')).toHaveCount(checkout.length)
  // How many match is said in the page's live region; the title row draws no count (board-3.html).
  await expect(page.getByTestId('board-live')).toContainText(`${checkout.length} of ${all.length} cards`)
  await expect(page.getByTestId('board-matching')).toHaveCount(0)
  // With a filter on, the title row stays one line: New ticket stays beside the heading, and Clear is in the filter bar.
  const head = (await page.getByRole('heading', { name: 'Board', level: 1 }).boundingBox())!
  const newT = (await page.getByTestId('board-toolbar').getByRole('link', { name: 'New ticket' }).boundingBox())!
  expect(Math.abs(newT.y + newT.height / 2 - (head.y + head.height / 2))).toBeLessThan(8)
  await expect(page.getByTestId('board-filterbar').getByTestId('board-clear')).toBeVisible()
  await expect(page.locator('[data-testid="column-head"][data-state="backlog"] [data-testid="column-count"]')).toHaveText(String(backlogCount))
  await page.keyboard.press('Escape')
  await expect(filter).toHaveAttribute('aria-expanded', 'false')
  await expect(filter).toBeFocused()
  // How many filters are on, drawn as a count and said in words (board-states.html).
  await expect(filter).toHaveAccessibleName('Filter, 1 on')
  await expect(filter).toContainText('1')

  // Filter cards: every word typed must be found.
  const one = checkout[0]
  const word = one.title.split(/\s+/).find((w) => w.length > 4)!
  await page.getByRole('searchbox', { name: 'Filter cards' }).fill(`${one.key} ${word}`)
  await expect(page.getByTestId('card')).toHaveCount(1)
  await expect(card(page, one.key)).toBeVisible()
  await expect(page).toHaveURL(new RegExp(`[?&]q=${encodeURIComponent(one.key)}`))

  // The address keeps it: a reload shows the same.
  await page.reload()
  await boardReady(page)
  await expect(page.getByRole('searchbox', { name: 'Filter cards' })).toHaveValue(`${one.key} ${word}`)
  await expect(page.getByTestId('card')).toHaveCount(1)

  // Clear shows every card again.
  await page.getByTestId('board-clear').click()
  await expect(page.getByTestId('card')).toHaveCount(all.length)
  await expect(page).toHaveURL(/\/w\/PA\/board$/)
})

test('on a phone, the controls have a row of their own under the title, and Filter opens across it @phone', async ({ leadPage: page }) => {
  await page.goto('/w/PA/board')
  await boardReady(page)
  const title = (await page.getByRole('heading', { name: 'Board', exact: true }).boundingBox())!
  const create = (await page.getByTestId('board-toolbar').getByRole('link', { name: 'New ticket' }).boundingBox())!
  expect(Math.abs(create.y + create.height / 2 - (title.y + title.height / 2))).toBeLessThan(12)
  await page.getByTestId('board-filter').click()
  const panel = (await page.getByTestId('board-filter-panel').boundingBox())!
  expect(panel.x).toBeGreaterThanOrEqual(0)
  expect(panel.x + panel.width).toBeLessThanOrEqual(390)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
})

test('on a phone, lanes by assignee keep a 40-character handle on screen: it wraps, its counts follow it, and nothing scrolls sideways @phone', async ({ leadPage: page, lead }) => {
  const handle = 'checkout-implementation-agent-eu-west-01'
  expect(handle).toHaveLength(40)
  want(await lead.web.call('POST', '/v1/agents', { handle }), 201, 'agent.create')
  want(await lead.web.call('POST', '/v1/workspaces/PA/members', { handle, access: 'agent', roles: ['implementer'] }), 201, 'member.add')
  const t = (await lead.web.call('GET', '/v1/tickets/PA-1')).body.ticket
  want(await lead.web.call('PATCH', '/v1/tickets/PA-1', { expected_version: t.version, assignees: [handle] }), 200, 'ticket.update')

  await page.goto('/w/PA/board')
  await boardReady(page)
  await page.getByLabel('Lanes', { exact: true }).selectOption('assignee')
  const head = page.getByTestId('lane-head').filter({ hasText: handle })
  await expect(head).toBeVisible()
  const width = await page.evaluate(() => document.documentElement.clientWidth)
  expect(await page.evaluate(() => document.documentElement.scrollWidth), 'nothing scrolls sideways').toBe(width)
  await expect(head.getByTestId('lane-count')).toHaveText(/here · 1 in all$/)
  // The handle wraps inside the screen, and its counts end on it.
  for (const part of [head, head.locator('b'), head.getByTestId('lane-count')]) {
    const b = (await part.boundingBox())!
    expect(b.x + b.width).toBeLessThanOrEqual(width)
  }
})
