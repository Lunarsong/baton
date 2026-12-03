// Playwright spec 188-docs-phone (design-docs-phone.html): the docs pages
// at 390×844. A document's About folds to two names, the changed ones
// first and then the arc and the decision, with +N for the rest, which
// unfolds them in place; the arc reads its state without its title, and
// About's label is for screen readers only. On a wide screen About shows
// every name. Docs, the document, the outline sheet and All comments as a
// sheet each pass axe with no sideways scroll.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { want, type WebClient } from './support/api'
import { newArc } from './support/arcs'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { newTicket } from './support/ticket'

/** A design document about an arc, three tickets and a decision; its key and theirs. */
async function world(web: WebClient): Promise<{ doc: string; arc: string; tickets: string[]; decision: string }> {
  const arc = await newArc(web, 'Guest checkout')
  const tickets = [await newTicket(web, 'Ask for an email at the payment step'), await newTicket(web, 'Send the receipt with the order number'), await newTicket(web, 'Find an order with its number')]
  const decision = (await raise(web)).key
  const text = `## The problem\n\nA shopper without an account stops at the sign-up step. ${tickets.join(', ')} and ${decision} carry it.\n\n## What a guest sees\n\nThe payment step offers Continue as a guest beside sign-in.\n\n## Finding an order later\n\nThe receipt carries a signed link.\n`
  const r = await web.call('POST', '/v1/workspaces/PA/docs', { title: 'Guest checkout: the design', text, about: [arc, ...tickets] })
  expect([200, 201], `doc.create: ${JSON.stringify(r.body)}`).toContain(r.status)
  const doc = (r.body as { doc: string }).doc
  const read = want(await web.call('GET', `/v1/workspaces/PA/docs/${doc}`), 200, 'doc.read') as { arcs?: string[]; tickets?: string[]; decisions?: string[] }
  expect([read.arcs, read.tickets, read.decisions]).toEqual([[arc], tickets, [decision]])
  return { doc, arc, tickets, decision }
}

async function fits(page: Page, what: string) {
  expect((await new AxeBuilder({ page }).analyze()).violations, `${what}: axe`).toEqual([])
  expect(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth), `${what}: no sideways scroll`).toBe(false)
}

test('About folds to two names with +3 on a phone, and unfolds them in place; a wide screen shows every name', async ({ leadPage: page, lead }) => {
  const w = await world(lead.web)
  await page.goto(`/w/PA/docs/${w.doc}`)
  const about = page.getByTestId('doc-about')
  const refs = about.locator('a[data-key]')
  const more = about.getByRole('button', { name: '+3 more' })
  const arc = about.locator(`[data-key="${w.arc}"]`)
  if ((page.viewportSize()?.width ?? 0) >= 700) {
    await expect(refs).toHaveCount(5)
    await expect(more).toHaveCount(0)
    await expect(about.getByText('About', { exact: true })).toBeVisible()
    await expect(arc.getByTestId('doc-about-title')).toBeVisible()
    return
  }
  // design-docs-phone.html: "PA-40 Building", "PA-D7 answered", "+3", on one line.
  await expect(refs).toHaveCount(2)
  expect(await refs.evaluateAll((as) => as.map((a) => a.getAttribute('data-key')))).toEqual([w.arc, w.decision])
  await expect(more).toHaveText('+3')
  await expect(more).toHaveAttribute('aria-expanded', 'false')
  await expect(arc.getByTestId('doc-about-title')).toBeHidden()
  await expect(arc).toContainText('Guest checkout ·')
  await expect(about.getByText('About', { exact: true })).toHaveCSS('position', 'absolute')
  const box = (await about.boundingBox())!
  expect(box.height, 'About is one line').toBeLessThan(30)
  // Each name and +N a 44-pixel target, with the line kept where it was (R362).
  for (const t of [...(await refs.all()), more]) expect((await t.boundingBox())!.height, 'a 44-pixel target').toBeGreaterThanOrEqual(44)
  await fits(page, 'About folded')

  await more.click()
  await expect(refs).toHaveCount(5)
  expect(await refs.evaluateAll((as) => as.map((a) => a.getAttribute('data-key')))).toEqual([w.arc, ...w.tickets, w.decision])
  await expect(more).toHaveCount(0)
  await expect(about.locator(`[data-key="${w.tickets[0]}"]`)).toBeFocused()
  await fits(page, 'About unfolded')
})

test('the docs pages on a phone: Docs, the document, the outline sheet and All comments as a sheet @phone', async ({ leadPage: page, lead }) => {
  const w = await world(lead.web)
  await page.goto('/w/PA/docs')
  await expect(page.getByRole('link', { name: /Guest checkout: the design/ })).toBeVisible()
  await expect(page.getByTestId('docs-import')).toBeVisible()
  await fits(page, 'Docs')

  await page.getByRole('link', { name: /Guest checkout: the design/ }).click()
  await expect(page).toHaveURL(new RegExp(`/w/PA/docs/${w.doc}$`))
  await expect(page.getByTestId('doc-about').getByRole('button', { name: '+3 more' })).toBeVisible()
  // The meta line folds to one line: who saved the version, the version and
  // when ("plan-1 · version 7 · 10 min ago"); the counts are on the head's
  // All comments and the outline row.
  const meta = page.getByTestId('doc-meta')
  await expect(page.getByTestId('doc-saved')).toHaveText(/^lead · version 1 · \S/)
  await expect(meta).not.toContainText('saved by')
  await expect(meta).not.toContainText('section')
  expect((await meta.boundingBox())?.height, 'the meta line is one line').toBeLessThanOrEqual(24)
  await fits(page, 'the document')

  const row = page.getByTestId('doc-outline-row')
  await expect(row).toBeVisible()
  await row.click()
  await expect(row).toHaveAttribute('aria-expanded', 'true')
  await expect(page.getByTestId('doc-outline')).toBeVisible()
  await fits(page, 'the outline')
  await row.click()

  await page.getByTestId('doc-all-comments-button').click()
  const sheet = page.getByRole('dialog', { name: 'All comments' })
  await expect(sheet).toBeVisible()
  await fits(page, 'All comments')
  await sheet.getByRole('button', { name: 'Close' }).click()
  await expect(sheet).toHaveCount(0)
})
