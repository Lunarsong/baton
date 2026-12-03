// An arc's brief as New arc writes it (docs/design/arcs/new-arc.html; B2-G5,
// R257 G5, R238): the Idea's name is the title, Why it matters the summary's
// goal, the No-gos `fields.no_gos`, Part of the parent and Labels the labels.
// Needs, Done when, Nice-to-haves, Ideas to explore and Rough size have no
// typed home, so they go in the summary's notes as headed sections, in the
// form's order; parseBrief reads them back for the arc's page.
import { charsLeft } from './summary'

export const ROUGH_SIZES = ['A few days', 'A week or two', 'A month or more'] as const

/** The sections the notes hold, each under its heading. */
export const BRIEF_SECTIONS = [
  ['needs', 'Needs'],
  ['doneWhen', 'Done when'],
  ['niceToHaves', 'Nice-to-haves'],
  ['ideas', 'Ideas to explore'],
  ['size', 'Rough size'],
] as const

export type BriefSection = (typeof BRIEF_SECTIONS)[number][0]
export type BriefNotes = Record<BriefSection, string>

export const NO_GOS_MAX = 10
export const NO_GO_BYTES = 120

const bytes = (t: string) => new TextEncoder().encode(t).length

/** The notes for the sections filled, each as "## Heading" and its text; empty when none is. */
export function briefNotes(b: Partial<BriefNotes>): string {
  return BRIEF_SECTIONS.map(([k, head]) => [head, (b[k] ?? '').trim()] as const)
    .filter(([, t]) => t !== '')
    .map(([head, t]) => `## ${head}\n${t}`)
    .join('\n\n')
}

/** The sections of notes briefNotes wrote; text under no known heading is left out. */
export function parseBrief(notes: string): Partial<BriefNotes> {
  const out: Partial<BriefNotes> = {}
  const byHead = new Map<string, BriefSection>(BRIEF_SECTIONS.map(([k, h]) => [h, k]))
  let at: BriefSection | undefined
  const lines: string[] = []
  const flush = () => {
    if (at) out[at] = lines.join('\n').trim()
    lines.length = 0
  }
  for (const line of notes.split('\n')) {
    const m = /^## (.+)$/.exec(line)
    if (m) {
      flush()
      at = byHead.get(m[1].trim())
      continue
    }
    if (at) lines.push(line)
  }
  flush()
  return out
}

/** The No-gos box as `fields.no_gos`: one line each, a typed "- " or "• " dropped, blank lines left out. */
export function noGosLines(text: string): string[] {
  return text
    .split('\n')
    .map((l) => l.replace(/^\s*[-•]\s+/, '').trim())
    .filter((l) => l !== '')
}

/** A ticket's stored no-gos, one each: New project's list, or a text with one per line (BAT-210). */
export function noGosOf(fields: Record<string, unknown> | null | undefined): string[] {
  const v = fields?.no_gos
  if (v === undefined || v === null) return []
  if (Array.isArray(v)) return v.map((x) => String(x ?? '').trim()).filter((x) => x !== '')
  return noGosLines(String(v))
}

/** The section notes cut for length end in: the last heading briefNotes wrote that they hold. */
export function cutSection(notes: string): BriefSection | undefined {
  const byHead = new Map<string, BriefSection>(BRIEF_SECTIONS.map(([k, h]) => [h, k]))
  let last: BriefSection | undefined
  for (const m of notes.matchAll(/^## (.+)$/gm)) last = byHead.get(m[1].trim()) ?? last
  return last
}

/** What keeps the No-gos from being stored (at most 10 lines of at most 120 bytes), in words; empty when they fit. */
export function noGosProblem(lines: readonly string[]): string {
  if (lines.length > NO_GOS_MAX) return `At most ${NO_GOS_MAX} no-gos; this has ${lines.length}.`
  const i = lines.findIndex((l) => bytes(l) > NO_GO_BYTES)
  return i < 0 ? '' : `No-go ${i + 1} is ${bytes(lines[i])} bytes; each is at most ${NO_GO_BYTES}.`
}

/** The four the planner needs before Shape this (the design's rule; the server asks none of them), missing ones by name. */
export function missingForShaping(f: { title: string; needs: string; noGos: string; doneWhen: string }): string[] {
  return [
    ['Idea', f.title],
    ['Needs', f.needs],
    ['No-gos', f.noGos],
    ['Done when', f.doneWhen],
  ]
    .filter(([, v]) => v.trim() === '')
    .map(([name]) => name)
}

/** How many characters the notes have left, as the summary counts them. */
export const notesLeft = (notes: string) => charsLeft('notes', notes)
