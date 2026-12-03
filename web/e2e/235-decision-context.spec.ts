// Playwright test 235 (readability plan, section 4's decision page; R466,
// R467; d16b A; BAT-213): an agent's long context reads as "Why this is
// asked" with its parts, pictures and reading time, then its summary, its
// labelled parts, each opening in place, and a row of thumbnails that opens
// the viewer; a summary its clamp cuts ends on a whole line; a context that
// opens with a lead has no summary; one written to the guide shows whole.
// The head says what you choose and who recommends which; the recommended
// option carries its reason; Links sit below the options, once, without
// the link the context already names. A ticket's description folds at its
// sixth whole line when a line holds a picture chip. Graphite dark, then
// light; axe on each state.
import AxeBuilder from '@axe-core/playwright'
import type { Locator, Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { goalTicket } from './support/needs'
import { attach, ready } from './support/pictures'
import { LONG_CONTEXT, readabilityWorld } from './support/readability'
import { editSummary, setLook } from './support/ticket'

test.use({ demo: false })

const LABELS = ['What changes for you', 'Why now', 'What each choice means', 'What I checked', 'Not decided here']

const axe = async (page: Page) => expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])

/** The lines of text and pictures a clamped box cuts through, read off its content box's bottom edge. */
async function cutLines(box: Locator) {
  return box.evaluate((root) => {
    const r = root.getBoundingClientRect()
    const bottom = r.bottom - parseFloat(getComputedStyle(root).paddingBottom)
    const through: string[] = []
    const seen: number[] = []
    const check = (b: DOMRect, what: string) => {
      if (b.width <= 0 || b.height <= 0) return
      if (b.top < bottom - 0.5 && b.bottom > bottom + 0.5) through.push(`${what} ${Math.round(b.top)}–${Math.round(b.bottom)}`)
      if (b.bottom <= bottom + 0.5) seen.push(b.bottom)
    }
    const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
    for (let n = walk.nextNode(); n; n = walk.nextNode()) {
      if (!n.textContent?.trim() || n.parentElement?.closest('[data-picture]')) continue
      const range = document.createRange()
      range.selectNodeContents(n)
      for (const b of Array.from(range.getClientRects())) check(b, JSON.stringify(n.textContent.slice(0, 24)))
    }
    for (const c of Array.from(root.querySelectorAll('[data-picture]'))) check(c.getBoundingClientRect(), 'a picture chip')
    return { bottom, through, lastSeen: Math.max(...seen) }
  })
}

/** PA-D4's context with its first paragraph left out: it opens with a lead. */
const leadFirst = (pics: Record<string, string>) =>
  LONG_CONTEXT.slice(LONG_CONTEXT.indexOf('**What changes for you.**')).replace(/\{([a-z-]+\.png)\}/g, (_, f: string) => pics[f]!)

