// The part of mermaid's text the house draws (BAT-148): a flowchart (or
// graph), a state diagram and a sequence diagram, read into nodes and edges
// or participants and steps. Anything else, a line it can't read, or a
// diagram past the limits comes back as text with its reason, and is shown
// as the code block it is. Pure: no DOM, no layout; each text is read once.

/** A diagram's text at most the house Markdown cap, in bytes (MaxTextField). */
export const DIAGRAM_MAX_BYTES = 16384
/** The most nodes (or participants) drawn. */
export const MAX_NODES = 60
/** The most edges (or messages and notes) drawn. */
export const MAX_EDGES = 120

export type Dir = 'TB' | 'BT' | 'LR' | 'RL'
export type Shape = 'box' | 'round' | 'pill' | 'circle' | 'diamond' | 'hexagon' | 'start' | 'end' | 'choice' | 'bar' | 'note'
export type Line = 'solid' | 'dotted' | 'thick' | 'none'
export type Head = 'arrow' | 'open' | 'cross' | 'circle' | 'none'

export interface Node {
  id: string
  label: string
  shape: Shape
}
export interface Edge {
  from: string
  to: string
  label?: string
  line: Line
  head: Head
  tail: Head
  /** A note's link to its state: drawn dotted, not counted as a transition. */
  note?: boolean
}
export interface Graph {
  kind: 'flow' | 'state'
  title?: string
  dir: Dir
  nodes: Node[]
  edges: Edge[]
}
export interface Participant {
  id: string
  label: string
  actor: boolean
}
export type Step =
  | { type: 'message'; from: string; to: string; text: string; line: 'solid' | 'dotted'; head: Head; both: boolean; n?: number }
  | { type: 'note'; side: 'left' | 'right' | 'over'; over: string[]; text: string }
  | { type: 'open'; frame: string; label: string }
  | { type: 'else'; frame: string; label: string }
  | { type: 'close'; frame: string }
export interface Sequence {
  kind: 'sequence'
  title?: string
  participants: Participant[]
  steps: Step[]
}
export interface AsText {
  kind: 'text'
  reason: string
}
export type Parsed = Graph | Sequence | AsText

const KINDS = 'flowcharts, state diagrams and sequence diagrams are.'
const asText = (reason: string): AsText => ({ kind: 'text', reason })
const unread = (n: number) => asText(`line ${n} could not be read`)

const cache = new Map<string, Parsed>()

/** The diagram a mermaid block's text draws, or why it is shown as text; read once per text. */
export function parseDiagram(text: string): Parsed {
  const hit = cache.get(text)
  if (hit) return hit
  const p = read(text)
  if (cache.size >= 64) cache.delete(cache.keys().next().value!)
  cache.set(text, p)
  return p
}

interface Src {
  n: number
  s: string
}

function read(text: string): Parsed {
  if (new TextEncoder().encode(text).length > DIAGRAM_MAX_BYTES) return asText('the text is over 16 KB, the most drawn')
  let lines: Src[] = text.split(/\r?\n/).map((s, i) => ({ n: i + 1, s }))
  let title: string | undefined
  const first = lines.findIndex((l) => l.s.trim() !== '')
  if (first >= 0 && lines[first].s.trim() === '---') {
    const close = lines.findIndex((l, i) => i > first && l.s.trim() === '---')
    if (close < 0) return asText('its front matter has no closing ---')
    for (const l of lines.slice(first + 1, close)) {
      const m = /^title:\s*(.*)$/.exec(l.s.trim())
      if (m) title = unquote(m[1])
    }
    lines = lines.slice(close + 1)
  }
  const body: Src[] = []
  for (const l of lines) {
    const t = l.s.trim()
    if (t === '' || t.startsWith('%%')) continue
    const acc = /^accTitle\s*:\s*(.*)$/.exec(t)
    if (acc) {
      title ??= acc[1].trim()
      continue
    }
    if (/^accDescr\s*:/.test(t)) continue
    body.push({ n: l.n, s: t })
  }
  if (body.length === 0) return asText('the diagram is empty')
  const [head, ...rest] = body
  const flow = /^(flowchart|graph)(?:\s+(TB|TD|BT|LR|RL))?\s*;?$/i.exec(head.s)
  let p: Parsed
  if (flow) p = readFlow(rest, dirOf(flow[2]), title)
  else if (/^stateDiagram(-v2)?$/.test(head.s)) p = readState(rest, title)
  else if (/^sequenceDiagram$/.test(head.s)) p = readSequence(rest, title)
  else {
    const word = /^[A-Za-z][\w-]*/.exec(head.s)?.[0]
    return asText(word ? `${word} diagrams are not drawn here; ${KINDS}` : `line ${head.n} names no kind of diagram; ${KINDS}`)
  }
  return p.kind === 'text' ? p : limits(p)
}

