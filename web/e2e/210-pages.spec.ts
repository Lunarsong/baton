// Playwright spec 210-pages (R400, BAT-178, the owner's "B plus inline"):
// an agent's interactive page in Baton. An arc's "Pages 2 · Show" line sits
// under its Pictures, a plain ticket's above its Attachments; Show lists
// each page with its still (its preview.png) or its title, and Open shows
// it in the viewer's sandboxed frame, where its own script runs. Open full
// screen fills the screen with the viewer, the page still running, never a
// tab (R402); each open asks for a new link; a withdrawn page leaves the list. A page cited in a step's detail
// or a document shows its card in place and opens the same viewer. On a
// phone the viewer fills the screen with Back and Download alone.
import type { Page } from '@playwright/test'
import { want } from './support/api'
import { arcsWorld, newArc } from './support/arcs'
import { claimMove, move, ticketVersion } from './support/decision'
import { CHECKOUT, pageZip } from './support/pageZip'
import { attach, demoFile, ready } from './support/pictures'
import { key, newTicket } from './support/ticket'
import { expect, test } from './support/fixtures'
import type { WebClient } from './support/api'

const ORDER = {
  'index.html': '<!doctype html><html><head><meta charset="utf-8"><title>Order status, step by step</title></head><body><p id="screen">Placed</p></body></html>\n',
}

async function upPage(web: WebClient, ticket: string, name: string, files: Record<string, string | Buffer>): Promise<string> {
  return want(await web.upload(ticket, { name, bytes: pageZip(files), type: 'application/zip' }, { kind: 'page', idempotency_key: key('page') }), 201, `attachment.upload page ${name}`).attachment.id as string
}

/** The page in the open viewer's frame: its own script ran, with an opaque origin and Baton's theme from the fragment. */
async function framed(page: Page) {
  const viewer = page.getByTestId('page-viewer')
  await expect(viewer).toBeVisible()
  const frame = viewer.locator('iframe[data-testid="page-frame"]')
  await expect(frame).toHaveAttribute('sandbox', 'allow-scripts')
  await expect(frame).toHaveAttribute('referrerpolicy', 'no-referrer')
  await expect.poll(() => !!page.frames().find((f) => f.url().includes('/pages/')), { timeout: 15_000 }).toBe(true)
  const f = page.frames().find((x) => x.url().includes('/pages/'))!
  // Polled by time: Chromium gives a frame of another origin no animation frames while it is offscreen.
  await f.waitForFunction(() => document.getElementById('screen')?.dataset.ran === 'yes', undefined, { timeout: 15_000, polling: 100 })
  expect(await f.evaluate(() => ({ origin: String(self.origin), theme: document.documentElement.className }))).toEqual({ origin: 'null', theme: 'dark' })
  return { viewer, frame: page.frameLocator('[data-testid="page-viewer"] iframe') }
}

/** The open viewer's title, caption and head as drawn, and whether it sits in a text: from a card the same as from the Pages list (review 36b). */
async function drawn(page: Page) {
  const viewer = page.getByTestId('page-viewer')
  await expect(viewer.getByRole('heading')).toBeVisible()
  return viewer.evaluate((d) => {
    const h = d.querySelector('h2')!
    const look = (e: Element | null) => e && (({ fontSize, fontWeight, lineHeight, marginTop, marginBottom }) => ({ fontSize, fontWeight, lineHeight, marginTop, marginBottom }))(getComputedStyle(e))
    return { inText: !!d.closest('[data-md]'), title: look(h), caption: look(h.nextElementSibling), head: Math.round(h.parentElement!.parentElement!.getBoundingClientRect().height) }
  })
}

