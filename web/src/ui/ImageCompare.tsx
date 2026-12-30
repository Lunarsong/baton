// ImageCompare: two pictures, side by side, with a slider, or overlaid
// (slice 4 plan, section 6; AD-10; R133; attach.md view 6;
// decision-visuals.html's third view). On a ticket, any two of its
// pictures, each side's menu listing them; on a decision, two options,
// each side stepping through its own option's pictures, with Step
// together and each side's "Show option". The slider's divider is a
// slider control (role="slider"; ← and →, Shift for larger steps). A
// light, dark or checkered ground (C5); on a phone the sides stack, or
// the slider fills the width, and Back is the one close. Like the viewer,
// it holds no option, Choose or Send (ui_picture_never_answers).
//
// Props:
//
//   sets        CompareSet[]           a ticket's one set, or a decision's options
//   left, right [set, index]           what each side opens on
//   title       string                 "Compare two pictures", "Compare two options"
//   eyebrow     string                 the set's owner: "PA-9's pictures", "PA-D8"
//   caption     (p) => ReactNode       under each side: "Before · lead · 3 h ago"
//   backLabel   string                 Back's words on a phone
//   onClose     () => void
//   testId
import { useRef, useState, type KeyboardEvent, type PointerEvent, type ReactNode } from 'react'
import { ChevronLeft, Chevron, Close } from '../icons'
import { cx } from '../lib/cx'
import { usePhone } from '../lib/hooks'
import { usePictures } from '../lib/previews'
import { Button } from './Button'
import { Checkbox } from './Check'
import { Select } from './Select'
import { Chips } from './Chips'
import { GROUNDS, groundClass, useModal, type Ground } from './ImageViewer'
import s from './ImageViewer.module.css'
import { canOpen, offWords, type Picture } from './Thumbnail'

export interface CompareSet {
  key: string
  label: string
  pictures: readonly Picture[]
}

export interface ImageCompareProps {
  sets: readonly CompareSet[]
  left: [number, number]
  right: [number, number]
  title: string
  eyebrow: string
  caption?: (p: Picture) => ReactNode
  backLabel: string
  onClose: () => void
  testId?: string
}

type Mode = 'side' | 'slider' | 'overlay'
const MODES = [
  { id: 'side', label: 'Side by side' },
  { id: 'slider', label: 'Slider' },
  { id: 'overlay', label: 'Overlay' },
]

/** The slider's value after a key: ← and → by 2, Shift by 10, Home and End. */
export function sliderKey(key: string, shift: boolean, v: number): number | undefined {
  const step = shift ? 10 : 2
  if (key === 'ArrowLeft' || key === 'ArrowDown') return Math.max(0, v - step)
  if (key === 'ArrowRight' || key === 'ArrowUp') return Math.min(100, v + step)
  if (key === 'Home') return 0
  if (key === 'End') return 100
  return undefined
}