function limits(p: Graph | Sequence): Parsed {
  const nodes = p.kind === 'sequence' ? p.participants.length : p.nodes.length
  const edges = p.kind === 'sequence' ? p.steps.filter((s) => s.type === 'message' || s.type === 'note').length : p.edges.length
  const what = p.kind === 'sequence' ? ['participants', 'messages and notes'] : ['nodes', 'edges']
  if (nodes > MAX_NODES) return asText(`${nodes} ${what[0]}, more than the ${MAX_NODES} drawn`)
  if (edges > MAX_EDGES) return asText(`${edges} ${what[1]}, more than the ${MAX_EDGES} drawn`)
  return p
}

function dirOf(d: string | undefined): Dir {
  const u = (d ?? 'TB').toUpperCase()
  return u === 'TD' ? 'TB' : (u as Dir)
}

function unquote(s: string): string {
  const t = s.trim()
  return /^"[^]*"$|^'[^]*'$/.test(t) ? t.slice(1, -1) : t
}

/** A label as written: quotes and a markdown string's backticks off, each <br> a line break. */
function labelOf(s: string): string {
  let t = s.trim()
  if (/^"[^]*"$/.test(t)) t = t.slice(1, -1)
  if (/^`[^]*`$/.test(t)) t = t.slice(1, -1)
  return t
    .replace(/<br\s*\/?>/gi, '\n')
    .split('\n')
    .map((l) => l.trim())
    .join('\n')
}

class Builder {
  nodes: Node[] = []
  edges: Edge[] = []
  private byId = new Map<string, Node>()
  node(id: string, label?: string, shape?: Shape): Node {
    let n = this.byId.get(id)
    if (!n) {
      n = { id, label: label ?? id, shape: shape ?? 'box' }
      this.byId.set(id, n)
      this.nodes.push(n)
    } else {
      if (label !== undefined) n.label = label
      if (shape) n.shape = shape
    }
    return n
  }
  has(id: string): Node | undefined {
    return this.byId.get(id)
  }
}

// ---- flowchart ----------------------------------------------------------

const ID = /^[\p{L}\p{N}_]+/u
const SHAPES: [string, string[], Shape][] = [
  ['(((', [')))'], 'circle'],
  ['([', ['])'], 'pill'],
  ['((', ['))'], 'circle'],
  ['[[', [']]'], 'box'],
  ['[(', [')]'], 'box'],
  ['[/', ['/]', '\\]'], 'box'],
  ['[\\', ['\\]', '/]'], 'box'],
  ['{{', ['}}'], 'hexagon'],
  ['(', [')'], 'round'],
  ['[', [']'], 'box'],
  ['{', ['}'], 'diamond'],
  ['>', [']'], 'box'],
]
interface Link {
  line: Line
  head: Head
  tail: Head
  label?: string
}
const HEADS: Record<string, Head> = { '>': 'arrow', x: 'cross', o: 'circle', '<': 'arrow' }
const TEXT_LINKS: [RegExp, Line][] = [
  [/^--\s+([^-\s][^]*?)\s*(-{2,}>|-{3,}|--x|--o)/, 'solid'],
  [/^-\.\s*([^.\s-][^]*?)\s*\.-+(>)?/, 'dotted'],
  [/^==\s+([^=\s][^]*?)\s*(={2,}>|={3,})/, 'thick'],
]
const PLAIN_LINK = /^([<xo])?(?:(-{2,})|(-\.+-)|(={2,})|(~{3,}))([>xo])?/

