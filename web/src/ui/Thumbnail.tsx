// Thumbnail: one picture at the kit's one size (slice 4 plan, section 6;
// R148; attach.md's part table, slice-4.css's .pic-shot). A button that
// opens the viewer, never a choice: inside a decision option's card it sits
// under the hairline, outside the label that chooses (R53, R64).
//
// Props:
//
//   picture    Picture              what to show: the thumbnail's address on
//                                   Baton's origin, its alt text, caption and state
//   size       'md' | 'sm'          md (default): --pic-w × --pic-h, 128 × 80 on a
//                                   desktop and 112 × 70 on a phone (R148, one
//                                   value); sm: 96 × 60 (Links, an answer's
//                                   pictures, a raise form's)
//   onOpen     () => void           opens the viewer at this picture
//   label      string               the button's name; "Open the picture: <alt>"
//                                   by default
//   tabIndex   number               for a strip's roving focus
//   buttonRef  Ref                   the button, for focus to come back to
//   className, testId
//
// A picture that cannot show keeps its place and size, so nothing moves:
// "On its way" while its thumbnail is made, then the picture by itself
// (lib/previews), "Redacted" with who and when,
// and "No preview", a link that opens the file: a picture past 50
// megapixels, one that takes over 256 MB to decode, or one the server
// cannot read, as an animated WebP. The state does not say which.
//
// MoreTile is the "+N" tile, and ImageChip the one-line chip that a
// clamped description and a decision's context show in a picture's place.
import type { Ref } from 'react'
import { Clock, Eraser, ImageIcon } from '../icons'
import { cx } from '../lib/cx'
import { usePicture } from '../lib/previews'
import s from './Picture.module.css'

export type PictureState = 'ready' | 'pending' | 'no_preview' | 'redacted' | 'withdrawn' | 'missing'

/** A picture as the kit shows it, from an attachment its read lists. */
export interface Picture {
  /** A stable key: the attachment's id, or its place. */
  key: string
  /** The attachment's id, when its read lists it. */
  id?: string
  /** The ticket it is on: its thumbnail and content are read under that key. */
  ticket?: string
  /** Its file's hash as its addresses carry it. */
  v?: string
  /** The thumbnail on Baton's origin; absent while it cannot show. */
  src?: string
  srcSet?: string
  /** The file itself on Baton's origin: No preview opens it. */
  href?: string
  alt: string
  caption?: string
  state: PictureState
  /** Who redacted it and when, for "Redacted". */
  redacted?: string
  width?: number
  height?: number
  /** Who attached it and when. */
  attached?: string
  /** The set it belongs to, in words: "Option C", "Links", "PA-9". */
  set?: string
}

export interface ThumbnailProps {
  picture: Picture
  size?: 'md' | 'sm'
  onOpen?: () => void
  label?: string
  tabIndex?: number
  buttonRef?: Ref<HTMLButtonElement | HTMLAnchorElement>
  className?: string
  testId?: string
}

/** Whether a picture can open in the viewer. */
export function canOpen(p: Picture): boolean {
  return p.state === 'ready' && !!p.src
}

/** Why a picture has no preview. Its state does not say which. */
export const noPreviewWhy = 'too large, or it cannot be drawn'

/** The words a picture that cannot show keeps in its place. */
export function offWords(p: Picture): { title: string; small?: string } {
  if (p.state === 'pending') return { title: 'On its way', small: 'the preview is being made' }
  if (p.state === 'redacted') return { title: 'Redacted', small: p.redacted }
  if (p.state === 'no_preview') return { title: 'No preview', small: noPreviewWhy }
  if (p.state === 'withdrawn') return { title: 'Withdrawn', small: 'its uploader took it back' }
  return { title: 'Not available', small: 'its read does not list it' }
}

