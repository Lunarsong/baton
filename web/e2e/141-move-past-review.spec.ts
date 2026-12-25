// Playwright test 141 (R303): on a workspace whose move from in-review to
// awaiting-approval needs a review by someone else (review_by_other, which
// an admin ticks; R302), a person the refusal's who_can names is offered
// "Move without that review". Cancel moves nothing; the offer sends the
// move again with confirm_review, and the event records it self-reviewed.
// With BATON_SCREENS set, the offer is captured on a desktop, Slate light.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { want } from './support/api'
import { withReviewByOther } from './support/workflow'
import { move } from './support/decision'
import { expect, test } from './support/fixtures'
import { newTicket, openTicket, pickMove, setLook } from './support/ticket'

test('a person moves past a required review on the record @webkit', async ({ leadPage: page, lead }) => {
  const cfg = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: cfg.config_version, config: withReviewByOther(cfg.config) }), 200, 'config.change')
  const t = await newTicket(lead.web, 'Review: round the voucher total to the cent', { goal: 'Voucher totals are rounded to the cent.' })
  want(await move(lead.web, t, 'ready'), 200, 'ticket.transition to ready')
  want(await move(lead.web, t, 'in-progress'), 200, 'ticket.transition to in-progress')
  const fields = { head_revision: '5c81d2e', verification: [{ check: 'unit tests', result: 'pass', evidence: '9 of 9 passed' }] }
  want(await move(lead.web, t, 'in-review', { fields }), 200, 'ticket.transition to in-review')

  await openTicket(page, t)
  await pickMove(page, t, 'awaiting-approval')
  const dialog = page.getByRole('dialog', { name: `${t} needs a review first` })
  await expect(dialog.getByTestId('review-required')).toContainText('needs a READY review from someone who has not held it since its work began')
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByTestId('ticket-state')).toContainText('In review')

  await pickMove(page, t, 'awaiting-approval')
  await page.getByRole('dialog', { name: `${t} needs a review first` }).getByRole('button', { name: 'Move without that review', exact: true }).click()
  await expect(page.getByTestId('ticket-state')).toContainText('Awaiting approval')
  const feed = want(await lead.web.call('GET', `/v1/workspaces/PA/events?ticket=${t}&types=ticket.transitioned&full=true`), 200, 'event.read')
  expect(feed.events.at(-1)?.data).toMatchObject({ from: 'in-review', to: 'awaiting-approval', self_reviewed: true })
})

test('move past review screen', async ({ leadPage: page, lead }, info) => {
  const out = process.env.BATON_SCREENS
  test.skip(!out || info.project.name !== 'desktop', 'captured with BATON_SCREENS, on a desktop')
  const dir = join(out!, info.project.name, 'slate-light')
  mkdirSync(dir, { recursive: true })
  const cfg = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: cfg.config_version, config: withReviewByOther(cfg.config) }), 200, 'config.change')
  const t = await newTicket(lead.web, 'Review: round the voucher total to the cent', { goal: 'Voucher totals are rounded to the cent.' })
  for (const to of ['ready', 'in-progress']) want(await move(lead.web, t, to), 200, `ticket.transition to ${to}`)
  const fields = { head_revision: '5c81d2e', verification: [{ check: 'unit tests', result: 'pass', evidence: '9 of 9 passed' }] }
  want(await move(lead.web, t, 'in-review', { fields }), 200, 'ticket.transition to in-review')
  await setLook(lead, 'light')
  await openTicket(page, t)
  await pickMove(page, t, 'awaiting-approval')
  const dialog = page.getByRole('dialog', { name: `${t} needs a review first` })
  await expect(dialog.getByRole('button', { name: 'Move without that review', exact: true })).toBeVisible()
  await page.waitForTimeout(300)
  await page.screenshot({ path: join(dir, '04-move-without-review.png') })
  await dialog.screenshot({ path: join(dir, '04-move-without-review-dialog.png') })
})
