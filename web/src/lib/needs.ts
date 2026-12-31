// What waits on the viewer (slice 2c plan, sections 0 and 6): the one
// count, its breakdown, the page title's prefix, and the words the Dashboard's
// rows say. Every count on screen reads needs.get (ruling 21); nothing here
// counts on the client.
import { behindWords } from './behind'
import type { CheckRow, HandoffBrief, MemberView, NeedsCounts, NeedsSection, OwedRow } from '../api/types'
import { spanWords } from './claims'
import { proposalLink } from './docProposal'
import { docHref } from './docs'
import { ago } from './format'
import { guard } from './guard'
import { plainText } from './markdown'
import { reviewHref } from './review'
import { decisionsHref } from './dashboard'

const countInTitle = guard('ui_count_visible', 'the page title carries no count, so a background tab never shows what waits')
const countUnknown = guard('ui_count_unknown', 'a count not read yet, or that could not be read, shows 0, claiming nothing waits')
const countPartial = guard('ui_count_partial', 'a count a busy server read in part shows as whole, with no word of the section it left out')
const unreadShown = guard('ui_needs_unread', 'a section a busy server left unread shows as empty, claiming nothing waits there')

/** The Dashboard's sections; You asked folds under Decide and Answer, read and retried on its own as section=asked. News comes only with since, which the web never sends. */
export type SectionName = Exclude<NeedsSection['section'], 'asked' | 'news'>
export type ActionSection = OwedRow['section']
/** The count as needs.get?fields=counts reads it, with the sections a busy server left unread (R225). */
export type CountsRead = NeedsCounts & { unread?: readonly string[] | null }

/** The sections that count, in the Dashboard's order; then Check and FYI. */
export const ACTION_SECTIONS: readonly ActionSection[] = ['decide', 'ratify', 'approve', 'answer', 'unblock', 'review']

const reviewRowGuard = guard('ui_needs_review_row', 'a Review row says when it goes stale, how long it has been in its state, and whose it is: a role, or yours and who moved it in')
const reviewAnyoneGuard = guard('ui_review_anyone', "a Review row that waits on any person reads from its owed_by any_human as for anyone here, never for you")
const staleSpanGuard = guard('ui_stale_span', "a stale Check row's title says its span from the row's span_s, in the board badge's words, never from the server's text")
const staleFoldGuard = guard('ui_check_stale_fold', "a Not moved Check row that is stale too says only its Not moved reason, and offers only to move it")
const groupLineGuard = guard('ui_check_group_line', "a Check group's line reads as one ticket's row, its count as how many times")
const arcRowGuard = guard('ui_needs_arc_asker', "a project's plan reads as sent by its planner, not as asked for by the one it waits on")
const claimRowGuard = guard('ui_check_claim_words', "a claim's Check row says what happened to the agent's claim and on what, why, and where the person acts")

/** How near a Review row's stale moment must be for the row to say it: within a day. */
export const REVIEW_SOON_MS = 24 * 60 * 60_000

/** A short span: "20 min", "3 h", "1 d". */
function shortSpan(ms: number): string {
  const min = Math.floor(Math.max(0, ms) / 60_000)
  if (min < 60) return `${Math.max(1, min)} min`
  const h = Math.floor(min / 60)
  return h < 24 ? `${h} h` : `${Math.floor(h / 24)} d`
}

/** "in review", "in Awaiting review": a state's label after "in", a label that starts with "In" kept as one phrase. */
export function inState(label: string): string {
  return /^in /i.test(label) ? `in ${label.slice(3)}` : `in ${label}`
}

/**
 * A Review row's meta words (needs-3.html): when it goes stale, said only
 * within a day of it or once past ("Stale in 4 h", "Stale for 2 h"); how
 * long it has been in its state ("in review 1 d"); and whose it is, "for
 * reviewer" when it waits on a role the viewer acts in, "for anyone here,
 * from impl-2" when it waits on any person of the workspace (owed_by
 * any_human, R233), else "for you, from impl-2", who moved it in.
 */
export function reviewWords(r: Pick<OwedRow, 'due_at' | 'overdue' | 'since' | 'state' | 'owed_by' | 'by'>, now: number, stateName: (key: string) => string = (k) => k): { stale?: string; age: string; whose?: string } {
  const age = `${r.state ? inState(stateName(r.state)) : 'in review'} ${shortSpan(now - r.since)}`
  if (reviewRowGuard.off()) return { age }
  let stale: string | undefined
  if (r.due_at && (r.overdue || r.due_at <= now)) stale = `Stale for ${shortSpan(now - r.due_at)}`
  else if (r.due_at && r.due_at - now <= REVIEW_SOON_MS) stale = `Stale in ${shortSpan(r.due_at - now)}`
  const role = r.owed_by?.startsWith('role:') ? r.owed_by.slice(5) : undefined
  const whom = r.owed_by === 'any_human' && !reviewAnyoneGuard.off() ? 'anyone here' : 'you'
  return { stale, age, whose: role ? `for ${role}` : r.by ? `for ${whom}, from ${r.by}` : `for ${whom}` }
}

/** How long a Review row's ask may be, in characters, before it is cut with an ellipsis. */
export const ASK_CHARS = 80

/**
 * A Review row's ask (needs-3.html: impl-1 asks: “3 findings fixed”): the
 * ticket's last hand-off, from ticket.get's current view, by whom and where
 * the work stopped, cut to ASK_CHARS. Only a hand-off written by the time
 * the ticket came into its review state asks for that review.
 */
export function askWords(h: Pick<HandoffBrief, 'by' | 'stopped_at' | 'created_at'> | undefined, since: number): string | undefined {
  if (!h?.stopped_at || !h.by.handle || h.created_at > since) return undefined
  const chars = [...h.stopped_at.trim()]
  const text = chars.length > ASK_CHARS ? `${chars.slice(0, ASK_CHARS - 1).join('').trimEnd()}…` : chars.join('')
  return `${h.by.handle} asks: “${text}”`
}

