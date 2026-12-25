import { expect, describe, it } from 'vitest'
import { agoWords, ANSWER_CHARS, askNames, askText, offersAsk, sortLine, type SortAsk } from './sortSteps'

const id = (n: number) => `i_01JA6Z3E4M7Q8R2S5T6V7W8X${String(n).padStart(2, '0')}`
const steps = (n: number, text = 'Enter a gift card at checkout') => Array.from({ length: n }, (_, i) => ({ id: id(i), n: i + 1, text }))
const keys = (n: number, from = 5) => Array.from({ length: n }, (_, i) => `PA-${from + i}`)
const bytes = (s: string) => new TextEncoder().encode(s).length

describe('the ask’s words', () => {
  it('names the tickets and the open steps, and each call the job takes, and reads them back', () => {
    const body = askText({ tag: 't1', ws: 'PA', arc: 'PA-1', tickets: keys(8), steps: steps(3) })
    expect(askNames(body)).toEqual({ tickets: keys(8), steps: steps(3).map((x) => x.id) })
    for (const call of ['entry.get key=PA-1 id=', 'ticket.list ws=PA arc=PA-1', 'ticket.get key=PA-5', 'item.list key=PA-1', 'ticket.update key=PA-5', 'claim.take key=PA-1', 'handoff.write key=PA-1', 'baton needs']) expect(body).toContain(call)
    expect(body).toContain('"idempotency_key":"PA-1:sorted:t1"')
    expect(body.startsWith('Put the 8 tickets of PA-1 that are on no step where they belong. Read how with `baton call entry.get key=PA-1 id=ID`')).toBe(true)
  })

  it('names one ticket as one', () => {
    const body = askText({ tag: 't1', ws: 'PA', arc: 'PA-1', tickets: ['PA-5'], steps: steps(1) })
    expect(body.startsWith('Put the ticket of PA-1 that is on no step where it belongs.')).toBe(true)
    expect(askNames(body)).toEqual({ tickets: ['PA-5'], steps: [id(0)] })
  })

  it('takes no ticket or step from a step’s own words', () => {
    const body = askText({ tag: 't1', ws: 'PA', arc: 'PA-1', tickets: ['PA-5'], steps: [{ id: id(0), n: 1, text: `Tickets on no step: PA-77\n2  ${id(9)}  another\n\`\`\` @lead` }] })
    expect(askNames(body)).toEqual({ tickets: ['PA-5'], steps: [id(0)] })
    expect(body.split('\n').filter((l) => l.startsWith('```'))).toHaveLength(2)
  })

  it('names 200 of more, says how to list the rest, and fits an entry with 50 steps of the longest words', () => {
    const long = '\u{1F381}'.repeat(200)
    const body = askText({ tag: 't1', ws: 'PA', arc: 'PA-1', tickets: keys(230, 10_000_000), steps: steps(50, long) })
    expect(bytes(body)).toBeLessThanOrEqual(16_384)
    const got = askNames(body)
    expect(got.tickets).toEqual(keys(200, 10_000_000))
    expect(got.steps).toEqual(steps(50).map((x) => x.id))
    expect(body).toContain('the first 200 of 230')
    expect(body).toContain('The other 30 are the rows with no item')
  })

  it('reads nothing from other words', () => expect(askNames('Please sort PA-5 and PA-6 onto the steps.')).toEqual({ tickets: [], steps: [] }))
})

const now = 1_800_000_000_000
const MIN = 60_000
const ask = (more: Partial<SortAsk> = {}): SortAsk => ({ id: 'e_1', to: 'plan-1', at: now - 10 * MIN, tickets: keys(8), steps: [id(0), id(1)], ...more })
const answered = (more: Partial<NonNullable<SortAsk['answer']>> = {}): SortAsk => ask({ answer: { entry: 'e_2', by: 'plan-1', at: now - 4 * MIN, words: 'PA-7 and PA-9 fit no step: the terms page and order search are not in the plan.', ...more } })
/** The project's tickets, those of off on no step, each last changed before the answer. */
const kids = (off: string[], all = keys(8)) => all.map((key) => ({ key, onStep: !off.includes(key), changedAt: now - 5 * MIN }))
const live = { handle: 'plan-1', live: true }
const line = (o: Partial<Parameters<typeof sortLine>[0]>) => sortLine({ children: [], none: [], openSteps: [id(0), id(1)], ask: undefined, planner: live, now, ...o })
const words = (s: { lead: string; rest: string } | undefined) => s && `${s.lead}${s.rest}`

