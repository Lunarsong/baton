// Playwright test 52 (slice 2c plan, sections 2 and 6; R105, R127, R133;
// ruling 33; decision-2c.html): a decision's looks and the tickets it is
// about. Links shows each look's kind, its label and the host parsed from
// its address, below the options (R467), and stays once the decision is
// answered; See A opens the option's look and chooses nothing; Decide's
// rows and the Dashboard's say how many there are to look at; a card the budget
// cut says how many more. About is in the card's facts and on the page.
// Correct my answer, for an hour after a person's web answer: lead's
// correction goes to lead, and its answer collapses the old entry; a
// person without reversal authority sends theirs to the owners; after the
// hour there is no button.
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want } from './support/api'
import { decision, raise, undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { goalTicket, moveTo, needs } from './support/needs'
import { openTicket } from './support/ticket'

const onPhone = () => test.info().project.name === 'phone'

// A look on this computer, answered by the test itself: no request leaves the browser.
const LOCAL = 'http://127.0.0.1:4173/mock/gift-card.html'
const LOOKS = [
  { url: `${LOCAL}#top`, label: 'Gift card field, the three layouts', kind: 'design' as const, why: 'Shows what a customer sees when a card covers only part of the order, in each layout.' },
  { url: 'https://previews.example.org/checkout', label: 'The checkout on a phone', kind: 'design' as const },
  { url: 'https://git.example.org/shop/pulls/52', label: 'The field behind a flag, all three layouts', kind: 'pull_request' as const },
]
const OPTIONS = [
  { key: 'A', label: 'In the payment step, under the card', explanation: 'Customers enter the code where they pay.', trade_off: 'Found a step later from the summary.', look: { n: 1, fragment: '#a' } },
  { key: 'B', label: 'In the order summary, beside the discount code', explanation: 'One box takes both kinds of code.', trade_off: 'The two codes look alike there.', look: { n: 1, fragment: '#b' } },
]
const QUESTION = 'Where should the gift card field go at checkout?'

async function answerOnPage(page: Page, key: string, option: string) {
  await page.goto(`/d/${key}`)
  const card = page.getByTestId('decision-card')
  await card.locator(`[data-testid="option"][data-option="${option}"]`).click()
  await page.getByTestId('send').click()
  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  return card
}

test('Links: each look’s kind, label and host, below the options, kept once answered; See A chooses nothing; About in the facts; the rows count the looks @webkit', async ({ leadPage: page, lead, context }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 0)
  await context.route(`${new URL(LOCAL).origin}/**`, (r) => r.fulfill({ contentType: 'text/html', body: '<!doctype html><title>Mock-up</title>' }))
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const blocked = await goalTicket(lead.web, 'Looks: the gift card field at checkout')
  await moveTo(lead.web, blocked, 'ready')
  const a1 = await goalTicket(lead.web, 'Looks: the balance on the confirmation')
  const a2 = await goalTicket(lead.web, 'Looks: the gift card terms')
  const d = await raise(impl.session, { question: QUESTION, addressee: 'lead', options: OPTIONS, blocks: [blocked], about: [a1, a2], looks: LOOKS })

  await page.goto(`/d/${d.key}`)
  const card = page.getByTestId('decision-card')
  const look = card.getByTestId('look-first')
  await expect(look.getByRole('heading')).toHaveText('Links 2 mock-ups, 1 pull request')
  const tiles = look.getByTestId('look')
  await expect(tiles).toHaveCount(3)
  await expect(tiles.nth(0)).toHaveAttribute('data-kind', 'design')
  await expect(tiles.nth(2)).toHaveAttribute('data-kind', 'pull_request')
  // Each its label, a link that opens in a new tab, and the host from its address.
  const first = tiles.nth(0).getByTestId('look-link')
  await expect(first).toHaveAttribute('href', LOOKS[0].url)
  await expect(first).toHaveAttribute('target', '_blank')
  await expect(first).toContainText(LOOKS[0].label)
  await expect(first).toHaveAccessibleName(/mock-up on 127\.0\.0\.1:4173, only on the computer that runs it; opens in a new tab/)
  await expect(tiles.nth(0).getByTestId('look-host')).toContainText('127.0.0.1:4173')
  await expect(tiles.nth(1).getByTestId('look-host')).toHaveText('previews.example.org')
  await expect(tiles.nth(2).getByTestId('look-host')).toHaveText('git.example.org')
  // Why to look at it, whole, where the asker said (R467).
  await expect(tiles.nth(0).getByTestId('look-why')).toHaveText(LOOKS[0].why!)
  await expect(tiles.nth(1).getByTestId('look-why')).toHaveCount(0)
  if (onPhone()) {
    // A compact row: the icon tells the kind; the host says "local only".
    await expect(tiles.nth(0).getByText('local only', { exact: true })).toBeVisible()
    await expect(tiles.nth(0).getByText('Mock-up', { exact: true })).toBeHidden()
    // The first option's words start on the first screen (R133).
    expect((await card.getByTestId('option-label').first().boundingBox())!.y).toBeLessThan(844)
  } else {
    await expect(tiles.nth(0).getByText('Mock-up', { exact: true })).toBeVisible()
    await expect(tiles.nth(0).getByText('only on the computer that runs it', { exact: true })).toBeVisible()
  }
  // Below the options (R467).
  const [lookBox, lastOption] = await Promise.all([look.boundingBox(), card.getByTestId('option').last().boundingBox()])
  expect(lookBox!.y).toBeGreaterThanOrEqual(lastOption!.y + lastOption!.height - 1)

  // See A: the option's own place in the look, outside what chooses; it chooses nothing.
  const seeA = card.locator('[data-testid="option-card"][data-option="A"]').getByTestId('see-look')
  await expect(seeA.getByRole('link')).toHaveAttribute('href', `${LOCAL}#a`)
  await expect(seeA).toContainText('127.0.0.1:4173')
  const [popup] = await Promise.all([page.waitForEvent('popup'), seeA.getByRole('link').click()])
  await popup.close()
  const optionA = card.locator('[data-testid="option"][data-option="A"]')
  expect(await optionA.getAttribute('data-chosen')).toBeNull()
  await expect(optionA.locator('input[type="radio"]')).not.toBeChecked()

  // Blocks: the ticket and the move it waits on (decision-2c.html).
  await expect(card.getByTestId('card-blocks')).toHaveText(`${blocked} leaving Ready`)
  // About: in the card's facts and the page's, with no wait on either ticket.
  await expect(card.getByTestId('card-about')).toHaveText(`${a1}, ${a2} · the answer is written on each; neither waits`)
  await expect(page.getByTestId('decision-about')).toHaveText(`${a1}, ${a2}`)

  // The Dashboard's Decide row, and Decide's, say there are three links (one count, R150; the card's heading, R467).
  await page.goto('/')
  await expect(page.locator(`[data-testid="needs-start-row"][data-object="${d.key}"]`).getByText('3 links')).toBeVisible()
  if (!onPhone()) {
    await page.goto('/decide?tab=decide')
    await expect(page.locator(`[data-testid="decide-row"][data-key="${d.key}"]`).getByTestId('row-looks')).toHaveText('3 links')
  }

  // Answered: the sent line says where the answer was written, and Links stays.
  const sent = await answerOnPage(page, d.key, 'A')
  await expect(sent.getByTestId('card-result')).toContainText(`written on ${a1} and ${a2}`)
  await page.reload()
  await expect(page.getByTestId('look-first').getByTestId('look')).toHaveCount(3)
  expect((await decision(lead.web, d.key)).looks).toHaveLength(3)
})

