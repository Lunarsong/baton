// Playwright spec 232-project-brief-first (R468 with bat7 C; readability
// plan, W2): a project's page opens with its brief, folded to its goal (Idea),
// its no-gos one per line and Done when, before the call in every phase;
// Show the whole brief opens the rest in place, and Edit brief opens its
// editor there. In Plan review the summary follows the brief without its Goal
// row. The call names the most urgent decision that asks the viewer (BAT-212).
// Notes the current view cut for length are read whole, and until they are
// the brief says "cut here · Read it whole" (BAT-210).
//
// W2_SHOTS names a folder for the batch's pictures; W2_PHASE (before or
// after, after by default) ends each picture's name.
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Locator, Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { raise } from './support/decision'
import { readabilityWorld } from './support/readability'
import { key, setLook, type Theme } from './support/ticket'
import { expect, test, type Lead } from './support/fixtures'

// The world makes its own workspace PA, so no demo.
test.use({ demo: false })

const shots = process.env.W2_SHOTS
const phase = process.env.W2_PHASE ?? 'after'

/** The page, or one part of it, as `w2-<name>-<width>-<theme>-<phase>.png`. */
async function shot(page: Page, name: string, theme: Theme, part?: Locator, full = false) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  const path = join(shots, `w2-${name}-${page.viewportSize()!.width}-${theme}-${phase}.png`)
  if (part) await part.screenshot({ path, animations: 'disabled' })
  else await page.screenshot({ path, fullPage: full, animations: 'disabled' })
}

/** A brief whose notes run to 455 characters, past the current view's 400 (bat7's found). */
const LONG_NOTES = [
  '## Needs\nA card for 10.00 to 200.00, sent by email with its code.\nCheckout takes a card’s code and lowers the total before payment.\nRefunds go back to the card they were paid with. Each card shows its date.',
  '## Done when\nA shopper pays part of an order with a card, returns it and sees the amount back on the card.',
  '## Nice-to-haves\nCards for a set amount sold at the till, and a balance page a shopper reaches from the email.',
  '## Rough size\nA week or two',
].join('\n\n')

async function longBrief(lead: Lead) {
  expect(LONG_NOTES.length).toBe(455)
  return want(
    await lead.web.call('POST', '/v1/workspaces/PA/tickets', {
      type: 'arc',
      title: 'Gift card balance',
      priority: 'normal',
      summary: { goal: 'A shopper sees what is left on a gift card and spends it in more than one order.', notes: LONG_NOTES },
      fields: { no_gos: ['No cards that never expire', 'No cash for a card’s balance', 'No change to how members check out'] },
      idempotency_key: key('arc'),
    }),
    201,
    'arc with a long brief',
  ).ticket.key as string
}

const top = (l: Locator) => l.boundingBox().then((b) => b!.y)
const heads = (brief: Locator) => brief.locator('dl > div > dt').allTextContents()

test('in Building the brief comes first, folded, before the call; the call names the most urgent decision (BAT-212) @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(240_000)
  const w = await readabilityWorld(lead.web)
  await setLook(lead, { palette: 'graphite', theme: 'dark' }, { page, path: `/t/${w.arc}` })
  const brief = page.getByTestId('arc-brief')
  const call = page.getByTestId('arc-decision')
  await expect(call).toBeVisible()
  // The order: the brief, then the call, then the plan; no summary in Building.
  await expect(page.getByTestId('arc-top').getByTestId('arc-brief')).toBeVisible()
  await expect.poll(async () => (await top(brief)) - (await top(call))).toBeLessThan(0)
  await expect.poll(async () => (await top(call)) - (await top(page.getByTestId('arc-plan')))).toBeLessThan(0)
  await expect(page.getByTestId('arc-summary')).toHaveCount(0)
  // PA-D1 is high, PA-D2 normal: the call is PA-D1's, whatever the rollup's order.
  await expect(call).toContainText(w.D)
  await expect(call).not.toContainText(w.D2)

  // Folded: the goal, the no-gos one per line, Done when; the rest a click away.
  expect(await heads(brief)).toEqual(['Idea', 'No-gos', 'Done when'])
  await expect(brief.locator('li')).toHaveText(['No cards that never expire', 'No cash for a card’s balance'])
  await expect(page.getByTestId('arc-brief-fold')).toContainText('Needs and rough size')
  await expect(page.getByTestId('arc-brief-cut')).toHaveCount(0)
  expect((await new AxeBuilder({ page }).include('[data-testid="arc-top"]').analyze()).violations).toEqual([])
  await shot(page, 'build', 'dark')
  await shot(page, 'build-brief', 'dark', brief)
  const more = page.getByTestId('arc-brief-more')
  await expect(more).toHaveAttribute('aria-expanded', 'false')
  await more.click()
  await expect(more).toHaveAttribute('aria-expanded', 'true')
  expect(await heads(brief)).toEqual(['Idea', 'No-gos', 'Done when', 'Needs', 'Rough size'])
  expect((await new AxeBuilder({ page }).include('[data-testid="arc-top"]').analyze()).violations).toEqual([])
  await shot(page, 'build-open', 'dark', brief)

  // Edit brief opens its editor where the brief sits, at the top.
  await page.getByTestId('edit-brief').click()
  await expect(page.getByTestId('arc-top').getByTestId('top-left')).toBeVisible()
  await expect(brief).toHaveCount(0)
  await expect.poll(async () => (await top(page.getByTestId('top-left'))) - (await top(call))).toBeLessThan(0)

  await setLook(lead, { palette: 'graphite', theme: 'light' }, { page, path: `/t/${w.arc}` })
  await expect(call).toBeVisible()
  expect((await new AxeBuilder({ page }).include('[data-testid="arc-top"]').analyze()).violations).toEqual([])
  await shot(page, 'build', 'light')
})

