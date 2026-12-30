// An approval of a change proposed before a redaction (BAT-318): the words
// it saves may be the ones taken out, so the first Approve saves nothing
// and says what was redacted, where the approver is. Approve again goes on;
// Deny… goes back. In a batch only that card waits.
import type { Locator, Page } from '@playwright/test'
import { agentOn, want, type WebClient } from './support/api'
import { proposal, propose } from './support/approve'
import { undoWindow } from './support/decision'
import { PROPOSED, proposed } from './support/docProposal'
import { expect, test } from './support/fixtures'
import { goalTicket } from './support/needs'
import { key, writeDb } from './support/ticket'

async function redact(web: WebClient, target: { object: string; id: string; field: string }): Promise<void> {
  const plan = want(await web.call('POST', '/v1/workspaces/PA/redactions/plan', { targets: [target] }), 200, 'plan')
  want(await web.call('POST', '/v1/workspaces/PA/redactions', { targets: [target], reason: 'a token', as_of_seq: plan.as_of_seq, idempotency_key: key('r') }), 201, 'apply')
}

/** The refusal in people's words: what was redacted, by whom, and both ways on; never the request's member. */
async function told(where: Page | Locator, what: RegExp, back = /Deny it/) {
  const notice = where.getByTestId('approve-redacted')
  await expect(notice).toContainText(what)
  await expect(notice).toContainText(/redacted by lead/)
  await expect(notice).toContainText(/Approve again/)
  await expect(notice).toContainText(back)
  await expect(notice.getByText(/over_redacted/)).toBeHidden()
}

const approve = (page: Page) => page.getByTestId('proposal-send-bar').getByRole('button', { name: 'Approve' })

/** A ticket with an item, and the item as it stands. */
async function withItem(web: WebClient, text: string) {
  const t = await goalTicket(web, `Pay the desk: ${text}`)
  const id = want(await web.call('POST', `/v1/tickets/${t}/items`, { text, idempotency_key: key('i') }), 201, 'item.add').item.id as string
  const now = async () => (want(await web.call('GET', `/v1/tickets/${t}/items?state=all`), 200, 'items').items as { id: string; text: string }[]).find((i) => i.id === id)!.text
  return { t, id, now }
}

