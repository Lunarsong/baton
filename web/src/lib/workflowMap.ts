// The editor's map (workflow-editor.html, its script): the moves between the
// board's columns as arrows. Side by side, a move to a later column arcs
// above the columns and one to an earlier column arcs below; a rule several
// states share is one rail under them, named at its target in words.
// Stacked (on a phone), the later moves run down the right and the rest
// down the left. Pure: the page measures the columns, this draws.
import type { Config } from '../api/types'

/** A column's box in the lane's own coordinates, and its place in order. */
export interface Box {
  l: number
  r: number
  t: number
  b: number
  i: number
}

/** One move or shared rule: from one state (an arrow) or several (a rail). */
export interface MapMove {
  from: string[]
  to: string
  /** Human only: dashed, with a lock. */
  ho?: boolean
  /** Added by the draft: the text's colour. */
  add?: boolean
  /** Removed by the draft: dotted and faint. */
  gone?: boolean
}

export interface Drawing {
  paths: { d: string; cls: string }[]
  heads: { d: string; cls: string }[]
  locks: { x: number; y: number; on: boolean }[]
  texts: { x: number; y: number; anchor: 'start' | 'end'; rot?: number; text: string }[]
}

const key = (from: readonly string[], to: string) => `${[...from].sort().join(',')}>${to}`

/**
 * The map's moves: the draft's, each marked added when the stored workflow
 * did not have it, and the stored moves the draft dropped, marked gone. A
 * move into or out of a removed state stays, gone, while its column shows.
 */
export function mapMoves(stored: Config, draft: Config): MapMove[] {
  const before = new Map((stored.workflow.transitions ?? []).map((e) => [key(e.from ?? [], e.to), e]))
  const allowedBefore = (f: string, t: string) => (stored.workflow.transitions ?? []).some((e) => e.to === t && (e.from ?? []).includes(f))
  const allowedNow = (f: string, t: string) => (draft.workflow.transitions ?? []).some((e) => e.to === t && (e.from ?? []).includes(f))
  const out: MapMove[] = []
  for (const e of draft.workflow.transitions ?? []) {
    const from = e.from ?? []
    if (!from.length) continue
    const ho = !!e.guards?.human_only
    if (from.length > 1) out.push({ from, to: e.to, ho, add: !before.has(key(from, e.to)) && from.every((f) => !allowedBefore(f, e.to)) })
    else out.push({ from, to: e.to, ho, add: !allowedBefore(from[0], e.to) })
  }
  for (const e of stored.workflow.transitions ?? []) {
    for (const f of e.from ?? []) if (!allowedNow(f, e.to)) out.push({ from: [f], to: e.to, ho: !!e.guards?.human_only, gone: true })
  }
  return out
}

const HEADS = { down: [[-4.5, -8], [4.5, -8]], up: [[-4.5, 8], [4.5, 8]], left: [[8, -4.5], [8, 4.5]], right: [[-8, -4.5], [-8, 4.5]] } as const

