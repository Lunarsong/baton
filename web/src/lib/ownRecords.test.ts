import { describe, expect, it } from 'vitest'
import type { DecisionRow } from '../api/types'
import { agentsOwn, changeNote, notConfirmed, ownConfirms, ownGroups, ownLead, ownLine, ownWords } from './ownRecords'

const DAY = 86_400_000
const NOW = Date.UTC(2026, 11, 28, 12)
const rec = (n: number, over: Partial<DecisionRow> = {}, stands: number | null = 7): DecisionRow =>
  ({ key: `PA-D${n}`, raised_by: 'impl-1', raised_at: NOW - n * DAY, ticket: `PA-${n}`, own_record: { source: `pull request 5${n}`, ...(stands === null ? {} : { stands_at: NOW - n * DAY + stands * DAY }) }, ...over }) as DecisionRow

describe('what agents decided without the viewer (BAT-185)', () => {
  it('is one group for each agent, the last to record first, the newest first in each', () => {
    const got = ownGroups([rec(3), rec(1, { raised_by: 'rev-1' }), rec(2), rec(4, { raised_by: 'rev-1' })])
    expect(got.map((g) => [g.agent, g.rows.map((r) => r.key)])).toEqual([
      ['rev-1', ['PA-D1', 'PA-D4']],
      ['impl-1', ['PA-D2', 'PA-D3']],
    ])
  })

  it('says that nothing waits, and when each stands by its own days', () => {
    expect(ownWords([rec(1), rec(2)])).toEqual({ waits: '', stands: 'Nothing waits on you. Each stands by itself after 7 days.' })
    expect(ownWords([rec(1)]).stands).toBe('Nothing waits on you. It stands by itself after 7 days.')
    expect(ownWords([rec(1), rec(2, {}, 3)]).stands).toBe('Nothing waits on you. Each stands by itself on the day it says.')
    expect(ownLine(rec(1))).toBe('PA-1 · pull request 51 · stands on 3 Jan')
  })

  it('says what waits for the viewer, its kind closed to agents since, and lists it first (ui_own_waits)', () => {
    const shut = rec(2, {}, null)
    expect(ownWords([shut])).toEqual({ waits: 'It waits for you: agents may no longer decide this kind.', stands: '' })
    expect(ownWords([rec(1), shut])).toEqual({ waits: '1 waits for you: agents may no longer decide this kind.', stands: 'The other stands by itself after 7 days.' })
    expect(ownWords([shut, rec(3, {}, null)]).waits).toBe('All wait for you: agents may no longer decide this kind.')
    expect(ownGroups([rec(1), shut])[0].rows.map((r) => r.key)).toEqual(['PA-D2', 'PA-D1'])
    expect(ownLine(shut)).toBe('PA-2 · pull request 52 · waits for you')
  })

  it('leads its own page with who decided it, and whom it waits for, if anyone', () => {
    const d = (own_record: object) => ({ raised: { by: { kind: 'agent', handle: 'impl-1' } }, ratified_by: 'role:owner', own_record }) as never
    expect(ownLead(d({ stands_at: NOW + 2 * DAY }), true, false)).toBe('impl-1 decided this without asking. Nothing waits on you: it stands by itself on 30 Dec.')
    expect(ownLead(d({}), true, false)).toBe('impl-1 decided this without asking. Agents may no longer decide this kind, so it waits for you.')
    expect(ownLead(d({}), false, false)).toContain('so it waits for role owner.')
    // Its card's first line names the agent: said once.
    expect(ownLead(d({ stands_at: NOW + 2 * DAY }), true, true)).toBe('Nothing waits on you: it stands by itself on 30 Dec.')
  })

  it('is the agent’s own for good, not only until it is settled; a person’s record and a question are not (ui_own_lasts)', () => {
    const d = (kind: string, over: object) => ({ raised: { by: { kind, handle: 'x' } }, ...over }) as never
    expect(agentsOwn(d('agent', { source: 'pull request 5', own_record: { source: 'pull request 5' } }))).toBe(true)
    expect(agentsOwn(d('agent', { source: 'pull request 5' }))).toBe(true)
    expect(agentsOwn(d('human', { source: 'the stand-up' }))).toBe(false)
    expect(agentsOwn(d('agent', {}))).toBe(false)
  })

  it('says who confirms it, and promises a day only while it stands by itself', () => {
    const d = (own_record?: object) => ({ ratified_by: 'role:owner', own_record }) as never
    expect(ownConfirms(d({ stands_at: NOW }), () => 'Monday')).toBe('Role owner. If nobody confirms or changes it by Monday, it stands.')
    expect(ownConfirms(d({}), () => 'Monday')).toBe('Role owner. It waits for them: agents may no longer decide this kind.')
    expect(ownConfirms(d(), () => 'Monday')).toBe('Role owner.')
  })

  it('says what a change does and does not do, and who is told', () => {
    expect(changeNote(rec(8))).toBe('Your words take its place on PA-8, and impl-1 is told. It undoes nothing by itself: work already done stays until someone changes it.')
  })

  it('says of each that was not confirmed why, and hides none', () => {
    const got = notConfirmed(['A', 'B', 'C', 'D'], [{ index: 0, status: 200 }, { index: 1, status: 409, problem: { code: 'version_conflict' } }, { index: 2, status: 409, problem: { code: 'decision_closed' } }, undefined] as never)
    expect(got).toEqual({ B: 'It changed since you read it. Look again, then confirm it.', C: 'It was settled since you read it.', D: 'The server gave no answer for it.' })
  })
})
