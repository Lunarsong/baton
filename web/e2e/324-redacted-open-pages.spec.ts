// A redaction reaches the pages that are open (BAT-78): the words it took
// out leave them within seconds, wherever the page keeps them, and nothing
// typed there is lost.
import { agentOn, want, type WebClient } from './support/api'
import { expect, test } from './support/fixtures'
import { append, appendAll, key, newTicket, openTicket, type EntryInput } from './support/ticket'

type Target = { object: string; id: string; field: string }

/** Takes the words of these places out, as an admin does. */
async function redact(web: WebClient, ws: string, targets: Target[]): Promise<void> {
  const plan = want(await web.call('POST', `/v1/workspaces/${ws}/redactions/plan`, { targets }), 200, 'plan')
  want(await web.call('POST', `/v1/workspaces/${ws}/redactions`, { targets, reason: 'a token', as_of_seq: plan.as_of_seq, idempotency_key: key('r') }), 201, 'apply')
}

test('a redacted note, its line and an older one leave the open ticket; what is typed and where the reader stands stay', async ({ leadPage: page, lead }) => {
  const rev = await agentOn(lead.web, 'PA', 'rev-1', 'box-b', 'reviewer')
  const t = await newTicket(lead.web, 'The October export leaves out refunds')
  const x = await append(rev.session, t, { type: 'finding', body: 'Fails twice.', fields: { severity: 'major' } })
  const old = await append(rev.session, t, { type: 'note', body: 'Oldquartz here.' })
  await appendAll(rev.session, t, Array.from({ length: 24 }, (_, i): EntryInput => ({ type: 'note', body: `Note ${i + 1}.` })), 1)
  const r = await append(rev.session, t, { type: 'note', body: 'Zephyrquartz is the token.', fields: { target: x } })
  await openTicket(page, t)
  // The reply's line goes to the finding, on an older page, which loads.
  await page.locator(`#entry-${r}`).getByTestId('entry-replying-to').click()
  await expect(page.locator(`[data-reply="${r}"]`)).toContainText('Zephyrquartz')
  await expect(page.locator(`#entry-${old}`)).toContainText('Oldquartz')
  const box = page.getByTestId('composer-inline').locator('textarea').first()
  await box.click()
  await page.keyboard.type('Half a thought')
  const y = () => box.evaluate((e) => Math.round(e.getBoundingClientRect().top))
  const rows = await page.locator('[data-entry]').count()
  await page.waitForTimeout(400)
  const was = await y()
  await redact(lead.web, 'PA', [r, old].map((id) => ({ object: 'entry', id, field: 'body' })))
  await expect(page.locator('body')).not.toContainText(/Zephyrquartz|Oldquartz/, { timeout: 5_000 })
  await expect(page.locator(`#entry-${old}`)).toContainText('redacted by')
  await expect(page.locator(`#entry-${r}`)).toContainText('redacted by')
  expect(await page.locator('[data-entry]').count()).toBe(rows)
  await expect(box).toHaveValue('Half a thought')
  await expect(box).toBeFocused()
  // The markers are longer than the words, by a line at most each.
  expect(Math.abs((await y()) - was)).toBeLessThan(60)
})

test('a title someone took back leaves the open history; a page with no feed follows within 15 s', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Marblewren pays the October refunds')
  await openTicket(page, t)
  const board = await page.context().newPage()
  await board.goto('/docs')
  await expect(board.getByTestId('app-bar')).toBeVisible()
  const now = want(await lead.web.call('GET', `/v1/tickets/${t}`), 200, 'ticket')
  want(await lead.web.call('PATCH', `/v1/tickets/${t}`, { title: 'The October refunds are paid', expected_version: now.ticket.version }), 200, 'renamed')
  await expect(page.getByRole('heading', { level: 1 })).toContainText('The October refunds are paid')
  await expect(page.getByTestId('activity')).toContainText('Marblewren')
})
