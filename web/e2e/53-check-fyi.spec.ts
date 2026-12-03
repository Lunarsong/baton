// Playwright test 53 (slice 2c plan, sections 2 and 6; P-15; needs.html's
// Check and FYI): Check holds what an agent the viewer answers for did for
// them, oldest first, counted until acknowledged, each row saying what it
// chose ("impl-1 answered for you: A, …"). "Acknowledge these n"
// takes the rows shown and never one past them, so the newer rows stay and
// still count. FYI holds news about the viewer's own work, never counted:
// each wait on the viewer's ticket that ends satisfied, whether its target's
// close satisfies it or its party closes it by hand. "Dismiss these n"
// empties it, and it stays empty once read again.
import { agentOn, want } from './support/api'
import { answer, raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { addWait, assign, counts, goalTicket, moveTo, needs } from './support/needs'
import { key } from './support/ticket'

test('Check is acknowledged in order, the rows shown and never one past them; FYI is dismissed and never counted @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'decide'])
  const rev = await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer', ['read', 'write', 'decide'])
  // Seven answers by impl-1, which lead answers for: seven Check rows, oldest first.
  const questions: string[] = []
  const chosen: string[] = []
  for (let i = 1; i <= 7; i++) {
    const q = `Check ${i}: keep the old coupon table for ${i * 10} days?`
    questions.push(q)
    const options = [
      { key: 'A', label: `Keep it for ${i * 10} days`, explanation: 'Old coupons still redeem.', trade_off: 'Two tables for a while' },
      { key: 'B', label: 'Drop it now', explanation: 'Old coupons stop working.', trade_off: 'Support calls' },
    ]
    const d = await raise(rev.session, { question: q, addressee: 'impl-1', kind: 'technical', options })
    want(await answer(impl.session, d.key, { kind: 'option', option: 'A' }), 201, `impl-1 answers ${d.key}`)
    chosen.push(`impl-1 answered for you: A, Keep it for ${i * 10} days`)
  }
  // FYI: lead's ticket waited on another, which closed (wont-fix), so the
  // wait is satisfied; and on rev-1, which closed the wait it owed by hand.
  const t = await goalTicket(lead.web, 'FYI: the receipt wording')
  await assign(lead.web, t, ['lead'])
  const u = await goalTicket(lead.web, 'FYI: the old receipt template')
  await addWait(lead.web, t, { kind: 'ticket', target: u, reason: 'the old template goes first' })
  await moveTo(lead.web, u, 'wont-fix', { fields: { wont_fix_reason: 'The new template replaces it.' } })
  const onRev = await addWait(lead.web, t, { kind: 'actor', target: 'rev-1', reason: 'confirm the receipt wording' })
  want(await rev.session.call('POST', `/v1/tickets/${t}/waits/${onRev.id}/close`, { expected_version: onRev.version, idempotency_key: key('close') }), 200, 'rev-1 closes the wait it owes')

  const before = await counts(lead.web)
  expect(before.check).toBe(7)
  expect(before.fyi).toBeGreaterThan(0)
  // FYI is never in the one count.
  expect(before.total).toBe(before.decide + before.ratify + before.approve + before.answer + before.unblock + before.review + before.check)

  await page.goto('/')
  const check = page.locator('[data-testid="needs-section"][data-section="check"]')
  await expect(check).toHaveAttribute('data-count', '7')
  const rows = check.getByTestId('needs-check-row')
  await expect(rows).toHaveCount(5)
  // Each row says what was chosen for lead, and who chose it; its question is the words' title.
  await expect(rows.first()).toContainText(chosen[0])
  await expect(rows.first().locator(`[title="${questions[0]}"]`)).toHaveCount(1)
  await expect(rows.first().getByTestId('needs-reclassify')).toBeVisible()
  await expect(check.getByTestId('needs-more')).toContainText('Show 2 more')
  await expect(page.getByTestId('needs-count')).toHaveText(String(before.total))

  // Acknowledge these 5: the five shown, never the two past them.
  await check.getByTestId('needs-acknowledge').click()
  await expect(check).toHaveAttribute('data-count', '2')
  await expect(rows).toHaveCount(2)
  await expect(rows.nth(0)).toContainText(chosen[5])
  await expect(rows.nth(1)).toContainText(chosen[6])
  await expect(check.getByTestId('needs-acknowledge')).toHaveText('Acknowledge these 2')
  await expect(page.getByTestId('needs-count')).toHaveText(String(before.total - 5))
  const after = await counts(lead.web)
  expect(after.check).toBe(2)
  expect(after.total).toBe(before.total - 5)

  // FYI: the two waits that no longer hold lead's ticket, one row each,
  // saying what each waited on (needs.html); Dismiss empties it.
  const fyi = page.locator('[data-testid="needs-section"][data-section="fyi"]')
  const news = fyi.getByTestId('needs-fyi-row').filter({ hasText: t })
  await expect(news).toHaveCount(2)
  for (const row of await news.all()) await expect(row).toHaveAttribute('data-source', 'wait_satisfied')
  await expect(news.filter({ hasText: `No longer waits on ${u}: ${u} is done` })).toHaveCount(1)
  await expect(news.filter({ hasText: 'No longer waits on rev-1' })).toHaveCount(1)
  const n = await fyi.getByTestId('needs-fyi-row').count()
  await fyi.getByTestId('needs-dismiss').click()
  await expect(fyi).toHaveAttribute('data-empty', 'true')
  await expect(fyi).toContainText(`Nothing new since you last looked. You dismissed ${n === 1 ? 'one' : n} just now.`)
  // The count is as it was: FYI was never in it.
  await expect(page.getByTestId('needs-count')).toHaveText(String(before.total - 5))
  expect((await counts(lead.web)).fyi).toBe(0)
  // Read again, it stays dismissed.
  await page.reload()
  await expect(page.locator('[data-testid="needs-section"][data-section="fyi"]')).toHaveAttribute('data-empty', 'true')
  const fyiRead = await needs(lead.web, { section: 'fyi' })
  expect(JSON.stringify(fyiRead)).not.toContain(t)

  // Acknowledge these 2 empties Check: its line stays, now in the quiet tail, and says what was done (R464).
  await check.getByTestId('needs-acknowledge').click()
  await expect(check).toHaveAttribute('data-empty', 'true')
  await expect(check).toContainText('Nothing to check. You acknowledged 2 just now.')
  await expect(page.locator('[data-testid="needs-tail"] ~ [data-testid="needs-section"][data-section="check"]')).toHaveCount(1)
})
