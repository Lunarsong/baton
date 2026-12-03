// Playwright test 110 (slice 4 plan, sections 4, 6 and 7; R127, R132, R133;
// rulings 22 and 32): impl-1 attaches screenshots to the ticket a decision
// blocks and raises it with two pictures in each option's card and one on
// its look. Lead's card shows the Links' picture and each option's strip
// under its words, in order, each strip one Tab stop; the viewer steps
// through every picture in the card's order, says how to answer, and holds
// no option, Choose or Send; Compare sets two options side by side; no
// picture, viewer or Compare action records an answer, nor does Ctrl+Enter
// or Cmd+Enter pressed in the viewer or Compare with an option chosen on the
// card (R53, R64, R92). Answering with a
// comment and pictures: Remove withdraws a picture before Send, Send waits
// for an upload, and the sent card shows the comment as written with its
// pictures under it.
import AxeBuilder from '@axe-core/playwright'
import { want } from './support/api'
import { commentBox, decision, undoWindow } from './support/decision'
import { pictureDecision } from './support/decisionPictures'
import { expect, test } from './support/fixtures'
import { pickIn } from './support/picker'
import { demoFile, ready } from './support/pictures'
import { newTicket } from './support/ticket'

test('pictures inside each option’s card, the viewer in the card’s order, and Compare, none of which answers @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const { d, ids } = await pictureDecision(lead.web)
  await page.goto(`/d/${d.key}`)
  const card = page.getByTestId('decision-card')

  // The Links' picture where the kind's icon was; the label still opens the live page.
  const look = card.getByTestId('look-first')
  await expect(look.getByTestId('look-picture')).toBeVisible()
  await expect(look.getByTestId('look-link')).toHaveAttribute('href', /previews\.example\.org/)

  // Each option's pictures under its words, in the raiser's order, outside what chooses.
  await expect(card.getByTestId('options-count')).toHaveText('2 options')
  for (const [o, files] of [
    ['A', ['a-desktop.png', 'a-phone.png']],
    ['B', ['b-desktop.png', 'b-phone.png']],
  ] as const) {
    const strip = card.locator(`[data-testid="option-card"][data-option="${o}"] [data-testid="option-pictures"]`)
    await expect(strip.locator('button')).toHaveCount(2)
    await expect(strip.locator('button').nth(0)).toHaveAttribute('data-picture', ids[files[0]])
    await expect(strip.locator('button').nth(1)).toHaveAttribute('data-picture', ids[files[1]])
    await expect(strip).toContainText('On a desktop')
    await expect(strip.locator('button[tabindex="0"]')).toHaveCount(1)
    await expect(card.locator(`[data-option="${o}"] label [data-strip]`)).toHaveCount(0)
  }
  const box = await card.locator('[data-option="A"] [data-testid="option-pictures"] button').first().locator('span').first().boundingBox()
  expect(Math.round(box!.width)).toBe(128)
  expect(Math.round(box!.height)).toBe(80)

  // The viewer: B's second picture, then back through the card's order to A's.
  await card.locator(`button[data-picture="${ids['b-phone.png']}"]`).click()
  const viewer = page.getByTestId('decision-viewer')
  await expect(viewer).toContainText('Option B · 2 of 2')
  await expect(viewer).toContainText('To answer, close this and choose on the card.')
  await expect(viewer.getByRole('button', { name: /^(Choose|Send)/ })).toHaveCount(0)
  await expect(viewer.getByRole('radio', { name: /^[AB]/ })).toHaveCount(0)
  await page.keyboard.press('ArrowLeft')
  await expect(viewer).toContainText('Option B · 1 of 2')
  await page.keyboard.press('ArrowLeft')
  await expect(viewer).toContainText('Option A · 2 of 2')
  expect((await new AxeBuilder({ page }).include('[data-testid="decision-viewer"]').analyze()).violations).toEqual([])

  // Compare: two options side by side, each stepping through its own pictures.
  await viewer.getByTestId('viewer-compare').click()
  const cmp = page.getByTestId('decision-compare')
  await expect(cmp.getByRole('heading', { name: 'Compare two options' })).toBeVisible()
  await expect(cmp.getByTestId('compare-left').getByRole('combobox')).toHaveValue('1')
  await expect(cmp.getByTestId('compare-right').getByRole('combobox')).toHaveValue('0')
  await cmp.getByLabel('Step together').check()
  await cmp.getByTestId('compare-left').getByRole('button', { name: /the next picture/ }).click()
  await expect(cmp.getByTestId('compare-left')).toContainText('2 of 2')
  await expect(cmp.getByTestId('compare-right')).toContainText('2 of 2')
  await expect(cmp.getByRole('button', { name: /^(Choose|Send)/ })).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(cmp).toHaveCount(0)

  // Nothing chose an option, and nothing was answered.
  await expect(card.locator('[data-testid="option"][data-chosen]')).toHaveCount(0)
  expect((await decision(lead.web, d.key)).answers ?? []).toHaveLength(0)
  await expect(page.getByTestId('send')).toBeDisabled()
})

