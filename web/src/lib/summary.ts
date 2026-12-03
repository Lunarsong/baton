// The living summary as the ticket page edits it (design 7.1; slice 2a
// plan, section 6): goal, status, next step and notes, each bounded
// (appendix C1), with the status's confidence tag and evidence. A save
// names only what changed from the version the editor began from, so an
// edit of one field never overwrites another's edit of a field this user
// left alone; after a conflict, Reload takes the newest summary and keeps
// the draft of every field the user changed.
import type { Confidence, EvidenceRef, SummaryBehind, SummaryFields, SummaryView } from '../api/types'
import { ago } from './format'
import { guard } from './guard'

const onlyChanged = guard('ui_summary_only_changed', "a summary save sends every field, so it overwrites another's edit of a field this user did not touch")
const reloadKeeps = guard('ui_summary_reload_keeps_draft', 'Reload after a conflict throws away the draft of every field the user changed')
const clearTag = guard('ui_summary_clear_tag', 'choosing No tag for a tagged status sends nothing, so the tag stays and the editor closes as if it had saved')
const verifiedNeedsEvidence = guard('ui_verified_needs_evidence', 'a verified tag without evidence is sent, to be refused, instead of the form saying how to fix it first')

/** The summary's text fields, in the order the page shows them. */
export const SUMMARY_FIELDS = ['goal', 'status', 'next_step', 'notes'] as const
export type SummaryField = (typeof SUMMARY_FIELDS)[number]

/** Each field's limit in characters (appendix C1). */
export const SUMMARY_LIMITS: Record<SummaryField, number> = { goal: 300, status: 600, next_step: 300, notes: 2000 }

/** One name per field, on the ticket, in the editor and in History (round 1, R1-33): notes is the Description. */
export const SUMMARY_LABELS: Record<SummaryField, string> = { goal: 'Goal', status: 'Status', next_step: 'Next step', notes: 'Description' }

/** What the editor holds: the four texts, the status's tag and its evidence addresses. */
export interface SummaryDraft {
  goal: string
  status: string
  next_step: string
  notes: string
  status_confidence: Confidence | ''
  /** One evidence reference a line: a web address or an entry id. */
  status_evidence: string
}

export function draftOf(v: SummaryView): SummaryDraft {
  return {
    goal: v.goal ?? '',
    status: v.status ?? '',
    next_step: v.next_step ?? '',
    notes: v.notes ?? '',
    status_confidence: v.status_confidence ?? '',
    status_evidence: evidenceText(v.status_evidence ?? []),
  }
}

/** Evidence references as the editor shows them, one per line. */
export function evidenceText(refs: readonly EvidenceRef[]): string {
  return refs.map((r) => r.url ?? r.entry ?? r.attachment ?? '').filter(Boolean).join('\n')
}

/** Evidence lines as references: an entry id, an attachment id (slice 4), else a web address. */
export function parseEvidence(text: string): EvidenceRef[] {
  return text
    .split(/\n/)
    .map((l) => l.trim())
    .filter(Boolean)
    .map((l) => (/^e_[0-9A-HJKMNP-TV-Z]{26}$/.test(l) ? { entry: l } : /^at_[0-9A-HJKMNP-TV-Z]{26}$/.test(l) ? { attachment: l } : { url: l }))
}

/** Characters, as the server counts them: code points, not UTF-16 units. */
export function chars(s: string): number {
  return [...s].length
}

/** Characters left of a field's limit; negative when over. */
export function charsLeft(field: SummaryField, text: string): number {
  return SUMMARY_LIMITS[field] - chars(text)
}

/** The fields a draft changed from its base. */
export function changedFields(base: SummaryDraft, draft: SummaryDraft): (keyof SummaryDraft)[] {
  return (Object.keys(draft) as (keyof SummaryDraft)[]).filter((k) => norm(k, draft[k]) !== norm(k, base[k]))
}

function norm(k: keyof SummaryDraft, v: string): string {
  return k === 'status_evidence' ? evidenceText(parseEvidence(v)) : v
}

/**
 * The fields a save sends: only what changed from base. A new status
 * carries its tag and evidence along, since the server leaves a new status
 * untagged and without evidence unless they come with it. No tag on a
 * status that keeps its words sends status_confidence "none", which clears
 * the tag: the server keeps a tag no edit names.
 */
