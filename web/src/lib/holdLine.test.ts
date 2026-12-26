import { describe, expect, it } from 'vitest'
import type { components } from '../api/schema'
import { breakWaitTarget, claimDrift, handedOffWaiting, heldMeta, holderName, lastClaimWords, quietMeta, showsUnheldLine, takeoverForced, unheldMeta } from './holdLine'

type ClaimBrief = components['schemas']['ClaimBrief']
const MIN = 60_000
const now = Date.UTC(2026, 10, 4, 12, 0)
const agent = (o: Partial<ClaimBrief> = {}): ClaimBrief => ({ id: 'c_1', actor: 'impl-2', host_label: 'box-c', role: 'implementer', session: 's_1', state: 'active', taken_at: now - 120 * MIN, version: 3, expires_at: now + 13 * MIN, progress_at: now - 4 * MIN, ...o })
const tm = { lease_s: 900, idle_limit_s: 7200 }

describe('takeoverForced (ui_takeover_forced)', () => {
  it('is forced while the holder still renews, and not once it is idle or has missed two renewals', () => {
    expect(takeoverForced(agent(), tm, now)).toBe(true)
    expect(takeoverForced(agent({ flags: ['idle'] }), tm, now)).toBe(false)
    // Two thirds of a 15-minute lease since the last renewal: 5 min or less left.
    expect(takeoverForced(agent({ expires_at: now + 4 * MIN }), tm, now)).toBe(false)
  })
})

describe('showsUnheldLine (ui_unheld_active_only)', () => {
  it('says nobody holds it only in an active state, as ticket-3.html draws it', () => {
    expect(showsUnheldLine('active')).toBe(true)
    for (const category of ['backlog', 'ready', 'review', 'done', 'closed']) expect(showsUnheldLine(category), category).toBe(false)
  })
})

describe('the hold line in words', () => {
  it('names the holder and its host, when it was claimed and its progress', () => {
    expect(holderName(agent())).toBe('impl-2 · box-c')
    expect(heldMeta(agent(), now)).toBe('claimed 2 h ago · progress 4 min ago')
    expect(heldMeta(agent({ actor: 'lead', host_label: '', human: true, taken_at: now - 60 * MIN, progress_at: undefined }), now)).toBe('claimed 1 h ago')
  })

  // BAT-D121: one sentence, the card's words; none once its hours are over and it stayed.
  it('says since when a quiet ticket is quiet, whose it was and what happens next', () => {
    const since = new Date(2026, 9, 14, 14, 5).getTime()
    const H = 60 * MIN
    const q = { since, until: since + 4 * H, actor: 'impl-1' }
    const names = { state: 'In progress', backTo: 'Ready', me: 'lead' }
    expect(quietMeta({ ...q, back_to: 'ready' }, names, since + H)).toBe('Quiet since 14:05: impl-1’s claim ran out, and it goes back to Ready at 18:05.')
    expect(quietMeta({ ...q, asks: 'lead', session_ended: true }, names, since + H)).toBe('Quiet since 14:05: impl-1’s session ended, and it stays in In progress; you are asked to look at it at 18:05.')
    expect(quietMeta({ ...q, asks: 'lead' }, names, since + 4 * H)).toBe('')
    // A project's goes on past its hours, for another reader too, while someone is asked to look at it (BAT-281).
    expect(quietMeta({ ...q, asks: 'lead' }, { ...names, project: true, me: 'pat' }, since + 4 * H)).toBe('Quiet since 14:05: impl-1’s claim ran out, and nobody has worked on it since; lead is asked to look at it.')
    expect(quietMeta(q, { ...names, project: true }, since + 4 * H)).toBe('')
    expect(quietMeta(undefined, names, since)).toBe('')
  })

  it('says why nobody holding it matters, and how the last claim ended', () => {
    const last = agent({ actor: 'impl-3', state: 'released', ended_at: now - 50 * MIN, ended_by: 'impl-3' })
    expect(unheldMeta('active', 0, ['impl-3', 'implementer'], last, now)).toBe('Active, waiting on nothing: in the ready lists of impl-3 and of implementer. Released by impl-3 50 min ago.')
    expect(unheldMeta('active', 1, [], null, now)).toBe('Active, waiting on a wait: in nobody’s ready list until it closes.')
    // Handed off and released, it waits to be picked up, in neutral words,
    // until someone takes it: a day later too, beside Not moved (R384, R389).
    const entered = now - 4 * 24 * 60 * MIN
    expect(handedOffWaiting('active', last, entered)).toBe(true)
    expect(handedOffWaiting('active', { ...last, ended_at: now - 3 * 24 * 60 * MIN }, entered)).toBe(true)
    expect(handedOffWaiting('active', agent({ state: 'released', end_reason: 'parked', ended_at: now - 5 * MIN }), entered)).toBe(false)
    expect(handedOffWaiting('active', agent({ state: 'expired', ended_at: now - 5 * MIN }), entered)).toBe(false)
    // Taken since, its last claim is live, so it no longer waits.
    expect(handedOffWaiting('active', agent({ state: 'active' }), entered)).toBe(false)
    // Released in backlog or ready, then moved into an active state by a
    // person: the release came before the state's entry, so no hand-off (R388).
    expect(handedOffWaiting('active', last, now - 10 * MIN)).toBe(false)
    expect(unheldMeta('active', 0, ['impl-3'], last, now, true)).toBe('Handed off · waiting to be picked up: in the ready lists of impl-3. Released by impl-3 50 min ago.')
    expect(lastClaimWords(agent({ state: 'broken', ended_at: now - 5 * MIN, ended_by: 'lead' }), now)).toBe('lead broke impl-2’s claim 5 min ago.')
  })

  it('reads Break claim’s wait as a ticket, a member or a role', () => {
    expect(breakWaitTarget('PA-9', ['lead'], ['support'])).toEqual({ kind: 'ticket', target: 'PA-9' })
    expect(breakWaitTarget(' lead ', ['lead'], ['support'])).toEqual({ kind: 'actor', target: 'lead' })
    expect(breakWaitTarget('support', ['lead'], ['support'])).toEqual({ kind: 'role', target: 'support' })
    expect(breakWaitTarget('the receipt wording', ['lead'], ['support'])).toBeUndefined()
  })
  it('says a renewal with progress meanwhile is the same holder, and a new claim a new one', () => {
    expect(claimDrift('c_1', agent({ version: 4 }))).toBe('impl-2 · box-c reported progress meanwhile.')
    expect(claimDrift('c_1', agent({ id: 'c_2', actor: 'impl-1', host_label: 'box-b' }))).toBe('impl-1 · box-b holds it now.')
    expect(claimDrift('c_1', undefined)).toBe('')
  })
})
