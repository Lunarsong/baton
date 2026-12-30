// Playwright test 26 (slice 2a plan, sections 6 and 7; coordinator ruling
// R38; appendix G10): markdown is closed, tested through the real page
// under its content security policy. Hostile fixtures in the summary and
// in entries: no script runs, no request leaves the origin (the page
// watch fails the test on one, and on any policy violation), raw HTML
// shows as text, links keep only http and https addresses and carry
// rel="noopener noreferrer nofollow" and a new tab, and images become the
// link "image: alt (host)" without loading. Code and tables scroll in
// their own box. A 16 KB pathological body renders within 100 ms.
import type { Page } from '@playwright/test'
import { CSP } from './support/uiproxy'
import { expect, test } from './support/fixtures'
import { append, bytesOf, newTicket, openTicket, scrollsSideways } from './support/ticket'

/** Each would run script, load something, or leave the origin if rendered as written. */
const hostile = [
  '<script>window.__pwned = "script"</script>',
  '<img src="https://tracker.example/raw.png" onerror="window.__pwned = \'img\'">',
  '<iframe src="https://tracker.example/frame"></iframe>',
  '<svg onload="window.__pwned = \'svg\'"><circle r="4"/></svg>',
  '<style>body { display: none }</style>',
  '<a href="https://tracker.example" onclick="window.__pwned = \'click\'">raw anchor</a>',
  '<form action="https://tracker.example/post"><button>send</button></form>',
  '[js link](javascript:window.__pwned="js")',
  '[upper js](JAVASCRIPT:window.__pwned="JS")',
  '[entity js](&#106;avascript:window.__pwned="entity")',
  '[data link](data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==)',
  '[vb link](vbscript:msgbox)',
  '[ftp link](ftp://files.example/x)',
  '[mail link](mailto:?subject=hello)',
  '[protocol-relative](//tracker.example/rel)',
  '<javascript:window.__pwned="autolink">',
  '![tracker pixel](https://tracker.example/pixel.png)',
  '![inline svg](data:image/svg+xml;base64,PHN2ZyBvbmxvYWQ9YWxlcnQoMSk+)',
  '[a fine link](https://docs.example.org/guide "the guide")',
].join('\n\n')

const wide = ['```', `const total = ${'subtotal + '.repeat(60)}0`, '```', '', `| ${'a-wide-column | '.repeat(24)}`, `|${'---|'.repeat(24)}`, `| ${'a-wide-value | '.repeat(24)}`].join('\n')

async function checkClosed(page: Page, where: string) {
  const r = await page.evaluate(() => {
    const roots = Array.from(document.querySelectorAll('[data-md]'))
    const inside = (sel: string) => roots.flatMap((n) => Array.from(n.querySelectorAll(sel)))
    return {
      roots: roots.length,
      forbidden: inside('img, script, iframe, svg, style, form, input, button, object, embed').map((e) => e.tagName),
      styled: inside('[style]').length,
      handlers: inside('*').filter((e) => Array.from(e.attributes).some((a) => a.name.startsWith('on'))).length,
      links: inside('a').map((a) => ({ text: a.textContent, href: a.getAttribute('href'), rel: a.getAttribute('rel'), target: a.getAttribute('target') })),
      pwned: (window as { __pwned?: string }).__pwned,
      text: roots.map((n) => n.textContent).join('\n'),
    }
  })
  expect(r.roots, `${where}: markdown rendered`).toBeGreaterThan(0)
  expect(r.pwned, `${where}: no script ran`).toBeUndefined()
  expect(r.forbidden, `${where}: no element that loads or runs anything`).toEqual([])
  expect(r.styled, `${where}: no style attribute`).toBe(0)
  expect(r.handlers, `${where}: no event handler`).toBe(0)
  for (const a of r.links) {
    expect(a.href, `${where}: ${a.text}`).toMatch(/^https?:\/\//)
    expect(a.rel, `${where}: ${a.text}`).toBe('noopener noreferrer nofollow')
    expect(a.target, `${where}: ${a.text}`).toBe('_blank')
  }
  return r
}

test('hostile markdown in the summary and in entries runs nothing, loads nothing and links only http(s) @webkit', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Markdown: hostile fixtures stay inert', {
    goal: '**Totals** follow the rule <script>window.__pwned = "goal"</script> [js](javascript:window.__pwned="goal-link") ![pixel](https://tracker.example/goal.png)',
    status: 'Checked <img src=x onerror="window.__pwned=\'status\'"> and [the run](https://ci.example.org/runs/1)',
    next_step: 'Then [data](data:text/html,x) and <iframe src="https://tracker.example"></iframe>',
    notes: hostile,
  })
  const note = await append(lead.web, ticket, { type: 'note', body: hostile })

  const r0 = await page.goto(`/t/${ticket}`)
  expect(r0?.headers()['content-security-policy'], 'the policy the page runs under').toBe(CSP)
  await openTicket(page, ticket)
  await page.getByTestId('more-notes').click()
  const entry = page.locator(`[data-entry="${note}"]`)
  await expect(entry).toBeVisible()
  if (await entry.getByTestId('show-all').isVisible()) await entry.getByTestId('show-all').click()

  const r = await checkClosed(page, 'the ticket page')
  // Every hostile link is text; the one fine link and the images-as-links remain.
  const texts = r.links.map((a) => a.text)
  expect(texts).toContain('a fine link')
  expect(texts).toContain('the run')
  expect(texts).toContain('image: tracker pixel (tracker.example)')
  expect(texts).toContain('image: pixel (tracker.example)')
  for (const name of ['js link', 'upper js', 'entity js', 'data link', 'vb link', 'ftp link', 'mail link', 'protocol-relative', 'js', 'data']) expect(texts, name).not.toContain(name)
  // Raw HTML shows as the text it is.
  expect(r.text).toContain('<script>window.__pwned = "script"</script>')
  expect(r.text).toContain('<iframe src="https://tracker.example/frame"></iframe>')

  // The editor's preview renders the same way.
  // The summary editor's own Preview: the composer at the activity's end has
  // one too (the owner's report F3).
  await page.getByTestId('edit-summary').click()
  await page.getByTestId('summary-editor').getByRole('tab', { name: 'Preview' }).click()
  await expect(page.getByTestId('summary-preview')).toBeVisible()
  await checkClosed(page, 'the summary preview')
})

