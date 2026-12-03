// Playwright test 32 (slice 2b plan, sections 6 and 7; appendix C5): Decide
// lists the decisions waiting on me in two tabs, Decide and Ratify, the
// overdue first, then by the work they hold up, each row stating its cost
// of delay; the Dashboard's count in the app bar counts them; the filters narrow the list; a
// ratification is sent from its card; and a search finds what was decided
// and why, with the answer's words verbatim. On a phone the tab's first
// decision is open as its card, the rest rows under it (R121b).
import { agentOn, want } from './support/api'
import { answer, decision, queueItems, raise, undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { demoReviewer } from './support/needs'
import { newTicket, scrollsSideways } from './support/ticket'
import { reviewByOther } from './support/workflow'

test('Decide lists the overdue first, then by the work held up, and ratifies from its card @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 300)
  // The move out of review takes a review by someone else, as an admin ticks
  // it, and the demo's ticket in review names lead as its reviewer, so it
  // waits on lead (a review never falls to a person by default, R346).
  await reviewByOther(lead.web)
  await demoReviewer(lead.web)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const rev = await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer', ['read', 'write', 'decide'])
  const goal = { goal: 'Totals follow the decided rule.' }
  const t1 = await newTicket(lead.web, 'Queue: one ticket held up', goal)
  const t2 = await newTicket(lead.web, 'Queue: the first of two held up', goal)
  const t3 = await newTicket(lead.web, 'Queue: the second of two held up', goal)

  const one = await raise(impl.session, { question: 'Which rounding mode do receipts use?', blocks: [t1], urgency: 'high' })
  const two = await raise(impl.session, { question: 'Do gift cards apply before shipping?', blocks: [t2, t3], urgency: 'low' })
  // Due in 2 s and kept waiting: overdue once the 2 s pass, nothing applied.
  const due = await raise(impl.session, { question: 'Which locale formats the totals?', urgency: 'normal', default: { option: 'A', deadline: Date.now() + 2_000, on_deadline: 'keep_waiting' } })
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
  const revComment = 'Agree; cap the cache at three zoom levels.'
  const answered = want(await answer(rev.session, tech.key, { kind: 'option', option: 'B', comment: revComment }), 201, 'decision.answer by rev-1')
  expect(answered.decision.ratification).toBe('pending')
  await page.waitForTimeout(2_200)

  await page.goto('/decide')
  const rows = queueItems(page)
  const row = (k: string) => page.locator(`[data-testid="decide-row"][data-key="${k}"]`)
  // Overdue first; then the one holding up two tickets; then the one holding up one.
  await expect(rows).toHaveCount(3)
  await expect(rows.nth(0)).toHaveAttribute('data-key', due.key)
  await expect(rows.nth(0)).toHaveAttribute('data-overdue', '')
  await expect(rows.nth(1)).toHaveAttribute('data-key', two.key)
  await expect(rows.nth(2)).toHaveAttribute('data-key', one.key)
  // Only what holds work up or comes due; "no deadline" is left out (audit F22).
  // The tickets it holds up wait on it, at the row's bottom right (d16b A).
  await expect(row(two.key).getByTestId('row-delay')).toHaveText(`${t2} and ${t3} wait on it`)
  await expect(row(one.key).getByTestId('row-delay')).toHaveText(`${t1} waits on it`)
  // The overdue one's row says since when; on a phone it is the open card.
  if (await row(due.key).count()) await expect(row(due.key).getByTestId('row-delay')).toContainText('overdue since')
  else await expect(page.getByTestId('queue-card').getByTestId('decision-card')).toContainText('overdue')
  // The tabs and the Dashboard's count in the app bar count them: 3 to decide,
  // 1 to ratify; and the demo's ticket waiting for approval, its ticket in
  // review under review_by_other (R226), and rev-1's answer for lead to check, as lead answers for
  // rev-1 (slice 2c plan, section 0). The first tab is Answer, under the page
  // Decide (round 1, R1-23).
  await expect(page.getByRole('tab', { name: /Answer/ })).toContainText('3')
  await expect(page.getByRole('tab', { name: /Ratify/ })).toContainText('1')
  // Named by its words, the count after them; the breakdown is its title and
  // description (round 3, R3-43).
  await expect(page.getByRole('link', { name: /^Dashboard\s*,\s*7$/ }).first()).toBeAttached()
  await expect(page.getByTestId('nav-needs').or(page.getByTestId('phone-needs')).first()).toHaveAttribute('title', '3 to decide · 1 to ratify · 1 to approve · 1 to review · 1 to check')

  // The urgency filter narrows the list to the low one. On a phone the filters fold behind one line.
  const folded = page.getByTestId('decide-filters')
  if (await folded.isVisible()) await folded.locator('summary').click()
  await page.getByTestId('filter-urgency').selectOption('low')
  await expect(rows).toHaveCount(1)
  await expect(rows.first()).toHaveAttribute('data-key', two.key)
  await page.getByTestId('filter-urgency').selectOption('')
  await expect(rows).toHaveCount(3)

  // Ratify: the card shows rev-1's answer verbatim, and Send ratifies it.
  // A desktop opens it from its row; a phone has it open under the tabs.
  await page.getByRole('tab', { name: /Ratify/ }).click()
  await expect(rows).toHaveCount(1)
  if ((await rows.first().getAttribute('data-testid')) === 'decide-row') await rows.first().getByRole('link').click()
  const card = page.getByTestId('decision-card')
  await expect(card.getByTestId('ratify-answer-comment')).toHaveText(revComment)
  await expect(card.getByTestId('ratify-answer-who')).toContainText('rev-1')
  await page.getByTestId('send').click()
  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  expect((await decision(lead.web, tech.key)).ratification).toBe('ratified')

  // A search finds what was decided and why, the words verbatim.
  await page.goto('/decide')
  // Typed while the page is still loading (WebKit, under load), the words can be lost; a person types once it is live.
  await expect(page.getByTestId('live-mark')).toHaveAttribute('data-state', 'live')
  await page.getByTestId('decide-search').fill('zoom levels')
  await expect(page.getByTestId('decide-search')).toHaveValue('zoom levels')
  // The kit's search: Enter searches (round 1, R1-23).
  await page.getByTestId('decide-search').press('Enter')
  const found = page.getByTestId('decide-row').filter({ hasText: tech.key })
  await expect(found.getByTestId('search-answer-comment')).toHaveText(revComment)
  expect(await scrollsSideways(page)).toBe(false)

  // Nothing above moved a ticket.
  for (const t of [t1, t2, t3]) expect(want(await lead.web.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get').ticket.state).toBe('backlog')
})
