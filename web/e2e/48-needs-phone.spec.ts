// Playwright test 48 (slice 2c plan, sections 0, 6 and 7; needs-phone.html):
// on a phone the count is in the bar at once, without opening a menu, its
// own 44-pixel control before Menu, and Decide is Menu's first page; the
// page's title carries the count on a board, a ticket and Team, and none
// while the count is unknown or zero (ui_count_visible). The Dashboard's section
// heads stick under the bar, and the review step fills the screen.
import { expect, test } from './support/fixtures'
import { counts, demoDone, needsWorld } from './support/needs'

test.describe('@phone', () => {
  test('the count is in the bar without opening a menu, and every page’s title carries it', async ({ leadPage: page, lead }) => {
    const total = (await counts(lead.web)).total
    expect(total, 'the demo has a ticket waiting for approval').toBeGreaterThan(0)
    for (const path of ['/w/PA/board', '/t/PA-1', '/team']) {
      await page.goto(path)
      const control = page.getByTestId('phone-needs')
      await expect(control).toBeVisible()
      await expect(control).toHaveAttribute('data-known', 'true')
      await expect(control).toHaveAccessibleName(`Dashboard, ${total}`)
      await expect(control).toContainText(String(total))
      const box = (await control.boundingBox())!
      expect(box.height).toBeGreaterThanOrEqual(44)
      // Before Menu, in the bar.
      const menu = (await page.getByRole('button', { name: 'Menu', exact: true }).boundingBox())!
      expect(box.x + box.width).toBeLessThanOrEqual(menu.x + 1)
      await expect(page).toHaveTitle(new RegExp(`^\\(${total}\\) .+ · Baton$`))
    }
    // Menu: Projects is its first page; the count stays in the bar.
    await page.getByRole('button', { name: 'Menu', exact: true }).click()
    await expect(page.locator('#appbar-nav').getByRole('link').first()).toHaveText('Projects')
    await expect(page.getByTestId('phone-needs')).toBeVisible()
  })

  test('while the count is unknown it reads "–" and the title carries none; at zero, none either', async ({ leadPage: page, lead }) => {
    // Unknown: the counts read does not answer.
    const needsRead = (u: URL) => u.pathname === '/v1/needs'
    await page.route(needsRead, () => new Promise(() => {}))
    await page.goto('/w/PA/board')
    await expect(page.getByTestId('phone-needs')).toHaveAttribute('data-known', 'false')
    await expect(page.getByTestId('phone-needs')).toContainText('–')
    await expect(page).toHaveTitle('PA board · Baton')
    await page.unroute(needsRead)

    // Zero: the demo's review and approvals done, nothing waits.
    await demoDone(lead.web)
    expect((await counts(lead.web)).total).toBe(0)
    await page.goto('/w/PA/board')
    await expect(page.getByTestId('phone-needs')).toHaveAttribute('data-known', 'true')
    await expect(page.getByTestId('phone-needs')).toContainText('0')
    await expect(page).toHaveTitle('PA board · Baton')
    await page.goto('/')
    await expect(page.getByTestId('needs-nothing')).toContainText('Nothing waits on you.')
  })

  test('The Dashboard’s section heads stick under the bar, and the review step fills the screen', async ({ leadPage: page, lead, baton }) => {
    test.setTimeout(90_000)
    const world = await needsWorld(baton, lead)
    await page.goto('/')
    const unblock = page.locator('[data-testid="needs-section"][data-section="unblock"]')
    await unblock.scrollIntoViewIfNeeded()
    await page.mouse.wheel(0, 300)
    const head = unblock.locator('h2')
    const bar = (await page.locator('header').first().boundingBox())!
    await expect.poll(async () => Math.round((await head.boundingBox())!.y)).toBeLessThanOrEqual(Math.round(bar.y + bar.height + 12))
    // Every target is 44 pixels: a row's Close.
    const close = unblock.getByTestId('needs-close').first()
    if (await close.count()) expect((await close.boundingBox())!.height).toBeGreaterThanOrEqual(44)

    await page.goto(`/t/${world.approvals[0]}?review&from=needs`)
    const sheet = page.getByTestId('review-sheet')
    await expect(sheet.getByTestId('review-approve')).toBeVisible()
    const box = (await sheet.boundingBox())!
    expect(box.width).toBeGreaterThanOrEqual(389)
    // The ticket is one tap away, and its workspace named.
    await expect(sheet.getByTestId('review-open-ticket')).toBeVisible()
    await expect(sheet).toContainText('Project A')
  })
})
