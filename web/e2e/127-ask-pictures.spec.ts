// Pictures in a question (R249): the Ask dialog's question takes a pasted
// picture as New ticket's description does. It is held in the browser until
// Ask, then stored on the ticket the question lands on, this ticket or the
// new question ticket, and the question cites it.
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { pickIn } from './support/picker'
import type { Lead } from './support/fixtures'
import { demoFile, pasteFile, ready } from './support/pictures'
import { newTicket, openTicket } from './support/ticket'

const HELD = /!\[Screenshot \d\d:\d\d\]\(attachment:(at_0000000000[0-9A-HJKMNP-TV-Z]{16})\)/
const STORED = /!\[Screenshot \d\d:\d\d\]\(attachment:(at_[0-9A-HJKMNP-TV-Z]{26})\)/
const Q = 'Is this receipt’s total right? '
const QX = Q.replace('?', '\\?')

/** Opens Ask with q, asks impl-2, and writes the question with a picture pasted after it: held, not sent. */
async function askWithPicture(page: Page) {
  await page.keyboard.press('q')
  const dlg = page.getByTestId('ask-dialog')
  await expect(dlg).toBeVisible()
  await pickIn(dlg.getByTestId('ask-to'), 'impl-2')
  const box = dlg.getByTestId('ask-text')
  await box.click()
  await box.pressSequentially(Q)
  await pasteFile(page, '[data-testid="ask-text"]', await demoFile('receipt-after.png'))
  const chip = dlg.getByTestId('upload-chip')
  await expect(chip).toHaveAttribute('data-state', 'held')
  await expect(chip).toContainText('Kept in this browser until you ask')
  await expect(box).toHaveValue(new RegExp(`^${QX}${HELD.source}$`))
  return { dlg, held: HELD.exec(await box.inputValue())![1] }
}

/** The question on the ticket cites a stored picture of that ticket, drawn in its entry. */
async function citesStored(page: Page, lead: Lead, key: string, held: string) {
  const r = await lead.web.call('GET', `/v1/tickets/${key}/entries`, undefined, { state: 'all', limit: 20 })
  const [q] = (want(r, 200, 'entry.list').entries as { id: string; type: string }[]).filter((e) => e.type === 'question')
  const body = want(await lead.web.call('GET', `/v1/tickets/${key}/entries/${q.id}`), 200, 'entry.get').entry.body as string
  expect(body).toMatch(new RegExp(`^${QX}${STORED.source}$`))
  const id = STORED.exec(body)![1]
  expect(id).not.toBe(held)
  const list = want(await lead.web.call('GET', `/v1/tickets/${key}/attachments`), 200, 'attachment.list').attachments as { id: string }[]
  expect(list.map((a) => a.id)).toEqual([id])
  await ready(lead.web, key, id)
  await page.reload()
  await expect(page.locator(`[data-entry="${q.id}"] [data-picture="${id}"] img`)).toHaveAttribute('src', new RegExp(`/v1/tickets/${key}/attachments/${id}/thumbnail`))
}

test('a picture pasted into a question from the Dashboard is held until Ask, then stored on the new question ticket and cited by the question', async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  await page.goto('/?ws=PA')
  await expect(page.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeVisible()
  const { dlg, held } = await askWithPicture(page)
  await expect(dlg.getByTestId('ask-about-new')).toBeChecked()
  await dlg.getByTestId('ask-submit').click()
  await expect(page).toHaveURL(/\/t\/PA-\d+$/)
  const key = /\/t\/(PA-\d+)$/.exec(page.url())![1]
  const t = want(await lead.web.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket
  expect(t.title).toBe(Q.trim())
  await citesStored(page, lead, key, held)
})

test('a picture pasted into a question on a ticket is stored on that ticket and cited by the question', async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  const key = await newTicket(lead.web, 'The October receipts')
  await openTicket(page, key)
  const { dlg, held } = await askWithPicture(page)
  await expect(dlg.getByTestId('ask-about-this')).toBeChecked()
  await dlg.getByTestId('ask-submit').click()
  await expect(dlg).toBeHidden()
  await citesStored(page, lead, key, held)
})