/**
 * Who else holds the role a Review row waits on (needs-3.html: "rev-1 also
 * holds this role"), from member.list: the workspace's members with that
 * role, the viewer aside. A member row cut to its first role labels counts
 * by the labels it lists.
 */
export function alsoHoldsWords(owedBy: string | undefined, members: readonly Pick<MemberView, 'handle' | 'roles'>[] | null | undefined, me: string): string | undefined {
  if (!owedBy?.startsWith('role:') || !members) return undefined
  const label = owedBy.slice(5)
  const others = members.filter((m) => m.handle !== me && (m.roles ?? []).includes(label)).map((m) => m.handle)
  if (others.length === 0) return undefined
  if (others.length === 1) return `${others[0]} also holds this role`
  if (others.length === 2) return `${others[0]} and ${others[1]} also hold this role`
  return `${others[0]} and ${others.length - 1} others also hold this role`
}
export const SECTIONS: readonly SectionName[] = [...ACTION_SECTIONS, 'check', 'fyi']

/** Each section's name on screen. */
export const SECTION_NAMES: Record<SectionName, string> = {
  decide: 'Decide',
  ratify: 'Ratify',
  approve: 'Approve',
  answer: 'Answer',
  unblock: 'Unblock',
  review: 'Review',
  check: 'Check',
  fyi: 'FYI',
}

/** An empty section's one line ("Ratify · Nothing to ratify."). */
export const SECTION_EMPTY: Record<SectionName, string> = {
  decide: 'Nothing to decide.',
  ratify: 'Nothing to ratify.',
  approve: 'Nothing to approve.',
  answer: 'Nothing to answer.',
  unblock: 'Nothing waits on you to unblock it.',
  review: 'Nothing to review. Work in a review state that waits on you or your role comes here.',
  check: 'Nothing to check.',
  fyi: 'Nothing new since you last looked.',
}

/** The verb of each counted section in the breakdown: "8 to approve". */
export const VERBS: Record<Exclude<SectionName, 'fyi'>, string> = {
  decide: 'to decide',
  ratify: 'to ratify',
  approve: 'to approve',
  answer: 'to answer',
  unblock: 'to unblock',
  review: 'to review',
  check: 'to check',
}

/**
 * The count's breakdown, as the bar's tooltip and its description say it
 * (R107): "2 to decide · 8 to approve · 2 to answer · 4 to unblock · 3 to
 * check". FYI and what the viewer asked of others are never counted.
 */
export function breakdown(c: CountsRead | undefined): string {
  if (!c) return 'Not counted yet'
  const parts = (Object.keys(VERBS) as (keyof typeof VERBS)[]).filter((k) => (c[k] ?? 0) > 0).map((k) => `${c[k]} ${VERBS[k]}`)
  const left = uncounted(c)
  if (left.length) parts.push(`${left.map((k) => SECTION_NAMES[k]).join(' and ')} not read: the server is busy`)
  return parts.length ? parts.join(' · ') : 'Nothing waits on you'
}

/** The counted sections a busy server left unread: the one count leaves them out (R225). */
function uncounted(c: CountsRead): (keyof typeof VERBS)[] {
  if (countPartial.off()) return []
  return (c.unread ?? []).filter((k): k is keyof typeof VERBS => Object.hasOwn(VERBS, k))
}

/** Whether the count leaves out a counted section a busy server did not read. */
export function partialCount(c: CountsRead | undefined): boolean {
  return !!c && uncounted(c).length > 0
}

/** The count as the bar draws it: the number, "3+" when a busy server read it in part, or "–" while it is not known (never 0). */
export function countText(c: CountsRead | undefined): string {
  if (!c) return countUnknown.off() ? '0' : '–'
  return partialCount(c) ? `${c.total}+` : String(c.total)
}

/** An unread section's one line, before its Retry (R225). */
export const UNREAD_LINE = 'Not read in time: the server is busy.'

/** The sections a busy server left unread (R225): each shows UNREAD_LINE with Retry, never as empty. */
export function unreadOf(unread: readonly string[] | null | undefined): ReadonlySet<string> {
  return new Set(unreadShown.off() ? [] : (unread ?? []))
}

/**
 * The page's title with the count before it, "(19) Board · Baton", so a
 * background tab shows what waits; none while the count is unknown or 0.
 * A count a busy server read in part (partial) is marked as the bar marks
 * it, "(3+)", at 0 too (R225).
 */
export function titleWithCount(title: string, total: number | undefined, partial = false): string {
  if (countInTitle.off() || total === undefined || total < 0 || (total === 0 && !partial)) return title
  return `(${total}${partial ? '+' : ''}) ${title}`
}

/**
 * The bar's accessible name, its words then the count after a comma, as
 * Decide's was ("the Dashboard, 19"; R136's BAR-10): a voice user's "click Needs
 * me" finds it.
 */
export function needsName(c: CountsRead | undefined): string {
  return `Dashboard, ${countText(c)}`
}

/**
 * The events that can change what waits on the viewer: an open page's feed
 * hears them and the bar reads its count again at once. A workspace feed's
 * events carry no audience, so the type decides; a question is an entry.
 */
export function changesCount(type: string): boolean {
  return /^(decision|proposal|enrolment|wait|item)\./.test(type) || type === 'ticket.transitioned' || type === 'ticket.created' || type === 'entry.appended' || type === 'entry.state_set'
}

/** "Overdue 1 h": how long past its due time a row is. */
export function overdueText(dueAt: number, now: number): string {
  const d = Math.max(0, now - dueAt)
  const min = Math.floor(d / 60_000)
  if (min < 60) return `Overdue ${Math.max(1, min)} min`
  const h = Math.floor(min / 60)
  if (h < 24) return `Overdue ${h} h`
  return `Overdue ${Math.floor(h / 24)} d`
}

