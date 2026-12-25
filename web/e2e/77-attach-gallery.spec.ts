// Playwright test 77 (slice 4 plan, sections 6 and 7; ruling 32; S8): a
// ticket's attachments under its activity: newest first, filtered by kind
// with counts, each tile its picture or file mark, size, whether it was
// linted, its metadata, who and when, and where it is used; the viewer's own
// upload that nothing cites carries Withdraw, which takes it off the ticket;
// a picture opens the viewer over the ticket's pictures, ← and → step, Esc
// closes back on its tile; Show more loads the next 20; none yet says how
// to add one.
import AxeBuilder from '@axe-core/playwright'
import { want } from './support/api'
import { expect, test } from './support/fixtures'
import { raise } from './support/decision'
import { attach, demoFile, ready } from './support/pictures'
import { append, newTicket, openTicket } from './support/ticket'

test('the gallery lists the files under the activity, and Withdraw takes back an uncited upload', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Gallery', { goal: 'Files kept.' })
  const log = await attach(lead.web, ticket, 'checkout/build.log', 'build.log', { meta: { revision: '9c41e7a' } })
  const before = await attach(lead.web, ticket, 'receipt-before.png')
  const after = await attach(lead.web, ticket, 'receipt-after.png')
  const stray = await attach(lead.web, ticket, 'wrong.log')
  await ready(lead.web, ticket, before)
  await ready(lead.web, ticket, after)
  await append(lead.web, ticket, { type: 'note', body: `Before: ![The receipt before](attachment:${before})` })
  await openTicket(page, ticket)

  const gallery = page.getByTestId('gallery')
  await expect(gallery).toBeVisible()
  // Under the activity, so the summary and the activity keep the first screen.
  const [g, a] = await Promise.all([gallery.boundingBox(), page.getByTestId('stream').boundingBox()])
  expect(g!.y).toBeGreaterThan(a!.y)
  const items = gallery.getByTestId('gallery-item')
  await expect(items).toHaveCount(4)
  await expect(items.first()).toHaveAttribute('data-attachment', stray)
  await expect(gallery.getByTestId('gallery-filters')).toContainText(/Images\W*2/)
  const logTile = gallery.locator(`[data-attachment="${log}"]`)
  await expect(logTile).toContainText('build.log')
  await expect(logTile).toContainText('linted')
  await expect(logTile).toContainText('revision=9c41e7a')
  await expect(logTile).toContainText('4 lines')
  await expect(gallery.locator(`[data-attachment="${before}"]`).getByTestId('gallery-used')).toContainText('Used in')
  await expect(gallery.locator(`[data-attachment="${after}"]`).getByTestId('gallery-used')).toHaveText('Not used yet')

  // Only the uploader's own uncited file carries Withdraw; the cited one does not.
  await expect(gallery.locator(`[data-attachment="${before}"]`).getByTestId('gallery-withdraw')).toHaveCount(0)
  await gallery.locator(`[data-attachment="${stray}"]`).getByTestId('gallery-withdraw').click()
  await expect(items).toHaveCount(3)
  const withdrawn = want(await lead.web.call('GET', `/v1/tickets/${ticket}/attachments`, undefined, { state: 'withdrawn' }), 200, 'attachment.list')
  expect(withdrawn.attachments.map((x: { id: string }) => x.id)).toEqual([stray])

  // Images only.
  await gallery.getByRole('radio', { name: /Images/ }).click()
  await expect(items).toHaveCount(2)
  const axe = await new AxeBuilder({ page }).include('[data-testid="gallery"]').analyze()
  expect(axe.violations).toEqual([])
})

test('a picture that cannot be drawn says so and opens its file, beside one with a preview: in the gallery, in text and on a decision', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Previews', { goal: 'Every picture shows or says why.' })
  const drawn = await attach(lead.web, ticket, 'receipt-before.png')
  const file = await demoFile('receipt-after.png', 'torn.png')
  const bytes = Buffer.from(file.bytes)
  bytes.fill(0xff, bytes.indexOf('IDAT') + 4, bytes.indexOf('IDAT') + 12) // its pixels do not inflate
  const torn = want(await lead.web.upload(ticket, { ...file, bytes }), 201, 'attachment.upload').attachment.id
  await ready(lead.web, ticket, drawn)
  await expect.poll(async () => want(await lead.web.call('GET', `/v1/tickets/${ticket}/attachments/${torn}`), 200, 'attachment.get').attachment.state).toBe('no_preview')
  await append(lead.web, ticket, { type: 'note', body: `One: ![The receipt](attachment:${drawn})\n\nTwo: ![The torn one](attachment:${torn})` })
  const d = await raise(lead.web, {
    question: 'Which receipt is right?',
    addressee: 'lead',
    blocks: [ticket],
    options: [
      { key: 'A', label: 'The first', images: [{ image: `attachment:${drawn}`, caption: 'The first' }] },
      { key: 'B', label: 'The torn one', images: [{ image: `attachment:${torn}`, caption: 'The torn one' }] },
    ],
  })
  await openTicket(page, ticket)

  const gallery = page.getByTestId('gallery')
  await expect(gallery.locator(`button[data-picture="${drawn}"] img`)).toBeVisible()
  const off = gallery.locator(`[data-attachment="${torn}"]`).getByRole('link', { name: 'torn.png: no preview; open the file' })
  await expect(off).toContainText('No preview')
  await expect(off).toContainText('too large, or it cannot be drawn')
  await expect(off).toHaveAttribute('href', new RegExp(`/${torn}/`))

  const text = page.getByTestId('stream').getByRole('link', { name: 'The torn one: No preview' })
  await expect(text).toBeVisible()

  await page.goto(`/d/${d.key}`)
  const card = page.getByTestId('decision-card')
  await expect(card.locator('[data-testid="option-card"][data-option="A"] [data-testid="option-pictures"] img')).toBeVisible()
  const strip = card.locator('[data-testid="option-card"][data-option="B"] [data-testid="option-pictures"]')
  await expect(strip).toContainText('No preview')
  await expect(strip.getByRole('link')).toHaveAttribute('href', new RegExp(`/${torn}/`))
})

