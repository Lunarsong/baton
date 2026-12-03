// Playwright test 46 (slice 2b follow-up plan, section 6; ruling R50): the
// Decisions card shows "Others may answer", on by default; an admin's
// switch, saved with the card, sends config.change with the whole config
// and that one setting changed, a recorded config version. The facts are the server's: with the
// setting on, a second human with the kind's authority answers a request
// addressed to lead; switched off, the next such answer is 403
// not_addressee naming lead. A member sees the setting without the switch.
import { agentOn, humanOn, want } from './support/api'
import { config } from './support/approve'
import { answer, raise } from './support/decision'
import { expect, test } from './support/fixtures'

test('an admin turns "Others may answer" off; another human then cannot answer a request addressed to lead', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const pat = await humanOn(lead.web, 'PA', 'pat', 'member', ['owner'])
  const first = await raise(impl.session, { question: 'Round each line, or the total?', addressee: 'lead' })
  want(await answer(pat, first.key, { kind: 'option', option: 'A' }), 201, 'pat answers a request to lead while others may answer')

  const before = await config(lead.web)
  expect(before.config.others_may_answer).toBeUndefined()
  await page.goto('/w/PA/admin/config#decisions')
  const setting = page.getByTestId('others-may-answer')
  await expect(setting).toHaveAttribute('data-on', 'true')
  // The kit's switch, as account.html draws one: the setting's name, and its state in the switch.
  await expect(setting).toContainText('Others may answer')
  const sw = setting.getByRole('switch')
  await expect(sw).toBeChecked()
  await sw.click()
  await expect(setting).toHaveAttribute('data-on', 'false', { timeout: 10_000 })
  await expect(setting).toContainText('Only the human a request is addressed to may answer it')
  await page.getByTestId('cfg-card-decisions').getByTestId('cfg-save').click()
  await expect(page.getByTestId('cfg-sum-decisions')).toContainText('only the one asked answers')
  // The JSON now holds the saved config.
  await page.getByTestId('cfg-json').click()
  await expect(page.getByLabel('Config (JSON)')).toHaveValue(/"others_may_answer": false/)

  // One setting changed, nothing else, as a recorded config version.
  const after = await config(lead.web)
  expect(after.config_version).toBe(before.config_version + 1)
  expect(after.config).toEqual({ ...before.config, others_may_answer: false })

  const second = await raise(impl.session, { question: 'List the discount above the gift card?', addressee: 'lead' })
  const refused = await answer(pat, second.key, { kind: 'option', option: 'A' })
  expect(refused.status).toBe(403)
  expect(refused.body.code).toBe('not_addressee')
  expect(JSON.stringify(refused.body.who_can)).toContain('lead')
  want(await answer(lead.web, second.key, { kind: 'option', option: 'B' }), 201, 'lead, the addressee, answers')

  // The card's Save waits while the JSON holds an unsaved edit.
  await page.getByLabel('Config (JSON)').fill(JSON.stringify({ ...after.config, labels: ['x'] }, null, 2))
  await page.getByTestId('cfg-back').click()
  await page.getByTestId('cfg-edit-decisions').click()
  await sw.click()
  const card = page.getByTestId('cfg-card-decisions')
  await expect(card.getByTestId('cfg-save')).toBeDisabled()
  await expect(card).toContainText('Save or discard the JSON edits first (Edit as JSON).')
})

test('a member reads the setting, with no switch, and has no request or proposal to approve', async ({ page, context, baton, lead }) => {
  const pat = await humanOn(lead.web, 'PA', 'pat', 'member', ['owner'])
  await context.addCookies([pat.browserCookie(baton.url)])
  await page.goto('/w/PA/admin/config#decisions')
  const setting = page.getByTestId('others-may-answer')
  await expect(setting).toContainText('Others may answer: on')
  await expect(setting).toContainText('Only an admin of PA may change it.')
  await expect(setting.getByRole('switch')).toHaveCount(0)

  // Decide's Approve tab, for a member, holds no request or proposal and no
  // refusal; only the demo's ticket waiting for approval, which any human
  // member may approve (slice 2c plan, section 0), opening its review step.
  expect((await pat.call('GET', '/v1/enrolment-requests')).status).toBe(200)
  expect((await pat.call('GET', '/v1/proposals')).status).toBe(200)
  await page.goto('/decide?tab=approve')
  await expect(page.getByRole('tab', { name: /Approve/ })).toContainText('1')
  await expect(page.getByTestId('approve-tab').getByTestId('approve-review')).toHaveCount(1)
  await expect(page.locator('[data-testid="approve-row"][data-kind="request"], [data-testid="approve-row"][data-kind="proposal"]')).toHaveCount(0)
  await expect(page.getByRole('main').getByRole('alert')).toHaveCount(0)
})
