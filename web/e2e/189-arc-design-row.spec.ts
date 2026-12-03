// Playwright spec 189-arc-design-row (R360; docs/design/arcs/arc-shaping.html,
// arc-building.html and arc-checking.html draw it): the arc page's Design
// row is the last row of the panel each phase shows, the summary in Shaping
// and Plan review and the brief in Building and Checking. It names each
// design document about the arc by title, linked to it, with who wrote it
// and its Needs updating count when it has one. A document about another
// arc is not in it. doc.list gives no section count, so the row says none.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { agentOn, want, type WebClient } from './support/api'
import { newArc } from './support/arcs'
import { claimMove, move } from './support/decision'
import { expect, test } from './support/fixtures'
import { key, newTicket } from './support/ticket'

async function newDoc(web: WebClient, title: string, text: string, about: string[]): Promise<string> {
  const r = await web.call('POST', '/v1/workspaces/PA/docs', { title, text, about })
  expect([200, 201], `doc.create: ${JSON.stringify(r.body)}`).toContain(r.status)
  return (r.body as { doc: string }).doc
}

interface Want {
  key: string
  title: string
  by: string
  update?: string
}

/** The Design row in the panel the phase shows: its last row, each of the arc's documents linked, and none about another arc. */
async function designRow(page: Page, panel: 'arc-summary' | 'arc-brief', docs: Want[], other: string) {
  const p = page.getByTestId(panel)
  const row = p.getByTestId('arc-design-row')
  await expect(row).toBeVisible()
  await expect(p.locator('dl > div').last()).toHaveAttribute('data-testid', 'arc-design-row')
  await expect(row.locator('dt')).toHaveText('Design')
  const lines = row.getByTestId('arc-design-doc')
  await expect(lines).toHaveCount(docs.length)
  for (const d of docs) {
    const line = row.locator(`[data-doc="${d.key}"]`)
    await expect(line.getByRole('link', { name: d.title, exact: true })).toHaveAttribute('href', `/w/PA/docs/${d.key}`)
    await expect(line.getByTestId('arc-design-by')).toHaveText(`a design document in Baton, by ${d.by}`)
    if (d.update) await expect(line.getByTestId('arc-design-update')).toHaveText(d.update)
    else await expect(line.getByTestId('arc-design-update')).toHaveCount(0)
  }
  await expect(row).not.toContainText(other)
  await expect(row).not.toContainText('sections ·')
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  expect(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)).toBe(false)
}

