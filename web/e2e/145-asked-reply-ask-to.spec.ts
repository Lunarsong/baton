// R306. You asked offers Accept on a reply: lead's open question with impl-2's
// note after it shows that note as impl-2's reply, with when it came, and
// Accept marks the question answered with it; the row leaves. Ask opened on
// a ticket an agent holds starts its To at the holder.
import { agentOn, want } from './support/api'
import { oneHeld } from './support/claims'
import { expect, test } from './support/fixtures'
import { append, newTicket, openTicket } from './support/ticket'

const Q = 'Did October’s export include refunds?'
const R = 'Yes. Refunds are rows with a negative total, in the same file.'

test('You asked: an open question’s reply, with Accept, which marks the question answered with it', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  const t = await newTicket(lead.web, 'Export last month’s orders', { goal: 'October’s orders exported for the accounts.' })
  const q = await append(lead.web, t, { type: 'question', body: Q, fields: { addressee: 'impl-2' } })
  const reply = await append(impl.session, t, { type: 'note', body: R })
  await page.goto('/')
  const sec = page.locator('[data-testid="needs-section"][data-section="answer"]')
  const fold = sec.getByTestId('needs-asked')
  await expect(fold).toHaveText(/You asked\s*1\s*· not counted/)
  if ((await fold.getAttribute('aria-expanded')) !== 'true') await fold.click()
  const row = sec.locator(`li[data-object="${q}"]`)
  await expect(row.getByTestId('needs-row-meta')).toHaveText(/^to impl-2asked \d\d:\d\dreplied \d\d:\d\d$/)
  await expect(row.getByTestId('needs-answer')).toHaveText(`impl-2’s reply:${R}`)
  await expect(row.getByTestId('needs-reply')).toBeVisible()
  await expect(row.getByTestId('needs-reopen')).toBeVisible()
  await row.getByTestId('needs-accept').click()
  await expect(page.getByRole('status').filter({ hasText: `You accepted impl-2’s reply as the answer on ${t}.` })).toBeVisible()
  await expect(row).toHaveCount(0)
  const got = want(await lead.web.call('GET', `/v1/tickets/${t}/entries/${q}`), 200, 'entry.get')
  expect(got.entry).toMatchObject({ state: 'answered', resolution: { entry: reply } })
})

test('Ask on a ticket an agent holds starts To at Automatic, whose line names the holder and why', async ({ leadPage: page, lead }) => {
  const { held } = await oneHeld(lead.web)
  await openTicket(page, held)
  await page.keyboard.press('q')
  const dlg = page.getByTestId('ask-dialog')
  await expect(dlg.getByTestId('ask-about-this')).toBeChecked()
  const to = dlg.getByTestId('ask-to')
  await expect(to.getByTestId('picker-open')).toContainText('Automatic')
  await expect(to.locator('[id$="-hint"]')).toHaveText("Goes to impl-1: impl-1 holds this ticket's claim.")
})
