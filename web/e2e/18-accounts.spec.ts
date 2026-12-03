// The operator pages and the link pages (plan section 6): Server admin
// (/admin, ruling R102) creates a person with an invitation link shown once
// and issues reset links; /invite#token and /reset#token set a password and
// sign in; disabling an account ends its session; Server admin creates a
// workspace. Not one of section 9's numbered tests.
import type { Browser } from '@playwright/test'
import { expect, expectWorkspace, test } from './support/fixtures'

/** What a link shown once carries after '#': its token, then "&handle=" and the handle. */
function tokenOf(link: string): string {
  const i = link.indexOf('#')
  expect(i, link).toBeGreaterThan(0)
  return link.slice(i + 1)
}

async function freshPage(browser: Browser, baseURL: string) {
  const ctx = await browser.newContext({ baseURL })
  return { ctx, page: await ctx.newPage() }
}

test('invites a human, accepts the invitation and a reset link, disables them, and creates a workspace', async ({ leadPage: page, lead, baton, browser }) => {
  await page.goto('/admin')
  await page.getByRole('button', { name: 'Create account' }).click()
  const create = page.getByRole('dialog', { name: 'Create an account' })
  await create.getByLabel('Kind').selectOption('human')
  await create.getByLabel('Handle').fill('dev-1')
  await create.getByLabel('Display name').fill('Dev One')
  await create.getByRole('button', { name: 'Create' }).click()

  const shown = page.getByRole('dialog', { name: 'Invitation for dev-1' })
  const invite = (await shown.getByTestId('person-link').textContent())?.trim() ?? ''
  expect(invite).toMatch(/\/invite#bt_/)
  await shown.getByRole('button', { name: 'Done' }).click()
  // An active account shows no state of its own (round 1, R1-21).
  await expect(page.getByRole('row').filter({ hasText: 'dev-1' })).toContainText('Disable')
  await expect(page.getByRole('row').filter({ hasText: 'dev-1' })).not.toContainText('disabled')

  // dev-1 accepts in their own browser: a password, then signed in, with no workspace yet.
  const dev = await freshPage(browser, baton.url)
  await dev.page.goto(`/invite#${tokenOf(invite)}`)
  await expect(dev.page.getByRole('heading', { name: 'Accept your invitation' })).toBeVisible()
  // The page names the handle the link signs in as, in a field a password manager saves with the password.
  await expect(dev.page.getByTestId('link-handle')).toHaveText('You will sign in as dev-1.')
  await expect(dev.page.getByLabel('Handle')).toHaveValue('dev-1')
  await dev.page.getByLabel('New password', { exact: true }).fill('dev one password 1')
  await dev.page.getByLabel('New password again').fill('dev one password 1')
  await dev.page.getByRole('button', { name: 'Set password and sign in' }).click()
  await expect(dev.page).toHaveURL(/\/$/)
  // The Dashboard, at /, has nothing for dev-1 and leads to the workspace list,
  // which says the next step and the handle to give the admin (round 1,
  // R1-70; slice 2c plan, section 6).
  await expect(dev.page.getByTestId('needs-nothing')).toBeVisible()
  await dev.page.getByRole('link', { name: 'Your workspaces' }).click()
  await expect(dev.page).toHaveURL(/\/workspaces$/)
  await expect(dev.page.getByText('Ask an admin to add you to a workspace. Your handle is dev-1.')).toBeVisible()
  await expect(dev.page.getByText('Signed in as Dev One (dev-1)', { exact: true })).toBeVisible()
  await dev.ctx.close()

  // A reset link, used in another browser, sets a new password.
  await page.getByRole('row').filter({ hasText: 'dev-1' }).getByRole('button', { name: 'Reset link' }).click()
  const resetShown = page.getByRole('dialog', { name: 'Reset link for dev-1' })
  const reset = (await resetShown.getByTestId('person-link').textContent())?.trim() ?? ''
  expect(reset).toMatch(/\/reset#bt_/)
  await resetShown.getByRole('button', { name: 'Done' }).click()
  const dev2 = await freshPage(browser, baton.url)
  await dev2.page.goto(`/reset#${tokenOf(reset)}`)
  // A reset may also revoke the account's personal tokens; it is offered, not done by default.
  await expect(dev2.page.getByRole('checkbox', { name: /Also revoke my personal tokens/ })).not.toBeChecked()
  await dev2.page.getByLabel('New password', { exact: true }).fill('dev one password 2')
  await dev2.page.getByLabel('New password again').fill('dev one password 2')
  await dev2.page.getByRole('button', { name: 'Set password and sign in' }).click()
  await expect(dev2.page).toHaveURL(/\/$/)

  // The invitation was single use: it no longer works.
  const dev3 = await freshPage(browser, baton.url)
  await dev3.page.goto(`/invite#${tokenOf(invite)}`)
  await dev3.page.getByLabel('New password', { exact: true }).fill('dev one password 3')
  await dev3.page.getByLabel('New password again').fill('dev one password 3')
  await dev3.page.getByRole('button', { name: 'Set password and sign in' }).click()
  await expect(dev3.page).toHaveURL(/\/invite#/)
  await expect(dev3.page.getByRole('alert').first()).toBeVisible()
  await dev3.ctx.close()

  // The list predates dev-1's password changes, so the first Disable meets a
  // version conflict: the page says who changed the account and looks again.
  const devRow = page.getByRole('row').filter({ hasText: 'dev-1' })
  await devRow.getByRole('button', { name: 'Disable' }).click()
  await expect(page.getByTestId('person-conflict')).toContainText('dev-1 changed since you loaded it: dev-1 changed the password')
  await expect(devRow).not.toContainText('disabled')

  // Disabling dev-1 ends their session: their next request opens the sign-in page, which says why.
  await devRow.getByRole('button', { name: 'Disable' }).click()
  await expect(devRow).toContainText('disabled')
  await expect(page.getByTestId('person-conflict')).toHaveCount(0)
  await dev2.page.goto('/me')
  await expect(dev2.page).toHaveURL(/\/login/)
  await expect(dev2.page.getByText('Your session ended because your account was disabled. Sign in again.')).toBeVisible()
  await dev2.ctx.close()

  // A new workspace, with lead as its first admin; the switcher lists it.
  await page.goto('/admin/workspaces')
  await expect(page).toHaveURL(/\/admin#workspaces$/)
  await page.getByRole('button', { name: 'Create workspace' }).first().click()
  const ws = page.getByRole('dialog', { name: 'Create a workspace' })
  await ws.getByLabel('Key').fill('pb')
  await expect(ws.getByLabel('Key')).toHaveValue('PB')
  await ws.getByLabel('Name').fill('Project B')
  await ws.getByLabel('First admin').fill('lead')
  await ws.getByRole('button', { name: 'Create', exact: true }).click()
  await expect(ws).toBeHidden()
  await page.goto('/w/PB/board')
  // The board's heading is its name; the switcher names the workspace (R121b).
  await expect(page.getByRole('heading', { name: 'Board', exact: true })).toBeVisible()
  await expectWorkspace(page, 'PB')
  const mine = (await lead.web.call('GET', '/v1/workspaces')).body.workspaces.map((w: { key: string }) => w.key)
  expect(mine).toEqual(expect.arrayContaining(['BASIC', 'PA', 'PB']))
})
