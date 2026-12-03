// The find step's rows for a person (R425): ticket.similar's rows a person is
// shown, at the workspace's thresholds, with their reasons in words. People
// are never refused (R413): New ticket's panel and the ticket page's Similar
// section only show what may be the same work.
import type { components } from '../api/schema'
import { plural } from './format'

export type SimilarRow = components['schemas']['SimilarRow']
export type SimilarConfig = components['schemas']['Similar']

/** The thresholds when the workspace's similar block names none. */
export const STRONG = 70
export const POSSIBLE = 40
/** ticket.similar's text, at most. */
export const DRAFT_BYTES = 4096
/** A title this long asks for similar tickets on New ticket. */
export const DRAFT_MIN = 8

export type Band = 'strong' | 'possible'
export type ShownRow = SimilarRow & { band: Band }

/** A score's band: strong at the strong threshold, possible at the possible one. */
export function bandOf(score: number, cfg?: SimilarConfig): Band | undefined {
  if (score >= (cfg?.strong ?? STRONG)) return 'strong'
  if (score >= (cfg?.possible ?? POSSIBLE)) return 'possible'
  return undefined
}

/**
 * The rows a person is shown, most similar first: possible or stronger, and
 * never a pair someone dismissed (Not related). A pair judged distinct stays,
 * marked with who said so (R439): a person still sees what was ruled out.
 */
export function shownRows(rows: readonly SimilarRow[] | null | undefined, cfg?: SimilarConfig, limit = 5): ShownRow[] {
  const out: ShownRow[] = []
  for (const r of rows ?? []) {
    const band = bandOf(r.score, cfg)
    if (!band || r.judged?.startsWith('dismissed,')) continue
    out.push({ ...r, band })
    if (out.length === limit) break
  }
  return out
}

/** One reason in words: "same error fingerprint" is "Same error". */
function reason(why: string, alone: boolean): string {
  const sp = why.indexOf(' ')
  const head = sp < 0 ? why : why.slice(0, sp)
  const rest = sp < 0 ? '' : why.slice(sp + 1)
  if (why === 'same error fingerprint') return 'Same error'
  switch (head) {
    case 'words':
      return `Same words: ${rest}`
    case 'path':
      return alone ? `Same file: ${rest}` : rest
    case 'directory':
      return `Same folder: ${rest}`
    default:
      return why
  }
}

/** A row's reasons, in words, one line: "Same error · test TestCheckoutTotals · checkout/totals.go". */
export function whyWords(why: readonly string[] | null | undefined): string {
  const list = why ?? []
  const text = list.map((w) => reason(w, list.length === 1)).join(' · ')
  return text.charAt(0).toUpperCase() + text.slice(1)
}

/** A pair judged distinct, in words: "distinct, impl-2" is "Not a duplicate, said impl-2" (R439). */
export function distinctWords(judged: string | undefined): string | undefined {
  const m = /^distinct, (.+)$/.exec(judged ?? '')
  return m ? `Not a duplicate, said ${m[1]}` : undefined
}

/** A row that is no ticket, marked by its kind (R414): an arc reads Project, as people say it (R457). */
export function kindWord(kind: SimilarRow['kind']): string | undefined {
  if (kind === 'arc') return 'Project'
  if (kind === 'design') return 'Design document'
  return undefined
}

/** The phone's one line: "3 similar tickets · 2 strong matches". */
export function lineWords(rows: readonly ShownRow[]): string {
  const strong = rows.filter((r) => r.band === 'strong')
  const head = plural(rows.length, 'similar ticket')
  if (strong.length > 1) return `${head} · ${strong.length} strong matches`
  if (strong.length === 1) return `${head} · ${strong[0]!.key} matches strongly`
  return head
}

/** What New ticket asks with: the title, goal and description, cut to 4 KB on a character. */
export function draftText(title: string, goal: string, notes: string): string {
  const text = [title, goal, notes]
    .map((t) => t.trim())
    .filter(Boolean)
    .join('\n\n')
  const enc = new TextEncoder()
  if (enc.encode(text).length <= DRAFT_BYTES) return text
  let out = ''
  let n = 0
  for (const ch of text) {
    const b = enc.encode(ch).length
    if (n + b > DRAFT_BYTES) break
    out += ch
    n += b
  }
  return out
}
