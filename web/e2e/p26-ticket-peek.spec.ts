// Playwright test p26 (the owner's report 3 of 3, 2026-10-17; finding F2):
// a ticket opens in place from the board. The owner: "When I click on a
// ticket on the board it moves me to a different, ticket dedicated page. I'd
// expect/hope it'll open a frame in the same page ... It's extra annoying
// because when I press back it then loses my board scrolling and
// everything". Each runs on the desktop and the phone, in both themes where
// the look matters; the keyboard and new-tab cases on the desktop; the first
// and the round trip in WebKit too.
//
// - A click on a card, or Enter on it, opens the ticket in a side panel over
//   the board (a full-height sheet on a phone), addressed as ?peek=KEY; the
//   board stays where it was under it. Esc, × , a click beside it and Back
//   close it, with the board's scroll as it was and focus on the card.
// - The panel is an overview with the common actions: Move (with its
//   fields and refusals), Edit summary, Assign… and Add a note, each
//   updating the card in place; and the approval call (report F4).
// - The key links to the full page; Cmd-, Ctrl- and middle clicks on a card
//   open the full page in a new tab; Back from the full page finds the
//   board's scroll as it was.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { want, type WebClient } from './support/api'
import { boardReady, card, column, expect, showColumn, test } from './support/fixtures'
import { newTicket, scrollsSideways, setLook } from './support/ticket'

const onPhone = () => test.info().project.name === 'phone'

/**
 * Fills ready, the board's second column, so the page scrolls down, as a
 * real board's does; scrolled sideways by less than a column, ready is
 * still wholly in view. The keys.
 */
async function crowd(lead: { web: WebClient }, n = 12): Promise<string[]> {
  const keys: string[] = []
  for (let i = 0; i < n; i++) {
    const k = await newTicket(lead.web, `Peek: ready item ${i + 1} of a long column`, { goal: `Item ${i + 1} reads well in place.` })
    const v = want(await lead.web.call('GET', `/v1/tickets/${k}`), 200, 'ticket.get').ticket.version
    want(await lead.web.call('POST', `/v1/tickets/${k}/transition`, { expected_version: v, to: 'ready' }), 200, 'ticket.transition')
    keys.push(k)
  }
  return keys
}

/** The board's place: its sideways scroll and the page's. */
async function place(page: Page): Promise<{ x: number; y: number }> {
  return page.evaluate(() => ({ x: Math.round(document.querySelector<HTMLElement>('[data-testid="board"]')!.scrollLeft), y: Math.round(window.scrollY) }))
}

/** Scrolls the board sideways (where it can) and the page down, and reads where they came to rest. */
async function scrollBoard(page: Page, x: number, y: number): Promise<{ x: number; y: number }> {
  await page.evaluate(
    ([bx, by]) => {
      document.querySelector<HTMLElement>('[data-testid="board"]')!.scrollLeft = bx
      window.scrollTo({ left: 0, top: by, behavior: 'instant' })
    },
    [x, y],
  )
  const p = await place(page)
  if (!onPhone()) expect(p.x, 'the board scrolls sideways').toBeGreaterThan(0)
  expect(p.y, 'the page scrolls down').toBeGreaterThan(0)
  return p
}

/** A card wholly in view, clear of the app bar: a click on it scrolls nothing. */
async function cardInView(page: Page): Promise<string> {
  const key = await page.evaluate(() => {
    const board = document.querySelector<HTMLElement>('[data-testid="board"]')!.getBoundingClientRect()
    for (const c of Array.from(document.querySelectorAll<HTMLElement>('[data-testid="card"]'))) {
      const r = c.getBoundingClientRect()
      if (r.left >= board.left - 1 && r.right <= board.right + 1 && r.top >= 120 && r.bottom <= window.innerHeight - 40) return c.dataset.key
    }
    return undefined
  })
  expect(key, 'a card is wholly in view').toBeTruthy()
  return key!
}

const peek = (page: Page) => page.getByTestId('ticket-peek')

/** The panel's visible primary buttons, by their words (R92: one per view). */
async function primaries(page: Page): Promise<string[]> {
  return peek(page)
    .locator('button[data-variant="primary"]')
    .evaluateAll((bs) => bs.filter((b) => (b as HTMLElement).checkVisibility()).map((b) => (b.textContent ?? '').replace(/\s+/g, ' ').trim()))
}

