// Playwright test 222 (BAT-201, R427): a person asked to weigh in has a
// row of their own in the Dashboard's Decide, counted, "lead asks your view",
// and on the Decide tab, never only behind the quiet line of decisions
// they may answer, and never behind Show more. pat, an admin labelled
// admin, none of product-direction's roles, is asked by lead to weigh in
// on a product-direction decision asked of lead.
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want, type WebClient } from './support/api'
import { expect, test } from './support/fixtures'
import { key } from './support/ticket'

test.use({ demo: false })

const Q = 'Should the shop sell gift cards this quarter?'

const decide = (page: Page) => page.locator('[data-testid="needs-section"][data-section="decide"]')

/** Project A: design-1 (an agent) raises decisions; pat is an admin labelled admin. */
async function world(lead: { web: WebClient }) {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const design = await agentOn(lead.web, 'PA', 'design-1', 'box-d', 'implementer', ['read', 'write'])
  const pat = await humanOn(lead.web, 'PA', 'pat', 'admin', ['admin'])
  const raise = async (kind: string, question: string, addressee = 'lead') =>
    want(
      await design.session.call('POST', '/v1/workspaces/PA/decisions', {
        question, kind, addressee, idempotency_key: key('raise'),
        options: [{ key: 'A', label: 'Yes, from next month' }, { key: 'B', label: 'Not this quarter' }],
        recommendation: { option: 'A', reason: 'Customers ask for them at checkout.' },
      }),
      201,
      `decision.raise ${kind} to ${addressee}`,
    ).decision.key as string
  const share = async (d: string) => {
    const v = want(await lead.web.call('GET', `/v1/decisions/${d}`), 200, 'decision.get').decision.version
    want(await lead.web.call('POST', `/v1/decisions/${d}/share`, { idempotency_key: key('share'), expected_version: v, to: ['pat'], level: 'weigh_in' }), 200, 'decision.share to pat')
  }
  return { pat, raise, share }
}

test('an admin asked to weigh in counts it in the Dashboard’s Decide and on the Decide tab, not only behind the quiet line', async ({ lead, leadPage: page, baton, context }) => {
  test.setTimeout(120_000)
  const { pat, raise, share } = await world(lead)
  const d = await raise('product-direction', Q)
  for (const n of [1, 2, 3, 4]) await raise('scope', `Which receipt layout, number ${n}?`)
  await share(d)

  await context.clearCookies()
  await context.addCookies([pat.browserCookie(baton.url)])
  await page.goto('/')
  const row = decide(page).locator('li').filter({ hasText: Q })
  await expect(row.getByTestId('needs-row-for')).toHaveText('lead asks your view')
  await expect(decide(page)).toHaveAttribute('data-count', '1')
  await expect(decide(page).getByTestId('needs-quiet')).toContainText('4 more you may answer, asked of lead.')

  await page.goto('/decide?tab=decide')
  await expect(page.getByTestId('row-lean')).toHaveText('lead asks your view')
})

test('a weigh-in that is Decide’s sixth row is in plain view, never behind Show more (R427)', async ({ lead, leadPage: page, baton, context }) => {
  test.setTimeout(120_000)
  const { pat, raise, share } = await world(lead)
  // Five scope decisions asked of pat, then the weigh-in, raised last, so it sorts sixth.
  for (const n of [1, 2, 3, 4, 5]) await raise('scope', `Which receipt layout, number ${n}?`, 'pat')
  const d = await raise('product-direction', Q)
  await share(d)

  await context.clearCookies()
  await context.addCookies([pat.browserCookie(baton.url)])
  await page.goto('/')
  await expect(decide(page)).toHaveAttribute('data-count', '6')
  const rows = decide(page).getByTestId('needs-row')
  await expect(rows).toHaveCount(6)
  await expect(rows.nth(5)).toContainText(Q)
  await expect(rows.nth(5).getByTestId('needs-row-for')).toHaveText('lead asks your view')
  await expect(decide(page).getByTestId('needs-more')).toHaveCount(0)
})
