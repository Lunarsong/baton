// A row answered on the Dashboard waits out its undo window off the list
// (R471, BAT-217). Its line with Undo stays on the screen as the next row
// opens, that row's title with it wherever the two fit; the held row is out
// of the counts, and a section it emptied out of sight, until Undo.
import type { Locator, Page } from '@playwright/test'
import { agentOn, want, type WebClient } from './support/api'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { shot } from './support/weighIn'

test.use({ demo: false })

async function decisions(lead: WebClient, n: number): Promise<string[]> {
  want(await lead.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const impl = await agentOn(lead, 'PA', 'impl-1', 'box-a', 'implementer')
  const keys: string[] = []
  for (let i = 0; i < n; i++) keys.push((await raise(impl.session, { question: i ? `Do gift cards apply before shipping, case ${i}?` : 'Which rounding mode do receipts use?', urgency: i ? 'high' : 'urgent' })).key as string)
  return keys
}
const rowOf = (page: Page, k: string) => page.locator(`li[data-object="${k}"]`)
/** Whole on the screen, with nothing drawn over its top or its foot. */
const seen = (l: Locator) =>
  l.evaluate((el) => {
    const r = el.getBoundingClientRect()
    return [r.top + 3, r.bottom - 3].every((y) => y > 0 && y < innerHeight && el.contains(document.elementFromPoint(r.left + 24, y)))
  })
async function answer(page: Page, k: string) {
  await rowOf(page, k).getByTestId('needs-row-link').click()
  await rowOf(page, k).getByTestId('option').nth(1).click()
  await rowOf(page, k).getByTestId('send').click()
  await expect(page.getByTestId('needs-sent')).toContainText(`Sending ${k} in`)
}
/** The next row's item has loaded and taken the focus: nothing scrolls after that. */
const settled = (page: Page, k: string) => expect.poll(() => rowOf(page, k).getByTestId('needs-open-item').evaluate((el) => el.contains(document.activeElement)).catch(() => false)).toBe(true)

test('the Undo line and the next row’s title are both on the screen when the next row opens above it @webkit', async ({ leadPage: page, lead }) => {
  const [a, b] = await decisions(lead.web, 2)
  await page.goto('/')
  await answer(page, b)
  await settled(page, a)
  await shot(page, 'b1-line')
  expect({ line: await seen(page.getByTestId('needs-sent')), title: await seen(rowOf(page, a).getByTestId('needs-row-link')) }).toEqual({ line: true, title: true })
})

test('answered far down a long list, the Undo line is still on the screen', async ({ leadPage: page, lead }) => {
  const keys = await decisions(lead.web, 12)
  await page.goto('/')
  await page.getByTestId('needs-more').click()
  await answer(page, keys[8])
  await settled(page, keys[9])
  await shot(page, 'b1-far')
  expect(await seen(page.getByTestId('needs-sent'))).toBe(true)
})

test('a held row is in no count, and its section, left with none, is out of sight until Undo @webkit', async ({ leadPage: page, lead }) => {
  const [, b] = await decisions(lead.web, 2)
  await page.goto('/')
  const decide = page.locator('[data-testid="needs-section"][data-section="decide"]')
  const waiting = page.getByTestId('dash-tabs').getByRole('tab').first()
  await expect(decide).toHaveAttribute('data-count', '1')
  await expect(waiting).toContainText('2')
  await answer(page, b)
  await expect(decide).toBeHidden()
  await expect(waiting).toContainText('1')
  await shot(page, 'b2-held')
  await page.getByTestId('needs-sent-undo').click()
  await expect(decide).toBeVisible()
  await expect(decide).toHaveAttribute('data-count', '1')
  await expect(waiting).toContainText('2')
})