for (const theme of ['dark', 'light'] as const) {
  test(`F2: a click opens the ticket in place, and Esc, ×, a click beside it and Back close it with the board as it was (${theme}) @webkit`, async ({ leadPage: page, lead }) => {
    test.setTimeout(90_000)
    await crowd(lead)
    await setLook(lead, theme, { page, path: '/w/PA/board' })
    await boardReady(page)
    await showColumn(page, 'ready')
    const at = await scrollBoard(page, 160, 420)
    const key = await cardInView(page)
    const title = (await card(page, key).locator('[data-card-link]').textContent())!.trim()

    // A click opens it in place: the panel, named by the ticket's title,
    // its key a link above it (board-peek.html); the address names it; the
    // board has not moved.
    await card(page, key).locator('[data-card-link]').click()
    await expect(peek(page)).toBeVisible()
    await expect(page.getByRole('dialog', { name: title, exact: true })).toBeVisible()
    await expect(peek(page).getByTestId('peek-key')).toHaveText(key)
    await expect(page).toHaveURL(new RegExp(`/w/PA/board\\?peek=${key}$`))
    await expect(peek(page).getByTestId('ticket-state')).toHaveText('ready')
    await expect(peek(page).getByTestId('summary-goal')).toContainText('reads well in place')
    await expect(peek(page).getByTestId('peek-latest')).toBeVisible()
    expect(await place(page), 'the board stays where it was under the panel').toEqual(at)
    await expect(page.getByTestId('board')).toBeVisible()
    expect(await primaries(page), 'Move is the panel\'s one primary action').toEqual([expect.stringMatching(/^Move/)])

    // Sized for an overview at the right, the board in view beside it; a
    // full-height sheet on a phone. Nothing in it scrolls sideways.
    const box = (await peek(page).boundingBox())!
    const vp = page.viewportSize()!
    expect(Math.round(box.height)).toBe(vp.height)
    expect(Math.round(box.y)).toBe(0)
    if (onPhone()) {
      expect(Math.round(box.width)).toBe(vp.width)
    } else {
      expect(box.width).toBeLessThanOrEqual(500)
      expect(Math.round(box.x + box.width)).toBe(vp.width)
    }
    expect(await peek(page).getByTestId('peek-body').evaluate((b) => b.scrollWidth <= b.clientWidth + 1)).toBe(true)
    expect(await scrollsSideways(page)).toBe(false)

    // Esc closes it: the board's address, its place, and focus on the card.
    await page.keyboard.press('Escape')
    await expect(peek(page)).toBeHidden()
    await expect(page).toHaveURL(/\/w\/PA\/board$/)
    expect(await place(page)).toEqual(at)
    await expect(page.locator(`[data-card-link="${key}"]`)).toBeFocused()

    // ×, then Back.
    await card(page, key).locator('[data-card-link]').click()
    await expect(peek(page)).toBeVisible()
    await peek(page).getByRole('button', { name: 'Close' }).click()
    await expect(peek(page)).toBeHidden()
    await expect(page).toHaveURL(/\/w\/PA\/board$/)
    expect(await place(page)).toEqual(at)

    await card(page, key).locator('[data-card-link]').click()
    await expect(peek(page)).toBeVisible()
    await page.goBack()
    await expect(peek(page)).toBeHidden()
    await expect(page).toHaveURL(/\/w\/PA\/board$/)
    expect(await place(page), 'Back from the panel: the board as it was').toEqual(at)
    await expect(page.locator(`[data-card-link="${key}"]`)).toBeFocused()

    // On the desktop, a click on the board beside the panel closes it too.
    if (!onPhone()) {
      await card(page, key).locator('[data-card-link]').click()
      await expect(peek(page)).toBeVisible()
      await page.mouse.click(40, vp.height - 40)
      await expect(peek(page)).toBeHidden()
      await expect(page).toHaveURL(/\/w\/PA\/board$/)
      expect(await place(page)).toEqual(at)
    }
  })
}

