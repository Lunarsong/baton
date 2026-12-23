// Two tabs of one browser, and someone else signs in from the second: what
// the first tab still had to send is never recorded as theirs. It is not
// sent, and the first tab says so on its sign-in page; its Sign out leaves
// the other person's session alone. The same person signing in again is no
// one else: what waits goes, as theirs.
import { agentOn, humanOn, login } from './support/api'
import { decision, raise, undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { shot } from './support/weighIn'

test('an answer held in one tab is not sent as the person who signed in from another, and Sign out there leaves them signed in @desktop', async ({ leadPage: page, lead, context, baton }) => {
  const ines = await humanOn(lead.web, 'PA', 'ines', 'admin', ['owner'])
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const d = (await raise(impl.session, { question: 'Which rounding?', urgency: 'urgent' })).key as string
  const signOutTab = await context.newPage()
  await signOutTab.goto('/me')
  await undoWindow(page, 5_000)
  await page.goto(`/d/${d}`)
  await page.getByTestId('decision-card').getByTestId('option').nth(1).click()
  await page.getByTestId('send').click()
  await expect(page.getByTestId('undo')).toBeVisible()

  await context.addCookies([ines.browserCookie(baton.url)])
  const theirs = await context.newPage()
  await theirs.goto('/me')
  await expect(theirs.getByText('ines').first()).toBeVisible()

  await expect(page.getByTestId('undo')).toHaveCount(0, { timeout: 10_000 })
  await expect.soft(page.getByTestId('login-ended')).toHaveText('You’re signed out here: someone else signed in on this browser. Nothing you did here since was sent.')
  await expect.soft(page.getByTestId('toast')).toContainText(`Not sent: ${d}, `)
  await shot(page, 'w1-someone-else')
  const after = await decision(impl.session, d)
  expect({ state: after.state, answers: after.answers ?? [] }).toEqual({ state: 'open', answers: [] })

  await signOutTab.getByTestId('account-menu').click()
  await signOutTab.getByRole('button', { name: 'Sign out' }).click()
  await signOutTab.waitForURL(/\/login/)
  expect((await ines.call('GET', '/v1/auth/session')).status).toBe(200)
})

test('an answer held as the same person signs in again from another tab goes, as theirs', async ({ leadPage: page, lead, context, baton }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const d = (await raise(impl.session, { question: 'Which rounding?', urgency: 'urgent' })).key as string
  await undoWindow(page, 3_000)
  await page.goto(`/d/${d}`)
  await page.getByTestId('decision-card').getByTestId('option').nth(1).click()
  await page.getByTestId('send').click()
  await context.addCookies([(await login(baton, 'lead', lead.password)).browserCookie(baton.url)])
  await expect.poll(async () => (await decision(impl.session, d)).state, { timeout: 10_000 }).toBe('answered')
  await expect(page).toHaveURL(new RegExp(`/d/${d}`))
})
