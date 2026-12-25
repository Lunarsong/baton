// Playwright spec 165-arc-pictures (BAT-148 part 1, the owner's BAT-D85
// option A): an arc's pictures on its page. The closed line after The plan,
// "Pictures n" and Show, reads nothing until Show, and an arc without
// pictures has no line and no read. Show opens it in place to The result,
// three across (two on a phone), each picture's callouts as numbered pins
// on it with their list beneath, then each step's pictures and diagrams "In
// its details"; Hide and Show again read nothing more. The house image
// viewer shows a picture's callouts as pins with "Callouts · n" beside it.
import { want } from './support/api'
import { arcsWorld, newArc } from './support/arcs'
import { claimMove, move, ticketVersion } from './support/decision'
import { attach, ready } from './support/pictures'
import { key } from './support/ticket'
import { expect, test } from './support/fixtures'

test('an arc’s pictures: no read until Show and none without pictures; the result with its pins and their list; a step’s picture and diagram; the viewer’s pins; by keyboard @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const w = await arcsWorld(lead.web)
  const bare = await newArc(lead.web, 'Search, faster')
  const arc = await newArc(lead.web, 'Split refunds across cards')
  const form = await attach(lead.web, arc, 'a-desktop.png', 'refund-form.png')
  const receipt = await attach(lead.web, arc, 'receipt-after.png', 'receipt.png')
  const phone = await attach(lead.web, arc, 'a-phone.png', 'refund-phone.png')
  for (const id of [form, receipt, phone]) await ready(lead.web, arc, id)
  const callouts = [
    { x: 70, y: 30, label: 'Each card’s part, at most what it paid' },
    { x: 20, y: 60, label: 'The form checks that the parts add up' },
  ]
  // Each callout as its list shows it: its number, then its label.
  const listed = callouts.map((c, i) => `${i + 1}${c.label}`)
  want(
    await lead.web.call('PATCH', `/v1/tickets/${arc}`, {
      expected_version: await ticketVersion(lead.web, arc),
      fields: {
        pictures: [
          { image: `attachment:${form}`, caption: 'Support’s refund form', callouts },
          { image: `attachment:${receipt}`, caption: 'The customer’s receipt' },
          { image: `attachment:${phone}`, caption: 'The refund form on a phone' },
        ],
      },
    }),
    200,
    'ticket.update pictures',
  )
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(w.planner.session, arc, 'shaping'), 200, 'claim and shape')
  const detail = `The receipt:\n\n![The receipt on a phone](attachment:${phone})\n\n\`\`\`mermaid\nflowchart LR\n  Requested --> Split --> Sent\n\`\`\`\n`
  want(await w.planner.session.call('POST', `/v1/tickets/${arc}/items`, { text: 'The receipt lists each card’s part', done_when: 'A receipt shows each card', detail, idempotency_key: key('item') }), 201, 'item.add')
  want(await w.planner.session.call('POST', `/v1/tickets/${arc}/items`, { text: 'Support can split a refund', done_when: 'Support splits a refund across two cards', idempotency_key: key('item') }), 201, 'item.add')

  const reads: string[] = []
  page.on('request', (r) => {
    if (new URL(r.url()).pathname.endsWith('/pictures')) reads.push(r.url())
  })
  // An arc without pictures: no line, and no read.
  await page.goto(`/t/${bare}`)
  await expect(page.getByRole('heading', { name: 'Search, faster' })).toBeVisible()
  await expect(page.getByTestId('arc-pictures')).toHaveCount(0)

  // Closed: the one line after The plan, its count, Show; still no read.
  await page.goto(`/t/${arc}`)
  const panel = page.getByTestId('arc-pictures')
  await expect(panel).toBeVisible()
  await expect(page.getByTestId('arc-plan')).toBeVisible()
  // Both places in one reading, once the page above them has settled.
  await expect.poll(() => panel.evaluate((p) => p.getBoundingClientRect().y > document.querySelector('[data-testid="arc-plan"]')!.getBoundingClientRect().y)).toBe(true)
  await expect(page.getByTestId('arc-pictures-count')).toHaveText('5')
  const toggle = page.getByTestId('arc-pictures-toggle')
  await expect(toggle).toHaveAccessibleName('Show the pictures')
  await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  await expect(panel.locator('figure')).toHaveCount(0)
  // The ticket's fields, in Details folded under the plan (d15c), leave the pictures to the panel.
  await page.locator('[data-testid="fold-chip"][data-fold="details"]').click()
  const fields = page.getByTestId('ticket-fields')
  await expect(fields).toBeVisible()
  await expect(fields.locator('dt', { hasText: 'Pictures' })).toHaveCount(0)
  await page.waitForTimeout(400)
  expect(reads).toEqual([])

  // By keyboard: Show reads once and opens in place.
  await toggle.focus()
  await page.keyboard.press('Enter')
  await expect(toggle).toHaveAttribute('aria-expanded', 'true')
  await expect(toggle).toHaveAccessibleName('Hide the pictures')
  const result = page.getByTestId('arc-pictures-result')
  await expect(result.getByRole('heading')).toHaveText('The result 3 pictures of what it will look like')
  const tiles = result.locator('figure')
  await expect(tiles).toHaveCount(3)
  await expect(tiles.nth(1).locator('figcaption')).toHaveText('The customer’s receipt')
  expect(reads).toHaveLength(1)

  // Three across at 1280, two on a phone.
  const tops = await Promise.all([0, 1, 2].map(async (i) => (await tiles.nth(i).boundingBox())!.y))
  const phoneView = page.viewportSize()!.width < 600
  expect(tops[1]).toBeCloseTo(tops[0]!, 0)
  if (phoneView) expect(tops[2]).toBeGreaterThan(tops[0]! + 40)
  else expect(tops[2]).toBeCloseTo(tops[0]!, 0)

  // The first picture's pins, labelled and where its callouts put them, and their numbered list.
  const first = tiles.nth(0)
  const pins = first.getByTestId('pin')
  await expect(pins).toHaveCount(2)
  await expect(pins.nth(0)).toHaveAccessibleName('Callout 1')
  const img = (await first.locator('img').boundingBox())!
  expect(img.height).toBeGreaterThan(40)
  for (const [i, c] of callouts.entries()) {
    const pin = (await pins.nth(i).boundingBox())!
    expect(Math.abs(pin.x + pin.width / 2 - (img.x + (img.width * c.x) / 100))).toBeLessThan(3)
    expect(Math.abs(pin.y + pin.height / 2 - (img.y + (img.height * c.y) / 100))).toBeLessThan(3)
  }
  const list = first.getByRole('list', { name: 'Callouts on Support’s refund form' })
  await expect(list.getByRole('listitem')).toHaveText(listed)
  await expect(tiles.nth(1).getByTestId('pin')).toHaveCount(0)

  // The step with a picture or a diagram in its details; the other step is no group.
  const step = page.getByTestId('arc-pictures-step')
  await expect(step).toHaveCount(1)
  await expect(step.getByRole('heading')).toContainText('The receipt lists each card’s part')
  await expect(step.getByRole('heading')).toContainText('In its details')
  // The diagram draws lazily: wait for it, then read the picture's own caption, not the diagram's.
  await expect(step.getByTestId('diagram-figure')).toBeVisible()
  await expect(step.locator('figcaption:not([data-testid="diagram-figure"] figcaption)')).toHaveText('The receipt on a phone')

  // The viewer: the picture's pins over it and Callouts · 2 beside it.
  const open = result.getByRole('button', { name: 'Open Support’s refund form, 2 callouts' })
  await open.focus()
  await page.keyboard.press('Enter')
  const viewer = page.getByTestId('image-viewer')
  await expect(viewer).toBeVisible()
  const marks = viewer.getByTestId('viewer-callouts')
  await expect(marks.getByRole('heading')).toHaveText('Callouts · 2')
  await expect(marks.getByRole('listitem')).toHaveText(listed)
  await expect(viewer.getByTestId('pin')).toHaveCount(2)
  const shown = (await viewer.getByTestId('viewer-image').boundingBox())!
  expect(shown.height).toBeGreaterThan(100)
  const vpin = (await viewer.getByTestId('pin').nth(0).boundingBox())!
  expect(Math.abs(vpin.x + vpin.width / 2 - (shown.x + shown.width * 0.7))).toBeLessThan(4)
  await page.keyboard.press('Escape')
  await expect(viewer).toBeHidden()

  // Hide, then Show again: the same pictures.
  await toggle.focus()
  await page.keyboard.press('Enter')
  await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  await expect(result).toHaveCount(0)
  await page.keyboard.press('Enter')
  await expect(tiles).toHaveCount(3)
})
