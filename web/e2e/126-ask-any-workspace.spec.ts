// Ask and New ticket with no workspace chosen (R248): at All workspaces,
// for a person in several workspaces who has used none here, the
// quick-action button, q and c still work. Ask and New ticket open with a
// workspace select first, the person's workspaces, the first chosen when
// none was used; the question ticket or the new ticket is made in the
// workspace chosen.
import type { Locator, Page } from '@playwright/test'
import { want } from './support/api'
import { expect, test } from './support/fixtures'
import { pickIn } from './support/picker'
import type { Lead } from './support/fixtures'

async function twoWorkspaces(lead: Lead) {
  const ws = want(await lead.web.call('GET', '/v1/workspaces?limit=200'), 200, 'workspace.list').workspaces ?? []
  if (!ws.some((w: { key: string }) => w.key === 'PB')) want(await lead.web.call('POST', '/v1/workspaces', { key: 'PB', name: 'Project B', admin: 'lead' }), 201, 'workspace.create')
}

/** None used: the first of the person's workspaces is chosen (lead's are BASIC, PA and PB). */
async function expectFirstChosen(where: Locator) {
  const first = await where.locator('option').first().getAttribute('value')
  expect(await where.locator('option').count()).toBeGreaterThanOrEqual(2)
  await expect(where).toHaveValue(first!)
}

async function allWorkspaces(page: Page) {
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeVisible()
}

test('the button asks at All workspaces: the workspace select comes first, and the question ticket is made in the one chosen', async ({ leadPage: page, lead }) => {
  await twoWorkspaces(lead)
  await allWorkspaces(page)
  await page.getByTestId('quick-actions').click()
  await page.getByTestId('quick-ask').click()
  const dlg = page.getByTestId('ask-dialog')
  await expect(dlg).toBeVisible()
  const where = dlg.getByLabel('Workspace', { exact: true })
  await expect(where).toBeFocused()
  await expectFirstChosen(where)
  await expect(where.locator('option[value="PA"]')).toHaveText('Project A (PA)')
  await where.selectOption('PB')
  await pickIn(dlg.getByTestId('ask-to'), 'any_human')
  await dlg.getByLabel('Question', { exact: true }).fill('Which export does Project B keep?')
  await dlg.getByTestId('ask-submit').click()
  await expect(page).toHaveURL(/\/t\/PB-\d+$/)
  await expect(page.getByTestId('ticket-title')).toHaveText('Which export does Project B keep?')
})

test('q and c at All workspaces open with the workspace select; New ticket goes to the one chosen', async ({ leadPage: page, lead }) => {
  await twoWorkspaces(lead)
  await allWorkspaces(page)
  await page.keyboard.press('q')
  const dlg = page.getByTestId('ask-dialog')
  await expect(dlg.getByLabel('Workspace', { exact: true })).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(dlg).toBeHidden()

  await page.keyboard.press('c')
  const pick = page.getByTestId('choose-workspace')
  await expect(pick).toBeVisible()
  const where = pick.getByLabel('Workspace', { exact: true })
  await expect(where).toBeFocused()
  await expectFirstChosen(where)
  await where.selectOption('PB')
  await pick.getByTestId('choose-workspace-go').click()
  await expect(page).toHaveURL(/\/w\/PB\/new$/)
  // The URL turns before the page is drawn, and Layout remembers PB only
  // once it is: storage is cleared after New ticket's page shows.
  await expect(page.getByRole('heading', { name: 'New ticket', level: 1 })).toBeVisible()

  // The button's New ticket does the same, back at All workspaces with
  // none used (New ticket's page remembered PB).
  await page.evaluate(() => localStorage.clear())
  await allWorkspaces(page)
  await page.getByTestId('quick-actions').click()
  await page.getByTestId('quick-new').click()
  await expect(page.getByTestId('choose-workspace')).toBeVisible()
})
