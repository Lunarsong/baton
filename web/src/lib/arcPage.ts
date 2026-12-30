// The arc page's words and groups (arcs plan section 6, arc-building.html):
// the steps strip from the arc workflow's states, the plan's items with the
// tickets made from each, the tickets added after the plan, and the counts
// the page's lines carry. Pure, so each is tested alone.
import type { components } from '../api/schema'
import { dayDate } from './arcs'
import { agentTag, holderTitle, leaseLeft, leaseWords } from './claims'
import { decisionActions, kindsOf, type Viewer } from './decisions'
import { actorShort, clock, plural } from './format'
import { guard } from './guard'
import { namesViewer } from './share'

type S = components['schemas']

/** A ticket of the arc, read from its own ticket.get. */
export interface ArcChild {
  key: string
  title: string
  state: string
  category: string
  /** The plan item it was made from (fields.from_item); absent for one added after the plan. */
  fromItem?: string
  createdBy?: string
  createdAt?: number
  /** Once it is done or closed: when, and who moved it there. */
  finishedAt?: number
  finishedBy?: string
  /** The ticket it was merged into, for one that was. */
  mergedInto?: string
  /** Its ticket type: an arc inside the arc is a smaller arc. */
  type?: string
  /** A smaller arc's own tickets, from its rollup. */
  tickets?: number
  /** Its assignees, and by agent assignee the responsible humans its live connections name (ticket.get's assignee_responsible). */
  assignees?: string[]
  assigneeHumans?: Record<string, string[] | null>
  /** The fields a closed ticket's state requires, for its reason on the step's closed line (BAT-241). */
  closedFields?: Record<string, unknown>
}

const anyPersonGuard = guard('ui_arc_any_person', 'an arc’s wait owed by any person or a role reads its party raw ("any_human"), and waits on the viewer only by their handle')
const anyDecisionGuard = guard('ui_arc_any_decision', 'a decision asked of any person holds an arc’s ticket and the arc page tells no one who may answer it: no "for anyone here", no Answer')
const rowWhoGuard = guard('ui_arc_row_who', 'a building arc’s ticket rows say nothing of who holds them, who they are assigned to or whom they wait on')

/** Whom a wait is owed by, in words (BAT-158): "you" for the viewer's handle, "any person" for any_human, "role reviewer" for a role, else the handle. */
export function owedWords(owedBy: string, me: string | undefined): string {
  if (me && owedBy === me) return 'you'
  if (anyPersonGuard.off()) return owedBy
  if (owedBy === 'any_human') return 'any person'
  return owedBy.startsWith('role:') ? `role ${owedBy.slice(5)}` : owedBy
}

/**
 * Whether a wait's party is the viewer's to give (BAT-158): their handle,
 * or, when they may write here (R387), a role they hold or any person, as
 * an entry's question to any human asks every person. Any person's wait
 * reads "for anyone here", never "for you" (R233), but counts as theirs.
 */
export function owesViewer(viewer: { handle: string | undefined; roles: readonly string[]; writes: boolean }): (owedBy: string) => boolean {
  return (o) => {
    if (!o || !viewer.handle) return false
    if (o === viewer.handle) return true
    if (anyPersonGuard.off()) return false
    return viewer.writes && ((o.startsWith('role:') && viewer.roles.includes(o.slice(5))) || o === 'any_human')
  }
}

/** A row's holder, from the board's card: who, where, whose agent, and the lease. */
export interface RowHolder {
  actor: string
  human: boolean
  host?: string
  responsible?: string
  expiresAt: number
  leaseS: number
  notRenewing?: boolean
}

/** Who works on a plan's ticket row (BAT-156): what the row draws just left of its state, and its words for hover and the accessible name. */
export type RowWho =
  | { kind: 'held'; holder: RowHolder; text: string; low: boolean; label: string }
  | { kind: 'assigned'; faces: { handle: string; agent: boolean }[]; label: string }
  | { kind: 'waits'; text: string; label: string }

/**
 * A ticket row's who (BAT-156, the owner's option A): its holder's face
 * and "held · 12 min", warning-toned "held · 2 min · not renewing" once
 * renewals stop; else, when it waits on a party not the viewer's handle,
 * "waits on any person" (the state's "Waits on you" says it is theirs);
 * else its assignees' faces. Undefined when none applies. An agent is
 * named with its responsible humans ("pat’s agent", R367), in the hover
 * text and the accessible name only, as the board card does.
 */