export function Thumbnail({ picture, size = 'md', onOpen, label, tabIndex, buttonRef, className, testId }: ThumbnailProps) {
  const p = usePicture(picture)
  const cls = cx(s.shot, size === 'sm' && s.sm, className)
  const caption = p.caption ? <span className={s.cap}>{p.caption}</span> : null
  if (canOpen(p)) {
    return (
      <button
        ref={buttonRef as Ref<HTMLButtonElement>}
        type="button"
        className={cls}
        tabIndex={tabIndex}
        aria-label={label ?? `Open the picture: ${p.alt || p.caption || 'untitled'}`}
        data-testid={testId}
        data-picture={p.id ?? p.key}
        data-state={p.state}
        onClick={(e) => {
          // A picture only ever opens the viewer (ui_picture_never_answers).
          e.preventDefault()
          e.stopPropagation()
          onOpen?.()
        }}
      >
        <span className={s.fr}>
          <img src={p.src} srcSet={p.srcSet} alt="" loading="lazy" decoding="async" draggable={false} />
        </span>
        {caption}
      </button>
    )
  }
  const w = offWords(p)
  const body = (
    <>
      <span className={s.fr}>
        {p.state === 'redacted' ? <Eraser size={16} /> : p.state === 'pending' ? <Clock size={16} /> : <ImageIcon size={16} />}
        <span>{w.title}</span>
        {w.small && <small>{w.small}</small>}
      </span>
      {p.state === 'no_preview' ? <span className={s.cap}>{p.caption ? `${p.caption} · open the file` : 'Open the file'}</span> : caption}
    </>
  )
  if (p.state === 'no_preview' && p.href) {
    return (
      <a ref={buttonRef as Ref<HTMLAnchorElement>} className={cx(cls, s.off)} href={p.href} target="_blank" rel="noopener" tabIndex={tabIndex} data-testid={testId} data-picture={p.id ?? p.key} data-state={p.state}>
        {body}
      </a>
    )
  }
  return (
    <span className={cx(cls, s.off)} data-testid={testId} data-picture={p.id ?? p.key} data-state={p.state} role="img" aria-label={`${p.alt || p.caption || 'A picture'}: ${w.title}${w.small ? `, ${w.small}` : ''}`}>
      {body}
    </span>
  )
}

/** "+N": the pictures past the fourth, opening the viewer at the first of them. */
export function MoreTile({ count, label, onOpen, tabIndex, buttonRef, size = 'md' }: { count: number; label?: string; onOpen?: () => void; tabIndex?: number; buttonRef?: Ref<HTMLButtonElement>; size?: 'md' | 'sm' }) {
  return (
    <button
      ref={buttonRef}
      type="button"
      className={cx(s.shot, s.more, size === 'sm' && s.sm)}
      tabIndex={tabIndex}
      aria-label={label ?? `${count} more ${count === 1 ? 'picture' : 'pictures'}: open the first of them`}
      data-more={count}
      onClick={(e) => {
        e.preventDefault()
        e.stopPropagation()
        onOpen?.()
      }}
    >
      <span className={s.fr}>+{count}</span>
    </button>
  )
}

/**
 * The one-line image chip: a 40 × 25 picture and its alt text, a button
 * that opens the viewer, in the line a link "image: alt (host)" would take.
 */
export function ImageChip({ picture, onOpen, testId }: { picture: Picture; onOpen?: () => void; testId?: string }) {
  const p = usePicture(picture)
  if (!canOpen(p)) {
    const w = offWords(p)
    return (
      <span className={cx(s.chip, s.chipOff)} data-testid={testId} data-state={p.state}>
        <span className={s.fr} aria-hidden="true" />
        <span className={s.t}>
          {p.alt || 'Picture'}: {w.title}
        </span>
      </span>
    )
  }
  return (
    <button
      type="button"
      className={s.chip}
      aria-label={`Open the picture: ${p.alt || 'untitled'}`}
      data-testid={testId}
      data-picture={p.id ?? p.key}
      onClick={(e) => {
        e.preventDefault()
        e.stopPropagation()
        onOpen?.()
      }}
    >
      <span className={s.fr}>
        <img src={p.src} alt="" loading="lazy" decoding="async" draggable={false} />
      </span>
      <span className={s.t}>{p.alt || 'Picture'}</span>
    </button>
  )
}