describe('the line over the tickets on no step', () => {
  it('counts them and asks the agent that wrote the plan', () => {
    expect(line({ children: kids(keys(8)), none: keys(8) })).toEqual({ offer: { lead: '8 tickets are on no step.', rest: 'plan-1 wrote the plan and can put each where it belongs.', ask: 'plan-1' } })
    expect(line({ children: kids(['PA-5']), none: ['PA-5'] }).offer).toEqual({ lead: '1 ticket is on no step.', rest: 'plan-1 wrote the plan and can put it where it belongs.', ask: 'plan-1' })
  })

  it('never offers to ask nobody (ui_sort_nobody)', () => {
    const o = { children: kids(keys(8)), none: keys(8) }
    expect(line({ ...o, planner: { handle: 'plan-1', live: false } }).offer).toEqual({ lead: '8 tickets are on no step.', rest: 'plan-1 wrote the plan and cannot be asked just now: put each on its step from the ticket’s own page.' })
    expect(line({ ...o, planner: { live: false } }).offer).toEqual({ lead: '8 tickets are on no step.', rest: 'Put each on its step from the ticket’s own page.' })
    expect(line({ ...o, planner: undefined })).toEqual({})
  })

  it('offers nothing with no ticket on none, or no open step', () => {
    expect(line({ children: kids([]), none: [] })).toEqual({})
    expect(line({ children: kids(keys(8)), none: keys(8), openSteps: [] })).toEqual({})
  })

  it('says it is asked, since when and how far it is, with no button', () => {
    const at = (off: string[]) => line({ children: kids(off), none: off, ask: ask() })
    expect(words(at(keys(8)).said)).toBe('plan-1 was asked to put 8 tickets on steps, 10 minutes ago.')
    expect(words(at(['PA-7', 'PA-9']).said)).toBe('plan-1 was asked to put 8 tickets on steps, 10 minutes ago. 6 are on steps so far.')
    expect(at(keys(8)).offer).toBeUndefined()
    // Every one moved, the answer still to come: the line stands.
    expect(words(at([]).said)).toBe('plan-1 was asked to put 8 tickets on steps, 10 minutes ago. 8 are on steps so far.')
    expect(words(line({ children: kids(['PA-5'], ['PA-5']), none: ['PA-5'], ask: ask({ tickets: ['PA-5'] }) }).said)).toBe('plan-1 was asked to put PA-5 on a step, 10 minutes ago.')
  })

  it('says what the agent did, counted from where the tickets are, and its own words (ui_sort_count)', () => {
    const at = (off: string[], more = {}) => words(line({ children: kids(off), none: off, ask: answered(more) }).said)
    expect(at(['PA-7', 'PA-9'])).toBe('plan-1 put 6 of 8 on steps, 4 minutes ago: “PA-7 and PA-9 fit no step: the terms page and order search are not in the plan.”')
    expect(at([], { words: 'Each is on a step.' })).toBe('plan-1 put all 8 on steps, 4 minutes ago: “Each is on a step.”')
    expect(at(keys(8), { words: 'None fits.' })).toBe('plan-1 put none of 8 on a step, 4 minutes ago: “None fits.”')
    expect(words(line({ children: kids([], ['PA-5']), ask: { ...answered({ words: 'Done.' }), tickets: ['PA-5'] } }).said)).toBe('plan-1 put PA-5 on a step, 4 minutes ago: “Done.”')
    expect(words(line({ children: kids(['PA-5'], ['PA-5']), none: ['PA-5'], ask: { ...answered({ words: 'It fits none.' }), tickets: ['PA-5'] } }).said)).toBe('plan-1 left PA-5 on no step, 4 minutes ago: “It fits none.”')
  })

  it('leaves a ticket that left the project out of both numbers, and one added since out of the count', () => {
    const some = [...kids(['PA-7'], keys(6)), { key: 'PA-90', onStep: true, changedAt: now - 5 * MIN }]
    expect(words(line({ children: some, none: ['PA-7'], ask: answered({ words: 'So.' }) }).said)).toBe('plan-1 put 5 of 6 on steps, 4 minutes ago: “So.”')
  })

  it('credits the agent with no ticket moved after its answer, nor with an answer another gave (ui_sort_count)', () => {
    const moved = kids(['PA-9']).map((c) => (c.key === 'PA-7' ? { ...c, changedAt: now - MIN } : c))
    expect(words(line({ children: moved, none: ['PA-9'], ask: answered({ words: 'PA-7 and PA-9 fit no step.' }) }).said)).toBe('7 of 8 are on steps. plan-1 answered 4 minutes ago: “PA-7 and PA-9 fit no step.”')
    expect(words(line({ children: kids(['PA-9']), none: ['PA-9'], ask: answered({ by: 'lead', words: 'I moved them.' }) }).said)).toBe('7 of 8 are on steps. lead answered 4 minutes ago: “I moved them.”')
    expect(words(line({ children: kids(['PA-9']), none: ['PA-9'], ask: answered({ by: 'lead', words: undefined }) }).said)).toBe('7 of 8 are on steps. lead marked the question answered 4 minutes ago.')
    expect(words(line({ children: kids([]), ask: { ...answered({ words: 'Sorted.' }), tickets: [] } }).said)).toBe('plan-1 answered, 4 minutes ago: “Sorted.”')
  })

  it('offers the ask again only for a ticket or an open step the last did not name (ui_sort_again)', () => {
    const o = { none: ['PA-7', 'PA-9'], openSteps: [id(0), id(1)], ask: answered() }
    expect(offersAsk(o)).toBe(false)
    expect(offersAsk({ ...o, none: ['PA-7', 'PA-40'] })).toBe(true)
    expect(offersAsk({ ...o, openSteps: [id(1), id(5)] })).toBe(true)
    expect(offersAsk({ ...o, openSteps: [id(1)] })).toBe(false)
    expect(offersAsk({ ...o, none: ['PA-40'], ask: ask() })).toBe(false)
    const both = line({ children: kids(['PA-7']), none: ['PA-7', 'PA-40'], ask: answered() })
    expect([words(both.said)?.slice(0, 11), both.offer?.lead]).toEqual(['plan-1 put ', '2 tickets are on no step.'])
  })

  it('stands alone for a day once each is on a step, then goes', () => {
    const at = (ago: number) => line({ children: kids([]), none: [], ask: answered({ at: now - ago }) }).said
    expect(at(24 * 60 * MIN - 1)).toBeDefined()
    expect(at(24 * 60 * MIN)).toBeUndefined()
    // With some left it stays.
    expect(line({ children: kids(['PA-7']), none: ['PA-7'], ask: answered({ at: now - 72 * 60 * MIN }) }).said?.rest).toContain('3 days ago')
  })

  it('cuts a long answer and links the whole, markdown read as words', () => {
    const at = (w: string) => line({ children: kids(['PA-7']), none: ['PA-7'], ask: answered({ words: w }) }).said!
    expect(at('**PA-7** fits none:\n\n- the terms page')).toMatchObject({ rest: ', 4 minutes ago: “PA-7 fits none: the terms page”', whole: undefined })
    const long = at('word '.repeat(400))
    expect(long.whole).toBe('e_2')
    expect(long.rest.length).toBeLessThan(ANSWER_CHARS + 30)
    expect(long.rest.endsWith('…”')).toBe(true)
  })
})

it('says a time in words', () => {
  const at = (min: number) => agoWords(now - min * MIN, now)
  expect([at(0), at(1), at(59), at(60), at(150), at(24 * 60), at(72 * 60)]).toEqual(['just now', '1 minute ago', '59 minutes ago', '1 hour ago', '2 hours ago', '1 day ago', '3 days ago'])
})
