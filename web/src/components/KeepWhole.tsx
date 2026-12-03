// Handles and keys inside a sentence ("plan-1", "PA-12") kept whole: a
// narrow screen otherwise breaks the line after the hyphen.
import { Fragment, type ReactNode } from 'react'
import s from './KeepWhole.module.css'

/**
 * A word with a hyphen inside it (a handle such as plan-1 or a key such as
 * PA-12), with the marks stuck to it: an opening bracket before, a comma,
 * stop, colon or closing bracket after, or a separator's "\u00a0·".
 */
const HYPHENED = /(\(?[A-Za-z][A-Za-z0-9]*(?:-[A-Za-z0-9]+)+(?:[,.;:)]|\u00a0·)?)/

/**
 * text with each hyphened word in a span that does not break. after, a
 * separator drawn next (in the text's weight), joins a hyphened word that
 * ends the text, so no line starts with it.
 */
export function keepWhole(text: string, after?: string): ReactNode {
  const parts = text.split(HYPHENED)
  const tail = after ? <span className={s.after}>{after}</span> : null
  if (parts.length === 1) return tail ? <>{text}{tail}</> : text
  const joins = parts[parts.length - 1] === ''
  return [
    ...parts.map((p, i) =>
      i % 2 === 1 ? (
        <span key={i} className={s.whole}>
          {p}
          {joins && i === parts.length - 2 && tail}
        </span>
      ) : (
        <Fragment key={i}>{p}</Fragment>
      ),
    ),
    !joins && tail && <Fragment key="after">{tail}</Fragment>,
  ]
}

/** keepWhole as a component, for text inside JSX. */
export function KeepWhole({ text }: { text: string }) {
  return <>{keepWhole(text)}</>
}