export function rowWho(
  c: Pick<ArcChild, 'assignees' | 'assigneeHumans' | 'state'>,
  holder: RowHolder | undefined,
  wait: { party?: string; onMe: boolean; anyone?: boolean } | undefined,
  me: string | undefined,
  now: number,
  stateLabel: (state: string) => string = (s) => s,
  isAgent: (handle: string) => boolean = () => false,
): RowWho | undefined {
  if (rowWhoGuard.off()) return undefined
  if (holder) {
    const left = leaseLeft(holder.expiresAt, now)
    const w = leaseWords({ expires_at: holder.expiresAt, not_renewing: holder.notRenewing }, now)
    const lease = left === 'ending' ? 'lease ending now' : `lease ${left} left`
    return {
      kind: 'held',
      holder,
      text: `held · ${w.text}`,
      low: w.low,
      label: `${holderTitle({ actor: holder.actor, host_label: holder.host, human: holder.human, responsible: holder.responsible })}; ${lease}${holder.notRenewing ? '; renewals have stopped' : ''}`,
    }
  }
  if (wait?.party && wait.party !== me) {
    const who = owedWords(wait.party, me)
    return { kind: 'waits', text: `waits on ${who}`, label: `${stateLabel(c.state)}: waits on ${who}${wait.onMe && !wait.anyone ? ', you included' : ''}` }
  }
  const as = c.assignees ?? []
  if (!as.length) return undefined
  const agent = (h: string) => !!c.assigneeHumans?.[h]?.length || isAgent(h)
  const named = as.map((h) => (agent(h) ? `${h}, ${c.assigneeHumans?.[h]?.length ? agentTag(c.assigneeHumans[h]) : 'an agent'}` : h))
  return { kind: 'assigned', faces: as.slice(0, 3).map((h) => ({ handle: h, agent: agent(h) })), label: `Assigned to ${named.join(' and ')}; nobody holds it` }
}

export interface PlanGroup {
  item: Pick<S['ItemView'], 'id' | 'text' | 'done_when' | 'state' | 'position'> & Partial<Pick<S['ItemView'], 'evidence' | 'drop_reason' | 'version' | 'closed' | 'confidence'>> & Pick<S['ItemRow'], 'has_detail' | 'made_count'>
  children: ArcChild[]
  done: number
}

/** Where an arc is, from the arc workflow's shape and never its state names: before its first approval, at it, between the two, at the second, done or closed. */
export type ArcPhase = 'shaping' | 'plan-review' | 'building' | 'checking' | 'done' | 'closed'

export function arcPhase(states: readonly { name: string; category: string; approvers?: string }[], state: string): ArcPhase {
  const at = states.findIndex((x) => x.name === state)
  const cur = states[at]
  if (!cur) return 'building'
  if (cur.category === 'done') return 'done'
  if (cur.category === 'closed') return 'closed'
  const first = states.findIndex((x) => x.approvers)
  if (first < 0) return 'building'
  if (at < first) return 'shaping'
  if (at === first) return 'plan-review'
  return cur.approvers ? 'checking' : 'building'
}

const isDone = (c: Pick<ArcChild, 'category'>) => c.category === 'done'
const isOpen = (c: Pick<ArcChild, 'category'>) => c.category !== 'done' && c.category !== 'closed'
const isClosed = (c: Pick<ArcChild, 'category'>) => c.category === 'closed'

/**
 * The plan's live steps (open and done) in order, each with the tickets made from it; the rest are added after the plan.
 * Dropped steps are no step of the plan: they are listed apart, in order, each with the tickets still made from it (gone).
 * Those tickets are their own list too, on a dropped step, until they move onto an open step (R405),
 * as the rollup's on_dropped_step counts them.
 */
export function planGroups(items: readonly PlanGroup['item'][], children: readonly ArcChild[]): { groups: PlanGroup[]; added: ArcChild[]; dropped: ArcChild[]; gone: Pick<PlanGroup, 'item' | 'children'>[] } {
  const sorted = [...items].sort((a, b) => a.position - b.position)
  const live = sorted.filter((i) => i.state !== 'dropped')
  const ids = new Set(live.map((i) => i.id))
  const out = new Set(sorted.filter((i) => i.state === 'dropped').map((i) => i.id))
  const groups = live.map((item) => {
    const mine = children.filter((c) => c.fromItem === item.id)
    return { item, children: mine, done: mine.filter(isDone).length }
  })
  const onDropped = (c: ArcChild) => !!c.fromItem && out.has(c.fromItem)
  const gone = sorted.filter((i) => out.has(i.id)).map((item) => ({ item, children: children.filter((c) => c.fromItem === item.id) }))
  return { groups, added: children.filter((c) => !onDropped(c) && (!c.fromItem || !ids.has(c.fromItem))), dropped: children.filter(onDropped), gone }
}

