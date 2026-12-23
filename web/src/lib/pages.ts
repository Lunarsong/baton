// Paged lists and cut rows (appendix C2; slice 1 ruling R14). A list page
// holds up to its limit's rows or its byte budget, whichever comes first,
// and carries next_cursor while more follow: the pages that show a whole
// list follow it to the end. A row over its budget is cut and says
// truncated, with a count beside each list it shortened; the operation it
// names returns it whole.
import { guard } from './guard'
import { leavingSignal, readFor } from './longRead'

const allPagesGuard = guard('ui_all_pages', 'a paged list shows only its first page')
const wholeMembershipsGuard = guard('ui_whole_memberships', 'a sign-in whose answer lists only the memberships that fit keeps that cut list')

/** The most pages followed: 50 pages of up to 200 rows. */
export const MAX_PAGES = 50

const shortfallGuard = guard('ui_list_shortfall', 'a list cut short after MAX_PAGES pages looks whole: allPages drops its cursor and nothing compares the rows with total')

/**
 * Every page of a list, its rows (the member named) joined in order, as one
 * page. page(cursor) fetches one page; the first with no cursor. Its
 * next_cursor is absent once the last page is read, and kept when it stops
 * after MAX_PAGES pages with more to come, so a list cut short never looks
 * whole (finding budgets-09).
 */
export async function allPages<P extends { next_cursor?: string }, K extends keyof P & string>(page: (cursor?: string) => Promise<P>, member: K): Promise<P> {
  const left = leavingSignal() // each page after the first is the same reader's
  const first = await page()
  const rows: unknown[] = [...(((first as Record<string, unknown>)[member] as unknown[] | null) ?? [])]
  let cursor = first.next_cursor
  let pages = 1
  for (; cursor && pages < MAX_PAGES && !allPagesGuard.off(); pages++) {
    const at = cursor
    const next = await readFor(left, () => page(at))
    rows.push(...(((next as Record<string, unknown>)[member] as unknown[] | null) ?? []))
    if (!next.next_cursor || next.next_cursor === cursor) {
      cursor = undefined
      break
    }
    cursor = next.next_cursor
  }
  const more = cursor && pages >= MAX_PAGES && !shortfallGuard.off() ? cursor : undefined
  return { ...first, [member]: rows, next_cursor: more }
}

/**
 * "Showing 1,100 of 1,342.": what a list read with allPages says when it
 * shows fewer rows than its total, or stopped with a cursor; undefined when
 * it is whole.
 */
export function shortfallText(shown: number, page: { next_cursor?: string; total?: number } | undefined): string | undefined {
  if (!page || shortfallGuard.off()) return undefined
  const total = page.total ?? 0
  if (total > shown) return `Showing ${shown.toLocaleString('en')} of ${total.toLocaleString('en')}.`
  if (page.next_cursor) return `Showing the first ${shown.toLocaleString('en')}; more follow.`
  return undefined
}

/** How many more a cut list holds than it shows: its count less those shown, or 0. */
export function moreThanShown(shown: number, count: number | null | undefined): number {
  return count && count > shown ? count - shown : 0
}

/**
 * Whether a sign-in's answer, which is at most 1 KB, listed only the
 * memberships that fit (memberships_count, truncated): auth.session lists
 * them all.
 */
export function membershipsCut(s: { truncated?: boolean; memberships_count?: number; memberships?: unknown[] | null }): boolean {
  if (wholeMembershipsGuard.off()) return false
  return !!s.truncated || moreThanShown((s.memberships ?? []).length, s.memberships_count) > 0
}

/** Runs each in turn, at most n at once, keeping the order: the reads that make cut rows whole. */
export async function inBatches<T, R>(items: readonly T[], n: number, run: (t: T) => Promise<R>): Promise<R[]> {
  const out: R[] = new Array(items.length)
  let next = 0
  const worker = async () => {
    while (next < items.length) {
      const i = next++
      out[i] = await run(items[i]!)
    }
  }
  await Promise.all(Array.from({ length: Math.min(n, items.length) }, worker))
  return out
}
