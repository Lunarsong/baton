// ImageViewer: one viewer for every picture (R473; design-work bat9 ask 3,
// B): an attachment on a ticket, a look's or an option's picture, a picture
// in a context, an entry or an answer. It fills the whole window.
//
// - A bar over the top: the picture's name, its set and place ("PA-D1's
//   pictures · 1 of 2"), its size, who attached it and Open in a new tab;
//   then Fit (the whole picture on the screen), Width (the picture's width
//   on the screen, read by moving down it) and 100% (a pixel a pixel), −,
//   the zoom and +, and ✕ Esc, its one close.
// - Drag, or scroll once it is bigger than the screen, to move; scroll
//   while it fits, Ctrl or ⌘ with scroll, + and − or a double click to
//   zoom. On a phone, drag, pinch or double-tap. A small map of the whole
//   picture shows where the screen is while it is bigger than the screen,
//   and moves there when pressed.
// - ‹ and › at the sides (‹ Previous and Next › under it on a phone), and
//   ← and →, step through the set; on a decision the set is all its
//   pictures in the card's order. ↑ ↓, Page Up, Page Down, Home and End
//   move along a tall picture. Esc closes, and the focus goes back to the
//   thumbnail or chip of the picture showing.
// - A picture's callouts: numbered pins on it, their text in a list.
// - It holds no answer and no move: no option, Choose, Send or Move
//   (ui_picture_never_answers); a decision's says how to answer. Compare
//   is the one other thing it opens.
//
// Props:
//
//   pictures    Picture[]                the set, in order
//   index       number                   the one it opens at
//   setName     (p, i, n) => string      where it is: "PA-9's pictures · 2 of 4"
//   title       (p) => ReactNode         the heading: a file's name or a caption
//   detail      (p) => ReactNode         after the place: "1280 × 800 · 184 KB"
//                                        (its size when absent)
//   note        (p) => ReactNode         after that: who attached it
//   instruction ReactNode                the line at the foot ("To answer, close
//                                        this and choose on the card.")
//   marks       (p) => Mark[]            a picture's callouts: numbered pins on it
//                                        and "Callouts · n" listed over the stage
//   onCompare   (index) => void          shows Compare, opening it with this picture
//   backLabel   string                   what closing goes back to: "PA-9"
//   onClose     (index) => void          closes; the index showing then
//   testId
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type MouseEvent as RMouseEvent, type PointerEvent as RPointerEvent, type ReactNode } from 'react'
import { ChevronLeft, Chevron, Clock, Close, Eraser, ImageIcon } from '../icons'
import { pixelsText } from '../lib/attachments'
import { usePictures } from '../lib/previews'
import { cx } from '../lib/cx'
import { usePhone } from '../lib/hooks'
import s from './ImageViewer.module.css'
import v from './ImageViewer.screen.module.css'
import { Callouts, type Mark } from './Pins'
import pinCss from './Pins.module.css'
import { canOpen, offWords, type Picture } from './Thumbnail'

export type Ground = 'light' | 'dark' | 'check'

export const GROUNDS = [
  { id: 'light', label: 'Light' },
  { id: 'dark', label: 'Dark' },
  { id: 'check', label: 'Checkered' },
]

export function groundClass(g: Ground): string | undefined {
  return g === 'dark' ? s.bgDark : g === 'check' ? s.bgCheck : undefined
}

export interface ImageViewerProps {
  pictures: readonly Picture[]
  index: number
  setName: (p: Picture, i: number, n: number) => string
  title?: (p: Picture) => ReactNode
  detail?: (p: Picture) => ReactNode
  note?: (p: Picture) => ReactNode
  instruction?: ReactNode
  marks?: (p: Picture) => readonly Mark[] | undefined
  onCompare?: (index: number) => void
  backLabel: string
  onClose: (index: number) => void
  testId?: string
}