/** A plan before its approval, one count everywhere (R114): every ticket under the arc that is no arc, its live steps, and how many of those are open with none (hasNone). */
export interface PlanTally {
  tickets: number
  steps: number
  none: number
}

/**
 * A step with none (R408): an open step no ticket is made from, by item.list's made_count. A step settled done
 * needs no ticket, and item.make_tickets makes one from an open step alone.
 */
export function hasNone(i: Pick<PlanGroup['item'], 'state' | 'made_count'>): boolean {
  return i.state === 'open' && !i.made_count
}

/**
 * planGroups' result counted: every ticket under the arc (on a live step, added or on a dropped step), the live steps,
 * and those with none (hasNone), as the Later lane and the Dashboard count them too (readPlanTally).
 */
export function planTally(p: { groups: readonly Pick<PlanGroup, 'item' | 'children'>[]; added: readonly ArcChild[]; dropped: readonly ArcChild[] }): PlanTally {
  const steps = p.groups.filter((g) => g.item.state !== 'dropped')
  return { tickets: steps.reduce((n, g) => n + g.children.length, 0) + p.added.length + p.dropped.length, steps: steps.length, none: steps.filter((g) => hasNone(g.item)).length }
}

/** The steps with no ticket: "1 of 2 steps has none", "its step has none", "none of its 3 steps has one"; empty when every step has one. */
export function noneWords(t: Pick<PlanTally, 'steps' | 'none'>): string {
  if (!t.none) return ''
  if (t.none === t.steps) return t.steps === 1 ? 'its step has none' : `none of its ${t.steps} steps has one`
  return `${t.none} of ${plural(t.steps, 'step')} ${t.none === 1 ? 'has' : 'have'} none`
}

/** A plan in words, its count apart to be bold: ["3 tickets", " under PA-3, 1 of 2 steps has none"]; with no ticket, ["2 steps", ", no ticket yet"]. */
export function planWordParts(t: PlanTally, arc?: string): [string, string] {
  if (!t.tickets) return [plural(t.steps, 'step'), ', no ticket yet']
  const none = noneWords(t)
  return [plural(t.tickets, 'ticket'), `${arc ? ` under ${arc}` : ''}${none ? `, ${none}` : ''}`]
}

/** A plan waiting on its approval, as the focus and the Dashboard rows say it: "Planned by plan-1: 3 tickets, 1 of 2 steps has none"; undefined with no step and no ticket. */
export function plannedWords(by: string | undefined, t: PlanTally | undefined): string | undefined {
  if (!t || (!t.steps && !t.tickets)) return undefined
  return `${by ? `Planned by ${by}` : 'The plan'}: ${planWordParts(t).join('')}`
}

/** The steps with none (hasNone), by their number among the live steps, as the plan numbers them and planTally counts them. */
export function stepsWithNone(groups: readonly Pick<PlanGroup, 'item'>[]): number[] {
  return groups.filter((g) => g.item.state !== 'dropped').flatMap((g, i) => (hasNone(g.item) ? [i + 1] : []))
}

/**
 * Whether a ticket made from a step is refused (R408): the first state of the workflow new tickets start in requires a
 * field, a summary field other than the goal or a set of fields, and the config gives no field a default. The server
 * gives each such ticket its step's text as its title, and as its goal where the first state needs one. The tick then starts off.
 */
export function firstStateNeeds(cfg: { workflow?: Pick<S['Workflow'], 'initial' | 'states'> } | undefined): boolean {
  const first = cfg?.workflow?.states?.find((s) => s.name === cfg.workflow?.initial)
  return !!(first?.required_fields?.some((f) => f !== 'summary.goal') || first?.required_one_of?.length)
}

/** Steps by number: "step 6", "steps 2 and 6", "steps 2, 4 and 6". */
export function stepNames(ns: readonly number[]): string {
  const last = ns.at(-1)
  return ns.length === 1 ? `step ${last}` : `steps ${ns.slice(0, -1).join(', ')} and ${last}`
}

/** The steps with none in words (R408): named up to three ("step 6 has none"), else counted as noneWords counts them; empty when every step has one. */
function noneNamed(t: Pick<PlanTally, 'steps' | 'none'>, noneAt: readonly number[]): string {
  if (!noneAt.length) return ''
  if (noneAt.length > 3 || noneAt.length === t.steps) return noneWords(t)
  return `${stepNames(noneAt)} ${noneAt.length === 1 ? 'has' : 'have'} none`
}