/** The arrows for measured columns: the mock's script, as data. */
export function mapLayout(box: Record<string, Box>, moves: readonly MapMove[], sel: string, stacked: boolean, nameOf: (key: string) => string, width = Infinity): Drawing {
  const out: Drawing = { paths: [], heads: [], locks: [], texts: [] }
  const path = (d: string, cls: string) => out.paths.push({ d, cls: `wf-p ${cls}`.trim() })
  const head = (x: number, y: number, dir: keyof typeof HEADS, cls: string) => {
    const p = HEADS[dir]
    out.heads.push({ d: `M${x},${y} L${x + p[0][0]},${y + p[0][1]} L${x + p[1][0]},${y + p[1][1]}Z`, cls: `wf-h ${cls}`.trim() })
  }
  const lock = (x: number, y: number, on: string) => out.locks.push({ x, y, on: !!on })
  const flags = (m: MapMove) => `${m.ho ? 'ho ' : ''}${m.add ? 'add ' : ''}${m.gone ? 'gone ' : ''}`
  let depth = 0
  const rails = moves.filter((m) => box[m.to] && m.from.length > 1)
  const reach = (span: number) => 12 + 9 * (span - 1)
  // Stacked, the back moves and the rails share the gutter left of the
  // steps: each rail clears only the back moves whose rows it spans, and a
  // back move deeper than the gutter leaves room for is drawn flatter, the
  // deeper ones still deeper, so it never runs wider than the gutter. A long
  // move forward is drawn flatter in the same way, inside the right gutter.
  const backs: { lo: number; hi: number; h: number }[] = []
  let flat = (h: number) => h
  let flatFwd = (h: number) => h
  const squeeze = (deepest: number, cap: number) => (h: number) => (deepest > cap ? 12 + ((h - 12) * (cap - 12)) / (deepest - 12) : h)
  if (stacked) {
    const right = Math.max(12, (width - Math.max(...Object.values(box).map((b) => b.r)) - 10) / 0.75)
    flatFwd = squeeze(Math.max(12, ...moves.map((m) => (m.from.length === 1 && box[m.to] && box[m.from[0]] && box[m.from[0]].i < box[m.to].i ? reach(box[m.to].i - box[m.from[0]].i) : 0))), right)
    const room = Math.min(...Object.values(box).map((b) => b.l))
    const cap = Math.max(12, rails.length ? room - 26 - 14 * (rails.length - 1) : (room - 10) / 0.75)
    const deepest = Math.max(12, ...moves.map((m) => (m.from.length === 1 && box[m.to] && box[m.from[0]] && box[m.from[0]].i > box[m.to].i ? reach(box[m.from[0]].i - box[m.to].i) : 0)))
    if (deepest > cap) flat = (h) => 12 + ((h - 12) * (cap - 12)) / (deepest - 12)
  }
  for (const m of moves) {
    const T = box[m.to]
    if (!T || m.from.length > 1) continue
    const F = box[m.from[0]]
    if (!F) continue
    const on = m.from[0] === sel ? 'on ' : ''
    const span = Math.abs(T.i - F.i)
    let h = reach(span)
    const c = flags(m) + on
    if (!stacked) {
      if (T.i > F.i) {
        const x1 = (F.l + F.r) / 2 + 12, x2 = (T.l + T.r) / 2 - 12, y1 = F.t
        h = Math.min(h + 8, y1 - 6)
        path(`M${x1},${y1} C${x1},${y1 - h} ${x2},${y1 - h} ${x2},${y1 - 6}`, c)
        head(x2, y1 - 1, 'down', c)
        if (m.ho) lock((x1 + x2) / 2, y1 - h * 0.75, on)
      } else {
        const x1 = (F.l + F.r) / 2 - 12, x2 = (T.l + T.r) / 2 + 12, y1 = F.b
        depth = Math.max(depth, h)
        path(`M${x1},${y1} C${x1},${y1 + h} ${x2},${y1 + h} ${x2},${y1 + 6}`, c)
        head(x2, y1 + 1, 'up', c)
        if (m.ho) lock((x1 + x2) / 2, y1 + h * 0.75, on)
      }
    } else if (T.i > F.i) {
      const y1 = (F.t + F.b) / 2 + 6, y2 = (T.t + T.b) / 2 - 6, x1 = F.r
      h = flatFwd(h)
      path(`M${x1},${y1} C${x1 + h},${y1} ${x1 + h},${y2} ${x1 + 6},${y2}`, c)
      head(x1 + 1, y2, 'left', c)
      if (m.ho) lock(x1 + h * 0.75, (y1 + y2) / 2, on)
    } else {
      const y1 = (F.t + F.b) / 2 - 6, y2 = (T.t + T.b) / 2 + 6, x1 = F.l
      h = flat(h)
      backs.push({ lo: T.i, hi: F.i, h })
      path(`M${x1},${y1} C${x1 - h},${y1} ${x1 - h},${y2} ${x1 - 6},${y2}`, c)
      head(x1 - 1, y2, 'right', c)
      if (m.ho) lock(x1 - h * 0.75, (y1 + y2) / 2, on)
    }
  }
  const label = (r: MapMove, x: number, y: number, anchor: 'start' | 'end', rot?: number) => {
    const n = r.from.length, name = nameOf(r.to)
    out.texts.push({ x, y, anchor, rot, text: stacked ? `${n} into ${name}` : `${n} moves into ${name}${r.ho ? ' · human only' : ''}` })
  }
  rails.forEach((r, k) => {
    const T = box[r.to]
    const srcs = r.from.map((s) => box[s]).filter(Boolean)
    if (!srcs.length) return
    const on = r.from.includes(sel) ? 'on ' : ''
    const cls = flags(r)
    if (!stacked) {
      const bot = Math.max(...srcs.map((s) => s.b), T.b), y = bot + Math.max(depth, 8) + 12 + 24 * k, tx = (T.l + T.r) / 2
      const xs = srcs.map((s) => (s.l + s.r) / 2), lo = Math.min(...xs, tx), hi = Math.max(...xs, tx)
      xs.forEach((x, j) => path(`M${x},${srcs[j].b} V${y}`, cls))
      path(`M${lo},${y} H${hi}`, cls)
      path(`M${tx},${y} V${T.b + 6}`, cls)
      head(tx, T.b + 1, 'up', cls)
      if (on) {
        const sx = (box[sel].l + box[sel].r) / 2
        path(`M${sx},${box[sel].b} V${y} H${tx} V${T.b + 6}`, cls + on)
        head(tx, T.b + 1, 'up', cls + on)
      }
      const before = xs[xs.length - 1] < tx
      if (r.ho) lock(tx + (before ? -22 : 22), y, on)
      if (before) label(r, tx - 34, y + 14, 'end')
      else label(r, tx + 34, y + 14, 'start')
    } else {
      const rows = [...srcs.map((s) => s.i), T.i], top = Math.min(...rows), end = Math.max(...rows)
      const crossed = Math.max(8, ...backs.filter((c) => c.lo <= end && c.hi >= top).map((c) => c.h))
      const left = Math.min(...srcs.map((s) => s.l), T.l), x = left - crossed - 12 - 14 * k, ty = (T.t + T.b) / 2
      const ys = srcs.map((s) => (s.t + s.b) / 2), lo = Math.min(...ys, ty), hi = Math.max(...ys, ty)
      ys.forEach((yy, j) => path(`M${srcs[j].l},${yy} H${x}`, cls))
      path(`M${x},${lo} V${hi}`, cls)
      path(`M${x},${ty} H${T.l - 6}`, cls)
      head(T.l - 1, ty, 'right', cls)
      if (on) {
        const sy = (box[sel].t + box[sel].b) / 2
        path(`M${box[sel].l},${sy} H${x} V${ty} H${T.l - 6}`, cls + on)
        head(T.l - 1, ty, 'right', cls + on)
      }
      const before = ys[ys.length - 1] < ty
      if (r.ho) lock(x, ty + (before ? -22 : 22), on)
      if (before) label(r, x - 3, ty - 34, 'start', -90)
      else label(r, x - 3, ty + 34, 'end', -90)
    }
  })
  return out
}
