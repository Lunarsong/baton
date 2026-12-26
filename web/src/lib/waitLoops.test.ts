import { describe, expect, it } from 'vitest'
import { noteWaitLoops, waitLoopNotices } from './waitLoops'

// The server's words (internal/ticket/waitloop.go), a call at the end of each loop told in full.
const loop =
  "PA-7 waits on PA-1, PA-1 is a project, finished only when PA-3 is, and PA-3 waits on PA-7: they wait on each other for ever. Cancel PA-7's wait on PA-1 to end this"
const call = `: baton call wait.cancel key=PA-7 id=w_01JA6Z3E4M7Q8R2S5T6V7W8X9Y --body '{"expected_version":2,"reason":"It is part of a loop of tickets that wait on each other for ever"}'.`
const others = "Others wait on each other for ever through PA-1 too, until these end: PA-8's wait on PA-1 and PA-9's wait on PA-1."

describe('waitLoopNotices and noteWaitLoops (tickets that wait on each other for ever)', () => {
  it('is each wait_loop warning’s words, without its call', () => {
    expect(
      waitLoopNotices([
        { code: 'focus_full', field: 'focus', detail: 'The focus is full.' },
        { code: 'wait_loop', field: 'waits', detail: loop + call },
        { code: 'wait_loop', field: 'waits', detail: others },
      ]),
    ).toEqual([`${loop}.`, others])
    expect(waitLoopNotices(undefined)).toEqual([])
  })
  it('shows them quietly, in one toast, from any reply', () => {
    const shown: [string, string][] = []
    const show = (text: string, tone: 'info') => void shown.push([text, tone])
    noteWaitLoops(show, { ticket: { key: 'PA-1' }, warnings: [{ code: 'wait_loop', field: 'waits', detail: loop + call }, { code: 'wait_loop', field: 'waits', detail: others }] })
    noteWaitLoops(show, { ticket: { key: 'PA-1' } })
    noteWaitLoops(show, undefined)
    expect(shown).toEqual([[`${loop}. ${others}`, 'info']])
  })
})
