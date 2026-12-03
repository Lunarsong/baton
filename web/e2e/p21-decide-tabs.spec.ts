// Playwright test p21 (the polish batch, round 0's second stage; ruling
// R107, the owner's finding): /decide opens on the first tab that holds
// items (Decide, Ratify, Approve); each tab shows its count and says in one
// line what it holds; the app bar's badge breaks its count down; and an
// empty tab points to where the waiting work is. The workflows lens walks
// "ratify an agent's answer from the badge" end to end.
import { agentOn, want } from './support/api'
import { answer, queueItems, raise } from './support/decision'
import { expect, test } from './support/fixtures'

test('from the badge to an agent’s answer to ratify: Decide opens on Ratify, and the empty tabs point back to it', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const rev = await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer', ['read', 'write', 'decide'])
  // An agent's technical answer the asker wants ratified: lead, impl-1's responsible human, ratifies.
  const tech = await raise(impl.session, {
    question: 'Snap icons to whole pixels, or render vectors at each zoom?',
    kind: 'technical',
    addressee: 'role:reviewer',
    requires_ratification: true,
    options: [
      { key: 'A', label: 'Snap to whole pixels', explanation: 'Round positions.', trade_off: 'Small; slight misalignment' },
      { key: 'B', label: 'Render vectors per zoom', explanation: 'Rasterise at each zoom.', trade_off: 'Sharp; more memory' },
    ],
    recommendation: { option: 'B', reason: 'Sharp at every zoom.' },
  })
  expect(want(await answer(rev.session, tech.key, { kind: 'option', option: 'B' }), 201, 'decision.answer by rev-1').decision.ratification).toBe('pending')

  // The Dashboard's count says what waits, broken down (R107; slice 2c plan,
  // section 0): the ratification first, then the demo's ticket waiting for
  // approval in awaiting-approval.
  await page.goto('/w/PA/board')
  const badge = page.getByTestId('nav-needs').or(page.getByTestId('phone-needs')).first()
  await expect(badge).toHaveAttribute('title', /^1 to ratify\b/)

  // /decide opens on Ratify, the first tab with items, its line saying what ratifying does.
  await page.goto('/decide')
  await expect(page).toHaveURL(/tab=ratify/)
  await expect(page.getByRole('tab', { name: /Ratify/ })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('tab', { name: /Ratify/ })).toContainText('1')
  // Decide's first tab is Answer (round 1, R1-23).
  await expect(page.getByRole('tab', { name: /Answer/ })).toContainText('0')
  await expect(page.getByTestId('tab-explanation')).toHaveText(
    'Answers someone else, usually an agent, already gave, which need your sign-off before they count: ratify one, or override it with your own.',
  )
  await expect(queueItems(page)).toHaveCount(1)

  // Decide is empty, and says where the work is.
  await page.getByRole('tab', { name: /Answer/ }).click()
  await expect(page.getByTestId('tab-explanation')).toHaveText('Decisions waiting for your answer. Your answer goes to whoever asked, and unblocks the work that waits on it.')
  await expect(page.getByTestId('decide-empty')).toContainText('Nothing to decide.')
  const pointer = page.getByTestId('decide-elsewhere').getByRole('link', { name: '1 answer waits for your ratification →' })
  await expect(pointer).toBeVisible()

  // Approve holds the demo's ticket waiting for approval (slice 2c plan,
  // section 0), whose row opens its review step (ruling 27).
  await page.getByRole('tab', { name: /Approve/ }).click()
  await expect(page.getByTestId('tab-explanation')).toContainText('A ticket opens its work first; nothing is approved until you say so.')
  await expect(page.getByTestId('approve-tab').getByTestId('approve-review')).toHaveCount(1)
  await page.getByRole('tab', { name: /Ratify/ }).click()
  await expect(page).toHaveURL(/tab=ratify/)
  await expect(queueItems(page)).toHaveCount(1)
})

test('with a question to answer, /decide opens on its Answer tab', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  await raise(impl.session, { question: 'Which rounding mode do receipts use?' })
  await page.goto('/decide')
  await expect(page.getByRole('tab', { name: /Answer/ })).toHaveAttribute('aria-selected', 'true')
  await expect(page).not.toHaveURL(/tab=/)
  await expect(queueItems(page)).toHaveCount(1)
})