/** "10 min left", "2 h left": a row due soon, as a request's last minutes. */
export function leftText(dueAt: number, now: number): string {
  const d = dueAt - now
  if (d <= 0) return 'expired'
  const min = Math.ceil(d / 60_000)
  if (min < 60) return `${min} min left`
  return `${Math.round(min / 60)} h left`
}

/** "waited 4 days", "waited 3 h": how long an approval has waited. */
export function waitedText(since: number, now: number): string {
  const d = Math.max(0, now - since)
  const min = Math.floor(d / 60_000)
  if (min < 60) return `waited ${Math.max(1, min)} min`
  const h = Math.floor(min / 60)
  if (h < 24) return `waited ${h} h`
  const days = Math.floor(h / 24)
  return `waited ${days} ${days === 1 ? 'day' : 'days'}`
}

/** "since 3 h", "since yesterday": how long a wait has stood. */
export function sinceText(since: number, now: number): string {
  const d = Math.max(0, now - since)
  const min = Math.floor(d / 60_000)
  if (min < 60) return `since ${Math.max(1, min)} min`
  const h = Math.floor(min / 60)
  if (h < 24) return `since ${h} h`
  return h < 48 ? 'since yesterday' : `since ${Math.floor(h / 24)} days`
}

/** Whether a row is due within the hour: its time left is said in the warning's tone. */
export function dueSoon(r: Pick<OwedRow, 'due_at' | 'overdue'>, now: number): boolean {
  return !r.overdue && !!r.due_at && r.due_at - now < 60 * 60_000
}

/** A party as words: "you", "role reviewer", "any person", or a handle. */
export function partyWords(party: string | undefined, me: string): string {
  if (!party) return ''
  if (party === me) return 'you'
  if (party === 'any_human') return 'any person'
  if (party.startsWith('role:')) return `role ${party.slice(5)}`
  return party
}

/**
 * Whom a Decide or Approve row is for (R406), its first fact: "for you",
 * "for you, as designer" (a role the viewer holds), "for you, as impl-1’s
 * person" (an agent the viewer answers for sent it), or, not asked of the
 * viewer (escalated to them, or on a quiet line), "for lead". A project's
 * plan or outcome says "for you, as you asked for it" (BAT-245). A decision
 * asking several names each, the viewer's part first: "for you and
 * designer", "for you, as designer, and lead", "for lead and designer".
 */
export function forWords(r: Pick<OwedRow, 'kind' | 'for' | 'owed_by' | 'asked_by' | 'by' | 'addressees' | 'addressees_omitted' | 'shared_by' | 'lean'>, me: string): string {
  if (r.kind !== 'decision' && r.kind !== 'approval' && r.kind !== 'proposal') return ''
  // Shared with the viewer (R406 part 4): asked their view, or to decide.
  if (r.lean && r.shared_by) return `${r.shared_by} asks your view`
  if (r.shared_by && r.for) return `for you, shared by ${r.shared_by}`
  // A project's plan or outcome (BAT-245): the person who asked for the plan, or whose agent did; asked of everyone who may approve it, it says no name.
  if (r.kind === 'approval' && r.owed_by === 'arcs_approvers') return ''
  if (r.asked_by && r.for && !arcRowGuard.off()) return r.for === 'person' ? `for you, as ${r.asked_by}’s person` : r.asked_by === me ? 'for you, as you asked for it' : 'for you'
  if (r.kind === 'decision' && r.addressees && r.addressees.length + (r.addressees_omitted ?? 0) > 1) {
    // owed_by names the viewer's part when the row is theirs (for set); a
    // fit that cut it to a prefix and "…" leaves the part whole in the list.
    const cut = r.owed_by?.endsWith('…') && r.owed_by.slice(0, -1)
    const part = (cut && r.addressees.findLast((a) => a.startsWith(cut))) || r.owed_by
    // Asked of no one the viewer is (agents only, every person's), it is
    // simply theirs: owed_by is then the first, not their part.
    if (r.for === 'you' && part !== me) return 'for you'
    // The row's fit counts those it cut.
    const word = (a: string) => (a === me ? 'you' : a === 'any_human' ? 'any person' : a.startsWith('role:') ? a.slice(5) : a)
    const others = [...r.addressees.filter((a) => !r.for || a !== part).map(word), ...(r.addressees_omitted ? [`${r.addressees_omitted} more`] : [])]
    const join = (w: string[]) => (w.length < 2 ? (w[0] ?? '') : `${w.slice(0, -1).join(', ')} and ${w[w.length - 1]}`)
    if (r.for === 'role' && part?.startsWith('role:')) return `for you, as ${part.slice(5)}, and ${join(others)}`
    return r.for ? `for ${join(['you', ...others])}` : `for ${join(others)}`
  }
  switch (r.for) {
    case 'you':
      return 'for you'
    case 'role':
      return r.owed_by?.startsWith('role:') ? `for you, as ${r.owed_by.slice(5)}` : 'for you'
    case 'person':
      return r.by ? `for you, as ${r.by}’s person` : 'for you'
  }
  const whom = partyWords(r.owed_by, me)
  return whom ? `for ${whom}` : ''
}

/**
 * Decide's and Approve's quiet line (R406): what the viewer may still
 * answer or approve that is asked of someone else, never counted. "2 more
 * you may answer, asked of lead." and "1 waits on lead.", naming at most
 * three, most first; the server names a fourth when there are more:
 * "lead, sam, ines and others".
 */