function splitStatements(s: string): string[] {
  const out: string[] = []
  let depth = 0
  let quoted = false
  let start = 0
  for (let i = 0; i < s.length; i++) {
    const c = s[i]
    if (c === '"') quoted = !quoted
    else if (quoted) continue
    else if ('[({'.includes(c)) depth++
    else if (')]}'.includes(c)) depth = Math.max(0, depth - 1)
    else if (c === ';' && depth === 0) {
      out.push(s.slice(start, i))
      start = i + 1
    }
  }
  out.push(s.slice(start))
  return out.map((x) => x.trim()).filter(Boolean)
}

function readFlow(body: Src[], dir: Dir, title?: string): Parsed {
  const g = new Builder()
  for (const { n, s } of body) {
    for (const t of splitStatements(s)) {
      if (/^subgraph\b/.test(t) || t === 'end') return asText('subgraphs are not drawn here')
      if (/^click\b/.test(t)) return asText(`line ${n}: click is not drawn here`)
      if (/^(classDef|class|style|linkStyle)\s/.test(t) || /^direction\s/.test(t)) continue
      if (!chain(t, g)) return unread(n)
    }
  }
  return { kind: 'flow', title, dir, nodes: g.nodes, edges: g.edges }
}

/** One statement: a node group, then any number of a link and a node group. */
function chain(t: string, g: Builder): boolean {
  let pos = 0
  const space = () => {
    while (pos < t.length && /\s/.test(t[pos])) pos++
  }
  const nodeAt = (): string | null => {
    space()
    const m = ID.exec(t.slice(pos))
    if (!m) return null
    const id = m[0]
    pos += id.length
    let label: string | undefined
    let shape: Shape | undefined
    let probe = pos
    while (probe < t.length && t[probe] === ' ') probe++
    const rest = t.slice(probe)
    for (const [open, closes, sh] of SHAPES) {
      if (!rest.startsWith(open) || (open === '>' && probe !== pos)) continue
      let i = open.length
      let inner: string
      const q = rest.slice(i).match(/^\s*"([^"]*)"\s*/)
      let after: number
      if (q) {
        inner = q[1]
        after = i + q[0].length
        const close = closes.find((c) => rest.startsWith(c, after))
        if (!close) return null
        after += close.length
      } else {
        let best = -1
        let len = 0
        for (const c of closes) {
          const at = rest.indexOf(c, i)
          if (at >= 0 && (best < 0 || at < best)) {
            best = at
            len = c.length
          }
        }
        if (best < 0) return null
        inner = rest.slice(i, best)
        after = best + len
      }
      label = labelOf(inner)
      shape = sh
      pos = probe + after
      i = 0
      break
    }
    const cls = /^:::[\w-]+/.exec(t.slice(pos))
    if (cls) pos += cls[0].length
    g.node(id, label, shape)
    return id
  }
  const groupAt = (): string[] | null => {
    const ids: string[] = []
    for (;;) {
      const id = nodeAt()
      if (!id) return null
      ids.push(id)
      space()
      if (t[pos] !== '&') return ids
      pos++
    }
  }
  const linkAt = (): Link | null => {
    space()
    const rest = t.slice(pos)
    for (const [re, line] of TEXT_LINKS) {
      const m = re.exec(rest)
      if (!m) continue
      pos += m[0].length
      const end = m[2] ?? ''
      const head: Head = line === 'dotted' ? (m[2] ? 'arrow' : 'none') : end.endsWith('>') ? 'arrow' : end.endsWith('x') ? 'cross' : end.endsWith('o') ? 'circle' : 'none'
      return { line, head, tail: 'none', label: labelOf(m[1]) }
    }
    const m = PLAIN_LINK.exec(rest)
    if (!m) return null
    const [all, tailMark, dashes, dots, equals, tildes, headMark] = m
    if (!headMark && ((dashes && dashes.length < 3) || (equals && equals.length < 3))) return null
    pos += all.length
    const link: Link = {
      line: tildes ? 'none' : dots ? 'dotted' : equals ? 'thick' : 'solid',
      head: headMark ? HEADS[headMark] : 'none',
      tail: tailMark ? HEADS[tailMark] : 'none',
    }
    const lab = /^\s*\|([^|]*)\|/.exec(t.slice(pos))
    if (lab) {
      pos += lab[0].length
      link.label = labelOf(lab[1])
    }
    return link
  }
  let group = groupAt()
  if (!group) return false
  for (;;) {
    space()
    if (pos >= t.length) return true
    const link = linkAt()
    if (!link) return false
    const next = groupAt()
    if (!next) return false
    for (const from of group) for (const to of next) g.edges.push({ from, to, ...(link.label ? { label: link.label } : {}), line: link.line, head: link.head, tail: link.tail })
    group = next
  }
}