test('a card the budget cut says how many more there are to look at, and links the decision’s page', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await goalTicket(lead.web, 'Looks: a card at its budget')
  // Everything at its limit: six options, the question, the reason and four
  // looks with addresses of 1,000 characters.
  const words = (n: number, seed: string) => (seed + ' ' + 'gift card balance '.repeat(Math.ceil(n / 18))).slice(0, n)
  const options = 'ABCDEF'.split('').map((k) => ({ key: k, label: words(80, k), explanation: words(300, k), trade_off: words(200, k) }))
  const looks = [0, 1, 2, 3].map((i) => ({ url: `https://previews.example.org/${String(i).repeat(1000 - 30)}`.slice(0, 1000), label: words(80, `Look ${i + 1}`), kind: 'design' as const }))
  const d = await raise(impl.session, { question: words(300, 'Q'), options, recommendation: { option: 'A', reason: words(300, 'R') }, blocks: [t], looks, context: words(4000, 'C') })
  const cardOut = want(await lead.web.call('GET', `/v1/decisions/${d.key}`, undefined, { view: 'card' }), 200, 'decision.get')
  expect(cardOut.omitted?.context, 'the card cuts the context').toBe(1)
  const cardView = cardOut.decision
  const cut = cardView.looks_omitted as number
  expect(cut, 'the card cuts a look').toBeGreaterThan(0)

  await openTicket(page, t)
  await page.getByTestId('block-decision').filter({ hasText: d.key }).getByTestId('block-answer').click()
  const card = page.getByTestId('in-place-card').getByTestId('decision-card')
  await expect(card.getByTestId('look')).toHaveCount(4 - cut)
  const more = card.getByTestId('looks-omitted')
  await expect(more).toHaveText(`${cut} more to look at on the decision’s page`)
  // The cut context says so where it ends: the note follows it, above the
  // options, and Details does not repeat it (R423).
  const note = card.getByTestId('card-context-above').getByText('This card was cut to fit.')
  await expect(note).toHaveText('This card was cut to fit. Show it whole')
  await expect(card.getByTestId('card-details')).not.toContainText('cut to fit')
  const [context, noteBox, first] = await Promise.all([card.getByTestId('card-context').boundingBox(), note.boundingBox(), card.getByTestId('option').first().boundingBox()])
  expect(noteBox!.y).toBeGreaterThanOrEqual(context!.y + context!.height - 1)
  expect(noteBox!.y + noteBox!.height).toBeLessThanOrEqual(first!.y + 1)
  await more.getByRole('link').click()
  await expect(page).toHaveURL(new RegExp(`/d/${d.key}$`))
  await expect(page.getByTestId('look-first').getByTestId('look')).toHaveCount(4)
})

