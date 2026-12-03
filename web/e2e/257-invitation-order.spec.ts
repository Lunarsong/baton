// Playwright test 257 (BAT-31): with two unused invitations, Reissue link
// gives the row's own person a new link, and the rows of Waiting for you
// keep their places, so the next click lands on the row the person sees.
import type { Page } from '@playwright/test'
import { want, type WebClient } from './support/api'
import { expect, test } from './support/fixtures'

async function invited(lead: WebClient, ws: string, handle: string): Promise<void> {
  want(await lead.call('POST', '/v1/people', { handle }), 201, 'person.create')
  want(await lead.call('POST', `/v1/workspaces/${ws}/members`, { handle, access: 'member', roles: [] }), 201, 'member.add')
}
const invitation = (page: Page, handle: string) => page.locator(`[data-testid="team-waiting-invitation"][data-handle="${handle}"]`)
const order = (page: Page) => page.locator('[data-testid="team-waiting-invitation"]').evaluateAll((els) => els.map((e) => e.getAttribute('data-handle')))

test('a reissued invitation keeps its place, and each row reissues its own person\'s link @desktop', async ({ leadPage: page, lead }) => {
  for (const h of ['adr-1', 'cyr-1']) await invited(lead.web, 'PA', h)
  await page.goto('/team?ws=PA')
  await expect(invitation(page, 'cyr-1')).toBeVisible()
  const before = (await order(page)).filter((h) => h === 'adr-1' || h === 'cyr-1')
  expect(before).toEqual(['adr-1', 'cyr-1'])
  for (const h of ['adr-1', 'cyr-1']) {
    const issued = page.waitForRequest((r) => r.method() === 'POST' && new URL(r.url()).pathname === `/v1/people/${h}/reset-link`)
    await invitation(page, h).getByTestId('invitation-reissue').click()
    await issued
    const shown = page.getByRole('dialog', { name: `New link for ${h}` })
    await expect(shown.getByTestId('person-link')).toContainText(`&handle=${h}`)
    await shown.getByRole('button', { name: 'Done' }).click()
    // The list is read again after the reissue; the rows stay where they were.
    await expect.poll(async () => (await order(page)).filter((x) => x === 'adr-1' || x === 'cyr-1')).toEqual(before)
  }
})
