// The keys a text writes (BAT-309): a ticket or a document (PA-12), a
// decision (PA-D7) and a proposal (PA-P3), as Baton writes them. A key of a
// workspace the reader is a member of is drawn as a link to its page, in
// Markdown by lib/markdown and components/Markdown, in plain text by
// components/KeyText. No key is asked about: whether PA-12 is a ticket or a
// document, or there at all, its page says. A word of that shape in another
// workspace, or in none (UTF-8, SHA-256), stays text, as does a key inside
// an address, a path, a file's name or a longer name (PA-12.png,
// wt/PA-12, PA-12-draft).
import { createContext, useContext } from 'react'
import { guard } from './guard'

const keyLinks = guard('ui_key_links', 'a ticket, document or proposal key in a text stays plain text instead of a link to its page')
const memberKeys = guard('ui_key_links_member', "a word shaped like a key becomes a link whether or not the reader is in a workspace of that name (UTF-8, SHA-256)")
const wholeKeys = guard('ui_key_links_whole', "a key inside a path, a file's name or a longer name becomes a link")

/** The keys of the workspaces the reader is a member of; undefined where no session says. */
export const ReaderWorkspaces = createContext<ReadonlySet<string> | undefined>(undefined)

export function useReaderWorkspaces(): ReadonlySet<string> | undefined {
  return useContext(ReaderWorkspaces)
}

/** A key's place in a text, [start, end). */
export interface KeyRef {
  start: number
  end: number
  key: string
}

const KEY = /([A-Z][A-Z0-9]{1,9})-[DP]?[1-9][0-9]{0,17}(?![A-Za-z0-9_\p{Nd}]|\p{Cf}+[A-Za-z0-9_])/gu
/** What no key follows: a letter, a digit, or a mark that joins it to a longer name, a path or an address. */
const JOINED_BEFORE = /[\p{Script=Latin}\p{Script=Greek}\p{Script=Cyrillic}\p{Nd}_\-/\\.@#=&?%~+$]/u
/** What no key comes before: a mark and then more of a longer name, a file's name or a path. */
const JOINED_AFTER = /^(?:[-.@=][A-Za-z0-9_]|[/\\](?![A-Z][A-Z0-9]{1,9}-[DP]?[1-9]|\d|\s|$)[^\s])/

/**
 * The keys text writes of the workspaces in ws, in order. Keys joined by
 * "/" are each one (PA-12/PA-13).
 */
export function keysIn(text: string, ws: ReadonlySet<string> | undefined): KeyRef[] {
  const out: KeyRef[] = []
  if (keyLinks.off() || !ws?.size) return out
  for (const m of text.matchAll(KEY)) {
    const start = m.index
    const end = start + m[0].length
    if (!memberKeys.off() && !ws.has(m[1])) continue
    if (!wholeKeys.off()) {
      const listed = text[start - 1] === '/' && out.at(-1)?.end === start - 1
      if (start > 0 && !listed && JOINED_BEFORE.test(text[start - 1])) continue
      if (JOINED_AFTER.test(text.slice(end, end + 32))) continue
    }
    out.push({ start, end, key: m[0] })
  }
  return out
}

/** A key's page: a decision's, a proposal's, else the ticket's, which a document is too. */
export function keyHref(key: string): string {
  const kind = /-([DP])\d+$/.exec(key)?.[1]
  return `/${kind === 'D' ? 'd' : kind === 'P' ? 'p' : 't'}/${key}`
}

/** Whether a key names a decision, whose answer opens in place in Markdown. */
export const isDecisionKey = (key: string) => /-D\d+$/.test(key)

/** Whether el is inside what is itself a link or a control: a key there stays text. */
export const insideControl = (el: Element) => !!el.closest('a, button, label, summary')
