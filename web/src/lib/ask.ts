// Ask from anywhere (D68 B; R241, R243): the calls the Ask dialog makes. A
// question goes on the ticket the asker is on, on another ticket found by
// key or words, or on a new question ticket: one labelled question, titled
// with the question, its first entry the question, and assigned to whom it
// asks only when that is a member, a person or an agent (a role or any
// human leaves it unassigned).

import { createContext } from 'react'
import type { MemberView, TicketRow } from '../api/types'
import { memberOf } from './addressees'
import { ownWordsFirst, plainText } from './markdown'
import { TICKET_KEY } from './needs'

/** The built-in label of a question ticket (R243); every workspace accepts it. */
export const QUESTION_LABEL = 'question'

/** A ticket's title is at most 200 characters (ticket.create). */
export const ASK_TITLE_MAX = 200

/** Where the question goes: the ticket the asker is on, another, or a new question ticket. */
export type AskAbout = 'this' | 'other' | 'new'

export interface AskPlan {
  /** The question ticket ticket.create makes first, for a new one. */
  create?: { title: string; labels: string[]; assignees: string[] }
  /** The ticket the question goes on; for a new one, the key create returns. */
  ticket?: string
  entry: { type: 'question'; body: string; fields: { addressee: string } }
  /** A question wait follows the entry: the ticket's moves wait on the answer. */
  block: boolean
}

/**
 * A question ticket's title: the first line of the question's plain words
 * (R284), its own words first (R288), cut to the title's limit; a fence's
 * line has none, and a picture's reference is no title's words (R249).
 */
export function questionTitle(text: string): string {
  const line = plainText(ownWordsFirst(text).replace(/!\[[^\]]*\]\([^)]*\)/g, ''), { lines: true }).split('\n')[0]
  return line.length <= ASK_TITLE_MAX ? line : `${line.slice(0, ASK_TITLE_MAX - 1).trimEnd()}…`
}

/**
 * The calls one Ask makes, in order. A new question ticket is never
 * blocked by its own question: its open question is the work it holds.
 */
export function askPlan(o: { about: AskAbout; ticket?: string; addressee: string; text: string; block: boolean; members: readonly MemberView[] }): AskPlan {
  const entry = { type: 'question' as const, body: o.text.trim(), fields: { addressee: o.addressee } }
  if (o.about === 'new') {
    const assignees = memberOf(o.addressee, o.members) ? [o.addressee] : []
    return { create: { title: questionTitle(o.text), labels: [QUESTION_LABEL], assignees }, entry, block: false }
  }
  return { ticket: o.ticket, entry, block: o.block }
}

/** Whom a question asks, in words: a handle, "role implementer" or "any person". */
export function askedName(addressee: string): string {
  if (addressee.startsWith('role:')) return `role ${addressee.slice(5)}`
  if (addressee === 'any_human') return 'any person'
  return addressee
}

/** The toast after asking: whom, and where the answer will show (ask-1.html, view 3). */
export function askedToast(addressee: string): string {
  return `Asked ${askedName(addressee)}. Its answer shows on the Dashboard, under You asked.`
}

/**
 * The workspaces Ask and New ticket offer (R248, R283, R284): those the
 * person may write in. The first of wanted they may write in starts chosen
 * (the page's workspace, then the one used last); with none of them, the
 * first starts, and chosen is false.
 */
export function workspaceChoice(
  memberships: readonly { workspace: string; name?: string; access: string }[],
  ...wanted: (string | undefined)[]
): { options: { value: string; label: string }[]; start?: string; chosen: boolean } {
  const mine = memberships.filter((m) => m.access === 'admin' || m.access === 'member')
  const options = mine.map((m) => ({ value: m.workspace, label: m.name ? `${m.name} (${m.workspace})` : m.workspace }))
  const pick = wanted.find((w) => mine.some((m) => m.workspace === w))
  return { options, start: pick ?? mine[0]?.workspace, chosen: pick !== undefined }
}

/** Layout's ways in to Ask and New ticket, for a page's own buttons and links (the ticket header's Ask…, ?ask). */
export const AskContext = createContext<{ ask: (ticket?: string) => void; create: () => void }>({ ask: () => {}, create: () => {} })

/**
 * The ticket key typed in Another ticket's field, in the workspace asked
 * in, if the field holds one: that ticket is read exactly (ticket.get).
 */
export function keyTyped(query: string, ws: string): string | undefined {
  const key = query.trim().toUpperCase()
  return TICKET_KEY.test(key) && key.slice(0, key.lastIndexOf('-')) === ws ? key : undefined
}

/**
 * Another ticket, found by words (ask-choices question 3 B) among the
 * first rows ticket.list gives: the tickets assigned to whom it asks
 * first, then the rest, newest change first; at most max.
 */
export function findTickets(rows: readonly TicketRow[], query: string, addressee: string, max = 6): TicketRow[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  const hit = (r: TicketRow) => words.every((w) => r.key.toLowerCase().includes(w) || r.title.toLowerCase().includes(w))
  const theirs = (r: TicketRow) => (addressee && (r.assignees ?? []).includes(addressee) ? 0 : 1)
  return rows
    .filter(hit)
    .sort((a, b) => theirs(a) - theirs(b) || (b.updated_seq ?? 0) - (a.updated_seq ?? 0))
    .slice(0, max)
}
