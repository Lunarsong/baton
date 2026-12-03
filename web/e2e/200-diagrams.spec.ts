// Playwright spec 200-diagrams (BAT-148): a mermaid block in the house
// Markdown drawn as a diagram, under the product's own CSP. A state diagram
// in a plan step's detail (left to right where it fits, top to bottom on a
// phone), and a flowchart, a sequence diagram and a kind it does not draw
// in a document; Show the text under each; the drawing code loaded only
// once a diagram is on the page; axe on both pages. With DIAGRAM_SHOTS set
// it writes the pictures set beside the design's.
import AxeBuilder from '@axe-core/playwright'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { want } from './support/api'
import { arcsWorld, newArc } from './support/arcs'
import { claimMove, move } from './support/decision'
import { key } from './support/ticket'
import { expect, test } from './support/fixtures'

// No trace: in WebKit the trace's highlight of each clicked target adds a
// style element of Playwright's own, which the page's CSP refuses and logs,
// and this spec counts every refusal the page logs.
test.use({ trace: 'off' })

const STATES = [
  '```mermaid',
  '---',
  'title: The refund’s states',
  '---',
  'stateDiagram-v2',
  '  direction LR',
  '  [*] --> Requested',
  '  Requested --> Split',
  '  Split --> Sent: one call per card',
  '  Sent --> Refunded: all refunded',
  '  Sent --> Declined: a card declines',
  '  Declined --> Sent: retried every 4 hours',
  '  Declined --> NeedsSupport: after 24 hours',
  '  NeedsSupport --> Refunded: support settles it',
  '  Refunded --> [*]',
  '  Split: Split across cards',
  '  Sent: Each part sent',
  '  Declined: Part declined',
  '  NeedsSupport: Needs support',
  '```',
].join('\n')
const FLOW = ['```mermaid', 'flowchart LR', '  A[A refund is asked] --> B{Over one card?}', '  B -->|yes| C[Split across cards]', '  B -->|no| D([Refund the card])', '  C --> E[Each part sent]', '  E -. a card declines .-> F((Retry))', '  F --> E', '```'].join('\n')
const SEQUENCE = ['```mermaid', 'sequenceDiagram', '  actor S as Support', '  participant B as Baton', '  participant P as Provider', '  S->>B: Split the refund', '  loop Each card', '    B->>P: Refund the part', '    P-->>B: Done or declined', '  end', '  Note over B,P: one call per card', '  B-->>S: All parts sent', '```'].join('\n')
const STEPS = ['```mermaid', 'flowchart LR', '  A[Asked] --> B[Split] --> C[Sent]', '```'].join('\n')
const PIE =['```mermaid', 'pie title Refunds by card', '  "Visa" : 6', '  "Gift card" : 2', '```'].join('\n')

/** Every message the page logs that names the CSP: a refused style or script. */
function cspWatch(page: Page): string[] {
  const seen: string[] = []
  page.on('console', (m) => {
    if (/Content Security Policy|Refused to/i.test(m.text())) seen.push(m.text())
  })
  page.on('pageerror', (e) => seen.push(`page error: ${e.message}`))
  // The event every engine fires for each refusal, with what was refused and where from.
  void page.addInitScript(() =>
    document.addEventListener('securitypolicyviolation', (e) => console.log(`Refused to: ${e.violatedDirective} ${e.blockedURI} from ${e.sourceFile}:${e.lineNumber} ${e.sample}`)),
  )
  return seen
}

/** The drawing code's chunk, each time the page asks for it. */
function chunkWatch(page: Page): string[] {
  const asked: string[] = []
  page.on('request', (r) => {
    if (/\/assets\/DiagramView-[^/]*\.js$/.test(r.url())) asked.push(r.url())
  })
  return asked
}

async function axe(page: Page, what: string) {
  expect((await new AxeBuilder({ page }).analyze()).violations, `${what}: axe`).toEqual([])
  expect(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth), `${what}: no sideways scroll`).toBe(false)
}

