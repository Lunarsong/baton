// Mentions in rendered text (BAT-67; R214). @handle in an entry's text,
// outside code, names a member of the workspace. After markdown is
// rendered and sanitised, each mention of a member becomes a slot that
// shows the member's name, linking to them on Team; a handle that names no
// member stays text, as the server keeps it (unknown_mention). The rule is
// mdref's (internal/mdref/mention.go): an "@" with no letter, digit, "_",
// ".", "-", "/" or "@" just before it, then a handle ending in a letter or
// digit, not running on past 40 characters or into another "@". Capitals
// name the handle they spell (R417): "@Lead" mentions lead, and a member
// whose name is their handle shows as typed. internal/mdref/testdata/
// mentions.json holds the cases both read. Only text nodes are split and
// only elements this module makes are added, so nothing the sanitiser
// removed returns.
import type { Violation } from '../api/types'
import { guard } from './guard'

const named = guard('ui_mentions', "an @handle naming a member stays plain text instead of showing the member's name, linking to them")
const offering = guard('ui_mention_offer', 'typing @ in the composer offers no member, so a handle is typed whole, from memory')

/** How many handles one text mentions at most; any after them are text. */
export const MENTIONS_MAX = 20

const MENTION = /(^|[^A-Za-z0-9_.\-/@])@([A-Za-z0-9](?:[A-Za-z0-9._-]{0,38}[A-Za-z0-9])?)/g
const RUNS_ON = /[A-Za-z0-9_@]/
const SKIP = new Set(['A', 'CODE', 'PRE', 'BUTTON', 'KBD'])

/** A mention in one run of text: the handle, as typed, where its "@" is and where it ends. */
export interface Mention {
  /** The handle it names, in lower case. */
  handle: string
  /** The handle as the writer typed it. */
  typed: string
  at: number
  end: number
}

/** The mentions in one run of text, in order. */
export function mentionsIn(s: string): Mention[] {
  const out: Mention[] = []
  if (!s.includes('@')) return out
  for (const m of s.matchAll(MENTION)) {
    const at = (m.index ?? 0) + m[1].length
    const end = at + 1 + m[2].length
    if (end < s.length && RUNS_ON.test(s[end])) continue
    out.push({ handle: m[2].toLowerCase(), typed: m[2], at, end })
  }
  return out
}

/** root's text nodes outside links, code and buttons that hold a mention. */
function textRuns(root: Element): { node: Text; mentions: Mention[] }[] {
  const walker = root.ownerDocument.createTreeWalker(root, 4 /* NodeFilter.SHOW_TEXT */)
  const out: { node: Text; mentions: Mention[] }[] = []
  for (let n = walker.nextNode(); n; n = walker.nextNode()) {
    let skip = false
    for (let p = n.parentElement; p && p !== root.parentElement; p = p.parentElement) {
      if (SKIP.has(p.tagName) || p.dataset.mention !== undefined || p.dataset.diagram !== undefined) {
        skip = true
        break
      }
    }
    if (skip) continue
    const mentions = mentionsIn(n.nodeValue ?? '')
    if (mentions.length > 0) out.push({ node: n as Text, mentions })
  }
  return out
}

/** The distinct handles root's text mentions, in the order each first appears, at most MENTIONS_MAX. */
export function mentionHandles(root: Element): string[] {
  const out: string[] = []
  for (const r of textRuns(root)) {
    for (const m of r.mentions) if (!out.includes(m.handle) && out.length < MENTIONS_MAX) out.push(m.handle)
  }
  return out
}

/** A slot a mention's link is drawn in, the member it names and the handle as typed. */
export interface MentionSlot {
  slot: HTMLElement
  handle: string
  typed: string
}

/**
 * Replaces each mention of a member (members, by handle) in root's text
 * with an empty slot, data-mention naming the handle and data-typed the
 * handle as typed, and returns every slot in root, those made before
 * included. A handle that names no member,
 * or a member's after the text's first MENTIONS_MAX distinct handles,
 * members or not (as the server counts them, R393), stays text.
 */
export function mentionSlots(root: Element, members: ReadonlySet<string>): MentionSlot[] {
  if (named.off() || members.size === 0) return []
  const doc = root.ownerDocument
  const seen = new Set(mentionedBefore(root))
  for (const { node, mentions } of textRuns(root)) {
    const s = node.nodeValue ?? ''
    const frag = doc.createDocumentFragment()
    let at = 0
    for (const m of mentions) {
      if (!seen.has(m.handle) && seen.size < MENTIONS_MAX) seen.add(m.handle)
      if (!members.has(m.handle) || !seen.has(m.handle)) continue
      if (m.at > at) frag.append(doc.createTextNode(s.slice(at, m.at)))
      const slot = doc.createElement('span')
      slot.dataset.mention = m.handle
      slot.dataset.typed = m.typed
      frag.append(slot)
      at = m.end
    }
    if (at === 0) continue
    if (at < s.length) frag.append(doc.createTextNode(s.slice(at)))
    node.replaceWith(frag)
  }
  return [...root.querySelectorAll<HTMLElement>('span[data-mention]')].map((slot) => ({ slot, handle: slot.dataset.mention!, typed: slot.dataset.typed ?? slot.dataset.mention! }))
}

function mentionedBefore(root: Element): string[] {
  return [...root.querySelectorAll<HTMLElement>('span[data-mention]')].map((e) => e.dataset.mention!)
}

/** A run of plain text: words, or a mention of a member by handle, with the handle as typed. */
export type MentionPart = { text: string } | { handle: string; typed: string }

