// Docs (design-docs plan, section 6; docs.html, BAT-D51): the workspace's
// design documents in one list, newest change first, each row its title
// and first line, its arc, its author, its open comments, when it changed
// and, in words beside the mark, the sections that need updating; search;
// the Arc, Author and Needs updating filters; the empty state. Docs sits
// after Board and Progress in the app bar, a workspace page as Board is. A viewer reads
// the list. At 1280 the list has its head row and columns; at 390 the arc
// and author fold away and nothing scrolls sideways.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { humanOn, want, type WebClient } from './support/api'
import { newArc } from './support/arcs'
import { move } from './support/decision'
import { expect, test } from './support/fixtures'
import { newTicket } from './support/ticket'

async function newDoc(web: WebClient, title: string, text: string, about?: string[]): Promise<string> {
  const r = await web.call('POST', '/v1/workspaces/PA/docs', { title, text, about })
  expect([200, 201], `doc.create: ${JSON.stringify(r.body)}`).toContain(r.status)
  return (r.body as { doc: string }).doc
}

function rows(page: Page) {
  return page.getByTestId('docs-list').locator('[data-doc]')
}

async function sideways(page: Page): Promise<boolean> {
  return page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)
}

test('Docs says no design documents yet, and Docs is in the bar after Board and Progress', async ({ leadPage: page }) => {
  await page.goto('/w/PA/board')
  const phone = (page.viewportSize()?.width ?? 1280) < 1100
  const menu = page.getByRole('button', { name: 'Menu' })
  if (phone) await menu.click()
  const scope = page.getByRole('navigation', { name: 'Main' })
  await expect(scope.getByRole('link', { name: 'Board', exact: true })).toBeVisible()
  const names = await scope.getByRole('link').allTextContents()
  const board = names.findIndex((n) => n.trim() === 'Board')
  expect(board).toBeGreaterThanOrEqual(0)
  expect(names.slice(board + 1, board + 3).map((n) => n.trim())).toEqual(['Progress', 'Docs'])
  await scope.getByRole('link', { name: 'Docs', exact: true }).click()
  await expect(page).toHaveURL(/\/w\/PA\/docs$/)
  await expect(page.getByRole('heading', { level: 1, name: 'Docs' })).toBeVisible()
  await expect(page.getByTestId('docs-empty')).toContainText('No design documents yet')
  if (!phone) await expect(page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Docs', exact: true })).toHaveAttribute('aria-current', 'page')
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  expect(await sideways(page)).toBe(false)
})

test('Docs lists every document newest change first, with search and the Arc, Author and Needs updating filters', async ({ leadPage: page, lead }) => {
  const arc = await newArc(lead.web, 'Guest checkout')
  const named = await newTicket(lead.web, 'Send the receipt')
  const gift = await newDoc(lead.web, 'Gift cards at checkout', `# Gift cards at checkout\n\nA gift card code beside the card details.\n\n## What it covers\n\nThe order total, as ${named} sends it.\n`)
  const guest = await newDoc(lead.web, 'Guest checkout: the design', '# Guest checkout\n\nPay with an email address alone, and find the order again later.\n\n## The problem\n\nA guest has no account.\n', [arc])
  // A ticket the gift card document's section names closes: that section
  // needs updating (B1c2). A ticket changes, as a document reads it, when it
  // moves into or out of a done or closed state (R339), not on every move.
  want(await move(lead.web, named, 'wont-fix', { fields: { wont_fix_reason: 'The receipt goes with the order email.' } }), 200, 'ticket.transition to wont-fix')

  await page.goto('/w/PA/docs')
  await expect(rows(page)).toHaveCount(2)
  await expect(rows(page).nth(0)).toHaveAttribute('data-doc', guest)
  await expect(rows(page).nth(1)).toHaveAttribute('data-doc', gift)
  const first = rows(page).nth(0)
  await expect(first).toContainText('Guest checkout: the design')
  await expect(first).toContainText('Pay with an email address alone')
  await expect(first.getByTestId('doc-when')).toHaveText('just now')
  await expect(first.getByTestId('doc-comments')).toContainText('0')
  await expect(first.getByRole('link')).toHaveAttribute('href', `/w/PA/docs/${guest}`)

  const phone = (page.viewportSize()?.width ?? 1280) < 1000
  if (phone) {
    await expect(page.getByTestId('docs-headrow')).toBeHidden()
    await expect(first.getByTestId('doc-arc')).toBeHidden()
    await expect(first.getByTestId('doc-by')).toBeHidden()
  } else {
    await expect(page.getByTestId('docs-headrow')).toBeVisible()
    await expect(first.getByTestId('doc-arc')).toHaveText(arc)
    await expect(first.getByTestId('doc-by')).toHaveText('lead')
    await expect(rows(page).nth(1).getByTestId('doc-arc')).toHaveText('No project')
    // One line a row: the title's cell and its columns share a top.
    const top = async (id: string) => (await first.getByTestId(id).boundingBox())!.y
    expect(Math.abs((await top('doc-by')) - (await top('doc-when')))).toBeLessThan(4)
  }
  expect(await sideways(page)).toBe(false)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])

  // Search reads titles and the text.
  await page.getByTestId('docs-search').fill('gift card')
  await expect(rows(page)).toHaveCount(1)
  await expect(rows(page).nth(0)).toHaveAttribute('data-doc', gift)
  await page.getByTestId('docs-search').fill('nothing names this')
  await expect(page.getByTestId('docs-none')).toContainText('No documents match')
  await page.getByTestId('docs-search').fill('')
  await expect(rows(page)).toHaveCount(2)

  // Arc: the documents about it.
  await page.getByTestId('docs-arc').click()
  await page.getByTestId('docs-arc-panel').getByRole('button', { name: arc }).click()
  await expect(rows(page)).toHaveCount(1)
  await expect(rows(page).nth(0)).toHaveAttribute('data-doc', guest)
  await expect(page.getByTestId('docs-arc')).toContainText(arc)
  await page.getByTestId('docs-arc').click()
  await page.getByTestId('docs-arc-panel').getByRole('button', { name: 'Any project' }).click()
  await expect(rows(page)).toHaveCount(2)

  // Author: the documents someone started.
  await page.getByTestId('docs-author').click()
  await page.getByTestId('docs-author-panel').getByRole('button', { name: 'lead' }).click()
  await expect(rows(page)).toHaveCount(2)
  await page.getByTestId('docs-author').click()
  await page.getByTestId('docs-author-panel').getByRole('button', { name: 'Anyone' }).click()

  // Needs updating: the sections that need it, in words beside the mark.
  const needs = page.getByTestId('docs-needs')
  await expect(needs).toHaveAttribute('aria-pressed', 'false')
  await expect(needs).toContainText('Needs updating · 1')
  await expect(page.locator(`[data-doc="${gift}"]`).getByTestId('doc-update')).toContainText('1 section')
  await expect(page.locator(`[data-doc="${guest}"]`).getByTestId('doc-update')).toHaveCount(0)
  await needs.click()
  await expect(needs).toHaveAttribute('aria-pressed', 'true')
  await expect(rows(page)).toHaveCount(1)
  await expect(rows(page).nth(0)).toHaveAttribute('data-doc', gift)
  await needs.click()
  await expect(rows(page)).toHaveCount(2)
})

test('A viewer reads Docs', async ({ lead, baton, browser }, info) => {
  await newDoc(lead.web, 'How review works', '# How review works\n\nThe steps every ticket passes, and who reviews.\n')
  const viewer = await humanOn(lead.web, 'PA', 'pat', 'viewer')
  const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
  await ctx.addCookies([viewer.browserCookie(baton.url)])
  const page = await ctx.newPage()
  await page.goto('/w/PA/docs')
  await expect(rows(page)).toHaveCount(1)
  await expect(rows(page).nth(0)).toContainText('How review works')
  await expect(page.getByRole('button', { name: /New document|Import/ })).toHaveCount(0)
  await ctx.close()
})