// ---- state diagram ------------------------------------------------------

const SID = '[\\p{L}\\p{N}_]+'
const TRANSITION = new RegExp(`^(${SID}|\\[\\*\\])\\s*-->\\s*(${SID}|\\[\\*\\])\\s*(?::\\s*(.*))?$`, 'u')
const DESCRIPTION = new RegExp(`^(${SID})\\s*:\\s*(.*)$`, 'u')

function readState(body: Src[], title?: string): Parsed {
  const g = new Builder()
  let dir: Dir = 'TB'
  const described = new Set<string>()
  const state = (id: string, end: boolean) => (id === '[*]' ? g.node(end ? '[*]end' : '[*]start', end ? 'End' : 'Start', end ? 'end' : 'start') : g.node(id)).id
  let notes = 0
  for (let i = 0; i < body.length; i++) {
    const { n } = body[i]
    const t = body[i].s.replace(/:::[\w-]+/g, '')
    let m: RegExpExecArray | null
    if ((m = /^direction\s+(TB|TD|BT|LR|RL)$/i.exec(t))) dir = dirOf(m[1])
    else if (/\{\s*$/.test(t) || t === '}') return asText('a state inside a state is not drawn here')
    else if (t === '--') return asText('concurrent states are not drawn here')
    else if ((m = new RegExp(`^state\\s+"([^"]*)"\\s+as\\s+(${SID})$`, 'u').exec(t))) g.node(m[2], labelOf(m[1]))
    else if ((m = new RegExp(`^state\\s+(${SID})(?:\\s*<<(choice|fork|join)>>)?$`, 'u').exec(t))) g.node(m[1], undefined, m[2] === 'choice' ? 'choice' : m[2] ? 'bar' : undefined)
    else if ((m = new RegExp(`^note\\s+(left|right)\\s+of\\s+(${SID})\\s*(?::\\s*(.*))?$`, 'iu').exec(t))) {
      let text = m[3]
      if (text === undefined) {
        const lines: string[] = []
        for (i++; i < body.length && !/^end\s+note$/i.test(body[i].s); i++) lines.push(body[i].s)
        if (i >= body.length) return asText(`the note on line ${n} has no end note`)
        text = lines.join('\n')
      }
      const target = g.node(m[2]).id
      const id = `[note]${++notes}`
      g.node(id, labelOf(text), 'note')
      const left = m[1].toLowerCase() === 'left'
      g.edges.push({ from: left ? id : target, to: left ? target : id, line: 'dotted', head: 'none', tail: 'none', note: true })
    } else if (/^(classDef|class)\s/.test(t) || /^hide empty description$/.test(t)) continue
    else if ((m = TRANSITION.exec(t))) {
      const from = state(m[1], false)
      const to = state(m[2], true)
      const label = m[3]?.trim()
      g.edges.push({ from, to, ...(label ? { label: labelOf(label) } : {}), line: 'solid', head: 'arrow', tail: 'none' })
    } else if ((m = DESCRIPTION.exec(t))) {
      const node = g.node(m[1])
      const text = labelOf(m[2])
      node.label = described.has(node.id) ? `${node.label}\n${text}` : text
      described.add(node.id)
    } else if (new RegExp(`^${SID}$`, 'u').test(t)) g.node(t)
    else return unread(n)
  }
  return { kind: 'state', title, dir, nodes: g.nodes, edges: g.edges }
}

// ---- sequence diagram ---------------------------------------------------

const MESSAGE = /^([^\-<>:\n,;+]+?)\s*(<<-->>|<<->>|-->>|->>|--x|-x|--\)|-\)|-->|->)\s*([+-]?)\s*([^:\n,;+-][^:\n,;]*?)\s*(?::\s?(.*))?$/
const FRAMES = new Set(['loop', 'alt', 'opt', 'par', 'critical', 'break', 'rect'])
const SPLITS: Record<string, string[]> = { alt: ['else'], par: ['and'], critical: ['option'] }

