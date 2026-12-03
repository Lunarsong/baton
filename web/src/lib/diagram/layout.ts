// A diagram's layout (BAT-148): a flowchart or state diagram laid out in
// ranks by dagre, a sequence diagram in columns and rows by hand. Sizes come
// from the labels, measured in the page's font where a canvas can measure
// and estimated where it can't. Each text is laid out once per direction:
// the results are kept by the parsed diagram, which parse keeps by text.
import { graphlib, layout } from '@dagrejs/dagre'
import type { Dir, Graph, Head, Line, Sequence, Shape } from './parse'

export interface Pt {
  x: number
  y: number
}
export interface LaidNode {
  id: string
  lines: string[]
  shape: Shape
  x: number
  y: number
  w: number
  h: number
}
export interface LaidEdge {
  line: Line
  head: Head
  tail: Head
  note: boolean
  points: Pt[]
  label?: { lines: string[]; x: number; y: number; w: number; h: number }
}
export interface GraphLayout {
  kind: 'graph'
  dir: Dir
  width: number
  height: number
  nodes: LaidNode[]
  edges: LaidEdge[]
}

/** A node's label, 13 px at 650; an edge's or a note's, 12 px at 400. */
export const NODE_FONT = { size: 13, weight: 650, line: 17 }
export const LABEL_FONT = { size: 12, weight: 400, line: 15 }

let measurer: OffscreenCanvasRenderingContext2D | null | undefined
let family = 'sans-serif'
/** A line's width in the page's font, with a little room for a font still loading. */
export function textWidth(s: string, font: { size: number; weight: number }): number {
  if (measurer === undefined) {
    measurer = typeof OffscreenCanvas === 'function' ? new OffscreenCanvas(1, 1).getContext('2d') : null
    if (typeof document !== 'undefined' && document.body) family = getComputedStyle(document.body).fontFamily || family
  }
  if (measurer) {
    measurer.font = `${font.weight} ${font.size}px ${family}`
    return Math.ceil(measurer.measureText(s).width * 1.05)
  }
  return Math.ceil(s.length * font.size * (font.weight > 500 ? 0.6 : 0.54))
}
const widest = (lines: string[], font: { size: number; weight: number }) => Math.max(0, ...lines.map((l) => textWidth(l, font)))

function nodeSize(shape: Shape, lines: string[], dir: Dir): { w: number; h: number } {
  const across = dir === 'LR' || dir === 'RL'
  if (shape === 'start') return { w: 14, h: 14 }
  if (shape === 'end') return { w: 18, h: 18 }
  if (shape === 'choice') return { w: 26, h: 26 }
  if (shape === 'bar') return across ? { w: 8, h: 56 } : { w: 56, h: 8 }
  if (shape === 'note') return { w: widest(lines, LABEL_FONT) + 20, h: lines.length * LABEL_FONT.line + 14 }
  const tw = widest(lines, NODE_FONT)
  const th = lines.length * NODE_FONT.line
  if (shape === 'diamond') return { w: Math.max(56, Math.round(tw * 1.5 + 24)), h: Math.max(44, th * 2 + 10) }
  if (shape === 'circle') {
    const d = Math.max(44, Math.round(Math.hypot(tw, th) + 12))
    return { w: d, h: d }
  }
  const w = Math.max(40, tw + (shape === 'pill' ? 40 : shape === 'hexagon' ? 44 : 28))
  return { w, h: th + 19 }
}

const laid = new WeakMap<Graph, Map<Dir, GraphLayout>>()

/** The graph laid out in a direction; laid out once per parsed text and direction. */
export function layoutOf(p: Graph, dir: Dir): GraphLayout {
  let byDir = laid.get(p)
  if (!byDir) laid.set(p, (byDir = new Map()))
  let l = byDir.get(dir)
  if (!l) byDir.set(dir, (l = layoutGraph(p, dir)))
  return l
}

