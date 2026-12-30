// A decision's context, easy to digest (R466; d16b): "Why this is asked"
// with how much there is to read, the summary first (three lines at 1280,
// seven on a phone, ending at the last whole line, BAT-213), then the
// labelled parts, each its first line, opening in place, then the
// pictures as thumbnails in a row. Under about 600 characters nothing
// folds: the context shows whole, in its parts. Pictures open today's
// viewer through openContext, as the chips do.
import { useId, useMemo, useRef, useState, type ReactNode } from 'react'
import type { DecisionView } from '../../api/types'
import { Markdown } from '../../components/Markdown'
import { ChevronDown } from '../../icons'
import { isFileRef, refsById } from '../../lib/attachments'
import { contextMeta, contextParts, type ContextPicture } from '../../lib/contextParts'
import { cx } from '../../lib/cx'
import type { DecisionPicture } from '../../lib/decisionPictures'
import { useOverflow } from '../../lib/hooks'
import { Thumbnail } from '../../ui/Thumbnail'
import s from './ContextParts.module.css'

export interface ContextPartsProps {
  /** The context, its heading line lifted out (contextHeading). */
  body: string
  /** "Why this is asked", or the raiser's own heading. */
  title: string
  H: 'h2' | 'h3' | 'h4'
  refs: DecisionView['refs']
  /** The viewer's set: the decision's key. */
  pictureSet: string
  /** The decision's pictures: a context picture's thumbnail, by its attachment id. */
  pictures: readonly DecisionPicture[]
  /** Opens today's viewer at a context picture, by its attachment id. */
  openContext: (id: string) => void
  phone: boolean
  /** After the context: "This card was cut to fit". */
  after?: ReactNode
}

export function ContextParts(p: ContextPartsProps) {
  const c = useMemo(() => {
    const refs = refsById(p.refs)
    return contextParts(p.body, (id) => isFileRef(refs.get(id)))
  }, [p.body, p.refs])
  // A part's body id: one decision's card can be drawn twice on a page.
  const name = useId()
  const [open, setOpen] = useState<ReadonlySet<number>>(new Set())
  const [sumOpen, setSumOpen] = useState(false)
  const sumRef = useRef<HTMLDivElement>(null)
  const sumCut = useOverflow(sumRef, [sumOpen, p.body, p.phone])
  const md = (text: string, className?: string) => <Markdown text={text} where refs={p.refs} pictureChips onPicture={p.openContext} pictureSet={p.pictureSet} className={className} />
  const thumbs = (list: readonly ContextPicture[], testid: string) =>
    list.length > 0 && (
      <ul className={s.thumbs} data-testid={testid}>
        {list.map((x, i) => {
          const pic = p.pictures.find((q) => q.place === 'context' && q.id === x.id)
          return (
            <li key={`${x.id}-${i}`} className={s.thumb}>
              <Thumbnail picture={pic ? { ...pic, caption: x.alt } : { key: x.id, id: x.id, alt: x.alt, caption: x.alt, state: 'missing' }} label={`Open the picture: ${x.alt || 'a picture in the context'}`} onOpen={() => p.openContext(x.id)} testId="context-thumb" />
            </li>
          )
        })}
      </ul>
    )
  const H = p.H
  // Short, or no leads and short: whole, as written.
  if (!c.folds && !c.leads) {
    return (
      <>
        <H className={s.title}>{p.title}</H>
        <div className={s.whole} data-testid="card-context" data-mode="whole">
          {md(p.body)}
        </div>
        {p.after}
      </>
    )
  }
  const toggle = (i: number) =>
    setOpen((o) => {
      const n = new Set(o)
      if (n.has(i)) n.delete(i)
      else n.add(i)
      return n
    })
  const allOpen = c.parts.every((_, i) => open.has(i))
  // The row: every picture while a part is folded, else the pictures in no part, which nothing else draws.
  const row = c.folds && !allOpen ? c.pictures : c.loose
  return (
    <>
      <H className={s.title}>
        {p.title}
        {c.folds && (
          <span className={s.meta} data-testid="context-meta">
            {contextMeta(c)}
          </span>
        )}
      </H>
      <div data-testid="card-context" data-mode={c.folds ? 'parts' : 'whole-parts'}>
        {c.summary && (
          <div className={s.summaryWrap}>
            <div ref={sumRef} className={cx(s.summary, c.folds && !sumOpen && (p.phone ? s.clamp7 : s.clamp3))} data-testid="context-summary" data-cut={c.folds && !sumOpen && sumCut ? 'true' : undefined}>
              {md(c.summary)}
            </div>
            {c.folds && (sumOpen || sumCut) && (
              <button type="button" className={s.more} aria-expanded={sumOpen} onClick={() => setSumOpen((o) => !o)} data-testid="context-summary-toggle">
                <ChevronDown size={14} className={cx(s.chev, sumOpen && s.chevUp)} />
                {sumOpen ? 'Show less' : 'Show all'}
                <span className="sr-only"> of the summary</span>
              </button>
            )}
          </div>
        )}
        {c.parts.length > 0 && (
          <ul className={cx(s.parts, p.phone && s.phone)} data-testid="context-parts">
            {c.parts.map((part, i) => {
              const whole = !c.folds || open.has(i)
              const n = part.pictures.length
              const label = (
                <span className={s.label}>
                  {part.label}
                  {c.folds && !whole && n > 0 && <small className={s.count}>{n === 1 ? '1 picture' : `${n} pictures`}</small>}
                </span>
              )
              const body = (
                <div className={s.body} id={`${name}-part-${i}`}>
                  {part.body && md(part.body)}
                  {thumbs(part.alone, 'part-pictures')}
                </div>
              )
              return (
                <li key={i} className={cx(s.part, whole && s.open)} data-testid="context-part" data-open={whole ? 'true' : undefined}>
                  {c.folds ? (
                    <button type="button" className={s.head} aria-expanded={whole} aria-controls={whole ? `${name}-part-${i}` : undefined} onClick={() => toggle(i)} data-testid="context-part-toggle">
                      {label}
                      {!whole && <span className={s.first}>{part.first}</span>}
                      <ChevronDown size={14} className={cx(s.chev, s.partChev, whole && s.chevUp)} />
                    </button>
                  ) : (
                    <div className={s.head}>{label}</div>
                  )}
                  {whole && body}
                </li>
              )
            })}
          </ul>
        )}
        {row.length > 0 && (
          <div className={cx(s.row, p.phone && s.phone)} data-testid="context-pictures">
            <span className={s.rowTitle}>Pictures in the context</span>
            {thumbs(row, 'context-thumbs')}
          </div>
        )}
      </div>
      {p.after}
    </>
  )
}
