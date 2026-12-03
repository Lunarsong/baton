// The diagram parser (BAT-148): the part of mermaid's text the house draws
// (a flowchart, a state diagram, a sequence diagram), each read into nodes
// and edges or participants and messages; anything else, a line it can't
// read or a diagram past the limits comes back as text with its reason.
import { describe, expect, it } from 'vitest'
import { DIAGRAM_MAX_BYTES, MAX_EDGES, MAX_NODES, parseDiagram, textAlternative, type Graph, type Sequence } from './parse'

const REFUND = [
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
].join('\n')

const graph = (text: string) => {
  const p = parseDiagram(text)
  if (p.kind !== 'flow' && p.kind !== 'state') throw new Error(`not a graph: ${p.kind === 'text' ? p.reason : p.kind}`)
  return p as Graph
}
const seq = (text: string) => {
  const p = parseDiagram(text)
  if (p.kind !== 'sequence') throw new Error(`not a sequence: ${p.kind === 'text' ? p.reason : p.kind}`)
  return p as Sequence
}
const label = (g: Graph, id: string) => g.nodes.find((n) => n.id === id)?.label

describe('a state diagram', () => {
  it('reads the title, the direction, the start and end, each transition with its label and each state’s description', () => {
    const g = graph(REFUND)
    expect(g.kind).toBe('state')
    expect(g.title).toBe('The refund’s states')
    expect(g.dir).toBe('LR')
    expect(g.nodes.map((n) => n.id)).toEqual(['[*]start', 'Requested', 'Split', 'Sent', 'Refunded', 'Declined', 'NeedsSupport', '[*]end'])
    expect(g.nodes[0].shape).toBe('start')
    expect(g.nodes.at(-1)!.shape).toBe('end')
    expect(label(g, 'Split')).toBe('Split across cards')
    expect(label(g, 'NeedsSupport')).toBe('Needs support')
    expect(label(g, 'Requested')).toBe('Requested')
    expect(g.edges).toHaveLength(9)
    expect(g.edges[2]).toMatchObject({ from: 'Split', to: 'Sent', label: 'one call per card', line: 'solid', head: 'arrow' })
    expect(g.edges[0]).toMatchObject({ from: '[*]start', to: 'Requested' })
    expect(g.edges[8]).toMatchObject({ from: 'Refunded', to: '[*]end' })
  })

  it('reads state "…" as, a choice and a fork, and a note as a node linked without an arrow', () => {
    const g = graph(['stateDiagram', 'state "Waiting for the bank" as Wait', 'state Check <<choice>>', 'state Both <<fork>>', '[*] --> Wait', 'Wait --> Check', 'Check --> Both : paid', 'note right of Wait : at most a day', 'note left of Check', '  two lines', '  of note', 'end note'].join('\n'))
    expect(g.dir).toBe('TB')
    expect(label(g, 'Wait')).toBe('Waiting for the bank')
    expect(g.nodes.find((n) => n.id === 'Check')!.shape).toBe('choice')
    expect(g.nodes.find((n) => n.id === 'Both')!.shape).toBe('bar')
    const notes = g.nodes.filter((n) => n.shape === 'note')
    expect(notes.map((n) => n.label)).toEqual(['at most a day', 'two lines\nof note'])
    expect(g.edges.filter((e) => e.head === 'none' && e.line === 'dotted')).toHaveLength(2)
    expect(g.edges.find((e) => e.label === 'paid')).toMatchObject({ from: 'Check', to: 'Both' })
  })

  it('shows a composite state as text, with its reason', () => {
    const p = parseDiagram('stateDiagram-v2\n[*] --> A\nstate A {\n  [*] --> B\n}')
    expect(p).toMatchObject({ kind: 'text' })
    expect(p.kind === 'text' && p.reason).toMatch(/state inside a state/)
  })
})