export function quietWords(section: 'decide' | 'approve', n: number, of: readonly string[] | null | undefined, me: string): string {
  const names = (of ?? []).map((p) => partyWords(p, me)).filter(Boolean)
  const whom =
    names.length === 0 ? '' : names.length === 1 ? names[0] : names.length > 3 ? `${names.slice(0, 3).join(', ')} and others` : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`
  if (section === 'decide') return whom ? `${n} more you may answer, asked of ${whom}.` : `${n} more you may answer.`
  return whom ? `${n} ${n === 1 ? 'waits' : 'wait'} on ${whom}.` : `${n} more you may approve.`
}

/**
 * Where a row's link goes: a decision's card, a ticket's review step for an
 * approval, a request's or proposal's card, the question on its ticket, or
 * the ticket. The review step is asked for with ?review&from=needs, which
 * the ticket page resolves against its own workflow (the row names no
 * state), and whose Next follows the Dashboard's Approve. A question waiting on
 * the viewer opens the composer on it (?reply=); one the viewer asked, a
 * You asked row (asked), opens the ticket at its answer, or at the question
 * while it names none, and never a composer: Reply is the way there (R270).
 * An approval one is asked only to weigh in on (lean, "lead asks your view")
 * opens the ticket, where its weigh-in card is: there is no move of theirs
 * to review, and ?review would open the move picker instead (R406 part 4).
 */
export function rowHref(r: OwedRow, asked = false): string {
  switch (r.kind) {
    case 'decision':
    case 'ratification':
      return r.object ? `/d/${r.object}` : r.ticket ? `/t/${r.ticket}` : decisionsHref()
    case 'approval':
      if (r.lean && r.ticket) return `/t/${r.ticket}`
      return r.ticket ? reviewHref(r.ticket, 'needs') : decisionsHref('?tab=approve')
    case 'enrolment_request':
      return r.object ? `/approve/${r.object}` : '/approve'
    case 'proposal':
      return r.object ? proposalLink({ key: r.object, operation: r.operation, doc: r.doc }) : decisionsHref('?tab=approve')
    case 'question': {
      if (!r.ticket) return '/'
      if (asked) {
        const at = r.answer?.entry ?? r.object
        return at ? `/t/${r.ticket}#entry-${at}` : `/t/${r.ticket}`
      }
      return `/t/${r.ticket}${r.object ? `?reply=${encodeURIComponent(r.object)}` : ''}`
    }
    default: {
      const target = assignTarget(r)
      if (target) return `/t/${target}`
      return r.ticket ? `/t/${r.ticket}` : '/'
    }
  }
}

/**
 * A ticket wait on a ticket nobody is assigned: the target to assign
 * ("Assign PA-8: PA-16 waits on it", ruling 29), else undefined.
 */
export function assignTarget(r: Pick<OwedRow, 'kind' | 'what'>): string | undefined {
  if (r.kind !== 'ticket') return undefined
  return /^Assign ([A-Z][A-Z0-9]{1,9}-[1-9][0-9]*):/.exec(r.what)?.[1]
}

/** The key a row shows first: a decision's or proposal's, the ticket to assign, else its ticket's. */
export function rowKey(r: OwedRow): string | undefined {
  if (r.kind === 'decision' || r.kind === 'ratification' || r.kind === 'proposal') return r.object || r.ticket
  const target = assignTarget(r)
  if (target) return target
  if (r.kind === 'enrolment_request') return undefined
  return r.ticket
}

/** The row's title words, after its key. */
export function rowTitle(r: OwedRow, me: string): string {
  switch (r.kind) {
    case 'items': {
      const n = r.count ?? 1
      return n === 1 ? 'An item is yours' : `${n} items are yours`
    }
    case 'ratification':
      return r.by ? `${r.by} answered for you: ${r.what}` : r.what
    case 'actor':
    case 'role':
      return r.by && r.by !== me ? `${r.by} waits on ${r.kind === 'role' ? 'your role' : 'you'}: ${r.what}` : r.what
    case 'external':
      return `Waits on an outside event: ${r.what}`
    case 'question':
      // An entry's words on one line are plain text (R283), cut or not (R286).
      return plainText(r.what, { cut: r.truncated })
    default:
      return r.what
  }
}

/** A ticket's key, as a satisfied wait's target names one. */
export const TICKET_KEY =/^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]*$/

/**
 * A satisfied wait's FYI words (needs.html): what it waited on, and, for a
 * ticket, that it is done, as a ticket wait's condition says it ("No longer
 * waits on PA-5: PA-5 is done"). A row naming no target says only that.
 */
export function satisfiedWords(r: Pick<CheckRow, 'target'>): string {
  const t = r.target
  if (!t) return 'No longer waits'
  if (TICKET_KEY.test(t)) return `No longer waits on ${t}: ${t} is done`
  return `No longer waits on ${t.startsWith('role:') ? `role ${t.slice(5)}` : t}`
}

/**
 * A Check or FYI row's link, by the read its row names: its decision; its
 * ticket, for a wait's or an item's row; the enrolment request a refused
 * pickup was of; or, for a grant's use, the grants of the workspace whose
 * admin sees it. A refused agent's row opens the page where a person can
 * do what it tried (refusedPlace). A row with no page has no link and reads
 * as news.
 */
