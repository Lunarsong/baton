// Playwright test 2 (plan section 9): sign in lands on /, the Dashboard (slice
// 2c plan, section 0); /workspaces lists the caller's workspaces; the
// switcher moves between BASIC and PA; sign out, a wrong password, and the
// throttle message.
import { chooseWorkspace, expect, expectWorkspace, test } from './support/fixtures'

test('sign in, the workspace list and switcher, sign out, a wrong password and the throttle @webkit', async ({ page, lead, isMobile }) => {
  test.setTimeout(120_000) // a dozen passwords are checked, slowly on a loaded computer, and the throttle's wait is sat out
  await page.goto('/')
  await expect(page).toHaveURL(/\/login$/)

  await page.getByLabel('Handle').fill('lead')
  await page.getByLabel('Password').fill(lead.password)
  await page.getByRole('button', { name: 'Sign in' }).click()

  // Sign-in lands on /, the Dashboard. /workspaces lists the caller's
  // workspaces: each row's link is the workspace's name, then its key (the
  // written layouts, the workspace list).
  await expect(page).toHaveURL(/\/$/)
  await expect(page.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeVisible()
  await page.goto('/workspaces')
  const list = page.getByRole('list', { name: 'Your workspaces' })
  await expect(list.getByRole('link')).toHaveText([/Basic\s*BASIC/, /Project A\s*PA/])
  await expect(list.getByRole('listitem').filter({ hasText: 'Project A' }).getByTestId('open-count')).toHaveText('6 open tickets')
  await expect(list.getByRole('listitem').filter({ hasText: 'Basic' }).getByTestId('open-count')).toHaveText('0 open tickets')

  // The switcher moves between the workspaces' boards.
  await list.getByRole('link', { name: /PA/ }).click()
  await expect(page).toHaveURL(/\/w\/PA\/board$/)
  await expect(page.getByRole('combobox', { name: 'Switch workspace: PA · Project A' })).toBeVisible()
  await expectWorkspace(page, 'PA')
  await chooseWorkspace(page, 'BASIC')
  await expect(page).toHaveURL(/\/w\/BASIC\/board$/)
  // The board's heading is its name; the switcher names the workspace (R121b).
  await expect(page.getByRole('heading', { name: 'Board', exact: true })).toBeVisible()
  await expectWorkspace(page, 'BASIC')
  await chooseWorkspace(page, 'PA')
  await expect(page).toHaveURL(/\/w\/PA\/board$/)

  // Sign out: the board now needs a session, and sign-in comes back to it.
  // It is in the account's menu, or the phone's Menu (round 1, R1-07).
  if (isMobile) await page.getByRole('button', { name: 'Menu' }).click()
  else await page.getByTestId('account-menu').click()
  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(page).toHaveURL(/\/login$/)
  // The place on the page a link names (#) is kept too.
  await page.goto('/w/PA/board#later')
  await expect(page).toHaveURL(/\/login\?next=%2Fw%2FPA%2Fboard%23later$/)

  // A wrong password: the same message as an unknown handle.
  await page.getByLabel('Handle').fill('lead')
  await page.getByLabel('Password').fill('not the password at all')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByTestId('login-error')).toHaveText('Wrong handle or password.')
  await page.getByLabel('Handle').fill('nobody')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByTestId('login-error')).toHaveText('Wrong handle or password.')

  // Keep failing: after five failures the server throttles, and the page says how long to wait.
  await page.getByLabel('Handle').fill('lead')
  await expect(async () => {
    await page.getByRole('button', { name: 'Sign in' }).click()
    await expect(page.getByTestId('login-error')).toHaveText(/^Too many failed sign-ins\. Try again in \d+ s\.$/, { timeout: 500 })
  }).toPass({ timeout: 30_000 })

  // Once the wait is over, the right password signs in and returns to the board.
  await page.getByLabel('Password').fill(lead.password)
  // A sign-in that takes longer than a try has still left the page: there is
  // no button to press again.
  await expect(async () => {
    if (new URL(page.url()).pathname === '/login') await page.getByRole('button', { name: 'Sign in' }).click({ timeout: 1000 })
    await expect(page).toHaveURL(/\/w\/PA\/board#later$/, { timeout: 1000 })
  }).toPass({ timeout: 40_000, intervals: [1000, 2000, 4000] })
  await expect(page.getByTestId('board')).toBeVisible()

  // A session that ends while a page is open: its place is kept as well.
  await page.goto('/me#keyboard')
  await expect(page.getByTestId('shortcuts-switch')).toBeVisible()
  await page.context().clearCookies()
  // One of the page's own first reads may find that out before the press: the page has then left already.
  await expect(async () => {
    if (new URL(page.url()).pathname === '/me') await page.getByTestId('shortcuts-switch').click({ timeout: 1000 })
    await expect(page).toHaveURL(/\/login\?next=%2Fme%23keyboard$/, { timeout: 1000 })
  }).toPass({ timeout: 15_000 })
})