/** Focuses the thumbnail that shows a picture, outside any dialog: where the viewer goes back to. */
export function focusPicture(key: string | undefined, fallback?: HTMLElement | null) {
  const sel = key ? `[data-picture="${CSS?.escape ? CSS.escape(key) : key}"]` : ''
  const el = sel ? [...document.querySelectorAll<HTMLElement>(sel)].find((e) => !e.closest('dialog') && !e.hidden && (e.tagName === 'BUTTON' || e.tagName === 'A')) : undefined
  ;(el ?? fallback)?.focus({ preventScroll: false })
}

/** A native modal dialog, open while mounted; Esc calls onCancel. */
export function useModal(onCancel: () => void) {
  const ref = useRef<HTMLDialogElement>(null)
  const cancel = useRef(onCancel)
  cancel.current = onCancel
  useEffect(() => {
    const d = ref.current
    if (!d) return
    if (typeof d.showModal === 'function' && !d.open) d.showModal()
    else d.setAttribute('open', '')
    const onEsc = (e: Event) => {
      e.preventDefault()
      cancel.current()
    }
    d.addEventListener('cancel', onEsc)
    return () => {
      d.removeEventListener('cancel', onEsc)
      if (d.open && typeof d.close === 'function') d.close()
    }
  }, [])
  return ref
}

/** How the picture is sized: to the screen, to its width, a pixel a pixel, or as zoomed. */
export type ViewMode = 'fit' | 'width' | 'actual' | 'free'
type Mode = Exclude<ViewMode, 'free'>

/** The part of the window the picture is laid in: under the bar, over a phone's foot, inside the arrows. */
export interface Area {
  left: number
  top: number
  width: number
  height: number
}

/** A picture's place: its top left and its scale. */
export interface View {
  x: number
  y: number
  scale: number
}

export const MIN_SCALE = 0.02
export const MAX_SCALE = 8
const STEP = 1.25

/** The scale a mode gives a picture of w × h in the area: Fit never enlarges. */
export function modeScale(mode: Mode, w: number, h: number, a: Area): number {
  if (mode === 'actual' || w <= 0 || h <= 0) return 1
  if (mode === 'width') return a.width / w
  return Math.min(1, a.width / w, Math.max(1, a.height - 16) / h)
}

/** Keeps a picture on the screen: centred on an axis it fits, its edges at the area's on one it overflows. */
export function clampView(view: View, w: number, h: number, a: Area): View {
  const pw = w * view.scale
  const ph = h * view.scale
  const x = pw <= a.width ? a.left + (a.width - pw) / 2 : Math.min(a.left, Math.max(a.left + a.width - pw, view.x))
  const y = ph <= a.height ? a.top + (a.height - ph) / 2 : Math.min(a.top, Math.max(a.top + a.height - ph, view.y))
  return { x, y, scale: view.scale }
}

/** A mode's view: Width starts at the picture's top; the others are centred. */
export function modeView(mode: Mode, w: number, h: number, a: Area): View {
  return clampView({ x: a.left, y: a.top, scale: modeScale(mode, w, h, a) }, w, h, a)
}

/** Zooms to scale, keeping the picture's point under (px, py) where it is. */
export function zoomAt(view: View, scale: number, px: number, py: number, w: number, h: number, a: Area): View {
  const ns = Math.min(MAX_SCALE, Math.max(MIN_SCALE, scale))
  const k = ns / view.scale
  return clampView({ x: px - (px - view.x) * k, y: py - (py - view.y) * k, scale: ns }, w, h, a)
}

/** The map's frame: the part of the picture the area shows, in percent of the picture. */
export function mapFrame(view: View, w: number, h: number, a: Area) {
  const pw = w * view.scale
  const ph = h * view.scale
  const pct = (n: number) => Math.round(Math.min(100, Math.max(0, n)) * 10) / 10
  const left = pct(((a.left - view.x) / pw) * 100)
  const top = pct(((a.top - view.y) / ph) * 100)
  return { left, top, width: pct(Math.min(100 - left, (a.width / pw) * 100)), height: pct(Math.min(100 - top, (a.height / ph) * 100)) }
}

