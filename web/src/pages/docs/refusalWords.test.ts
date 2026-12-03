// @vitest-environment jsdom
// R457 (BAT-211): a refusal's words on a document's page and on its
// proposal's page read the API's arc as a project, as the rest of the web
// does (projectWords).
import { describe, expect, it } from 'vitest'
import { ApiError, type ProblemDoc } from '../../api/client'
import { wordsOf } from './Doc'
import { refusal, refusedWords } from './DocProposal'

const problem = (p: Partial<ProblemDoc>) => new ApiError({ type: 'about:blank', title: 'Refused', status: 422, code: 'doc_invalid', ...p } as ProblemDoc)

describe("the document page's refusal words", () => {
  it('reads an arc as a project and a smaller arc as an effort', () => {
    expect(wordsOf(problem({ detail: 'PA-9 is an arc; link a smaller arc instead.' }))).toBe('PA-9 is a project; link an effort instead.')
  })
  it('falls back to the title, then the error, then its own words', () => {
    expect(wordsOf(problem({ detail: undefined, title: 'Not found' }))).toBe('Not found')
    expect(wordsOf(new Error('Failed to fetch'))).toBe('Failed to fetch')
    expect(wordsOf({})).toBe('Baton could not do that.')
  })
})

describe("the proposal page's refusal words", () => {
  it("a refused approval's body reads the arc's words as a project's, its fix too", () => {
    const r = refusal(problem({ status: 409, code: 'doc_changed', detail: 'Section 2 was saved since by an arc’s agent.', fix: 'Ask the arc’s agent to propose it again.' }), 'PA-P1', 'plan-1')
    expect(r?.body).toBe('Section 2 was saved since by a project’s agent. Ask the project’s agent to propose it again.')
  })
  it("a refusal with no fix keeps the page's own", () => {
    const r = refusal(problem({ status: 409, code: 'version_conflict', detail: undefined, fix: undefined }), 'PA-P1', 'plan-1')
    expect(r?.body).toBe('Deny it and ask plan-1 to propose it again, or edit it before approving.')
  })
  it("the dry run's refusal and the decided-a-moment-ago words read project; a missing detail stays empty", () => {
    expect(refusedWords({ detail: 'An arc moved on.', fix: 'Reopen the arc first.' })).toEqual({ detail: 'A project moved on.', fix: 'Reopen the project first.' })
    expect(refusedWords<{ detail?: string; fix?: string }>({}).detail).toBe('')
  })
})
