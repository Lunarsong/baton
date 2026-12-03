// Correct my answer (slice 2c plan, sections 2 and 6; ruling 13; P-30;
// decision-2c.html's sent card): for an hour after a human's web answer, by
// the answer's server time, the sent card opens the raise form filled from
// the decision, superseding it. It says first who would answer the
// correction: the person, when they hold reversal authority (appendix A6),
// else role owner. When it goes to someone else, the tickets the old
// decision blocked are blocked again by default.
import type { DecisionKind } from '../api/types'
import { guard } from './guard'

const correctWindow = guard('ui_correct_window', 'Correct my answer is offered after its hour has passed')

/** An hour, by the answer's server time. */
export const CORRECT_MS = 3_600_000

/** Whole minutes left to correct an answer given at `at`; 0 once its hour has passed. */
export function correctMinutesLeft(at: number | undefined, now: number): number {
  if (!at) return 0
  const left = at + CORRECT_MS - now
  if (left <= 0) return correctWindow.off() ? 1 : 0
  // A clock read a little before the answer still says at most the hour.
  return Math.min(CORRECT_MS / 60_000, Math.ceil(left / 60_000))
}

/** Whether the person holds reversal authority: a human with a role the kind names, or any human where it names none. */
export function holdsReversal(kinds: readonly DecisionKind[] | undefined, roles: readonly string[]): boolean {
  const k = (kinds ?? []).find((x) => x.name === 'reversal')
  if (!k) return false
  const by = k.answerable_by ?? []
  if (by.length > 0 && !by.includes('human') && !by.includes('any')) return false
  const need = k.roles ?? []
  return need.length === 0 || need.some((r) => roles.includes(r))
}

export interface Correction {
  /** Who answers the correction: the person's handle, or role:owner. */
  to: string
  /** "You would answer the correction yourself." */
  words: string
  /** The raise form, filled from the decision, superseding it. */
  href: string
}

/**
 * Where Correct my answer goes: the raise form with supersedes, addressed
 * to the person or to role owner, the kind reversal, and, when it goes to
 * someone else, the tickets the old decision blocked (P-30).
 */
export function correction(o: { key: string; handle: string; roles: readonly string[]; kinds: readonly DecisionKind[] | undefined; blocked: readonly string[] }): Correction {
  const self = holdsReversal(o.kinds, o.roles)
  const to = self ? o.handle : 'role:owner'
  const ws = o.key.split('-')[0]
  const q = new URLSearchParams({ supersedes: o.key, to, kind: 'reversal' })
  if (!self && o.blocked.length) q.set('blocks', o.blocked.join(','))
  return {
    to,
    words: self ? 'You would answer the correction yourself.' : 'Role owner would answer the correction.',
    href: `/w/${ws}/decide/new?${q.toString()}`,
  }
}

/** "For 58 more minutes.", "For 1 more minute." */
export function correctLeftWords(minutes: number): string {
  return minutes === 1 ? 'For 1 more minute.' : `For ${minutes} more minutes.`
}
