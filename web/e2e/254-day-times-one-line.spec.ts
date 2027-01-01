// BAT-90: a time that gives its day ("Tue 14:24", "14 Nov") keeps one
// line on a phone, at 390 and at 320, wherever its line wraps. lead's
// question, answered, shows in the Dashboard's You asked row and on its ticket
// days later. Each time's box is narrowed step by step down to the time's
// own width, and the time is measured at each step: its words never part.
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import type { Lead } from './support/fixtures'
import { append, key as idemKey, openTicket } from './support/ticket'

async function answered(lead: Lead) {
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  const t = want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { title: 'Did the export include refunds?', type: 'task', priority: 'normal', labels: ['question'], assignees: ['impl-2'], idempotency_key: idemKey('create') }), 201, 'ticket.create').ticket.key as string
  const q = await append(lead.web, t, { type: 'question', body: 'Did October’s export include refunds?', fields: { addressee: 'impl-2' } })
  await append(impl.session, t, { type: 'answer', body: 'Yes, as rows with a negative total.', fields: { target: q } })
  return { t, q }
}

/** Each time with its day under root, with the most lines it took as its box narrowed. */
function measure(page: Page, root: string) {
  return page.evaluate((sel) => {
    // Either space: the measure, not the match, says whether the words part.
    const day = /(?:Sun|Mon|Tue|Wed|Thu|Fri|Sat)[ \u00a0]\d\d:\d\d|\b\d{1,2}[ \u00a0](?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)\b/g
    const lines = (r: Range) => new Set(Array.from(r.getClientRects()).filter((x) => x.width > 0).map((x) => Math.round(x.top))).size
    const out: { text: string; most: number; steps: number }[] = []
    const walk = document.createTreeWalker(document.querySelector(sel)!, NodeFilter.SHOW_TEXT)
    for (let n = walk.nextNode(); n; n = walk.nextNode()) {
      for (const m of (n.textContent ?? '').matchAll(day)) {
        const r = document.createRange()
        r.setStart(n, m.index!)
        r.setEnd(n, m.index! + m[0].length)
        // A form not drawn at this width: a reply's line says "3d" on a phone.
        if (r.getClientRects().length === 0) continue
        let box = n.parentElement!
        while (['inline', 'contents'].includes(getComputedStyle(box).display) && box.parentElement) box = box.parentElement
        // Through the CSSOM: the page's CSP refuses a style attribute.
        const keep = { width: box.style.width, maxWidth: box.style.maxWidth, minWidth: box.style.minWidth, flex: box.style.flex }
        const own = r.getBoundingClientRect().width
        let most = lines(r)
        let steps = 0
        for (let w = box.getBoundingClientRect().width; w > own + 2; w -= 4, steps++) {
          box.style.width = `${w}px`
          box.style.maxWidth = `${w}px`
          box.style.minWidth = '0'
          box.style.flex = 'none'
          most = Math.max(most, lines(r))
        }
        Object.assign(box.style, keep)
        out.push({ text: m[0], most, steps })
      }
    }
    return out
  }, root)
}

async function oneLine(page: Page, root: string) {
  for (const width of [390, 320]) {
    await page.setViewportSize({ width, height: 844 })
    const times = await measure(page, root)
    expect(times.length, `a time with its day under ${root} at ${width}`).toBeGreaterThan(0)
    // A time in a box of its own width is measured as it stands; at least
    // one is narrowed, so the check is not one of lines that never wrap.
    expect(times.some((t) => t.steps > 0), `a box narrowed under ${root} at ${width}`).toBe(true)
    for (const t of times) expect(t.most, `${t.text} at ${width}`).toBe(1)
  }
}

for (const [days, form] of [
  [3, 'a weekday and time'],
  [9, 'a day and month'],
] as const) {
  test(`@phone a time days old, as ${form}, keeps one line in the Dashboard and on the ticket at 390 and 320`, async ({ leadPage: page, lead }) => {
    const { t, q } = await answered(lead)
    await page.clock.install({ time: new Date(Date.now() + days * 86_400_000) })
    await page.goto('/')
    const row = page.locator(`[data-testid="needs-section"][data-section="answer"] li[data-object="${q}"]`)
    await expect(row.getByTestId('needs-row-meta')).toHaveText(days === 3 ? /asked (Sun|Mon|Tue|Wed|Thu|Fri|Sat)[ \u00a0]\d\d:\d\d/ : /asked \d{1,2}[ \u00a0][A-Z][a-z]{2}/)
    await oneLine(page, `[data-testid="needs-section"][data-section="answer"] li[data-object="${q}"]`)
    await openTicket(page, t)
    // The bar with the answer's time is read after the ticket.
    await expect(page.getByTestId('asked-bar-line')).toBeVisible()
    await oneLine(page, 'main')
  })
}
