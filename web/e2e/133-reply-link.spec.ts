// The Dashboard's Reply opens the ticket with the reply composer on the
// question (hotfix batch 13, part 4). Reply links to /t/KEY?reply=Q; the
// ticket takes ?reply out of the address and opens the composer once it
// has read the question. impl-2's question to lead, from Answer's row: an
// answer to it, even once answered: only the viewer's own question makes
// the note. Lead's own question to impl-2, answered, from You asked's
// row: a note naming impl-2, which posts as R268 says (support/reply).
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { postsReply } from './support/reply'
import { append, key as idemKey, newTicket } from './support/ticket'

const ASK = 'Which month should the export cover: October, or October and November?'
const Q = 'Did October’s export include refunds?'
const A = 'Yes. Refunds are rows with a negative total: 214 of them, in the same file.'

const row = (page: Page, q: string) => page.locator('[data-testid="needs-section"][data-section="answer"]').locator(`li[data-object="${q}"]`)

async function opensOn(page: Page, t: string, words: string) {
  const composer = page.getByRole('dialog')
  await expect(composer).toContainText(words)
  await expect(page).toHaveURL(new RegExp(`/t/${t}$`))
  await composer.getByRole('button', { name: 'Cancel' }).click()
  await expect(composer).toHaveCount(0)
}

test('Answer’s row: Reply opens impl-2’s question to lead in the composer on the ticket', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  const t = await newTicket(lead.web, 'Export last month’s orders', { goal: 'October’s orders exported for the accounts.' })
  const q = await append(impl.session, t, { type: 'question', body: ASK, fields: { addressee: 'lead' } })
  await page.goto('/')
  const reply = row(page, q).getByTestId('needs-reply')
  await expect(reply).toHaveAttribute('href', `/t/${t}?reply=${q}`)
  await reply.click()
  await opensOn(page, t, ASK)
})

test('?reply on impl-2’s question to lead, answered already, still opens an answer to it, never a note', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  const t = await newTicket(lead.web, 'Export last month’s orders', { goal: 'October’s orders exported for the accounts.' })
  const q = await append(impl.session, t, { type: 'question', body: ASK, fields: { addressee: 'lead' } })
  await append(lead.web, t, { type: 'answer', body: 'October only.', fields: { target: q } })
  await page.goto(`/t/${t}?reply=${q}`)
  await opensOn(page, t, ASK)
})

test('You asked’s row: Reply opens a note naming impl-2 on the ticket; posted, it wakes impl-2’s wait, the question stays answered and the count drops', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  const t = want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { title: Q, type: 'task', priority: 'normal', labels: ['question'], assignees: ['impl-2'], idempotency_key: idemKey('create') }), 201, 'ticket.create').ticket.key as string
  const q = await append(lead.web, t, { type: 'question', body: Q, fields: { addressee: 'impl-2' } })
  const a = await append(impl.session, t, { type: 'answer', body: A, fields: { target: q } })
  await page.goto('/')
  const reply = row(page, q).getByTestId('needs-reply')
  await expect(reply).toHaveAttribute('href', `/t/${t}?reply=${q}`)
  await reply.click()
  await expect(page).toHaveURL(new RegExp(`/t/${t}$`))
  await postsReply(page, lead.web, impl, t, q, a)
  await page.goto('/')
  await expect(row(page, q)).toHaveCount(0)
})