test('an arc’s Pages under its Pictures: the list, the viewer running the page, Open full screen, a new link each open, a withdrawn page gone', async ({ lead, leadPage: page, isMobile }) => {
  test.setTimeout(150_000)
  await arcsWorld(lead.web)
  const arc = await newArc(lead.web, 'Checkout in two screens')
  const pic = await attach(lead.web, arc, 'a-desktop.png', 'checkout.png')
  await ready(lead.web, arc, pic)
  want(await lead.web.call('PATCH', `/v1/tickets/${arc}`, { expected_version: await ticketVersion(lead.web, arc), fields: { pictures: [{ image: `attachment:${pic}`, caption: 'The checkout today' }] } }), 200, 'ticket.update pictures')
  const still = (await demoFile('a-desktop.png')).bytes as Buffer
  const checkout = await upPage(lead.web, arc, 'checkout-steps.zip', { ...CHECKOUT, 'preview.png': still })
  const order = await upPage(lead.web, arc, 'order-status.zip', ORDER)
  await ready(lead.web, arc, checkout)
  const links: string[] = []
  page.on('request', (r) => {
    if (new URL(r.url()).pathname.endsWith('/page_link')) links.push(r.method())
  })

  await page.goto(`/t/${arc}`)
  const line = page.getByTestId('pages')
  await expect(line).toBeVisible()
  await expect(page.getByTestId('pages-count')).toHaveText('2')
  // Under the Pictures line.
  expect((await line.boundingBox())!.y).toBeGreaterThan((await page.getByTestId('arc-pictures').boundingBox())!.y)
  const toggle = page.getByTestId('pages-toggle')
  await expect(toggle).toHaveAccessibleName('Show the pages')
  await expect(page.getByTestId('pages-list')).toHaveCount(0)
  await toggle.click()
  await expect(toggle).toHaveAttribute('aria-expanded', 'true')
  const one = page.locator(`[data-testid="pages-list"] li[data-page="${checkout}"]`)
  const two = page.locator(`[data-testid="pages-list"] li[data-page="${order}"]`)
  await expect(one).toContainText('Checkout steps')
  await expect(one).toContainText('Interactive page · attached by lead · 4 files')
  await expect(one.locator('img')).toHaveAttribute('src', new RegExp(`/attachments/${checkout}/thumbnail`))
  await expect.poll(() => one.locator('img').evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth > 0)).toBe(true)
  await expect(two.getByTestId('page-placeholder')).toHaveText('Order status, step by step')
  await expect(two).toContainText('1 file')
  // Read once as text and once in Open's name: the placeholder is hidden from a screen reader.
  expect((await two.ariaSnapshot()).match(/Order status, step by step/g)).toHaveLength(2)

  await one.getByRole('button', { name: 'Open Checkout steps' }).click()
  const { viewer, frame } = await framed(page)
  await expect(viewer).toContainText(`Interactive page · ${arc}’s pages`)
  await expect(viewer.getByRole('heading', { name: 'Checkout steps' })).toBeVisible()
  // The line is the kit's warning notice, with its icon, above the frame (R404).
  const notice = viewer.getByTestId('page-notice')
  await expect(notice).toHaveText("Runs apart from your Baton session. Don't type passwords or secrets here: a page's script can send what you type to the internet.")
  await expect(notice).toHaveAttribute('data-tone', 'warning')
  await expect(notice.locator('svg')).toBeVisible()
  await expect(viewer).not.toContainText('no network')
  const [nb, fb] = [(await notice.boundingBox())!, (await viewer.getByTestId('page-frame').boundingBox())!]
  expect(nb.y + nb.height).toBeLessThanOrEqual(fb.y)
  expect(Math.abs(nb.x - fb.x)).toBeLessThan(2)
  expect(Math.abs(nb.width - fb.width)).toBeLessThan(2)
  await expect(viewer.getByTestId('page-download')).toHaveAttribute('href', new RegExp(`/attachments/${checkout}/content`))
  // The page's own button works inside the frame.
  await frame.locator('#next').click()
  await expect(frame.locator('#screen')).toHaveText('Payment')
  expect(links).toEqual(['POST'])

  if (isMobile) {
    // Full screen on a phone: Back and Download alone.
    const box = (await viewer.boundingBox())!
    expect(Math.round(box.width)).toBe(390)
    await expect(viewer.getByTestId('page-full-screen')).toHaveCount(0)
    await expect(viewer.getByTestId('page-download')).toHaveAccessibleName('Download Checkout steps')
    await viewer.getByRole('button', { name: `Back to ${arc}` }).click()
  } else {
    // Open full screen: the viewer itself fills the screen, the page running on in it; never a tab (R402).
    const full = viewer.getByTestId('page-full-screen')
    await expect(viewer.locator('a[target="_blank"], a[href*="/pages/"]')).toHaveCount(0)
    let tabs = 0
    page.context().on('page', () => tabs++)
    await full.click()
    const inFull = () => page.evaluate(() => (document.fullscreenElement as HTMLElement | null)?.dataset.testid ?? '')
    await expect.poll(inFull).toBe('page-box')
    await expect(full).toHaveText('Leave full screen')
    expect(await page.evaluate(() => [window.innerWidth, window.innerHeight].join('x'))).toBe(
      await page.evaluate(() => {
        const r = document.fullscreenElement!.getBoundingClientRect()
        return [Math.round(r.width), Math.round(r.height)].join('x')
      }),
    )
    // The same page, not reloaded: still on its second screen.
    await expect(frame.locator('#screen')).toHaveText('Payment')
    await full.click()
    await expect.poll(inFull).toBe('')
    await expect(viewer).toBeVisible()
    // Close in full screen leaves it and the viewer together.
    await full.click()
    await expect.poll(inFull).toBe('page-box')
    await viewer.getByTestId('viewer-close').click()
    await expect.poll(inFull).toBe('')
    expect(tabs).toBe(0)
  }
  await expect(page.getByTestId('page-viewer')).toHaveCount(0)
  // Reopened, it asks for a new link.
  await one.getByRole('button', { name: 'Open Checkout steps' }).click()
  await framed(page)
  expect(links).toEqual(['POST', 'POST'])
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('page-viewer')).toHaveCount(0)

  // Withdrawn, a page leaves the list, from the ticket's feed.
  want(await lead.web.call('POST', `/v1/tickets/${arc}/attachments/${order}/withdraw`, {}), 200, 'attachment.withdraw')
  await expect(page.getByTestId('pages-count')).toHaveText('1')
  await expect(two).toHaveCount(0)
})