/**
 * A plain text's runs, as a document comment shows them (R390): its text
 * is not Markdown, only each mention of a member (members, by handle) is
 * split out to be drawn as a link. A handle that names no member, or a
 * member's after the text's first MENTIONS_MAX distinct handles, members
 * or not (as the server counts them, R393), stays text.
 */
export function mentionParts(s: string, members: ReadonlySet<string>): MentionPart[] {
  if (named.off() || members.size === 0) return s ? [{ text: s }] : []
  const out: MentionPart[] = []
  const seen = new Set<string>()
  let at = 0
  for (const m of mentionsIn(s)) {
    if (!seen.has(m.handle) && seen.size < MENTIONS_MAX) seen.add(m.handle)
    if (!members.has(m.handle) || !seen.has(m.handle)) continue
    if (m.at > at) out.push({ text: s.slice(at, m.at) })
    out.push({ handle: m.handle, typed: m.typed })
    at = m.end
  }
  if (at < s.length) out.push({ text: s.slice(at) })
  return out
}

// The notice after a save (R399): a handle that names no member stays text
// and tells no one, and the write's answer says so with unknown_mention,
// whose detail opens with the handles ("@a, @b name no member of …").

/** The notice for a save's warnings: "@ghost is not a member here, so nobody was told."; none without unknown_mention. */
export function unknownMentionNotice(warnings: readonly Violation[] | null | undefined): string | undefined {
  const handles: string[] = []
  for (const w of warnings ?? []) {
    if (w.code !== 'unknown_mention') continue
    const head = (w.detail ?? '').split(/ names? no member/)[0]
    for (const m of head.matchAll(/@([a-z0-9][a-z0-9._-]*)/g)) if (!handles.includes(m[1])) handles.push(m[1])
  }
  if (!handles.length) return undefined
  const ats = handles.map((h) => `@${h}`)
  const list = ats.length === 1 ? ats[0] : `${ats.slice(0, -1).join(', ')} and ${ats[ats.length - 1]}`
  return `${list} ${ats.length === 1 ? 'is not a member' : 'are not members'} here, so nobody was told.`
}

/** Shows the notice, quietly, when a save's answer carries unknown_mention: every save that can name a handle routes its answer here. */
export function noteUnknownMentions(show: (text: string, tone: 'info') => void, answer: unknown): void {
  const warnings = (answer as { warnings?: unknown } | null | undefined)?.warnings
  const text = Array.isArray(warnings) ? unknownMentionNotice(warnings as Violation[]) : undefined
  if (text) show(text, 'info')
}

/**
 * What a mention's link shows after its "@": the member's name, or, for a
 * member whose name is their handle or who has none, the handle as typed
 * (R417), so "@Coord-1" stays "@Coord-1".
 */
export function mentionName(name: string | undefined, handle: string, typed: string): string {
  return name && name !== handle ? name : typed
}

/** Team's page for a member of workspace ws, its row open. */
export function memberHref(ws: string, handle: string): string {
  return `/team?ws=${encodeURIComponent(ws)}&open=${encodeURIComponent(handle)}`
}

// The composer's offer: typing "@" offers the workspace's members, and
// choosing one writes "@handle " in place of what was typed.

/** A member the composer offers: its handle, and the name it shows. */
export interface OfferedMember {
  handle: string
  display_name: string
}

/**
 * The members typing "@" offers a writer, in any text a person writes on a
 * ticket: every member of the workspace, people and agents, but the writer.
 */
export function mentionable<M extends OfferedMember>(members: readonly M[] | null | undefined, self: string | undefined): M[] {
  return (members ?? []).filter((m) => m.handle !== self)
}

/** How many members the offer lists at most. */
export const OFFER_MAX = 8

// An "@" where a mention may start (mdref's rule for the character before
// it), then what is typed of a handle or a name, up to the caret.
const TYPING = /(^|[^A-Za-z0-9_.\-/@])@([A-Za-z0-9._-]{0,40})$/
const HANDLE_CHAR = /[A-Za-z0-9._-]/

/** A mention being typed: where its "@" is, where its word ends and what is typed of it. */
export interface MentionQuery {
  at: number
  end: number
  partial: string
}

/** The mention being typed at caret in text, if one is. */
export function mentionQuery(text: string, caret: number): MentionQuery | undefined {
  if (offering.off()) return undefined
  const m = TYPING.exec(text.slice(0, caret))
  if (!m) return undefined
  let end = caret
  while (end < text.length && HANDLE_CHAR.test(text[end])) end++
  return { at: m.index + m[1].length, partial: m[2], end }
}

/**
 * The members offered for what is typed after "@": those whose handle
 * starts with it, the handle typed whole first, then those with a word of
 * the name that does, ignoring case, in the members' order, at most
 * OFFER_MAX.
 */
export function offerMembers<M extends OfferedMember>(members: readonly M[], partial: string): M[] {
  const p = partial.toLowerCase()
  const byHandle = members.filter((m) => m.handle.startsWith(p))
  byHandle.sort((a, b) => Number(b.handle === p) - Number(a.handle === p))
  const byName = members.filter((m) => !m.handle.startsWith(p) && m.display_name.toLowerCase().split(/\s+/).some((w) => w.startsWith(p)))
  return [...byHandle, ...byName].slice(0, OFFER_MAX)
}

/** The edit that writes "@handle " over the mention being typed, the caret after its space. */
export function offerEdit(text: string, q: MentionQuery, handle: string): { from: number; to: number; insert: string; start: number; end: number } {
  const spaced = text[q.end] === ' '
  const insert = `@${handle}${spaced ? '' : ' '}`
  const caret = q.at + insert.length + (spaced ? 1 : 0)
  return { from: q.at, to: q.end, insert, start: caret, end: caret }
}