export function checkHref(r: CheckRow): string | undefined {
  if (r.source === 'human_only_refused' || r.source === 'connection_mismatch') return refusedPlace(r)?.href
  // A mention in a document's comment opens the document at that comment (R329).
  if (r.source === 'mention' && r.entry_type === 'doc_comment' && r.ticket) {
    return docHref(r.workspace ?? r.ticket.replace(/-\d+$/, ''), r.ticket, r.object ? { comment: r.object } : undefined)
  }
  // A mention in a step's detail opens the step's arc with that step's detail open (R390, R393).
  if (r.source === 'mention' && r.entry_type === 'step' && r.ticket) return r.object ? `/t/${r.ticket}#step-${r.object}` : `/t/${r.ticket}`
  // A reply or a mention opens its entry on the ticket (ask-choices question 2 C: Open).
  if ((r.source === 'reply' || r.source === 'mention' || r.source === 'replied') && r.ticket) return r.object ? `/t/${r.ticket}#entry-${r.object}` : `/t/${r.ticket}`
  if (r.read === 'decision.get' && r.object) return `/d/${r.object}`
  // An arc's line of steps with no ticket opens the arc at its plan (R408).
  if (r.source === ARC_STEPS && r.ticket) return `/t/${r.ticket}#plan`
  // A ticket filed as distinct from the person's opens the ticket filed.
  if (r.source === NOT_DUPLICATE && r.object) return `/t/${r.object}`
  if (r.ticket) return `/t/${r.ticket}`
  if (r.read === 'enrolment.get' && r.object) return `/approve/${r.object}`
  if (r.read === 'grant.get' && r.workspace) return `/w/${r.workspace}/admin/grants`
  if (r.source === 'workspace_made' && r.workspace) return `/w/${r.workspace}`
  if (r.source === 'agent_made' && r.object) return `/team?${new URLSearchParams({ open: r.object })}`
  return undefined
}

/**
 * What a refused agent tried, by operation: the words, with {on} standing
 * for the object the row names (its ticket, decision or workspace) or, when
 * it names none, for the words after it. An operation not listed reads by
 * its name.
 */
const TRIED: Record<string, { words: string; on?: string }> = {
  'auth.logout': { words: 'sign out a web session' },
  'auth.session': { words: 'read a web session' },
  'me.update': { words: "change a person's account" },
  'me.password_change': { words: 'change a password' },
  'person.create': { words: 'add a person' },
  'person.list': { words: 'list the people' },
  'person.get': { words: "read a person's account" },
  'person.update': { words: "change a person's account" },
  'person.reset_link': { words: 'make a password reset link' },
  'agent.create': { words: 'add an agent' },
  'agent.list': { words: 'list the agents' },
  'agent.get': { words: "read an agent's details" },
  'agent.update': { words: "change an agent's details" },
  'workspace.create': { words: 'create a workspace' },
  'config.change': { words: "change {on}'s settings", on: 'a workspace' },
  'member.add': { words: 'add a member to {on}', on: 'a workspace' },
  'member.update': {
    words: "change a member's access to {on}",
    on: 'a workspace',
  },
  'member.remove': { words: 'remove a member from {on}', on: 'a workspace' },
  'connection.add': { words: 'add a connection' },
  'connection.list': { words: 'list connections' },
  'connection.get': { words: "read a connection's details" },
  'connection.reissue_code': {
    words: "issue a connection's enrolment code again",
  },
  'connection.confirm': { words: 'confirm a connection' },
  'connection.revoke': { words: 'revoke a connection' },
  'connection.update': { words: "change a connection's permissions" },
  'session.revoke': { words: 'end a session' },
  'token.create': { words: 'create an API token' },
  'token.list': { words: 'list API tokens' },
  'token.get': { words: 'read an API token' },
  'token.revoke': { words: 'revoke an API token' },
  'decision.record': { words: 'record a decision in {on}', on: 'a workspace' },
  'decision.record_own': { words: 'record a decision it made in {on}', on: 'a workspace' },
  'decision.reclassify': {
    words: "reclassify {on}'s answer",
    on: 'a decision',
  },
  'enrolment.list': { words: 'list enrolment requests' },
  'enrolment.get': { words: 'read an enrolment request' },
  'enrolment.approve': { words: 'approve an enrolment request' },
  'enrolment.deny': { words: 'deny an enrolment request' },
  'proposal.deny': { words: 'deny a proposal' },
  'grant.create': { words: 'create a grant in {on}', on: 'a workspace' },
  'grant.revoke': { words: 'revoke a grant in {on}', on: 'a workspace' },
  'wait.cancel': { words: 'cancel a wait' },
  'read_marker.set': { words: 'acknowledge rows on the Dashboard' },
  'admin.storage': { words: "read the server's storage" },
  'workspace.storage': { words: "read {on}'s storage", on: 'a workspace' },
  'lint_rule.add': { words: 'add a redaction rule to {on}', on: 'a workspace' },
  'lint_rule.update': {
    words: 'change a redaction rule in {on}',
    on: 'a workspace',
  },
  'lint_rule.remove': {
    words: 'remove a redaction rule from {on}',
    on: 'a workspace',
  },
  'lint_allow.add': {
    words: 'add a redaction exception to {on}',
    on: 'a workspace',
  },
  'lint_allow.update': {
    words: 'change a redaction exception in {on}',
    on: 'a workspace',
  },
  'lint_allow.remove': {
    words: 'remove a redaction exception from {on}',
    on: 'a workspace',
  },
  'redaction.plan': { words: 'plan a redaction in {on}', on: 'a workspace' },
  'redaction.apply': { words: 'apply a redaction in {on}', on: 'a workspace' },
  'template.edit': { words: 'edit a template in {on}', on: 'a workspace' },
  'template.activate': {
    words: 'activate a template in {on}',
    on: 'a workspace',
  },
  'template.retire': { words: 'retire a template in {on}', on: 'a workspace' },
  'ticket.transition': { words: 'move {on}', on: 'a ticket' },
  'ticket.get': { words: 'read {on}', on: 'a ticket' },
  'ticket.update': { words: 'change {on}', on: 'a ticket' },
  'needs.get': { words: 'read the Dashboard' },
  'session.start': { words: 'start a session' },
}

/** What a refused agent tried, in words: "move PA-2", "read a connection's details"; by its name for an operation not listed. */
export function triedWords(r: Pick<CheckRow, 'operation' | 'ticket' | 'object' | 'read' | 'workspace'>): string | undefined {
  const op = r.operation
  if (!op) return undefined
  const t = TRIED[op]
  if (!t) return `call ${op}`
  const on = r.ticket || (r.read === 'decision.get' ? r.object : undefined) || r.workspace
  return t.words.replace('{on}', on || t.on || '')
}

