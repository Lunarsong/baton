import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { LeaseRing } from '../ui/LeaseRing'
import { agentTag, claimBadges, claimsAgainst, heldChip, holderTitle, holderWhere, leaseFill, leaseLeft, leaseWords, spanWords } from './claims'

const MIN = 60_000
const now = Date.UTC(2026, 10, 4, 9, 0)

describe('the lease in words', () => {
  it('says minutes under an hour, hours above, and never rounds a live lease to nothing', () => {
    expect(leaseLeft(now + 11 * MIN - 1000, now)).toBe('11 min')
    expect(leaseLeft(now + 30_000, now)).toBe('under 1 min')
    expect(leaseLeft(now + 7 * 60 * MIN, now)).toBe('7 h')
    expect(leaseLeft(now - 1, now)).toBe('ending')
  })

  it('fills the ring by the time left against the lease', () => {
    expect(leaseFill(now + 11 * MIN, 900, now)).toBe(73)
    expect(leaseFill(now + 7 * 60 * MIN, 8 * 3600, now)).toBe(88)
    expect(leaseFill(now - MIN, 900, now)).toBe(0)
  })
})

describe('leaseWords (ui_lease_not_renewing)', () => {
  it('says "not renewing" in words when renewals stopped, in the warning tone', () => {
    const w = leaseWords({ expires_at: now + 3 * MIN, not_renewing: true }, now)
    expect(w).toEqual({ text: '3 min · not renewing', title: 'Lease: 3 min left; renewals have stopped', low: true })
  })

  it('says only the time left while the holder renews', () => {
    expect(leaseWords({ expires_at: now + 11 * MIN }, now)).toEqual({ text: '11 min', title: 'Lease: 11 min left', low: false })
  })

  it('draws the ring with its words, and the warning class when renewals stopped', () => {
    const html = renderToStaticMarkup(createElement(LeaseRing, { expiresAt: now + 3 * MIN, leaseS: 900, notRenewing: true, now }))
    expect(html).toContain('3 min · not renewing')
    expect(html).toContain('data-fill="20"')
    expect(html).toMatch(/class="[^"]*low/)
  })
})

