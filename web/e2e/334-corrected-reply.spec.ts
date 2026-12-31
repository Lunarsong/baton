// A corrected reply or answer on the Dashboard (BAT-316): whoever the entry it
// corrects was for has it under For your information, with the correction's
// words, while the page is open. One who had marked the old words read has it
// as new again, and two corrections of one reply make one row. You asked shows
// an answer as its correction words it.
//
// With BATON_SCREENS set, the section is captured into that folder.
import type { Page } from '@playwright/test'
import { humanOn, type WebClient } from './support/api'
import { expect, test } from './support/fixtures'
import { append, newTicket, scrollsSideways } from './support/ticket'

const out = process.env.BATON_SCREENS
const rows = (page: Page) => page.locator('[data-testid="needs-fyi-row"][data-source="replied"]')
const words = (page: Page) => rows(page).getByTestId('needs-reply-words')
const meta = (page: Page) => rows(page).getByTestId('needs-row-meta')
/** The row says text; to a reader who has scrolled down, "1 new" brings it. */
async function told(page: Page, text: string) {
  const bar = page.getByTestId('needs-new')
  await expect(words(page).filter({ hasText: text }).or(bar).first()).toBeVisible()
  if (await bar.isVisible()) await bar.click()
  await expect(words(page)).toHaveText(text)
}
const correct = (c: WebClient, t: string, target: string, body: string) => append(c, t, { type: 'correction', body, fields: { target } })

test('a reply corrected while the Dashboard is open: one row with the new words, and new again after Mark read', async ({ leadPage: page, lead }) => {
  const pat = await humanOn(lead.web, 'PA', 'pat', 'member')
  const t = await newTicket(pat, 'Refunds in the October export')
  const asked = await append(lead.web, t, { type: 'note', body: 'The export goes out on the first day it is ready.' })
  await page.goto('/')
  const reply = await append(pat, t, { type: 'note', body: 'It is ready on Tuesday.', fields: { target: asked } })
  await told(page, 'pat’s note:It is ready on Tuesday.')
  await expect(meta(page)).toContainText(/replied to you at \d\d:\d\d$/)

  const first = await correct(pat, t, reply, 'Not Tuesday: it is ready on Thursday.')
  await told(page, 'pat’s correction:Not Tuesday: it is ready on Thursday.')
  await expect(meta(page)).toContainText(/corrected a reply to you at \d\d:\d\d$/)
  await expect(rows(page)).toHaveCount(1)
  await expect(rows(page).getByTestId('needs-open')).toHaveAttribute('href', `/t/${t}#entry-${first}`)
  expect(await scrollsSideways(page)).toBe(false)

  await rows(page).getByTestId('needs-mark-read').click()
  await expect(rows(page)).toHaveCount(0)
  const second = await correct(pat, t, first, 'Friday, and that is certain.')
  await told(page, 'pat’s correction:Friday, and that is certain.')
  await rows(page).getByTestId('needs-open').click()
  await expect(page).toHaveURL(new RegExp(`/t/${t}#entry-${second}$`))
  await expect(page.locator(`#entry-${second}`)).toBeFocused()
})

test('an answer corrected: You asked has its new words, and For your information says so, also once it is accepted', async ({ leadPage: page, lead }) => {
  const pat = await humanOn(lead.web, 'PA', 'pat', 'member')
  const t = await newTicket(pat, 'Refunds in the October export')
  const q = await append(lead.web, t, { type: 'question', body: 'Which day does a refund count on?', fields: { addressee: 'pat' } })
  const a = await append(pat, t, { type: 'answer', body: 'The day of the order.', fields: { target: q } })
  await page.goto('/')
  const asked = page.locator('[data-testid="needs-asked-row"]')
  await expect(asked).toContainText('The day of the order.')
  await correct(pat, t, a, 'The day the money went back.')
  await told(page, 'pat’s correction:The day the money went back.')
  await expect(asked).toContainText('The day the money went back.')
  await expect(asked).not.toContainText('The day of the order.')
  await expect(asked.getByTestId('needs-row-meta')).toContainText(/corrected \d\d:\d\d/)
  await expect(meta(page)).toContainText(/corrected an answer to you at \d\d:\d\d$/)
  await asked.getByRole('button', { name: /^Accept/ }).click()
  await expect(asked).toHaveCount(0)
  await expect(words(page)).toHaveText('pat’s correction:The day the money went back.')
})

test('pictures of For your information', async ({ leadPage: page, lead }) => {
  test.skip(!out, 'captures run with BATON_SCREENS')
  const pat = await humanOn(lead.web, 'PA', 'pat', 'member')
  const t = await newTicket(pat, 'Refunds in the October export')
  const asked = await append(lead.web, t, { type: 'note', body: 'The export goes out on the first day it is ready.' })
  const reply = await append(pat, t, { type: 'note', body: 'It is ready on Tuesday: send it to the auditors then.', fields: { target: asked } })
  await correct(pat, t, reply, 'Not Tuesday: it is ready on Thursday. Wait with the auditors until then.')
  await page.goto('/')
  await expect(rows(page)).toHaveCount(1)
  await rows(page).scrollIntoViewIfNeeded()
  await page.screenshot({ path: `${out}/fyi-${test.info().project.name}.png` })
})
