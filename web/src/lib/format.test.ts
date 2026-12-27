import { describe, expect, it } from 'vitest'
import { actorLine, actorShort, ago, atDayClock, countdown, dayClock, fieldLabel, plural, shortId, until, agoShort, agoTight } from './format'

describe('dayClock', () => {
  // Friday 6 Nov 2026, 15:00, local time.
  const now = new Date(2026, 10, 6, 15, 0).getTime()
  it('gives the time today, the weekday and time within the week, else the day', () => {
    expect(dayClock(new Date(2026, 10, 6, 13, 24).getTime(), now)).toBe('13:24')
    expect(dayClock(new Date(2026, 10, 6, 0, 5).getTime(), now)).toBe('00:05')
    expect(dayClock(new Date(2026, 10, 5, 23, 50).getTime(), now)).toBe('Thu\u00a023:50')
    expect(dayClock(new Date(2026, 10, 3, 14, 24).getTime(), now)).toBe('Tue\u00a014:24')
    expect(dayClock(new Date(2026, 9, 31, 16, 0).getTime(), now)).toBe('Sat\u00a016:00')
    expect(dayClock(new Date(2026, 9, 31, 14, 0).getTime(), now)).toBe('31\u00a0Oct')
  })
  it('never breaks across lines: its words join with no-break spaces', () => {
    expect(dayClock(new Date(2026, 10, 3, 14, 24).getTime(), now)).toBe('Tue\u00a014:24')
    expect(dayClock(new Date(2026, 9, 22, 14, 34).getTime(), now)).toBe('22\u00a0Oct')
    expect(dayClock(new Date(2025, 10, 4, 9, 0).getTime(), now)).toBe('4\u00a0Nov\u00a02025')
  })
})

describe('atDayClock', () => {
  const now = new Date(2026, 10, 6, 15, 0).getTime()
  it('says "at" a time today and "on" a day before it', () => {
    expect(atDayClock(new Date(2026, 10, 6, 13, 24).getTime(), now)).toBe('at 13:24')
    // Yesterday, though under a day ago, is not today.
    expect(atDayClock(new Date(2026, 10, 5, 23, 50).getTime(), now)).toBe('on Thu\u00a023:50')
    expect(atDayClock(new Date(2026, 10, 3, 14, 24).getTime(), now)).toBe('on Tue\u00a014:24')
    expect(atDayClock(new Date(2026, 9, 22, 14, 34).getTime(), now)).toBe('on 22\u00a0Oct')
  })
})

describe('ago', () => {
  const now = Date.UTC(2026, 9, 10, 10, 42)
  it('says how long ago', () => {
    expect(ago(now - 10_000, now)).toBe('just now')
    expect(ago(now - 4 * 60_000, now)).toBe('4 min ago')
    expect(ago(now - 3 * 3_600_000, now)).toBe('3 h ago')
    expect(ago(now - 2 * 86_400_000, now)).toBe('2 d ago')
    expect(ago(now - 40 * 86_400_000, now)).toBe('2026-08-31')
  })
  it('says it short for a card (round 1, R1-22)', () => {
    expect(agoShort(now - 10_000, now)).toBe('now')
    expect(agoShort(now - 4 * 60_000, now)).toBe('4m')
    expect(agoShort(now - 3 * 3_600_000, now)).toBe('3h')
    expect(agoShort(now - 2 * 86_400_000, now)).toBe('2d')
    expect(agoShort(now - 40 * 86_400_000, now)).toBe('2026-08-31')
  })
  it('says it in a few letters where a line is full (BAT-78)', () => {
    expect(agoTight(now - 2 * 86_400_000, now)).toBe('2d')
    expect(agoTight(now - 40 * 86_400_000, now)).toBe('5w')
    // Each border: the last of one unit, the first of the next, a day after.
    expect([29, 30, 31, 364, 365, 366].map((d) => agoTight(now - d * 86_400_000, now))).toEqual(['29d', '4w', '4w', '52w', '1y', '1y'])
    expect(agoTight(now + 40 * 86_400_000, now)).toBe('now')
    expect(agoTight(now - 800 * 86_400_000, now)).toBe('2y')
  })
  it('treats a time ahead of the clock as now', () => {
    expect(ago(now + 5000, now)).toBe('just now')
  })
})

