// Playwright test 6 (plan section 9): phone: state tabs, Move, a dialog that
// fits. Below 700 CSS pixels the board shows one column under a strip of
// state tabs with counts, a Move button replaces dragging, a short dialog
// rises as a sheet and a form fills the screen, admin tables become stacked cards, and tap targets are at least
// 44 pixels. It runs only in the 390x844 touch project.
import type { Locator, Page } from '@playwright/test'
import { boardReady, card, column, expect, test } from './support/fixtures'

async function height(l: Locator): Promise<number> {
  return (await l.boundingBox())?.height ?? 0
}

/** Whether the page scrolls sideways. */
const scrollsSideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)

test.describe('@phone', () => {
  test('state tabs, the Move button and dialogs that fill the screen', async ({ leadPage: page, lead }) => {
    const board = (await lead.web.call('GET', '/v1/workspaces/PA/board')).body
    const keys = (st: string): string[] => board.columns.find((c: { state: string }) => c.state === st).cards.map((c: { key: string }) => c.key)
    const [first] = keys('backlog')
    const [working] = keys('in-progress')

    await page.goto('/w/PA/board')
    await boardReady(page)
    const tabs = page.getByRole('tablist', { name: 'States' })
    await expect(tabs.getByRole('tab')).toHaveCount(9)
    await expect(tabs.getByRole('tab', { selected: true })).toHaveText(/^backlog\s*2$/)
    await expect(page.getByTestId('column-head')).toHaveCount(1)
    expect(await scrollsSideways(page)).toBe(false)

    // Cards are full width and do not drag; each has a Move button of at least 44 pixels.
    const c = card(page, first)
    await expect(c).toHaveAttribute('draggable', 'false')
    const move = c.getByRole('button', { name: `Move ${first}` })
    expect(await height(move)).toBeGreaterThanOrEqual(44)
    expect(await height(tabs.getByRole('tab').first())).toBeGreaterThanOrEqual(44)
    const cardBox = await c.boundingBox()
    expect(cardBox!.width).toBeGreaterThan(390 - 2 * 24)

    // Another tab shows another column.
    await tabs.getByRole('tab', { name: /^ready\s*\d+$/ }).tap()
    await expect(page.getByTestId('column-head')).toHaveAttribute('data-state', 'ready')
    await tabs.getByRole('tab', { name: /^backlog\s*\d+$/ }).tap()

    // Move: the picker rises from the bottom as a sheet, full width, the
    // board still in view above it (round 1, R1-12); a tap moves the card,
    // and the counts follow.
    await move.tap()
    const picker = page.getByRole('dialog', { name: `Move ${first}` })
    await expect(picker).toBeVisible()
    const box = await picker.boundingBox()
    expect(box!.width).toBeGreaterThanOrEqual(389)
    expect(box!.y + box!.height).toBeGreaterThanOrEqual(843)
    expect(box!.y).toBeGreaterThan(100)
    await picker.getByRole('button', { name: /Move to ready/ }).tap()
    await expect(picker).toBeHidden()
    await expect(column(page, 'backlog').locator(`[data-key="${first}"]`)).toHaveCount(0)
    await expect(tabs.getByRole('tab', { name: /^backlog\s*\d+$/ })).toHaveText(/^backlog\s*1$/)
    await expect(tabs.getByRole('tab', { name: /^ready\s*\d+$/ })).toHaveText(/^ready\s*2$/)

    // The missing-fields dialog fits too: no sideways scrolling inside it.
    await tabs.getByRole('tab', { name: /^in-progress\s*\d+/ }).tap()
    await card(page, working).getByRole('button', { name: `Move ${working}` }).tap()
    await page.getByRole('dialog', { name: `Move ${working}` }).getByRole('button', { name: /Move to in-review/ }).tap()
    const fields = page.getByRole('dialog', { name: `Move ${working} to in-review` })
    await expect(fields.getByTestId('missing-fields')).toBeVisible()
    const fits = await fields.evaluate((d) => Array.from(d.querySelectorAll<HTMLElement>('*')).every((e) => e.scrollWidth <= e.clientWidth + 1 || getComputedStyle(e).overflowX === 'hidden'))
    expect(fits).toBe(true)
    const fb = await fields.boundingBox()
    expect(fb!.width).toBeGreaterThanOrEqual(389)
    await fields.getByLabel('Head revision').fill('0123abcd')
    await fields.getByLabel('Check, row 1').fill('unit tests')
    await fields.getByLabel('Result, row 1').fill('pass')
    await fields.getByLabel('Evidence, row 1').fill('all green')
    await fields.getByRole('button', { name: 'Move to in-review' }).tap()
    await expect(fields).toBeHidden()
    expect((await lead.web.call('GET', `/v1/tickets/${working}`)).body.ticket.state).toBe('in-review')

    // Admin tables become stacked cards: nothing scrolls sideways (Team, ruling R102).
    await page.goto('/team?ws=PA')
    // The page's name is its heading; its scope, PA, is the line under it (round 1, R1-10).
    await expect(page.getByRole('heading', { name: 'Team', exact: true })).toBeVisible()
    await expect(page.getByTestId('page-sub')).toContainText('PA · Project A')
    expect(await scrollsSideways(page)).toBe(false)
    // A row's chevron, and its opened row's Edit, are 44-pixel targets.
    const toggle = page.locator('[data-testid="team-row"][data-row="lead"]').getByTestId('team-row-toggle')
    expect(await height(toggle)).toBeGreaterThanOrEqual(44)
    await toggle.tap()
    const editBox = await page.getByRole('button', { name: 'Edit lead in PA' }).boundingBox()
    expect(editBox!.height).toBeGreaterThanOrEqual(44)
    expect(await scrollsSideways(page)).toBe(false)
  })
})