test('F2: Enter on a focused card opens it in place; Esc closes it and focus is back on the card @desktop @webkit', async ({ leadPage: page, browserName }) => {
  await page.goto('/w/PA/board')
  await boardReady(page)
  // j moves to a card, as a keyboard user does; Enter opens it in place.
  await page.keyboard.press('j')
  const key = await page.evaluate(() => (document.activeElement as HTMLElement | null)?.dataset.cardLink)
  expect(key).toBeTruthy()
  await page.keyboard.press('Enter')
  await expect(peek(page)).toBeVisible()
  await expect(page).toHaveURL(new RegExp(`\\?peek=${key}$`))
  // It opens on its title, which draws no ring. The key's link sits above
  // the title and Close after it, as board-peek.html draws its head: Tab
  // reaches Close, and Shift-Tab from there the key's link. WebKit's Tab
  // moves only among fields unless the person turns keyboard navigation on;
  // Option-Tab, Safari's key for every item, walks the same order.
  const tab = browserName === 'webkit' ? 'Alt+Tab' : 'Tab'
  await expect(peek(page).getByRole('heading', { level: 2 }).first()).toBeFocused()
  await page.keyboard.press(tab)
  await expect(peek(page).getByRole('button', { name: 'Close' })).toBeFocused()
  await page.keyboard.press(`Shift+${tab}`)
  await expect(peek(page).getByTestId('peek-key')).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(peek(page)).toBeHidden()
  await expect(page.locator(`[data-card-link="${key}"]`)).toBeFocused()
  // The panel passes axe, with the board under it.
  await page.keyboard.press('Enter')
  await expect(peek(page)).toBeVisible()
  await expect(peek(page).getByTestId('peek-latest').getByTestId('peek-entry').or(peek(page).getByTestId('peek-latest').getByText('No entries yet.')).first()).toBeVisible()
  const r = await new AxeBuilder({ page }).include('[data-testid="ticket-peek"]').analyze()
  expect(r.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join('; ')}`)).toEqual([])
})

for (const theme of ['dark', 'light'] as const) {
  test(`F2: the panel's actions update the card in place: Move with the fields it needs, Assign…, Edit summary and Add a note (${theme})`, async ({ leadPage: page, lead }) => {
    test.setTimeout(90_000)
    // A ticket with no goal: its move to ready asks for one (the workflow's
    // required summary.goal), in the move's own dialog, as on the full page.
    const key = await newTicket(lead.web, 'Peek: act on me in place')
    await setLook(lead, theme, { page, path: '/w/PA/board' })
    await boardReady(page)
    await showColumn(page, 'backlog')
    await card(page, key).locator('[data-card-link]').click()
    await expect(peek(page)).toBeVisible()

    await peek(page).getByTestId('peek-move').click()
    const picker = page.getByRole('dialog', { name: `Move ${key}` })
    await picker.getByRole('button', { name: /Move to ready/ }).click()
    const fields = page.getByRole('dialog', { name: `Move ${key} to ready` })
    const goal = fields.getByRole('textbox', { name: /goal/i })
    await expect(goal).toBeVisible()
    await goal.fill('Every common action works from the board.')
    await fields.getByRole('button', { name: 'Move to ready' }).click()
    await expect(fields).toBeHidden()
    await expect(peek(page).getByTestId('ticket-state')).toHaveText('ready')
    await expect(peek(page).getByTestId('summary-goal')).toContainText('Every common action works from the board.')
    // The card is in its new column at once, not held behind "n updates".
    if (onPhone()) await expect(card(page, key)).toHaveCount(0)
    else await expect(column(page, 'ready').locator(`[data-key="${key}"]`)).toBeAttached()
    await expect(page.getByTestId('updates')).toHaveCount(0)
    await expect(peek(page)).toBeVisible()

    // Assign…: lead, saved; the card's foot says so at once.
    await peek(page).getByTestId('peek-assign').click()
    const assign = page.getByTestId('assign-form')
    await assign.getByTestId('picker-open').click()
    await assign.locator('[role="option"][data-value="lead"]').click()
    await page.keyboard.press('Escape')
    await assign.getByTestId('assign-save').click()
    await expect(assign).toBeHidden()
    await expect(peek(page).getByTestId('header-assignees')).toContainText('lead')
    if (!onPhone()) await expect(card(page, key).getByTestId('card-assignees')).toContainText('lead')
    expect(want(await lead.web.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket.assignees).toEqual(['lead'])

    // Edit summary: in place in the panel; Esc in it cancels the edit, not the panel.
    await peek(page).getByTestId('peek-edit-summary').click()
    const editor = peek(page).getByTestId('summary-editor')
    await expect(editor).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(editor).toBeHidden()
    await expect(peek(page)).toBeVisible()
    await peek(page).getByTestId('peek-edit-summary').click()
    const status = editor.getByLabel('Status', { exact: true })
    await status.fill('Branch cut; the panel works.')
    await editor.getByRole('button', { name: /^Save/ }).click()
    await expect(editor).toBeHidden()
    await expect(peek(page).getByTestId('summary-status')).toContainText('Branch cut; the panel works.')

    // Add a note: the composer under the latest entries; the note shows there.
    await peek(page).getByTestId('peek-add-note').click()
    const body = peek(page).getByTestId('composer-inline').locator('textarea[name="body"]')
    await expect(body).toBeFocused()
    // Every tool of the composer's toolbar can be reached in the panel's
    // width: the first starts inside the row, and scrolled to its end the
    // last is whole (the screens showed Bold cut off at the row's start).
    const reach = await peek(page)
      .getByTestId('composer-inline')
      .getByTestId('md-toolbar')
      .evaluate((bar) => {
        const box = bar.getBoundingClientRect()
        const tools = Array.from(bar.querySelectorAll('button'))
        const first = Math.round(tools[0].getBoundingClientRect().left - box.left)
        bar.scrollLeft = bar.scrollWidth
        const last = Math.round(box.right - tools[tools.length - 1].getBoundingClientRect().right)
        bar.scrollLeft = 0
        return { first, last, tools: tools.length }
      })
    // Ten marks and Image; on a phone, bold, the list, the link, Image and More formatting (slice 4).
    expect(reach.tools).toBe(test.info().project.name === 'phone' ? 5 : 11)
    expect(reach.first, 'the first tool starts inside the toolbar').toBeGreaterThanOrEqual(0)
    expect(reach.last, 'scrolled to its end, the last tool is whole').toBeGreaterThanOrEqual(0)
    await body.fill('Moved and assigned from the board.')
    // Typed text is not lost to a stray Esc: the panel asks first.
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('dialog-discard')).toBeVisible()
    await page.getByTestId('dialog-keep-editing').click()
    await expect(peek(page)).toBeVisible()
    await peek(page).getByTestId('composer-add').click()
    await expect(peek(page).getByTestId('peek-entry').last()).toContainText('Moved and assigned from the board.')
    expect(await scrollsSideways(page)).toBe(false)

    // Closed, the card shows all of it in its column.
    await peek(page).getByRole('button', { name: 'Close' }).click()
    await expect(peek(page)).toBeHidden()
    await showColumn(page, 'ready')
    await expect(card(page, key).getByTestId('card-assignees')).toContainText('lead')
  })
}

