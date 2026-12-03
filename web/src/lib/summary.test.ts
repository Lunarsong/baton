import { describe, expect, it } from 'vitest'
import type { SummaryView } from '../api/types'
import { behindText, charsLeft, checkDraft, draftOf, missingFieldText, parseEvidence, rebase, summaryPatch, verifiedFix, type SummaryDraft } from './summary'

const view: SummaryView = {
  goal: 'Order totals follow the decided rule.',
  status: 'F3 fixed in 9c41e7a; CI running.',
  status_confidence: 'inferred',
  status_evidence: [{ url: 'https://ci.example.org/runs/8812' }],
  next_step: 'When CI passes, resolve F3.',
  notes: '',
  version: 9,
}

describe('summaryPatch (ui_summary_only_changed)', () => {
  it('sends only the fields the user changed', () => {
    const base = draftOf(view)
    expect(summaryPatch(base, { ...base, next_step: 'Move to in-review.' })).toEqual({ next_step: 'Move to in-review.' })
    expect(summaryPatch(base, { ...base })).toEqual({})
    expect(summaryPatch(base, { ...base, notes: 'Receipts checked.' })).toEqual({ notes: 'Receipts checked.' })
  })
  it('sends a new status with its tag and evidence, which the server would otherwise drop', () => {
    const base = draftOf(view)
    expect(summaryPatch(base, { ...base, status: 'CI passed.' })).toEqual({
      status: 'CI passed.',
      status_confidence: 'inferred',
      status_evidence: [{ url: 'https://ci.example.org/runs/8812' }],
    })
    expect(summaryPatch(base, { ...base, status_confidence: 'verified' })).toEqual({ status_confidence: 'verified' })
    expect(summaryPatch(base, { ...base, status_evidence: '' })).toEqual({ status_evidence: [] })
  })
})

describe('summaryPatch (ui_summary_clear_tag)', () => {
  it('sends none when the user takes the tag off a status it keeps', () => {
    const base = draftOf(view)
    expect(summaryPatch(base, { ...base, status_confidence: '' })).toEqual({ status_confidence: 'none' })
    expect(summaryPatch(base, { ...base, status_confidence: '', status_evidence: '' })).toEqual({ status_confidence: 'none', status_evidence: [] })
  })
  it('sends no tag with a new status, which the server leaves untagged', () => {
    const base = draftOf(view)
    expect(summaryPatch(base, { ...base, status: 'CI passed.', status_confidence: '' })).toEqual({
      status: 'CI passed.',
      status_evidence: [{ url: 'https://ci.example.org/runs/8812' }],
    })
  })
})

describe('rebase (ui_summary_reload_keeps_draft)', () => {
  it("keeps the user's changed fields and takes the newest of the rest", () => {
    const old = draftOf(view)
    const draft: SummaryDraft = { ...old, status: 'My status.', notes: 'My notes.' }
    const latest: SummaryDraft = { ...old, goal: 'Their goal.', status: 'Their status.', next_step: 'Their next step.' }
    expect(rebase(old, draft, latest)).toEqual({ ...latest, status: 'My status.', notes: 'My notes.' })
  })
})

describe('checkDraft (ui_verified_needs_evidence)', () => {
  it('asks for evidence before a verified status is sent', () => {
    const d = { ...draftOf(view), status_confidence: 'verified' as const, status_evidence: '' }
    expect(checkDraft(d).status_evidence).toBe(verifiedFix)
    expect(checkDraft({ ...d, status_evidence: 'https://ci.example.org/runs/1' })).toEqual({})
    expect(checkDraft({ ...d, status_evidence: 'e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y' })).toEqual({})
  })
})

describe('checkDraft', () => {
  it('counts characters, not UTF-16 units, against each limit', () => {
    expect(charsLeft('goal', '検'.repeat(300))).toBe(0)
    expect(charsLeft('goal', '😀'.repeat(300))).toBe(0)
    expect(checkDraft({ ...draftOf(view), goal: 'x'.repeat(301) }).goal).toBe('1 characters over the limit of 300.')
  })
  it('takes web addresses and entry ids as evidence, nothing else', () => {
    expect(parseEvidence('https://ci.example.org/1\n\n e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y ')).toEqual([{ url: 'https://ci.example.org/1' }, { entry: 'e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y' }])
    expect(checkDraft({ ...draftOf(view), status_evidence: 'javascript:alert(1)' }).status_evidence).toMatch(/^Not a web address/)
  })
})

describe('words', () => {
  it('says why the summary is behind, and names a missing field', () => {
    expect(behindText({ cause: 'transition', since: 0, seq: 4 }, 42 * 60_000)).toBe('Summary behind: it does not reflect a state change from 42 min ago')
    expect(missingFieldText('summary.goal')).toBe('goal')
    expect(missingFieldText('summary.next_step')).toBe('next step')
  })
})