/** A picture framed on the target, `up` pixels above it; in Slate light (the design's) unless dark. */
async function shot(page: Page, name: string, target: import('@playwright/test').Locator, up = 140, dark = false) {
  // None in WebKit: its screenshot adds a style element the page's CSP refuses and logs.
  const dir = process.env.DIAGRAM_SHOTS
  if (!dir || test.info().project.name === 'webkit') return
  await page.evaluate((theme) => {
    document.documentElement.dataset.theme = theme
    document.documentElement.dataset.palette = theme === 'dark' ? 'graphite' : 'slate'
  }, dark ? 'dark' : 'light')
  await target.evaluate((e, by) => {
    e.scrollIntoView({ block: 'start' })
    window.scrollBy(0, -by)
  }, up)
  await page.evaluate(() => document.fonts.ready)
  // No style injected to hide the caret or stop animations: WebKit's CSP refuses it, and says so.
  await page.screenshot({ path: join(dir, `${name}.png`), caret: 'initial' })
}

test('a state diagram in a step’s detail is drawn under the real CSP, left to right where it fits and top to bottom on a phone, with Show the text; the drawing loads only with it @webkit', async ({ leadPage: page, lead }, info) => {
  test.setTimeout(150_000)
  const csp = cspWatch(page)
  const chunk = chunkWatch(page)
  const w = await arcsWorld(lead.web)
  const arc = await newArc(lead.web, 'Customers can split a refund across cards')
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(w.planner.session, arc, 'shaping'), 200, 'claim and shape')
  const add = async (text: string, done_when: string, detail?: string) => want(await w.planner.session.call('POST', `/v1/tickets/${arc}/items`, { text, done_when, detail, idempotency_key: key('item') }), 201, 'item.add')
  await add('A refund can be split across cards', 'Support splits one refund across two cards')
  await add('A declined part is retried, and support is told', 'Support sees a part that stays declined', `What support sees after the last try:\n\n${STATES}\n\nThe parts, in short:\n\n${STEPS}\n`)
  want(await move(w.planner.session, arc, 'plan-review'), 200, 'submit plan')

  const res = await page.goto(`/t/${arc}`)
  expect(res!.headers()['content-security-policy']).toMatch(/default-src 'self'/)
  const plan = page.getByTestId('arc-plan')
  await expect(plan.getByTestId('arc-item')).toHaveCount(2)
  const atLoad = csp.length
  // The detail is closed: the page has no diagram yet and has not loaded the drawing.
  await expect(page.getByTestId('diagram')).toHaveCount(0)
  expect(chunk).toEqual([])

  await plan.getByTestId('step-details').click()
  const region = page.getByRole('region', { name: 'Details of step 2' })
  const figs = region.getByTestId('diagram-figure')
  const fig = figs.first()
  const svg = fig.getByRole('img', { name: 'The refund’s states, a state diagram: 6 states, 9 transitions' })
  await expect(svg).toBeAttached()
  // The detail opens at its 12 lines; Show all shows both diagrams whole.
  const all = region.getByTestId('step-detail-body-toggle')
  await expect(all).toHaveText(/Show all/)
  await all.click()
  await expect(svg).toBeVisible()
  await expect(figs).toHaveCount(2)
  expect(chunk, 'the drawing loads once, with the first diagram').toHaveLength(1)
  await expect(fig.locator('[data-node]')).toHaveCount(6)
  await expect(fig.locator('[data-edge]')).toHaveCount(9)
  await expect(fig.locator('figcaption')).toHaveText('The refund’s statesDiagram from text · Show the text')
  // The author's left to right where it fits at 3/4 of its size or more: the
  // three steps do, at both widths; the refund's states, laid out in eight
  // ranks, are wider than the detail, so they are laid out top to bottom.
  const phone = info.project.name === 'phone'
  await expect(figs.nth(1)).toHaveAttribute('data-dir', 'LR')
  await expect(fig).toHaveAttribute('data-dir', 'TB')
  for (const f of [fig, figs.nth(1)]) {
    const s = f.getByRole('img')
    const box = (await s.boundingBox())!
    const view = (await s.getAttribute('viewBox'))!.split(' ').map(Number)
    expect(box.width / view[2], 'its words at least 3/4 of their size').toBeGreaterThanOrEqual(0.75)
  }
  // Its states and transitions are listed for a screen reader.
  await expect(fig.locator('.sr-only li')).toHaveCount(15)
  await shot(page, phone ? '390-detail-diagram' : `1280-detail-diagram${info.project.name === 'webkit' ? '-webkit' : ''}`, fig)
  await axe(page, 'the step’s detail with its diagram')

  // Show the text shows the block it is drawn from, whole; Hide the text hides it.
  const show = fig.getByRole('button', { name: 'Show the text' })
  await expect(show).toHaveAttribute('aria-expanded', 'false')
  await show.click()
  const hide = fig.getByRole('button', { name: 'Hide the text' })
  await expect(hide).toHaveAttribute('aria-expanded', 'true')
  const text = fig.locator(`[id="${await hide.getAttribute('aria-controls')}"] pre`)
  await expect(text).toHaveText(STATES)
  if (!phone) await shot(page, `1280-diagram-text${info.project.name === 'webkit' ? '-webkit' : ''}`, fig.locator('figcaption'), 300)
  await axe(page, 'the diagram with its text')
  await hide.click()
  await expect(fig.locator('pre')).toHaveCount(0)

  if (info.project.name === 'desktop') await shot(page, '1280-detail-diagram-dark', fig, 140, true)
  // From the moment the detail opens: in WebKit the arc page logs a refused
  // style attribute from the main bundle as it loads, before any diagram.
  expect(csp.slice(atLoad), `nothing the CSP refused once the detail opened (${atLoad} before)`).toEqual([])
})