test('the Design row is the last row of the summary in Shaping and Plan review and of the brief in Building and Checking, with the arc’s documents only (R360)', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const arc = await newArc(lead.web, 'Guest checkout')
  const otherArc = await newArc(lead.web, 'Gift cards at checkout')
  const named = await newTicket(lead.web, 'Send the receipt to the email')
  const design = await newDoc(lead.web, 'Guest checkout: the design', `# Guest checkout\n\nPay with an email address alone.\n\n## The receipt\n\nThe receipt carries a signed link, as ${named} sends it.\n`, [arc])
  const notes = await newDoc(lead.web, 'Guest checkout: the email', '# The email\n\nWhat the guest is sent, and when.\n', [arc])
  const OTHER = 'Gift cards: the design'
  await newDoc(lead.web, OTHER, '# Gift cards\n\nA code beside the card details.\n', [otherArc])
  // The ticket the design's section names closes: that section needs updating (B1c2, R339).
  want(await move(lead.web, named, 'wont-fix', { fields: { wont_fix_reason: 'The receipt goes with the order email.' } }), 200, 'ticket.transition to wont-fix')
  const rows = want(await lead.web.call('GET', '/v1/workspaces/PA/docs', undefined, { arc }), 200, 'doc.list about the arc').docs as { key: string; author: string; sections_needing_update?: number }[]
  expect(rows.map((r) => r.key).sort()).toEqual([design, notes].sort())
  const by = (k: string) => rows.find((r) => r.key === k)!.author
  expect(rows.find((r) => r.key === design)!.sections_needing_update).toBe(1)
  const docs: Want[] = [
    { key: design, title: 'Guest checkout: the design', by: by(design), update: '1 section needs updating' },
    { key: notes, title: 'Guest checkout: the email', by: by(notes) },
  ]

  // Shaping: the summary's last row.
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(planner.session, arc, 'shaping'), 200, 'claim and shape')
  await page.goto(`/t/${arc}`)
  await designRow(page, 'arc-summary', docs, OTHER)
  // Its link opens the document.
  await page.getByTestId('arc-summary').getByRole('link', { name: 'Guest checkout: the email', exact: true }).click()
  await expect(page).toHaveURL(new RegExp(`/w/PA/docs/${notes}$`))

  // Plan review: still the summary's last row.
  want(await planner.session.call('POST', `/v1/tickets/${arc}/items`, { text: 'A guest path beside the member path', idempotency_key: key('item') }), 201, 'item.add')
  want(await move(planner.session, arc, 'plan-review'), 200, 'submit plan')
  want(await planner.session.call('POST', `/v1/tickets/${arc}/claim/release`, { idempotency_key: key('release') }), 200, 'claim.release after the plan')
  await page.goto(`/t/${arc}`)
  await designRow(page, 'arc-summary', docs, OTHER)

  // Building: the brief's last row.
  want(await move(lead.web, arc, 'building'), 200, 'approve plan')
  await page.goto(`/t/${arc}`)
  await expect(page.getByTestId('arc-summary')).toHaveCount(0)
  await designRow(page, 'arc-brief', docs, OTHER)

  // Checking: still the brief's last row.
  const items = want(await lead.web.call('GET', `/v1/tickets/${arc}/items`, undefined, { state: 'all' }), 200, 'item.list').items as { id: string; version: number }[]
  want(await lead.web.call('PATCH', `/v1/tickets/${arc}/items/${items[0]!.id}`, { expected_version: items[0]!.version, state: 'dropped', reason: 'Moved to a follow-up arc.', idempotency_key: key('left') }), 200, 'item dropped')
  want(await claimMove(planner.session, arc, 'checking'), 200, 'the planner takes it to Checking')
  await page.goto(`/t/${arc}`)
  await expect(page.getByTestId('arc-strip')).toBeVisible()
  await designRow(page, 'arc-brief', docs, OTHER)
})

test('an arc with no documents has no Design row; a failed read says so with Try again; on a phone its link is a 44-pixel target (R362)', async ({ leadPage: page, lead }) => {
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const arc = await newArc(lead.web, 'Gift cards at checkout')
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(planner.session, arc, 'shaping'), 200, 'claim and shape')
  const about = (u: URL) => u.pathname === '/v1/workspaces/PA/docs' && u.searchParams.get('arc') === arc
  const listed = page.waitForResponse((r) => about(new URL(r.url())))
  await page.goto(`/t/${arc}`)
  expect((await listed).status()).toBe(200)
  const summary = page.getByTestId('arc-summary')
  await expect(summary).toBeVisible()
  await expect(summary.getByTestId('arc-design-row'), 'no documents, no row').toHaveCount(0)

  const title = 'Gift cards: the design'
  const doc = await newDoc(lead.web, title, '# Gift cards\n\nA code beside the card details.\n', [arc])
  let fail = true
  await page.route(about, (r) => (fail ? r.fulfill({ status: 500, contentType: 'application/problem+json', body: JSON.stringify({ type: 'about:blank', title: 'The server failed.', status: 500, code: 'internal' }) }) : r.continue()))
  await page.reload()
  const row = summary.getByTestId('arc-design-row')
  await expect(row).toContainText('This project’s design documents could not be read.')
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  fail = false
  await row.getByRole('button', { name: 'Try again' }).click()
  const link = row.getByRole('link', { name: title, exact: true })
  await expect(link).toHaveAttribute('href', `/w/PA/docs/${doc}`)
  if ((page.viewportSize()?.width ?? 1280) < 700) {
    const [line, a] = [await row.getByTestId('arc-design-doc').boundingBox(), await link.boundingBox()]
    expect(a!.height, 'a 44-pixel target').toBeGreaterThanOrEqual(44)
    expect(line!.y - a!.y, 'the margins keep its line: the target overflows it by 12 above').toBeCloseTo(12, 0)
  }
})