describe('a flowchart', () => {
  it('reads graph and flowchart with their direction, each shape, chained and & edges, |labels| and -- labels --', () => {
    const g = graph(['flowchart LR', '  A[Start here] --> B(Rounded) --> C{Is it valid?}', '  C -->|yes| D([Saved])', '  C -- no --> E((Retry))', '  D & E -.-> F{{Done}}', '  F ==> G["A (quoted) label"]', '  G --- A', '  B ~~~ E', '  %% a comment', '  classDef warn fill:#f96', '  class D warn', '  style E fill:#bbf', '  A:::warn --> H[[Sub]]'].join('\n'))
    expect(g.kind).toBe('flow')
    expect(g.dir).toBe('LR')
    const shape = (id: string) => g.nodes.find((n) => n.id === id)!.shape
    expect([shape('A'), shape('B'), shape('C'), shape('D'), shape('E'), shape('F'), shape('G'), shape('H')]).toEqual(['box', 'round', 'diamond', 'pill', 'circle', 'hexagon', 'box', 'box'])
    expect(label(g, 'C')).toBe('Is it valid?')
    expect(label(g, 'G')).toBe('A (quoted) label')
    const e = (from: string, to: string) => g.edges.find((x) => x.from === from && x.to === to)
    expect(e('A', 'B')).toMatchObject({ line: 'solid', head: 'arrow' })
    expect(e('B', 'C')).toBeDefined()
    expect(e('C', 'D')).toMatchObject({ label: 'yes' })
    expect(e('C', 'E')).toMatchObject({ label: 'no', head: 'arrow' })
    expect(e('D', 'F')).toMatchObject({ line: 'dotted', head: 'arrow' })
    expect(e('E', 'F')).toMatchObject({ line: 'dotted' })
    expect(e('F', 'G')).toMatchObject({ line: 'thick', head: 'arrow' })
    expect(e('G', 'A')).toMatchObject({ line: 'solid', head: 'none' })
    expect(e('B', 'E')).toMatchObject({ line: 'none' })
    expect(e('A', 'H')).toBeDefined()
  })

  it('takes TD as top to bottom, a <br> as a line break, a ; between statements, and a node defined once', () => {
    const g = graph('graph TD\n  A[One<br>two] --> B; B --> A\n  A --> C')
    expect(g.dir).toBe('TB')
    expect(label(g, 'A')).toBe('One\ntwo')
    expect(g.nodes.map((n) => n.id)).toEqual(['A', 'B', 'C'])
    expect(g.edges).toHaveLength(3)
  })

  it('shows a subgraph, a click and a line it can’t read as text, each with its reason', () => {
    const sub = parseDiagram('flowchart TB\n  subgraph one\n  A --> B\n  end')
    expect(sub.kind === 'text' && sub.reason).toMatch(/subgraph/)
    const click = parseDiagram('flowchart TB\n  A --> B\n  click A "https://example.com"')
    expect(click.kind === 'text' && click.reason).toMatch(/click/)
    const bad = parseDiagram('flowchart TB\n  A --> B\n  A -->')
    expect(bad.kind === 'text' && bad.reason).toMatch(/line 3/)
  })
})

describe('a sequence diagram', () => {
  it('reads participants and actors with aliases, each kind of message, notes, autonumber and frames', () => {
    const s = seq(['sequenceDiagram', '  title Paying a refund', '  autonumber', '  actor S as Support', '  participant B as Baton', '  participant P as Provider', '  S->>B: Split the refund', '  B->>+P: Refund part 1', '  P-->>-B: Done', '  loop Every 4 hours', '    B-)P: Retry part 2', '  end', '  alt it declines', '    P--xB: Declined', '  else it pays', '    P-->>B: Paid', '  end', '  Note over B,P: one call per card', '  Note right of S: sees it on the order', '  B->>B: Mark the refund', '  activate B', '  B->S: Tell support'].join('\n'))
    expect(s.title).toBe('Paying a refund')
    expect(s.participants).toEqual([
      { id: 'S', label: 'Support', actor: true },
      { id: 'B', label: 'Baton', actor: false },
      { id: 'P', label: 'Provider', actor: false },
    ])
    const messages = s.steps.filter((x) => x.type === 'message')
    expect(messages).toHaveLength(8)
    expect(messages[0]).toMatchObject({ from: 'S', to: 'B', text: 'Split the refund', line: 'solid', head: 'arrow', n: 1 })
    expect(messages[2]).toMatchObject({ from: 'P', to: 'B', line: 'dotted', head: 'arrow' })
    expect(messages[3]).toMatchObject({ head: 'open' })
    expect(messages[4]).toMatchObject({ line: 'dotted', head: 'cross' })
    expect(messages[7]).toMatchObject({ head: 'none', n: 8 })
    expect(s.steps.filter((x) => x.type === 'note').map((x) => x.type === 'note' && [x.side, x.over])).toEqual([
      ['over', ['B', 'P']],
      ['right', ['S']],
    ])
    expect(s.steps.filter((x) => x.type === 'open').map((x) => x.type === 'open' && `${x.frame} ${x.label}`)).toEqual(['loop Every 4 hours', 'alt it declines'])
    expect(s.steps.filter((x) => x.type === 'else')).toHaveLength(1)
    expect(s.steps.filter((x) => x.type === 'close')).toHaveLength(2)
  })

  it('adds a participant a message names first, and shows an end without its frame as text', () => {
    const s = seq('sequenceDiagram\n  Alice->>Bob: Hi\n  Bob-->>Alice: Hello')
    expect(s.participants.map((p) => p.id)).toEqual(['Alice', 'Bob'])
    const p = parseDiagram('sequenceDiagram\n  A->>B: x\n  end')
    expect(p.kind === 'text' && p.reason).toMatch(/line 3/)
    const box = parseDiagram('sequenceDiagram\n  box Purple Ours\n  participant A\n  end')
    expect(box.kind === 'text' && box.reason).toMatch(/box/)
  })
})

