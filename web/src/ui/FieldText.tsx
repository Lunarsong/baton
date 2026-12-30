// A field's text as the review step and the ticket's side panel show it,
// read-only: its line breaks kept, a long word or address wrapped, and each
// http or https address a link, by the markdown renderer's own rules
// (lib/markdown): the same address finder, the same schemes, a new tab and
// the same rel. Any other scheme (javascript:, data:, file:, mailto:) stays
// text, and an address ends before trailing punctuation (. , ; : ! ?) and an
// unbalanced ")". A link's text is the address itself; it takes the kit's
// link style.
import { Fragment } from 'react'
import { cx } from '../lib/cx'
import { guard } from '../lib/guard'
import { addressesIn, newTab } from '../lib/markdown'
import s from './FieldText.module.css'
import { KeyText } from '../components/KeyText'

const fieldLinks = guard('ui_field_links', "a field's http or https address shows as plain text, not as a link that opens in a new tab")

/** A run of a field's text: plain, or an address with its link. */
export interface FieldPart {
  text: string
  href?: string
}

/** A field's text as runs: the plain text between its addresses, and each address. */
export function fieldParts(text: string): FieldPart[] {
  if (fieldLinks.off()) return text ? [{ text }] : []
  const parts: FieldPart[] = []
  let at = 0
  for (const a of addressesIn(text)) {
    if (a.start > at) parts.push({ text: text.slice(at, a.start) })
    parts.push({ text: text.slice(a.start, a.end), href: a.url })
    at = a.end
  }
  if (at < text.length) parts.push({ text: text.slice(at) })
  return parts
}

/** A field's value as text, each http or https address a link. */
export function FieldText({ text, className }: { text: string; className?: string }) {
  const link = newTab()
  return (
    <span className={cx(s.text, className)}>
      {fieldParts(text).map((p, i) => (
        <Fragment key={i}>
          {p.href ? (
            <a href={p.href} {...link}>
              {p.text}
            </a>
          ) : (
            <KeyText text={p.text} />
          )}
        </Fragment>
      ))}
    </span>
  )
}
