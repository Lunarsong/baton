// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { LINK_REL, renderInlineMarkdown, renderMarkdown, renderRaw, renderRawInline, sanitize } from './markdown'

/** Links whose address is not http or https (ruling R38), in the spellings a filter might miss. */
const hostileLinks = [
  '[a](javascript:alert(1))',
  '[a](JAVASCRIPT:alert(1))',
  '[a](&#106;avascript:alert(1))',
  '[a](javascript&#58;alert(1))',
  '[a]( javascript:alert(1))',
  '[a](%6Aavascript:alert(1))',
  '[a](data:text/html,x)',
  '[a](vbscript:x)',
  '[a](file:x)',
  '[a](mailto:?subject=x)',
  '[a](//evil.example/x)',
  '<javascript:alert(1)>',
  '[a][r]\n\n[r]: javascript:alert(1)',
]

function dom(html: string): HTMLElement {
  const d = document.createElement('div')
  d.innerHTML = html
  return d
}

describe('renderRaw (ui_md_no_html)', () => {
  it('shows raw HTML as text', () => {
    const out = renderRaw('<b>bold</b> and <script>alert(1)</script>\n\n<img src=x onerror=alert(1)>')
    expect(out).toContain('&lt;b&gt;bold&lt;/b&gt;')
    expect(out).toContain('&lt;script&gt;')
    expect(out).not.toMatch(/<(b|script|img)\b/)
  })
})

describe('renderRaw (ui_md_link_schemes)', () => {
  it('makes no link of an address that is not http or https', () => {
    for (const src of hostileLinks) {
      const out = renderRaw(src)
      expect(out, src).not.toMatch(/<a\b/)
    }
  })
  it('links http and https addresses, written out or as autolinks', () => {
    expect(renderRaw('[run](https://ci.example.org/runs/1)')).toContain('<a href="https://ci.example.org/runs/1"')
    expect(renderRaw('see http://ci.example.org/runs/2 and example.com')).toContain('<a href="http://ci.example.org/runs/2"')
    expect(renderRaw('see example.com')).not.toMatch(/<a\b/)
  })
  it('ends a written-out address before its trailing punctuation, a ":" after its path too, as a field does', () => {
    const out = renderRaw('see https://ci.example.org/runs/41: done')
    expect(out).toContain('<a href="https://ci.example.org/runs/41" target="_blank" rel="noopener noreferrer nofollow">https://ci.example.org/runs/41</a>: done')
  })
})

describe('renderRaw (ui_md_link_rel)', () => {
  it('opens every link in a new tab with rel="noopener noreferrer nofollow"', () => {
    const a = dom(renderRaw('[run](https://ci.example.org/runs/1) and https://ci.example.org/runs/2')).querySelectorAll('a')
    expect(a).toHaveLength(2)
    for (const el of a) {
      expect(el.getAttribute('rel')).toBe(LINK_REL)
      expect(el.getAttribute('target')).toBe('_blank')
    }
  })
})

describe('renderRaw (ui_md_image_link)', () => {
  it('turns an image into the link "image: alt (host)", which loads nothing', () => {
    const out = dom(renderRaw('![checkout chart](https://cdn.example.org/chart.png "the chart")'))
    expect(out.querySelector('img')).toBeNull()
    const a = out.querySelector('a')!
    expect(a.textContent).toBe('image: checkout chart (cdn.example.org)')
    expect(a.getAttribute('href')).toBe('https://cdn.example.org/chart.png')
    expect(a.getAttribute('target')).toBe('_blank')
  })
  it('leaves an image of any other address as text', () => {
    for (const src of ['![x](data:image/png;base64,AAAA)', '![x](javascript:alert(1))', '![x](/v1/self)']) {
      const out = renderRaw(src)
      expect(out, src).not.toMatch(/<(img|a)\b/)
    }
  })
})

