import { describe, expect, it } from 'vitest'
import { bellDot, bellLabel, bellRow, readAll, readOne, type Notification } from './notifications'

const at = Date.UTC(2026, 10, 4, 12, 0)
const forced: Notification = { id: 'PA:120', seq: 120, actor: 'ops', at, kind: 'claim_taken_over', forced: true, new: true, ticket: 'PA-16', text: 'Your claim on PA-16 was taken over by force by ops: Release is at 16:00' }
const takenOver: Notification = { ...forced, forced: undefined, text: 'Your claim on PA-16 was taken over by ops: done' }
const broken: Notification = { id: 'PA:90', seq: 90, actor: 'ops', at: at - 1000, kind: 'claim_broken', ticket: 'PA-26', text: 'Your claim on PA-26 was broken by ops: Needed for the release' }
const signin: Notification = { id: 'signin:s1', at: at - 2000, kind: 'sign_in_failed', new: true, text: '5 failed sign-ins to your account, from an address new to you, 09:12 to 09:40' }
const due: Notification = { id: 'QB-D12', at: at - 3000, kind: 'item_due', new: true, ticket: 'QB-61', text: 'QB-D12 is overdue: Gift card first?' }
const escalated: Notification = { id: 'QB:44', seq: 44, at: at - 4000, kind: 'escalated', new: true, ticket: 'QB-61', text: 'QB-D9 escalated to you: its deadline passed' }
const overridden: Notification = { id: 'PA:70', seq: 70, actor: 'design', at: at - 5000, kind: 'answer_overridden', new: true, text: 'Your answer to PA-D9 was overridden by design' }

describe('the failed sign-ins row (bell-3.html; BAT-104)', () => {
  it('keeps its title to what happened and says the address and the times in its line', () => {
    const r = bellRow(signin)
    expect(r.title).toBe('5 failed sign-ins to your account')
    expect(r.quote).toBe('From an address new to you · 09:12 to 09:40')
    const one = bellRow({ ...signin, text: '6 failed sign-ins to your account, from addresses new to you, at 09:12' })
    expect([one.title, one.quote]).toEqual(['6 failed sign-ins to your account', 'From addresses new to you · at 09:12'])
  })
})

describe('the bell (ui_bell_dot)', () => {
  it('shows a dot while anything is new, and none once all are read; its label says how many', () => {
    expect(bellDot(3)).toBe(true)
    expect(bellDot(0)).toBe(false)
    expect(bellDot(undefined)).toBe(false)
    expect(bellLabel(3)).toBe('Notifications, 3 new')
    expect(bellLabel(0)).toBe('Notifications')
  })
})

describe('the bell’s rows', () => {
  it('say what happened and on what, then the reason, and link to where the person acts', () => {
    expect(bellRow(forced)).toMatchObject({ quote: '“Release is at 16:00”', href: '/t/PA-16', tone: 'danger', ws: 'PA', fresh: true })
    expect(bellRow(broken)).toMatchObject({ tone: 'danger', fresh: false, href: '/t/PA-26' })
    expect(bellRow(takenOver).tone).toBe('')
    expect(bellRow(signin)).toMatchObject({ title: '5 failed sign-ins to your account', quote: 'From an address new to you · 09:12 to 09:40', href: '/me#signins', tone: 'warn', ws: '' })
    expect(bellRow(due)).toMatchObject({ title: 'QB-D12 is overdue', quote: '“Gift card first?”', href: '/d/QB-D12', ws: 'QB' })
    expect(bellRow(escalated)).toMatchObject({ title: 'QB-D9 escalated to you', quote: 'its deadline passed', href: '/d/QB-D9', ws: 'QB' })
    expect(bellRow({ ...forced, actor: undefined }).title).toBe('Your claim on PA-16 was taken over by force by ops')
  })

  it('name who did it first, as bell-3.html words them (ui_bell_actor)', () => {
    expect(bellRow(forced).title).toBe('ops took over PA-16 from you, forced')
    expect(bellRow(takenOver).title).toBe('ops took over PA-16 from you')
    expect(bellRow(broken).title).toBe('ops broke your claim on PA-26')
    expect(bellRow(overridden)).toMatchObject({ title: 'design overrode your answer on PA-D9', href: '/d/PA-D9' })
  })

  it('read forced from the row’s field, never from the server’s words (ui_bell_forced; R233)', () => {
    // A takeover whose words happen to say "by force" is not forced without the field.
    const words = bellRow({ ...takenOver, text: 'Your claim on PA-16 was taken over by force by ops: by force of habit' })
    expect(words).toMatchObject({ title: 'ops took over PA-16 from you', tone: '' })
    // A forced takeover is forced whatever its words.
    expect(bellRow({ ...forced, text: 'Your claim on PA-16 was taken over by ops: Release is at 16:00' })).toMatchObject({ title: 'ops took over PA-16 from you, forced', tone: 'danger' })
  })

  it('read one opened row by its seq, or the sign-in rows’ marker, and a request due by none', () => {
    expect(readOne(forced)).toEqual({ scope: 'notify', workspace: 'PA', seq: 120 })
    expect(readOne(signin)).toEqual({ scope: 'notify', at: signin.at, id: 'signin:s1' })
    expect(readOne(due)).toBeUndefined()
    // An agent that stopped listening has no workspace: the sign-in rows' marker, and the bell links to Team.
    const lapse: Notification = { id: 'lapse:s_1', at, kind: 'agent_not_listening', actor: 'impl-1', new: true, text: "impl-1's session on box-a has not listened for Baton's events since 09:12: start baton wait again" }
    expect(readOne(lapse)).toEqual({ scope: 'notify', at, id: 'lapse:s_1' })
    expect(readAll([signin, lapse], {})).toEqual([{ scope: 'notify', at, id: 'lapse:s_1' }])
    expect(bellRow(lapse).href).toBe('/team')
    expect(readOne(broken)).toBeUndefined()
  })

  it('read all: each workspace with a new row shown to the list’s as_of, a due request’s too, never its head (ui_bell_as_of)', () => {
    const rows = [forced, broken, signin, due]
    expect(readAll(rows, { PA: 120, QB: 300 })).toEqual([
      { scope: 'notify', workspace: 'PA', seq: 120 },
      { scope: 'notify', workspace: 'QB', seq: 300 },
      { scope: 'notify', at: signin.at, id: 'signin:s1' },
    ])
    expect(readAll([broken], { PA: 120 })).toEqual([])
  })
})

// The coordinator's mark (BAT-D55 A): the chip follows the agent's name
// in place of the server's "(coordinator)".
describe('a coordinator row in the bell', () => {
  const acted: Notification = { id: 'PA:130', seq: 130, actor: 'lead-coord', coordinator: true, at, kind: 'coordinator_acted', new: true, ticket: 'PA-9', text: 'lead-coord (coordinator) dropped PA-9: no budget this quarter' }
  it('draws the chip after the name, not the words', () => {
    const r = bellRow(acted)
    expect(r.title).toBe('lead-coord dropped PA-9')
    expect(r.chip).toBe('lead-coord')
    expect(r.quote).toBe('no budget this quarter')
  })
  it('marks a coordinator who broke your claim', () => {
    const r = bellRow({ ...broken, actor: 'lead-coord', coordinator: true, text: 'Your claim on PA-26 was broken by lead-coord (coordinator): Needed for the release' })
    expect(r.title).toBe('lead-coord broke your claim on PA-26')
    expect(r.chip).toBe('lead-coord')
  })
  it('gives no chip to a person or an agent acting as itself', () => {
    expect(bellRow(broken).chip).toBeUndefined()
  })
})