/**
 * Where a person can do what a refused agent tried, and the page's name:
 * the ticket or decision the row names; Team, opened at the agent, for its
 * connections and details; Team for
 * people and members; Approve for enrolment requests and proposals; the
 * workspace's settings, grants, redaction rules or templates. A refused
 * connection_mismatch opens the agent on Team, where its connection can be
 * revoked. Undefined when no page does it.
 */
export function refusedPlace(r: Pick<CheckRow, 'source' | 'operation' | 'actor' | 'workspace' | 'ticket' | 'object' | 'read'>): { href: string; place: string } | undefined {
  const agent = r.actor ? `/team?${new URLSearchParams({ open: r.actor })}` : undefined
  if (r.source === 'connection_mismatch') return agent ? { href: agent, place: 'Team' } : undefined
  if (r.ticket) return { href: `/t/${r.ticket}`, place: r.ticket }
  if (r.read === 'decision.get' && r.object) return { href: `/d/${r.object}`, place: r.object }
  const op = r.operation ?? ''
  const [noun] = op.split('.')
  const ws = r.workspace
  switch (noun) {
    case 'connection':
    case 'session':
      return agent ? { href: agent, place: 'Team' } : undefined
    case 'agent':
      return op === 'agent.get' || op === 'agent.update' ? (agent ? { href: agent, place: 'Team' } : undefined) : { href: '/team', place: 'Team' }
    case 'person':
    case 'member':
      return {
        href: ws ? `/team?${new URLSearchParams({ ws })}` : '/team',
        place: 'Team',
      }
    case 'enrolment':
    case 'proposal':
      return { href: '/approve', place: 'Approve' }
    case 'config':
      return ws ? { href: `/w/${ws}/admin/config`, place: `${ws}'s settings` } : undefined
    case 'grant':
      return ws ? { href: `/w/${ws}/admin/grants`, place: `${ws}'s grants` } : undefined
    case 'lint_rule':
    case 'lint_allow':
    case 'redaction':
      return ws ? { href: `/w/${ws}/admin/lint`, place: `${ws}'s redaction rules` } : undefined
    case 'template':
      return ws ? { href: `/w/${ws}/templates`, place: `${ws}'s templates` } : undefined
    default:
      return undefined
  }
}

/** Why a refusal's code refused it, in words; the code itself only for a code with none. */
const WHY: Record<string, string> = {
  human_only: 'only a person can do this, in the web UI',
  connection_mismatch: 'its connection works only from the address and host it is bound to',
  enrolment_denied: 'the request was denied',
  unauthenticated: 'its code was wrong, used or expired',
  access_required: 'its access does not allow this',
  scope_missing: 'its connection does not have the permission',
  role_not_held: 'it does not hold the role',
}

/** A refusal's why, in words: "only a person can do this, in the web UI"; "refused: <code>" for a code not listed. */
export function refusalWhy(code: string | undefined): string {
  if (!code) return 'refused'
  return WHY[code] ?? `refused: ${code}`
}

/**
 * A refused row in words (BAT-36): its title, what the agent tried and on
 * what ("impl-1 tried to move PA-2"), and its meta, why it was refused and
 * where a person can do it, or that there is nothing to do. A refused
 * pickup keeps the server's words and gains its why. A Not moved row
 * (R106, R179 CB1-G8) reads the same way: what the agent did to the ticket
 * its key names, that it has not moved for a day (a held one, how long it
 * has stood in its state, R313), and where a person can
 * move it on. A claim's row (R226, needs-3.html) says what happened to
 * the claim of an agent the viewer answers for and on what, why in the
 * danger's tone for a takeover by force and the warning's otherwise, then
 * the reason given or what follows, then where the person acts. Undefined
 * for any other row.
 */
