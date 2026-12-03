// Playwright test 37 (slice 2b plan, section 7; acceptance S6; appendix
// C5): a human's answer is in the agent's feed within 2 seconds of being
// sent; and a card open in a browser is marked at once when another human
// answers its decision, a Send still in its undo window is stopped, and
// Send stays stopped until the card is read again.
import { agentOn, humanOn, want } from './support/api'
import { answer, decision, raise, undoWindow, commentBox } from './support/decision'
import { expect, test } from './support/fixtures'

test('S6: the answer is in the agent feed within 2 s @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 0)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const d = await raise(impl.session, { question: 'Live: which applies first, the code or the gift card?' })
  const head = want(await impl.session.call('GET', '/v1/workspaces/PA/events', undefined, { after: 0, limit: 1 }), 200, 'event.read').head_seq

  await page.goto(`/d/${d.key}`)
  const card = page.getByTestId('decision-card')
  await card.getByTestId('option').first().click()
  await (await commentBox(card)).fill('Live from the card.')
  const poll = impl.session.call('GET', '/v1/workspaces/PA/events', undefined, { after: head, wait: 60, types: 'decision.answered' })
  const posted = page.waitForRequest((r) => r.method() === 'POST' && r.url().endsWith(`/v1/decisions/${d.key}/answers`))
  await page.getByTestId('send').click()
  await posted
  const sentAt = Date.now()
  const got = want(await poll, 200, 'event.read (long-poll)')
  const arrived = Date.now() - sentAt
  const ev = got.events.find((e: { type: string; object: string }) => e.type === 'decision.answered' && e.object === d.key)
  expect(ev?.data.comment).toBe('Live from the card.')
  expect(arrived, 'the answer reaches the agent within 2 s').toBeLessThan(2_000)
  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
})

test("a card is marked at once when another human answers its decision, a Send in its window stops, and Send waits for a reread @webkit", async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 4_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const other = await humanOn(lead.web, 'PA', 'dev-2', 'member', ['owner'])
  const d = await raise(impl.session, { question: 'Live: show the gift card balance on receipts?' })

  await page.goto(`/d/${d.key}`)
  const card = page.getByTestId('decision-card')
  await card.getByTestId('option').first().click()
  await page.getByTestId('send').click()
  await expect(page.getByTestId('sending')).toBeVisible()
  // dev-2 answers first, from another browser, inside lead's undo window.
  want(await answer(other, d.key, { kind: 'other', text: 'Neither: show it on the account page.' }), 201, 'decision.answer by dev-2')
  await expect(card.getByTestId('card-mark')).toContainText('answered since you read it', { timeout: 3_000 })
  // lead's Send is stopped, not sent: it would answer what lead has not read.
  await expect(page.getByTestId('sending')).toBeHidden()
  await expect(page.getByTestId('send')).toBeDisabled()
  await page.waitForTimeout(4_500)
  expect((await decision(lead.web, d.key)).answers).toHaveLength(1)
  // Read again: the page shows dev-2's answer, verbatim, and offers no Send.
  await card.getByRole('button', { name: 'Read it again' }).click()
  await expect(page.getByTestId('decision-state')).toHaveText('answered')
  await expect(page.getByTestId('decision-answers').getByTestId('answer-text')).toHaveText('Neither: show it on the account page.')
})