/**
 * The approval call's plan, its count apart to be bold (R408): ["10 tickets", " under 6 steps, step 6 has none"] when every ticket
 * is on a live step, else under the arc ["3 tickets", " under PA-3, step 2 has none"] (one is added or on a dropped step); with no ticket, planWordParts'.
 */
export function callWordParts(t: PlanTally, noneAt: readonly number[], onSteps: number, arc: string): [string, string] {
  if (!t.tickets) return planWordParts(t)
  const none = noneNamed(t, noneAt)
  return [plural(t.tickets, 'ticket'), ` under ${onSteps === t.tickets ? plural(t.steps, 'step') : arc}${none ? `, ${none}` : ''}`]
}

/** What approving with the tick makes (R408): "a ticket is made from step 6, titled from the step", "… from each of steps 2 and 6, titled from its step", "… from each of the 7 steps with none, …". */
export function makeWords(noneAt: readonly number[], steps: number): string {
  if (noneAt.length === 1) return `a ticket is made from ${stepNames(noneAt)}, titled from the step`
  const which = noneAt.length <= 3 ? stepNames(noneAt) : noneAt.length === steps ? `the ${steps} steps` : `the ${noneAt.length} steps with none`
  return `a ticket is made from each of ${which}, titled from its step`
}

export type StepMark = 'past' | 'current' | 'next' | 'aside'

/** The steps strip: every state of the arc workflow in order, a closed state set aside after the rest, as arc-building.html draws Dropped. */
export function arcSteps(states: readonly { name: string; label?: string; category: string }[], current: string): { name: string; label: string; mark: StepMark; current: boolean }[] {
  const main = states.filter((s) => s.category !== 'closed')
  const at = main.findIndex((s) => s.name === current)
  return [
    ...main.map((s, i) => ({ name: s.name, label: s.label || s.name, mark: (i === at ? 'current' : at >= 0 && i < at ? 'past' : 'next') as StepMark, current: i === at })),
    ...states.filter((s) => s.category === 'closed').map((s) => ({ name: s.name, label: s.label || s.name, mark: 'aside' as StepMark, current: s.name === current })),
  ]
}

/** How a decision is the viewer's: asked of them ('you'), or theirs to answer as any person who may ('anyone'); undefined when it is not theirs. */
export type Asks = 'you' | 'anyone' | undefined

type Decision = S['DecisionView']

/**
 * How a decision that holds an arc's ticket is the viewer's, by the rule the
 * decision's page offers its actions by (decisionActions), as the server
 * ranks the rollup: 'you' when it asks them by handle or by a role they
 * hold, is handed to them, or is theirs to ratify; 'anyone' when it asks any
 * person, or has escalated to them, and they may answer it. A viewer-access
 * member may answer none, and one handed on is its delegate's.
 */
export function decisionAsks(d: Decision, v: Viewer, cfg: S['Config'] | undefined): Asks {
  const can = decisionActions(d, v, kindsOf(cfg))
  const names = (party: string) => namesViewer(party, v)
  if (can.ratify) return d.ratified_by ? 'you' : 'anyone'
  if (d.state === 'delegated' && names(d.delegated_to ?? '')) return v.access === 'viewer' ? undefined : 'you'
  if (!can.answer) return undefined
  const asked = askedOf(d).some(names)
  if (asked && d.state === 'open') return 'you'
  if (anyDecisionGuard.off()) return undefined
  const escalated = !!d.escalated_at && (asked || v.access === 'admin' || cfg?.others_may_answer !== false)
  return escalated || (d.state === 'open' && askedOf(d).includes('any_human')) ? 'anyone' : undefined
}

/**
 * How many of the arc's blocked tickets wait on this person: a wait they
 * owe (owes: their handle by default; owesViewer adds any person and their
 * roles), or a decision that is theirs (asksMe).
 */
export function waitsOnMe(
  blocked: readonly S['ArcBlockedChild'][] | null | undefined,
  me: string | undefined,
  asksMe: (decision: string) => Asks = () => undefined,
  owes: (owedBy: string) => boolean = (o) => o === me,
): number {
  return me ? (blocked ?? []).filter((b) => (!!b.owed_by && owes(b.owed_by)) || (!!b.decision && asksMe(b.decision))).length : 0
}

/**
 * How many of the waits waitsOnMe counts are the viewer's only as any
 * person's: the strip reads them "n for anyone here", never "waits on you"
 * (R233, R387).
 */