for (const theme of ['dark', 'light'] as const) {
  test(`F2: the key opens the full page, and Back finds the panel and the board's scroll as they were (${theme}) @webkit`, async ({ leadPage: page, lead }) => {
    test.setTimeout(90_000)
    await crowd(lead)
    await setLook(lead, theme, { page, path: '/w/PA/board' })
    await boardReady(page)
    await showColumn(page, 'ready')
    const at = await scrollBoard(page, 160, 420)
    const key = await cardInView(page)
    await card(page, key).locator('[data-card-link]').click()
    await expect(peek(page)).toBeVisible()

    // The key is the way to the full page, which opens at its top.
    await expect(peek(page).getByTestId('peek-key')).toHaveAttribute('href', `/t/${key}`)
    await peek(page).getByTestId('peek-key').click()
    await expect(page).toHaveURL(new RegExp(`/t/${key}$`))
    await expect(page.getByTestId('ticket-page')).toBeVisible()
    expect(await page.evaluate(() => window.scrollY)).toBe(0)

    // Back: the board, the panel open again, the board's scroll restored.
    await page.goBack()
    await expect(peek(page)).toBeVisible()
    await expect(page).toHaveURL(new RegExp(`/w/PA/board\\?peek=${key}$`))
    await boardReady(page)
    await expect.poll(() => place(page)).toEqual(at)
    // Closing the panel goes back to the board as it was.
    await page.keyboard.press('Escape')
    await expect(peek(page)).toBeHidden()
    await expect(page).toHaveURL(/\/w\/PA\/board$/)
    expect(await place(page)).toEqual(at)
    await expect(page.locator(`[data-card-link="${key}"]`)).toBeFocused()

    // A full page reached another way (its address) and Back: the same.
    await page.goto(`/t/${key}`)
    await expect(page.getByTestId('ticket-page')).toBeVisible()
    await page.goBack()
    await boardReady(page)
    await expect.poll(() => place(page)).toEqual(at)
  })
}

