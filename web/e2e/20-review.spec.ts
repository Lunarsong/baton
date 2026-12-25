// The independent review of slice 1's UI findings, checked in the browser:
// controls only an admin can use are not shown to others (ux-05), the
// token dialog says what is missing (ux-01), the board's move picker does
// not ask for fields the ticket has (ux-02), an empty board can be scrolled
// by keyboard and passes axe (ux-11, ux-19), and the phone layout's menu,
// toolbar and tables (ux-09, ux-10, ux-17). The slice 1 follow-up's
// screenshot pass added two spacing checks: an empty board's notice stands
// apart from the columns, and a checkbox's sentence starts beside the box.
import AxeBuilder from '@axe-core/playwright'
import { humanOn } from './support/api'
import { boardReady, expect, test } from './support/fixtures'

test('a plain member sees members and connections without the controls only an admin can use', async ({ page, context, lead, baton }) => {
  const dev = await humanOn(lead.web, 'PA', 'dev-1', 'member')
  await context.addCookies([dev.browserCookie(baton.url)])
  await page.goto('/team?ws=PA')
  // The page's name is its heading; its scope, PA, is the line under it (round 1, R1-10).
  await expect(page.getByRole('heading', { name: 'Team', exact: true })).toBeVisible()
  await expect(page.getByTestId('page-sub')).toContainText('PA · Project A')
  await expect(page.getByTestId('members-read-only')).toContainText('Only an admin of PA can add, change or remove members.')
  await expect(page.getByRole('row').filter({ hasText: 'lead' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Invite a person' })).toHaveCount(0)
  // Opened, a member's row shows their workspace, with no Edit or Remove.
  await page.locator('[data-testid="team-row"][data-row="lead"]').getByTestId('team-row-toggle').click()
  await expect(page.locator('[data-testid="team-detail"][data-row="lead"]').getByTestId('team-membership')).toContainText('admin')
  await expect(page.getByRole('button', { name: /^Edit/ })).toHaveCount(0)
  await expect(page.getByRole('button', { name: /^Remove/ })).toHaveCount(0)

  // Agents and their connections (Team, ruling R102): nothing to add for a member.
  await page.goto('/team?ws=PA&chip=agents&open=all')
  await expect(page.getByTestId('team-chips')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Add agent', exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: /to a workspace…$/ })).toHaveCount(0)
  await expect(page.getByRole('button', { name: /^Add a connection/ })).toHaveCount(0)
})

test('the token dialog starts with the workspace in use and says what is missing', async ({ leadPage: page }) => {
  await page.goto('/w/PA/board')
  await boardReady(page)
  await page.goto('/me/tokens')
  await page.getByRole('button', { name: 'Create token' }).first().click()
  const create = page.getByRole('dialog', { name: 'Create a personal token' })
  const pa = create.getByRole('checkbox', { name: /^PA/ })
  await expect(pa).toBeChecked()
  await expect(create.getByRole('checkbox', { name: /^BASIC/ })).not.toBeChecked()

  await pa.uncheck()
  await create.getByLabel('Label').fill('laptop CLI')
  await create.getByRole('button', { name: 'Create token' }).click()
  await expect(create.getByRole('alert').filter({ hasText: 'Choose at least one workspace.' })).toBeVisible()
  await pa.check()
  await create.getByRole('button', { name: 'Create token' }).click()
  await expect(page.getByRole('dialog', { name: 'Token “laptop CLI”' })).toBeVisible()
})

test.describe('@desktop', () => {
  test('the board move picker does not ask for fields the ticket already has', async ({ leadPage: page, lead }) => {
    const board = (await lead.web.call('GET', '/v1/workspaces/PA/board')).body
    const waiting = board.columns.find((c: { state: string }) => c.state === 'awaiting-approval').cards
    expect(waiting.length).toBeGreaterThanOrEqual(1)
    const key = waiting[0].key
    const t = (await lead.web.call('GET', `/v1/tickets/${key}`, undefined, { full: true })).body.ticket
    expect(t.fields.head_revision, 'the seeded ticket has the fields in-review needs').toBeTruthy()

    await page.goto('/w/PA/board')
    await boardReady(page)
    await page.locator(`[data-card-link="${key}"]`).focus()
    await page.keyboard.press('m')
    const picker = page.getByRole('dialog', { name: `Move ${key}` })
    const reject = picker.getByRole('button', { name: /Reject/ })
    await expect(reject).toBeVisible()
    await expect(reject).toContainText('human-only')
    await expect(reject).not.toContainText('needs')
  })

  test('an empty board can be scrolled by keyboard, says what to do first, and passes axe', async ({ leadPage: page }) => {
    await page.goto('/w/BASIC/board')
    await expect(page.getByTestId('board')).toBeVisible()
    await expect(page.getByText('BASIC has no tickets yet')).toBeVisible()
    // It explains the board and points to the task, not away to other
    // workspaces, and repeats no New ticket of its own (round 1, R1-06).
    await expect(page.getByText(/Create the first one with New ticket above/)).toBeVisible()
    await expect(page.getByTestId('board-toolbar').getByRole('link', { name: 'New ticket' })).toHaveCount(1)
    await expect(page.getByRole('button', { name: 'New ticket' })).toHaveCount(0)
    // The notice stands apart from the columns below it.
    const notice = await page.getByText('BASIC has no tickets yet').locator('..').boundingBox()
    const columns = await page.getByTestId('board').boundingBox()
    expect((columns?.y ?? 0) - ((notice?.y ?? 0) + (notice?.height ?? 0)), 'the gap below the empty board notice').toBeGreaterThanOrEqual(8)
    await expect(page.getByRole('region', { name: 'BASIC board columns' })).toHaveAttribute('tabindex', '0')
    // A state named for its category is not labelled twice ("Backlog backlog").
    await expect(page.locator('[data-testid="column-head"][data-state="backlog"]')).not.toContainText(/backlog\s*backlog/i)
    const r = await new AxeBuilder({ page }).analyze()
    expect(r.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join('; ')}`)).toEqual([])
  })
})

test('the phone menu names every item and closes on Escape; the toolbar and tables fit @phone', async ({ leadPage: page }) => {
  await page.goto('/w/PA/board')
  await boardReady(page)
  // The swimlanes choice is the select board-3.html draws on a phone, 164
  // pixels wide and a 44-pixel target: Filter cards and Filter in one row
  // under the title, and View and Lanes in the row under them (R121b; slice
  // 3's saved views).
  // Named by the words it shows (round 3, R3-43).
  const lanes = await page.getByLabel('Lanes', { exact: true }).boundingBox()
  const title = await page.getByRole('heading', { name: 'Board', exact: true }).boundingBox()
  const search = await page.getByRole('searchbox', { name: 'Filter cards' }).boundingBox()
  const filter = await page.getByRole('button', { name: 'Filter' }).boundingBox()
  const view = await page.getByTestId('board-view').boundingBox()
  expect(lanes?.height ?? 0).toBeGreaterThanOrEqual(44)
  expect(filter?.height ?? 0).toBeGreaterThanOrEqual(44)
  expect(filter?.width ?? 0).toBeGreaterThanOrEqual(44)
  expect((search?.y ?? 0) - (title?.y ?? 1000)).toBeGreaterThan(24)
  expect(Math.abs((filter?.y ?? 1000) - (search?.y ?? 0))).toBeLessThan(4)
  expect((lanes?.y ?? 0) - (search?.y ?? 1000)).toBeGreaterThanOrEqual(44)
  expect((lanes?.y ?? 1000) - (search?.y ?? 0)).toBeLessThan(64)
  expect(Math.abs((view?.y ?? 1000) - (lanes?.y ?? 0))).toBeLessThan(4)
  // The mark, the Dashboard's link, is a 44-pixel target.
  const brand = await page.getByRole('link', { name: 'Baton: Dashboard' }).boundingBox()
  expect(brand?.width ?? 0).toBeGreaterThanOrEqual(44)
  expect(brand?.height ?? 0).toBeGreaterThanOrEqual(44)

  const menu = page.getByRole('button', { name: 'Menu' })
  await menu.click()
  await expect(menu).toHaveAttribute('aria-expanded', 'true')
  // Every item says what it is; a touch screen is not offered the keyboard's
  // shortcuts (round 1, R1-07).
  await expect(page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: 'Sign out' })).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: /Keyboard shortcuts/ })).toBeHidden()
  await page.keyboard.press('Escape')
  await expect(menu).toHaveAttribute('aria-expanded', 'false')

  // In the stacked member cards, a badge keeps its own width.
  await page.goto('/team?ws=PA')
  const access = page.getByRole('row').filter({ hasText: 'lead' }).locator('td[data-label="Access"] > *').first()
  const box = await access.boundingBox()
  expect(box?.width ?? 1000).toBeLessThan(120)

  // A checkbox's sentence starts beside the box, not on a line below it.
  await page.goto('/admin')
  await page.getByRole('button', { name: 'Create account' }).click()
  const operator = page.getByRole('dialog', { name: 'Create an account' }).getByRole('checkbox', { name: /^Operator/ })
  const tick = await operator.boundingBox()
  const words = await page.getByText('Operator: may administer accounts, connections and workspaces').boundingBox()
  expect(words?.x ?? 0, 'the sentence starts right of the box').toBeGreaterThan((tick?.x ?? 0) + (tick?.width ?? 0))
  expect(Math.abs((words?.y ?? 1000) - (tick?.y ?? 0)), 'the sentence starts on the line of the box').toBeLessThan(8)
})