function readSequence(body: Src[], title?: string): Parsed {
  const people: Participant[] = []
  const byId = new Map<string, Participant>()
  const who = (id: string, label?: string, actor = false) => {
    let p = byId.get(id)
    if (!p) {
      p = { id, label: label ?? id, actor }
      byId.set(id, p)
      people.push(p)
    }
    return p.id
  }
  const steps: Step[] = []
  const open: string[] = []
  let count = 0
  let numbered = false
  for (const { n, s: t } of body) {
    let m: RegExpExecArray | null
    const word = /^[A-Za-z]+/.exec(t)?.[0] ?? ''
    if ((m = /^(participant|actor)\s+(.+?)(?:\s+as\s+(.+))?$/.exec(t))) {
      if (/[@{}]/.test(m[2])) return unread(n)
      who(m[2].trim(), m[3] ? labelOf(m[3]) : undefined, m[1] === 'actor')
    } else if ((m = /^title\s*:?\s+(.*)$/.exec(t))) title ??= m[1].trim()
    else if (/^autonumber\b/.test(t)) numbered = true
    else if (/^(activate|deactivate)\s/.test(t)) continue
    else if ((m = /^note\s+(left of|right of|over)\s+([^:]+?)\s*:\s*(.*)$/i.exec(t))) {
      const over = m[2].split(',').map((x) => who(x.trim()))
      const side = m[1].toLowerCase().split(' ')[0] as 'left' | 'right' | 'over'
      if (side !== 'over' && over.length > 1) return unread(n)
      steps.push({ type: 'note', side, over, text: labelOf(m[3]) })
    } else if (FRAMES.has(word) && (t.length === word.length || /\s/.test(t[word.length]))) {
      open.push(word)
      steps.push({ type: 'open', frame: word, label: word === 'rect' ? '' : labelOf(t.slice(word.length)) })
    } else if (open.length && (SPLITS[open.at(-1)!] ?? []).includes(word)) steps.push({ type: 'else', frame: open.at(-1)!, label: labelOf(t.slice(word.length)) })
    else if (t === 'end') {
      const frame = open.pop()
      if (!frame) return unread(n)
      steps.push({ type: 'close', frame })
    } else if (['box', 'create', 'destroy', 'link', 'links', 'properties', 'details'].includes(word)) return asText(`line ${n}: ${word} is not drawn here`)
    else if ((m = MESSAGE.exec(t))) {
      const arrow = m[2]
      const from = who(m[1].trim())
      const to = who(m[4].trim())
      const head: Head = /x$/.test(arrow) ? 'cross' : /\)$/.test(arrow) ? 'open' : />>$/.test(arrow) ? 'arrow' : 'none'
      steps.push({ type: 'message', from, to, text: labelOf(m[5] ?? ''), line: arrow.includes('--') ? 'dotted' : 'solid', head, both: arrow.startsWith('<<'), ...(numbered ? { n: ++count } : {}) })
    } else return unread(n)
  }
  if (open.length) return asText(`a ${open.at(-1)} has no end`)
  return { kind: 'sequence', title, participants: people, steps }
}

