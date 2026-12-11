// @vitest-environment jsdom
// Every change shows: each side's words come back whole from the blocks,
// a change is never counted as none, and raw HTML and bad links stay text.
import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { diffCount, docDiff, type Block } from './docDiff'
import { renderMarkdown } from './markdown'
import { DocDiff } from '../pages/docs/DocDiff'

const strip = (s: string) => s.replace(/\s+/g, '')
const rendered = (md: string) => strip(new DOMParser().parseFromString(renderMarkdown(md), 'text/html').body.textContent ?? '')
function sideText(blocks: readonly Block[], side: 'before' | 'after'): string {
  let out = ''
  const walk = (b: Block) => {
    if (b.side !== 'both' && b.side !== side) return
    if (b.type === 'group') return b.children.forEach(walk)
    for (const r of b.runs) if (r.kind === 'same' || (r.kind === 'del') === (side === 'before')) for (const p of r.pieces) out += p.text
  }
  blocks.forEach(walk)
  return strip(out)
}
function check(a: string, b: string) {
  const d = docDiff(a, b)
  expect(sideText(d, 'before')).toBe(rendered(a))
  expect(sideText(d, 'after')).toBe(rendered(b))
  if (a !== b) expect(diffCount(d)).toBeGreaterThan(0)
  return d
}
const T = (...rows: string[][]) => [rows[0]!, rows[0]!.map(() => '---'), ...rows.slice(1)].map((r) => `| ${r.join(' | ')} |`).join('\n')

describe('a document’s change', () => {
  it('tables: renamed, added, moved columns; moved rows', () => {
    const a = T(['Name', 'Price', 'Where'], ['Tea', '2', 'till'], ['Cake', '3', 'shelf'], ['Bun', '1', 'box'])
    check(a, T(['Item', 'Price', 'Where'], ['Tea', '2', 'till'], ['Cake', '3', 'shelf'], ['Bun', '1', 'box']))
    check(a, T(['Name', 'Price', 'Tax', 'Where'], ['Tea', '2', 'y', 'till'], ['Cake', '3', 'n', 'shelf'], ['Bun', '1', 'n', 'box']))
    check(a, T(['Where', 'Name', 'Price'], ['till', 'Tea', '2'], ['shelf', 'Cake', '3'], ['box', 'Bun', '1']))
    check(a, T(['Item', 'Where', 'Cost', 'Tax'], ['Tea', 'till', '2', 'y'], ['Cake', 'shelf', '3', 'n']))
    check(a, T(['Name', 'Price', 'Where'], ['Bun', '1', 'box'], ['Tea', '2', 'till'], ['Cake', '3', 'shelf']))
    check(a, T(['Name', 'Price', 'Where'], ['Tea', '2', 'till'], ['Cake', '4', 'shelf'], ['Bun', '1', 'box']))
  })
  it('a table turned into a list, and back', () => {
    const a = T(['Name', 'Price'], ['Tea', '2'], ['Cake', '3'])
    const b = '- Tea: 2\n- Cake: 3'
    check(a, b)
    check(b, a)
  })
  it('nested lists', () => {
    const a = '- one\n  - one a\n  - one b\n- two\n  1. two a\n  2. two b'
    check(a, '- one\n  - one a\n  - one B changed\n- two\n  1. two a\n  2. two b')
    check(a, '- one\n  - one a\n- two\n  1. two a\n  2. two b\n  3. two c')
    check(a, '- one\n- two\n  1. two a\n  2. two b')
    check(a, '- one\n  - one a\n    - deeper\n  - one b\n- two\n  1. two a\n  2. two b')
  })
  it('code fences holding pipes and asterisks', () => {
    const a = '```\n| a | b |\n**not bold** * x\n```'
    const d = check(a, '```\n| a | c |\n**not bold** * x\n```')
    expect(JSON.stringify(d)).toContain('**not bold**')
    check('```sh\nrun | grep x\n```', '```sh\nrun | grep y\n```')
  })
  it('attribute-only changes', () => {
    check('[the rules](https://a.example)', '[the rules](https://b.example)')
    check('- [ ] pay', '- [x] pay')
    check('![logo](https://a.example/x.png)', '![logo](https://b.example/x.png)')
  })
  it('HTML and bad links are text, never elements', () => {
    const b = 'Hi <script>alert(1)</script> <img src=x onerror=alert(1)> <a href="javascript:alert(1)">x</a>\n\n[click](javascript:alert(1)) ![p](javascript:alert(2))\n\n<iframe src="https://evil.example"></iframe>'
    const d = check('Hi', b)
    const html = renderToStaticMarkup(<DocDiff blocks={d} side="both" />) + renderToStaticMarkup(<DocDiff blocks={d} side="after" />)
    expect(html).not.toMatch(/<(script|img|iframe)\b/i)
    expect(html).not.toMatch(/href="javascript/i)
    const dom = new DOMParser().parseFromString(html, 'text/html')
    for (const e of dom.body.querySelectorAll('*')) for (const at of e.getAttributeNames()) expect(at.startsWith('on') || /^javascript:/i.test(e.getAttribute(at) ?? '')).toBe(false)
    for (const a of dom.body.querySelectorAll('a[href]')) expect(a.getAttribute('href')).toMatch(/^https:\/\/evil.example/)
    expect(html).toContain('&lt;script&gt;')
  })
  it('a very long line and a 30 KB document', () => {
    const long = Array.from({ length: 3000 }, (_, i) => `w${i}`).join(' ')
    check(long, long.replace('w1500', 'CHANGED'))
    const paras = Array.from({ length: 450 }, (_, i) => `Paragraph ${i} says the till takes cards and cash on day ${i}.`)
    const big = paras.join('\n\n')
    expect(big.length).toBeGreaterThan(25_000)
    const t0 = performance.now()
    const d = check(big, big.replace('day 200.', 'day two hundred.'))
    expect(performance.now() - t0).toBeLessThan(2000)
    expect(diffCount(d)).toBe(2)
    check(big, paras.filter((_, i) => i !== 7).join('\n\n'))
  })
})
