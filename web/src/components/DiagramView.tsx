// A diagram drawn from a mermaid block's text (BAT-148), the lazy chunk
// components/Diagram loads: the parse, the layout (dagre) and the drawing.
// Drawn as SVG with the house classes and presentation attributes only, so
// it passes the page's CSP and takes the theme's colours; under it "Diagram
// from text · Show the text", which shows the block it was drawn from. Its
// accessible name gives its title, kind and counts, and its nodes and edges
// follow as lists for a screen reader. Text it does not draw is shown as the
// code block it is, with the reason.
import { Fragment, useId, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { chooseLayout, drawScale, LABEL_FONT, NODE_FONT, sequenceLayout, textWidth, type GraphLayout, type LaidNode, type Pt, type SequenceLayout } from '../lib/diagram/layout'
import { parseDiagram, textAlternative, type Graph, type Head, type Sequence } from '../lib/diagram/parse'
import md from './Markdown.module.css'
import s from './DiagramView.module.css'

export default function DiagramView({ source }: { source: string }) {
  const parsed = parseDiagram(source)
  if (parsed.kind === 'text') return <AsText source={source} reason={parsed.reason} />
  return <Drawn parsed={parsed} source={source} />
}

/** The block as the code block it is, with why it isn't drawn. */
export function AsText({ source, reason }: { source: string; reason: string }) {
  return (
    <div data-testid="diagram-as-text">
      <Code text={source} name="A diagram’s text, shown as text" />
      <p className={md.diagramNote} data-testid="diagram-note">
        Shown as text: {reason}
      </p>
    </div>
  )
}

/**
 * A code block; one that scrolls sideways takes focus, named, so the
 * keyboard scrolls it, as the house Markdown's do (R1-41, R3-52).
 */
function Code({ text, name }: { text: string; name: string }) {
  const ref = useRef<HTMLPreElement>(null)
  const [scrolls, setScrolls] = useState(false)
  useLayoutEffect(() => {
    const p = ref.current
    if (!p) return
    const read = () => setScrolls(p.scrollWidth > p.clientWidth + 1)
    read()
    if (typeof ResizeObserver === 'undefined') return
    const watch = new ResizeObserver(read)
    watch.observe(p)
    return () => watch.disconnect()
  }, [])
  return (
    <pre ref={ref} {...(scrolls ? { tabIndex: 0, role: 'region', 'aria-label': name } : {})}>
      <code>{text}</code>
    </pre>
  )
}

/** The wrap's padding and border across, which the drawing doesn't get. */
const WRAP_X = 26

function Drawn({ parsed, source }: { parsed: Graph | Sequence; source: string }) {
  const fig = useRef<HTMLElement>(null)
  const [avail, setAvail] = useState(0)
  const [open, setOpen] = useState(false)
  const id = useId()
  useLayoutEffect(() => {
    const f = fig.current
    if (!f) return
    const read = () => setAvail(Math.max(0, f.clientWidth - WRAP_X))
    read()
    if (typeof ResizeObserver === 'undefined') return
    const watch = new ResizeObserver(read)
    watch.observe(f)
    return () => watch.disconnect()
  }, [])
  const alt = textAlternative(parsed)
  const laid = parsed.kind === 'sequence' ? sequenceLayout(parsed) : chooseLayout(parsed, avail)
  // At most its own size; in its author's direction smaller to fit down to
  // three quarters, then it scrolls sideways; switched to top to bottom, at
  // full size (R377).
  const scale = drawScale(laid.width, avail, laid.kind !== 'graph' || parsed.kind === 'sequence' || laid.dir === parsed.dir)
  const w = Math.round(laid.width * scale)
  const h = Math.round(laid.height * scale)
  const scrolls = avail > 0 && w > avail + 1
  const block = '```mermaid\n' + source + (source.endsWith('\n') ? '' : '\n') + '```'
  return (
    <figure ref={fig} className={s.figure} data-testid="diagram-figure" data-dir={laid.kind === 'graph' ? laid.dir : undefined}>
      <div className={s.wrap} {...(scrolls ? { tabIndex: 0, role: 'region', 'aria-label': `${alt.name}, scrolls sideways` } : {})}>
        <svg className={s.svg} role="img" aria-label={alt.name} width={w} height={h} viewBox={`0 0 ${laid.width} ${laid.height}`}>
          {laid.kind === 'graph' ? <GraphSvg l={laid} state={parsed.kind === 'state'} /> : <SequenceSvg l={laid} />}
        </svg>
      </div>
      <figcaption className={s.caption}>
        {parsed.title && <span>{parsed.title}</span>}
        <span className={s.from}>
          Diagram from text ·{' '}
          <button type="button" className={s.link} aria-expanded={open} aria-controls={id} onClick={() => setOpen(!open)}>
            {open ? 'Hide the text' : 'Show the text'}
          </button>
        </span>
      </figcaption>
      <div className="sr-only">
        {alt.lists.map((l) => (
          <Fragment key={l.head}>
            <p>{l.head}</p>
            {l.ordered ? <ol>{items(l.items)}</ol> : <ul>{items(l.items)}</ul>}
          </Fragment>
        ))}
      </div>
      <div id={id} className={s.text}>
        {open && <Code text={block} name={`${parsed.title ?? 'The diagram'}, its text`} />}
      </div>
    </figure>
  )
}

const items = (xs: string[]) => xs.map((x, i) => <li key={i}>{x}</li>)
const n1 = (n: number) => Math.round(n * 10) / 10
const pt = (p: Pt) => `${n1(p.x)} ${n1(p.y)}`

/** A polyline with its corners rounded. */
function rounded(points: Pt[], r = 10): string {
  let d = `M${pt(points[0])}`
  for (let i = 1; i < points.length - 1; i++) {
    const [a, p, b] = [points[i - 1], points[i], points[i + 1]]
    const la = Math.hypot(p.x - a.x, p.y - a.y)
    const lb = Math.hypot(b.x - p.x, b.y - p.y)
    if (la < 0.5 || lb < 0.5) continue
    const k = Math.min(r, la / 2, lb / 2)
    d += ` L${pt({ x: p.x + ((a.x - p.x) * k) / la, y: p.y + ((a.y - p.y) * k) / la })} Q${pt(p)} ${pt({ x: p.x + ((b.x - p.x) * k) / lb, y: p.y + ((b.y - p.y) * k) / lb })}`
  }
  return `${d} L${pt(points[points.length - 1])}`
}

/** An end's mark at tip, pointing away from `from`, and where the line should stop for it. */
function mark(tip: Pt, from: Pt, head: Head): { stop: Pt; el: ReactNode } {
  const len = Math.hypot(tip.x - from.x, tip.y - from.y) || 1
  const u = { x: (tip.x - from.x) / len, y: (tip.y - from.y) / len }
  const v = { x: -u.y, y: u.x }
  const at = (back: number, side = 0) => ({ x: tip.x - u.x * back + v.x * side, y: tip.y - u.y * back + v.y * side })
  if (head === 'arrow') return { stop: at(7), el: <path className={s.head} d={`M${pt(tip)} L${pt(at(8, 4))} L${pt(at(8, -4))}Z`} /> }
  if (head === 'open') return { stop: at(1), el: <path className={s.openHead} d={`M${pt(at(8, 4.5))} L${pt(tip)} L${pt(at(8, -4.5))}`} /> }
  if (head === 'cross') return { stop: tip, el: <path className={s.openHead} d={`M${pt(at(0, 4))} L${pt(at(8, -4))} M${pt(at(0, -4))} L${pt(at(8, 4))}`} /> }
  if (head === 'circle') {
    const c = at(4)
    return { stop: at(8), el: <circle className={s.dot} cx={n1(c.x)} cy={n1(c.y)} r={4} /> }
  }
  return { stop: tip, el: null }
}

/** Lines of text centred on (x, y). */
function Lines({ x, y, lines, lh, anchor = 'middle' }: { x: number; y: number; lines: string[]; lh: number; anchor?: 'middle' | 'start' }) {
  return (
    <text x={n1(x)} y={n1(y)} textAnchor={anchor} dominantBaseline="central">
      {lines.map((l, i) => (
        <tspan key={i} x={n1(x)} dy={i === 0 ? n1((-(lines.length - 1) * lh) / 2) : lh}>
          {l}
        </tspan>
      ))}
    </text>
  )
}

function GraphSvg({ l, state }: { l: GraphLayout; state: boolean }) {
  return (
    <>
      {l.edges.map((e, i) => {
        if (e.line === 'none' || e.points.length < 2) return null
        const pts = e.points.slice()
        if (e.note) return <path key={i} className={s.noteLink} data-note-link="" d={rounded(pts)} />
        const end = mark(pts[pts.length - 1], pts[pts.length - 2], e.head)
        const start = mark(pts[0], pts[1], e.tail)
        pts[pts.length - 1] = end.stop
        pts[0] = start.stop
        return (
          <g key={i} className={e.line === 'dotted' ? s.dotted : e.line === 'thick' ? s.thick : undefined} data-edge={e.line}>
            <path className={s.line} d={rounded(pts)} />
            {end.el}
            {start.el}
          </g>
        )
      })}
      {l.nodes.map((n) => (
        <NodeSvg key={n.id} n={n} state={state} />
      ))}
      {l.edges.map((e, i) =>
        e.label && e.line !== 'none' ? (
          <g key={i} className={s.label} data-edge-label="">
            <rect x={n1(e.label.x - e.label.w / 2)} y={n1(e.label.y - e.label.h / 2)} width={n1(e.label.w)} height={n1(e.label.h)} rx={3} />
            <Lines x={e.label.x} y={e.label.y} lines={e.label.lines} lh={LABEL_FONT.line} />
          </g>
        ) : null,
      )}
    </>
  )
}

function NodeSvg({ n, state }: { n: LaidNode; state: boolean }) {
  const { x, y, w, h } = n
  const [l, t, r, b] = [x - w / 2, y - h / 2, x + w / 2, y + h / 2]
  if (n.shape === 'start') return <circle className={s.start} data-start="" cx={n1(x)} cy={n1(y)} r={7} />
  if (n.shape === 'end')
    return (
      <g data-end="">
        <circle className={s.endRing} cx={n1(x)} cy={n1(y)} r={8} />
        <circle className={s.start} cx={n1(x)} cy={n1(y)} r={4.5} />
      </g>
    )
  if (n.shape === 'bar') return <rect className={s.bar} data-node="bar" x={n1(l)} y={n1(t)} width={n1(w)} height={n1(h)} rx={2} />
  if (n.shape === 'note')
    return (
      <g className={s.note} data-note="">
        <rect x={n1(l)} y={n1(t)} width={n1(w)} height={n1(h)} rx={2} />
        <Lines x={x} y={y} lines={n.lines} lh={LABEL_FONT.line} />
      </g>
    )
  const poly = (ps: [number, number][]) => <polygon points={ps.map(([px, py]) => `${n1(px)},${n1(py)}`).join(' ')} />
  let shape: ReactNode
  if (n.shape === 'diamond' || n.shape === 'choice')
    shape = poly([
      [x, t],
      [r, y],
      [x, b],
      [l, y],
    ])
  else if (n.shape === 'hexagon') {
    const i = Math.min(14, w / 4)
    shape = poly([
      [l, y],
      [l + i, t],
      [r - i, t],
      [r, y],
      [r - i, b],
      [l + i, b],
    ])
  } else if (n.shape === 'circle') shape = <circle cx={n1(x)} cy={n1(y)} r={n1(w / 2)} />
  else shape = <rect x={n1(l)} y={n1(t)} width={n1(w)} height={n1(h)} rx={n.shape === 'pill' ? n1(h / 2) : n.shape === 'round' || state ? 8 : 3} />
  return (
    <g className={s.node} data-node={n.shape}>
      {shape}
      {n.lines.length > 0 && <Lines x={x} y={y} lines={n.lines} lh={NODE_FONT.line} />}
    </g>
  )
}

const FRAME_FONT = { size: 12, weight: 650 }

function SequenceSvg({ l }: { l: SequenceLayout }) {
  const lh = LABEL_FONT.line
  return (
    <>
      {l.rows.map((r, i) =>
        r.type === 'frame' ? (
          <g key={i} className={s.frame} data-frame={r.frame}>
            <rect className={s.frameBox} x={n1(r.x)} y={n1(r.y)} width={n1(r.w)} height={n1(r.h)} />
            <path className={s.tab} d={`M${n1(r.x)} ${n1(r.y)} h${textWidth(r.frame, FRAME_FONT) + 16} v14 l-6 6 H${n1(r.x)} Z`} />
            <text className={s.keyword} x={n1(r.x + 8)} y={n1(r.y + 10)} dominantBaseline="central">
              {r.frame}
            </text>
            {r.label && (
              <text x={n1(r.x + textWidth(r.frame, FRAME_FONT) + 26)} y={n1(r.y + 10)} dominantBaseline="central">
                [{r.label}]
              </text>
            )}
            {r.splits.map((sp, k) => (
              <g key={k}>
                <line className={s.split} x1={n1(r.x)} x2={n1(r.x + r.w)} y1={n1(sp.y)} y2={n1(sp.y)} />
                {sp.label && (
                  <text x={n1(r.x + 8)} y={n1(sp.y + 11)} dominantBaseline="central">
                    [{sp.label}]
                  </text>
                )}
              </g>
            ))}
          </g>
        ) : null,
      )}
      {l.boxes.map((b) => (
        <line key={b.id} className={s.lifeline} data-lifeline="" x1={n1(b.x)} x2={n1(b.x)} y1={l.top} y2={l.height - 6} />
      ))}
      {l.boxes.map((b) => (
        <g key={b.id} className={s.node} data-participant="">
          <rect x={n1(b.x - b.w / 2)} y={0} width={n1(b.w)} height={l.top} rx={b.actor ? l.top / 2 : 3} />
          <Lines x={b.x} y={l.top / 2} lines={b.lines} lh={NODE_FONT.line} />
        </g>
      ))}
      {l.rows.map((r, i) => {
        if (r.type === 'note')
          return (
            <g key={i} className={s.note} data-note="">
              <rect x={n1(r.x)} y={n1(r.y)} width={n1(r.w)} height={n1(r.h)} rx={2} />
              <Lines x={r.x + r.w / 2} y={r.y + r.h / 2} lines={r.lines} lh={lh} />
            </g>
          )
        if (r.type !== 'message') return null
        const cls = r.line === 'dotted' ? `${s.message} ${s.dotted}` : s.message
        if (r.self) {
          const tip = { x: r.x1 + 1, y: r.y + 18 }
          const end = mark(tip, { x: r.x1 + 30, y: r.y + 18 }, r.head)
          return (
            <g key={i} className={cls} data-message={r.line}>
              <Lines x={r.x1 + 8} y={r.y - 4 - (r.lines.length * lh) / 2} lines={r.lines} lh={lh} anchor="start" />
              <path className={s.line} d={`M${n1(r.x1)} ${n1(r.y)} H${n1(r.x1 + 30)} V${n1(r.y + 18)} H${n1(end.stop.x)}`} />
              {end.el}
            </g>
          )
        }
        const dir = r.x2 > r.x1 ? 1 : -1
        const a = { x: r.x1, y: r.y }
        const b = { x: r.x2 - dir, y: r.y }
        const end = mark(b, a, r.head)
        const start = r.both ? mark({ x: r.x1 + dir, y: r.y }, b, r.head) : { stop: a, el: null }
        return (
          <g key={i} className={cls} data-message={r.line}>
            <Lines x={(r.x1 + r.x2) / 2} y={r.y - 4 - (r.lines.length * lh) / 2} lines={r.lines} lh={lh} />
            <line className={s.line} x1={n1(start.stop.x)} y1={n1(r.y)} x2={n1(end.stop.x)} y2={n1(r.y)} />
            {end.el}
            {start.el}
          </g>
        )
      })}
    </>
  )
}
