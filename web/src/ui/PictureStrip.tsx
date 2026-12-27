// PictureStrip: a set's pictures in one row (slice 4 plan, section 6; R132,
// R133; slice-4.css's .pic-strip). Up to five thumbnails; past five, the
// first four and "+N". A strip is one Tab stop: ← and → (Home and End) move
// along it, a roving tabindex (ui_strip_one_stop). On a phone it scrolls
// sideways to its card's edge, so the picture it cuts says there is more.
// Each picture opens the viewer and never chooses.
//
// Props:
//
//   pictures  Picture[]               the set, in the raiser's order
//   omitted   number                  pictures a read cut (a card's images_omitted),
//                                     counted into "+N"
//   label     string                  the list's name: "Option A's pictures"
//   onOpen    (index: number) => void the viewer at that picture; "+N" opens it at
//                                     the first picture it stands for
//   moreLabel (n) => string           "+N"'s name, where it opens something else
//   size      'md' | 'sm'             the Thumbnail's size
//   testId, className
import { useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { cx } from '../lib/cx'
import { guard } from '../lib/guard'
import { usePictures } from '../lib/previews'
import s from './Picture.module.css'
import { canOpen, MoreTile, Thumbnail, type Picture } from './Thumbnail'

const oneStop = guard('ui_strip_one_stop', "every picture in a strip is a Tab stop of its own, rather than the strip being one stop that ← and → move along")

/** At most this many tiles show; past it, four and "+N". */
export const STRIP_MAX = 5

/** What a strip shows: the pictures it draws, and the count "+N" stands for. */
export function stripLayout(shown: number, omitted = 0): { draw: number; more: number } {
  const total = shown + omitted
  if (total <= STRIP_MAX) return { draw: shown, more: total - shown }
  const draw = Math.min(shown, STRIP_MAX - 1)
  return { draw, more: total - draw }
}

export interface PictureStripProps {
  pictures: readonly Picture[]
  omitted?: number
  label: string
  moreLabel?: (more: number) => string
  onOpen: (index: number) => void
  size?: 'md' | 'sm'
  testId?: string
  className?: string
}

export function PictureStrip({ pictures: read, omitted = 0, label, moreLabel, onOpen, size = 'md', testId, className }: PictureStripProps) {
  const { draw, more } = stripLayout(read.length, omitted)
  const pictures = usePictures(useMemo(() => read.slice(0, draw), [read, draw]))
  // The stops: each picture that opens (or links its file), then "+N".
  const stops: number[] = []
  for (let i = 0; i < draw; i++) if (canOpen(pictures[i]) || (pictures[i].state === 'no_preview' && pictures[i].href)) stops.push(i)
  if (more > 0) stops.push(draw)
  // The tile the strip was left at, not its place among the stops: a tile
  // before it becomes a stop once its picture is made.
  const [at, setAt] = useState(-1)
  const active = Math.max(0, stops.indexOf(at))
  const refs = useRef<(HTMLButtonElement | HTMLAnchorElement | null)[]>([])

  function onKeyDown(e: KeyboardEvent<HTMLUListElement>) {
    if (oneStop.off() || stops.length === 0) return
    const n = stops.length
    const next = e.key === 'ArrowRight' ? Math.min(n - 1, active + 1) : e.key === 'ArrowLeft' ? Math.max(0, active - 1) : e.key === 'Home' ? 0 : e.key === 'End' ? n - 1 : -1
    if (next < 0) return
    e.preventDefault()
    setAt(stops[next])
    const el = refs.current[stops[next]]
    el?.focus()
    el?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' })
  }
  const tabFor = (i: number) => {
    if (oneStop.off()) return 0
    return stops[active] === i ? 0 : -1
  }

  return (
    <ul className={cx(s.strip, className)} aria-label={label} data-testid={testId} onKeyDown={onKeyDown} data-strip="">
      {pictures.map((p, i) => (
        <li key={p.key} onFocus={() => setAt(i)}>
          <Thumbnail
            picture={p}
            size={size}
            tabIndex={tabFor(i)}
            buttonRef={(el) => {
              refs.current[i] = el
            }}
            onOpen={() => {
              setAt(i)
              onOpen(i)
            }}
          />
        </li>
      ))}
      {more > 0 && (
        <li onFocus={() => setAt(draw)}>
          <MoreTile
            count={more}
            label={moreLabel?.(more)}
            size={size}
            tabIndex={tabFor(draw)}
            buttonRef={(el) => {
              refs.current[draw] = el
            }}
            onOpen={() => {
              setAt(draw)
              onOpen(draw)
            }}
          />
        </li>
      )}
    </ul>
  )
}