export function waitsForAnyone(
  blocked: readonly S['ArcBlockedChild'][] | null | undefined,
  me: string | undefined,
  asksMe: (decision: string) => Asks = () => undefined,
  owes: (owedBy: string) => boolean = (o) => o === me,
): number {
  return (blocked ?? []).filter((b) => childWait(b.key, [b], me, asksMe, owes)?.anyone).length
}

/**
 * A child's mark from the arc's rollup, for a ticket's row and a smaller
 * arc's alike: undefined when it waits on nothing, else the decision that
 * holds it, if one does, the party it waits on when that is no ticket
 * (a handle, a role or any_human), and whether the wait is the viewer's,
 * as waitsOnMe counts it; anyone when it is theirs only as any person's,
 * which reads "for anyone here", never "Waits on you" (R233, R387).
 */
export function childWait(
  key: string,
  blocked: readonly S['ArcBlockedChild'][] | null | undefined,
  me: string | undefined,
  asksMe: (decision: string) => Asks = () => undefined,
  owes: (owedBy: string) => boolean = (o) => o === me,
): { decision?: string; party?: string; onMe: boolean; anyone?: true } | undefined {
  const b = (blocked ?? []).find((x) => x.key === key)
  if (!b) return undefined
  const party = !b.decision && b.owed_by && !TICKET_KEY.test(b.owed_by) ? b.owed_by : undefined
  const owed = !!me && !!b.owed_by && owes(b.owed_by)
  const asked = me && b.decision ? asksMe(b.decision) : undefined
  const anyone = asked ? asked === 'anyone' : owed && b.owed_by === 'any_human'
  return { decision: b.decision || undefined, ...(party ? { party } : {}), onMe: owed || !!asked, ...(anyone ? { anyone: true as const } : {}) }
}

/** Everyone a decision asks (R406): its addressees, else its addressee alone. */
export const askedOf = (d: { addressee: string; addressees?: readonly string[] | null }): readonly string[] => (d.addressees?.length ? d.addressees : [d.addressee])

/** The decisions the arc's blocked tickets wait on (B2-G22), each once, in the rollup's order. */
export function decisionKeys(blocked: readonly S['ArcBlockedChild'][] | null | undefined): string[] {
  return [...new Set((blocked ?? []).flatMap((b) => (b.decision ? [b.decision] : [])))]
}

/**
 * The decision that holds the arc and is the viewer's to answer
 * (arc-building.html's call), with every blocked ticket that waits on it and
 * how it is theirs: of those still open, one asked of them before one any
 * person may answer, then an overdue one, then the most urgent, then the
 * first in the rollup's order, as Start here orders (R469, BAT-212). A
 * decision read without its urgency counts as normal.
 */
export function decisionCall<D extends { key: string; state: string; urgency?: string; overdue?: boolean }>(
  blocked: readonly S['ArcBlockedChild'][] | null | undefined,
  read: ReadonlyMap<string, D> | undefined,
  asksMe: (d: D) => Asks,
): { d: D; asks: 'you' | 'anyone'; waiting: string[] } | undefined {
  const rank = (d: D) => URGENCY_RANK[d.urgency ?? 'normal'] ?? URGENCY_RANK.normal
  let best: { d: D; asks: 'you' | 'anyone' } | undefined
  for (const k of decisionKeys(blocked)) {
    const d = read?.get(k)
    const asks = d && (d.state === 'open' || d.state === 'delegated') ? asksMe(d) : undefined
    if (!d || !asks) continue
    // Strictly ahead only, so at a tie the rollup's order stands.
    const ahead = !best || (asks !== best.asks ? asks === 'you' : !!d.overdue !== !!best.d.overdue ? !!d.overdue : rank(d) > rank(best.d))
    if (ahead) best = { d, asks }
  }
  const call = best
  return call && { ...call, waiting: (blocked ?? []).filter((b) => b.decision === call.d.key).map((b) => b.key) }
}

const lower = (w: string) => w.charAt(0).toLowerCase() + w.slice(1)
const oneState = (closed: readonly Pick<ArcChild, 'state'>[]) => (closed.length && closed.every((c) => c.state === closed[0]!.state) ? closed[0]!.state : undefined)

/** A step's fold line: "3 closed as won't fix" in its state's words when all share one, else "3 closed". */
export function closedLine(closed: readonly Pick<ArcChild, 'state'>[], label: (state: string) => string): string {
  const one = oneState(closed)
  return `${closed.length} closed${one ? ` as ${lower(stateWords(label(one)))}` : ''}`
}