test('a ticket two decisions hold: the call names the more urgent one, though it was asked later (BAT-212)', async ({ leadPage: page, lead }) => {
  test.setTimeout(240_000)
  const w = await readabilityWorld(lead.web)
  // PA-5 waits on PA-D2, a normal one; an urgent one now holds it too, past PA-D1, the high one that holds PA-6.
  const impl = await agentOn(lead.web, 'PA', 'impl-3', 'box-c', 'implementer')
  const urgent = await raise(impl.session, { question: 'Which emails carry the code?', kind: 'scope', addressee: 'lead', blocks: [w.t5], urgency: 'urgent' })
  await page.goto(`/t/${w.arc}`)
  const call = page.getByTestId('arc-decision')
  await expect(call).toContainText(urgent.key)
  await expect(call).not.toContainText(w.D2)
})

test('in Plan review the summary follows the brief without its Goal row, and the call comes after both @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(240_000)
  const w = await readabilityWorld(lead.web)
  for (const theme of ['dark', 'light'] as const) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: `/t/${w.rarc}` })
    const summary = page.getByTestId('arc-summary')
    const call = page.getByTestId('arc-call')
    await expect(call).toBeVisible()
    await expect.poll(async () => (await top(page.getByTestId('arc-brief'))) - (await top(summary))).toBeLessThan(0)
    await expect.poll(async () => (await top(summary)) - (await top(call))).toBeLessThan(0)
    expect(await heads(page.getByTestId('arc-brief'))).toEqual(['Idea', 'No-gos', 'Done when'])
    expect(await heads(summary)).not.toContain('Goal')
    expect((await new AxeBuilder({ page }).include('[data-testid="arc-top"]').analyze()).violations).toEqual([])
    await shot(page, 'review', theme)
  }
})

test('a brief cut for length is read whole; until it is, it says cut here · Read it whole (BAT-210)', async ({ leadPage: page, lead }) => {
  test.setTimeout(240_000)
  await readabilityWorld(lead.web)
  const arc = await longBrief(lead)
  // Hold summary.get, as a slow read would.
  let release!: () => void
  const held = new Promise<void>((r) => (release = r))
  await page.route(`**/v1/tickets/${arc}/summary`, async (route) => {
    await held
    await route.continue()
  })
  await setLook(lead, { palette: 'graphite', theme: 'dark' }, { page, path: `/t/${arc}` })
  const brief = page.getByTestId('arc-brief')
  await expect(brief.locator('li')).toHaveCount(3)
  const cut = page.getByTestId('arc-brief-cut')
  await expect(cut).toHaveText(/cut here · Read it whole$/)
  expect((await new AxeBuilder({ page }).include('[data-testid="arc-brief"]').analyze()).violations).toEqual([])
  await page.getByTestId('arc-brief-more').click()
  await shot(page, 'cut-held', 'dark', brief)
  release()
  await expect(cut).toHaveCount(0)
  await expect(brief.locator('dl > div').filter({ hasText: 'Rough size' })).toContainText('A week or two')
  await expect(brief.locator('dl > div').filter({ hasText: 'Nice-to-haves' })).toContainText('a balance page a shopper reaches from the email.')
  await shot(page, 'cut-whole', 'dark', brief)
})

test('pictures: the brief first in Building, Plan review and a long brief, both themes', async ({ leadPage: page, lead }) => {
  test.skip(!shots, 'pictures only')
  test.setTimeout(300_000)
  const w = await readabilityWorld(lead.web)
  const arc = await longBrief(lead)
  for (const theme of ['dark', 'light'] as const) {
    for (const [name, k] of [['pic-build', w.arc], ['pic-review', w.rarc], ['pic-long', arc]] as const) {
      await setLook(lead, { palette: 'graphite', theme }, { page, path: `/t/${k}` })
      await expect(page.getByTestId('arc-brief')).toBeVisible()
      await expect(page.getByTestId('arc-brief-cut')).toHaveCount(0)
      await shot(page, `${name}-first`, theme)
      await shot(page, `${name}-full`, theme, undefined, true)
      await shot(page, `${name}-brief`, theme, page.getByTestId('arc-brief'))
    }
  }
})