test('Correct my answer: lead’s goes to lead and its answer collapses the old entry; a non-owner’s reaches the owners', async ({ page, context, baton, lead }) => {
  test.setTimeout(120_000)
  await undoWindow(page, 0)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  await context.addCookies([lead.web.browserCookie(baton.url)])

  // Lead holds reversal authority (role owner): the correction is lead's own.
  const t = await goalTicket(lead.web, 'Correct: the receipt order')
  const d = await raise(impl.session, { addressee: 'lead', blocks: [t] })
  const card = await answerOnPage(page, d.key, 'A')
  await expect(card.getByTestId('correct-words')).toHaveText('For 60 more minutes. You would answer the correction yourself.')
  // Under Next, the one primary.
  expect((await card.getByTestId('correct').boundingBox())!.y).toBeGreaterThan((await card.getByTestId('sent-next').boundingBox())!.y)
  await card.getByTestId('correct-open').click()
  await expect(page).toHaveURL(new RegExp(`/w/PA/decide/new\\?supersedes=${d.key}&to=lead&kind=reversal$`))
  const form = page.getByTestId('raise-form')
  await expect(form.getByTestId('raise-addressee').getByTestId('picker-open')).toHaveText('lead')
  await expect(form.getByTestId('raise-kind')).toHaveValue('reversal')
  await expect(form.getByTestId('raise-question')).toHaveValue(/which applies first/)
  await expect(form.getByTestId('raise-blocks').getByTestId('picked')).toHaveCount(0)
  await form.getByTestId('raise-submit').click()
  await expect(page).toHaveURL(/\/d\/PA-D\d+$/)
  const later = page.url().split('/d/')[1]
  expect((await decision(lead.web, later)).supersedes).toBe(d.key)
  // Lead answers the correction: the old entry collapses, superseded.
  await answerOnPage(page, later, 'B')
  await openTicket(page, t)
  const collapsed = page.locator('[data-testid="collapsed-entry"][data-type="decision"]')
  await expect(collapsed).toHaveCount(1)
  await expect(collapsed.getByTestId('collapsed-why')).toContainText('superseded')

  // pat, a member without role owner: the correction goes to the owners,
  // blocking again what the old decision blocked.
  const pat = await humanOn(lead.web, 'PA', 'pat', 'member', ['reviewer'])
  const t2 = await goalTicket(lead.web, 'Correct: the gift card cap')
  const d2 = await raise(impl.session, { addressee: 'pat', blocks: [t2] })
  await context.clearCookies()
  await context.addCookies([pat.browserCookie(baton.url)])
  const patCard = await answerOnPage(page, d2.key, 'A')
  await expect(patCard.getByTestId('correct-words')).toHaveText('For 60 more minutes. Role owner would answer the correction.')
  await patCard.getByTestId('correct-open').click()
  const patForm = page.getByTestId('raise-form')
  await expect(patForm.getByTestId('raise-addressee').getByTestId('picker-open')).toHaveText('role owner')
  await expect(patForm.getByTestId('raise-blocks').getByTestId('picked')).toHaveAttribute('data-key', t2)
  // The earlier decision's words are read by now: before that, Raise finds an empty form.
  await expect(patForm.getByTestId('raise-question')).toHaveValue(/which applies first/)
  await patForm.getByTestId('raise-submit').click()
  await expect(page).toHaveURL(/\/d\/PA-D\d+$/)
  const fix = page.url().split('/d/')[1]
  const raised = await decision(lead.web, fix)
  expect(raised.addressee).toBe('role:owner')
  expect(raised.supersedes).toBe(d2.key)
  expect(raised.blocks).toEqual([t2])
  // It reaches lead, an owner, under Decide.
  const decide = await needs(lead.web, { section: 'decide' })
  expect(JSON.stringify(decide)).toContain(fix)
})

test('Correct my answer is gone once its hour has passed', async ({ leadPage: page, lead }) => {
  await undoWindow(page, 0)
  await page.clock.install()
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const d = await raise(impl.session, { addressee: 'lead' })
  const card = await answerOnPage(page, d.key, 'A')
  await expect(card.getByTestId('correct-open')).toBeVisible()
  await page.clock.fastForward('59:00')
  await expect(card.getByTestId('correct-words')).toHaveText('For 1 more minute. You would answer the correction yourself.')
  await page.clock.fastForward('01:30')
  await expect(card.getByTestId('correct')).toHaveCount(0)
  await expect(card.getByTestId('sent-next')).toBeVisible()
})