export function summaryPatch(base: SummaryDraft, draft: SummaryDraft): SummaryFields {
  const changed = new Set(onlyChanged.off() ? (Object.keys(draft) as (keyof SummaryDraft)[]) : changedFields(base, draft))
  const out: SummaryFields = {}
  for (const f of SUMMARY_FIELDS) if (changed.has(f)) out[f] = draft[f]
  const statusMoved = changed.has('status')
  if (statusMoved || changed.has('status_confidence')) {
    if (draft.status_confidence) out.status_confidence = draft.status_confidence
    else if (!statusMoved && base.status_confidence && !clearTag.off()) out.status_confidence = 'none'
  }
  if (statusMoved || changed.has('status_evidence')) {
    const ev = parseEvidence(draft.status_evidence)
    if (ev.length || changed.has('status_evidence')) out.status_evidence = ev
  }
  return out
}

/**
 * After a conflict: the newest summary becomes the base, and the draft
 * keeps every field the user changed from the old base; the rest take the
 * newest values.
 */
export function rebase(oldBase: SummaryDraft, draft: SummaryDraft, latest: SummaryDraft): SummaryDraft {
  if (reloadKeeps.off()) return { ...latest }
  const mine = new Set(changedFields(oldBase, draft))
  const out = { ...latest }
  for (const k of mine) (out as Record<string, string>)[k] = draft[k]
  return out
}

/** Problems to fix before a save, by field; empty when it may be sent. */
export function checkDraft(d: SummaryDraft): Partial<Record<keyof SummaryDraft, string>> {
  const out: Partial<Record<keyof SummaryDraft, string>> = {}
  for (const f of SUMMARY_FIELDS) {
    const left = charsLeft(f, d[f])
    if (left < 0) out[f] = `${-left} characters over the limit of ${SUMMARY_LIMITS[f]}.`
  }
  const ev = parseEvidence(d.status_evidence)
  if (ev.length > 10) out.status_evidence = 'At most 10 references.'
  const bad = ev.find((r) => r.url !== undefined && !/^https?:\/\/[!-~]+$/.test(r.url))
  if (bad) out.status_evidence = `Not a web address, an entry id or an attachment id: ${bad.url}`
  if (verifiedWithoutEvidence(d.status_confidence, ev.length)) out.status_evidence = verifiedFix
  return out
}

/** Whether a tag is verified with no evidence, which the server refuses (I19). */
export function verifiedWithoutEvidence(confidence: string | undefined, evidence: number): boolean {
  return !verifiedNeedsEvidence.off() && confidence === 'verified' && evidence === 0
}

/** What to do about a verified tag without evidence (I19). */
export const verifiedFix = 'A verified tag needs evidence: add a web address, an entry id or an attachment id, one per line, or choose inferred or assumed.'

/**
 * The hints every evidence, next-steps and paths field shares, in one
 * place, so they say it one way (round 3, R3-41).
 */
export const EVIDENCE_HINT = 'One per line: a web address, an entry id (e_…) or an attachment id (at_…); at most 10.'
export const EVIDENCE_PLACEHOLDER = 'https://…, an entry id or an attachment id, one per line'
export const NEXT_STEPS_HINT = 'One per line: at most 4 lines of 150 characters each.'
export const PATHS_HINT = 'Repository-relative paths, one per line.'

/** Why the summary is behind, as the flags line says it. */
export function behindText(b: SummaryBehind, now: number): string {
  const what = { transition: 'a state change', status: 'a status entry', evidence: 'an evidence entry', handoff: 'a hand-off' }[b.cause] ?? 'a change'
  return `Summary behind: it does not reflect ${what} from ${ago(b.since, now)}`
}

/** A required field's name as people read it: "summary.goal" is "goal". */
export function missingFieldText(f: string): string {
  if (f.startsWith('summary.')) {
    const k = f.slice('summary.'.length) as SummaryField
    return (SUMMARY_LABELS[k] ?? k).toLowerCase()
  }
  return f.replace(/^fields\./, '').replace(/_/g, ' ')
}