test('@phone a project’s menu, with no Edit brief beside it, sits beside the title, with no row of its own (BAT-221)', async ({ leadPage: page, lead }) => {
  test.setTimeout(240_000)
  const w = await readabilityWorld(lead.web)
  for (const width of [390, 320]) {
    await page.setViewportSize({ width, height: 844 })
    // Plan review: the menu alone.
    await page.goto(`/t/${w.rarc}`)
    await expect(page.getByTestId('arc-plan')).toBeVisible()
    await expect(page.getByTestId('edit-brief')).toHaveCount(0)
    const title = (await page.getByTestId('ticket-title').boundingBox())!
    const menu = (await page.getByTestId('ticket-actions').locator('button').boundingBox())!
    const steps = (await page.getByTestId('ticket-steps').boundingBox())!
    expect(menu.x, `${width}`).toBeGreaterThanOrEqual(title.x + title.width)
    expect(menu.y, `${width}`).toBeLessThan(title.y + title.height)
    expect([menu.width, menu.height, Math.round(menu.x + menu.width)], `${width}`).toEqual([44, 44, width - 16])
    expect(steps.y - Math.max(title.y + title.height, menu.y + menu.height), `${width}`).toBeLessThanOrEqual(12)
    // Building: Edit brief and the menu share the row under the steps.
    await page.goto(`/t/${w.arc}`)
    const edit = (await page.getByTestId('edit-brief').boundingBox())!
    expect(edit.x, `${width}`).toBe(16)
    expect(edit.y, `${width}`).toBeGreaterThan((await page.getByTestId('ticket-steps').boundingBox())!.y)
  }
})

test('in Building, Send back to shaping… is on the project’s line, above the brief; on a phone it fills the row under the line (BAT-222, bat7 C)', async ({ leadPage: page, lead }) => {
  test.setTimeout(240_000)
  const w = await readabilityWorld(lead.web)
  await page.goto(`/t/${w.arc}`)
  await expect(page.getByTestId('arc-decision')).toBeVisible()
  await expect(page.getByTestId('arc-live')).toHaveAttribute('data-state', 'live')
  const box = async (l: Locator) => (await l.boundingBox())!
  const back = await box(page.getByTestId('arc-send-back'))
  const line = await box(page.getByTestId('arc-live').locator('xpath=..'))
  const brief = await box(page.getByTestId('arc-brief'))
  expect(back.y + back.height).toBeLessThanOrEqual(brief.y)
  expect(back.x + back.width).toBeCloseTo(brief.x + brief.width, 0)
  if (page.viewportSize()!.width < 700) {
    expect(back.y).toBeGreaterThanOrEqual(line.y + line.height)
    expect(back.width).toBeCloseTo(brief.width, 0)
    // The longest name a workflow may give the state takes a second line, not the page's width.
    await page.setViewportSize({ width: 320, height: 844 })
    const long = await page.getByTestId('arc-send-back').evaluate((e) => {
      const words = Array.from(e.childNodes).filter((n) => n.nodeType === Node.TEXT_NODE)
      words.forEach((n, i) => (n.textContent = i ? '' : 'Send back to being shaped again with design, research…'))
      const d = document.documentElement
      return { words: words.length, tall: (e as HTMLElement).offsetHeight, cut: e.scrollWidth - e.clientWidth, sideways: d.scrollWidth - d.clientWidth }
    })
    expect(long.words).toBeGreaterThan(0)
    expect(long.tall).toBeGreaterThan(back.height)
    expect(long.cut).toBe(0)
    expect(long.sideways).toBe(0)
    await page.setViewportSize({ width: 390, height: 844 })
  } else {
    expect(back.x).toBeGreaterThanOrEqual(line.x + line.width)
    // One row: its middle is the line's.
    expect(Math.abs(back.y + back.height / 2 - (line.y + line.height / 2))).toBeLessThanOrEqual(2)
    // Still one row with its longest first word, before the page has heard from the server.
    const before = await page.getByTestId('arc-live').evaluate((el) => {
      const p = el.parentElement!
      const h = p.offsetHeight
      el.lastChild!.textContent = 'Connecting…'
      return [h, p.offsetHeight]
    })
    expect(before[1]).toBe(before[0])
  }
  // Nothing alone between the call and How it is going.
  const call = await box(page.getByTestId('arc-decision'))
  expect((await box(page.getByTestId('arc-going'))).y - (call.y + call.height)).toBeLessThanOrEqual(24)
})
