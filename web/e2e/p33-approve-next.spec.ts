// Playwright test p33 (look step plan, sections 4.1 and 7): Approve's Next,
// the step on after a request is approved on /approve/:id, as a decision's
// card offers its next decision (the owner's "Next" after an answer; R127
// keeps it). Once the device has its token, the page names the next request
// waiting on the viewer (approve-next-link, the view's one primary); it
// leads there; and when nothing is left, the way back to the Decisions view's Approve tab
// (approve-back). On a phone the request's Send bar says what stops Approve
// whole, as decision-phone.html's Approve screen draws it.
import type { Locator, Page } from '@playwright/test'
import { want } from './support/api'
import { askToEnrol, phoneBarWords, pickup, request, type Asked } from './support/approve'
import { undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { moveTo } from './support/needs'
import type { Baton } from './support/server'

/** Types the code the device shows, ticks every warning on the request's card, then approves it through the Send bar. */
async function approve(page: Page, card: Locator, a: Asked) {
  await expect(card).toHaveAttribute('data-state', 'pending')
  await card.getByLabel('Code shown on the device').fill(a.userCode)
  for (const tick of await card.locator('[data-tick] input').all()) await tick.check()
  const send = page.getByTestId('approve-send-bar').getByTestId('send')
  await expect(send).toHaveText('Approve')
  await expect(send).toBeEnabled()
  await send.click()
  await expect(card.getByTestId('request-waiting')).toBeVisible({ timeout: 10_000 })
}

/** The device picks its token up, once its poll interval (5 s) has passed since it asked. */
async function collect(baton: Baton, a: Asked, askedAt: number) {
  await new Promise((r) => setTimeout(r, Math.max(0, 5_200 - (Date.now() - askedAt))))
  want(await pickup(baton, a), 201, 'connection.enroll with the request code')
}

test('after an approval, Next leads to the next request waiting on the viewer, then back to Decisions when none is left', async ({ leadPage: page, baton, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 0)
  // Approve holds the world's ticket waiting for lead's approval beside the
  // requests (slice 2c plan, section 0), and Next would lead on to its review
  // step. It is approved first, so that the two requests are all that wait.
  const waiting = want(await lead.web.call('GET', '/v1/workspaces/PA/tickets', undefined, { state: 'awaiting-approval' }), 200, 'ticket.list').tickets ?? []
  expect(waiting.length).toBeGreaterThan(0)
  for (const t of waiting) await moveTo(lead.web, t.key, 'approved')
  const askedAt = Date.now()
  const first = await askToEnrol(baton, { agent: 'coord-1', newAgent: true, host: 'box-k' })
  const second = await askToEnrol(baton, { agent: 'coord-2', newAgent: true, host: 'box-m' })

  // The first request, opened on its own page and approved.
  await page.goto(`/approve/${first.id}`)
  const card = page.getByTestId('request-card')
  await approve(page, card, first)
  // While the device has not collected its token, there is no step on yet.
  await expect(page.getByTestId('approve-next')).toHaveCount(0)
  await collect(baton, first, askedAt)
  await expect(card.getByTestId('request-collected')).toBeVisible({ timeout: 10_000 })

  // Next names the other request, and is the view's one primary; the
  // quick-action button floats over every page, outside the view.
  const next = page.getByTestId('approve-next-link')
  await expect(next).toBeVisible({ timeout: 10_000 })
  await expect(next).toContainText('coord-2 on box-m')
  await expect(page.locator('main [data-variant="primary"]:visible')).toHaveCount(1)
  await expect(page.getByTestId('approve-back')).toHaveCount(0)
  await next.click()
  await expect(page).toHaveURL(new RegExp(`/approve/${second.id}$`))

  // The second, approved and collected: nothing is left, so the way back.
  await approve(page, page.getByTestId('request-card'), second)
  await collect(baton, second, askedAt)
  await expect(page.getByTestId('request-card').getByTestId('request-collected')).toBeVisible({ timeout: 10_000 })
  const back = page.getByTestId('approve-back')
  await expect(back).toBeVisible({ timeout: 10_000 })
  await expect(back).toHaveText('Back to Decisions')
  await expect(page.getByTestId('approve-next-link')).toHaveCount(0)
  await back.click()
  await expect(page).toHaveURL(/\/\?view=decisions&tab=approve$/)
  for (const a of [first, second]) {
    const r = await request(lead.web, a.id)
    expect(r.state).toBe('approved')
    expect(r.collected_at).toBeTruthy()
  }
})

test('on a phone the request\'s Send bar says what stops Approve whole, then what Approve grants, on up to two lines beside Deny… and Approve @phone', async ({ leadPage: page, baton }) => {
  const a = await askToEnrol(baton, { agent: 'coord-1', newAgent: true, host: 'box-k' })
  await page.goto(`/approve/${a.id}`)
  const card = page.getByTestId('request-card')
  const bar = page.getByTestId('approve-send-bar')
  await expect(card).toHaveAttribute('data-state', 'pending')
  /** The bar's words, whole on at most two lines, the bar about 67 pixels (R1-26's budget). */
  const says = async (want: string | RegExp) => {
    await expect.poll(async () => (await phoneBarWords(bar)).texts.join(' | ')).toMatch(want)
    const w = await phoneBarWords(bar)
    expect(w.texts, JSON.stringify(w)).toHaveLength(1)
    expect(w.texts[0]).toMatch(want)
    expect(w.cut, JSON.stringify(w)).toBe(false)
    expect(w.lines).toBeLessThanOrEqual(2)
    expect(w.height).toBeLessThanOrEqual(76)
  }
  await says('Type the code the device shows.')
  await card.getByLabel('Code shown on the device').fill(a.userCode)
  await says(/^Tick \d warnings? first$/)
  // A sentence longer than the bar's two lines shows in its short words;
  // the sentence stays for screen readers.
  await card.getByTestId('grant-more').locator('summary').click()
  await card.getByTestId('grant-expiry').fill('0')
  await says('Expiry: 1 to 3,650 days, or empty.')
  await expect(bar.getByTestId('send-problem')).toHaveText('The expiry is a whole number of days, 1 to 3,650, or empty for never.')
  await card.getByTestId('grant-expiry').fill('')
  for (const tick of await card.locator('[data-tick] input').all()) await tick.check()
  // Nothing stops Approve: what it grants, the tick's box still focused.
  await says(/^read, write · PA coordinator$/)
  await expect(bar.getByTestId('send')).toBeEnabled()
})
