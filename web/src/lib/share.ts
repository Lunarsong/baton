// Sharing a decision or an approval (R406 part 4): who may share, whom a
// share names, and the leanings in words. The Share panel and the
// weigh-in card read these.

import type { components } from '../api/schema'
import { memberGroups } from '../ui/picker/groups'
import type { PickerGroup } from '../ui/picker/types'
import { andWords, visible, type CardDraft, type Viewer } from './decisions'

type DecisionView = components['schemas']['DecisionView']
type Member = components['schemas']['MemberView']

/** A share as either subject has it: with whom, at which level, by whom. */
export interface Share {
  to: string
  level: string
  by: string
}

/** A leaning by name: an option key, or approve / send_back; or a decision's Other, the person's own words (R422). */
export interface Leaning {
  by: string
  choice: string
  line?: string
  other?: boolean
}

/** Whether party (a handle or role:<label>) names the viewer. */
export function namesViewer(party: string, v: Pick<Viewer, 'handle' | 'roles'>): boolean {
  return party.startsWith('role:') ? v.roles.includes(party.slice(5)) : party === v.handle
}

/** The weigh-in share that names the viewer, when it is how they are asked. */
export function weighInShare(shared: readonly Share[] | null | undefined, v: Pick<Viewer, 'handle' | 'roles'>): Share | undefined {
  return (shared ?? []).find((s) => s.level === 'weigh_in' && namesViewer(s.to, v))
}

/** Whether a decision asks the viewer (addressed, by a role they hold, or delegated to them). */
export function asksViewer(d: Pick<DecisionView, 'addressee' | 'addressees' | 'delegated_to'>, v: Viewer): boolean {
  const asks = d.addressees?.length ? d.addressees : [d.addressee]
  return asks.some((a) => namesViewer(a, v) || (a === 'any_human' && v.human)) || (!!d.delegated_to && namesViewer(d.delegated_to, v))
}

/**
 * The viewer's weigh-in on an open decision: the share, when they are asked
 * only that. An admin answers it once it has escalated, as escalation lets
 * them (R406 part 1): the card is then an answer.
 */
export function decisionWeighIn(d: DecisionView, v: Viewer): Share | undefined {
  if (d.state !== 'open' && d.state !== 'delegated') return undefined
  if (d.escalated_at && v.human && v.access === 'admin') return undefined
  const s = weighInShare(d.shared, v)
  return s && !asksViewer(d, v) ? s : undefined
}

/** Whether the viewer may share a decision: its raiser, a person it asks or its delegate, or an admin. */
export function mayShareDecision(d: DecisionView, v: Viewer): boolean {
  if (d.state !== 'open' && d.state !== 'delegated') return false
  if (v.access !== 'admin' && v.access !== 'member') return false
  return d.raised.by.handle === v.handle || (v.human && (v.access === 'admin' || asksViewer(d, v)))
}

/**
 * Whom to share with, as the grouped picker draws them (BAT-226): People
 * who can write, then the roles such a person holds ("designer · 4
 * people"), never an agent, which is asked through a role it holds; less
 * those named in except.
 */
export function shareChoices(members: readonly Member[], except: readonly string[]): PickerGroup[] {
  return memberGroups(members, { kinds: ['people', 'roles'], canHold: (m) => m.access === 'admin' || m.access === 'member' })
    .map((g) => ({ ...g, options: g.options.filter((o) => !except.includes(o.value)) }))
    .filter((g) => g.options.length > 0)
}

/** A party in words: role:designer → designer. */
export function partyWord(p: string): string {
  return p.startsWith('role:') ? p.slice(5) : p
}

/**
 * The decider's line over the options: "Weighing in: designer, 4 of 4 ·
 * 2 lean B, 1 leans A, omar suggests something else" (who is asked, how
 * many have leaned, then the leanings by choice, most first, then by name
 * those who lean toward Other; R422).
 */
export function leaningSummary(shared: readonly Share[] | null | undefined, leanings: readonly Leaning[], asked: number, word: (choice: string) => string = (c) => c): string {
  const parties = (shared ?? []).filter((s) => s.level === 'weigh_in').map((s) => partyWord(s.to))
  if (parties.length === 0 && leanings.length === 0) return ''
  const counts = new Map<string, number>()
  for (const l of leanings) if (!l.other) counts.set(l.choice, (counts.get(l.choice) ?? 0) + 1)
  const by = [...counts.entries()].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).map(([c, n]) => `${n} ${n === 1 ? 'leans' : 'lean'} ${word(c)}`)
  const others = leanings.filter((l) => l.other).map((l) => l.by)
  if (others.length) by.push(`${andWords(others)} ${others.length === 1 ? 'suggests' : 'suggest'} something else`)
  const head = `${parties.join(', ')}, ${leanings.length} of ${Math.max(asked, leanings.length)}`
  return by.length ? `${head} · ${by.join(', ')}` : head
}