test('Ctrl+Enter and Cmd+Enter in the viewer or Compare send nothing, with an option chosen on the card @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(60_000)
  const { d, ids } = await pictureDecision(lead.web)
  await page.goto(`/d/${d.key}`)
  const card = page.getByTestId('decision-card')
  await card.locator('[data-testid="option"][data-option="A"]').click()
  await expect(page.getByTestId('send')).toBeEnabled()

  await card.locator(`button[data-picture="${ids['a-desktop.png']}"]`).click()
  const viewer = page.getByTestId('decision-viewer')
  await expect(viewer).toContainText('Option A · 1 of 2')
  await page.keyboard.press('Control+Enter')
  await page.keyboard.press('Meta+Enter')
  await viewer.getByTestId('viewer-compare').click()
  const cmp = page.getByTestId('decision-compare')
  await expect(cmp.getByRole('heading', { name: 'Compare two options' })).toBeVisible()
  await page.keyboard.press('Control+Enter')
  await page.keyboard.press('Meta+Enter')

  // A send would show its undo bar at once; none shows, and nothing is answered.
  await page.waitForTimeout(500)
  await expect(page.getByTestId('send-progress')).toHaveCount(0)
  await expect(card).not.toHaveAttribute('data-state', 'sent')
  await page.keyboard.press('Escape')
  await expect(cmp).toHaveCount(0)
  expect((await decision(lead.web, d.key)).answers ?? []).toHaveLength(0)
  await expect(page.getByTestId('send')).toBeEnabled()
})

test('an answer with a comment and pictures: Remove withdraws one, Send waits for an upload, the sent card shows them @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 0)
  const { d, ticket } = await pictureDecision(lead.web)
  await page.goto(`/d/${d.key}`)
  const card = page.getByTestId('decision-card')
  await card.locator('[data-testid="option"][data-option="B"]').click()
  await (await commentBox(card)).fill('B, but the message needs the card’s last four digits.')
  const pics = card.getByTestId('answer-pictures')
  const first = await demoFile('receipt-after.png', 'Suggested wording.png')
  await pics.getByTestId('answer-file').setInputFiles({ name: first.name, mimeType: 'image/png', buffer: Buffer.from(first.bytes) })
  await expect(pics.getByTestId('answer-picture')).toHaveCount(1, { timeout: 15_000 })
  // Remove withdraws it, since nothing cites it before Send.
  await pics.getByTestId('answer-picture-remove').click()
  await expect(pics.getByTestId('answer-picture')).toHaveCount(0)
  await expect
    .poll(async () => want(await lead.web.call('GET', `/v1/tickets/${ticket}/attachments`, undefined, { state: 'withdrawn' }), 200, 'attachment.list').total)
    .toBe(1)
  const second = await demoFile('receipt-before.png', 'The message now.png')
  await pics.getByTestId('answer-file').setInputFiles({ name: second.name, mimeType: 'image/png', buffer: Buffer.from(second.bytes) })
  await expect(pics.getByTestId('answer-picture')).toHaveCount(1, { timeout: 15_000 })
  await page.getByTestId('send').click()
  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  await expect(card.getByTestId('sent-comment')).toHaveText('B, but the message needs the card’s last four digits.')
  await expect(card.getByTestId('sent-pictures').locator('button')).toHaveCount(1)
  const answered = await decision(lead.web, d.key)
  expect(answered.answers[0].comment).toBe('B, but the message needs the card’s last four digits.')
  expect(answered.answers[0].images).toHaveLength(1)
  // On the decision's page the answer keeps its pictures under its comment,
  // once its thumbnail is made.
  await ready(lead.web, ticket, answered.answers[0].images[0].image.replace('attachment:', ''))
  await page.reload()
  await expect(page.getByTestId('answer-pictures').locator('button[data-picture]')).toHaveCount(1)
})