/** The plan head's part: "5 won't fix" when all share one state, else "5 closed"; empty with none. */
export function closedHead(closed: readonly Pick<ArcChild, 'state'>[], label: (state: string) => string): string {
  if (!closed.length) return ''
  const one = oneState(closed)
  return `${closed.length} ${one ? lower(stateWords(label(one))) : 'closed'}`
}

const URGENCY_RANK: Record<string, number> = { low: 0, normal: 1, high: 2, urgent: 3 }

/**
 * The plan's head: the steps by their own state, then the tickets not closed, then the closed ones in their state's words
 * (closedHead), "2 of 6 steps done · 15 tickets · 5 won't fix" (R394, BAT-241).
 * A step is done when it is settled done, not when its tickets are; a dropped step is no step of the plan and counts nowhere.
 */
export function planCounts(groups: readonly Pick<PlanGroup, 'item' | 'children'>[], added: readonly ArcChild[], label: (state: string) => string = (s) => s): string {
  const steps = groups.filter((g) => g.item.state !== 'dropped')
  const { done } = planSteps(steps)
  const all = [...steps.flatMap((g) => g.children), ...added]
  const closed = all.filter(isClosed)
  return [`${done} of ${plural(steps.length, 'step')} done`, plural(all.length - closed.length, 'ticket'), closedHead(closed, label)].filter(Boolean).join(' · ')
}

/** The Waits chip's fact in a project's folded panels (d15c): how many are open, the approval named; else none. */
export function waitsFact(w: { count: number; waits?: readonly { kind: string }[] | null } | undefined): string {
  if (!w?.count) return 'none'
  return (w.waits ?? []).some((x) => x.kind === 'approval') ? `${w.count}, approval` : String(w.count)
}

/** The Decisions chip's fact (d15c): the project's own, else how many its tickets wait on (BAT-111), else none. */
export function decisionsFact(own: number, onTickets: number): string {
  return own ? String(own) : onTickets ? `${onTickets} on its tickets` : 'none'
}

/** The plan's head before its approval: a draft while shaping; in Plan review the review of its live steps (d15c). */
export function planTitle(phase: 'shaping' | 'plan-review', steps: number): string {
  return phase === 'shaping' ? 'The plan so far' : `Review the plan: ${plural(steps, 'step')}`
}

/**
 * A project's or an effort's live steps as numbers, for R465's line under
 * its title (StepsLine): planCounts' rule, a step done by its own state and
 * a dropped step no step of the plan. The groups are planGroups' groups.
 */
export function planSteps(groups: readonly Pick<PlanGroup, 'item'>[]): { done: number; total: number } {
  const steps = groups.filter((g) => g.item.state !== 'dropped')
  return { done: steps.filter((g) => g.item.state === 'done').length, total: steps.length }
}

/**
 * What a step's row shows at its end in Building (R394): a step with tickets keeps "1 of 2 done";
 * one with none shows its own state in its place. The plan's steps are its live ones (planGroups' groups).
 */
export function stepMark(g: Pick<PlanGroup, 'item' | 'children'>): { count: boolean; state?: 'open' | 'done' } {
  // A closed ticket is no part of the count (BAT-241): a step whose every ticket is closed shows its own state.
  const count = g.children.some((c) => !isClosed(c))
  return count ? { count } : { count, state: g.item.state === 'done' ? 'done' : 'open' }
}

const REF_WORDS: Record<string, string> = { pull_request: 'pull request', commit: 'commit', branch: 'branch', build: 'build', ci_run: 'CI run' }