test('an item’s change and a document’s: Approve says what was redacted and saves nothing, and Approve again saves it @webkit', async ({ leadPage: page, lead, baton }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 0)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-c', 'coordinator', ['read', 'write', 'propose'])
  const it = await withItem(lead.web, 'Call Marblewren')
  const k = await propose(coord.session, 'PA', 'item.update', { expected_version: 1, fields: { text: 'Call Marblewren twice' } }, { key: it.t, id: it.id })
  await page.goto(`/p/${k}`)
  await expect(page.getByTestId('item-proposal')).toContainText('Marblewren')
  await redact(lead.web, { object: 'item', id: it.id, field: 'text' })
  await approve(page).click()
  await told(page, /item/i)
  // What it changes is read again, so the words it puts back show as put in.
  await expect(page.getByTestId('item-proposal').locator('del')).toContainText('redacted')
  expect(await it.now()).toMatch(/^redacted by lead/)
  expect((await proposal(lead.web, k)).state).toBe('pending')
  await approve(page).click()
  await expect(page.getByTestId('proposal-approved')).toBeVisible()
  await expect(page.getByTestId('approve-redacted')).toHaveCount(0)
  expect(await it.now()).toBe('Call Marblewren twice')

  // A document's edit, approved as proposed.
  const d = await proposed(lead.web, 'box-330')
  const version = async () => want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${d.key}`), 200, 'doc').version as number
  await page.goto(`/w/PA/docs/${d.key}?proposal=${d.proposal}`)
  await expect(page.getByTestId('doc-proposal-diff')).toBeVisible()
  await redact(lead.web, { object: 'document_version', id: await writeDb(baton, "SELECT id FROM document_version WHERE text LIKE '%as we settled%'"), field: 'text' })
  await approve(page).click()
  await told(page, /document/i)
  await expect(page.getByTestId('doc-proposal-diff')).toContainText('redacted by lead')
  expect(await version()).toBe(1)
  await approve(page).click()
  await expect(page.getByTestId('doc-proposal-after').last()).toContainText('Open the document')
  expect(await version()).toBe(2)

  // And with edits of the approver's own: their text stays through the refusal.
  // On a phone the review offers none.
  if (test.info().project.name === 'phone') return
  const again = want(await d.plan.call('POST', `/v1/workspaces/PA/docs/${d.key}/proposals`, { read: 2, text: PROPOSED.replace('30 days', '60 days'), sections: [d.order], reason: 'Longer.', idempotency_key: 'p330' }), 201, 'doc.propose').proposal as string
  await page.goto(`/w/PA/docs/${d.key}?proposal=${again}`)
  await page.getByTestId('doc-proposal-edit').click()
  const box = page.locator('#doc-proposal-text')
  await box.fill(PROPOSED.replace('30 days', '45 days'))
  await redact(lead.web, { object: 'document_version', id: await writeDb(baton, 'SELECT id FROM document_version WHERE number = 2'), field: 'text' })
  await approve(page).click()
  await told(page, /document/i, /take them out/)
  await expect(box).toHaveValue(/45 days/)
  expect(await version()).toBe(2)
  await approve(page).click()
  await expect(page.getByTestId('doc-proposal-after').last()).toContainText('Open the document')
  expect(await version()).toBe(3)
})

test('a batch: the approval a redaction stops waits on its card, the others are made, and it goes on or back from there', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 0)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-c', 'coordinator', ['read', 'write', 'propose'])
  const [a, b, c, d] = [await withItem(lead.web, 'Count the till'), await withItem(lead.web, 'Lock the door'), await withItem(lead.web, 'Ask Marblewren'), await withItem(lead.web, 'Pay Marblewren')]
  const change = (x: { t: string; id: string }, text: string) => propose(coord.session, 'PA', 'item.update', { expected_version: 1, fields: { text } }, { key: x.t, id: x.id })
  const [ka, kc, kd, kb] = [await change(a, 'Count the till twice'), await change(c, 'Ask Marblewren again'), await change(d, 'Pay Marblewren on Monday'), await change(b, 'Lock both doors')]
  await redact(lead.web, { object: 'item', id: c.id, field: 'text' })
  await redact(lead.web, { object: 'item', id: d.id, field: 'text' })

  await page.goto('/decide?tab=approve')
  await page.getByTestId('approve-batch-toggle').click()
  const card = (k: string) => page.locator(`[data-testid="proposal-card"][data-key="${k}"]`)
  for (const k of [ka, kc, kd, kb]) await card(k).getByTestId('choose-approve').click()
  const bar = page.getByTestId('approve-batch-send-bar')
  await bar.getByTestId('send').click()
  await expect(page.getByTestId('approve-batch-summary')).toHaveText('2 items done; 2 refused, each saying why.', { timeout: 15_000 })
  expect([await a.now(), await b.now()]).toEqual(['Count the till twice', 'Lock both doors'])
  await told(card(kd), /item/i)
  await told(card(kc), /item/i)
  // Neither is sent again with the next Send unless its approver says so.
  await expect(card(kd).getByTestId('choose-approve')).toHaveAttribute('aria-pressed', 'false')
  await expect(bar.getByTestId('send')).toBeDisabled()

  await card(kd).getByTestId('choose-approve').click()
  await card(kc).getByTestId('choose-deny').click()
  await card(kc).getByTestId('deny-reason').fill('It names the account.')
  await bar.getByTestId('send').click()
  await expect(page.getByTestId('approve-batch-summary')).toHaveText('2 items done.', { timeout: 15_000 })
  expect((await proposal(lead.web, kd)).state).toBe('approved')
  expect((await proposal(lead.web, kc)).state).toBe('denied')
  expect(await d.now()).toBe('Pay Marblewren on Monday')
  expect(await c.now()).toMatch(/^redacted by lead/)
})
