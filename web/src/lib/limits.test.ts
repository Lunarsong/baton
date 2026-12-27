import { describe, expect, it } from 'vitest'
import type { Change, Config } from '../api/types'
import {
  duration,
  limitsField,
  limitsName,
  limitsWords,
  limitWas,
  parseLimit,
  parseShown,
  parseTiming,
  appliesWords,
  heldHint,
  renewWords,
  sectionChangeWords,
  setLimit,
  setTakeover,
  setTiming,
  quietHoursOf,
  shown,
  takeoverRoles,
  timingOf,
  timingWas,
  tooWords,
  typoFields,
  typoWords,
} from './limits'
import { changeWords, sameConfig } from './workflowDraft'

const bare = { workflow: { states: [] }, fields: {}, labels: null, priorities: null, types: null } as unknown as Config

describe('timings (workflow-limits.html)', () => {
  it('reads A4 when the config sets none, and shows seconds in the field’s unit', () => {
    expect(timingOf(bare, 'lease_s')).toBe(900)
    expect(timingOf(bare, 'stale_review_s')).toBe(259200)
    expect(timingOf({ ...bare, timings: { lease_s: 0 } }, 'lease_s')).toBe(0)
    expect(shown(900, 'minutes')).toBe('15')
    expect(shown(600, 'hours')).toBe('0.17')
    expect(parseShown('20', 'minutes')).toBe(1200)
    expect(parseShown('0.5', 'minutes')).toBe(30)
    expect(parseShown(' ', 'hours')).toBeUndefined()
    expect(parseShown('two', 'hours')).toBeNaN()
  })

  // BAT-D121: 0 is a wait of its own, at once, not the default.
  it('reads a quiet ticket’s wait of 0 hours as 0, and none named as 4 (ui_quiet_zero)', () => {
    expect([bare, { timings: {} }, { timings: { quiet_hours: 0 } }, { timings: { quiet_hours: 168 } }].map((c) => quietHoursOf(c as Config))).toEqual([4, 4, 0, 168])
  })

  it('says when holders renew, a third of the lease, and what a refused value may be', () => {
    expect(renewWords(1200)).toBe('1 minute to 2 hours. Holders renew every 6 min 40 s, a third of it; a claim not renewed in time expires.')
    expect(renewWords(900)).toContain('every 5 minutes,')
    expect(duration(2592000)).toBe('30 days')
    expect(limitsWords('timings.lease_s')).toBe('A lease is at least 1 minute and at most 2 hours.')
    expect(limitsWords('timings.run_gap_s')).toBe('The run gap is at least 10 minutes and at most 24 hours.')
  })

  it('a changed timing says what it was; typing the value back leaves the config as stored', () => {
    const lease = setTiming(bare, bare, 'lease_s', 1200)
    expect(lease.timings).toEqual({ lease_s: 1200 })
    expect(timingWas(bare, lease, 'lease_s')).toBe('was 15')
    const back = setTiming(lease, bare, 'lease_s', 900)
    expect(back).toEqual(bare)
    expect(JSON.stringify(back)).toBe(JSON.stringify(bare))
    expect(timingWas(bare, back, 'lease_s')).toBe('')
    const stored = { ...bare, timings: { lease_s: 900 } }
    expect(setTiming(lease, stored, 'lease_s', undefined).timings).toEqual({ lease_s: 900 })
  })
})

describe('claim limits', () => {
  it('an empty field or 0 is no limit, and removing the last leaves no limits object', () => {
    expect(parseLimit('')).toBeUndefined()
    expect(parseLimit('0')).toBeUndefined()
    expect(parseLimit('3')).toBe(3)
    expect(parseLimit('2.5')).toBeNaN()
    const two = setLimit(setLimit(bare, 'roles', 2, 'reviewer'), 'workspace', 9)
    expect(two.limits).toEqual({ workspace: 9, roles: { reviewer: 2 } })
    expect(setLimit(setLimit(two, 'roles', undefined, 'reviewer'), 'workspace', undefined)).toEqual(bare)
    expect(limitWas(1, 2)).toBe('was 1')
    expect(limitWas(undefined, 2)).toBe('was none')
    expect(limitWas(0, undefined)).toBe('')
  })

  it('the workspace’s line says how many are held now, once the board has answered (ui_limits_held, workflow-limits.html)', () => {
    expect(heldHint(9)).toBe('Empty: no limit. 9 held now.')
    expect(heldHint(0)).toBe('Empty: no limit. None held now.')
    expect(heldHint(undefined)).toBe('Empty: no limit.')
  })
})

describe('the save’s confirm (R226 item 10)', () => {
  const limits = { path: 'limits', before: '', after: '{"workspace":9}' }
  const timings = { path: 'timings', before: '{"lease_s":900}', after: '{"lease_s":1200}' }
  const takeover = { path: 'grants', before: '', after: '{"claim_takeover":[]}' }
  const label = { path: 'states.qa.label', before: 'QA', after: 'Test' }
  const lim = 'The claim limits apply at each agent’s next claim.'

  it('says when limits, timings and who may take over apply, and the new moves only with another change (ui_confirm_applies)', () => {
    expect(appliesWords([limits, timings, takeover])).toEqual({ lines: [lim, 'The timings apply from each claim’s next renewal.', 'Who may take over changes at once.'], moves: false })
    expect(appliesWords([limits, label])).toEqual({ lines: [lim], moves: true })
    expect(appliesWords([label])).toEqual({ lines: [], moves: true })
    // Only a change to who may take over is said; another grant is not.
    expect(appliesWords([{ path: 'grants', before: '{"finding_decline":["a"]}', after: '{"finding_decline":["a","b"]}' }])).toEqual({ lines: [], moves: true })
  })
})