describe('until and countdown', () => {
  it('counts down to an expiry', () => {
    expect(until(12 * 60_000, 0)).toBe('in 12 min')
    expect(until(40_000, 0)).toBe('in 40 s')
    expect(until(0, 1)).toBe('expired')
    // A 1-day expiry reads "in 1 d" either side of its 24th hour, never "in 24 h".
    expect(until(24 * 3_600_000 - 60_000, 0)).toBe('in 1 d')
    expect(until(24 * 3_600_000 + 60_000, 0)).toBe('in 1 d')
    expect(until(23 * 3_600_000, 0)).toBe('in 23 h')
    expect(countdown(14 * 60_000 + 5_000, 0)).toBe('14:05')
    expect(countdown(15 * 60_000 + 400, 0)).toBe('15:00')
    expect(countdown(0, 10)).toBe('0:00')
  })
})

describe('shortId', () => {
  it('keeps the prefix and the last four characters', () => {
    expect(shortId('s_01JA6Z3E4M7Q8R2S5T6V7W7K2F')).toBe('s_…7K2F')
    expect(shortId('cr_01JA6Z3E4M7Q8R2S5T6V7W8X9Y')).toBe('cr_…8X9Y')
  })
  it('leaves short and unprefixed ids whole', () => {
    expect(shortId('s_7K2F')).toBe('s_7K2F')
    expect(shortId('plain')).toBe('plain')
    expect(shortId(undefined)).toBe('')
  })
})

describe('actorLine', () => {
  it('names an agent with its role, host label and session', () => {
    expect(
      actorLine({ handle: 'impl-1', kind: 'agent', credential: 'session_token', role: 'implementer', host_label: 'box-b', session: 's_01JA6Z3E4M7Q8R2S5T6V7W7K2F' }),
    ).toBe('impl-1 (implementer) on box-b · session s_…7K2F')
  })
  it('names a human in a web session', () => {
    expect(actorLine({ handle: 'lead', kind: 'human', credential: 'web_session', session: 's_01JA6Z3E4M7Q8R2S5T6V7W0000' })).toBe('lead (human, web)')
  })
  it('leaves the session id out of a fact a person reads (audit F23)', () => {
    expect(actorLine({ handle: 'impl-1', kind: 'agent', credential: 'session_token', role: 'implementer', host_label: 'box-b', session: 's_01JA6Z3E4M7Q8R2S5T6V7W7K2F' }, false)).toBe('impl-1 (implementer) on box-b')
  })
  it('marks a human CLI session as via token, with its reported host', () => {
    expect(
      actorLine({ handle: 'lead', kind: 'human', credential: 'session_token', host_label: 'box-d', host_label_reported: true, session: 's_01JA6Z3E4M7Q8R2S5T6V7W9Q1A' }),
    ).toBe('lead via token on box-d (reported) · session s_…9Q1A')
  })
  it('names the system seed', () => {
    expect(actorLine({ handle: 'system', kind: 'system', credential: 'seed' })).toBe('system (seed)')
  })
  it('keeps the host label the event recorded', () => {
    expect(actorShort({ handle: 'impl-1', kind: 'agent', host_label: 'box-b' })).toBe('impl-1 on box-b')
    expect(actorShort({ handle: 'lead', kind: 'human' })).toBe('lead')
  })
})

describe('labels', () => {
  it('turns field names into labels', () => {
    expect(fieldLabel('fields.head_revision')).toBe('Head revision')
    expect(fieldLabel('wont_fix_reason')).toBe('Won’t fix reason')
  })
  it('counts', () => {
    expect(plural(1, 'update')).toBe('1 update')
    expect(plural(3, 'update')).toBe('3 updates')
  })
})
