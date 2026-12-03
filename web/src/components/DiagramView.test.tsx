// @vitest-environment jsdom
// A diagram drawn from text (BAT-148): each kind drawn as SVG with house
// classes only, its caption with "Diagram from text · Show the text", its
// name and its nodes and edges listed for a screen reader; anything it does
// not draw shown as text with the reason; the layout once per text, top to
// bottom where the author's left to right does not fit; and a mermaid block
// in the house Markdown drawn through the lazy chunk.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { linkDecisionKeys } from '../lib/decisionKeys'
import { chooseLayout, drawScale, layoutOf } from '../lib/diagram/layout'
import { parseDiagram } from '../lib/diagram/parse'
import DiagramView from './DiagramView'
import { mentionSlots } from '../lib/mentions'
import { Markdown } from './Markdown'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  window.matchMedia = ((q: string) => ({ matches: false, media: q, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia
})

const REFUND = ['---', 'title: The refund’s states', '---', 'stateDiagram-v2', '  direction LR', '  [*] --> Requested', '  Requested --> Split', '  Split --> Sent: one call per card', '  Sent --> Refunded: all refunded', '  Sent --> Declined: a card declines', '  Declined --> Sent: retried every 4 hours', '  Declined --> NeedsSupport: after 24 hours', '  NeedsSupport --> Refunded: support settles it', '  Refunded --> [*]', '  Split: Split across cards', '  Sent: Each part sent', '  Declined: Part declined', '  NeedsSupport: Needs support', ''].join('\n')
const FLOW = 'flowchart TB\n  A[Ask] --> B{Valid?}\n  B -->|yes| C([Save])\n  B -. no .-> D((Retry))\n  D --> A\n'
const SEQ = 'sequenceDiagram\n  actor S as Support\n  participant B as Baton\n  S->>B: Split the refund\n  loop Every 4 hours\n    B-->>S: Retried\n  end\n  Note over S,B: one call per card\n'

let hosts: HTMLElement[] = []
afterEach(() => {
  hosts.forEach((h) => h.remove())
  hosts = []
})
function draw(el: React.ReactElement): HTMLElement {
  const host = document.createElement('div')
  document.body.append(host)
  hosts.push(host)
  const root = createRoot(host)
  act(() => root.render(el))
  return host
}
/** No style element or attribute anywhere, and no colour written into an attribute: the house classes carry them. */
function houseOnly(host: HTMLElement) {
  expect(host.querySelectorAll('style, [style]')).toHaveLength(0)
  for (const e of host.querySelectorAll('svg *')) for (const a of e.getAttributeNames()) expect(`${a}=${e.getAttribute(a)}`).not.toMatch(/^(fill|stroke|color)=|#[0-9a-f]{3,6}\b|rgb\(/i)
}

describe('a state diagram', () => {
  it('is drawn left to right as the author asks, named, with its caption and its states and transitions listed', () => {
    const host = draw(<DiagramView source={REFUND} />)
    const svg = host.querySelector('svg')!
    expect(svg.getAttribute('role')).toBe('img')
    expect(svg.getAttribute('aria-label')).toBe('The refund’s states, a state diagram: 6 states, 9 transitions')
    expect(Number(svg.getAttribute('width'))).toBeGreaterThan(Number(svg.getAttribute('height')))
    expect(svg.querySelectorAll('[data-node]')).toHaveLength(6)
    expect(svg.querySelectorAll('[data-start]')).toHaveLength(1)
    expect(svg.querySelectorAll('[data-end]')).toHaveLength(1)
    expect(svg.querySelectorAll('[data-edge]')).toHaveLength(9)
    expect([...svg.querySelectorAll('[data-node] text')].map((t) => t.textContent)).toContain('Split across cards')
    expect([...svg.querySelectorAll('[data-edge-label]')].map((t) => t.textContent)).toEqual(['one call per card', 'all refunded', 'a card declines', 'retried every 4 hours', 'after 24 hours', 'support settles it'])
    for (const p of svg.querySelectorAll('[data-edge] path')) expect(p.getAttribute('d')).toMatch(/^M[\d.-]+ [\d.-]+/)
    const cap = host.querySelector('figcaption')!
    expect(cap.textContent).toBe('The refund’s statesDiagram from text · Show the text')
    const alt = host.querySelector('.sr-only')!
    expect([...alt.querySelectorAll('li')].map((l) => l.textContent)).toContain('Split across cards to Each part sent: one call per card')
    houseOnly(host)
  })

  it('shows the whole block under it with Show the text, and hides it again', () => {
    const host = draw(<DiagramView source={REFUND} />)
    const btn = host.querySelector('button')!
    expect(btn.getAttribute('aria-expanded')).toBe('false')
    expect(host.querySelector('pre')).toBeNull()
    act(() => btn.click())
    expect(btn.textContent).toBe('Hide the text')
    expect(btn.getAttribute('aria-expanded')).toBe('true')
    const pre = host.querySelector('pre')!
    expect(pre.closest('[id]')!.id).toBe(btn.getAttribute('aria-controls'))
    expect(pre.textContent).toBe('```mermaid\n' + REFUND + '```')
    act(() => btn.click())
    expect(host.querySelector('pre')).toBeNull()
  })
})

describe('a flowchart and a sequence diagram', () => {
  it('draws a flowchart top to bottom with its shapes, a dotted edge and its labels', () => {
    const host = draw(<DiagramView source={FLOW} />)
    const svg = host.querySelector('svg')!
    expect(svg.getAttribute('aria-label')).toBe('A flowchart: 4 nodes, 4 edges')
    expect(Number(svg.getAttribute('height'))).toBeGreaterThan(Number(svg.getAttribute('width')))
    expect([...svg.querySelectorAll('[data-node]')].map((n) => n.getAttribute('data-node'))).toEqual(['box', 'diamond', 'pill', 'circle'])
    expect(svg.querySelectorAll('[data-edge="dotted"]')).toHaveLength(1)
    expect([...svg.querySelectorAll('[data-edge-label]')].map((t) => t.textContent)).toEqual(['yes', 'no'])
    expect(host.querySelector('figcaption')!.textContent).toBe('Diagram from text · Show the text')
    houseOnly(host)
  })

  it('draws a sequence: a box and a lifeline per participant, each message an arrow in order, a note and a frame', () => {
    const host = draw(<DiagramView source={SEQ} />)
    const svg = host.querySelector('svg')!
    expect(svg.getAttribute('aria-label')).toBe('A sequence diagram: 2 participants, 2 messages')
    expect([...svg.querySelectorAll('[data-participant]')].map((p) => p.textContent)).toEqual(['Support', 'Baton'])
    expect(svg.querySelectorAll('[data-lifeline]')).toHaveLength(2)
    const msgs = [...svg.querySelectorAll('[data-message]')]
    expect(msgs.map((m) => m.textContent)).toEqual(['Split the refund', 'Retried'])
    expect(msgs[1].getAttribute('data-message')).toBe('dotted')
    const y = (m: Element) => Number(m.querySelector('line')!.getAttribute('y1'))
    expect(y(msgs[1])).toBeGreaterThan(y(msgs[0]))
    expect(svg.querySelector('[data-note]')!.textContent).toBe('one call per card')
    expect(svg.querySelector('[data-frame]')!.textContent).toContain('loop')
    expect([...host.querySelectorAll('.sr-only ol li')].map((l) => l.textContent)).toEqual(['Support to Baton: Split the refund', 'Loop, Every 4 hours', 'Baton to Support: Retried', 'End of loop', 'Note over Support and Baton: one call per card'])
    houseOnly(host)
  })

  it('draws a label holding markup or a script as its words, never as elements', () => {
    const host = draw(<DiagramView source={'flowchart LR\n  A["<img src=x onerror=alert(1)>"] -->|"<script>alert(2)</script>"| B["<b>bold</b>"]\n'} />)
    const svg = host.querySelector('svg')!
    expect(svg.querySelectorAll('img, script, b, foreignObject')).toHaveLength(0)
    expect([...svg.querySelectorAll('[data-node] text')].map((t) => t.textContent)).toEqual(['<img src=x onerror=alert(1)>', '<b>bold</b>'])
    expect([...svg.querySelectorAll('[data-edge-label]')].map((t) => t.textContent)).toEqual(['<script>alert(2)</script>'])
    houseOnly(host)
  })
})

describe('shown as text', () => {
  it('shows another kind as its code block with a short note, never an error', () => {
    const host = draw(<DiagramView source={'pie title Pets\n  "Dogs" : 386\n'} />)
    expect(host.querySelector('svg')).toBeNull()
    expect(host.querySelector('pre code')!.textContent).toBe('pie title Pets\n  "Dogs" : 386\n')
    expect(host.querySelector('[data-testid="diagram-note"]')!.textContent).toBe('Shown as text: pie diagrams are not drawn here; flowcharts, state diagrams and sequence diagrams are.')
  })

  it('shows a diagram past the limits as text with the limit', () => {
    const big = 'flowchart TB\n' + Array.from({ length: 61 }, (_, i) => `  N${i}`).join('\n')
    const host = draw(<DiagramView source={big} />)
    expect(host.querySelector('svg')).toBeNull()
    expect(host.querySelector('[data-testid="diagram-note"]')!.textContent).toBe('Shown as text: 61 nodes, more than the 60 drawn')
  })
})

describe('the layout', () => {
  it('runs once per text and direction, and lays out the largest diagram drawn quickly', () => {
    const p = parseDiagram(REFUND)
    expect(parseDiagram(REFUND)).toBe(p)
    if (p.kind !== 'state') throw new Error(p.kind)
    expect(layoutOf(p, 'LR')).toBe(layoutOf(p, 'LR'))
    expect(layoutOf(p, 'TB')).not.toBe(layoutOf(p, 'LR'))
    const edges = Array.from({ length: 120 }, (_, i) => `  N${i % 60}[Node number ${i % 60}] -->|edge ${i}| N${(i * 7 + 3) % 60}`).join('\n')
    const big = parseDiagram('flowchart LR\n' + edges)
    if (big.kind !== 'flow') throw new Error(big.kind === 'text' ? big.reason : big.kind)
    const t = performance.now()
    layoutOf(big, 'LR')
    const ms = performance.now() - t
    console.info(`diagram layout, 60 nodes and 120 edges: ${ms.toFixed(1)} ms`)
    expect(ms).toBeLessThan(1000)
  })

  it('keeps the author’s left to right where it fits and lays out top to bottom where it is narrow', () => {
    const p = parseDiagram(REFUND)
    if (p.kind !== 'state') throw new Error(p.kind)
    const lr = layoutOf(p, 'LR')
    expect(chooseLayout(p, lr.width + 1)).toBe(lr)
    expect(chooseLayout(p, 0)).toBe(lr)
    // R377: the author's direction while it fits at three quarters of its size or more.
    expect(chooseLayout(p, Math.ceil(lr.width * 0.76))).toBe(lr)
    expect(chooseLayout(p, Math.floor(lr.width * 0.74))).toBe(layoutOf(p, 'TB'))
    // In its author's direction it shrinks to fit down to three quarters;
    // switched to top to bottom it is drawn at full size, its box scrolling (29g review G4).
    expect(drawScale(1000, 800, true)).toBe(0.8)
    expect(drawScale(1000, 600, true)).toBe(0.75)
    expect(drawScale(1000, 600, false)).toBe(1)
    expect(drawScale(1000, 0, true)).toBe(1)
    const narrow = chooseLayout(p, 340)
    expect(narrow).toBe(layoutOf(p, 'TB'))
    expect(narrow.height).toBeGreaterThan(narrow.width)
  })
})

describe('in the house Markdown', () => {
  it('draws a mermaid block through the lazy chunk, in its place between the paragraphs', async () => {
    const host = draw(<Markdown text={'Before\n\n```mermaid\n' + FLOW + '```\n\nAfter\n\n```js\nlet a = 1\n```'} />)
    expect(host.querySelector('[data-testid="diagram"]')).not.toBeNull()
    await vi.waitFor(() => expect(host.querySelector('[data-testid="diagram"] svg[role="img"]')).not.toBeNull())
    const kids = [...host.querySelector('[data-md]')!.children]
    expect(kids.map((k) => k.tagName)).toEqual(['P', 'DIV', 'P', 'PRE'])
    expect(kids[3].textContent).toBe('let a = 1\n')
  })

  it('leaves the words in a diagram alone when the text’s names are found again after it is drawn', async () => {
    const text = 'PA-7 has a flow:\n\n```mermaid\nflowchart LR\n  A[PA-7] --> B[Done]\n```\n'
    const chip = (name: string) => <b data-chip="">{name}</b>
    const host = document.createElement('div')
    document.body.append(host)
    hosts.push(host)
    const root = createRoot(host)
    act(() => root.render(<Markdown text={text} names={{ names: ['PA-7'], chip }} />))
    await vi.waitFor(() => expect(host.querySelector('[data-testid="diagram"] svg')).not.toBeNull())
    act(() => root.render(<Markdown text={text} names={{ names: ['PA-7'], chip }} />))
    expect(host.querySelector('p [data-chip]')!.textContent).toBe('PA-7')
    expect(host.querySelectorAll('[data-testid="diagram"] [data-chip], [data-testid="diagram"] svg span')).toHaveLength(0)
    expect(host.querySelector('[data-node] text')!.textContent).toBe('PA-7')
  })

  it('leaves an @handle and a decision key in a diagram alone, as the names (29g review G3)', async () => {
    const text = '@sam asks PA-D3:\n\n```mermaid\nflowchart LR\n  A[@sam asks] --> B[PA-D3 answered]\n```\n'
    const host = document.createElement('div')
    document.body.append(host)
    hosts.push(host)
    const root = createRoot(host)
    act(() => root.render(<Markdown text={text} />))
    await vi.waitFor(() => expect(host.querySelector('[data-testid="diagram"] svg')).not.toBeNull())
    const inDiagram = (el: Element) => !!el.closest('[data-testid="diagram"]')
    const slots = mentionSlots(host, new Set(['sam']))
    expect(slots).toHaveLength(1)
    expect(slots.some((x) => inDiagram(x.slot))).toBe(false)
    linkDecisionKeys(host)
    expect(host.querySelectorAll('p [data-decision-key="PA-D3"]')).toHaveLength(1)
    expect(host.querySelectorAll('[data-testid="diagram"] [data-decision-key]')).toHaveLength(0)
    expect([...host.querySelectorAll('[data-node] text')].map((t) => t.textContent)).toEqual(['@sam asks', 'PA-D3 answered'])
  })
})
