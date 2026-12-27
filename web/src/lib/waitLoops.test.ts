import { describe, expect, it } from 'vitest'
import { noteWaitLoops, waitLoopNotice } from './waitLoops'

// The server's words (internal/ticket/waitloop.go), a call at the end of each loop told in full.
const loop = (k: string) => `PA-1 is a project, finished only when ${k} is, and ${k} waits on PA-1: they wait on each other for ever. Cancel ${k}'s wait on PA-1 to end this`
const call = (k: string) =>
  `: baton call wait.cancel key=${k} id=w_01JA6Z3E4M7Q8R2S5T6V7W8X9Y --body '{"expected_version":2,"reason":"It is part of a loop of tickets that wait on each other for ever"}'.`
const asked =
  "PA-7 waits on PA-1, and PA-1 is a project, finished only when PA-7 is: they wait on each other for ever. To end this, ask impl-1, who added PA-7's wait on PA-1, to withdraw it, or a person on the web to cancel it."
const warning = (detail: string) => ({ code: 'wait_loop', field: 'waits', detail })
const full = (k: string) => warning(loop(k) + call(k))

describe('waitLoopNotice and noteWaitLoops (tickets that wait on each other for ever)', () => {
  it('is the first loop’s words, without its call, and how many more there are', () => {
    const focus = { code: 'focus_full', field: 'focus', detail: 'The focus is full.' }
    const three = [full('PA-2'), full('PA-3'), full('PA-4')]
    expect(waitLoopNotice([focus, full('PA-2')])).toBe(`${loop('PA-2')}.`)
    expect(waitLoopNotice([warning(asked)])).toBe(asked)
    expect(waitLoopNotice([full('PA-2'), focus, full('PA-3')])).toBe(`${loop('PA-2')}. There is 1 more like this.`)
    expect(waitLoopNotice(three)).toBe(`${loop('PA-2')}. There are 2 more like this.`)
    // Past three the server counts the rest in one warning more.
    expect(waitLoopNotice([...three, warning("1 more loop like these goes through PA-1, until this ends: PA-5's wait on PA-1.")])).toBe(
      `${loop('PA-2')}. There are 3 more like this.`,
    )
    const names = ['PA-5', 'PA-6', 'PA-7', 'PA-8', 'PA-9'].map((k) => `${k}'s wait on PA-1`).join(', ')
    expect(waitLoopNotice([...three, warning(`7 more loops like these go through PA-1, until these end: ${names} and 2 more.`)])).toBe(
      `${loop('PA-2')}. There are 9 more like this.`,
    )
    expect(waitLoopNotice([focus])).toBeUndefined()
    expect(waitLoopNotice(undefined)).toBeUndefined()
  })
  it('shows them quietly, in one toast that stays, from any reply', () => {
    const shown: [string, string, boolean][] = []
    const show = (text: string, tone: 'info', stays: () => boolean) => void shown.push([text, tone, stays()])
    noteWaitLoops(show, { ticket: { key: 'PA-1' }, warnings: [full('PA-2'), full('PA-3')] })
    noteWaitLoops(show, { ticket: { key: 'PA-1' } })
    noteWaitLoops(show, undefined)
    expect(shown).toEqual([[`${loop('PA-2')}. There is 1 more like this.`, 'info', true]])
  })
})
