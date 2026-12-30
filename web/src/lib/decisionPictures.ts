// A decision's pictures as the card shows them (slice 4 plan, section 6;
// R127, R132, R133; decision-visuals.md item 5): a picture on each of 2c's
// looks, each option's pictures inside its card, the context's pictures and
// an answer's. The viewer steps through all of them in the card's order:
// the context, which comes above the options (R416), the options in order,
// the Links' below them (R467), then the answers'. Every picture is an attachment its
// read's refs list; one they do not list keeps its place as "Not
// available".
import type { DecisionView } from '../api/types'
import type { Picture } from '../ui/Thumbnail'
import { isFileRef, pictureOf, refId, refsById, type AttachmentInfo, type DecisionImage } from './attachments'
import { imagesOf } from './markdown'

export interface DecisionPicture extends Picture {
  /** Where it sits: a look, an option, the context, an answer. */
  place: 'look' | 'option' | 'context' | 'answer'
  /** The option's key, for an option's picture. */
  option?: string
  /** Its place within its set, and the set's size. */
  n: number
  of: number
}

/** A picture named in a decision (an option's, a look's, an answer's), from the read's refs. */
export function imagePicture(img: DecisionImage, refs: Map<string, AttachmentInfo>, key: string, fallbackAlt: string): Picture {
  const id = refId(img.image)
  const ref = id ? refs.get(id) : undefined
  const alt = img.alt || [img.caption, fallbackAlt].filter(Boolean).join(' · ')
  if (!ref) return { key, id, alt, caption: img.caption, state: 'missing' }
  return { ...pictureOf(ref, alt, key), caption: img.caption }
}

/** Every picture of a decision, in the card's order. */
export function decisionPictures(d: DecisionView): DecisionPicture[] {
  const refs = refsById(d.refs)
  const out: DecisionPicture[] = []
  const push = (ps: Picture[], place: DecisionPicture['place'], set: string, option?: string) => ps.forEach((p, i) => out.push({ ...p, set, place, option, n: i + 1, of: ps.length }))
  const looks = (d.looks ?? []).flatMap((l, i) => (l.image ? [imagePicture({ image: l.image, caption: l.label }, refs, `look-${i}`, l.label)] : []))
  const context = imagesOf(d.context ?? '').filter((x) => !isFileRef(refs.get(x.id))).map((x, i) => {
    const ref = refs.get(x.id)
    return ref ? pictureOf(ref, x.alt, `context-${i}`) : ({ key: `context-${i}`, id: x.id, alt: x.alt, state: 'missing' } as Picture)
  })
  push(context, 'context', 'Why this is asked')
  for (const o of d.options ?? []) {
    push(
      (o.images ?? []).map((img, i) => imagePicture(img, refs, `option-${o.key}-${i}`, `option ${o.key}, ${o.label}`)),
      'option',
      `Option ${o.key}`,
      o.key,
    )
  }
  push(looks, 'look', 'Links')
  for (const a of d.answers ?? []) {
    push(
      (a.images ?? []).map((img, i) => imagePicture(img, refs, `answer-${a.id}-${i}`, `${a.by?.handle ?? 'the'} answer`)),
      'answer',
      `${a.by?.handle ?? 'An'}’s answer`,
    )
  }
  return out
}

/** How many pictures a decision's options cut on its card hold: what "+N" stands for. */
export function cutPictures(d: DecisionView): number {
  return (d.options ?? []).reduce((n, o) => n + (o.images_omitted ?? 0), 0)
}

/** Decide's row's words: "2 mock-ups · 6 pictures" (R155). */
export function picturesText(n: number | undefined): string {
  return n ? `${n} ${n === 1 ? 'picture' : 'pictures'}` : ''
}
