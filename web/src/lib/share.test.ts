import { describe, expect, it } from 'vitest'
import { forWords } from './needs'
import { decisionWeighIn, leanBarText, leanBody, leaningSummary, mayShareDecision, shareChoices, weighInCount } from './share'

const viewer = (handle: string, roles: string[] = [], access = 'member') => ({ handle, roles, human: true, access })
const members = [
  { handle: 'lead', access: 'admin', roles: [] },
  { handle: 'dee', access: 'member', roles: ['designer'] },
  { handle: 'ines', access: 'member', roles: ['designer'] },
  { handle: 'impl-1', access: 'agent', roles: ['implementer'] },
] as never[]

describe('sharing (R406 part 4)', () => {
  it('says the decider’s line: who weighs in, how many leaned, and how', () => {
    const shared = [{ to: 'role:designer', level: 'weigh_in', by: 'lead' }]
    expect(weighInCount(shared, members)).toBe(2)
    expect(leaningSummary(shared, [{ by: 'dee', choice: 'B' }, { by: 'ines', choice: 'B' }], 2)).toBe('designer, 2 of 2 · 2 lean B')
    expect(leaningSummary(shared, [{ by: 'dee', choice: 'send_back' }], 2, (c) => c.replace('_', ' '))).toBe('designer, 1 of 2 · 1 leans send back')
    expect(leaningSummary([], [], 0)).toBe('')
  })
  it('names who suggests something else in the decider’s line (R422)', () => {
    const shared = [{ to: 'role:designer', level: 'weigh_in', by: 'lead' }]
    expect(leaningSummary(shared, [{ by: 'dee', choice: 'B' }, { by: 'omar', choice: '', other: true }], 3)).toBe('designer, 2 of 3 · 1 leans B, omar suggests something else')
    expect(leaningSummary(shared, [{ by: 'omar', choice: '', other: true }, { by: 'ines', choice: '', other: true }], 3)).toBe('designer, 2 of 3 · omar and ines suggest something else')
  })
  it('sends an option with its line, or other with the words, never both (R422)', () => {
    const draft = { mode: 'option', option: 'B', text: 'Neither.', comment: ' Matches the shop. ' }
    expect(leanBody(draft as never)).toEqual({ option: 'B', line: 'Matches the shop.' })
    expect(leanBody({ ...draft, mode: 'other', text: 'Neither: a link to the shop.\nSoon.' } as never)).toEqual({ other: 'Neither: a link to the shop.\nSoon.' })
    expect(leanBody({ ...draft, mode: 'other', text: ' \n ' } as never)).toBeUndefined()
    expect(leanBody({ ...draft, mode: '', option: '' } as never)).toBeUndefined()
    expect(leanBarText({ other: true }, 'lead', draft as never)).toBe('You suggest something else. lead sees your words with your name; change it until it is answered.')
    expect(leanBarText(undefined, 'lead', { ...draft, mode: 'other' } as never)).toBe('You suggest something else')
    expect(leanBarText({ option: 'B' }, 'lead', draft as never)).toBe('You lean B. lead sees it with your name; change it until it is answered.')
    expect(leanBarText(undefined, 'lead', { ...draft, mode: '', option: '' } as never)).toBe('Choose the option you lean toward, or Other.')
  })
  it('makes the card a leaning only for one asked just to weigh in', () => {
    const d = { state: 'open', addressee: 'lead', addressees: ['lead'], raised: { by: { handle: 'design-1' } }, shared: [{ to: 'role:designer', level: 'weigh_in', by: 'lead' }] } as never
    expect(decisionWeighIn(d, viewer('dee', ['designer']))?.by).toBe('lead')
    expect(decisionWeighIn(d, viewer('lead'))).toBeUndefined()
    expect(mayShareDecision(d, viewer('lead'))).toBe(true)
    expect(mayShareDecision(d, viewer('dee', ['designer']))).toBe(false)
  })
  it('makes the card an answer for an admin asked to weigh in once it has escalated (review 38d, F4)', () => {
    const d = { state: 'open', addressee: 'role:owner', addressees: ['role:owner'], raised: { by: { handle: 'impl-1' } }, shared: [{ to: 'ops-1', level: 'weigh_in', by: 'lead' }] }
    expect(decisionWeighIn(d as never, viewer('ops-1', [], 'admin'))?.by).toBe('lead')
    expect(decisionWeighIn({ ...d, escalated_at: 1 } as never, viewer('ops-1', [], 'admin'))).toBeUndefined()
    expect(decisionWeighIn({ ...d, escalated_at: 1, shared: [{ to: 'dee', level: 'weigh_in', by: 'lead' }] } as never, viewer('dee', ['designer']))?.by).toBe('lead')
  })
  it('offers People who can write and the roles they hold, never an agent, as the grouped picker draws them', () => {
    const groups = shareChoices(members, ['lead'])
    expect(groups.map((g) => g.title)).toEqual(['People', 'Roles'])
    expect(groups.flatMap((g) => g.options.map((o) => o.value))).toEqual(['dee', 'ines', 'role:designer'])
  })
  it('words the Needs rows', () => {
    expect(forWords({ kind: 'approval', for: 'you', shared_by: 'lead' }, 'pat')).toBe('for you, shared by lead')
    expect(forWords({ kind: 'decision', for: 'you', shared_by: 'lead', lean: true }, 'dee')).toBe('lead asks your view')
  })
})
