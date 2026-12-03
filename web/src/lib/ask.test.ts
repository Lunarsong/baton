import { describe, expect, it } from 'vitest'
import type { MemberView, TicketRow } from '../api/types'
import { askedToast, askPlan, findTickets, keyTyped, questionTitle, QUESTION_LABEL, workspaceChoice } from './ask'
import { KeyReader } from './keys'

describe('workspaceChoice (R248)', () => {
  const ms = [
    { workspace: 'PA', name: 'Project A', access: 'admin' },
    { workspace: 'PV', access: 'viewer' },
    { workspace: 'PB', name: 'Project B', access: 'member' },
  ]
  it('offers the workspaces the person may write in, the one used last chosen, else the first', () => {
    expect(workspaceChoice(ms).options).toEqual([
      { value: 'PA', label: 'Project A (PA)' },
      { value: 'PB', label: 'Project B (PB)' },
    ])
    expect(workspaceChoice(ms, 'PB').start).toBe('PB')
    expect(workspaceChoice(ms).start).toBe('PA')
    // One the person only reads, or has left, is not chosen.
    expect(workspaceChoice(ms, 'PV').start).toBe('PA')
    expect(workspaceChoice(ms, 'ZZ').start).toBe('PA')
    expect(workspaceChoice([]).start).toBeUndefined()
  })
  it('starts at the first wanted the person may write in, the page’s then the one used last, and says whether one was chosen (R284)', () => {
    expect(workspaceChoice(ms, 'PB', 'PA')).toMatchObject({ start: 'PB', chosen: true })
    expect(workspaceChoice(ms, 'PV', 'PB')).toMatchObject({ start: 'PB', chosen: true })
    expect(workspaceChoice(ms, undefined, 'PB')).toMatchObject({ start: 'PB', chosen: true })
    expect(workspaceChoice(ms, 'PV', 'ZZ')).toMatchObject({ start: 'PA', chosen: false })
    expect(workspaceChoice(ms)).toMatchObject({ start: 'PA', chosen: false })
  })
})

const members = [
  { handle: 'lead', kind: 'human', roles: ['owner'] },
  { handle: 'impl-2', kind: 'agent', roles: ['implementer'] },
] as MemberView[]

describe('askPlan (D68 B; R241, R243)', () => {
  const text = 'Did October’s export include refunds?\n\nThe totals differ.'
  it('makes a new question ticket labelled question, titled with the question, assigned to a member asked', () => {
    const p = askPlan({ about: 'new', addressee: 'impl-2', text, block: true, members })
    expect(p.create).toEqual({ title: 'Did October’s export include refunds?', labels: [QUESTION_LABEL], assignees: ['impl-2'] })
    expect(p.entry).toEqual({ type: 'question', body: text, fields: { addressee: 'impl-2' } })
    // Its own question never blocks it.
    expect(p.block).toBe(false)
  })
  it('leaves a question ticket to a role or any human unassigned', () => {
    expect(askPlan({ about: 'new', addressee: 'role:implementer', text, block: false, members }).create?.assignees).toEqual([])
    expect(askPlan({ about: 'new', addressee: 'any_human', text, block: false, members }).create?.assignees).toEqual([])
  })
  it('asks on this ticket or another, and may block it', () => {
    expect(askPlan({ about: 'this', ticket: 'PA-31', addressee: 'impl-2', text, block: true, members })).toMatchObject({ ticket: 'PA-31', block: true })
    const other = askPlan({ about: 'other', ticket: 'PA-7', addressee: 'role:implementer', text, block: false, members })
    expect(other.create).toBeUndefined()
    expect(other.ticket).toBe('PA-7')
  })
})

describe('questionTitle', () => {
  it('takes the first line with text, without its Markdown marks, cut to 200', () => {
    expect(questionTitle('\n## Which total?\nmore')).toBe('Which total?')
    const long = questionTitle('x'.repeat(250))
    expect(long).toHaveLength(200)
    expect(long.endsWith('…')).toBe(true)
  })
  it('takes the first plain words of a question that opens with a fenced block, never its fence (R284)', () => {
    expect(questionTitle('~~~ts\n\n~~~\n> Is `may_approve` *on*?')).toBe('Is may_approve on?')
  })
  it('takes the question’s own words first: a fenced or quoted block before them comes after (R288)', () => {
    expect(questionTitle('```\nThree levels: the **summary** row.\n```\n\nWhich level?')).toBe('Which level?')
    expect(questionTitle('~~~\nrefund -12.00\n~~~\n> They said so.\n\n**Which** refund?')).toBe('Which refund?')
    expect(questionTitle('```\nThree levels: the **summary** row.\n```')).toBe('Three levels: the **summary** row.')
    expect(questionTitle('![chart](attachment:at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y)\n**Which** total?')).toBe('Which total?')
  })
  it('takes a table’s first row, its cells joined by spaces, from a question that opens with one (R286)', () => {
    expect(questionTitle('| Level | Rows |\n|---|---|\n| summary | 12 |\n\nWhich level?')).toBe('Level Rows')
  })
})

describe('askedToast', () => {
  it('says whom it asked and where the answer shows', () => {
    // The design's words (ask-1.html, view 3).
    expect(askedToast('impl-2')).toBe('Asked impl-2. Its answer shows on the Dashboard, under You asked.')
    expect(askedToast('role:implementer')).toContain('Asked role implementer.')
    expect(askedToast('any_human')).toContain('Asked any person.')
  })
})

describe('keyTyped', () => {
  it('reads a key of the workspace asked in exactly, any case; other text is words', () => {
    expect(keyTyped(' pa-31 ', 'PA')).toBe('PA-31')
    expect(keyTyped('QB-3', 'PA')).toBeUndefined()
    expect(keyTyped('PA-0', 'PA')).toBeUndefined()
    expect(keyTyped('export PA-31', 'PA')).toBeUndefined()
  })
})

describe('findTickets', () => {
  const rows = [
    { key: 'PA-3', title: 'Export orders', assignees: [], updated_seq: 9 },
    { key: 'PA-4', title: 'Export refunds', assignees: ['impl-2'], updated_seq: 5 },
    { key: 'PA-5', title: 'Login page', assignees: ['impl-2'], updated_seq: 7 },
  ] as unknown as TicketRow[]
  it('finds by key or words, whom it asks first, then the newest change', () => {
    expect(findTickets(rows, 'export', 'impl-2').map((r) => r.key)).toEqual(['PA-4', 'PA-3'])
    expect(findTickets(rows, 'pa-5', '').map((r) => r.key)).toEqual(['PA-5'])
    expect(findTickets(rows, '', '').map((r) => r.key)).toEqual(['PA-3', 'PA-5', 'PA-4'])
  })
})

describe('the q key', () => {
  it('asks, anywhere', () => {
    expect(new KeyReader().read({ key: 'q', target: null } as never, 0)).toBe('ask')
  })
})