export function ImageViewer({ pictures: read, index, setName, title, detail, note, instruction, marks, onCompare, backLabel, onClose, testId }: ImageViewerProps) {
  const phone = usePhone()
  const pictures = usePictures(read)
  const n = pictures.length
  const [at, setAt] = useState(Math.min(Math.max(0, index), Math.max(0, n - 1)))
  const opener = useRef<HTMLElement | null>(typeof document !== 'undefined' ? (document.activeElement as HTMLElement | null) : null)
  const p = pictures[at]
  const start = useRef(at)
  const close = () => {
    onClose(at)
    const key = p?.id ?? p?.key
    // Once the dialog is gone: back on what opened it while its picture
    // shows, else on the thumbnail of the picture showing.
    const o = opener.current
    const back = at === start.current && o && o !== document.body && o.isConnected && !o.closest('[hidden]') ? o : undefined
    queueMicrotask(() => (back ? back.focus({ preventScroll: false }) : focusPicture(key, opener.current)))
  }
  const ref = useModal(close)
  const stage = useRef<HTMLDivElement>(null)
  const bar = useRef<HTMLDivElement>(null)
  const foot = useRef<HTMLDivElement>(null)
  // The window's size and the bar's and foot's, measured.
  const [box, setBox] = useState({ w: 0, h: 0, top: 0, bottom: 0 })
  // The picture's own size: the read's, then the file's once loaded.
  const [nat, setNat] = useState<{ w: number; h: number }>({ w: p?.width ?? 0, h: p?.height ?? 0 })
  const [mode, setMode] = useState<ViewMode>('fit')
  // Each press of Fit, Width or 100% lays the picture out again.
  const [pressed, setPressed] = useState(0)
  const [view, setView] = useState<View>({ x: 0, y: 0, scale: 1 })
  // What shows behind a picture's transparency: dark, as drawn, or light or checkered.
  const [ground, setGround] = useState<Ground>('dark')

  const gutter = phone ? 0 : 70
  const area: Area = { left: gutter, top: box.top, width: Math.max(1, box.w - 2 * gutter), height: Math.max(1, box.h - box.top - box.bottom) }
  const measured = box.w > 0 && box.h > 0 && nat.w > 0 && nat.h > 0
  const areaRef = useRef(area)
  areaRef.current = area
  const natRef = useRef(nat)
  natRef.current = nat
  const viewRef = useRef(view)
  viewRef.current = view

  useLayoutEffect(() => {
    const measure = () => {
      const d = stage.current
      if (!d) return
      setBox({ w: d.clientWidth, h: d.clientHeight, top: bar.current?.offsetHeight ?? 0, bottom: foot.current?.offsetHeight ?? 0 })
    }
    measure()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(measure)
    for (const e of [stage.current, bar.current, foot.current]) if (e) ro.observe(e)
    return () => ro.disconnect()
  }, [phone])

  // A new picture, a press, or a new size of the window: the mode's view again.
  useLayoutEffect(() => {
    if (!measured) return
    setView((cur) => (mode === 'free' ? clampView(cur, nat.w, nat.h, area) : modeView(mode, nat.w, nat.h, area)))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [measured, nat.w, nat.h, box.w, box.h, box.top, box.bottom, mode, pressed])

  const zoom = useCallback((scale: number, px?: number, py?: number) => {
    const a = areaRef.current
    const { w, h } = natRef.current
    if (!w || !h) return
    setMode('free')
    setView((cur) => zoomAt(cur, scale, px ?? a.left + a.width / 2, py ?? a.top + a.height / 2, w, h, a))
  }, [])
  const move = useCallback((dx: number, dy: number) => {
    const { w, h } = natRef.current
    setView((cur) => clampView({ ...cur, x: cur.x + dx, y: cur.y + dy }, w, h, areaRef.current))
  }, [])
  const pick = (m: Mode) => {
    setMode(m)
    setPressed((k) => k + 1)
  }

  // The wheel: Ctrl or ⌘, or a picture that fits, zooms; else it moves.
  useEffect(() => {
    const el = stage.current
    if (!el) return
    const onWheel = (e: WheelEvent) => {
      e.preventDefault()
      const a = areaRef.current
      const { w, h } = natRef.current
      const c = viewRef.current
      const over = w * c.scale > a.width + 1 || h * c.scale > a.height + 1
      if (e.ctrlKey || e.metaKey || !over) {
        const r = el.getBoundingClientRect()
        zoom(c.scale * Math.exp(-e.deltaY / 300), e.clientX - r.left, e.clientY - r.top)
      } else move(-e.deltaX, -e.deltaY)
    }
    el.addEventListener('wheel', onWheel, { passive: false })
    return () => el.removeEventListener('wheel', onWheel)
  }, [zoom, move])

  // Drag with one pointer, pinch with two.
  const pointers = useRef(new Map<number, { x: number; y: number }>())
  const pinch = useRef<{ d: number; mx: number; my: number; view: View } | undefined>(undefined)
  const pinchOf = () => {
    const [a, b] = [...pointers.current.values()]
    return { d: Math.hypot(a.x - b.x, a.y - b.y) || 1, mx: (a.x + b.x) / 2, my: (a.y + b.y) / 2 }
  }
  const onPointerDown = (e: RPointerEvent<HTMLDivElement>) => {
    if (e.button !== 0 && e.pointerType === 'mouse') return
    const r = e.currentTarget.getBoundingClientRect()
    pointers.current.set(e.pointerId, { x: e.clientX - r.left, y: e.clientY - r.top })
    try {
      e.currentTarget.setPointerCapture?.(e.pointerId)
    } catch {
      // A pointer the browser no longer holds is followed without capture.
    }
    if (pointers.current.size === 2) pinch.current = { ...pinchOf(), view: viewRef.current }
  }
  const onPointerMove = (e: RPointerEvent<HTMLDivElement>) => {
    const was = pointers.current.get(e.pointerId)
    if (!was) return
    const r = e.currentTarget.getBoundingClientRect()
    const now = { x: e.clientX - r.left, y: e.clientY - r.top }
    pointers.current.set(e.pointerId, now)
    if (pointers.current.size >= 2 && pinch.current) {
      const g = pinchOf()
      const st = pinch.current
      const { w, h } = natRef.current
      const ns = Math.min(MAX_SCALE, Math.max(MIN_SCALE, (st.view.scale * g.d) / st.d))
      const k = ns / st.view.scale
      setMode('free')
      setView(clampView({ x: g.mx - (st.mx - st.view.x) * k, y: g.my - (st.my - st.view.y) * k, scale: ns }, w, h, areaRef.current))
    } else if (pointers.current.size === 1) move(now.x - was.x, now.y - was.y)
  }
  const onPointerUp = (e: RPointerEvent<HTMLDivElement>) => {
    pointers.current.delete(e.pointerId)
    if (pointers.current.size < 2) pinch.current = undefined
  }
  const onDoubleClick = (e: RMouseEvent<HTMLDivElement>) => {
    const r = e.currentTarget.getBoundingClientRect()
    if (mode === 'fit') zoom(Math.max(modeScale('width', nat.w, nat.h, area), view.scale * 2), e.clientX - r.left, e.clientY - r.top)
    else pick('fit')
  }

  // The map: pressed or dragged, the screen moves there.
  const mapTo = (e: RPointerEvent<HTMLDivElement>) => {
    const r = e.currentTarget.getBoundingClientRect()
    const fx = (e.clientX - r.left) / r.width
    const fy = (e.clientY - r.top) / r.height
    const a = areaRef.current
    const { w, h } = natRef.current
    setView((cur) => clampView({ ...cur, x: a.left + a.width / 2 - fx * w * cur.scale, y: a.top + a.height / 2 - fy * h * cur.scale }, w, h, a))
  }

  if (!p) return null
  const go = (i: number) => {
    if (i < 0 || i >= n) return
    setAt(i)
    setNat({ w: pictures[i].width ?? 0, h: pictures[i].height ?? 0 })
    pick('fit')
  }
  const label = (i: number) => {
    const q = pictures[i]
    return `${i + 1} of ${n}: ${q.caption || q.alt || 'picture'}${q.set ? `, ${q.set}` : ''}`
  }
  // Where a set ends, Next names the next set as the mock-ups word it:
  // "C’s pictures" for an option's, "The context’s pictures", else its name;
  // within a set, the next picture's name.
  const nx = pictures[at + 1] as (Picture & { option?: string; place?: string }) | undefined
  const nextSet = nx?.set && nx.set !== p.set ? (nx.option ? `${nx.option}’s pictures` : nx.place === 'context' ? 'The context’s pictures' : nx.set) : undefined
  const nextAria = nx ? `Next: ${nextSet ? `${nextSet}, ` : ''}${label(at + 1)}` : 'Next'
  const prevAria = at > 0 ? `Previous: ${label(at - 1)}` : 'Previous'
  function onKeyDown(e: KeyboardEvent<HTMLElement>) {
    const t = e.target as HTMLElement
    if (t.closest('input, textarea, select, [role="radiogroup"], [role="slider"]')) return
    const a = areaRef.current
    const keys: Record<string, () => void> = {
      ArrowRight: () => go(at + 1),
      ArrowLeft: () => go(at - 1),
      ArrowDown: () => move(0, -80),
      ArrowUp: () => move(0, 80),
      PageDown: () => move(0, -a.height * 0.9),
      PageUp: () => move(0, a.height * 0.9),
      Home: () => move(0, Infinity),
      End: () => move(0, -Infinity),
      '+': () => zoom(view.scale * STEP),
      '=': () => zoom(view.scale * STEP),
      '-': () => zoom(view.scale / STEP),
    }
    const f = keys[e.key]
    if (f && !e.altKey && !e.ctrlKey && !e.metaKey) {
      e.preventDefault()
      f()
    }
  }
  const heading = title ? title(p) : p.caption || p.alt
  const off = !canOpen(p)
  const pins = (!off && marks?.(p)) || []
  const w = offWords(p)
  const file = p.href ?? p.src
  const shown = measured && !off
  const big = shown && (nat.w * view.scale > area.width + 1 || nat.h * view.scale > area.height + 1)
  const frame = big ? mapFrame(view, nat.w, nat.h, area) : undefined
  const mapW = phone ? 44 : 60
  const mapH = nat.w > 0 ? Math.min(200, (mapW * nat.h) / nat.w) : 0
  const hint = phone
    ? big
      ? 'Drag to move · pinch to zoom'
      : 'Pinch or double-tap to zoom'
    : `${big ? 'Drag or scroll to move' : 'Scroll or + to zoom'}${n > 1 ? ' · ← → the next picture' : ''} · Esc closes`
  const sizes: [Mode, string, string][] = [
    ['fit', 'Fit', 'Fit to the screen'],
    ['width', 'Width', 'Fit to the width'],
    ['actual', '100%', 'Actual size, 100%'],
  ]
  const size = detail ? '' : pixelsText(nat.w || p.width, nat.h || p.height)
  const noted = note?.(p)
  const pct = `${Math.round(view.scale * 100)}%`
  // The page's palette, drawn dark whatever the theme.
  const palette = typeof document !== 'undefined' ? document.documentElement.dataset.palette : undefined
  // The picture's ground, one compact control as Fit, Width and 100% are: a
  // radio group named Background, the arrow keys moving the choice and its
  // one Tab stop.
  function onGroundKey(e: KeyboardEvent<HTMLDivElement>) {
    const i = GROUNDS.findIndex((g) => g.id === ground)
    const n = GROUNDS.length
    const next = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? (i + 1) % n : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? (i - 1 + n) % n : e.key === 'Home' ? 0 : e.key === 'End' ? n - 1 : -1
    if (next < 0) return
    e.preventDefault()
    setGround(GROUNDS[next].id as Ground)
    e.currentTarget.querySelectorAll<HTMLButtonElement>('[role="radio"]')[next]?.focus()
  }
  const grounds = !off && (
    <div className={v.ground}>
      <div className={v.seg} role="radiogroup" aria-label="Background" onKeyDown={onGroundKey}>
        {GROUNDS.map((g) => (
          <button key={g.id} type="button" role="radio" aria-checked={g.id === ground} tabIndex={g.id === ground ? 0 : -1} onClick={() => setGround(g.id as Ground)} data-chip={g.id}>
            {g.label}
          </button>
        ))}
      </div>
    </div>
  )

  return (
    <dialog
      ref={ref}
      className={v.dialog}
      aria-labelledby="iview-title"
      data-testid={testId ?? 'image-viewer'}
      data-viewer=""
      data-mode={mode}
      data-palette={palette}
      data-theme={palette ? 'dark' : undefined}
      onKeyDown={onKeyDown}
    >
      <div className={v.view}>
        <div
          ref={stage}
          className={cx(v.stage, big && v.movable, groundClass(ground), ground === 'light' && v.light)}
          data-ground={ground}
          onPointerDown={onPointerDown}
          onPointerMove={onPointerMove}
          onPointerUp={onPointerUp}
          onPointerCancel={onPointerUp}
          onDoubleClick={off ? undefined : onDoubleClick}
          data-testid="viewer-stage"
        >
          {off ? (
            <div className={v.off} role="img" aria-label={`${p.alt || p.caption || 'A picture'}: ${w.title}`}>
              {p.state === 'redacted' ? <Eraser size={20} /> : p.state === 'pending' ? <Clock size={20} /> : <ImageIcon size={20} />}
              <span>{w.title}</span>
              {w.small && <small>{w.small}</small>}
              {p.state === 'no_preview' && p.href && (
                <a href={p.href} target="_blank" rel="noopener">
                  Open the file
                </a>
              )}
            </div>
          ) : (
            <div
              className={cx(v.pic, !shown && v.waiting)}
              style={shown ? { transform: `translate(${view.x}px, ${view.y}px)`, width: nat.w * view.scale, height: nat.h * view.scale } : undefined}
              data-testid="viewer-picture"
            >
              <img
                key={p.key}
                src={file}
                alt={p.alt || p.caption || ''}
                draggable={false}
                decoding="async"
                data-testid="viewer-image"
                onLoad={(e) => {
                  const t = e.currentTarget
                  if (t.naturalWidth && t.naturalHeight && (t.naturalWidth !== nat.w || t.naturalHeight !== nat.h)) setNat({ w: t.naturalWidth, h: t.naturalHeight })
                }}
              />
              {pins.map((m, i) => (
                <span key={i} className={pinCss.pin} style={{ left: `${m.x}%`, top: `${m.y}%` }} role="img" aria-label={`Callout ${i + 1}`} data-testid="pin">
                  {i + 1}
                </span>
              ))}
            </div>
          )}
        </div>

        <div ref={bar} className={v.bar}>
          <div className={v.name}>
            <h2 id="iview-title" className={v.t}>
              {heading}
            </h2>
            <span className={v.m}>
              <span data-testid="viewer-place">{setName(p, at, n)}</span>
              {size && ` · ${size}`}
              {detail && <> · {detail(p)}</>}
              {noted ? <> · {noted}</> : null}
              {file && !off && (
                <>
                  {' · '}
                  <a href={file} target="_blank" rel="noopener" data-testid="viewer-new-tab">
                    Open in a new tab
                  </a>
                </>
              )}
            </span>
          </div>
          <div className={v.r}>
            {!phone && grounds}
            {!phone && onCompare && n > 1 && (
              <button type="button" className={v.bt} onClick={() => onCompare(at)} data-testid="viewer-compare">
                Compare
              </button>
            )}
            {!off && (
              <div className={v.seg} role="group" aria-label="Size">
                {sizes.map(([m, words, aria]) => (
                  <button key={m} type="button" aria-pressed={mode === m} aria-label={aria} onClick={() => pick(m)} data-testid={`viewer-${m}`}>
                    {words}
                  </button>
                ))}
              </div>
            )}
            {!phone && !off && (
              <>
                <button type="button" className={v.bt} aria-label="Zoom out" onClick={() => zoom(view.scale / STEP)} data-testid="viewer-zoom-out">
                  −
                </button>
                <span className={v.pct} role="status" aria-label={`Zoom ${pct}`} data-testid="viewer-zoom">
                  {pct}
                </span>
                <button type="button" className={v.bt} aria-label="Zoom in" onClick={() => zoom(view.scale * STEP)} data-testid="viewer-zoom-in">
                  +
                </button>
              </>
            )}
            <button type="button" className={v.bt} aria-label={`Close, back to ${backLabel}`} onClick={close} data-testid="viewer-close">
              <Close size={14} />
              Esc
            </button>
          </div>
        </div>

        {/* The arrows, and a phone's Previous and Next, stay focusable at either end
            (aria-disabled, not disabled), so focus never drops to the page and the
            arrow keys keep working. */}
        {!phone && n > 1 && (
          <>
            <button type="button" className={cx(v.arrow, v.prev)} aria-label={prevAria} aria-disabled={at === 0 || undefined} onClick={() => at > 0 && go(at - 1)} data-testid="viewer-prev">
              <ChevronLeft size={20} />
            </button>
            <button type="button" className={cx(v.arrow, v.next)} aria-label={nextAria} aria-disabled={at >= n - 1 || undefined} onClick={() => at < n - 1 && go(at + 1)} data-testid="viewer-next">
              <Chevron size={20} />
            </button>
          </>
        )}

        {pins.length > 0 && (
          <aside className={v.marks} style={{ top: box.top + 12 }} aria-labelledby="iview-marks" data-testid="viewer-callouts">
            <h3 id="iview-marks">Callouts · {pins.length}</h3>
            <Callouts marks={pins} label={`Callouts on ${p.caption || p.alt || 'the picture'}`} />
          </aside>
        )}

        {frame && (
          <div className={v.map} style={{ width: mapW, height: mapH, bottom: box.bottom + 14 }} onPointerDown={mapTo} onPointerMove={(e) => e.buttons && mapTo(e)} aria-hidden="true" data-testid="viewer-map">
            <img src={p.src ?? file} alt="" draggable={false} />
            <i style={{ left: `${frame.left}%`, top: `${frame.top}%`, width: `${frame.width}%`, height: `${frame.height}%` }} />
          </div>
        )}

        <p className={v.hint} style={{ bottom: box.bottom + 14 }} data-testid="viewer-hint">
          {instruction ?? hint}
        </p>

        {phone && (
          <div ref={foot} className={v.pfoot} data-testid="viewer-foot">
            {grounds}
            <button type="button" className={v.bt} onClick={() => go(at - 1)} aria-disabled={at === 0 || undefined} aria-label={prevAria}>
              ‹ Previous
            </button>
            {onCompare && n > 1 ? (
              <button type="button" className={v.bt} onClick={() => onCompare(at)} data-testid="viewer-compare">
                Compare
              </button>
            ) : (
              <span />
            )}
            <button type="button" className={v.bt} onClick={() => go(at + 1)} aria-disabled={at >= n - 1 || undefined} aria-label={nextAria}>
              <span className={v.nextName}>{nextSet ?? (nx ? nx.caption || nx.alt || 'Next' : 'Next')}</span> ›
            </button>
          </div>
        )}
      </div>
    </dialog>
  )
}