export function ImageCompare({ sets, left, right, title, eyebrow, caption, backLabel, onClose, testId }: ImageCompareProps) {
  const phone = usePhone()
  const ref = useModal(onClose)
  const [mode, setMode] = useState<Mode>('side')
  const [ground, setGround] = useState<Ground>('light')
  const [sides, setSides] = useState<[number, number][]>([left, right])
  const [together, setTogether] = useState(false)
  const [at, setAt] = useState(50)
  const [alpha, setAlpha] = useState(50)
  const frame = useRef<HTMLDivElement>(null)
  const options = sets.length > 1

  const chosen = sides.map(([si, pi]) => sets[si]?.pictures[pi])
  const [shownLeft] = usePictures(chosen[0] ? [chosen[0]] : [])
  const [shownRight] = usePictures(chosen[1] ? [chosen[1]] : [])
  const pic = (i: 0 | 1): Picture | undefined => (i === 0 ? shownLeft : shownRight)
  const setSide = (i: 0 | 1, v: [number, number]) => setSides((cur) => (i === 0 ? [v, cur[1]] : [cur[0], v]))
  const step = (i: 0 | 1, d: number) => {
    const move = (side: [number, number]): [number, number] => {
      const n = sets[side[0]]?.pictures.length ?? 0
      return [side[0], Math.min(n - 1, Math.max(0, side[1] + d))]
    }
    if (together) setSides((cur) => [move(cur[0]), move(cur[1])])
    else setSide(i, move(sides[i]))
  }

  const pane = (i: 0 | 1) => {
    const p = pic(i)
    const [si, pi] = sides[i]
    const set = sets[si]
    const side = i === 0 ? 'Left' : 'Right'
    const id = `cmp-pick-${i}`
    return (
      <section className={s.pane} aria-label={`${side}: ${p ? p.caption || p.alt : 'nothing'}`} data-testid={`compare-${i === 0 ? 'left' : 'right'}`}>
        <div className={s.pick}>
          <span className={s.side} aria-hidden="true">
            {side}
          </span>
          {options ? (
            <Select label={`${side} side: show option`} hideLabel value={String(si)} onChange={(e) => setSide(i, [Number(e.target.value), 0])} options={sets.map((x, k) => ({ value: String(k), label: x.label }))} id={id} />
          ) : (
            <Select label={`${side} side: the picture shown`} hideLabel value={String(pi)} onChange={(e) => setSide(i, [si, Number(e.target.value)])} options={(set?.pictures ?? []).map((q, k) => ({ value: String(k), label: q.caption || q.alt || `Picture ${k + 1}` }))} id={id} />
          )}
        </div>
        <div className={s.pimg}>{p && canOpen(p) ? <img src={p.href ?? p.src} alt={p.alt || p.caption || ''} /> : <span className={s.off}>{p ? offWords(p).title : 'No picture'}</span>}</div>
        {options && set && set.pictures.length > 1 && (
          <div className={s.pstep}>
            <Button variant="ghost" size="sm" aria-label={`${side}: the previous picture of ${set.label}`} disabled={pi === 0} onClick={() => step(i, -1)}>
              <ChevronLeft size={14} />
            </Button>
            <span>
              {pi + 1} of {set.pictures.length}
            </span>
            <Button variant="ghost" size="sm" aria-label={`${side}: the next picture of ${set.label}`} disabled={pi >= set.pictures.length - 1} onClick={() => step(i, 1)}>
              <Chevron size={14} />
            </Button>
          </div>
        )}
        {p && <p className={s.pcap}>{caption ? caption(p) : <b>{p.caption || p.alt}</b>}</p>}
      </section>
    )
  }

  function onDrag(e: PointerEvent<HTMLButtonElement>) {
    if (e.buttons !== 1 && e.pointerType === 'mouse') return
    const r = frame.current?.getBoundingClientRect()
    if (!r || r.width === 0) return
    setAt(Math.round(Math.min(100, Math.max(0, ((e.clientX - r.left) / r.width) * 100))))
  }
  function onSliderKey(e: KeyboardEvent<HTMLButtonElement>) {
    const v = sliderKey(e.key, e.shiftKey, at)
    if (v === undefined) return
    e.preventDefault()
    setAt(v)
  }

  const a = pic(0)
  const b = pic(1)
  const slideStage = mode !== 'side'
  return (
    <dialog ref={ref} className={cx(s.dialog, phone && s.full)} aria-labelledby="cmp-title" data-testid={testId ?? 'image-compare'} data-viewer="">
      <div className={cx(s.iview, s.cmp)}>
        <div className={s.head}>
          {phone && (
            <Button variant="ghost" className={s.back} onClick={onClose} aria-label={`Back to ${backLabel}`}>
              <ChevronLeft size={20} />
              {backLabel}
            </Button>
          )}
          <div className={s.title}>
            <span className={s.eyebrow}>{eyebrow}</span>
            <h2 id="cmp-title">{title}</h2>
          </div>
          <Chips className={s.modes} label="How to compare" chips={MODES} value={mode} onChange={(m) => setMode(m as Mode)} />
          {!phone && (
            <Button variant="ghost" aria-label={`Close, back to ${backLabel}`} onClick={onClose}>
              <Close size={18} />
            </Button>
          )}
        </div>
        {slideStage ? (
          <div className={cx(s.cstage, s.slideStage, groundClass(ground))}>
            <div ref={frame} className={cx(s.slide, mode === 'overlay' && s.overlay)} style={{ ['--at' as string]: `${at}%`, ['--alpha' as string]: String(alpha / 100) }}>
              {a && canOpen(a) && <img src={a.href ?? a.src} alt={a.alt || a.caption || ''} />}
              {b && canOpen(b) && <img className={s.after} src={b.href ?? b.src} alt={b.alt || b.caption || ''} />}
              {mode === 'slider' && (
                <button
                  type="button"
                  className={s.handle}
                  role="slider"
                  aria-label="Divider between the two pictures"
                  aria-valuemin={0}
                  aria-valuemax={100}
                  aria-valuenow={at}
                  aria-valuetext={`${at}%: ${a?.caption || a?.alt || 'left'} to the left, ${b?.caption || b?.alt || 'right'} to the right`}
                  onKeyDown={onSliderKey}
                  onPointerDown={(e) => {
                    e.currentTarget.setPointerCapture?.(e.pointerId)
                    onDrag(e)
                  }}
                  onPointerMove={onDrag}
                  data-testid="compare-slider"
                />
              )}
            </div>
            <div className={s.labels}>
              <span>
                <b>Left</b> {a?.caption || a?.alt}
              </span>
              {mode === 'overlay' && (
                <label className={s.alpha}>
                  Right picture
                  <input type="range" min={0} max={100} value={alpha} onChange={(e) => setAlpha(Number(e.target.value))} />
                </label>
              )}
              <span>
                <b>Right</b> {b?.caption || b?.alt}
              </span>
            </div>
          </div>
        ) : (
          <div className={cx(s.cstage, groundClass(ground))}>
            {pane(0)}
            {pane(1)}
          </div>
        )}
        <div className={s.foot}>
          <p>{mode === 'slider' ? 'Drag the divider, or focus it and press ← and → (Shift for larger steps).' : options ? 'Each side steps through its own option’s pictures.' : 'Any two pictures. Each side’s menu lists them.'}</p>
          <div className={s.tools}>
            {options && <Checkbox label="Step together" checked={together} onChange={(e) => setTogether(e.target.checked)} />}
            <span className={s.lbl}>Background</span>
            <Chips label="Background" chips={GROUNDS} value={ground} onChange={(g) => setGround(g as Ground)} />
          </div>
        </div>
      </div>
    </dialog>
  )
}
