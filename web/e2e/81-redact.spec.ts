// Playwright test 81 (slice 4 plan, sections 4, 6 and 7; D6; rulings 10 and
// 37; lint.html view 3): Redact… from a scan's hit reads the plan (every
// place it is kept, by count, never the text), takes a reason and the typed
// word, and leaves the marker in place; a file redacted from the gallery
// keeps its tile, and a note that showed it keeps its text and shows
// "Redacted" in the picture's place. The refusal of a text changed after the
// plan was read is the dialog's unit test (components/RedactDialog.test.tsx).
import { want } from './support/api'
import { expect, test } from './support/fixtures'
import { attach, ready } from './support/pictures'
import { append, newTicket, openTicket } from './support/ticket'

const SECRET = ['partner', 'staging', '7'].join('-')

async function addRule(c: Parameters<typeof append>[0]) {
  want(await c.call('POST', '/v1/workspaces/PA/lint/rules', { rule: 'partner', kind: 'literal', pattern: SECRET, reason: 'The partner’s staging name', idempotency_key: `e2e:rule:${Date.now()}` }), 201, 'lint_rule.add')
}

test('Redact… from a scan hit: the plan, a reason, the word, and the marker in place @desktop', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Redact a note', { goal: 'Gone.' })
  await append(lead.web, ticket, { type: 'note', body: `The receipts match on ${SECRET}.` })
  await addRule(lead.web)
  await page.goto('/w/PA/admin/lint')
  await page.getByTestId('lint-scan-run').click()
  await page.getByTestId('lint-scan-redact').first().click()
  const dlg = page.getByTestId('redact-dialog')
  await expect(dlg.getByTestId('redact-places')).toContainText('event')
  await expect(dlg).not.toContainText(SECRET)
  const go = dlg.getByTestId('redact-apply')
  await expect(go).toBeDisabled()
  await dlg.getByTestId('redact-reason').fill('partner name')
  await expect(go).toBeDisabled()
  await dlg.getByTestId('redact-confirm').fill('redact')
  await go.click()
  await expect(dlg.getByTestId('redact-done')).toContainText('redacted by lead')
  await dlg.getByRole('button', { name: 'Close' }).last().click()
  await openTicket(page, ticket)
  await expect(page.getByTestId('entry').first()).toContainText('redacted by lead')
  await expect(page.getByTestId('stream')).not.toContainText(SECRET)
})

test('a file redacted from the gallery keeps its tile, and the note that showed it shows Redacted in place @desktop', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Redact a picture', { goal: 'Gone.' })
  const id = await attach(lead.web, ticket, 'receipt-after.png', undefined, { meta: { device: 'receipt-printer-7' } })
  await ready(lead.web, ticket, id)
  await append(lead.web, ticket, { type: 'note', body: `After: ![The receipt after](attachment:${id})` })
  await openTicket(page, ticket)
  const tile = page.getByTestId('gallery').locator(`[data-attachment="${id}"]`)
  await expect(tile.getByTestId('gallery-meta')).toContainText('receipt-printer-7')
  await tile.getByTestId('gallery-redact').click()
  const dlg = page.getByTestId('redact-dialog')
  await expect(dlg).toContainText('Its bytes and its thumbnail go')
  await dlg.getByTestId('redact-reason').fill('token in screenshot')
  await dlg.getByTestId('redact-confirm').fill('redact')
  await dlg.getByTestId('redact-apply').click()
  await expect(dlg.getByTestId('redact-done')).toBeVisible()
  await dlg.getByRole('button', { name: 'Close' }).last().click()
  // The gallery reads its rows again: the tile is redacted at once, and
  // what was read of its metadata while it was live is gone with it.
  await expect(tile).toHaveAttribute('data-state', 'redacted')
  await expect(tile).not.toContainText('receipt-printer-7')
  await expect(tile).toContainText(/by lead · /)
  await page.reload()
  await expect(tile).toHaveAttribute('data-state', 'redacted')
  await expect(tile).toContainText('Redacted')
  // Who redacted it and when, as attach.html draws it; and the filters
  // count the tile they show.
  await expect(tile).toContainText(/by lead · /)
  await expect(page.getByTestId('gallery').getByTestId('gallery-filters')).toContainText(/All\W*1/)
  const note = page.getByTestId('entry').first()
  await expect(note).toContainText('Redacted')
  await expect(note.locator('img')).toHaveCount(0)
  const read = want(await lead.web.call('GET', `/v1/tickets/${ticket}/entries`), 200, 'entry.list')
  expect(read.entries[0].excerpt).toContain(`attachment:${id}`)
})
