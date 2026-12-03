// Playwright test 211 (R406 part 2, BAT-184; design decision-audience,
// Option 4): a decision addressed to several. design-1 asks lead and the
// designers which empty state the Orders page should show. It counts in
// The Dashboard for lead and for ines, a designer, each row saying whom it is
// for ("for you and designer", "for you, as designer, and lead"); the
// decision page says "design-1 asked you and designer (ines)". ines
// answers first, and it leaves both Decides.
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want } from './support/api'
import { answer } from './support/decision'
import { expect, test } from './support/fixtures'
import { key } from './support/ticket'

test.use({ demo: false })

const Q = 'Which empty state should the Orders page show?'

const section = (page: Page, name: string) => page.locator(`[data-testid="needs-section"][data-section="${name}"]`)
const rowFor = (page: Page, words: string) => section(page, 'decide').locator('li').filter({ hasText: words }).getByTestId('needs-row-for')

test('a decision asked of lead and a role counts for each, and the first answer settles it', async ({ lead, leadPage: page, baton, context }) => {
  test.setTimeout(120_000)
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const design = await agentOn(lead.web, 'PA', 'design-1', 'box-d', 'implementer', ['read', 'write'])
  const ines = await humanOn(lead.web, 'PA', 'ines', 'member', ['designer'])
  const r = want(
    await design.session.call('POST', '/v1/workspaces/PA/decisions', {
      question: Q, kind: 'scope', addressees: ['lead', 'role:designer'], idempotency_key: key('raise'),
      options: [{ key: 'A', label: 'A line and a button' }, { key: 'B', label: 'A picture, a line and a button' }],
      recommendation: { option: 'B', reason: 'A new shop sees what an order will look like.' },
      fields: { context: 'A new shop opens Orders to a blank page.' },
    }),
    201,
    'decision.raise to lead and role:designer',
  )
  const d = r.decision.key

  // Counted for each of them.
  const lc = want(await lead.web.call('GET', '/v1/needs'), 200, 'needs.get lead').counts
  const ic = want(await ines.call('GET', '/v1/needs'), 200, 'needs.get ines').counts
  expect([lc.decide, ic.decide]).toEqual([1, 1])

  // lead's Dashboard row and the decision page say whom it asks.
  await page.goto('/')
  await expect(section(page, 'decide')).toHaveAttribute('data-count', '1')
  await expect(rowFor(page, Q)).toHaveText('for you and designer')
  await page.goto(`/d/${d}`)
  await expect(page.getByTestId('card-asked')).toContainText('design-1 asked you and designer (ines)')

  // ines's row names her part first.
  await context.clearCookies()
  await context.addCookies([ines.browserCookie(baton.url)])
  await page.goto('/')
  await expect(section(page, 'decide')).toHaveAttribute('data-count', '1')
  await expect(rowFor(page, Q)).toHaveText('for you, as designer, and lead')

  // ines answers first: it leaves both Decides, and lead's answer after is refused.
  want(await answer(ines, d, { kind: 'option', option: 'B' }), 201, 'ines answers')
  await page.reload()
  await expect(page.getByText('Nothing waits on you.')).toBeVisible()
  await expect(section(page, 'decide')).toHaveCount(0)
  expect(want(await lead.web.call('GET', '/v1/needs'), 200, 'needs.get lead after').counts.decide).toBe(0)
  expect((await answer(lead.web, d, { kind: 'option', option: 'A' })).status).not.toBe(201)
})