test('PA-D4’s long context: its meta line, summary and five parts, a part opening in place, a row of thumbnails that opens the viewer; dark, then light @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(180_000)
  const w = await readabilityWorld(lead.web)
  await setLook(lead, { theme: 'dark', palette: 'graphite' }, { page, path: `/d/${w.D4}` })
  const card = page.getByTestId('decision-card')
  const ctx = card.getByTestId('card-context')
  await expect(ctx).toHaveAttribute('data-mode', 'parts')
  await expect(card.getByTestId('context-meta')).toHaveText('5 parts · 4 pictures · about 2 minutes to read')
  // The meta line starts on the heading's line, after its words, on both widths (d16b).
  const metaAt = await card.getByTestId('context-meta').evaluate((m) => {
    const r = document.createRange()
    r.setStart(m.parentElement!, 0)
    r.setEndBefore(m)
    const words = Array.from(r.getClientRects()).filter((x) => x.width > 0).at(-1)!
    const first = m.getClientRects()[0]
    return { sameLine: first.top < words.bottom, after: first.left >= words.right }
  })
  expect(metaAt).toEqual({ sameLine: true, after: true })
  const summary = ctx.getByTestId('context-summary')
  await expect(summary).toContainText('The gift card field needs a home before PA-4 can finish.')
  await expect(summary).not.toHaveAttribute('data-cut', 'true')
  await expect(ctx.getByTestId('context-summary-toggle')).toHaveCount(0)
  const parts = ctx.getByTestId('context-part')
  await expect(parts).toHaveCount(5)
  for (const [i, label] of LABELS.entries()) await expect(parts.nth(i).getByTestId('context-part-toggle')).toContainText(label)
  // Folded, each part shows its first line and how many pictures it holds.
  await expect(parts.nth(0).getByTestId('context-part-toggle')).toContainText('1 picture')
  await expect(parts.nth(2).getByTestId('context-part-toggle')).toContainText('3 pictures')
  await expect(ctx.getByText('one box takes either kind of code and says which it was')).toHaveCount(0)

  // The row: four thumbnails, each caption on one line, each opening the decision's viewer.
  const row = ctx.getByTestId('context-pictures')
  const thumbs = row.getByTestId('context-thumb')
  await expect(thumbs).toHaveCount(4)
  const caps = await thumbs.evaluateAll((ts) => ts.map((t) => t.lastElementChild!.getBoundingClientRect().height))
  for (const h of caps) expect(h, 'a caption on one line').toBeLessThan(20)
  await axe(page)
  await thumbs.nth(1).click()
  const viewer = page.getByTestId('decision-viewer')
  await expect(viewer).toBeVisible()
  await expect(viewer.getByTestId('viewer-image')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(viewer).toBeHidden()

  // A part opens in place: its head stays where it was and its words follow it.
  const third = parts.nth(2)
  const toggle = third.getByTestId('context-part-toggle')
  await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  // Its place in the context, as the click may scroll the page.
  const place = async () => {
    const [a, b] = await Promise.all([third.boundingBox(), ctx.boundingBox()])
    return a!.y - b!.y
  }
  const before = await place()
  await toggle.click()
  await expect(toggle).toHaveAttribute('aria-expanded', 'true')
  await expect(third).toHaveAttribute('data-open', 'true')
  await expect(third.getByText('one box takes either kind of code and says which it was')).toBeVisible()
  expect(Math.abs((await place()) - before)).toBeLessThan(1)
  await expect(parts.nth(1)).not.toHaveAttribute('data-open', 'true')
  await axe(page)
  // Every part open: the row has nothing left to show.
  for (const i of [0, 1, 3, 4]) await parts.nth(i).getByTestId('context-part-toggle').click()
  await expect(ctx.locator('[data-testid="context-part"][data-open="true"]')).toHaveCount(5)
  await expect(row).toHaveCount(0)

  await setLook(lead, { theme: 'light', palette: 'graphite' }, { page })
  await expect(ctx).toHaveAttribute('data-mode', 'parts')
  await axe(page)
  await parts.nth(2).getByTestId('context-part-toggle').click()
  await expect(parts.nth(2)).toHaveAttribute('data-open', 'true')
  await axe(page)
})

test('PA-D5’s short context shows whole under the choice line, the recommended option with its reason; a context that opens with a lead shows its meta line, then its parts', async ({ leadPage: page, lead }) => {
  test.setTimeout(180_000)
  const w = await readabilityWorld(lead.web)
  await setLook(lead, { theme: 'dark', palette: 'graphite' }, { page, path: `/d/${w.D5}` })
  const card = page.getByTestId('decision-card')
  await expect(page.getByTestId('choice-line')).toContainText('You choose: A In the payment step, under the card or B In the order summary, beside the discount code')
  await expect(page.getByTestId('choice-rec')).toHaveText('· impl-2 recommends A')
  const ctx = card.getByTestId('card-context')
  // Under 600 characters nothing folds: its leads head their words, open.
  await expect(ctx).toHaveAttribute('data-mode', 'whole-parts')
  await expect(ctx).toContainText('PA-4 adds a gift card field at checkout.')
  await expect(ctx.getByText('More on PA-4.')).toBeVisible()
  await expect(card.getByTestId('context-meta')).toHaveCount(0)
  await expect(card.getByTestId('context-part-toggle')).toHaveCount(0)
  await expect(card.getByTestId('option-rec-reason')).toHaveCount(1)
  await expect(card.locator('[data-testid="option-card"][data-option="A"]').getByTestId('option-rec-reason')).toHaveText('Why impl-2 recommends it: The help pages keep their links, and the total changes where the shopper pays.')
  await axe(page)

  const impl = await agentOn(lead.web, 'PA', 'impl-3', 'box-c', 'implementer', ['read', 'write'])
  const d = await raise(impl.session, { question: 'Where should the gift card field go, its context opening with a lead?', addressee: 'lead', blocks: [w.t4], context: leadFirst(w.pics) })
  await page.goto(`/d/${d.key}`)
  const lc = card.getByTestId('card-context')
  await expect(lc).toHaveAttribute('data-mode', 'parts')
  await expect(lc.getByTestId('context-summary')).toHaveCount(0)
  await expect(card.getByTestId('context-meta')).toHaveText(/^5 parts · 4 pictures · about \d minutes? to read$/)
  await expect(lc.getByTestId('context-part').first().getByTestId('context-part-toggle')).toContainText('What changes for you')
  const [meta, first] = await Promise.all([card.getByTestId('context-meta').boundingBox(), lc.getByTestId('context-part').first().boundingBox()])
  expect(first!.y).toBeGreaterThan(meta!.y)
  await axe(page)
})