describe('what is shown as text', () => {
  it('names the kinds it draws when the kind is another', () => {
    for (const head of ['pie title Pets', 'gantt', 'classDiagram', 'erDiagram', 'journey', 'mindmap']) {
      const p = parseDiagram(`${head}\n  a : 1`)
      expect(p.kind, head).toBe('text')
      expect(p.kind === 'text' && p.reason).toMatch(/flowcharts, state diagrams and sequence diagrams/)
    }
    const empty = parseDiagram('  \n%% only a comment\n')
    expect(empty.kind === 'text' && empty.reason).toMatch(/empty/)
  })

  it('holds the limits: the house Markdown cap on the text, 60 nodes and 120 edges', () => {
    expect([DIAGRAM_MAX_BYTES, MAX_NODES, MAX_EDGES]).toEqual([16384, 60, 120])
    const nodes = (n: number) => 'flowchart TB\n' + Array.from({ length: n }, (_, i) => `  N${i}`).join('\n')
    expect(parseDiagram(nodes(60)).kind).toBe('flow')
    const many = parseDiagram(nodes(61))
    expect(many.kind === 'text' && many.reason).toBe('61 nodes, more than the 60 drawn')
    const edges = (n: number) => 'flowchart TB\n' + Array.from({ length: n }, (_, i) => `  N${i % 10} --> N${(i * 7 + 3) % 10}`).join('\n')
    expect(parseDiagram(edges(120)).kind).toBe('flow')
    const busy = parseDiagram(edges(121))
    expect(busy.kind === 'text' && busy.reason).toBe('121 edges, more than the 120 drawn')
    const people = 'sequenceDiagram\n' + Array.from({ length: 61 }, (_, i) => `  participant P${i}`).join('\n')
    expect(parseDiagram(people).kind).toBe('text')
    const big = 'flowchart TB\n  A --> B\n' + `  %% ${'é'.repeat(8200)}\n`
    const over = parseDiagram(big)
    expect(over.kind === 'text' && over.reason).toBe('the text is over 16 KB, the most drawn')
  })
})

describe('the text alternative', () => {
  it('names the diagram and lists its nodes and edges in words', () => {
    const alt = textAlternative(graph(REFUND))
    expect(alt.name).toBe('The refund’s states, a state diagram: 6 states, 9 transitions')
    expect(alt.lists[0]).toEqual({ head: 'States', items: ['Requested', 'Split across cards', 'Each part sent', 'Refunded', 'Part declined', 'Needs support'] })
    expect(alt.lists[1].head).toBe('Transitions')
    expect(alt.lists[1].items[0]).toBe('Start to Requested')
    expect(alt.lists[1].items[2]).toBe('Split across cards to Each part sent: one call per card')
    expect(alt.lists[1].items[8]).toBe('Refunded to End')
    const s = textAlternative(seq('sequenceDiagram\n  Alice->>Bob: Hi\n  Note over Bob: thinks'))
    expect(s.name).toBe('A sequence diagram: 2 participants, 1 message')
    expect(s.lists).toEqual([
      { head: 'Participants', items: ['Alice', 'Bob'] },
      { head: 'Messages, in order', items: ['Alice to Bob: Hi', 'Note over Bob: thinks'], ordered: true },
    ])
    expect(textAlternative(graph('flowchart LR\n  A[Go] --> B[Stop]')).name).toBe('A flowchart: 2 nodes, 1 edge')
  })
})
