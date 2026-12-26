// A restore, a merge, an unmerge or a new parent is kept though it has
// tickets wait on each other for ever through a project (BAT-287): its reply
// warns wait_loop, in words that say each step and the wait to end, then the
// call that ends it, which is a program's and not shown.
import type { Violation } from '../api/types'

/** A reply's wait_loop words, one for each warning, without the call each ends with. */
export function waitLoopNotices(warnings: readonly Violation[] | null | undefined): string[] {
  return (warnings ?? []).flatMap((w) => (w.code === 'wait_loop' && w.detail ? [w.detail.replace(/: baton call .*$/s, '.')] : []))
}

/** Shows a reply's wait_loop words in one toast, quietly, beside its news: every send of a move that can reopen a ticket, a merge or a link routes its answer here. */
export function noteWaitLoops(show: (text: string, tone: 'info') => void, answer: unknown): void {
  const warnings = (answer as { warnings?: unknown } | null | undefined)?.warnings
  const text = Array.isArray(warnings) ? waitLoopNotices(warnings as Violation[]).join(' ') : ''
  if (text) show(text, 'info')
}