export function refusedWords(r: CheckRow, stateName: (key: string) => string = (k) => k): { title: string; why: string; tone?: 'danger' | 'warn'; notes?: string[]; where?: string } | undefined {
  const who = r.actor || 'An agent'
  const tried = triedWords(r)
  const at = refusedPlace(r)
  const tk = r.ticket || 'the ticket'
  if (r.source.startsWith('claim_') || r.source === 'stale') {
    if (claimRowGuard.off()) return undefined
  }
  switch (r.source) {
    case 'claim_forced':
      return {
        title: `${r.by || 'Someone'} took over ${tk} from ${who}, your agent`,
        why: r.progress_at ? `forced: ${who} was still renewing, with progress ${shortSpan(r.at - r.progress_at)} before` : `forced: ${who} was still renewing`,
        tone: 'danger',
        notes: r.reason ? [`“${r.reason}”`] : undefined,
        where: `you can see both on ${tk}`,
      }
    case 'claim_stranded':
      return {
        // A claim that ran out on a ticket with no way back to ready (code lease), or one that ended with its session.
        title: r.code === 'lease' ? `${who}’s claim on ${tk} ran out, and it stays` : `${who} ended its session still holding ${tk}`,
        why: r.state ? `stranded ${inState(stateName(r.state))}` : 'stranded',
        tone: 'warn',
        where: `you can claim it or hand it on, on ${tk}`,
      }
    case 'claim_stopped':
      return {
        title: `${who} was stopped on ${tk}`,
        why: `8 hours with no change to ${tk}, so its claim ended`,
        tone: 'warn',
        notes: [`it may start again once someone changes ${tk}`],
        where: `you can edit its summary or hand it on, on ${tk}`,
      }
    case 'stale':
      return {
        // span_s is the workspace's stale_active_s, said as the board's stale badge says it (R233); the why says nobody is working on it (R403).
        title: staleSpanGuard.off() ? r.what.replace(/, and nobody is working on it$/, '') : r.span_s ? `${tk} has not changed in ${spanWords(r.span_s * 1000)}` : `${tk} has not changed`,
        why: `assigned to ${who}, and nobody is working on it`,
        tone: 'warn',
        where: `you can ask ${who} or pick it up, on ${tk}`,
      }
    case 'human_only_refused':
      return {
        title: tried ? `${who} tried to ${tried}` : `${who} was refused`,
        why: refusalWhy(r.code),
        where: tried && at ? `you can on ${at.place}` : 'nothing to do',
      }
    case 'connection_mismatch':
      return {
        title: tried ? `${who} tried to ${tried} from another address` : `${who}'s connection was used from another address`,
        why: refusalWhy(r.code),
        where: at ? `if that was not ${who}, revoke its connection on ${at.place}` : undefined,
      }
    case 'pickup_refused':
      return { title: r.what, why: refusalWhy(r.code) }
    case 'behind': {
      // needs-3.html: the title names the ticket, the why is in the
      // warning's tone, a claimed ticket says how long it has stood in its
      // state while held, and the agent hears the same on its next call.
      // A claimed ticket's row falls due at half the idle limit, so it
      // never says "for a day" (R313).
      const w = behindWords(r.code, r.to_do)
      const claimed = r.code === 'claimed_unmoved'
      const span = r.span_s ?? 0
      const hours = Math.floor(span / 3600)
      const spanWords = hours < 1 ? `${Math.max(1, Math.floor(span / 60))} min` : hours < 48 ? `${hours} h` : `${Math.floor(hours / 24)} d`
      const handoff = r.code === 'handoff_unmoved'
      const why =
        claimed && r.state && span > 0
          ? `${w.full}: ${inState(stateName(r.state))} for ${spanWords} while held`
          : claimed
            ? `Not moved: ${w.full}`
            : r.code === 'working_unmoved' || r.code === 'approved_unmoved' || handoff
              ? 'Not moved for a day'
              : r.code === 'done_unmoved'
                ? SAID_DONE_WHY
                : `Not moved for a day: ${w.full}`
      // A ticket stale too has this one row (R403): both reasons, and what a person can do about nobody working on it.
      const stale = !!r.stale_at && !staleFoldGuard.off()
      return {
        // working_unmoved's title names the agent and the state, and
        // approved_unmoved's says it whole, so the why says only how long
        // (R381); a hand-off's is the one wording, "handed
        // it off a day ago and nobody picked it up" (R389).
        title: handoff ? `${who} ${w.did}` : `${who} ${w.didOn(tk, r.state ? stateName(r.state) : undefined)}`,
        why: !stale ? why : handoff ? 'Not moved, and nothing has changed since: nobody is working on it' : `${why}; nothing has changed since: nobody is working on it`,
        tone: 'warn',
        notes: r.code === 'claimed_unmoved' || r.code === 'items_untouched' ? ['it hears this on its next call'] : undefined,
        // What is still to do on an approved ticket comes before its close (BAT-187).
        where: !r.ticket ? undefined : stale ? `you can pick it up, move it or reassign it, on ${tk}` : r.to_do ? `you can see what is left on ${tk}` : `you can move it on ${tk}`,
      }
    }
    default:
      return undefined
  }
}

/** The Check source of an arc being built whose open steps have no ticket (R408). */
export const ARC_STEPS = 'steps_without_tickets'
/** The Check source of an arc being built whose every ticket is closed, so that it can move to Checking (BAT-283). */
export const ARC_CLOSED = 'tickets_closed'
/** Whether a Check row is an arc's own line, drawn as ArcStepsView draws it. */
export const isArcLine = (r: Pick<CheckRow, 'source'>) => r.source === ARC_STEPS || r.source === ARC_CLOSED

/**
 * An arc's Check line's words (R408; design-work arc-step-tickets, check-B), from its count, as an agent's row
 * says them: a person's row leaves them out, so the arc's title has the row's room.
 */
export function arcStepsWords(n: number): string {
  return n === 1 ? '1 step has no ticket · make a ticket from it or settle it' : `${n} steps have no ticket · make tickets from them or settle them`
}

/**
 * An arc's Check line (R408, BAT-283; design-work arc-step-tickets, check-B): under its words, the arc's title,
 * its state by its label, and whose agent planned it or holds it, or "you planned it" or "you hold it" when the
 * row names the viewer, me, who is also told of one that is assigned to them or whose plan they asked for.
 */
export function arcStepsMeta(r: CheckRow, label: (state: string) => string, me?: string): string[] {
  const own = r.code === 'assignee' ? 'it is assigned to you' : r.code === 'asker' ? 'you asked for its plan' : undefined
  if (own) return [r.title, r.state ? label(r.state) : undefined, own].filter((x): x is string => !!x)
  const did = r.code === 'holder' ? 'hold' : 'planned'
  const who = !r.actor ? undefined : r.actor === me ? `you ${did} it` : `${r.actor}, your agent, ${did === 'hold' ? 'holds' : did} it`
  return [r.title, r.state ? label(r.state) : undefined, who].filter((x): x is string => !!x)
}

// A said-done row falls due after behind_check_after_h.said_done (no row
// while it is unset), so its why never says "for a day" (BAT-251).
const SAID_DONE_WHY = "Said it's done, not moved since"

/**
 * A Check group's line (R403): one agent's tickets in one situation, said
 * of them all, as a row of one says it of its ticket. A hand-off's: "impl-1
 * handed off 5 tickets that nobody picked up · Not moved for a day; nobody
 * is working on them · you can pick them up, move them or reassign them".
 * Undefined for a row that is no group's line.
 */