test('a document draws a flowchart and a sequence diagram, and shows a kind it does not draw as text with the reason @webkit', async ({ leadPage: page, lead }, info) => {
  const csp = cspWatch(page)
  const text = `## The refund\n\nHow a refund is split:\n\n${FLOW}\n\n## Who calls whom\n\n${SEQUENCE}\n\n## By card\n\n${PIE}\n`
  const r = await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Split refunds: the design', text })
  expect([200, 201], `doc.create: ${JSON.stringify(r.body)}`).toContain(r.status)
  await page.goto(`/w/PA/docs/${(r.body as { doc: string }).doc}`)
  const figs = page.getByTestId('diagram-figure')
  await expect(figs).toHaveCount(2)
  const flow = page.getByRole('img', { name: 'A flowchart: 6 nodes, 6 edges' })
  await expect(flow).toBeVisible()
  await expect(figs.nth(0).locator('[data-node]')).toHaveCount(6)
  await expect(figs.nth(0).locator('[data-edge="dotted"]')).toHaveCount(1)
  const seq = page.getByRole('img', { name: 'A sequence diagram: 3 participants, 4 messages' })
  await expect(seq).toBeVisible()
  await expect(figs.nth(1).locator('[data-participant]')).toHaveText(['Support', 'Baton', 'Provider'])
  await expect(figs.nth(1).locator('[data-message]')).toHaveText(['Split the refund', 'Refund the part', 'Done or declined', 'All parts sent'])
  await expect(figs.nth(1).locator('[data-frame]')).toContainText('loop')
  const pie = page.getByTestId('diagram-as-text')
  await expect(pie.locator('pre')).toHaveText(PIE.split('\n').slice(1, -1).join('\n'))
  await expect(pie.getByTestId('diagram-note')).toHaveText('Shown as text: pie diagrams are not drawn here; flowcharts, state diagrams and sequence diagrams are.')
  if (info.project.name !== 'webkit') await shot(page, `${info.project.name === 'phone' ? '390' : '1280'}-doc-flow`, figs.nth(0))
  if (info.project.name !== 'webkit') await shot(page, `${info.project.name === 'phone' ? '390' : '1280'}-doc-sequence`, figs.nth(1))
  await axe(page, 'the document with its diagrams')
  expect(csp, 'nothing the CSP refused').toEqual([])
})