describe('claim badges', () => {
  it('lists the flags in the drawn order, each one word with its title', () => {
    const b = claimBadges(
      { claim_flags: ['stale', 'parked', 'stranded', 'unheld', 'idle'], idle_since: now - (2 * 60 + 10) * MIN, stale_since: now - 3 * 24 * 60 * MIN, self_reviewed: true, wait: { kind: 'decision', target: 'PA-D7' } },
      now,
    )
    expect(b.map((x) => x.text)).toEqual(['idle holder · 2 h 10 min', 'unheld', 'stranded', 'parked on PA-D7', 'stale · 3 days', 'self-reviewed'])
    expect(b.map((x) => x.tone)).toEqual(['warning', 'outline', 'warning', 'outline', 'warning', 'warning'])
    expect(b[0].title).toBe('No progress for 2 h 10 min: past its idle limit, so its renewals stopped')
  })

  // R384, R388: handed off and released, a card says "handed off · waiting"
  // in unheld's place and outline, not as a warning; its accessible name and
  // hover text say it in full.
  it('says handed off · waiting in unheld’s place, in full in its name and hover', () => {
    const b = claimBadges({ claim_flags: ['unheld', 'handed_off'] }, now)
    expect(b.map((x) => [x.kind, x.text, x.tone])).toEqual([['handed_off', 'handed off · waiting', 'outline']])
    expect(b[0].label).toBe('handed off · waiting to be picked up')
    expect(b[0].title).toMatch(/^Handed off · waiting to be picked up: /)
  })

  // R392: a day after the hand-off the server sends stale beside it; the
  // card keeps the one pill, whose name and hover text say how long it has
  // been stale. Stale on a card not handed off keeps its own pill.
  it('folds stale into the hand-off pill, its span in its name and hover', () => {
    const b = claimBadges({ claim_flags: ['stale', 'unheld', 'handed_off'], stale_since: now - 2 * 60 * MIN }, now)
    expect(b.map((x) => [x.kind, x.text, x.tone])).toEqual([['handed_off', 'handed off · waiting', 'outline']])
    expect(b[0].label).toBe('handed off · waiting to be picked up · stale · 2 h')
    expect(b[0].title).toMatch(/^Handed off · waiting to be picked up: .*\. Stale for 2 h: no substantive change past its stale limit$/)
    expect(claimBadges({ claim_flags: ['stale', 'handed_off'] }, now)[0].label).toBe('handed off · waiting to be picked up · stale')
    const stale = claimBadges({ claim_flags: ['stale'], stale_since: now - 2 * 60 * MIN }, now)
    expect(stale.map((x) => [x.kind, x.text, x.tone, x.title])).toEqual([['stale', 'stale · 2 h', 'warning', 'No substantive change in 2 h']])
  })

  // BAT-D121: a ticket whose agent went quiet says since when, in unheld's
  // place and outline; its name and hover text say the rest.
  const since = new Date(2026, 9, 14, 14, 5).getTime()
  const quiet = { since, until: since + 4 * 60 * MIN, actor: 'impl-1', back_to: 'ready' }
  const stays = { ...quiet, back_to: undefined, asks: 'lead' }
  const names = { state: 'In progress', backTo: 'Ready', me: 'lead' }

  it('says since when a ticket is quiet, whose claim ran out and what happens next', () => {
    const at = (c: Parameters<typeof claimBadges>[0], n = since + 60 * MIN, who = names) => claimBadges({ claim_flags: ['quiet'], ...c }, n, who).map((x) => [x.kind, x.text, x.tone, x.label, x.title])
    const back = 'impl-1’s claim ran out, and it goes back to Ready at 18:05'
    expect(at({ quiet })).toEqual([['quiet', 'quiet since 14:05', 'outline', `quiet since 14:05: ${back}`, `Quiet since 14:05: ${back}`]])
    expect(at({ quiet: stays })[0][3]).toBe('quiet since 14:05: impl-1’s claim ran out, and it stays in In progress; you are asked to look at it at 18:05')
    expect(at({ quiet: stays }, since, { ...names, me: 'dev' })[0][3]).toContain('; lead is asked to look at it at 18:05')
    // A person's own claim: nobody is asked.
    expect(at({ quiet: { ...stays, actor: 'lead', asks: undefined } })[0][3]).toBe('quiet since 14:05: your claim ran out, and it stays in In progress')
    expect(at({ quiet: { ...stays, session_ended: true } })[0][3]).toContain(': impl-1’s session ended, and it stays')
    // The next day, with the day.
    expect(at({ quiet: { ...quiet, until: since + 48 * 60 * MIN } }, since + 24 * 60 * MIN)[0].slice(1, 4)).toEqual(['quiet since Wed\u00a014:05', 'outline', 'quiet since Wed\u00a014:05: impl-1’s claim ran out, and it goes back to Ready on Fri\u00a014:05'])
    // A week on is the same weekday: the date tells them apart.
    expect(at({ quiet: { ...quiet, until: since + 168 * 60 * MIN } }, since + 24 * 60 * MIN)[0][3]).toBe('quiet since Wed\u00a014:05: impl-1’s claim ran out, and it goes back to Ready on 21\u00a0Oct\u00a014:05')
    // On its last day, today's time alone.
    expect(at({ quiet: { ...quiet, until: since + 168 * 60 * MIN } }, since + 167 * 60 * MIN)[0][3]).toMatch(/it goes back to Ready at 14:05$/)
  })

  it('never draws the quiet mark beside held, stranded, stale or Not moved (ui_quiet_alone)', () => {
    const kinds = (c: Partial<Parameters<typeof claimBadges>[0]>) => claimBadges({ claim_flags: ['quiet'], quiet, ...c }, since + 60 * MIN, names).map((x) => x.kind)
    expect(kinds({})).toEqual(['quiet'])
    expect(kinds({ holder: { actor: 'impl-2', expires_at: since, lease_s: 900 } })).toEqual([])
    expect(kinds({ claim_flags: ['quiet', 'stranded'] })).toEqual(['stranded'])
    expect(kinds({ behind: 'said_done' })).toEqual([])
    expect(kinds({ claim_flags: ['stale', 'quiet'], stale_since: since - 60 * MIN })).toEqual(['quiet'])
    expect(claimBadges({ claim_flags: ['stale', 'quiet'], quiet, stale_since: since - 60 * MIN }, since + 60 * MIN, names)[0].label).toMatch(/ at 18:05\. Stale for 2 h$/)
  })

  it('reads stranded once its hours are over and it stays; one that goes back waits for its events (ui_quiet_over)', () => {
    const kinds = (q: typeof quiet | typeof stays, ms: number) => claimBadges({ claim_flags: ['quiet'], quiet: q }, q.until + ms, names).map((x) => x.kind)
    expect([kinds(stays, -1), kinds(stays, 0), kinds(quiet, 60 * MIN)]).toEqual([['quiet'], ['stranded'], ['quiet']])
    expect(claimBadges({ claim_flags: ['quiet'], quiet }, quiet.until, names)[0].label).toBe('quiet since 14:05: impl-1’s claim ran out, and its hours are over: it goes back to Ready')
  })

  it('shows nothing on a card with no claim flags', () => {
    expect(claimBadges({}, now)).toEqual([])
  })
})