// ---- the text alternative -----------------------------------------------

export interface TextAlternative {
  /** The diagram's accessible name: its title or kind, and its counts. */
  name: string
  /** Its nodes and edges in words, for a screen reader. */
  lists: { head: string; items: string[]; ordered?: boolean }[]
}

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`
const flat = (s: string) => s.replace(/\s*\n\s*/g, ' ')

/** The diagram in words: a name with its counts, then its nodes and edges listed. */
export function textAlternative(p: Graph | Sequence): TextAlternative {
  const named = (kind: string) => (p.title ? `${p.title}, ${kind}` : kind.charAt(0).toUpperCase() + kind.slice(1))
  if (p.kind === 'sequence') {
    const label = new Map(p.participants.map((x) => [x.id, flat(x.label)]))
    const messages = p.steps.filter((s) => s.type === 'message').length
    const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)
    const items = p.steps.map((s) => {
      if (s.type === 'message') return `${s.n ? `${s.n}. ` : ''}${label.get(s.from)} to ${label.get(s.to)}${s.text ? `: ${flat(s.text)}` : ''}`
      if (s.type === 'note') return `Note ${s.side === 'over' ? 'over' : `${s.side} of`} ${s.over.map((o) => label.get(o)).join(' and ')}: ${flat(s.text)}`
      if (s.type === 'open') return s.label ? `${cap(s.frame)}, ${s.label}` : cap(s.frame)
      if (s.type === 'else') return s.label ? `${cap(SPLITS[s.frame]?.[0] ?? 'else')}, ${s.label}` : cap(SPLITS[s.frame]?.[0] ?? 'else')
      return `End of ${s.frame}`
    })
    return {
      name: `${named('a sequence diagram')}: ${plural(p.participants.length, 'participant', 'participants')}, ${plural(messages, 'message', 'messages')}`,
      lists: [
        { head: 'Participants', items: p.participants.map((x) => flat(x.label)) },
        { head: 'Messages, in order', items, ordered: true },
      ],
    }
  }
  const label = new Map(p.nodes.map((x) => [x.id, flat(x.label)]))
  const nodes = p.nodes.filter((x) => x.shape !== 'start' && x.shape !== 'end' && x.shape !== 'note')
  const edges = p.edges.filter((e) => !e.note && e.line !== 'none')
  const notes = p.edges.filter((e) => e.note).map((e) => (e.from.startsWith('[note]') ? [e.from, e.to] : [e.to, e.from]))
  const state = p.kind === 'state'
  const lists: TextAlternative['lists'] = [
    { head: state ? 'States' : 'Nodes', items: nodes.map((x) => label.get(x.id)!) },
    { head: state ? 'Transitions' : 'Edges', items: edges.map((e) => `${label.get(e.from)} to ${label.get(e.to)}${e.label ? `: ${flat(e.label)}` : ''}`) },
  ]
  if (notes.length) lists.push({ head: 'Notes', items: notes.map(([note, on]) => `On ${label.get(on)}: ${label.get(note)}`) })
  const counts = state ? `${plural(nodes.length, 'state', 'states')}, ${plural(edges.length, 'transition', 'transitions')}` : `${plural(nodes.length, 'node', 'nodes')}, ${plural(edges.length, 'edge', 'edges')}`
  return { name: `${named(state ? 'a state diagram' : 'a flowchart')}: ${counts}`, lists }
}
