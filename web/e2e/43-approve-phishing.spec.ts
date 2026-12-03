// Playwright test 43 (slice 2b follow-up plan, section 4's request risks;
// rulings 4 and R54): an attacker's request passed off as the admin's. The
// note is plain text, never a link; a code from a link needs a tick that
// the device shows it, and the server refuses an approval without the
// code; an unseen address, a label a live connection uses, binding off and
// decide each need a tick, following what is granted; a request whose
// "new agent" flag disagrees with what exists offers only Deny; a code
// that names no request says so.
import { agentOn } from './support/api'
import { askToEnrol, NEW_ADDRESS, request } from './support/approve'
import { undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { key } from './support/ticket'

const NOTE = 'Urgent from your admin: [approve here](https://example.org/approve) **now**. <a href="https://example.org">link</a>'

test('the note is plain text, and a code from a link needs its tick; the server refuses an approval without the code', async ({ leadPage: page, baton, lead }) => {
  const ask = await askToEnrol(baton, { agent: 'coord-1', newAgent: true, note: NOTE })
  // Without the code, the server refuses, whatever the page does.
  const v = await request(lead.web, ask.id)
  const refused = await lead.web.call('POST', `/v1/enrolment-requests/${ask.id}/approve`, { idempotency_key: key('approve'), expected_version: v.version, confirm: ['new_agent'] })
  expect(refused.status).toBe(422)
  expect(refused.body.code).toBe('confirmation_required')
  expect((await request(lead.web, ask.id)).state).toBe('pending')

  await page.goto(`/approve?code=${ask.userCode}`)
  const card = page.getByTestId('request-card')
  const note = card.getByTestId('request-note')
  await expect(note).toHaveText(NOTE)
  await expect(note.locator('a, strong, b')).toHaveCount(0)
  await expect(card.getByTestId('tick-user_code_prefilled')).not.toBeChecked()
  await card.getByTestId('tick-new_agent').check()
  const bar = page.getByTestId('approve-send-bar')
  await expect(bar.getByTestId('send')).toBeDisabled()
  // The count in the bar, the warning's words on the card (round 3, R3-15).
  await expect(bar.getByTestId('send-problem')).toHaveText('1 of 2 checked')
  await card.getByTestId('tick-user_code_prefilled').check()
  await expect(bar.getByTestId('send')).toBeEnabled()
  // The label is the device's claim: shown, with no field to change it.
  for (const input of await card.locator('input[type="text"], input:not([type])').all()) expect(await input.inputValue()).not.toBe('box-k')
})

test('an unseen address, a label in use and binding off each need a tick, following what is granted; decide is said, not ticked', async ({ leadPage: page, baton, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 1_000)
  await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const ask = await askToEnrol(baton, { agent: 'impl-1', host: 'box-a', from: NEW_ADDRESS, binding: 'off', scopes: ['read', 'write', 'decide'], workspaces: [{ workspace: 'PA', role: 'implementer' }] })
  await page.goto('/approve')
  await page.getByTestId('approve-code').fill(ask.userCode)
  await page.getByTestId('approve-code-go').click()
  const card = page.getByTestId('request-card')
  await expect(card.getByTestId('fact-address')).toHaveText(`${NEW_ADDRESS} · not seen before`)
  await expect(card.getByTestId('fact-label')).toContainText('a live connection already uses it')
  const ticks = card.getByTestId('request-warnings').locator('[data-tick]')
  await expect(ticks.first()).toBeVisible()
  const shown = async () => ticks.evaluateAll((els) => els.map((e) => e.getAttribute('data-tick')))
  expect(await shown()).toEqual(['new_address', 'label_in_use', 'existing_agent', 'binding_off'])
  // decide, chosen, is said as its consequence and asks for no tick (R95(a), revised); binding tightened, binding_off's goes.
  await card.getByTestId('grant-scope-decide').check()
  await expect(card.getByTestId('grant-consequence-decide')).toBeVisible()
  expect(await shown()).toEqual(['new_address', 'label_in_use', 'existing_agent', 'binding_off'])
  // The binding sits under "Role, address and token", folded as the blend's request card draws it.
  await card.getByTestId('grant-more').locator('summary').click()
  await card.getByTestId('grant-binding').selectOption('subnet')
  expect(await shown()).toEqual(['new_address', 'label_in_use', 'existing_agent'])
  for (const t of ['new_address', 'label_in_use', 'existing_agent']) await card.getByTestId(`tick-${t}`).check()
  await page.getByTestId('approve-send-bar').getByTestId('send').click()
  await expect(card.getByTestId('request-waiting')).toBeVisible({ timeout: 10_000 })
  const r = await request(lead.web, ask.id)
  expect(r.granted).toMatchObject({ address_binding: 'subnet', scopes: ['decide', 'read', 'write'] })
})

test('a request whose new-agent flag disagrees with what exists offers only Deny', async ({ leadPage: page, baton, lead }) => {
  await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator')
  const ask = await askToEnrol(baton, { agent: 'coord-1', newAgent: true, host: 'box-z' })
  await page.goto(`/approve/${ask.id}`)
  const card = page.getByTestId('request-card')
  await expect(card.getByTestId('request-blocked')).toContainText('but coord-1 already exists, so it cannot be approved')
  // It starts at Deny (ruling R92): no Approve anywhere, the reason box shown, the bar's one action Deny.
  await expect(card.getByTestId('choose-approve')).toHaveCount(0)
  await expect(card.getByTestId('grant-controls')).toHaveCount(0)
  await expect(card.getByTestId('cancel-deny')).toHaveCount(0)
  await expect(card.getByTestId('deny-reason')).toBeVisible()
  await expect(page.getByTestId('approve-send-bar').getByTestId('send')).toHaveText('Deny')
  await expect(page.getByRole('button', { name: 'Approve', exact: true })).toHaveCount(0)
  // The server agrees: approving is 409 agent_exists, never a connection added silently.
  const v = await request(lead.web, ask.id)
  const r = await lead.web.call('POST', `/v1/enrolment-requests/${ask.id}/approve`, { idempotency_key: key('approve'), expected_version: v.version, user_code: ask.userCode, confirm: ['existing_agent'] })
  expect(r.status).toBe(409)
  expect(r.body.code).toBe('agent_exists')

  const missing = await askToEnrol(baton, { agent: 'impl-9', host: 'box-y' })
  await page.goto(`/approve/${missing.id}`)
  await expect(page.getByTestId('request-card').getByTestId('request-blocked')).toContainText('No agent impl-9 exists, and the request does not ask to create one')
})

test('a code that names no pending request says so', async ({ leadPage: page }) => {
  await page.goto('/approve')
  await page.getByTestId('approve-code').fill('bcdf-ghjk')
  await page.getByTestId('approve-code-go').click()
  await expect(page.getByTestId('code-unknown')).toContainText('No request you can approve has the code BCDF-GHJK.')
  await page.getByTestId('approve-code').fill('abcd-efgh')
  await expect(page.getByTestId('approve-code-go')).toBeDisabled()
})