test('a summary its clamp cuts ends on a whole line and Show all shows it whole; Links sit below the options, once, without the link the context names @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create')
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer', ['read', 'write'])
  const t = await goalTicket(lead.web, 'Pay with a gift card at checkout')
  const help = 'https://help.example.org/gift-cards'
  const summary = Array.from({ length: 8 }, () => 'Shoppers with a card from the holiday sale write in to ask where to type its code, and support answers each by hand.').join(' ')
  const context = `${summary}\n\n**What changes for you.** The payment step grows by one field; the help page at ${help} keeps its links.\n\n**Not decided here.** The look of the field follows the design guide either way.`
  const d = await raise(impl.session, {
    question: 'Where should the gift card field go at checkout?', addressee: 'lead', blocks: [t], context,
    looks: [
      { kind: 'design', label: 'Checkout with the field', url: 'https://previews.example.org/checkout' },
      { kind: 'page', label: 'Gift card help', url: help },
    ],
  })
  await setLook(lead, { theme: 'dark', palette: 'graphite' }, { page, path: `/d/${d.key}` })
  const card = page.getByTestId('decision-card')
  const sum = card.getByTestId('context-summary')
  await expect(sum).toHaveAttribute('data-cut', 'true')
  const cut = await cutLines(sum)
  expect(cut.through, 'lines the clamp cuts through').toEqual([])
  expect(cut.bottom - cut.lastSeen, 'the clamp ends at its last line').toBeLessThan(8)
  await axe(page)
  const more = card.getByTestId('context-summary-toggle')
  await expect(more).toHaveText(/^Show all/)
  await more.click()
  await expect(sum).not.toHaveAttribute('data-cut', 'true')
  await expect(more).toHaveText(/^Show less/)

  // Links: below the last option, once, the one the context names left out.
  await expect(page.getByTestId('look-first')).toHaveCount(1)
  const links = card.getByTestId('look-first')
  await expect(links.getByRole('heading')).toContainText('Links')
  await expect(links.getByTestId('look')).toHaveCount(1)
  await expect(links.getByTestId('look-link')).toContainText('Checkout with the field')
  const [lb, last] = await Promise.all([links.boundingBox(), card.getByTestId('option').last().boundingBox()])
  expect(lb!.y).toBeGreaterThanOrEqual(last!.y + last!.height - 1)
  await axe(page)
})

test('a ticket’s description folds at its sixth whole line when a line in it holds a picture chip (BAT-213) @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create')
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer', ['read', 'write', 'attach'])
  const t = await goalTicket(lead.web, 'Pay with a gift card at checkout')
  const pic = await attach(impl.session, t, 'a-desktop.png')
  await ready(lead.web, t, pic)
  const lines = [
    'The field sits under the card.',
    'Its error line sits under it.',
    `The step as built: ![The payment step](attachment:${pic})`,
    'The total updates at once.',
    'The help pages keep their links.',
    'Support checked it on a phone.',
    'Two cards on one order wait.',
    'The look follows the guide.',
    'Refunds go back to the card.',
  ]
  await editSummary(lead.web, t, { notes: lines.join('\n\n') })
  await setLook(lead, { theme: 'dark', palette: 'graphite' }, { page, path: `/t/${t}` })
  const notes = page.getByTestId('summary-notes').locator('[data-field="notes"]')
  await expect(notes).toHaveAttribute('data-cut', 'true')
  await expect(notes.locator('[data-picture]')).toHaveCount(1)
  await expect.poll(() => notes.locator('[data-picture] img').evaluate((i) => (i as HTMLImageElement).complete)).toBe(true)
  const cut = await cutLines(notes)
  expect(cut.through, 'lines the fold cuts through').toEqual([])
  expect(cut.bottom - cut.lastSeen, 'the fold ends at its last line').toBeLessThan(8)
  await axe(page)
})