test('a file with twenty metadata pairs at their limits keeps its tile short: three chips of one line, then how many more', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Gallery metadata', { goal: 'Files kept.' })
  const meta: Record<string, string> = {}
  for (let i = 0; i < 20; i++) meta[`k${String(i).padStart(2, '0')}-${'a'.repeat(36)}`] = '<'.repeat(200)
  const log = await attach(lead.web, ticket, 'checkout/build.log', 'build.log', { meta })
  await openTicket(page, ticket)
  const tile = page.getByTestId('gallery').locator(`[data-attachment="${log}"]`)
  const chips = tile.getByTestId('gallery-meta').locator(':scope > span')
  await expect(chips).toHaveCount(4)
  await expect(chips.last()).toHaveText('+17 more')
  for (const box of await chips.evaluateAll((els) => els.map((e) => e.getBoundingClientRect().height))) expect(box).toBeLessThanOrEqual(22)
  // Four chips of one line each with their gaps; the whole tile measures
  // about 424 px on a desktop and 436 on a phone, where uncut chips would
  // make it over 20,000.
  expect((await tile.getByTestId('gallery-meta').boundingBox())!.height, 'the chips’ height').toBeLessThanOrEqual(4 * 22 + 3 * 4)
  expect((await tile.boundingBox())!.height, 'the tile’s height').toBeLessThanOrEqual(480)
})

test('a picture opens the viewer over the ticket’s pictures, and Esc goes back to its tile', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Gallery viewer', { goal: 'Look closely.' })
  const before = await attach(lead.web, ticket, 'receipt-before.png')
  const after = await attach(lead.web, ticket, 'receipt-after.png')
  await ready(lead.web, ticket, before)
  await ready(lead.web, ticket, after)
  await openTicket(page, ticket)
  const tile = page.getByTestId('gallery').locator(`button[data-picture="${after}"]`)
  await tile.click()
  const viewer = page.getByTestId('image-viewer')
  await expect(viewer).toContainText(`${ticket}’s pictures · 1 of 2`)
  await expect(viewer.getByRole('heading', { name: 'receipt-after.png' })).toBeVisible()
  const file = new RegExp(`^/v1/tickets/${ticket}/attachments/${after}/content\\?v=[0-9a-f]{12}$`)
  await expect(viewer.getByTestId('viewer-image')).toHaveAttribute('src', file)
  // The viewer offers its file once: the tools' Open in a new tab.
  await expect(viewer.locator('a[href*="/content"]')).toHaveCount(1)
  await expect(viewer.getByTestId('viewer-new-tab')).toHaveAttribute('href', file)
  await page.keyboard.press('ArrowRight')
  await expect(viewer).toContainText('2 of 2')
  await expect(viewer.getByRole('heading', { name: 'receipt-before.png' })).toBeVisible()
  // Nothing in it answers or moves.
  await expect(viewer.getByRole('button', { name: /^(Choose|Send|Move)/ })).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(viewer).toHaveCount(0)
  await expect(page.getByTestId('gallery').locator(`button[data-picture="${before}"]`)).toBeFocused()
})

test('Show more loads the next 20, and a ticket with none says how to add one', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Many files', { goal: 'Paged.' })
  for (let i = 0; i < 21; i++) await attach(lead.web, ticket, 'checkout/build.log', `build-${i}.log`)
  const empty = await newTicket(lead.web, 'No files', { goal: 'None yet.' })
  await openTicket(page, ticket)
  const items = page.getByTestId('gallery').getByTestId('gallery-item')
  await expect(items).toHaveCount(20)
  await page.getByTestId('gallery-more').click()
  await expect(items).toHaveCount(21)
  await openTicket(page, empty)
  await expect(page.getByTestId('gallery-empty')).toContainText('No attachments yet.')
  await expect(page.getByTestId('gallery-empty')).toContainText(`baton attach ${empty} FILE`)
})

test('Server admin names the store and each workspace’s stored bytes against its quota, and Config the workspace’s own @desktop', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Stored bytes', { goal: 'Counted.' })
  await attach(lead.web, ticket, 'receipt-before.png')
  await page.goto('/admin')
  await expect(page.getByTestId('storage-line')).toContainText('Disk store')
  await expect(page.getByTestId('storage-line')).toContainText('free')
  await expect(page.getByTestId('ws-stored').first()).toContainText(/ of 10\.7 GB| of \d/)
  await page.goto('/w/PA/admin/config#json')
  await expect(page.getByTestId('config-stored')).toContainText(/Files: .* of .* stored/)
})