describe('sanitize (ui_md_sanitize)', () => {
  it('keeps only the allow-list, whatever the first layer let through', () => {
    const out = sanitize(
      '<p style="color:red" onclick="alert(1)" class="x">y</p><img src="https://cdn.example.org/x.png" onerror="alert(1)">' +
        '<a href="javascript:alert(1)">j</a><a href="data:text/html,x">d</a><svg><script>alert(1)</script></svg>' +
        '<iframe src="https://evil.example"></iframe><form action="https://evil.example"><input name="q"></form>',
    )
    const d = dom(out)
    expect(d.querySelectorAll('img, svg, script, iframe, form, input, style')).toHaveLength(0)
    expect(out).not.toMatch(/style=|onclick|onerror|class=|javascript:|data:/i)
    for (const a of d.querySelectorAll('a')) expect(a.hasAttribute('href')).toBe(false)
  })
  it('gives every link that survives the rel and a new tab', () => {
    const a = dom(sanitize('<a href="https://ci.example.org/runs/1">run</a>')).querySelector('a')!
    expect(a.getAttribute('rel')).toBe(LINK_REL)
    expect(a.getAttribute('target')).toBe('_blank')
  })
})

describe('renderMarkdown (both layers)', () => {
  it('refuses every hostile link, image and tag', () => {
    const src = [...hostileLinks, '<script>alert(1)</script>', '![x](https://cdn.example.org/x.png)', '![y](data:image/svg+xml,<svg onload=alert(1)>)'].join('\n\n')
    const d = dom(renderMarkdown(src))
    expect(d.querySelectorAll('img, script, svg')).toHaveLength(0)
    const links = [...d.querySelectorAll('a')]
    expect(links.map((a) => a.textContent)).toEqual(['image: x (cdn.example.org)'])
    for (const a of links) {
      expect(a.getAttribute('href')).toMatch(/^https:\/\//)
      expect(a.getAttribute('rel')).toBe(LINK_REL)
    }
    expect(d.textContent).toContain('<script>alert(1)</script>')
  })
  it('keeps code, tables (aligned without a style) and lists', () => {
    const d = dom(renderMarkdown('```\nconst x = 1\n```\n\n| a | b |\n|--:|:-:|\n| 1 | 2 |\n\n1. one\n2. two'))
    expect(d.querySelector('pre code')?.textContent).toBe('const x = 1\n')
    // A code block that may scroll sideways can take focus (round 1, R1-41).
    expect(d.querySelector('pre')?.getAttribute('tabindex')).toBe('0')
    expect(d.querySelector('pre')?.getAttribute('aria-label')).toBe('Code')
    expect(d.querySelector('th')?.getAttribute('data-align')).toBe('right')
    expect(d.innerHTML).not.toContain('style=')
    expect(d.querySelectorAll('ol li')).toHaveLength(2)
  })
  it('renders one line inline, without blocks', () => {
    const out = renderInlineMarkdown('**F3** fixed in `9c41e7a`; see [run](https://ci.example.org/runs/1)')
    expect(out).not.toMatch(/<p>/)
    expect(out).toContain('<strong>F3</strong>')
    expect(out).toContain('<code>9c41e7a</code>')
    expect(renderRawInline('# not a heading')).not.toMatch(/<h1/)
  })
})

describe('renderMarkdown (ui_md_task_no_input)', () => {
  it('shows a check list item\'s [ ] and [x] as read-only marks, keeping the characters, never an input', () => {
    const src = '- [ ] buy milk\n- [x] **pay** rent\n- [X] upper\n- [ ]\n- [ ]x is text\n\n1. [ ] numbered\n\n> - [ ] quoted\n\nNot [ ] a list'
    for (const html of [renderRaw(src), renderMarkdown(src)]) {
      const d = dom(html)
      expect(d.querySelectorAll('input, button, [contenteditable]')).toHaveLength(0)
      const marks = [...d.querySelectorAll('[data-task]')]
      expect(marks.map((m) => [m.getAttribute('data-task'), m.textContent])).toEqual([
        ['open', '[ ]'],
        ['done', '[x]'],
        ['done', '[X]'],
        ['open', '[ ]'],
        ['open', '[ ]'],
        ['open', '[ ]'],
      ])
      // Every character as typed: the text of each item is the source's.
      expect([...d.querySelectorAll('li')].map((li) => li.textContent)).toEqual(['[ ] buy milk', '[x] pay rent', '[X] upper', '[ ]', '[ ]x is text', '[ ] numbered', '[ ] quoted'])
      expect(d.querySelector('p:last-child')?.textContent).toBe('Not [ ] a list')
    }
  })
})

describe('renderRaw (pathological input)', () => {
  // A body at the 16,384-byte limit built to stress the parser (slice 2a
  // plan, section 6), and a quarter-size body of the same unit, each timed
  // as the best of three runs. A linear parse takes about 4 times as long
  // on the full body and a quadratic one about 16; the host's load slows
  // both alike, so a case fails above 8, with 1 s on the full body as a
  // backstop (R315). The ratio divides by the quarter's time or 1 ms,
  // whichever is more, so a quarter parsed in under a millisecond can't
  // swing it on the timer's grain. The whole render, both layers in a real browser, is
  // timed by e2e/26-markdown.spec.ts: jsdom's DOM makes the sanitiser here
  // ten times slower than a browser's.
  const limit = 16384
  const bytes = (s: string) => new TextEncoder().encode(s).length
  const fill = (unit: string, head = '') => (size: number) => head + unit.repeat(Math.floor((size - bytes(head)) / bytes(unit)))
  const lists = (size: number) => Array.from({ length: 400 }, (_, i) => ' '.repeat(i % 120) + '- x').join('\n').slice(0, size)
  // best times the quarter and the full body in turn, seven times each, and
  // keeps each one's fastest, so a burst of load slows both alike rather
  // than one of them.
  const best = (quarterBody: string, fullBody: string) => {
    let quarter = Infinity
    let full = Infinity
    for (let i = 0; i < 7; i++) {
      let t = performance.now()
      renderRaw(quarterBody)
      quarter = Math.min(quarter, performance.now() - t)
      t = performance.now()
      renderRaw(fullBody)
      full = Math.min(full, performance.now() - t)
    }
    return { quarter, full }
  }
  const bodies: [string, (size: number) => string][] = [
    ['nested quotes', fill('>')],
    ['nested lists', lists],
    ['open brackets', fill('[')],
    ['emphasis runs', fill('*a_')],
    ['link openers', fill('[a](')],
    ['backticks', fill('`a``')],
    ['reference definitions', fill('[r]: https://ci.example.org/x\n')],
    ['table', fill('| 1 | 2 | 3 |\n', '| a | b | c |\n|---|---|---|\n')],
    ['autolinks', fill('https://ci.example.org/r ')],
    ['three-byte script', fill('検証')],
  ]
  for (const [name, build] of bodies) {
    it(`parses ${name} in time linear in its length`, () => {
      const body = build(limit)
      expect(bytes(body)).toBeLessThanOrEqual(limit)
      expect(bytes(body)).toBeGreaterThan(limit - 40)
      // Up to three tries: a quadratic parse fails every one, while a burst
      // of load on a shared host rarely spans three.
      let { quarter, full } = best(build(limit / 4), body)
      for (let i = 1; i < 3 && full / Math.max(quarter, 1) >= 8; i++) ({ quarter, full } = best(build(limit / 4), body))
      expect(full, `${name}: ${full.toFixed(1)} ms on the full body`).toBeLessThan(1000)
      expect(full / Math.max(quarter, 1), `${name}: ${full.toFixed(2)} ms on the full body against ${quarter.toFixed(2)} ms on a quarter`).toBeLessThan(8)
    })
  }
})

describe('a mermaid block (BAT-148)', () => {
  it('becomes a code block marked for the diagram, its text escaped; another fence stays as it is', () => {
    const html = renderMarkdown('Before\n\n```mermaid\nflowchart LR\n  A["<b>x</b>"] --> B\n```\n\n```js\nlet a = 1\n```')
    expect(html).not.toContain('<b>')
    const d = dom(html)
    expect(d.querySelectorAll('pre[data-diagram]')).toHaveLength(1)
    expect(d.querySelector('pre[data-diagram] > code')!.textContent).toBe('flowchart LR\n  A["<b>x</b>"] --> B\n')
    expect(d.querySelector('pre:not([data-diagram]) > code')!.textContent).toBe('let a = 1\n')
    expect(renderMarkdown('```Mermaid title\nflowchart LR\n```')).toContain('<pre data-diagram=""')
    expect(renderMarkdown('```mermaids\nx\n```')).not.toContain('data-diagram')
  })
})
