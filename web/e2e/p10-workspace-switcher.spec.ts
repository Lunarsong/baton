// Playwright test p10 (the polish batch, round 0; audit F06; the fidelity
// round, R121b): the app bar's workspace switcher shows the workspace's
// tile, as the blend's .ws draws it, and is an accessible custom listbox (a
// select-only combobox). It names the page's workspace on a decision or
// proposal page too, reads All workspaces on a page that spans them
// (decide.html, needs.html) and filters such a page in place, falls back to
// the one used last on a page of none, and says "Workspace" when there is
// none. All workspaces chosen on a board opens the workspace list. On a
// phone it is the tile and its arrow, its list keeping the full names, and
// The Dashboard is its mark and its count, its word still said.
import AxeBuilder from '@axe-core/playwright'
import { agentOn } from './support/api'
import { raise } from './support/decision'
import { chooseWorkspace, expect, expectWorkspace, switcher, test } from './support/fixtures'

test('the switcher names the workspace of a decision page, All workspaces on the Dashboard, and the one used last elsewhere', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const d = await raise(impl.session, { question: 'Which receipt layout?' })

  // Nothing used yet: the placeholder is one word that fits.
  await page.goto('/me')
  await expectWorkspace(page, '')
  await expect(page.getByTestId('workspace-switcher-name')).toHaveText('Workspace')
  await expect(switcher(page)).toHaveAccessibleName('Switch workspace: Workspace')

  // A decision belongs to its workspace, as a ticket does.
  await page.goto(`/d/${d.key}`)
  await expect(page.getByTestId('decision-card')).toBeVisible()
  await expectWorkspace(page, 'PA')

  // A page of no workspace keeps the one used last.
  await page.goto('/me')
  await expectWorkspace(page, 'PA')

  // The Dashboard spans every workspace: All workspaces, as
  // decide.html draws it, while the nav keeps the workspace used last.
  await page.goto('/decide')
  await expectWorkspace(page, '*')
  await expect(switcher(page)).toHaveAccessibleName('Switch workspace: All workspaces')
  // The wide nav's Board, folded behind Menu on a phone: PA's.
  await expect(page.locator('header nav[aria-label="Main"] a', { hasText: /^Board$/ })).toHaveAttribute('href', '/w/PA/board')
  await page.goto('/')
  await expectWorkspace(page, '*')
  // On the Dashboard a workspace chosen filters the page in place
  // (slice 2c plan, section 6).
  await chooseWorkspace(page, 'PA')
  await expect(page).toHaveURL(/\/\?ws=PA$/)
  await expectWorkspace(page, 'PA')
  await chooseWorkspace(page, '*')
  await expect(page).toHaveURL(/\/$/)
  await page.goto('/decide')
  await chooseWorkspace(page, 'PA')
  await expect(page).toHaveURL(/\/\?view=decisions&(.+&)?ws=PA(&|$)/)
  await expectWorkspace(page, 'PA')
})

