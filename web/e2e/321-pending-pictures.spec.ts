// A picture whose preview is being made shows itself once it is there
// (lib/previews): saved in a document's section, and in a ticket's note and
// its Attachments, with no reload. What the person was doing stays: the
// text of a section being written, its focus and its caret, and the line
// being read below a picture above the window. Desktop and phone; the
// ticket's in WebKit too, whose pages keep their place in their own way.
import type { Page } from '@playwright/test'
import { want, type WebClient } from './support/api'
import { expect, test } from './support/fixtures'
import { attach, demoFile, ready } from './support/pictures'
import { shot } from './support/shots'
import { append, newTicket, openTicket } from './support/ticket'

const READS = /\/v1\/tickets\/[^/?]+(\/(attachments(\/at_\w+)?|entries(\/\w+)?|summary))?(\?.*)?$/
const ROW = /\/attachments\/(at_\w+)$/

/**
 * The server makes a preview within about two seconds, sometimes before the
 * page's first read: the page is told that every preview is still being
 * made until the test says that one is there. asked is the pictures asked
 * for by their own row, in order.
 */
async function makingPreviews(page: Page) {
  const there = new Set<string>()
  const asked: string[] = []
  const as = (x: unknown): unknown => {
    if (Array.isArray(x)) return x.map(as)
    if (!x || typeof x !== 'object') return x
    const o = Object.fromEntries(Object.entries(x).map(([k, v]) => [k, as(v)]))
    return typeof o.id === 'string' && o.id.startsWith('at_') && o.state === 'ready' && !there.has(o.id) ? { ...o, state: 'pending' } : o
  }
  await page.route(READS, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback()
    const id = ROW.exec(new URL(route.request().url()).pathname)?.[1]
    if (id) asked.push(id)
    const r = await route.fetch()
    await route.fulfill(r.ok() ? { response: r, json: as(await r.json()) } : { response: r })
  })
  return { asked, made: (id: string) => void there.add(id), end: () => page.unrouteAll({ behavior: 'ignoreErrors' }) }
}

/** An image that has drawn its picture. */
async function drawn(page: Page, id: string) {
  await expect.poll(() => page.evaluate((x) => Array.from(document.querySelectorAll<HTMLImageElement>(`[data-picture="${x}"] img`)).some((i) => i.complete && i.naturalWidth > 0), id)).toBe(true)
}

async function newDoc(web: WebClient): Promise<{ key: string; ids: string[] }> {
  const text = '## The problem\n\nA guest has no account.\n\n## What a guest sees\n\nAn email and the card.\n\n## Building it\n\nThe form comes first.\n'
  const r = want(await web.call('POST', '/v1/workspaces/PA/docs', { title: 'Guest checkout', text }), 201, 'doc.create') as { doc: string }
  const read = want(await web.call('GET', `/v1/workspaces/PA/docs/${r.doc}`), 200, 'doc.read') as { outline: { id: string }[] }
  return { key: r.doc, ids: read.outline.map((o) => o.id) }
}

test('a picture saved in a section shows itself once its preview is made, while another section is being written', async ({ leadPage: page, lead, isMobile }) => {
  const { key, ids } = await newDoc(lead.web)
  const previews = await makingPreviews(page)
  await page.goto(`/w/PA/docs/${key}`)
  const section = (n: number) => page.locator(`[data-testid="doc-section"][data-section="${ids[n - 1]}"]`)
  await section(2).getByRole('button', { name: 'Edit section 2' }).click()
  const f = await demoFile('receipt-after.png', 'The receipt.png')
  await section(2).getByTestId('doc-edit-text-file').setInputFiles({ name: f.name, mimeType: 'image/png', buffer: Buffer.from(f.bytes) })
  const box = section(2).getByRole('textbox', { name: 'Section 2’s text' })
  await expect(box).toHaveValue(/\]\(attachment:at_\w+\)/)
  const id = /attachment:(at_\w+)/.exec(await box.inputValue())![1]!
  await section(2).getByRole('button', { name: 'Save section' }).click()
  await expect(section(2)).not.toHaveAttribute('data-editing', 'true')
  const waits = section(2).getByRole('img', { name: 'The receipt: On its way' })
  await expect(waits).toBeVisible()

  await section(3).getByRole('button', { name: 'Edit section 3' }).click()
  const writing = section(3).getByRole('textbox', { name: 'Section 3’s text' })
  await writing.fill('The form comes first, then the receipt.')
  await writing.evaluate((e: HTMLTextAreaElement) => e.setSelectionRange(8, 8))
  await waits.scrollIntoViewIfNeeded()
  await shot(page, `doc-${isMobile ? 390 : 1280}-making`)
  await ready(lead.web, key, id)
  // It has been asked for, and still says so.
  await expect.poll(() => previews.asked).toContain(id)
  await expect(waits).toBeVisible()
  const top = () => writing.evaluate((e) => e.getBoundingClientRect().top)
  const before = await top()

  previews.made(id)
  const shown = section(2).getByRole('button', { name: 'Open the picture: The receipt' })
  await expect(shown).toBeVisible({ timeout: 15_000 })
  await expect(waits).toHaveCount(0)
  const picture = (await shown.boundingBox())!
  // What is below moves by no more than the picture takes, its margin with it.
  expect(Math.abs((await top()) - before)).toBeLessThanOrEqual(picture.height + 16)
  await drawn(page, id)
  await expect(writing).toBeFocused()
  await expect(writing).toHaveValue('The form comes first, then the receipt.')
  expect(await writing.evaluate((e: HTMLTextAreaElement) => [e.selectionStart, e.selectionEnd])).toEqual([8, 8])
  await shot(page, `doc-${isMobile ? 390 : 1280}-shown`)
  await previews.end()
})

