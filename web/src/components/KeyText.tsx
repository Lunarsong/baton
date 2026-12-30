// Plain text with its keys linked (BAT-309): a decision's question, an
// option's words and an answer's are not Markdown, so they are drawn as
// written, and only each key of a workspace the reader is in becomes a link
// to its page (lib/keyRefs). Used only where no link, button or label holds
// the text.
import { Fragment, useMemo } from 'react'
import { Link } from 'react-router'
import { keyHref, keysIn, useReaderWorkspaces, type KeyRef } from '../lib/keyRefs'
import { addressesIn } from '../lib/markdown'
import s from './KeyText.module.css'

/** A key as a link to its page. */
export function KeyLink({ k }: { k: string }) {
  return (
    <Link className={s.key} to={keyHref(k)} title={`Open ${k}`} data-testid="key-link">
      {k}
    </Link>
  )
}

/** The keys in plain text, none of them inside an address it writes out. */
export function keysOutsideAddresses(text: string, ws: ReadonlySet<string> | undefined): KeyRef[] {
  const keys = keysIn(text, ws)
  if (keys.length === 0 || !text.includes('://')) return keys
  const urls = addressesIn(text)
  return keys.filter((k) => !urls.some((u) => k.start < u.end && k.end > u.start))
}

export function KeyText({ text }: { text: string }) {
  const ws = useReaderWorkspaces()
  const keys = useMemo(() => keysOutsideAddresses(text, ws), [text, ws])
  if (keys.length === 0) return <>{text}</>
  return (
    <>
      {keys.map((k, i) => (
        <Fragment key={k.start}>
          {text.slice(keys[i - 1]?.end ?? 0, k.start)}
          <KeyLink k={k.key} />
        </Fragment>
      ))}
      {text.slice(keys.at(-1)!.end)}
    </>
  )
}