/** How many people a decision's weigh-in shares reach: a role counts its holders. */
export function weighInCount(shared: readonly Share[] | null | undefined, members: readonly Member[]): number {
  const people = new Set<string>()
  for (const s of shared ?? []) {
    if (s.level !== 'weigh_in') continue
    if (!s.to.startsWith('role:')) {
      people.add(s.to)
      continue
    }
    for (const m of members) if ((m.roles ?? []).includes(s.to.slice(5))) people.add(m.handle)
  }
  return people.size
}

/**
 * A weigh-in's decision.lean body (R422): the option with its line, or
 * Other's words alone; undefined until there is one to send.
 */
export function leanBody(dr: Pick<CardDraft, 'mode' | 'option' | 'text' | 'comment'>): { option: string; line?: string } | { other: string } | undefined {
  if (dr.mode === 'other') return visible(dr.text) ? { other: dr.text } : undefined
  if (!dr.option) return undefined
  return { option: dr.option, line: dr.comment.trim() || undefined }
}

/** A person's leaning as the decision keeps it: an option with its line, or Other's words. */
export type SavedLeaning = { option: string; line?: string } | { other: string | true }

/** The person's saved leaning, read from the decision's leanings (BAT-209): what they last sent. */
export function savedLeaning(leanings: readonly { by: string; option?: string; line?: string; other?: string }[] | null | undefined, handle: string): SavedLeaning | undefined {
  const l = (leanings ?? []).find((x) => x.by === handle)
  if (!l) return undefined
  if (l.other !== undefined && !l.option) return { other: l.other }
  return l.option ? { option: l.option, line: l.line || undefined } : undefined
}

/** A card's read cuts Other's words to 280 bytes. */
const OTHER_CUT_BYTES = 280

/**
 * The draft says what is saved already: Send waits for a change (BAT-209).
 * sent is what this page last sent: a card's read cuts a long Other, so
 * words the server kept whole match the cut ones only as what was sent.
 */
export function leanSame(saved: SavedLeaning | undefined, dr: Pick<CardDraft, 'mode' | 'option' | 'text' | 'comment'>, sent?: ReturnType<typeof leanBody>): boolean {
  const b = leanBody(dr)
  if (!saved || !b) return false
  if ('other' in saved) {
    if (!('other' in b)) return false
    if (saved.other === true || b.other.trim() === saved.other.trim()) return true
    const cut = new TextEncoder().encode(saved.other).length >= OTHER_CUT_BYTES - 4 && b.other.startsWith(saved.other)
    return cut && !!sent && 'other' in sent && sent.other === b.other
  }
  return 'option' in b && b.option === saved.option && (b.line ?? '') === (saved.line ?? '').trim()
}

/** The card's draft at the saved leaning, as the person left it. */
export function leanDraft(saved: SavedLeaning, base: CardDraft): CardDraft {
  if ('other' in saved) return { ...base, mode: 'other', option: '', text: saved.other === true ? base.text : saved.other }
  return { ...base, mode: 'option', option: saved.option, comment: saved.line ?? '' }
}

/**
 * The weigh-in bar's words: the saved leaning while the draft says it, the
 * draft not yet sent (its words alone, where the choice is the one sent), or what the card holds; "Already sent" when the
 * server found nothing new in a Send (BAT-209).
 */
export function leanBarText(saved: SavedLeaning | undefined, by: string, dr: Pick<CardDraft, 'mode' | 'option'> & { comment?: string }, o: { same?: boolean; unchanged?: boolean } = { same: true }): string {
  const savedOther = !!saved && 'other' in saved
  if (saved && o.unchanged) return savedOther ? `Already sent: you suggest something else. ${by} sees your words with your name.` : `Already sent: you lean ${(saved as { option: string }).option}. ${by} sees it with your name.`
  if (saved && o.same !== false) return savedOther ? `You suggest something else. ${by} sees your words with your name; change it until it is answered.` : `You lean ${(saved as { option: string }).option}. ${by} sees it with your name; change it until it is answered.`
  const now = dr.mode === 'other' ? 'You suggest something else' : dr.option ? `You lean ${dr.option}` : ''
  // What was sent, with other words: the choice stands as sent, only the words wait.
  if (savedOther && dr.mode === 'other') return `You suggest something else. Your new words aren’t sent yet; ${by} still sees the old ones.`
  if (saved && !savedOther && dr.mode !== 'other' && dr.option === (saved as { option: string }).option) {
    const why = !dr.comment?.trim() ? `You took your reason out, not sent yet; ${by} still sees it.` : (saved as { line?: string }).line ? `Your new reason isn’t sent yet; ${by} still sees the old one.` : `Your reason isn’t sent yet; ${by} sees none.`
    return `You lean ${dr.option}. ${why}`
  }
  if (saved && now) return `${now}, not sent yet; ${by} still sees ${savedOther ? 'something else' : (saved as { option: string }).option}.`
  return now || 'Choose the option you lean toward, or Other.'
}