describe('holders, spans and claims against a limit', () => {
  it('names where the holder works: its host, or the web for a person', () => {
    expect(holderWhere({ actor: 'impl-1', host_label: 'box-b' })).toEqual({ actor: 'impl-1', where: 'box-b' })
    expect(holderWhere({ actor: 'lead', human: true })).toEqual({ actor: 'lead', where: 'web' })
  })

  it('says spans in minutes, hours and minutes, or days', () => {
    expect(spanWords(45 * MIN)).toBe('45 min')
    expect(spanWords(2 * 60 * MIN)).toBe('2 h')
    expect(spanWords(24 * 60 * MIN)).toBe('1 day')
  })

  it('says a count against its limit, "at its limit" when full, and keeps "999+"', () => {
    expect(claimsAgainst('2', '3')).toEqual({ text: '2/3 claims', full: false })
    expect(claimsAgainst('2', '2')).toEqual({ text: '2/2 claims · at its limit', full: true })
    expect(claimsAgainst('1')).toEqual({ text: '1 claim', full: false })
    expect(claimsAgainst('999+', '999+')).toEqual({ text: '999+/999+ claims · at its limit', full: true })
  })
})

// R367 (BAT-140): an agent's tag names its responsible humans.
describe('agentTag and holderTitle', () => {
  it('reads "pat’s agent", the people listed, and "Agent" with none known', () => {
    expect(agentTag(['pat'])).toBe('pat’s agent')
    expect(agentTag(['pat', 'sam'])).toBe('pat’s and sam’s agent')
    expect(agentTag(['pat', 'sam', 'lee'])).toBe('pat’s, sam’s and lee’s agent')
    expect(agentTag(['pat', 'pat'])).toBe('pat’s agent')
    expect(agentTag([])).toBe('Agent')
    expect(agentTag(undefined)).toBe('Agent')
  })
  it('says the holder’s responsible human in the card’s hover text', () => {
    expect(holderTitle({ actor: 'plan-1', host_label: 'box-a', responsible: 'pat' })).toBe('Held by plan-1 on box-a, pat’s agent')
    expect(holderTitle({ actor: 'plan-1', host_label: 'box-a' })).toBe('Held by plan-1 on box-a')
    expect(holderTitle({ actor: 'lead', human: true })).toBe('Held by lead on web')
  })
})

// BAT-138 (the owner's BAT-D81, option C): a held card says so in a chip in
// its flag row, "held · 15 min", naming the holder only when it is not an
// assignee; the host, the responsible human and the lease are in its hover
// text and accessible name.
describe('heldChip', () => {
  const h = { actor: 'plan-1', host_label: 'box-a', expires_at: now + 15 * MIN, not_renewing: false }
  it('reads "held · 15 min" when its holder is an assignee, and names the holder when not', () => {
    expect(heldChip(h, ['plan-1'], now)).toEqual({ text: 'held · 15 min', title: 'Held by plan-1 on box-a; lease 15 min left', low: false })
    expect(heldChip({ ...h, actor: 'impl-2', host_label: 'box-b' }, ['plan-1'], now).text).toBe('held by impl-2 · 15 min')
    expect(heldChip(h, undefined, now).text).toBe('held by plan-1 · 15 min')
  })
  it('says a hold in a review state is held there, and no more (R482)', () => {
    expect(heldChip(h, ['plan-1'], now, 'In review')).toEqual({ text: 'held · 15 min', title: 'Held by plan-1 on box-a; plan-1 holds it in In review; lease 15 min left', low: false })
  })
  it('says the responsible human, a person’s claim on the web, and a lease that ends or stops renewing', () => {
    expect(heldChip({ ...h, responsible: 'lead' }, ['plan-1'], now).title).toBe('Held by plan-1 on box-a, lead’s agent; lease 15 min left')
    expect(heldChip({ actor: 'lead', human: true, expires_at: now + 90 * 1000 }, ['lead'], now).title).toBe('Held by lead on web; lease 2 min left')
    expect(heldChip({ ...h, expires_at: now - 1 }, ['plan-1'], now)).toEqual({ text: 'held · ending', title: 'Held by plan-1 on box-a; lease ending now', low: false })
    expect(heldChip({ ...h, expires_at: now + 3 * MIN, not_renewing: true }, ['plan-1'], now)).toEqual({
      text: 'held · 3 min · not renewing',
      title: 'Held by plan-1 on box-a; lease 3 min left; renewals have stopped',
      low: true,
    })
  })
})