describe('who may take over', () => {
  it('reads the coordinator when the config names none, an empty list as none, and puts the stored set back as stored', () => {
    expect(takeoverRoles(bare)).toEqual(['coordinator'])
    const none = setTakeover(bare, bare, [])
    expect(none.grants).toEqual({ claim_takeover: [] })
    expect(takeoverRoles(none)).toEqual([])
    expect(setTakeover(none, bare, ['coordinator'])).toEqual(bare)
  })
})

describe('a refusal on this tab', () => {
  it('names its field with or without the config prefix, and nothing for the other tabs', () => {
    expect(limitsField('config.timings.lease_s')).toBe('timings.lease_s')
    expect(limitsField('limits.roles.reviewer')).toBe('limits.roles.reviewer')
    expect(limitsField('config.grants.claim_takeover')).toBe('grants.claim_takeover')
    expect(limitsField('workflow.states.done')).toBe('')
    expect(limitsWords('limits.workspace')).toBe('A limit is a whole number up to 10,000; empty is no limit.')
  })
})

describe('the tab’s fields (workflow-limits.html)', () => {
  it('reads a stored value typed back as itself, even one two places of the unit cannot hold', () => {
    expect(shown(600, 'hours')).toBe('0.17')
    expect(parseShown('0.17', 'hours')).toBe(612)
    expect(parseTiming('0.17', 'idle_limit_s', [600, 7200])).toBe(600)
    expect(parseTiming('0.5', 'lease_s', [900])).toBe(30)
    expect(parseTiming('', 'lease_s', [900])).toBeUndefined()
    expect(parseTiming('abc', 'lease_s', [900])).toBeNaN()
  })

  it('says what is wrong with a refused value, and names the field for the bar', () => {
    expect(tooWords('lease_s', 30)).toBe('30 seconds is too short for a holder to renew.')
    expect(tooWords('idle_limit_s', 36000)).toBe('10 hours is too long.')
    expect(tooWords('lease_s', 1200)).toBe('')
    expect(limitsName('timings.lease_s')).toBe('the lease')
    expect(limitsName('timings.stale_active_s')).toBe('stale when active')
    expect(limitsName('limits.roles.reviewer')).toBe('reviewer’s limit')
    expect(limitsName('grants.claim_takeover')).toBe('who may take over')
  })

  it('words a refusal by its field: the workspace’s range, the maps’ counts, an entry’s whole number', () => {
    expect(limitsWords('limits.roles')).toBe('Limits may be set for at most 50 roles.')
    expect(limitsWords('limits.agents')).toBe('Limits may be set for at most 200 agents.')
    expect(limitsWords('limits.roles.reviewer')).toBe('A limit is a whole number; empty is no limit.')
  })

  it('finds the fields whose text is not a value, and says what to type', () => {
    expect(typoFields({ 'timings.lease_s': '2.5', 'timings.idle_limit_s': 'two', 'limits.workspace': '', 'limits.roles.reviewer': '1.5' })).toEqual(['timings.idle_limit_s', 'limits.roles.reviewer'])
    expect(typoWords('timings.lease_s')).toBe('Type a number of minutes, like 15.')
    expect(typoWords('limits.workspace')).toBe('Type a whole number, or leave it empty for no limit.')
  })

  it('a limit cleared and typed back says the same as the stored config, though its key comes back last', () => {
    const stored = setLimit(setLimit(bare, 'workspace', 5), 'roles', 1, 'reviewer')
    const back = setLimit(setLimit(stored, 'workspace', undefined), 'workspace', 5)
    expect(JSON.stringify(back)).not.toBe(JSON.stringify(stored))
    expect(sameConfig(back, stored)).toBe(true)
    expect(sameConfig(setLimit(stored, 'workspace', 6), stored)).toBe(false)
    expect(sameConfig(setTakeover(stored, stored, ['reviewer', 'coordinator']), setTakeover(stored, stored, ['coordinator', 'reviewer']))).toBe(false)
  })

  it('a review words the limits, timings and grants it changes', () => {
    expect(sectionChangeWords('timings', '{"lease_s":900}', '{"lease_s":1200,"idle_limit_s":3600}')).toBe('Timings: Lease 15 minutes → 20 minutes; Idle limit 2 hours (the default) → 1 hour')
    expect(sectionChangeWords('limits', '{"roles":{"reviewer":1}}', '{"workspace":9,"roles":{"reviewer":2}}')).toBe('Claim limits: this workspace none → 9; the role reviewer 1 → 2')
    expect(sectionChangeWords('limits', '{"agents":{"reviewer":1}}', '{"agents":{"reviewer":2}}')).toBe('Claim limits: the agent reviewer 1 → 2')
    expect(sectionChangeWords('grants', '', '{"claim_takeover":[]}')).toBe('Grants: who may take over coordinator (the default) → none')
    expect(sectionChangeWords('fields', '{}', '{"a":1}')).toBeUndefined()
    expect(changeWords({ path: 'timings', before: '', after: '{"lease_s":1200}' } as Change, (k) => k).text).toBe('Timings: Lease 15 minutes (the default) → 20 minutes')
  })
})