/** A step's evidence in a few words beside its Done: "pull request #412", "commit 0123456", the address without its scheme, "an entry on the arc". */
export function evidenceWords(e: S['EvidenceRef']): string {
  if (e.attachment) return 'an attachment'
  if (!e.url) return 'an entry on the project'
  const kind = e.url_kind ? REF_WORDS[e.url_kind] : undefined
  if (!kind) return e.url.replace(/^https?:\/\//i, '')
  const path = e.url.replace(/[?#].*$/, '').replace(/\/+$/, '')
  if (e.url_kind === 'commit') {
    const sha = /\/([0-9a-f]{7,40})$/i.exec(path)
    return sha ? `${kind} ${sha[1]!.slice(0, 7)}` : kind
  }
  const n = e.url_kind === 'branch' ? null : /\/(\d+)$/.exec(path)
  return n ? `${kind} #${n[1]}` : kind
}

/**
 * A dropped step's reason, under Dropped steps: "Dropped: <reason>", or "Dropped, with no reason given." once
 * its whole read (known) says it has none; only "Dropped." until then, since item.list's rows carry no reason.
 */
export function dropWords(item: { drop_reason?: string }, known: boolean): string {
  if (item.drop_reason) return `Dropped: ${item.drop_reason}`
  return known ? 'Dropped, with no reason given.' : 'Dropped.'
}

/** Who settled a step and when, from its whole read: "plan-1 settled this step on Tue 10 Nov. No ticket was made from it." Only when, if the read names nobody. */
export function settledWords(item: { state: string; closed?: { at: number; by?: { handle?: string } } }, tickets: number, now: number): string {
  const c = item.closed
  const verb = item.state === 'dropped' ? 'dropped' : 'settled'
  const when = c ? (c.by?.handle ? `${c.by.handle} ${verb} this step on ${dayDate(c.at, now)}.` : `${verb === 'dropped' ? 'Dropped' : 'Settled'} on ${dayDate(c.at, now)}.`) : ''
  return [when, tickets === 0 ? 'No ticket was made from it.' : ''].filter(Boolean).join(' ')
}

/** Added after the plan's line, and On a dropped step's: "2 tickets, both still open", "3 tickets, 1 still open", "1 ticket, done". */
export function addedWords(added: readonly Pick<ArcChild, 'category'>[]): string {
  const n = added.length
  const open = added.filter(isOpen).length
  const tail = n === 1 ? (open ? 'still open' : 'done') : open === n ? (n === 2 ? 'both still open' : 'all still open') : open === 0 ? (n === 2 ? 'both done' : 'all done') : `${open} still open`
  return `${plural(n, 'ticket')}, ${tail}`
}

/** A state in words: a label as written; a bare name ("in-progress", "in_review") with its dashes as spaces and a capital ("In progress"). */
export function stateWords(word: string): string {
  if (!/^[a-z0-9]+([-_][a-z0-9]+)*$/.test(word)) return word
  const w = word.replace(/[-_]/g, ' ')
  return w.charAt(0).toUpperCase() + w.slice(1)
}

type Ev = Pick<S['Event'], 'type' | 'actor' | 'at' | 'data'>

/**
 * Who approved the plan, and when (BAT-D44): the arc's first move out of the
 * arc workflow's first approvers state along an edge that asks no reason, the
 * move the rollup counts "added after the plan" from (rollup.go's
 * planApproval). Undefined before it, or when the arc's events are not read.
 */
export function planApproval(events: readonly Ev[], wf: Pick<S['Workflow'], 'states' | 'transitions'>): { by: string; at: number } | undefined {
  const plan = (wf.states ?? []).find((st) => st.approvers)?.name
  if (!plan) return undefined
  for (const e of events) {
    if (e.type !== 'ticket.transitioned') continue
    const d = (e.data ?? {}) as { from?: string; to?: string }
    if (d.from !== plan) continue
    if ((wf.transitions ?? []).some((x) => x.to === d.to && (x.from ?? []).includes(plan) && !x.guards?.requires_reason)) return { by: actorShort(e.actor), at: e.at }
  }
  return undefined
}

/**
 * Who pressed Shape this on an arc, and when (arc-parent.html, B2-G24): its
 * newest move out of the arc workflow's first state along a human-only edge
 * that asks no reason, to a state still open, the move New arc's Shape this
 * makes. Undefined before it, or when the arc's events are not read.
 */
export function shapePressed(events: readonly Ev[], wf: Pick<S['Workflow'], 'initial' | 'states' | 'transitions'>): { by: string; at: number } | undefined {
  const open = new Set((wf.states ?? []).filter((st) => st.category !== 'done' && st.category !== 'closed').map((st) => st.name))
  let got: { by: string; at: number } | undefined
  for (const e of events) {
    if (e.type !== 'ticket.transitioned') continue
    const d = (e.data ?? {}) as { from?: string; to?: string }
    if (d.from !== wf.initial || !d.to || !open.has(d.to)) continue
    if ((wf.transitions ?? []).some((x) => x.to === d.to && (x.from ?? []).includes(wf.initial) && x.guards?.human_only && !x.guards?.requires_reason)) got = { by: actorShort(e.actor), at: e.at }
  }
  return got
}

const TICKET_KEY = /^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]*$/

/**
 * Why the arc is uphill or downhill, from the rollup's own rule (ArcRollup.hill:
 * uphill while a child has an open question, a pending decision or a wait on a
 * person): the first blocked ticket that waits on a decision names the
 * decision, as arc-building.html does, else the first that waits on a person
 * names itself, each with its plan item; with neither, the question or
 * decision is not named, as the rollup does not. The decision may be open,
 * or answered and waiting to be ratified: "not settled yet" is true of both. A wait on another ticket
 * holds no one.
 */
export function hillReason(r: Pick<S['ArcRollup'], 'hill' | 'blocked'> | undefined, me: string | undefined, itemOf: (key: string) => number | undefined): string | undefined {
  if (r?.hill === 'downhill') return 'Nothing waits on a person: only building is left.'
  if (r?.hill !== 'uphill') return undefined
  const b = (r.blocked ?? []).find((x) => x.decision) ?? (r.blocked ?? []).find((x) => x.owed_by && !TICKET_KEY.test(x.owed_by))
  if (!b) return 'A ticket has an open question or a decision pending, so part of the plan is still being worked out.'
  const n = itemOf(b.key)
  const part = n ? `item ${n}` : 'the plan'
  if (b.decision) return `${b.decision} is not settled yet, so part of ${part} is still being worked out.`
  return `${b.key} waits on ${owedWords(b.owed_by ?? '', me)}, so part of ${part} is still being worked out.`
}

/** Whether a workspace event moves the arc page: one on the arc or a ticket of it, a ticket filed (it may be the arc's), or the focus changed. */
export function touchesArc(e: Pick<S['Event'], 'type' | 'tickets' | 'workspace'>, ws: string, keys: ReadonlySet<string>): boolean {
  if (e.workspace !== undefined && e.workspace !== ws) return false
  if (e.type === 'ticket.created' || e.type === 'focus.changed') return true
  return (e.tickets ?? []).some((k) => keys.has(k))
}

/** "Now 2 of 2 arcs in Now", or the place's words when the arc is not in Now. */
export function positionWords(focus: Pick<S['FocusGetOut'], 'now'> | undefined, key: string, otherwise: string): string {
  const now = focus?.now ?? []
  const at = now.findIndex((r) => r.arc === key)
  return at >= 0 ? `Now ${at + 1} of ${plural(now.length, 'project')} in Now` : otherwise
}

/** A paused arc's ready tickets, out of agents' lists (arc-parent.html): "Its 4 ready tickets are out of agents’ lists."; none, undefined. */
export function readyHeldWords(ready: number): string | undefined {
  if (ready <= 0) return undefined
  return ready === 1 ? 'Its 1 ready ticket is out of agents’ lists.' : `Its ${ready} ready tickets are out of agents’ lists.`
}

/**
 * Since when, in which focus version and by whom an arc was paused
 * (arc-parent.html: "since today 10:30 · focus version 12 · by lead"), from
 * focus.get's paused row (B2-G23); by is drawn bold, so it comes apart.
 * Undefined when the server leaves the fields out: the pausing version is
 * redacted or more than 1,000 versions back.
 */
export function pausedSince(row: Pick<S['FocusPausedRow'], 'paused_at' | 'paused_version' | 'paused_by'>, now: number): { words: string; by?: string } | undefined {
  if (row.paused_at === undefined) return undefined
  const day = new Date(row.paused_at).toDateString() === new Date(now).toDateString() ? 'today' : `${dayDate(row.paused_at, now)},`
  const version = row.paused_version !== undefined ? ` · focus version ${row.paused_version}` : ''
  return { words: `since ${day} ${clock(row.paused_at)}${version}`, by: row.paused_by }
}

/**
 * The Focus panel's Before for a paused arc: its place in Now, until the
 * focus version that paused it ("Now 1, until version 12", as
 * arc-parent.html draws it); its place alone when paused_version is absent.
 */
export function beforeWords(row: Pick<S['FocusPausedRow'], 'at' | 'paused_version'>): string {
  return `Now ${row.at}${row.paused_version !== undefined ? `, until version ${row.paused_version}` : ''}`
}

/** A smaller arc of a paused arc: held with it, or kept running as the pause's exception (focus.get's paused[i].except). */
export function smallerPausedWords(arc: string, smaller: string, running: boolean): { line: string; note: string } {
  return running
    ? { line: `Its effort, ${smaller}, keeps running: the pause lists it as an exception.`, note: `Its tickets stay in agents’ lists while ${arc} is paused.` }
    : {
        line: `Its effort, ${smaller}, is held with it: nothing new starts on it until ${arc} is back.`,
        note: 'It was ticked in the pause, as every effort is by default. Unticked, it would have kept running as an exception the focus records.',
      }
}