/**
 * The layout for the width there is: the author's direction where it fits
 * at three quarters of its size or more (R377), else top to bottom, so a
 * flow drawn left to right keeps its words' size on a phone. Without a
 * width (no layout yet), the author's.
 */
/**
 * The scale a drawing width wide is drawn at in avail pixels (R377): in its
 * author's direction (own), smaller to fit down to three quarters, past
 * which its box scrolls; laid out top to bottom instead because it did not
 * fit, at full size, its box scrolling if it is wider.
 */
export function drawScale(width: number, avail: number, own: boolean): number {
  if (!(avail > 0) || !own) return 1
  return Math.min(1, Math.max(avail / width, 0.75))
}

export function chooseLayout(p: Graph, avail: number): GraphLayout {
  const own = layoutOf(p, p.dir)
  if (!avail || avail >= own.width * 0.75 || (p.dir !== 'LR' && p.dir !== 'RL')) return own
  return layoutOf(p, 'TB')
}

function layoutGraph(p: Graph, dir: Dir): GraphLayout {
  const g = new graphlib.Graph({ multigraph: true })
  g.setGraph({ rankdir: dir, nodesep: 32, ranksep: 44, edgesep: 14, marginx: 8, marginy: 8 })
  g.setDefaultEdgeLabel(() => ({}))
  const lines = new Map(p.nodes.map((n) => [n.id, n.shape === 'choice' || n.shape === 'bar' || n.shape === 'start' || n.shape === 'end' ? [] : n.label.split('\n')]))
  for (const n of p.nodes) {
    const { w, h } = nodeSize(n.shape, lines.get(n.id)!, dir)
    g.setNode(n.id, { width: w, height: h })
  }
  const labels = p.edges.map((e) => (e.label ? e.label.split('\n') : undefined))
  p.edges.forEach((e, i) => {
    const l = labels[i]
    const box = l ? { width: widest(l, LABEL_FONT) + 8, height: l.length * LABEL_FONT.line + 2, labelpos: 'c' as const } : {}
    g.setEdge(e.from, e.to, { ...box, minlen: 1, weight: e.note ? 2 : 1 }, String(i))
  })
  layout(g)
  const nodes: LaidNode[] = p.nodes.map((n) => {
    const v = g.node(n.id)
    return { id: n.id, lines: lines.get(n.id)!, shape: n.shape, x: v.x, y: v.y, w: v.width, h: v.height }
  })
  const at = new Map(nodes.map((n) => [n.id, n]))
  const edges: LaidEdge[] = p.edges.map((e, i) => {
    const d = g.edge({ v: e.from, w: e.to, name: String(i) }) as { points: Pt[]; x?: number; y?: number; width?: number; height?: number }
    const points = d.points.map((q) => ({ x: q.x, y: q.y }))
    clip(points, at.get(e.from)!, true)
    clip(points, at.get(e.to)!, false)
    const l = labels[i]
    return {
      line: e.line,
      head: e.head,
      tail: e.tail,
      note: !!e.note,
      points,
      ...(l && d.x !== undefined ? { label: { lines: l, x: d.x, y: d.y!, w: d.width!, h: d.height! } } : {}),
    }
  })
  const gr = g.graph()
  return { kind: 'graph', dir, width: Math.ceil(gr.width ?? 0), height: Math.ceil(gr.height ?? 0), nodes, edges }
}

/**
 * An edge's end on a round or pointed shape, where dagre ends it on the
 * shape's box: moved in along the edge's last segment to the shape's edge.
 */
function clip(points: Pt[], n: LaidNode, start: boolean) {
  if (points.length < 2) return
  const round = n.shape === 'circle' || n.shape === 'start' || n.shape === 'end'
  const pointed = n.shape === 'diamond' || n.shape === 'choice'
  if (!round && !pointed) return
  const end = start ? 0 : points.length - 1
  const from = points[start ? 1 : points.length - 2]
  const dx = from.x - n.x
  const dy = from.y - n.y
  const len = Math.hypot(dx, dy)
  if (len === 0) return
  const t = round ? n.w / 2 / len : 1 / (Math.abs(dx) / (n.w / 2) + Math.abs(dy) / (n.h / 2))
  if (t >= 1) return
  points[end] = { x: n.x + dx * t, y: n.y + dy * t }
}