test('F2: a Cmd-, Ctrl- or middle click on a card opens the full page in a new tab, and the board stays as it was @desktop', async ({ leadPage: page, context }) => {
  await page.goto('/w/PA/board')
  await boardReady(page)
  const key = await cardInView(page)
  const link = card(page, key).locator('[data-card-link]')
  await expect(link).toHaveAttribute('href', `/t/${key}`)
  for (const how of [{ modifiers: ['ControlOrMeta' as const] }, { button: 'middle' as const }]) {
    const [tab] = await Promise.all([context.waitForEvent('page'), link.click(how)])
    // A new tab starts on about:blank and may load it before the link's page.
    await tab.waitForURL((u) => u.pathname === `/t/${key}`)
    await tab.close()
    await expect(peek(page)).toHaveCount(0)
    await expect(page).toHaveURL(/\/w\/PA\/board$/)
  }
})

for (const theme of ['dark', 'light'] as const) {
  test(`F2: the panel carries the approval call, Review and approve its one primary action, which opens the review step in the panel's place (${theme})`, async ({ leadPage: page, lead }) => {
    const board = (await lead.web.call('GET', '/v1/workspaces/PA/board')).body
    const key: string = board.columns.find((c: { state: string }) => c.state === 'awaiting-approval').cards[0].key
    await setLook(lead, theme, { page, path: '/w/PA/board' })
    await boardReady(page)
    await showColumn(page, 'awaiting-approval')
    await card(page, key).locator('[data-card-link]').click()
    await expect(peek(page)).toBeVisible()

    const call = peek(page).getByTestId('approval-call')
    await expect(call.getByRole('heading', { name: 'Waiting for your approval' })).toBeVisible()
    await expect(call.getByTestId('approval-review')).toHaveText('Review and approve')
    expect(await primaries(page), "Review and approve is the panel's one primary action; Move steps back").toEqual(['Review and approve'])
    await expect(peek(page).getByTestId('peek-move')).toHaveAttribute('data-variant', 'secondary')
    // The call stacks in the panel's width: nothing beside the text squeezes it.
    const text = (await call.getByRole('heading', { name: 'Waiting for your approval' }).boundingBox())!
    const primary = (await call.getByTestId('approval-review').boundingBox())!
    expect(primary.y).toBeGreaterThan(text.y + text.height - 1)
    // Under the summary, the ticket page's Waits (DC-G2).
    await expect(peek(page).getByTestId('waits-block')).toBeVisible()

    // Review and approve: the review step in the panel's place, at its
    // width, sending nothing; Esc goes back to the panel, on Review and approve.
    const box = (await peek(page).boundingBox())!
    await call.getByTestId('approval-review').click()
    const sheet = page.getByTestId('review-sheet')
    await expect(sheet).toBeVisible()
    await expect(peek(page)).toHaveCount(0)
    const sb = (await sheet.boundingBox())!
    expect(Math.abs(sb.width - box.width)).toBeLessThan(2)
    expect(want(await lead.web.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket.state).toBe('awaiting-approval')
    await page.keyboard.press('Escape')
    await expect(peek(page)).toBeVisible()
    await expect(peek(page).getByTestId('approval-review')).toBeFocused()

    // Approve, from the step: the move by the web session; the card leaves the column at once.
    await peek(page).getByTestId('approval-review').click()
    await sheet.getByTestId('review-approve').click()
    await expect(sheet.getByTestId('review-done')).toContainText(`Approved · ${key} moved to approved.`)
    if (onPhone()) await expect(card(page, key)).toHaveCount(0)
    else await expect(column(page, 'approved').locator(`[data-key="${key}"]`)).toBeAttached()
    const after = want(await lead.web.call('GET', `/v1/tickets/${key}`, undefined, { full: true }), 200, 'ticket.get').ticket
    expect(after.state).toBe('approved')
    expect(after.changed.by).toMatchObject({ handle: 'lead', credential: 'web_session' })
  })
}

test('F2: a shared link opens the board with the panel; closing it stays on the board, and Back does not reopen it', async ({ leadPage: page, lead }) => {
  const key = await newTicket(lead.web, 'Peek: shared by link', { goal: 'A link opens the board with it.' })
  await page.goto('/w/PA/board')
  await boardReady(page)
  await page.goto(`/w/PA/board?peek=${key}`)
  await expect(peek(page)).toBeVisible()
  await expect(peek(page).getByTestId('peek-title')).toHaveText('Peek: shared by link')
  await expect(page.getByTestId('board')).toBeVisible()
  await peek(page).getByRole('button', { name: 'Close' }).click()
  await expect(peek(page)).toBeHidden()
  await expect(page).toHaveURL(/\/w\/PA\/board$/)
  await page.goBack()
  await expect(page).toHaveURL(/\/w\/PA\/board$/)
  await expect(peek(page)).toHaveCount(0)
})
