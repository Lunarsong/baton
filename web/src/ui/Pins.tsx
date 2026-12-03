// Pins: a picture's numbered callouts (BAT-148, the owner's option A).
// A pin sits on its point, in percent of the picture's width and height
// from its top left, so it stays on its point at any size; the same
// numbers head a list of the labels, which is the text a screen reader
// reads. The house ImageViewer takes them as its marks, and an arc's
// Pictures panel draws them on its tiles.
import { useState, type CSSProperties, type ImgHTMLAttributes } from 'react'
import { cx } from '../lib/cx'
import s from './Pins.module.css'

/** One callout: its point in percent of the picture, and its label. */
export interface Mark {
  x: number
  y: number
  label: string
}

/**
 * The picture at its own shape inside a box that is a size container (a
 * tile, the viewer's stage), with its pins over it: the frame is the
 * picture's own box, so a pin's percent is the picture's.
 */
export function PinnedImage({ marks, ratio, className, ...img }: { marks: readonly Mark[]; ratio?: number; className?: string } & ImgHTMLAttributes<HTMLImageElement>) {
  const [loaded, setLoaded] = useState<number>()
  const r = ratio && ratio > 0 ? ratio : loaded
  return (
    <span className={cx(s.pinned, className)} style={r ? ({ '--ratio': String(r) } as CSSProperties) : undefined} data-testid="pinned">
      <img
        {...img}
        onLoad={(e) => {
          const t = e.currentTarget
          if (t.naturalWidth && t.naturalHeight) setLoaded(t.naturalWidth / t.naturalHeight)
          img.onLoad?.(e)
        }}
      />
      {marks.map((m, i) => (
        <span key={i} className={s.pin} style={{ left: `${m.x}%`, top: `${m.y}%` }} role="img" aria-label={`Callout ${i + 1}`} data-testid="pin">
          {i + 1}
        </span>
      ))}
    </span>
  )
}

/** The callouts' labels, numbered as the pins are: the text of the pins. */
export function Callouts({ marks, label = 'Callouts', className, testid = 'callouts' }: { marks: readonly Mark[]; label?: string; className?: string; testid?: string }) {
  return (
    <ol className={cx(s.list, className)} aria-label={label} data-testid={testid}>
      {marks.map((m, i) => (
        <li key={i}>
          <span className={s.num} aria-hidden="true">
            {i + 1}
          </span>
          <span>{m.label}</span>
        </li>
      ))}
    </ol>
  )
}
