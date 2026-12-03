// Playwright test 99 (R102): a person's unused invitation. Team's Waiting
// for you lists it with its expiry; the row has the person's own face, as
// team.html draws an invited person, and is tagged Invited; the Pending chip counts it; Server admin shows invited.
// An expired one says so, with Reissue link for an operator only; PA's
// admin is told to ask an operator. Once accepted it leaves. PA's admin
// sees only the invitations of PA's people.
import type { Page } from '@playwright/test'
import { acceptLink, humanOn, want, type WebClient } from './support/api'
import { expect, test } from './support/fixtures'

/** A person with an account and an unused invitation, a member of ws: their invitation link. */
async function invited(lead: WebClient, ws: string, handle: string): Promise<string> {
  const created = want(await lead.call('POST', '/v1/people', { handle }), 201, 'person.create')
  want(await lead.call('POST', `/v1/workspaces/${ws}/members`, { handle, access: 'member', roles: [] }), 201, 'member.add')
  return String(created.invitation_link)
}

const invitation = (page: Page, handle: string) => page.locator(`[data-testid="team-waiting-invitation"][data-handle="${handle}"]`)
const row = (page: Page, handle: string) => page.locator(`[data-testid="team-row"][data-row="${handle}"]`)

/** 25 hours on in the browser: past an invitation's 24 hours. */
const dayOn = () => new Date(Date.now() + 25 * 3_600_000)

test('an operator invites a person: Waiting for you lists it with its expiry, the row is Invited, Pending counts it, and Server admin shows invited @desktop', async ({ leadPage: page }) => {
  await page.goto('/team?ws=PA')
  await page.getByRole('button', { name: 'Invite a person' }).click()
  const invite = page.getByRole('dialog', { name: 'Invite a person to PA' })
  await invite.getByLabel('Handle').fill('new-1')
  await invite.getByRole('button', { name: 'Invite' }).click()
  const shown = page.getByRole('dialog', { name: 'Invitation for new-1' })
  await expect(shown.getByTestId('person-link')).toContainText('/invite#bt_')
  await shown.getByRole('button', { name: 'Done' }).click()

  const item = invitation(page, 'new-1')
  await expect(item).toHaveAttribute('data-state', 'pending')
  // The invitation row, in the frame of team.html's .wait-row: the person's
  // face, who and where to, then whether it is accepted and when the link
  // expires.
  await expect(item.getByTestId('team-waiting-invitation-title')).toHaveText('Invitation for new-1 to PA, as a member')
  await expect(item.locator('[data-size]')).toHaveText('N1')
  await expect(item.locator('[data-pending]')).toHaveCount(0)
  await expect(item.getByTestId('team-waiting-line')).toContainText(/^Not yet accepted · the link expires in (2[34] h|1 d), \d{4}-\d\d-\d\d \d\d:\d\d$/)
  await expect(page.getByTestId('waiting-count')).toHaveText('1')
  await expect(item.getByTestId('invitation-reissue')).toBeVisible()

  // The row draws the person as team.html draws ops, Invited: their own
  // face, not the dashed one of an agent asking to join.
  await expect(row(page, 'new-1').locator('[data-size]')).toHaveText('N1')
  await expect(row(page, 'new-1').locator('[data-pending]')).toHaveCount(0)
  await expect(row(page, 'new-1').getByTestId('team-tag')).toHaveText(['Invited'])
  const chips = page.getByTestId('team-chips')
  await expect(chips.getByRole('radio', { name: /Pending/ })).toContainText('1')
  await chips.getByRole('radio', { name: /Pending/ }).click()
  await expect(row(page, 'new-1')).toBeVisible()
  await expect(row(page, 'lead')).toHaveCount(0)

  await page.goto('/admin')
  const account = page.getByRole('row').filter({ has: page.getByText('new-1', { exact: true }) })
  await expect(account.getByTestId('account-invited')).toHaveText('invited')
  await expect(account.getByTestId('account-invited')).toHaveAttribute('data-state', 'pending')
})

