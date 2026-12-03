// Playwright test p24 (the polish batch, the owner's report F1 on BAT-1):
// an option's key sits on one line inside its mark, whatever its length.
// The API allows keys of 1 to 8 letters or digits, and each stays on one
// line inside the blend's 26-pixel mark (decision.html's .mark), never
// breaking over two or three lines. A one-character key keeps its circle,
// even a wide letter; a longer key draws a pill as wide as it is; the marks
// of one card share a column, so every label starts at one x; and choosing
// an option turns its key into the check without narrowing the mark. On a
// desktop, a phone and WebKit, in both themes, and on the ticket's
// in-place card.
import type { Locator, Page } from '@playwright/test'
import { agentOn } from './support/api'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { newTicket, openTicket, scrollsSideways, setLook } from './support/ticket'

/** Keys of one, five, six and eight characters, the widest eight last. */
const OPTIONS = [
  { key: 'W', label: 'Discount first', explanation: 'Apply the code, then the gift card.', trade_off: 'Matches the terms page' },
  { key: 'split', label: 'Split the payment', explanation: 'Pay part by card, part by gift card.', trade_off: 'Two charges on the statement' },
  { key: 'round2', label: 'Round to two places', explanation: 'Round each line to the cent.', trade_off: 'Totals can drift a cent' },
  { key: 'giftcard', label: 'Gift card first', explanation: 'Apply the gift card, then the code.', trade_off: 'Contradicts the terms' },
  { key: 'WWWWWWWW', label: 'The widest key', explanation: 'Eight of the widest letter.', trade_off: 'None' },
]

interface Mark {
  key: string
  mark: { x: number; y: number; w: number; h: number; sw: number; cw: number; sh: number; ch: number }
  text: { x: number; y: number; w: number; h: number; lines: number; hidden: boolean }
  option: { x: number; y: number; w: number; h: number }
  labelX: number
  check: boolean
}

/** Each option's mark, its key's text, its box and its label's start. */
function measure(card: Locator): Promise<Mark[]> {
  return card.getByTestId('option').evaluateAll((els) =>
    els.map((el) => {
      const box = (e: Element) => {
        const r = e.getBoundingClientRect()
        return { x: r.x, y: r.y, w: r.width, h: r.height }
      }
      const mark = el.querySelector('[data-testid="option-mark"]') as HTMLElement
      const key = mark.querySelector(':scope > span') as HTMLElement
      // The key's line boxes: one when it sits on one line.
      const range = document.createRange()
      range.selectNodeContents(key.firstChild!)
      const tops = new Set(Array.from(range.getClientRects()).map((r) => Math.round(r.top)))
      return {
        key: el.getAttribute('data-option')!,
        mark: { ...box(mark), sw: mark.scrollWidth, cw: mark.clientWidth, sh: mark.scrollHeight, ch: mark.clientHeight },
        text: { ...box(key), lines: tops.size, hidden: getComputedStyle(key).visibility === 'hidden' },
        option: box(el),
        labelX: el.querySelector('[data-testid="option-label"]')!.getBoundingClientRect().x,
        check: Array.from(mark.querySelectorAll('svg')).some((s) => getComputedStyle(s).visibility !== 'hidden'),
      }
    }),
  )
}

/** Every key on one line inside its mark, the mark inside its option. */
function expectWhole(ms: Mark[], where: string) {
  expect(ms.map((m) => m.key), where).toEqual(OPTIONS.map((o) => o.key))
  for (const { key, mark, text, option } of ms) {
    const at = `${where}, key ${key}`
    expect(mark.sw, `${at}: nothing spills sideways`).toBeLessThanOrEqual(mark.cw)
    expect(mark.sh, `${at}: nothing spills below`).toBeLessThanOrEqual(mark.ch)
    expect(mark.h, `${at}: the mark keeps the blend's 26 pixels`).toBeCloseTo(26, 0)
    expect(text.lines, `${at}: one line`).toBe(1)
    expect(text.x, `${at}: the key starts inside its mark`).toBeGreaterThanOrEqual(mark.x)
    expect(text.x + text.w, `${at}: the key ends inside its mark`).toBeLessThanOrEqual(mark.x + mark.w + 0.5)
    expect(text.y, `${at}: the key's top inside its mark`).toBeGreaterThanOrEqual(mark.y)
    expect(text.y + text.h, `${at}: the key's foot inside its mark`).toBeLessThanOrEqual(mark.y + mark.h + 0.5)
    expect(mark.x + mark.w, `${at}: the mark inside its option`).toBeLessThanOrEqual(option.x + option.w)
    if (key.length === 1) expect(Math.abs(mark.w - mark.h), `${at}: one character keeps its circle`).toBeLessThanOrEqual(0.5)
    else expect(mark.w, `${at}: a longer key draws a pill`).toBeGreaterThan(mark.h)
  }
  // The marks share a column: every label starts at one x.
  const xs = ms.map((m) => m.labelX)
  expect(Math.max(...xs) - Math.min(...xs), `${where}: the labels start at one x`).toBeLessThanOrEqual(0.5)
}

/** Chooses the eight-character option and checks the mark kept its width. */
async function chooseLong(page: Page, card: Locator, before: Mark[], where: string) {
  await card.locator('[data-testid="option"][data-option="giftcard"]').click()
  await expect(card.locator('[data-testid="option"][data-option="giftcard"]')).toHaveAttribute('data-chosen', '')
  const after = await measure(card)
  expectWhole(after, `${where}, chosen`)
  const was = before.find((m) => m.key === 'giftcard')!
  const now = after.find((m) => m.key === 'giftcard')!
  expect(now.check, `${where}: the chosen mark draws the check`).toBe(true)
  expect(now.text.hidden, `${where}: the key waits under the check`).toBe(true)
  expect(now.mark.w, `${where}: choosing keeps the mark's width`).toBeCloseTo(was.mark.w, 1)
  expect(after.map((m) => m.labelX), `${where}: choosing moves no label`).toEqual(before.map((m) => m.labelX))
  expect(await scrollsSideways(page), `${where}: no sideways scroll`).toBe(false)
}

for (const theme of ['dark', 'light'] as const) {
  test(`an option's key of one to eight characters stays on one line in its mark, ${theme} theme @webkit`, async ({ leadPage: page, lead }) => {
    const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    const d = await raise(impl.session, { question: 'Which rule keeps the totals right?', options: OPTIONS, recommendation: { option: 'split' } })
    await setLook(lead, theme, { page, path: `/d/${d.key}` })
    const card = page.getByTestId('decision-card')
    await expect(card.getByTestId('option')).toHaveCount(OPTIONS.length)
    const before = await measure(card)
    expectWhole(before, `the decision's page, ${theme}`)
    expect(await scrollsSideways(page), 'no sideways scroll').toBe(false)
    await chooseLong(page, card, before, `the decision's page, ${theme}`)
  })
}

test('the ticket’s in-place card draws long keys the same way @webkit', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'Checkout totals with a discount code and a gift card', { goal: 'Totals follow the decided rule.' })
  const d = await raise(impl.session, { question: 'Which rule keeps the totals right?', options: OPTIONS, recommendation: { option: 'split' }, blocks: [t] })
  await openTicket(page, t)
  await page.getByTestId('block-decision').filter({ hasText: d.key }).getByTestId('block-answer').click()
  const card = page.getByTestId('in-place-card').getByTestId('decision-card')
  await expect(card.getByTestId('option')).toHaveCount(OPTIONS.length)
  const before = await measure(card)
  expectWhole(before, 'the in-place card')
  await chooseLong(page, card, before, 'the in-place card')
})
