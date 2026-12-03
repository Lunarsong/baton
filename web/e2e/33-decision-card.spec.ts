// Playwright test 33 (slice 2b plan, section 7; acceptance A1; appendix
// F10): an agent raises a decision that blocks its ticket; the human
// answers "change" with a comment from a phone; Send waits the real 10
// seconds (ruling R47: this is the one test that does); the ticket
// unblocks and the agent's move is made; the agent's long-poll and the
// decision entry hold the words and the comment byte for byte. The card
// is open on Decide, under the tabs, as decision-phone.html draws it (R121b), and
// fits the phone: question and options on one 390x844 screen, the
// recommendation marked and not chosen, Send sticky at the bottom, no
// sideways scroll.
import { agentOn, want } from './support/api'
import { claimMove, COMMENT, decision, decisionEntries, HOSTILE, move, OPTIONS, QUESTION, raise, ticketState, utf8, commentBox } from './support/decision'
import { expect, test } from './support/fixtures'
import { newTicket, scrollsSideways } from './support/ticket'

test('A1: a phone answer of change with a comment unblocks the ticket, and the agent reads the words byte for byte @phone', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'Checkout totals with a discount code and a gift card', { goal: 'Totals follow the decided order of discounts.' })
  want(await move(lead.web, t, 'ready'), 200, 'ticket.transition to ready')

  const d = await raise(impl.session, { blocks: [t], urgency: 'high', default: { option: 'A', deadline: Date.now() + 2 * 86_400_000, on_deadline: 'escalate' } })
  // The agent's claim and move are refused while the decision is open, naming it.
  const refused = await claimMove(impl.session, t, 'in-progress')
  expect(refused.body.code).toBe('blocked')
  expect(JSON.stringify(refused.body)).toContain(d.key)
  expect(await ticketState(lead.web, t)).toBe('ready')

  // The agent long-polls for the answer, as F10's agent does.
  const head = want(await impl.session.call('GET', '/v1/workspaces/PA/events', undefined, { after: 0, limit: 1 }), 200, 'event.read').head_seq
  const poll = impl.session.call('GET', '/v1/workspaces/PA/events', undefined, { after: head, wait: 90, types: 'decision.*' })

  // Decide opens with the decision's card under the tabs: its chips, what
  // it blocks among them, the question and who asked.
  await page.goto('/decide')
  await expect(page.getByTestId('queue-card')).toHaveAttribute('data-key', d.key)
  const card = page.getByTestId('queue-card').getByTestId('decision-card')
  await expect(card.getByTestId('card-blocks-chip')).toHaveText(`blocks ${t}`)
  await expect(card.getByTestId('card-question')).toHaveText(QUESTION)
  await expect(card.getByTestId('card-raiser')).toHaveText('impl-1')
  // The question and the options, each label and trade-off, fit one phone screen.
  const options = card.getByTestId('option')
  await expect(options).toHaveCount(2)
  for (const o of OPTIONS) await expect(options.filter({ hasText: o.label })).toContainText(o.trade_off)
  const last = await options.last().boundingBox()
  const question = await card.getByTestId('card-question').boundingBox()
  expect(question!.y).toBeGreaterThanOrEqual(0)
  expect(last!.y + last!.height).toBeLessThanOrEqual(844)
  // The recommendation is marked, never chosen: Send waits for a choice.
  await expect(options.filter({ hasText: 'Discount first' })).toContainText('Recommended')
  await expect(card.locator('[data-chosen]')).toHaveCount(0)
  await expect(page.getByTestId('send')).toBeDisabled()

  await options.filter({ hasText: 'Discount first' }).tap()
  await card.getByTestId('mode-change').tap()
  await card.getByTestId('change-text').fill(HOSTILE)
  await (await commentBox(card)).fill(COMMENT)
  // What the text boxes hold is what must arrive, byte for byte.
  const sentText = await card.getByTestId('change-text').inputValue()
  const sentComment = await card.getByTestId('comment').inputValue()
  expect(sentText.normalize()).not.toBe(sentText) // the combining marks are still there, not composed

  // Send is sticky at the bottom of the phone's screen.
  const bar = await page.getByTestId('send-bar').boundingBox()
  expect(bar!.y + bar!.height).toBeLessThanOrEqual(844 + 1)
  expect(await scrollsSideways(page)).toBe(false)

  const pressed = Date.now()
  await page.getByTestId('send').tap()
  await expect(page.getByTestId('sending')).toHaveText(/^Sending in (10|9) s$/)
  // The bar names what it sends, under the count, and its rule runs down
  // with the window (decision.html's Send bar, R121b).
  await expect(page.getByTestId('sending-what')).toHaveText('A: Discount first, with your changes · with a comment')
  const rule = (await page.getByTestId('send-progress').evaluate((e) => getComputedStyle(e).getPropertyValue('--left'))).trim()
  expect(Number(rule)).toBeGreaterThan(0.7)
  // Halfway through the window nothing has been sent.
  await page.waitForTimeout(5_000)
  expect((await decision(lead.web, d.key)).state).toBe('open')
  await expect(page.getByTestId('sending')).toHaveText(/^Sending in [3-5] s$/)

  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent', { timeout: 15_000 })
  expect(Date.now() - pressed).toBeGreaterThanOrEqual(10_000)
  // The sent card says what was done in one line (round 1, R1-09),
  // in the server's meaning: the ticket no longer waits on it (round 3, R3-03).
  await expect(card.getByTestId('card-result')).toContainText(`${t} no longer waits on this`)

  // The agent's long-poll holds the words and the comment byte for byte.
  const got = want(await poll, 200, 'event.read (long-poll)')
  const ev = got.events.find((e: { type: string; object: string }) => e.type === 'decision.answered' && e.object === d.key)
  expect(ev, 'decision.answered in the agent long-poll').toBeTruthy()
  expect(ev.data.kind).toBe('change')
  expect(ev.data.option).toBe('A')
  expect(utf8(ev.data.text)).toEqual(utf8(sentText))
  expect(utf8(ev.data.comment)).toEqual(utf8(sentComment))

  // The answer and the ticket's decision entry hold the same bytes, with the human's identity.
  const whole = await decision(impl.session, d.key)
  expect(whole.state).toBe('answered')
  expect(utf8(whole.effective_answer.text)).toEqual(utf8(sentText))
  expect(whole.effective_answer.by).toMatchObject({ handle: 'lead', kind: 'human', credential: 'web_session' })
  const entries = await decisionEntries(impl.session, t)
  expect(entries).toHaveLength(1)
  expect(utf8(entries[0].body)).toEqual(utf8(sentText))
  expect(utf8(entries[0].decision.comment)).toEqual(utf8(sentComment))

  // The ticket is unblocked: the agent claims it and its move is made.
  want(await claimMove(impl.session, t, 'in-progress'), 200, 'claim.take with move_to after the answer')
  expect(await ticketState(lead.web, t)).toBe('in-progress')
  expect(await scrollsSideways(page)).toBe(false)
})