test('an expired invitation says so, with Reissue link for an operator, and PA’s admin is told to ask one @desktop', async ({ page, context, browser, lead, baton }) => {
  await invited(lead.web, 'PA', 'late-1')
  const adm = await humanOn(lead.web, 'PA', 'adm-1', 'admin')

  // PA's admin, who is no operator, a day on: no Reissue link, and who to ask.
  const other = await browser.newContext({ baseURL: baton.url })
  await other.addCookies([adm.browserCookie(baton.url)])
  const admPage = await other.newPage()
  await admPage.clock.install({ time: dayOn() })
  await admPage.goto('/team?ws=PA')
  const seen = invitation(admPage, 'late-1')
  await expect(seen).toHaveAttribute('data-state', 'expired')
  await expect(seen.getByTestId('invitation-reissue')).toHaveCount(0)
  await expect(seen.getByTestId('invitation-ask-operator')).toHaveText('Ask an operator to reissue the link.')
  await other.close()

  // The operator, a day on, reissues it: a new link, shown once.
  await context.addCookies([lead.web.browserCookie(baton.url)])
  await page.clock.install({ time: dayOn() })
  await page.goto('/team?ws=PA')
  const item = invitation(page, 'late-1')
  await expect(item).toHaveAttribute('data-state', 'expired')
  await expect(item.getByTestId('team-waiting-invitation-title')).toHaveText('Invitation for late-1 to PA, as a member')
  await expect(item.getByTestId('team-waiting-line')).toHaveText('Not accepted · the link expired and no longer works')
  await expect(row(page, 'late-1').locator('[data-size]')).toHaveText('L1')
  await expect(row(page, 'late-1').getByTestId('team-tag')).toHaveText(['Invitation expired'])
  const issued = page.waitForRequest((r) => r.method() === 'POST' && new URL(r.url()).pathname === '/v1/people/late-1/reset-link')
  await item.getByTestId('invitation-reissue').click()
  await issued
  const shown = page.getByRole('dialog', { name: 'New link for late-1' })
  await expect(shown.getByTestId('person-link')).toContainText('/reset#bt_')
  await shown.getByRole('button', { name: 'Done' }).click()
})

test('an accepted invitation leaves Waiting for you and its row’s tags @desktop', async ({ leadPage: page, lead, baton }) => {
  const link = await invited(lead.web, 'PA', 'acc-1')
  await page.goto('/team?ws=PA')
  await expect(invitation(page, 'acc-1')).toBeVisible()
  want(await acceptLink(baton, link), 200, 'password.link_accept')
  await page.reload()
  await expect(row(page, 'acc-1')).toBeVisible()
  await expect(invitation(page, 'acc-1')).toHaveCount(0)
  await expect(row(page, 'acc-1').getByTestId('team-tag')).toHaveCount(0)
  await expect(page.getByTestId('team-waiting-panel')).toHaveCount(0)
})

test('PA’s admin sees only the invitations of PA’s people; the operator sees every one @desktop', async ({ page, context, lead, baton }) => {
  await invited(lead.web, 'PA', 'pa-new')
  await invited(lead.web, 'BASIC', 'basic-new')
  const adm = await humanOn(lead.web, 'PA', 'adm-1', 'admin')

  await context.addCookies([adm.browserCookie(baton.url)])
  await page.goto('/team')
  await expect(invitation(page, 'pa-new')).toBeVisible()
  await expect(invitation(page, 'basic-new')).toHaveCount(0)
  await expect(page.getByRole('main')).not.toContainText('basic-new')

  await context.clearCookies()
  await context.addCookies([lead.web.browserCookie(baton.url)])
  await page.goto('/team')
  await expect(invitation(page, 'pa-new')).toBeVisible()
  await expect(invitation(page, 'basic-new')).toBeVisible()
})
