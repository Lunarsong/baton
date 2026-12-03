// Playwright spec 248-auto-composer (BAT-225): the composer's Addressed to
// starts at Automatic for a question. The line under it names who works
// the ticket ("Goes to impl-2: impl-2 holds this ticket's claim"); Post sends assign auto
// with no addressee, passes the check that asks whom to ask, and the
// question goes to impl-2. Choosing a person sends that addressee alone.
// Graphite dark and light, axe on the composer and its open picker.
import AxeBuilder from '@axe-core/playwright'
import type { Page, Request } from '@playwright/test'
import { want } from './support/api'
import { assignWorld, ticketWithPaths } from './support/assign'
import { expect, test } from './support/fixtures'
import { moveTo } from './support/needs'
import { openPicker, pickIn } from './support/picker'
import { setLook, type Theme } from './support/ticket'

async function axe(page: Page, where: string) {
  expect((await new AxeBuilder({ page }).include(where).analyze()).violations).toEqual([])
}

function posted(page: Page, key: string): Promise<Record<string, unknown>> {
  return page
    .waitForRequest((r: Request) => r.method() === 'POST' && new URL(r.url()).pathname === `/v1/tickets/${key}/entries`)
    .then((r) => r.postDataJSON() as Record<string, unknown>)
}

test('a question from the composer starts at Automatic, names who holds the claim, and goes to it; a person chosen goes alone @webkit', async ({ leadPage: page, lead }) => {
  const w = await assignWorld(lead.web)
  const key = await ticketWithPaths(lead.web, 'Gift card balance double counts a voided refund', 'A voided refund leaves the balance as it was.', ['giftcards/balance.go'])
  await moveTo(lead.web, key, 'ready')
  want(await w.impl2.session.call('POST', `/v1/tickets/${key}/claim`, { idempotency_key: `take-${key}` }), 200, 'claim.take')

  const d = page.getByTestId('composer-inline')
  const to = d.getByTestId('composer-addressee')
  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: `/t/${key}` })
    await d.getByLabel('Type').selectOption('question')
    await expect(to.getByTestId('picker-open')).toContainText('Automatic')
    await expect(to.locator('[id$="-hint"]')).toHaveText("Goes to impl-2: impl-2 holds this ticket's claim.")
    await axe(page, '[data-testid="composer-inline"]')
    const panel = await openPicker(to)
    await expect(panel.locator('[role="option"]').first()).toHaveAttribute('data-value', '@automatic')
    await expect(panel.locator('[role="option"]').first()).toContainText('impl-2')
    await axe(page, '[data-testid="composer-inline"]')
    await page.keyboard.press('Escape')
    await expect(panel).toHaveCount(0)
  }

  await d.getByLabel('New entry').fill('Is the voided refund written to the ledger at all?')
  const sent = posted(page, key)
  await d.getByTestId('composer-add').click()
  expect((await sent).fields).toEqual({ assign: 'auto' })
  const list = () => lead.web.call('GET', `/v1/tickets/${key}/entries`, undefined, { type: 'question', state: 'all', limit: 20 })
  await expect.poll(async () => want(await list(), 200, 'entry.list').entries.map((e: { addressee: string }) => e.addressee)).toEqual(['impl-2'])

  // A person chosen goes alone, with no assign auto.
  await d.getByLabel('Type').selectOption('question')
  await pickIn(to, 'sam')
  await d.getByLabel('New entry').fill('Do the shop’s refunds ever get voided by hand?')
  const again = posted(page, key)
  await d.getByTestId('composer-add').click()
  expect((await again).fields).toEqual({ addressee: 'sam' })
})
