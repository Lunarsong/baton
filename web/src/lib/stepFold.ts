// A project's steps folded while it is built (BAT-241, BAT-D111, BAT-D113):
// a step's closed tickets (won't fix, duplicate) fold into one line at its
// foot and leave its count; which steps fold by default follows the
// person's own fold_steps, else the workspace's, else finished. Pure, so
// each rule is tested alone.
import type { ArcChild, PlanGroup } from './arcPage'
export { closedHead, closedLine } from './arcPage'

export type FoldMode = 'finished' | 'all_but_active'

const isClosed = (c: Pick<ArcChild, 'category'>) => c.category === 'closed'
const isOpen = (c: Pick<ArcChild, 'category'>) => c.category !== 'done' && c.category !== 'closed'
const MODES: readonly string[] = ['finished', 'all_but_active']

/** The mode in force: the person's own choice, then the workspace's, then finished. "workspace" is no choice of the person's. */
export function foldMode(person: string | undefined, workspace: string | undefined): FoldMode {
  if (person && MODES.includes(person)) return person as FoldMode
  if (workspace && MODES.includes(workspace)) return workspace as FoldMode
  return 'finished'
}

/** A step's count with its closed tickets left out: "5 of 5 done" for 5 done and 3 won't fix. */
export function stepCount(g: Pick<PlanGroup, 'children'>): { done: number; of: number; closed: number } {
  const closed = g.children.filter(isClosed).length
  return { done: g.children.filter((c) => c.category === 'done').length, of: g.children.length - closed, closed }
}

/** The tickets that are not closed. */
export function liveCount(children: readonly Pick<ArcChild, 'category'>[]): number {
  return children.filter((c) => !isClosed(c)).length
}

/** How it is going's "From its N tickets": the rollup's counts by state category summed, the closed category left out. */
export function liveTotal(categories: Readonly<Record<string, number>>): number {
  return Object.entries(categories).reduce((n, [c, x]) => (c === 'closed' ? n : n + x), 0)
}

/**
 * finished (C): a step with nothing left to do folds: settled done with no open ticket, or with tickets
 * every one done or closed though not settled. An open step with no ticket stays open.
 */
export function foldsFinished(g: Pick<PlanGroup, 'item' | 'children'>): boolean {
  if (g.children.some(isOpen)) return false
  return g.item.state === 'done' || g.children.length > 0
}

export interface FoldFacts {
  /** Whether a claim holds the ticket. */
  held: (key: string) => boolean
  /** Whether the ticket waits on the viewer (childWait's onMe). */
  onMe: (c: ArcChild) => boolean
}

/** all_but_active (A): every step folds but one being worked (a ticket in progress or held) and one with a ticket waiting on the viewer. */
export function foldsAllButActive(g: Pick<PlanGroup, 'children'>, f: FoldFacts): boolean {
  return !g.children.some((c) => !isClosed(c) && (c.category === 'active' || f.held(c.key) || f.onMe(c)))
}

export function stepFolds(mode: FoldMode, g: Pick<PlanGroup, 'item' | 'children'>, f: FoldFacts): boolean {
  return mode === 'all_but_active' ? foldsAllButActive(g, f) : foldsFinished(g)
}

/**
 * The tab session's fold choices: each step's own toggle, and Open all (true) or Close all (false) until a mode is
 * chosen. A step's own toggle wins, then Open all or Close all, then the mode's rule.
 */
export interface FoldChoices {
  steps: Readonly<Record<string, boolean>>
  all?: boolean
}

export function stepOpen(c: FoldChoices, id: string, folds: boolean): boolean {
  return c.steps[id] ?? c.all ?? !folds
}

/** One step's own toggle. */
export function toggleStep(c: FoldChoices, id: string, open: boolean): FoldChoices {
  return { ...c, steps: { ...c.steps, [id]: open } }
}

/** Open all or Close all: every step alike, so the steps' own toggles go. */
export function openAll(open: boolean): FoldChoices {
  return { steps: {}, all: open }
}

/** A mode chosen: Open all or Close all goes, so the mode's folding shows; the steps' own toggles stay. */
export function modeChosen(c: FoldChoices): FoldChoices {
  return { steps: c.steps }
}

/** A folded step's line after its count: ", 1 in progress, 1 in review". */
export function foldedExtras(g: Pick<PlanGroup, 'children'>): string {
  const n = (cat: string) => g.children.filter((c) => c.category === cat).length
  return [
    [n('active'), 'in progress'],
    [n('review'), 'in review'],
  ]
    .filter(([x]) => x)
    .map(([x, w]) => `, ${x} ${w}`)
    .join('')
}

/** Whether a folded step is unsettled though nothing on it is left to do: its line says so. */
export function notSettled(g: Pick<PlanGroup, 'item' | 'children'>): boolean {
  return g.item.state !== 'done' && g.children.length > 0 && !g.children.some(isOpen)
}

/** The tickets a folded step still shows: each not closed that waits on a person or a decision, never on a ticket. */
export function waitingRows<C extends ArcChild>(g: { children: readonly C[] }, wait: (c: C) => { decision?: string; party?: string } | undefined): C[] {
  return g.children.filter((c) => {
    if (isClosed(c)) return false
    const w = wait(c)
    return !!w && (!!w.decision || !!w.party)
  })
}

/** What replaced a closed ticket, from its link.list rows: a ticket that supersedes it, or the one it duplicates. */
export function replacedBy(links: readonly { kind: string; ticket?: string; reverse?: boolean }[]): string | undefined {
  return links.find((l) => !!l.ticket && ((l.kind === 'supersedes' && l.reverse) || (l.kind === 'duplicates' && !l.reverse)))?.ticket
}

/** A closed ticket's reason: the first field its closed state requires that it fills. */
export function closedReason(fields: Readonly<Record<string, unknown>> | undefined, required: readonly string[]): string | undefined {
  for (const k of required) {
    const v = fields?.[k]
    if (typeof v === 'string' && v.trim()) return v
  }
  return undefined
}
