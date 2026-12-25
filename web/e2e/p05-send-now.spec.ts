// Playwright test p05 (the polish batch, round 0; ruling R91): while the
// shared send bar's 10-second undo runs, Send now beside Undo sends at
// once, and Cmd or Ctrl+Enter pressed again does the same. Each sends
// once. It applies wherever the bar appears: a decision card here, and
// /approve.
import { agentOn } from './support/api'
import { askToEnrol, request } from './support/approve'
import { decision, raise, undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { scrollsSideways } from './support/ticket'

test('Send now and Cmd or Ctrl+Enter during the countdown send at once, once @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  // The real 10 seconds: an answer seen well before them came from Send now.
  await undoWindow(page, 10_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')

  // Send now, on a decision's card.
  const d1 = await raise(impl.session, { question: 'Round each line, or the total?' })
  await page.goto(`/d/${d1.key}`)
  const card = page.getByTestId('decision-card')
  await card.getByTestId('option').first().click()
  let answers = 0
  page.on('request', (r) => {
    if (r.method() === 'POST' && /\/v1\/decisions\/[^/]+\/answers$/.test(r.url())) answers++
  })
  const bar = page.getByTestId('send-bar')
  await bar.getByTestId('send').click()
  await expect(bar.getByTestId('undo')).toBeVisible()
  await expect(bar.getByTestId('send-now')).toHaveText('Send now')
  const pressed = Date.now()
  await bar.getByTestId('send-now').click()
  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent', { timeout: 5_000 })
  expect(Date.now() - pressed).toBeLessThan(5_000)
  expect((await decision(lead.web, d1.key)).state).not.toBe('open')
  await page.waitForTimeout(10_500)
  expect(answers, 'Send now sends once; the window ending sends nothing more').toBe(1)

  // Cmd or Ctrl+Enter: once starts the window, again sends at once.
  const d2 = await raise(impl.session, { question: 'Show the code used on the receipt?' })
  await page.goto(`/d/${d2.key}`)
  answers = 0
  await card.getByTestId('option').first().click()
  await page.keyboard.press('ControlOrMeta+Enter')
  await expect(bar.getByTestId('send-now')).toBeVisible()
  await page.keyboard.press('ControlOrMeta+Enter')
  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent', { timeout: 5_000 })
  expect((await decision(lead.web, d2.key)).state).not.toBe('open')
  await page.waitForTimeout(10_500)
  expect(answers).toBe(1)
})

test('Send now on /approve approves at once @desktop', async ({ leadPage: page, baton, lead }) => {
  test.setTimeout(60_000)
  await undoWindow(page, 10_000)
  const ask = await askToEnrol(baton, { agent: 'coord-2', newAgent: true, host: 'box-q' })
  await page.goto('/approve')
  await page.getByTestId('approve-code').fill(ask.userCode)
  await page.getByTestId('approve-code-go').click()
  const card = page.getByTestId('request-card')
  await card.getByTestId('tick-new_agent').check()
  const bar = page.getByTestId('approve-send-bar')
  await bar.getByTestId('send').click()
  await bar.getByTestId('send-now').click()
  await expect(card.getByTestId('request-waiting')).toBeVisible({ timeout: 5_000 })
  expect((await request(lead.web, ask.id)).state).toBe('approved')
})

// Round 3, R3-02: the step after a Send names the next question, cut to the
// card's width with an ellipsis; a long one never runs past the card or
// widens a phone's page.
test('the next step after a Send keeps a long question within its card @webkit', async ({ leadPage: page, lead }) => {
  await undoWindow(page, 1_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const long = `Which rounding mode applies when ${'a discount code, a gift card and store credit all '.repeat(3)}meet on one order?`.slice(0, 200)
  await raise(impl.session, { question: long })
  const d = await raise(impl.session, { question: 'Round each line, or the total?' })
  await page.goto(`/d/${d.key}`)
  const card = page.getByTestId('decision-card')
  await card.getByTestId('option').first().click()
  await page.getByTestId('send-bar').getByTestId('send').click()
  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent', { timeout: 10_000 })
  const next = page.getByTestId('next-decision')
  await expect(next).toBeVisible()
  await expect(next).toHaveAttribute('title', new RegExp(`^Next: PA-D\\d+ · ${long.slice(0, 30)}`))
  const [n, c] = await Promise.all([next.boundingBox(), card.boundingBox()])
  expect((n?.x ?? 0) + (n?.width ?? 0)).toBeLessThanOrEqual((c?.x ?? 0) + (c?.width ?? 0) + 0.5)
  expect(await scrollsSideways(page)).toBe(false)
})

// 1280 by 800 at 400% zoom.
test('at 400% zoom the keyboard’s way to Send, Undo and Send now keeps each clear of the app bar (BAT-217) @desktop', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const d = await raise(impl.session, { question: 'Which rounding mode do receipts use?' })
  await page.setViewportSize({ width: 320, height: 200 })
  await page.goto(`/d/${d.key}`)
  await page.getByTestId('option').nth(1).click()
  const clear = async (id: string) => {
    await expect(page.getByTestId(id)).toBeFocused()
    const top = await page.evaluate(() => [document.activeElement!.getBoundingClientRect().top, document.querySelector('header')!.getBoundingClientRect().bottom])
    expect(top[0], id).toBeGreaterThanOrEqual(top[1])
    // The room kept at the foot is the bar's own height, however many lines the bar has, and no more: a window this short has none to spare (301).
    const over = () => page.evaluate(() => parseFloat(getComputedStyle(document.documentElement).scrollPaddingBottom) - document.querySelector('[data-sticky-bar]')!.getBoundingClientRect().height)
    await expect.poll(async () => Math.abs(await over()), id).toBeLessThan(1)
  }
  await page.getByTestId('option').nth(1).focus()
  for (let i = 0; i < 16 && !(await page.getByTestId('send').evaluate((el) => el === document.activeElement)); i++) await page.keyboard.press('Tab')
  await clear('send')
  await page.keyboard.press('Enter')
  await clear('undo')
  await page.keyboard.press('Tab')
  await clear('send-now')
})