test('the switcher is a listbox with the workspace tile: keys open, move and choose; Esc and Tab choose nothing @desktop', async ({ leadPage: page }) => {
  await page.goto('/w/PA/board')
  const sw = switcher(page)
  await expect(sw).toHaveAccessibleName('Switch workspace: PA · Project A')
  await expect(sw).toHaveAttribute('aria-haspopup', 'listbox')
  await expect(sw).toHaveAttribute('aria-expanded', 'false')
  // The tile, then the name (the blend's .ws).
  await expect(sw.locator('[data-ws="PA"]')).toHaveText('PA')
  await expect(page.getByTestId('workspace-switcher-name')).toHaveText('Project A')

  // Enter opens on the chosen workspace; the arrows move; Esc closes, focus stays.
  await sw.focus()
  await page.keyboard.press('Enter')
  const list = page.getByRole('listbox', { name: 'Workspaces' })
  await expect(list).toBeVisible()
  await expect(sw).toHaveAttribute('aria-expanded', 'true')
  await expect(list.getByRole('option')).toHaveText(['All workspaces', /Basic/, /Project A/])
  await expect(list.getByRole('option', { selected: true })).toHaveAttribute('data-value', 'PA')
  const activeId = async () => sw.getAttribute('aria-activedescendant')
  expect(await page.locator(`[id="${await activeId()}"]`).getAttribute('data-value')).toBe('PA')
  await page.keyboard.press('ArrowUp')
  expect(await page.locator(`[id="${await activeId()}"]`).getAttribute('data-value')).toBe('BASIC')
  const axe = await new AxeBuilder({ page }).include('header').analyze()
  expect(axe.violations.map((v) => v.id)).toEqual([])
  await page.keyboard.press('Escape')
  await expect(list).toBeHidden()
  await expect(sw).toBeFocused()
  await expect(page).toHaveURL(/\/w\/PA\/board$/)

  // Tab closes without choosing, since a choice opens another page.
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('Home')
  await page.keyboard.press('Tab')
  await expect(list).toBeHidden()
  await expect(page).toHaveURL(/\/w\/PA\/board$/)

  // A letter moves to the workspace it starts; Enter chooses it.
  await sw.focus()
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('b')
  expect(await page.locator(`[id="${await activeId()}"]`).getAttribute('data-value')).toBe('BASIC')
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/w\/BASIC\/board$/)
  await expectWorkspace(page, 'BASIC')

  // All workspaces, with the grid tile, opens the workspace list: a board
  // has no all-workspace form (slice 2c plan, section 6).
  await sw.click()
  await expect(page.getByRole('listbox', { name: 'Workspaces' }).locator('[data-value="*"] svg')).toBeVisible()
  await page.keyboard.press('Escape')
  await chooseWorkspace(page, '*')
  await expect(page).toHaveURL(/\/workspaces$/)
})

test('on a phone the switcher is the tile and its arrow, and the Dashboard its mark and count, its word still said @phone', async ({ leadPage: page }) => {
  await page.goto('/w/PA/board')
  const sw = switcher(page)
  await expectWorkspace(page, 'PA')
  // The tile and the arrow, a 44-pixel target that stays narrow.
  const box = (await sw.boundingBox())!
  expect(box.height).toBeGreaterThanOrEqual(44)
  expect(box.width).toBeGreaterThanOrEqual(44)
  expect(box.width).toBeLessThan(80)
  await expect(sw.locator('[data-ws="PA"]')).toBeVisible()
  // The name is the button's name, for screen readers, not drawn.
  expect((await page.getByTestId('workspace-switcher-name').boundingBox())!.width).toBeLessThanOrEqual(1)
  await expect(sw).toHaveAccessibleName('Switch workspace: PA · Project A')
  await expect(page.getByTestId('phone-needs')).toHaveAccessibleName(/^Dashboard, /)
  await expect(page.getByTestId('phone-needs').getByText('Dashboard')).toBeHidden()
  // The bar stays one row.
  const bar = (await page.locator('header').first().boundingBox())!
  expect(bar.height).toBeLessThanOrEqual(64)
  // The list keeps the full names, inside the screen; switching works.
  await sw.click()
  const list = page.getByRole('listbox', { name: 'Workspaces' })
  await expect(list.locator('[data-value="PA"]')).toContainText('Project A')
  const lb = (await list.boundingBox())!
  expect(lb.x).toBeGreaterThanOrEqual(0)
  expect(lb.x + lb.width).toBeLessThanOrEqual(390)
  for (const o of await list.getByRole('option').all()) expect((await o.boundingBox())!.height).toBeGreaterThanOrEqual(44)
  await list.locator('[data-value="BASIC"]').click()
  await expect(page).toHaveURL(/\/w\/BASIC\/board$/)
  await expect(sw.locator('[data-ws="BASIC"]')).toHaveText('BASIC')
})
