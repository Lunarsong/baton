// Sign-out sends what still waits and hears its reply for five seconds at
// most. One that has none by then is named on the sign-in page, by its key
// alone: whoever signs in next may read it.
import { agentOn } from './support/api'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { setLook } from './support/ticket'
import { shot } from './support/weighIn'

for (const theme of ['light', 'dark'] as const)
  test(`signed out with no reply to a held answer in five seconds, the sign-in page names it to check, ${theme}`, async ({ leadPage: page, lead }) => {
    const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    const d = (await raise(impl.session, { question: 'Which rounding?', urgency: 'urgent' })).key as string
    await setLook(lead, { palette: 'slate', theme })
    // The server that never answers.
    await page.route('**/v1/decisions/*/answers', () => {})
    await page.goto(`/d/${d}`)
    await page.getByTestId('decision-card').getByTestId('option').nth(1).click()
    await page.getByTestId('send').click()
    await expect(page.getByTestId('undo')).toBeVisible()
    // A phone keeps Sign out in its menu.
    const menu = page.getByTestId('account-menu')
    await ((await menu.isVisible()) ? menu : page.getByRole('button', { name: 'Menu' })).click()
    await page.getByRole('button', { name: 'Sign out' }).click()
    await page.waitForURL(/\/login/, { timeout: 15_000 })
    await expect(page.getByTestId('login-unconfirmed')).toHaveText(`Signed out. Baton didn’t confirm ${d}; check it when you sign in again.`)
    await expect(page.getByText('Which rounding?')).toHaveCount(0)
    await expect(page.getByText('Gift card first')).toHaveCount(0)
    await shot(page, `w4-unconfirmed-${theme}`)
  })
