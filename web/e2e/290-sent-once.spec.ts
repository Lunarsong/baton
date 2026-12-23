// What a person sends is stored once (BAT-233): the reply to a question
// asked from the web is lost on the way back, the dialog says the server
// could not be reached, and Ask again sends the same question under the same
// key, so the ticket holds one question. Asked twice in one press of Cmd or
// Ctrl+Enter held down, it is one question too.
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { assign } from './support/needs'
import { newTicket, openTicket } from './support/ticket'

test('a question whose reply was lost is stored once when Ask is pressed again, and once for Enter held down @webkit', async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  const t = await newTicket(lead.web, 'The receipt page')
  await assign(lead.web, t, ['impl-2'])
  const questions = async () =>
    (want(await lead.web.call('GET', `/v1/tickets/${t}/entries`, undefined, { state: 'all', limit: 20 }), 200, 'entry.list').entries as { type: string; excerpt?: string }[]).filter((e) => e.type === 'question')
  const keys: string[] = []
  let lose = true
  await page.route(`**/v1/tickets/${t}/entries`, async (r) => {
    if (r.request().method() !== 'POST') return r.continue()
    keys.push((r.request().postDataJSON() as { idempotency_key: string }).idempotency_key)
    if (!lose) return r.continue()
    lose = false
    // Stored, and its reply lost.
    await r.fetch()
    await r.abort('connectionreset')
  })
  await openTicket(page, t)
  const dlg = page.getByTestId('ask-dialog')
  const open = () =>
    expect(async () => {
      if (!(await dlg.isVisible())) await page.keyboard.press('q')
      await expect(dlg).toBeVisible({ timeout: 1000 })
    }).toPass({ timeout: 10_000 })
  await open()
  await dlg.getByLabel('Question', { exact: true }).fill('Which receipt layout ships?')
  await dlg.getByTestId('ask-submit').click()
  await expect(dlg.getByRole('alert')).toContainText('could not be reached')
  expect(await questions()).toHaveLength(1)
  await dlg.getByTestId('ask-submit').click()
  await expect(dlg).toBeHidden()
  await expect(page.getByTestId('toast').filter({ hasText: 'Asked impl-2.' })).toBeVisible()
  expect(keys).toHaveLength(2)
  expect(keys[1]).toBe(keys[0])
  expect(await questions()).toHaveLength(1)

  // Two presses at once: one request.
  await open()
  await dlg.getByLabel('Question', { exact: true }).fill('And which one after it?')
  await dlg.locator('#ask-form').evaluate((f: HTMLFormElement) => {
    f.requestSubmit()
    f.requestSubmit()
  })
  await expect(dlg).toBeHidden()
  expect(keys).toHaveLength(3)
  expect(await questions()).toHaveLength(2)
})
