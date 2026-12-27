// A restore, a merge, an unmerge or a new parent is kept though it has
// tickets wait on each other for ever through a project (BAT-287): its reply
// warns wait_loop, in words that say each step and the wait to end, then the
// call that ends it, which is a program's and not shown.
import type { Violation } from '../api/types'

/** The first loop's words in a reply's warnings, without the call they end with, and how many more loops there are; undefined with none. */
export function waitLoopNotice(warnings: readonly Violation[] | null | undefined): string | undefined {
  const loops = (warnings ?? []).flatMap((w) => (w.code === 'wait_loop' && w.detail ? [w.detail] : []))
  const first = loops[0]
  if (!first) return undefined
  // Each is one loop, but the server's last past three, which starts with how many it stands for.
  const more = loops.slice(1).reduce((n, d) => n + Number(/^(\d+) more loops? like these /.exec(d)?.[1] ?? 1), 0)
  const words = first.replace(/: baton call .*$/s, '.')
  return `${words}${moreLike(more)}`
}

/** " There are 2 more like this.", after a notice that tells the first of several; empty with no more. */
export const moreLike = (more: number): string => (more > 0 ? ` There ${more === 1 ? 'is 1' : `are ${more}`} more like this.` : '')

/** Shows a reply's wait_loop words in one toast, quietly, beside its news, until it is closed, for no page shows them: a merge and a link route their answers here, a move and an approval through noteAnswer. */
export function noteWaitLoops(show: (text: string, tone: 'info', stays: () => boolean) => void, answer: unknown): void {
  const warnings = (answer as { warnings?: unknown } | null | undefined)?.warnings
  const text = Array.isArray(warnings) ? waitLoopNotice(warnings as Violation[]) : undefined
  if (text) show(text, 'info', () => true)
}
