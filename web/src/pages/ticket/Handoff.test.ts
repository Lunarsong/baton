import { describe, expect, it } from 'vitest'
import { ApiError, type ProblemDoc } from '../../api/client'
import { HANDOFF_REFUSED, ONE_COMMAND, oneCommand, refusedTitle } from './Handoff'

describe('the one command’s line', () => {
  it('names the summary and the move before the claim’s fate, as it does without one', () => {
    expect(oneCommand('keep')).toBe(ONE_COMMAND)
    expect(oneCommand('release')).toBe('One command: your items first, then the hand-off, the summary and the move, then the release. If one part is refused, none is stored.')
    expect(oneCommand('park')).toContain('the summary and the move, then the park.')
  })
})

const problem = (status: number, code: ProblemDoc['code']): ProblemDoc => ({ type: 'about:blank', title: code, status, code, detail: '', fix: '', retryable: false })

describe('a hand-off’s notice title', () => {
  it('says nothing was handed off for a refusal, which stores nothing of the command', () => {
    expect(refusedTitle(new ApiError(problem(409, 'ticket_closed')))).toBe(HANDOFF_REFUSED)
    expect(refusedTitle(new ApiError(problem(428, 'version_required')))).toBe(HANDOFF_REFUSED)
  })

  it('says nothing of the kind when the outcome is not known', () => {
    expect(refusedTitle(new ApiError(problem(0, 'network')))).toBeUndefined()
    expect(refusedTitle(new ApiError(problem(503, 'storage_unavailable')))).toBeUndefined()
    expect(refusedTitle(new Error('Failed to fetch'))).toBeUndefined()
    expect(refusedTitle(undefined)).toBeUndefined()
  })
})
