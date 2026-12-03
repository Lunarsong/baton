// Playwright test 113 (BAT-33): a field's text, on the desktop and the
// phone. A ticket awaits approval with a three-row verification table: one
// cell holds two addresses, one a javascript: text, one a line break and a
// long address. On the review step each row of the table is its own list
// item; on the ticket's side panel each is its own table row. In both, each
// http or https address is a link that opens in a new tab with
// rel="noopener noreferrer nofollow", its trailing punctuation outside it;
// the javascript: text stays text; the line break stays. The review step's
// rows stand 8 pixels apart (--space-2). The side panel's table fits its
// width without breaking a word: it never scrolls sideways, and no word
// outside a link, in its head or its cells, spans two lines (R177).
import type { Locator } from '@playwright/test'
import { expect, test, type Lead } from './support/fixtures'
import { goalTicket, moveTo, reviewFirst } from './support/needs'

const REL = 'noopener noreferrer nofollow'
const LONG = 'https://example.org/builds/0123456789abcdefghijklmnopqrstuvwxyz/0123456789abcdefghijklmnopqrstuvwxyz/report'
const ROWS = [
  { check: 'unit tests', result: 'pass', evidence: 'Run at https://example.org/ci/runs/41, its files at https://example.org/ci/runs/41/files.' },
  { check: 'script check', result: 'pass', evidence: 'javascript:alert(1) stays text' },
  { check: 'manual', result: 'pass', evidence: `First line\nSecond line: ${LONG}` },
]
const ADDRESSES = ['https://example.org/ci/runs/41', 'https://example.org/ci/runs/41/files', LONG]

/** A ticket awaiting approval whose verification holds ROWS; its key. */
async function awaiting(lead: Lead): Promise<string> {
  const t = await goalTicket(lead.web, 'Field text: rows, addresses and line breaks')
  await moveTo(lead.web, t, 'ready')
  await moveTo(lead.web, t, 'in-progress')
  await moveTo(lead.web, t, 'in-review', { fields: { head_revision: 'a1b2c3d4', verification: ROWS } })
  await reviewFirst(lead.web, t, 'awaiting-approval')
  await moveTo(lead.web, t, 'awaiting-approval')
  return t
}

/** The three rows' text and links, as both places show them. */
async function expectRows(scope: Locator, rows: Locator) {
  await expect(rows).toHaveCount(3)
  for (const href of ADDRESSES) {
    const a = scope.locator(`a[href="${href}"]`)
    await expect(a).toHaveCount(1)
    await expect(a).toHaveText(href)
    await expect(a).toHaveAttribute('target', '_blank')
    await expect(a).toHaveAttribute('rel', REL)
  }
  await expect(scope.locator('a')).toHaveCount(ADDRESSES.length)
  await expect(rows.nth(1)).toContainText('javascript:alert(1) stays text')
  await expect(rows.nth(1).locator('a')).toHaveCount(0)
  // The line break stays: innerText follows white-space, so a collapsed
  // break reads as a space.
  expect(await rows.nth(2).evaluate((el) => (el as HTMLElement).innerText)).toContain('First line\nSecond line')
}

/** The words of an element's text, outside its links, that a line break splits: those whose line boxes have more than one top. */
async function brokenWords(el: Locator): Promise<string[]> {
  return el.evaluate((root) => {
    const broken: string[] = []
    const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
    for (let n = walk.nextNode(); n; n = walk.nextNode()) {
      if (n.parentElement?.closest('a')) continue
      const word = /\S+/g
      for (let m = word.exec(n.textContent ?? ''); m; m = word.exec(n.textContent ?? '')) {
        const r = document.createRange()
        r.setStart(n, m.index)
        r.setEnd(n, m.index + m[0].length)
        if (new Set(Array.from(r.getClientRects(), (b) => Math.round(b.top))).size > 1) broken.push(m[0])
      }
    }
    return broken
  })
}

test('a field’s rows stand apart, its addresses are links, its line breaks stay; the side panel’s table fits', async ({ leadPage: page, lead }) => {
  const key = await awaiting(lead)

  // The review step: the verification's rows as a list, one item a row.
  await page.goto(`/t/${key}?review`)
  const filled = page.getByTestId('review-filled')
  await expect(filled).toBeVisible()
  await expectRows(filled, filled.getByRole('listitem'))
  await expect(filled.getByRole('listitem').first()).toContainText(`unit tests · pass · Run at ${ADDRESSES[0]}, its files at ${ADDRESSES[1]}.`)
  await expect(filled.getByText('a1b2c3d4', { exact: true })).toBeVisible()
  // The rows stand apart: --space-2 between them. Soft, so the side panel's
  // checks still run when it fails.
  const [first, second] = [await filled.getByRole('listitem').nth(0).boundingBox(), await filled.getByRole('listitem').nth(1).boundingBox()]
  expect.soft(second!.y - (first!.y + first!.height), 'the gap between the rows').toBeCloseTo(8, 0)

  // The ticket page's side panel: one table row a row, and no sideways scroll.
  await page.goto(`/t/${key}`)
  const fields = page.getByTestId('ticket-fields')
  await fields.scrollIntoViewIfNeeded()
  await expect(fields).toBeVisible()
  await expectRows(fields, fields.locator('tbody tr'))
  const region = fields.getByRole('region', { name: "The field's rows" })
  const { scroll, client } = await region.evaluate((el) => ({ scroll: el.scrollWidth, client: el.clientWidth }))
  expect(scroll, 'the side panel’s table scrolls sideways').toBeLessThanOrEqual(client)
  // Every word stays whole, in the head and in the cells ("check", "pass");
  // only an address may break anywhere.
  expect(await brokenWords(region), 'the words a line break splits').toEqual([])
})