test('a plain ticket’s Pages above its Attachments; a page cited in a step’s detail and in a document shows its card and opens', async ({ lead, leadPage: page }) => {
  test.setTimeout(150_000)
  // A plain ticket: the line above the Attachments.
  const tk = await newTicket(lead.web, 'Receipt layout')
  await upPage(lead.web, tk, 'order-status.zip', ORDER)
  await page.goto(`/t/${tk}`)
  const line = page.getByTestId('pages')
  await expect(line).toBeVisible()
  await expect(page.getByTestId('pages-count')).toHaveText('1')
  expect((await line.boundingBox())!.y).toBeLessThan((await page.getByTestId('gallery').boundingBox())!.y)
  // Its viewer as drawn: a card's viewer below draws the same.
  await page.getByTestId('pages-toggle').click()
  await page.getByRole('button', { name: 'Open Order status, step by step' }).click()
  const listed = await drawn(page)
  expect(listed.inText).toBe(false)
  await page.getByTestId('page-viewer').getByRole('button', { name: /^(Close, back|Back) to / }).click()
  await expect(page.getByTestId('page-viewer')).toHaveCount(0)

  // A step's detail citing a page: its card in place.
  const w = await arcsWorld(lead.web)
  const arc = await newArc(lead.web, 'Checkout asks for shipping, then payment')
  const still = (await demoFile('a-desktop.png')).bytes as Buffer
  const checkout = await upPage(lead.web, arc, 'checkout-steps.zip', { ...CHECKOUT, 'preview.png': still })
  await ready(lead.web, arc, checkout)
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(w.planner.session, arc, 'shaping'), 200, 'claim and shape')
  const detail = `The planner's prototype of the two screens:\n\n![Checkout steps](attachment:${checkout})\n\nShipping first.\n`
  want(await w.planner.session.call('POST', `/v1/tickets/${arc}/items`, { text: 'Checkout asks for shipping, then payment', done_when: 'A shopper pays in two screens', detail, idempotency_key: key('item') }), 201, 'item.add')
  await page.goto(`/t/${arc}`)
  await page.getByTestId('step-details').first().click()
  const card = page.getByTestId('step-detail').getByTestId('page-card')
  await expect(card).toBeVisible()
  await expect(card).toContainText('Checkout steps')
  await expect(card).toContainText('4 files')
  await expect(card.getByTestId('page-still')).toHaveAttribute('src', new RegExp(`/attachments/${checkout}/thumbnail`))
  await expect(card.locator('iframe')).toHaveCount(0)
  await card.getByRole('button', { name: 'Open Checkout steps' }).click()
  const { viewer, frame } = await framed(page)
  await expect(viewer).toContainText('Interactive page · Step 1’s details')
  // Outside the text: its title, caption and head as the Pages list's viewer draws them.
  expect(await drawn(page)).toEqual(listed)
  await frame.locator('#next').click()
  await expect(frame.locator('#screen')).toHaveText('Payment')
  // The page holds the keyboard once clicked (Escape goes to it): closed by its button, Close or Back on a phone.
  await viewer.getByRole('button', { name: /^(Close, back|Back) to / }).click()
  await expect(page.getByTestId('page-viewer')).toHaveCount(0)

  // A document citing a page: its card in the section, the placeholder with its title.
  const doc = (want(await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Order status', text: '# Order status\n\n## The flow\n\nWhere the order is.\n' }), 201, 'doc.create') as { doc: string }).doc
  const flow = await upPage(lead.web, doc, 'order-status.zip', ORDER)
  want(await lead.web.call('PUT', `/v1/workspaces/PA/docs/${doc}`, { text: `# Order status\n\n## The flow\n\nWhere the order is:\n\n![Order status](attachment:${flow})\n`, expected_version: 1 }), 200, 'doc.save')
  await page.goto(`/w/PA/docs/${doc}`)
  const docCard = page.getByTestId('page-card')
  await expect(docCard).toBeVisible()
  await expect(docCard.getByTestId('page-placeholder')).toHaveText('Order status, step by step')
  await docCard.getByRole('button', { name: 'Open Order status, step by step' }).click()
  const opened = page.getByTestId('page-viewer')
  await expect(opened).toBeVisible()
  await expect(opened).toContainText(/Interactive page · Section \d/)
  expect(await drawn(page)).toEqual(listed)
  await expect.poll(() => !!page.frames().find((f) => f.url().includes('/pages/')), { timeout: 15_000 }).toBe(true)
})