test('a note’s picture shows itself in the history and in Attachments, and the line being read below it stays where it is @webkit', async ({ leadPage: page, lead, isMobile }) => {
  const ticket = await newTicket(lead.web, 'Show the receipt', { goal: 'Pictures in notes.' })
  const [a, b] = [await attach(lead.web, ticket, 'receipt-after.png'), await attach(lead.web, ticket, 'receipt-before.png')]
  await ready(lead.web, ticket, a)
  await ready(lead.web, ticket, b)
  await append(lead.web, ticket, { type: 'note', body: `The receipt as a guest sees it:\n\n![The receipt](attachment:${a})` })
  await append(lead.web, ticket, { type: 'note', body: `As it was:\n\n![The old one](attachment:${b})` })
  for (const what of ['After', 'Later']) await append(lead.web, ticket, { type: 'note', body: Array.from({ length: 9 }, (_, i) => `${what}, line ${i + 1}.`).join('\n\n') })
  const previews = await makingPreviews(page)
  previews.made(b)
  await openTicket(page, ticket)
  const waits = page.locator('[data-md]').getByRole('img', { name: 'The receipt: On its way' })
  await expect(waits).toBeVisible()
  const tile = page.locator(`[data-testid="gallery-item"][data-attachment="${a}"]`)
  await expect(tile).toContainText('On its way')
  await waits.scrollIntoViewIfNeeded()
  await shot(page, `ticket-${isMobile ? 390 : 1280}-making`)

  // The other picture is opened in place, and a line below both is read.
  await page.locator('[data-md]').getByRole('button', { name: 'Open the picture: The old one' }).click()
  await expect(page.getByTestId('picture-in-place')).toBeVisible()
  await expect.poll(() => page.getByTestId('picture-in-place-image').evaluate((e: HTMLImageElement) => e.complete && e.naturalWidth > 0)).toBe(true)
  const below = page.locator('[data-md] p').filter({ hasText: 'After, line 9.' })
  const top = () => below.evaluate((e) => Math.round(e.getBoundingClientRect().top))
  // Once the page around it is still, 200 px below the window's top, with both pictures' notes above it.
  let before = NaN
  await expect
    .poll(async () => {
      const was = before
      await below.evaluate((e) => window.scrollBy({ top: e.getBoundingClientRect().top - 200, behavior: 'instant' }))
      await page.waitForTimeout(200)
      before = await top()
      return was === before
    })
    .toBe(true)
  expect(await page.getByTestId('picture-in-place').evaluate((e) => e.getBoundingClientRect().bottom)).toBeLessThan(0)
  const long = await page.evaluate(() => document.documentElement.scrollHeight)

  previews.made(a)
  const shown = page.locator('[data-md]').getByRole('button', { name: 'Open the picture: The receipt' })
  await expect(shown).toBeAttached({ timeout: 15_000 })
  expect(await shown.evaluate((e) => e.getBoundingClientRect().height)).toBeGreaterThan(100)
  // The page above has grown by the picture, and the line has not moved.
  expect(await page.evaluate(() => document.documentElement.scrollHeight)).toBeGreaterThan(long + 100)
  await expect.poll(async () => Math.abs((await top()) - before)).toBeLessThanOrEqual(1)
  await expect(page.getByTestId('picture-in-place')).toBeVisible()
  await expect(tile.getByRole('button', { name: /^Open / })).toBeVisible()
  // One ask told both places, and the picture that was there was never asked for.
  expect(new Set(previews.asked)).toEqual(new Set([a]))
  await shown.scrollIntoViewIfNeeded()
  await drawn(page, a)
  await shot(page, `ticket-${isMobile ? 390 : 1280}-shown`)
  await previews.end()
})