// ---- sequence -----------------------------------------------------------

export interface SeqBox {
  id: string
  lines: string[]
  actor: boolean
  x: number
  w: number
}
export type SeqRow =
  | { type: 'message'; x1: number; x2: number; y: number; lines: string[]; line: 'solid' | 'dotted'; head: Head; both: boolean; self: boolean; n?: number }
  | { type: 'note'; x: number; y: number; w: number; h: number; lines: string[] }
  | { type: 'frame'; frame: string; label: string; x: number; y: number; w: number; h: number; splits: { y: number; label: string }[] }
export interface SequenceLayout {
  kind: 'sequence'
  width: number
  height: number
  top: number
  boxes: SeqBox[]
  rows: SeqRow[]
}

const seqLaid = new WeakMap<Sequence, SequenceLayout>()
const BOX_H = 36

/** The sequence laid out: participants across, steps down; once per parsed text. */
export function sequenceLayout(p: Sequence): SequenceLayout {
  let l = seqLaid.get(p)
  if (!l) seqLaid.set(p, (l = layoutSequence(p)))
  return l
}

function layoutSequence(p: Sequence): SequenceLayout {
  const index = new Map(p.participants.map((x, i) => [x.id, i]))
  const boxes: SeqBox[] = p.participants.map((x) => {
    const lines = x.label.split('\n')
    return { id: x.id, lines, actor: x.actor, x: 0, w: Math.max(72, widest(lines, NODE_FONT) + 28) }
  })
  // The columns: each far enough from the last for both boxes, then pushed
  // apart until each message's words fit between its two lifelines.
  const gap = boxes.map((b, i) => (i === 0 ? 0 : (boxes[i - 1].w + b.w) / 2 + 24))
  const needs: { a: number; b: number; d: number }[] = []
  let right = 0
  for (const s of p.steps) {
    if (s.type === 'message') {
      const a = index.get(s.from)!
      const b = index.get(s.to)!
      const w = widest(labelLines(s.text, s.n), LABEL_FONT)
      if (a === b) {
        if (a + 1 < boxes.length) needs.push({ a, b: a + 1, d: w + 48 })
        else right = Math.max(right, w + 48)
      } else needs.push({ a: Math.min(a, b), b: Math.max(a, b), d: w + 32 })
    } else if (s.type === 'note') {
      const w = widest(s.text.split('\n'), LABEL_FONT) + 20
      const i = index.get(s.over[0])!
      if (s.side === 'right' && i + 1 < boxes.length) needs.push({ a: i, b: i + 1, d: w + 28 })
      if (s.side === 'left' && i > 0) needs.push({ a: i - 1, b: i, d: w + 28 })
      if (s.side === 'over' && s.over.length > 1) {
        const ids = s.over.map((o) => index.get(o)!)
        needs.push({ a: Math.min(...ids), b: Math.max(...ids), d: w - 24 })
      }
    }
  }
  const xs: number[] = []
  boxes.forEach((_, i) => (xs[i] = i === 0 ? 0 : xs[i - 1] + gap[i]))
  for (let pass = 0; pass < 4; pass++) {
    let moved = false
    for (const { a, b, d } of needs) {
      const short = d - (xs[b] - xs[a])
      if (short > 0.5) {
        for (let k = b; k < xs.length; k++) xs[k] += short
        moved = true
      }
    }
    if (!moved) break
  }
  boxes.forEach((b, i) => (b.x = xs[i]))

  const rows: SeqRow[] = []
  const frames: { row: SeqRow & { type: 'frame' }; touched: Set<number>; inner: number }[] = []
  let y = BOX_H + 18
  const touch = (...ids: number[]) => frames.forEach((f) => ids.forEach((i) => f.touched.add(i)))
  for (const s of p.steps) {
    if (s.type === 'message') {
      const a = index.get(s.from)!
      const b = index.get(s.to)!
      const lines = labelLines(s.text, s.n)
      const self = a === b
      const lh = lines.length * LABEL_FONT.line
      rows.push({ type: 'message', x1: xs[a], x2: xs[b], y: y + lh + 4, lines, line: s.line, head: s.head, both: s.both, self, ...(s.n ? { n: s.n } : {}) })
      touch(a, b)
      y += lh + (self ? 40 : 22)
    } else if (s.type === 'note') {
      const lines = s.text.split('\n')
      const ids = s.over.map((o) => index.get(o)!)
      const w0 = widest(lines, LABEL_FONT) + 20
      const h = lines.length * LABEL_FONT.line + 12
      const i = ids[0]
      let x: number
      let w = w0
      if (s.side === 'right') x = xs[i] + 10
      else if (s.side === 'left') x = xs[i] - 10 - w0
      else {
        const lo = Math.min(...ids.map((k) => xs[k]))
        const hi = Math.max(...ids.map((k) => xs[k]))
        w = Math.max(w0, hi - lo + 48)
        x = (lo + hi) / 2 - w / 2
      }
      rows.push({ type: 'note', x, y: y + 2, w, h, lines })
      touch(...ids)
      y += h + 14
    } else if (s.type === 'open') {
      const row = { type: 'frame' as const, frame: s.frame, label: s.label, x: 0, y, w: 0, h: 0, splits: [] }
      rows.push(row)
      frames.push({ row, touched: new Set(), inner: 0 })
      y += 30
    } else if (s.type === 'else') {
      frames.at(-1)!.row.splits.push({ y: y + 2, label: s.label })
      y += 30
    } else {
      const f = frames.pop()!
      const ids = f.touched.size ? [...f.touched] : boxes.map((_, i) => i)
      // A frame holding frames is 8 wider on each side for each level inside it.
      const pad = 12 + f.inner * 8
      const lo = Math.min(...ids.map((i) => xs[i] - boxes[i].w / 2)) - pad
      const hi = Math.max(...ids.map((i) => xs[i] + boxes[i].w / 2)) + pad
      f.row.x = lo
      f.row.w = hi - lo
      f.row.h = y + 4 - f.row.y
      frames.forEach((o) => ids.forEach((i) => o.touched.add(i)))
      const parent = frames.at(-1)
      if (parent) parent.inner = Math.max(parent.inner, f.inner + 1)
      y += 16
    }
  }
  // Everything shifted right so nothing starts left of the margin.
  let minX = Math.min(...boxes.map((b) => b.x - b.w / 2))
  let maxX = Math.max(...boxes.map((b) => b.x + b.w / 2), (xs.at(-1) ?? 0) + right)
  for (const r of rows) {
    if (r.type === 'message') maxX = Math.max(maxX, Math.max(r.x1, r.x2) + (r.self ? 40 + widest(r.lines, LABEL_FONT) : 0))
    else {
      minX = Math.min(minX, r.x)
      maxX = Math.max(maxX, r.x + r.w)
    }
  }
  const shift = 8 - minX
  for (const b of boxes) b.x += shift
  for (const r of rows) {
    if (r.type === 'message') {
      r.x1 += shift
      r.x2 += shift
    } else r.x += shift
  }
  return { kind: 'sequence', width: Math.ceil(maxX - minX + 16), height: Math.ceil(y + 8), top: BOX_H, boxes, rows }
}

function labelLines(text: string, n?: number): string[] {
  const lines = (text || ' ').split('\n')
  if (n) lines[0] = `${n}. ${lines[0]}`
  return lines
}