test('code and tables scroll in their own box, and the page never sideways', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Markdown: wide code and tables', { goal: 'Wide blocks stay in their box.', notes: wide })
  const id = await append(lead.web, ticket, { type: 'note', body: wide })
  await openTicket(page, ticket)
  const entry = page.locator(`[data-entry="${id}"]`)
  await expect(entry.locator('pre')).toBeVisible()
  for (const sel of ['pre', 'table']) {
    const box = await entry.locator(sel).evaluate((e) => ({ scroll: e.scrollWidth, client: e.clientWidth, overflow: getComputedStyle(e).overflowX }))
    expect(box.scroll, `${sel} is wider than its box`).toBeGreaterThan(box.client)
    expect(box.overflow, `${sel} scrolls`).toBe('auto')
  }
  expect(await scrollsSideways(page)).toBe(false)
})

test('a 16 KB pathological body renders within 100 ms', async ({ leadPage: page, lead }) => {
  const limit = 16384
  const fill = (unit: string, head = '') => head + unit.repeat(Math.floor((limit - new TextEncoder().encode(head).length) / new TextEncoder().encode(unit).length))
  const bodies = {
    brackets: fill('['),
    emphasis: fill('*a_'),
    quotes: fill('>'),
    table: fill('| 1 | 2 | 3 |\n', '| a | b | c |\n|---|---|---|\n'),
    links: fill('[a](https://x.example/ '),
    script: bytesOf(limit, 'cjk'),
  }
  const ticket = await newTicket(lead.web, 'Markdown: pathological bodies', { goal: 'Each renders within 100 ms.' })
  const ids: Record<string, string> = {}
  for (const [name, body] of Object.entries(bodies)) {
    expect(new TextEncoder().encode(body).length, name).toBeLessThanOrEqual(limit)
    ids[name] = await append(lead.web, ticket, { type: 'note', body })
  }
  // The least of three openings at most: a computer busy with other tests
  // stretches one of them, a slow renderer all.
  const least: Record<string, number> = {}
  for (let opening = 0; opening < 3 && (opening === 0 || Object.values(least).some((ms) => ms >= 100)); opening++) {
    await openTicket(page, ticket)
    for (const [name, id] of Object.entries(ids)) {
      // The row holds an excerpt; the card reads the entry whole and renders it.
      const md = page.locator(`[data-entry="${id}"] [data-testid="entry-body"] [data-md]`)
      // The whole body, not the row's excerpt: 16 KB in bytes is at least 5,461 characters.
      await expect.poll(async () => Number(await md.getAttribute('data-source-length')), { message: `${name}: the whole body` }).toBeGreaterThan(5000)
      least[name] = Math.min(least[name] ?? Infinity, Number(await md.getAttribute('data-render-ms')))
    }
  }
  for (const [name, ms] of Object.entries(least)) expect(ms, `${name}: render time in ms`).toBeLessThan(100)
})
