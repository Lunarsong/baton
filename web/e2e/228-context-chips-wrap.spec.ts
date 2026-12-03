// Playwright test 228 (R467): a decision's context names three pictures in
// its text, each a chip with a long caption. At 1280 the chips wrap onto
// lines of their own and at 390 each one is cut to the line's width; either
// way no chip covers another chip or the text on the line above it, and the
// whole caption is the chip's hover text and its spoken name. The test
// leaves the context's picture and the boxes it measured in its output
// folder.
import { writeFileSync } from 'node:fs'
import { agentOn } from './support/api'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { goalTicket } from './support/needs'
import { attach, ready } from './support/pictures'

const CAPTIONS = [
  'The desktop receipt: the totals line sits under the items',
  'The phone receipt: the gift card keeps a row of its own',
  'The printed receipt: the discount comes before the gift card',
]

interface Box {
  x: number
  y: number
  w: number
  h: number
}

const meets = (a: Box, b: Box) => a.x < b.x + b.w - 0.5 && b.x < a.x + a.w - 0.5 && a.y < b.y + b.h - 0.5 && b.y < a.y + a.h - 0.5

test('a context’s pictures wrap without covering each other or the line above, the whole caption on hover', async ({ leadPage: page, lead }, testInfo) => {
  test.setTimeout(90_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'attach'])
  const ticket = await goalTicket(lead.web, 'Pictures: the receipt after each change')
  const ids: string[] = []
  for (const f of ['a-desktop.png', 'a-phone.png', 'b-desktop.png']) ids.push(await attach(impl.session, ticket, f))
  for (const id of ids) await ready(lead.web, ticket, id)
  const pictures = CAPTIONS.map((c, i) => `![${c}](attachment:${ids[i]})`).join(' ')
  const d = await raise(impl.session, {
    question: 'Which receipt layout ships first?',
    addressee: 'lead',
    blocks: [ticket],
    context: `Each receipt after its change, opened on the same order with two items, a discount code and a gift card, in the order the changes were made: ${pictures}\n\nUndo: put the totals line back above the items.`,
  })

  await page.goto(`/d/${d.key}`)
  const ctx = page.getByTestId('decision-card').getByTestId('card-context-above')
  // A context in parts (R466) mounts a part's pictures when it opens: open the part that holds the chips.
  const holder = ctx.getByTestId('context-part').filter({ hasText: '3 pictures' })
  if ((await holder.count()) > 0) await holder.getByTestId('context-part-toggle').click()
  const chips = ctx.locator('[data-picture]:not([data-testid="context-thumb"])')
  await expect(chips).toHaveCount(3)
  await expect.poll(() => chips.evaluateAll((cs) => cs.every((c) => (c.querySelector('img') as HTMLImageElement | null)?.complete))).toBe(true)

  // Each chip's box, and each line of the text outside the chips.
  const boxes = await ctx.evaluate((root) => {
    const box = (b: DOMRect) => ({ x: b.x, y: b.y, w: b.width, h: b.height })
    const chipBoxes = Array.from(root.querySelectorAll('[data-picture]:not([data-testid="context-thumb"])'), (c) => box(c.getBoundingClientRect()))
    const text: { x: number; y: number; w: number; h: number }[] = []
    const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
    for (let n = walk.nextNode(); n; n = walk.nextNode()) {
      if (!n.textContent?.trim() || n.parentElement?.closest('[data-picture]')) continue
      const range = document.createRange()
      range.selectNodeContents(n)
      for (const b of Array.from(range.getClientRects())) if (b.width > 0) text.push(box(b))
    }
    return { dpr: window.devicePixelRatio, root: box(root.getBoundingClientRect()), chips: chipBoxes, text }
  })
  writeFileSync(testInfo.outputPath('boxes.json'), JSON.stringify(boxes))
  await ctx.screenshot({ path: testInfo.outputPath('context.png') })

  // The chips take more than one line, and a line of text runs above the first.
  expect(new Set(boxes.chips.map((c) => Math.round(c.y))).size, 'the chips’ lines').toBeGreaterThan(1)
  expect(boxes.text.some((t) => t.y + t.h <= boxes.chips[0].y + 6 && t.x < boxes.chips[0].x + boxes.chips[0].w && boxes.chips[0].x < t.x + t.w), 'text above the first chip').toBe(true)
  const hits: string[] = []
  boxes.chips.forEach((a, i) => {
    boxes.chips.forEach((b, j) => {
      if (j > i && meets(a, b)) hits.push(`chip ${i + 1} covers chip ${j + 1}`)
    })
    boxes.text.forEach((t) => {
      if (meets(a, t)) hits.push(`chip ${i + 1} covers text at y ${Math.round(t.y)}`)
    })
    expect(a.x + a.w, `chip ${i + 1} inside the context`).toBeLessThanOrEqual(boxes.root.x + boxes.root.w + 0.5)
  })
  expect(hits, JSON.stringify(boxes)).toEqual([])

  // The whole caption is the chip's hover text and its spoken name.
  for (const [i, c] of CAPTIONS.entries()) {
    await expect(chips.nth(i)).toHaveAttribute('title', c)
    await expect(chips.nth(i)).toHaveAttribute('aria-label', `Open the picture: ${c}`)
  }
})