test('Send waits for an answer’s picture to finish uploading @desktop', async ({ leadPage: page, lead, context }) => {
  test.setTimeout(90_000)
  const { d, ticket } = await pictureDecision(lead.web)
  // Hold the upload until the test lets it go.
  let release!: () => void
  const held = new Promise<void>((r) => (release = r))
  await context.route(`**/v1/tickets/${ticket}/attachments`, async (route) => {
    if (route.request().method() !== 'POST') return route.continue()
    await held
    await route.continue()
  })
  await page.goto(`/d/${d.key}`)
  const card = page.getByTestId('decision-card')
  await card.locator('[data-testid="option"][data-option="A"]').click()
  const f = await demoFile('receipt-after.png')
  await card.getByTestId('answer-file').setInputFiles({ name: f.name, mimeType: 'image/png', buffer: Buffer.from(f.bytes) })
  await expect(page.getByTestId('send-problem')).toHaveText(/Waits for the upload to finish/)
  await expect(page.getByTestId('send')).toBeDisabled()
  release()
  await expect(card.getByTestId('answer-picture')).toHaveCount(1, { timeout: 15_000 })
  await expect(page.getByTestId('send')).toBeEnabled()
})

test('the raise form takes each option’s pictures with their captions; Remove withdraws one @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const ticket = await newTicket(lead.web, 'Raise with pictures', { goal: 'Pictures on options.' })
  await page.goto(`/w/PA/decide/new?blocks=${ticket}`)
  const form = page.getByTestId('raise-form')
  await form.getByTestId('raise-question').fill('Where should the gift card field go?')
  await form.getByTestId('raise-label-0').fill('In the payment step')
  await form.getByTestId('raise-label-1').fill('In the order summary')
  await form.getByTestId('raise-kind').selectOption('scope')
  await pickIn(form.getByTestId('raise-addressee'), 'role:owner')
  const [a, b] = [form.getByTestId('raise-option').nth(0), form.getByTestId('raise-option').nth(1)]
  const one = await demoFile('a-desktop.png')
  const two = await demoFile('b-desktop.png')
  const stray = await demoFile('b-phone.png')
  await a.getByTestId('raise-picture-file').setInputFiles({ name: one.name, mimeType: 'image/png', buffer: Buffer.from(one.bytes) })
  await b.getByTestId('raise-picture-file').setInputFiles([
    { name: two.name, mimeType: 'image/png', buffer: Buffer.from(two.bytes) },
    { name: stray.name, mimeType: 'image/png', buffer: Buffer.from(stray.bytes) },
  ])
  await expect(form.getByTestId('raise-picture')).toHaveCount(3, { timeout: 15_000 })
  await a.getByTestId('raise-picture-caption').fill('On a desktop')
  await b.getByTestId('raise-picture-caption').first().fill('On a desktop')
  await b.getByTestId('raise-picture-remove').last().click()
  await expect(form.getByTestId('raise-picture')).toHaveCount(2)
  await expect
    .poll(async () => want(await lead.web.call('GET', `/v1/tickets/${ticket}/attachments`, undefined, { state: 'withdrawn' }), 200, 'attachment.list').total)
    .toBe(1)
  await form.getByTestId('raise-submit').click()
  await expect(page.getByTestId('decision-page')).toBeVisible()
  const key = await page.getByTestId('decision-page').getAttribute('data-key')
  const d = await decision(lead.web, key!)
  expect(d.options.map((o: { images?: { caption?: string }[] }) => (o.images ?? []).map((x) => x.caption))).toEqual([['On a desktop'], ['On a desktop']])
})