export function groupWords(r: CheckRow): { title: string; why: string; where: string; notes?: string[] } | undefined {
  if (!r.group || isArcLine(r) || groupLineGuard.off()) return undefined
  const who = r.actor || 'An agent'
  const n = `${r.count ?? 0} tickets`
  // The find step's lines (find-step plan, section 6), in the server's
  // words: one agent's merges and unmerges ("impl-1 merged 2 tickets",
  // "impl-1 merged 1 ticket and unmerged 2"), and the tickets one done
  // fixer may have fixed ("PA-7 is done and may have fixed 3 tickets").
  // Show lists each ticket's own row, with its own action.
  if (r.source === MERGED) return { title: r.what || `${who} merged ${n}`, why: 'an agent you answer for', where: 'you can undo each' }
  if (r.source === FIXED_BY) {
    return { title: r.what || `${r.target} is done and may have fixed ${n}`, why: `each is linked as fixed by ${r.target}`, where: 'you can close each, or say it was not fixed' }
  }
  if (r.source === 'stale') {
    return {
      title: r.span_s ? `${n} have not changed in ${spanWords(r.span_s * 1000)}` : `${n} have not changed`,
      why: `assigned to ${who}, and nobody is working on them`,
      where: `you can ask ${who} or pick them up`,
    }
  }
  if (r.code === 'handoff_unmoved') {
    return { title: `${who} handed off ${n} that nobody picked up`, why: 'Not moved for a day; nobody is working on them', where: 'you can pick them up, move them or reassign them' }
  }
  const w = behindWords(r.code)
  const did: Record<string, string> = {
    working_unmoved: `worked on ${n} but hasn't moved them`,
    items_settled_unmoved: `settled the items of ${n} but did not move them`,
    claimed_unmoved: `holds ${n} but has not moved them`,
    items_untouched: `has not touched the items of ${n}`,
    approved_unmoved: `has not closed ${n} since they were approved`,
  }
  const why =
    r.code === 'working_unmoved' || r.code === 'approved_unmoved'
      ? 'Not moved for a day'
      : r.code === 'claimed_unmoved'
        ? `Not moved: ${w.full}`
        : r.code === 'done_unmoved'
          ? SAID_DONE_WHY
          : `Not moved for a day: ${w.full}`
  // Every one stale too: both reasons, and what a person can do about nobody working on them.
  const stale = !!r.stale_at
  return {
    title: `${who} ${did[r.code ?? ''] ?? `left ${n} Not moved`}`,
    why: stale ? `${why}; nothing has changed since: nobody is working on them` : why,
    notes: r.code === 'claimed_unmoved' || r.code === 'items_untouched' ? ['it hears this on its next call'] : undefined,
    where: stale ? 'you can pick them up, move them or reassign them' : 'you can move them on',
  }
}

/** A Check or FYI row's key: its decision's, else its ticket's. */
export function checkKey(r: CheckRow): string | undefined {
  if (r.read === 'decision.get' && r.object) return r.object
  if (r.source === NOT_DUPLICATE && r.object) return r.object
  return r.ticket || undefined
}

/** The FYI source of a ticket an agent filed as distinct from the person's (similar.Check). */
export const NOT_DUPLICATE = 'not_duplicate'

/** The Check source of an agent's merge or unmerge (merge.Check). */
export const MERGED = 'merged'

/** The Check source of a ticket a done fixer may have fixed (ticket.FixedByCheck). */
export const FIXED_BY = 'fixed_by'

/** Whether a Check row comes from a workspace the viewer is not in: it keeps no key and no words (P-03). */
export function elsewhereRow(r: CheckRow): boolean {
  return !r.workspace && !r.what && !r.object && !r.ticket
}

/** A Check row's line under its title: when it happened. */
export function checkWhen(r: CheckRow, now: number): string {
  return ago(r.at, now)
}

/**
 * A Check row's key in its list: a line's group (R403), which stays as
 * tickets join or leave it, so an open line stays open; else its id.
 */
export function checkLineKey(r: CheckRow): string {
  return r.group ? `group:${r.group}` : r.id
}

/**
 * Check's marker after "Acknowledge these n": the last row shown, by time
 * then id, never one past it (P-15). The count line for a workspace the
 * viewer is not in is a row shown (DC-G1), so it is among them.
 */
export function checkMarker(shown: readonly CheckRow[]): { at: number; id: string } | undefined {
  let last: CheckRow | undefined
  for (const r of shown) if (!last || r.at > last.at || (r.at === last.at && r.id > last.id)) last = r
  return last ? { at: last.at, id: last.id } : undefined
}

/**
 * FYI's markers after "Dismiss these n": per workspace, the sequence of
 * the last row shown there (each row's id is e<workspace>.<seq>), so no
 * row past those shown is dismissed (P-15). Rows with no workspace or no
 * sequence are left.
 */
export function fyiMarkers(shown: readonly CheckRow[]): { workspace: string; seq: number }[] {
  const by = new Map<string, number>()
  for (const r of shown) {
    const m = /^e\d+\.(\d+)$/.exec(r.id)
    if (!m || !r.workspace) continue
    const seq = Number(m[1])
    if (seq > (by.get(r.workspace) ?? -1)) by.set(r.workspace, seq)
  }
  return [...by.entries()].sort(([a], [b]) => a.localeCompare(b)).map(([workspace, seq]) => ({ workspace, seq }))
}

/** A row's identity, to tell new rows from those already shown. */
export const owedId = (r: OwedRow) => `${r.section}:${r.kind}:${r.object ?? ''}:${r.ticket ?? ''}:${(r.waits ?? []).join(',')}`

/** The heads needs.get read, as event.list's after: "PA:1131,PB:77". */
export function afterOf(heads: Record<string, number> | undefined): string {
  return Object.entries(heads ?? {})
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([k, v]) => `${k}:${v}`)
    .join(',')
}
